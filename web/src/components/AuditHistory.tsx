import { useState, useCallback, useEffect, useMemo } from 'react'
import { Search, Download, ChevronRight, Layers, List } from 'lucide-react'
import { fetchConsolidatedAudit, type ConsolidatedAuditParams } from '@/lib/api'
import { useGatewayStore } from '@/stores/gateway-store'
import type { Entry, PaginationCursor } from '@/lib/types'
import { KnownFrameworks, KnownProviders } from '@/lib/types'
import { groupEntriesByTurn } from '@/lib/audit-grouping'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { SortableTableHeader, TableRow, CellPrimary, CellSecondary } from '@/components/ui/data-table'
import { AuditGroupedView } from './audit/AuditGroupedView'

// Consolidated audit table with Phase 1 framework metadata
const AUDIT_TEMPLATE = '1fr 1fr 0.8fr 0.8fr 0.7fr 1.5fr 0.8fr 1.3fr 0.7fr 0.7fr 0.8fr'
const AUDIT_COLS = [
  { key: 'timestamp', label: 'Time' },
  { key: 'agentId', label: 'Agent' },
  { key: 'frameworkType', label: 'Framework' },
  { key: 'provider', label: 'Provider' },
  { key: 'callType', label: 'Type' },
  { key: 'tool', label: 'Tool/Model' },
  { key: 'decision', label: 'Decision' },
  { key: 'signals', label: 'Signals' },
  { key: 'tokens', label: 'Tokens' },
  { key: 'cost', label: 'Cost' },
  { key: 'contextId', label: 'Turn' },
]

type TimeRange = '1h' | '6h' | '24h' | '7d' | '30d'

function rangeToISO(range: TimeRange): string {
  const ms: Record<TimeRange, number> = {
    '1h': 3600000,
    '6h': 21600000,
    '24h': 86400000,
    '7d': 604800000,
    '30d': 2592000000,
  }
  return new Date(Date.now() - ms[range]).toISOString()
}

type ViewMode = 'grouped' | 'flat'

