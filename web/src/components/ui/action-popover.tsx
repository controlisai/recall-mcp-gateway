import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * Reusable action popover sections — used inside a Popover for tool actions,
 * access control, risk overrides, etc.
 */

/** Header with title and optional badges */
export function PopoverHeader({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div className={cn("px-4 py-3", className)}>
      {children}
    </div>
  )
}

/** A labeled info section (e.g., "Agent Coverage") */
export function PopoverSection({ label, trailing, children, className }: {
  label: string
  trailing?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cn("px-4 py-3", className)}>
      <div className="flex justify-between items-center mb-1.5">
        <span className="text-[10px] font-medium text-muted-foreground uppercase tracking-wide">{label}</span>
        {trailing}
      </div>
      {children}
    </div>
  )
}

/** A clickable action row (e.g., "Add rule...", "Rate limit...") */
export function PopoverAction({ icon, label, onClick, className }: {
  icon?: ReactNode
  label: string
  onClick: () => void
  className?: string
}) {
  return (
    <div
      onClick={onClick}
      className={cn(
        "flex items-center gap-3 px-4 py-2.5 cursor-pointer text-sm text-foreground hover:bg-accent hover:text-accent-foreground transition-colors",
        className
      )}
    >
      {icon && <span className="w-5 flex justify-center opacity-50">{icon}</span>}
      {label}
    </div>
  )
}

/** A selectable option row with icon, label, description, and active state */
export function PopoverOption({ icon, label, description, color, isActive, onClick }: {
  icon: string
  label: string
  description: string
  color: string
  isActive: boolean
  onClick: () => void
}) {
  return (
    <div
      onClick={onClick}
      className="flex items-center justify-between px-4 py-2.5 cursor-pointer hover:bg-accent/50 transition-colors"
      style={{
        background: isActive ? `color-mix(in srgb, ${color} 8%, transparent)` : undefined,
      }}
    >
      <div className="flex items-center gap-2.5">
        <span style={{ color, fontSize: '14px', fontWeight: 600 }}>{icon}</span>
        <span style={{ fontSize: '13px', fontWeight: 500, color }}>{label}</span>
      </div>
      <span className="text-xs text-muted-foreground">{description}</span>
    </div>
  )
}

/** Inline clickable row for risk levels, toggles, etc. */
export function PopoverInlineActions({ children, icon, className }: {
  children: ReactNode
  icon?: ReactNode
  className?: string
}) {
  return (
    <div className={cn("px-4 py-2.5 flex items-center gap-3", className)}>
      {icon && <span className="text-muted-foreground shrink-0">{icon}</span>}
      {children}
    </div>
  )
}

/** Footer link (e.g., "View details...") */
export function PopoverFooter({ icon, label, onClick, className }: {
  icon?: ReactNode
  label: string
  onClick: () => void
  className?: string
}) {
  return (
    <div
      onClick={onClick}
      className={cn(
        "px-4 py-2.5 flex items-center gap-1.5 text-xs text-primary cursor-pointer hover:bg-accent/50 rounded-b-lg transition-colors",
        className
      )}
    >
      {icon}
      {label}
    </div>
  )
}
