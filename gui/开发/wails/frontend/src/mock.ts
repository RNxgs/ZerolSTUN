import type {
  BlacklistEntry,
  Config,
  LogLevel,
  LogLine,
  Player,
  Recipient,
  UiState,
} from './types'

const now = Date.now()

export const defaultConfig: Config = {
  mode: 'forward',
  method: 'socket',
  target_ip: '127.0.0.1',
  target_port: '2456,2457',
  custom_game: '',
  bind_ip: '0.0.0.0',
  bind_port: '0',
  stun: '',
  keepalive: '',
  interval: '15',
  udp: true,
  upnp: true,
  quit_on_change: false,
  retry: false,
  verbose: false,
  notify_kind: 'qqmail',
  notify_url: '',
  notify_chat: '',
  notify_mail_from: 'you@example.com',
  notify_mail_code: '',
  notify_mail_to: '',
  notify_mail_disabled: '',
  notify_mail_notes: '{}',
  notify_mail_profiles: '{}',
  notify_brand_name: 'ZEROLSTUN',
  notify_brand_icon: 'brand_icon.png',
  notify_note: '',
  domain: 'example.com',
  srv_domain: '',
  srv_service: '_minecraft',
  srv_proto: '_tcp',
  srv_enable: false,
  srv_token: '',
  srv_port: '25565',
  web_notify_enable: true,
  web_notify_auto_mode: true,
  web_notify_url: '',
  web_notify_secret_file: '',
  web_notify_game: '',
  web_notify_version: '',
  web_notify_players_max: '',
}

function makeHistory(base: number, spread: number, count = 150): { t: number; v: number }[] {
  const out: { t: number; v: number }[] = []
  let v = base
  for (let i = count; i >= 0; i--) {
    v += (Math.random() - 0.5) * spread
    v = Math.max(base * 0.45, Math.min(base * 1.9, v))
    if (i % 23 === 0) v = base + (Math.random() - 0.5) * spread * 2.2
    out.push({ t: now - i * 3000, v: Math.round(v * 10) / 10 })
  }
  return out
}

export const mockPlayers: Player[] = [
  {
    key: 'inst1|tcp|203.0.113.87|50512',
    inst: 2456,
    ip: '203.0.113.87',
    port: 50512,
    proto: 'tcp',
    region: '山西 · 阳泉 / 联通',
    rtt: 28,
    joinedAt: now - 1000 * 60 * 18,
    lastSeen: now,
    history: makeHistory(31, 6),
    quality: 'good',
  },
  {
    key: 'inst1|tcp|198.51.100.24|61140',
    inst: 2457,
    ip: '198.51.100.24',
    port: 61140,
    proto: 'tcp',
    region: '广东 · 深圳 / 电信',
    rtt: 76,
    joinedAt: now - 1000 * 60 * 9,
    lastSeen: now,
    history: makeHistory(74, 18),
    quality: 'fair',
  },
  {
    key: 'inst1|tcp|192.0.2.155|54820',
    inst: 2456,
    ip: '192.0.2.155',
    port: 54820,
    proto: 'tcp',
    region: '江苏 · 南京 / 移动',
    rtt: 145,
    joinedAt: now - 1000 * 60 * 4,
    lastSeen: now,
    history: makeHistory(138, 34),
    quality: 'poor',
  },
  {
    key: 'inst1|tcp|203.0.113.201|51234',
    inst: 2457,
    ip: '203.0.113.201',
    port: 51234,
    proto: 'tcp',
    region: '北京 / 联通',
    rtt: 52,
    joinedAt: now - 1000 * 60 * 26,
    lastSeen: now,
    history: makeHistory(54, 10),
    quality: 'good',
  },
  {
    key: 'inst1|tcp|198.51.100.77|60001',
    inst: 2456,
    ip: '198.51.100.77',
    port: 60001,
    proto: 'tcp',
    region: '上海 / 电信',
    rtt: 104,
    joinedAt: now - 1000 * 60 * 12,
    lastSeen: now,
    history: makeHistory(101, 22),
    quality: 'fair',
  },
  {
    key: 'inst1|tcp|192.0.2.44|45012',
    inst: 2457,
    ip: '192.0.2.44',
    port: 45012,
    proto: 'tcp',
    region: '四川 · 成都 / 电信',
    rtt: 38,
    joinedAt: now - 1000 * 60 * 31,
    lastSeen: now,
    history: makeHistory(41, 8),
    quality: 'good',
  },
]

export const mockRecipients: Recipient[] = [
  { email: 'alice@example.com', enabled: true, note: '示例一' },
  { email: 'bob@example.com', enabled: true, note: '示例二' },
  { email: 'game@example.com', enabled: false, note: '备用' },
]

export const mockBlacklist: BlacklistEntry[] = [
  { ip: '203.0.113.9', addedAt: now - 1000 * 60 * 42, expiresAt: now + 1000 * 60 * 43 },
  { ip: '198.51.100.66', addedAt: now - 1000 * 60 * 60 * 25, expiresAt: null },
]

