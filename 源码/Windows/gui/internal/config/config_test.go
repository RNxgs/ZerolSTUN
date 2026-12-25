package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultsWebNotifyEnabled(t *testing.T) {
	cfg := Defaults()
	if !cfg.WebNotifyEnable || !cfg.WebNotifyAutoMode {
		t.Fatal("web notify should be enabled in auto mode by default")
	}
	if cfg.WebNotifyURL != "" || cfg.WebNotifySecret != "" || cfg.WebNotifyGame != "" ||
		cfg.WebNotifyVersion != "" || cfg.WebNotifyMax != "" {
		t.Fatalf("web notify defaults should not embed address/path/info: %+v", cfg)
	}
}

func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", filepath.Join(dir, "secret.key"))
	file := filepath.Join(dir, "zerolstun_config.jsonc")
	content := `// 注释
{
  "mode": "forward",
  "target_port": "2456,2457",
  "udp": "true",
  "upnp": true,
  "interval": "5",
  "notify_kind": "QQ 邮箱",
  "notify_mail_to": "a@qq.com, b@163.com",
  "domain": "Play.Example.com",
  "srv_domain": "MC.Example.com",
  "srv_service": "_ts3",
  "srv_proto": "_udp",
  "srv_enable": true,
  "srv_token": "cf-secret-token",
  "srv_port": "25566",
  "web_notify_enable": true,
  "web_notify_auto_mode": false,
  "web_notify_url": "https://example.com/api/ingest/v1/server",
  "web_notify_secret_file": "/local/secret/game.key",
  "web_notify_game": "main",
  "web_notify_version": "1.21.x",
  "web_notify_players_max": "20",
  "custom_unknown": {"x": 1}
}
`
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, warnings := LoadConfig(file)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if !cfg.UDP || !cfg.UPnP || cfg.Interval != "5" || cfg.TargetPort != "2456,2457" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	if cfg.NotifyKind != "qqmail" {
		t.Fatalf("notify kind = %s", cfg.NotifyKind)
	}
	if !cfg.SRVEnable || cfg.SRVToken != "cf-secret-token" || cfg.SRVPort != "25566" || cfg.Domain != "Play.Example.com" ||
		cfg.SRVDomain != "MC.Example.com" || cfg.SRVService != "_ts3" || cfg.SRVProto != "_udp" {
		t.Fatalf("unexpected srv cfg: %+v", cfg)
	}
	if !cfg.WebNotifyEnable || cfg.WebNotifyAutoMode || cfg.WebNotifyURL != "https://example.com/api/ingest/v1/server" ||
		cfg.WebNotifySecret != "/local/secret/game.key" || cfg.WebNotifyGame != "main" ||
		cfg.WebNotifyVersion != "1.21.x" || cfg.WebNotifyMax != "20" {
		t.Fatalf("unexpected web notify cfg: %+v", cfg)
	}
	if _, ok := cfg.Extra["custom_unknown"]; !ok {
		t.Fatal("unknown key not preserved")
	}
	cfg.NotifyMailTo = "a@qq.com"
	if err := SaveConfig(file, cfg); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	text := string(raw)
	if !strings.Contains(text, `"notify_kind": "QQ 邮箱"`) {
		t.Fatalf("notify_kind label not written: %s", text)
	}
	if !strings.Contains(text, `"custom_unknown"`) {
		t.Fatalf("unknown key lost on save: %s", text)
	}
	if strings.Contains(text, "cf-secret-token") {
		t.Fatalf("secret written in plaintext: %s", text)
	}
	if !strings.Contains(text, `"srv_token": "enc:v1:`) {
		t.Fatalf("secret not encrypted on save: %s", text)
	}
	again, _ := LoadConfig(file)
	if again.TargetPort != "2456,2457" || !again.UDP || again.NotifyKind != "qqmail" ||
		!again.SRVEnable || again.SRVToken != "cf-secret-token" || again.SRVPort != "25566" || again.Domain != "Play.Example.com" ||
		again.SRVDomain != "MC.Example.com" || again.SRVService != "_ts3" || again.SRVProto != "_udp" ||
		!again.WebNotifyEnable || again.WebNotifyAutoMode || again.WebNotifyURL != "https://example.com/api/ingest/v1/server" ||
		again.WebNotifySecret != "/local/secret/game.key" || again.WebNotifyGame != "main" ||
		again.WebNotifyVersion != "1.21.x" || again.WebNotifyMax != "20" {
		t.Fatalf("reload mismatch: %+v", again)
	}
}

