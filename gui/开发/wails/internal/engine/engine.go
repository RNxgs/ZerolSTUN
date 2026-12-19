package engine

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"zerolstun_gui/internal/blacklist"
	"zerolstun_gui/internal/config"
	"zerolstun_gui/internal/dnssrv"
	"zerolstun_gui/internal/model"
	"zerolstun_gui/internal/region"
	"zerolstun_gui/internal/zerolstun"
)

const (
	rttHistoryMax   = 240
	udpPeerTimeout  = 45
	tcpPeerTimeout  = 1900
	lanPeerTimeout  = 3
	statFileEveryMS = 60_000
)

type Sink func(event string, data any)

type instance struct {
	port       int
	cmd        *exec.Cmd
	pid        int
	stdin      io.WriteCloser
	logPath    string
	logFile    *os.File
	alive      bool
	exitCode   *int
	exitReason string
	finalized  bool
	startedAt  int64
	done       chan struct{}
	writeMu    sync.Mutex
}

type playerState struct {
	Key      string
	Inst     int
	IP       string
	Port     int
	Proto    string
	Region   string
	Rtt      *float64
	JoinedAt int64
	LastSeen int64
	History  []model.RttPoint
	Direct   bool
}

type statState struct {
	TCP, UDP        int
	TCPMax, UDPMax  int
	RX, TX, Drop    int64
	Beat            int64
	RateIn, RateOut float64
	TS              int64
}

type statValues struct {
	TCP, UDP       int
	TCPMax, UDPMax int
	RX, TX, Drop   int64
	Beat           int64
}

type Engine struct {
	mu               sync.Mutex
	paths            config.Paths
	cfg              model.Config
	sink             Sink
	instances        map[int]*instance
	addrs            map[int]model.AddrPair
	players          map[string]*playerState
	stats            map[int]*statState
	runState         string
	startedAt        *int64
	runPorts         []int
	runArgs          map[int][]string
	logs             []model.LogLine
	logSeq           int64
	io               model.IoStats
	ownIPs           map[string]bool
	region           *region.Searcher
	regionCache      map[string]string
	blacklist        *blacklist.Blacklist
	lastStatFile     map[int]int64
	banLogAt         map[string]int64
	lastPlayerEmit   int64
	emitPlayersTimer *time.Timer
	playersDirty     bool
	stopping         bool
	disposed         bool
	stopCh           chan struct{}
	stopOnce         sync.Once
	lastLanPoll      int64
	lastPlayersTick  int64
	kernelVersion    string
	srvMu            sync.Mutex
	srvLast          string
}

func nowMs() int64 { return time.Now().UnixMilli() }

func New(paths config.Paths, cfg model.Config, sink Sink) *Engine {
	e := &Engine{
		paths:        paths,
		cfg:          cfg,
		sink:         sink,
		instances:    map[int]*instance{},
		addrs:        map[int]model.AddrPair{},
		players:      map[string]*playerState{},
		stats:        map[int]*statState{},
		runState:     "idle",
		runArgs:      map[int][]string{},
		ownIPs:       map[string]bool{},
		region:       region.New(paths.RegionDB),
		regionCache:  map[string]string{},
		lastStatFile: map[int]int64{},
		banLogAt:     map[string]int64{},
		stopCh:       make(chan struct{}),
	}
	for _, ip := range localIPv4List() {
		e.ownIPs[ip] = true
	}
	if err := verifyKernelIntegrity(paths.ZerolstunExe); err != nil {
		e.kernelVersion = "ZerolSTUN（完整性校验失败）"
	} else {
		e.kernelVersion = detectKernelVersion(paths.ZerolstunExe)
	}
	go e.loop()
	return e
}

// verifyKernelIntegrity 启动内核前校验其 SHA256 是否与发布构建预期一致，防止内核被替换。
func verifyKernelIntegrity(path string) error {
	want := strings.ToUpper(strings.TrimSpace(config.ExpectedKernelSHA256))
	if want == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("无法读取内核以校验完整性：%v", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("读取内核校验失败：%v", err)
	}
	got := strings.ToUpper(hex.EncodeToString(h.Sum(nil)))
	if got != want {
		return fmt.Errorf("内核完整性校验失败：%s 的 SHA256 与当前程序预期不一致（可能被替换或版本不匹配），已拒绝启动。", filepath.Base(path))
	}
	return nil
}

func detectKernelVersion(exe string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "version")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "ZerolSTUN"
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return "ZerolSTUN"
	}
	return text
}

func (e *Engine) KernelVersion() string { return e.kernelVersion }
func (e *Engine) Kernel() string        { return e.paths.Kernel }
func (e *Engine) Paths() config.Paths   { return e.paths }

func (e *Engine) SetBlacklist(b *blacklist.Blacklist) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.blacklist = b
}

func (e *Engine) SetConfig(cfg model.Config) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cfg = cfg
}

func (e *Engine) LogGui(text string, port *int, level string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.logGuiLocked(text, port, level)
}

func (e *Engine) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.instances) > 0
}

func (e *Engine) emit(event string, data any) {
	if e.sink != nil {
		e.sink(event, data)
	}
}

func (e *Engine) loop() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-e.stopCh:
			return
		case <-ticker.C:
			e.tick()
		}
	}
}

func (e *Engine) tick() {
	e.mu.Lock()
	if e.disposed {
		e.mu.Unlock()
		return
	}
	at := nowMs()
	needLanPoll := at-e.lastLanPoll >= 1000
	if needLanPoll {
		e.lastLanPoll = at
	}
	e.expireBlacklistLocked()
	runState := e.runState
	doPlayers := runState != "idle" && at-e.lastPlayersTick >= 1000
	if doPlayers {
		e.lastPlayersTick = at
		e.expirePlayersLocked(at)
		e.enforceBlacklistLocked(at)
		if e.playersDirty || len(e.players) > 0 {
			e.emitPlayersLocked(false)
		}
	}
	e.mu.Unlock()
	if needLanPoll {
		go e.pollLanPeers()
	}
}

/* ------------------------------------------------------------ validation */

var serverRe = regexp.MustCompile(`^[A-Za-z0-9.-]+(?::(\d{1,5}))?$`)

