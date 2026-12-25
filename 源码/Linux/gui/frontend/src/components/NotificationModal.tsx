import { useState } from 'react'
import {
  Bell,
  Building2,
  Camera,
  Check,
  Eye,
  EyeOff,
  Mail,
  MessageSquare,
  MessagesSquare,
  Pencil,
  Plus,
  Send,
  Smartphone,
  Trash2,
} from 'lucide-react'
import type { Config, NotifyKind, Recipient } from '../types'
import { NOTIFY_LABELS, PRESETS } from '../types'
import { Field, Modal } from './ui'

const KIND_OPTIONS: { value: NotifyKind; label: string; icon: React.ReactNode }[] = [
  { value: 'qqmail', label: 'QQ 邮箱', icon: <Mail size={16} /> },
  { value: 'mail163', label: '网易邮箱', icon: <Mail size={16} /> },
  { value: 'pushplus', label: 'PushPlus', icon: <Smartphone size={16} /> },
  { value: 'wecom', label: '企业微信', icon: <Building2 size={16} /> },
  { value: 'dingtalk', label: '钉钉', icon: <MessageSquare size={16} /> },
  { value: 'feishu', label: '飞书', icon: <MessagesSquare size={16} /> },
  { value: 'telegram', label: 'Telegram', icon: <Send size={16} /> },
  { value: 'off', label: '关闭通知', icon: <Bell size={16} /> },
]

const isMail = (kind: NotifyKind) => kind === 'qqmail' || kind === 'mail163'

