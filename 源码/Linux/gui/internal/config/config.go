package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"zerolstun_gui/internal/model"
	"zerolstun_gui/internal/secret"
)

const AppVersion = "4.6.0"

// ExpectedKernelSHA256 是当前 GUI 期望的内核可执行文件 SHA256（发布构建由 build.ps1 通过 -ldflags -X 注入）。
// 为空时（开发构建）跳过校验。
var ExpectedKernelSHA256 = ""

type Paths struct {
	Root          string
	Kernel        string
	ZerolstunExe  string
	DataDir       string
	LogsDir       string
	ConfigPath    string
	BlacklistPath string
	RegionDB      string
	IconPng       string
}

func ResolvePaths() Paths {
	root := strings.TrimSpace(os.Getenv("ZEROLSTUN_APP_ROOT"))
	if root == "" {
		if exe, err := os.Executable(); err == nil {
			root = filepath.Dir(exe)
		} else {
			root = "."
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	// 仓库根直接运行顶层 ZerolSTUN.exe 时，数据/配置回退到 gui\ 目录下的同一套（单文件发布目录无 gui\ 时不受影响）。
	pickExisting := func(primary, fallback string) string {
		if _, err := os.Stat(primary); err == nil {
			return primary
		}
		if _, err := os.Stat(fallback); err == nil {
			return fallback
		}
		return primary
	}
	dataDir := pickExisting(filepath.Join(root, "ZerolSTUNData"), filepath.Join(root, "gui", "ZerolSTUNData"))
	migrateLegacyDataDir(dataDir, filepath.Join(root, "NatterData"), filepath.Join(root, "gui", "NatterData"))
	logsDir := os.Getenv("ZEROLSTUN_LOG_DIR")
	if logsDir == "" {
		logsDir = pickExisting(filepath.Join(root, "logs"), filepath.Join(root, "gui", "logs"))
	}
	configPath := os.Getenv("ZEROLSTUN_CONFIG")
	if configPath == "" {
		configPath = pickExisting(filepath.Join(root, "zerolstun_config.jsonc"), filepath.Join(root, "gui", "zerolstun_config.jsonc"))
		migrateLegacyConfig(configPath, filepath.Join(root, "natter_gui_config.jsonc"), filepath.Join(root, "gui", "natter_gui_config.jsonc"))
	}
	blacklistPath := os.Getenv("ZEROLSTUN_BLACKLIST")
	if blacklistPath == "" {
		blacklistPath = pickExisting(filepath.Join(root, "blacklist.json"), filepath.Join(root, "gui", "blacklist.json"))
	}
	zerolstunExe := os.Getenv("ZEROLSTUN_EXE")
	if zerolstunExe == "" {
		// 内核放在程序目录的 core 子目录；Windows 带 .exe，Linux 无扩展名。
		kernelName := "zerolstun"
		if runtime.GOOS == "windows" {
			kernelName = "zerolstun.exe"
		}
		coreExe := filepath.Join(root, "core", kernelName)
		if _, err := os.Stat(coreExe); err == nil {
			zerolstunExe = coreExe
		} else {
			zerolstunExe = filepath.Join(root, kernelName)
		}
	}
	return Paths{
		Root:          root,
		Kernel:        "zerolstun",
		ZerolstunExe:  zerolstunExe,
		DataDir:       dataDir,
		LogsDir:       logsDir,
		ConfigPath:    configPath,
		BlacklistPath: blacklistPath,
		RegionDB:      filepath.Join(dataDir, "ip2region_v4.xdb"),
		IconPng:       filepath.Join(dataDir, "brand_icon.png"),
	}
}

// migrateLegacyConfig 在新配置文件不存在时把旧版配置文件迁移到新文件名。
func migrateLegacyConfig(target string, legacy ...string) {
	if _, err := os.Stat(target); err == nil {
		return
	}
	for _, old := range legacy {
		if old == target {
			continue
		}
		st, err := os.Stat(old)
		if err != nil || st.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			continue
		}
		if err := os.Rename(old, target); err == nil {
			return
		}
		if data, err := os.ReadFile(old); err == nil {
			if os.WriteFile(target, data, 0o644) == nil {
				_ = os.Remove(old)
				return
			}
		}
	}
}

// migrateLegacyDataDir 在新数据目录不存在时把旧版数据目录迁移过来。
func migrateLegacyDataDir(target string, legacy ...string) {
	if _, err := os.Stat(target); err == nil {
		return
	}
	for _, old := range legacy {
		if old == target {
			continue
		}
		st, err := os.Stat(old)
		if err != nil || !st.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			continue
		}
		if err := os.Rename(old, target); err == nil {
			return
		}
		if copyDirAll(old, target) == nil {
			return
		}
	}
}

