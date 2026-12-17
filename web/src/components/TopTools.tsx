import { useStatsStore } from '@/stores/stats-store'
import { useGatewayStore } from '@/stores/gateway-store'

const classLabels: Record<string, string> = {
  read_only: 'READ', READ_ONLY: 'READ',
  destructive: 'DESTR', DESTRUCTIVE: 'DESTR',
  read_write: 'R/W', READ_WRITE: 'R/W',
  critical: 'CRIT', CRITICAL: 'CRIT',
  high: 'HIGH', HIGH: 'HIGH',
  medium: 'MED', MEDIUM: 'MED',
  low: 'LOW', LOW: 'LOW',
}

interface TopToolsProps {
  onToolClick?: (toolName: string) => void
}

export function TopTools({ onToolClick }: TopToolsProps) {
  const topTools = useStatsStore(s => s.topTools)
  const tools = useGatewayStore(s => s.tools)

  const classMap = new Map<string, string>()
  for (const t of tools) {
    classMap.set(t.name, t.classification)
  }

  const toolStats = topTools.slice(0, 10)
  const maxCount = toolStats.length > 0 ? toolStats[0].count : 1

  if (toolStats.length === 0) {
    return (
      <div className="text-center py-6 px-4 my-2 border border-dashed border-border rounded-md">
        <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1" strokeLinecap="round" className="text-muted-foreground opacity-30 mx-auto mb-2">
          <rect x="3" y="3" width="7" height="7" /><rect x="14" y="3" width="7" height="7" /><rect x="3" y="14" width="7" height="7" /><rect x="14" y="14" width="7" height="7" />
        </svg>
        <div className="text-xs text-muted-foreground">No tools called yet — your leaderboard awaits</div>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-1.5">
      {toolStats.map(tool => {
        const barWidth = (tool.count / maxCount) * 100
        const classification = classMap.get(tool.name) || 'unknown'
        const classColors: Record<string, { bg: string; color: string }> = {
          critical: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)' },
          high: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
          medium: { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
          low: { bg: 'rgba(255,255,255,0.06)', color: 'var(--muted)' },
          read_only: { bg: 'rgba(34,197,94,0.15)', color: 'var(--green)' },
          read_write: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
          destructive: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)' },
        }
        const lc = classification.toLowerCase()
        const cls = classColors[lc] || classColors.low
        const clsLabel = classLabels[classification] || classification.toUpperCase()

        return (
          <div key={tool.name} onClick={() => onToolClick?.(tool.name)}
            className="cursor-pointer py-1 rounded hover:bg-accent/5 transition-colors"
          >
            <div className="flex items-center justify-between mb-0.5">
              <div className="flex items-center gap-1.5 min-w-0">
                <span className="text-xs text-foreground font-mono truncate">
                  {tool.name}
                </span>
                {classification !== 'unknown' && (
                  <span className="text-[10px] font-bold px-1.5 py-0.5 rounded-sm font-mono tracking-wide"
                    style={{ background: cls.bg, color: cls.color }}>
                    {clsLabel}
                  </span>
                )}
                <span className="text-xs text-muted-foreground">
                  {tool.server}
                </span>
              </div>
              <span className="text-sm font-semibold font-mono text-foreground shrink-0 ml-2">
                {tool.count}
              </span>
            </div>

            {/* Proportional bar */}
            <div className="h-1 rounded-sm bg-muted/20 overflow-hidden">
              <div className="h-full rounded-sm transition-[width] duration-300"
                style={{ width: `${barWidth}%`, background: 'var(--accent)' }} />
            </div>
          </div>
        )
      })}
    </div>
  )
}
