package webnotify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Source 是通用状态推送协议里游戏服来源的固定取值。
	Source = "game"
	// MaxBody 与接收端上限一致（256 KiB）。
	MaxBody = 256 * 1024
	// HeartbeatInterval 在线期间的心跳间隔（协议要求 10–15 秒）。
	HeartbeatInterval = 12 * time.Second
	// DefaultTimeout 单次推送超时。
	DefaultTimeout = 5 * time.Second
	// maxMemberIPs 与接收端 member_ips 上限一致，避免成员 IP 过多导致整条推送被拒。
	maxMemberIPs = 512

	// 内部状态：在线/离线/繁忙自动判断；维护/更新、停服手动推送。
	StateOnline      = "online"
	StateOffline     = "offline"
	StateBusy        = "busy"
	StateMaintenance = "maintenance"
	StateClosed      = "closed"
)

var (
	minRetryDelay = 1500 * time.Millisecond
	maxRetryDelay = 30 * time.Second
)

// Config 来自本地配置；默认不内置任何地址、路径或密钥。
// ManualMode 为 false（零值）时使用自动模式；为 true 时改由手动推送维护/停服。
type Config struct {
	Enabled    bool
	ManualMode bool
	URL        string
	SecretFile string
	Game       string
	Version    string
	PlayersMax string
}

// Status 是给界面展示的运行状态（不包含地址、路径或密钥）。
type Status struct {
	Enabled       bool   `json:"enabled"`
	Configured    bool   `json:"configured"`
	AutoMode      bool   `json:"autoMode"`
	State         string `json:"state"`
	AutoState     string `json:"autoState"`
	Manual        bool   `json:"manual"`
	Note          string `json:"note"`
	PlayersOnline int    `json:"playersOnline"`
	PlayersMax    int    `json:"playersMax"`
	LastOK        bool   `json:"lastOk"`
	LastError     string `json:"lastError"`
	LastAt        int64  `json:"lastAt"`
}

// ValidState 判断对外展示的五种状态是否合法。
func ValidState(state string) bool {
	switch state {
	case StateOnline, StateOffline, StateBusy, StateMaintenance, StateClosed:
		return true
	}
	return false
}

type wirePlayers struct {
	Online int `json:"online"`
	Max    int `json:"max"`
}

type wirePayload struct {
	Game      string       `json:"game,omitempty"`
	State     string       `json:"state"`
	StartedAt *int64       `json:"started_at,omitempty"`
	Players   *wirePlayers `json:"players,omitempty"`
	Version   string       `json:"version,omitempty"`
	Note      string       `json:"note,omitempty"`
	MemberIPs []string     `json:"member_ips,omitempty"`
}

type safeError struct{ text string }

func (e *safeError) Error() string { return e.text }

func safeErrText(err error) string {
	if err == nil {
		return ""
	}
	var se *safeError
	if errors.As(err, &se) {
		return se.text
	}
	return "发送出错"
}

// Notifier 在后台把当前状态快照推送到配置的地址；未配置地址/密钥时不会发出任何请求。
type Notifier struct {
	mu         sync.Mutex
	cfg        Config
	configured bool
	effective  bool

	manualMode bool
	autoOnline bool
	autoState  string
	autoNote   string

	manualState string
	manualNote  string

	players   int
	startedAt int64

	// memberIPs 记录本次运行期间连接过游戏的有效玩家 IP（按首次出现顺序、去重、上限 maxMemberIPs），
	// 每次推送都带上，接收端按游戏永久累积成员。
	memberIPs  []string
	memberSeen map[string]bool

	dirty         bool
	gen           uint64
	fails         int
	retryAt       time.Time
	nextHeartbeat time.Time

	lastOK          bool
	lastError       string
	lastAt          int64
	lastLoggedState string
	warned          bool

	closing bool
	closed  bool

	heartbeat time.Duration
	client    *http.Client
	logFn     func(level, text string)
	onChange  func(Status)
	wakeCh    chan struct{}
	doneCh    chan struct{}
}

