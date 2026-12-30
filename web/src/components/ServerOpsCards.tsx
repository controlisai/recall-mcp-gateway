import { useState, useEffect } from 'react'
import { SectionHeader } from '@/components/ui/section-header'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  fetchAuditStats,
  fetchToolReliability,
  fetchSchemaChanges,
  fetchServerCorrelations,
  fetchErrorCategories,
  fetchRecommendations,
  applyRecommendation,
  dismissRecommendation,
  fetchRuleStats,
  type AuditStatsResponse,
  type RuleEntry,
  type BaselineEntry,
  type ToolReliabilityResult,
  type SchemaChange,
  type CorrelationEvent,
  type Recommendation,
  type RuleStatsResult,
} from '@/lib/api'
import type { Server, ToolProfile, ConnectionEvent } from '@/lib/types'

// ─── Shared colors ───────────────────────────────────

const riskColor: Record<string, string> = { DESTRUCTIVE: 'var(--red)', SENSITIVE: 'var(--amber)', LOW: 'var(--green)' }
const blastColor: Record<string, string> = { CRITICAL: 'var(--red)', HIGH: 'var(--red)', MEDIUM: 'var(--amber)', LOW: 'var(--green)' }
const dataColor: Record<string, string> = { PHI: 'var(--purple)', PII: 'var(--amber)', MINIMAL: 'var(--muted)' }
const errorCatColor: Record<string, string> = {
  timeout: 'var(--amber)', auth_error: 'var(--red)', circuit_open: 'var(--red)',
  network: 'var(--purple)', session_error: 'var(--muted-foreground)', application_error: 'var(--primary)',
  unknown: 'var(--muted)',
}
const errorCatLabel: Record<string, string> = {
  timeout: 'Timeout', auth_error: 'Auth', circuit_open: 'Circuit',
  network: 'Network', session_error: 'Session', application_error: 'Application',
  unknown: 'Unknown',
}

function matchesToolGlob(pattern: string, toolName: string): boolean {
  if (pattern === toolName) return true
  if (pattern?.includes('*')) {
    try { return new RegExp('^' + pattern.replace(/\*/g, '.*') + '$').test(toolName) } catch { /* ignore */ }
  }
  return false
}

// ─── Reusable: Distribution Bar ──────────────────────

