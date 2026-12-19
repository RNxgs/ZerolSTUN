package notify

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/model"
)

const pushplusURL = "https://www.pushplus.plus/send"

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type mailTheme struct {
	ink, panel, line, title, text, muted, link, legal, warn string
	sans, kai, mono                                         string
}

var mail = mailTheme{
	ink: "#171a21", panel: "#1b2029", line: "#2b313b", title: "#ffffff",
	text: "#bcc3cc", muted: "#7c848f", link: "#6ca8ff", legal: "#4a5262",
	warn: "#e0b040",
	sans: "'Bahnschrift','KaiTi','楷体','Microsoft YaHei',sans-serif",
	kai:  "'Bahnschrift','KaiTi','楷体',serif",
	mono: "'Bahnschrift','KaiTi','楷体',monospace",
}

func esc(text string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(text)
}

func masks(value string) string {
	if value == "" {
		return "（空）"
	}
	runes := []rune(value)
	if len(runes) <= 4 {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-4:])
}

func smtpFor(from, kind string) string {
	domain := ""
	if parts := strings.SplitN(from, "@", 2); len(parts) == 2 {
		domain = strings.ToLower(parts[1])
	}
	switch domain {
	case "qq.com", "foxmail.com", "vip.qq.com":
		return "smtp.qq.com"
	case "163.com":
		return "smtp.163.com"
	case "126.com":
		return "smtp.126.com"
	case "yeah.net":
		return "smtp.yeah.net"
	case "188.com":
		return "smtp.188.com"
	}
	if kind == "mail163" {
		return "smtp.163.com"
	}
	return "smtp.qq.com"
}

type smtpConfig struct {
	host   string
	port   int
	secure bool
}

func smtpSettings(from, kind string) smtpConfig {
	host := smtpFor(from, kind)
	key := "ZEROLSTUN_QQ_SMTP"
	if strings.Contains(host, "163") {
		key = "ZEROLSTUN_163_SMTP"
	} else if strings.Contains(host, "126") {
		key = "ZEROLSTUN_126_SMTP"
	}
	port := 465
	if v := os.Getenv(key + "_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			port = n
		}
	}
	secure := os.Getenv(key+"_SSL") != "0"
	if v := os.Getenv(key + "_HOST"); v != "" {
		host = v
	}
	return smtpConfig{host: host, port: port, secure: secure}
}

func brandName(cfg model.Config) string {
	name := strings.TrimSpace(cfg.NotifyBrandName)
	if name == "" {
		return "ZEROLSTUN"
	}
	return name
}

func brandIcon(cfg model.Config, paths config.Paths) string {
	raw := strings.TrimSpace(cfg.NotifyBrandIcon)
	file := filepath.Join(paths.DataDir, "brand_icon.png")
	if raw != "" {
		if filepath.IsAbs(raw) {
			file = raw
		} else {
			file = filepath.Join(paths.DataDir, raw)
		}
	}
	if st, err := os.Stat(file); err == nil && !st.IsDir() && st.Size() <= 2*1024*1024 {
		return file
	}
	return ""
}

func splitPublic(addr string) (string, string) {
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return addr, ""
	}
	return addr[:idx], addr[idx+1:]
}

func publicPort(addr string) int {
	_, p := splitPublic(addr)
	n, _ := strconv.Atoi(p)
	return n
}

