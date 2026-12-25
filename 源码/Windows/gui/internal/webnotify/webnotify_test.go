package webnotify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// allowedPushFields 与接收端白名单一致；测试服务器会拒绝任何未知字段。
var allowedPushFields = map[string]bool{
	"game": true, "state": true, "started_at": true, "players": true,
	"version": true, "note": true, "member_ips": true,
}

type captured struct {
	header http.Header
	body   []byte
}

func newTestServer(t *testing.T, secret string, status int) (*httptest.Server, chan captured) {
	t.Helper()
	ch := make(chan captured, 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-Zerol-Timestamp")
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "."))
		mac.Write(body)
		want := hex.EncodeToString(mac.Sum(nil))
		if r.Header.Get("X-Zerol-Source") != "game" {
			t.Errorf("source = %q", r.Header.Get("X-Zerol-Source"))
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("X-Zerol-Signature") != want {
			t.Errorf("signature mismatch")
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			t.Errorf("invalid json payload: %v", err)
		} else {
			for k := range raw {
				if !allowedPushFields[k] {
					t.Errorf("unknown field %q in payload: %s", k, body)
					w.WriteHeader(http.StatusBadRequest)
					_, _ = w.Write([]byte(`{"ok":false}`))
					return
				}
			}
		}
		select {
		case ch <- captured{header: r.Header.Clone(), body: body}:
		default:
		}
		if status != 0 && status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"ok":false}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, ch
}

func writeSecret(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "game.key")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func waitCapture(t *testing.T, ch chan captured, timeout time.Duration) captured {
	t.Helper()
	select {
	case c := <-ch:
		return c
	case <-time.After(timeout):
		t.Fatal("timeout waiting for push")
		return captured{}
	}
}

func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("bad json %q: %v", body, err)
	}
	return m
}

func playersOf(t *testing.T, m map[string]any) (int, int) {
	t.Helper()
	p, ok := m["players"].(map[string]any)
	if !ok {
		t.Fatalf("missing players: %v", m)
	}
	return int(p["online"].(float64)), int(p["max"].(float64))
}

func TestPushStatesAndSignature(t *testing.T) {
	secret := "test-secret-key"
	secretPath := writeSecret(t, "\uFEFF  "+secret+"\r\n")
	srv, ch := newTestServer(t, secret, 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, Game: "main"}, nil, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	c := waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if m["game"] != "main" || m["state"] != "online" || m["started_at"].(float64) != 1766300000 {
		t.Fatalf("online payload = %v", m)
	}
	if on, mx := playersOf(t, m); on != 0 || mx != 0 {
		t.Fatalf("players = %d/%d", on, mx)
	}
	for _, bad := range []string{"version", "note", "unknown"} {
		if _, ok := m[bad]; ok {
			t.Fatalf("unexpected field %s in %v", bad, m)
		}
	}

	// 连接数变化立即推送
	n.SetPlayers(3)
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if on, _ := playersOf(t, m); on != 3 || m["state"] != "online" {
		t.Fatalf("players push = %v", m)
	}

	// 自动模式下不允许手动推送
	if err := n.SetManualState("maintenance", "x"); err == nil {
		t.Fatal("manual push should be rejected in auto mode")
	}

	// 关闭自动模式：保持当前状态，等待手动推送
	n.UpdateConfig(Config{Enabled: true, ManualMode: true, URL: srv.URL, SecretFile: secretPath, Game: "main"})
	if st := n.Status(); st.AutoMode || st.State != StateOnline {
		t.Fatalf("manual mode should hold online: %+v", st)
	}
	// 手动维护/更新
	if err := n.SetManualState("maintenance", "维护中，预计 1 小时"); err != nil {
		t.Fatal(err)
	}
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "maintenance" || m["note"] != "维护中，预计 1 小时" {
		t.Fatalf("maintenance payload = %v", m)
	}
	if _, ok := m["started_at"]; ok {
		t.Fatalf("started_at should be omitted for maintenance: %v", m)
	}
	if on, _ := playersOf(t, m); on != 3 {
		t.Fatalf("players should be included: %v", m)
	}

	// 打开自动模式 -> 恢复自动判断并立即推送在线
	n.UpdateConfig(Config{Enabled: true, ManualMode: false, URL: srv.URL, SecretFile: secretPath, Game: "main"})
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "online" || m["started_at"].(float64) != 1766300000 {
		t.Fatalf("resume auto payload = %v", m)
	}

	n.SetOffline("服务端已关闭")
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "offline" || m["note"] != "服务端已关闭" {
		t.Fatalf("offline payload = %v", m)
	}
	if on, _ := playersOf(t, m); on != 0 {
		t.Fatalf("offline players = %d", on)
	}
	if st := n.Status(); !st.LastOK || st.LastError != "" || st.State != "offline" || st.PlayersOnline != 0 {
		t.Fatalf("status = %+v", st)
	}
}