export function DistributionBar({ data, colorMap, label, description, order }: {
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

// ─── Reusable: Activity Bar ──────────────────────────

export function ActivityBar({ label, description, emptyMessage, segments }: {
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

// ─── Reusable: Hourly Chart ──────────────────────────

export function HourlyChart({ buckets }: { buckets: { hour: string; total: number; errors: number }[] | null }) {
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

// ─── Section Group Header (matches AgentOpsCards pattern) ─

function SectionGroupHeader({ title }: { title: string }) {
  return (
    <div className="flex items-center gap-3 mb-4">
      <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">{title}</span>
      <div className="flex-1 h-px bg-border" />
    </div>
  )
}

// ─── Server Operations Component ─────────────────────

function eventDot(evt: ConnectionEvent) {
  const t = evt.type
  if (t === 'connected') return { symbol: '●', color: 'var(--green)' }
  if (t === 'disconnected' || t === 'error' || t === 'circuit_open') return { symbol: '●', color: 'var(--red)' }
  if (t === 'reconnecting' || t === 'circuit_half_open') return { symbol: '●', color: 'var(--amber)' }
  return { symbol: '·', color: 'var(--muted)' }
}

function timeAgo(ts: string): string {
  const diff = Date.now() - new Date(ts).getTime()
  if (diff < 60_000) return `${Math.floor(diff / 1000)}s ago`
  if (diff < 3600_000) return `${Math.floor(diff / 60_000)}m ago`
  if (diff < 86400_000) return `${Math.floor(diff / 3600_000)}h ago`
  return `${Math.floor(diff / 86400_000)}d ago`
}

export default function ServerOperations({ server, tools, baselines, rules }: {
  server: Server
  tools: ToolProfile[]
  baselines: BaselineEntry[]
  rules: RuleEntry[]
}) {
  const [auditStats, setAuditStats] = useState<AuditStatsResponse | null>(null)
  const [prevAuditStats, setPrevAuditStats] = useState<AuditStatsResponse | null>(null)
  const [toolReliability, setToolReliability] = useState<ToolReliabilityResult | null>(null)
  const [schemaChanges, setSchemaChanges] = useState<SchemaChange[]>([])
  const [correlations, setCorrelations] = useState<CorrelationEvent[]>([])
  const [errorCategories, setErrorCategories] = useState<Record<string, number> | null>(null)
  const [recommendations, setRecommendations] = useState<Recommendation[]>([])
  const [ruleStats, setRuleStats] = useState<RuleStatsResult | null>(null)
  const [showBaselineDetail, setShowBaselineDetail] = useState(false)
  const [showUngovernedSheet, setShowUngovernedSheet] = useState(false)
  const [showConnectionSheet, setShowConnectionSheet] = useState(false)

  useEffect(() => {
    const now = Date.now()
    const from24h = new Date(now - 24 * 60 * 60 * 1000).toISOString()
    const from48h = new Date(now - 48 * 60 * 60 * 1000).toISOString()

    // Current period
    fetchAuditStats(from24h, undefined, server.name).then(setAuditStats).catch(() => null)
    // Previous period for trend comparison
    fetchAuditStats(from48h, undefined, server.name, from24h).then(setPrevAuditStats).catch(() => null)
    fetchToolReliability(server.name).then(setToolReliability).catch(() => null)
    fetchSchemaChanges(server.name).then(r => setSchemaChanges(r.changes ?? [])).catch(() => {})
    fetchServerCorrelations(server.name).then(r => setCorrelations(r.events ?? [])).catch(() => {})
    fetchErrorCategories(server.name, from24h).then(r => setErrorCategories(r.categories)).catch(() => null)
    // Recommendations filtered to this server's tools
    const serverToolNames = new Set(tools.map(t => t.name))
    fetchRecommendations().then(r => {
      const filtered = (r.recommendations || []).filter(rec => {
        if (!rec.suggestedRule) return false
        if (rec.suggestedRule.server === server.name) return true
        if (rec.suggestedRule.tool && serverToolNames.has(rec.suggestedRule.tool)) return true
        return false
      })
      setRecommendations(filtered.slice(0, 3))
    }).catch(() => {})
    // Rule effectiveness
    fetchRuleStats('7d').then(setRuleStats).catch(() => null)
  }, [server.name]) // eslint-disable-line react-hooks/exhaustive-deps

  // Health metrics
  const circuitState = server.circuit_state || 'closed'
  const circuitColor = circuitState === 'closed' ? 'var(--green)' : circuitState === 'half_open' ? 'var(--amber)' : 'var(--red)'

  // Trend computation (Enhancement 1)
  const computeTrend = (current: number, previous: number): { arrow: string; color: string } | null => {
    if (!previous || previous === 0) return null
    const change = (current - previous) / previous
    if (change > 0.1) return { arrow: '↑', color: 'var(--red)' }
    if (change < -0.1) return { arrow: '↓', color: 'var(--green)' }
    return { arrow: '→', color: 'var(--muted-foreground)' }
  }
  const latencyTrend = prevAuditStats ? computeTrend(auditStats?.avgLatencyMs || 0, prevAuditStats.avgLatencyMs || 0) : null
  const prevErrRate = prevAuditStats && prevAuditStats.totalCount > 0 ? prevAuditStats.errorCount / prevAuditStats.totalCount : 0
  const currErrRate = auditStats && auditStats.totalCount > 0 ? auditStats.errorCount / auditStats.totalCount : 0
  const errorTrend = prevAuditStats ? computeTrend(currErrRate, prevErrRate) : null

  // Risk profile from tool governance dimensions
  const riskDist: Record<string, number> = {}
  const blastDist: Record<string, number> = {}
  const dataDist: Record<string, number> = {}
  let irreversibleCount = 0
  for (const t of tools) {
    riskDist[t.riskTier || 'LOW'] = (riskDist[t.riskTier || 'LOW'] || 0) + 1
    blastDist[t.blastRadius || 'LOW'] = (blastDist[t.blastRadius || 'LOW'] || 0) + 1
    dataDist[t.dataSensitivity || 'MINIMAL'] = (dataDist[t.dataSensitivity || 'MINIMAL'] || 0) + 1
    if (t.reversible === false) irreversibleCount++
  }

  // Governance coverage for this server
  const governed = tools.filter(t => {
    for (const r of rules) {
      if (r.tool === '*') continue
      if (matchesToolGlob(r.tool, t.name)) return true
    }
    return false
  })
  const highRiskTools = tools.filter(t => t.riskTier === 'DESTRUCTIVE' || t.riskTier === 'SENSITIVE')
  const governedHighRisk = highRiskTools.filter(t => governed.includes(t))
  const ungovernedHighRisk = highRiskTools.filter(t => !governed.includes(t))
  const coveragePct = tools.length > 0 ? (governed.length / tools.length) * 100 : 0
  const highRiskPct = highRiskTools.length > 0 ? (governedHighRisk.length / highRiskTools.length) * 100 : 0
  const coverageColor = coveragePct >= 80 ? 'var(--green)' : coveragePct >= 50 ? 'var(--amber)' : 'var(--red)'

  // Rule effectiveness for this server's tools (Enhancement 2B)
  const serverRuleStats = ruleStats?.rules.filter(rs => {
    return tools.some(t => matchesToolGlob(rs.tool, t.name))
  }) || []
  const activeServerRules = serverRuleStats.filter(r => r.status === 'ACTIVE').length
  const deadServerRules = serverRuleStats.filter(r => r.status === 'DEAD').length
  const frictionServerRules = serverRuleStats.filter(r => r.status === 'HIGH_FRICTION').length

  // Baselines
  const learned = baselines.filter(b => b.baseline?.baselineSource === 'learned').length
  const totalBl = baselines.length

  // Recommendation actions
  const handleApplyRec = async (id: string) => {
    try {
      await applyRecommendation(id)
      setRecommendations(prev => prev.filter(r => r.id !== id))
    } catch { /* ignore */ }
  }
  const handleDismissRec = async (id: string) => {
    try {
      await dismissRecommendation(id)
      setRecommendations(prev => prev.filter(r => r.id !== id))
    } catch { /* ignore */ }
  }

  return (
    <div>
      {/* Health strip (Enhancement 1: trend arrows) */}
      <div className="flex items-center gap-4 mb-5 text-xs">
        <span className="flex items-center gap-1.5">
          <span className="w-2 h-2 rounded-full" style={{ background: circuitColor }} />
          <span className="text-foreground font-medium">{server.status === 'connected' ? 'Connected' : server.status}</span>
        </span>
        {server.meanLatencyMs != null && server.meanLatencyMs > 0 && (
          <span className="text-muted-foreground font-mono">
            {Math.round(server.meanLatencyMs)}ms avg
            {latencyTrend && <span className="ml-0.5" style={{ color: latencyTrend.color }}>{latencyTrend.arrow}</span>}
          </span>
        )}
        {server.errorRate != null && server.errorRate > 0.01 && (
          <span className="font-mono" style={{ color: 'var(--red)' }}>
            {(server.errorRate * 100).toFixed(0)}% err
            {errorTrend && <span className="ml-0.5" style={{ color: errorTrend.color }}>{errorTrend.arrow}</span>}
          </span>
        )}
        <span className="text-muted-foreground">circuit: <span className="font-mono" style={{ color: circuitColor }}>{circuitState}</span></span>
        {server.reconnect_count > 0 && (
          <span className="text-muted-foreground">{server.reconnect_count} reconnect{server.reconnect_count !== 1 ? 's' : ''}</span>
        )}
        {/* Enhancement 6: clickable baseline toggle */}
        {totalBl > 0 && (
          <span className="text-muted-foreground cursor-pointer hover:text-foreground transition-colors select-none"
                onClick={() => setShowBaselineDetail(prev => !prev)}>
            baselines: {learned}/{totalBl} learned {showBaselineDetail ? '▾' : '▸'}
          </span>
        )}
      </div>

      {/* Enhancement 6: Baseline Readiness Detail (expandable) */}
      {showBaselineDetail && baselines.length > 0 && (
        <div className="mb-4 p-3 border border-border/30 rounded-md" style={{ background: 'color-mix(in srgb, var(--muted) 5%, transparent)' }}>
          <div className="text-xs text-muted-foreground font-semibold mb-2">Baseline Learning Progress</div>
          <div className="divide-y divide-border/30">
            {baselines.map(b => {
              const pct = Math.min((b.baseline.sampleCount / 50) * 100, 100)
              const isReady = b.baseline.baselineReady
              return (
                <div key={`${b.agentId}:${b.tool}`} className="flex items-center justify-between py-1.5 text-xs">
                  <div className="flex items-center gap-2 min-w-0">
                    <span className="font-mono text-foreground truncate">{b.tool}</span>
                    <span className="text-muted-foreground truncate">({b.agentId})</span>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <div className="w-16 h-1.5 rounded-full overflow-hidden" style={{ background: 'color-mix(in srgb, var(--muted) 30%, transparent)' }}>
                      <div className="h-full rounded-full" style={{
                        width: `${pct}%`,
                        background: isReady ? 'var(--green)' : 'var(--amber)'
                      }} />
                    </div>
                    <span className="font-mono text-muted-foreground w-8 text-right">{b.baseline.sampleCount}/50</span>
                    {isReady ? (
                      <Badge className="text-[10px] px-1 py-0" style={{ background: 'color-mix(in srgb, var(--green) 12%, transparent)', color: 'var(--green)', border: 'none' }}>READY</Badge>
                    ) : (
                      <span className="text-muted-foreground text-[10px] w-10">learning</span>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {/* ═══ GOVERNANCE ═══ */}
      <SectionGroupHeader title="Governance" />

      <div className="grid grid-cols-2 gap-8 mb-7">
        {/* Risk Profile */}
        <div>
          <SectionHeader title="Risk Profile" description="Governance dimensions of tools on this server.">
            <span className="text-xs text-muted-foreground font-mono">{tools.length} tools</span>
          </SectionHeader>
          <DistributionBar label="Risk Tier" description="Operation type — destructive (delete/drop), sensitive (write/execute), or low (read-only)."
            data={riskDist} colorMap={riskColor} order={['DESTRUCTIVE', 'SENSITIVE', 'LOW']} />
          <DistributionBar label="Blast Radius" description="Impact scope if something goes wrong — from single record to entire system."
            data={blastDist} colorMap={blastColor} order={['CRITICAL', 'HIGH', 'MEDIUM', 'LOW']} />
          <DistributionBar label="Data Sensitivity" description="What kind of data flows through — PHI (health), PII (personal), or minimal."
            data={dataDist} colorMap={dataColor} order={['PHI', 'PII', 'MINIMAL']} />
          <div className="text-xs text-muted-foreground mt-1">
            <span className="font-mono text-foreground">{irreversibleCount}</span> irreversible
          </div>
        </div>

        {/* Governance Coverage (Enhancement 2: ungoverned tools + rule effectiveness) */}
        <div>
          <SectionHeader title="Governance Coverage" description="Percentage of this server's tools with governance rules.">
            <span className="font-mono text-lg font-bold" style={{ color: coverageColor }}>{coveragePct.toFixed(0)}%</span>
          </SectionHeader>
          <div className="h-1.5 rounded-full bg-muted/30 overflow-hidden mb-1.5">
            <div className="h-full rounded-full transition-all" style={{ width: `${Math.max(coveragePct, 1)}%`, background: coverageColor }} />
          </div>
          <div className="text-xs text-muted-foreground mb-1">{governed.length} of {tools.length} tools governed</div>
          {highRiskTools.length > 0 && (
            <div className="text-xs mb-3">
              <div className="text-muted-foreground font-semibold mb-0.5">High-risk tools</div>
              <div className="text-xs text-muted-foreground mb-1">DESTRUCTIVE and SENSITIVE tools on this server.</div>
              <span className="font-mono" style={{ color: highRiskPct >= 80 ? 'var(--green)' : highRiskPct >= 50 ? 'var(--amber)' : 'var(--red)' }}>
                {governedHighRisk.length} of {highRiskTools.length} governed ({highRiskPct.toFixed(0)}%)
              </span>
              {/* Ungoverned high-risk tools — link to Sheet */}
              {ungovernedHighRisk.length > 0 ? (
                <>
                  <div className="mt-1">
                    <Button variant="link" className="text-xs h-auto p-0" onClick={() => setShowUngovernedSheet(true)}>
                      View {ungovernedHighRisk.length} ungoverned tool{ungovernedHighRisk.length !== 1 ? 's' : ''} →
                    </Button>
                  </div>
                  <Sheet open={showUngovernedSheet} onOpenChange={setShowUngovernedSheet}>
                    <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
                      <SheetHeader className="px-6 pt-6 pb-4">
                        <SheetTitle>Ungoverned High-Risk Tools ({ungovernedHighRisk.length})</SheetTitle>
                        <SheetDescription>DESTRUCTIVE and SENSITIVE tools without governance rules on this server.</SheetDescription>
                      </SheetHeader>
                      <div className="divide-y divide-border">
                        {ungovernedHighRisk.map(t => {
                          const rt = t.riskTier || 'LOW'
                          const br = t.blastRadius || 'LOW'
                          return (
                            <div key={t.name} className="flex items-center gap-2 px-6 py-2.5 text-xs">
                              <span className="font-mono text-foreground truncate flex-1">{t.name}</span>
                              <Badge className="text-[10px] px-1 py-0 shrink-0" style={{ background: `color-mix(in srgb, ${riskColor[rt] || 'var(--muted)'} 12%, transparent)`, color: riskColor[rt] || 'var(--muted)', border: 'none' }}>{rt}</Badge>
                              <Badge className="text-[10px] px-1 py-0 shrink-0" style={{ background: `color-mix(in srgb, ${blastColor[br] || 'var(--muted)'} 12%, transparent)`, color: blastColor[br] || 'var(--muted)', border: 'none' }}>{br}</Badge>
                            </div>
                          )
                        })}
                      </div>
                    </SheetContent>
                  </Sheet>
                </>
              ) : highRiskTools.length > 0 && (
                <div className="mt-1" style={{ color: 'var(--green)' }}>All high-risk tools have governance rules.</div>
              )}
            </div>
          )}
          {/* Enhancement 2B: Rule effectiveness summary */}
          {serverRuleStats.length > 0 && (
            <div className="text-xs mt-2 pt-2 border-t border-border/30">
              <div className="text-muted-foreground font-semibold mb-0.5">Rule Effectiveness (7d)</div>
              <div className="flex gap-3 text-muted-foreground">
                <span><span className="font-mono" style={{ color: 'var(--green)' }}>{activeServerRules}</span> active</span>
                {deadServerRules > 0 && <span><span className="font-mono text-muted-foreground">{deadServerRules}</span> dead</span>}
                {frictionServerRules > 0 && <span><span className="font-mono" style={{ color: 'var(--amber)' }}>{frictionServerRules}</span> high friction</span>}
              </div>
              {ruleStats?.summary && ruleStats.summary.governanceROI > 0 && (
                <div className="text-muted-foreground mt-0.5">ROI: <span className="font-mono text-foreground">{(ruleStats.summary.governanceROI * 100).toFixed(0)}%</span> of calls matched a rule</div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Enhancement 5: Server-Scoped Recommendations (progressive disclosure) */}
      {recommendations.length > 0 && (
        <div className="grid grid-cols-2 gap-8 mb-7">
          {/* Recommendations split across 2 columns */}
          {[0, 1].map(col => (
            <div key={col}>
              {col === 0 && (
                <SectionHeader title="Recommendations" description="Suggested governance actions for this server's tools.">
                  <span className="text-xs font-mono text-muted-foreground">{recommendations.length}</span>
                </SectionHeader>
              )}
              {col === 1 && <div className="h-[33px]" /> /* spacer to align with left header */}
              <div className="divide-y divide-border/50">
                {recommendations.filter((_, i) => i % 2 === col).map(rec => {
                  const sevColor = rec.severity === 'critical' ? 'var(--red)' : rec.severity === 'warning' ? 'var(--amber)' : 'var(--primary)'
                  return (
                    <div key={rec.id} className="py-2 text-xs">
                      <div className="flex items-center gap-2">
                        <Badge className="text-[10px] px-1 py-0 shrink-0" style={{ background: `color-mix(in srgb, ${sevColor} 12%, transparent)`, color: sevColor, border: 'none' }}>{rec.severity}</Badge>
                        <span className="font-medium text-foreground truncate">{rec.title}</span>
                        <div className="flex gap-1 shrink-0 ml-auto">
                          <Button size="sm" className="h-5 text-[10px] px-1.5" onClick={() => handleApplyRec(rec.id)}>Apply</Button>
                          <Button size="sm" variant="ghost" className="h-5 text-[10px] px-1.5" onClick={() => handleDismissRec(rec.id)}>Dismiss</Button>
                        </div>
                      </div>
                      {rec.evidence && <div className="text-muted-foreground mt-0.5 truncate">{rec.evidence}</div>}
                    </div>
                  )
                })}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* ═══ OPERATIONS ═══ */}
      <SectionGroupHeader title="Operations" />

      <div className="grid grid-cols-2 gap-8 mb-7">
        {/* Call Activity (left column) */}
        <div>
          <SectionHeader title="Call Activity (24h)" description="Tool call decisions for all agents calling this server.">
            <span className="font-mono text-sm text-foreground">
              {auditStats?.totalCount || 0} calls
              {(auditStats?.totalCount || 0) > 0 && (
                <span className="text-muted-foreground text-xs ml-1.5">
                  · {auditStats?.uniqueTools || 0} tools · {auditStats?.uniqueAgents || 0} agents
                </span>
              )}
            </span>
          </SectionHeader>
          <HourlyChart buckets={auditStats?.hourlyActivity || null} />
          <div className="space-y-3">
            <ActivityBar label="Decisions" description="Governance decisions for tool calls on this server."
              emptyMessage="No call data in the last 24 hours."
              segments={[
                { label: 'Allowed', value: Math.max((auditStats?.totalCount || 0) - (auditStats?.blockedCount || 0), 0), color: 'var(--green)' },
                { label: 'Blocked', value: auditStats?.blockedCount || 0, color: 'var(--red)' },
              ]} />
            {auditStats?.byOutcome && Object.keys(auditStats.byOutcome).length > 0 && (
              <ActivityBar label="Outcomes" description="Upstream response status for forwarded calls."
                emptyMessage="No outcome data yet."
                segments={[
                  { label: 'Success', value: auditStats.byOutcome['SUCCESS'] || 0, color: 'var(--green)' },
                  { label: 'Failure', value: auditStats.byOutcome['FAILURE'] || 0, color: 'var(--amber)' },
                  { label: 'Error', value: auditStats.byOutcome['ERROR'] || 0, color: 'var(--red)' },
                ]} />
            )}
            {/* Error Category Breakdown */}
            {auditStats && auditStats.errorCount > 0 && errorCategories && (
              (() => {
                const totalCats = Object.values(errorCategories).reduce((s, v) => s + v, 0)
                if (totalCats === 0) return (
                  <div className="text-xs text-muted-foreground">Error categories unavailable.</div>
                )
                const segments = Object.entries(errorCategories)
                  .filter(([, v]) => v > 0)
                  .map(([k, v]) => ({ label: errorCatLabel[k] || k, value: v, color: errorCatColor[k] || 'var(--muted)' }))
                return <ActivityBar label="Error Categories" description="Breakdown of errors by root cause."
                  emptyMessage="" segments={segments} />
              })()
            )}
            <div>
              <div className="text-xs text-muted-foreground font-semibold mb-0.5">Signals</div>
              <div className="text-xs text-muted-foreground mb-1">Auto-detected sensitive content in tool arguments and results on this server.</div>
              {auditStats?.signalCounts && Object.values(auditStats.signalCounts).some(v => v > 0) ? (
                <>
                  <div className="flex gap-3 text-xs text-muted-foreground">
                    {Object.entries(auditStats.signalCounts).filter(([,v]) => v > 0).map(([k, v]) => (
                      <span key={k}>{k}: <span className="font-mono" style={{ color: k === 'credential' ? 'var(--red)' : 'var(--amber)' }}>{v}</span></span>
                    ))}
                  </div>
                  {/* Signal Hotspots — top tools by signal count */}
                  {auditStats.topSignalTools && auditStats.topSignalTools.length > 0 && (
                    <div className="mt-1.5 divide-y divide-border/30">
                      {auditStats.topSignalTools.slice(0, 3).map((st, i) => (
                        <div key={i} className="flex items-center justify-between py-1 text-xs">
                          <span className="font-mono text-foreground truncate mr-2">{st.tool}</span>
                          <div className="flex items-center gap-2 shrink-0">
                            <Badge className="text-[10px] px-1 py-0" style={{ background: `color-mix(in srgb, ${st.category === 'credential' ? 'var(--red)' : 'var(--amber)'} 12%, transparent)`, color: st.category === 'credential' ? 'var(--red)' : 'var(--amber)', border: 'none' }}>{st.category}</Badge>
                            <span className="font-mono text-muted-foreground">{st.count}</span>
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </>
              ) : (
                <div className="text-xs text-muted-foreground">No signals detected on this server.</div>
              )}
            </div>
          </div>
        </div>

        {/* Top Callers + Top Tools + Connection History (right column) */}
        <div>
          <SectionHeader title="Top Callers" description="Agents with the most tool calls to this server." />
          {auditStats?.topAgents && auditStats.topAgents.length > 0 ? (
            <div className="divide-y divide-border/50">
              {auditStats.topAgents.slice(0, 5).map(a => {
                const errRate = a.count > 0 ? (a.errors / a.count) : 0
                return (
                  <div key={a.id} className="flex items-center justify-between py-1.5 text-xs">
                    <span className="font-mono text-foreground truncate mr-2">{a.id}</span>
                    <div className="flex items-center gap-2 shrink-0">
                      <span className="text-muted-foreground font-mono">{a.count} calls</span>
                      {errRate > 0.01 && (
                        <span className="font-mono" style={{ color: errRate > 0.1 ? 'var(--red)' : 'var(--amber)' }}>{(errRate * 100).toFixed(0)}% err</span>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          ) : (
            <div className="text-xs text-muted-foreground">No caller data in the last 24 hours.</div>
          )}

          <div className="mt-5">
            <SectionHeader title="Top Tools" description="Most-called tools on this server." />
            {auditStats?.topTools && auditStats.topTools.length > 0 ? (
              <div className="divide-y divide-border/50">
                {auditStats.topTools.slice(0, 5).map(t => {
                  const errRate = t.count > 0 ? ((t.errors || 0) / t.count) : 0
                  return (
                    <div key={t.name} className="flex items-center justify-between py-1.5 text-xs">
                      <span className="font-mono text-foreground truncate mr-2">{t.name}</span>
                      <div className="flex items-center gap-2 shrink-0">
                        <span className="text-muted-foreground font-mono">{t.count} calls</span>
                        {errRate > 0.01 && (
                          <span className="font-mono" style={{ color: errRate > 0.1 ? 'var(--red)' : 'var(--amber)' }}>{(errRate * 100).toFixed(0)}% err</span>
                        )}
                      </div>
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="text-xs text-muted-foreground">No tool activity in the last 24 hours.</div>
            )}
          </div>

          <div className="mt-5">
            <SectionHeader title="Connection History" description="Connection events — connects, disconnects, idle timeouts, circuit state changes.">
              {server.events && server.events.length > 5 && (
                <Button variant="link" className="text-xs h-auto p-0" onClick={() => setShowConnectionSheet(true)}>
                  View all {server.events.length} →
                </Button>
              )}
            </SectionHeader>
            {server.events && server.events.length > 0 ? (
              <div className="flex flex-col gap-1.5">
                {server.events.slice(-5).reverse().map((evt: ConnectionEvent, i: number) => {
                  const dot = eventDot(evt)
                  return (
                    <div key={i} className="flex items-center gap-2 text-xs">
                      <span className="w-3.5 text-center font-mono" style={{ color: dot.color }}>{dot.symbol}</span>
                      <span className="text-muted-foreground font-mono min-w-[50px]">{timeAgo(evt.timestamp)}</span>
                      <span style={{ color: dot.color }}>{evt.type.replace(/_/g, ' ')}</span>
                      {evt.details && <span className="text-muted-foreground truncate">{evt.details}</span>}
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="text-xs text-muted-foreground">No connection events recorded.</div>
            )}
            <Sheet open={showConnectionSheet} onOpenChange={setShowConnectionSheet}>
              <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
                <SheetHeader className="px-6 pt-6 pb-4">
                  <SheetTitle>Connection History ({server.events?.length || 0})</SheetTitle>
                  <SheetDescription>All connection events for {server.name}.</SheetDescription>
                </SheetHeader>
                <div className="divide-y divide-border">
                  {(server.events || []).slice().reverse().map((evt: ConnectionEvent, i: number) => {
                    const dot = eventDot(evt)
                    return (
                      <div key={i} className="flex items-center gap-2 px-6 py-2 text-xs">
                        <span className="w-3.5 text-center font-mono" style={{ color: dot.color }}>{dot.symbol}</span>
                        <span className="text-muted-foreground font-mono min-w-[50px]">{timeAgo(evt.timestamp)}</span>
                        <span style={{ color: dot.color }}>{evt.type.replace(/_/g, ' ')}</span>
                        {evt.details && <span className="text-muted-foreground truncate">{evt.details}</span>}
                      </div>
                    )
                  })}
                </div>
              </SheetContent>
            </Sheet>
          </div>
        </div>
      </div>

      {/* ═══ RELIABILITY ═══ */}
      <SectionGroupHeader title="Reliability" />

      <div className="grid grid-cols-2 gap-8 mb-7">
        {/* Tool Reliability (left column) */}
        <div>
          <SectionHeader title="Tool Reliability" description="Cross-agent failure rates — identifies whether failures are tool problems or agent problems.">
            {toolReliability?.allHealthy ? (
              <Badge className="text-xs px-1.5 py-0" style={{ background: 'color-mix(in srgb, var(--green) 12%, transparent)', color: 'var(--green)', border: 'none' }}>ALL HEALTHY</Badge>
            ) : toolReliability?.stage === 'building' ? (
              <Badge variant="outline" className="text-xs">BUILDING</Badge>
            ) : toolReliability ? (
              <span className="text-xs font-mono text-muted-foreground">{toolReliability.tools.length} issue{toolReliability.tools.length !== 1 ? 's' : ''}</span>
            ) : null}
          </SectionHeader>
          {!toolReliability ? (
            <div className="text-xs text-muted-foreground">Loading reliability data...</div>
          ) : toolReliability.allHealthy ? (
            <div className="text-xs text-muted-foreground">All tools on this server have failure rates below 5% across all calling agents.</div>
          ) : toolReliability.tools.length === 0 && toolReliability.stage === 'building' ? (
            <div className="text-xs text-muted-foreground">Need 50+ calls per tool for reliability analysis.</div>
          ) : (
            <div className="divide-y divide-border/50">
              {toolReliability.tools.map(t => {
                const verdictColor = t.verdict === 'healthy' ? 'var(--green)' : t.verdict === 'tool_issue' ? 'var(--red)' : 'var(--amber)'
                const verdictLabel = t.verdict === 'tool_issue' ? 'Tool issue' : t.verdict === 'agent_issue' ? 'Agent issue' : 'Healthy'
                return (
                  <div key={t.tool} className="flex items-center justify-between py-1.5 text-xs">
                    <span className="font-mono text-foreground truncate mr-2">{t.tool}</span>
                    <div className="flex items-center gap-3 shrink-0">
                      <span className="font-mono" style={{ color: verdictColor }}>{(t.globalFailRate * 100).toFixed(1)}%</span>
                      <Badge className="text-xs px-1.5 py-0" style={{ background: `color-mix(in srgb, ${verdictColor} 12%, transparent)`, color: verdictColor, border: 'none' }}>{verdictLabel}</Badge>
                      {t.outlierAgent && t.outlierRate != null && <span className="text-muted-foreground">{t.outlierAgent}: {(t.outlierRate * 100).toFixed(0)}%</span>}
                    </div>
                  </div>
                )
              })}
            </div>
          )}
          {/* Agent Impact Correlation (below reliability in left column) */}
          {correlations.length > 0 && (
            <div className="mt-5">
              <SectionHeader title="Agent Impact Correlation" description="When one agent's behavior affects others on this server.">
                <span className="text-xs font-mono text-muted-foreground">{correlations.length} pattern{correlations.length !== 1 ? 's' : ''}</span>
              </SectionHeader>
              <div className="divide-y divide-border/50">
                {correlations.slice(-5).reverse().map((e, i) => (
                  <div key={i} className="py-2 text-xs">
                    <div className="flex items-center gap-1 mb-0.5">
                      <span className="font-mono text-foreground font-medium">{e.triggerAgent}</span>
                      <span className="text-muted-foreground">spike ({e.triggerSpike.toFixed(1)}x)</span>
                      <span className="text-muted-foreground">→</span>
                      <span className="font-mono text-foreground font-medium">{e.affectedAgent}</span>
                      <span className="font-mono" style={{ color: 'var(--red)' }}>{(e.affectedError * 100).toFixed(0)}% err</span>
                    </div>
                    <div className="text-[11px] text-muted-foreground">
                      {new Date(e.timestamp).toLocaleTimeString()}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>

        {/* Schema Changes (right column) */}
        <div>
          <SectionHeader title="Tool Schema Changes" description="Detected differences in upstream tool schemas between refreshes.">
            <span className="text-xs font-mono text-muted-foreground">{schemaChanges.length > 0 ? `${schemaChanges.length} change${schemaChanges.length !== 1 ? 's' : ''}` : 'none detected'}</span>
          </SectionHeader>
          {schemaChanges.length > 0 ? (
            <div className="divide-y divide-border/50">
              {schemaChanges.slice(-10).reverse().map((c, i) => {
                const color = c.changeType === 'ADDED' ? 'var(--green)' : c.changeType === 'REMOVED' ? 'var(--red)' : 'var(--amber)'
                const ago = new Date(c.timestamp).getTime() > 0
                  ? `${Math.round((Date.now() - new Date(c.timestamp).getTime()) / 60000)}m ago`
                  : ''
                return (
                  <div key={i} className="flex items-center justify-between py-1.5 text-xs">
                    <div className="flex items-center gap-2">
                      <Badge className="text-[10px] px-1.5 py-0" style={{ background: `color-mix(in srgb, ${color} 12%, transparent)`, color, border: 'none' }}>{c.changeType}</Badge>
                      <span className="font-mono text-foreground">{c.toolName}</span>
                      {c.details && <span className="text-muted-foreground">— {c.details}</span>}
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      {c.impact >= 2 && <Badge className="text-[10px] px-1 py-0" style={{ background: 'color-mix(in srgb, var(--red) 12%, transparent)', color: 'var(--red)', border: 'none' }}>breaking</Badge>}
                      <span className="text-muted-foreground">{ago}</span>
                    </div>
                  </div>
                )
              })}
            </div>
          ) : (
            <div className="text-xs text-muted-foreground">No tool schema changes detected since startup. Checked on every tool list refresh.</div>
          )}
        </div>
      </div>
    </div>
  )
}
