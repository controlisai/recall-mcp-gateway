import { useState, useEffect, useMemo } from 'react'
import { SectionHeader } from '@/components/ui/section-header'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'
import {
  fetchAgentCompliance,
  fetchAgentDrift,
  fetchAgentCoverage,
  fetchAgentRiskProfile,
  fetchAuditStats,
  fetchModelUsageSummary,
  fetchAgentErrorCorrelations,
  fetchAgentWorkflows,
  fetchRecentAlerts,
  fetchDecisionQuality,
  fetchCapabilityProfile,
  fetchSafetyRails,
  type AgentCompliance,
  type AgentDrift,
  type AgentCoverage,
  type AgentRiskProfile,
  type AuditStatsResponse,
  type ModelUsageSummary,
  type AgentConfig,
  type AgentErrorCorrelations,
  type AgentWorkflows,
  type AlertsResponse,
  type DecisionQuality,
  type CapabilityProfile,
  type SafetyRailsResponse,
} from '@/lib/api'
import type { Entry, Server } from '@/lib/types'

// ─── Band colors ─────────────────────────────────────

const bandColor: Record<string, string> = {
  HEALTHY: 'var(--green)', DEGRADED: 'var(--amber)', AT_RISK: 'var(--red)', CRITICAL: 'var(--red)',
  NOMINAL: 'var(--green)', ELEVATED: 'var(--amber)', HIGH: 'var(--red)',
}
const riskColor: Record<string, string> = { DESTRUCTIVE: 'var(--red)', SENSITIVE: 'var(--amber)', LOW: 'var(--green)' }
const blastColor: Record<string, string> = { CRITICAL: 'var(--red)', HIGH: 'var(--red)', MEDIUM: 'var(--amber)', LOW: 'var(--green)' }
const dataColor: Record<string, string> = { PHI: 'var(--purple)', PII: 'var(--amber)', MINIMAL: 'var(--muted)' }

const severityColor: Record<string, string> = {
  critical: 'var(--red)', warning: 'var(--amber)', info: 'hsl(var(--c-primary))',
}
const gradeColor: Record<string, string> = {
  strong: 'var(--green)', moderate: 'var(--amber)', weak: 'var(--red)',
  building: 'var(--muted)', untested: 'var(--muted)',
}

function trendArrow(dir?: string) {
  if (dir === 'improving') return <span style={{ color: 'var(--green)' }}>&#x25B2;</span>
  if (dir === 'declining') return <span style={{ color: 'var(--red)' }}>&#x25BC;</span>
  return <span style={{ color: 'var(--muted)' }}>&#x2500;</span>
}

function relativeTime(ts: string): string {
  const diff = Date.now() - new Date(ts).getTime()
  if (diff < 60_000) return 'just now'
  if (diff < 3600_000) return `${Math.floor(diff / 60_000)}m ago`
  if (diff < 86400_000) return `${Math.floor(diff / 3600_000)}h ago`
  return `${Math.floor(diff / 86400_000)}d ago`
}

// ─── Compliance band badge (reusable) ────────────────

export function ComplianceBandBadge({ band, trend, size = 'sm' }: {
  band?: string; score?: number; trend?: string; size?: 'sm' | 'lg'
}) {
  if (!band) return <span className="text-xs text-muted-foreground font-mono">&#183;&#183;&#183;&#183;&#183;</span>
  const color = bandColor[band] || 'var(--muted)'
  if (size === 'lg') return null // lg handled by OpsHeader now
  return (
    <span className="inline-flex items-center gap-1">
      <Badge className="text-xs font-mono px-1.5 py-0" style={{
        background: `color-mix(in srgb, ${color} 12%, transparent)`, color, border: 'none',
      }}>{band}</Badge>
      {trend && <span className="text-xs">{trendArrow(trend)}</span>}
    </span>
  )
}

// ─── Ops Header: Agent Governance Score (stats strip style) ─

function OpsStatChip({ value, suffix, label, description, color }: {
  value: number; suffix: string; label: string; description: string; color: string
}) {
  return (
    <div className="flex items-center justify-center gap-2 flex-1 py-1 px-2">
      <span className="font-mono text-base font-bold shrink-0 tabular-nums" style={{ color, letterSpacing: '-0.02em' }}>
        {value}<span className="text-xs font-normal text-muted-foreground ml-0.5">{suffix}</span>
      </span>
      <div className="min-w-0">
        <div className="text-xs text-foreground truncate">{label}</div>
        <div className="text-[11px] text-muted-foreground truncate">{description}</div>
      </div>
    </div>
  )
}

export function OpsHeader({ compliance }: { compliance: AgentCompliance | null }) {
  if (!compliance) {
    return (
      <div className="flex-1 flex items-center">
        <div className="text-xs text-muted-foreground">Loading governance score...</div>
      </div>
    )
  }
  const c = compliance.components
  const scoreColor = compliance.score > 800 ? 'var(--green)' : compliance.score > 500 ? 'var(--amber)' : 'var(--red)'
  return (
    <div className="flex-1 flex items-center">
      <OpsStatChip value={compliance.score} suffix="/ 1000" label={compliance.band}
        description="Governance Score" color={scoreColor} />
      <div className="w-px self-stretch my-1 bg-border shrink-0" />
      <OpsStatChip value={c.tool_governance} suffix="/ 400" label="tool gov"
        description="Governed tools"
        color={c.tool_governance > 280 ? 'var(--green)' : c.tool_governance > 160 ? 'var(--amber)' : 'var(--red)'} />
      <div className="w-px self-stretch my-1 bg-border shrink-0" />
      <OpsStatChip value={c.signal_safety} suffix="/ 300" label="signals"
        description="Signal safety"
        color={c.signal_safety > 210 ? 'var(--green)' : c.signal_safety > 120 ? 'var(--amber)' : 'var(--red)'} />
      <div className="w-px self-stretch my-1 bg-border shrink-0" />
      <OpsStatChip value={c.ops_readiness} suffix="/ 300" label="ops"
        description="Readiness"
        color={c.ops_readiness > 210 ? 'var(--green)' : c.ops_readiness > 120 ? 'var(--amber)' : 'var(--red)'} />
    </div>
  )
}

// ─── Section Group Header ────────────────────────────

function SectionGroupHeader({ title }: { title: string }) {
  return (
    <div className="flex items-center gap-3 mb-4">
      <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">{title}</span>
      <div className="flex-1 h-px bg-border" />
    </div>
  )
}

// ─── Drift Card ──────────────────────────────────────

function DriftDimensionBar({ name, score, band, description, isNew }: {
  name: string; score: number; band: string; description: string; isNew?: boolean
}) {
  const color = bandColor[band] || 'var(--muted)'
  return (
    <div className="py-1.5">
      <div className="flex items-center gap-2 text-xs">
        <span className="text-muted-foreground w-32 shrink-0 capitalize">
          {name.replace(/_/g, ' ')}
          {isNew && <Badge className="text-[9px] px-1 py-0 ml-1" style={{ background: 'color-mix(in srgb, hsl(var(--c-primary)) 12%, transparent)', color: 'hsl(var(--c-primary))', border: 'none' }}>NEW</Badge>}
        </span>
        <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
          <div className="h-full rounded-full transition-all" style={{
            width: `${Math.max(score * 100, 1)}%`, background: color,
          }} />
        </div>
        <span className="font-mono w-8 text-right" style={{ color }}>{score.toFixed(2)}</span>
        <Badge className="text-xs px-1.5 py-0 w-16 justify-center" style={{
          background: `color-mix(in srgb, ${color} 12%, transparent)`, color, border: 'none',
        }}>{band}</Badge>
      </div>
      <div className="text-[11px] text-muted-foreground ml-[136px]">{description}</div>
    </div>
  )
}