func isValidIPv4(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 3 {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
		n, _ := strconv.Atoi(part)
		if n > 255 {
			return false
		}
	}
	return true
}

// srvDomainName 返回用于 SRV 记录与目标的规范化域名：优先 srv_domain，留空回退 domain。
func srvDomainName(cfg model.Config) string {
	if d := config.NormalizeDomain(cfg.SRVDomain); d != "" {
		return d
	}
	return config.NormalizeDomain(cfg.Domain)
}

func srvLocalPort(cfg model.Config) int {
	raw := strings.TrimSpace(cfg.SRVPort)
	if raw == "" {
		return 25565
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		return 0
	}
	return n
}

func targetPorts(cfg model.Config) []int {
	if cfg.Mode == "test" || cfg.Method == "none" {
		return []int{0}
	}
	var ports []int
	for _, item := range config.SplitList(cfg.TargetPort) {
		n, err := strconv.Atoi(item)
		if err == nil {
			ports = append(ports, n)
		} else {
			ports = append(ports, -1)
		}
	}
	return ports
}

func (e *Engine) Validate(cfg model.Config) []string {
	var errs []string
	if cfg.Mode != "forward" && cfg.Mode != "test" {
		errs = append(errs, fmt.Sprintf("打洞模式不认识：%s", cfg.Mode))
	}
	if cfg.Mode == "forward" && cfg.Method != "none" {
		if !isValidIPv4(cfg.TargetIP) {
			errs = append(errs, "目标 IP 不是合法的 IPv4 地址。")
		}
		rawPorts := config.SplitList(cfg.TargetPort)
		if len(rawPorts) == 0 {
			errs = append(errs, "目标端口不能为空。")
		}
		if len(rawPorts) > 8 {
			errs = append(errs, "一次最多同时转发 8 个端口。")
		}
		seen := map[int]bool{}
		for _, item := range rawPorts {
			n, err := strconv.Atoi(item)
			if err != nil || n < 1 || n > 65535 {
				errs = append(errs, fmt.Sprintf("目标端口不合法：%s（应为 1-65535）", item))
			} else if seen[n] {
				errs = append(errs, fmt.Sprintf("目标端口重复：%d", n))
			} else {
				seen[n] = true
			}
		}
		if len(rawPorts) > 1 {
			bp := strings.TrimSpace(cfg.BindPort)
			if bp != "0" && bp != "" {
				errs = append(errs, "多端口时绑定端口必须填 0：固定端口无法同时给多个实例用。")
			}
		}
	}
	bindPort := strings.TrimSpace(cfg.BindPort)
	bp, err := strconv.Atoi(bindPort)
	if err != nil || bp < 0 || bp > 65535 || strings.ContainsAny(bindPort, "+-") {
		errs = append(errs, "绑定端口必须是 0-65535 的整数（0 表示随机）。")
	}
	if cfg.BindIP != "" && !isValidIPv4(cfg.BindIP) {
		errs = append(errs, "绑定 IP 必须是 IPv4 地址（如 0.0.0.0 或 192.168.1.2）。")
	}
	interval, err := strconv.Atoi(strings.TrimSpace(cfg.Interval))
	if err != nil || interval < 1 {
		errs = append(errs, "保活间隔必须是大于等于 1 的整数。")
	}
	for _, item := range config.SplitList(cfg.Stun) {
		m := serverRe.FindStringSubmatch(item)
		if m == nil {
			errs = append(errs, fmt.Sprintf("STUN 服务器格式不正确：%s", item))
		} else if m[1] != "" {
			if p, _ := strconv.Atoi(m[1]); p > 65535 {
				errs = append(errs, fmt.Sprintf("STUN 服务器格式不正确：%s", item))
			}
		}
	}
	if cfg.Keepalive != "" {
		m := serverRe.FindStringSubmatch(cfg.Keepalive)
		if m == nil {
			errs = append(errs, "保活服务器格式不正确，应为 域名或 IP[:端口]。")
		} else if m[1] != "" {
			if p, _ := strconv.Atoi(m[1]); p > 65535 {
				errs = append(errs, "保活服务器格式不正确，应为 域名或 IP[:端口]。")
			}
		}
	}
	if cfg.SRVEnable {
		if srvDomainName(cfg) == "" {
			errs = append(errs, "开启自动维护 SRV 记录前请先填写 SRV 域名（或域名）。")
		}
		if strings.TrimSpace(cfg.SRVToken) == "" {
			errs = append(errs, "开启自动维护 SRV 记录前请填写 Cloudflare API Token。")
		}
		if !dnssrv.ValidService(dnssrv.NormalizeService(cfg.SRVService)) {
			errs = append(errs, "SRV 服务名格式不正确（如 _minecraft、_ts3、_mumble）。")
		}
		if !dnssrv.ValidProto(dnssrv.NormalizeProto(cfg.SRVProto)) {
			errs = append(errs, "SRV 协议只能是 _tcp 或 _udp。")
		}
		if srvLocalPort(cfg) == 0 {
			errs = append(errs, "SRV 本地端口必须是 1-65535 的整数。")
		}
	}
	return errs
}

/* ----------------------------------------------------------------- start */