// New 创建通知器并启动后台循环。logFn 可异步落日志；onChange 用于把状态同步给界面。
func New(cfg Config, logFn func(level, text string), onChange func(Status)) *Notifier {
	cfg = normalizeConfig(cfg)
	n := &Notifier{
		cfg:        cfg,
		configured: configComplete(cfg),
		manualMode: cfg.ManualMode,
		autoState:  StateOffline,
		heartbeat:  HeartbeatInterval,
		logFn:      logFn,
		onChange:   onChange,
		wakeCh:     make(chan struct{}, 1),
		doneCh:     make(chan struct{}),
		client: &http.Client{
			Timeout: DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	n.effective = cfg.Enabled && n.configured
	if n.effective {
		n.log("gui", "站点状态推送已启用")
	} else if cfg.Enabled && !n.configured {
		n.warned = true
		n.log("warn", "站点状态推送已开启：缺少推送地址或密钥文件")
	}
	go n.loop()
	return n
}

func normalizeConfig(cfg Config) Config {
	cfg.URL = cleanText(cfg.URL, 512)
	cfg.SecretFile = cleanText(cfg.SecretFile, 1024)
	cfg.Game = normalizeGame(cfg.Game)
	cfg.Version = cleanText(cfg.Version, 40)
	cfg.PlayersMax = cleanNonNegInt(cfg.PlayersMax)
	return cfg
}

// normalizeGame 按接收端约定整理推送标识：小写字母/数字/连字符，首字符不能是连字符，最多 32 位。
func normalizeGame(raw string) string {
	s := strings.ToLower(cleanText(raw, 64))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			if r == '-' && b.Len() == 0 {
				continue
			}
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

// cleanText 去掉首尾空白以及资源管理器「复制文件地址」带的一对引号。
func cleanText(raw string, limit int) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == s[len(s)-1] && (s[0] == '"' || s[0] == '\'') {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if limit > 0 && len([]rune(s)) > limit {
		s = string([]rune(s)[:limit])
	}
	return s
}

func cleanNonNegInt(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if len(s) > 9 {
		s = s[len(s)-9:]
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func configComplete(cfg Config) bool {
	if cfg.URL == "" || cfg.SecretFile == "" {
		return false
	}
	if strings.ContainsAny(cfg.URL, "\r\n\t ") {
		return false
	}
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func sanitizeNote(note string) string {
	s := strings.TrimSpace(note)
	if len([]rune(s)) > 200 {
		s = string([]rune(s)[:200])
	}
	return s
}

func (n *Notifier) log(level, text string) {
	if n.logFn != nil {
		n.logFn(level, text)
	}
}

func (n *Notifier) signal() {
	select {
	case n.wakeCh <- struct{}{}:
	default:
	}
}

func (n *Notifier) maxPlayersLocked() int {
	if n.cfg.PlayersMax == "" {
		return 0
	}
	v, _ := strconv.Atoi(n.cfg.PlayersMax)
	if v < 0 {
		return 0
	}
	return v
}

func (n *Notifier) computeAutoStateLocked() string {
	if !n.autoOnline {
		return StateOffline
	}
	maxPlayers := n.maxPlayersLocked()
	if maxPlayers > 0 && n.players >= maxPlayers {
		return StateBusy
	}
	return StateOnline
}

func (n *Notifier) effectiveStateLocked() string {
	if n.manualMode && n.manualState != "" {
		return n.manualState
	}
	return n.autoState
}

func (n *Notifier) effectiveNoteLocked() string {
	if n.manualMode {
		return n.manualNote
	}
	switch n.autoState {
	case StateBusy:
		return ""
	case StateOffline:
		return n.autoNote
	default:
		return ""
	}
}

func (n *Notifier) statusLocked() Status {
	return Status{
		Enabled:       n.effective,
		Configured:    n.configured,
		AutoMode:      !n.manualMode,
		State:         n.effectiveStateLocked(),
		AutoState:     n.autoState,
		Manual:        n.manualMode,
		Note:          n.effectiveNoteLocked(),
		PlayersOnline: n.players,
		PlayersMax:    n.maxPlayersLocked(),
		LastOK:        n.lastOK,
		LastError:     n.lastError,
		LastAt:        n.lastAt,
	}
}

// Status 返回当前运行状态快照。
func (n *Notifier) Status() Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.statusLocked()
}

// UpdateConfig 热更新配置（保存配置时调用）。关闭时尽量补发一次 offline。
func (n *Notifier) UpdateConfig(cfg Config) {
	cfg = normalizeConfig(cfg)
	var logs [][2]string
	var offline *Config
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	old := n.cfg
	oldEffective := n.effective
	oldManualMode := n.manualMode
	oldEffState := n.effectiveStateLocked()
	oldEffNote := n.effectiveNoteLocked()
	n.cfg = cfg
	n.configured = configComplete(cfg)

	switch {
	case old.Enabled && !cfg.Enabled:
		// 明确关闭：尽量通知接收端离线，避免页面残留在线状态。
		if oldEffective && n.effectiveStateLocked() != StateOffline {
			c := old
			offline = &c
		}
		n.manualMode = cfg.ManualMode
		// 保留 autoOnline / startedAt / players，便于隧道仍在运行时重新启用后立即恢复在线推送；
		// 展示状态先置为离线，重新启用时按当前自动状态重新计算。
		n.autoState = StateOffline
		n.autoNote = ""
		n.manualState = ""
		n.manualNote = ""
		n.memberIPs = nil
		n.memberSeen = nil
		n.dirty = false
		n.nextHeartbeat = time.Time{}
		n.retryAt = time.Time{}
		n.fails = 0
		n.lastLoggedState = ""
		n.effective = false
		if oldEffective {
			logs = append(logs, [2]string{"gui", "站点状态推送已关闭"})
		}
	case cfg.Enabled && !n.configured:
		// 地址或密钥不完整时等同关闭推送：清空成员列表，避免恢复后带上旧成员。
		n.effective = false
		n.manualMode = cfg.ManualMode
		n.memberIPs = nil
		n.memberSeen = nil
		if !n.warned {
			n.warned = true
			logs = append(logs, [2]string{"warn", "站点状态推送已开启：缺少推送地址或密钥文件"})
		}
	case cfg.Enabled && n.configured:
		n.effective = true
		n.warned = false
		if !oldEffective {
			logs = append(logs, [2]string{"gui", "站点状态推送已启用"})
		}
		n.manualMode = cfg.ManualMode
		if n.autoOnline {
			n.autoState = n.computeAutoStateLocked()
		}
		modeChanged := oldManualMode != n.manualMode
		configChanged := !oldEffective || old.URL != cfg.URL || old.SecretFile != cfg.SecretFile || old.Game != cfg.Game ||
			old.Version != cfg.Version || old.PlayersMax != cfg.PlayersMax
		if !oldEffective || old.URL != cfg.URL || old.SecretFile != cfg.SecretFile || old.Game != cfg.Game {
			// 重新启用或推送目标/游戏标识变更后，旧目标的成员 IP 不能带到新目标。
			n.memberIPs = nil
			n.memberSeen = nil
		}
		if modeChanged {
			if n.manualMode {
				// 关闭自动模式：保持当前状态，后续只接受手动维护/停服推送，自动事件不再覆盖。
				if n.manualState == "" {
					n.manualState = oldEffState
					n.manualNote = oldEffNote
				}
			} else {
				// 打开自动模式：清除手动状态，恢复程序自动判断并立即推送。
				n.manualState = ""
				n.manualNote = ""
				n.autoState = n.computeAutoStateLocked()
				n.dirty = true
				n.gen++
			}
		}
		if modeChanged || configChanged {
			n.fails = 0
			n.retryAt = time.Time{}
		}
		if configChanged && n.effectiveStateLocked() != StateOffline {
			n.dirty = true
			n.gen++
		}
	default:
		n.effective = false
		n.manualMode = cfg.ManualMode
		n.memberIPs = nil
		n.memberSeen = nil
	}
	status := n.statusLocked()
	onChange := n.onChange
	n.mu.Unlock()

	for _, item := range logs {
		n.log(item[0], item[1])
	}
	if offline != nil {
		go n.sendOfflineBestEffort(*offline)
	}
	n.signal()
	if onChange != nil {
		onChange(status)
	}
}

func (n *Notifier) sendOfflineBestEffort(cfg Config) {
	payload := wirePayload{Game: cfg.Game, State: "offline", Note: "服务端已关闭"}
	_ = n.send(payload, cfg, 2*time.Second)
}

// SetOnline 在隧道映射就绪、服务进入在线时调用；繁忙与否由连接数自动判断。
func (n *Notifier) SetOnline(startedAt int64) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	if n.autoOnline {
		if n.startedAt <= 0 && startedAt > 0 {
			n.startedAt = startedAt
		}
		n.mu.Unlock()
		return
	}
	if startedAt <= 0 {
		startedAt = time.Now().Unix()
	}
	n.autoOnline = true
	n.autoNote = ""
	n.startedAt = startedAt
	n.autoState = n.computeAutoStateLocked()
	if n.effective && !n.manualMode {
		n.dirty = true
		n.gen++
		n.fails = 0
		n.retryAt = time.Time{}
	}
	status := n.statusLocked()
	onChange := n.onChange
	n.mu.Unlock()
	n.signal()
	if onChange != nil {
		onChange(status)
	}
}

// SetOffline 在服务关闭/隧道停止时调用；手动维护/停服状态不被自动覆盖。
func (n *Notifier) SetOffline(note string) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	wasOnline := n.autoOnline
	oldState := n.autoState
	oldPlayers := n.players
	oldNote := n.autoNote
	n.autoOnline = false
	n.autoState = StateOffline
	n.autoNote = sanitizeNote(note)
	n.startedAt = 0
	n.players = 0
	changed := wasOnline || oldState != StateOffline || oldPlayers != 0 || oldNote != n.autoNote
	if changed && n.effective && !n.manualMode {
		n.dirty = true
		n.gen++
		n.fails = 0
		n.retryAt = time.Time{}
	}
	if !n.manualMode || n.manualState == "" || n.manualState == StateOffline {
		n.nextHeartbeat = time.Time{}
	}
	status := n.statusLocked()
	onChange := n.onChange
	n.mu.Unlock()
	n.signal()
	if onChange != nil {
		onChange(status)
	}
}

// normalizeMemberIP 归一化玩家来源 IP：IPv4 映射地址还原 IPv4，IPv6 使用规范压缩写法；非法地址忽略。
func normalizeMemberIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}

// SetPlayers 更新游戏连接数与当前在线玩家 IP（由调用方过滤掉自身公网、探测服务、内网与非游戏连接）。
// 成员 IP 在本次运行期间累积去重（连接过即保留），随每次推送带给接收端。
func (n *Notifier) SetPlayers(count int, memberIPs ...string) {
	if count < 0 {
		count = 0
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	addedMembers := false
	// 仅在推送实际生效（已启用且地址/密钥完整）时累积成员 IP；关闭或配置不完整期间不收集，恢复后从新连接重新累积。
	if n.effective {
		for _, raw := range memberIPs {
			ip := normalizeMemberIP(raw)
			if ip == "" || n.memberSeen[ip] {
				continue
			}
			if len(n.memberIPs) >= maxMemberIPs {
				break
			}
			if n.memberSeen == nil {
				n.memberSeen = make(map[string]bool)
			}
			n.memberSeen[ip] = true
			n.memberIPs = append(n.memberIPs, ip)
			addedMembers = true
		}
	}
	if n.players == count && !addedMembers {
		n.mu.Unlock()
		return
	}
	n.players = count
	if n.autoOnline {
		n.autoState = n.computeAutoStateLocked()
	}
	if n.effective && !n.manualMode && n.autoState != StateOffline {
		// 人数变化、在线/繁忙切换与新成员 IP 都尽快推送；保留已有失败退避，避免失败时高频重试。
		n.dirty = true
		n.gen++
	}
	status := n.statusLocked()
	onChange := n.onChange
	n.mu.Unlock()
	n.signal()
	if onChange != nil {
		onChange(status)
	}
}

// SetManualState 手动推送：维护/更新（maintenance）或停服（closed）。
func (n *Notifier) SetManualState(state, note string) error {
	st := strings.ToLower(strings.TrimSpace(state))
	if st != StateMaintenance && st != StateClosed {
		return errors.New("手动状态只能是 maintenance（维护/更新）或 closed（停服）")
	}
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return errors.New("程序正在退出")
	}
	if !n.effective {
		n.mu.Unlock()
		return errors.New("请先启用状态推送，并填写推送地址和密钥文件")
	}
	if !n.manualMode {
		n.mu.Unlock()
		return errors.New("自动模式已开启，请先关闭自动模式再手动推送")
	}
	n.manualState = st
	n.manualNote = sanitizeNote(note)
	n.dirty = true
	n.gen++
	n.fails = 0
	n.retryAt = time.Time{}
	status := n.statusLocked()
	onChange := n.onChange
	n.mu.Unlock()
	n.signal()
	if onChange != nil {
		onChange(status)
	}
	return nil
}

// PushNow 立即重发当前完整快照。
func (n *Notifier) PushNow() error {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return errors.New("程序正在退出")
	}
	if !n.effective {
		n.mu.Unlock()
		return errors.New("请先启用状态推送，并填写推送地址和密钥文件")
	}
	n.dirty = true
	n.gen++
	n.fails = 0
	n.retryAt = time.Time{}
	n.mu.Unlock()
	n.signal()
	return nil
}

// Shutdown 退出前尽量补发一次 offline，并等待后台循环结束（超时则不强求）。
func (n *Notifier) Shutdown() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closing = true
	if n.effective && n.effectiveStateLocked() != StateOffline {
		n.manualMode = false
		n.manualState = ""
		n.manualNote = ""
		n.autoOnline = false
		n.autoState = StateOffline
		n.autoNote = "服务端已关闭"
		n.startedAt = 0
		n.players = 0
		n.dirty = true
		n.gen++
		n.fails = 0
		n.retryAt = time.Time{}
		n.nextHeartbeat = time.Time{}
	} else {
		n.dirty = false
	}
	n.mu.Unlock()
	n.signal()
	select {
	case <-n.doneCh:
	case <-time.After(3500 * time.Millisecond):
	}
	n.mu.Lock()
	n.closed = true
	n.mu.Unlock()
}

