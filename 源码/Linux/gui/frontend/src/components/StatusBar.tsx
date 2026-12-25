import { ArrowDown, ArrowUp, Cable, Clock3, RotateCw } from 'lucide-react'
import type { Instance, IoStats, RunState } from '../types'
import { formatDuration, formatRate } from '../lib/format'

const stateText: Record<RunState, string> = {
  idle: '未启动',
  starting: '正在启动内核',
  running: '打洞运行中',
  partial: '部分实例已退出',
  stopping: '正在停止',
}

export function StatusBar({
  runState,
  instances,
  startedAt,
  io,
  kernelVersion,
  onRetry,
}: {
  runState: RunState
  instances: Instance[]
  startedAt: number | null
  io: IoStats
  kernelVersion?: string
  onRetry: () => void
}) {
  const failed = instances.filter((i) => !i.alive)
  const alive = instances.length - failed.length
  const uptime = startedAt && (runState === 'running' || runState === 'partial')
    ? formatDuration((Date.now() - startedAt) / 1000)
    : null
  const stateLabel = runState === 'partial' && alive === 0 ? '实例已退出' : stateText[runState]

  return (
    <footer className="statusbar">
      <span className={`sb-state ${runState}`}>
        <span className="sb-dot" />
        {stateLabel}
      </span>
      {uptime && (
        <span className="sb-item mono">
          <Clock3 size={12} />
          {uptime}
        </span>
      )}
      {instances.length > 1 && (
        <span className="sb-instances">
          {instances.map((i) => (
            <span key={i.port} className={`sb-inst ${i.alive ? 'ok' : 'bad'}`}>
              <span className="sb-inst-dot" />
              {i.port}
            </span>
          ))}
        </span>
      )}
      {failed.length > 0 && runState === 'partial' && (
        <button type="button" className="sb-retry" onClick={onRetry}>
          <RotateCw size={12} />
          重试 {failed.length} 个端口
        </button>
      )}
      <div className="grow" />
      <span className="sb-item">
        <Cable size={12} />
        {io.conns} 连接{io.udp ? ` · ${io.udp} 会话` : ''}
      </span>
      <span className="sb-item mono">
        <ArrowDown size={12} />
        {formatRate(io.down)}
      </span>
      <span className="sb-item mono">
        <ArrowUp size={12} />
        {formatRate(io.up)}
      </span>
      <span className="sb-version">{kernelVersion || 'ZerolSTUN'}</span>
    </footer>
  )
}