func (e *Engine) Start(cfg model.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runState != "idle" {
		return errors.New("内核已经在运行，请先停止或使用「重试失败的端口」。")
	}
	if errs := e.Validate(cfg); len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	e.cfg = cfg
	ports := targetPorts(cfg)
	if cfg.Mode != "test" && cfg.Method != "none" && len(ports) == 0 {
		return errors.New("目标端口不能为空。")
	}
	for _, port := range ports {
		if port < 0 || port > 65535 {
			return fmt.Errorf("目标端口不合法：%d", port)
		}
	}
	if _, err := os.Stat(e.paths.ZerolstunExe); err != nil {
		return fmt.Errorf("找不到 ZerolSTUN 内核：%s", e.paths.ZerolstunExe)
	}
	if err := os.MkdirAll(e.paths.LogsDir, 0o755); err != nil {
		// 日志目录失败不阻断启动
	}
	e.closeAllLogsLocked()
	e.logs = nil
	e.instances = map[int]*instance{}
	e.addrs = map[int]model.AddrPair{}
	e.players = map[string]*playerState{}
	e.stats = map[int]*statState{}
	e.lastStatFile = map[int]int64{}
	e.io = model.IoStats{}
	e.expireBlacklistLocked()
	e.srvMu.Lock()
	e.srvLast = ""
	e.srvMu.Unlock()
	e.runPorts = ports
	e.runArgs = map[int][]string{}
	e.runState = "starting"
	for _, port := range ports {
		e.runArgs[port] = zerolstun.BuildMapArgs(cfg, port)
	}
	e.emitStatusLocked()
	multi := len(ports) > 1
	for _, port := range ports {
		args := e.runArgs[port]
		logPath := e.openLogLocked(port, args, multi)
		if err := e.spawnInstanceLocked(port, args, logPath); err != nil {
			e.logGuiLocked(fmt.Sprintf("[GUI] 端口 %d 无法启动内核：%s", port, err.Error()), nil, "error")
			e.killAllLocked()
			e.closeAllLogsLocked()
			e.runState = "idle"
			e.emitStatusLocked()
			return err
		}
	}
	started := nowMs()
	e.startedAt = &started
	alive := 0
	for _, inst := range e.instances {
		if inst.alive {
			alive++
		}
	}
	if alive > 0 {
		e.runState = "running"
	} else {
		e.runState = "partial"
	}
	e.emitStatusLocked()
	e.applyBansLocked()
	for _, port := range ports {
		e.logGuiLocked(fmt.Sprintf("[GUI] 启动命令: %s", commandLine(e.paths.ZerolstunExe, e.runArgs[port])), &port, "gui")
		if inst := e.instances[port]; inst != nil && inst.logPath != "" {
			e.logGuiLocked(fmt.Sprintf("[GUI] 日志文件: %s", inst.logPath), &port, "gui")
		}
	}
	level := "gui"
	if alive != len(ports) {
		level = "warn"
	}
	if alive == len(ports) {
		e.logGuiLocked(fmt.Sprintf("[GUI] 已启动 %d 个实例", len(ports)), nil, level)
	} else {
		e.logGuiLocked(fmt.Sprintf("[GUI] 只启动了 %d/%d 个实例", alive, len(ports)), nil, level)
	}
	return nil
}

func commandLine(cmd string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(cmd))
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

func quoteArg(arg string) string {
	if strings.ContainsAny(arg, " \t") {
		return `"` + arg + `"`
	}
	return arg
}

func (e *Engine) spawnInstanceLocked(port int, args []string, logPath string) error {
	if err := verifyKernelIntegrity(e.paths.ZerolstunExe); err != nil {
		return err
	}
	cmd := exec.Command(e.paths.ZerolstunExe, args...)
	cmd.Dir = e.paths.Root
	hideWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		return err
	}
	cmd.Stdout = outW
	cmd.Stderr = errW
	var logFile *os.File
	if logPath != "" {
		logFile, _ = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	}
	if err := cmd.Start(); err != nil {
		outR.Close()
		outW.Close()
		errR.Close()
		errW.Close()
		if logFile != nil {
			logFile.Close()
		}
		return err
	}
	outW.Close()
	errW.Close()
	inst := &instance{
		port:      port,
		cmd:       cmd,
		pid:       cmd.Process.Pid,
		stdin:     stdin,
		logPath:   logPath,
		logFile:   logFile,
		alive:     true,
		startedAt: nowMs(),
		done:      make(chan struct{}),
	}
	e.instances[port] = inst
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		e.readLines(port, outR, true)
		outR.Close()
	}()
	go func() {
		defer readers.Done()
		e.readLines(port, errR, false)
		errR.Close()
	}()
	go func() {
		readers.Wait()
		err := cmd.Wait()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = -1
			}
		}
		e.finishInstance(port, inst, code)
		close(inst.done)
	}()
	return nil
}

func (e *Engine) readLines(port int, r io.Reader, isStdout bool) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if isStdout {
			e.handleZerolstunLine(port, line)
		} else {
			e.handleStderrLine(port, line)
		}
	}
}

func (e *Engine) finishInstance(port int, inst *instance, code int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if inst.finalized {
		return
	}
	inst.finalized = true
	inst.alive = false
	c := code
	inst.exitCode = &c
	if inst.logFile != nil {
		_ = inst.logFile.Close()
		inst.logFile = nil
	}
	if e.runState == "stopping" {
		return
	}
	delete(e.addrs, port)
	for key, player := range e.players {
		if player.Inst == port {
			delete(e.players, key)
		}
	}
	delete(e.stats, port)
	e.refreshIOLocked()
	e.emit("addrs", e.addrListLocked())
	e.emitPlayersLocked(true)
	detail := fmt.Sprintf("代码 %d", code)
	if inst.exitReason != "" {
		detail = fmt.Sprintf("代码 %d，%s", code, inst.exitReason)
	}
	level := "warn"
	if code != 0 {
		level = "error"
	}
	e.logGuiLocked(fmt.Sprintf("[GUI] 端口 %d 已退出（%s）", port, detail), &port, level)
	e.updateRunStateLocked()
	e.emitStatusLocked()
}

func (e *Engine) updateRunStateLocked() {
	if e.runState == "stopping" || e.runState == "idle" {
		return
	}
	alive := 0
	for _, inst := range e.instances {
		if inst.alive {
			alive++
		}
	}
	if alive == 0 || alive < len(e.runPorts) {
		e.runState = "partial"
	} else if e.runState != "starting" {
		e.runState = "running"
	}
}