const dimensionDescriptions: Record<string, string> = {
  tool_distribution: 'Which tools are called and in what proportions',
  outcome: 'Success/failure rate changes per tool',
  volume: 'Call rate spikes or drops vs baseline',
  sequence: 'Order in which tools are called (A→B→C patterns)',
  risk_profile: 'Distribution of calls across risk levels',
}

function DriftCard({ drift }: { drift: AgentDrift | null }) {
  const [showPerTool, setShowPerTool] = useState(false)
  if (!drift) return <DriftSkeleton />

  if (drift.stage === 'building' || (drift.tool_count === 0 && drift.building_count === 0)) {
    const totalSamples = drift.per_tool?.reduce((s, t) => s + t.sample_count, 0) || 0
    return (
      <div>
        <SectionHeader title="Behavioral Drift" description="Detects changes in how this agent uses tools compared to its learned baseline.">
          <Badge variant="outline" className="text-xs">BUILDING</Badge>
        </SectionHeader>
        <div className="text-xs text-muted-foreground mb-2">
          {totalSamples > 0
            ? `${totalSamples} tool call${totalSamples === 1 ? '' : 's'} recorded — need 30 to start drift scoring`
            : 'No tool calls recorded yet. Drift detection begins after first call and matures through three stages.'}
        </div>
        <div className="relative mb-3">
          <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden">
            <div className="h-full rounded-full bg-primary/60 transition-all" style={{
              width: `${Math.min((totalSamples / 100) * 100, 100)}%`,
            }} />
          </div>
          <div className="flex justify-between mt-1 text-xs text-muted-foreground">
            <span>0</span>
            <span style={{ position: 'absolute', left: '30%', transform: 'translateX(-50%)' }}>SHADOW (30)</span>
            <span>ACTIVE (100)</span>
          </div>
        </div>
        <div className="text-xs text-muted-foreground space-y-0.5">
          <div>Once active, monitors 5 dimensions:</div>
          <div>&middot; <span className="text-foreground">Tool distribution</span> — which tools are called and in what proportion</div>
          <div>&middot; <span className="text-foreground">Outcome</span> — changes in success/failure rate per tool</div>
          <div>&middot; <span className="text-foreground">Volume</span> — call rate spikes or drops vs baseline</div>
          <div>&middot; <span className="text-foreground">Sequence</span> — order in which tools are called</div>
          <div>&middot; <span className="text-foreground">Risk profile</span> — distribution of calls across risk levels</div>
        </div>
      </div>
    )
  }

  const stageColor = drift.stage === 'active' ? 'var(--green)' : 'var(--amber)'
  const compositeColor = bandColor[drift.band] || 'var(--muted)'
  return (
    <div>
      <SectionHeader title="Behavioral Drift" description="Detects changes in how this agent uses tools compared to its learned baseline.">
        <div className="flex items-center gap-2">
          <Badge className="text-xs px-1.5 py-0" style={{
            background: `color-mix(in srgb, ${stageColor} 12%, transparent)`, color: stageColor, border: 'none',
          }}>{drift.stage.toUpperCase()}</Badge>
          <Badge className="text-xs px-1.5 py-0" style={{
            background: `color-mix(in srgb, ${compositeColor} 12%, transparent)`, color: compositeColor, border: 'none',
          }}>{drift.band}</Badge>
        </div>
      </SectionHeader>
      <div className="text-xs text-muted-foreground mb-1">
        Statistical patterns learned over time
      </div>
      <div className="text-xs text-muted-foreground mb-3">
        Composite: <span className="font-mono text-foreground" style={{ color: compositeColor }}>{drift.composite.toFixed(2)}</span>
        {drift.triggering_type && <> &middot; triggered by <span className="text-foreground">{drift.triggering_type.replace(/_/g, ' ')}</span></>}
      </div>
      {drift.dimensions?.map(d => (
        <DriftDimensionBar key={d.name} name={d.name} score={d.score} band={d.band}
          description={dimensionDescriptions[d.name] || ''} isNew={d.name === 'sequence' || d.name === 'risk_profile'} />
      ))}
      {drift.top_movers && drift.top_movers.length > 0 && drift.band !== 'NOMINAL' && (
        <div className="mt-2">
          <div className="text-xs text-muted-foreground mb-1">Top Movers (biggest changes in last hour)</div>
          <div className="flex flex-wrap gap-2 text-xs font-mono">
            {drift.top_movers.map(m => (
              <span key={m.tool} style={{ color: m.delta > 0 ? 'var(--red)' : 'var(--green)' }}>
                {m.delta > 0 ? '↑' : '↓'} {m.tool} {m.delta > 0 ? '+' : ''}{(m.delta * 100).toFixed(0)}%
              </span>
            ))}
          </div>
        </div>
      )}
      <div className="mt-2 text-xs text-muted-foreground">
        {drift.active_count} active{drift.shadow_count > 0 && ` · ${drift.shadow_count} shadow`}{drift.building_count > 0 && ` · ${drift.building_count} building`}
      </div>
      {drift.per_tool && drift.per_tool.length > 0 && (
        <Button variant="link" className="text-xs h-auto p-0 mt-2" onClick={() => setShowPerTool(!showPerTool)}>
          {showPerTool ? '▾ hide per-tool' : '▸ per-tool →'}
        </Button>
      )}
      {showPerTool && drift.per_tool && (
        <div className="mt-2 divide-y divide-border/50">
          {drift.per_tool.map(t => (
            <div key={t.tool} className="flex items-center justify-between py-1.5 text-xs">
              <span className="font-mono text-foreground truncate mr-2">{t.tool}</span>
              <div className="flex items-center gap-2 shrink-0">
                {t.stage === 'building' ? (
                  <span className="text-muted-foreground font-mono">{t.sample_count}/30</span>
                ) : (
                  <>
                    <span className="font-mono" style={{ color: bandColor[t.band] || 'var(--muted)' }}>{t.composite.toFixed(2)}</span>
                    <Badge className="text-xs px-1 py-0" style={{
                      background: `color-mix(in srgb, ${bandColor[t.band] || 'var(--muted)'} 12%, transparent)`,
                      color: bandColor[t.band] || 'var(--muted)', border: 'none',
                    }}>{t.band}</Badge>
                  </>
                )}
                <span className="text-xs text-muted-foreground">{t.stage}</span>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

function DriftSkeleton() {
  return (
    <div>
      <SectionHeader title="Behavioral Drift" description="Detects changes in how this agent uses tools compared to its learned baseline." />
      <div className="animate-pulse space-y-2">
        <div className="h-3 w-32 bg-muted/40 rounded" />
        <div className="h-1.5 w-full bg-muted/30 rounded" />
        <div className="h-1.5 w-full bg-muted/30 rounded" />
        <div className="h-1.5 w-full bg-muted/30 rounded" />
      </div>
    </div>
  )
}

// ─── Safety Rails Card (Phase 2 — B1-B4) ────────────

const railDescriptions: Record<string, string> = {
  loop_detection: 'Circular tool sequences (A→B→A) in time window',
  repetition_guard: 'Same tool + same arguments called repeatedly',
  agentic_depth: 'Model→tool→model cycle count per minute',
  fanout_rate: 'Concurrent tool calls per second',
}

const railLabels: Record<string, string> = {
  loop_detection: 'Loop Detection',
  repetition_guard: 'Repetition Guard',
  agentic_depth: 'Agentic Depth',
  fanout_rate: 'Fan-out Rate',
}

const statusDot: Record<string, { color: string; label: string }> = {
  ok: { color: 'var(--green)', label: 'OK' },
  idle: { color: 'var(--muted)', label: 'IDLE' },
  warning: { color: 'var(--amber)', label: 'ELEVATED' },
  triggered: { color: 'var(--red)', label: 'TRIGGERED' },
}

function SafetyRailsCard({ safetyRails }: { safetyRails: SafetyRailsResponse | null }) {
  if (!safetyRails) return null
  const rails = safetyRails.rails ?? []

  const headerStatus = rails.some(r => r.status === 'triggered') ? 'TRIGGERED'
    : rails.some(r => r.status === 'warning') ? 'ELEVATED'
    : rails.some(r => r.status === 'ok') ? 'ACTIVE' : 'IDLE'

  return (
    <div>
      <SectionHeader title="Safety Rails" description="Real-time structural limits that catch dangerous patterns as they happen — not trends, hard stops.">
        <Badge className="text-xs px-1.5 py-0" style={{
          background: headerStatus === 'TRIGGERED' ? 'color-mix(in srgb, var(--red) 12%, transparent)'
            : headerStatus === 'ELEVATED' ? 'color-mix(in srgb, var(--amber) 12%, transparent)'
            : 'color-mix(in srgb, var(--green) 12%, transparent)',
          color: headerStatus === 'TRIGGERED' ? 'var(--red)' : headerStatus === 'ELEVATED' ? 'var(--amber)' : 'var(--green)',
          border: 'none',
        }}>{headerStatus}</Badge>
      </SectionHeader>

      <div className="divide-y divide-border/50">
        {rails.map(rail => {
          const dot = statusDot[rail.status] || statusDot.idle
          return (
            <div key={rail.name} className="py-2">
              <div className="flex items-center justify-between text-xs mb-0.5">
                <div className="flex items-center gap-2">
                  <span className="w-2 h-2 rounded-full shrink-0" style={{ background: dot.color }} />
                  <span className="text-foreground font-medium">{railLabels[rail.name] || rail.name}</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="font-mono text-muted-foreground" style={{ color: rail.status === 'triggered' ? 'var(--red)' : undefined }}>
                    {dot.label}
                  </span>
                  {rail.mode === 'block' && (
                    <Badge className="text-[9px] px-1 py-0" style={{ background: 'color-mix(in srgb, var(--red) 12%, transparent)', color: 'var(--red)', border: 'none' }}>BLOCK</Badge>
                  )}
                </div>
              </div>
              <div className="text-[11px] text-muted-foreground ml-4">
                {railDescriptions[rail.name]}
              </div>
              {rail.status !== 'idle' && (
                <div className="text-[11px] text-muted-foreground ml-4 mt-0.5">
                  {rail.name === 'fanout_rate' || rail.name === 'agentic_depth'
                    ? <>Current: <span className="font-mono text-foreground">{rail.current}</span> / {rail.limit}</>
                    : rail.breaches > 0
                    ? <>Triggered <span className="font-mono text-foreground">{rail.breaches}</span> time{rail.breaches !== 1 ? 's' : ''}{rail.lastBreach ? ` · last ${relativeTime(rail.lastBreach)}` : ''}</>
                    : <>Monitoring — no violations detected</>
                  }
                </div>
              )}
            </div>
          )
        })}
      </div>
    </div>
  )
}

// ─── Workflow Patterns Card (C2 — progressive disclosure) ───

function WorkflowPatternsCard({ workflows }: { workflows: AgentWorkflows | null }) {
  if (!workflows) return null
  const observed = workflows.observed ?? []
  const expected = workflows.expected ?? []
  // Progressive disclosure: hide card when no data at all
  if (observed.length === 0 && expected.length === 0) return null

  return (
    <div>
      <SectionHeader title="Workflow Patterns" description="Recurring tool call sequences this agent follows. Deviations from expected patterns generate alerts.">
        <span className="text-xs font-mono text-muted-foreground">{observed.length} discovered</span>
      </SectionHeader>

      {observed.length > 0 ? (
        <div className="divide-y divide-border/50 mb-3">
          {observed.slice(0, 3).map((w, i) => (
            <div key={i} className="flex items-center justify-between py-1.5 text-xs">
              <span className="font-mono text-foreground truncate mr-2">
                {w.steps.join(' → ')}
              </span>
              <span className="text-muted-foreground font-mono shrink-0">{(w.frequency * 100).toFixed(0)}%</span>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-xs text-muted-foreground mb-3">
          No recurring patterns detected yet. Workflow discovery needs repeated tool sequences to identify patterns.
        </div>
      )}

      <div className="text-xs">
        <span className="text-muted-foreground">Expected workflows: </span>
        {expected.length > 0 ? (
          <span className="font-mono text-foreground">{expected.length} defined</span>
        ) : (
          <span className="text-muted-foreground">none — mark frequent patterns as expected to get deviation alerts</span>
        )}
      </div>
    </div>
  )
}

// ─── Error Correlation Card (C3 — progressive disclosure) ───

function ErrorCorrelationCard({ correlations }: { correlations: AgentErrorCorrelations | null }) {
  if (!correlations) return null
  const patterns = correlations.patterns ?? []
  // Progressive disclosure: only show when correlations exist
  if (patterns.length === 0) return null

  return (
    <div>
      <SectionHeader title="Error Correlations" description="Tools whose failures correlate with preceding calls — helps identify hidden dependencies.">
        <span className="text-xs font-mono text-muted-foreground">{patterns.length} pattern{patterns.length !== 1 ? 's' : ''}</span>
      </SectionHeader>

      <div className="divide-y divide-border/50">
        {patterns.map((p, i) => {
          const multiplier = p.correlation > 0 ? (p.errorRate / Math.max(p.errorRate - p.correlation, 0.01)).toFixed(1) : '—'
          return (
            <div key={i} className="py-2 text-xs">
              <div className="flex items-center justify-between mb-0.5">
                <span className="font-mono text-foreground">{p.failingTool}</span>
                <span className="font-mono" style={{ color: 'var(--red)' }}>{(p.errorRate * 100).toFixed(0)}% error rate</span>
              </div>
              <div className="text-muted-foreground">
                Fails <span className="font-mono text-foreground">{multiplier}x</span> more when preceded by <span className="font-mono text-foreground">{p.correlatedWith}</span>
              </div>
              {p.suggestion && <div className="text-muted-foreground mt-0.5">{p.suggestion}</div>}
            </div>
          )
        })}
      </div>
    </div>
  )
}

// ─── Decision Quality Card (E1) ─────────────────────

function DecisionQualityCard({ quality }: { quality: DecisionQuality | null }) {
  if (!quality) return null

  if (quality.stage === 'building') {
    const pct = Math.min((quality.total_decisions / 100) * 100, 100)
    return (
      <div>
        <SectionHeader title="Decision Quality" description="Evaluates whether governance decisions (ALLOW/BLOCK) led to correct outcomes.">
          <Badge variant="outline" className="text-xs">BUILDING</Badge>
        </SectionHeader>
        <div className="text-xs text-muted-foreground mb-2">
          Needs ~100 decisions with outcomes to produce meaningful scores. Progress: {quality.total_decisions}/100 decisions tracked.
        </div>
        <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden">
          <div className="h-full rounded-full bg-primary/60 transition-all" style={{ width: `${pct}%` }} />
        </div>
      </div>
    )
  }

  const accuracyPct = quality.accuracy * 100
  const accuracyColor = accuracyPct >= 90 ? 'var(--green)' : accuracyPct >= 70 ? 'var(--amber)' : 'var(--red)'
  const fpPct = quality.false_positive_rate * 100
  const fnPct = quality.false_negative_rate * 100
  const frictionPct = quality.friction_score * 100

  return (
    <div>
      <SectionHeader title="Decision Quality" description="Evaluates whether governance decisions (ALLOW/BLOCK) led to correct outcomes.">
        <span className="font-mono text-lg font-bold" style={{ color: accuracyColor }}>{accuracyPct.toFixed(0)}%</span>
      </SectionHeader>

      <div className="mb-3">
        <div className="text-xs text-muted-foreground mb-1">Decision Accuracy</div>
        <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden mb-1">
          <div className="h-full rounded-full transition-all" style={{ width: `${accuracyPct}%`, background: accuracyColor }} />
        </div>
        <div className="text-[11px] text-muted-foreground">
          Of {quality.total_decisions} decisions, {quality.true_positive + quality.true_negative} had expected outcomes
        </div>
      </div>

      <div className="divide-y divide-border/50">
        <div className="flex justify-between py-1.5 text-xs">
          <div>
            <div className="text-muted-foreground">False Positives</div>
            <div className="text-[11px] text-muted-foreground">Blocked calls where similar calls succeeded</div>
          </div>
          <span className="font-mono" style={{ color: fpPct > 10 ? 'var(--red)' : 'var(--muted-foreground)' }}>
            {quality.total_blocks > 10 ? `${fpPct.toFixed(1)}%` : '— insufficient blocks'}
          </span>
        </div>
        <div className="flex justify-between py-1.5 text-xs">
          <div>
            <div className="text-muted-foreground">False Negatives</div>
            <div className="text-[11px] text-muted-foreground">Allowed calls that resulted in failures</div>
          </div>
          <span className="font-mono" style={{ color: fnPct > 10 ? 'var(--amber)' : 'var(--muted-foreground)' }}>{fnPct.toFixed(1)}%</span>
        </div>
        <div className="flex justify-between py-1.5 text-xs">
          <div>
            <div className="text-muted-foreground">Friction Score</div>
            <div className="text-[11px] text-muted-foreground">{frictionPct.toFixed(0)}% of blocks are retried by this agent</div>
          </div>
          <span className="font-mono" style={{ color: frictionPct > 50 ? 'var(--red)' : 'var(--muted-foreground)' }}>{frictionPct.toFixed(0)}%</span>
        </div>
      </div>
    </div>
  )
}

// ─── Capability Profile Card (E2) ────────────────────

const categoryOrder = ['READ_ONLY', 'WRITE', 'DATA_TRANSFER', 'EXTERNAL_COMM', 'CODE_EXECUTION', 'DESTRUCTIVE']

function CapabilityProfileCard({ capability }: { capability: CapabilityProfile | null }) {
  if (!capability) return null

  if (capability.stage === 'building' && capability.total_calls < 5) {
    return (
      <div>
        <SectionHeader title="Agent Capability" description="Success rates across tool categories and risk levels — shows what this agent is good at.">
          <Badge variant="outline" className="text-xs">BUILDING</Badge>
        </SectionHeader>
        <div className="text-xs text-muted-foreground">
          Capability profile builds as this agent makes calls across different tool categories.
          First profile appears after ~20 calls across at least 2 categories.
        </div>
      </div>
    )
  }

  const profColor = capability.proficiency >= 85 ? 'var(--green)' : capability.proficiency >= 50 ? 'var(--amber)' : 'var(--red)'

  return (
    <div>
      <SectionHeader title="Agent Capability" description="Success rates across tool categories and risk levels — shows what this agent is good at.">
        <span className="font-mono text-lg font-bold" style={{ color: profColor }}>{capability.proficiency}<span className="text-xs font-normal text-muted-foreground">/100</span></span>
      </SectionHeader>

      <div className="mb-3">
        <div className="text-xs text-muted-foreground mb-1.5">By Category</div>
        <div className="space-y-1.5">
          {categoryOrder.map(cat => {
            const stats = capability.by_category[cat]
            if (!stats) return (
              <div key={cat} className="flex items-center gap-2 text-xs">
                <span className="text-muted-foreground w-28 shrink-0">{cat.replace(/_/g, ' ')}</span>
                <span className="text-muted-foreground">— no calls</span>
                <span className="text-muted-foreground ml-auto">untested</span>
              </div>
            )
            const rate = stats.successRate * 100
            const color = gradeColor[stats.grade] || 'var(--muted)'
            return (
              <div key={cat} className="flex items-center gap-2 text-xs">
                <span className="text-muted-foreground w-28 shrink-0">{cat.replace(/_/g, ' ')}</span>
                <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
                  <div className="h-full rounded-full transition-all" style={{ width: `${Math.max(rate, 1)}%`, background: color }} />
                </div>
                <span className="font-mono w-8 text-right" style={{ color }}>{rate.toFixed(0)}%</span>
                <span className="text-muted-foreground w-14 text-right">{stats.grade}</span>
              </div>
            )
          })}
        </div>
      </div>

      {Object.keys(capability.by_risk_level).length > 0 && (
        <div>
          <div className="text-xs text-muted-foreground mb-1.5">By Risk Level</div>
          <div className="space-y-1.5">
            {['LOW', 'SENSITIVE', 'DESTRUCTIVE'].map(risk => {
              const stats = capability.by_risk_level[risk]
              if (!stats) return (
                <div key={risk} className="flex items-center gap-2 text-xs">
                  <span className="text-muted-foreground w-28 shrink-0">{risk}</span>
                  <span className="text-muted-foreground">— no calls</span>
                  <span className="text-muted-foreground ml-auto">untested</span>
                </div>
              )
              const rate = stats.successRate * 100
              const color = gradeColor[stats.grade] || 'var(--muted)'
              return (
                <div key={risk} className="flex items-center gap-2 text-xs">
                  <span className="text-muted-foreground w-28 shrink-0">{risk}</span>
                  <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
                    <div className="h-full rounded-full transition-all" style={{ width: `${Math.max(rate, 1)}%`, background: color }} />
                  </div>
                  <span className="font-mono w-8 text-right" style={{ color }}>{rate.toFixed(0)}%</span>
                  <span className="text-muted-foreground w-14 text-right">{stats.grade}</span>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {capability.stage === 'building' && (
        <div className="text-[11px] text-muted-foreground mt-2">
          Score is provisional — based on {capability.total_calls} calls across {Object.keys(capability.by_category).length} categories
        </div>
      )}
    </div>
  )
}

// ─── Alerts Card (C1) ────────────────────────────────

function AlertsCard({ alerts }: { alerts: AlertsResponse | null }) {
  if (!alerts) return null
  const alertList = alerts.alerts ?? []

  return (
    <div>
      <SectionHeader title="Alerts (24h)" description="Anomalies detected against this agent's learned behavioral baseline.">
        <span className="text-xs font-mono text-muted-foreground">{alertList.length} alert{alertList.length !== 1 ? 's' : ''}</span>
      </SectionHeader>

      {alertList.length === 0 ? (
        <div className="text-xs text-muted-foreground">
          No anomalies detected in the last 24 hours. Monitoring 6 behavioral signals: rate spikes, new tools, argument changes, off-hours activity, error spikes, and sensitive content spikes.
        </div>
      ) : (
        <div className="divide-y divide-border/50">
          {alertList.slice(0, 6).map((a, i) => {
            const color = severityColor[a.severity] || 'var(--muted)'
            return (
              <div key={a.id || i} className="py-1.5 text-xs" style={{ borderLeft: `2px solid ${color}`, paddingLeft: '8px' }}>
                <div className="flex items-center justify-between mb-0.5">
                  <span className="font-mono" style={{ color }}>
                    {a.severity.toUpperCase()} &middot; {a.type.replace(/_/g, ' ')}
                  </span>
                  <span className="text-muted-foreground">{relativeTime(a.timestamp)}</span>
                </div>
                <div className="text-muted-foreground">{a.message}</div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

// ─── Coverage Card ───────────────────────────────────

function CoverageCard({ coverage, checks }: { coverage: AgentCoverage | null; checks?: Record<string, boolean> }) {
  const [showAllUngoverned, setShowAllUngoverned] = useState(false)

  if (!coverage) {
    return (
      <div>
        <SectionHeader title="Governance Coverage" description="Percentage of accessible tools with governance rules — a tool is governed when it has a rule (allow, block, rate_limit, or approval)." />
        <div className="text-xs text-muted-foreground">Loading coverage data...</div>
      </div>
    )
  }

  const pct = coverage.coverage_pct
  const pctColor = pct >= 80 ? 'var(--green)' : pct >= 50 ? 'var(--amber)' : 'var(--red)'
  const critPct = coverage.critical_coverage_pct
  const critColor = critPct >= 80 ? 'var(--green)' : critPct >= 50 ? 'var(--amber)' : 'var(--red)'
  const allUngoverned = coverage.high_risk_ungoverned || []
  const ungoverned = allUngoverned.filter(t => t.riskTier === 'DESTRUCTIVE' || t.riskTier === 'SENSITIVE')
  const sortedUngoverned = [...ungoverned].sort((a, b) => {
    const order: Record<string, number> = { DESTRUCTIVE: 0, SENSITIVE: 1 }
    return (order[a.riskTier || ''] ?? 2) - (order[b.riskTier || ''] ?? 2)
  })

  return (
    <div>
      <SectionHeader title="Governance Coverage" description="Percentage of accessible tools with governance rules.">
        <span className="font-mono text-lg font-bold" style={{ color: pctColor }}>{pct.toFixed(0)}%</span>
      </SectionHeader>

      <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden mb-1.5">
        <div className="h-full rounded-full transition-all" style={{ width: `${Math.max(pct, 1)}%`, background: pctColor }} />
      </div>
      <div className="text-xs text-muted-foreground mb-1">{coverage.governed_count} of {coverage.total_accessible} tools governed</div>

      {coverage.critical_total > 0 && (
        <div className="text-xs mb-3">
          <div className="text-muted-foreground font-semibold mb-0.5">High-risk tools</div>
          <span className="font-mono" style={{ color: critColor }}>
            {coverage.critical_governed} of {coverage.critical_total} governed ({critPct.toFixed(0)}%)
          </span>
          {ungoverned.length > 0 && <span className="text-muted-foreground"> — {ungoverned.length} need rules</span>}
        </div>
      )}

      {sortedUngoverned.length > 0 && (
        <div className="mt-3">
          <div className="text-xs text-muted-foreground font-semibold mb-0.5">
            &#x26A0; {sortedUngoverned.length} ungoverned high-risk tool{sortedUngoverned.length !== 1 ? 's' : ''}
          </div>
          <Button variant="link" className="text-xs h-auto p-0" onClick={() => setShowAllUngoverned(true)}>
            ▸ View {sortedUngoverned.length} ungoverned tools
          </Button>
          <Sheet open={showAllUngoverned} onOpenChange={setShowAllUngoverned}>
            <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
              <SheetHeader className="px-6 pt-6 pb-4">
                <SheetTitle>Ungoverned High-Risk Tools ({sortedUngoverned.length})</SheetTitle>
                <SheetDescription>DESTRUCTIVE and SENSITIVE tools without governance rules.</SheetDescription>
              </SheetHeader>
              <div className="divide-y divide-border">
                {sortedUngoverned.map(t => (
                  <div key={t.name} className="flex items-center gap-2 px-6 py-2.5 text-xs">
                    <span className="font-mono text-foreground truncate flex-1">{t.name}</span>
                    {t.riskTier && (
                      <Badge className="text-xs px-1 py-0 shrink-0" style={{
                        background: `color-mix(in srgb, ${riskColor[t.riskTier] || 'var(--muted)'} 12%, transparent)`,
                        color: riskColor[t.riskTier] || 'var(--muted)', border: 'none',
                      }}>{t.riskTier}</Badge>
                    )}
                    <span className="text-muted-foreground shrink-0">{t.server}</span>
                  </div>
                ))}
              </div>
            </SheetContent>
          </Sheet>
          {coverage.estimated_improvement > 0 && (
            <div className="mt-2 text-xs font-mono">&#x2192; est. <span className="text-foreground font-semibold">+{coverage.estimated_improvement}</span> governance points</div>
          )}
        </div>
      )}

      {checks && (
        <div className="mt-3">
          <div className="text-xs text-muted-foreground font-semibold mb-0.5">Operational Readiness</div>
          <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs">
            {Object.entries(checks).map(([k, v]) => (
              <span key={k} className={cn("flex items-center gap-1", v ? "text-muted-foreground" : "text-foreground")}>
                <span style={{ color: v ? 'var(--green)' : 'var(--red)' }}>{v ? '✓' : '✕'}</span>
                {k.replace(/_/g, ' ')}
              </span>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

// ─── Activity Card ───────────────────────────────────

function HourlyChart({ buckets }: { buckets: { hour: string; total: number; errors: number }[] | null }) {
  if (!buckets || buckets.length === 0) return null
  const nonEmpty = buckets.filter(b => b.total > 0)
  if (nonEmpty.length < 2) return null
  const bucketMap = new Map(buckets.map(b => [b.hour, b]))
  const now = new Date()
  const slots: { hour: string; total: number; errors: number }[] = []
  for (let i = 23; i >= 0; i--) {
    const h = new Date(now.getTime() - i * 60 * 60 * 1000)
    const key = h.toISOString().slice(0, 13) + ':00:00Z'
    slots.push(bucketMap.get(key) || { hour: key, total: 0, errors: 0 })
  }
  const maxVal = Math.max(...slots.map(b => b.total), 1)
  return (
    <div className="flex items-end gap-px h-8 mb-3">
      {slots.map((b, i) => {
        const h = (b.total / maxVal) * 100
        const errH = b.errors > 0 ? (b.errors / maxVal) * 100 : 0
        const hourLabel = b.hour.slice(11, 16)
        return (
          <div key={i} className="flex-1 relative" style={{ height: '100%' }} title={`${hourLabel}: ${b.total} calls, ${b.errors} errors`}>
            {b.total > 0 && <div className="absolute bottom-0 left-0 right-0 rounded-t-sm bg-primary opacity-30" style={{ height: `${Math.max(h, 4)}%` }} />}
            {errH > 0 && <div className="absolute bottom-0 left-0 right-0 rounded-t-sm opacity-70" style={{ height: `${errH}%`, background: 'var(--red)' }} />}
          </div>
        )
      })}
    </div>
  )
}

function ActivityBar({ label, description, emptyMessage, segments }: {
  label: string; description: string; emptyMessage: string
  segments: { label: string; value: number; color: string }[]
}) {
  const total = segments.reduce((s, seg) => s + seg.value, 0)
  return (
    <div>
      <div className="flex items-center justify-between mb-0.5">
        <span className="text-xs text-muted-foreground font-semibold">{label}</span>
        <span className="text-xs font-mono text-foreground">{total}</span>
      </div>
      <div className="text-xs text-muted-foreground mb-1">{description}</div>
      {total > 0 ? (
        <>
          <div className="flex h-2 rounded-full overflow-hidden bg-muted/20 mb-1">
            {segments.filter(s => s.value > 0).map(seg => (
              <div key={seg.label} style={{ width: `${(seg.value / total) * 100}%`, background: seg.color, minWidth: '3px' }} />
            ))}
          </div>
          <div className="flex flex-wrap gap-x-3 text-xs">
            {segments.filter(s => s.value > 0).map(seg => (
              <span key={seg.label} className="flex items-center gap-1">
                <span className="w-1.5 h-1.5 rounded-full" style={{ background: seg.color }} />
                <span className="text-muted-foreground">{seg.label}</span>
                <span className="font-mono" style={{ color: seg.color }}>{seg.value}</span>
              </span>
            ))}
          </div>
        </>
      ) : (
        <div className="text-xs text-muted-foreground">{emptyMessage}</div>
      )}
    </div>
  )
}

function ActivityCard({ agentId, stats, entries, servers }: {
  agentId: string; stats: AuditStatsResponse | null; entries: Entry[]; servers: Server[]
}) {
  const sessionStats = useMemo(() => {
    let toolAllow = 0, toolBlock = 0, toolDefer = 0, modelAllow = 0, modelBlock = 0, modelError = 0
    for (const e of entries) {
      if (e.agentId !== agentId) continue
      if (e.callType === 'model') {
        if (e.decision === 'block' || e.decision === 'blocked') modelBlock++
        else if (e.isError) modelError++
        else modelAllow++
      } else {
        if (e.decision === 'block' || e.decision === 'rate_limited') toolBlock++
        else if (e.decision === 'pending_approval') toolDefer++
        else toolAllow++
      }
    }
    return { toolAllow, toolBlock, toolDefer, modelAllow, modelBlock, modelError }
  }, [entries, agentId])

  const sessionTotal = sessionStats.toolAllow + sessionStats.toolBlock + sessionStats.toolDefer +
    sessionStats.modelAllow + sessionStats.modelBlock + sessionStats.modelError
  const totalCalls = Math.max(stats?.totalCount || 0, sessionTotal)

  const errorServers = useMemo(() => {
    const serverErrors: Record<string, number> = {}
    for (const e of entries) {
      if (e.agentId !== agentId || !e.isError || !e.server) continue
      serverErrors[e.server] = (serverErrors[e.server] || 0) + 1
    }
    const correlated: { server: string; errors: number; circuitState?: string }[] = []
    for (const [srv, count] of Object.entries(serverErrors)) {
      if (count < 2) continue
      const serverInfo = servers.find(s => s.name === srv)
      if (serverInfo && serverInfo.circuit_state !== 'closed')
        correlated.push({ server: srv, errors: count, circuitState: serverInfo.circuit_state })
    }
    return correlated
  }, [entries, agentId, servers])

  return (
    <div>
      <SectionHeader title="Activity (24h)" description="Tool and model call decisions for this agent.">
        <span className="font-mono text-sm text-foreground">{totalCalls} calls</span>
      </SectionHeader>
      <HourlyChart buckets={stats?.hourlyActivity || null} />
      <div className="space-y-3 mb-3">
        <ActivityBar label="Tool calls" description="MCP tool/call governance decisions — allowed, blocked by rules, or deferred for approval."
          emptyMessage="No tool calls recorded in this session."
          segments={[
            { label: 'Allowed', value: sessionStats.toolAllow, color: 'var(--green)' },
            { label: 'Blocked', value: sessionStats.toolBlock, color: 'var(--red)' },
            { label: 'Deferred', value: sessionStats.toolDefer, color: 'var(--amber)' },
          ]} />
        <ActivityBar label="Model calls" description="LLM completion requests — allowed through to providers, or failed with provider errors."
          emptyMessage="No model calls recorded in this session."
          segments={[
            { label: 'Allowed', value: sessionStats.modelAllow, color: 'var(--green)' },
            { label: 'Blocked', value: sessionStats.modelBlock, color: 'var(--amber)' },
            { label: 'Errors', value: sessionStats.modelError, color: 'var(--red)' },
          ]} />
        <ActivityBar label="Outcomes" description="Upstream response status for forwarded calls."
          emptyMessage="No outcome data yet."
          segments={[
            { label: 'Success', value: stats?.byOutcome?.['SUCCESS'] || 0, color: 'var(--green)' },
            { label: 'Failure', value: stats?.byOutcome?.['FAILURE'] || 0, color: 'var(--amber)' },
            { label: 'Error', value: stats?.byOutcome?.['ERROR'] || 0, color: 'var(--red)' },
          ]} />
        <div>
          <div className="text-xs text-muted-foreground font-semibold mb-0.5">Signals</div>
          <div className="text-xs text-muted-foreground mb-1">Auto-detected sensitive content in tool arguments and results.</div>
          {stats?.signalCounts && Object.values(stats.signalCounts).some(v => v > 0) ? (
            <div className="flex gap-3 text-xs text-muted-foreground">
              {Object.entries(stats.signalCounts).filter(([,v]) => v > 0).map(([k, v]) => (
                <span key={k}>{k}: <span className="font-mono" style={{ color: k === 'credential' ? 'var(--red)' : 'var(--amber)' }}>{v}</span></span>
              ))}
            </div>
          ) : (
            <div className="text-xs text-muted-foreground">No PII, credentials, or destructive patterns detected.</div>
          )}
        </div>
      </div>
      {errorServers.length > 0 && (
        <div className="mt-2 text-xs flex items-center gap-1" style={{ color: 'var(--amber)' }}>
          &#x26A1; {errorServers.map(e => `${e.errors} errors correlate with ${e.server} (circuit ${e.circuitState})`).join('; ')}
        </div>
      )}
    </div>
  )
}

// ─── Risk Profile Card ───────────────────────────────

function DistributionBar({ data, colorMap, label, description, order }: {
  data: Record<string, number>; colorMap: Record<string, string>
  label: string; description: string; order: string[]
}) {
  const total = Object.values(data).reduce((s, v) => s + v, 0)
  if (total === 0) return null
  const ordered = order.filter(k => (data[k] || 0) > 0)
  return (
    <div className="mb-3">
      <div className="text-xs text-muted-foreground font-semibold mb-0.5">{label}</div>
      <div className="text-xs text-muted-foreground mb-1">{description}</div>
      <div className="flex h-2 rounded-full overflow-hidden bg-muted/20 mb-1">
        {ordered.map(key => (
          <div key={key} style={{ width: `${((data[key] || 0) / total) * 100}%`, background: colorMap[key] || 'var(--muted)', minWidth: '3px' }} />
        ))}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-0 text-xs">
        {ordered.map(key => (
          <span key={key} className="flex items-center gap-1">
            <span className="w-2 h-2 rounded-full" style={{ background: colorMap[key] || 'var(--muted)' }} />
            <span className="text-muted-foreground">{key}</span>
            <span className="font-mono text-foreground">{data[key]}</span>
          </span>
        ))}
      </div>
    </div>
  )
}

function RiskProfileCard({ profile }: { profile: AgentRiskProfile | null }) {
  const [showAllTools, setShowAllTools] = useState(false)
  if (!profile) {
    return (
      <div>
        <SectionHeader title="Risk Profile" description="Governance dimensions of tools this agent can access." />
        <div className="text-xs text-muted-foreground">Loading risk profile...</div>
      </div>
    )
  }
  const s = profile.summary
  const sortedTools = profile.tools ? [...profile.tools].sort((a, b) => {
    const riskOrder: Record<string, number> = { DESTRUCTIVE: 0, SENSITIVE: 1, LOW: 2 }
    return (riskOrder[a.riskTier] ?? 3) - (riskOrder[b.riskTier] ?? 3)
  }) : []

  return (
    <div>
      <SectionHeader title="Risk Profile" description="Governance dimensions of tools this agent can access.">
        <span className="text-xs text-muted-foreground font-mono">{profile.tools?.length || 0} tools</span>
      </SectionHeader>
      <DistributionBar label="Risk Tier" description="Operation type — destructive, sensitive, or low."
        data={s.byRisk || {}} colorMap={riskColor} order={['DESTRUCTIVE', 'SENSITIVE', 'LOW']} />
      <DistributionBar label="Blast Radius" description="Impact scope if something goes wrong."
        data={s.byBlastRadius || {}} colorMap={blastColor} order={['CRITICAL', 'HIGH', 'MEDIUM', 'LOW']} />
      <DistributionBar label="Data Sensitivity" description="What kind of data flows through."
        data={s.byDataSensitivity || {}} colorMap={dataColor} order={['PHI', 'PII', 'MINIMAL']} />
      <div className="text-xs text-muted-foreground mt-1 space-y-0.5">
        <div><span className="font-mono text-foreground">{s.irreversibleCount}</span> irreversible</div>
        <div><span className="font-mono text-foreground">{s.byAuthority?.ALWAYS || 0}</span> require authority</div>
      </div>
      {sortedTools.length > 0 && (
        <>
          <Button variant="link" className="text-xs h-auto p-0 mt-2" onClick={() => setShowAllTools(true)}>▸ all tools →</Button>
          <Sheet open={showAllTools} onOpenChange={setShowAllTools}>
            <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
              <SheetHeader className="px-6 pt-6 pb-4">
                <SheetTitle>Tool Risk Profile ({sortedTools.length} tools)</SheetTitle>
                <SheetDescription>Governance dimensions of all tools this agent can access.</SheetDescription>
              </SheetHeader>
              <div className="divide-y divide-border">
                {sortedTools.map(t => (
                  <div key={`${t.server}:${t.name}`} className="flex items-center gap-2 px-6 py-2.5 text-xs">
                    <span className="font-mono text-foreground truncate flex-1">{t.name}</span>
                    <span className="text-muted-foreground text-xs shrink-0">{t.server}</span>
                    <Badge className="text-xs px-1 py-0 shrink-0" style={{
                      background: `color-mix(in srgb, ${riskColor[t.riskTier] || 'var(--muted)'} 12%, transparent)`,
                      color: riskColor[t.riskTier] || 'var(--muted)', border: 'none',
                    }}>{t.riskTier}</Badge>
                    <span className="text-xs text-muted-foreground shrink-0">{t.blastRadius}</span>
                    <span className="text-xs shrink-0" style={{ color: t.reversible ? 'var(--green)' : 'var(--red)' }}>{t.reversible ? '✓' : '✕'}</span>
                    {t.dataSensitivity !== 'MINIMAL' && (
                      <Badge className="text-xs px-1 py-0 shrink-0" style={{
                        background: `color-mix(in srgb, ${dataColor[t.dataSensitivity] || 'var(--muted)'} 12%, transparent)`,
                        color: dataColor[t.dataSensitivity] || 'var(--muted)', border: 'none',
                      }}>{t.dataSensitivity}</Badge>
                    )}
                  </div>
                ))}
              </div>
            </SheetContent>
          </Sheet>
        </>
      )}
    </div>
  )
}

// ─── Compliance Trend Chart (inline SVG) ─────────────

function ComplianceTrendChart({ trend, band }: {
  trend: { date: string; score: number; band: string }[] | null; band: string
}) {
  if (!trend || trend.length < 2) {
    const W = 280, H = 100, PAD = 24
    const thresholds = [
      { y: PAD + ((1000 - 800) / 1000) * (H - PAD * 2), label: '800' },
      { y: PAD + ((1000 - 500) / 1000) * (H - PAD * 2), label: '500' },
      { y: PAD + ((1000 - 200) / 1000) * (H - PAD * 2), label: '200' },
    ]
    const dayLabels: string[] = []
    for (let i = 6; i >= 0; i--) {
      const d = new Date(Date.now() - i * 86400000)
      dayLabels.push(String(d.getDate()).padStart(2, '0'))
    }
    return (
      <div className="relative">
        <svg viewBox={`0 0 ${W} ${H}`} className="w-full opacity-40" style={{ maxHeight: '100px' }}>
          {thresholds.map(t => (
            <g key={t.label}>
              <line x1={PAD} y1={t.y} x2={W - PAD} y2={t.y} stroke="var(--border)" strokeWidth="0.5" strokeDasharray="3,3" />
              <text x={W - PAD + 2} y={t.y + 3} fontSize="7" fill="var(--muted)" fontFamily="monospace">{t.label}</text>
            </g>
          ))}
          {dayLabels.map((d, i) => (
            <text key={i} x={PAD + (i / 6) * (W - PAD * 2)} y={H - 4} fontSize="7" fill="var(--muted)" textAnchor="middle" fontFamily="monospace">{d}</text>
          ))}
        </svg>
        <div className="absolute inset-0 flex items-center justify-center">
          <span className="text-xs text-muted-foreground bg-background/80 px-2 py-1 rounded">Score recorded daily — trend appears after 2 days</span>
        </div>
      </div>
    )
  }

  const W = 280, H = 100, PAD = 24
  const color = bandColor[band] || 'var(--muted)'
  const points = trend.map((d, i) => ({
    x: PAD + (i / (trend.length - 1)) * (W - PAD * 2),
    y: PAD + ((1000 - d.score) / 1000) * (H - PAD * 2),
    score: d.score, date: d.date,
  }))
  const pathData = points.map((p, i) => `${i === 0 ? 'M' : 'L'} ${p.x} ${p.y}`).join(' ')
  const areaData = `${pathData} L ${points[points.length - 1].x} ${H - PAD} L ${points[0].x} ${H - PAD} Z`
  const thresholds = [
    { y: PAD + ((1000 - 800) / 1000) * (H - PAD * 2), label: '800' },
    { y: PAD + ((1000 - 500) / 1000) * (H - PAD * 2), label: '500' },
    { y: PAD + ((1000 - 200) / 1000) * (H - PAD * 2), label: '200' },
  ]
  return (
    <svg viewBox={`0 0 ${W} ${H}`} className="w-full" style={{ maxHeight: '100px' }}>
      {thresholds.map(t => (
        <g key={t.label}>
          <line x1={PAD} y1={t.y} x2={W - PAD} y2={t.y} stroke="var(--border)" strokeWidth="0.5" strokeDasharray="3,3" />
          <text x={W - PAD + 2} y={t.y + 3} fontSize="7" fill="var(--muted)" fontFamily="monospace">{t.label}</text>
        </g>
      ))}
      <path d={areaData} fill={color} opacity={0.08} />
      <path d={pathData} fill="none" stroke={color} strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
      {points.map((p, i) => <circle key={i} cx={p.x} cy={p.y} r="2.5" fill={color} stroke="var(--background)" strokeWidth="1" />)}
      {points.map((p, i) => <text key={i} x={p.x} y={H - 4} fontSize="7" fill="var(--muted)" textAnchor="middle" fontFamily="monospace">{p.date.slice(8, 10)}</text>)}
    </svg>
  )
}

function ComplianceTrendCard({ compliance }: { compliance: AgentCompliance | null }) {
  if (!compliance) {
    return (
      <div>
        <SectionHeader title="Governance Trend (7d)" description="How the agent's governance health has tracked over time." />
        <div className="text-xs text-muted-foreground">Loading...</div>
      </div>
    )
  }
  return (
    <div>
      <SectionHeader title="Governance Trend (7d)" description="How the agent's governance health has tracked over time." />
      <ComplianceTrendChart trend={compliance.trend} band={compliance.band} />
    </div>
  )
}

// ─── Model Cost Card ─────────────────────────────────

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}
function formatSpend(usd: number): string {
  if (usd >= 1) return `$${usd.toFixed(2)}`
  if (usd >= 0.01) return `$${usd.toFixed(4)}`
  if (usd > 0) return `$${usd.toFixed(6)}`
  return '$0.00'
}

function ModelCostCard({ usage, budget }: {
  usage: ModelUsageSummary | null; budget?: { dailyUsd: number; weeklyUsd: number; monthlyUsd: number; action: string }
}) {
  if (!usage || usage.total_calls === 0) {
    return (
      <div>
        <SectionHeader title="Model Cost (24h)" description="LLM calls, tokens, and spend vs budget." />
        <div className="text-xs text-muted-foreground">No model calls in last 24 hours.</div>
      </div>
    )
  }
  const dailySpend = usage.total_cost_usd
  const hasBudget = budget && budget.dailyUsd > 0
  const budgetPct = hasBudget ? (dailySpend / budget.dailyUsd) * 100 : 0
  const budgetColor = budgetPct > 80 ? 'var(--red)' : budgetPct > 50 ? 'var(--amber)' : 'var(--green)'

  return (
    <div>
      <SectionHeader title="Model Cost (24h)" description="LLM calls, tokens, and spend vs budget." />
      {hasBudget && (
        <div className="mb-2">
          <div className="flex justify-between text-xs mb-1">
            <span className="text-muted-foreground">Spend: <span className="font-mono text-foreground">{formatSpend(dailySpend)}</span> / {formatSpend(budget.dailyUsd)} daily</span>
            <span className="font-mono" style={{ color: budgetColor }}>{budgetPct.toFixed(0)}%</span>
          </div>
          <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden">
            <div className="h-full rounded-full transition-all" style={{ width: `${Math.min(budgetPct, 100)}%`, background: budgetColor }} />
          </div>
        </div>
      )}
      <div className="divide-y divide-border/50">
        <div className="flex justify-between py-1.5 text-xs">
          <span className="text-muted-foreground">Calls</span>
          <span className="font-mono text-foreground">{usage.total_calls}</span>
        </div>
        <div className="flex justify-between py-1.5 text-xs">
          <span className="text-muted-foreground">Tokens</span>
          <span className="font-mono">{formatTokens(usage.total_input_tokens)} in / {formatTokens(usage.total_output_tokens)} out</span>
        </div>
        {!hasBudget && (
          <div className="flex justify-between py-1.5 text-xs">
            <span className="text-muted-foreground">Cost</span>
            <span className="font-mono" style={{ color: 'var(--amber)' }}>{formatSpend(dailySpend)}</span>
          </div>
        )}
      </div>
      {usage.by_model && Object.keys(usage.by_model).length > 0 && (
        <div className="mt-3">
          <div className="text-xs text-muted-foreground font-semibold mb-1">Top Models</div>
          <div className="divide-y divide-border/50">
            {Object.entries(usage.by_model).sort(([, a], [, b]) => b.cost_usd - a.cost_usd).slice(0, 5).map(([model, stats]) => (
              <div key={model} className="flex items-center justify-between py-1.5 text-xs">
                <span className="font-mono text-foreground truncate mr-2">{model}</span>
                <span className="text-muted-foreground font-mono shrink-0">{stats.calls} &middot; {formatSpend(stats.cost_usd)}</span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

// ─── Main Ops Tab Component ──────────────────────────

export function AgentOperationsV2({ agent, entries, servers }: {
  agent: AgentConfig; entries: Entry[]; servers: Server[]
}) {
  const [compliance, setCompliance] = useState<AgentCompliance | null>(null)
  const [drift, setDrift] = useState<AgentDrift | null>(null)
  const [coverage, setCoverage] = useState<AgentCoverage | null>(null)
  const [riskProfile, setRiskProfile] = useState<AgentRiskProfile | null>(null)
  const [auditStats, setAuditStats] = useState<AuditStatsResponse | null>(null)
  const [modelUsage, setModelUsage] = useState<ModelUsageSummary | null>(null)
  // Phase 1: new detection data
  const [errorCorrelations, setErrorCorrelations] = useState<AgentErrorCorrelations | null>(null)
  const [workflows, setWorkflows] = useState<AgentWorkflows | null>(null)
  const [alertsData, setAlertsData] = useState<AlertsResponse | null>(null)
  const [decisionQuality, setDecisionQuality] = useState<DecisionQuality | null>(null)
  const [capability, setCapability] = useState<CapabilityProfile | null>(null)
  const [safetyRails, setSafetyRails] = useState<SafetyRailsResponse | null>(null)

  useEffect(() => {
    const from24h = new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString()
    Promise.all([
      fetchAgentCompliance(agent.id).catch(() => null),
      fetchAgentDrift(agent.id).catch(() => null),
      fetchAgentCoverage(agent.id).catch(() => null),
      fetchAgentRiskProfile(agent.id).catch(() => null),
      fetchAuditStats(from24h, agent.id).catch(() => null),
      fetchModelUsageSummary({ agent: agent.id }).catch(() => null),
      // Phase 1 fetches
      fetchAgentErrorCorrelations(agent.id).catch(() => null),
      fetchAgentWorkflows(agent.id).catch(() => null),
      fetchRecentAlerts(agent.id).catch(() => null),
      fetchDecisionQuality(agent.id).catch(() => null),
      fetchCapabilityProfile(agent.id).catch(() => null),
      fetchSafetyRails(agent.id).catch(() => null),
    ]).then(([comp, dr, cov, rp, stats, mu, ec, wf, al, dq, cap, sr]) => {
      setCompliance(comp); setDrift(dr); setCoverage(cov)
      setRiskProfile(rp); setAuditStats(stats); setModelUsage(mu)
      setErrorCorrelations(ec); setWorkflows(wf); setAlertsData(al)
      setDecisionQuality(dq); setCapability(cap); setSafetyRails(sr)
    })
  }, [agent.id])

  useEffect(() => {
    const interval = setInterval(() => {
      fetchAgentCompliance(agent.id).then(setCompliance).catch(() => {})
      fetchAgentDrift(agent.id).then(setDrift).catch(() => {})
    }, 60_000)
    return () => clearInterval(interval)
  }, [agent.id])

  // Check if progressive-disclosure cards have data (defend against null arrays from backend)
  const hasWorkflows = workflows && ((workflows.observed?.length ?? 0) > 0 || (workflows.expected?.length ?? 0) > 0)
  const hasErrorCorrelations = errorCorrelations && (errorCorrelations.patterns?.length ?? 0) > 0

  return (
    <div>
      {/* Agent Governance Score + pillar breakdown */}
      {compliance && (
        <div className="flex items-center mb-5">
          <OpsStatChip value={compliance.score} suffix="/ 1000" label={compliance.band}
            description="Governance Score"
            color={compliance.score > 800 ? 'var(--green)' : compliance.score > 500 ? 'var(--amber)' : 'var(--red)'} />
          <span className="text-lg text-muted-foreground/40 shrink-0 font-light">&#123;</span>
          <OpsStatChip value={compliance.components.tool_governance} suffix="/ 400" label="tool governance"
            description="Governed high-risk tools"
            color={compliance.components.tool_governance > 280 ? 'var(--green)' : compliance.components.tool_governance > 160 ? 'var(--amber)' : 'var(--red)'} />
          <span className="text-sm text-muted-foreground/40 shrink-0">+</span>
          <OpsStatChip value={compliance.components.signal_safety} suffix="/ 300" label="signal safety"
            description="Inverse of signal rate"
            color={compliance.components.signal_safety > 210 ? 'var(--green)' : compliance.components.signal_safety > 120 ? 'var(--amber)' : 'var(--red)'} />
          <span className="text-sm text-muted-foreground/40 shrink-0">+</span>
          <OpsStatChip value={compliance.components.ops_readiness} suffix="/ 300" label="ops readiness"
            description="Auth, baselines, budget, scoping"
            color={compliance.components.ops_readiness > 210 ? 'var(--green)' : compliance.components.ops_readiness > 120 ? 'var(--amber)' : 'var(--red)'} />
          <span className="text-lg text-muted-foreground/40 shrink-0 font-light">&#125;</span>
        </div>
      )}

      {/* ═══ BEHAVIORAL INTELLIGENCE ═══ */}
      <SectionGroupHeader title="Behavioral Intelligence" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        <DriftCard drift={drift} />
        <SafetyRailsCard safetyRails={safetyRails} />
      </div>
      {(hasWorkflows || hasErrorCorrelations) && (
        <div className="grid grid-cols-2 gap-8 mb-7">
          {hasWorkflows && <WorkflowPatternsCard workflows={workflows} />}
          {hasErrorCorrelations && <ErrorCorrelationCard correlations={errorCorrelations} />}
        </div>
      )}

      {/* ═══ EVALS ═══ */}
      <SectionGroupHeader title="Evals" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        <DecisionQualityCard quality={decisionQuality} />
        <CapabilityProfileCard capability={capability} />
      </div>

      {/* ═══ GOVERNANCE ═══ */}
      <SectionGroupHeader title="Governance" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        <CoverageCard coverage={coverage} checks={compliance?.checks} />
        <RiskProfileCard profile={riskProfile} />
      </div>

      {/* ═══ ACTIVITY ═══ */}
      <SectionGroupHeader title="Activity" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        <ActivityCard agentId={agent.id} stats={auditStats} entries={entries} servers={servers} />
        <AlertsCard alerts={alertsData} />
      </div>

      {/* ═══ TRENDS ═══ */}
      <SectionGroupHeader title="Trends" />
      <div className="grid grid-cols-2 gap-8">
        <ComplianceTrendCard compliance={compliance} />
        <ModelCostCard usage={modelUsage} budget={agent.budget} />
      </div>
    </div>
  )
}
