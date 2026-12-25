export type Proto = 'tcp' | 'udp' | 'lan'
export type Quality = 'good' | 'fair' | 'poor' | 'unknown'
export type RunState = 'idle' | 'starting' | 'running' | 'stopping' | 'partial'
export type LogLevel = 'gui' | 'info' | 'ok' | 'warn' | 'error' | 'muted'

export type NotifyKind =
  | 'off'
  | 'qqmail'
  | 'mail163'
  | 'pushplus'
  | 'wecom'
  | 'dingtalk'
  | 'feishu'
  | 'telegram'

export interface Config {
  mode: 'forward' | 'test'
  method: 'socket' | 'socat' | 'gost' | 'none'
  target_ip: string
  target_port: string
  custom_game: string
  bind_ip: string
  bind_port: string
  stun: string
  keepalive: string
  interval: string
  udp: boolean
  upnp: boolean
  quit_on_change: boolean
  retry: boolean
  verbose: boolean
  notify_kind: string
  notify_url: string
  notify_chat: string
  notify_mail_from: string
  notify_mail_code: string
  notify_mail_to: string
  notify_mail_disabled: string
  notify_mail_notes: string
  notify_mail_profiles: string
  notify_brand_name: string
  notify_brand_icon: string
  notify_note: string
  domain: string
  srv_domain: string
  srv_service: string
  srv_proto: string
  srv_enable: boolean
  srv_token: string
  srv_port: string
  web_notify_enable: boolean
  web_notify_auto_mode: boolean
  web_notify_url: string
  web_notify_secret_file: string
  web_notify_game: string
  web_notify_version: string
  web_notify_players_max: string
}

export type WebNotifyState = 'online' | 'offline' | 'busy' | 'maintenance' | 'closed'

export interface WebNotifyStatus {
  enabled: boolean
  configured: boolean
  autoMode: boolean
  state: WebNotifyState
  autoState: WebNotifyState
  manual: boolean
  note: string
  playersOnline: number
  playersMax: number
  lastOk: boolean
  lastError: string
  lastAt: number
}

export interface Player {
  key: string
  inst: number | null
  ip: string
  port: number
  proto: Proto
  region: string
  rtt: number | null
  joinedAt: number
  lastSeen: number
  history: { t: number; v: number }[]
  quality: Quality
  gone?: boolean
}

export interface Instance {
  port: number
  alive: boolean
  exitCode?: number | null
  startedAt?: number
}

export interface AddrPair {
  port: number
  local: string
  public: string
  proto: 'tcp' | 'udp'
}

export interface LogLine {
  id: number
  t: number
  port?: number | null
  level: LogLevel
  text: string
}

export interface IoStats {
  conns: number
  udp: number
  down: number
  up: number
}

export interface Recipient {
  email: string
  enabled: boolean
  note: string
}

export interface BlacklistEntry {
  ip: string
  addedAt: number
  expiresAt: number | null
}

export interface NatProbe {
  server: string
  result: string
  ok: boolean
}

export interface NatReport {
  running: boolean
  done: boolean
  verdict: 'NAT1' | 'NAT2' | 'NAT3' | 'NAT4' | 'unknown' | null
  title: string
  detail: string
  probes: NatProbe[]
  at?: number
}

export interface DomainStatus {
  host: string
  state: 'idle' | 'checking' | 'ok' | 'stale' | 'error'
  resolved: string
  message?: string
  srv_host?: string
  srv_resolved?: string
  srv_state?: 'idle' | 'checking' | 'ok' | 'stale' | 'error'
}

export interface UiState {
  runState: RunState
  instances: Instance[]
  addrs: AddrPair[]
  players: Player[]
  logs: LogLine[]
  io: IoStats
  startedAt: number | null
  config: Config
  recipients: Recipient[]
  blacklist: BlacklistEntry[]
  nat: NatReport
  domain: DomainStatus
  notifyKind: NotifyKind
  notifyMessage: string
  localIps?: string[]
  kernel?: 'zerolstun'
  kernelVersion?: string
  webNotify?: WebNotifyStatus
}

export const WEB_NOTIFY_LABELS: Record<WebNotifyState, string> = {
  online: '在线',
  offline: '离线',
  busy: '繁忙',
  maintenance: '维护/更新',
  closed: '停服',
}

export const NOTIFY_LABELS: Record<NotifyKind, string> = {
  off: '关闭',
  qqmail: 'QQ 邮箱',
  mail163: '网易邮箱',
  pushplus: 'PushPlus',
  wecom: '企业微信',
  dingtalk: '钉钉',
  feishu: '飞书',
  telegram: 'Telegram',
}

export const PRESETS: { name: string; ports: string[]; udp: boolean }[] = [
  { name: '我的世界（Java 版）', ports: ['25565'], udp: false },
  { name: '我的世界（基岩版）', ports: ['19132'], udp: true },
  { name: '泰拉瑞亚', ports: ['7777'], udp: false },
  { name: '求生之路 2 / CS2', ports: ['27015'], udp: true },
  { name: '星露谷物语', ports: ['24642'], udp: true },
  { name: '幻兽帕鲁', ports: ['8211'], udp: true },
  { name: 'Among Us', ports: ['22023'], udp: true },
  { name: '瓦尔海姆', ports: ['2456', '2457'], udp: true },
  { name: '僵尸毁灭工程', ports: ['16261', '16262'], udp: true },
  { name: '饥荒联机版', ports: ['10999', '11000'], udp: true },
  { name: '雾锁王国', ports: ['15636', '15637'], udp: true },
  { name: '方舟：生存进化', ports: ['7777', '7778', '27015'], udp: true },
]
