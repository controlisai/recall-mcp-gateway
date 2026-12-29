import { memo, useState } from 'react'
import { Cpu } from 'lucide-react'
import type { Entry } from '@/lib/types'
import { shouldShowSignals, getCallLabel } from '@/lib/audit-grouping'
import { FeedDetail } from './FeedDetail'
import { Badge } from '@/components/ui/badge'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Fira Code', monospace"

function isModelCall(entry: Entry): boolean {
  return entry.callType === 'model'
}

function formatCost(usd: number): string {
  if (usd >= 1) return `$${usd.toFixed(2)}`
  if (usd >= 0.01) return `$${usd.toFixed(4)}`
  if (usd >= 0.0001) return `$${usd.toFixed(6)}`
  return `$${usd.toPrecision(2)}`
}

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}

function modelArgSummary(entry: Entry): string | null {
  const args = entry.arguments
  if (!args) return null
  const input = args.input_tokens as number | undefined
  const output = args.output_tokens as number | undefined
  if (input == null && output == null) return null
  const parts: string[] = []
  if (input != null) parts.push(`${formatTokens(input)} in`)
  if (output != null) parts.push(`${formatTokens(output)} out`)
  if (entry.costPerCall != null && entry.costPerCall > 0) {
    parts.push(formatCost(entry.costPerCall))
  }
  return parts.join(' · ')
}

function edgeColor(entry: Entry): string {
  if (entry.isError) return 'var(--amber)'
  switch (entry.decision) {
    case 'block': return 'var(--red)'
    case 'rate_limited': return 'var(--amber)'
    case 'pending_approval': case 'pending_consent': return 'var(--purple)'
    default: return 'var(--green)'
  }
}

function dotColor(entry: Entry): string {
  if (entry.isError) return 'var(--amber)'
  switch (entry.decision) {
    case 'block': return 'var(--red)'
    case 'rate_limited': return 'var(--amber)'
    case 'pending_approval': case 'pending_consent': return 'var(--purple)'
    default: return 'var(--green)'
  }
}

// Shorten category labels for compact display (READ not READ_ONLY)
const classLabels: Record<string, string> = {
  read_only: 'READ', READ_ONLY: 'READ',
  destructive: 'DESTR', DESTRUCTIVE: 'DESTR',
  read_write: 'R/W', READ_WRITE: 'R/W',
  critical: 'CRIT', CRITICAL: 'CRIT',
  high: 'HIGH', HIGH: 'HIGH',
  medium: 'MED', MEDIUM: 'MED',
  low: 'LOW', LOW: 'LOW',
}

function categoryBadge(category: string | undefined) {
  if (!category || category === 'unknown') return null
  const lc = category.toLowerCase()
  const colors: Record<string, { bg: string; color: string }> = {
    critical: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)' },
    high: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
    medium: { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
    low: { bg: 'rgba(255,255,255,0.06)', color: 'var(--muted)' },
    read_only: { bg: 'rgba(34,197,94,0.15)', color: 'var(--green)' },
    read_write: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
    destructive: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)' },
  }
  const c = colors[lc] || colors.low
  const label = classLabels[category] || category.toUpperCase()
  return (
    <span style={{
      fontSize: '10px', fontWeight: 600, padding: '1px 5px', borderRadius: '3px',
      background: c.bg, color: c.color, marginLeft: '6px',
      fontFamily: MONO, letterSpacing: '0.02em',
    }}>
      {label}
    </span>
  )
}

function decisionBadge(entry: Entry) {
  if (entry.decision === 'allow' && !entry.isError && !entry.consentPhase) return null
  const label = entry.decision === 'rate_limited' ? 'rate limited' : entry.decision
  const color = entry.decision === 'block' ? 'var(--red)'
    : entry.decision === 'rate_limited' ? 'var(--amber)'
    : entry.decision === 'pending_approval' || entry.decision === 'pending_consent' ? 'var(--purple)'
    : entry.isError ? 'var(--amber)'
    : 'var(--muted)'

  const consentColor = entry.consentPhase === 'granted' ? 'var(--green)'
    : entry.consentPhase === 'denied' ? 'var(--red)'
    : 'var(--purple)'

  return (
    <>
      <span style={{
        fontSize: '10px', fontWeight: 600, padding: '1px 5px', borderRadius: '3px',
        background: `color-mix(in srgb, ${color} 15%, transparent)`,
        color, marginLeft: '6px', textTransform: 'uppercase',
        fontFamily: MONO,
      }}>
        {entry.isError ? 'error' : label}
      </span>
      {entry.consentPhase && (
        <span style={{
          fontSize: '10px', fontWeight: 600, padding: '1px 5px', borderRadius: '3px',
          background: `color-mix(in srgb, ${consentColor} 12%, transparent)`,
          color: consentColor, marginLeft: '3px', textTransform: 'uppercase',
          fontFamily: MONO,
        }}>
          {entry.consentPhase === 'requested' ? '⟶ consent sent' : entry.consentPhase === 'granted' ? '✓ consented' : '✕ declined'}
        </span>
      )}
    </>
  )
}