const rawLogs: [number, LogLevel, string, number | null][] = [
  [0, 'gui', '[GUI] 启动命令: zerolstun.exe map --proto udp --bind-port 0 --target 127.0.0.1:2456 --interval 15 --upnp auto', 2456],
  [1, 'gui', '[GUI] 启动命令: zerolstun.exe map --proto udp --bind-port 0 --target 127.0.0.1:2457 --interval 15 --upnp auto', 2457],
  [2, 'muted', 'zerolstun 1.0.1', 2456],
  [3, 'muted', '正在扫描 UPnP 设备…', 2456],
  [4, 'muted', '[UPnP] 发现路由器 192.168.2.1', 2456],
  [5, 'ok', 'UPnP：映射成功', 2456],
  [6, 'muted', 'zerolstun 1.0.1', 2457],
  [7, 'muted', '[UPnP] 发现路由器 192.168.2.1', 2457],
  [8, 'ok', 'UPnP：映射成功', 2457],
  [9, 'ok', '内网端口 2456：可连接', 2456],
  [10, 'ok', '公网端口 2456：可连接', 2456],
  [11, 'ok', '内网端口 2457：可连接', 2457],
  [12, 'ok', '公网端口 2457：可连接', 2457],
  [13, 'info', 'udp://192.168.2.6:2456 <--ZerolSTUN--> udp://203.0.113.42:2456', 2456],
  [14, 'info', 'udp://192.168.2.6:2457 <--ZerolSTUN--> udp://203.0.113.42:2457', 2457],
  [15, 'muted', '保活已连接 www.baidu.com:80', 2456],
  [16, 'muted', '保活已连接 www.baidu.com:80', 2457],
  [17, 'ok', '已加入 tcp://203.0.113.87:50512', 2456],
  [18, 'ok', '已加入 tcp://198.51.100.24:61140', 2457],
  [19, 'muted', '保活连接已恢复', 2456],
  [20, 'ok', '已加入 tcp://192.0.2.155:54820', 2456],
  [21, 'warn', '目标端口暂未开放，等待开放中。', 2457],
  [22, 'ok', '已离开 tcp://203.0.113.87:50512', 2456],
  [23, 'ok', '已加入 tcp://203.0.113.87:50512', 2456],
]

export function mockLogs(): LogLine[] {
  const start = now - 1000 * 60 * 18
  return rawLogs.map(([i, level, text, port], index) => ({
    id: index + 1,
    t: start + i * 43_000 + (i % 3) * 1200,
    level,
    text,
    port,
  }))
}

export const initialState: UiState = {
  runState: 'running',
  instances: [
    { port: 2456, alive: true, startedAt: now - 1000 * 60 * 18 },
    { port: 2457, alive: true, startedAt: now - 1000 * 60 * 18 },
  ],
  addrs: [
    { port: 2456, local: '192.168.2.6:2456', public: '203.0.113.42:2456', proto: 'udp' },
    { port: 2457, local: '192.168.2.6:2457', public: '203.0.113.42:2457', proto: 'udp' },
  ],
  players: mockPlayers,
  logs: mockLogs(),
  io: { conns: 3, udp: 2, down: 268_400, up: 91_300 },
  startedAt: now - 1000 * 60 * 18,
  config: defaultConfig,
  recipients: mockRecipients,
  blacklist: mockBlacklist,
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
    at: now - 1000 * 60 * 60,
  },
  domain: {
    host: 'example.com',
    state: 'ok',
    resolved: '203.0.113.42',
    message: '已就绪',
  },
  notifyKind: 'qqmail',
  notifyMessage: '',
  localIps: ['192.168.2.6'],
  kernel: 'zerolstun',
  kernelVersion: 'zerolstun 0.1.0-dev',
  webNotify: {
    enabled: false,
    configured: false,
    autoMode: true,
    state: 'offline',
    autoState: 'offline',
    manual: false,
    note: '',
    playersOnline: 0,
    playersMax: 0,
    lastOk: false,
    lastError: '',
    lastAt: 0,
  },
}

export function makeIdleState(config = defaultConfig): UiState {
  return {
    runState: 'idle',
    instances: [],
    addrs: [],
    players: [],
    logs: [],
    io: { conns: 0, udp: 0, down: 0, up: 0 },
    startedAt: null,
    config,
    recipients: mockRecipients,
    blacklist: mockBlacklist,
    nat: {
      running: false,
      done: false,
      verdict: null,
      title: '',
      detail: '',
      probes: [],
    },
    domain: { host: config.domain, state: 'idle', resolved: '', message: '' },
    notifyKind: 'qqmail',
    notifyMessage: '',
    localIps: ['192.168.2.6'],
    kernel: 'zerolstun',
    kernelVersion: 'zerolstun 0.1.0-dev',
    webNotify: {
      enabled: false,
      configured: false,
      autoMode: true,
      state: 'offline',
      autoState: 'offline',
      manual: false,
      note: '',
      playersOnline: 0,
      playersMax: 0,
      lastOk: false,
      lastError: '',
      lastAt: 0,
    },
  }
}