export function AuditHistory() {
  const toolFilterSearch = useGatewayStore(s => s.toolFilterSearch)
  const setToolFilterSearch = useGatewayStore(s => s.setToolFilterSearch)
  const [agent, setAgent] = useState('')
  const [framework, setFramework] = useState('')
  const [provider, setProvider] = useState('')
  const [callType, setCallType] = useState('')
  const [signal, setSignal] = useState('')
  const [toolFilter, setToolFilter] = useState(toolFilterSearch || '')
  const [range, setRange] = useState<TimeRange>('24h')
  const [viewMode, setViewMode] = useState<ViewMode>('flat')
  const [results, setResults] = useState<Entry[] | null>(null)
  const [cursor, setCursor] = useState<PaginationCursor | undefined>(undefined)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Client-side grouping by contextId
  const groups = useMemo(() => groupEntriesByTurn(results || []), [results])

  // Consume tool filter from store (set by View Decisions button in tool catalog)
  useEffect(() => {
    if (toolFilterSearch) {
      setToolFilter(toolFilterSearch)
      setToolFilterSearch(null) // consume once
    }
  }, [toolFilterSearch])

  const runSearch = useCallback(async () => {
    setLoading(true)
    setError(null)
    setCursor(undefined)
    try {
      const params: ConsolidatedAuditParams = {
        limit: 50,
      }
      if (agent) params.agent = agent
      if (toolFilter) params.tool = toolFilter
      if (framework) params.framework = framework
      if (provider) params.provider = provider
      if (callType) params.callType = callType
      if (signal) params.signal = signal
      if (range !== '30d') {
        params.from = rangeToISO(range)
      }

      const resp = await fetchConsolidatedAudit(params)
      setResults(resp.entries || [])
      setCursor(resp.nextCursor)
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Search failed'
      setError(msg === 'Failed to fetch' ? 'Unable to reach gateway — check connection' : msg)
    } finally {
      setLoading(false)
    }
  }, [agent, toolFilter, framework, provider, callType, signal, range])

  const loadNext = useCallback(async () => {
    if (!cursor) return
    setLoading(true)
    try {
      const params: ConsolidatedAuditParams = {
        limit: 50,
        cursor: btoa(JSON.stringify(cursor)),
      }
      if (agent) params.agent = agent
      if (toolFilter) params.tool = toolFilter
      if (framework) params.framework = framework
      if (provider) params.provider = provider
      if (callType) params.callType = callType
      if (signal) params.signal = signal

      const resp = await fetchConsolidatedAudit(params)
      setResults(prev => [...(prev || []), ...(resp.entries || [])])
      setCursor(resp.nextCursor)
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'Search failed'
      setError(msg)
    } finally {
      setLoading(false)
    }
  }, [agent, framework, provider, callType, signal, cursor])

  useEffect(() => { runSearch() }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const exportCSV = useCallback(() => {
    if (!results || results.length === 0) return
    const headers = ['timestamp', 'agent', 'framework', 'provider', 'callType', 'tool', 'decision', 'signals', 'inputTokens', 'outputTokens', 'cachedTokens', 'cost', 'contextId']
    const rows = results.map(e => [
      e.timestamp, e.agentId, e.frameworkType || '', e.provider || '', e.callType || 'tool', e.tool, e.decision,
      (e.signals || []).map(s => s.name).join(';'),
      String(e.inputTokens || 0), String(e.outputTokens || 0), String(e.cachedTokens || 0), String(e.cost || 0),
      e.contextId || '',
    ])
    const csv = [headers.join(','), ...rows.map(r => r.map(v => `"${v}"`).join(','))].join('\n')
    const blob = new Blob([csv], { type: 'text/csv' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `audit-consolidated-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }, [results])

  return (
    <div className="flex flex-col h-full min-h-0">
      {/* Search bar with consolidation filters */}
      <div className="shrink-0 px-3.5 py-2.5 border-b border-border flex gap-2 flex-wrap items-center">
        <Input className="h-8 w-[120px] text-xs" placeholder="Agent" value={agent}
          onChange={e => setAgent(e.target.value)} />
        {toolFilter && (
          <div className="h-8 flex items-center gap-1 px-2 rounded-md border border-border bg-muted/30 text-xs">
            <span className="text-muted-foreground">Tool:</span>
            <span className="font-mono text-foreground">{toolFilter}</span>
            <button onClick={() => setToolFilter('')} className="ml-1 text-muted-foreground hover:text-foreground">×</button>
          </div>
        )}

        <Select value={framework || '__all__'} onValueChange={v => setFramework(v === '__all__' ? '' : v)}>
          <SelectTrigger className="h-8 w-auto min-w-[120px] text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">All frameworks</SelectItem>
            {KnownFrameworks.map(f => (
              <SelectItem key={f.value} value={f.value}>{f.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Select value={provider || '__all__'} onValueChange={v => setProvider(v === '__all__' ? '' : v)}>
          <SelectTrigger className="h-8 w-auto min-w-[110px] text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">All providers</SelectItem>
            {KnownProviders.map(p => (
              <SelectItem key={p.value} value={p.value}>{p.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>

        <Select value={callType || '__all__'} onValueChange={v => setCallType(v === '__all__' ? '' : v)}>
          <SelectTrigger className="h-8 w-auto min-w-[110px] text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">All types</SelectItem>
            <SelectItem value="tool">Tool</SelectItem>
            <SelectItem value="model">Model</SelectItem>
          </SelectContent>
        </Select>

        <Input className="h-8 w-[120px] text-xs" placeholder="Signal" value={signal}
          onChange={e => setSignal(e.target.value)} />

        <Select value={range} onValueChange={v => setRange(v as TimeRange)}>
          <SelectTrigger className="h-8 w-auto min-w-[110px] text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="1h">Last 1h</SelectItem>
            <SelectItem value="6h">Last 6h</SelectItem>
            <SelectItem value="24h">Last 24h</SelectItem>
            <SelectItem value="7d">Last 7d</SelectItem>
            <SelectItem value="30d">Last 30d</SelectItem>
          </SelectContent>
        </Select>

        <Button size="sm" onClick={runSearch} disabled={loading} className="gap-1">
          <Search size={12} />
          {loading ? 'Searching...' : 'Search'}
        </Button>

        {results !== null && (
          <span className="text-[13px] text-muted-foreground">
            {results.length} entries
            {viewMode === 'grouped' && groups.length > 0 && ` · ${groups.length} turns`}
          </span>
        )}

        {results && results.length > 0 && (
          <>
            <div className="flex-1" />
            {/* View mode toggle */}
            <div className="flex items-center border border-border rounded-md overflow-hidden">
              <button
                onClick={() => setViewMode('grouped')}
                className={`flex items-center gap-1 px-2 py-1 text-[11px] cursor-pointer ${viewMode === 'grouped' ? 'bg-muted text-foreground font-medium' : 'text-muted-foreground hover:text-foreground'}`}
                title="Grouped view"
              >
                <Layers size={12} />
                Grouped
              </button>
              <button
                onClick={() => setViewMode('flat')}
                className={`flex items-center gap-1 px-2 py-1 text-[11px] cursor-pointer border-l border-border ${viewMode === 'flat' ? 'bg-muted text-foreground font-medium' : 'text-muted-foreground hover:text-foreground'}`}
                title="Flat table view"
              >
                <List size={12} />
                Flat
              </button>
            </div>
            <Button variant="outline" size="sm" onClick={exportCSV} className="gap-1">
              <Download size={12} />
              Export
            </Button>
          </>
        )}
      </div>

      {/* Stats bar */}
      {results !== null && results.length > 0 && (() => {
        const frameworks: Record<string, number> = {}
        const providers: Record<string, number> = {}
        const callTypes: Record<string, number> = {}
        let totalTokens = 0
        let totalCost = 0
        for (const e of results) {
          frameworks[e.frameworkType || 'unknown'] = (frameworks[e.frameworkType || 'unknown'] || 0) + 1
          if (e.provider) providers[e.provider] = (providers[e.provider] || 0) + 1
          callTypes[e.callType || 'tool'] = (callTypes[e.callType || 'tool'] || 0) + 1
          totalTokens += (e.inputTokens || 0) + (e.outputTokens || 0) + (e.cachedTokens || 0)
          totalCost += e.cost || 0
        }
        return (
          <div className="shrink-0 px-3.5 py-2 border-b border-border text-[13px] text-muted-foreground flex gap-3 items-center flex-wrap">
            <span className="font-semibold text-xs px-2 py-0.5 rounded border border-border text-foreground">
              Showing {results.length}
            </span>
            <span className="flex gap-1.5 items-center">
              Frameworks:
              {Object.entries(frameworks).map(([f, c]) => (
                <span key={f} className="text-xs px-1.5 py-0.5 rounded font-medium bg-background border border-border">
                  {f}({c})
                </span>
              ))}
            </span>
            {Object.keys(providers).length > 0 && (
              <span className="flex gap-1.5 items-center">
                Providers:
                {Object.entries(providers).map(([p, c]) => (
                  <span key={p} className="text-xs px-1.5 py-0.5 rounded font-medium bg-background border border-border">
                    {p}({c})
                  </span>
                ))}
              </span>
            )}
            <span className="flex gap-1.5 items-center">
              Types:
              {Object.entries(callTypes).map(([t, c]) => (
                <span key={t} className="text-xs px-1.5 py-0.5 rounded font-medium bg-background border border-border">
                  {t}({c})
                </span>
              ))}
            </span>
            {totalTokens > 0 && <span>Total tokens: <strong className="text-foreground">{totalTokens >= 1_000_000 ? `${(totalTokens / 1_000_000).toFixed(1)}M` : totalTokens >= 1_000 ? `${(totalTokens / 1_000).toFixed(1)}K` : totalTokens}</strong></span>}
            {totalCost > 0 && <span>Total cost: <strong className="text-foreground">${totalCost.toFixed(4)}</strong></span>}
          </div>
        )
      })()}

      {/* Error */}
      {error && (
        <div className="px-3.5 py-2.5 text-[13px] border-b border-border" style={{ color: 'var(--red)' }}>
          {error}
        </div>
      )}

      {/* Results */}
      <div className="flex-1 min-h-0 flex flex-col">
        {results === null ? (
          <div className="p-5">
            <div className="text-center py-8 px-5 border border-dashed border-border rounded-md w-full text-[13px] text-muted-foreground">
              Use the search bar above to query consolidated audit history
            </div>
          </div>
        ) : results.length === 0 ? (
          <div className="p-5">
            <div className="text-center py-8 px-5 border border-dashed border-border rounded-md w-full text-[13px] text-muted-foreground">
              No results found
            </div>
          </div>
        ) : viewMode === 'grouped' ? (
          <AuditGroupedView groups={groups} cursor={cursor} onLoadMore={loadNext} loading={loading} />
        ) : (
          <>
            <div className="flex-1 min-h-0 overflow-auto">
              <SortableTableHeader
                columns={AUDIT_COLS}
                template={AUDIT_TEMPLATE}
                sortCol="timestamp"
                sortAsc={false}
                onSort={() => {}}
                align={[undefined, undefined, undefined, undefined, undefined, undefined, undefined, 'right', 'right']}
                borderTop={false}
              />
              {[...results].sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime()).map(e => (
                <ConsolidatedAuditRow key={e.requestId} entry={e} />
              ))}
            </div>
            {cursor && (
              <div className="shrink-0 px-3.5 py-2 border-t border-border">
                <Button size="sm" onClick={loadNext} disabled={loading} className="gap-1" variant="outline">
                  <ChevronRight size={12} />
                  Load more
                </Button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  )
}

function ConsolidatedAuditRow({ entry }: { entry: Entry }) {
  const decColors: Record<string, string> = {
    allow: 'var(--green)', block: 'var(--red)', rate_limited: 'var(--amber)',
    pending_approval: 'var(--purple)', pending_consent: 'var(--purple)',
  }
  const dc = decColors[entry.decision] || 'var(--muted)'

  const time = (() => {
    try {
      return new Date(entry.timestamp).toLocaleTimeString([], {
        hour: '2-digit', minute: '2-digit', second: '2-digit',
      })
    } catch { return entry.timestamp }
  })()

  const shortContextId = entry.contextId ? entry.contextId.slice(-8) : '—'
  const tokens = (entry.inputTokens || 0) + (entry.outputTokens || 0) + (entry.cachedTokens || 0)
  const cost = entry.cost ? `$${entry.cost.toFixed(4)}` : '—'

  return (
    <TableRow template={AUDIT_TEMPLATE}>
      <CellSecondary className="font-mono text-xs">{time}</CellSecondary>
      <CellPrimary className="text-xs">{entry.agentId}</CellPrimary>
      <CellSecondary className="text-xs">{entry.frameworkType || 'unknown'}</CellSecondary>
      <CellSecondary className="text-xs">{entry.provider || '—'}</CellSecondary>
      <CellSecondary className="text-xs">{entry.callType || 'tool'}</CellSecondary>
      <CellPrimary className="font-mono text-xs">{entry.tool}{entry.model && ` (${entry.model})`}</CellPrimary>
      <span>
        <span className="text-xs px-1.5 py-0.5 rounded font-medium"
          style={{ background: `color-mix(in srgb, ${dc} 15%, transparent)`, color: dc }}>
          {entry.decision}
        </span>
      </span>
      <div className="text-xs flex flex-wrap gap-1">
        {(entry.signals || []).map((sig, i) => (
          <span key={i} className="px-1 py-0.5 rounded text-[10px] bg-background border border-border text-muted-foreground">
            {sig.name}
          </span>
        ))}
        {!entry.signals?.length && <span className="text-muted-foreground">—</span>}
      </div>
      <CellSecondary className="font-mono text-xs text-right">{tokens > 0 ? (tokens >= 1_000_000 ? `${(tokens / 1_000_000).toFixed(1)}M` : tokens >= 1_000 ? `${(tokens / 1_000).toFixed(1)}K` : tokens) : '—'}</CellSecondary>
      <CellSecondary className="font-mono text-xs text-right">{cost}</CellSecondary>
      <div title={entry.contextId} className="font-mono text-xs text-muted-foreground truncate">{shortContextId}</div>
    </TableRow>
  )
}
