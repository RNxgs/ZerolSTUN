package zerolstun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/model"
)

// BuildMapArgs 按 docs/interface.md v1 契约构造 zerolstun map 参数。
func BuildMapArgs(c model.Config, targetPort int) []string {
	proto := "tcp"
	if c.UDP {
		proto = "udp"
	}
	args := []string{"map", "--proto", proto}
	if c.BindIP != "" && c.BindIP != "0.0.0.0" {
		args = append(args, "--bind-ip", c.BindIP)
	}
	bindPort := strings.TrimSpace(c.BindPort)
	if bindPort != "" && bindPort != "0" {
		args = append(args, "--bind-port", bindPort)
	}
	if c.Mode == "test" {
		args = append(args, "--mode", "test")
	} else if c.Method == "none" {
		args = append(args, "--no-forward")
	} else {
		targetIP := c.TargetIP
		if targetIP == "" {
			targetIP = "127.0.0.1"
		}
		args = append(args, "--target", fmt.Sprintf("%s:%d", targetIP, targetPort))
	}
	if stun := config.SplitList(c.Stun); len(stun) > 0 {
		args = append(args, "--stun", strings.Join(stun, ","))
	}
	if ka := strings.TrimSpace(c.Keepalive); ka != "" {
		args = append(args, "--keepalive", ka)
	}
	interval := strings.TrimSpace(c.Interval)
	if interval == "" {
		interval = "15"
	}
	args = append(args, "--interval", interval)
	if c.UPnP {
		args = append(args, "--upnp", "auto")
	} else {
		args = append(args, "--upnp", "off")
	}
	args = append(args, "--quit-on-change="+boolText(c.QuitOnChange))
	args = append(args, "--retry="+boolText(c.Retry))
	args = append(args, "--verbose="+boolText(c.Verbose))
	return args
}

