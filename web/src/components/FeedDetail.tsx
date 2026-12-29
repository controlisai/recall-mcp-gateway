import { useState, useEffect } from 'react'
import type { Entry } from '@/lib/types'
import { shouldShowSignals, getCallLabel } from '@/lib/audit-grouping'
import { Button } from '@/components/ui/button'
import { fetchCallDiff, type CallDiff } from '@/lib/api'

// Client-side PII redaction matching vanilla dashboard behavior
function redactPII(text: string): string {
  return text
    .replace(/[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/g, '***@***.***')
    .replace(/"([A-Z][a-z]+ [A-Z][a-z]+)"/g, '"*** ***"')
    .replace(/\(?\d{3}\)?[-.\s]?\d{3}[-.\s]?\d{4}/g, '***-***-****')
    .replace(/\d{3}-\d{2}-\d{4}/g, '***-**-****')
}

function Section({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="mb-2">
      <div className="text-xs font-semibold text-foreground mb-1">{label}</div>
      <div className="text-xs font-mono text-foreground whitespace-pre-wrap break-all leading-relaxed">{children}</div>
    </div>
  )
}

function formatArgs(args: Record<string, unknown>, redact?: boolean): React.ReactNode {
  return Object.entries(args).map(([k, v]) => {
    const raw = typeof v === 'string' ? v : JSON.stringify(v)
    const display = redact ? redactPII(raw) : raw
    return (
      <div key={k}>
        <span style={{ color: 'var(--accent)' }}>{k}</span>
        <span className="text-muted-foreground">: </span>
        <span className="text-muted-foreground/70">{display}</span>
      </div>
    )
  })
}

function navigateToRule(tool: string, server: string, action: string, agent: string) {
  sessionStorage.setItem('prefillRule', JSON.stringify({ tool, server, action, agent }))
  window.location.hash = 'rules'
}

function ArgDiffSection({ agentId, tool }: { agentId: string; tool: string }) {
  const [diff, setDiff] = useState<CallDiff | null>(null)
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    if (!agentId || !tool) return
    let stale = false
    fetchCallDiff(agentId, tool)
      .then(d => { if (!stale) { setDiff(d); setLoaded(true) } })
      .catch(() => { if (!stale) setLoaded(true) })
    return () => { stale = true }
  }, [agentId, tool])

  if (!loaded || !diff?.diff) return null

  const { added, removed, changed } = diff.diff
  const hasChanges = (added && Object.keys(added).length > 0) ||
    (removed && Object.keys(removed).length > 0) ||
    (changed && Object.keys(changed).length > 0)

  if (!hasChanges) return null

  return (
    <Section label="Argument Diff (from previous call)">
      <div className="p-2 rounded bg-muted/30 border border-border text-xs font-mono">
        {changed && Object.entries(changed).map(([k, v]) => (
          <div key={k} className="mb-0.5">
            <span style={{ color: 'var(--accent)' }}>{k}</span>
            <span className="text-muted-foreground">: </span>
            <span style={{ color: 'var(--red)', textDecoration: 'line-through' }}>{String(v.before)}</span>
            <span className="text-muted-foreground"> → </span>
            <span style={{ color: 'var(--green)' }}>{String(v.after)}</span>
          </div>
        ))}
        {added && Object.entries(added).map(([k, v]) => (
          <div key={k} className="mb-0.5">
            <span style={{ color: 'var(--green)' }}>+ {k}: {String(v)}</span>
          </div>
        ))}
        {removed && Object.entries(removed).map(([k, v]) => (
          <div key={k} className="mb-0.5">
            <span style={{ color: 'var(--red)' }}>- {k}: {String(v)}</span>
          </div>
        ))}
      </div>
    </Section>
  )
}

