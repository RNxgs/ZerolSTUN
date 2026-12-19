package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"zerolstun_gui/internal/dnssrv"
	"zerolstun_gui/internal/model"
)

func TestMaybeUpsertSRVTriggersOnlyForMatchingMapping(t *testing.T) {
	var mu sync.Mutex
	var created map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zones":
			if r.URL.Query().Get("name") == "example.com" {
				_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"z1","name":"example.com"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"result":[]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/zones/z1/dns_records":
			_, _ = w.Write([]byte(`{"success":true,"result":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/zones/z1/dns_records":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			created = body
			mu.Unlock()
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"rec-new"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":7000,"message":"not found"}]}`))
		}
	}))
	defer srv.Close()
	oldBase := dnssrv.APIBase
	dnssrv.APIBase = srv.URL
	defer func() { dnssrv.APIBase = oldBase }()

	logs := make(chan model.LogLine, 8)
	e := &Engine{
		cfg: model.Config{
			Domain:     "Example.com",
			SRVDomain:  "MC.Example.com",
			SRVService: "_minecraft",
			SRVProto:   "_tcp",
			SRVEnable:  true,
			SRVToken:   "cf-token",
			SRVPort:    "25565",
		},
		sink: func(event string, data any) {
			if event == "log" {
				if line, ok := data.(model.LogLine); ok {
					logs <- line
				}
			}
		},
		instances: map[int]*instance{},
		addrs:     map[int]model.AddrPair{},
		runPorts:  []int{25565},
	}

	// 不满足条件时不应触发：UDP、端口不匹配、开关关闭。
	e.maybeUpsertSRVLocked(2456, "tcp", "127.0.0.1:2456", 41234)
	e.maybeUpsertSRVLocked(25565, "udp", "127.0.0.1:25565", 41234)
	e.srvMu.Lock()
	if e.srvLast != "" {
		t.Fatalf("unexpected trigger: %q", e.srvLast)
	}
	e.srvMu.Unlock()

	e.cfg.SRVEnable = false
	e.maybeUpsertSRVLocked(25565, "tcp", "127.0.0.1:25565", 41234)
	e.srvMu.Lock()
	if e.srvLast != "" {
		t.Fatalf("triggered while disabled: %q", e.srvLast)
	}
	e.srvMu.Unlock()

	// 同一公网端口只触发一次。
	e.cfg.SRVEnable = true
	e.maybeUpsertSRVLocked(25565, "tcp", "127.0.0.1:25565", 41234)
	e.maybeUpsertSRVLocked(25565, "tcp", "127.0.0.1:25565", 41234)

	select {
	case line := <-logs:
		if line.Level != "ok" || !strings.Contains(line.Text, "[SRV] 已创建记录 _minecraft._tcp.mc.example.com") ||
			!strings.Contains(line.Text, "41234") {
			t.Fatalf("unexpected log line: %+v", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SRV log line")
	}
	mu.Lock()
	payload := created
	mu.Unlock()
	if payload == nil {
		t.Fatal("expected SRV record to be created")
	}
	data, _ := payload["data"].(map[string]any)
	if payload["name"] != "_minecraft._tcp.mc.example.com" || data["target"] != "mc.example.com" ||
		data["port"] != float64(41234) {
		t.Fatalf("unexpected SRV payload: %v", payload)
	}

	// 自定义服务名/协议：UDP 映射只匹配 _udp（如 TeamSpeak 3）。
	e.cfg.SRVService = "_ts3"
	e.cfg.SRVProto = "_udp"
	e.cfg.SRVPort = "8767"
	e.maybeUpsertSRVLocked(8767, "tcp", "127.0.0.1:8767", 50000)
	e.srvMu.Lock()
	if strings.Contains(e.srvLast, "50000") {
		t.Fatalf("tcp mapping should not trigger _udp SRV: %q", e.srvLast)
	}
	e.srvMu.Unlock()
	e.maybeUpsertSRVLocked(8767, "udp", "127.0.0.1:8767", 50001)
	select {
	case line := <-logs:
		if line.Level != "ok" || !strings.Contains(line.Text, "[SRV] 已创建记录 _ts3._udp.mc.example.com") ||
			!strings.Contains(line.Text, "50001") {
			t.Fatalf("unexpected custom SRV log line: %+v", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for custom SRV log line")
	}
	mu.Lock()
	payload = created
	mu.Unlock()
	data, _ = payload["data"].(map[string]any)
	if payload["name"] != "_ts3._udp.mc.example.com" || data["service"] != "_ts3" || data["proto"] != "_udp" ||
		data["name"] != "mc.example.com" || data["target"] != "mc.example.com" || data["port"] != float64(50001) {
		t.Fatalf("unexpected custom SRV payload: %v", payload)
	}
}