func boolText(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// ParseLine 解析一行 stdout JSON；空行/非法 JSON 返回错误。
func ParseLine(line string) (map[string]any, error) {
	text := strings.TrimSpace(line)
	if text == "" {
		return nil, errors.New("空行")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.UseNumber()
	var value map[string]any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, errors.New("不是 JSON 对象")
	}
	return value, nil
}

func Str(ev map[string]any, key string) string {
	if v, ok := ev[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func Int(ev map[string]any, key string) int {
	if v, ok := ev[key]; ok {
		switch x := v.(type) {
		case json.Number:
			if n, err := x.Int64(); err == nil {
				return int(n)
			}
			if f, err := x.Float64(); err == nil {
				return int(f)
			}
		case float64:
			return int(x)
		case int:
			return x
		case int64:
			return int(x)
		case string:
			if n, err := strconv.Atoi(x); err == nil {
				return n
			}
		}
	}
	return 0
}

func Int64(ev map[string]any, key string) int64 {
	if v, ok := ev[key]; ok {
		switch x := v.(type) {
		case json.Number:
			if n, err := x.Int64(); err == nil {
				return n
			}
			if f, err := x.Float64(); err == nil {
				return int64(f)
			}
		case float64:
			return int64(x)
		case int:
			return int64(x)
		case int64:
			return x
		}
	}
	return 0
}

func FloatPtr(ev map[string]any, key string) *float64 {
	v, ok := ev[key]
	if !ok || v == nil {
		return nil
	}
	var f float64
	switch x := v.(type) {
	case json.Number:
		n, err := x.Float64()
		if err != nil {
			return nil
		}
		f = n
	case float64:
		f = x
	case int:
		f = float64(x)
	case string:
		n, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return nil
		}
		f = n
	default:
		return nil
	}
	return &f
}

func Bool(ev map[string]any, key string) bool {
	if v, ok := ev[key]; ok {
		switch x := v.(type) {
		case bool:
			return x
		case string:
			return strings.EqualFold(x, "true")
		}
	}
	return false
}

func StatLine(ev map[string]any) string {
	pick := func(key string) int64 {
		return Int64(ev, key)
	}
	return fmt.Sprintf("[STAT] tcp=%d tcp_max=%d udp=%d udp_max=%d rx=%d tx=%d drop=%d beat=%d",
		pick("tcp"), pick("tcp_max"), pick("udp"), pick("udp_max"),
		pick("rx"), pick("tx"), pick("drop"), pick("beat"))
}

var probeStateText = map[string]string{"open": "可连接", "closed": "未开放", "unknown": "未确认"}

func ProbeText(ev map[string]any) string {
	side := "公网"
	if Str(ev, "side") == "lan" {
		side = "内网"
	}
	state := probeStateText[Str(ev, "state")]
	if state == "" {
		state = Str(ev, "state")
	}
	if state == "" {
		state = "未知"
	}
	return fmt.Sprintf("%s端口 %s：%s", side, Str(ev, "addr"), state)
}

func UpnpText(ev map[string]any) (string, string) {
	state := Str(ev, "state")
	detail := Str(ev, "detail")
	if detail == "" {
		detail = "UPnP " + state
	}
	level := "ok"
	if state == "failed" {
		level = "warn"
	} else if state == "disabled" || state == "deleted" {
		level = "muted"
	}
	return level, "[UPnP] " + detail
}

func ErrorText(ev map[string]any) (string, string) {
	level := "warn"
	if Str(ev, "level") == "error" || Bool(ev, "fatal") {
		level = "error"
	}
	text := Str(ev, "message")
	if text == "" {
		text = Str(ev, "code")
	}
	if text == "" {
		text = "内核错误"
	}
	return level, text
}

func StateText(ev map[string]any) string {
	text := "状态：" + Str(ev, "state")
	if detail := Str(ev, "detail"); detail != "" {
		text += " · " + detail
	}
	return text
}

var natDetails = map[string][2]string{
	"NAT1": {"UDP 全锥形（NAT1）", "入站放行，最理想。但实测即使 NAT1，路由的 DMZ 与 UPnP 都关着时打洞仍会失败——两者至少开一个。"},
	"NAT2": {"UDP 地址受限（NAT2）", "朋友的直连会被拦截；DMZ 与 UPnP 至少开一个兜底。"},
	"NAT3": {"UDP 端口受限（NAT3）", "UDP 游戏直连打洞会失败；TCP 游戏多数可用。DMZ 与 UPnP 至少开一个。"},
	"NAT4": {"UDP 对称型（NAT4）", "STUN 打洞不可用，必须靠 DMZ 或 UPnP 之一。"},
}

type natProbeOutput struct {
	Type    string `json:"type"`
	Code    int    `json:"code"`
	Servers int    `json:"servers"`
	Probes  []struct {
		Server     string `json:"server"`
		Type       string `json:"type"`
		Ok         *bool  `json:"ok"`
		Error      string `json:"error"`
		DurationMS int64  `json:"duration_ms"`
	} `json:"probes"`
	DurationMS int64 `json:"duration_ms"`
}

// RunNatProbe 调用 `zerolstun natprobe --json` 并映射成界面用的 NatReport。
func RunNatProbe(exePath string, servers string, perProbeMS, timeoutSec int, log func(string)) (model.NatReport, error) {
	if perProbeMS <= 0 {
		perProbeMS = 1500
	}
	if timeoutSec <= 0 {
		timeoutSec = 15
	}
	args := []string{"natprobe", "--json"}
	if strings.TrimSpace(servers) != "" {
		args = append(args, "--servers", servers)
	}
	args = append(args, "--per-probe-ms", strconv.Itoa(perProbeMS))
	args = append(args, "--timeout-sec", strconv.Itoa(timeoutSec))
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec+5)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exePath, args...)
	hideWindow(cmd) // 不弹出控制台黑框
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return model.NatReport{}, fmt.Errorf("ZerolSTUN natprobe 失败：%v", err)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if errors.Is(err, exec.ErrNotFound) || strings.Contains(strings.ToLower(msg), "not found") {
			return model.NatReport{}, fmt.Errorf("找不到 ZerolSTUN 内核：%s", exePath)
		}
		if strings.TrimSpace(stdout.String()) == "" {
			return model.NatReport{}, fmt.Errorf("ZerolSTUN natprobe 失败：%s", msg)
		}
	}
	text := strings.TrimSpace(stdout.String())
	if text == "" {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "没有输出"
		}
		return model.NatReport{}, fmt.Errorf("ZerolSTUN natprobe 失败：%s", msg)
	}
	var out natProbeOutput
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return model.NatReport{}, fmt.Errorf("ZerolSTUN natprobe 输出无法解析：%v", err)
	}
	var verdict *string
	if _, ok := natDetails[out.Type]; ok {
		v := out.Type
		verdict = &v
	}
	probes := make([]model.NatProbe, 0, len(out.Probes))
	for _, p := range out.Probes {
		ok := false
		if p.Ok != nil {
			ok = *p.Ok
		} else {
			_, validType := natDetails[p.Type]
			ok = p.Error == "" && validType
		}
		result := ""
		if ok {
			result = p.Type
			if result == "" {
				result = "NAT未知"
			}
		} else {
			result = p.Error
			if result == "" {
				result = p.Type
			}
			if result == "" {
				result = "检测失败"
			}
		}
		probes = append(probes, model.NatProbe{Server: p.Server, Result: result, Ok: ok})
		if log != nil {
			log(fmt.Sprintf("· %s → %s", p.Server, result))
		}
	}
	report := model.NatReport{
		Running: false,
		Done:    true,
		Verdict: verdict,
		Title:   "无法得出结论",
		Detail:  "各服务器结论不一致或都不可用，请稍后重试。",
		Probes:  probes,
	}
	if verdict != nil {
		detail := natDetails[*verdict]
		report.Title = detail[0]
		report.Detail = detail[1]
	}
	return report, nil
}