export function NotificationModal({
  open,
  onClose,
  config,
  onChange,
  recipients,
  onRecipientsChange,
  notifyKind,
  onKindChange,
  onTest,
  testing,
  running,
  onResend,
  iconUrl,
  onPickIcon,
}: {
  open: boolean
  onClose: () => void
  config: Config
  onChange: (patch: Partial<Config>) => void
  recipients: Recipient[]
  onRecipientsChange: (list: Recipient[]) => void
  notifyKind: NotifyKind
  onKindChange: (kind: NotifyKind) => void
  onTest: () => void
  testing: boolean
  running: boolean
  onResend: (email: string) => Promise<void>
  iconUrl: string
  onPickIcon: () => Promise<void>
}) {
  const [showCode, setShowCode] = useState(false)
  const [newMail, setNewMail] = useState('')
  const [error, setError] = useState('')
  const [resending, setResending] = useState<string | null>(null)
  const [picking, setPicking] = useState(false)

  const mail = isMail(notifyKind)
  const preset = PRESETS.find(
    (p) =>
      p.udp === config.udp &&
      p.ports.join(',') === config.target_port.split(/[,;、，；\s]+/).filter(Boolean).join(','),
  )
  const gameLabel = preset?.name || config.custom_game.trim() || 'ZerolSTUN 服务器'

  const addRecipient = () => {
    const email = newMail.trim()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      setError('邮箱格式不正确')
      return
    }
    if (recipients.some((r) => r.email.toLowerCase() === email.toLowerCase())) {
      setError('这个邮箱已在列表中')
      return
    }
    if (recipients.length >= 20) {
      setError('最多 20 个收件人')
      return
    }
    setError('')
    setNewMail('')
    onRecipientsChange([...recipients, { email, enabled: true, note: '' }])
  }

  const updateRecipient = (index: number, patch: Partial<Recipient>) => {
    onRecipientsChange(recipients.map((r, i) => (i === index ? { ...r, ...patch } : r)))
  }

  const commitEmail = (index: number, raw: string) => {
    const email = raw.trim()
    if (!email) {
      setError('收件邮箱不能为空')
      return
    }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
      setError(`邮箱格式不正确：${email}`)
      return
    }
    if (recipients.some((r, i) => i !== index && r.email.toLowerCase() === email.toLowerCase())) {
      setError('这个邮箱已在列表中')
      return
    }
    setError('')
    if (email !== raw) updateRecipient(index, { email })
  }

  const pickIcon = async () => {
    setPicking(true)
    try {
      await onPickIcon()
    } finally {
      setPicking(false)
    }
  }

  const enabled = recipients.filter((r) => r.enabled).length

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="开服通知"
      subtitle="拿到公网地址后，把开服信息发给朋友"
      icon={<Bell size={17} />}
      width={760}
      className="notify-modal"
      footer={
        <>
          <span className="foot-note">
            {notifyKind === 'off' ? '通知当前关闭' : isMail(notifyKind) ? `${enabled}/${recipients.length} 位收件人启用` : NOTIFY_LABELS[notifyKind]}
          </span>
          <div className="grow" />
          <button type="button" className="btn ghost" onClick={onTest} disabled={testing || notifyKind === 'off'}>
            {testing ? <span className="spinner sm" /> : <Send size={14} />}
            {testing ? '发送中…' : '发送测试'}
          </button>
          <button type="button" className="btn primary" onClick={onClose}>
            完成
          </button>
        </>
      }
    >
      <div className="sheet-section">
        <h3>通知方式</h3>
        <div className="kind-grid">
          {KIND_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              className={`kind-tile ${notifyKind === opt.value ? 'active' : ''}`}
              onClick={() => onKindChange(opt.value)}
            >
              <span className="kind-icon">{opt.icon}</span>
              {opt.label}
              {notifyKind === opt.value && <Check size={13} className="kind-check" />}
            </button>
          ))}
        </div>
      </div>

      {mail && (
        <>
          <div className="sheet-section">
            <h3>{notifyKind === 'qqmail' ? 'QQ 邮箱账户' : '网易邮箱账户'}</h3>
            <div className="form-row">
              <Field label="发件邮箱">
                <input
                  className="input mono"
                  value={config.notify_mail_from}
                  placeholder="you@qq.com"
                  spellCheck={false}
                  onChange={(e) => onChange({ notify_mail_from: e.target.value.trim() })}
                />
              </Field>
              <Field label="SMTP 授权码">
                <div className="input-with-icon">
                  <input
                    className="input mono"
                    type={showCode ? 'text' : 'password'}
                    value={config.notify_mail_code}
                    placeholder="16 位授权码"
                    spellCheck={false}
                    onChange={(e) => onChange({ notify_mail_code: e.target.value.trim() })}
                  />
                  <button type="button" className="input-eye" onClick={() => setShowCode((v) => !v)} aria-label="显示授权码">
                    {showCode ? <EyeOff size={14} /> : <Eye size={14} />}
                  </button>
                </div>
              </Field>
            </div>
          </div>

          <div className="sheet-section">
            <div className="sheet-head">
              <h3>收件人</h3>
              <span className="sheet-count">{recipients.length} / 20</span>
            </div>
            <div className="recipient-list">
              {recipients.map((r, index) => (
                <div className={`recipient-row ${r.enabled ? '' : 'off'}`} key={index}>
                  <button
                    type="button"
                    className={`check-box ${r.enabled ? 'on' : ''}`}
                    onClick={() => updateRecipient(index, { enabled: !r.enabled })}
                    aria-label={r.enabled ? '本次不发送' : '本次发送'}
                  >
                    {r.enabled && <Check size={12} strokeWidth={3} />}
                  </button>
                  <input
                    className="recipient-mail-input mono"
                    value={r.email}
                    aria-label="收件邮箱"
                    title="点击修改收件邮箱"
                    onChange={(e) => {
                      setError('')
                      updateRecipient(index, { email: e.target.value })
                    }}
                    onBlur={(e) => commitEmail(index, e.target.value)}
                  />
                  <label className="recipient-note-wrap" title="备注只给自己看，不会写进邮件">
                    <Pencil size={11} />
                    <input
                      className="recipient-note"
                      value={r.note}
                      placeholder="备注"
                      onChange={(e) => updateRecipient(index, { note: e.target.value })}
                    />
                  </label>
                  {running && (
                    <button
                      type="button"
                      className="icon-btn sm"
                      title="只给这个邮箱重发"
                      disabled={resending === r.email}
                      onClick={async () => {
                        setResending(r.email)
                        try {
                          await onResend(r.email)
                        } finally {
                          setResending(null)
                        }
                      }}
                    >
                      {resending === r.email ? <span className="spinner sm" /> : <Send size={13} />}
                    </button>
                  )}
                  <button
                    type="button"
                    className="icon-btn sm danger-hover"
                    onClick={() => onRecipientsChange(recipients.filter((_, i) => i !== index))}
                    aria-label="删除收件人"
                  >
                    <Trash2 size={14} />
                  </button>
                </div>
              ))}
              {recipients.length === 0 && <p className="recipient-empty">尚未添加收件人</p>}
            </div>
            <div className="recipient-add">
              <input
                className="input mono"
                value={newMail}
                placeholder="邮箱地址"
                spellCheck={false}
                onChange={(e) => {
                  setNewMail(e.target.value)
                  setError('')
                }}
                onKeyDown={(e) => e.key === 'Enter' && addRecipient()}
              />
              <button type="button" className="btn" onClick={addRecipient}>
                <Plus size={14} />
                添加
              </button>
            </div>
            {error && <p className="form-error">{error}</p>}
          </div>

          <div className="sheet-section">
            <h3>邮件外观</h3>
            <div className="brand-row">
              <div className="avatar-wrap">
                <span className="brand-avatar">
                  {iconUrl ? (
                    <img src={iconUrl} alt="邮件头像" />
                  ) : (
                    (config.notify_brand_name || 'N').slice(0, 1)
                  )}
                  <i />
                </span>
                <button type="button" className="avatar-pick" onClick={pickIcon} disabled={picking}>
                  <Camera size={11} />
                  {picking ? '选择中…' : '更换头像'}
                </button>
              </div>
              <Field label="发件人昵称">
                <input
                  className="input"
                  value={config.notify_brand_name}
                  placeholder="ZEROLSTUN"
                  onChange={(e) => onChange({ notify_brand_name: e.target.value })}
                />
              </Field>
              <div className="brand-preview">
                <span>SERVER OPEN</span>
                <strong>{gameLabel}</strong>
              </div>
            </div>
          </div>
        </>
      )}

      {!mail && notifyKind !== 'off' && (
        <div className="sheet-section">
          <h3>推送通道</h3>
          <div className="form">
            <Field label={notifyKind === 'pushplus' ? 'Token' : notifyKind === 'telegram' ? '机器人地址' : 'Webhook 地址'}>
              <input
                className="input mono"
                value={config.notify_url}
                placeholder={notifyKind === 'telegram' ? 'https://api.telegram.org/bot…/sendMessage' : 'https://…'}
                spellCheck={false}
                onChange={(e) => onChange({ notify_url: e.target.value.trim() })}
              />
            </Field>
            {notifyKind === 'telegram' && (
              <Field label="Chat ID">
                <input
                  className="input mono"
                  value={config.notify_chat}
                  placeholder="会话 ID"
                  spellCheck={false}
                  onChange={(e) => onChange({ notify_chat: e.target.value.trim() })}
                />
              </Field>
            )}
            <Field label="附加一行">
              <input
                className="input"
                value={config.notify_note}
                placeholder="跟在地址后的文字或链接"
                onChange={(e) => onChange({ notify_note: e.target.value })}
              />
            </Field>
          </div>
        </div>
      )}

      {notifyKind === 'off' && (
        <div className="notice-offline">
          <Bell size={18} />
          <p>通知已关闭</p>
        </div>
      )}
    </Modal>
  )
}