func (n *Notifier) payloadLocked() wirePayload {
	eff := n.effectiveStateLocked()
	note := n.effectiveNoteLocked()
	p := wirePayload{Game: n.cfg.Game, Version: n.cfg.Version}
	switch eff {
	case StateBusy:
		// 接收端已原生支持 busy：直接发送 busy，不占用 note 说明字段。
		p.State = StateBusy
		p.Note = ""
	case StateMaintenance, StateClosed:
		p.State = eff
		p.Note = note
	case StateOffline:
		p.State = StateOffline
		p.Note = note
	default:
		p.State = StateOnline
		p.Note = note
	}
	if (p.State == StateOnline || p.State == StateBusy) && n.startedAt > 0 {
		ts := n.startedAt
		p.StartedAt = &ts
	}
	maxPlayers := n.maxPlayersLocked()
	online := n.players
	if online < 0 {
		online = 0
	}
	if maxPlayers > 0 && online > maxPlayers {
		online = maxPlayers
	}
	p.Players = &wirePlayers{Online: online, Max: maxPlayers}
	if len(n.memberIPs) > 0 {
		p.MemberIPs = append([]string(nil), n.memberIPs...)
	}
	return p
}

func retryDelay(fails int) time.Duration {
	if fails < 1 {
		fails = 1
	}
	delay := minRetryDelay
	for i := 1; i < fails; i++ {
		delay *= 2
		if delay >= maxRetryDelay {
			return maxRetryDelay
		}
	}
	return delay
}

