import { useEffect, useState } from 'react'
import {
  Copy,
  FolderOpen,
  HelpCircle,
  Info,
  Minus,
  Moon,
  MoreHorizontal,
  Square,
  Sun,
  X,
  FileDown,
} from 'lucide-react'
import { MenuItem, MenuPopover, MenuSeparator } from './ui'
import type { RunState } from '../types'
import appIcon from '../assets/app-icon.svg'

const stateLabel: Record<RunState, string> = {
  idle: '未启动',
  starting: '正在启动',
  running: '运行中',
  partial: '部分实例已退出',
  stopping: '正在停止',
}

export function TitleBar({
  version,
  runState,
  theme,
  onToggleTheme,
  onOpenAbout,
  onOpenHelp,
  onExportDiagnostics,
  onOpenLogs,
  onOpenData,
  aliveCount = 1,
}: {
  version: string
  runState: RunState
  theme: 'light' | 'dark'
  onToggleTheme: () => void
  onOpenAbout: () => void
  onOpenHelp: () => void
  onExportDiagnostics: () => void
  onOpenLogs: () => void
  onOpenData: () => void
  aliveCount?: number
}) {
  const [menu, setMenu] = useState(false)
  const [maximized, setMaximized] = useState(false)
  const api = window.zerolstun

  useEffect(() => {
    api?.window.isMaximized().then(setMaximized)
    return api?.window.onMaximized(setMaximized)
  }, [api])

  const toggleMax = async () => {
    if (!api) return
    const value = await api.window.toggleMaximize()
    setMaximized(value)
  }

  return (
    <header className="titlebar">
      <div className="brand">
        <span className="logo" aria-hidden="true">
          <img src={appIcon} alt="" />
        </span>
        <span className="brand-name">ZerolSTUN</span>
        <span className="brand-tag">GUI</span>
        <span className="brand-version">v{version}</span>
      </div>

      <div className="titlebar-drag" onDoubleClick={toggleMax} />

      <div className="titlebar-right">
        <span className={`status-pill ${runState}`}>
          <span className="status-dot" />
          {runState === 'partial' && aliveCount === 0 ? '实例已退出' : stateLabel[runState]}
        </span>

        <div className="tb-sep" />

        <button
          type="button"
          className="icon-btn title-tool"
          onClick={onToggleTheme}
          title={theme === 'light' ? '切换到深色' : '切换到浅色'}
          aria-label="切换主题"
        >
          {theme === 'light' ? <Moon size={16} /> : <Sun size={16} />}
        </button>

        <div className="menu-anchor">
          <button
            type="button"
            className={`icon-btn title-tool ${menu ? 'active' : ''}`}
            onClick={() => setMenu((v) => !v)}
            title="更多"
            aria-label="更多"
            aria-haspopup="menu"
          >
            <MoreHorizontal size={18} />
          </button>
          <MenuPopover open={menu} onClose={() => setMenu(false)}>
            <MenuItem icon={<FileDown size={15} />} label="导出诊断包" onClick={onExportDiagnostics} />
            <MenuSeparator />
            <MenuItem icon={<FolderOpen size={15} />} label="打开日志目录" onClick={onOpenLogs} />
            <MenuItem icon={<Copy size={15} />} label="打开程序目录" onClick={onOpenData} />
            <MenuSeparator />
            <MenuItem icon={<HelpCircle size={15} />} label="使用说明" onClick={onOpenHelp} />
            <MenuItem icon={<Info size={15} />} label="关于 ZerolSTUN" onClick={onOpenAbout} />
          </MenuPopover>
        </div>

        <div className="tb-sep" />

        <div className="window-controls">
          <button type="button" className="win-btn" title="最小化" aria-label="最小化" onClick={() => api?.window.minimize()}>
            <Minus size={15} />
          </button>
          <button type="button" className="win-btn" title={maximized ? '还原' : '最大化'} aria-label="最大化" onClick={toggleMax}>
            {maximized ? (
              <span className="restore-icon">
                <Square size={11} />
                <Square size={11} />
              </span>
            ) : (
              <Square size={12.5} />
            )}
          </button>
          <button type="button" className="win-btn close" title="关闭" aria-label="关闭" onClick={() => api?.window.close()}>
            <X size={16} />
          </button>
        </div>
      </div>
    </header>
  )
}
