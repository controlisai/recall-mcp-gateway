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

export function TableHeader({ columns, template, align, borderTop = true }: {
  columns: string[]
  template: string
  /** Per-column text alignment. Defaults to 'left'. Sparse — undefined entries stay left-aligned. */
  align?: (('left' | 'right') | undefined)[]
  /** Show top border. Set false when table sits directly below a bordered element (tabs, search bar). Default true. */
  borderTop?: boolean
}) {
  return (
    <div
      className={`grid gap-3 text-[11px] font-medium text-muted-foreground uppercase tracking-wider px-5 py-2 border-b border-border bg-muted/30 ${borderTop ? 'border-t' : ''}`}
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
      className="grid items-center gap-3 border-b border-border bg-card hover:bg-muted/30/30 transition-colors px-5 py-2.5"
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
      className={`text-xs font-medium cursor-pointer bg-transparent border-0 px-1.5 py-0.5 rounded transition-colors hover:bg-muted/30/50 ${colorClass} ${disabled ? 'opacity-50 cursor-default' : ''}`}
    >
      {children}
    </button>
  )
}

/**
 * Sortable table header — same visual style as TableHeader but with click-to-sort.
 * Used by AuditHistory and any table with sortable columns.
 */
export function SortableTableHeader({ columns, template, sortCol, sortAsc, onSort, align, borderTop = true }: {
  columns: { key: string; label: string }[]
  template: string
  sortCol: string
  sortAsc: boolean
  onSort: (key: string) => void
  align?: (('left' | 'right') | undefined)[]
  borderTop?: boolean
}) {
  return (
    <div
      className={`grid gap-3 text-[11px] font-medium text-muted-foreground uppercase tracking-wider px-5 py-2 border-b border-border bg-muted/30 sticky top-0 z-[1] ${borderTop ? 'border-t' : ''}`}
      style={{ gridTemplateColumns: template, alignItems: 'center' }}
    >
      {columns.map((col, i) => (
        <span
          key={col.key}
          onClick={() => onSort(col.key)}
          className="cursor-pointer select-none hover:text-foreground transition-colors"
          style={align?.[i] === 'right' ? { textAlign: 'right' } : undefined}
        >
          {col.label}
          {sortCol === col.key && <span className="ml-1 text-[10px]">{sortAsc ? '▲' : '▼'}</span>}
        </span>
      ))}
    </div>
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
