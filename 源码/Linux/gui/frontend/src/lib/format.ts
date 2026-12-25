import type { Quality } from '../types'

export const pad2 = (n: number) => String(n).padStart(2, '0')

export function clock(t: number): string {
  const d = new Date(t)
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`
}

export function clockShort(t: number): string {
  const d = new Date(t)
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

export function dateTime(t: number): string {
  const d = new Date(t)
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

export function formatDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '—'
  const s = Math.floor(sec)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const r = s % 60
  if (h > 0) return `${h}:${pad2(m)}:${pad2(r)}`
  return `${pad2(m)}:${pad2(r)}`
}

export function formatRate(bytesPerSec: number): string {
  if (!bytesPerSec) return '0 B/s'
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s']
  let value = bytesPerSec
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value >= 100 ? value.toFixed(0) : value >= 10 ? value.toFixed(1) : value.toFixed(2)} ${units[i]}`
}

export function formatRtt(rtt: number | null | undefined): string {
  if (rtt == null || rtt < 0) return '—'
  return `${rtt < 10 ? rtt.toFixed(1) : Math.round(rtt)} ms`
}

export function qualityOf(history: { t: number; v: number }[], now = Date.now()): Quality {
  const recent = history.filter((p) => now - p.t <= 60_000)
  if (!recent.length) return 'unknown'
  const avg = recent.reduce((sum, p) => sum + p.v, 0) / recent.length
  if (avg <= 60) return 'good'
  if (avg <= 120) return 'fair'
  return 'poor'
}

export function average(history: { t: number; v: number }[]): number | null {
  if (!history.length) return null
  return history.reduce((s, p) => s + p.v, 0) / history.length
}

export function minMax(history: { t: number; v: number }[]): [number, number] {
  if (!history.length) return [0, 0]
  let lo = Infinity
  let hi = -Infinity
  for (const p of history) {
    lo = Math.min(lo, p.v)
    hi = Math.max(hi, p.v)
  }
  return [lo, hi]
}

export function secondsLeft(expiresAt: number | null, now = Date.now()): string {
  if (expiresAt == null) return '永久'
  const left = Math.max(0, Math.round((expiresAt - now) / 1000))
  if (left <= 0) return '已到期'
  const d = Math.floor(left / 86400)
  const h = Math.floor((left % 86400) / 3600)
  const m = Math.floor((left % 3600) / 60)
  if (d > 0) return `${d} 天 ${h} 小时`
  if (h > 0) return `${h} 小时 ${m} 分`
  if (m > 0) return `${m} 分 ${left % 60} 秒`
  return `${left} 秒`
}

export function maskEmail(email: string): string {
  const [name, domain] = email.split('@')
  if (!domain) return email
  const head = name.slice(0, 1)
  return `${head}${name.length > 2 ? '***' : '*'}@${domain}`
}

export function splitList(raw: string): string[] {
  return raw
    .split(/[,;、，；\s]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

export function combineAddrs(addrs: { port: number; public: string }[]): string {
  if (!addrs.length) return ''
  const groups: { host: string; ports: string[] }[] = []
  for (const item of addrs) {
    const idx = item.public.lastIndexOf(':')
    const host = item.public.slice(0, idx)
    const port = item.public.slice(idx + 1)
    const group = groups.find((g) => g.host === host)
    if (group) group.ports.push(port)
    else groups.push({ host, ports: [port] })
  }
  return groups
    .map((g) => g.ports.map((p, i) => (i === 0 ? `${g.host}:${p}` : `:${p}`)).join(' / '))
    .join(', ')
}

export function domainAddrs(domain: string, ports: number[]): string {
  if (!domain || !ports.length) return ''
  return ports.map((p) => `${domain}:${p}`).join(', ')
}

/** 公网映射端口（注意不是本机目标端口）。 */
export function publicPort(publicAddr: string): string {
  const idx = publicAddr.lastIndexOf(':')
  return idx >= 0 ? publicAddr.slice(idx + 1) : publicAddr
}

/** 把样本按时间窗口裁切，返回绘图用的点。 */
export function windowed(
  history: { t: number; v: number }[],
  windowSec: number,
  now = Date.now(),
): { t: number; v: number }[] {
  const from = now - windowSec * 1000
  return history.filter((p) => p.t >= from)
}
