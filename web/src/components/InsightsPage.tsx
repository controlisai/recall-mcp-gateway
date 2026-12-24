import { useState, useEffect, useCallback } from 'react'
import { Download, Lightbulb, ShieldCheck, Cpu, TrendingUp, ArrowRightLeft, Scale } from 'lucide-react'
import { useGatewayStore } from '@/stores/gateway-store'
import { useFeedStore } from '@/stores/feed-store'
import { Button } from '@/components/ui/button'
import {
  fetchRecommendations,
  fetchInsights,
  dismissRecommendation,
  fetchRulesConfig,
  fetchAllDataFlows,
  fetchRuleStats,
  fetchDecisionQualitySummary,
  type AgentConfig,
  type RuleEntry,
  type Recommendation,
  type CompliancePreview,
  type DataFlow,
  type RuleStatsResult,
  type DecisionQualitySummary,
} from '@/lib/api'

const severityOrder: Record<string, number> = { critical: 0, high: 1, medium: 2, warning: 3 }
const severityColor: Record<string, string> = {
  critical: 'var(--red)', high: 'var(--amber)', medium: 'var(--accent)', warning: 'var(--muted)',
}

const recCategories: Record<string, { label: string; color: string }> = {
  unprotected_critical_tool: { label: 'Security', color: 'var(--red)' },
  pii_exposure: { label: 'Compliance', color: 'var(--purple)' },
  destructive_sql: { label: 'Security', color: 'var(--red)' },
  suspicious_sequence: { label: 'Security', color: 'var(--red)' },
  rate_limit: { label: 'Performance', color: 'var(--amber)' },
  high_friction_rule: { label: 'Policy', color: 'var(--amber)' },
  low_capability_agent: { label: 'Security', color: 'var(--red)' },
  unreliable_tool: { label: 'Reliability', color: 'var(--amber)' },
  dead_rules: { label: 'Policy', color: 'var(--muted)' },
}

const bandColor: Record<string, string> = {
  HEALTHY: 'var(--green)', DEGRADED: 'var(--amber)', AT_RISK: 'var(--red)', CRITICAL: 'var(--red)',
}

