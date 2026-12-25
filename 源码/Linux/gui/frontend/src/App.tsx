import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react'
import {
  AlertTriangle,
  CheckCircle2,
  FlaskConical,
  Info,
  Play,
  Radio,
  Shield,
  Square,
  X,
} from 'lucide-react'
import type { BlacklistEntry, Config, LogLevel, NotifyKind, Player, UiState } from './types'
import { initialState, makeIdleState, defaultConfig } from './mock'
import { qualityOf } from './lib/format'
import { TitleBar } from './components/TitleBar'
import { ConfigPanel } from './components/ConfigPanel'
import { PlayersCard } from './components/PlayersCard'
import { LatencyCard } from './components/LatencyCard'
import { ResultCard } from './components/ResultCard'
import { LogCard } from './components/LogCard'
import { StatusBar } from './components/StatusBar'
import { NotificationModal } from './components/NotificationModal'
import { WebNotifyModal } from './components/WebNotifyModal'
import { BlacklistModal } from './components/BlacklistModal'
import { AboutModal, BanDialog, NatModal } from './components/Dialogs'
import { Segmented } from './components/ui'
import { coreCommand, coreSnapshot, errorText, hasCore, subscribeCore } from './lib/api'
import appIcon from './assets/app-icon.svg'

type ToastKind = 'info' | 'ok' | 'warn' | 'error'
interface Toast {
  id: number
  kind: ToastKind
  text: string
}

const toastIcon: Record<ToastKind, React.ReactNode> = {
  info: <Info size={15} />,
  ok: <CheckCircle2 size={15} />,
  warn: <AlertTriangle size={15} />,
  error: <AlertTriangle size={15} />,
}