const safetyRailIcons: Record<string, string> = {
  loop_detection: '🔁',
  repetition_guard: '⟳',
  agentic_depth: '⚡',
  fanout_rate: '📈',
}

function safetyBadges(signals: Entry['signals']) {
  if (!signals) return null
  const safety = signals.filter(s => s.category === 'safety')
  if (safety.length === 0) return null
  return (
    <>
      {safety.map((s, i) => (
        <span key={i} style={{
          fontSize: '10px', fontWeight: 600, padding: '1px 5px', borderRadius: '3px',
          background: 'color-mix(in srgb, var(--amber) 15%, transparent)',
          color: 'var(--amber)', marginLeft: '4px',
        }} title={s.message}>
          {safetyRailIcons[s.name] || '⚠'} {s.name.replace(/_/g, ' ')}
        </span>
      ))}
    </>
  )
}

function callLabelBadge(entry: Entry) {
  if (!entry.callType || entry.callType !== 'model') return null
  const label = getCallLabel(entry)
  if (label === 'User message') return null
  const color = label === 'Internal' ? 'var(--muted)' : 'var(--amber)'
  return (
    <span style={{
      fontSize: '10px', fontWeight: 600, padding: '1px 5px', borderRadius: '3px',
      background: `color-mix(in srgb, ${color} 15%, transparent)`,
      color, marginLeft: '4px', fontFamily: MONO,
    }}>
      {label}
    </span>
  )
}

function eraBadge(era: string | undefined) {
  if (!era) return null
  const color = era === 'modern' ? 'var(--green)' : 'var(--amber)'
  return (
    <span style={{
      fontSize: '10px', fontWeight: 500, padding: '1px 5px', borderRadius: '3px',
      background: `color-mix(in srgb, ${color} 15%, transparent)`, color,
      marginLeft: '6px', fontFamily: MONO,
    }}>
      {era}
    </span>
  )
}

function identityBadge(source: string | undefined) {
  if (!source) return null
  return (
    <span style={{
      fontSize: '10px', fontWeight: 500, padding: '1px 5px', borderRadius: '3px',
      background: 'rgba(255,255,255,0.06)', color: 'var(--muted)',
      marginLeft: '6px', fontFamily: MONO,
    }}>
      {source}
    </span>
  )
}

function SignalChips({ signals }: { signals: Entry['signals'] }) {
  if (!signals || signals.length === 0) return null
  const colorMap: Record<string, { bg: string; color: string }> = {
    pii: { bg: 'rgba(245,158,11,0.10)', color: 'var(--amber)' },
    credential: { bg: 'rgba(239,68,68,0.12)', color: 'var(--red)' },
    destructive: { bg: 'rgba(245,158,11,0.10)', color: 'var(--amber)' },
    sequence: { bg: 'rgba(168,85,247,0.12)', color: 'var(--purple)' },
  }
  const severityColors: Record<string, { bg: string; color: string }> = {
    critical: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)' },
    high: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
    warning: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)' },
    info: { bg: 'rgba(59,130,246,0.1)', color: 'var(--accent)' },
  }
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px', marginTop: '3px' }}>
      {signals.map((s, i) => {
        const c = colorMap[s.category] || severityColors[s.severity] || severityColors.info
        return (
          <span key={i} style={{
            display: 'inline-flex', alignItems: 'center', gap: '3px',
            fontSize: '11px', fontWeight: 500, padding: '1px 6px', borderRadius: '3px',
            fontFamily: MONO, background: c.bg, color: c.color,
          }}>
            {s.name}
          </span>
        )
      })}
    </div>
  )
}

function formatTime(ts: string): string {
  try {
    const d = new Date(ts)
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
  } catch {
    return ts
  }
}

interface FeedRowProps {
  entry: Entry
  category?: string
  isFlowChild?: boolean
  showSensitive?: boolean
  onAgentClick?: (agentId: string) => void
}

