import {
  createContext,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
} from 'react'
import { createPortal } from 'react-dom'
import { Check, ChevronDown, X } from 'lucide-react'

/* ------------------------------------------------------------------ Card */

export function Card({
  title,
  icon,
  sub,
  actions,
  children,
  className = '',
  bodyClassName = '',
  collapsible = false,
  defaultOpen = true,
}: {
  title: string
  icon?: ReactNode
  sub?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
  bodyClassName?: string
  collapsible?: boolean
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  return (
    <section className={`card ${className}`}>
      <header className={`card-head ${collapsible ? 'clickable' : ''}`} onClick={collapsible ? () => setOpen((v) => !v) : undefined}>
        {icon && <span className="card-icon">{icon}</span>}
        <h2>{title}</h2>
        {sub && <span className="card-sub">{sub}</span>}
        <div className="grow" />
        {actions && (
          <div className="card-actions" onClick={(e) => e.stopPropagation()}>
            {actions}
          </div>
        )}
        {collapsible && (
          <ChevronDown size={15} className={`chevron ${open ? 'open' : ''}`} />
        )}
      </header>
      {(!collapsible || open) && <div className={`card-body ${bodyClassName}`}>{children}</div>}
    </section>
  )
}

/* --------------------------------------------------------------- Controls */

export function Field({
  label,
  children,
  className = '',
  inline = false,
}: {
  label: string
  children: ReactNode
  className?: string
  inline?: boolean
}) {
  return (
    <label className={`field ${inline ? 'inline' : ''} ${className}`}>
      <span className="field-label">{label}</span>
      {children}
    </label>
  )
}

export function Switch({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  label?: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      className={`switch-row ${disabled ? 'disabled' : ''}`}
      onClick={() => !disabled && onChange(!checked)}
    >
      <span className={`switch ${checked ? 'on' : ''}`}>
        <span className="knob" />
      </span>
      {label && <span className="switch-label">{label}</span>}
    </button>
  )
}

export function Segmented<T extends string>({
  value,
  options,
  onChange,
  size = 'md',
  disabled = false,
}: {
  value: T
  options: { value: T; label: string; icon?: ReactNode }[]
  onChange: (v: T) => void
  size?: 'sm' | 'md'
  disabled?: boolean
}) {
  return (
    <div className={`segmented ${size} ${disabled ? 'disabled' : ''}`} role="tablist">
      {options.map((opt) => (
        <button
          key={opt.value}
          type="button"
          role="tab"
          aria-selected={value === opt.value}
          disabled={disabled}
          className={`segment ${value === opt.value ? 'active' : ''}`}
          onClick={() => onChange(opt.value)}
        >
          {opt.icon}
          {opt.label}
        </button>
      ))}
    </div>
  )
}

export function Select({
  value,
  options,
  onChange,
  placeholder = '请选择',
  className = '',
}: {
  value: string
  options: { value: string; label: string; group?: string }[]
  onChange: (v: string) => void
  placeholder?: string
  className?: string
}) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const id = useId()

  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  const selected = options.find((o) => o.value === value)
  let lastGroup = ''

  return (
    <div className={`select ${className}`} ref={ref}>
      <button
        type="button"
        className={`select-trigger ${open ? 'open' : ''}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen((v) => !v)}
      >
        <span className={selected ? '' : 'placeholder'}>{selected ? selected.label : placeholder}</span>
        <ChevronDown size={15} className={`chevron ${open ? 'open' : ''}`} />
      </button>
      {open && (
        <div className="select-menu" role="listbox" id={id}>
          {options.map((opt) => {
            const showGroup = opt.group && opt.group !== lastGroup
            if (opt.group) lastGroup = opt.group
            return (
              <div key={opt.value}>
                {showGroup && <div className="select-group">{opt.group}</div>}
                <button
                  type="button"
                  role="option"
                  aria-selected={opt.value === value}
                  className={`select-item ${opt.value === value ? 'selected' : ''}`}
                  onClick={() => {
                    onChange(opt.value)
                    setOpen(false)
                  }}
                >
                  <span>{opt.label}</span>
                  {opt.value === value && <Check size={14} />}
                </button>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

/* ----------------------------------------------------------------- Modal */

export function Modal({
  open,
  onClose,
  title,
  subtitle,
  icon,
  children,
  footer,
  width = 680,
  className = '',
}: {
  open: boolean
  onClose: () => void
  title: string
  subtitle?: string
  icon?: ReactNode
  children: ReactNode
  footer?: ReactNode
  width?: number
  className?: string
}) {
  const panelRef = useRef<HTMLDivElement>(null)
  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onCloseRef.current()
    }
    document.addEventListener('keydown', onKey)
    // 只在打开时聚焦一次。以前依赖里带 onClose，父组件每次输入重渲染都会
    // 生成新的 onClose，导致这里反复把焦点抢回面板，输入框每敲一个字就失焦。
    const timer = window.setTimeout(() => panelRef.current?.focus(), 30)
    return () => {
      document.removeEventListener('keydown', onKey)
      window.clearTimeout(timer)
    }
  }, [open])

  if (!open) return null
  return createPortal(
    <div className="modal-overlay" onPointerDown={(e) => e.target === e.currentTarget && onClose()}>
      <div
        className={`modal ${className}`}
        style={{ width }}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        ref={panelRef}
      >
        <header className="modal-head">
          {icon && <span className="modal-icon">{icon}</span>}
          <div>
            <h2>{title}</h2>
            {subtitle && <p>{subtitle}</p>}
          </div>
          <div className="grow" />
          <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={17} />
          </button>
        </header>
        <div className="modal-body">{children}</div>
        {footer && <footer className="modal-foot">{footer}</footer>}
      </div>
    </div>,
    document.body,
  )
}

/* ---------------------------------------------------------------- Popover */

const MenuCloseContext = createContext<() => void>(() => {})

export function MenuPopover({
  open,
  onClose,
  children,
  align = 'right',
  className = '',
}: {
  open: boolean
  onClose: () => void
  children: ReactNode
  align?: 'left' | 'right'
  className?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onClose()
    }
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('pointerdown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open, onClose])
  if (!open) return null
  return (
    <div className={`menu-popover ${align} ${className}`} ref={ref} role="menu">
      <MenuCloseContext.Provider value={onClose}>{children}</MenuCloseContext.Provider>
    </div>
  )
}

export function MenuItem({
  icon,
  label,
  danger,
  shortcut,
  onClick,
  disabled,
}: {
  icon?: ReactNode
  label: string
  danger?: boolean
  shortcut?: string
  onClick?: () => void
  disabled?: boolean
}) {
  const close = useContext(MenuCloseContext)
  return (
    <button
      type="button"
      role="menuitem"
      className={`menu-item ${danger ? 'danger' : ''}`}
      disabled={disabled}
      onClick={() => {
        onClick?.()
        close()
      }}
    >
      {icon}
      <span>{label}</span>
      {shortcut && <kbd>{shortcut}</kbd>}
    </button>
  )
}

export function MenuSeparator() {
  return <div className="menu-sep" />
}

/* --------------------------------------------------------------- Skeleton */

export function EmptyState({
  icon,
  title,
  sub,
}: {
  icon: ReactNode
  title: string
  sub?: string
}) {
  return (
    <div className="empty-state">
      <div className="empty-icon">{icon}</div>
      <p className="empty-title">{title}</p>
      {sub && <p className="empty-sub">{sub}</p>}
    </div>
  )
}