func memberIPsOf(t *testing.T, m map[string]any) []string {
	t.Helper()
	raw, ok := m["member_ips"]
	if !ok {
		return nil
	}
	arr, ok := raw.([]any)
	if !ok {
		t.Fatalf("member_ips not array: %v", m)
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		out = append(out, item.(string))
	}
	return out
}

func TestPushMemberIPs(t *testing.T) {
	secret := "member-secret"
	secretPath := writeSecret(t, secret)
	srv, ch := newTestServer(t, secret, 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, Game: "main"}, nil, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	c := waitCapture(t, ch, 2*time.Second)
	if got := memberIPsOf(t, decodeBody(t, c.body)); len(got) != 0 {
		t.Fatalf("member_ips should be omitted before any member: %v", got)
	}

	// 首次上报：IPv4、IPv4 映射地址归一化、IPv6 压缩写法、去重、忽略非法值。
	n.SetPlayers(2, "8.8.4.4", "::ffff:1.1.1.1", "2001:4860:4860:0:0:0:0:8888", "8.8.4.4", "not-an-ip")
	c = waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	got := memberIPsOf(t, m)
	want := []string{"8.8.4.4", "1.1.1.1", "2001:4860:4860::8888"}
	if len(got) != len(want) {
		t.Fatalf("member_ips = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("member_ips = %v, want %v", got, want)
		}
	}

	// 人数不变但出现新成员也要立即推送，并保留已离线的旧成员 IP。
	n.SetPlayers(2, "9.9.9.9")
	c = waitCapture(t, ch, 2*time.Second)
	got = memberIPsOf(t, decodeBody(t, c.body))
	if len(got) != 4 || got[3] != "9.9.9.9" {
		t.Fatalf("accumulated member_ips = %v", got)
	}

	// 切换游戏推送标识后不把旧游戏的成员 IP 带到新目标。
	n.UpdateConfig(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, Game: "other"})
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["game"] != "other" {
		t.Fatalf("game after config change = %v", m["game"])
	}
	if got := memberIPsOf(t, m); len(got) != 0 {
		t.Fatalf("members should reset after game change: %v", got)
	}
}

