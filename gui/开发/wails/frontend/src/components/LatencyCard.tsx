import { useMemo, useState } from 'react'
import { Activity, Eraser, Maximize2, Radio } from 'lucide-react'
import type { Player } from '../types'
import { average, clock, clockShort, formatRtt, minMax, qualityOf, windowed } from '../lib/format'
import { useSize } from '../hooks/useSize'
import { Card, EmptyState, Modal } from './ui'

function niceCeil(value: number): number {
  return Math.max(20, Math.ceil((value * 1.18) / 20) * 20)
}

function smoothPath(points: { x: number; y: number }[]): string {
  if (!points.length) return ''
  if (points.length === 1) return `M ${points[0].x} ${points[0].y}`
  let d = `M ${points[0].x} ${points[0].y}`
  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i - 1] || points[i]
    const p1 = points[i]
    const p2 = points[i + 1]
    const p3 = points[i + 2] || p2
    const c1x = p1.x + (p2.x - p0.x) / 6
    const c1y = p1.y + (p2.y - p0.y) / 6
    const c2x = p2.x - (p3.x - p1.x) / 6
    const c2y = p2.y - (p3.y - p1.y) / 6
    d += ` C ${c1x} ${c1y}, ${c2x} ${c2y}, ${p2.x} ${p2.y}`
  }
  return d
}

export function LatencyChart({
  player,
  windowSec = 300,
  minutes = 5,
  height = 180,
}: {
  player: Player | null
  windowSec?: number
  minutes?: number
  height?: number
}) {
  const { ref, width } = useSize<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const now = Date.now()

  const samples = useMemo(() => {
    if (!player) return []
    return windowed(player.history, windowSec, now)
  }, [player, windowSec, now])

  const pad = { left: 34, right: 12, top: 12, bottom: 22 }
  const plotW = Math.max(10, width - pad.left - pad.right)
  const plotH = Math.max(10, height - pad.top - pad.bottom)

  const maxV = samples.length ? Math.max(...samples.map((s) => s.v)) : 0
  const top = niceCeil(maxV || 20)
  const from = now - windowSec * 1000
  const canDraw = !!player && player.proto === 'tcp' && samples.length >= 2

  const points = samples.map((s) => ({
    x: pad.left + ((s.t - from) / (windowSec * 1000)) * plotW,
    y: pad.top + plotH - (Math.min(s.v, top) / top) * plotH,
    v: s.v,
    t: s.t,
  }))

  const avg = samples.length ? samples.reduce((a, b) => a + b.v, 0) / samples.length : 0
  const avgY = pad.top + plotH - (avg / top) * plotH
  const line = smoothPath(points)
  const area = points.length
    ? `${line} L ${points[points.length - 1].x} ${pad.top + plotH} L ${points[0].x} ${pad.top + plotH} Z`
    : ''

  const ticks = 4
  const yTicks = Array.from({ length: ticks + 1 }, (_, i) => (top / ticks) * i)
  const xTicks = Array.from({ length: 6 }, (_, i) => i)

  const hoverPoint = hover != null ? points[hover] : null

  return (
    <div className="chart-canvas" ref={ref} style={{ height }}>
      {!player ? (
        <div className="chart-empty">
          <Activity size={20} />
          <span>选择上方玩家查看延迟曲线</span>
        </div>
      ) : player.proto === 'udp' ? (
        <div className="chart-empty">
          <Radio size={20} />
          <span>UDP 没有连接级 RTT，延迟以游戏内为准</span>
        </div>
      ) : player.proto === 'lan' ? (
        <div className="chart-empty">
          <Radio size={20} />
          <span>局域网直连没有经过内核，读不到延迟</span>
        </div>
      ) : samples.length < 2 ? (
        <div className="chart-empty">
          <Activity size={20} />
          <span>正在等待采样…</span>
        </div>
      ) : null}

      <svg
        width={width}
        height={height}
        className={canDraw ? '' : 'hidden'}
        style={canDraw ? undefined : { display: 'none' }}
        onPointerMove={(e) => {
          if (!points.length) return
          const rect = (e.currentTarget as SVGSVGElement).getBoundingClientRect()
          const x = e.clientX - rect.left
          let best = 0
          let dist = Infinity
          points.forEach((p, i) => {
            const d = Math.abs(p.x - x)
            if (d < dist) {
              dist = d
              best = i
            }
          })
          setHover(best)
        }}
        onPointerLeave={() => setHover(null)}
      >
        <defs>
          <linearGradient id="rttArea" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.24" />
            <stop offset="70%" stopColor="var(--accent)" stopOpacity="0.06" />
            <stop offset="100%" stopColor="var(--accent)" stopOpacity="0" />
          </linearGradient>
          <linearGradient id="rttLine" x1="0" y1="0" x2="1" y2="0">
            <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.55" />
            <stop offset="45%" stopColor="var(--accent)" />
            <stop offset="100%" stopColor="#19b7a4" />
          </linearGradient>
        </defs>

        {yTicks.map((v, i) => {
          const y = pad.top + plotH - (v / top) * plotH
          return (
            <g key={i}>
              <line x1={pad.left} x2={pad.left + plotW} y1={y} y2={y} className="chart-grid" />
              <text x={pad.left - 8} y={y + 3.5} className="chart-axis" textAnchor="end">
                {Math.round(v)}
              </text>
            </g>
          )
        })}

        {xTicks.map((i) => {
          const t = from + (windowSec * 1000 * i) / (xTicks.length - 1)
          const x = pad.left + (plotW * i) / (xTicks.length - 1)
          return (
            <text key={i} x={x} y={height - 5} className="chart-axis" textAnchor={i === 0 ? 'start' : i === xTicks.length - 1 ? 'end' : 'middle'}>
              {clockShort(t)}
            </text>
          )
        })}

        <path d={area} fill="url(#rttArea)" />
        <path d={line} fill="none" stroke="url(#rttLine)" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />

        <line
          x1={pad.left}
          x2={pad.left + plotW}
          y1={avgY}
          y2={avgY}
          className="chart-avg"
        />

        {points.length > 0 && (
          <circle
            cx={points[points.length - 1].x}
            cy={points[points.length - 1].y}
            r="3.2"
            className="chart-last"
          />
        )}

        {hoverPoint && (
          <g>
            <line x1={hoverPoint.x} x2={hoverPoint.x} y1={pad.top} y2={pad.top + plotH} className="chart-cross" />
            <circle cx={hoverPoint.x} cy={hoverPoint.y} r="4" className="chart-hover-dot" />
          </g>
        )}
      </svg>

      {hoverPoint && (
        <div
          className="chart-tip"
          style={{
            left: Math.min(Math.max(hoverPoint.x, 64), width - 64),
            top: Math.max(8, hoverPoint.y - 44),
          }}
        >
          <strong>{hoverPoint.v.toFixed(1)} ms</strong>
          <span>{clock(hoverPoint.t)}</span>
        </div>
      )}
    </div>
  )
}

