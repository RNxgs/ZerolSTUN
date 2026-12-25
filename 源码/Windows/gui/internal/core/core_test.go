package core

import (
	"path/filepath"
	"testing"
	"time"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/model"
)

func TestSRVTargetVerdict(t *testing.T) {
	cases := []struct {
		resolved string
		target   string
		want     string
	}{
		{"203.0.113.65", "203.0.113.65", "ok"},
		{"203.0.113.65", "", "ok"},
		{"203.0.113.66", "203.0.113.65", "stale"},
		{"", "203.0.113.65", "error"},
	}
	for _, c := range cases {
		if got := srvTargetVerdict(c.resolved, c.target); got != c.want {
			t.Errorf("srvTargetVerdict(%q, %q) = %q, want %q", c.resolved, c.target, got, c.want)
		}
	}
}

func TestWebNotifyFollowsEngineEvents(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{
		Root:          dir,
		DataDir:       filepath.Join(dir, "ZerolSTUNData"),
		LogsDir:       filepath.Join(dir, "logs"),
		ConfigPath:    filepath.Join(dir, "zerolstun_config.jsonc"),
		BlacklistPath: filepath.Join(dir, "blacklist.json"),
		Kernel:        "zerolstun",
		ZerolstunExe:  filepath.Join(dir, "zerolstun.exe"),
	}
	cfg := config.Defaults()
	if err := config.SaveConfig(paths.ConfigPath, cfg); err != nil {
		t.Fatal(err)
	}
	c := New(paths, "test")
	defer c.Shutdown()

	waitState := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if got := c.webNotify.Status().State; got == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("state = %q, want %q", c.webNotify.Status().State, want)
	}

	c.onEngineEvent("addrs-complete", []model.AddrPair{{Port: 25565, Public: "203.0.113.1:12345"}})
	waitState("online")

	c.onEngineEvent("status", map[string]any{"runState": "stopping"})
	waitState("offline")

	snap := c.Snapshot()
	if snap.WebNotify.State != "offline" || snap.WebNotify.Enabled {
		t.Fatalf("snapshot webNotify = %+v", snap.WebNotify)
	}
}

func TestWebNotifyPlayerCountFilters(t *testing.T) {
	dir := t.TempDir()
	paths := config.Paths{
		Root:          dir,
		DataDir:       filepath.Join(dir, "ZerolSTUNData"),
		LogsDir:       filepath.Join(dir, "logs"),
		ConfigPath:    filepath.Join(dir, "zerolstun_config.jsonc"),
		BlacklistPath: filepath.Join(dir, "blacklist.json"),
		Kernel:        "zerolstun",
		ZerolstunExe:  filepath.Join(dir, "zerolstun.exe"),
	}
	cfg := config.Defaults()
	if err := config.SaveConfig(paths.ConfigPath, cfg); err != nil {
		t.Fatal(err)
	}
	c := New(paths, "test")
	defer c.Shutdown()

	c.updateOwnPublicIPs([]model.AddrPair{{Port: 25565, Public: "1.2.3.4:12345"}})
	c.webFilterMu.Lock()
	c.probeIPs = map[string]bool{"104.21.54.91": true, "87.98.162.88": true}
	c.webFilterMu.Unlock()

	players := []model.Player{
		{IP: "1.2.3.4"},               // 本机公网 IP（回连/自探测）——排除
		{IP: "104.21.54.91"},          // 外部端口检测服务 IP——排除
		{IP: "87.98.162.88"},          // 外部端口检测服务 IP——排除
		{IP: "192.168.1.10"},          // 内网——排除
		{IP: "100.64.1.2"},            // 运营商 CGNAT——排除
		{IP: "127.0.0.1"},             // 回环——排除
		{IP: "169.254.1.1"},           // 链路本地——排除
		{IP: "8.8.4.4"},               // 真实玩家
		{IP: "1.1.1.1"},               // 真实玩家
		{IP: "2001:4860:4860::8888"},  // 真实 IPv6 玩家
		{IP: "8.8.8.8", Direct: true}, // 内网直连——排除
		{IP: "9.9.9.9", Proto: "lan"}, // LAN 直连——排除
	}
	if got := c.countGamePlayers(players); got != 3 {
		t.Fatalf("countGamePlayers = %d, want 3", got)
	}
	count, members := c.collectGamePlayers(players)
	if count != 3 {
		t.Fatalf("collectGamePlayers count = %d, want 3", count)
	}
	wantMembers := map[string]bool{"8.8.4.4": true, "1.1.1.1": true, "2001:4860:4860::8888": true}
	if len(members) != len(wantMembers) {
		t.Fatalf("collectGamePlayers members = %v, want %v", members, wantMembers)
	}
	for _, ip := range members {
		if !wantMembers[ip] {
			t.Fatalf("unexpected member IP %q in %v", ip, members)
		}
	}

	c.onEngineEvent("players", players)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if c.webNotify.Status().PlayersOnline == 3 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("notifier players = %d, want 3", c.webNotify.Status().PlayersOnline)
}