func TestMemberIPsLimitAndReset(t *testing.T) {
	secret := "limit-secret"
	secretPath := writeSecret(t, secret)
	srv, ch := newTestServer(t, secret, 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, Game: "main"}, nil, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	waitCapture(t, ch, 2*time.Second)

	// 超过 512 个时只保留前 512 个。
	ips := make([]string, 0, 520)
	for i := 1; i <= 520; i++ {
		ips = append(ips, fmt.Sprintf("8.%d.%d.%d", (i>>16)&255, (i>>8)&255, i&255))
	}
	n.SetPlayers(1, ips...)
	c := waitCapture(t, ch, 2*time.Second)
	got := memberIPsOf(t, decodeBody(t, c.body))
	if len(got) != maxMemberIPs {
		t.Fatalf("member_ips len = %d, want %d", len(got), maxMemberIPs)
	}
	if got[0] != "8.0.0.1" || got[511] != "8.0.2.0" {
		t.Fatalf("member_ips boundary = %q / %q", got[0], got[511])
	}

	// 列表已满后，新成员不再加入，同一人数也不应再触发推送。
	n.SetPlayers(1, "9.9.9.9")
	select {
	case extra := <-ch:
		t.Fatalf("unexpected push when member list is full: %s", extra.body)
	case <-time.After(150 * time.Millisecond):
	}

	// 切换推送地址：清空旧成员；之后的新成员从空列表重新累积。
	n.UpdateConfig(Config{Enabled: true, URL: srv.URL + "/v2", SecretFile: secretPath, Game: "main"})
	c = waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if got := memberIPsOf(t, m); len(got) != 0 {
		t.Fatalf("members should reset after URL change: %v", got)
	}
	n.SetPlayers(1, "9.9.9.9")
	c = waitCapture(t, ch, 2*time.Second)
	got = memberIPsOf(t, decodeBody(t, c.body))
	if len(got) != 1 || got[0] != "9.9.9.9" {
		t.Fatalf("members after URL change = %v", got)
	}

	// 切换密钥文件：同样清空旧成员。
	secretPath2 := writeSecret(t, secret)
	n.UpdateConfig(Config{Enabled: true, URL: srv.URL + "/v2", SecretFile: secretPath2, Game: "main"})
	c = waitCapture(t, ch, 2*time.Second)
	if got := memberIPsOf(t, decodeBody(t, c.body)); len(got) != 0 {
		t.Fatalf("members should reset after secret change: %v", got)
	}

	// 关闭推送：清空成员；关闭期间的新连接不累积，重新启用后从空列表开始。
	n.SetPlayers(1, "9.9.9.9")
	waitCapture(t, ch, 2*time.Second)
	n.UpdateConfig(Config{Enabled: false, URL: srv.URL + "/v2", SecretFile: secretPath2, Game: "main"})
	c = waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, c.body)["state"] != "offline" {
		t.Fatalf("disable should send offline: %s", c.body)
	}
	n.SetPlayers(2, "7.7.7.7")
	n.UpdateConfig(Config{Enabled: true, URL: srv.URL + "/v2", SecretFile: secretPath2, Game: "main"})
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "online" {
		t.Fatalf("re-enable should send online: %v", m)
	}
	if m["started_at"].(float64) != 1766300000 {
		t.Fatalf("re-enable should keep started_at: %v", m)
	}
	if got := memberIPsOf(t, m); len(got) != 0 {
		t.Fatalf("members collected while disabled should not be sent: %v", got)
	}
}

func TestAutoBusyAndPlayerCount(t *testing.T) {
	secretPath := writeSecret(t, "busy-secret")
	srv, ch := newTestServer(t, "busy-secret", 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, PlayersMax: "2", Version: "1.21.x"}, nil, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	c := waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if m["state"] != "online" || m["version"] != "1.21.x" {
		t.Fatalf("online payload = %v", m)
	}
	if on, mx := playersOf(t, m); on != 0 || mx != 2 {
		t.Fatalf("players = %d/%d", on, mx)
	}

	n.SetPlayers(2)
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "busy" {
		t.Fatalf("busy payload should send state=busy: %v", m)
	}
	if _, ok := m["note"]; ok {
		t.Fatalf("busy should not occupy note: %v", m)
	}
	if m["started_at"].(float64) != 1766300000 {
		t.Fatalf("busy should include started_at: %v", m)
	}
	if on, mx := playersOf(t, m); on != 2 || mx != 2 {
		t.Fatalf("busy players = %d/%d", on, mx)
	}
	if st := n.Status(); st.State != StateBusy || st.AutoState != StateBusy || st.Manual || st.PlayersOnline != 2 {
		t.Fatalf("status = %+v", st)
	}

	// 超过最大人数时按上限发送，避免接收端 400
	n.SetPlayers(5)
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "busy" {
		t.Fatalf("capped busy state = %v", m)
	}
	if _, ok := m["note"]; ok {
		t.Fatalf("capped busy should not occupy note: %v", m)
	}
	if on, mx := playersOf(t, m); on != 2 || mx != 2 {
		t.Fatalf("capped busy payload = %v", m)
	}

	n.SetPlayers(1)
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["state"] != "online" {
		t.Fatalf("back online payload = %v", m)
	}
	if _, ok := m["note"]; ok {
		t.Fatalf("note should be omitted when back online: %v", m)
	}
	if on, mx := playersOf(t, m); on != 1 || mx != 2 {
		t.Fatalf("players = %d/%d", on, mx)
	}
	if st := n.Status(); st.State != StateOnline || st.AutoState != StateOnline || st.PlayersOnline != 1 {
		t.Fatalf("status = %+v", st)
	}
}