func mailServerCard(addrs []model.AddrPair, game, warning string, missing []int, ipHint string) string {
	ordered := make([]model.AddrPair, len(addrs))
	copy(ordered, addrs)
	sort.SliceStable(ordered, func(i, j int) bool {
		pi, pj := publicPort(ordered[i].Public), publicPort(ordered[j].Public)
		if pi != pj {
			return pi < pj
		}
		return ordered[i].Public < ordered[j].Public
	})
	var addrHTML strings.Builder
	for index, item := range ordered {
		host, port := splitPublic(item.Public)
		padding := 0
		if index > 0 {
			padding = 2
		}
		addrHTML.WriteString(fmt.Sprintf(
			`<div style="font-family:%s;font-size:22px;font-weight:700;line-height:1.5;color:#ffffff;padding-top:%dpx;text-align:center;">%s<span style="color:%s;">:%s</span></div>`,
			mail.mono, padding, esc(host), mail.link, esc(port)))
	}
	gameHTML := ""
	if game != "" {
		gameHTML = fmt.Sprintf(`<div style="font-family:%s;font-size:15px;font-weight:700;color:#ffffff;line-height:1.5;padding-top:6px;text-align:center;">%s</div>`, mail.sans, esc(game))
	}
	addrPad := 6
	if game != "" {
		addrPad = 8
	}
	panel := fmt.Sprintf(
		`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="border-collapse:separate;background:%s;border:1px solid %s;border-radius:4px;"><tr><td style="padding:15px 18px 16px;"><div style="font-family:%s;font-size:10px;font-weight:700;letter-spacing:2.2px;color:%s;text-align:center;">SERVER OPEN</div>%s<div style="padding-top:%dpx;text-align:center;">%s</div></td></tr></table>`,
		mail.panel, mail.line, mail.mono, mail.muted, gameHTML, addrPad, addrHTML.String())
	var extra strings.Builder
	if len(missing) > 0 {
		parts := make([]string, len(missing))
		for i, p := range missing {
			parts[i] = strconv.Itoa(p)
		}
		extra.WriteString(fmt.Sprintf(`<div style="margin-top:10px;font-family:%s;font-size:11.5px;line-height:1.75;text-align:center;color:%s;">未就绪端口：%s（可能仍在打洞）</div>`, mail.sans, mail.warn, esc(strings.Join(parts, "、"))))
	}
	if ipHint != "" {
		extra.WriteString(fmt.Sprintf(`<div style="margin-top:8px;font-family:%s;font-size:11.5px;line-height:1.75;text-align:center;color:%s;">域名还没解析过来时，直接用 IP：%s</div>`, mail.sans, mail.warn, esc(ipHint)))
	}
	if warning != "" {
		extra.WriteString(fmt.Sprintf(`<div style="margin-top:12px;font-family:%s;font-size:11px;line-height:1.75;text-align:center;color:%s;">%s</div>`, mail.sans, mail.muted, esc(warning)))
	}
	return panel + extra.String()
}

func trimBrandName(name string) string {
	trimmed := strings.TrimRight(name, ".．。 \t\r\n")
	if trimmed == "" {
		return name
	}
	return trimmed
}

func mailFooter(cfg model.Config, hasIcon bool) string {
	name := trimBrandName(brandName(cfg))
	now := time.Now()
	stamp := fmt.Sprintf("%d.%02d.%02d  %02d:%02d", now.Year(), int(now.Month()), now.Day(), now.Hour(), now.Minute())
	size := 40
	initial := "N"
	if runes := []rune(name); len(runes) > 0 {
		initial = strings.ToUpper(string(runes[0]))
	}
	mark := ""
	if hasIcon {
		mark = fmt.Sprintf(`<td valign="middle"><img src="cid:zerolstun-brand" width="%d" height="%d" alt="%s" style="display:block;width:%dpx;height:%dpx;border:0;border-radius:11px;"></td><td width="12" style="width:12px;"></td>`, size, size, esc(name), size, size)
	} else {
		mark = fmt.Sprintf(`<td valign="middle"><table role="presentation" cellpadding="0" cellspacing="0" border="0"><tr><td width="%d" height="%d" align="center" valign="middle" style="width:%dpx;height:%dpx;background:#0b5cff;border-radius:11px;color:#ffffff;font-size:17px;font-weight:700;line-height:%dpx;">%s</td></tr></table></td><td width="12" style="width:12px;"></td>`, size, size, size, size, size, esc(initial))
	}
	return fmt.Sprintf(`<table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" style="width:100%%;max-width:600px;border-collapse:collapse;background:#ffffff;"><tr><td style="padding:24px 30px 0;text-align:center;font-family:%s;font-size:12.5px;line-height:1.9;color:%s;">若这封邮件并非寄给您，直接删除即可。</td></tr><tr><td align="center" style="padding:20px 30px 32px;"><table role="presentation" cellpadding="0" cellspacing="0" border="0" align="center" style="border-collapse:collapse;margin:0 auto;"><tr>%s<td valign="middle" style="font-family:%s;font-size:15.5px;font-weight:700;color:#20242c;letter-spacing:.5px;">%s</td></tr></table><div style="margin-top:7px;font-family:%s;font-size:12.5px;color:#8a909b;letter-spacing:.3px;">%s</div></td></tr></table>`,
		mail.sans, mail.legal, mark, mail.kai, esc(name), mail.kai, esc(stamp))
}

type mailHTMLOpts struct {
	Config     model.Config
	Addrs      []model.AddrPair
	Missing    []int
	Test       bool
	IPHint     string
	WithDomain bool
	Game       string
	HasIcon    bool
}

