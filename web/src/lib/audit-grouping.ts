import type { Entry } from './types'

export interface TurnGroup {
  contextId: string
  entries: Entry[]
  frameworkType: string
  agentId: string
  model: string
  firstTimestamp: string
  lastTimestamp: string
  totalInputTokens: number
  totalOutputTokens: number
  totalCachedTokens: number
  totalCost: number
  turnLabel: string
  hasSignals: boolean
  worstDecision: string
}

/** Group flat entries by contextId into conversation turn groups. */
export function groupEntriesByTurn(entries: Entry[]): TurnGroup[] {
  const buckets = new Map<string, Entry[]>()

  for (const e of entries) {
    const key = e.contextId || `_ungrouped_${e.requestId}`
    const bucket = buckets.get(key)
    if (bucket) {
      bucket.push(e)
    } else {
      buckets.set(key, [e])
    }
  }

  const groups: TurnGroup[] = []

  for (const [contextId, bucket] of buckets) {
    // Sort by timestamp ascending (earliest first within group)
    bucket.sort((a, b) => a.timestamp.localeCompare(b.timestamp))

    // Find first non-system, non-retry entry for label
    const primaryEntry = bucket.find(
      e => !e.isSystemCall && (e.retrySequence == null || e.retrySequence === 0)
    ) || bucket[0]

    // Derive turn label from prompt preview
    let turnLabel = primaryEntry.promptPreview
      ? primaryEntry.promptPreview.slice(0, 60) + (primaryEntry.promptPreview.length > 60 ? '...' : '')
      : `Turn ${contextId.startsWith('_ungrouped_') ? contextId.slice(11, 19) : contextId.slice(-8)}`

    // Compute aggregates
    let totalInputTokens = 0
    let totalOutputTokens = 0
    let totalCachedTokens = 0
    let totalCost = 0
    let hasSignals = false
    let worstDecision = 'allow'

    for (const e of bucket) {
      totalInputTokens += e.inputTokens || 0
      totalOutputTokens += e.outputTokens || 0
      totalCachedTokens += e.cachedTokens || 0
      totalCost += e.cost || 0
      if (e.signals && e.signals.length > 0) hasSignals = true
      if (e.decision === 'block' || e.decision === 'rate_limited') {
        worstDecision = e.decision
      }
    }

    groups.push({
      contextId,
      entries: bucket,
      frameworkType: primaryEntry.frameworkType || 'unknown',
      agentId: primaryEntry.agentId,
      model: primaryEntry.model || '',
      firstTimestamp: bucket[0].timestamp,
      lastTimestamp: bucket[bucket.length - 1].timestamp,
      totalInputTokens,
      totalOutputTokens,
      totalCachedTokens,
      totalCost,
      turnLabel,
      hasSignals,
      worstDecision,
    })
  }

  // Sort groups by most recent timestamp descending
  groups.sort((a, b) => b.lastTimestamp.localeCompare(a.lastTimestamp))
  return groups
}

/** Determine if signals should be shown for this entry. */
export function shouldShowSignals(entry: Entry): boolean {
  if (entry.isSystemCall === true) return false
  if (entry.retrySequence != null && entry.retrySequence > 0) return false
  return true
}

/** Get display label for a call within a group. */
export function getCallLabel(entry: Entry): string {
  if (entry.isSystemCall) return 'Internal'
  if (entry.retrySequence != null && entry.retrySequence > 0) return `Retry #${entry.retrySequence}`
  return 'User message'
}

/** Format relative time from timestamp string. */
export function formatRelativeTime(ts: string): string {
  try {
    const diff = Date.now() - new Date(ts).getTime()
    if (diff < 60000) return `${Math.floor(diff / 1000)}s ago`
    if (diff < 3600000) return `${Math.floor(diff / 60000)}m ago`
    if (diff < 86400000) return `${Math.floor(diff / 3600000)}h ago`
    return `${Math.floor(diff / 86400000)}d ago`
  } catch {
    return ts
  }
}
