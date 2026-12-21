import { useState } from 'react'
import { Bell, Copy, Check, Globe2, Radio, Settings2, Send } from 'lucide-react'
import type { AddrPair, DomainStatus, NotifyKind, RunState, WebNotifyStatus } from '../types'

import { NOTIFY_LABELS, WEB_NOTIFY_LABELS } from '../types'
import { combineAddrs, formatDuration, publicPort } from '../lib/format'

export function ResultCard({
  addrs,
  domain,
  runState,
  startedAt,
  notifyKind,
  recipientCount,
  enabledCount,
  onCopy,
  onOpenNotify,
  onSendNotify,
  sending,
  testMode = false,
  webNotifyOn = false,
  webNotify,
  onOpenWebNotify,
}: {
  addrs: AddrPair[]
  domain: DomainStatus
  runState: RunState
  startedAt: number | null
  notifyKind: NotifyKind
  recipientCount: number
  enabledCount: number
  onCopy: (text: string, label: string) => void
  onOpenNotify: () => void
  onSendNotify: () => void
  sending: boolean
  testMode?: boolean
  webNotifyOn?: boolean
  webNotify?: WebNotifyStatus
  onOpenWebNotify?: () => void
}) {
  const [copied, setCopied] = useState(false)
  const now = Date.now()
  const running = runState === 'running' || runState === 'partial'
  const publicText = combineAddrs(addrs)
  const publicPorts = addrs.map((a) => publicPort(a.public))
  const hasDomain = !testMode && !!domain.host && domain.state !== 'error'
  const primary = hasDomain
    ? combineAddrs(addrs.map((a) => ({ port: 0, public: `${domain.host}:${publicPort(a.public)}` })))
    : publicText
  const copyText = hasDomain
    ? publicPorts.map((p) => `${domain.host}:${p}`).join(', ')
    : publicText
  const localText = addrs.map((a) => a.local).join(', ')

  const copyPrimary = async () => {
    if (!copyText) return
    onCopy(copyText, hasDomain ? '域名地址' : '公网地址')
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1400)
  }

  const notifySummary =
    notifyKind === 'off'
      ? '已关闭'
      : notifyKind === 'qqmail' || notifyKind === 'mail163'
        ? `${NOTIFY_LABELS[notifyKind]} · ${recipientCount} 位收件人${enabledCount < recipientCount ? `（${enabledCount} 启用）` : ''}`
        : NOTIFY_LABELS[notifyKind]

  const webNotifyActive = !!webNotifyOn && !!webNotify?.configured
  const webNotifySummary = !webNotifyOn
    ? '已关闭'
    : !webNotify?.configured
      ? '配置不完整'
      : webNotify?.lastError
        ? `发送失败：${webNotify.lastError}`
        : webNotify?.enabled
          ? `已启用 · ${WEB_NOTIFY_LABELS[webNotify.state]} · ${webNotify.playersOnline}${webNotify.playersMax > 0 ? `/${webNotify.playersMax}` : ''} 人`
          : '未启用'

  return (
    <section className="result-card card">
      <div className="address-plate">
        <div className="plate-glow" />
        <div className="plate-head">
          <span className={`live-dot ${running ? 'on' : ''}`} />
          <span>{hasDomain ? '域名地址' : '公网地址'}</span>
          <div className="grow" />
          {startedAt && running && (
            <span className="plate-time mono">{formatDuration((now - startedAt) / 1000)}</span>
          )}
        </div>

        <div className="plate-main">
          <div className={`plate-addr mono ${primary ? '' : 'empty'}`}>
            {primary || (running ? '正在获取地址…' : '尚未启动')}
          </div>
          <button type="button" className="plate-copy" onClick={copyPrimary} disabled={!copyText} title="复制地址">
            {copied ? <Check size={15} /> : <Copy size={15} />}
            {copied ? '已复制' : '复制'}
          </button>
        </div>

        <div className="plate-lines">
          {hasDomain && publicText && (
            <div className="plate-line">
              <span>IP</span>
              <code>{publicText}</code>
              <button type="button" className="plate-mini" onClick={() => onCopy(publicText, '公网 IP')}>
                <Copy size={12} />
              </button>
            </div>
          )}
          <div className="plate-line">
            <span>内网</span>
            <code>{localText || '—'}</code>
          </div>
          {!testMode && (
            <div className="plate-line">
              <span>域名</span>
              <code className={hasDomain ? (domain.state === 'ok' ? 'ok' : 'stale') : ''}>
                {domain.host || '未设置'}
                {domain.state === 'ok' && hasDomain ? ' · 已就绪' : ''}
                {domain.state === 'stale' && hasDomain ? ` · 解析 ${domain.resolved}` : ''}
              </code>
            </div>
          )}
        </div>

        <svg className="plate-rings" viewBox="0 0 220 220" aria-hidden="true">
          <circle cx="220" cy="20" r="70" />
          <circle cx="220" cy="20" r="110" />
          <circle cx="220" cy="20" r="150" />
        </svg>
      </div>

      <div className="notify-strip">
        <span className={`notify-icon ${notifyKind === 'off' ? 'off' : ''}`}>
          <Bell size={15} />
        </span>
        <div className="notify-meta">
          <p>开服通知</p>
          <span>{notifySummary}</span>
        </div>
        <div className="grow" />
        <button type="button" className="btn tiny" onClick={onOpenNotify}>
          <Settings2 size={14} />
          配置
        </button>
        <button
          type="button"
          className="btn tiny primary"
          onClick={onSendNotify}
          disabled={notifyKind === 'off' || !addrs.length || sending}
        >
          {sending ? <Radio size={14} className="spin" /> : <Send size={14} />}
          {sending ? '发送中' : '发送'}
        </button>
      </div>

      <div className="notify-strip">
        <span className={`notify-icon ${webNotifyActive ? '' : 'off'}`}>
          <Globe2 size={15} />
        </span>
        <div className="notify-meta">
          <p>站点状态推送</p>
          <span>{webNotifySummary}</span>
        </div>
        <div className="grow" />
        <button type="button" className="btn tiny" onClick={onOpenWebNotify}>
          <Settings2 size={14} />
          配置
        </button>
      </div>
    </section>
  )
}