func copyDirAll(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
}

func Defaults() model.Config {
	return model.Config{
		Mode:               "forward",
		Method:             "socket",
		TargetIP:           "127.0.0.1",
		TargetPort:         "80",
		BindIP:             "0.0.0.0",
		BindPort:           "0",
		Interval:           "15",
		NotifyKind:         "off",
		NotifyMailNotes:    "{}",
		NotifyMailProfiles: "{}",
		NotifyBrandName:    "ZEROLSTUN",
		SRVService:         "_minecraft",
		SRVProto:           "_tcp",
		SRVPort:            "25565",
		WebNotifyEnable:    true,
		WebNotifyAutoMode:  true,
		Extra:              map[string]json.RawMessage{},
	}
}

var fieldHelp = []struct {
	key  string
	help []string
}{
	{"mode", []string{"打洞模式：forward 转发 / test 只开洞不转发（内置 It works! 页）"}},
	{"method", []string{"转发方式：socket 内置转发 / none 只打映射不转发"}},
	{"target_ip", []string{"目标 IP：转发到哪台机器，默认 127.0.0.1（本机）"}},
	{"custom_game", []string{"自定义游戏名：只用于开服通知，可留空"}},
	{"target_port", []string{"目标端口：本机游戏端口，多个用逗号分隔（最多 8 个）"}},
	{"bind_ip", []string{"绑定 IP：0.0.0.0 自动选网卡；也可填本机 IPv4"}},
	{"bind_port", []string{"绑定端口：0 随机（推荐）；固定端口易被占用，多端口必须是 0"}},
	{"stun", []string{"STUN 服务器：留空用内置；填了只用填的（host:port，端口默认 3478）"}},
	{"keepalive", []string{"保活服务器：留空默认 www.baidu.com（UDP 为 119.29.29.29）；只能填一个 host:port"}},
	{"interval", []string{"保活间隔（秒）：默认 15"}},
	{"udp", []string{"UDP 模式：true UDP / false TCP"}},
	{"upnp", []string{"UPnP 映射：true 开启 / false 关闭；路由 UPnP 或 DMZ 至少开一个"}},
	{"quit_on_change", []string{"公网地址变化时：true 退出 / false 自动重打"}},
	{"retry", []string{"目标端口未就绪时：true 反复重试 / false 直接退出"}},
	{"verbose", []string{"详细日志：true 输出调试信息 / false 精简"}},
	{"notify_kind", []string{
		"通知方式（8 选 1，须一字不差）：关闭 / QQ 邮箱 / 网易邮箱（163/126）/",
		"PushPlus（微信）/ 企业微信机器人 / 钉钉机器人 / 飞书机器人 / Telegram",
	}},
	{"notify_url", []string{"通知地址：Webhook URL / PushPlus token / Telegram bot 地址（密文保存）"}},
	{"notify_chat", []string{"Telegram Chat ID（仅 Telegram 使用）"}},
	{"notify_mail_from", []string{"发件邮箱：须与授权码账号一致（@qq.com、@163.com 等）"}},
	{"notify_mail_code", []string{"邮箱授权码：SMTP 授权码，不是登录密码（密文保存；口令，勿外发）"}},
	{"notify_mail_to", []string{"收件邮箱：多个用逗号分隔（最多 20 个）"}},
	{"notify_mail_disabled", []string{"本次不发的收件邮箱：只影响这次发送，不删除地址"}},
	{"notify_mail_notes", []string{"收件人备注：JSON 文本，只给自己看，不进邮件"}},
	{"notify_mail_profiles", []string{"各邮箱类型的地址/授权码：JSON 文本，按类型各用各的（密文保存）"}},
	{"notify_brand_name", []string{"发件人昵称：收件人看到的名字，留空显示 ZEROLSTUN"}},
	{"notify_brand_icon", []string{"通知头像：ZerolSTUNData 目录下的 PNG 文件名，留空用默认"}},
	{"notify_note", []string{"附加一行（Webhook 用）：跟在地址后的文字或链接；邮箱通知不用这一项"}},
	{"domain", []string{"域名（可选）：填了就复制/通知用「域名:端口」；DNS 由网络小工具维护"}},
	{"srv_domain", []string{"SRV 域名（可选）：SRV 记录与目标指向这个域名（如 MC.Example.com），留空则用上面的域名"}},
	{"srv_service", []string{"SRV 服务名：默认 _minecraft（Minecraft Java）；TeamSpeak 3 用 _ts3，Mumble 用 _mumble，SIP 用 _sip，XMPP 用 _xmpp-client"}},
	{"srv_proto", []string{"SRV 协议：_tcp 或 _udp，需与端口映射协议一致"}},
	{"srv_enable", []string{"自动维护 SRV 记录：true 开启 / false 关闭；开启后按公网映射端口更新 _服务._协议.SRV域名"}},
	{"srv_token", []string{"Cloudflare API Token：需要 Zone:Read 与 Zone:DNS:Edit 权限（密文保存；口令，勿外发）"}},
	{"srv_port", []string{"本地端口：目标端口等于这个端口的那一路映射会用来更新 SRV 记录，默认 25565（Minecraft）"}},
	{"web_notify_enable", []string{"站点状态推送：true 启用 / false 关闭（默认开启，需本地配置推送地址与密钥文件后才会发送）"}},
	{"web_notify_auto_mode", []string{"站点状态推送自动模式：true 自动判断并推送在线/繁忙/离线；false 改为手动推送维护/更新、停服"}},
	{"web_notify_url", []string{"站点状态推送地址：完整 http/https URL（本地配置，程序不内置）"}},
	{"web_notify_secret_file", []string{"站点状态推送密钥文件：本地密钥文件路径，发送时读取内容签名（不写日志、不进界面）"}},
	{"web_notify_game", []string{"站点推送标识：可选，小写字母/数字/连字符 ≤32 位（如 main），留空用默认游戏"}},
	{"web_notify_version", []string{"站点推送版本：可选，服务端版本 ≤40 字；留空不发送 version"}},
	{"web_notify_players_max", []string{"站点推送最大人数：可选，≥0 整数；在线人数自动统计，达到最大人数自动推送繁忙；不知道填 0 或留空"}},
	{"schema", []string{"配置格式版本：程序自动维护，不要改"}},
}