export default function App() {
  const query = useMemo(() => new URLSearchParams(location.search), [])
  const forcedMock = query.has('mock')
  const desktop = hasCore() && !forcedMock

  const [version, setVersion] = useState('3.0.0')
  const [brandIconUrl, setBrandIconUrl] = useState('')
  const [theme, setTheme] = useState<'light' | 'dark'>(
    () =>
      (query.get('theme') as 'light' | 'dark') ||
      (localStorage.getItem('zerolstun-theme') as 'light' | 'dark') ||
      'light',
  )
  const [state, setState] = useState<UiState>(() =>
    forcedMock ? (query.get('mock') === 'idle' ? makeIdleState() : initialState) : makeIdleState(defaultConfig),
  )
  const [ready, setReady] = useState(forcedMock)
  const [selected, setSelected] = useState<string | null>(() => state.players[0]?.key ?? null)
  const [chartPlayer, setChartPlayer] = useState<Player | null>(() => state.players[0] ?? null)
  const [selectedGone, setSelectedGone] = useState(false)
  const [notifyOpen, setNotifyOpen] = useState(query.get('modal') === 'notify')
  const [webNotifyOpen, setWebNotifyOpen] = useState(query.get('modal') === 'webnotify')
  const [blacklistOpen, setBlacklistOpen] = useState(query.get('modal') === 'blacklist')
  const [aboutOpen, setAboutOpen] = useState(query.get('modal') === 'about')
  const [natOpen, setNatOpen] = useState(query.get('modal') === 'nat')
  const [banTarget, setBanTarget] = useState<string | null>(null)
  const [testing, setTesting] = useState(false)
  const [sending, setSending] = useState(false)
  const [toasts, setToasts] = useState<Toast[]>([])
  const toastId = useRef(1)
  const logId = useRef(10000)
  const [, force] = useReducer((v: number) => v + 1, 0)
  const configDirty = useRef(false)

  useEffect(() => {
    const timer = window.setInterval(force, 1000)
    return () => window.clearInterval(timer)
  }, [])

  // 演示/截图数据模式下让 RTT 每 3 秒动一次，方便看曲线和状态点的实时变化。
  useEffect(() => {
    if (!forcedMock) return
    const bases: Record<string, number> = {
      '203.0.113.87': 28,
      '198.51.100.24': 76,
      '192.0.2.155': 145,
      '203.0.113.201': 52,
      '198.51.100.77': 104,
      '192.0.2.44': 38,
    }
    const timer = window.setInterval(() => {
      setState((s) => {
        const at = Date.now()
        const players = s.players.map((p) => {
          if (p.proto !== 'tcp') return p
          const base = bases[p.ip] ?? p.rtt ?? 60
          const wobble = Math.sin(at / 9000 + base) * base * 0.22 + (Math.random() - 0.5) * base * 0.16
          const value = Math.max(4, Math.round((base + wobble) * 10) / 10)
          const history = [...p.history, { t: at, v: value }].slice(-240)
          return { ...p, rtt: value, lastSeen: at, history, quality: qualityOf(history, at) }
        })
        return { ...s, players }
      })
    }, 3000)
    return () => window.clearInterval(timer)
  }, [forcedMock])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('zerolstun-theme', theme)
    window.zerolstun?.theme.set(theme)
  }, [theme])

  useEffect(() => {
    window.zerolstun?.app.version().then((v) => v && setVersion(v))
  }, [])

  useEffect(() => {
    if (!desktop) return
    window.zerolstun?.core.brandIcon().then((icon) => setBrandIconUrl(icon?.dataUrl || '')).catch(() => undefined)
  }, [desktop])

  const toast = useCallback((kind: ToastKind, text: string) => {
    const id = toastId.current++
    setToasts((list) => [...list, { id, kind, text }])
    window.setTimeout(
      () => setToasts((list) => list.filter((t) => t.id !== id)),
      kind === 'error' || kind === 'warn' ? 6500 : 3200,
    )
  }, [])

  /* ------------------------------------------------------------ backend */

  useEffect(() => {
    if (!desktop) return
    let alive = true
    coreSnapshot()
      .then((snap) => {
        if (!alive) return
        const players = snap.players || []
        setState({ ...snap, logs: snap.logs || [] })
        setSelected(players[0]?.key ?? null)
        setChartPlayer(players[0] ?? null)
        logId.current = Math.max(10000, ...((snap.logs || []).map((l: any) => l.id + 1)))
        setReady(true)
      })
      .catch((err) => {
        toast('error', `读取状态失败：${errorText(err)}`)
        setReady(true)
      })
    const off = subscribeCore((type, data) => {
      if (!alive) return
      if (type === 'log') {
        setState((s) => ({
          ...s,
          logs: [...s.logs, { ...data, id: data.id || logId.current++ }].slice(-2000),
        }))
      } else if (type === 'status') {
        setState((s) => ({ ...s, ...data }))
      } else if (type === 'players') {
        setState((s) => ({ ...s, players: data || [] }))
      } else if (type === 'addrs') {
        setState((s) => ({ ...s, addrs: data || [] }))
      } else if (type === 'io') {
        setState((s) => ({ ...s, io: data }))
      } else if (type === 'blacklist') {
        setState((s) => ({ ...s, blacklist: data || [] }))
      } else if (type === 'domain') {
        setState((s) => ({ ...s, domain: data }))
      } else if (type === 'nat') {
        setState((s) => ({ ...s, nat: data }))
      } else if (type === 'notify') {
        toast(data.ok ? 'ok' : 'error', data.detail || '通知已发送')
      } else if (type === 'webnotify') {
        setState((s) => ({ ...s, webNotify: data }))
      } else if (type === 'config') {
        // 主进程保存后的回显；界面本来就持有同一份值，避免光标跳动不再覆盖。
      }
    })
    return () => {
      alive = false
      off()
    }
  }, [desktop, toast])

  useEffect(() => {
    if (!desktop || !ready) return
    if (!configDirty.current) {
      configDirty.current = true
      return
    }
    const timer = window.setTimeout(() => {
      coreCommand('config:save', state.config).catch((err) => toast('warn', `配置保存失败：${errorText(err)}`))
    }, 600)
    return () => window.clearTimeout(timer)
  }, [state.config, desktop, ready, toast])

  useEffect(() => {
    if (state.runState === 'idle' || state.runState === 'starting') {
      setSelected(null)
      setChartPlayer(null)
      setSelectedGone(false)
    }
  }, [state.runState])

  useEffect(() => {
    if (!desktop) return
    if (!selected && state.players.length) {
      setSelected(state.players[0].key)
      setSelectedGone(false)
    }
  }, [desktop, selected, state.players])

  useEffect(() => {
    const p = state.players.find((item) => item.key === selected) || null
    if (p) {
      setChartPlayer(p)
      setSelectedGone(false)
    } else if (selected) {
      setSelectedGone(true)
      if (state.players.length) {
        // 原来选中的人走了：曲线保留到有新玩家为止，这里直接切到最新接入的。
        setSelected(state.players[0].key)
      } else if (!chartPlayer) {
        setChartPlayer(null)
      }
    }
  }, [state.players, selected])

  const pushLog = useCallback((level: LogLevel, text: string, port: number | null = null) => {
    setState((s) => ({
      ...s,
      logs: [...s.logs, { id: logId.current++, t: Date.now(), level, text, port }].slice(-2000),
    }))
  }, [])

  const patchConfig = useCallback((patch: Partial<Config>) => {
    setState((s) => {
      const config = { ...s.config, ...patch }
      const domain = patch.domain !== undefined
        ? { host: String(patch.domain).trim(), state: 'idle' as const, resolved: '', message: '' }
        : s.domain
      return { ...s, config, domain }
    })
  }, [])

  const selectedPlayer = chartPlayer
  const notifyKind = (state.config.notify_kind || 'off') as NotifyKind

  /* ------------------------------------------------------------- actions */

  const start = async () => {
    if (state.runState !== 'idle' && state.runState !== 'partial') return
    if (desktop) {
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<{ ok?: boolean; runState?: string }>('start')
        if (result?.ok === false || result?.runState === 'partial') {
          toast('warn', '有实例没有起来，请检查日志后点底部「重试」')
        } else {
          toast('ok', '打洞已启动')
        }
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    const ports = state.config.mode === 'test'
      ? [0]
      : state.config.target_port.split(/[,;、，；\s]+/).map(Number).filter((n) => n > 0)
    if (state.config.mode !== 'test' && !ports.length) {
      toast('error', '目标端口不能为空')
      return
    }
    setState((s) => ({ ...s, runState: 'starting' }))
    window.setTimeout(() => {
      setState((s) => ({
        ...s,
        runState: 'running',
        startedAt: Date.now(),
        instances: ports.map((p) => ({ port: p, alive: true, startedAt: Date.now() })),
        addrs: state.config.mode === 'test'
          ? []
          : ports.map((p) => ({
              port: p,
              local: `192.168.1.6:${p}`,
              public: `203.0.113.42:${p}`,
              proto: state.config.udp ? 'udp' : 'tcp',
            })),
      }))
      toast('ok', '打洞已启动')
    }, 900)
  }

  const stop = async () => {
    if (desktop) {
      try {
        await coreCommand('stop')
        toast('info', '已停止，UPnP 映射已删除')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({ ...s, runState: 'stopping' }))
    window.setTimeout(() => {
      setState((s) => ({ ...s, runState: 'idle', instances: [], addrs: [], players: [], startedAt: null }))
      setSelected(null)
    }, 800)
  }

  const retry = async () => {
    if (desktop) {
      try {
        const failed = await coreCommand<string[]>('retry')
        if (failed && failed.length) toast('ok', `已重新拉起 ${failed.join('、')}`)
        else toast('info', '当前没有失败的实例')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({ ...s, runState: 'running', instances: s.instances.map((i) => ({ ...i, alive: true })) }))
  }

  const copy = async (text: string, label: string) => {
    let ok = true
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      try {
        const area = document.createElement('textarea')
        area.value = text
        document.body.appendChild(area)
        area.select()
        const copied = document.execCommand('copy')
        area.remove()
        if (!copied) ok = false
      } catch {
        ok = false
      }
    }
    toast(ok ? 'ok' : 'error', ok ? `${label}已复制` : '复制失败，请手动选中地址')
  }

  const clearLogs = () => setState((s) => ({ ...s, logs: [] }))

  const disconnect = async () => {
    if (!selectedPlayer) return
    const p = selectedPlayer
    if (p.proto === 'lan') {
      toast('warn', '局域网直连不经过内核，无法从这里断开')
      return
    }
    if (desktop) {
      try {
        const ok = await coreCommand<boolean>('player:disconnect', { key: p.key })
        toast(ok ? 'ok' : 'warn', ok ? `已断开 ${p.ip}` : '连接已经不在了')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({ ...s, players: s.players.filter((x) => x.key !== p.key) }))
    pushLog('gui', `[GUI] 已断开 ${p.proto}://${p.ip}:${p.port}`, p.inst)
    setSelected(null)
  }

  const ban = async (seconds: number | null) => {
    if (!selectedPlayer) return
    if (seconds === -1) {
      setBanTarget(selectedPlayer.ip)
      return
    }
    const p = selectedPlayer
    if (desktop) {
      try {
        await coreCommand('player:ban', { ip: p.ip, seconds })
        toast('ok', `已拉黑 ${p.ip}`)
        setSelected(null)
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    const entry: BlacklistEntry = {
      ip: p.ip,
      addedAt: Date.now(),
      expiresAt: seconds == null ? null : Date.now() + seconds * 1000,
    }
    setState((s) => ({
      ...s,
      blacklist: [entry, ...s.blacklist.filter((b) => b.ip !== p.ip)],
      players: s.players.filter((x) => x.key !== p.key),
    }))
    setSelected(null)
  }

  const clearSamples = async () => {
    if (desktop) {
      try {
        await coreCommand('players:clear-samples')
        toast('info', '已清空延迟曲线采样')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    if (!selectedPlayer) return
    setState((s) => ({
      ...s,
      players: s.players.map((p) =>
        p.key === selectedPlayer.key ? { ...p, history: [], rtt: null, quality: 'unknown' } : p,
      ),
    }))
  }

  const runNat = async () => {
    if (desktop) {
      try {
        await coreCommand('nat:run')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({ ...s, nat: { ...s.nat, running: true, done: false, probes: [] } }))
    window.setTimeout(() => {
      setState((s) => ({
        ...s,
        nat: {
          running: false,
          done: true,
          verdict: 'NAT1',
          title: 'UDP 全锥形（NAT1）',
          detail: '入站放行，最理想。DMZ 与 UPnP 至少开一个。',
          probes: [
            { server: 'stun.nextcloud.com:3478', result: 'NAT1', ok: true },
            { server: 'stun.miwifi.com:3478', result: 'NAT1', ok: true },
            { server: 'stun.radiojar.com:3478', result: 'NAT1', ok: true },
          ],
        },
      }))
    }, 2600)
  }

  const checkDomain = async () => {
    const host = state.config.domain.trim()
    if (!host) return
    if (desktop) {
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<{
          state?: string
          resolved?: string
          message?: string
          srv_host?: string
          srv_resolved?: string
          srv_state?: string
        }>('domain:check', { host })
        if (result?.state === 'ok') toast('ok', '域名解析已跟上')
        else if (result?.state === 'stale') toast('warn', `解析还是 ${result.resolved}`)
        else if (result?.state === 'error') toast('error', result.message || '解析失败')
        if (result?.srv_state === 'error') toast('error', `SRV 目标域名 ${result.srv_host} 无法解析`)
        else if (result?.srv_state === 'stale') toast('warn', `SRV 目标解析还是 ${result.srv_resolved}`)
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({ ...s, domain: { ...s.domain, host, state: 'checking' } }))
    window.setTimeout(() => {
      const ip = state.addrs[0]?.public.split(':')[0] || '203.0.113.42'
      setState((s) => ({ ...s, domain: { host, state: 'ok', resolved: ip, message: '已就绪' } }))
    }, 900)
  }

  const testNotify = async () => {
    if (desktop) {
      setTesting(true)
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<{ detail?: string }>('notify:test')
        toast('ok', result?.detail ? `测试通知已发送：${result.detail}` : '测试通知已发送')
      } catch (err) {
        toast('error', errorText(err))
      } finally {
        setTesting(false)
      }
      return
    }
    setTesting(true)
    window.setTimeout(() => {
      setTesting(false)
      toast('ok', '测试通知已发送')
    }, 1200)
  }

  const sendNotify = async () => {
    if (!state.addrs.length) return
    if (desktop) {
      setSending(true)
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<{ detail?: string }>('notify:send')
        toast('ok', result?.detail ? `开服通知已发送：${result.detail}` : '开服通知已发送')
      } catch (err) {
        toast('error', errorText(err))
      } finally {
        setSending(false)
      }
      return
    }
    setSending(true)
    window.setTimeout(() => {
      setSending(false)
      toast('ok', '开服通知已发送')
    }, 1200)
  }

  const applyWebNotifyManual = async (nextState: 'maintenance' | 'closed', note: string) => {
    if (desktop) {
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<typeof state.webNotify>('webnotify:manual', { state: nextState, note })
        if (result) setState((s) => ({ ...s, webNotify: result }))
        toast('ok', '已应用手动状态，正在推送')
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    setState((s) => ({
      ...s,
      webNotify: {
        ...(s.webNotify || {
          enabled: true, configured: true, autoMode: true, state: 'offline', autoState: 'offline', manual: false,
          note: '', playersOnline: 0, playersMax: 0, lastOk: false, lastError: '', lastAt: 0,
        }),
        enabled: s.config.web_notify_enable,
        configured: !!(s.config.web_notify_url && s.config.web_notify_secret_file),
        autoMode: false,
        state: nextState,
        manual: true,
        note,
        lastOk: true,
        lastError: '',
        lastAt: Date.now(),
      },
    }))
    toast('ok', '手动状态已推送')
  }


  const resendNotify = async (email: string) => {
    if (desktop) {
      try {
        await coreCommand('config:save', state.config)
        const result = await coreCommand<{ detail?: string }>('notify:resend', { email })
        toast('ok', result?.detail ? `已重发给 ${email}：${result.detail}` : `已重发给 ${email}`)
      } catch (err) {
        toast('error', errorText(err))
      }
      return
    }
    toast('ok', `已重发给 ${email}`)
  }

  const pickBrandIcon = async () => {
    if (!desktop) {
      toast('info', '头像选择只在桌面版可用')
      return
    }
    try {
      const result = await window.zerolstun!.core.pickBrandIcon()
      if (result.canceled) return
      if (result.dataUrl) setBrandIconUrl(result.dataUrl)
      if (result.name) patchConfig({ notify_brand_icon: result.name })
      toast('ok', '邮件头像已更新')
    } catch (err) {
      toast('error', errorText(err))
    }
  }

  const updateRecipients = (list: typeof state.recipients) => {
    const notes: Record<string, string> = {}
    for (const r of list) if (r.note) notes[r.email] = r.note
    setState((s) => ({
      ...s,
      recipients: list,
      config: {
        ...s.config,
        notify_mail_to: list.map((r) => r.email).join(', '),
        notify_mail_disabled: list.filter((r) => !r.enabled).map((r) => r.email).join(', '),
        notify_mail_notes: JSON.stringify(notes),
      },
    }))
  }

  const enabledRecipients = state.recipients.filter((r) => r.enabled).length

  const openNat = () => {
    setNatOpen(true)
    if (!state.nat.running && !state.nat.done) runNat()
  }

  const exportDiagnostics = async () => {
    if (!desktop) {
      toast('info', '诊断包导出仅在桌面版可用')
      return
    }
    try {
      await coreCommand('config:save', state.config)
      const result = await window.zerolstun!.core.exportDiagnostics()
      if (result.canceled) return
      toast('ok', `诊断包已导出：${result.files || 0} 个文件`)
    } catch (err) {
      toast('error', errorText(err))
    }
  }

  const openPath = async (kind: 'logs' | 'data' | 'config' | 'root') => {
    if (!desktop) {
      toast('info', '桌面版可直接打开目录')
      return
    }
    try {
      const error = await window.zerolstun!.core.openPath(kind)
      if (error) toast('error', error)
    } catch (err) {
      toast('error', errorText(err))
    }
  }

  if (!ready) {
    return (
      <div className="boot">
        <span className="logo boot-logo">
          <img src={appIcon} alt="" />
        </span>
        <span className="boot-text">正在启动内核…</span>
      </div>
    )
  }

  return (
    <div className="app">
      <TitleBar
        version={version}
        runState={state.runState}
        theme={theme}
        onToggleTheme={() => setTheme((t) => (t === 'light' ? 'dark' : 'light'))}
        onOpenAbout={() => setAboutOpen(true)}
        onOpenHelp={() => {
          if (desktop) coreCommand('open:help').catch(() => openPath('root'))
          else toast('info', '使用说明位于程序目录的 使用说明.md')
        }}
        onExportDiagnostics={exportDiagnostics}
        onOpenLogs={() => openPath('logs')}
        onOpenData={() => openPath('root')}
        aliveCount={state.instances.filter((i) => i.alive).length}
      />

      <div className="commandbar">
        <div className="cmd-title">
          <h1>
            内网端口打洞
            {forcedMock && <span className="demo-badge">演示数据</span>}
          </h1>
          <p>没有公网 IP，也能把本机端口开放给朋友</p>
        </div>

        <div className="cmd-actions">
          <Segmented
            value={state.config.mode}
            disabled={state.runState !== 'idle'}
            options={[
              { value: 'forward' as const, label: '转发模式', icon: <Radio size={14} /> },
              { value: 'test' as const, label: '测试模式', icon: <FlaskConical size={14} /> },
            ]}
            onChange={(mode) => {
              if (state.runState === 'running') return
              patchConfig({ mode })
            }}
          />

          <button type="button" className="btn ghost cmd-blacklist" onClick={() => setBlacklistOpen(true)}>
            <Shield size={15} />
            黑名单
            {state.blacklist.length > 0 && <span className="inline-count">{state.blacklist.length}</span>}
          </button>

          {state.runState === 'running' || state.runState === 'partial' ? (
            <button type="button" className="btn danger-soft cmd-primary" onClick={stop}>
              <Square size={14} fill="currentColor" />
              停止
            </button>
          ) : state.runState === 'stopping' ? (
            <button type="button" className="btn danger-soft cmd-primary" disabled>
              <span className="spinner sm" />
              停止中
            </button>
          ) : (
            <button
              type="button"
              className="btn primary cmd-primary"
              onClick={start}
              disabled={state.runState === 'starting'}
            >
              {state.runState === 'starting' ? <span className="spinner sm light" /> : <Play size={15} fill="currentColor" />}
              {state.runState === 'starting' ? '启动中' : '启动打洞'}
            </button>
          )}
        </div>
      </div>

      <main className="workspace">
        <aside className="col col-left">
          <ConfigPanel
            config={state.config}
            onChange={patchConfig}
            localIps={state.localIps || []}
            domain={state.domain}
            onCheckDomain={checkDomain}
            onOpenNat={openNat}
          />
        </aside>

        <section className="col col-center">
          <PlayersCard
            players={state.players}
            selected={selected}
            onSelect={(key) => {
              setSelected(key)
              setSelectedGone(false)
            }}
            onDisconnect={disconnect}
            onBan={ban}
            running={state.runState === 'running' || state.runState === 'partial'}
          />
          <LatencyCard player={selectedPlayer} gone={selectedGone} onClear={clearSamples} />
        </section>

        <section className="col col-right">
          <ResultCard
            addrs={state.addrs}
            domain={state.domain}
            runState={state.runState}
            startedAt={state.startedAt}
            notifyKind={notifyKind}
            recipientCount={state.recipients.length}
            enabledCount={enabledRecipients}
            onCopy={copy}
            onOpenNotify={() => setNotifyOpen(true)}
            onSendNotify={sendNotify}
            sending={sending}
            testMode={state.config.mode === 'test'}
            webNotifyOn={state.config.web_notify_enable}
            webNotify={state.webNotify}
            onOpenWebNotify={() => setWebNotifyOpen(true)}
          />
          <LogCard
            logs={state.logs}
            ports={state.instances.map((i) => i.port).filter((p) => p > 0)}
            onClear={clearLogs}
          />
        </section>
      </main>

      <StatusBar
        runState={state.runState}
        instances={state.instances}
        startedAt={state.startedAt}
        io={state.io}
        kernelVersion={state.kernelVersion}
        onRetry={retry}
      />

      <NotificationModal
        open={notifyOpen}
        onClose={() => {
          setNotifyOpen(false)
          if (desktop) {
            coreCommand('config:save', state.config).catch((err) => toast('warn', `配置保存失败：${errorText(err)}`))
          }
        }}
        config={state.config}
        onChange={patchConfig}
        recipients={state.recipients}
        onRecipientsChange={updateRecipients}
        notifyKind={notifyKind}
        onKindChange={(kind) => {
          setState((s) => {
            const isMail = (k: string) => k === 'qqmail' || k === 'mail163'
            let profiles: Record<string, { from?: string; code?: string }> = {}
            try {
              profiles = JSON.parse(s.config.notify_mail_profiles || '{}') || {}
            } catch {
              profiles = {}
            }
            const current = s.config.notify_kind
            if (isMail(current)) {
              profiles[current] = { from: s.config.notify_mail_from, code: s.config.notify_mail_code }
            }
            const next = { ...s.config, notify_kind: kind, notify_mail_profiles: JSON.stringify(profiles) }
            if (isMail(kind) && profiles[kind]) {
              next.notify_mail_from = profiles[kind].from || ''
              next.notify_mail_code = profiles[kind].code || ''
            }
            return { ...s, config: next }
          })
        }}
        onTest={testNotify}
        testing={testing}
        running={state.runState === 'running' || state.runState === 'partial'}
        onResend={resendNotify}
        iconUrl={brandIconUrl}
        onPickIcon={pickBrandIcon}
      />

      <WebNotifyModal
        open={webNotifyOpen}
        onClose={() => {
          setWebNotifyOpen(false)
          if (desktop) {
            coreCommand('config:save', state.config).catch((err) => toast('warn', `配置保存失败：${errorText(err)}`))
          }
        }}
        config={state.config}
        onChange={patchConfig}
        status={state.webNotify}
        onManual={applyWebNotifyManual}
      />

      <BlacklistModal
        open={blacklistOpen}
        onClose={() => setBlacklistOpen(false)}
        entries={state.blacklist}
        onRemove={async (ip) => {
          if (desktop) await coreCommand('blacklist:remove', { ip }).catch((e) => toast('error', errorText(e)))
          else setState((s) => ({ ...s, blacklist: s.blacklist.filter((b) => b.ip !== ip) }))
        }}
        onClear={async () => {
          if (desktop) await coreCommand('blacklist:clear').catch((e) => toast('error', errorText(e)))
          else setState((s) => ({ ...s, blacklist: [] }))
        }}
      />

      <NatModal open={natOpen} onClose={() => setNatOpen(false)} nat={state.nat} onRun={runNat} />
      <AboutModal open={aboutOpen} onClose={() => setAboutOpen(false)} version={version} />
      <BanDialog
        open={banTarget != null}
        onClose={() => setBanTarget(null)}
        ip={banTarget}
        onConfirm={async (seconds) => {
          setBanTarget(null)
          if (!selectedPlayer) return
          const p = selectedPlayer
          if (desktop) {
            try {
              await coreCommand('player:ban', { ip: p.ip, seconds })
              toast('ok', `已拉黑 ${p.ip}`)
              setSelected(null)
            } catch (err) {
              toast('error', errorText(err))
            }
          } else {
            const entry: BlacklistEntry = {
              ip: p.ip,
              addedAt: Date.now(),
              expiresAt: seconds == null ? null : Date.now() + seconds * 1000,
            }
            setState((s) => ({
              ...s,
              blacklist: [entry, ...s.blacklist.filter((b) => b.ip !== p.ip)],
              players: s.players.filter((x) => x.key !== p.key),
            }))
            setSelected(null)
          }
        }}
      />

      <div className="toasts">
        {toasts.map((t) => (
          <div key={t.id} className={`toast ${t.kind}`}>
            {toastIcon[t.kind]}
            <span>{t.text}</span>
            <button type="button" onClick={() => setToasts((list) => list.filter((x) => x.id !== t.id))}>
              <X size={13} />
            </button>
          </div>
        ))}
      </div>
    </div>
  )
}