func BuildMailHTML(opts mailHTMLOpts) string {
	cfg := opts.Config
	gameName := ""
	if !opts.Test {
		gameName = strings.TrimSpace(opts.Game)
		if gameName == "" {
			gameName = strings.TrimSpace(cfg.CustomGame)
		}
	}
	title := "服务器已开服"
	if opts.Test {
		title = "通知配置测试"
	}
	warning := ""
	if !opts.Test {
		if opts.WithDomain {
			warning = "域名固定不变，只有端口会变，以最新消息为准。"
		} else {
			warning = "地址可能变化，来之前问一句，以最新消息为准。"
		}
	}
	body := "你好，{{RECIPIENT}}"
	if opts.Test {
		body = "如果你收到这封，说明邮箱配置可以用。"
	}
	var rows strings.Builder
	rows.WriteString(`<tr><td style="height:34px;line-height:34px;font-size:0;">&nbsp;</td></tr>`)
	rows.WriteString(fmt.Sprintf(`<tr><td style="padding:26px 30px 0;font-family:%s;font-size:23px;line-height:1.5;font-weight:700;letter-spacing:.2px;text-align:center;color:%s;">%s</td></tr>`, mail.sans, mail.title, esc(title)))
	rows.WriteString(fmt.Sprintf(`<tr><td style="padding:18px 30px 0;font-family:%s;font-size:15.5px;line-height:1.95;color:%s;text-align:center;">%s</td></tr>`, mail.sans, mail.text, esc(body)))
	if !opts.Test {
		rows.WriteString(`<tr><td style="padding:24px 30px 0;">`)
		rows.WriteString(mailServerCard(opts.Addrs, gameName, warning, opts.Missing, opts.IPHint))
		rows.WriteString(`</td></tr>`)
	}
	rows.WriteString(`<tr><td style="padding:0 0 40px;"></td></tr>`)
	card := fmt.Sprintf(`<table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" style="width:100%%;max-width:600px;border-collapse:collapse;background:%s;">%s</table>`, mail.ink, rows.String())
	return fmt.Sprintf(`<table role="presentation" width="100%%" cellpadding="0" cellspacing="0" border="0" style="border-collapse:collapse;background:#ffffff;"><tr><td align="center" style="padding:0;">%s%s</td></tr></table>`, card, mailFooter(cfg, opts.HasIcon))
}

type textOpts struct {
	Test       bool
	Missing    []int
	IPHint     string
	WithDomain bool
	Greet      bool
	Game       string
}

func BuildText(cfg model.Config, addrs []model.AddrPair, opts textOpts) string {
	gameName := strings.TrimSpace(opts.Game)
	if gameName == "" {
		gameName = strings.TrimSpace(cfg.CustomGame)
	}
	if opts.Test {
		return fmt.Sprintf("你好，{{RECIPIENT}}\n\nZerolSTUN 测试通知\n时间：%s\n收到这条说明通知配置可用。", time.Now().Format("2006/1/2 15:04:05"))
	}
	list := make([]string, 0, len(addrs))
	for _, a := range addrs {
		list = append(list, a.Public)
	}
	head := "已开服：" + strings.Join(list, "、")
	if gameName != "" {
		head += "（" + gameName + "）"
	}
	var lines []string
	if opts.Greet {
		lines = append(lines, "你好，{{RECIPIENT}}", "")
	}
	lines = append(lines, head)
	if opts.IPHint != "" {
		lines = append(lines, fmt.Sprintf("（域名解析可能还没更新，连不上就用 IP：%s）", opts.IPHint))
	}
	if note := strings.TrimSpace(cfg.NotifyNote); note != "" {
		lines = append(lines, note)
	}
	if len(opts.Missing) > 0 {
		parts := make([]string, len(opts.Missing))
		for i, p := range opts.Missing {
			parts[i] = strconv.Itoa(p)
		}
		lines = append(lines, fmt.Sprintf("未就绪端口：%s（可能仍在打洞）", strings.Join(parts, "、")))
	}
	if opts.WithDomain {
		lines = append(lines, "域名固定不变，只有端口会随重连变化，以最新消息为准。")
	} else {
		lines = append(lines, "地址可能变化，以最新消息为准。")
	}
	return strings.Join(lines, "\n")
}

