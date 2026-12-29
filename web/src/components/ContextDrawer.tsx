import { useEffect } from 'react'
import { TopAgents } from './TopAgents'
import { TopTools } from './TopTools'
import { useStatsStore } from '@/stores/stats-store'
import { periodLabel } from './StatsStrip'
import { ActivityTimeline } from './ActivityTimeline'

interface ContextDrawerProps {
  collapsed: boolean
  onToggle: () => void
  onAgentClick?: (agentId: string) => void
  onToolClick?: (toolName: string) => void
}

export function ContextDrawer({ collapsed, onToggle, onAgentClick, onToolClick }: ContextDrawerProps) {
  const period = useStatsStore((s) => s.period)
  const timeRange = periodLabel(period)

  // ] key toggle
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === ']' && !e.ctrlKey && !e.metaKey && !e.altKey) {
        const tag = (e.target as HTMLElement).tagName
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
        onToggle()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onToggle])

  return (
    <div
      className={`ctx-drawer${collapsed ? ' collapsed' : ''} flex flex-col border-l border-border bg-card`}
      style={{
        flex: collapsed ? '0 0 0%' : '0 0 40%',
        maxWidth: collapsed ? '0%' : '40%',
        opacity: collapsed ? 0 : 1,
        overflow: 'hidden',
      }}
    >
      <div className="flex flex-col gap-2 p-3 flex-1 min-h-0">
        {/* Top Agents */}
        <DrawerSection title="Top Agents" timeRange={timeRange}>
          <TopAgents onAgentClick={onAgentClick} />
        </DrawerSection>

        {/* Top Tools */}
        <DrawerSection title="Top Tools" timeRange={timeRange}>
          <TopTools onToolClick={onToolClick} />
        </DrawerSection>

        {/* Activity Timeline */}
        <DrawerSection title="Activity Timeline" timeRange={timeRange}>
          <ActivityTimeline />
        </DrawerSection>
      </div>
    </div>
  )
}

function DrawerSection({ title, children, timeRange }: {
  title: string; children: React.ReactNode; timeRange?: string
}) {
  return (
    <div className="flex flex-col flex-1 min-h-0">
      <div className="flex items-center justify-between mb-1 shrink-0">
        <span className="text-sm font-semibold text-foreground">{title}</span>
        {timeRange && <span className="text-[11px] text-muted-foreground">Last {timeRange}</span>}
      </div>
      <div className="border-b border-border mb-2 shrink-0" />
      <div className="flex-1 min-h-0 overflow-y-auto">
        {children}
      </div>
    </div>
  )
}