func (e *Engine) Stop() error {
	e.mu.Lock()
	if e.stopping {
		e.mu.Unlock()
		return nil
	}
	if e.runState == "idle" {
		e.mu.Unlock()
		return nil
	}
	e.stopping = true
	e.runState = "stopping"
	e.emitStatusLocked()
	e.logGuiLocked("[GUI] 正在停止内核…", nil, "gui")
	type target struct {
		inst *instance
		done chan struct{}
	}
	var targets []target
	for _, inst := range e.instances {
		targets = append(targets, target{inst: inst, done: inst.done})
		if inst.alive && inst.stdin != nil {
			inst.writeMu.Lock()
			_, _ = io.WriteString(inst.stdin, "quit\n")
			inst.writeMu.Unlock()
		}
	}
	e.mu.Unlock()

	deadline := time.Now().Add(8 * time.Second)
	for _, t := range targets {
		select {
		case <-t.done:
		case <-time.After(time.Until(deadline)):
		}
	}
	// 超时仍未退出的进程强杀。
	for _, t := range targets {
		select {
		case <-t.done:
		default:
			killProcessTree(t.inst.pid)
			select {
			case <-t.done:
			case <-time.After(2 * time.Second):
			}
		}
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.closeAllLogsLocked()
	e.instances = map[int]*instance{}
	e.addrs = map[int]model.AddrPair{}
	e.players = map[string]*playerState{}
	e.stats = map[int]*statState{}
	e.runPorts = nil
	e.runArgs = map[int][]string{}
	e.io = model.IoStats{}
	e.srvMu.Lock()
	e.srvLast = ""
	e.srvMu.Unlock()
	e.runState = "idle"
	e.startedAt = nil
	e.logGuiLocked("[GUI] 已停止，UPnP 映射已删除", nil, "gui")
	e.emitStatusLocked()
	e.emitPlayersLocked(true)
	e.emit("addrs", e.addrListLocked())
	e.stopping = false
	return nil
}

func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	hideWindow(cmd)
	_ = cmd.Run()
}

func (e *Engine) killAllLocked() {
	for _, inst := range e.instances {
		killProcessTree(inst.pid)
		if inst.logFile != nil {
			_ = inst.logFile.Close()
			inst.logFile = nil
		}
	}
	e.instances = map[int]*instance{}
}

func (e *Engine) RetryFailed() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runState == "idle" {
		return nil
	}
	var failed []int
	for _, port := range e.runPorts {
		inst := e.instances[port]
		if inst == nil || !inst.alive {
			failed = append(failed, port)
		}
	}
	if len(failed) == 0 {
		return nil
	}
	names := make([]string, 0, len(failed))
	for _, p := range failed {
		names = append(names, strconv.Itoa(p))
	}
	e.logGuiLocked(fmt.Sprintf("[GUI] 正在重试端口：%s", strings.Join(names, "、")), nil, "gui")
	for _, port := range failed {
		args, ok := e.runArgs[port]
		if !ok {
			continue
		}
		delete(e.addrs, port)
		delete(e.stats, port)
		delete(e.lastStatFile, port)
		logPath := e.openLogLocked(port, args, len(e.runPorts) > 1)
		if err := e.spawnInstanceLocked(port, args, logPath); err != nil {
			e.logGuiLocked(fmt.Sprintf("[GUI] 端口 %d 重试启动失败：%s", port, err.Error()), &port, "error")
		}
	}
	e.emit("addrs", e.addrListLocked())
	e.refreshIOLocked()
	e.applyBansLocked()
	allAlive := true
	for _, port := range e.runPorts {
		if inst := e.instances[port]; inst == nil || !inst.alive {
			allAlive = false
			break
		}
	}
	if allAlive {
		e.runState = "running"
	} else {
		e.runState = "partial"
	}
	e.emitStatusLocked()
	return failed
}

/* ------------------------------------------------------------------ logs */

func stamp() string {
	return time.Now().Format("20060102_150405")
}

func (e *Engine) openLogLocked(port int, args []string, multi bool) string {
	if err := os.MkdirAll(e.paths.LogsDir, 0o755); err != nil {
		e.logGuiLocked(fmt.Sprintf("[GUI] 无法创建日志目录: %s", err.Error()), &port, "warn")
		return ""
	}
	base := "zerolstun_" + stamp()
	if multi {
		base = fmt.Sprintf("%s_%d", base, port)
	}
	file := filepath.Join(e.paths.LogsDir, base+".log")
	for n := 2; ; n++ {
		if _, err := os.Stat(file); err != nil {
			break
		}
		file = filepath.Join(e.paths.LogsDir, fmt.Sprintf("%s_%d.log", base, n))
	}
	head := fmt.Sprintf("# %s\n# [%d] %s\n\n", time.Now().Format("2006-01-02 15:04:05"), port, commandLine(e.paths.ZerolstunExe, args))
	if err := os.WriteFile(file, []byte(head), 0o644); err != nil {
		e.logGuiLocked(fmt.Sprintf("[GUI] 无法创建日志文件: %s", err.Error()), &port, "warn")
		return ""
	}
	return file
}

func (e *Engine) closeAllLogsLocked() {
	for _, inst := range e.instances {
		if inst.logFile != nil {
			_ = inst.logFile.Close()
			inst.logFile = nil
		}
	}
}

func (e *Engine) writeLogFileLocked(port int, line string) {
	inst := e.instances[port]
	if inst == nil || inst.logFile == nil {
		return
	}
	_, _ = io.WriteString(inst.logFile, line+"\n")
}

func (e *Engine) nextLogID() int64 {
	e.logSeq++
	return e.logSeq
}

func (e *Engine) appendLogLocked(line model.LogLine) {
	e.logs = append(e.logs, line)
	if len(e.logs) > 2000 {
		e.logs = e.logs[len(e.logs)-2000:]
	}
}

func (e *Engine) logGuiLocked(text string, port *int, level string) {
	display := text
	if strings.HasPrefix(text, "[GUI] ") {
		display = "[界面] " + text[6:]
	}
	line := model.LogLine{ID: e.nextLogID(), T: nowMs(), Port: port, Level: level, Text: display}
	e.appendLogLocked(line)
	if port != nil {
		e.writeLogFileLocked(*port, text)
	} else {
		for p := range e.instances {
			e.writeLogFileLocked(p, text)
		}
	}
	e.emit("log", line)
}

func (e *Engine) pushKernelLogLocked(port int, level, text string) {
	line := model.LogLine{ID: e.nextLogID(), T: nowMs(), Port: &port, Level: level, Text: text}
	e.appendLogLocked(line)
	e.emit("log", line)
}