export function InsightsPage() {
  const tools = useGatewayStore(s => s.tools)
  const [recs, setRecs] = useState<Recommendation[]>([])
  const [dismissedCount, setDismissedCount] = useState(0)
  const [compliance, setCompliance] = useState<CompliancePreview | null>(null)
  const [agents, setAgents] = useState<AgentConfig[]>([])
  const [rules, setRules] = useState<RuleEntry[]>([])
  const [recFilter, setRecFilter] = useState<string | null>(null)
  const [dataFlows, setDataFlows] = useState<DataFlow[]>([])
  const [policyHealth, setPolicyHealth] = useState<RuleStatsResult | null>(null)
  const [decisionQuality, setDecisionQuality] = useState<DecisionQualitySummary | null>(null)
  const [loaded, setLoaded] = useState(false)
  const entries = useFeedStore(s => s.entries)

  // PII signals from model calls in the feed
  const piiSignals = (() => {
    const counts: Record<string, number> = {}
    let total = 0
    for (const e of entries) {
      if (e.callType !== 'model' || !e.signals) continue
      for (const s of e.signals) {
        if (s.category === 'pii') {
          counts[s.name] = (counts[s.name] || 0) + 1
          total++
        }
      }
    }
    return { counts, total }
  })()

  const loadData = useCallback(async () => {
    try {
      const { fetchAgentConfigs } = await import('@/lib/api')
      const [recData, insightData, agentData, rulesData] = await Promise.all([
        fetchRecommendations(), fetchInsights(), fetchAgentConfigs(), fetchRulesConfig(),
      ])
      setAgents(agentData.agents || [])
      setRules(rulesData.rules || [])
      setRecs(recData.recommendations || [])
      setDismissedCount(recData.dismissedCount || 0)
      setCompliance(insightData.compliancePreview || null)
      setLoaded(true)
      fetchAllDataFlows().then(d => setDataFlows(d.flows ?? [])).catch(() => {})
      fetchRuleStats('7d').then(setPolicyHealth).catch(() => setPolicyHealth(null))
      fetchDecisionQualitySummary().then(setDecisionQuality).catch(() => setDecisionQuality(null))
    } catch (e) {
      console.error('Failed to load understand data:', e)
    }
  }, [])

  useEffect(() => {
    loadData()
    const interval = setInterval(loadData, 15000)
    return () => clearInterval(interval)
  }, [loadData])

  const handleDismiss = async (id: string, toolName?: string) => {
    try {
      await dismissRecommendation(id)
      if (toolName) {
        try {
          await fetch(`/admin/v1/tools/${encodeURIComponent(toolName)}/review`, {
            method: 'POST', credentials: 'same-origin',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ note: 'Risk acknowledged — no rule needed' }),
          })
        } catch { /* ignore */ }
      }
      await loadData()
    } catch (e) { console.error(e) }
  }

  const handleApply = (rec: Recommendation) => {
    const rule = rec.suggestedRule
    if (rule) {
      const toolProfile = tools.find(t => t.name === rule.tool)
      const server = rule.server || toolProfile?.server || ''
      sessionStorage.setItem('prefillRule', JSON.stringify({
        tool: rule.tool, server, action: rule.action || 'block',
        reason: rule.reason || rec.title,
      }))
    }
    window.location.hash = 'rules'
  }

  const activeRecs = recs
    .filter(r => r.status === 'active')
    .filter(r => !recFilter || (recCategories[r.type]?.label || 'Other') === recFilter)
    .sort((a, b) => (severityOrder[a.severity] ?? 9) - (severityOrder[b.severity] ?? 9))
    .slice(0, 12)

  const appliedCount = recs.filter(r => r.status !== 'active' && r.status !== 'dismissed').length

  const categories = ['Security', 'Compliance', 'Performance', 'Other']

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* Two-column content */}
      <div className="flex flex-1 overflow-hidden">
        {/* Left column: Recommendations */}
        <div className="flex-1 flex flex-col border-r border-border overflow-hidden bg-card">
          <div className="flex items-center justify-between px-5 py-3 shrink-0">
            <div className="flex items-center gap-2">
              <Lightbulb size={16} strokeWidth={1.5} style={{ color: 'var(--amber)' }} />
              <span className="text-sm font-semibold text-foreground">Recommendations</span>
              {activeRecs.length > 0 && (
                <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full"
                  style={{ background: 'color-mix(in srgb, var(--accent) 15%, transparent)', color: 'var(--accent)' }}>
                  {activeRecs.length}
                </span>
              )}
            </div>
            <div className="flex items-center gap-2 text-[11px] text-muted-foreground">
              {appliedCount > 0 && <span>{appliedCount} applied</span>}
              {dismissedCount > 0 && <span>{dismissedCount} dismissed</span>}
            </div>
          </div>

          {/* Filter buttons */}
          <div className="flex gap-1.5 px-5 pb-2 shrink-0">
            {categories.map(cat => (
              <button key={cat} onClick={() => setRecFilter(recFilter === cat ? null : cat)}
                className="text-[11px] px-2.5 py-1 rounded-full cursor-pointer border font-medium transition-colors"
                style={{
                  borderColor: 'var(--border)',
                  background: recFilter === cat ? 'color-mix(in srgb, var(--accent) 12%, transparent)' : 'transparent',
                  color: recFilter === cat ? 'var(--accent)' : 'var(--muted)',
                }}>
                {cat}
              </button>
            ))}
          </div>

          {/* Recommendation items */}
          <div className="flex-1 min-h-0 overflow-auto px-5">
            {activeRecs.length === 0 ? (
              <div className="p-5">
                <div className="text-center py-8 px-5 border border-dashed border-border rounded-md">
                  <Lightbulb size={28} strokeWidth={1} className="text-muted-foreground opacity-30 mx-auto mb-2" />
                  <div className="text-[13px] text-muted-foreground">
                    Still learning — recommendations unlock after more observations
                  </div>
                </div>
              </div>
            ) : (
              activeRecs.map(rec => (
                <RecommendationCard key={rec.id} rec={rec} agents={agents} rules={rules} tools={tools} onDismiss={handleDismiss} onApply={handleApply} />
              ))
            )}
          </div>
        </div>

        {/* Right column: Governance Score Preview */}
        <div className="flex-1 flex flex-col overflow-hidden bg-card">
          <div className="flex items-center justify-between px-5 py-3 shrink-0">
            <div className="flex items-center gap-2">
              <ShieldCheck size={16} strokeWidth={1.5} className="text-primary" />
              <span className="text-sm font-semibold text-foreground">Governance Score</span>
            </div>
            <Button variant="outline" size="sm" asChild className="gap-1 text-[11px] h-7">
              <a href="/admin/v1/export/audit" target="_blank">
                <Download size={12} /> Export Audit
              </a>
            </Button>
          </div>

          <div className="flex-1 min-h-0 overflow-auto p-5">
            <ComplianceSection compliance={compliance} loaded={loaded} />

            {/* Sensitive Data Flows card (C4) */}
            <div className="mt-5 rounded-lg border border-border p-4">
              <div className="flex items-center gap-1.5 mb-2">
                <ArrowRightLeft size={14} className="text-muted-foreground" />
                <span className="text-xs font-semibold text-foreground">Sensitive Data Flows</span>
              </div>
              {(() => {
                const highRiskFlows = dataFlows.filter(f => f.risk === 'high')
                return dataFlows.length > 0 ? (
                <div className="space-y-2">
                  {highRiskFlows.length > 0 && (
                    <div className="flex items-baseline gap-1.5 mb-1">
                      <span className="text-xs font-semibold" style={{ color: 'var(--red)' }}>
                        {highRiskFlows.length} HIGH
                      </span>
                      <span className="text-xs text-muted-foreground">risk flow{highRiskFlows.length !== 1 ? 's' : ''}</span>
                    </div>
                  )}
                  {dataFlows.slice(0, 5).map((f) => (
                    <div key={`${f.dataType}-${f.entryTool}`} className="text-xs">
                      <span className="font-mono font-semibold" style={{ color: f.risk === 'high' ? 'var(--red)' : 'var(--amber)' }}>
                        {f.dataType}
                      </span>
                      <span className="text-muted-foreground"> flow: </span>
                      <span className="font-mono text-foreground">{f.entryTool}</span>
                      <span className="text-muted-foreground"> → </span>
                      <span className="font-mono text-foreground">{(f.exitTools ?? []).join(', ')}</span>
                      <span className="text-muted-foreground"> ({f.occurrences} occurrence{f.occurrences !== 1 ? 's' : ''})</span>
                    </div>
                  ))}
                  {dataFlows.length > 5 && (
                    <div className="text-xs text-muted-foreground">+{dataFlows.length - 5} more flow{dataFlows.length - 5 !== 1 ? 's' : ''}</div>
                  )}
                </div>
              ) : (
                <div className="text-xs text-muted-foreground">
                  No PII or credential movement detected across tool call chains. Data flow tracking monitors how sensitive content enters through one tool and exits through another.
                </div>
              )
              })()}
            </div>

            {/* Policy Health card (E4) */}
            <div className="mt-5 rounded-lg border border-border p-4">
              <div className="flex items-center gap-1.5 mb-2">
                <Scale size={14} className="text-muted-foreground" />
                <span className="text-xs font-semibold text-foreground">Policy Health</span>
              </div>
              {policyHealth && policyHealth.summary.totalRules > 0 ? (
                <div className="space-y-1.5">
                  <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs">
                    <span className="text-muted-foreground">Rules: <span className="font-mono text-foreground">{policyHealth.summary.totalRules}</span></span>
                    <span className="text-muted-foreground">Active: <span className="font-mono" style={{ color: 'var(--green)' }}>{policyHealth.summary.activeRules}</span></span>
                    {policyHealth.summary.deadRules > 0 && (
                      <span className="text-muted-foreground">Dead: <span className="font-mono" style={{ color: 'var(--red)' }}>{policyHealth.summary.deadRules}</span></span>
                    )}
                    {policyHealth.summary.highFriction > 0 && (
                      <span className="text-muted-foreground">High-friction: <span className="font-mono" style={{ color: 'var(--amber)' }}>{policyHealth.summary.highFriction}</span></span>
                    )}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    Governance ROI: <span className="font-mono text-foreground">{(policyHealth.summary.governanceROI * 100).toFixed(0)}%</span> of calls matched a rule
                  </div>
                </div>
              ) : (
                <div className="text-xs text-muted-foreground">
                  {!policyHealth
                    ? 'Policy health data not available yet. Add governance rules and generate traffic.'
                    : 'No governance rules configured. Add rules to see policy health metrics.'}
                </div>
              )}
            </div>

            {/* Decision Quality Summary (Phase 4) */}
            {decisionQuality && (
              <div className="mt-5 rounded-lg border border-border p-4">
                <div className="flex items-center gap-1.5 mb-2">
                  <ShieldCheck size={14} className="text-muted-foreground" />
                  <span className="text-xs font-semibold text-foreground">Decision Quality</span>
                </div>
                {decisionQuality.stage === 'building' ? (
                  <div className="text-xs text-muted-foreground">
                    Building — need ~100 governance decisions with outcomes. Progress: {decisionQuality.total_decisions}/100.
                  </div>
                ) : (
                  <div className="space-y-1.5">
                    <div className="text-xs text-muted-foreground">
                      Across all agents: <span className="font-mono font-semibold" style={{
                        color: decisionQuality.accuracy >= 0.9 ? 'var(--green)' : decisionQuality.accuracy >= 0.7 ? 'var(--amber)' : 'var(--red)'
                      }}>{(decisionQuality.accuracy * 100).toFixed(0)}%</span> accurate ({decisionQuality.total_decisions} decisions)
                    </div>
                    <div className="flex gap-4 text-xs text-muted-foreground">
                      <span>FP: <span className="font-mono">{(decisionQuality.false_positive_rate * 100).toFixed(1)}%</span></span>
                      <span>FN: <span className="font-mono">{(decisionQuality.false_negative_rate * 100).toFixed(1)}%</span></span>
                    </div>
                  </div>
                )}
              </div>
            )}

            {/* PII in Prompts card */}
            <div className="mt-5 rounded-lg border border-border p-4">
              <div className="flex items-center gap-1.5 mb-2">
                <Cpu size={14} className="text-muted-foreground" />
                <span className="text-xs font-semibold text-foreground">PII in Prompts (session)</span>
              </div>
              {piiSignals.total > 0 ? (
                <>
                  <div className="flex items-baseline gap-1.5 mb-1.5">
                    <span className="text-lg font-bold font-mono" style={{ color: 'var(--amber)' }}>{piiSignals.total}</span>
                    <span className="text-xs text-muted-foreground">detection{piiSignals.total !== 1 ? 's' : ''}</span>
                  </div>
                  <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-muted-foreground mb-2">
                    {Object.entries(piiSignals.counts).sort((a, b) => b[1] - a[1]).map(([name, count]) => (
                      <span key={name}>{name}: <span className="font-semibold">{count}</span></span>
                    ))}
                  </div>
                  <button onClick={() => { window.location.hash = 'activity' }}
                    className="text-xs text-primary hover:underline cursor-pointer bg-transparent border-0 p-0">
                    View in Activity →
                  </button>
                </>
              ) : (
                <div className="text-xs text-muted-foreground">No PII detected in model prompts this session.</div>
              )}
            </div>

            {/* Model Usage Anomalies card */}
            {(() => {
              const modelEntries = entries.filter(e => e.callType === 'model' && !e.isError)
              if (modelEntries.length < 10) return null
              // Calculate per-agent/model token averages and find spikes
              const stats: Record<string, { total: number; count: number }> = {}
              for (const e of modelEntries) {
                const key = `${e.agentId}:${e.tool}`
                if (!stats[key]) stats[key] = { total: 0, count: 0 }
                const tokens = ((e.arguments?.input_tokens as number) || 0) + ((e.arguments?.output_tokens as number) || 0)
                stats[key].total += tokens
                stats[key].count++
              }
              const anomalies: { agent: string; model: string; tokens: number; avg: number; ratio: number }[] = []
              for (const e of modelEntries.slice(0, 20)) {
                const key = `${e.agentId}:${e.tool}`
                const avg = stats[key].count > 3 ? stats[key].total / stats[key].count : 0
                const tokens = ((e.arguments?.input_tokens as number) || 0) + ((e.arguments?.output_tokens as number) || 0)
                if (avg > 0 && tokens > avg * 3) {
                  anomalies.push({ agent: e.agentId, model: e.tool, tokens, avg: Math.round(avg), ratio: Math.round(tokens / avg * 10) / 10 })
                }
              }
              if (anomalies.length === 0) return null
              return (
                <div className="mt-4 rounded-lg border border-border p-4">
                  <div className="flex items-center gap-1.5 mb-2">
                    <TrendingUp size={14} className="text-muted-foreground" />
                    <span className="text-xs font-semibold text-foreground">Model Usage Anomalies</span>
                  </div>
                  <div className="space-y-1.5">
                    {anomalies.slice(0, 5).map((a, i) => (
                      <div key={i} className="text-xs">
                        <span className="font-mono text-foreground">{a.agent}</span>
                        <span className="text-muted-foreground"> used </span>
                        <span className="font-mono font-semibold" style={{ color: 'var(--amber)' }}>{a.ratio}x</span>
                        <span className="text-muted-foreground"> normal tokens on </span>
                        <span className="font-mono text-foreground">{a.model}</span>
                        <span className="text-muted-foreground"> ({a.tokens.toLocaleString()} vs avg {a.avg.toLocaleString()})</span>
                      </div>
                    ))}
                  </div>
                </div>
              )
            })()}
          </div>
        </div>
      </div>
    </div>
  )
}