func TestManualOverrideSurvivesAutoEvents(t *testing.T) {
	secretPath := writeSecret(t, "manual-secret")
	srv, ch := newTestServer(t, "manual-secret", 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath}, nil, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	waitCapture(t, ch, 2*time.Second)

	// 关闭自动模式：保持在线状态，但自动事件不再推送
	n.UpdateConfig(Config{Enabled: true, ManualMode: true, URL: srv.URL, SecretFile: secretPath})
	select {
	case extra := <-ch:
		t.Fatalf("unexpected push when switching to manual mode: %s", extra.body)
	case <-time.After(150 * time.Millisecond):
	}

	if err := n.SetManualState("maintenance", "维护"); err != nil {
		t.Fatal(err)
	}
	c := waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, c.body)["state"] != "maintenance" {
		t.Fatal("manual maintenance push missing")
	}

	// 手动状态期间，人数变化与隧道离线都不覆盖手动状态
	n.SetPlayers(4)
	n.SetOffline("服务端已关闭")
	st := n.Status()
	if st.State != StateMaintenance || !st.Manual || st.AutoState != StateOffline || st.PlayersOnline != 0 {
		t.Fatalf("status = %+v", st)
	}
	select {
	case extra := <-ch:
		t.Fatalf("unexpected auto push during manual state: %s", extra.body)
	case <-time.After(200 * time.Millisecond):
	}

	// 打开自动模式后推送当前自动状态（离线）
	n.UpdateConfig(Config{Enabled: true, ManualMode: false, URL: srv.URL, SecretFile: secretPath})
	c = waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if m["state"] != "offline" || m["note"] != "服务端已关闭" {
		t.Fatalf("resume auto offline payload = %v", m)
	}
}

func TestHeartbeatRepeatsAndStopsOffline(t *testing.T) {
	secretPath := writeSecret(t, "hb-secret")
	srv, ch := newTestServer(t, "hb-secret", 0)
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath}, nil, nil)
	defer n.Shutdown()
	n.mu.Lock()
	n.heartbeat = 80 * time.Millisecond
	n.mu.Unlock()

	n.SetOnline(1766300000)
	first := waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, first.body)["state"] != "online" {
		t.Fatal("first push not online")
	}
	second := waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, second.body)
	if m["state"] != "online" {
		t.Fatalf("heartbeat state = %v", m)
	}
	if _, ok := m["game"]; ok {
		t.Fatalf("empty game should be omitted: %v", m)
	}

	n.SetOffline("服务端已关闭")
	off := waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, off.body)["state"] != "offline" {
		t.Fatal("offline push missing")
	}
	select {
	case extra := <-ch:
		t.Fatalf("unexpected push after offline: %s", extra.body)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRetryAfterFailure(t *testing.T) {
	oldMin := minRetryDelay
	minRetryDelay = 60 * time.Millisecond
	defer func() { minRetryDelay = oldMin }()

	secretPath := writeSecret(t, "retry-secret")
	var mu sync.Mutex
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	var logs []string
	var logMu sync.Mutex
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath}, func(level, text string) {
		logMu.Lock()
		logs = append(logs, level+":"+text)
		logMu.Unlock()
	}, nil)
	defer n.Shutdown()

	n.SetOnline(1766300000)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := n.Status()
		if st.LastOK && st.State == "online" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := n.Status()
	if !st.LastOK || st.LastError != "" {
		t.Fatalf("should recover after retry: %+v", st)
	}
	mu.Lock()
	got := attempts
	mu.Unlock()
	if got < 2 {
		t.Fatalf("attempts = %d, want retry", got)
	}
	logMu.Lock()
	text := strings.Join(logs, "\n")
	logMu.Unlock()
	if !strings.Contains(text, "HTTP 401") || strings.Contains(text, "retry-secret") {
		t.Fatalf("unexpected logs: %s", text)
	}
}

func TestSecretErrorsAreSanitized(t *testing.T) {
	srv, _ := newTestServer(t, "x", 0)
	missing := filepath.Join(t.TempDir(), "missing.key")
	var logs []string
	var logMu sync.Mutex
	n := New(Config{Enabled: true, URL: srv.URL, SecretFile: missing}, func(level, text string) {
		logMu.Lock()
		logs = append(logs, text)
		logMu.Unlock()
	}, nil)
	defer n.Shutdown()
	n.SetOnline(1)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := n.Status(); st.LastError != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := n.Status()
	if st.LastError != "读取密钥失败" {
		t.Fatalf("lastError = %q", st.LastError)
	}
	logMu.Lock()
	text := strings.Join(logs, "\n")
	logMu.Unlock()
	if strings.Contains(text, missing) || strings.Contains(text, srv.URL) {
		t.Fatalf("logs leak path or url: %s", text)
	}
}

