import type { ReactNode } from 'react'

/**
 * Underline-style tab button — standard across all dashboard pages.
 *
 * Usage:
 *   <SubTabBar>
 *     <SubTab active={tab === 'a'} onClick={() => setTab('a')}>
 *       <Icon size={14} /> Label
 *     </SubTab>
 *   </SubTabBar>
 */

export function SubTabBar({ children, trailing }: { children: ReactNode; trailing?: ReactNode }) {
  return (
    <div className="flex items-center border-b border-border px-5 shrink-0 bg-card">
      {children}
      {trailing && <div className="flex items-center gap-2.5 ml-auto">{trailing}</div>}
    </div>
  )
}

export function SubTab({ active, onClick, children }: {
  active: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      onClick={onClick}
      className={`relative inline-flex items-center gap-1.5 px-4 py-3 text-sm font-medium cursor-pointer transition-colors bg-transparent border-0 ${
        active
          ? 'text-foreground font-semibold'
          : 'text-muted-foreground hover:text-foreground'
      }`}
    >
      {children}
      {active && (
        <span className="absolute -bottom-px left-4 right-4 h-0.5 rounded-full bg-primary" />
      )}
    </button>
  )
}

/**
 * Detail-panel variant — same underline style, used inside master-detail right panels
 * for Configuration / Operations tabs. Renders with negative margin to span full panel width.
 */
export function DetailTabBar({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-center border-b border-border -mx-5 px-5 mb-5">
      {children}
    </div>
  )
}
