package zerolstun

import (
	"reflect"
	"strings"
	"testing"

	"zerolstun_gui/internal/model"
)

func TestBuildMapArgs(t *testing.T) {
	cfg := model.Config{
		Mode: "forward", TargetIP: "127.0.0.1", TargetPort: "2456,2457",
		BindIP: "0.0.0.0", BindPort: "0", Interval: "15",
		UPnP: true, Retry: true, QuitOnChange: false, Verbose: false,
	}
	args := BuildMapArgs(cfg, 2456)
	want := []string{
		"map", "--proto", "tcp", "--target", "127.0.0.1:2456",
		"--interval", "15", "--upnp", "auto",
		"--quit-on-change=false", "--retry=true", "--verbose=false",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}

	cfg.UDP = true
	cfg.BindIP = "192.168.1.2"
	cfg.BindPort = "9000"
	cfg.Stun = "stun.a:3478, stun.b"
	cfg.Keepalive = "www.baidu.com:80"
	cfg.UPnP = false
	args = BuildMapArgs(cfg, 7777)
	joined := strings.Join(args, " ")
	for _, part := range []string{"--proto udp", "--bind-ip 192.168.1.2", "--bind-port 9000", "--target 127.0.0.1:7777", "--stun stun.a:3478,stun.b", "--keepalive www.baidu.com:80", "--upnp off"} {
		if !strings.Contains(joined, part) {
			t.Errorf("args missing %q: %s", part, joined)
		}
	}
}

func TestParseLineAndTranslations(t *testing.T) {
	ev, err := ParseLine(`{"v":1,"type":"stat","tcp":1,"tcp_max":256,"udp":0,"udp_max":256,"rx":123,"tx":456,"drop":0,"beat":7}`)
	if err != nil {
		t.Fatal(err)
	}
	line := StatLine(ev)
	if !strings.Contains(line, "tcp=1") || !strings.Contains(line, "rx=123") || !strings.Contains(line, "beat=7") {
		t.Fatalf("stat line = %s", line)
	}
	if _, err := ParseLine("not json"); err == nil {
		t.Fatal("expected parse error")
	}
	if _, err := ParseLine("[1,2]"); err == nil {
		t.Fatal("expected object error")
	}

	level, text := ErrorText(map[string]any{"level": "warn", "code": "upnp_failed", "message": "UPnP 失败"})
	if level != "warn" || text != "UPnP 失败" {
		t.Fatalf("error text = %s %s", level, text)
	}
	level, text = UpnpText(map[string]any{"state": "failed", "detail": "未找到路由器"})
	if level != "warn" || text != "[UPnP] 未找到路由器" {
		t.Fatalf("upnp text = %s %s", level, text)
	}
	if got := ProbeText(map[string]any{"side": "wan", "addr": "1.2.3.4:5", "state": "closed"}); got != "公网端口 1.2.3.4:5：未开放" {
		t.Fatalf("probe text = %s", got)
	}
}
