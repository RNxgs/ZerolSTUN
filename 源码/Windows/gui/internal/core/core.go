package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"zerolstun_gui/internal/blacklist"
	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/diagnostics"
	"zerolstun_gui/internal/dns"
	"zerolstun_gui/internal/engine"
	"zerolstun_gui/internal/model"
	"zerolstun_gui/internal/notify"
	"zerolstun_gui/internal/webnotify"
	"zerolstun_gui/internal/zerolstun"
)

var domainNameRe = regexp.MustCompile(`^(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)

func validDomainName(host string) bool {
	return len(host) > 0 && len(host) <= 253 && domainNameRe.MatchString(host)
}

type Core struct {
	mu              sync.Mutex
	paths           config.Paths
	version         string
	app             atomic.Pointer[application.App]
	engine          *engine.Engine
	cfg             model.Config
	blacklist       *blacklist.Blacklist
	domain          model.DomainStatus
	nat             model.NatReport
	webNotify       *webnotify.Notifier
	webFilterMu     sync.Mutex
	ownPublicIPs    map[string]bool
	probeIPs        map[string]bool
	probeResolvedAt time.Time
	notified        bool
	autoNotifyTimer *time.Timer
	loadWarnings    []string
	theme           string
	EmitHook        func(event string, data any)
}

func New(paths config.Paths, version string) *Core {
	cfg, warnings := config.LoadConfig(paths.ConfigPath)
	if len(warnings) == 0 {
		// 重新写回一次，刷新为新版配置注释/字段名（旧配置迁移后也借此更新）。
		_ = config.SaveConfig(paths.ConfigPath, cfg)
	}
	c := &Core{
		paths:        paths,
		version:      version,
		cfg:          cfg,
		blacklist:    blacklist.New(paths.BlacklistPath),
		domain:       model.DomainStatus{Host: cfg.Domain, State: "idle"},
		nat:          model.NatReport{Probes: []model.NatProbe{}},
		ownPublicIPs: map[string]bool{},
		probeIPs:     map[string]bool{},
		loadWarnings: warnings,
		theme:        "light",
	}
	c.engine = engine.New(paths, cfg, c.onEngineEvent)
	c.engine.SetBlacklist(c.blacklist)
	c.webNotify = webnotify.New(webnotifyConfig(cfg), c.logWebNotify, c.onWebNotify)
	for _, msg := range warnings {
		c.engine.LogGui(msg, nil, "warn")
	}
	if c.blacklist.Warning != "" {
		c.engine.LogGui(c.blacklist.Warning, nil, "warn")
	}
	return c
}

func (c *Core) SnapshotRunning() bool {
	return c.engine.IsRunning()
}

func (c *Core) SetApp(app *application.App) {
	c.app.Store(app)
}

func (c *Core) App() *application.App {
	return c.app.Load()
}

func (c *Core) emit(event string, data any) {
	if c.EmitHook != nil {
		c.EmitHook(event, data)
	}
	app := c.App()
	if app != nil {
		app.Event.Emit("core:event", map[string]any{"type": event, "data": data})
	}
}

func webnotifyConfig(cfg model.Config) webnotify.Config {
	return webnotify.Config{
		Enabled:    cfg.WebNotifyEnable,
		ManualMode: !cfg.WebNotifyAutoMode,
		URL:        cfg.WebNotifyURL,
		SecretFile: cfg.WebNotifySecret,
		Game:       cfg.WebNotifyGame,
		Version:    cfg.WebNotifyVersion,
		PlayersMax: cfg.WebNotifyMax,
	}
}

func toWebNotifyStatus(st webnotify.Status) model.WebNotifyStatus {
	return model.WebNotifyStatus{
		Enabled:       st.Enabled,
		Configured:    st.Configured,
		AutoMode:      st.AutoMode,
		State:         st.State,
		AutoState:     st.AutoState,
		Manual:        st.Manual,
		Note:          st.Note,
		PlayersOnline: st.PlayersOnline,
		PlayersMax:    st.PlayersMax,
		LastOK:        st.LastOK,
		LastError:     st.LastError,
		LastAt:        st.LastAt,
	}
}

func (c *Core) logWebNotify(level, text string) {
	// 通知器可能在引擎事件回调（引擎持锁）里被调用，日志放到独立 goroutine 避免锁顺序问题。
	go c.engine.LogGui("[站点推送] "+text, nil, level)
}

func (c *Core) onWebNotify(st webnotify.Status) {
	c.emit("webnotify", toWebNotifyStatus(st))
}

func (c *Core) onEngineEvent(event string, data any) {
	if event == "addrs" {
		if addrs, ok := data.([]model.AddrPair); ok {
			c.updateOwnPublicIPs(addrs)
		}
	}
	if event == "addrs-complete" {
		if addrs, ok := data.([]model.AddrPair); ok {
			copyAddrs := append([]model.AddrPair(nil), addrs...)
			go c.onAddressesComplete(copyAddrs)
		}
		go c.markWebOnline()
		go c.refreshProbeIPs(false)
	}
	if event == "players" {
		if list, ok := data.([]model.Player); ok {
			count, members := c.collectGamePlayers(list)
			c.webNotify.SetPlayers(count, members...)
			go c.refreshProbeIPs(false)
		}
	}
	if event == "status" {
		if m, ok := data.(map[string]any); ok {
			if rs, _ := m["runState"].(string); rs == "idle" || rs == "stopping" || rs == "partial" {
				c.webNotify.SetOffline("服务端已关闭")
				if rs == "idle" || rs == "stopping" {
					c.clearOwnPublicIPs()
				}
			}
		}
	}
	c.emit(event, data)
}

// updateOwnPublicIPs 记录本机映射得到的公网 IP，用于排除运营商公网 IP 的回连/自探测连接。
func (c *Core) updateOwnPublicIPs(addrs []model.AddrPair) {
	next := map[string]bool{}
	for _, a := range addrs {
		host := strings.TrimSpace(a.Public)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if ip := net.ParseIP(host); ip != nil {
			if key := normalizeIP(ip); key != "" {
				next[key] = true
			}
		}
	}
	c.webFilterMu.Lock()
	c.ownPublicIPs = next
	c.webFilterMu.Unlock()
}

func (c *Core) clearOwnPublicIPs() {
	c.webFilterMu.Lock()
	c.ownPublicIPs = map[string]bool{}
	c.webFilterMu.Unlock()
}

// refreshProbeIPs 解析内核端口探测所用的外部服务 IP，避免把它们当成游戏玩家。
func (c *Core) refreshProbeIPs(force bool) {
	c.webFilterMu.Lock()
	if !force && !c.probeResolvedAt.IsZero() && time.Since(c.probeResolvedAt) < 10*time.Minute {
		c.webFilterMu.Unlock()
		return
	}
	c.probeResolvedAt = time.Now()
	c.webFilterMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	found := map[string]bool{}
	for _, host := range []string{"ifconfig.co", "portcheck.transmissionbt.com"} {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			continue
		}
		for _, item := range ips {
			if key := normalizeIP(item.IP); key != "" {
				found[key] = true
			}
		}
	}
	if len(found) == 0 {
		return
	}
	c.webFilterMu.Lock()
	c.probeIPs = found
	c.webFilterMu.Unlock()
}

func normalizeIP(ip net.IP) string {
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	if v6 := ip.To16(); v6 != nil {
		return v6.String()
	}
	return ""
}

// isNonGameIP 排除回环、内网、链路本地、运营商 CGNAT 与保留地址等非游戏公网连接。
func isNonGameIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast() || v4.IsLinkLocalMulticast() ||
			v4.IsMulticast() || v4.IsUnspecified() {
			return true
		}
		// 100.64.0.0/10 运营商级 NAT（CGNAT）
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return true
		}
		if v4[0] == 0 || v4[0] >= 240 {
			return true
		}
		if v4[0] == 192 && v4[1] == 0 && (v4[2] == 0 || v4[2] == 2) {
			return true
		}
		if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
			return true
		}
		if v4[0] == 198 && v4[1] == 51 && v4[2] == 100 {
			return true
		}
		if v4[0] == 203 && v4[1] == 0 && v4[2] == 113 {
			return true
		}
		if v4[0] == 192 && v4[1] == 88 && v4[2] == 99 {
			return true
		}
		return false
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	return false
}

// collectGamePlayers 统计有效游戏连接数并收集去重后的成员 IP：
// 排除内网直连、本机公网 IP 回连与端口探测服务等非游戏 IP，同时用于在线人数与纪念相册成员识别。
func (c *Core) collectGamePlayers(players []model.Player) (int, []string) {
	c.webFilterMu.Lock()
	defer c.webFilterMu.Unlock()
	count := 0
	seen := map[string]bool{}
	members := make([]string, 0, len(players))
	for _, p := range players {
		if p.Direct || strings.EqualFold(p.Proto, "lan") {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(p.IP))
		if ip == nil || isNonGameIP(ip) {
			continue
		}
		key := normalizeIP(ip)
		if key == "" || c.ownPublicIPs[key] || c.probeIPs[key] {
			continue
		}
		count++
		if !seen[key] {
			seen[key] = true
			members = append(members, key)
		}
	}
	return count, members
}

// countGamePlayers 统计有效游戏连接数：排除内网直连、本机公网 IP 回连与端口探测服务等非游戏 IP。
func (c *Core) countGamePlayers(players []model.Player) int {
	count, _ := c.collectGamePlayers(players)
	return count
}

// markWebOnline 在隧道映射就绪后通知状态推送；started_at 取本次打洞启动时间（秒）。
func (c *Core) markWebOnline() {
	var startedAt int64
	if snap := c.engine.Snapshot(); snap.StartedAt != nil {
		startedAt = *snap.StartedAt / 1000
	}
	c.webNotify.SetOnline(startedAt)
}

func (c *Core) Snapshot() model.Snapshot {
	c.mu.Lock()
	cfg := c.cfg
	domain := c.domain
	nat := c.nat
	version := c.version
	theme := c.theme
	_ = theme
	c.mu.Unlock()
	base := c.engine.Snapshot()
	base.Blacklist = c.blacklist.List()
	if base.Logs == nil {
		base.Logs = []model.LogLine{}
	}
	if base.Addrs == nil {
		base.Addrs = []model.AddrPair{}
	}
	if base.Players == nil {
		base.Players = []model.Player{}
	}
	if base.Instances == nil {
		base.Instances = []model.Instance{}
	}
	webNotify := model.WebNotifyStatus{}
	if c.webNotify != nil {
		webNotify = toWebNotifyStatus(c.webNotify.Status())
	}
	if nat.Probes == nil {
		nat.Probes = []model.NatProbe{}
	}
	localIPs := localIPv4List()
	if localIPs == nil {
		localIPs = []string{}
	}
	return model.Snapshot{
		EngineSnapshot: base,
		Config:         cfg,
		Recipients:     config.RecipientsFromConfig(cfg),
		Domain:         domain,
		Nat:            nat,
		Version:        version,
		Kernel:         "zerolstun",
		KernelVersion:  c.engine.KernelVersion(),
		LocalIPs:       localIPs,
		Paths: map[string]string{
			"root":   c.paths.Root,
			"data":   c.paths.DataDir,
			"logs":   c.paths.LogsDir,
			"config": c.paths.ConfigPath,
		},
		WebNotify: webNotify,
	}
}

func (c *Core) Save(patch map[string]any) (model.Config, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if patch != nil {
		raw, err := json.Marshal(c.cfg)
		if err != nil {
			return c.cfg, err
		}
		var merged map[string]any
		if err := json.Unmarshal(raw, &merged); err != nil {
			return c.cfg, err
		}
		for key, value := range patch {
			if key == "bind_port_ack" || key == "schema" {
				continue
			}
			if _, ok := merged[key]; ok {
				merged[key] = value
			}
		}
		merged["schema"] = 1
		raw, err = json.Marshal(merged)
		if err != nil {
			return c.cfg, err
		}
		var next model.Config
		if err := json.Unmarshal(raw, &next); err != nil {
			return c.cfg, fmt.Errorf("配置字段类型不正确：%v", err)
		}
		next.Extra = c.cfg.Extra
		next.BindPortAck = c.cfg.BindPortAck
		c.cfg = next
	}
	c.cfg.NotifyMailTo = strings.TrimSpace(c.cfg.NotifyMailTo)
	if err := config.SaveConfig(c.paths.ConfigPath, c.cfg); err != nil {
		return c.cfg, err
	}
	if c.engine.RunState() == "idle" {
		c.engine.SetConfig(c.cfg)
	}
	if c.webNotify != nil {
		c.webNotify.UpdateConfig(webnotifyConfig(c.cfg))
	}
	cfg := c.cfg
	go c.emit("config", cfg)
	return cfg, nil
}

func (c *Core) Start() (map[string]any, error) {
	c.clearAutoNotify()
	c.mu.Lock()
	c.notified = false
	c.domain = model.DomainStatus{Host: c.cfg.Domain, State: "idle"}
	cfg := c.cfg
	domain := c.domain
	c.mu.Unlock()
	if err := config.SaveConfig(c.paths.ConfigPath, cfg); err != nil {
		return nil, err
	}
	c.emit("domain", domain)
	if err := c.engine.Start(cfg); err != nil {
		return nil, err
	}
	runState := c.engine.RunState()
	return map[string]any{
		"ok":        runState == "running",
		"runState":  runState,
		"instances": c.engine.Snapshot().Instances,
	}, nil
}

func (c *Core) Stop() (bool, error) {
	c.clearAutoNotify()
	if err := c.engine.Stop(); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Core) Retry() ([]int, error) {
	return c.engine.RetryFailed(), nil
}

func (c *Core) Disconnect(key string) (bool, error) {
	return c.engine.DisconnectPlayer(key), nil
}

func (c *Core) ClearSamples() (bool, error) {
	c.engine.ClearSamples()
	return true, nil
}

func (c *Core) Ban(ip string, seconds *int) ([]model.BlacklistEntry, error) {
	return c.engine.Ban(ip, seconds), nil
}

func (c *Core) Unban(ip string) ([]model.BlacklistEntry, error) {
	return c.engine.Unban(ip), nil
}

func (c *Core) ClearBlacklist() ([]model.BlacklistEntry, error) {
	return c.engine.ClearBlacklist(), nil
}

func (c *Core) CheckDomain(hostArg, ipArg string) (model.DomainStatus, error) {
	host := config.NormalizeDomain(hostArg)
	if host == "" {
		host = config.NormalizeDomain(c.cfg.Domain)
	}
	if !validDomainName(host) {
		c.mu.Lock()
		c.domain = model.DomainStatus{Host: host, State: "error", Message: "域名格式不正确"}
		status := c.domain
		c.mu.Unlock()
		c.emit("domain", status)
		return status, nil
	}
	c.mu.Lock()
	c.domain = model.DomainStatus{Host: host, State: "checking"}
	checking := c.domain
	cfg := c.cfg
	c.mu.Unlock()
	c.emit("domain", checking)
	target := ipArg
	if target == "" {
		if addrs := c.engine.Addrs(); len(addrs) > 0 {
			target, _ = splitHostPort(addrs[0].Public)
		}
	}
	ips, _ := dns.ResolveA(host)
	resolved := ""
	if len(ips) > 0 {
		resolved = ips[0]
	}
	state := "error"
	if target != "" {
		if resolved == target {
			state = "ok"
		} else {
			state = "stale"
		}
	} else if resolved != "" {
		state = "ok"
	}
	message := "解析失败"
	switch state {
	case "ok":
		message = "已就绪"
	case "stale":
		message = "解析还是 " + resolved
	}
	var srvHost, srvResolved, srvState string
	if cfg.SRVEnable {
		srvState = "idle"
		srvHost = config.NormalizeDomain(cfg.SRVDomain)
		if srvHost == "" {
			srvHost = host
		}
		switch {
		case !validDomainName(srvHost):
			srvState = "error"
		case srvHost == host:
			srvResolved, srvState = resolved, state
		default:
			srvIPs, _ := dns.ResolveA(srvHost)
			if len(srvIPs) == 0 {
				srvState = "error"
			} else {
				srvResolved = srvIPs[0]
				srvState = srvTargetVerdict(srvResolved, target)
			}
		}
	}
	c.mu.Lock()
	c.domain = model.DomainStatus{
		Host: host, State: state, Resolved: resolved, Message: message,
		SRVHost: srvHost, SRVResolved: srvResolved, SRVState: srvState,
	}
	status := c.domain
	c.mu.Unlock()
	c.emit("domain", status)
	if state == "stale" {
		c.engine.LogGui(fmt.Sprintf("[GUI] 域名 %s 解析仍是 %s，与本次公网 IP %s 不一致", host, resolved, target), nil, "warn")
	}
	switch srvState {
	case "error":
		c.engine.LogGui(fmt.Sprintf("[GUI] SRV 目标域名 %s 无法解析：SRV 记录只负责指向端口，目标域名本身还要有 A/AAAA 或 CNAME 记录", srvHost), nil, "warn")
	case "stale":
		c.engine.LogGui(fmt.Sprintf("[GUI] SRV 目标域名 %s 解析为 %s，与本次公网 IP %s 不一致", srvHost, srvResolved, target), nil, "warn")
	}
	return status, nil
}

// srvTargetVerdict 判断 SRV 目标域名解析出的 IP 是否与本次公网 IP 一致。
// 解析为空时调用方不给 verdict；没有当前公网 IP 可比较时只要求可解析。
func srvTargetVerdict(resolved, target string) string {
	if resolved == "" {
		return "error"
	}
	if target == "" || resolved == target {
		return "ok"
	}
	return "stale"
}

func splitHostPort(addr string) (string, string) {
	idx := strings.LastIndex(addr, ":")
	if idx < 0 {
		return addr, ""
	}
	return addr[:idx], addr[idx+1:]
}

func (c *Core) RunNat() (model.NatReport, error) {
	c.mu.Lock()
	if c.nat.Running {
		report := c.nat
		c.mu.Unlock()
		return report, nil
	}
	c.nat = model.NatReport{Running: true, Done: false, Probes: []model.NatProbe{}}
	running := c.nat
	c.mu.Unlock()
	c.emit("nat", running)
	c.engine.LogGui("[GUI] 开始 NAT 类型检测", nil, "gui")
	report, err := zerolstun.RunNatProbe(c.paths.ZerolstunExe, "", 1500, 15, func(line string) {
		c.engine.LogGui("[GUI] "+line, nil, "muted")
	})
	if err != nil {
		c.mu.Lock()
		c.nat = model.NatReport{
			Running: false, Done: true, Verdict: nil,
			Title: "检测失败", Detail: err.Error(), Probes: []model.NatProbe{},
		}
		failed := c.nat
		c.mu.Unlock()
		c.engine.LogGui("[GUI] NAT 检测失败："+err.Error(), nil, "error")
		c.emit("nat", failed)
		return failed, nil
	}
	now := time.Now().UnixMilli()
	report.At = &now
	c.mu.Lock()
	c.nat = report
	c.mu.Unlock()
	verdict := "无法确定"
	if report.Verdict != nil {
		verdict = *report.Verdict
	}
	c.engine.LogGui("[GUI] NAT 检测结论："+verdict, nil, "gui")
	c.emit("nat", report)
	return report, nil
}

type addressInfo struct {
	Addrs    []model.AddrPair
	Missing  []int
	Domain   string
	DomainOk bool
}

func (c *Core) currentAddresses() addressInfo {
	addrs := c.engine.Addrs()
	ports := c.engine.RunPorts()
	var missing []int
	for _, p := range ports {
		if p <= 0 {
			continue
		}
		found := false
		for _, a := range addrs {
			if a.Port == p {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, p)
		}
	}
	domain := ""
	if c.cfg.Mode != "test" {
		domain = config.NormalizeDomain(c.cfg.Domain)
	}
	c.mu.Lock()
	domainState := c.domain
	c.mu.Unlock()
	domainOk := false
	if domain != "" && domainState.State == "ok" && len(addrs) > 0 {
		ip, _ := splitHostPort(addrs[0].Public)
		domainOk = domainState.Resolved == ip
	}
	return addressInfo{Addrs: addrs, Missing: missing, Domain: domain, DomainOk: domainOk}
}

func (c *Core) Notify(mode string) (notify.SendResult, error) {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if problem := notify.Validate(cfg); problem != "" {
		return notify.SendResult{}, errors.New(problem)
	}
	info := c.currentAddresses()
	if mode != "test" && len(info.Addrs) == 0 {
		return notify.SendResult{}, errors.New("还没有拿到公网地址，先等打洞成功。")
	}
	result, err := notify.SendNotification(notify.SendOptions{
		Paths: c.paths, Config: cfg, Mode: mode,
		Addrs: info.Addrs, Missing: info.Missing,
		Domain: info.Domain, DomainOk: info.DomainOk,
		Game: c.gameName(),
	})
	if err != nil {
		return result, err
	}
	c.engine.LogGui("[GUI] 通知已发送："+result.Detail, nil, "gui")
	if mode != "test" {
		c.mu.Lock()
		c.notified = true
		c.mu.Unlock()
	}
	if mode == "auto" {
		c.emit("notify", map[string]any{"ok": true, "detail": result.Detail, "mode": mode})
	}
	return result, nil
}

func (c *Core) Resend(email string) (notify.SendResult, error) {
	if strings.TrimSpace(email) == "" {
		return notify.SendResult{}, errors.New("收件人为空。")
	}
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if problem := notify.Validate(cfg); problem != "" {
		return notify.SendResult{}, errors.New(problem)
	}
	info := c.currentAddresses()
	if len(info.Addrs) == 0 {
		return notify.SendResult{}, errors.New("还没有拿到公网地址，先等打洞成功。")
	}
	result, err := notify.SendNotification(notify.SendOptions{
		Paths: c.paths, Config: cfg, Mode: "send",
		Addrs: info.Addrs, Missing: info.Missing,
		Domain: info.Domain, DomainOk: info.DomainOk,
		Game: c.gameName(), RecipientsOverride: []string{email},
	})
	if err != nil {
		return result, err
	}
	c.engine.LogGui(fmt.Sprintf("[GUI] 已单独重发给 %s：%s", email, result.Detail), nil, "gui")
	return result, nil
}

func (c *Core) gameName() string {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if g := strings.TrimSpace(cfg.CustomGame); g != "" {
		return g
	}
	// 与旧版 presets.js 一致的常见游戏名推断（简化：仅用于通知里的游戏名）。
	ports := config.SplitList(cfg.TargetPort)
	key := strings.Join(ports, ",")
	presets := map[string]string{
		"25565": "我的世界（Java 版）", "19132": "我的世界（基岩版）", "7777": "泰拉瑞亚",
		"27015": "求生之路 2 / CS2", "24642": "星露谷物语", "8211": "幻兽帕鲁",
		"22023": "Among Us", "2456,2457": "瓦尔海姆", "16261,16262": "僵尸毁灭工程",
		"10999,11000": "饥荒联机版", "15636,15637": "雾锁王国", "7777,7778,27015": "方舟：生存进化",
	}
	return presets[key]
}

func (c *Core) onAddressesComplete(addrs []model.AddrPair) {
	if len(addrs) == 0 {
		return
	}
	c.mu.Lock()
	cfg := c.cfg
	notified := c.notified
	c.mu.Unlock()
	if cfg.Mode == "test" {
		return
	}
	domain := config.NormalizeDomain(cfg.Domain)
	ip, _ := splitHostPort(addrs[0].Public)
	if domain != "" {
		_, _ = c.CheckDomain(domain, ip)
	}
	if notified {
		return
	}
	if cfg.NotifyKind == "" || cfg.NotifyKind == "off" {
		return
	}
	if problem := notify.Validate(cfg); problem != "" {
		c.engine.LogGui("[GUI] 通知配置不完整，本次不自动发送", nil, "warn")
		return
	}
	c.mu.Lock()
	if c.autoNotifyTimer != nil {
		c.autoNotifyTimer.Stop()
	}
	c.autoNotifyTimer = time.AfterFunc(2*time.Second, func() {
		c.mu.Lock()
		notified := c.notified
		c.mu.Unlock()
		if notified {
			return
		}
		state := c.engine.RunState()
		if state != "running" && state != "partial" {
			return
		}
		anyAlive := false
		for _, inst := range c.engine.Snapshot().Instances {
			if inst.Alive {
				anyAlive = true
				break
			}
		}
		if !anyAlive {
			return
		}
		if _, err := c.Notify("auto"); err != nil {
			c.engine.LogGui("[GUI] 自动发送通知失败："+err.Error(), nil, "warn")
			return
		}
		c.mu.Lock()
		c.notified = true
		c.mu.Unlock()
		c.engine.LogGui("[GUI] 开服通知已自动发送", nil, "gui")
	})
	c.mu.Unlock()
}

func (c *Core) clearAutoNotify() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.autoNotifyTimer != nil {
		c.autoNotifyTimer.Stop()
		c.autoNotifyTimer = nil
	}
}

func (c *Core) BrandIcon() map[string]any {
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	name := strings.TrimSpace(cfg.NotifyBrandIcon)
	if name == "" {
		name = "brand_icon.png"
	}
	file := name
	if !filepath.IsAbs(file) {
		file = filepath.Join(c.paths.DataDir, file)
	}
	result := map[string]any{"name": name, "dataUrl": ""}
	st, err := os.Stat(file)
	if err != nil || st.IsDir() || st.Size() > 2*1024*1024 {
		return result
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return result
	}
	mimeType := "image/png"
	switch strings.ToLower(filepath.Ext(file)) {
	case ".jpg", ".jpeg":
		mimeType = "image/jpeg"
	case ".gif":
		mimeType = "image/gif"
	}
	result["dataUrl"] = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
	return result
}

func (c *Core) PickBrandIcon() (map[string]any, error) {
	app := c.App()
	if app == nil {
		return nil, errors.New("头像选择只在桌面版可用")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle("选择邮件头像").
		AddFilter("图片", "*.png;*.jpg;*.jpeg;*.gif").
		PromptForSingleSelection()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return map[string]any{"canceled": true}, nil
	}
	img, err := decodeIcon(path)
	if err != nil {
		return nil, errors.New("无法读取这个图片文件，请换一张 PNG/JPG")
	}
	pngBytes := cropResizeIcon(img, 160)
	name := "brand_icon.png"
	target := filepath.Join(c.paths.DataDir, name)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(target, pngBytes, 0o644); err != nil {
		return nil, err
	}
	if _, err := c.Save(map[string]any{"notify_brand_icon": name}); err != nil {
		return nil, err
	}
	return map[string]any{
		"canceled": false,
		"name":     name,
		"dataUrl":  "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
	}, nil
}

func (c *Core) ExportDiagnostics() (map[string]any, error) {
	app := c.App()
	now := time.Now()
	suggested := fmt.Sprintf("ZerolSTUN诊断_%s.zip", now.Format("20060102_150405"))
	desktop := filepath.Join(userHomeDir(), "Desktop")
	if st, err := os.Stat(desktop); err != nil || !st.IsDir() {
		desktop = c.paths.Root
	}
	outFile := filepath.Join(desktop, suggested)
	if app != nil {
		picked, err := app.Dialog.SaveFile().
			SetMessage("导出诊断包").
			SetDirectory(desktop).
			SetFilename(suggested).
			AddFilter("ZIP", "*.zip").
			PromptForSingleSelection()
		if err != nil {
			return nil, err
		}
		if picked == "" {
			return map[string]any{"canceled": true}, nil
		}
		outFile = picked
	}
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	result, err := diagnostics.Build(c.paths, cfg, c.engine, c.version, outFile)
	if err != nil {
		return nil, err
	}
	c.engine.LogGui("[GUI] 诊断包已导出："+outFile, nil, "gui")
	showInFolder(outFile)
	return map[string]any{"canceled": false, "path": result["path"], "files": result["files"]}, nil
}

func userHomeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

func (c *Core) OpenPath(kind string) string {
	target := c.paths.Root
	switch kind {
	case "logs":
		target = c.paths.LogsDir
	case "data", "root":
		target = c.paths.Root
	case "config":
		target = c.paths.ConfigPath
	case "help":
		help := filepath.Join(c.paths.Root, "使用说明.md")
		if _, err := os.Stat(help); err == nil {
			target = help
		} else {
			target = c.paths.Root
		}
	default:
		return "不认识的路径类型：" + kind
	}
	openTarget(target)
	return ""
}

func (c *Core) OpenExternal(url string) error {
	lower := strings.ToLower(strings.TrimSpace(url))
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "mailto:") {
		return errors.New("只允许打开 http/https/mailto 链接")
	}
	return openExternal(url)
}

func (c *Core) SetTheme(theme string) string {
	if theme != "dark" {
		theme = "light"
	}
	c.mu.Lock()
	c.theme = theme
	c.mu.Unlock()
	app := c.App()
	if app != nil {
		if win := app.Window.Current(); win != nil {
			if theme == "dark" {
				win.SetBackgroundColour(application.NewRGB(11, 15, 23))
			} else {
				win.SetBackgroundColour(application.NewRGB(243, 245, 249))
			}
		}
	}
	return theme
}

func (c *Core) Command(typ string, payload map[string]any) (any, error) {
	switch typ {
	case "config:save":
		return c.Save(payload)
	case "start":
		return c.Start()
	case "stop":
		return c.Stop()
	case "retry":
		return c.Retry()
	case "player:disconnect":
		key, _ := payload["key"].(string)
		return c.Disconnect(key)
	case "players:clear-samples":
		return c.ClearSamples()
	case "player:ban":
		ip, _ := payload["ip"].(string)
		var seconds *int
		if v, ok := payload["seconds"]; ok && v != nil {
			if n, ok2 := toInt(v); ok2 {
				seconds = &n
			}
		}
		return c.Ban(ip, seconds)
	case "blacklist:remove":
		ip, _ := payload["ip"].(string)
		return c.Unban(ip)
	case "blacklist:clear":
		return c.ClearBlacklist()
	case "domain:check":
		host, _ := payload["host"].(string)
		ip, _ := payload["ip"].(string)
		return c.CheckDomain(host, ip)
	case "nat:run":
		return c.RunNat()
	case "notify:test":
		return c.Notify("test")
	case "notify:send":
		return c.Notify("send")
	case "notify:resend":
		email, _ := payload["email"].(string)
		return c.Resend(email)
	case "webnotify:manual":
		state, _ := payload["state"].(string)
		note, _ := payload["note"].(string)
		if err := c.webNotify.SetManualState(state, note); err != nil {
			return nil, err
		}
		return toWebNotifyStatus(c.webNotify.Status()), nil
	case "webnotify:push":
		if err := c.webNotify.PushNow(); err != nil {
			return nil, err
		}
		return toWebNotifyStatus(c.webNotify.Status()), nil
	case "open:help":
		return c.OpenPath("help"), nil
	default:
		return nil, fmt.Errorf("未知命令：%s", typ)
	}
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case int:
		return x, true
	case int64:
		return int(x), true
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	}
	return 0, false
}

func (c *Core) Shutdown() {
	c.clearAutoNotify()
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	_ = config.SaveConfig(c.paths.ConfigPath, cfg)
	_ = c.engine.Stop()
	if c.webNotify != nil {
		c.webNotify.Shutdown()
	}
	c.engine.Dispose()
}

func localIPv4List() []string {
	ifaces, err := netInterfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, list := range ifaces {
		for _, item := range list {
			if item.family == "IPv4" && !item.internal {
				out = append(out, item.address)
			}
		}
	}
	return out
}
