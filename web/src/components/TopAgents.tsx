import { useState, useEffect } from 'react'
import { useStatsStore } from '@/stores/stats-store'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchAgentConfigs, type AgentConfig } from '@/lib/api'

interface TopAgentsProps {
  onAgentClick?: (agentId: string) => void
}

export function TopAgents({ onAgentClick }: TopAgentsProps) {
  const topAgents = useStatsStore(s => s.topAgents)
  const totalServers = useGatewayStore(s => s.servers.length)
  const [agentConfigs, setAgentConfigs] = useState<Record<string, AgentConfig>>({})

  useEffect(() => {
    fetchAgentConfigs()
      .then(d => {
        const map: Record<string, AgentConfig> = {}
        for (const a of (d.agents || [])) map[a.id] = a
        setAgentConfigs(map)
      })
      .catch(() => {})
  }, [])

  const agents = topAgents.slice(0, 8)
  const maxCount = agents.length > 0 ? agents[0].count : 1

  if (agents.length === 0) {
    return (
      <div className="text-center py-6 px-4 my-2 border border-dashed border-border rounded-md">
        <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1" strokeLinecap="round" className="text-muted-foreground opacity-30 mx-auto mb-2">
          <path d="M16 21v-2a4 4 0 00-4-4H6a4 4 0 00-4 4v2" /><circle cx="9" cy="7" r="4" /><path d="M22 21v-2a4 4 0 00-3-3.87" /><path d="M16 3.13a4 4 0 010 7.75" />
        </svg>
        <div className="text-xs text-muted-foreground">Agents are warming up...</div>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-1.5">
      {agents.map(agent => {
        const barWidth = (agent.count / maxCount) * 100
        const errorWidth = agent.errors > 0 ? (agent.errors / maxCount) * 100 : 0
        const cfg = agentConfigs[agent.id]
        const archetype = cfg?.archetype || 'autonomous'
        const archetypeLabel = archetype === 'user_embedded' ? 'USER'
          : archetype === 'delegated' ? 'DELEG'
          : 'AUTO'
        const archetypeColor = archetype === 'user_embedded' ? 'var(--accent)'
          : archetype === 'delegated' ? 'var(--purple)'
          : 'var(--muted)'
        const serverAccessCount = (() => {
          if (!cfg) return 0
          const allowed = cfg.allowedServers || []
          if (cfg.serverAccessRestricted && allowed.length === 0) return 0
          if (!cfg.serverAccessRestricted && allowed.length === 0) return totalServers
          return allowed.length
        })()

        return (
          <div key={agent.id} onClick={() => onAgentClick?.(agent.id)}
            className="cursor-pointer py-1 rounded hover:bg-accent/5 transition-colors"
          >
            {/* Name row */}
            <div className="flex items-center justify-between mb-0.5">
              <div className="flex items-center gap-1.5 min-w-0">
                <span className="text-xs text-foreground font-mono truncate">
                  {agent.id}
                </span>
                <span className="text-[10px] font-bold px-1.5 py-0.5 rounded-sm font-mono tracking-wide"
                  style={{
                    background: `color-mix(in srgb, ${archetypeColor} 15%, transparent)`,
                    color: archetypeColor,
                  }}>
                  {archetypeLabel}
                </span>
                <span className="text-xs text-muted-foreground">
                  {serverAccessCount} {serverAccessCount === 1 ? 'server' : 'servers'}
                </span>
              </div>
              <span className="text-sm font-semibold font-mono text-foreground shrink-0 ml-2">
                {agent.count}
              </span>
            </div>

            {/* Proportional bar */}
            <div className="h-1 rounded-sm bg-muted/20 relative overflow-hidden">
              <div className="absolute left-0 top-0 bottom-0 rounded-sm transition-[width] duration-300"
                style={{ width: `${barWidth}%`, background: 'var(--green)' }} />
              {errorWidth > 0 && (
                <div className="absolute top-0 bottom-0 rounded-sm transition-all duration-300"
                  style={{
                    left: `${barWidth - errorWidth}%`,
                    width: `${errorWidth}%`,
                    background: 'var(--red)',
                  }} />
              )}
            </div>
          </div>
        )
      })}
    </div>
  )
}
