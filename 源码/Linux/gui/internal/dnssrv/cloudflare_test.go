package dnssrv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type cfMock struct {
	mu           sync.Mutex
	zoneName     string
	zoneID       string
	existingID   string
	requests     []string
	createBody   map[string]any
	updateBody   map[string]any
	failAuth     bool
	failZone     bool
	createStatus int
}

func (m *cfMock) handler(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, r.Method+" "+r.URL.Path)
	if r.Header.Get("Authorization") != "Bearer cf-token" {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
		return
	}
	if m.failAuth {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
		return
	}
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/zones":
		name := r.URL.Query().Get("name")
		if m.failZone || name != m.zoneName {
			_, _ = w.Write([]byte(`{"success":true,"result":[]}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"result":  []map[string]string{{"id": m.zoneID, "name": m.zoneName}},
		})
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/dns_records"):
		list := []map[string]string{}
		if m.existingID != "" {
			list = append(list, map[string]string{"id": m.existingID})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": list})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/dns_records"):
		_ = json.NewDecoder(r.Body).Decode(&m.createBody)
		if m.createStatus != 0 {
			w.WriteHeader(m.createStatus)
		}
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"new-rec"}}`))
	case r.Method == http.MethodPut && strings.Contains(path, "/dns_records/"):
		_ = json.NewDecoder(r.Body).Decode(&m.updateBody)
		_, _ = w.Write([]byte(`{"success":true,"result":{"id":"upd-rec"}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":7000,"message":"not found"}]}`))
	}
}

func runMock(t *testing.T, mock *cfMock) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(mock.handler))
	oldBase := APIBase
	APIBase = srv.URL
	t.Cleanup(func() {
		APIBase = oldBase
		srv.Close()
	})
	return srv
}

func TestUpsertCreatesRecordWhenMissing(t *testing.T) {
	mock := &cfMock{zoneName: "example.com", zoneID: "zone-1"}
	runMock(t, mock)
	res, err := UpsertSRV(context.Background(), "cf-token", "", "", "Play.Example.COM.", 43210)
	if err != nil {
		t.Fatalf("UpsertSRV: %v", err)
	}
	if res.Action != "创建" || res.ZoneName != "example.com" || res.RecordName != "_minecraft._tcp.play.example.com" ||
		res.Target != "play.example.com" || res.Port != 43210 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if mock.createBody == nil {
		t.Fatal("expected POST create request")
	}
	if mock.createBody["type"] != "SRV" || mock.createBody["name"] != "_minecraft._tcp.play.example.com" {
		t.Fatalf("create body = %v", mock.createBody)
	}
	data, _ := mock.createBody["data"].(map[string]any)
	if data["service"] != "_minecraft" || data["proto"] != "_tcp" || data["name"] != "play.example.com" ||
		data["target"] != "play.example.com" || data["priority"] != float64(0) || data["weight"] != float64(5) ||
		data["port"] != float64(43210) {
		t.Fatalf("create data = %v", data)
	}
	if mock.updateBody != nil {
		t.Fatal("did not expect PUT update")
	}
}

func TestUpsertUpdatesExistingRecord(t *testing.T) {
	mock := &cfMock{zoneName: "example.com", zoneID: "zone-1", existingID: "rec-1"}
	runMock(t, mock)
	res, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "_tcp", "play.example.com", 25565)
	if err != nil {
		t.Fatalf("UpsertSRV: %v", err)
	}
	if res.Action != "更新" {
		t.Fatalf("action = %q", res.Action)
	}
	if mock.updateBody == nil || mock.createBody != nil {
		t.Fatalf("expected PUT only: create=%v update=%v", mock.createBody, mock.updateBody)
	}
	foundPut := false
	for _, req := range mock.requests {
		if strings.HasPrefix(req, "PUT /zones/zone-1/dns_records/rec-1") {
			foundPut = true
		}
	}
	if !foundPut {
		t.Fatalf("requests = %v", mock.requests)
	}
}

func TestUpsertZoneNotFound(t *testing.T) {
	mock := &cfMock{zoneName: "other.com", zoneID: "zone-9", failZone: true}
	runMock(t, mock)
	_, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "_tcp", "play.example.com", 25565)
	if err == nil || !strings.Contains(err.Error(), "未找到域名") {
		t.Fatalf("err = %v", err)
	}
}

func TestUpsertAuthError(t *testing.T) {
	mock := &cfMock{zoneName: "example.com", zoneID: "zone-1", failAuth: true}
	runMock(t, mock)
	_, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "_tcp", "play.example.com", 25565)
	if err == nil || !strings.Contains(err.Error(), "Token 无效或权限不足") {
		t.Fatalf("err = %v", err)
	}
}

func TestUpsertSRVCustomServiceAndProto(t *testing.T) {
	mock := &cfMock{zoneName: "example.com", zoneID: "zone-1"}
	runMock(t, mock)
	res, err := UpsertSRV(context.Background(), "cf-token", "TS3", "udp", "play.example.com", 8767)
	if err != nil {
		t.Fatalf("UpsertSRV: %v", err)
	}
	if res.Action != "创建" || res.RecordName != "_TS3._udp.play.example.com" || res.Port != 8767 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if mock.createBody == nil || mock.createBody["name"] != "_TS3._udp.play.example.com" {
		t.Fatalf("create body = %v", mock.createBody)
	}
	data, _ := mock.createBody["data"].(map[string]any)
	if data["service"] != "_TS3" || data["proto"] != "_udp" || data["name"] != "play.example.com" ||
		data["target"] != "play.example.com" || data["port"] != float64(8767) {
		t.Fatalf("create data = %v", data)
	}
}

func TestNormalizeServiceDefault(t *testing.T) {
	if got := NormalizeService(""); got != "_minecraft" {
		t.Fatalf("empty service = %q", got)
	}
	if got := NormalizeService("minecraft"); got != "_minecraft" {
		t.Fatalf("service without underscore = %q", got)
	}
	if got := NormalizeService("_ZerolSTUN"); got != "_ZerolSTUN" {
		t.Fatalf("service case should be preserved = %q", got)
	}
}

func TestUpsertRejectsBadInput(t *testing.T) {
	if _, err := UpsertSRV(context.Background(), "", "_minecraft", "_tcp", "example.com", 25565); err == nil {
		t.Fatal("expected empty token error")
	}
	if _, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "_tcp", "", 25565); err == nil {
		t.Fatal("expected empty domain error")
	}
	if _, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "_tcp", "example.com", 0); err == nil {
		t.Fatal("expected port error")
	}
	if _, err := UpsertSRV(context.Background(), "cf-token", "bad.service", "_tcp", "example.com", 25565); err == nil {
		t.Fatal("expected invalid service error")
	}
	if _, err := UpsertSRV(context.Background(), "cf-token", "_minecraft", "sctp", "example.com", 25565); err == nil {
		t.Fatal("expected invalid proto error")
	}
}