func TestDisabledAndIncompleteConfig(t *testing.T) {
	srv, ch := newTestServer(t, "x", 0)
	n := New(Config{Enabled: true, URL: "", SecretFile: ""}, nil, nil)
	defer n.Shutdown()
	st := n.Status()
	if st.Enabled || st.Configured {
		t.Fatalf("incomplete config should be inactive: %+v", st)
	}
	if err := n.SetManualState("maintenance", ""); err == nil {
		t.Fatal("expected error when not configured")
	}
	if err := n.SetManualState("online", ""); err == nil {
		t.Fatal("online should not be a manual state")
	}
	n.SetOnline(123)
	select {
	case c := <-ch:
		t.Fatalf("unexpected request: %s", c.body)
	case <-time.After(150 * time.Millisecond):
	}
	// 配置补全后，之前记录的在线状态会立即推送。
	secretPath := writeSecret(t, "x")
	n.UpdateConfig(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath})
	c := waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, c.body)["state"] != "online" {
		t.Fatal("expected online after enabling")
	}
	// 关闭时尽量补发 offline。
	n.UpdateConfig(Config{Enabled: false, URL: srv.URL, SecretFile: secretPath})
	c = waitCapture(t, ch, 2*time.Second)
	if decodeBody(t, c.body)["state"] != "offline" {
		t.Fatal("expected offline on disable")
	}
}

func TestConfiguredInfoFields(t *testing.T) {
	secretPath := writeSecret(t, "info-secret")
	srv, ch := newTestServer(t, "info-secret", 0)
	n := New(Config{
		Enabled:    true,
		URL:        srv.URL,
		SecretFile: secretPath,
		Game:       "Main",
		Version:    strings.Repeat("v", 50),
		PlayersMax: "abc",
	}, nil, nil)
	defer n.Shutdown()
	n.SetOnline(1766300000)
	c := waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if m["game"] != "main" {
		t.Fatalf("game should be lowercase: %v", m)
	}
	if len([]rune(m["version"].(string))) != 40 {
		t.Fatalf("version not truncated: %v", m["version"])
	}
	if on, mx := playersOf(t, m); on != 0 || mx != 0 {
		t.Fatalf("invalid max should be 0: %d/%d", on, mx)
	}

	n.UpdateConfig(Config{Enabled: true, URL: srv.URL, SecretFile: secretPath, Version: "1.21.x", PlayersMax: "20"})
	c = waitCapture(t, ch, 2*time.Second)
	m = decodeBody(t, c.body)
	if m["version"] != "1.21.x" {
		t.Fatalf("version = %v", m["version"])
	}
	if on, mx := playersOf(t, m); on != 0 || mx != 20 {
		t.Fatalf("players = %d/%d", on, mx)
	}
}

func TestNoteTruncatedAndClosedState(t *testing.T) {
	secretPath := writeSecret(t, "note-secret")
	srv, ch := newTestServer(t, "note-secret", 0)
	n := New(Config{Enabled: true, ManualMode: true, URL: srv.URL, SecretFile: secretPath, Game: "game-b"}, nil, nil)
	defer n.Shutdown()
	longNote := strings.Repeat("说", 240)
	if err := n.SetManualState("closed", longNote); err != nil {
		t.Fatal(err)
	}
	c := waitCapture(t, ch, 2*time.Second)
	m := decodeBody(t, c.body)
	if m["game"] != "game-b" || m["state"] != "closed" {
		t.Fatalf("payload = %v", m)
	}
	note := m["note"].(string)
	if len([]rune(note)) != 200 {
		t.Fatalf("note runes = %d, want 200", len([]rune(note)))
	}
	for _, bad := range []string{"started_at", "version"} {
		if _, ok := m[bad]; ok {
			t.Fatalf("unexpected field %s in %v", bad, m)
		}
	}
}

