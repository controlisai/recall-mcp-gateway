import { useMemo } from 'react'
import { Search } from 'lucide-react'
import { useFeedStore } from '@/stores/feed-store'
import { useGatewayStore } from '@/stores/gateway-store'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

export interface FeedFilterState {
  search: string
  server: string
  agent: string
  callType: string  // '' = all, 'tool' = tools only, 'model' = models only
  blocked: boolean
  signals: boolean
  errors: boolean
  showSystem: boolean
  showToolsList: boolean
  showModelInfrastructure: boolean
  showSensitive: boolean
}

interface FeedFiltersProps {
  filters: FeedFilterState
  onChange: (filters: FeedFilterState) => void
}

export function FeedFilters({ filters, onChange }: FeedFiltersProps) {
  const agentCounts = useFeedStore(s => s.agentCounts)
  const blockedCount = useFeedStore(s => s.blockedCount)
  const signalCounts = useFeedStore(s => s.signalCounts)
  const entries = useFeedStore(s => s.entries)
  const servers = useGatewayStore(s => s.servers)

  const signalTotal = signalCounts.pii + signalCounts.credential + signalCounts.destructive + signalCounts.sequence

  const errorCount = useMemo(() => entries.filter(e => e.isError).length, [entries])

  const serverNames = useMemo(() => servers.map(s => s.name).sort(), [servers])
  const agentNames = useMemo(() =>
    Object.keys(agentCounts).filter(a => a !== 'system' && a !== 'anonymous').sort(),
    [agentCounts]
  )

  const set = (partial: Partial<FeedFilterState>) =>
    onChange({ ...filters, ...partial })

  return (
    <div className="flex gap-1.5 px-3.5 py-2 border-b border-border flex-wrap items-center">
      {/* Search */}
      <div className="relative">
        <Search size={13} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="text"
          placeholder="Search tools..."
          value={filters.search}
          onChange={e => set({ search: e.target.value })}
          className="h-8 w-[170px] pl-[30px] text-[13px]"
        />
      </div>

      {/* Server dropdown */}
      <Select value={filters.server || '__all__'} onValueChange={v => set({ server: v === '__all__' ? '' : v })}>
        <SelectTrigger className="h-8 w-auto min-w-[120px] text-[13px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__all__">All servers</SelectItem>
          {serverNames.map(s => <SelectItem key={s} value={s}>{s}</SelectItem>)}
        </SelectContent>
      </Select>

      {/* Agent dropdown */}
      <Select value={filters.agent || '__all__'} onValueChange={v => set({ agent: v === '__all__' ? '' : v })}>
        <SelectTrigger className="h-8 w-auto min-w-[120px] text-[13px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__all__">All agents</SelectItem>
          {agentNames.map(a => <SelectItem key={a} value={a}>{a}</SelectItem>)}
        </SelectContent>
      </Select>

      {/* Call type filter */}
      <Select value={filters.callType || '__all__'} onValueChange={v => set({ callType: v === '__all__' ? '' : v })}>
        <SelectTrigger className="h-8 w-auto min-w-[100px] text-[13px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__all__">All calls</SelectItem>
          <SelectItem value="tool">Tools only</SelectItem>
          <SelectItem value="model">Models only</SelectItem>
        </SelectContent>
      </Select>

      {/* Pill toggles */}
      <PillToggle
        active={filters.blocked}
        onClick={() => set({ blocked: !filters.blocked })}
        label={`Blocked (${blockedCount})`}
        activeColor={blockedCount > 0 ? 'red' : undefined}
      />
      <PillToggle
        active={filters.signals}
        onClick={() => set({ signals: !filters.signals })}
        label={`Signals (${signalTotal})`}
        activeColor={signalTotal > 0 ? 'amber' : undefined}
      />
      <PillToggle
        active={filters.errors}
        onClick={() => set({ errors: !filters.errors })}
        label={`Errors (${errorCount})`}
        activeColor={errorCount > 0 ? 'red' : undefined}
      />

      {/* Spacer */}
      <div className="flex-1" />

      {/* Checkboxes */}
      <label className="flex items-center gap-1.5 text-[13px] text-muted-foreground cursor-pointer select-none">
        <input
          type="checkbox"
          checked={filters.showSystem}
          onChange={e => set({ showSystem: e.target.checked })}
          className="accent-primary"
        />
        System events
      </label>
      <label className="flex items-center gap-1.5 text-[13px] text-muted-foreground cursor-pointer select-none">
        <input
          type="checkbox"
          checked={filters.showToolsList}
          onChange={e => set({ showToolsList: e.target.checked })}
          className="accent-primary"
        />
        tools/list
      </label>
      <label className="flex items-center gap-1.5 text-[13px] text-muted-foreground cursor-pointer select-none">
        <input
          type="checkbox"
          checked={filters.showModelInfrastructure}
          onChange={e => set({ showModelInfrastructure: e.target.checked })}
          className="accent-primary"
        />
        Model infrastructure
      </label>
      <label className="flex items-center gap-1.5 text-[13px] text-muted-foreground cursor-pointer select-none">
        <input
          type="checkbox"
          checked={filters.showSensitive}
          onChange={e => set({ showSensitive: e.target.checked })}
          className="accent-primary"
        />
        Show sensitive data
      </label>
    </div>
  )
}

function PillToggle({
  active, onClick, label, activeColor,
}: {
  active: boolean; onClick: () => void; label: string; activeColor?: string
}) {
  const colorVar = activeColor === 'red' ? 'var(--red)'
    : activeColor === 'amber' ? 'var(--amber)'
    : 'var(--accent)'

  return (
    <button
      onClick={onClick}
      className="text-[13px] px-3 py-1 rounded-md border font-medium cursor-pointer transition-all"
      style={{
        borderColor: active ? colorVar : 'var(--border)',
        background: active
          ? (activeColor === 'red' ? 'rgba(239,68,68,0.15)'
            : activeColor === 'amber' ? 'rgba(245,158,11,0.15)'
            : 'var(--accent)')
          : 'transparent',
        color: active
          ? (activeColor ? colorVar : 'white')
          : 'var(--muted)',
      }}
    >
      {label}
    </button>
  )
}
