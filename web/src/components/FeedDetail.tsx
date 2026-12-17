import type { Entry } from '@/lib/types'
import { Button } from '@/components/ui/button'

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
      <div className="text-[11px] text-muted-foreground uppercase tracking-wider font-semibold mb-1">{label}</div>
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

export function FeedDetail({ entry, showSensitive }: { entry: Entry; showSensitive?: boolean }) {
  return (
    <div
      onClick={e => e.stopPropagation()}
      className="mt-1.5 p-3 rounded-md border border-border"
    >
      {/* Arguments */}
      {entry.arguments && Object.keys(entry.arguments).length > 0 && (
        <Section label="Arguments">
          {formatArgs(entry.arguments, !showSensitive)}
        </Section>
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

      {/* Signal details */}
      {entry.signals && entry.signals.length > 0 && (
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
