import { cn } from "@/lib/utils"
import { Badge } from "@/components/ui/badge"
import type { ReactNode } from "react"

interface PageHeaderProps {
  title: string
  icon?: ReactNode
  description?: string
  badge?: number | string
  children?: ReactNode // right-side actions
  className?: string
}

/**
 * Page header matching recall-console-tenant pattern:
 * Icon in tinted bg + bold title + description below.
 * NOT a border-bottom bar — sits inside the page content area.
 */
export function PageHeader({ title, icon, description, badge, children, className }: PageHeaderProps) {
  return (
    <div className={cn("flex items-start justify-between", className)}>
      <div className="flex items-start gap-2.5">
        {icon && (
          <div className="p-2 rounded-xl bg-primary/[0.08] shrink-0 mt-0.5">
            {icon}
          </div>
        )}
        <div>
          <div className="flex items-center gap-2.5">
            <h2 className="text-base font-semibold tracking-tight">{title}</h2>
            {badge !== undefined && <Badge variant="secondary">{badge}</Badge>}
          </div>
          {description && <p className="text-sm text-muted-foreground mt-0.5">{description}</p>}
        </div>
      </div>
      {children && <div className="flex items-center gap-2">{children}</div>}
    </div>
  )
}