func TestSecretDecryptFailureWarnsAndClears(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "zerolstun_config.jsonc")
	content := `{
  "mode": "forward",
  "srv_token": "enc:v1:AAAA",
  "notify_mail_profiles": "enc:v1:AAAA"
}
`
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, warnings := LoadConfig(file)
	if len(warnings) < 2 {
		t.Fatalf("expected decrypt warnings, got %v", warnings)
	}
	if cfg.SRVToken != "" {
		t.Fatalf("failed decrypt should clear token, got %q", cfg.SRVToken)
	}
	if cfg.NotifyMailProfiles != "{}" {
		t.Fatalf("failed decrypt profiles = %q", cfg.NotifyMailProfiles)
	}
}

func TestResolvePathsMigratesLegacyConfigAndDataDir(t *testing.T) {
	dir := t.TempDir()
	oldCfg := filepath.Join(dir, "natter_gui_config.jsonc")
	if err := os.WriteFile(oldCfg, []byte(`{"mode":"forward"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldData := filepath.Join(dir, "NatterData")
	if err := os.MkdirAll(oldData, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldData, "ip2region_v4.xdb"), []byte("db"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZEROLSTUN_APP_ROOT", dir)
	paths := ResolvePaths()
	if paths.ConfigPath != filepath.Join(dir, "zerolstun_config.jsonc") {
		t.Fatalf("ConfigPath = %q", paths.ConfigPath)
	}
	if _, err := os.Stat(paths.ConfigPath); err != nil {
		t.Fatalf("migrated config missing: %v", err)
	}
	if _, err := os.Stat(oldCfg); !os.IsNotExist(err) {
		t.Fatalf("legacy config should be moved away, stat err = %v", err)
	}
	if paths.DataDir != filepath.Join(dir, "ZerolSTUNData") {
		t.Fatalf("DataDir = %q", paths.DataDir)
	}
	if _, err := os.Stat(filepath.Join(paths.DataDir, "ip2region_v4.xdb")); err != nil {
		t.Fatalf("migrated data missing: %v", err)
	}
	if _, err := os.Stat(oldData); !os.IsNotExist(err) {
		t.Fatalf("legacy data dir should be moved away, stat err = %v", err)
	}
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"http://Example.COM:8080/path": "example.com",
		"user@Foo.Bar.":                "foo.bar",
		" Example.COM ":                "example.com",
	}
	for in, want := range cases {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolvePathsKernelName(t *testing.T) {
	dir := t.TempDir()
	name := "zerolstun"
	if runtime.GOOS == "windows" {
		name = "zerolstun.exe"
	}
	if err := os.MkdirAll(filepath.Join(dir, "core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "core", name), []byte("kernel"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZEROLSTUN_APP_ROOT", dir)
	t.Setenv("ZEROLSTUN_EXE", "")
	paths := ResolvePaths()
	if want := filepath.Join(dir, "core", name); paths.ZerolstunExe != want {
		t.Fatalf("ZerolstunExe = %q, want %q", paths.ZerolstunExe, want)
	}
}

func TestRecipients(t *testing.T) {
	cfg := Defaults()
	cfg.NotifyMailTo = "a@qq.com, b@163.com, A@qq.com"
	cfg.NotifyMailDisabled = "b@163.com"
	cfg.NotifyMailNotes = `{"a@qq.com":"自己"}`
	list := RecipientsFromConfig(cfg)
	if len(list) != 2 || list[0].Email != "a@qq.com" || !list[0].Enabled || list[0].Note != "自己" || list[1].Enabled {
		t.Fatalf("recipients = %+v", list)
	}
}