/* --------------------------------------------------------- ZerolSTUN events */

func (e *Engine) handleStderrLine(port int, line string) {
	text := strings.TrimSpace(line)
	if text == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.writeLogFileLocked(port, text)
	e.pushKernelLogLocked(port, "muted", text)
}

func (e *Engine) handleZerolstunLine(port int, line string) {
	text := strings.TrimSpace(line)
	if text == "" {
		return
	}
	ev, err := zerolstun.ParseLine(text)
	if err != nil {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.writeLogFileLocked(port, text)
		snippet := text
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		e.logGuiLocked(fmt.Sprintf("[GUI] 内核输出了无法解析的内容：%s", snippet), &port, "warn")
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handleEventLocked(port, ev, text)
}

func (e *Engine) handleEventLocked(port int, ev map[string]any, raw string) {
	if v, ok := ev["v"]; ok && v != nil {
		if n, ok2 := v.(interface{ Int64() (int64, error) }); ok2 {
			if iv, err := n.Int64(); err == nil && iv != 1 {
				e.pushKernelLogLocked(port, "warn", fmt.Sprintf("未知的内核事件版本：%d（已忽略）", iv))
				return
			}
		}
	}
	proto := zerolstun.Str(ev, "proto")
	if proto == "" {
		proto = "tcp"
		if e.cfg.UDP {
			proto = "udp"
		}
	}
	switch zerolstun.Str(ev, "type") {
	case "mapping":
		e.writeLogFileLocked(port, raw)
		local := zerolstun.Str(ev, "local")
		publicPort := zerolstun.Int(ev, "port")
		public := fmt.Sprintf("%s:%d", zerolstun.Str(ev, "ip"), publicPort)
		e.addrs[port] = model.AddrPair{Port: port, Local: local, Public: public, Proto: proto}
		e.emit("addrs", e.addrListLocked())
		e.maybeUpsertSRVLocked(port, proto, zerolstun.Str(ev, "target"), publicPort)
		e.logGuiLocked("[GUI] 已获取映射地址", &port, "gui")
		e.pushKernelLogLocked(port, "ok", fmt.Sprintf("映射建立  %s://%s <--ZerolSTUN--> %s://%s", proto, local, proto, public))
		if len(e.addrs) >= len(e.runPorts) {
			e.emit("addrs-complete", e.addrListLocked())
		}
	case "peer_join":
		e.writeLogFileLocked(port, raw)
		peerPort := zerolstun.Int(ev, "peer_port")
		ip := zerolstun.Str(ev, "ip")
		e.onPeerLocked(port, "join", proto, ip, peerPort, nil)
		e.pushKernelLogLocked(port, "ok", fmt.Sprintf("已加入  %s://%s:%d", proto, ip, peerPort))
	case "peer_leave":
		e.writeLogFileLocked(port, raw)
		peerPort := zerolstun.Int(ev, "peer_port")
		ip := zerolstun.Str(ev, "ip")
		e.onPeerLocked(port, "leave", proto, ip, peerPort, nil)
		e.pushKernelLogLocked(port, "warn", fmt.Sprintf("已离开  %s://%s:%d", proto, ip, peerPort))
	case "peer_rtt":
		e.writeLogFileLocked(port, raw)
		e.onPeerLocked(port, "rtt", proto, zerolstun.Str(ev, "ip"), zerolstun.Int(ev, "peer_port"), zerolstun.FloatPtr(ev, "rtt"))
	case "peer_alive":
		e.writeLogFileLocked(port, raw)
		e.onPeerLocked(port, "alive", proto, zerolstun.Str(ev, "ip"), zerolstun.Int(ev, "peer_port"), nil)
	case "stat":
		values := statValues{
			TCP:    zerolstun.Int(ev, "tcp"),
			TCPMax: zerolstun.Int(ev, "tcp_max"),
			UDP:    zerolstun.Int(ev, "udp"),
			UDPMax: zerolstun.Int(ev, "udp_max"),
			RX:     zerolstun.Int64(ev, "rx"),
			TX:     zerolstun.Int64(ev, "tx"),
			Drop:   zerolstun.Int64(ev, "drop"),
			Beat:   zerolstun.Int64(ev, "beat"),
		}
		e.onStatLocked(port, values, zerolstun.StatLine(ev))
	case "upnp":
		e.writeLogFileLocked(port, raw)
		level, text := zerolstun.UpnpText(ev)
		e.pushKernelLogLocked(port, level, text)
	case "probe":
		e.writeLogFileLocked(port, raw)
		e.pushKernelLogLocked(port, "info", zerolstun.ProbeText(ev))
	case "error":
		e.writeLogFileLocked(port, raw)
		level, text := zerolstun.ErrorText(ev)
		e.pushKernelLogLocked(port, level, text)
	case "state":
		e.writeLogFileLocked(port, raw)
		e.pushKernelLogLocked(port, "muted", zerolstun.StateText(ev))
	case "exiting":
		e.writeLogFileLocked(port, raw)
		if inst := e.instances[port]; inst != nil {
			inst.exitReason = zerolstun.Str(ev, "reason")
		}
	}
}

// maybeUpsertSRVLocked 在端口映射成功拿到公网地址后，
// 异步在 Cloudflare 上创建或更新 <service>.<proto>.<域名> 的 SRV 记录。
// 调用方需持有 e.mu。
func (e *Engine) maybeUpsertSRVLocked(port int, proto, target string, publicPort int) {
	if !e.cfg.SRVEnable {
		return
	}
	if publicPort < 1 || publicPort > 65535 {
		return
	}
	srvPort := srvLocalPort(e.cfg)
	if srvPort == 0 || port != srvPort {
		return
	}
	service := dnssrv.NormalizeService(e.cfg.SRVService)
	protoName := dnssrv.NormalizeProto(e.cfg.SRVProto)
	if !dnssrv.ValidService(service) || !dnssrv.ValidProto(protoName) {
		return
	}
	if !strings.EqualFold(proto, strings.TrimPrefix(protoName, "_")) {
		return
	}
	if _, targetPort, err := net.SplitHostPort(target); err == nil {
		if n, err2 := strconv.Atoi(targetPort); err2 == nil && n != srvPort {
			return
		}
	}
	domain := srvDomainName(e.cfg)
	token := strings.TrimSpace(e.cfg.SRVToken)
	if domain == "" || token == "" {
		return
	}
	recordName := service + "." + protoName + "." + domain
	key := fmt.Sprintf("%s|%d", recordName, publicPort)
	e.srvMu.Lock()
	if e.srvLast == key {
		e.srvMu.Unlock()
		return
	}
	e.srvLast = key
	e.srvMu.Unlock()
	go func(key, token, service, protoName, domain, recordName string, publicPort, port int) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := dnssrv.UpsertSRV(ctx, token, service, protoName, domain, publicPort)
		p := port
		if err != nil {
			e.srvMu.Lock()
			if e.srvLast == key {
				e.srvLast = ""
			}
			e.srvMu.Unlock()
			e.LogGui(fmt.Sprintf("[SRV] 更新 %s 失败：%s", recordName, err.Error()), &p, "warn")
			return
		}
		e.LogGui(fmt.Sprintf("[SRV] 已%s记录 %s → %s:%d（TTL 60 秒）", res.Action, res.RecordName, res.Target, res.Port), &p, "ok")
	}(key, token, service, protoName, domain, recordName, publicPort, port)
}