function RecommendationCard({ rec, agents, rules, tools, onDismiss, onApply }: {
  rec: Recommendation
  agents: AgentConfig[]
  rules: RuleEntry[]
  tools: Array<{ name: string; server: string }>
  onDismiss: (id: string, toolName?: string) => void
  onApply: (rec: Recommendation) => void
}) {
  const [showBlockDropdown, setShowBlockDropdown] = useState(false)
  const [showAckDropdown, setShowAckDropdown] = useState(false)
  const cat = recCategories[rec.type] || { label: 'Other', color: 'var(--muted)' }
  const sColor = severityColor[rec.severity] || 'var(--muted)'

  const handleBlockForAgent = (agentId: string) => {
    setShowBlockDropdown(false)
    const tool = rec.suggestedRule?.tool || ''
    const toolProfile = tools.find((t: { name: string; server: string }) => t.name === tool)
    sessionStorage.setItem('prefillRule', JSON.stringify({
      tool, server: toolProfile?.server || '', action: 'block', agent: agentId,
    }))
    window.location.hash = 'rules'
  }

  const handleAcknowledge = async (agentId: string) => {
    setShowAckDropdown(false)
    try {
      const { updateAgentTools, fetchAgentConfigs } = await import('@/lib/api')
      const data = await fetchAgentConfigs()
      const agent = data.agents.find((a: { id: string }) => a.id === agentId)
      const acked = new Set(agent?.acknowledgedTools || [])
      if (rec.suggestedRule?.tool) acked.add(rec.suggestedRule.tool)
      await updateAgentTools(agentId, { acknowledgedTools: Array.from(acked) })
    } catch (e) { console.error(e) }
  }

  return (
    <div className="py-3 border-b border-border pl-3"
      style={{ borderLeft: `3px solid ${sColor}` }}>
      {/* Title row */}
      <div className="flex items-center gap-1.5 mb-1">
        <span className="text-[13px] font-semibold" style={{ color: sColor }}>{rec.title}</span>
        <span className="text-xs px-2 py-0.5 rounded font-semibold"
          style={{ background: `color-mix(in srgb, ${cat.color} 12%, transparent)`, color: cat.color }}>
          {cat.label}
        </span>
      </div>

      {/* Description */}
      <div className="text-xs text-foreground/70 mb-1.5">{rec.description}</div>

      {/* Impact + Evidence */}
      <div className="flex items-center gap-2 mb-1.5 flex-wrap">
        <span className="text-xs text-muted-foreground">Impact: <strong style={{ color: sColor }}>{rec.impactScore}</strong>/100</span>
        <div className="w-20 h-1 rounded-sm overflow-hidden" style={{ background: 'var(--border)' }}>
          <div className="h-full rounded-sm" style={{ width: `${rec.impactScore}%`, background: sColor }} />
        </div>
        {rec.evidence && (
          <span className="text-xs text-muted-foreground italic">{rec.evidence}</span>
        )}
      </div>

      {/* Suggested rule */}
      {rec.suggestedRule && (
        <div className="text-xs font-mono text-foreground px-2 py-1 bg-muted/30 rounded inline-flex items-center gap-1.5 mb-2">
          {rec.suggestedRule.tool} →{' '}
          <span className="px-1.5 py-px rounded font-semibold"
            style={{
              background: `color-mix(in srgb, ${rec.suggestedRule.action === 'block' ? 'var(--red)' : 'var(--purple)'} 12%, transparent)`,
              color: rec.suggestedRule.action === 'block' ? 'var(--red)' : 'var(--purple)',
            }}>
            {rec.suggestedRule.action}
          </span>
        </div>
      )}

      {/* Actions */}
      <div className="flex gap-1.5 flex-wrap">
        {rec.actionMode === 'monitor' ? (
          <>
            <span className="text-[11px] text-muted-foreground px-2 py-1 bg-muted/30 rounded">
              Monitor only
            </span>
            <Button variant="outline" size="sm" className="text-xs h-7"
              onClick={() => onDismiss(rec.id, rec.suggestedRule?.tool)}>
              Dismiss
            </Button>
          </>
        ) : (
          <>
            {/* Block for Agent dropdown */}
            <div className="relative">
              <Button variant="outline" size="sm" className="text-xs h-7"
                onClick={() => { setShowBlockDropdown(!showBlockDropdown); setShowAckDropdown(false) }}>
                Block for Agent ▾
              </Button>
              {showBlockDropdown && (
                <AgentDropdown agents={agents} rules={rules} toolName={rec.suggestedRule?.tool || ''} mode="block" onSelect={handleBlockForAgent} onClose={() => setShowBlockDropdown(false)} />
              )}
            </div>
            <Button size="sm" className="text-xs h-7"
              onClick={() => onApply(rec)}>
              Create Rule
            </Button>
            {/* Acknowledge Risk dropdown */}
            <div className="relative">
              <Button variant="outline" size="sm" className="text-xs h-7"
                style={{ color: 'var(--amber)', borderColor: 'color-mix(in srgb, var(--amber) 30%, transparent)' }}
                onClick={() => { setShowAckDropdown(!showAckDropdown); setShowBlockDropdown(false) }}>
                Acknowledge Risk ▾
              </Button>
              {showAckDropdown && (
                <AgentDropdown agents={agents} rules={rules} toolName={rec.suggestedRule?.tool || ''} mode="acknowledge" onSelect={handleAcknowledge} onClose={() => setShowAckDropdown(false)} />
              )}
            </div>
            <Button variant="outline" size="sm" className="text-xs h-7"
              onClick={() => onDismiss(rec.id, rec.suggestedRule?.tool)}>
              Dismiss
            </Button>
          </>
        )}
      </div>
    </div>
  )
}