func Validate(cfg model.Config) string {
	kind := cfg.NotifyKind
	if kind == "" || kind == "off" {
		return "通知方式当前关闭。"
	}
	if kind == "qqmail" || kind == "mail163" {
		if cfg.NotifyMailFrom == "" {
			return "缺少发件邮箱。"
		}
		if !emailRe.MatchString(cfg.NotifyMailFrom) {
			return "发件邮箱格式不正确。"
		}
		if cfg.NotifyMailCode == "" {
			return "缺少 SMTP 授权码。"
		}
		recipients := config.EnabledRecipients(cfg)
		if len(recipients) == 0 {
			return "至少启用一个收件人。"
		}
		if len(config.SplitEmails(cfg.NotifyMailTo)) > 20 {
			return "收件人最多 20 个。"
		}
		for _, email := range recipients {
			if !emailRe.MatchString(email) {
				return "收件邮箱格式不正确：" + email
			}
		}
		return ""
	}
	if kind == "pushplus" {
		if cfg.NotifyURL == "" {
			return "PushPlus token 为空。"
		}
		return ""
	}
	if cfg.NotifyURL == "" {
		return "Webhook 地址为空。"
	}
	lower := strings.ToLower(cfg.NotifyURL)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "Webhook 地址要以 http:// 或 https:// 开头。"
	}
	if kind == "telegram" && strings.TrimSpace(cfg.NotifyChat) == "" {
		return "Telegram 的 Chat ID 为空。"
	}
	return ""
}

func NotificationTarget(cfg model.Config) string {
	kind := cfg.NotifyKind
	if kind == "qqmail" || kind == "mail163" {
		all := config.SplitEmails(cfg.NotifyMailTo)
		enabled := config.EnabledRecipients(cfg)
		return fmt.Sprintf("%s → %d/%d 人", config.CodeToLabel(kind), len(enabled), len(all))
	}
	return fmt.Sprintf("%s → %s", config.CodeToLabel(kind), masks(cfg.NotifyURL))
}

func postJSON(url string, payload any, timeout time.Duration) (map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		msg := err.Error()
		if len(msg) > 120 {
			msg = msg[:120]
		}
		return nil, fmt.Errorf("网络错误：%s", msg)
	}
	defer resp.Body.Close()
	rawBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	raw := string(rawBytes)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := ""
		var parsed map[string]any
		if json.Unmarshal(rawBytes, &parsed) == nil {
			for _, key := range []string{"description", "errmsg", "msg", "message", "error"} {
				if v, ok := parsed[key].(string); ok && strings.TrimSpace(v) != "" {
					detail = strings.TrimSpace(v)
					if len([]rune(detail)) > 120 {
						detail = string([]rune(detail)[:120])
					}
					break
				}
			}
		} else {
			detail = strings.TrimSpace(raw)
			if len([]rune(detail)) > 120 {
				detail = string([]rune(detail)[:120])
			}
		}
		if detail != "" {
			return nil, fmt.Errorf("HTTP %d：%s", resp.StatusCode, detail)
		}
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		snippet := trimmed
		if len([]rune(snippet)) > 120 {
			snippet = string([]rune(snippet)[:120])
		}
		return map[string]any{"_raw": snippet}, nil
	}
	return out, nil
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case string:
		n, err := strconv.ParseFloat(x, 64)
		if err == nil {
			return n, true
		}
	}
	return 0, false
}