func (e *Engine) onStatLocked(port int, values statValues, raw string) {
	at := nowMs()
	prev := e.stats[port]
	stat := &statState{
		TCP: values.TCP, TCPMax: values.TCPMax, UDP: values.UDP, UDPMax: values.UDPMax,
		RX: values.RX, TX: values.TX, Drop: values.Drop, Beat: values.Beat, TS: at,
	}
	if prev != nil {
		span := float64(at-prev.TS) / 1000
		din := float64(values.RX - prev.RX)
		dout := float64(values.TX - prev.TX)
		if span > 0.5 && din >= 0 && dout >= 0 {
			stat.RateIn = din / span
			stat.RateOut = dout / span
		} else {
			stat.RateIn = prev.RateIn
			stat.RateOut = prev.RateOut
		}
	}
	e.stats[port] = stat
	e.refreshIOLocked()
	if at-e.lastStatFile[port] >= statFileEveryMS {
		e.lastStatFile[port] = at
		e.writeLogFileLocked(port, raw)
	}
}

func (e *Engine) refreshIOLocked() {
	var ioStats model.IoStats
	for port, stat := range e.stats {
		if inst := e.instances[port]; inst != nil && !inst.alive {
			continue
		}
		ioStats.Conns += stat.TCP
		ioStats.UDP += stat.UDP
		ioStats.Down += stat.RateIn
		ioStats.Up += stat.RateOut
	}
	e.io = ioStats
	e.emit("io", e.io)
}

/* --------------------------------------------------------------- players */

func (e *Engine) playerKey(port int, proto, ip string, peerPort int) string {
	return fmt.Sprintf("%d|%s|%s|%d", port, proto, ip, peerPort)
}

func qualityOf(history []model.RttPoint, at int64) string {
	var sum float64
	var count int
	for _, p := range history {
		if at-p.T <= 60_000 {
			sum += p.V
			count++
		}
	}
	if count == 0 {
		return "unknown"
	}
	avg := sum / float64(count)
	if avg <= 60 {
		return "good"
	}
	if avg <= 120 {
		return "fair"
	}
	return "poor"
}

func (e *Engine) onPeerLocked(port int, action, proto, ip string, peerPort int, rtt *float64) {
	key := e.playerKey(port, proto, ip, peerPort)
	at := nowMs()
	switch action {
	case "rtt":
		item := e.players[key]
		if item == nil {
			return
		}
		item.LastSeen = at
		item.Rtt = rtt
		if rtt != nil && *rtt >= 0 {
			item.History = append(item.History, model.RttPoint{T: at, V: *rtt})
			if len(item.History) > rttHistoryMax {
				item.History = item.History[len(item.History)-rttHistoryMax:]
			}
		}
		e.playersDirty = true
		return
	case "alive":
		if item := e.players[key]; item != nil {
			item.LastSeen = at
			return
		}
		// 没收到 join 时按 join 补建
	case "leave", "drop":
		if _, ok := e.players[key]; ok {
			delete(e.players, key)
			e.playersDirty = true
			e.schedulePlayersLocked()
		}
		return
	}
	// join
	if e.blacklist != nil && e.blacklist.IsBanned(ip) {
		e.sendControlLocked(fmt.Sprintf("drop %s://%s:%d", proto, ip, peerPort), &port)
		if at-e.banLogAt[ip] >= 30_000 {
			e.banLogAt[ip] = at
			e.logGuiLocked(fmt.Sprintf("[GUI] 已拦截黑名单 IP %s 的连接", ip), &port, "warn")
		}
		return
	}
	if item := e.players[key]; item != nil {
		item.LastSeen = at
	} else {
		e.players[key] = &playerState{
			Key: key, Inst: port, IP: ip, Port: peerPort, Proto: proto,
			Region: e.lookupRegionLocked(ip), JoinedAt: at, LastSeen: at,
			History: []model.RttPoint{},
		}
	}
	e.playersDirty = true
	e.schedulePlayersLocked()
}

func (e *Engine) lookupRegionLocked(ip string) string {
	if text, ok := e.regionCache[ip]; ok {
		return text
	}
	text := "—"
	if e.region != nil {
		if formatted := region.Format(e.region.Search(ip)); formatted != "" {
			text = formatted
		}
	}
	e.regionCache[ip] = text
	return text
}

func (e *Engine) schedulePlayersLocked() {
	if e.emitPlayersTimer != nil {
		return
	}
	e.emitPlayersTimer = time.AfterFunc(200*time.Millisecond, func() {
		e.mu.Lock()
		e.emitPlayersTimer = nil
		e.emitPlayersLocked(false)
		e.mu.Unlock()
	})
}