var notifyKinds = []struct{ Label, Code string }{
	{"关闭", "off"},
	{"QQ 邮箱", "qqmail"},
	{"网易邮箱（163/126）", "mail163"},
	{"PushPlus（微信）", "pushplus"},
	{"企业微信机器人", "wecom"},
	{"钉钉机器人", "dingtalk"},
	{"飞书机器人", "feishu"},
	{"Telegram", "telegram"},
}

func CodeToLabel(code string) string {
	for _, item := range notifyKinds {
		if item.Code == code {
			return item.Label
		}
	}
	return "关闭"
}

func LabelToCode(label string) (string, bool) {
	for _, item := range notifyKinds {
		if item.Label == label {
			return item.Code, true
		}
	}
	return "", false
}

func validCode(code string) bool {
	for _, item := range notifyKinds {
		if item.Code == code {
			return true
		}
	}
	return false
}

func StripComments(text string) string {
	text = strings.TrimPrefix(text, "\uFEFF")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "//") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func backupBadFile(file string) string {
	d := time.Now()
	dest := fmt.Sprintf("%s.bad-%s", file, d.Format("20060102_150405"))
	if err := os.Rename(file, dest); err != nil {
		return ""
	}
	return dest
}

func rawString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s), true
	}
	var v any
	if err := json.Unmarshal(raw, &v); err == nil {
		switch x := v.(type) {
		case bool:
			if x {
				return "true", true
			}
			return "false", true
		case float64:
			return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", x), "0"), "."), true
		}
	}
	return "", false
}

func rawBool(raw json.RawMessage) (bool, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.EqualFold(strings.TrimSpace(s), "true"), true
	}
	return false, false
}

