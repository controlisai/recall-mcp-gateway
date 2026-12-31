import { useMemo, useState, useEffect, memo } from 'react'
import { useFeedStore } from '@/stores/feed-store'
import { useGatewayStore } from '@/stores/gateway-store'
import { FeedRow } from './FeedRow'
import { FeedFilters, type FeedFilterState } from './FeedFilters'
import { OnboardingChecklist } from './OnboardingChecklist'
import type { Entry } from '@/lib/types'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Fira Code', monospace"

interface FlowGroup {
  id: string
  agent: string
  entries: Entry[]
  contextId?: string    // set when group formed by contextId
  turnLabel?: string    // "Turn: {truncated prompt}" for contextId groups
  sessionId?: string    // session bucket this group belongs to
}

function isSystemEntry(e: Entry): boolean {
  return e.agentId === 'system' || e.tool === '(server-lifecycle)'
}

function buildFlowGroups(entries: Entry[]): FlowGroup[] {
  // Step 1: Group entries by effective session.
  // Use real session IDs when available, but collapse "agent:X" fallback entries
  // into the same bucket as real-session entries from the same agent.
  // This prevents tool calls (no session header) from being separated from
  // LLM calls (with session header) for the same agent.
  const agentToSession = new Map<string, string>() // agentId → best real sessionId
  for (const e of entries) {
    if (e.sessionId && !e.sessionId.startsWith('agent:')) {
      agentToSession.set(e.agentId, e.sessionId) // real session wins
    }
  }
  const sessionBuckets = new Map<string, Entry[]>()
  for (const e of entries) {
    // If this entry has a fallback sessionId ("agent:X"), check if the same agent
    // has a real session elsewhere — use that for grouping
    let key = e.sessionId || `agent:${e.agentId}`
    if (key.startsWith('agent:') && agentToSession.has(e.agentId)) {
      key = agentToSession.get(e.agentId)!
    }
    const bucket = sessionBuckets.get(key)
    if (bucket) bucket.push(e)
    else sessionBuckets.set(key, [e])
  }

  const groups: FlowGroup[] = []

  // Step 2: Within each session, build sub-groups
  for (const [sessionKey, sessionEntries] of sessionBuckets) {
    // Sort session entries by timestamp (oldest first)
    sessionEntries.sort((a, b) => a.timestamp.localeCompare(b.timestamp))

    // Sub-group by contextId for entries that have it (LLM turns)
    const contextGroups = new Map<string, Entry[]>()
    const noContext: Entry[] = []

    for (const e of sessionEntries) {
      if (e.contextId) {
        const bucket = contextGroups.get(e.contextId)
        if (bucket) bucket.push(e)
        else contextGroups.set(e.contextId, [e])
      } else {
        noContext.push(e)
      }
    }

    // Build contextId-based turn groups
    for (const [ctxId, bucket] of contextGroups) {
      const primary = bucket.find(e => !e.isSystemCall && (e.retrySequence == null || e.retrySequence === 0)) || bucket[0]
      const preview = primary.promptPreview
      const turnLabel = preview
        ? (preview.length > 50 ? preview.slice(0, 50) + '...' : preview)
        : `Turn ${ctxId.slice(-8)}`
      groups.push({
        id: `ctx-${ctxId}`,
        agent: primary.agentId,
        entries: bucket,
        contextId: ctxId,
        turnLabel,
        sessionId: sessionKey,
      })
    }

    // Merge tool calls (no contextId) into nearest preceding turn from same session,
    // or create standalone flow groups
    const sessionTurnGroups = groups.filter(g => g.sessionId === sessionKey && g.contextId)
    let currentTurnGroup: FlowGroup | null = null

    for (const e of noContext) {
      const eTime = new Date(e.timestamp).getTime()

      // Find the nearest preceding turn group within 30 seconds
      let merged = false
      for (let i = sessionTurnGroups.length - 1; i >= 0; i--) {
        const tg = sessionTurnGroups[i]
        const tgLatest = new Date(tg.entries[tg.entries.length - 1].timestamp).getTime()
        if (eTime >= tgLatest && eTime - tgLatest < 30000) {
          tg.entries.push(e)
          merged = true
          break
        }
      }

      if (!merged) {
        // Group with other nearby tool calls from same session within 10 seconds
        if (
          currentTurnGroup &&
          currentTurnGroup.sessionId === sessionKey &&
          !currentTurnGroup.contextId
        ) {
          const lastTs = new Date(currentTurnGroup.entries[currentTurnGroup.entries.length - 1].timestamp).getTime()
          if (Math.abs(eTime - lastTs) < 10000) {
            currentTurnGroup.entries.push(e)
            continue
          }
        }
        currentTurnGroup = {
          id: `flow-${groups.length}`,
          agent: e.agentId,
          entries: [e],
          sessionId: sessionKey,
        }
        groups.push(currentTurnGroup)
      }
    }
  }

  // Step 3: Sort groups by newest entry timestamp (most recently active group first)
  const newestTs = (g: FlowGroup) => {
    let max = g.entries[0]?.timestamp || ''
    for (const e of g.entries) {
      if (e.timestamp > max) max = e.timestamp
    }
    return max
  }
  groups.sort((a, b) => newestTs(b).localeCompare(newestTs(a)))

  return groups
}

