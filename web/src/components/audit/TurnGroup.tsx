import { useState } from 'react'
import { ChevronRight, ChevronDown } from 'lucide-react'
import type { TurnGroup as TurnGroupType } from '@/lib/audit-grouping'
import { formatRelativeTime } from '@/lib/audit-grouping'
import { CollapsedPlaceholder } from './CollapsedPlaceholder'
import { CallCard } from './CallCard'

const accentColors: Record<string, string> = {
  block: 'var(--red)',
  rate_limited: 'var(--amber)',
  allow: 'var(--green)',
}

interface TurnGroupProps {
  group: TurnGroupType
  defaultExpanded?: boolean
}

export function TurnGroupCard({ group, defaultExpanded = true }: TurnGroupProps) {
  const [expanded, setExpanded] = useState(defaultExpanded)
  const accent = accentColors[group.worstDecision] || 'var(--green)'
  const tokens = group.totalInputTokens + group.totalOutputTokens
  const cost = group.totalCost > 0 ? `$${group.totalCost.toFixed(4)}` : ''

  return (
    <div
      className="border border-border rounded-lg bg-card mb-3 overflow-hidden"
      style={{ borderLeftWidth: '3px', borderLeftColor: accent }}
    >
      {/* Group Header */}
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full flex items-center gap-2 px-4 py-2.5 cursor-pointer hover:bg-muted/20 transition-colors"
      >
        {expanded ? <ChevronDown size={14} className="text-muted-foreground shrink-0" /> : <ChevronRight size={14} className="text-muted-foreground shrink-0" />}

        {/* Framework badge */}
        <span className="text-[10px] px-1.5 py-0.5 rounded font-medium bg-muted/30 text-muted-foreground shrink-0">
          {group.frameworkType}
        </span>

        {/* Agent */}
        <span className="text-xs font-mono text-foreground shrink-0">{group.agentId}</span>

        {/* Model */}
        {group.model && (
          <span className="text-xs text-muted-foreground shrink-0">{group.model}</span>
        )}

        {/* Turn label */}
        <span className="text-xs text-muted-foreground truncate min-w-0 flex-1 text-left">
          &quot;{group.turnLabel}&quot;
        </span>

        {/* Right side: aggregates */}
        <div className="flex items-center gap-3 shrink-0 ml-auto">
          {/* Signal indicator */}
          {group.hasSignals && (
            <span className="w-2 h-2 rounded-full shrink-0" style={{ background: 'var(--amber)' }} title="Contains signals" />
          )}

          {/* Call count */}
          <span className="text-[11px] text-muted-foreground">
            {group.entries.length} {group.entries.length === 1 ? 'call' : 'calls'}
          </span>

          {/* Tokens */}
          {tokens > 0 && (
            <span className="text-[11px] font-mono text-muted-foreground">
              {tokens} tok
            </span>
          )}

          {/* Cost */}
          {cost && (
            <span className="text-[11px] font-mono text-muted-foreground">
              {cost}
            </span>
          )}

          {/* Time */}
          <span className="text-[11px] text-muted-foreground">
            {formatRelativeTime(group.lastTimestamp)}
          </span>
        </div>
      </button>

      {/* Expanded content */}
      {expanded && (
        <>
          {/* Placeholder sections (collapsed, greyed) */}
          <CollapsedPlaceholder
            label="System Context"
            detail="System prompt content (tool definitions, instructions) is not stored in audit to minimize storage. Future: opt-in system prompt capture for debugging."
          />
          <CollapsedPlaceholder
            label="Conversation History"
            detail="Prior assistant/user exchanges before this turn are not stored in audit. Future: opt-in conversation context capture with configurable depth."
          />

          {/* Call cards */}
          <div className="px-4 pb-3 pt-2 space-y-2">
            {group.entries.map((entry, idx) => (
              <CallCard
                key={entry.requestId}
                entry={entry}
                index={idx}
                totalInGroup={group.entries.length}
              />
            ))}
          </div>
        </>
      )}
    </div>
  )
}
