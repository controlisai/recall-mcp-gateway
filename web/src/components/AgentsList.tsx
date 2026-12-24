import { useState, useCallback, useEffect, useMemo } from 'react'
import { Bot, Pencil, Settings2, BarChart3 } from 'lucide-react'
import { SectionHeader } from '@/components/ui/section-header'
import { useConfirmModal } from './ConfirmModal'
import { PageHeader } from '@/components/ui/page-header'
import { DetailTabBar, SubTab } from '@/components/ui/sub-tab'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import { useGatewayStore } from '@/stores/gateway-store'
import { useFeedStore } from '@/stores/feed-store'
import {
  fetchAgentConfigs,
  fetchRulesConfig,
  createAgent,
  deleteAgent,
  updateAgentServers,
  updateAgentProduct,
  updateAgent,
  rotateAgentToken,
  fetchBudgetStatus,
  fetchModels,
  fetchProviders,
  type AgentConfig,
  type ModelAccessEntry,
  type ModelEntry,
  type ProviderConfig,
  type RuleEntry,
  type BudgetStatus,
} from '@/lib/api'
import type { ToolProfile } from '@/lib/types'
import { AgentOperationsV2, ComplianceBandBadge } from './AgentOpsCards'
import { TableHeader } from '@/components/ui/data-table'
import { fetchAgentCompliance, fetchAgentRankings, type AgentCompliance, type AgentRanking } from '@/lib/api'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Fira Code', monospace"

const archetypeLabels: Record<string, string> = {
  autonomous: 'Autonomous — M2M, admin approves',
  user_embedded: 'User-embedded — interactive, consent forms',
  delegated: 'Delegated — acting for user',
}

const classLabels: Record<string, string> = {
  READ_ONLY: 'READ', WRITE: 'WRITE', DESTRUCTIVE: 'DELETE',
  EXTERNAL_COMM: 'EXTERNAL', CODE_EXECUTION: 'EXEC', DATA_TRANSFER: 'TRANSFER',
}

function classColor(cls: string): string {
  switch (cls) {
    case 'DESTRUCTIVE': case 'CODE_EXECUTION': return 'var(--red)'
    case 'WRITE': case 'DATA_TRANSFER': return 'var(--amber)'
    case 'EXTERNAL_COMM': return 'var(--purple)'
    default: return 'var(--muted)'
  }
}

function toolStatus(
  toolName: string, agentId: string, agent: AgentConfig, rules: RuleEntry[],
): { color: string; icon: string; label: string } {
  if ((agent.blockedTools || []).includes(toolName))
    return { color: 'var(--red)', icon: '✕', label: 'blocked' }
  if ((agent.hiddenTools || []).includes(toolName))
    return { color: 'var(--muted)', icon: '◌', label: 'hidden' }
  for (const r of rules) {
    if (r.tool === '*') continue
    let matches = r.tool === toolName
    if (!matches && r.tool?.includes('*')) {
      try { matches = new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(toolName) } catch { /* ignore */ }
    }
    if (!matches) continue
    const ra = r.agents || []
    if (ra.length > 0 && !ra.includes(agentId)) continue
    if (r.action === 'block') return { color: 'var(--red)', icon: '✕', label: 'blocked' }
    if (r.action === 'require_approval') return { color: 'var(--purple)', icon: '◎', label: 'approval' }
    if (r.action === 'require_consent') return { color: 'var(--purple)', icon: '◎', label: 'consent' }
    if (r.action === 'rate_limit') return { color: 'var(--amber)', icon: '◔', label: 'rate limited' }
    if (r.action === 'hide') return { color: 'var(--muted)', icon: '◌', label: 'hidden' }
  }
  return { color: 'var(--green)', icon: '✔', label: 'allowed' }
}

function sourceBadge(source?: string) {
  const isConfig = source === 'config' || source === 'config.yaml'
  return (
    <span style={{
      fontSize: '10px', padding: '2px 6px', borderRadius: '3px',
      background: isConfig
        ? 'color-mix(in srgb, var(--muted) 15%, transparent)'
        : 'color-mix(in srgb, var(--green) 15%, transparent)',
      color: isConfig ? 'var(--muted)' : 'var(--green)',
      fontFamily: MONO, fontWeight: 600,
    }}>
      {isConfig ? 'config.yaml' : 'dashboard'}
    </span>
  )
}