func (n *Notifier) loop() {
	defer close(n.doneCh)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		n.mu.Lock()
		if n.closed {
			n.mu.Unlock()
			return
		}
		if n.closing && !n.dirty {
			n.mu.Unlock()
			return
		}
		now := time.Now()
		shouldSend := false
		var wait time.Duration = -1
		switch {
		case n.closing && n.dirty:
			shouldSend = true
		case n.effective && n.dirty:
			if !n.retryAt.IsZero() && now.Before(n.retryAt) {
				wait = n.retryAt.Sub(now)
			} else {
				shouldSend = true
			}
		case n.effective && n.effectiveStateLocked() != StateOffline:
			if n.nextHeartbeat.IsZero() {
				shouldSend = true
			} else if !now.Before(n.nextHeartbeat) {
				if !n.retryAt.IsZero() && now.Before(n.retryAt) {
					wait = n.retryAt.Sub(now)
				} else {
					shouldSend = true
				}
			} else {
				wait = n.nextHeartbeat.Sub(now)
				if !n.retryAt.IsZero() && n.retryAt.Before(n.nextHeartbeat) {
					wait = n.retryAt.Sub(now)
				}
			}
		}
		if shouldSend {
			cfg := n.cfg
			payload := n.payloadLocked()
			gen := n.gen
			closing := n.closing
			effState := n.effectiveStateLocked()
			n.dirty = false
			n.mu.Unlock()

			timeout := DefaultTimeout
			if closing {
				timeout = 2 * time.Second
			}
			err := n.send(payload, cfg, timeout)

			var logs [][2]string
			n.mu.Lock()
			n.lastAt = time.Now().UnixMilli()
			if err != nil {
				n.lastOK = false
				n.lastError = safeErrText(err)
				n.fails++
				if closing {
					n.dirty = false
				} else {
					if n.gen == gen {
						n.dirty = true
					}
					n.retryAt = time.Now().Add(retryDelay(n.fails))
					if n.fails == 1 {
						logs = append(logs, [2]string{"warn", "站点状态推送发送失败：" + n.lastError + "（稍后自动重试）"})
					}
				}
			} else {
				n.lastOK = true
				n.lastError = ""
				if n.fails > 0 {
					logs = append(logs, [2]string{"gui", "站点状态推送已恢复"})
				}
				n.fails = 0
				n.retryAt = time.Time{}
				if n.gen == gen {
					n.dirty = false
				}
				if n.effectiveStateLocked() != StateOffline && !n.closing {
					n.nextHeartbeat = time.Now().Add(n.heartbeat)
				} else {
					n.nextHeartbeat = time.Time{}
				}
				if effState != n.lastLoggedState {
					n.lastLoggedState = effState
					logs = append(logs, [2]string{"gui", "站点状态推送已同步：" + effState})
				}
			}
			status := n.statusLocked()
			onChange := n.onChange
			n.mu.Unlock()

			for _, item := range logs {
				n.log(item[0], item[1])
			}
			if onChange != nil {
				onChange(status)
			}
			continue
		}
		n.mu.Unlock()

		if wait < 0 || wait > time.Hour {
			wait = time.Hour
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
		select {
		case <-n.wakeCh:
		case <-timer.C:
		}
	}
}

func readSecret(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("读取密钥失败")
	}
	text := strings.TrimPrefix(string(data), "\uFEFF")
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("密钥为空")
	}
	return []byte(text), nil
}

func encodePayload(p wirePayload) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

func (n *Notifier) send(p wirePayload, cfg Config, timeout time.Duration) error {
	secret, err := readSecret(cfg.SecretFile)
	if err != nil {
		return &safeError{text: err.Error()}
	}
	body, err := encodePayload(p)
	if err != nil {
		return &safeError{text: "数据编码失败"}
	}
	if len(body) > MaxBody {
		return &safeError{text: "请求体超过上限"}
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return &safeError{text: "推送地址格式不对"}
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-Zerol-Source", Source)
	req.Header.Set("X-Zerol-Timestamp", ts)
	req.Header.Set("X-Zerol-Signature", sig)
	req.Header.Set("User-Agent", "ZerolSTUN-WebNotify/1")

	resp, err := n.client.Do(req)
	if err != nil {
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			return &safeError{text: "超时"}
		}
		return &safeError{text: "连接失败"}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode != http.StatusOK {
		return &safeError{text: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj["ok"] != true {
		return &safeError{text: "响应不是 ok"}
	}
	return nil
}