func postWebhook(cfg model.Config, text string) error {
	kind := cfg.NotifyKind
	if kind == "pushplus" {
		result, err := postJSON(pushplusURL, map[string]any{
			"token":    strings.TrimSpace(cfg.NotifyURL),
			"title":    "ZerolSTUN 开服通知",
			"content":  truncateRunes(text, 1800),
			"template": "txt",
		}, 8*time.Second)
		if err != nil {
			return err
		}
		if code, ok := asFloat(result["code"]); !ok || code != 200 {
			msg := ""
			if s, ok := result["msg"].(string); ok {
				msg = s
			}
			return fmt.Errorf("PushPlus 返回 code=%v %s", result["code"], msg)
		}
		return nil
	}
	clipped := truncateRunes(text, 1800)
	var payload map[string]any
	switch kind {
	case "wecom":
		payload = map[string]any{"msgtype": "markdown", "markdown": map[string]any{"content": clipped}}
	case "dingtalk":
		payload = map[string]any{"msgtype": "markdown", "markdown": map[string]any{"title": "ZerolSTUN", "text": clipped}, "at": map[string]any{"isAtAll": false}}
	case "feishu":
		payload = map[string]any{"msg_type": "text", "content": map[string]any{"text": clipped}}
	case "telegram":
		payload = map[string]any{"chat_id": cfg.NotifyChat, "text": clipped, "disable_web_page_preview": true}
	default:
		return errors.New("未配置通知方式")
	}
	result, err := postJSON(cfg.NotifyURL, payload, 8*time.Second)
	if err != nil {
		return err
	}
	if _, ok := result["_raw"]; ok {
		return errors.New("平台返回了无法解析的响应（可能被网关或登录页拦截）")
	}
	if len(result) == 0 {
		return errors.New("平台返回了空响应，无法确认消息已送达")
	}
	if kind == "wecom" || kind == "dingtalk" {
		if v, ok := result["errcode"]; ok && v != nil {
			if n, ok2 := asFloat(v); !ok2 || n != 0 {
				msg, _ := result["errmsg"].(string)
				return fmt.Errorf("平台返回 errcode=%v %s", v, msg)
			}
		}
	}
	if kind == "feishu" {
		if v, ok := result["code"]; ok && v != nil {
			if n, ok2 := asFloat(v); !ok2 || n != 0 {
				msg, _ := result["msg"].(string)
				return fmt.Errorf("平台返回 code=%v %s", v, msg)
			}
		}
	}
	if kind == "telegram" {
		if v, ok := result["ok"].(bool); ok && !v {
			desc, _ := result["description"].(string)
			if desc == "" {
				desc = "失败"
			}
			return fmt.Errorf("Telegram 返回 %s", desc)
		}
	}
	return nil
}

func truncateRunes(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max])
}

func wrapBase64(s string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(encoded) > 76 {
		b.WriteString(encoded[:76])
		b.WriteByte('\n')
		encoded = encoded[76:]
	}
	b.WriteString(encoded)
	return b.String()
}

func encodeHeader(s string) string {
	return mime.BEncoding.Encode("utf-8", s)
}

func buildMessage(fromName, fromAddr, to, subject, text, html, iconPath string) ([]byte, error) {
	var b strings.Builder
	now := time.Now()
	b.WriteString("From: " + encodeHeader(fromName) + " <" + fromAddr + ">\r\n")
	b.WriteString("To: <" + to + ">\r\n")
	b.WriteString("Subject: " + encodeHeader(subject) + "\r\n")
	b.WriteString("Date: " + now.Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	if iconPath != "" && html != "" {
		boundary := fmt.Sprintf("wails-%d-%d", now.UnixNano(), os.Getpid())
		b.WriteString("Content-Type: multipart/related; boundary=\"" + boundary + "\"\r\n\r\n")
		writePart := func(headers, content string) {
			b.WriteString("--" + boundary + "\r\n")
			b.WriteString(headers)
			b.WriteString("\r\n\r\n")
			b.WriteString(content)
			b.WriteString("\r\n")
		}
		writePart("Content-Type: text/plain; charset=\"utf-8\"\r\nContent-Transfer-Encoding: base64", wrapBase64(text))
		writePart("Content-Type: text/html; charset=\"utf-8\"\r\nContent-Transfer-Encoding: base64", wrapBase64(html))
		if data, err := os.ReadFile(iconPath); err == nil {
			filename := filepath.Base(iconPath)
			writePart(fmt.Sprintf("Content-Type: image/png; name=\"%s\"\r\nContent-Transfer-Encoding: base64\r\nContent-ID: <zerolstun-brand>\r\nContent-Disposition: inline; filename=\"%s\"", filename, filename), wrapBase64(string(data)))
		}
		b.WriteString("--" + boundary + "--\r\n")
		return []byte(b.String()), nil
	}
	boundary := fmt.Sprintf("wails-%d-%d", now.UnixNano(), os.Getpid())
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
	b.WriteString("--" + boundary + "\r\nContent-Type: text/plain; charset=\"utf-8\"\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrapBase64(text) + "\r\n")
	b.WriteString("--" + boundary + "\r\nContent-Type: text/html; charset=\"utf-8\"\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrapBase64(html) + "\r\n")
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String()), nil
}

type MailFailure struct {
	Email  string `json:"email"`
	Reason string `json:"reason"`
}

func sendOneMail(settings smtpConfig, from, code, to string, msg []byte) error {
	addr := net.JoinHostPort(settings.host, strconv.Itoa(settings.port))
	var conn net.Conn
	var err error
	dialer := &net.Dialer{Timeout: 12 * time.Second}
	if settings.secure {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: settings.host})
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(conn, settings.host)
	if err != nil {
		return err
	}
	defer client.Close()
	if !settings.secure {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: settings.host}); err != nil {
				return err
			}
		}
	}
	if err := client.Auth(smtp.PlainAuth("", from, code, settings.host)); err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