export function AgentsList() {
  const servers = useGatewayStore(s => s.servers)
  const tools = useGatewayStore(s => s.tools)
  const authIssuer = useGatewayStore(s => s.authIssuer)
  const hasAS = !!authIssuer
  const agentCounts = useFeedStore(s => s.agentCounts)
  const entries = useFeedStore(s => s.entries)
  const [agents, setAgents] = useState<AgentConfig[]>([])
  const [rules, setRules] = useState<RuleEntry[]>([])
  const [selectedAgent, setSelectedAgent] = useState<string | null>(null)
  const [showCreate, setShowCreate] = useState(false)
  const [formId, setFormId] = useState('')
  const [formArchetype, setFormArchetype] = useState('autonomous')
  const [formProduct, setFormProduct] = useState('')
  const [formAuthMethod, setFormAuthMethod] = useState<'bearer' | 'jwt'>('bearer')
  const [formGenToken, setFormGenToken] = useState(true)
  const [newToken, setNewToken] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [viewMode, setViewMode] = useState<'list' | 'eval'>('list')
  const [rankings, setRankings] = useState<AgentRanking[] | null>(null)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const loadData = useCallback(async () => {
    try {
      const [agentsData, rulesData] = await Promise.all([fetchAgentConfigs(), fetchRulesConfig()])
      setAgents(agentsData.agents || [])
      setRules(rulesData.rules || [])
    } catch (e) {
      console.error('Failed to load agents:', e)
    }
  }, [])

  useEffect(() => { loadData() }, [loadData])

  // Fetch rankings when eval view is activated
  useEffect(() => {
    if (viewMode === 'eval') {
      fetchAgentRankings().then(r => setRankings(r.rankings ?? [])).catch(() => setRankings([]))
    }
  }, [viewMode])

  // Auto-select first agent
  useEffect(() => {
    if (!selectedAgent && agents.length > 0) {
      setSelectedAgent(agents[0].id)
    }
  }, [agents, selectedAgent])

  const handleCreate = async () => {
    if (!formId.trim()) return
    try {
      setLoading(true); setError(null)
      const resp = await createAgent({
        id: formId.trim(),
        archetype: formArchetype,
        product: formProduct || undefined,
        generateToken: formGenToken,
      })
      if (resp.token) setNewToken(resp.token)
      setShowCreate(false); setFormId(''); setFormArchetype('autonomous'); setFormProduct('')
      await loadData()
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  const handleDelete = (id: string) => {
    showConfirm({
      title: 'Delete agent',
      message: `Delete agent "${id}"? This cannot be undone.`,
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteAgent(id)
          if (selectedAgent === id) setSelectedAgent(null)
          await loadData()
        } catch (e) {
          setError(String(e))
        }
      },
    })
  }


  const handleRotateToken = (id: string) => {
    showConfirm({
      title: 'Generate token',
      message: `Generate a new token for "${id}"? Any existing token will be invalidated.`,
      confirmLabel: 'Generate',
      onConfirm: async () => {
        try {
          const resp = await rotateAgentToken(id)
          setNewToken(resp.token)
          await loadData()
        } catch (e) {
          setError(String(e))
        }
      },
    })
  }

  const selected = agents.find(a => a.id === selectedAgent)

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <div className="p-4 pb-3">
        <PageHeader
          title="Agent Permissions"
          icon={<Bot className="w-5 h-5 text-primary" />}
          description="Manage agent identities, authentication, server access, and tool permissions."
          badge={agents.length}
        >
          <div className="flex items-center gap-2">
            {agents.length >= 2 && (
              <div className="flex items-center border border-border rounded-md overflow-hidden text-xs mr-2">
                <button className={cn("px-3 py-1.5 transition-colors", viewMode === 'list' ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground")}
                  onClick={() => setViewMode('list')}>List</button>
                <button className={cn("px-3 py-1.5 transition-colors", viewMode === 'eval' ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground")}
                  onClick={() => setViewMode('eval')}>Eval</button>
              </div>
            )}
            <Button onClick={() => { setShowCreate(true); setError(null); setNewToken(null) }}>+ Create Agent</Button>
          </div>
        </PageHeader>
      </div>

      {/* Token display */}
      {newToken && (
        <div className="mx-4 mb-3 rounded-lg p-4" style={{
          background: 'color-mix(in srgb, var(--green) 8%, var(--bg))',
        }}>
          <div style={{ fontSize: '11px', color: 'var(--green)', fontWeight: 600, marginBottom: '4px' }}>
            Agent Token (copy now — won't be shown again)
          </div>
          <div style={{ display: 'flex', gap: '8px', alignItems: 'stretch' }}>
            <div style={{
              flex: 1, fontFamily: MONO, fontSize: '12px', color: 'var(--text)', padding: '6px 10px',
              background: 'var(--bg)', borderRadius: 'var(--radius)', border: '1px solid var(--border)',
              wordBreak: 'break-all', userSelect: 'all',
            }}>
              {newToken}
            </div>
            <Button variant="outline" size="sm" onClick={() => { navigator.clipboard.writeText(newToken); setCopied(true); setTimeout(() => setCopied(false), 2000) }}
              style={{ background: copied ? 'var(--green)' : undefined, color: copied ? 'white' : undefined }}>
              {copied ? 'Copied!' : 'Copy'}
            </Button>
          </div>
          <button onClick={() => setNewToken(null)} style={{
            marginTop: '6px', fontSize: '11px', color: 'var(--muted)', background: 'transparent',
            border: 'none', cursor: 'pointer',
          }}>
            Dismiss
          </button>
        </div>
      )}

      {/* Create agent sheet */}
      <Sheet open={showCreate} onOpenChange={open => { if (!open) { setShowCreate(false); setError(null) } }}>
        <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
          <SheetHeader className="px-6 pt-6 pb-4">
            <SheetTitle>Create Agent</SheetTitle>
            <SheetDescription>Register a new agent identity with authentication and archetype.</SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-4 space-y-4">
            <div className="space-y-2">
              <Label className="text-xs font-medium">Agent ID</Label>
              <Input value={formId} placeholder="e.g., pipeline-bot" className="h-9 text-sm font-mono"
                onChange={e => setFormId(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Archetype</Label>
              <Select value={formArchetype} onValueChange={v => setFormArchetype(v)}>
                <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="autonomous">Autonomous — M2M, no user present</SelectItem>
                  <SelectItem value="user_embedded">User-embedded — interactive</SelectItem>
                  <SelectItem value="delegated">Delegated — acting for user</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Product (optional)</Label>
              <Input value={formProduct} placeholder="e.g., ServiceNow" className="h-9 text-sm"
                onChange={e => setFormProduct(e.target.value)} />
            </div>
            <div className="pt-4">
              <Label className="text-xs font-medium mb-3 block">Auth Method</Label>
              <div className="flex items-center gap-4 text-sm">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input type="radio" name="sheet-auth-method" checked={formAuthMethod === 'bearer'}
                    onChange={() => { setFormAuthMethod('bearer'); setFormGenToken(true) }} />
                  Bearer token
                </label>
                <label className={`flex items-center gap-2 ${hasAS ? 'cursor-pointer' : 'opacity-50 cursor-default'}`}>
                  <input type="radio" name="sheet-auth-method" checked={formAuthMethod === 'jwt'}
                    disabled={!hasAS} onChange={() => { setFormAuthMethod('jwt'); setFormGenToken(false) }} />
                  JWT (external AS){!hasAS && ' — not configured'}
                </label>
              </div>
            </div>
            {formAuthMethod === 'bearer' && (
              <label className="flex items-center gap-2 text-sm cursor-pointer">
                <input type="checkbox" checked={formGenToken} onChange={e => setFormGenToken(e.target.checked)} />
                Generate API key
              </label>
            )}
            {formAuthMethod === 'jwt' && (
              <div className="text-xs text-muted-foreground p-3 rounded-md bg-muted/50 border border-border">
                Agent will authenticate via JWT from the external Authorization Server. No bearer token needed — identity comes from the JWT <code className="font-mono">sub</code> claim.
              </div>
            )}
            {error && <p className="text-xs text-destructive">{error}</p>}
          </div>
          <div className="px-6 py-4 flex gap-3 justify-end sticky bottom-0 bg-background">
            <Button variant="outline" size="sm" onClick={() => { setShowCreate(false); setError(null) }}>Cancel</Button>
            <Button size="sm" onClick={handleCreate} disabled={loading}>Create Agent</Button>
          </div>
        </SheetContent>
      </Sheet>

      {/* Empty state */}
      {agents.length === 0 && (
        <div className="px-4">
          <div className="gw-card py-16 text-center">
            <div className="inline-flex p-4 rounded-2xl bg-muted/60 mb-4">
              <Bot className="h-8 w-8 text-muted-foreground" />
            </div>
            <h3 className="font-semibold text-lg mb-1">No agents registered</h3>
            <p className="text-sm text-muted-foreground mb-6 max-w-sm mx-auto">
              Agents auto-register on first tool call, or create one manually.
            </p>
            <Button onClick={() => setShowCreate(true)}>+ Create Agent</Button>
          </div>
        </div>
      )}

      {/* E5: Eval View — ranking table */}
      {viewMode === 'eval' && rankings && (
        <div className="flex-1 overflow-auto bg-card border-t border-border">
          <TableHeader
            columns={['Rank', 'Agent', 'Governance', 'Capability', 'Drift', 'Overall']}
            template="60px 1fr 120px 120px 100px 100px"
            borderTop={false}
          />
          {rankings.length === 0 ? (
            <div className="text-center text-sm text-muted-foreground py-10">
              {agents.length < 2 ? 'Need 2+ agents for comparative rankings.' : 'Rankings building — agents need governance data.'}
            </div>
          ) : (
            rankings.map(r => {
              const govPct = r.governanceScore / 10 // 0-1000 → 0-100
              const govColor = govPct >= 80 ? 'var(--green)' : govPct >= 50 ? 'var(--amber)' : 'var(--red)'
              const capColor = r.capabilityScore >= 80 ? 'var(--green)' : r.capabilityScore >= 50 ? 'var(--amber)' : 'var(--red)'
              const driftPct = r.driftScore * 100
              const driftColor = driftPct <= 25 ? 'var(--green)' : driftPct <= 50 ? 'var(--amber)' : 'var(--red)'
              const overallColor = r.overallScore >= 70 ? 'var(--green)' : r.overallScore >= 40 ? 'var(--amber)' : 'var(--red)'
              return (
                <div key={r.agentId}
                  className="border-b border-border hover:bg-muted/30 transition-colors px-5 py-2.5 cursor-pointer"
                  style={{ display: 'grid', gridTemplateColumns: '60px 1fr 120px 120px 100px 100px', alignItems: 'center', fontSize: '13px' }}
                  onClick={() => { setViewMode('list'); setSelectedAgent(r.agentId) }}
                >
                  <span className="font-mono font-bold text-muted-foreground">#{r.rank}</span>
                  <div>
                    <span className="font-mono text-foreground font-medium">{r.agentId}</span>
                    {r.stage === 'building' && <span className="text-[10px] text-muted-foreground ml-2">building</span>}
                  </div>
                  <div className="flex items-center gap-2">
                    <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
                      <div className="h-full rounded-full" style={{ width: `${govPct}%`, background: govColor }} />
                    </div>
                    <span className="font-mono text-xs w-8 text-right" style={{ color: govColor }}>{r.governanceScore}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
                      <div className="h-full rounded-full" style={{ width: `${r.capabilityScore}%`, background: capColor }} />
                    </div>
                    <span className="font-mono text-xs w-6 text-right" style={{ color: capColor }}>{r.capabilityScore}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <div className="flex-1 h-1.5 rounded-full bg-muted/30 overflow-hidden">
                      <div className="h-full rounded-full" style={{ width: `${driftPct}%`, background: driftColor }} />
                    </div>
                    <span className="font-mono text-xs w-8 text-right" style={{ color: driftColor }}>{r.driftScore.toFixed(2)}</span>
                  </div>
                  <span className="font-mono font-semibold text-right" style={{ color: overallColor }}>{r.overallScore.toFixed(0)}</span>
                </div>
              )
            })
          )}
        </div>
      )}

      {/* Master-detail split */}
      {viewMode === 'list' && agents.length > 0 && (
        <div style={{ display: 'flex', flex: 1, overflow: 'hidden' }} className="bg-card border-t border-border">
          {/* Left: Agent list */}
          <div style={{ width: '260px', flexShrink: 0, overflow: 'auto', borderRight: '1px solid var(--border)' }}>
            {agents.map(agent => {
              const isSelected = agent.id === selectedAgent
              const calls = agentCounts[agent.id] || 0
              return (
                <div
                  key={agent.id}
                  onClick={() => setSelectedAgent(agent.id)}
                  className={cn(
                    "px-4 py-3 cursor-pointer transition-colors border-b border-border",
                    isSelected ? "bg-muted/50" : "hover:bg-muted/30"
                  )}
                >
                  <div className="flex items-center gap-2 mb-1">
                    <span className={cn("text-sm truncate font-mono", isSelected ? "font-semibold text-foreground" : "text-foreground")}>
                      {agent.id}
                    </span>
                    <ComplianceBandBadge band={agent.complianceBand} trend={agent.complianceTrend} />
                  </div>
                  <div className="flex items-center gap-2 text-[11px] text-muted-foreground">
                    <span>{archetypeLabels[agent.archetype || 'autonomous']?.split(' —')[0] || 'Autonomous'}</span>
                    {calls > 0 && <span>· {calls} calls</span>}
                  </div>
                </div>
              )
            })}
          </div>

          {/* Right: Detail panel */}
          <div style={{ flex: 1, overflow: 'auto' }}>
            {selected ? (
              <AgentDetail
                agent={selected}
                rules={rules}
                servers={servers.map(s => s.name)}
                tools={tools}
                entries={entries}
                callCount={agentCounts[selected.id] || 0}
                hasAS={hasAS}
                authIssuer={authIssuer}
                onDelete={() => handleDelete(selected.id)}
                onRotateToken={() => handleRotateToken(selected.id)}
                onUpdate={loadData}
              />
            ) : (
              <div className="flex items-center justify-center h-full text-sm text-muted-foreground">
                Select an agent to view details
              </div>
            )}
          </div>
        </div>
      )}

      {confirmModal}
    </div>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Agent Detail Panel (right side)
   ═══════════════════════════════════════════════════════════════ */

// ─── Monitoring Config Editor ────────────────────────

function MonitoringEditor({ agent, onUpdate }: { agent: AgentConfig; onUpdate: () => void }) {
  const defaults = {
    toolDistribution: true, outcome: true, volume: true, sequence: true, riskProfile: true,
    loopDetection: { enabled: true, mode: 'observe', windowMs: 60000 },
    repetitionGuard: { enabled: true, mode: 'observe', maxRepeats: 5, windowMs: 30000 },
    agenticDepth: { enabled: true, mode: 'observe', maxPerMinute: 20 },
    fanoutRate: { enabled: true, mode: 'observe', softLimit: 10, hardLimit: 25 },
  }
  const m = { ...defaults, ...agent.monitoring }
  const [editing, setEditing] = useState(false)
  const [saving, setSaving] = useState(false)

  const save = async (patch: Partial<typeof m>) => {
    setSaving(true)
    try {
      await updateAgent(agent.id, { monitoring: { ...m, ...patch } } as any)
      onUpdate()
    } catch { /* ignore */ }
    setSaving(false)
  }

  const driftDims = [
    ['toolDistribution', 'Tool distribution'] as const,
    ['outcome', 'Outcome'] as const,
    ['volume', 'Volume'] as const,
    ['sequence', 'Sequence'] as const,
    ['riskProfile', 'Risk profile'] as const,
  ]

  const lc = { ...defaults.loopDetection, ...m.loopDetection }
  const rc = { ...defaults.repetitionGuard, ...m.repetitionGuard }
  const dc = { ...defaults.agenticDepth, ...m.agenticDepth }
  const fc = { ...defaults.fanoutRate, ...m.fanoutRate }

  const rails = [
    { key: 'loopDetection', label: 'Loop detection', cfg: lc, detail: `${lc.windowMs / 1000}s window` },
    { key: 'repetitionGuard', label: 'Repetition guard', cfg: rc, detail: `${rc.maxRepeats} in ${rc.windowMs / 1000}s` },
    { key: 'agenticDepth', label: 'Agentic depth', cfg: dc, detail: `${dc.maxPerMinute}/min` },
    { key: 'fanoutRate', label: 'Fan-out rate', cfg: fc, detail: `soft ${fc.softLimit}, hard ${fc.hardLimit}/s` },
  ]

  // Read-only view
  if (!editing) {
    return (
      <div>
        <SectionHeader title="Monitoring" description="Behavioral dimensions and safety rails tracked for this agent.">
          <Pencil size={14} className="text-muted-foreground cursor-pointer hover:text-foreground" onClick={() => setEditing(true)} />
        </SectionHeader>
        <div className="text-xs text-muted-foreground font-semibold mb-1">Drift Dimensions</div>
        <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs mb-2.5">
          {driftDims.map(([key, label]) => {
            const on = (m as Record<string, unknown>)[key] !== false
            return (
              <span key={key} className="flex items-center gap-1">
                <span style={{ color: on ? 'var(--green)' : 'var(--red)' }}>{on ? '✓' : '✕'}</span>
                <span className="text-muted-foreground">{label}</span>
              </span>
            )
          })}
        </div>
        <div className="text-xs text-muted-foreground font-semibold mb-1">Safety Rails</div>
        <div className="divide-y divide-border/50">
          {rails.map(r => (
            <div key={r.key} className="flex items-center justify-between py-1.5 text-xs">
              <div className="flex items-center gap-1">
                <span style={{ color: r.cfg.enabled ? 'var(--green)' : 'var(--red)' }}>{r.cfg.enabled ? '✓' : '✕'}</span>
                <span className="text-muted-foreground">{r.label}</span>
              </div>
              {r.cfg.enabled && (
                <span className="font-mono text-muted-foreground">
                  {r.cfg.mode}{r.cfg.mode === 'block' ? '' : ''} · {r.detail}
                </span>
              )}
            </div>
          ))}
        </div>
      </div>
    )
  }

  // Edit view
  return (
    <div>
      <SectionHeader title="Monitoring" description="Behavioral dimensions and safety rails tracked for this agent.">
        <button className="text-xs text-primary hover:underline" onClick={() => setEditing(false)}>Done</button>
      </SectionHeader>

      <div className="text-xs text-muted-foreground font-semibold mb-1.5">Drift Dimensions</div>
      <div className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs mb-3">
        {driftDims.map(([key, label]) => {
          const on = (m as Record<string, unknown>)[key] !== false
          return (
            <label key={key} className="flex items-center gap-1.5 cursor-pointer">
              <input type="checkbox" checked={on} disabled={saving}
                className="accent-primary w-3.5 h-3.5"
                onChange={e => save({ [key]: e.target.checked })} />
              <span className={on ? 'text-foreground' : 'text-muted-foreground'}>{label}</span>
            </label>
          )
        })}
      </div>

      <div className="text-xs text-muted-foreground font-semibold mb-1.5">Safety Rails</div>
      <div className="space-y-2.5">
        {/* Loop Detection */}
        <div className="flex items-center gap-3 text-xs">
          <input type="checkbox" checked={lc.enabled} disabled={saving} className="accent-primary w-3.5 h-3.5"
            onChange={e => save({ loopDetection: { ...lc, enabled: e.target.checked } })} />
          <span className={cn("w-28", lc.enabled ? 'text-foreground' : 'text-muted-foreground')}>Loop detection</span>
          {lc.enabled && (
            <>
              <select className="text-xs bg-background border border-border rounded px-1.5 py-0.5" value={lc.mode}
                onChange={e => save({ loopDetection: { ...lc, mode: e.target.value } })}>
                <option value="observe">observe</option><option value="block">block</option>
              </select>
              <span className="text-muted-foreground">window</span>
              <input type="number" className="w-14 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={lc.windowMs / 1000} onChange={e => save({ loopDetection: { ...lc, windowMs: Number(e.target.value) * 1000 } })} />
              <span className="text-muted-foreground">s</span>
            </>
          )}
        </div>
        {/* Repetition Guard */}
        <div className="flex items-center gap-3 text-xs">
          <input type="checkbox" checked={rc.enabled} disabled={saving} className="accent-primary w-3.5 h-3.5"
            onChange={e => save({ repetitionGuard: { ...rc, enabled: e.target.checked } })} />
          <span className={cn("w-28", rc.enabled ? 'text-foreground' : 'text-muted-foreground')}>Repetition guard</span>
          {rc.enabled && (
            <>
              <select className="text-xs bg-background border border-border rounded px-1.5 py-0.5" value={rc.mode}
                onChange={e => save({ repetitionGuard: { ...rc, mode: e.target.value } })}>
                <option value="observe">observe</option><option value="block">block</option>
              </select>
              <span className="text-muted-foreground">max</span>
              <input type="number" className="w-10 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={rc.maxRepeats} onChange={e => save({ repetitionGuard: { ...rc, maxRepeats: Number(e.target.value) } })} />
              <span className="text-muted-foreground">in</span>
              <input type="number" className="w-10 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={rc.windowMs / 1000} onChange={e => save({ repetitionGuard: { ...rc, windowMs: Number(e.target.value) * 1000 } })} />
              <span className="text-muted-foreground">s</span>
            </>
          )}
        </div>
        {/* Agentic Depth */}
        <div className="flex items-center gap-3 text-xs">
          <input type="checkbox" checked={dc.enabled} disabled={saving} className="accent-primary w-3.5 h-3.5"
            onChange={e => save({ agenticDepth: { ...dc, enabled: e.target.checked } })} />
          <span className={cn("w-28", dc.enabled ? 'text-foreground' : 'text-muted-foreground')}>Agentic depth</span>
          {dc.enabled && (
            <>
              <select className="text-xs bg-background border border-border rounded px-1.5 py-0.5" value={dc.mode}
                onChange={e => save({ agenticDepth: { ...dc, mode: e.target.value } })}>
                <option value="observe">observe</option><option value="block">block</option>
              </select>
              <span className="text-muted-foreground">limit</span>
              <input type="number" className="w-10 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={dc.maxPerMinute} onChange={e => save({ agenticDepth: { ...dc, maxPerMinute: Number(e.target.value) } })} />
              <span className="text-muted-foreground">/min</span>
            </>
          )}
        </div>
        {/* Fan-out Rate */}
        <div className="flex items-center gap-3 text-xs">
          <input type="checkbox" checked={fc.enabled} disabled={saving} className="accent-primary w-3.5 h-3.5"
            onChange={e => save({ fanoutRate: { ...fc, enabled: e.target.checked } })} />
          <span className={cn("w-28", fc.enabled ? 'text-foreground' : 'text-muted-foreground')}>Fan-out rate</span>
          {fc.enabled && (
            <>
              <select className="text-xs bg-background border border-border rounded px-1.5 py-0.5" value={fc.mode}
                onChange={e => save({ fanoutRate: { ...fc, mode: e.target.value } })}>
                <option value="observe">observe</option><option value="block">block</option>
              </select>
              <span className="text-muted-foreground">soft</span>
              <input type="number" className="w-10 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={fc.softLimit} onChange={e => save({ fanoutRate: { ...fc, softLimit: Number(e.target.value) } })} />
              <span className="text-muted-foreground">hard</span>
              <input type="number" className="w-10 text-xs font-mono bg-background border border-border rounded px-1.5 py-0.5 text-right"
                value={fc.hardLimit} onChange={e => save({ fanoutRate: { ...fc, hardLimit: Number(e.target.value) } })} />
              <span className="text-muted-foreground">/s</span>
            </>
          )}
        </div>
      </div>
    </div>
  )
}

function AgentDetail({ agent, rules, servers, tools, entries, callCount, hasAS, authIssuer, onDelete, onRotateToken, onUpdate }: {
  agent: AgentConfig
  rules: RuleEntry[]
  servers: string[]
  tools: ToolProfile[]
  entries: import('@/lib/types').Entry[]
  callCount: number
  hasAS: boolean
  authIssuer: string
  onDelete: () => void
  onRotateToken: () => void

  onUpdate: () => void
}) {
  const [toolPopup, setToolPopup] = useState<{ name: string; pos: { x: number; y: number } } | null>(null)
  const [editing, setEditing] = useState(false)
  const [editArchetype, setEditArchetype] = useState(agent.archetype || 'autonomous')
  const [editSaving, setEditSaving] = useState(false)
  const archetype = agent.archetype || 'autonomous'
  const canDelete = agent.source !== 'config' && agent.source !== 'config.yaml'

  const STALE_MS = 7 * 24 * 60 * 60 * 1000
  const toolLastSeen = useMemo(() => {
    const map: Record<string, number> = {}
    for (const e of entries) {
      if (e.agentId !== agent.id) continue
      const ts = new Date(e.timestamp).getTime()
      if (!map[e.tool] || ts > map[e.tool]) map[e.tool] = ts
    }
    return map
  }, [entries, agent.id])

  const accessibleServers = useMemo(() => {
    if (!agent.serverAccessRestricted && (!agent.allowedServers || agent.allowedServers.length === 0)) {
      return servers
    }
    return servers.filter(s => (agent.allowedServers || []).includes(s))
  }, [agent, servers])

  const isUnrestricted = !agent.serverAccessRestricted && (!agent.allowedServers || agent.allowedServers.length === 0)

  // Server access state
  const [editingServers, setEditingServers] = useState(false)
  const [serverSelections, setServerSelections] = useState<string[]>([])
  const [serverSaving, setServerSaving] = useState(false)

  // Model access state
  const [availableModels, setAvailableModels] = useState<ModelEntry[]>([])
  const [providerList, setProviderList] = useState<ProviderConfig[]>([])
  useEffect(() => { fetchModels().then(r => setAvailableModels(r.data || [])).catch(() => {}) }, [])
  useEffect(() => { fetchProviders().then(r => setProviderList(r.providers || [])).catch(() => {}) }, [])
  const [editingModels, setEditingModels] = useState(false)
  const [modelAccessEntries, setModelAccessEntries] = useState<ModelAccessEntry[]>(agent.allowedModelAccess || [])
  const [accessMode, setAccessMode] = useState<'unrestricted' | 'restricted' | 'locked'>(() => {
    if (!agent.allowedModelAccess) return 'unrestricted'
    if (agent.allowedModelAccess.length === 0) return 'locked'
    return 'restricted'
  })
  const [editDefaultModel, setEditDefaultModel] = useState(agent.defaultModel || '')
  const [modelSaving, setModelSaving] = useState(false)
  const isModelUnrestricted = !agent.allowedModelAccess || agent.allowedModelAccess.length === 0

  // Budget state
  const [budgetStatus, setBudgetStatus] = useState<BudgetStatus | null>(null)
  const [editingBudget, setEditingBudget] = useState(false)
  const [budgetForm, setBudgetForm] = useState({ dailyUsd: agent.budget?.dailyUsd || 0, weeklyUsd: agent.budget?.weeklyUsd || 0, monthlyUsd: agent.budget?.monthlyUsd || 0, action: agent.budget?.action || 'defer' })
  const [budgetSaving, setBudgetSaving] = useState(false)
  useEffect(() => {
    fetchBudgetStatus(agent.id).then(setBudgetStatus).catch(() => {})
  }, [agent.id])

  const effectivePerms = useMemo(() => {
    const result: { server: string; tools: { tool: ToolProfile; status: { color: string; icon: string; label: string } }[] }[] = []
    for (const serverName of accessibleServers) {
      const serverTools = tools.filter(t => t.server === serverName)
      const perms = serverTools.map(t => ({
        tool: t,
        status: toolStatus(t.name, agent.id, agent, rules),
      }))
      const statusOrder: Record<string, number> = { allowed: 0, approval: 1, consent: 1, 'rate limited': 2, blocked: 3, hidden: 4 }
      perms.sort((a, b) => (statusOrder[a.status.label] ?? 5) - (statusOrder[b.status.label] ?? 5))
      if (perms.length > 0) result.push({ server: serverName, tools: perms })
    }
    return result
  }, [accessibleServers, tools, agent, rules])

  const affectingRules = useMemo(() => {
    return rules.filter(r => {
      const ra = r.agents || []
      return ra.length === 0 || ra.includes(agent.id)
    }).slice(0, 8)
  }, [rules, agent.id])

  const actionColor = (action: string) => {
    switch (action) {
      case 'block': return 'var(--red)'
      case 'require_approval': case 'require_consent': return 'var(--purple)'
      case 'rate_limit': return 'var(--amber)'
      case 'hide': return 'var(--muted)'
      default: return 'var(--green)'
    }
  }

  const [detailTab, setDetailTab] = useState<'config' | 'operations'>('config')
  const [compliance, setCompliance] = useState<AgentCompliance | null>(null)

  // Fetch compliance for the header strip (visible on both tabs)
  useEffect(() => {
    fetchAgentCompliance(agent.id).then(setCompliance).catch(() => setCompliance(null))
  }, [agent.id])
  // Poll every 60s
  useEffect(() => {
    const iv = setInterval(() => {
      fetchAgentCompliance(agent.id).then(setCompliance).catch(() => {})
    }, 60_000)
    return () => clearInterval(iv)
  }, [agent.id])

  // Reset tab when agent changes
  useEffect(() => { setDetailTab('config') }, [agent.id])

  return (
    <div className="p-5">
      {/* Agent header */}
      <div className="flex items-start justify-between mb-4">
        <div>
          <div className="flex items-center gap-2 mb-1">
            <h3 className="text-base font-semibold text-foreground font-mono">{agent.id}</h3>
            {sourceBadge(agent.source)}
          </div>
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <span>{callCount} calls</span>
            {compliance && (
              <>
                <span>&middot;</span>
                <span className="font-mono font-semibold" style={{
                  color: compliance.score > 800 ? 'var(--green)' : compliance.score > 500 ? 'var(--amber)' : 'var(--red)',
                }}>{compliance.score}</span>
                <ComplianceBandBadge band={compliance.band} />
              </>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2">
          {canDelete && (
            <Button variant="destructive" size="sm" onClick={onDelete}>Delete</Button>
          )}
        </div>
      </div>

      {/* Config / Operations tabs */}
      <DetailTabBar>
        <SubTab active={detailTab === 'config'} onClick={() => setDetailTab('config')}>
          <Settings2 size={14} /> Configuration
        </SubTab>
        <SubTab active={detailTab === 'operations'} onClick={() => setDetailTab('operations')}>
          <BarChart3 size={14} /> Operations
        </SubTab>
      </DetailTabBar>

      {/* Operations tab */}
      {detailTab === 'operations' && (
        <AgentOperationsV2
          agent={agent}
          entries={entries}
          servers={useGatewayStore.getState().servers}
        />
      )}

      {/* Configuration tab */}
      {detailTab === 'config' && <>

      {/* Row 1: Left (Identity, Auth, Budget) | Right (Model Access, Server Access, Rules) */}
      <div className="grid grid-cols-2 gap-8 items-start mb-7">

        {/* ═══ LEFT COLUMN ═══ */}
        <div className="space-y-7">

        {/* Identity */}
        <div>
          <SectionHeader title="Identity" description="Agent type, behavior mode, and product assignment." />
          <div className="divide-y divide-border/50">
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Archetype</span>
              {editing ? (
                <div className="flex items-center gap-2">
                  <Select value={editArchetype} onValueChange={v => setEditArchetype(v)}>
                    <SelectTrigger className="h-7 text-xs w-[140px]"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="autonomous">Autonomous</SelectItem>
                      <SelectItem value="user_embedded">User-embedded</SelectItem>
                      <SelectItem value="delegated">Delegated</SelectItem>
                    </SelectContent>
                  </Select>
                  <Button size="sm" className="h-7 px-2.5 text-[11px]" disabled={editSaving} onClick={async () => {
                    setEditSaving(true)
                    try {
                      await updateAgent(agent.id, { archetype: editArchetype })
                      onUpdate()
                      setEditing(false)
                    } catch { /* ignore */ }
                    setEditSaving(false)
                  }}>
                    {editSaving ? '...' : 'Save'}
                  </Button>
                  <Button variant="ghost" size="sm" className="h-7 px-2 text-[11px]" onClick={() => setEditing(false)}>Cancel</Button>
                </div>
              ) : (
                <div className="flex items-center gap-1.5">
                  <span>{archetypeLabels[archetype] || archetype}</span>
                  <button onClick={() => { setEditing(true); setEditArchetype(agent.archetype || 'autonomous') }}
                    className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit archetype">
                    <Pencil size={12} />
                  </button>
                </div>
              )}
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Product</span>
              <InlineEditProduct agentId={agent.id} value={agent.product || ''} onSaved={onUpdate} />
            </div>
          </div>
        </div>

        {/* Authentication */}
        <div>
          <SectionHeader title="Authentication" description="How this agent identifies itself to the gateway." />
          <AuthSection agent={agent} hasAS={hasAS} authIssuer={authIssuer} onRotateToken={onRotateToken} onUpdate={onUpdate} />
        </div>

        {/* Budget */}
        <div>
          <SectionHeader title="Budget" description="Spending limits and enforcement action.">
            {!editingBudget && (
              <button onClick={() => { setEditingBudget(true); setBudgetForm({ dailyUsd: agent.budget?.dailyUsd || 0, weeklyUsd: agent.budget?.weeklyUsd || 0, monthlyUsd: agent.budget?.monthlyUsd || 0, action: agent.budget?.action || 'defer' }) }}
                className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit budget">
                <Pencil size={12} />
              </button>
            )}
          </SectionHeader>
          {editingBudget ? (
            <div className="space-y-3">
              <div className="flex items-end gap-3">
                <div className="w-28">
                  <Label className="text-[10px] text-muted-foreground">Daily (USD)</Label>
                  <Input type="number" step="0.01" min="0" value={budgetForm.dailyUsd || ''} placeholder="0.00"
                    className="h-7 text-xs font-mono mt-0.5"
                    onChange={e => setBudgetForm(f => ({ ...f, dailyUsd: parseFloat(e.target.value) || 0 }))} />
                </div>
                <div className="w-28">
                  <Label className="text-[10px] text-muted-foreground">Weekly (USD)</Label>
                  <Input type="number" step="0.01" min="0" value={budgetForm.weeklyUsd || ''} placeholder="0.00"
                    className="h-7 text-xs font-mono mt-0.5"
                    onChange={e => setBudgetForm(f => ({ ...f, weeklyUsd: parseFloat(e.target.value) || 0 }))} />
                </div>
                <div className="w-28">
                  <Label className="text-[10px] text-muted-foreground">Monthly (USD)</Label>
                  <Input type="number" step="0.01" min="0" value={budgetForm.monthlyUsd || ''} placeholder="0.00"
                    className="h-7 text-xs font-mono mt-0.5"
                    onChange={e => setBudgetForm(f => ({ ...f, monthlyUsd: parseFloat(e.target.value) || 0 }))} />
                </div>
                <div>
                  <Label className="text-[10px] text-muted-foreground">On Exceed</Label>
                  <Select value={budgetForm.action} onValueChange={v => setBudgetForm(f => ({ ...f, action: v }))}>
                    <SelectTrigger className="h-7 text-xs mt-0.5 w-[120px]"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="defer">Defer (429)</SelectItem>
                      <SelectItem value="block">Block (403)</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className="flex gap-2">
                <Button size="sm" className="h-7 px-2.5 text-[11px]" disabled={budgetSaving} onClick={async () => {
                  setBudgetSaving(true)
                  try {
                    const budget = budgetForm.dailyUsd > 0 || budgetForm.weeklyUsd > 0 || budgetForm.monthlyUsd > 0
                      ? { dailyUsd: budgetForm.dailyUsd, weeklyUsd: budgetForm.weeklyUsd, monthlyUsd: budgetForm.monthlyUsd, action: budgetForm.action }
                      : undefined
                    await updateAgent(agent.id, { budget } as any)
                    onUpdate()
                    setEditingBudget(false)
                    fetchBudgetStatus(agent.id).then(setBudgetStatus).catch(() => {})
                  } catch { /* ignore */ }
                  setBudgetSaving(false)
                }}>
                  {budgetSaving ? '...' : 'Save'}
                </Button>
                <Button variant="ghost" size="sm" className="h-7 px-2 text-[11px]" onClick={() => setEditingBudget(false)}>Cancel</Button>
                {(agent.budget?.dailyUsd || agent.budget?.weeklyUsd || agent.budget?.monthlyUsd) && (
                  <Button variant="ghost" size="sm" className="h-7 px-2 text-[11px] text-destructive hover:text-destructive" onClick={async () => {
                    setBudgetSaving(true)
                    try {
                      await updateAgent(agent.id, { budget: { dailyUsd: 0, weeklyUsd: 0, monthlyUsd: 0, action: 'defer' } })
                      onUpdate()
                      setEditingBudget(false)
                    } catch { /* ignore */ }
                    setBudgetSaving(false)
                  }}>Remove Budget</Button>
                )}
              </div>
            </div>
          ) : agent.budget && (agent.budget.dailyUsd > 0 || agent.budget.weeklyUsd > 0 || agent.budget.monthlyUsd > 0) ? (
            <div className="divide-y divide-border/50 mt-3">
              {agent.budget.dailyUsd > 0 && (
                <div className="py-2.5">
                  <div className="flex items-center justify-between text-xs mb-1">
                    <span className="text-muted-foreground">Daily</span>
                    <span className="font-mono">{formatSpend(budgetStatus?.daily_spend ?? 0)} <span className="text-muted-foreground">/ ${agent.budget.dailyUsd.toFixed(2)}</span></span>
                  </div>
                  <div className="h-1.5 rounded-full bg-border overflow-hidden">
                    <div className="h-full rounded-full transition-all"
                      style={{
                        width: `${Math.max(Math.min((budgetStatus?.daily_pct ?? 0), 100), 2)}%`,
                        background: (budgetStatus?.daily_pct ?? 0) > 90 ? 'var(--red)' : (budgetStatus?.daily_pct ?? 0) > 70 ? 'var(--amber)' : 'var(--green)',
                      }} />
                  </div>
                </div>
              )}
              {agent.budget.weeklyUsd > 0 && (
                <div className="py-2.5">
                  <div className="flex items-center justify-between text-xs mb-1">
                    <span className="text-muted-foreground">Weekly</span>
                    <span className="font-mono">{formatSpend(budgetStatus?.weekly_spend ?? 0)} <span className="text-muted-foreground">/ ${agent.budget.weeklyUsd.toFixed(2)}</span></span>
                  </div>
                  <div className="h-1.5 rounded-full bg-border overflow-hidden">
                    <div className="h-full rounded-full transition-all"
                      style={{
                        width: `${Math.max(Math.min((budgetStatus?.weekly_pct ?? 0), 100), 2)}%`,
                        background: (budgetStatus?.weekly_pct ?? 0) > 90 ? 'var(--red)' : (budgetStatus?.weekly_pct ?? 0) > 70 ? 'var(--amber)' : 'var(--green)',
                      }} />
                  </div>
                </div>
              )}
              {agent.budget.monthlyUsd > 0 && (
                <div className="py-2.5">
                  <div className="flex items-center justify-between text-xs mb-1">
                    <span className="text-muted-foreground">Monthly</span>
                    <span className="font-mono">{formatSpend(budgetStatus?.monthly_spend ?? 0)} <span className="text-muted-foreground">/ ${agent.budget.monthlyUsd.toFixed(2)}</span></span>
                  </div>
                  <div className="h-1.5 rounded-full bg-border overflow-hidden">
                    <div className="h-full rounded-full transition-all"
                      style={{
                        width: `${Math.max(Math.min((budgetStatus?.monthly_pct ?? 0), 100), 2)}%`,
                        background: (budgetStatus?.monthly_pct ?? 0) > 90 ? 'var(--red)' : (budgetStatus?.monthly_pct ?? 0) > 70 ? 'var(--amber)' : 'var(--green)',
                      }} />
                  </div>
                </div>
              )}
              <div className="flex items-center gap-1.5 py-2 text-xs">
                <span className="text-muted-foreground">On exceed:</span>
                <Badge variant="outline" className="text-[9px] px-1.5 py-0 h-4 font-mono">
                  {agent.budget.action === 'block' ? 'Block 403' : 'Defer 429'}
                </Badge>
              </div>
            </div>
          ) : (
            <span className="text-xs text-muted-foreground">No budget limits set</span>
          )}
        </div>

        </div>{/* end LEFT COLUMN */}

        {/* ═══ RIGHT COLUMN ═══ */}
        <div className="space-y-7">

        {/* Model Access */}
        <div>
          <SectionHeader
            title="Model Access"
            description={
              isModelUnrestricted
                ? 'All models — routing strategy and model rules still apply.'
                : agent.allowedModelAccess && agent.allowedModelAccess.length > 0
                  ? `${agent.allowedModelAccess.length} access rule${agent.allowedModelAccess.length !== 1 ? 's' : ''} configured.`
                  : 'No access — this agent cannot use any models.'
            }
          >
            <button onClick={() => {
              setEditingModels(true)
              setModelAccessEntries(agent.allowedModelAccess || [])
              setEditDefaultModel(agent.defaultModel || '')
              setAccessMode(!agent.allowedModelAccess ? 'unrestricted' : agent.allowedModelAccess.length === 0 ? 'locked' : 'restricted')
            }}
              className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit model access">
              {isModelUnrestricted ? <Settings2 size={12} /> : <Pencil size={12} />}
            </button>
          </SectionHeader>
          <div className="space-y-1.5">
            {agent.allowedModelAccess && agent.allowedModelAccess.length > 0 ? (
              <div className="divide-y divide-border/50">
                {agent.allowedModelAccess.map((entry, i) => (
                  <div key={i} className="flex items-center gap-3 py-2 text-xs">
                    <span className="font-mono text-foreground">{entry.provider === '*' ? <span className="text-muted-foreground">Any provider</span> : entry.provider}</span>
                    <span className="text-muted-foreground">/</span>
                    <span className="font-mono text-foreground">{entry.model === '*' ? <span className="text-muted-foreground">Any model</span> : entry.model}</span>
                  </div>
                ))}
              </div>
            ) : agent.allowedModelAccess ? (
              <span className="text-xs text-muted-foreground">Locked out — no model access.</span>
            ) : (
              <span className="text-xs text-muted-foreground">All models accessible</span>
            )}
            {agent.defaultModel && (
              <div className="text-xs text-muted-foreground">
                Default: <span className="font-mono text-foreground">{agent.defaultModel}</span>
              </div>
            )}
          </div>

          {/* Model Access Sheet */}
          <Sheet open={editingModels} onOpenChange={o => { if (!o) setEditingModels(false) }}>
          <SheetContent side="right" className="w-[380px] sm:w-[420px] flex flex-col">
            <SheetHeader>
              <SheetTitle>Model Access — {agent.id}</SheetTitle>
              <SheetDescription>Define which (provider, model) combinations this agent can use.</SheetDescription>
            </SheetHeader>
            <div className="flex-1 overflow-y-auto space-y-4 py-4">
              {/* Access mode radio */}
              <div className="space-y-1">
                <Label className="text-xs font-medium text-muted-foreground">Access Mode</Label>
                {([
                  { value: 'unrestricted' as const, label: 'All models', desc: 'No agent-level restrictions. Routing strategy and model rules still apply.' },
                  { value: 'restricted' as const, label: 'Specific models only', desc: 'Only the (provider, model) combinations listed below. Routing strategy and model rules still apply.' },
                  { value: 'locked' as const, label: 'No access', desc: 'This agent cannot use any models.' },
                ]).map(mode => (
                  <label key={mode.value} className="flex items-start gap-2.5 py-2 px-2 rounded cursor-pointer hover:bg-muted/40 transition-colors">
                    <input type="radio" name="accessMode" checked={accessMode === mode.value} onChange={() => setAccessMode(mode.value)}
                      className="accent-primary mt-0.5" />
                    <div>
                      <span className="text-xs font-medium text-foreground">{mode.label}</span>
                      <p className="text-[11px] text-muted-foreground leading-tight mt-0.5">{mode.desc}</p>
                    </div>
                  </label>
                ))}
              </div>

              {/* Editable rules table (only when restricted) */}
              {accessMode === 'restricted' && (
                <div className="space-y-3">
                  <Label className="text-xs font-medium text-muted-foreground">Rules ({modelAccessEntries.length})</Label>
                  {modelAccessEntries.map((entry, i) => (
                    <div key={i} className="flex items-center gap-2">
                      <Select value={entry.provider} onValueChange={v => {
                        const next = [...modelAccessEntries]
                        next[i] = { ...next[i], provider: v }
                        setModelAccessEntries(next)
                      }}>
                        <SelectTrigger className="h-8 text-xs font-mono w-[45%]"><SelectValue placeholder="Provider" /></SelectTrigger>
                        <SelectContent>
                          <SelectItem value="*">Any Provider (*)</SelectItem>
                          {providerList.map(p => (
                            <SelectItem key={p.name} value={p.name}>{p.name}</SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      {/* Model: Select from provider's models + custom glob input */}
                      {(() => {
                        const modelsForProvider = entry.provider === '*'
                          ? availableModels
                          : availableModels.filter(m => m.owned_by === entry.provider)
                        const isCustom = entry.model && entry.model !== '*' && !modelsForProvider.some(m => m.id === entry.model)
                        return isCustom ? (
                          <div className="flex items-center gap-1 flex-1">
                            <Input
                              value={entry.model}
                              onChange={e => {
                                const next = [...modelAccessEntries]
                                next[i] = { ...next[i], model: e.target.value }
                                setModelAccessEntries(next)
                              }}
                              placeholder="e.g., claude-*, *"
                              className="h-8 text-xs font-mono flex-1"
                            />
                            <button onClick={() => {
                              const next = [...modelAccessEntries]
                              next[i] = { ...next[i], model: '*' }
                              setModelAccessEntries(next)
                            }} className="text-[10px] text-muted-foreground hover:text-foreground cursor-pointer bg-transparent border-0 p-0 shrink-0" title="Switch to dropdown">▾</button>
                          </div>
                        ) : (
                          <Select value={entry.model || '*'} onValueChange={v => {
                            const next = [...modelAccessEntries]
                            if (v === '__custom__') {
                              next[i] = { ...next[i], model: '' }
                            } else {
                              next[i] = { ...next[i], model: v }
                            }
                            setModelAccessEntries(next)
                          }}>
                            <SelectTrigger className="h-8 text-xs font-mono flex-1"><SelectValue placeholder="Model" /></SelectTrigger>
                            <SelectContent>
                              <SelectItem value="*">Any Model (*)</SelectItem>
                              {modelsForProvider.map(m => (
                                <SelectItem key={m.id} value={m.id}>{m.id}</SelectItem>
                              ))}
                              <SelectItem value="__custom__" className="text-muted-foreground italic">Custom pattern...</SelectItem>
                            </SelectContent>
                          </Select>
                        )
                      })()}
                      <button onClick={() => setModelAccessEntries(modelAccessEntries.filter((_, j) => j !== i))}
                        className="text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0 p-0 text-sm">&times;</button>
                    </div>
                  ))}
                  <Button variant="outline" size="sm" className="w-full"
                    onClick={() => setModelAccessEntries([...modelAccessEntries, { provider: '*', model: '*' }])}>
                    + Add Rule
                  </Button>
                </div>
              )}

              {/* Default Model */}
              <div>
                <Label className="text-xs font-medium text-muted-foreground">Default Model</Label>
                <Select value={editDefaultModel || '__none__'} onValueChange={v => setEditDefaultModel(v === '__none__' ? '' : v)}>
                  <SelectTrigger className="h-8 text-xs font-mono mt-1"><SelectValue placeholder="(none)" /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">(none)</SelectItem>
                    {availableModels.map(m => (
                      <SelectItem key={m.id} value={m.id}>{m.id}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>

            {/* Footer */}
            <div className="flex items-center gap-2 pt-4 border-t border-border">
              <Button className="flex-1" disabled={modelSaving} onClick={async () => {
                setModelSaving(true)
                try {
                  const payload: { allowedModelAccess?: ModelAccessEntry[] | null; defaultModel?: string } = {
                    defaultModel: editDefaultModel || undefined,
                  }
                  if (accessMode === 'unrestricted') {
                    payload.allowedModelAccess = null // explicit null clears restrictions
                  } else if (accessMode === 'locked') {
                    payload.allowedModelAccess = []
                  } else {
                    payload.allowedModelAccess = modelAccessEntries.filter(e => e.provider.trim() && e.model.trim())
                  }
                  await updateAgent(agent.id, payload)
                  onUpdate()
                  setEditingModels(false)
                } catch { /* ignore */ }
                setModelSaving(false)
              }}>
                {modelSaving ? 'Saving...' : accessMode === 'unrestricted' ? 'Save (unrestricted)' : accessMode === 'locked' ? 'Save (no access)' : `Save (${modelAccessEntries.length} rules)`}
              </Button>
              <Button variant="outline" onClick={() => setEditingModels(false)}>Cancel</Button>
            </div>
          </SheetContent>
          </Sheet>
        </div>

        {/* Server Access */}
        <div>
          <SectionHeader title="Server Access" description={isUnrestricted ? 'All servers accessible.' : `${(agent.allowedServers || []).length} of ${servers.length} servers.`}>
            <button onClick={() => { setEditingServers(true); setServerSelections(isUnrestricted ? [...servers] : [...(agent.allowedServers || [])]) }}
              className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit server access">
              <Pencil size={12} />
            </button>
          </SectionHeader>
          <div className="space-y-1.5">
            {isUnrestricted ? (
              <div className="flex flex-wrap gap-1.5">
                {servers.map(s => (
                  <span key={s} className="inline-flex items-center px-2 py-0.5 rounded text-xs font-mono bg-muted/50 border border-border">{s}</span>
                ))}
              </div>
            ) : (agent.allowedServers && agent.allowedServers.length > 0) ? (
              <div className="flex flex-wrap gap-1.5">
                {agent.allowedServers.map(s => (
                  <span key={s} className="inline-flex items-center px-2 py-0.5 rounded text-xs font-mono bg-muted/50 border border-border">{s}</span>
                ))}
              </div>
            ) : (
              <span className="text-xs text-muted-foreground">All servers accessible</span>
            )}
          </div>

          {/* Server Access Sheet */}
          <Sheet open={editingServers} onOpenChange={o => { if (!o) setEditingServers(false) }}>
            <SheetContent side="right" className="w-[380px] sm:w-[420px] flex flex-col">
              <SheetHeader>
                <SheetTitle>Server Access — {agent.id}</SheetTitle>
                <SheetDescription>Toggle which MCP servers this agent can reach.</SheetDescription>
              </SheetHeader>
              <div className="flex-1 overflow-y-auto py-4 space-y-1">
                {servers.map(serverName => {
                  const checked = serverSelections.includes(serverName)
                  const serverToolCount = tools.filter(t => t.server === serverName).length
                  return (
                    <label key={serverName} className="flex items-center gap-2.5 py-1.5 px-2 rounded cursor-pointer hover:bg-muted/40 transition-colors">
                      <Switch
                        checked={checked}
                        onCheckedChange={v => {
                          setServerSelections(prev => v ? [...prev, serverName] : prev.filter(s => s !== serverName))
                        }}
                      />
                      <span className="font-mono text-sm">{serverName}</span>
                      <span className="text-xs text-muted-foreground">{serverToolCount} tools</span>
                    </label>
                  )
                })}
              </div>
              <div className="flex items-center gap-2 pt-4 border-t border-border">
                <Button className="flex-1" disabled={serverSaving} onClick={async () => {
                  setServerSaving(true)
                  try {
                    await updateAgentServers(agent.id, serverSelections)
                    onUpdate()
                    setEditingServers(false)
                  } catch { /* ignore */ }
                  setServerSaving(false)
                }}>
                  {serverSaving ? 'Saving...' : `Save (${serverSelections.length} servers)`}
                </Button>
                <Button variant="outline" onClick={() => setEditingServers(false)}>Cancel</Button>
              </div>
            </SheetContent>
          </Sheet>
        </div>

        {/* Rules Affecting This Agent */}
        {affectingRules.length > 0 && (
          <div>
            <SectionHeader title={`Rules Affecting This Agent (${affectingRules.length})`} description="Governance rules that apply to this agent." />
            <div className="flex flex-col gap-1">
              {affectingRules.slice(0, 5).map((r, i) => (
                <div key={i} className="flex items-center gap-2 text-xs">
                  <span style={{
                    padding: '1px 5px', borderRadius: '3px', fontSize: '9px', fontWeight: 600,
                    background: r.rule_type === 'model' ? 'color-mix(in srgb, var(--purple) 15%, transparent)' : 'color-mix(in srgb, var(--blue) 15%, transparent)',
                    color: r.rule_type === 'model' ? 'var(--purple)' : 'var(--blue)',
                  }}>{r.rule_type === 'model' ? 'LLM' : 'MCP'}</span>
                  <span className="font-mono text-foreground">{r.tool}</span>
                  <span style={{
                    padding: '1px 6px', borderRadius: '3px', fontSize: '10px', fontWeight: 600,
                    background: `color-mix(in srgb, ${actionColor(r.action)} 15%, transparent)`,
                    color: actionColor(r.action),
                  }}>{r.action.replace('require_', '')}</span>
                </div>
              ))}
              {affectingRules.length > 5 && (
                <button className="text-xs text-primary hover:underline text-left mt-1"
                  onClick={() => { window.location.hash = 'rules' }}>
                  View all {affectingRules.length} rules →
                </button>
              )}
            </div>
          </div>
        )}

        {/* Monitoring Config (editable) */}
        <MonitoringEditor agent={agent} onUpdate={onUpdate} />

        </div>{/* end RIGHT COLUMN */}

      </div>{/* end 2-col grid */}

      {/* Row 2: Effective Server Permissions (full-width) */}
      {effectivePerms.length > 0 && (
        <div className="mb-7">
          <SectionHeader title={`Effective Server Permissions (${effectivePerms.reduce((n, g) => n + g.tools.length, 0)} tools)`} description="Combined tool access from server restrictions and governance rules." />
          {effectivePerms.map(group => (
            <div key={group.server} className="mb-3">
              <div className="text-xs text-primary font-medium mb-1.5">{group.server}</div>
              <div className="flex flex-wrap gap-1.5">
                {group.tools.map(({ tool, status }) => {
                  const clsLabel = classLabels[tool.category] || tool.category || 'READ'
                  const clsClr = classColor(tool.category)
                  const chipBg = status.label === 'allowed' ? 'var(--bg)' : `color-mix(in srgb, ${status.color} 8%, var(--bg))`
                  const lastSeen = toolLastSeen[tool.name]
                  const isStale = status.label === 'allowed' && (!lastSeen || (Date.now() - lastSeen) > STALE_MS)
                  return (
                    <span key={tool.name}
                      onClick={e => {
                        e.stopPropagation()
                        const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
                        setToolPopup({ name: tool.name, pos: { x: rect.left, y: rect.bottom + 4 } })
                      }}
                      style={{
                        display: 'inline-flex', alignItems: 'center', gap: '4px',
                        padding: '3px 7px', borderRadius: '4px', fontSize: '12px',
                        background: chipBg, border: '1px solid var(--border)',
                        fontFamily: MONO, color: 'var(--text)', cursor: 'pointer',
                        position: 'relative',
                      }}>
                      {isStale && (
                        <span title="No calls in 7 days" style={{
                          position: 'absolute', top: '-2px', right: '-2px',
                          width: '5px', height: '5px', borderRadius: '50%', background: 'var(--amber)',
                        }} />
                      )}
                      <span style={{ color: status.color, fontSize: '13px', fontWeight: 600, lineHeight: 1 }}>{status.icon}</span>
                      {tool.name}
                      <span style={{
                        fontSize: '9px', fontWeight: 700, padding: '1px 4px', borderRadius: '2px',
                        background: `color-mix(in srgb, ${clsClr} 15%, transparent)`, color: clsClr,
                      }}>{clsLabel}</span>
                      {(agent.acknowledgedTools || []).includes(tool.name) && (
                        <span style={{
                          fontSize: '9px', padding: '1px 4px', borderRadius: '2px',
                          background: 'rgba(245,158,11,0.1)', color: 'var(--amber)', fontWeight: 600,
                        }}>ack</span>
                      )}
                    </span>
                  )
                })}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Tool access popup */}
      {toolPopup && (
        <ToolAccessPopup
          toolName={toolPopup.name}
          agentId={agent.id}
          agent={agent}
          rules={rules}
          position={toolPopup.pos}
          onClose={() => setToolPopup(null)}
          onUpdate={onUpdate}
        />
      )}

      </>}{/* end Configuration tab */}
    </div>
  )
}

function formatSpend(usd: number): string {
  if (usd >= 1) return `$${usd.toFixed(2)}`
  if (usd >= 0.01) return `$${usd.toFixed(4)}`
  if (usd > 0) return `$${usd.toFixed(6)}`
  return '$0.00'
}

/* ═══════════════════════════════════════════════════════════════
   Auth Section (extracted for clarity)
   ═══════════════════════════════════════════════════════════════ */

function AuthSection({ agent, hasAS, authIssuer, onRotateToken, onUpdate }: {
  agent: AgentConfig; hasAS: boolean; authIssuer: string
  onRotateToken: () => void; onUpdate: () => void
}) {
  if (agent.hasToken) {
    return (
      <div className="flex flex-col gap-1.5 text-sm">
        <span className="flex items-center gap-2">
          <Badge variant="success" className="text-[10px] px-1.5 py-0">Token</Badge>
          <span>Bearer token</span>
          <span className="font-mono text-muted-foreground tracking-widest">••••••</span>
          <span className="text-[11px] text-muted-foreground">(hashed)</span>
        </span>
        <div className="flex gap-2">
          <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]" onClick={onRotateToken}>↻ Rotate</Button>
          {hasAS && (
            <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]" onClick={async () => {
              try { await updateAgent(agent.id, { authMethod: 'jwt' } as any); onUpdate() } catch { /* ignore */ }
            }}>Switch to JWT</Button>
          )}
        </div>
      </div>
    )
  }

  if (agent.authMethod === 'jwt') {
    return (
      <div className="flex flex-col gap-1.5 text-sm">
        <span className="flex items-center gap-2">
          <Badge variant="secondary" className="text-[10px] px-1.5 py-0">JWT</Badge>
          <span>External AS</span>
        </span>
        <div className="text-[11px] text-muted-foreground p-2 rounded bg-muted/50 border border-border">
          <div>Issuer: <span className="font-mono text-foreground">{authIssuer}</span></div>
          <div>JWT <code className="font-mono">sub</code> must be: <span className="font-mono text-foreground">{agent.id}</span></div>
        </div>
        <Button variant="outline" size="sm" className="h-6 px-2 text-[11px] self-start" onClick={async () => {
          try { await updateAgent(agent.id, { authMethod: 'token' } as any); onRotateToken() } catch { /* ignore */ }
        }}>Switch to token</Button>
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <span className="flex items-center gap-2">
        <Badge variant="secondary" className="text-[10px] px-1.5 py-0">MCP</Badge>
        <span>Identified via client info</span>
        {!agent.authRiskAccepted && (
          <Badge variant="warning" className="text-[10px] px-1.5 py-0">No Auth</Badge>
        )}
      </span>
      <div className="flex gap-2 flex-wrap">
        <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]" onClick={onRotateToken}>Generate token</Button>
        {hasAS && (
          <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]" onClick={async () => {
            try { await updateAgent(agent.id, { authMethod: 'jwt' } as any); onUpdate() } catch { /* ignore */ }
          }}>Use JWT</Button>
        )}
        {!agent.authRiskAccepted && (
          <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]" onClick={async () => {
            try { await updateAgent(agent.id, { authRiskAccepted: true } as any); onUpdate() } catch { /* ignore */ }
          }}>Accept risk</Button>
        )}
      </div>
    </div>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Tool Access Popup
   ═══════════════════════════════════════════════════════════════ */

function ToolAccessPopup({ toolName, agentId, agent, rules, position, onClose, onUpdate }: {
  toolName: string; agentId: string; agent: AgentConfig; rules: RuleEntry[]
  position: { x: number; y: number }; onClose: () => void; onUpdate: () => void
}) {
  const status = toolStatus(toolName, agentId, agent, rules)
  const options: Array<{ icon: string; label: string; desc: string; color: string; value: string }> = [
    { icon: '●', label: 'Allowed', desc: 'Visible and callable', color: 'var(--green)', value: 'allowed' },
    { icon: '✕', label: 'Blocked', desc: 'Hard deny — fenced off', color: 'var(--red)', value: 'blocked' },
    { icon: '◌', label: 'Hidden', desc: 'Not listed, but callable', color: 'var(--muted)', value: 'hidden' },
  ]

  const handleSelect = async (value: string) => {
    try {
      const blocked = new Set(agent.blockedTools || [])
      const hidden = new Set(agent.hiddenTools || [])
      blocked.delete(toolName); hidden.delete(toolName)
      if (value === 'blocked') blocked.add(toolName)
      if (value === 'hidden') hidden.add(toolName)
      const { updateAgentTools } = await import('@/lib/api')
      await updateAgentTools(agentId, {
        blockedTools: Array.from(blocked),
        hiddenTools: Array.from(hidden),
      })
    } catch (e) { console.error(e) }
    onClose()
    onUpdate()
  }

  return (
    <>
      <div onClick={onClose} className="fixed inset-0 z-[999]" />
      <div className="fixed z-[1000] w-[280px] rounded-lg bg-popover text-popover-foreground shadow-[0_8px_30px_rgba(0,0,0,0.12)] overflow-hidden" style={{
        left: Math.min(position.x, window.innerWidth - 300),
        top: Math.min(position.y, window.innerHeight - 200),
      }}>
        {/* Header: compact, single block */}
        <div className="px-3.5 py-2.5">
          <span className="text-[13px] text-foreground">
            Set access for <strong className="font-mono">{toolName}</strong>
          </span>
        </div>
        {/* Options: tight rows */}
        <div className="border-t border-border/50 py-0.5">
          {options.map(opt => {
            const isActive = status.label === opt.value
            return (
              <div key={opt.value}
                onClick={() => handleSelect(opt.value)}
                className="flex items-center justify-between px-3.5 py-2 cursor-pointer hover:bg-accent/50 transition-colors"
                style={{ background: isActive ? `color-mix(in srgb, ${opt.color} 8%, transparent)` : undefined }}
              >
                <div className="flex items-center gap-2">
                  <span style={{ color: opt.color, fontSize: '13px', fontWeight: 600 }}>{opt.icon}</span>
                  <span style={{ fontSize: '13px', fontWeight: 500, color: opt.color }}>{opt.label}</span>
                </div>
                <span className="text-[11px] text-muted-foreground">{opt.desc}</span>
              </div>
            )
          })}
        </div>
      </div>
    </>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Inline Edit Product
   ═══════════════════════════════════════════════════════════════ */

function InlineEditProduct({ agentId, value, onSaved }: { agentId: string; value: string; onSaved: () => void }) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(value)
  const [saving, setSaving] = useState(false)

  const save = async () => {
    if (draft === value) { setEditing(false); return }
    setSaving(true)
    try {
      await updateAgentProduct(agentId, draft)
      onSaved()
      setEditing(false)
    } catch { /* ignore */ }
    setSaving(false)
  }

  if (editing) {
    return (
      <div className="flex gap-1.5 items-center">
        <Input
          autoFocus value={draft}
          onChange={e => setDraft(e.target.value)}
          onKeyDown={e => { if (e.key === 'Enter') save(); if (e.key === 'Escape') setEditing(false) }}
          onBlur={save} placeholder="e.g., Analytics" disabled={saving}
          className="h-7 text-xs font-mono w-40"
        />
      </div>
    )
  }

  return (
    <div className="flex items-center gap-1.5 text-sm cursor-pointer" onClick={() => { setDraft(value); setEditing(true) }}
      style={{ color: value ? 'var(--text)' : 'var(--muted)' }} title="Click to edit">
      <span>{value || 'Not assigned'}</span>
      <span className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors">
        <Pencil size={12} />
      </span>
    </div>
  )
}
