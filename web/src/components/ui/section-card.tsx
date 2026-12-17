import { cn } from "@/lib/utils"
import type { ReactNode } from "react"

interface SectionCardProps {
  title?: string
  icon?: ReactNode
  /** Right-aligned element next to title */
  trailing?: ReactNode
  /** Colored accent bar at top of card (e.g. status/progress) */
  accentColor?: string
  /** Progress value 0-100 for accent bar width */
  accentProgress?: number
  children: ReactNode
  className?: string
}

/**
 * Bordered section card matching the Insights page pillar card pattern.
 * Clean bordered container with optional colored accent bar, title row,
 * and flexible content area. Used for sectional layouts across all pages.
 */
export function SectionCard({ title, icon, trailing, accentColor, accentProgress, children, className }: SectionCardProps) {
  return (
    <div className={cn("rounded-lg bg-card shadow-[0_1px_6px_rgba(0,0,0,0.06)]", className)}>
      {/* Accent progress bar */}
      {accentColor && (
        <div className="w-full h-1 rounded-t-lg overflow-hidden" style={{ background: 'var(--border)' }}>
          <div
            className="h-full rounded-t-lg transition-all duration-500"
            style={{
              width: `${Math.min(accentProgress ?? 100, 100)}%`,
              background: accentColor,
            }}
          />
        </div>
      )}

      <div className="p-4">
        {/* Header row */}
        {title && (
          <div className="flex items-center justify-between mb-3">
            <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
              {icon && <span className="text-muted-foreground">{icon}</span>}
              {title}
            </div>
            {trailing}
          </div>
        )}

        {children}
      </div>
    </div>
  )
}

/**
 * A single row inside a SectionCard with label, optional description,
 * and right-aligned value/action. Separated by a subtle top border.
 */
export function SectionRow({ label, description, children, isFirst }: {
  label: string
  description?: ReactNode
  children?: ReactNode
  isFirst?: boolean
}) {
  return (
    <div className={cn(
      "flex items-center justify-between py-3",
      !isFirst && "border-t border-border"
    )}>
      <div>
        <div className="text-sm text-foreground">{label}</div>
        {description && <div className="text-xs text-muted-foreground mt-0.5">{description}</div>}
      </div>
      {children}
    </div>
  )
}

/**
 * Checklist item with status icon (check or circle).
 */
export function SectionCheck({ met, label, trailing }: {
  met: boolean
  label: string
  trailing?: ReactNode
}) {
  return (
    <div className="flex items-center justify-between py-1.5 text-sm">
      <div className="flex items-center gap-2">
        <span style={{ color: met ? 'var(--green)' : 'var(--muted)' }}>
          {met ? '✓' : '○'}
        </span>
        <span className={met ? "text-foreground" : "text-muted-foreground"}>{label}</span>
      </div>
      {trailing && <span className="text-xs text-muted-foreground">{trailing}</span>}
    </div>
  )
}