export function LatencyCard({
  player,
  onClear,
  gone,
}: {
  player: Player | null
  onClear: () => void
  gone?: boolean
}) {
  const [expanded, setExpanded] = useState(false)
  const now = Date.now()
  const hist = player?.history ?? []
  const recent = windowed(hist, 300, now)
  const bigRecent = windowed(hist, 600, now)
  const avg = average(recent)
  const [lo, hi] = minMax(recent)
  const bigAvg = average(bigRecent)
  const [bigLo, bigHi] = minMax(bigRecent)
  const current = player?.rtt
  const quality = qualityOf(hist, now)

  return (
    <>
      <Card
        className="latency-card"
        title="延迟曲线"
        icon={<Activity size={16} />}
        actions={
          <>
            {player && (
              <span className="subject-chip mono">
                {player.ip}
                {gone && <em>已断开</em>}
                <i className={`quality-dot ${quality}`} />
              </span>
            )}
            <button type="button" className="icon-btn sm" onClick={() => setExpanded(true)} title="放大">
              <Maximize2 size={14} />
            </button>
            <button type="button" className="icon-btn sm" onClick={onClear} title="清空采样">
              <Eraser size={14} />
            </button>
          </>
        }
        bodyClassName="latency-body"
      >
        <LatencyChart player={player} height={170} />
        <div className="chart-stats">
          <div>
            <span>当前</span>
            <strong className={quality}>{formatRtt(current)}</strong>
          </div>
          <div>
            <span>平均</span>
            <strong className={quality}>{avg == null ? '—' : `${avg.toFixed(1)} ms`}</strong>
          </div>
          <div>
            <span>最低</span>
            <strong>{recent.length ? `${lo.toFixed(1)} ms` : '—'}</strong>
          </div>
          <div>
            <span>最高</span>
            <strong>{recent.length ? `${hi.toFixed(1)} ms` : '—'}</strong>
          </div>
        </div>
      </Card>

      <Modal
        open={expanded}
        onClose={() => setExpanded(false)}
        title={player ? `${player.ip} · 延迟曲线` : '延迟曲线'}
        subtitle="最近 10 分钟"
        icon={<Activity size={17} />}
        width={980}
      >
        <div className="big-chart">
          <LatencyChart player={player} windowSec={600} minutes={10} height={420} />
          <div className="chart-stats">
            <div>
              <span>当前</span>
              <strong>{formatRtt(current)}</strong>
            </div>
            <div>
              <span>平均</span>
              <strong>{bigAvg == null ? '—' : `${bigAvg.toFixed(1)} ms`}</strong>
            </div>
            <div>
              <span>最低</span>
              <strong>{bigRecent.length ? `${bigLo.toFixed(1)} ms` : '—'}</strong>
            </div>
            <div>
              <span>最高</span>
              <strong>{bigRecent.length ? `${bigHi.toFixed(1)} ms` : '—'}</strong>
            </div>
          </div>
        </div>
      </Modal>
    </>
  )
}
