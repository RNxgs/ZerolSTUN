import { useEffect, useState } from 'react'
import { Ban, ShieldCheck, Trash2, UserX } from 'lucide-react'
import type { BlacklistEntry } from '../types'
import { dateTime, secondsLeft } from '../lib/format'
import { EmptyState, Modal } from './ui'

export function BlacklistModal({
  open,
  onClose,
  entries,
  onRemove,
  onClear,
}: {
  open: boolean
  onClose: () => void
  entries: BlacklistEntry[]
  onRemove: (ip: string) => void
  onClear: () => void
}) {
  const [selected, setSelected] = useState<string | null>(null)
  const [tick, setTick] = useState(0)
  const [confirmClear, setConfirmClear] = useState(false)

  useEffect(() => {
    if (!open) return
    const timer = window.setInterval(() => setTick((v) => v + 1), 1000)
    return () => window.clearInterval(timer)
  }, [open])

  useEffect(() => {
    if (!open) {
      setSelected(null)
      setConfirmClear(false)
    }
  }, [open])

  const sorted = [...entries].sort((a, b) => {
    const av = a.expiresAt ?? Number.MAX_SAFE_INTEGER
    const bv = b.expiresAt ?? Number.MAX_SAFE_INTEGER
    return av - bv
  })

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="黑名单"
      subtitle={`${entries.length} 个 IP 被禁止连接`}
      icon={<Ban size={17} />}
      width={720}
      footer={
        confirmClear ? (
          <>
            <span className="foot-warn">确定解除全部 {entries.length} 个 IP？</span>
            <div className="grow" />
            <button type="button" className="btn ghost" onClick={() => setConfirmClear(false)}>
              取消
            </button>
            <button
              type="button"
              className="btn danger"
              onClick={() => {
                onClear()
                setConfirmClear(false)
              }}
            >
              全部解除
            </button>
          </>
        ) : (
          <>
            <button type="button" className="btn ghost" disabled={!selected} onClick={() => selected && onRemove(selected)}>
              <UserX size={14} />
              解除选中
            </button>
            <button type="button" className="btn ghost" disabled={!entries.length} onClick={() => setConfirmClear(true)}>
              <Trash2 size={14} />
              全部解除
            </button>
            <div className="grow" />
            <button type="button" className="btn primary" onClick={onClose}>
              完成
            </button>
          </>
        )
      }
    >
      {sorted.length === 0 ? (
        <EmptyState icon={<ShieldCheck size={24} />} title="黑名单是空的" sub="在已连接 IP 里选中玩家，点「拉黑」即可加入" />
      ) : (
        <div className="ban-table">
          <div className="ban-row ban-head">
            <span>IP 地址</span>
            <span>拉黑时间</span>
            <span>到期时间</span>
            <span>剩余</span>
            <span />
          </div>
          {sorted.map((entry) => (
            <div
              key={entry.ip}
              className={`ban-row ${selected === entry.ip ? 'active' : ''}`}
              onClick={() => setSelected(entry.ip === selected ? null : entry.ip)}
              role="button"
              tabIndex={0}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') setSelected(entry.ip === selected ? null : entry.ip)
              }}
            >
              <span className="mono ban-ip">{entry.ip}</span>
              <span className="mono muted">{dateTime(entry.addedAt)}</span>
              <span className="mono muted">{entry.expiresAt ? dateTime(entry.expiresAt) : '永久'}</span>
              <span className={`ban-left ${entry.expiresAt == null ? 'forever' : ''}`}>
                {secondsLeft(entry.expiresAt)}
              </span>
              <span className="ban-remove">
                <button
                  type="button"
                  className="icon-btn sm"
                  title="解除"
                  onClick={(e) => {
                    e.stopPropagation()
                    onRemove(entry.ip)
                  }}
                >
                  <Trash2 size={13} />
                </button>
              </span>
            </div>
          ))}
        </div>
      )}
    </Modal>
  )
}