func LoadConfig(file string) (model.Config, []string) {
	cfg := Defaults()
	var warnings []string
	rawBytes, err := os.ReadFile(file)
	if err != nil {
		return cfg, warnings
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(StripComments(string(rawBytes))), &data); err != nil {
		backup := backupBadFile(file)
		msg := fmt.Sprintf("[GUI] 配置文件无法解析（%s），", err.Error())
		if backup != "" {
			msg += fmt.Sprintf("已备份为 %s，", filepath.Base(backup))
		} else {
			msg += "备份失败，"
		}
		msg += "本次使用默认值。"
		warnings = append(warnings, msg)
		return cfg, warnings
	}
	if data == nil {
		return cfg, warnings
	}
	known := map[string]bool{}
	for _, item := range fieldHelp {
		known[item.key] = true
	}
	applyString := func(key string, dst *string) {
		if raw, ok := data[key]; ok {
			if v, ok2 := rawString(raw); ok2 {
				*dst = v
			}
		}
	}
	applyBool := func(key string, dst *bool) {
		if raw, ok := data[key]; ok {
			if v, ok2 := rawBool(raw); ok2 {
				*dst = v
			}
		}
	}
	applyString("mode", &cfg.Mode)
	applyString("method", &cfg.Method)
	applyString("target_ip", &cfg.TargetIP)
	applyString("target_port", &cfg.TargetPort)
	applyString("custom_game", &cfg.CustomGame)
	applyString("bind_ip", &cfg.BindIP)
	applyString("bind_port", &cfg.BindPort)
	applyString("stun", &cfg.Stun)
	applyString("keepalive", &cfg.Keepalive)
	applyString("interval", &cfg.Interval)
	applyBool("udp", &cfg.UDP)
	applyBool("upnp", &cfg.UPnP)
	applyBool("quit_on_change", &cfg.QuitOnChange)
	applyBool("retry", &cfg.Retry)
	applyBool("verbose", &cfg.Verbose)
	applyString("notify_kind", &cfg.NotifyKind)
	applyString("notify_url", &cfg.NotifyURL)
	applyString("notify_chat", &cfg.NotifyChat)
	applyString("notify_mail_from", &cfg.NotifyMailFrom)
	applyString("notify_mail_code", &cfg.NotifyMailCode)
	applyString("notify_mail_to", &cfg.NotifyMailTo)
	applyString("notify_mail_disabled", &cfg.NotifyMailDisabled)
	applyString("notify_mail_notes", &cfg.NotifyMailNotes)
	applyString("notify_mail_profiles", &cfg.NotifyMailProfiles)
	applyString("notify_brand_name", &cfg.NotifyBrandName)
	applyString("notify_brand_icon", &cfg.NotifyBrandIcon)
	applyString("notify_note", &cfg.NotifyNote)
	applyString("domain", &cfg.Domain)
	applyString("srv_domain", &cfg.SRVDomain)
	applyString("srv_service", &cfg.SRVService)
	applyString("srv_proto", &cfg.SRVProto)
	applyBool("srv_enable", &cfg.SRVEnable)
	applyString("srv_token", &cfg.SRVToken)
	applyString("srv_port", &cfg.SRVPort)
	applyBool("web_notify_enable", &cfg.WebNotifyEnable)
	applyBool("web_notify_auto_mode", &cfg.WebNotifyAutoMode)
	applyString("web_notify_url", &cfg.WebNotifyURL)
	applyString("web_notify_secret_file", &cfg.WebNotifySecret)
	applyString("web_notify_game", &cfg.WebNotifyGame)
	applyString("web_notify_version", &cfg.WebNotifyVersion)
	applyString("web_notify_players_max", &cfg.WebNotifyMax)
	if raw, ok := data["bind_port_ack"]; ok {
		if v, ok2 := rawString(raw); ok2 {
			cfg.BindPortAck = v
		}
	}
	if raw, ok := data["schema"]; ok {
		var n int
		if err := json.Unmarshal(raw, &n); err == nil {
			cfg.Schema = n
		}
	}
	decryptSecretFields(&cfg, &warnings)

	kind := strings.TrimSpace(cfg.NotifyKind)
	if kind == "" {
		kind = "off"
	}
	if kind == "163 邮箱" || kind == "126 邮箱" {
		kind = "mail163"
	}
	if code, ok := LabelToCode(kind); ok {
		cfg.NotifyKind = code
	} else if validCode(kind) {
		cfg.NotifyKind = kind
	} else {
		cfg.NotifyKind = "off"
	}

	for key, raw := range data {
		if !known[key] && key != "bind_port_ack" {
			cfg.Extra[key] = raw
		}
	}
	return cfg, warnings
}

func marshalValue(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("  ", "  ")
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimRight(buf.String(), "\n")
}

type secretField struct {
	key string
	dst *string
}

