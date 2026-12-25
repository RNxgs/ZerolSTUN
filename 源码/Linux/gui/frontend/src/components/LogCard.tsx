import { useEffect, useMemo, useRef, useState } from 'react'
import { ChevronDown, Eraser, Terminal } from 'lucide-react'
import type { LogLine } from '../types'
import { clock } from '../lib/format'
import { Card } from './ui'

export function LogCard({
  logs,
  ports,
  onClear,
}: {
  logs: LogLine[]
  ports: number[]
  onClear: () => void
}) {
  const [filter, setFilter] = useState<'all' | number>('all')
  const [stick, setStick] = useState(true)
  const boxRef = useRef<HTMLDivElement>(null)
  const multi = ports.length > 1
  const portKey = ports.join(',')
  const filtered = useMemo(
    () => (filter === 'all' ? logs : logs.filter((l) => l.port === filter)),
    [logs, filter],
  )

  useEffect(() => {
    if (filter !== 'all' && !ports.includes(filter)) setFilter('all')
  }, [portKey, filter])

  useEffect(() => {
    const el = boxRef.current
    if (el && stick) el.scrollTop = el.scrollHeight
  }, [filtered, stick])

  return (
    <Card
      className="log-card"
      title="运行日志"
      icon={<Terminal size={16} />}
      actions={
        <>
          {multi && (
            <div className="log-filter">
              <button
                type="button"
                className={filter === 'all' ? 'active' : ''}
                onClick={() => setFilter('all')}
              >
                全部
              </button>
              {ports.map((p) => (
                <button
                  key={p}
                  type="button"
                  className={filter === p ? 'active' : ''}
                  onClick={() => setFilter(p)}
                >
                  {p}
                </button>
              ))}
            </div>
          )}
          <button type="button" className="icon-btn sm" onClick={onClear} title="清空日志">
            <Eraser size={14} />
          </button>
        </>
      }
      bodyClassName="log-body"
    >
      <div
        className="console"
        ref={boxRef}
        onScroll={(e) => {
          const el = e.currentTarget
          setStick(el.scrollHeight - el.scrollTop - el.clientHeight < 30)
        }}
      >
        {filtered.length === 0 ? (
          <div className="console-empty">暂无日志</div>
        ) : (
          filtered.map((line) => (
            <div key={line.id} className={`log-line ${line.level}`}>
              <span className="log-time">{clock(line.t)}</span>
              {line.port != null && line.port > 0 && multi && filter === 'all' && (
                <span className="log-port">{line.port}</span>
              )}
              <span className="log-text">{line.text}</span>
            </div>
          ))
        )}
      </div>
      {!stick && (
        <button
          type="button"
          className="jump-latest"
          onClick={() => {
            const el = boxRef.current
            if (el) el.scrollTop = el.scrollHeight
            setStick(true)
          }}
        >
          <ChevronDown size={14} />
          回到最新
        </button>
      )}
    </Card>
  )
}
