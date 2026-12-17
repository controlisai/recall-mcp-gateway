import { Server, Wrench, Bot, BarChart3, Zap, Clock, Ban, AlertTriangle } from 'lucide-react'
import { useGatewayStore } from '@/stores/gateway-store'
import { useStatsStore } from '@/stores/stats-store'
import { useFeedStore } from '@/stores/feed-store'
import { StatsStripContainer, StatChip, StatsStripDivider } from '@/components/layout/StatsStripLayout'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

/** Period label for display in headers (e.g. "Last 24h"). */
export function periodLabel(period: string): string {
  return period
}

export function StatsStrip() {
  const servers = useGatewayStore((s) => s.servers)
  const period = useStatsStore((s) => s.period)
  const totalCalls = useStatsStore((s) => s.totalCalls)
  const blockedCount = useStatsStore((s) => s.blockedCount)
  const signalCounts = useStatsStore((s) => s.signalCounts)
  const uniqueTools = useStatsStore((s) => s.uniqueTools)
  const uniqueAgents = useStatsStore((s) => s.uniqueAgents)
  const avgLatency = useStatsStore((s) => s.avgLatencyMs)
  const loading = useStatsStore((s) => s.loading)

  const entries = useFeedStore((s) => s.entries)
  const now = Date.now()
  const callsPerMin = entries.filter((e) => now - new Date(e.timestamp).getTime() < 60000).length

  const pii = signalCounts.pii || 0
  const credential = signalCounts.credential || 0
  const destructive = signalCounts.destructive || 0
  const hasSignals = pii + credential + destructive > 0
  const roundedLatency = Math.round(avgLatency)

  const ic = "text-muted-foreground"

  return (
    <StatsStripContainer
      trailing={
        <span style={{ fontSize: '11px', fontWeight: 500, fontFamily: MONO, color: 'var(--muted)', letterSpacing: '0.02em' }}>
          {period}
        </span>
      }
    >
      <StatChip variant="detailed" item={{ icon: <Server size={14} className={ic} />, label: 'Servers', value: servers.length, description: 'Upstream MCP servers' }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <Wrench size={14} className={ic} />, label: 'Tools', value: loading ? '-' : uniqueTools, description: 'Unique tools called' }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <Bot size={14} className={ic} />, label: 'Agents', value: loading ? '-' : uniqueAgents, description: 'Active agents observed' }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <BarChart3 size={14} className={ic} />, label: 'Total Calls', value: loading ? '-' : totalCalls, description: `In last ${period}` }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <Zap size={14} className={ic} />, label: 'Calls / Min', value: callsPerMin, description: 'Last 60 seconds' }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <Clock size={14} className={ic} />, label: 'Avg Latency', value: totalCalls > 0 ? roundedLatency : '-', suffix: totalCalls > 0 ? 'ms' : undefined, description: 'Round-trip to upstream' }} />
      <StatsStripDivider />
      <StatChip variant="detailed" item={{ icon: <Ban size={14} className={ic} />, label: 'Blocked', value: loading ? '-' : blockedCount, color: blockedCount > 0 ? 'var(--red)' : undefined, description: 'Rules, rate limits, access' }} />

      {hasSignals && (
        <>
          <StatsStripDivider />
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px', padding: '8px 16px' }}>
            <AlertTriangle size={14} className="text-muted-foreground" />
            <div style={{ display: 'flex', flexDirection: 'column', lineHeight: 1.2, gap: '2px' }}>
              <span style={{ fontSize: '12px', color: 'var(--muted)', fontWeight: 500 }}>Signals</span>
              <div style={{ display: 'flex', gap: '4px' }}>
                {pii > 0 && <SignalChip label="PII" count={pii} color="var(--amber)" />}
                {credential > 0 && <SignalChip label="Cred" count={credential} color="var(--red)" />}
                {destructive > 0 && <SignalChip label="Destr" count={destructive} color="var(--amber)" />}
              </div>
            </div>
          </div>
        </>
      )}
    </StatsStripContainer>
  )
}

function SignalChip({ label, count, color }: { label: string; count: number; color: string }) {
  return (
    <span style={{
      display: 'inline-flex', alignItems: 'center', gap: '3px',
      fontSize: '11px', fontWeight: 500, fontFamily: MONO,
      padding: '1px 6px', borderRadius: '3px',
      background: `color-mix(in srgb, ${color} 12%, transparent)`, color,
    }}>
      <span style={{ width: '5px', height: '5px', borderRadius: '50%', background: color, display: 'inline-block' }} />
      <strong>{count}</strong> {label}
    </span>
  )
}