// secretFields 列出需要加密保存的凭证/Token 字段（内存与界面里保持明文，落盘时为 enc:v1: 密文）。
func secretFields(cfg *model.Config) []secretField {
	return []secretField{
		{key: "notify_url", dst: &cfg.NotifyURL},
		{key: "notify_mail_code", dst: &cfg.NotifyMailCode},
		{key: "notify_mail_profiles", dst: &cfg.NotifyMailProfiles},
		{key: "srv_token", dst: &cfg.SRVToken},
	}
}

func decryptSecretFields(cfg *model.Config, warnings *[]string) {
	for _, f := range secretFields(cfg) {
		val := strings.TrimSpace(*f.dst)
		if !secret.IsEncrypted(val) {
			continue
		}
		plain, err := secret.Decrypt(val)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("配置项 %s 无法解密（可能来自其他系统、Windows 用户或电脑），请重新填写。", f.key))
			if f.key == "notify_mail_profiles" {
				*f.dst = "{}"
			} else {
				*f.dst = ""
			}
			continue
		}
		*f.dst = plain
	}
}

func encryptSecretFields(cfg model.Config) (model.Config, error) {
	for _, f := range secretFields(&cfg) {
		val := strings.TrimSpace(*f.dst)
		if val == "" || secret.IsEncrypted(val) {
			continue
		}
		if f.key == "notify_mail_profiles" && val == "{}" {
			continue
		}
		enc, err := secret.Encrypt(*f.dst)
		if err != nil {
			return cfg, fmt.Errorf("加密配置项 %s 失败：%w", f.key, err)
		}
		*f.dst = enc
	}
	return cfg, nil
}

func FormatConfig(cfg model.Config) string {
	lines := []string{
		"// ZerolSTUN 配置文件（程序自动读写，可手动修改）",
		"// 整行 // 是注释，读取时忽略；改完保存，重启程序生效。",
		"// 授权码 / Webhook / API Token 等凭证以密文（enc:v1:）保存，界面中仍明文显示：Windows 用当前用户 DPAPI，Linux 用本机密钥文件加密；本文件请勿外发。",
		"",
		"{",
	}
	values := map[string]any{
		"mode":                   cfg.Mode,
		"method":                 cfg.Method,
		"target_ip":              cfg.TargetIP,
		"target_port":            cfg.TargetPort,
		"custom_game":            cfg.CustomGame,
		"bind_ip":                cfg.BindIP,
		"bind_port":              cfg.BindPort,
		"stun":                   cfg.Stun,
		"keepalive":              cfg.Keepalive,
		"interval":               cfg.Interval,
		"udp":                    cfg.UDP,
		"upnp":                   cfg.UPnP,
		"quit_on_change":         cfg.QuitOnChange,
		"retry":                  cfg.Retry,
		"verbose":                cfg.Verbose,
		"notify_kind":            CodeToLabel(cfg.NotifyKind),
		"notify_url":             cfg.NotifyURL,
		"notify_chat":            cfg.NotifyChat,
		"notify_mail_from":       cfg.NotifyMailFrom,
		"notify_mail_code":       cfg.NotifyMailCode,
		"notify_mail_to":         cfg.NotifyMailTo,
		"notify_mail_disabled":   cfg.NotifyMailDisabled,
		"notify_mail_notes":      cfg.NotifyMailNotes,
		"notify_mail_profiles":   cfg.NotifyMailProfiles,
		"notify_brand_name":      cfg.NotifyBrandName,
		"notify_brand_icon":      cfg.NotifyBrandIcon,
		"notify_note":            cfg.NotifyNote,
		"domain":                 cfg.Domain,
		"srv_domain":             cfg.SRVDomain,
		"srv_service":            cfg.SRVService,
		"srv_proto":              cfg.SRVProto,
		"srv_enable":             cfg.SRVEnable,
		"srv_token":              cfg.SRVToken,
		"srv_port":               cfg.SRVPort,
		"web_notify_enable":      cfg.WebNotifyEnable,
		"web_notify_auto_mode":   cfg.WebNotifyAutoMode,
		"web_notify_url":         cfg.WebNotifyURL,
		"web_notify_secret_file": cfg.WebNotifySecret,
		"web_notify_game":        cfg.WebNotifyGame,
		"web_notify_version":     cfg.WebNotifyVersion,
		"web_notify_players_max": cfg.WebNotifyMax,
		"schema":                 1,
	}
	type entry struct {
		key   string
		help  []string
		value any
	}
	var entries []entry
	for _, item := range fieldHelp {
		entries = append(entries, entry{key: item.key, help: item.help, value: values[item.key]})
	}
	extraKeys := make([]string, 0, len(cfg.Extra))
	for key := range cfg.Extra {
		extraKeys = append(extraKeys, key)
	}
	sort.Strings(extraKeys)
	for _, key := range extraKeys {
		var v any
		if err := json.Unmarshal(cfg.Extra[key], &v); err != nil {
			continue
		}
		entries = append(entries, entry{key: key, value: v})
	}
	if cfg.BindPortAck != "" {
		entries = append(entries, entry{
			key:   "bind_port_ack",
			help:  []string{"已确认过风险的固定绑定端口（内部记录），删掉会重新提醒"},
			value: cfg.BindPortAck,
		})
	}
	for i, item := range entries {
		for _, h := range item.help {
			lines = append(lines, "  // "+h)
		}
		comma := ","
		if i == len(entries)-1 {
			comma = ""
		}
		lines = append(lines, fmt.Sprintf("  %q: %s%s", item.key, marshalValue(item.value), comma))
		if i != len(entries)-1 {
			lines = append(lines, "")
		}
	}
	lines = append(lines, "}")
	return strings.Join(lines, "\n") + "\n"
}

