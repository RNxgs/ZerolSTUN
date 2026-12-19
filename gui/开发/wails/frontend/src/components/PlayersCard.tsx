import { useEffect, useRef, useState } from 'react'
import { Ban, Clock3, Unplug, Users } from 'lucide-react'
import type { Player } from '../types'
import { clockShort, formatRtt } from '../lib/format'
import { Card, EmptyState, MenuItem, MenuPopover, MenuSeparator } from './ui'

const qualityText: Record<Player['quality'], string> = {
  good: '良好',
  fair: '较差',
  poor: '极差',
  unknown: '暂无数据',
}

export function PlayersCard({
  players,
  selected,
  onSelect,
  onDisconnect,
  onBan,
  running,
}: {
  players: Player[]
  selected: string | null
  onSelect: (key: string) => void
  onDisconnect: () => void
  onBan: (seconds: number | null) => void
  running: boolean
}) {
  const [banMenu, setBanMenu] = useState(false)
  const current = players.find((p) => p.key === selected) || null
  const lan = current?.proto === 'lan'
  const actionsRef = useRef<HTMLDivElement>(null)

  return (
    <Card
      className="players-card"
      title="已连接 IP"
      icon={<Users size={16} />}
      sub={<span className="count-badge">{players.length}</span>}
      bodyClassName="players-body"
    >
      <div className="table-head players-grid">
        <span />
        <span>IP 地址</span>
        <span>端口</span>
        <span>协议</span>
        <span>归属地 / 运营商</span>
        <span className="right">延迟</span>
        <span className="right">加入</span>
      </div>

      <div className="table-scroll">
        {players.length === 0 ? (
          <EmptyState
            icon={<Users size={22} />}
            title="等待玩家连接"
            sub={running ? '启动后，连入的 IP 会显示在这里' : '启动打洞后自动列出连接'}
          />
        ) : (
          players.map((p) => {
            const active = p.key === selected
            return (
              <button
                type="button"
                key={p.key}
                className={`player-row players-grid ${active ? 'active' : ''}`}
                onClick={() => onSelect(p.key)}
              >
                <span className={`quality-dot ${p.quality}`} title={qualityText[p.quality]} />
                <span className="player-ip mono">{p.ip}</span>
                <span className="player-port mono">{p.port}</span>
                <span>
                  <span className={`proto-chip ${p.proto}`}>{p.proto.toUpperCase()}</span>
                </span>
                <span className="player-region" title={p.region}>
                  {p.region}
                </span>
                <span className={`player-rtt mono ${p.quality}`}>
                  {p.proto === 'lan' ? 'LAN' : p.proto === 'udp' ? '—' : formatRtt(p.rtt)}
                </span>
                <span className="player-joined mono">{clockShort(p.joinedAt)}</span>
              </button>
            )
          })
        )}
      </div>

      <footer className="players-foot">
        <div className="legend">
          <span>
            <i className="quality-dot good" /> 良好
          </span>
          <span>
            <i className="quality-dot fair" /> 较差
          </span>
          <span>
            <i className="quality-dot poor" /> 极差
          </span>
        </div>
        <div className="grow" />
        <div className="row-actions" ref={actionsRef}>
          <button
            type="button"
            className="btn tiny danger-ghost"
            disabled={!current || lan || !running}
            onClick={() => setBanMenu((v) => !v)}
          >
            <Ban size={14} />
            拉黑
          </button>
          <MenuPopover open={banMenu} onClose={() => setBanMenu(false)} align="right" className="ban-menu">
            <div className="menu-caption">拉黑这个 IP</div>
            <MenuItem icon={<Clock3 size={14} />} label="1 小时" onClick={() => onBan(3600)} />
            <MenuItem icon={<Clock3 size={14} />} label="24 小时" onClick={() => onBan(86400)} />
            <MenuItem icon={<Ban size={14} />} label="永久" onClick={() => onBan(null)} />
            <MenuSeparator />
            <MenuItem icon={<Clock3 size={14} />} label="自定义时长…" onClick={() => onBan(-1)} />
          </MenuPopover>
          <button
            type="button"
            className="btn tiny"
            disabled={!current || lan || !running}
            onClick={onDisconnect}
          >
            <Unplug size={14} />
            断开
          </button>
        </div>
      </footer>
    </Card>
  )
}
