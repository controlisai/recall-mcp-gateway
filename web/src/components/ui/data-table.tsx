import type { ReactNode } from 'react'

/**
 * Standardized data table primitives for the dashboard.
 *
 * All tables use:
 * - Full-bleed layout (no outer border, no rounded corners)
 * - CSS grid for column alignment
 * - Consistent font sizes, padding, and colors
 *
 * Usage:
 *   <TableHeader columns={['Tool','Action','Server']} template="30% 20% 20% 1fr 60px" />
 *   <TableRow template="30% 20% 20% 1fr 60px">
 *     <span>value</span>
 *     ...
 *   </TableRow>
 */

export function TableHeader({ columns, template, align }: {
  columns: string[]
  template: string
  /** Per-column text alignment. Defaults to 'left'. Sparse — undefined entries stay left-aligned. */
  align?: (('left' | 'right') | undefined)[]
}) {
  return (
    <div
      className="grid gap-3 text-[11px] font-medium text-muted-foreground uppercase tracking-wider px-5 py-2 border-b border-border bg-muted/40"
      style={{ gridTemplateColumns: template, alignItems: 'center' }}
    >
      {columns.map((col, i) => (
        <span key={i} style={align?.[i] === 'right' ? { textAlign: 'right' } : undefined}>{col}</span>
      ))}
    </div>
  )
}

export function TableRow({ children, template, onClick }: {
  children: ReactNode
  template: string
  onClick?: () => void
}) {
  return (
    <div
      className="grid items-center gap-3 border-b border-border hover:bg-muted/30 transition-colors px-5 py-2.5"
      style={{ gridTemplateColumns: template, fontSize: '13px' }}
      onClick={onClick}
    >
      {children}
    </div>
  )
}

/**
 * Inline action links for table rows (Save, Cancel, Edit, Delete).
 * Standardized sizing — never smaller than 12px.
 */
export function TableAction({ onClick, variant = 'default', disabled, children }: {
  onClick: () => void
  variant?: 'default' | 'primary' | 'danger'
  disabled?: boolean
  children: ReactNode
}) {
  const colorClass = variant === 'primary'
    ? 'text-primary hover:text-primary/80'
    : variant === 'danger'
    ? 'text-muted-foreground hover:text-destructive'
    : 'text-muted-foreground hover:text-foreground'

  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={`text-xs font-medium cursor-pointer bg-transparent border-0 px-1.5 py-0.5 rounded transition-colors hover:bg-muted/50 ${colorClass} ${disabled ? 'opacity-50 cursor-default' : ''}`}
    >
      {children}
    </button>
  )
}

/** Primary column text — mono, normal weight, foreground color */
export function CellPrimary({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <span className={`font-mono text-foreground truncate ${className}`}>{children}</span>
}

/** Secondary column text — mono, muted color */
export function CellSecondary({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <span className={`font-mono text-muted-foreground truncate ${className}`}>{children}</span>
}
