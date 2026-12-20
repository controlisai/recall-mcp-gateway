import {
  Server, Plug, Wrench, Shield, Bot, KeyRound, Scale,
  Ban, ShieldCheck, Clock, Gauge, Cpu, ArrowRightLeft, DollarSign, Hash,
} from 'lucide-react'
import type { PageStats, StatItem } from '@/hooks/use-page-stats'
import { StatsStripContainer, StatChip, StatsStripDivider } from './StatsStripLayout'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

const iconMap: Record<string, React.ComponentType<{ size?: number; className?: string }>> = {
  server: Server, plug: Plug, wrench: Wrench, shield: Shield,
  bot: Bot, 'key-round': KeyRound, scale: Scale, ban: Ban,
  'shield-check': ShieldCheck, clock: Clock, gauge: Gauge,
  cpu: Cpu, 'arrow-right-left': ArrowRightLeft, 'dollar-sign': DollarSign, hash: Hash,
}

function toStripItem(item: StatItem) {
  const Icon = item.icon ? iconMap[item.icon] : null
  return {
    icon: Icon ? <Icon size={14} className="text-muted-foreground" /> : null,
    label: item.label,
    value: item.value,
    color: item.color,
    description: item.description,
  }
}

export function PageStatsStrip({ stats }: { stats: PageStats }) {
  const variant = stats.variant || 'compact'
  return (
    <StatsStripContainer
      trailing={stats.trailing ? (
        <span style={{ fontSize: '11px', fontWeight: 500, fontFamily: MONO, color: 'var(--muted)', letterSpacing: '0.02em' }}>
          Default: {stats.trailing.defaultAction}
        </span>
      ) : undefined}
    >
      {stats.items.map((item, i) => (
        <span key={item.label} style={{ display: 'contents' }}>
          <StatChip item={toStripItem(item)} variant={variant} />
          {i < stats.items.length - 1 && <StatsStripDivider />}
        </span>
      ))}
    </StatsStripContainer>
  )
}