function ComplianceSection({ compliance, loaded }: { compliance: CompliancePreview | null; loaded?: boolean }) {
  if (!compliance) {
    if (loaded) {
      return (
        <div className="border border-dashed border-border rounded-md text-center py-8 px-5">
          <ShieldCheck size={28} strokeWidth={1} className="text-muted-foreground opacity-30 mx-auto mb-2" />
          <div className="text-[13px] text-muted-foreground">Governance score available after agents make tool calls</div>
          <div className="text-xs text-muted-foreground opacity-60 mt-1">Connect MCP servers, create agents, and start making tool calls to see governance metrics.</div>
        </div>
      )
    }
    return <div className="text-muted-foreground text-[13px] text-center py-10">Loading governance data...</div>
  }

  if (compliance.note && compliance.score == null) {
    return (
      <div className="border border-dashed border-border rounded-md text-center py-8 px-5">
        <ShieldCheck size={28} strokeWidth={1} className="text-muted-foreground opacity-30 mx-auto mb-2" />
        <div className="text-[13px] text-muted-foreground">Governance score available after more data</div>
        <div className="text-xs text-muted-foreground opacity-60 mt-1">{compliance.note}</div>
      </div>
    )
  }

  const score = compliance.score ?? 0
  const band = compliance.band || 'CRITICAL'
  const bColor = bandColor[band] || 'var(--red)'
  const trend = compliance.scoreTrend || []
  const comp = compliance.components || { toolGovernance: 0, signalSafety: 0, operationalReadiness: 0 }
  const details = compliance.details
  const bandLabel = band === 'AT_RISK' ? 'AT RISK' : band

  return (
    <div>
      {/* Score row */}
      <div className="flex items-baseline gap-1 mb-1">
        <span className="text-[28px] font-bold tracking-tight" style={{ color: bColor }}>{score}</span>
        <span className="text-sm text-muted-foreground">/ 1000</span>
        <span className="text-[11px] font-semibold tracking-wider ml-auto px-2 py-0.5 rounded"
          style={{ color: bColor, background: `color-mix(in srgb, ${bColor} 12%, transparent)` }}>
          {bandLabel}
        </span>
      </div>

      {/* Main progress bar */}
      <div className="w-full h-1 rounded-sm mb-2" style={{ background: 'var(--border)' }}>
        <div className="h-full rounded-sm transition-[width] duration-500" style={{ width: `${Math.min(score / 10, 100)}%`, background: bColor }} />
      </div>

      {/* Sparkline + delta */}
      {trend.length >= 1 ? (() => {
        const dayNames = ['Sun','Mon','Tue','Wed','Thu','Fri','Sat']
        const trendMap: Record<string, typeof trend[0]> = {}
        for (const t of trend) trendMap[t.date] = t
        const oldestScore = trend[0].score
        const oldestBand = trend[0].band
        const full7: Array<{ date: string; score: number; band?: string; filled?: boolean }> = []
        for (let i = 6; i >= 0; i--) {
          const d = new Date(); d.setDate(d.getDate() - i)
          const key = d.toISOString().slice(0, 10)
          if (trendMap[key]) full7.push(trendMap[key])
          else full7.push({ date: key, score: oldestScore, band: oldestBand, filled: true })
        }
        const minS = Math.min(...full7.map(t => t.score))
        const maxS = Math.max(...full7.map(t => t.score))
        const range = maxS - minS || 1
        const padX = 4, padY = 2, tW = 200, tH = 32
        const points = full7.map((t, i) => ({
          x: padX + (i / 6) * (tW - padX * 2),
          y: padY + (1 - (t.score - minS) / range) * (tH - padY * 2),
          ...t,
        }))
        const realDays = trend.length
        const delta = realDays >= 2 ? trend[realDays - 1].score - trend[0].score : 0
        const deltaColor = delta > 0 ? 'var(--green)' : delta < 0 ? 'var(--red)' : 'var(--muted)'
        const deltaText = realDays >= 2 && delta !== 0
          ? `${delta > 0 ? '↑' : '↓'} ${delta > 0 ? '+' : ''}${delta} from ${realDays}d ago`
          : 'Stable'
        return (
          <div className="flex items-center gap-3 mb-4">
            <div className="flex-1 min-w-0">
              <svg viewBox={`0 0 ${tW} ${tH}`} preserveAspectRatio="none" className="w-full block" style={{ height: '32px' }}>
                <polyline fill="none" stroke={bColor} strokeWidth="1.5" strokeLinejoin="round" strokeLinecap="round"
                  points={points.map(p => `${p.x},${p.y}`).join(' ')} />
                {points.map((p, i) => (
                  <circle key={i} cx={p.x} cy={p.y}
                    r={i === 6 ? 3 : 1.5} fill={bColor}
                    opacity={p.filled ? 0.25 : i === 6 ? 1 : 0.6} />
                ))}
              </svg>
              <div className="flex justify-between text-[9px] text-muted-foreground" style={{ padding: `0 ${padX}px` }}>
                {points.map((p, i) => {
                  const d = new Date(p.date + 'T00:00:00')
                  return <span key={i}>{dayNames[d.getDay()]}</span>
                })}
              </div>
            </div>
            <div className="text-xs font-medium whitespace-nowrap" style={{ color: deltaColor }}>
              {deltaText}
            </div>
          </div>
        )
      })() : (
        <div className="text-[11px] text-muted-foreground italic mb-4">Trend data collecting...</div>
      )}

      {/* Score Breakdown header */}
      <div className="flex items-center justify-between mb-2">
        <div className="text-sm font-semibold text-foreground">Score Breakdown</div>
        <span onClick={() => { window.location.hash = 'docs' }} className="text-[11px] text-primary cursor-pointer hover:underline">How scoring works →</span>
      </div>

      {/* Pillar cards */}
      <div className="flex flex-col gap-2">
        <PillarCard title="Tool Governance" score={comp.toolGovernance} max={400} color="var(--accent)"
          icon={<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" /><polyline points="9 12 11 14 15 10" /></svg>}
          description="Per-agent coverage of HIGH/CRITICAL tools + model governance rules."
          detail={details ? `${details.governedHighCritical ?? 0} tools + ${details.governedModels ?? 0}/${details.totalModelsInUse ?? 0} models governed` : undefined}
          gap={(() => {
            const ungoverned = details?.toolDetails?.filter(t => !t.governed).length ?? 0
            if (ungoverned > 0) return { text: `${ungoverned} ungoverned`, pts: 400 - comp.toolGovernance }
            return undefined
          })()}
          toolDetails={details?.toolDetails}
          platformRows={[{ label: 'Risk-aware classification', desc: 'PII + blast radius scoring' }]}
          fixAction={comp.toolGovernance < 400 ? () => { window.location.hash = 'rules' } : undefined}
        />
        <PillarCard title="Signal Safety" score={comp.signalSafety} max={300} color="var(--green)"
          icon={<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z" /><line x1="12" y1="9" x2="12" y2="13" /><line x1="12" y1="17" x2="12.01" y2="17" /></svg>}
          description="Inverse of risky content detected in tool arguments (PII, credentials, destructive SQL)."
          detail={comp.signalSafety >= 300 ? 'No unacknowledged risky signals' : undefined}
          gap={comp.signalSafety < 300 ? { text: 'Unacknowledged signals', pts: 300 - comp.signalSafety } : undefined}
          subItems={[
            { label: 'Tool call logging', desc: 'All arguments inspected', met: true },
            { label: 'Content detection', desc: 'PII, credentials, destructive SQL patterns', met: true },
          ]}
          platformRows={[{ label: 'PII tokenization', desc: 'Vault-based data sensitivity policies' }]}
          fixAction={comp.signalSafety < 300 ? () => { window.location.hash = 'activity' } : undefined}
        />
        <PillarCard title="Ops Readiness" score={comp.operationalReadiness} max={300} color="var(--amber)"
          icon={<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round"><rect x="2" y="2" width="20" height="8" rx="2" /><rect x="2" y="14" width="20" height="8" rx="2" /><line x1="6" y1="6" x2="6.01" y2="6" /><line x1="6" y1="18" x2="6.01" y2="18" /></svg>}
          description="4 infrastructure checks at 75 pts each: baselines, audit storage, agent scoping, observability."
          gap={comp.operationalReadiness < 300 ? { text: 'Missing infrastructure checks', pts: 300 - comp.operationalReadiness } : undefined}
          checklist={details?.opsChecklist}
          platformRows={[
            { label: 'Behavioral monitoring', desc: 'Drift detection, EWMA scoring' },
            { label: 'Compliance exports', desc: 'EU AI Act audit evidence' },
          ]}
          fixAction={comp.operationalReadiness < 300 ? () => { window.location.hash = 'settings' } : undefined}
        />
      </div>
    </div>
  )
}

function AgentDropdown({ agents, rules, toolName, mode, onSelect, onClose }: {
  agents: AgentConfig[]
  rules: RuleEntry[]
  toolName: string
  mode: 'block' | 'acknowledge'
  onSelect: (id: string) => void
  onClose: () => void
}) {
  const pseudoSet = new Set(['system', 'unauthorized', 'anonymous'])
  const visible = agents.filter(a => !pseudoSet.has(a.id))

  const toolProfile = useGatewayStore(s => s.tools).find(t => t.name === toolName)
  const toolServer = toolProfile?.server || ''

  const unprotected: AgentConfig[] = []
  const acknowledged: AgentConfig[] = []
  const governed: Array<{ id: string; via: string }> = []
  const noAccess: AgentConfig[] = []

  for (const agent of visible) {
    const hasAccess = (() => {
      if (!agent.serverAccessRestricted && (!agent.allowedServers || agent.allowedServers.length === 0)) return true
      if (agent.serverAccessRestricted && (!agent.allowedServers || agent.allowedServers.length === 0)) return false
      return toolServer ? (agent.allowedServers || []).includes(toolServer) : true
    })()

    if (!hasAccess) { noAccess.push(agent); continue }

    const isBlocked = (agent.blockedTools || []).includes(toolName)
    const isAcked = (agent.acknowledgedTools || []).includes(toolName)

    let hasRule = false
    for (const r of rules) {
      if (r.tool === '*') continue
      const toolMatch = r.tool === toolName
      if (!toolMatch) continue
      const ra = r.agents || []
      if (ra.length > 0 && !ra.includes(agent.id)) continue
      hasRule = true
      break
    }

    if (isBlocked) governed.push({ id: agent.id, via: 'blocked' })
    else if (hasRule) governed.push({ id: agent.id, via: 'rule' })
    else if (isAcked) acknowledged.push(agent)
    else unprotected.push(agent)
  }

  const handleBulk = () => {
    unprotected.forEach(a => onSelect(a.id))
  }

  const headerText = mode === 'block'
    ? `Block ${toolName} for:`
    : `Acknowledge risk for ${toolName}:`

  return (
    <>
      <div onClick={onClose} className="fixed inset-0 z-[998]" />
      <div className="absolute top-full left-0 z-[999] mt-1 bg-popover border border-border rounded-md shadow-lg min-w-[280px] max-h-[350px] overflow-auto">
        {/* Header */}
        <div className="px-3 py-2 text-xs text-muted-foreground border-b border-border font-medium">
          {headerText.split(toolName).map((part, i, arr) => (
            <span key={i}>
              {part}
              {i < arr.length - 1 && <strong className="font-mono text-foreground">{toolName}</strong>}
            </span>
          ))}
        </div>

        {/* All protected */}
        {unprotected.length === 0 && acknowledged.length === 0 && (
          <div className="px-3 py-2.5 text-xs" style={{ color: 'var(--green)' }}>
            All agents are already protected
          </div>
        )}

        {/* Unprotected agents */}
        {unprotected.map(a => (
          <div key={a.id} onClick={() => onSelect(a.id)}
            className="flex items-center justify-between px-3 py-1.5 text-xs cursor-pointer hover:bg-muted/50 transition-colors">
            <span className="font-mono text-foreground">{a.id}</span>
            <span className="text-[11px] text-muted-foreground">unprotected</span>
          </div>
        ))}

        {/* Bulk action */}
        {unprotected.length > 1 && (
          <div className="border-t border-border">
            <div onClick={handleBulk}
              className="flex items-center justify-between px-3 py-1.5 text-xs cursor-pointer font-semibold hover:bg-muted/50 transition-colors"
              style={{ color: mode === 'block' ? 'var(--red)' : 'var(--amber)' }}>
              <span>{mode === 'block' ? 'Block for all unprotected' : 'Acknowledge for all unprotected'}</span>
              <span className="text-muted-foreground font-normal">{unprotected.length} agents</span>
            </div>
          </div>
        )}

        {/* Risk accepted section */}
        {acknowledged.length > 0 && (
          <>
            <div className="px-3 py-1 text-xs font-medium" style={{ color: 'var(--amber)' }}>
              Risk accepted
            </div>
            {acknowledged.map(a => (
              <div key={a.id} className="flex items-center justify-between px-3 py-1.5 text-xs opacity-70">
                <span className="font-mono text-foreground">{a.id}</span>
                <span className="text-[11px]" style={{ color: 'var(--green)' }}>acknowledged</span>
              </div>
            ))}
          </>
        )}

        {/* Already protected section */}
        {governed.length > 0 && (
          <>
            <div className="px-3 py-1 text-xs font-medium text-muted-foreground">
              Already protected
            </div>
            {governed.map(g => (
              <div key={g.id} className="flex items-center justify-between px-3 py-1.5 text-xs opacity-70">
                <span className="font-mono text-foreground">{g.id}</span>
                <span className="text-[11px]" style={{ color: g.via === 'rule' ? 'var(--accent)' : 'var(--red)' }}>{g.via}</span>
              </div>
            ))}
          </>
        )}

        {/* Without server access */}
        {noAccess.length > 0 && (
          <div className="px-3 py-1.5 text-xs font-medium text-muted-foreground border-t border-border">
            {noAccess.length} without server access
          </div>
        )}
      </div>
    </>
  )
}

function PillarCard({ title, score, max, color, icon, description, detail, gap, toolDetails, subItems, checklist, platformRows, fixAction }: {
  title: string; score: number; max: number; color: string
  icon: React.ReactNode; description: string; detail?: string
  gap?: { text: string; pts: number }
  toolDetails?: Array<{ name?: string; governed: boolean; dominantRoute?: string; coveredAgents?: number; relevantAgents?: number }>
  subItems?: Array<{ label: string; desc: string; met: boolean }>
  checklist?: Record<string, boolean>
  platformRows?: Array<{ label: string; desc: string }>
  fixAction?: () => void
}) {
  const pct = max > 0 ? (score / max) * 100 : 0
  const isFull = score >= max
  const valColor = isFull ? 'var(--green)' : color

  return (
    <div className="p-3 rounded-md border border-border bg-card">
      {/* Header */}
      <div className="flex items-center justify-between mb-1.5">
        <div className="flex items-center gap-1.5 text-[13px] font-semibold" style={{ color }}>
          {icon}{title}
        </div>
        <span className="text-[13px] font-bold tabular-nums" style={{ color: valColor }}>
          {score}<span className="text-muted-foreground font-normal text-[11px]">/{max}</span>
        </span>
      </div>

      {/* Progress bar */}
      <div className="w-full h-1.5 rounded-sm mb-1.5 relative overflow-hidden" style={{ background: 'var(--border)' }}>
        <div className="h-full rounded-sm transition-[width] duration-500" style={{ width: `${Math.min(pct, 100)}%`, background: valColor }} />
      </div>

      {/* Description */}
      <div className="text-[11px] text-muted-foreground leading-snug mb-1.5">{description}</div>

      {/* Gap tip */}
      {gap && gap.pts > 0 && (
        <div className="flex items-center gap-1.5 text-xs py-1 border-t border-dashed border-border mt-1">
          <span style={{ color: 'var(--amber)' }}>⚠</span>
          <span className="text-foreground">{gap.text}</span>
          <span className="text-[11px] font-semibold ml-auto" style={{ color: 'var(--green)' }}>+{gap.pts} pts if resolved</span>
        </div>
      )}

      {/* Summary line */}
      {detail && (
        <div className="flex items-center gap-1 text-xs text-foreground py-1 border-t border-dashed border-border mt-1">
          <span style={{ color: 'var(--green)' }}>✓</span> {detail}
        </div>
      )}

      {/* Governed tool details */}
      {toolDetails && toolDetails.length > 0 && (() => {
        const governedTools = toolDetails.filter(t => t.governed)
        const ungoverned = toolDetails.filter(t => !t.governed)
        const routes: Record<string, number> = {}
        governedTools.forEach(t => { const r = t.dominantRoute || 'rule'; routes[r] = (routes[r] || 0) + 1 })
        return (
          <div className="mt-1">
            {governedTools.length > 0 && (
              <div className="flex items-center justify-between text-xs py-1">
                <div>
                  <span className="font-semibold" style={{ color: 'var(--green)' }}>✓ {governedTools.length} governed</span>
                  <div className="text-[11px] text-muted-foreground ml-4">
                    {governedTools.map(t => t.name).filter(Boolean).join(', ')}
                  </div>
                </div>
                <span className="text-[11px] text-muted-foreground">
                  {Object.entries(routes).map(([r, c]) => `${c} ${r}`).join(', ')}
                </span>
              </div>
            )}
            {ungoverned.length > 0 && ungoverned.slice(0, 5).map((t, i) => (
              <div key={i} className="flex justify-between text-xs py-0.5">
                <span><span style={{ color: 'var(--amber)' }}>○</span> <span className="text-muted-foreground">{t.name || '—'}</span></span>
                {t.relevantAgents != null && <span className="text-[11px] text-muted-foreground">{t.coveredAgents ?? 0}/{t.relevantAgents} agents</span>}
              </div>
            ))}
          </div>
        )
      })()}

      {/* Signal Safety sub-items */}
      {subItems && subItems.map((item, i) => (
        <div key={i} className="flex items-center justify-between text-xs py-1">
          <div className="flex items-center gap-1.5">
            <span style={{ color: item.met ? 'var(--green)' : 'var(--muted)' }}>{item.met ? '✓' : '○'}</span>
            <span style={{ color: item.met ? 'var(--text)' : 'var(--muted)' }}>{item.label}</span>
          </div>
          <span className="text-[11px] text-muted-foreground">{item.desc}</span>
        </div>
      ))}

      {/* Ops checklist */}
      {checklist && (() => {
        const opsRequired = [
          { key: 'baselines_active', label: 'Baselines active' },
          { key: 'audit_persistent', label: 'Audit persistence' },
          { key: 'agent_scoped', label: 'Agent access scoped' },
          { key: 'observability', label: 'Observability' },
        ]
        const met = opsRequired.filter(o => checklist[o.key]).length
        return (
          <div className="mt-1 border-t border-dashed border-border pt-1.5">
            <div className="flex justify-between mb-1">
              <span className="text-xs font-semibold text-foreground">Checklist</span>
              <span className="text-[11px] font-semibold" style={{ color: met === opsRequired.length ? 'var(--green)' : 'var(--amber)' }}>
                {met}/{opsRequired.length} required
              </span>
            </div>
            {opsRequired.map(o => {
              const isMet = !!checklist[o.key]
              return (
                <div key={o.key} className="flex items-center justify-between text-xs py-1">
                  <div className="flex items-center gap-1.5">
                    <span style={{ color: isMet ? 'var(--green)' : 'var(--amber)' }}>{isMet ? '✓' : '○'}</span>
                    <span style={{ color: isMet ? 'var(--text)' : 'var(--muted)' }}>{o.label}</span>
                  </div>
                  <span className="text-[11px]" style={{ color: isMet ? 'var(--muted)' : 'var(--green)', fontWeight: isMet ? 400 : 600 }}>+75 pts</span>
                </div>
              )
            })}

            {/* Model governance ops checks (informational) */}
            {(() => {
              const modelChecks = [
                { key: 'provider_credentials', label: 'Provider credentials' },
                { key: 'circuits_healthy', label: 'Circuits healthy' },
                { key: 'fallbacks_configured', label: 'Fallbacks configured' },
                { key: 'budgets_configured', label: 'Budgets configured' },
              ]
              const modelMet = modelChecks.filter(c => checklist[c.key]).length
              if (modelChecks.every(c => checklist[c.key] === undefined)) return null
              return (
                <>
                  <div className="flex justify-between mt-2 mb-1">
                    <span className="text-xs font-semibold text-foreground">Model Governance</span>
                    <span className="text-[11px] text-muted-foreground">{modelMet}/{modelChecks.length}</span>
                  </div>
                  {modelChecks.map(c => {
                    const isMet = !!checklist[c.key]
                    return (
                      <div key={c.key} className="flex items-center justify-between text-xs py-1">
                        <div className="flex items-center gap-1.5">
                          <span style={{ color: isMet ? 'var(--green)' : 'var(--muted)' }}>{isMet ? '✓' : '○'}</span>
                          <span className="text-muted-foreground">{c.label}</span>
                        </div>
                        <span className="text-[11px] text-muted-foreground">info</span>
                      </div>
                    )
                  })}
                </>
              )
            })()}
          </div>
        )
      })()}

      {/* Platform upsell rows */}
      {platformRows && platformRows.map((row, i) => (
        <div key={i} className="flex items-center gap-1.5 text-xs py-1">
          <span className="text-muted-foreground">○</span>
          <span className="text-muted-foreground">{row.label}</span>
          <span className="text-[11px] text-muted-foreground ml-auto">{row.desc}</span>
          <span onClick={() => { window.location.hash = 'settings' }} className="text-[11px] text-primary cursor-pointer shrink-0 hover:underline">Connect →</span>
        </div>
      ))}

      {fixAction && (
        <Button size="sm" className="mt-2 text-[11px] h-7" onClick={fixAction}>Fix</Button>
      )}
    </div>
  )
}
