import { useEffect, useState } from 'react'
import { Globe2, Send } from 'lucide-react'
import type { Config, WebNotifyState, WebNotifyStatus } from '../types'
import { WEB_NOTIFY_LABELS } from '../types'
import { Field, Modal, Switch } from './ui'

const AUTO_STATES: WebNotifyState[] = ['online', 'offline', 'busy']
const MANUAL_STATES: Array<'maintenance' | 'closed'> = ['maintenance', 'closed']

export function WebNotifyModal({
  open,
  onClose,
  config,
  onChange,
  status,
  onManual,
}: {
  open: boolean
  onClose: () => void
  config: Config
  onChange: (patch: Partial<Config>) => void
  status?: WebNotifyStatus
  onManual: (state: 'maintenance' | 'closed', note: string) => Promise<void>
}) {
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    const manualPushed = status?.manual && (status.state === 'maintenance' || status.state === 'closed')
    setNote(manualPushed ? status?.note || '' : '')
  }, [open, status?.manual, status?.state])

  const active = config.web_notify_enable && !!status?.configured
  const autoMode = config.web_notify_auto_mode

  let statusText = '状态推送已关闭'
  let statusClass = 'foot-note'
  if (config.web_notify_enable) {
    if (!status?.configured) {
      statusText = '请先填写推送地址和密钥文件'
      statusClass = 'foot-warn'
    } else if (status?.lastError) {
      statusText = `上次推送失败：${status.lastError}`
      statusClass = 'foot-warn'
    } else if (status?.lastOk) {
      statusText = `已同步 · ${WEB_NOTIFY_LABELS[status.state]}`
    } else {
      statusText = '等待推送'
    }
  }

  const pushManual = async (st: 'maintenance' | 'closed') => {
    setBusy(st)
    try {
      await onManual(st, note)
    } finally {
      setBusy(null)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="站点状态推送"
      subtitle="把游戏服状态主动推送到自建站点（默认开启）"
      icon={<Globe2 size={17} />}
      width={680}
      className="webnotify-modal"
      footer={
        <>
          <span className={statusClass}>{statusText}</span>
          <div className="grow" />
          <button type="button" className="btn primary" onClick={onClose}>
            完成
          </button>
        </>
      }
    >
      <div className="sheet-section">
        <div className="toggle-line">
          <p>启用站点状态推送</p>
          <Switch
            checked={config.web_notify_enable}
            onChange={(v) => onChange({ web_notify_enable: v })}
          />
        </div>
      </div>

      <div className="sheet-section">
        <h3>连接配置</h3>
        <div className="form">
          <Field label="推送地址">
            <input
              className="input mono"
              value={config.web_notify_url}
              placeholder="完整 http/https URL"
              spellCheck={false}
              onChange={(e) => onChange({ web_notify_url: e.target.value })}
            />
          </Field>
          <Field label="密钥文件">
            <input
              className="input mono"
              value={config.web_notify_secret_file}
              placeholder="本地密钥文件路径"
              spellCheck={false}
              onChange={(e) => onChange({ web_notify_secret_file: e.target.value })}
            />
          </Field>
        </div>
      </div>

      <div className="sheet-section">
        <h3>推送信息</h3>
        <div className="form">
          <Field label="游戏推送标识">
            <input
              className="input mono"
              value={config.web_notify_game}
              placeholder="可选，如 main（小写字母/数字/连字符）"
              maxLength={32}
              spellCheck={false}
              onChange={(e) => onChange({ web_notify_game: e.target.value })}
            />
          </Field>
          <div className="webnotify-grid two">
            <Field label="服务端版本">
              <input
                className="input"
                value={config.web_notify_version}
                placeholder="可选，≤40 字"
                maxLength={40}
                onChange={(e) => onChange({ web_notify_version: e.target.value })}
              />
            </Field>
            <Field label="最大人数">
              <input
                className="input"
                value={config.web_notify_players_max}
                placeholder="可选，如 20"
                inputMode="numeric"
                onChange={(e) => onChange({ web_notify_players_max: e.target.value.replace(/[^\d]/g, '') })}
              />
            </Field>
          </div>
        </div>
      </div>

      <div className="sheet-section">
        <div className="sheet-head webnotify-state-head">
          <h3>当前状态</h3>
          <Switch
            checked={config.web_notify_auto_mode}
            onChange={(v) => onChange({ web_notify_auto_mode: v })}
            label="自动模式"
          />
        </div>
        <div className="state-grid">
          {AUTO_STATES.map((st) => (
            <div
              key={st}
              className={`kind-tile ${autoMode && status?.autoState === st ? 'active' : ''}`}
            >
              {WEB_NOTIFY_LABELS[st]}
            </div>
          ))}
          {MANUAL_STATES.map((st) => (
            <button
              key={st}
              type="button"
              className={`kind-tile ${!autoMode && status?.state === st ? 'active' : ''}`}
              disabled={!active || autoMode || busy !== null}
              onClick={() => pushManual(st)}
            >
              {busy === st ? <span className="spinner sm light" /> : <Send size={13} />}
              {WEB_NOTIFY_LABELS[st]}
            </button>
          ))}
        </div>
        <div className="webnotify-players">
          {status?.playersOnline ?? 0} 人{status?.playersMax ? ` / ${status.playersMax}` : ''}
        </div>
        <div className="form webnotify-note">
          <Field label="补充说明">
            <input
              className="input"
              value={note}
              placeholder="可选，如维护/更新或停服说明"
              maxLength={200}
              onChange={(e) => setNote(e.target.value)}
            />
          </Field>
        </div>
      </div>
    </Modal>
  )
}
