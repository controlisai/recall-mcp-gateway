import { useState, useCallback, useEffect } from 'react'
import { Search, Download } from 'lucide-react'
import { fetchAuditSearch, type AuditSearchParams } from '@/lib/api'
import type { Entry } from '@/lib/types'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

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

export function AuditHistory() {
  const [agent, setAgent] = useState('')
  const [tool, setTool] = useState('')
  const [decision, setDecision] = useState('')
  const [server, setServer] = useState('')
  const [range, setRange] = useState<TimeRange>('24h')
  const [showSystem, setShowSystem] = useState(false)
  const [showToolsList, setShowToolsList] = useState(false)
  const [results, setResults] = useState<Entry[] | null>(null)
  const [sortCol, setSortCol] = useState<string>('timestamp')
  const [sortAsc, setSortAsc] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const runSearch = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const params: AuditSearchParams = {
        from: rangeToISO(range),
        limit: 500,
      }
      if (agent) params.agent = agent
      if (tool) params.tool = tool
      if (decision) params.decision = decision
      if (server) params.server = server

      const resp = await fetchAuditSearch(params)
      let entries = resp.entries || []

      if (!showSystem) {
        entries = entries.filter(e => e.agentId !== 'system' && e.tool !== '(server-lifecycle)')
      }
      if (!showToolsList) {
        entries = entries.filter(e => e.tool !== 'tools/list')
      }

      setResults(entries)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Search failed')
    } finally {
      setLoading(false)
    }
  }, [agent, tool, decision, server, range, showSystem, showToolsList])

  useEffect(() => { runSearch() }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const exportCSV = useCallback(() => {
    if (!results || results.length === 0) return
    const headers = ['timestamp', 'agent', 'tool', 'server', 'decision', 'latencyMs', 'mode', 'signals']
    const rows = results.map(e => [
      e.timestamp, e.agentId, e.tool, e.server, e.decision,
      String(e.latencyMs), e.mode,
      (e.signals || []).map(s => s.name).join(';'),
    ])
    const csv = [headers.join(','), ...rows.map(r => r.map(v => `"${v}"`).join(','))].join('\n')
    const blob = new Blob([csv], { type: 'text/csv' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `audit-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    URL.revokeObjectURL(url)
  }, [results])

  return (
    <div className="flex flex-col h-full min-h-0">
      {/* Search bar */}
      <div className="shrink-0 px-3.5 py-2.5 border-b border-border flex gap-2 flex-wrap items-center">
        <Input className="h-8 w-[140px] text-xs" placeholder="Agent" value={agent}
          onChange={e => setAgent(e.target.value)} />
        <Input className="h-8 w-[140px] text-xs" placeholder="Tool (glob)" value={tool}
          onChange={e => setTool(e.target.value)} />

        <Select value={decision || '__all__'} onValueChange={v => setDecision(v === '__all__' ? '' : v)}>
          <SelectTrigger className="h-8 w-auto min-w-[130px] text-xs">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__all__">All decisions</SelectItem>
            <SelectItem value="allow">allow</SelectItem>
            <SelectItem value="block">block</SelectItem>
            <SelectItem value="rate_limited">rate_limited</SelectItem>
            <SelectItem value="pending_approval">pending_approval</SelectItem>
            <SelectItem value="pending_consent">pending_consent</SelectItem>
          </SelectContent>
        </Select>

        <Input className="h-8 w-[140px] text-xs" placeholder="Server" value={server}
          onChange={e => setServer(e.target.value)} />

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
            {results.length} results
          </span>
        )}

        <label className="flex items-center gap-1 text-xs text-muted-foreground cursor-pointer select-none">
          <input type="checkbox" checked={showSystem} onChange={e => setShowSystem(e.target.checked)} className="accent-primary" />
          System
        </label>
        <label className="flex items-center gap-1 text-xs text-muted-foreground cursor-pointer select-none">
          <input type="checkbox" checked={showToolsList} onChange={e => setShowToolsList(e.target.checked)} className="accent-primary" />
          tools/list
        </label>

        {results && results.length > 0 && (
          <>
            <div className="flex-1" />
            <Button variant="outline" size="sm" onClick={exportCSV} className="gap-1">
              <Download size={12} />
              Export CSV
            </Button>
          </>
        )}
      </div>

      {/* Stats bar */}
      {results !== null && results.length > 0 && (() => {
        const avgLat = results.length > 0
          ? (results.reduce((s, e) => s + (e.latencyMs || 0), 0) / results.length).toFixed(1)
          : '0'
        const decisions: Record<string, number> = {}
        const agents: Record<string, number> = {}
        for (const e of results) {
          decisions[e.decision] = (decisions[e.decision] || 0) + 1
          agents[e.agentId] = (agents[e.agentId] || 0) + 1
        }
        const decColors: Record<string, string> = {
          allow: 'var(--green)', block: 'var(--red)', rate_limited: 'var(--amber)',
          pending_approval: 'var(--purple)', pending_consent: 'var(--purple)',
        }
        return (
          <div className="shrink-0 px-3.5 py-2 border-b border-border text-[13px] text-muted-foreground flex gap-3 items-center flex-wrap">
            <span className="font-semibold text-xs px-2 py-0.5 rounded border border-border text-foreground">
              Total: {results.length}
            </span>
            <span>Avg latency: <strong className="text-foreground">{avgLat} ms</strong></span>
            <span className="flex gap-1.5 items-center">
              Decisions:
              {Object.entries(decisions).map(([d, c]) => (
                <span key={d} className="text-xs px-1.5 py-0.5 rounded font-medium"
                  style={{
                    background: `color-mix(in srgb, ${decColors[d] || 'var(--muted)'} 15%, transparent)`,
                    color: decColors[d] || 'var(--muted)',
                  }}>
                  {d}({c})
                </span>
              ))}
            </span>
            <span>
              Agents: {(() => {
                const sorted = Object.entries(agents).sort((a, b) => (b[1] as number) - (a[1] as number))
                const shown = sorted.slice(0, 5)
                const rest = sorted.length - shown.length
                return shown.map(([a, c]) => `${a} (${c})`).join(', ') + (rest > 0 ? `, +${rest} more` : '')
              })()}
            </span>
          </div>
        )
      })()}

      {/* Error */}
      {error && (
        <div className="px-3.5 py-2.5 text-[13px] border-b border-border" style={{ color: 'var(--red)' }}>
          {error}
        </div>
      )}

      {/* Results table */}
      <div className="flex-1 min-h-0 overflow-auto">
        {results === null ? (
          <div className="p-5">
            <div className="text-center py-8 px-5 border border-dashed border-border rounded-md w-full text-[13px] text-muted-foreground">
              Use the search bar above to query audit history
            </div>
          </div>
        ) : results.length === 0 ? (
          <div className="p-5">
            <div className="text-center py-8 px-5 border border-dashed border-border rounded-md w-full text-[13px] text-muted-foreground">
              No results found
            </div>
          </div>
        ) : (
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr>
                {[
                  { key: 'timestamp', label: 'Time', pl: true },
                  { key: 'agentId', label: 'Agent' },
                  { key: 'userId', label: 'User' },
                  { key: 'tool', label: 'Tool' },
                  { key: 'server', label: 'Server' },
                  { key: 'decision', label: 'Decision' },
                  { key: 'latencyMs', label: 'Latency' },
                  { key: 'isError', label: 'Error', pr: true },
                ].map(col => (
                  <th key={col.key}
                    onClick={() => { setSortAsc(sortCol === col.key ? !sortAsc : false); setSortCol(col.key) }}
                    className={`px-4 py-1.5 text-left text-xs font-semibold text-muted-foreground uppercase tracking-wider bg-card sticky top-0 z-[1] border-b border-border cursor-pointer select-none ${col.pl ? 'pl-10' : ''} ${col.pr ? 'pr-10' : ''}`}
                  >
                    {col.label}
                    {sortCol === col.key && <span className="ml-1 text-[10px]">{sortAsc ? '▲' : '▼'}</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {[...results].sort((a, b) => {
                const key = sortCol as keyof Entry
                const va = a[key], vb = b[key]
                const cmp = typeof va === 'number' && typeof vb === 'number' ? va - vb
                  : String(va ?? '').localeCompare(String(vb ?? ''))
                return sortAsc ? cmp : -cmp
              }).map(e => (
                <AuditRow key={e.requestId} entry={e} />
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  )
}

function AuditRow({ entry }: { entry: Entry }) {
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

  return (
    <tr className="audit-row">
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] pl-10 font-mono text-xs">
        {time}
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] font-medium">
        {entry.agentId}
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] text-muted-foreground">
        {entry.userId || ''}
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] font-mono">
        {entry.tool}
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px]">
        {entry.server}
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px]">
        <span className="text-xs px-1.5 py-0.5 rounded font-medium"
          style={{
            background: `color-mix(in srgb, ${dc} 15%, transparent)`,
            color: dc,
          }}>
          {entry.decision}
        </span>
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] font-mono text-right">
        {entry.latencyMs || 0} ms
      </td>
      <td className="px-4 py-2.5 border-b border-border align-middle whitespace-nowrap overflow-hidden text-ellipsis text-[13px] pr-10 text-xs" style={{ color: 'var(--red)' }}>
        {entry.isError ? (entry.errorMessage || 'error') : ''}
      </td>
    </tr>
  )
}
