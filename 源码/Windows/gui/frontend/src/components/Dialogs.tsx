import { useEffect, useState } from 'react'
import {
  Activity,
  AlertTriangle,
  Ban,
  Bell,
  CheckCircle2,
  CircleHelp,
  Globe2,
  Info,
  RefreshCw,
  Shield,
  XCircle,
} from 'lucide-react'
import type { NatReport } from '../types'
import { Modal } from './ui'
import appIcon from '../assets/app-icon.svg'

/* ------------------------------------------------------------------- NAT */

export function NatModal({
  open,
  onClose,
  nat,
  onRun,
}: {
  open: boolean
  onClose: () => void
  nat: NatReport
  onRun: () => void
}) {
  const tone =
    nat.verdict === 'NAT1' ? 'great' : nat.verdict === 'NAT2' ? 'ok' : nat.verdict === 'NAT3' ? 'warn' : 'bad'

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="NAT 类型检测"
      subtitle="用 RFC 5780 行为发现，多台服务器交叉验证"
      icon={<Activity size={17} />}
      width={640}
      footer={
        <>
          <button type="button" className="btn ghost" onClick={onRun} disabled={nat.running}>
            <RefreshCw size={14} className={nat.running ? 'spin' : ''} />
            {nat.done ? '重新检测' : '开始检测'}
          </button>
          <div className="grow" />
          <button type="button" className="btn primary" onClick={onClose}>
            关闭
          </button>
        </>
      }
    >
      <div className={`nat-hero ${nat.verdict ? tone : 'idle'}`}>
        {nat.running ? (
          <>
            <span className="spinner" />
            <div>
              <h3>正在探测…</h3>
              <p>向多台 STUN 服务器发送绑定请求，约需 10 秒</p>
            </div>
          </>
        ) : nat.verdict ? (
          <>
            <span className="nat-badge">{nat.verdict}</span>
            <div>
              <h3>{nat.title}</h3>
              <p>{nat.detail}</p>
            </div>
          </>
        ) : (
          <>
            <CircleHelp size={26} />
            <div>
              <h3>尚未检测</h3>
              <p>检测会占用几秒钟网络，不影响正在运行的打洞。</p>
            </div>
          </>
        )}
      </div>

      {nat.probes.length > 0 && (
        <div className="nat-probes">
          <div className="nat-probe head">
            <span>STUN 服务器</span>
            <span>探测结果</span>
          </div>
          {nat.probes.map((p) => (
            <div className="nat-probe" key={p.server}>
              <span className="mono">{p.server}</span>
              <span className={p.ok ? 'ok' : 'bad'}>
                {p.ok ? <CheckCircle2 size={13} /> : <XCircle size={13} />}
                {p.result}
              </span>
            </div>
          ))}
        </div>
      )}

      <div className="nat-note">
        <AlertTriangle size={15} />
        <p>NAT1 也需要路由 DMZ 或 UPnP 至少开启一个，否则打洞仍会失败。</p>
      </div>
    </Modal>
  )
}

/* ----------------------------------------------------------------- About */

export function AboutModal({ open, onClose, version }: { open: boolean; onClose: () => void; version: string }) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="关于 ZerolSTUN"
      icon={<Info size={17} />}
      width={560}
      footer={
        <>
          <div className="grow" />
          <button type="button" className="btn primary" onClick={onClose}>
            关闭
          </button>
        </>
      }
    >
      <div className="about-hero">
        <span className="about-logo">
          <img src={appIcon} alt="" />
        </span>
        <div>
          <h3>ZerolSTUN</h3>
          <p>
            版本 {version} · Wails v3 + Go 后端
          </p>
        </div>
      </div>
      <p className="about-text">
        给没有公网 IP 的宽带开一个公网端口，朋友输入 <code>IP:端口</code> 就能连进你的游戏或服务。
        底层由 ZerolSTUN 内核提供映射、打洞与转发，本项目提供图形界面与玩家管理。
      </p>
      <div className="about-grid">
        <div>
          <Bell size={15} />
          <span>开服通知</span>
          <strong>邮箱 / 微信 / Webhook</strong>
        </div>
        <div>
          <Shield size={15} />
          <span>玩家管理</span>
          <strong>断开、拉黑与实时延迟</strong>
        </div>
        <div>
          <Globe2 size={15} />
          <span>NAT1 打洞</span>
          <strong>STUN + UPnP / IGD</strong>
        </div>
      </div>
      <p className="about-license">
        GUI 以 GPL-3.0-or-later 分发，不提供担保。内核 ZerolSTUN 为项目自研模块。
      </p>
    </Modal>
  )
}

/* ------------------------------------------------------------- Ban dialog */

const PRESETS = [
  { label: '1 小时', seconds: 3600 },
  { label: '24 小时', seconds: 86400 },
  { label: '7 天', seconds: 604800 },
]

export function BanDialog({
  open,
  onClose,
  ip,
  onConfirm,
}: {
  open: boolean
  onClose: () => void
  ip: string | null
  onConfirm: (seconds: number | null) => void
}) {
  const [amount, setAmount] = useState('30')
  const [unit, setUnit] = useState<'minute' | 'hour' | 'day'>('minute')

  useEffect(() => {
    if (open) {
      setAmount('30')
      setUnit('minute')
    }
  }, [open])

  const customSeconds = () => {
    const n = Math.max(1, Number(amount) || 1)
    return n * (unit === 'minute' ? 60 : unit === 'hour' ? 3600 : 86400)
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="拉黑 IP"
      subtitle={ip ?? undefined}
      icon={<Ban size={17} />}
      width={480}
      footer={
        <>
          <button type="button" className="btn ghost" onClick={onClose}>
            取消
          </button>
          <div className="grow" />
          <button type="button" className="btn danger" onClick={() => onConfirm(customSeconds())}>
            拉黑 {amount} {unit === 'minute' ? '分钟' : unit === 'hour' ? '小时' : '天'}
          </button>
        </>
      }
    >
      <div className="ban-presets">
        {PRESETS.map((p) => (
          <button key={p.seconds} type="button" className="btn" onClick={() => onConfirm(p.seconds)}>
            {p.label}
          </button>
        ))}
        <button type="button" className="btn" onClick={() => onConfirm(null)}>
          永久
        </button>
      </div>
      <div className="ban-custom">
        <span>自定义</span>
        <input
          className="input mono"
          type="number"
          min={1}
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
        />
        <select className="input" value={unit} onChange={(e) => setUnit(e.target.value as typeof unit)}>
          <option value="minute">分钟</option>
          <option value="hour">小时</option>
          <option value="day">天</option>
        </select>
      </div>
    </Modal>
  )
}

