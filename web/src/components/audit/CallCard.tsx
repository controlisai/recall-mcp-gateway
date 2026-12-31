import { useState } from 'react'
import type { Entry } from '@/lib/types'
import { getCallLabel, shouldShowSignals, formatRelativeTime } from '@/lib/audit-grouping'

const decColors: Record<string, string> = {
  allow: 'var(--green)',
  block: 'var(--red)',
  rate_limited: 'var(--amber)',
  pending_approval: 'var(--purple)',
  pending_consent: 'var(--purple)',
}

const sevColors: Record<string, string> = {
  critical: 'var(--red)',
  high: 'var(--red)',
  warning: 'var(--amber)',
  info: 'var(--accent)',
}

interface CallCardProps {
  entry: Entry
  index: number
  totalInGroup: number
}

export function CallCard({ entry, index, totalInGroup }: CallCardProps) {
  const [previewExpanded, setPreviewExpanded] = useState(false)
  const callLabel = getCallLabel(entry)
  const showSignals = shouldShowSignals(entry)
  const isInternal = entry.isSystemCall || (entry.retrySequence != null && entry.retrySequence > 0)
  const dc = decColors[entry.decision] || 'var(--muted)'
  const tokens = (entry.inputTokens || 0) + (entry.outputTokens || 0)

  const time = (() => {
    try {
      return new Date(entry.timestamp).toLocaleTimeString([], {
        hour: '2-digit', minute: '2-digit', second: '2-digit',
      })
    } catch { return entry.timestamp }
  })()

  return (
    <div
      className="rounded border border-border bg-background p-3 space-y-1.5"
      style={{ opacity: isInternal ? 0.7 : 1 }}
    >
      {/* Header: Call label + time */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <span className="text-xs font-semibold text-foreground">
            {totalInGroup > 1 ? `Call ${index + 1}: ` : ''}{entry.callType === 'model' ? '/v1/messages' : entry.tool}
            {isInternal && <span className="text-muted-foreground font-normal"> (internal)</span>}
          </span>
          <span className="text-[10px] px-1.5 py-0.5 rounded font-medium bg-muted/20 text-muted-foreground">
            {callLabel}
          </span>
        </div>
        <span className="text-[11px] text-muted-foreground font-mono">
          {time} · {formatRelativeTime(entry.timestamp)}
        </span>
      </div>

      {/* Agent + Model */}
      <div className="text-xs text-muted-foreground flex gap-2">
        <span>Agent: <span className="font-mono text-foreground">{entry.agentId}</span></span>
        {entry.model && <span>Model: <span className="font-mono text-foreground">{entry.model}</span></span>}
      </div>

      {/* Decision */}
      <div className="flex items-center gap-1.5">
        <span className="text-xs">Status:</span>
        <span
          className="text-xs px-1.5 py-0.5 rounded font-medium"
          style={{ background: `color-mix(in srgb, ${dc} 15%, transparent)`, color: dc }}
        >
          {entry.decision === 'allow' ? '\u2713' : '\u2717'} {entry.decision}
        </span>
      </div>

      {/* Tokens + Cost */}
      {tokens > 0 && (
        <div className="text-xs text-muted-foreground font-mono">
          {entry.inputTokens || 0} in · {entry.outputTokens || 0} out
          {entry.cachedTokens && entry.cachedTokens > 0 && (
            <> · {entry.cachedTokens >= 1000 ? `${(entry.cachedTokens / 1000).toFixed(1)}K` : entry.cachedTokens} cached</>
          )}
          {entry.cost ? ` · $${entry.cost.toFixed(4)}` : ''}
        </div>
      )}

      {/* Governance */}
      <div className="text-xs text-muted-foreground">
        Governance: {entry.matchedRule
          ? <span className="font-mono">{entry.matchedRule} → {entry.matchedRuleAction || entry.decision}</span>
          : 'No rule matched → default ' + entry.decision
        }
      </div>

      {/* Signals - only on user message, not retries */}
      {showSignals && entry.signals && entry.signals.length > 0 && (
        <div className="flex items-center gap-1 flex-wrap pt-1">
          <span className="text-xs text-muted-foreground">Signals:</span>
          {entry.signals.map((sig, i) => (
            <span
              key={i}
              className="text-[10px] px-1.5 py-0.5 rounded font-medium border"
              style={{
                background: `color-mix(in srgb, ${sevColors[sig.severity] || 'var(--muted)'} 10%, transparent)`,
                color: sevColors[sig.severity] || 'var(--muted)',
                borderColor: `color-mix(in srgb, ${sevColors[sig.severity] || 'var(--muted)'} 25%, transparent)`,
              }}
            >
              {sig.name} [{sig.severity}]
            </span>
          ))}
        </div>
      )}
      {showSignals && (!entry.signals || entry.signals.length === 0) && null}
      {!showSignals && (entry.signals?.length ?? 0) > 0 && (
        <div className="text-[11px] text-muted-foreground italic">
          Signals: (none — no new user message in this call)
        </div>
      )}

      {/* Prompt/Response preview */}
      {(entry.promptPreview || entry.responsePreview) && (
        <div className="pt-1">
          <button
            onClick={() => setPreviewExpanded(!previewExpanded)}
            className="text-[11px] text-muted-foreground hover:text-foreground cursor-pointer"
          >
            {previewExpanded ? '▾ Hide preview' : '▸ Show preview'}
          </button>
          {previewExpanded && (
            <div className="mt-1 space-y-1">
              {entry.promptPreview && (
                <div className="text-[11px]">
                  <span className="text-muted-foreground">Prompt: </span>
                  <span className="font-mono text-foreground">&quot;{entry.promptPreview}&quot;</span>
                </div>
              )}
              {entry.responsePreview && (
                <div className="text-[11px]">
                  <span className="text-muted-foreground">Response: </span>
                  <span className="font-mono text-foreground">&quot;{entry.responsePreview}&quot;</span>
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  )
}