func SaveConfig(file string, cfg model.Config) error {
	// 保留程序还不认识的自定义键。
	mergedExtra := map[string]json.RawMessage{}
	if rawBytes, err := os.ReadFile(file); err == nil {
		var old map[string]json.RawMessage
		if err := json.Unmarshal([]byte(StripComments(string(rawBytes))), &old); err == nil {
			known := map[string]bool{}
			for _, item := range fieldHelp {
				known[item.key] = true
			}
			for key, raw := range old {
				if !known[key] && key != "bind_port_ack" {
					mergedExtra[key] = raw
				}
			}
		}
	}
	for key, raw := range cfg.Extra {
		mergedExtra[key] = raw
	}
	cfg.Extra = mergedExtra
	encrypted, err := encryptSecretFields(cfg)
	if err != nil {
		return err
	}
	text := FormatConfig(encrypted)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", file, os.Getpid())
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

func SplitList(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', ';', '、', '，', '；', ' ', '\t', '\r', '\n':
			return true
		}
		return false
	})
}

func SplitEmails(raw string) []string {
	seen := map[string]bool{}
	var out []string
	for _, email := range SplitList(raw) {
		key := strings.ToLower(email)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, email)
	}
	return out
}

func RecipientsFromConfig(cfg model.Config) []model.Recipient {
	notes := map[string]string{}
	var raw map[string]any
	if json.Unmarshal([]byte(cfg.NotifyMailNotes), &raw) == nil {
		for k, v := range raw {
			if s, ok := v.(string); ok {
				notes[k] = s
			}
		}
	}
	disabled := map[string]bool{}
	for _, e := range SplitList(cfg.NotifyMailDisabled) {
		disabled[strings.ToLower(e)] = true
	}
	var out []model.Recipient
	for _, email := range SplitEmails(cfg.NotifyMailTo) {
		out = append(out, model.Recipient{
			Email:   email,
			Enabled: !disabled[strings.ToLower(email)],
			Note:    notes[email],
		})
	}
	if out == nil {
		out = []model.Recipient{}
	}
	return out
}

func EnabledRecipients(cfg model.Config) []string {
	var out []string
	for _, r := range RecipientsFromConfig(cfg) {
		if r.Enabled {
			out = append(out, r.Email)
		}
	}
	return out
}

func NormalizeDomain(text string) string {
	s := strings.TrimSpace(text)
	lower := strings.ToLower(s)
	for _, prefix := range []string{"http://", "https://"} {
		if strings.HasPrefix(lower, prefix) {
			s = s[len(prefix):]
			lower = lower[len(prefix):]
			break
		}
	}
	if at := strings.Index(s, "@"); at >= 0 {
		if slash := strings.Index(s, "/"); slash < 0 || at < slash {
			s = s[at+1:]
		}
	}
	if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
		s = s[:idx]
	}
	if colon := strings.LastIndex(s, ":"); colon >= 0 {
		tail := s[colon+1:]
		allDigits := len(tail) > 0
		for _, r := range tail {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			s = s[:colon]
		}
	}
	s = strings.TrimRight(s, ".")
	return strings.ToLower(strings.TrimSpace(s))
}