export function FeedDetail({ entry, showSensitive }: { entry: Entry; showSensitive?: boolean }) {
  const isModel = entry.callType === 'model'
  const args = entry.arguments as Record<string, number | string | boolean | null | undefined> | undefined
  const hasTokens = isModel && args && (args.input_tokens != null || args.output_tokens != null)
  const outboundModel = isModel && args?.outbound_model ? String(args.outbound_model) : ''

  return (
    <div
      onClick={e => e.stopPropagation()}
      className="mt-1.5 p-3 rounded-md border border-border"
    >
      {/* Token Usage — model calls only */}
      {hasTokens && args && (
        <Section label="Usage">
          <div className="flex items-center gap-4 text-xs font-mono">
            {args.input_tokens != null && (
              <span><span className="text-muted-foreground">Input:</span> {Number(args.input_tokens).toLocaleString()} tokens</span>
            )}
            {args.output_tokens != null && (
              <span><span className="text-muted-foreground">Output:</span> {Number(args.output_tokens).toLocaleString()} tokens</span>
            )}
            {args.cached_tokens != null && Number(args.cached_tokens) > 0 && (
              <span><span className="text-muted-foreground">Cached:</span> {Number(args.cached_tokens).toLocaleString()} tokens</span>
            )}
            {entry.costPerCall != null && entry.costPerCall > 0 && (
              <span><span className="text-muted-foreground">Cost:</span> ${entry.costPerCall.toFixed(6)}</span>
            )}
          </div>
        </Section>
      )}

      {/* Deployment name — model calls only, when outbound differs from canonical */}
      {outboundModel && (
        <div className="mb-2 text-xs">
          <span className="text-muted-foreground">Deployment: </span>
          <span className="font-mono text-muted-foreground/70">{outboundModel}</span>
        </div>
      )}

      {/* Prompt preview — model calls only */}
      {isModel && args?.prompt_preview && (
        <Section label="Prompt">
          <div className="text-xs font-mono bg-muted/30 border border-border rounded px-3 py-2 whitespace-pre-wrap break-words">
            {showSensitive ? String(args.prompt_preview) : redactPII(String(args.prompt_preview))}
            {String(args.prompt_preview).endsWith('…') && (
              <span className="text-muted-foreground"> [truncated]</span>
            )}
          </div>
        </Section>
      )}

      {/* Response preview — model calls only */}
      {isModel && args?.response_preview && (
        <Section label="Response">
          <div className="text-xs font-mono bg-muted/30 border border-border rounded px-3 py-2 whitespace-pre-wrap break-words">
            {showSensitive ? String(args.response_preview) : redactPII(String(args.response_preview))}
            {String(args.response_preview).endsWith('…') && (
              <span className="text-muted-foreground"> [truncated]</span>
            )}
          </div>
        </Section>
      )}

      {/* Arguments — skip token fields and preview fields for model calls (shown above) */}
      {entry.arguments && Object.keys(entry.arguments).length > 0 && (() => {
        const tokenKeys = new Set(['input_tokens', 'output_tokens', 'cached_tokens', 'outbound_model', 'prompt_preview', 'response_preview'])
        const filteredArgs = entry.callType === 'model'
          ? Object.fromEntries(Object.entries(entry.arguments).filter(([k]) => !tokenKeys.has(k)))
          : entry.arguments
        return Object.keys(filteredArgs).length > 0 ? (
          <Section label="Arguments">
            {formatArgs(filteredArgs, !showSensitive)}
          </Section>
        ) : null
      })()}

      {/* Argument diff from previous call (C5) */}
      {!isModel && entry.tool && entry.agentId && (
        <ArgDiffSection agentId={entry.agentId} tool={entry.tool} />
      )}

      {/* Result preview */}
      {entry.result_preview && (
        <Section label="Result Preview">
          <div className="p-2 rounded bg-muted/30 border border-border">
            {(() => {
              const raw = entry.result_preview.length > 500
                ? entry.result_preview.slice(0, 500) + '...'
                : entry.result_preview
              return showSensitive ? raw : redactPII(raw)
            })()}
          </div>
        </Section>
      )}

      {/* Error */}
      {entry.isError && entry.errorMessage && (
        <Section label="Error">
          <span style={{ color: 'var(--red)' }}>{entry.errorMessage}</span>
          {entry.errorCategory && (
            <span className="text-muted-foreground ml-2">
              [{entry.errorCategory}]
            </span>
          )}
        </Section>
      )}

      {/* Metadata line */}
      <div className="text-[11px] font-mono text-muted-foreground mb-2">
        ID: {entry.requestId}
        {entry.mode && <> · Mode: {entry.mode}</>}
        {entry.identitySource && <> · Identity: {entry.identitySource}</>}
        {entry.protocolEra && <> · Era: {entry.protocolEra}</>}
        {entry.traceId && <> · Trace: {entry.traceId.slice(0, 16)}</>}
        {entry.callType === 'model' && <> · Role: {getCallLabel(entry)}</>}
        {entry.contextId && <> · Context: {entry.contextId.slice(-8)}</>}
      </div>

      {/* Governance section */}
      <Section label="Governance">
        {entry.mode === 'auth' && entry.decisionReason ? (
          <div>
            <span style={{ color: 'var(--red)' }}>●</span>{' '}
            {entry.decisionReason}
          </div>
        ) : entry.matchedRule ? (
          <div>
            <span style={{ color: 'var(--green)' }}>●</span>{' '}
            Rule matched: {entry.matchedRule}
            {entry.matchedRuleIndex >= 0 && ` (#${entry.matchedRuleIndex})`}
            {entry.decisionReason && (
              <div className="text-muted-foreground mt-0.5">
                {entry.decisionReason}
              </div>
            )}
          </div>
        ) : (
          <div>
            <span className="text-muted-foreground">○</span>{' '}
            No rule matched — default {entry.decision || 'allow'}
          </div>
        )}
      </Section>

      {/* Signal details — scoped to current user message only */}
      {entry.signals && entry.signals.length > 0 && (
        shouldShowSignals(entry) ? (
          <Section label="Signals">
            {entry.signals.map((s, i) => (
              <div key={i} className="mb-0.5">
                <span style={{ color: s.severity === 'critical' ? 'var(--red)' : 'var(--amber)' }}>
                  {s.name}
                </span>
                <span className="text-muted-foreground"> [{s.severity}] </span>
                <span className="text-muted-foreground/70">{s.message}</span>
              </div>
            ))}
          </Section>
        ) : (
          <Section label="Signals">
            <div className="text-muted-foreground italic text-[11px]">
              {entry.signals.length} signal(s) suppressed — from prior conversation turns.
              {entry.isSystemCall && ' This is an internal/system call.'}
              {entry.retrySequence != null && entry.retrySequence > 0 && ` This is retry #${entry.retrySequence}.`}
            </div>
          </Section>
        )
      )}

      {/* Action buttons */}
      {entry.agentId !== 'system' && (
        <div className="flex gap-2 mt-1">
          <Button variant="outline" size="sm"
            className="text-xs" style={{ color: 'var(--red)', borderColor: 'var(--red)' }}
            onClick={() => navigateToRule(entry.tool, entry.server, 'block', entry.agentId)}>
            Add block rule
          </Button>
          <Button variant="outline" size="sm" className="text-xs"
            onClick={() => navigateToRule(entry.tool, entry.server, 'require_approval', entry.agentId)}>
            Add approval rule
          </Button>
          <Button variant="outline" size="sm" className="text-xs"
            onClick={() => navigateToRule(entry.tool, entry.server, 'rate_limit', entry.agentId)}>
            Add rate limit
          </Button>
        </div>
      )}
    </div>
  )
}
