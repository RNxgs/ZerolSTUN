package diagnostics

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/engine"
	"zerolstun_gui/internal/model"
)

func TestBuildDiagnosticsZip(t *testing.T) {
	dir := t.TempDir()
	logsDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logsDir, "zerolstun_test.log"), []byte("hello log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := config.Paths{
		Root:          dir,
		DataDir:       filepath.Join(dir, "ZerolSTUNData"),
		LogsDir:       logsDir,
		ConfigPath:    filepath.Join(dir, "zerolstun_config.jsonc"),
		BlacklistPath: filepath.Join(dir, "blacklist.json"),
		Kernel:        "zerolstun",
		ZerolstunExe:  filepath.Join(dir, "zerolstun.exe"),
	}
	cfg := config.Defaults()
	cfg.NotifyMailFrom = "user@qq.com"
	cfg.NotifyMailCode = "supersecret"
	cfg.NotifyMailTo = "friend@163.com"
	cfg.NotifyURL = "https://example.com/hook/abcdef"
	cfg.SRVToken = "cf-srv-secret"
	cfg.WebNotifyEnable = true
	cfg.WebNotifyURL = "https://example.com/api/ingest/v1/server"
	cfg.WebNotifySecret = "/secret/path/game.key"
	eng := engine.New(paths, cfg, nil)
	defer eng.Dispose()

	out := filepath.Join(dir, "diag.zip")
	res, err := Build(paths, cfg, eng, "4.6.0", out)
	if err != nil {
		t.Fatal(err)
	}
	if res["path"] != out {
		t.Fatalf("path = %v", res["path"])
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	var cfgText string
	for _, f := range zr.File {
		names[f.Name] = true
		if f.Name == "config_masked.json" {
			rc, _ := f.Open()
			buf := make([]byte, 64*1024)
			n, _ := rc.Read(buf)
			rc.Close()
			cfgText = string(buf[:n])
		}
	}
	for _, want := range []string{"summary.txt", "config_masked.json", "network.txt", "logs/zerolstun_test.log"} {
		if !names[want] {
			t.Errorf("zip missing %s", want)
		}
	}
	var masked map[string]any
	if err := json.Unmarshal([]byte(cfgText), &masked); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfgText, "supersecret") || strings.Contains(cfgText, "friend@163.com") || strings.Contains(cfgText, "cf-srv-secret") {
		t.Fatalf("config not masked: %s", cfgText)
	}
	if masked["notify_mail_code"] == "" || !strings.Contains(masked["notify_mail_to"].(string), "***@") {
		t.Fatalf("unexpected masked config: %v", masked)
	}
	if s, ok := masked["srv_token"].(string); !ok || !strings.HasPrefix(s, "••••") {
		t.Fatalf("srv_token not masked: %v", masked["srv_token"])
	}
	if strings.Contains(cfgText, "/secret/path/game.key") || masked["web_notify_secret_file"] != "••••" {
		t.Fatalf("web_notify_secret_file not masked: %s", cfgText)
	}
	_ = model.Config{}
}