function navigateToRule(tool: string, server: string, action: string, agent?: string, isModel?: boolean) {
  sessionStorage.setItem('prefillRule', JSON.stringify({
    tool, server, action, reason: '', agent,
    rule_type: isModel ? 'model' : 'mcp',
  }))
  window.location.hash = 'rules'
}

export const FeedRow = memo(function FeedRow({ entry, category, isFlowChild, showSensitive, onAgentClick }: FeedRowProps) {
  const [expanded, setExpanded] = useState(false)

  const isSystem = entry.agentId === 'system' || entry.tool === '(server-lifecycle)'
  const isModel = isModelCall(entry)
  const modelSummary = isModel ? modelArgSummary(entry) : null

  const argKeys = !isModel && entry.arguments ? Object.keys(entry.arguments) : []
  const argSummary = argKeys.length > 0
    ? argKeys.slice(0, 3).map(k => {
        const v = entry.arguments![k]
        return `${k}: ${typeof v === 'string' ? v : JSON.stringify(v)}`
      }).join(', ') + (argKeys.length > 3 ? ` +${argKeys.length - 3}` : '')
    : null

  return (
    <div
      className={expanded ? '' : 'feed-row-hover'}
      onClick={() => setExpanded(!expanded)}
      style={{
        position: 'relative',
        display: 'grid',
        gridTemplateColumns: '10px 1fr auto',
        gap: '8px',
        alignItems: 'start',
        padding: isFlowChild ? '6px 12px 6px 24px' : '8px 12px',
        borderBottom: '1px solid var(--border)',
        cursor: 'pointer',
        transition: 'background 0.1s',
      }}
      onMouseEnter={e => { (e.currentTarget as HTMLDivElement).style.background = 'rgba(255,255,255,0.02)' }}
      onMouseLeave={e => { (e.currentTarget as HTMLDivElement).style.background = 'transparent' }}
    >
      {/* Edge bar */}
      <div style={{
        position: 'absolute', left: 0, top: 0, bottom: 0, width: '3px',
        borderRadius: '0 2px 2px 0', background: edgeColor(entry),
      }} />

      {/* Status dot */}
      <div style={{ paddingTop: '5px' }}>
        <div style={{
          width: '6px', height: '6px', borderRadius: '50%',
          background: dotColor(entry),
        }} />
      </div>

      {/* Main content */}
      <div style={{ minWidth: 0 }}>
        {/* Tool/Model line */}
        <div style={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: '2px' }}>
          {isModel && <Cpu size={13} className="text-primary mr-1 shrink-0" />}
          <span style={{
            fontSize: '13px', fontWeight: 600, fontFamily: MONO,
            color: isSystem ? 'var(--muted)' : 'var(--text)',
          }}>
            {entry.tool}
          </span>
          {isModel && <Badge variant="secondary" className="ml-1.5 text-[10px] px-1.5 py-0 h-4 font-mono">LLM</Badge>}
          {!isModel && categoryBadge(category)}
          {eraBadge(entry.protocolEra)}
          {identityBadge(entry.identitySource)}
          {decisionBadge(entry)}
          {shouldShowSignals(entry) && safetyBadges(entry.signals)}
          {callLabelBadge(entry)}
        </div>

        {/* Agent / server line */}
        <div style={{
          fontSize: '12px', color: 'var(--muted)', marginTop: '2px',
          display: 'flex', flexWrap: 'wrap', gap: '4px', alignItems: 'center',
        }}>
          <span onClick={e => { e.stopPropagation(); onAgentClick?.(entry.agentId) }}
            style={{ cursor: onAgentClick ? 'pointer' : 'default' }}
            onMouseEnter={e => { if (onAgentClick) (e.currentTarget as HTMLElement).style.color = 'var(--accent)' }}
            onMouseLeave={e => { if (onAgentClick) (e.currentTarget as HTMLElement).style.color = 'var(--muted)' }}
          >{entry.agentId}</span>
          {entry.userId && entry.userId !== entry.agentId && (
            <span style={{ opacity: 0.7 }}>({entry.userId})</span>
          )}
          {entry.actingFor && (
            <span style={{ opacity: 0.7 }}>for {entry.actingFor}</span>
          )}
          <span style={{ color: 'var(--border)' }}>/</span>
          <span style={{ color: 'var(--accent)' }}>{entry.server}</span>
          {entry.orgId && (
            <>
              <span style={{ color: 'var(--border)' }}>/</span>
              <span>{entry.orgId}</span>
            </>
          )}
          {entry.traceId && (
            <span style={{
              fontSize: '10px', fontFamily: MONO, opacity: 0.5,
              marginLeft: '4px',
            }}>
              {entry.traceId.slice(0, 8)}
            </span>
          )}
        </div>

        {/* Model token/cost summary */}
        {modelSummary && (
          <div className="font-mono text-[11px] text-muted-foreground mt-0.5 opacity-80">
            {modelSummary}
          </div>
        )}

        {/* Argument summary (tool calls only) */}
        {argSummary && (
          <div style={{
            fontSize: '11px', color: 'var(--muted)', fontFamily: MONO,
            marginTop: '2px', opacity: 0.7,
          }}>
            {argSummary}
          </div>
        )}

        {/* Error message */}
        {entry.isError && entry.errorMessage && (
          <div style={{
            fontSize: '11px', color: 'var(--red)', marginTop: '2px',
            fontFamily: MONO,
          }}>
            {entry.errorMessage.length > 80
              ? entry.errorMessage.slice(0, 80) + '...'
              : entry.errorMessage}
          </div>
        )}

        {/* Signal chips — scoped to current user message only */}
        {shouldShowSignals(entry) ? (
          <SignalChips signals={entry.signals} />
        ) : entry.signals && entry.signals.length > 0 ? (
          <div style={{
            fontSize: '10px', color: 'var(--muted)', fontStyle: 'italic',
            marginTop: '3px', fontFamily: MONO,
          }}>
            (signals from prior turns)
          </div>
        ) : null}

        {/* Expanded detail */}
        {expanded && <FeedDetail entry={entry} showSensitive={showSensitive} />}
      </div>

      {/* Right column: latency + time */}
      <div style={{ textAlign: 'right', flexShrink: 0 }}>
        <div style={{
          fontSize: '12px', fontFamily: MONO, color: 'var(--text)',
          fontWeight: 500,
        }}>
          {`${entry.latencyMs || 0}ms`}
        </div>
        <div style={{
          fontSize: '11px', fontFamily: MONO, color: 'var(--muted)',
          marginTop: '1px',
        }}>
          {formatTime(entry.timestamp)}
        </div>
        {entry.costPerCall != null && entry.costPerCall > 0 && (
          <div style={{
            fontSize: '10px', fontFamily: MONO, color: 'var(--muted)',
            marginTop: '1px',
          }}>
            {formatCost(entry.costPerCall)}
          </div>
        )}
      </div>

      {/* Hover actions (hidden when detail expanded) */}
      {!expanded && <HoverActions entry={entry} />}
    </div>
  )
})