func (e *Engine) buildPlayersLocked(at int64) []model.Player {
	list := make([]model.Player, 0, len(e.players))
	for _, p := range e.players {
		history := make([]model.RttPoint, len(p.History))
		copy(history, p.History)
		var rtt *float64
		if p.Rtt != nil {
			v := *p.Rtt
			rtt = &v
		}
		quality := "unknown"
		if !p.Direct {
			quality = qualityOf(p.History, at)
		}
		list = append(list, model.Player{
			Key: p.Key, Inst: p.Inst, IP: p.IP, Port: p.Port, Proto: p.Proto,
			Region: p.Region, Rtt: rtt, JoinedAt: p.JoinedAt, LastSeen: p.LastSeen,
			History: history, Quality: quality, Direct: p.Direct,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].JoinedAt > list[j].JoinedAt })
	return list
}

func (e *Engine) emitPlayersLocked(force bool) {
	at := nowMs()
	if !force && at-e.lastPlayerEmit < 700 {
		return
	}
	e.lastPlayerEmit = at
	e.playersDirty = false
	e.emit("players", e.buildPlayersLocked(at))
}

/* ------------------------------------------------------------- blacklist */

func (e *Engine) applyBansLocked() {
	if e.blacklist == nil {
		return
	}
	nowSec := float64(nowMs()) / 1000
	for _, ent := range e.blacklist.Entries() {
		seconds := 0
		if ent.Expire != nil {
			secs := int(math.Round(*ent.Expire - nowSec))
			if secs < 1 {
				secs = 1
			}
			seconds = secs
		}
		e.sendControlLocked(fmt.Sprintf("ban %s %d", ent.IP, seconds), nil)
	}
}

func (e *Engine) Ban(ip string, seconds *int) []model.BlacklistEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.blacklist == nil {
		return nil
	}
	e.blacklist.Add(ip, seconds)
	sec := 0
	if seconds != nil {
		sec = *seconds
	}
	e.sendControlLocked(fmt.Sprintf("ban %s %d", ip, sec), nil)
	for key, player := range e.players {
		if player.IP == ip {
			// ZerolSTUN 的 ban 会自己断开现有会话并发 peer_leave。
			delete(e.players, key)
		}
	}
	e.emitPlayersLocked(true)
	e.emit("blacklist", e.blacklist.List())
	label := "永久"
	if seconds != nil {
		switch {
		case *seconds >= 86400:
			label = fmt.Sprintf("%d 天", int(math.Round(float64(*seconds)/86400)))
		case *seconds >= 3600:
			label = fmt.Sprintf("%d 小时", int(math.Round(float64(*seconds)/3600)))
		default:
			label = fmt.Sprintf("%d 分钟", maxInt(1, int(math.Round(float64(*seconds)/60))))
		}
	}
	e.logGuiLocked(fmt.Sprintf("[GUI] 已拉黑 %s（%s）", ip, label), nil, "warn")
	return e.blacklist.List()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (e *Engine) Unban(ip string) []model.BlacklistEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.blacklist == nil {
		return nil
	}
	if !e.blacklist.Remove(ip) {
		return e.blacklist.List()
	}
	e.sendControlLocked("unban "+ip, nil)
	e.emit("blacklist", e.blacklist.List())
	e.logGuiLocked(fmt.Sprintf("[GUI] 已解除拉黑 %s", ip), nil, "gui")
	return e.blacklist.List()
}

func (e *Engine) ClearBlacklist() []model.BlacklistEntry {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.blacklist == nil {
		return nil
	}
	for _, ent := range e.blacklist.Entries() {
		e.sendControlLocked("unban "+ent.IP, nil)
	}
	e.blacklist.Clear()
	e.emit("blacklist", e.blacklist.List())
	e.logGuiLocked("[GUI] 已清空黑名单", nil, "gui")
	return []model.BlacklistEntry{}
}

func (e *Engine) expireBlacklistLocked() {
	if e.blacklist == nil {
		return
	}
	expired := e.blacklist.Expire()
	if len(expired) == 0 {
		return
	}
	for _, ip := range expired {
		// ZerolSTUN 的定时封禁由内核到期自动解除，不需要 GUI 再发 unban。
		e.logGuiLocked(fmt.Sprintf("[GUI] 拉黑到期，已自动解除 %s", ip), nil, "gui")
	}
	e.emit("blacklist", e.blacklist.List())
}

func (e *Engine) enforceBlacklistLocked(at int64) {
	if e.blacklist == nil {
		return
	}
	for key, player := range e.players {
		if player.Proto == "lan" {
			continue
		}
		if !e.blacklist.IsBanned(player.IP) {
			continue
		}
		delete(e.players, key)
		e.playersDirty = true
		if at-e.banLogAt[player.IP] >= 30_000 {
			e.banLogAt[player.IP] = at
			e.logGuiLocked(fmt.Sprintf("[GUI] 已拦截黑名单 IP %s 的连接", player.IP), &player.Inst, "warn")
		}
	}
}

func (e *Engine) expirePlayersLocked(at int64) {
	changed := false
	for key, item := range e.players {
		age := float64(at-item.LastSeen) / 1000
		limit := float64(tcpPeerTimeout)
		if item.Direct {
			limit = lanPeerTimeout
		} else if item.Proto == "udp" {
			limit = udpPeerTimeout
		}
		if age > limit {
			delete(e.players, key)
			changed = true
		}
	}
	if changed {
		e.playersDirty = true
		e.emitPlayersLocked(true)
	}
}

/* --------------------------------------------------------------- control */

func (e *Engine) sendControlLocked(command string, port *int) bool {
	sent := false
	targets := make([]*instance, 0, len(e.instances))
	if port != nil {
		if inst := e.instances[*port]; inst != nil {
			targets = append(targets, inst)
		}
	} else {
		for _, inst := range e.instances {
			targets = append(targets, inst)
		}
	}
	for _, inst := range targets {
		if !inst.alive || inst.stdin == nil {
			continue
		}
		inst.writeMu.Lock()
		_, err := io.WriteString(inst.stdin, command+"\n")
		inst.writeMu.Unlock()
		if err == nil {
			sent = true
		}
	}
	return sent
}