function applyFilters(entries: Entry[], filters: FeedFilterState): Entry[] {
  return entries.filter(e => {
    if (!filters.showSystem && isSystemEntry(e)) return false
    if (!filters.showToolsList && e.tool === 'tools/list') return false
    if (!filters.showModelInfrastructure && e.callType === 'model') {
      // Hide model infrastructure calls (count_tokens, model discovery, etc)
      // These are model calls with no prompt and no response preview
      const args = e.arguments || {}
      const hasPrompt = typeof args.prompt_preview === 'string' && args.prompt_preview.length > 0
      const hasResponse = typeof args.response_preview === 'string' && args.response_preview.length > 0
      if (!hasPrompt && !hasResponse) return false
    }
    if (filters.search && !e.tool.toLowerCase().includes(filters.search.toLowerCase())) return false
    if (filters.server && e.server !== filters.server) return false
    if (filters.agent && e.agentId !== filters.agent) return false
    if (filters.callType) {
      const entryType = e.callType || 'tool'
      if (entryType !== filters.callType) return false
    }
    if (filters.blocked && e.decision !== 'block' && e.decision !== 'rate_limited') return false
    if (filters.signals && (!e.signals || e.signals.length === 0)) return false
    if (filters.errors && !e.isError) return false
    return true
  })
}

const defaultFilters: FeedFilterState = {
  search: '', server: '', agent: '', callType: '',
  blocked: false, signals: false, errors: false,
  showSystem: false, showToolsList: false, showModelInfrastructure: false, showSensitive: false,
}

interface FeedListProps {
  searchOverride?: string | null
  onAgentClick?: (agentId: string) => void
}

export function FeedList({ searchOverride, onAgentClick }: FeedListProps) {
  const entries = useFeedStore(s => s.entries)
  const tools = useGatewayStore(s => s.tools)
  const [filters, setFilters] = useState<FeedFilterState>(defaultFilters)

  // Apply external search override (e.g. from Top Tools click)
  useEffect(() => {
    if (searchOverride != null) {
      setFilters(f => ({ ...f, search: searchOverride }))
    }
  }, [searchOverride])

  const toolCategories = useMemo(() => {
    const m = new Map<string, string>()
    for (const t of tools) m.set(t.name, t.category)
    return m
  }, [tools])

  const filtered = useMemo(
    () => applyFilters(entries, filters),
    [entries, filters]
  )

  const flowGroups = useMemo(() => buildFlowGroups(filtered), [filtered])

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <FeedFilters filters={filters} onChange={setFilters} />
      <div style={{ flex: 1, minHeight: 0 }}>
        {flowGroups.length === 0 ? (
          <EmptyFeed hasFilters={
            filters.search !== '' || filters.server !== '' || filters.agent !== '' ||
            filters.callType !== '' || filters.blocked || filters.signals || filters.errors ||
            filters.showSystem || filters.showToolsList || filters.showModelInfrastructure
          } />
        ) : (
          <SimpleFeedList
            flowGroups={flowGroups}
            toolCategories={toolCategories}
            showSensitive={filters.showSensitive}
            onAgentClick={onAgentClick}
          />
        )}
      </div>
    </div>
  )
}

const SimpleFeedList = memo(function SimpleFeedList({
  flowGroups,
  toolCategories,
  showSensitive,
  onAgentClick,
}: {
  flowGroups: FlowGroup[]
  toolCategories: Map<string, string>
  showSensitive: boolean
  onAgentClick?: (agentId: string) => void
}) {
  const uniqueSessions = new Set(flowGroups.map(g => g.sessionId).filter(Boolean))
  const showSessionHeaders = uniqueSessions.size > 1

  let prevSessionId: string | undefined = undefined

  return (
    <div style={{ height: '100%', overflow: 'auto' }}>
      {flowGroups.map(group => {
        const showHeader = showSessionHeaders && group.sessionId !== prevSessionId
        prevSessionId = group.sessionId
        return (
          <div key={group.id}>
            {showHeader && group.sessionId && (
              <div style={{
                fontSize: '11px',
                color: 'var(--muted)',
                padding: '6px 16px',
                background: 'rgba(255,255,255,0.02)',
                borderBottom: '1px solid var(--border)',
                fontWeight: 500,
                fontFamily: MONO,
              }}>
                Session: {group.agent} ({group.sessionId.slice(-8)})
              </div>
            )}
            {group.entries.length === 1 ? (
              <FeedRow
                entry={group.entries[0]}
                category={toolCategories.get(group.entries[0].tool)}
                showSensitive={showSensitive}
                onAgentClick={onAgentClick}
              />
            ) : (
              <FlowGroupRow
                group={group}
                toolCategories={toolCategories}
                showSensitive={showSensitive}
                onAgentClick={onAgentClick}
              />
            )}
          </div>
        )
      })}
    </div>
  )
})

