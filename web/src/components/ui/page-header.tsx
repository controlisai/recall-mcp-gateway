import { cn } from "@/lib/utils"

interface PageHeaderProps {
  title: string
  icon?: React.ReactNode
  description?: string
  children?: React.ReactNode // right-side actions
  className?: string
}

export function PageHeader({ title, icon, description, children, className }: PageHeaderProps) {
  return (
    <div className={cn(
      "flex items-center justify-between px-6 py-4 border-b border-border bg-background shrink-0",
      className
    )}>
      <div className="flex items-center gap-3">
        {icon && <span className="text-muted-foreground">{icon}</span>}
        <div>
          <h1 className="text-base font-semibold text-foreground">{title}</h1>
          {description && <p className="text-xs text-muted-foreground mt-0.5">{description}</p>}
        </div>
      </div>
      {children && <div className="flex items-center gap-2">{children}</div>}
    </div>
  )
}
