import type { ReactNode } from 'react'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

export interface StatsStripItem {
  icon?: ReactNode
  label: string
  value: string | number
  description?: string
  color?: string
  suffix?: string
}

/**
 * Stat chip — always follows: icon → bold number → text
 * - compact: single line label
 * - detailed: label (line 1) + description (line 2)
 */
export function StatChip({ item, variant = 'compact' }: { item: StatsStripItem; variant?: 'compact' | 'detailed' }) {
  return (
    <div
      style={{ display: 'flex', alignItems: 'center', gap: '6px', padding: '8px 16px', flex: variant === 'detailed' ? 1 : undefined }}
      title={variant === 'compact' ? item.description : undefined}
    >
      {variant === 'detailed' ? (
        <div style={{ display: 'grid', gridTemplateColumns: 'auto 1fr', columnGap: '16px', rowGap: '0px', alignContent: 'center', height: '100%' }}>
          {/* Row 1, Col 1: number */}
          <span style={{
            fontFamily: MONO, fontSize: '20px', fontWeight: 700,
            fontVariantNumeric: 'tabular-nums', color: item.color || 'var(--text)',
            letterSpacing: '-0.02em', alignSelf: 'center',
            gridRow: item.description ? '1 / 3' : '1',
          }}>
            {item.value}
            {item.suffix && (
              <span style={{ fontSize: '13px', fontWeight: 400, color: 'var(--muted)', marginLeft: '2px' }}>
                {item.suffix}
              </span>
            )}
          </span>
          {/* Row 1, Col 2: icon + title */}
          <div style={{ display: 'flex', alignItems: 'center', gap: '5px', lineHeight: 1 }}>
            {item.icon}
            <span style={{ fontSize: '13px', color: 'var(--text)', fontWeight: 400 }}>
              {item.label}
            </span>
          </div>
          {/* Row 2, Col 2: subtitle — naturally aligns with icon above */}
          {item.description && (
            <span style={{ fontSize: '12px', color: 'var(--muted)', opacity: 0.6, lineHeight: 1, whiteSpace: 'nowrap', gridColumn: '2' }}>
              {item.description}
            </span>
          )}
        </div>
      ) : (
        <>
          <span style={{
            fontFamily: MONO, fontSize: '14px', fontWeight: 700,
            fontVariantNumeric: 'tabular-nums', color: item.color || 'var(--text)',
          }}>
            {item.value}
            {item.suffix && (
              <span style={{ fontSize: '12px', fontWeight: 400, color: 'var(--muted)', marginLeft: '1px' }}>
                {item.suffix}
              </span>
            )}
          </span>
          <span style={{ fontSize: '13px', color: 'var(--muted)', fontWeight: 400 }}>
            {item.label}
          </span>
        </>
      )}
    </div>
  )
}

export function StatsStripDivider() {
  return <div style={{ width: '1px', alignSelf: 'stretch', margin: '4px 0', background: 'var(--border)', flexShrink: 0 }} />
}

export function StatsStripContainer({ children, trailing }: {
  children: ReactNode
  trailing?: ReactNode
}) {
  return (
    <div style={{
      display: 'flex',
      alignItems: 'center',
      background: 'var(--bg)',
      borderBottom: '1px solid var(--border)',
      flexShrink: 0,
      padding: '0 20px',
      minHeight: '40px',
      overflow: 'hidden',
    }}>
      {children}
      {trailing && (
        <div style={{
          display: 'flex', alignItems: 'center',
          padding: '8px 0', marginLeft: 'auto', flexShrink: 0,
        }}>
          {trailing}
        </div>
      )}
    </div>
  )
}