func (e *Engine) DisconnectPlayer(key string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	player := e.players[key]
	if player == nil || player.Proto == "lan" {
		return false
	}
	port := player.Inst
	ok := e.sendControlLocked(fmt.Sprintf("drop %s://%s:%d", player.Proto, player.IP, player.Port), &port)
	if ok {
		delete(e.players, key)
		e.emitPlayersLocked(true)
		e.logGuiLocked(fmt.Sprintf("[GUI] 已断开 %s://%s:%d", player.Proto, player.IP, player.Port), &port, "gui")
	}
	return ok
}

func (e *Engine) ClearSamples() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, item := range e.players {
		item.History = []model.RttPoint{}
		item.Rtt = nil
	}
	e.emitPlayersLocked(true)
	e.logGuiLocked("[GUI] 已清空延迟曲线（已连接 IP 不受影响）", nil, "gui")
}

/* ------------------------------------------------------------- LAN peers */

func isLanIPv4(ip string) bool {
	if !isValidIPv4(ip) {
		return false
	}
	parts := strings.Split(ip, ".")
	a, _ := strconv.Atoi(parts[0])
	b, _ := strconv.Atoi(parts[1])
	return a == 10 || (a == 172 && b >= 16 && b <= 31) || (a == 192 && b == 168)
}

func (e *Engine) pollLanPeers() {
	e.mu.Lock()
	if e.cfg.Mode != "forward" || e.cfg.UDP || e.runState == "idle" || e.runState == "stopping" {
		e.mu.Unlock()
		return
	}
	anyAlive := false
	for _, inst := range e.instances {
		if inst.alive {
			anyAlive = true
			break
		}
	}
	if !anyAlive {
		e.mu.Unlock()
		return
	}
	portSet := map[int]bool{}
	for _, p := range e.runPorts {
		if p > 0 {
			portSet[p] = true
		}
	}
	ownIPs := map[string]bool{}
	for ip := range e.ownIPs {
		ownIPs[ip] = true
	}
	e.mu.Unlock()
	if len(portSet) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "netstat", "-ano", "-p", "TCP")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return
	}
	type lanPeer struct {
		port int
		ip   string
	}
	seen := map[string]lanPeer{}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Fields(strings.TrimSpace(line))
		if len(parts) < 5 || parts[0] != "TCP" || parts[3] != "ESTABLISHED" {
			continue
		}
		localPortStr := parts[1][strings.LastIndex(parts[1], ":")+1:]
		localPort, _ := strconv.Atoi(localPortStr)
		if !portSet[localPort] {
			continue
		}
		remote := parts[2]
		remoteIP := remote[:strings.LastIndex(remote, ":")]
		if !isLanIPv4(remoteIP) || ownIPs[remoteIP] || strings.HasPrefix(remoteIP, "127.") {
			continue
		}
		seen[fmt.Sprintf("%d|%s", localPort, remoteIP)] = lanPeer{port: localPort, ip: remoteIP}
	}
	if len(seen) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.runState == "idle" || e.runState == "stopping" {
		return
	}
	at := nowMs()
	changed := false
	for _, item := range seen {
		key := e.playerKey(item.port, "lan", item.ip, item.port)
		if existing := e.players[key]; existing != nil {
			existing.LastSeen = at
		} else {
			e.players[key] = &playerState{
				Key: key, Inst: item.port, IP: item.ip, Port: item.port, Proto: "lan",
				Region: "内网直连", JoinedAt: at, LastSeen: at, History: []model.RttPoint{}, Direct: true,
			}
			changed = true
		}
	}
	if changed {
		e.emitPlayersLocked(true)
	}
}

/* ---------------------------------------------------------------- state */

func (e *Engine) addrListLocked() []model.AddrPair {
	out := make([]model.AddrPair, 0, len(e.addrs))
	for _, item := range e.addrs {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

func (e *Engine) instanceListLocked() []model.Instance {
	if e.runState == "starting" {
		return []model.Instance{}
	}
	out := make([]model.Instance, 0, len(e.runPorts))
	for _, port := range e.runPorts {
		inst := e.instances[port]
		item := model.Instance{Port: port}
		if inst != nil {
			item.Alive = inst.alive
			item.ExitCode = inst.exitCode
			v := inst.startedAt
			item.StartedAt = &v
		}
		out = append(out, item)
	}
	return out
}

func (e *Engine) emitStatusLocked() {
	e.emit("status", map[string]any{
		"runState":  e.runState,
		"instances": e.instanceListLocked(),
		"addrs":     e.addrListLocked(),
		"io":        e.io,
		"startedAt": e.startedAt,
	})
}

func (e *Engine) Addrs() []model.AddrPair {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.addrListLocked()
}

func (e *Engine) RunPorts() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]int, len(e.runPorts))
	copy(out, e.runPorts)
	return out
}

func (e *Engine) RunState() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runState
}

func (e *Engine) Snapshot() model.EngineSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	logs := make([]model.LogLine, 0, 400)
	start := 0
	if len(e.logs) > 400 {
		start = len(e.logs) - 400
	}
	logs = append(logs, e.logs[start:]...)
	bl := []model.BlacklistEntry{}
	if e.blacklist != nil {
		bl = e.blacklist.List()
	}
	return model.EngineSnapshot{
		RunState:  e.runState,
		Instances: e.instanceListLocked(),
		Addrs:     e.addrListLocked(),
		Players:   e.buildPlayersLocked(nowMs()),
		Logs:      logs,
		IO:        e.io,
		StartedAt: e.startedAt,
		Blacklist: bl,
	}
}

func (e *Engine) Dispose() {
	e.mu.Lock()
	e.disposed = true
	instances := make([]*instance, 0, len(e.instances))
	for _, inst := range e.instances {
		instances = append(instances, inst)
	}
	e.mu.Unlock()
	for _, inst := range instances {
		killProcessTree(inst.pid)
	}
	e.stopOnce.Do(func() { close(e.stopCh) })
}

func localIPv4List() []string {
	var out []string
	ifaces, err := netInterfaces()
	if err != nil {
		return out
	}
	for _, list := range ifaces {
		for _, item := range list {
			if item.family == "IPv4" && !item.internal {
				out = append(out, item.address)
			}
		}
	}
	return out
}
