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
      <div className="flex flex-col gap-3 p-3 overflow-y-auto flex-1 min-h-0">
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
    <div className="bg-card rounded-lg border border-border">
      <div className="px-3.5 pt-3 pb-2 font-semibold text-sm text-foreground flex items-center justify-between">
        {title}
        {timeRange && <span className="text-[11px] font-normal text-muted-foreground">Last {timeRange}</span>}
      </div>
      <div className="px-3.5 pb-3">
        {children}
      </div>
    </div>
  )
}
