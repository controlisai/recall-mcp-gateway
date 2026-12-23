import { cn } from "@/lib/utils"
import type { ReactNode } from "react"

interface SectionHeaderProps {
  title: string
  description?: string
  children?: ReactNode // right-side actions (buttons, links)
  className?: string
}

/**
 * Section header for detail panels and content areas.
 * Title (text-sm font-semibold) + optional description line + optional trailing action.
 *
 * Usage:
 *   <SectionHeader title="Connection" description="Endpoint and authentication settings." />
 *   <SectionHeader title="API Keys (2)" description="Credentials for weighted round-robin.">
 *     <Button size="sm">Add</Button>
 *   </SectionHeader>
 */
export function SectionHeader({ title, description, children, className }: SectionHeaderProps) {
  return (
    <div className={cn("flex items-start justify-between border-b border-border pb-2", children ? "mb-3" : description ? "mb-3" : "mb-2", className)}>
      <div>
        <div className="text-sm font-semibold text-foreground">{title}</div>
        {description && <div className="text-xs text-muted-foreground">{description}</div>}
      </div>
      {children && <div className="shrink-0">{children}</div>}
    </div>
  )
}