// TestPushLive 真实推送到本地/远端接收端（需显式提供地址、密钥文件与推送标识，避免普通测试访问网络）：
//
//	ZEROLSTUN_WEB_URL=<完整推送地址> \
//	ZEROLSTUN_WEB_SECRET_FILE=<本地密钥文件> ZEROLSTUN_WEB_GAME=<推送标识> \
//	go test ./internal/webnotify -run TestPushLive -v
func TestPushLive(t *testing.T) {
	endpoint := strings.TrimSpace(os.Getenv("ZEROLSTUN_WEB_URL"))
	secretFile := strings.TrimSpace(os.Getenv("ZEROLSTUN_WEB_SECRET_FILE"))
	if endpoint == "" || secretFile == "" {
		t.Skip("未设置 ZEROLSTUN_WEB_URL / ZEROLSTUN_WEB_SECRET_FILE，跳过真实推送测试")
	}
	game := strings.TrimSpace(os.Getenv("ZEROLSTUN_WEB_GAME"))
	n := New(Config{Enabled: true, URL: endpoint, SecretFile: secretFile, Game: game}, nil, nil)
	defer n.Shutdown()

	waitOK := func(label string, after int64) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			st := n.Status()
			if st.LastOK && st.LastError == "" && st.LastAt > after {
				t.Logf("%s 已接收：state=%s lastAt=%d", label, st.State, st.LastAt)
				return
			}
			if st.LastError != "" {
				t.Fatalf("%s 推送失败：%s", label, st.LastError)
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s 等待接收超时：%+v", label, n.Status())
	}

	n.SetOnline(time.Now().Unix())
	waitOK("online", 0)
	// 真实接收端应接受 member_ips（含 IPv4/IPv6 与 ::ffff 归一化）。
	beforeMembers := n.Status().LastAt
	n.SetPlayers(0, "8.8.4.4", "::ffff:1.1.1.1", "2001:4860:4860:0:0:0:0:8888", "8.8.4.4")
	waitOK("member_ips", beforeMembers)

	// 未知字段仍应被接收端以 400 拒绝，确认新增 member_ips 没有放宽校验。
	secret, err := readSecret(secretFile)
	if err != nil {
		t.Fatalf("读取密钥失败：%v", err)
	}
	bad := map[string]any{"state": "online", "unknown_field": 1}
	if game != "" {
		bad["game"] = game
	}
	badBody, _ := json.Marshal(bad)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(badBody)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(badBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Zerol-Source", "game")
	req.Header.Set("X-Zerol-Timestamp", ts)
	req.Header.Set("X-Zerol-Signature", hex.EncodeToString(mac.Sum(nil)))
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("未知字段请求发送失败：%v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("未知字段应返回 400，实际 %d", resp.StatusCode)
	}
	t.Logf("未知字段已按预期被拒绝：HTTP %d", resp.StatusCode)

	// 真实接收端应原生接受 busy（不写 note），并携带 started_at 与 players。
	n.UpdateConfig(Config{Enabled: true, URL: endpoint, SecretFile: secretFile, Game: game, PlayersMax: "1"})
	beforeBusy := n.Status().LastAt
	n.SetPlayers(1)
	busyOK := false
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		st := n.Status()
		if st.LastOK && st.LastError == "" && st.LastAt > beforeBusy && st.State == StateBusy {
			t.Logf("busy 已接收：state=%s lastAt=%d", st.State, st.LastAt)
			busyOK = true
			break
		}
		if st.LastError != "" {
			t.Fatalf("busy 推送失败：%s", st.LastError)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !busyOK {
		t.Fatalf("busy 等待接收超时：%+v", n.Status())
	}
	n.SetPlayers(0)
	before := n.Status().LastAt
	n.SetOffline("测试完成")
	waitOK("offline", before)
}

func TestNormalizeGame(t *testing.T) {
	cases := map[string]string{
		"Main":                  "main",
		"game-b":                "game-b",
		"-Bad_Game! 1":          "badgame1",
		"  My-Server  ":         "my-server",
		strings.Repeat("a", 40): strings.Repeat("a", 32),
	}
	for in, want := range cases {
		if got := normalizeGame(in); got != want {
			t.Fatalf("normalizeGame(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUpdateConfigValidatesURL(t *testing.T) {
	secretPath := writeSecret(t, "x")
	n := New(Config{Enabled: true, URL: "ftp://example.com/x", SecretFile: secretPath}, nil, nil)
	defer n.Shutdown()
	if st := n.Status(); st.Configured || st.Enabled {
		t.Fatalf("ftp url should not be configured: %+v", st)
	}
}