function HoverActions({ entry }: { entry: Entry }) {
  if (entry.agentId === 'system') return null
  const isModel = isModelCall(entry)

  return (
    <div
      className="feed-hover-actions"
      onClick={e => e.stopPropagation()}
      style={{
        display: 'none', gap: '4px', position: 'absolute', right: '8px', top: '6px',
        background: 'var(--surface)', padding: '2px 4px', borderRadius: '4px',
        border: '1px solid var(--border)',
        boxShadow: '0 2px 8px rgba(0,0,0,0.2)', zIndex: 5,
      }}
    >
      <HoverBtn label="block" danger onClick={() => navigateToRule(entry.tool, entry.server, 'block', entry.agentId, isModel)} />
      <HoverBtn label="rate limit" onClick={() => navigateToRule(entry.tool, entry.server, 'rate_limit', entry.agentId, isModel)} />
      {!isModel && <HoverBtn label="inspect" onClick={() => navigateToRule(entry.tool, entry.server, 'require_approval', entry.agentId, false)} />}
    </div>
  )
}

function HoverBtn({ label, danger, onClick }: { label: string; danger?: boolean; onClick?: () => void }) {
  return (
    <button
      onClick={onClick}
      style={{
        fontSize: '10px', fontWeight: 500, color: 'var(--muted)',
        background: 'transparent', border: '1px solid var(--border)',
        padding: '2px 7px', borderRadius: '3px', cursor: 'pointer',
        whiteSpace: 'nowrap', transition: 'all 0.1s',
      }}
      onMouseEnter={e => {
        const el = e.currentTarget
        el.style.color = danger ? 'var(--red)' : 'var(--text)'
        el.style.borderColor = danger ? 'var(--red)' : 'var(--muted)'
      }}
      onMouseLeave={e => {
        const el = e.currentTarget
        el.style.color = 'var(--muted)'
        el.style.borderColor = 'var(--border)'
      }}
    >
      {label}
    </button>
  )
}