function FlowGroupRow({
  group,
  toolCategories,
  showSensitive,
  onAgentClick,
}: {
  group: FlowGroup
  toolCategories: Map<string, string>
  showSensitive: boolean
  onAgentClick?: (agentId: string) => void
}) {
  const [expanded, setExpanded] = useState(false)
  const hasErrors = group.entries.some(e => e.isError || e.decision === 'block')
  const totalLatency = group.entries.reduce((sum, e) => sum + (e.latencyMs || 0), 0)
  const toolChain = group.entries.map(e => e.tool).join(' → ')

  return (
    <div>
      {/* Flow header */}
      <div
        onClick={() => setExpanded(!expanded)}
        style={{
          position: 'relative',
          display: 'grid', gridTemplateColumns: '10px 1fr auto',
          gap: '8px', alignItems: 'center',
          padding: '6px 12px',
          borderBottom: '1px solid var(--border)',
          cursor: 'pointer', transition: 'background 0.1s',
        }}
        onMouseEnter={e => { (e.currentTarget as HTMLDivElement).style.background = 'rgba(255,255,255,0.02)' }}
        onMouseLeave={e => { (e.currentTarget as HTMLDivElement).style.background = 'transparent' }}
      >
        {/* Edge bar */}
        <div style={{
          position: 'absolute', left: 0, top: 0, bottom: 0, width: '3px',
          borderRadius: '0 2px 2px 0',
          background: hasErrors ? 'var(--red)' : 'var(--green)',
        }} />

        {/* Expand indicator */}
        <div style={{ fontSize: '10px', color: 'var(--muted)', paddingTop: '1px' }}>
          {expanded ? '▼' : '▶'}
        </div>

        {/* Flow info */}
        <div style={{ minWidth: 0 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
            <span style={{
              fontSize: '11px', fontWeight: 600, color: 'var(--accent)',
              fontFamily: MONO,
            }}>
              {group.contextId
                ? <>Turn: &quot;{group.turnLabel}&quot; <span style={{ fontWeight: 400, color: 'var(--muted)' }}>({group.entries.length} calls)</span></>
                : <>Flow: {group.entries.length} calls</>
              }
            </span>
            <span style={{ fontSize: '12px', color: 'var(--muted)' }}>
              {group.agent}
            </span>
          </div>
          <div style={{
            fontSize: '12px', fontFamily: MONO, color: 'var(--muted)',
            marginTop: '1px', overflow: 'hidden', textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
          }}>
            {toolChain}
          </div>
        </div>

        {/* Latency */}
        <div style={{
          fontSize: '12px', fontFamily: MONO, color: 'var(--text)',
          fontWeight: 500, textAlign: 'right',
        }}>
          {totalLatency > 0 ? `${totalLatency}ms` : ''}
        </div>
      </div>

      {/* Expanded children */}
      {expanded && group.entries.map(entry => (
        <FeedRow
          key={entry.requestId}
          entry={entry}
          category={toolCategories.get(entry.tool)}
          showSensitive={showSensitive}
          isFlowChild
          onAgentClick={onAgentClick}
        />
      ))}
    </div>
  )
}

function EmptyFeed({ hasFilters }: { hasFilters: boolean }) {
  if (!hasFilters) {
    return <OnboardingChecklist />
  }

  return (
    <div style={{ padding: '20px' }}>
      <div style={{
        textAlign: 'center', padding: '32px 20px',
        border: '1px dashed var(--border)', borderRadius: 'var(--radius)',
        width: '100%',
      }}>
        <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1" strokeLinecap="round" style={{ color: 'var(--muted)', opacity: 0.3, display: 'block', margin: '0 auto 10px' }}>
          <polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3" />
        </svg>
        <div style={{ fontSize: '13px', color: 'var(--muted)' }}>
          No calls match your filters
        </div>
      </div>
    </div>
  )
}