type SendOptions struct {
	Paths              config.Paths
	Config             model.Config
	Mode               string // test | send | auto
	Addrs              []model.AddrPair
	Missing            []int
	Domain             string
	DomainOk           bool
	RecipientsOverride []string
	Game               string
}

type SendResult struct {
	OK     bool          `json:"ok"`
	Detail string        `json:"detail"`
	Sent   []string      `json:"sent"`
	Failed []MailFailure `json:"failed"`
}

func SendNotification(opts SendOptions) (SendResult, error) {
	cfg := opts.Config
	kind := cfg.NotifyKind
	if kind == "" || kind == "off" {
		return SendResult{}, errors.New("通知方式当前关闭。")
	}
	if problem := Validate(cfg); problem != "" {
		return SendResult{}, errors.New(problem)
	}
	withDomain := strings.TrimSpace(opts.Domain) != ""
	isMail := kind == "qqmail" || kind == "mail163"
	test := opts.Mode == "test"
	ipHint := ""
	if withDomain && !opts.DomainOk && len(opts.Addrs) > 0 {
		parts := make([]string, 0, len(opts.Addrs))
		for _, a := range opts.Addrs {
			parts = append(parts, a.Public)
		}
		ipHint = strings.Join(parts, "、")
	}
	mailAddrs := make([]model.AddrPair, 0, len(opts.Addrs))
	for _, a := range opts.Addrs {
		item := a
		if withDomain && opts.DomainOk {
			_, port := splitPublic(a.Public)
			item.Public = opts.Domain + ":" + port
		}
		mailAddrs = append(mailAddrs, item)
	}
	hasIcon := brandIcon(cfg, opts.Paths) != ""
	text := BuildText(cfg, mailAddrs, textOpts{
		Test: test, Missing: opts.Missing, IPHint: ipHint,
		WithDomain: withDomain, Greet: true, Game: opts.Game,
	})
	html := BuildMailHTML(mailHTMLOpts{
		Config: cfg, Addrs: mailAddrs, Missing: opts.Missing, Test: test,
		IPHint: ipHint, WithDomain: withDomain, Game: opts.Game, HasIcon: hasIcon,
	})
	if isMail {
		recipients := opts.RecipientsOverride
		if len(recipients) == 0 {
			recipients = config.EnabledRecipients(cfg)
		}
		settings := smtpSettings(cfg.NotifyMailFrom, kind)
		icon := brandIcon(cfg, opts.Paths)
		brand := brandName(cfg)
		var sent []string
		var failed []MailFailure
		for _, to := range recipients {
			perText := truncateRunes(strings.ReplaceAll(text, "{{RECIPIENT}}", to), 4000)
			perHTML := strings.ReplaceAll(html, "{{RECIPIENT}}", esc(to))
			msg, err := buildMessage(brand, cfg.NotifyMailFrom, to, "ZerolSTUN 开服通知", perText, perHTML, icon)
			if err == nil {
				err = sendOneMail(settings, cfg.NotifyMailFrom, cfg.NotifyMailCode, to, msg)
			}
			if err != nil {
				reason := err.Error()
				if len([]rune(reason)) > 160 {
					reason = string([]rune(reason)[:160])
				}
				failed = append(failed, MailFailure{Email: to, Reason: reason})
			} else {
				sent = append(sent, to)
			}
		}
		if len(sent) == 0 {
			reason := "没有成功发送"
			if len(failed) > 0 {
				reason = failed[0].Reason
			}
			return SendResult{}, fmt.Errorf("邮箱发送失败：%s", reason)
		}
		detail := NotificationTarget(cfg) + fmt.Sprintf("（成功 %d 人", len(sent))
		if len(failed) > 0 {
			detail += fmt.Sprintf("，%d 人失败", len(failed))
		}
		detail += "）"
		return SendResult{OK: true, Detail: detail, Sent: sent, Failed: failed}, nil
	}
	if err := postWebhook(cfg, text); err != nil {
		return SendResult{}, err
	}
	return SendResult{OK: true, Detail: NotificationTarget(cfg), Sent: []string{}, Failed: []MailFailure{}}, nil
}
