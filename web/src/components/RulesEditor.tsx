import { useState, useCallback, useEffect, useMemo } from 'react'
import { Scale, Cpu, Wrench } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { useGatewayStore } from '@/stores/gateway-store'
import { PageHeader } from '@/components/ui/page-header'
import { SubTabBar, SubTab } from '@/components/ui/sub-tab'
import { TableHeader } from '@/components/ui/data-table'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'
import {
  fetchRulesConfig,
  fetchAgentConfigs,
  fetchModels,
  fetchProviders,
  createRule,
  deleteRule,
  fetchRuleStats,
  type RuleEntry,
  type AgentConfig,
  type ModelEntry,
  type ProviderConfig,
  type RuleStatsResult,
  type RuleStat,
} from '@/lib/api'


function actionColor(action: string): string {
  switch (action) {
    case 'block': return 'var(--red)'
    case 'require_approval': return 'var(--purple)'
    case 'require_consent': return 'var(--purple)'
    case 'rate_limit': return 'var(--amber)'
    case 'hide': return 'var(--muted)'
    default: return 'var(--green)'
  }
}

function actionLabel(action: string): string {
  switch (action) {
    case 'require_approval': return 'approval (admin decides)'
    case 'require_consent': return 'consent (user decides)'
    case 'rate_limit': return 'rate limit'
    default: return action
  }
}

interface RuleFormState {
  tool: string
  server: string
  agent: string
  action: string
  reason: string
  rateLimit: string
  notify: string
  retryMethod: string
  statusWebhook: string
  consentTitle: string
  consentDescription: string
  consentFields: string
}

const emptyRuleForm: RuleFormState = {
  tool: '', server: '', agent: '', action: 'allow', reason: '',
  rateLimit: '', notify: '', retryMethod: 'poll', statusWebhook: '',
  consentTitle: '', consentDescription: '', consentFields: '',
}

type RuleTab = 'mcp' | 'model'

export function RulesEditor() {
  const sseDefaultAction = useGatewayStore(s => s.defaultAction)
  const toolProfiles = useGatewayStore(s => s.tools)
  const servers = useGatewayStore(s => s.servers)
  const serverNames = useMemo(() => new Set(servers.map(sv => sv.name)), [servers])
  const [ruleTab, setRuleTab] = useState<RuleTab>('mcp')
  const [rules, setRules] = useState<RuleEntry[]>([])
  const [agents, setAgents] = useState<AgentConfig[]>([])
  const [availableModels, setAvailableModels] = useState<ModelEntry[]>([])
  const [providerList, setProviderList] = useState<ProviderConfig[]>([])
  const [showForm, setShowForm] = useState(false)
  const [editingIndex, setEditingIndex] = useState<number | null>(null)
  const [form, setForm] = useState<RuleFormState>(emptyRuleForm)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [ruleStats, setRuleStats] = useState<RuleStatsResult | null>(null)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const isModelTab = ruleTab === 'model'

  // Build a lookup map for per-rule stats
  const ruleStatsMap = useMemo(() => {
    if (!ruleStats) return new Map<number, RuleStat>()
    return new Map(ruleStats.rules.map(r => [r.index, r]))
  }, [ruleStats])

  const loadData = useCallback(async () => {
    try {
      const [rulesData, agentsData] = await Promise.all([fetchRulesConfig(ruleTab), fetchAgentConfigs()])
      setRules(rulesData.rules || [])
      setAgents(agentsData.agents || [])
      fetchRuleStats('7d').then(setRuleStats).catch(() => {})
    } catch (e) {
      console.error('Failed to load rules data:', e)
    }
  }, [ruleTab])

  // Load models + providers for model rule dropdowns
  useEffect(() => {
    fetchModels().then(r => setAvailableModels(r.data || [])).catch(() => {})
    fetchProviders().then(r => setProviderList(r.providers || [])).catch(() => {})
  }, [])

  useEffect(() => { loadData() }, [loadData])

  // Check for prefilled rule from recommendations / FeedRow hover actions
  useEffect(() => {
    const prefill = sessionStorage.getItem('prefillRule')
    if (prefill) {
      sessionStorage.removeItem('prefillRule')
      try {
        const data = JSON.parse(prefill)
        if (data.rule_type === 'model') setRuleTab('model')
        setForm(f => ({
          ...f,
          tool: data.tool || '', server: data.server || '',
          action: data.action || 'block', reason: data.reason || '',
        }))
        setShowForm(true)
      } catch { /* ignore */ }
    }
  }, [])

  // Check for prefilled rule context from tool catalog slide-in
  const createRuleContext = useGatewayStore(s => s.createRuleContext)
  const setCreateRuleContext = useGatewayStore(s => s.setCreateRuleContext)
  useEffect(() => {
    if (createRuleContext) {
      setForm(f => ({
        ...f,
        tool: createRuleContext.tool || '',
        server: createRuleContext.server || '',
      }))
      setShowForm(true)
      setCreateRuleContext(null) // consume once
    }
  }, [createRuleContext])

  // Derive default action from stored * rule (source of truth), fall back to SSE init value
  const defaultAction = useMemo(() => {
    const starRule = rules.find(r => r.tool === '*')
    return starRule ? starRule.action : sseDefaultAction
  }, [rules, sseDefaultAction])

  // Filter out default * rule from table
  const displayRules = useMemo(() =>
    rules.filter(r => r.tool !== '*').map(r => ({ ...r, originalIndex: rules.indexOf(r) })),
    [rules],
  )

  // Unique tools from discovered profiles
  const discoveredTools = useMemo(() => {
    const names = new Set(toolProfiles.map(t => t.name))
    return Array.from(names).sort()
  }, [toolProfiles])

  // Map tool -> server
  const toolServerMap = useMemo(() => {
    const map: Record<string, string> = {}
    for (const t of toolProfiles) map[t.name] = t.server
    return map
  }, [toolProfiles])

  // Available actions differ by rule type
  const availableActions = isModelTab
    ? ['allow', 'block', 'rate_limit', 'require_approval']
    : ['allow', 'block', 'rate_limit', 'hide', 'require_consent', 'require_approval']

  const onToolChange = (tool: string) => {
    const server = toolServerMap[tool] || ''
    setForm(f => ({ ...f, tool, server }))
  }

  const resetForm = () => {
    setForm(emptyRuleForm)
    setShowForm(false)
    setEditingIndex(null)
    setError(null)
  }

  const handleEdit = (rule: RuleEntry & { originalIndex: number }) => {
    setForm({
      tool: rule.tool, server: rule.server || '', agent: rule.agents?.[0] || '',
      action: rule.action, reason: rule.reason || '', rateLimit: rule.rate_limit || '',
      notify: rule.notify || '', retryMethod: rule.retryMethod || 'poll',
      statusWebhook: rule.statusWebhook || '',
      consentTitle: rule.consentForm?.title || '', consentDescription: rule.consentForm?.description || '',
      consentFields: rule.consentForm?.fields?.join(', ') || '',
    })
    setEditingIndex(rule.originalIndex)
    setShowForm(true)
    setError(null)
  }

  const handleSubmit = async () => {
    if (!form.tool) return
    try {
      setLoading(true); setError(null)
      const payload: Record<string, unknown> = {
        tool: form.tool,
        action: form.action,
        rule_type: ruleTab,
      }
      if (form.server) payload.server = form.server
      if (form.agent) payload.agents = [form.agent]
      if (form.reason) payload.reason = form.reason
      if (form.action === 'rate_limit' && form.rateLimit) payload.rate_limit = form.rateLimit
      if ((form.action === 'require_approval') && form.notify) payload.notify = form.notify
      if (form.action === 'require_approval') {
        payload.retryMethod = form.retryMethod
        if (form.statusWebhook) payload.statusWebhook = form.statusWebhook
      }
      if (form.action === 'require_consent') {
        const cf: Record<string, unknown> = {}
        if (form.consentTitle) cf.title = form.consentTitle
        if (form.consentDescription) cf.description = form.consentDescription
        if (form.consentFields) cf.fields = form.consentFields.split(',').map(s => s.trim()).filter(Boolean)
        if (Object.keys(cf).length > 0) payload.consentForm = cf
      }
      // If editing, delete old rule first
      if (editingIndex !== null) {
        await deleteRule(editingIndex)
      }
      await createRule(payload as unknown as RuleEntry)

      // Ensure * default rule stays last (delete + re-add if it shifted)
      const refreshed = await fetchRulesConfig()
      const freshRules: RuleEntry[] = refreshed.rules || []
      const starIdx = freshRules.findIndex(r => r.tool === '*')
      if (starIdx >= 0 && starIdx < freshRules.length - 1) {
        await deleteRule(starIdx)
        await createRule({ tool: '*', action: freshRules[starIdx].action } as unknown as RuleEntry)
      }

      resetForm()
      await loadData()
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  const handleDelete = (index: number) => {
    showConfirm({
      title: 'Delete rule',
      message: 'Delete this rule? This cannot be undone.',
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteRule(index)
          await loadData()
        } catch (e) {
          setError(String(e))
        }
      },
    })
  }

  const handleDefaultToggle = async (action: 'allow' | 'block') => {
    try {
      // Find and delete existing * rule, then create new one
      const starIdx = rules.findIndex(r => r.tool === '*')
      if (starIdx >= 0) await deleteRule(starIdx)
      await createRule({ tool: '*', action } as Parameters<typeof createRule>[0])
      await loadData()
    } catch (e) {
      setError(String(e))
    }
  }

  return (
    <div className="flex flex-col h-full">
      <div className="p-4 pb-3">
        <PageHeader
          title="Rules"
          icon={<Scale className="w-5 h-5 text-primary" />}
          description={isModelTab
            ? 'Model governance rules. First-match-wins evaluation on LLM calls.'
            : 'First-match-wins governance rules. Tools without a matching rule use the default action.'}
          badge={displayRules.length}
        >
          <Button onClick={() => { resetForm(); setShowForm(true) }}>
            {isModelTab ? '+ Add Model Rule' : '+ Add Rule'}
          </Button>
        </PageHeader>
      </div>

      {/* Rule type tabs + default action */}
      <SubTabBar trailing={
        <div className="flex items-center gap-2.5">
          <span className="text-xs text-muted-foreground">Default:</span>
          <div className="flex rounded-md overflow-hidden border border-border">
            <button onClick={() => handleDefaultToggle('allow')}
              className="px-3 py-1 text-[11px] font-semibold cursor-pointer border-none"
              style={{
                background: defaultAction === 'allow' ? 'color-mix(in srgb, var(--green) 20%, transparent)' : 'transparent',
                color: defaultAction === 'allow' ? 'var(--green)' : 'var(--muted)',
              }}>
              Allow
            </button>
            <button onClick={() => handleDefaultToggle('block')}
              className="px-3 py-1 text-[11px] font-semibold cursor-pointer border-none"
              style={{
                borderLeft: '1px solid var(--border)',
                background: defaultAction === 'block' ? 'color-mix(in srgb, var(--red) 20%, transparent)' : 'transparent',
                color: defaultAction === 'block' ? 'var(--red)' : 'var(--muted)',
              }}>
              Block
            </button>
          </div>
        </div>
      }>
        <SubTab active={ruleTab === 'mcp'} onClick={() => setRuleTab('mcp')}>
          <Wrench size={14} />
          MCP Tools
          {!isModelTab && displayRules.length > 0 && <span className="text-[11px] font-semibold ml-0.5 text-muted-foreground">({displayRules.length})</span>}
        </SubTab>
        <SubTab active={ruleTab === 'model'} onClick={() => setRuleTab('model')}>
          <Cpu size={14} />
          Models
          {isModelTab && displayRules.length > 0 && <span className="text-[11px] font-semibold ml-0.5 text-muted-foreground">({displayRules.length})</span>}
        </SubTab>
      </SubTabBar>

      {/* Add/Edit rule sheet */}
      <Sheet open={showForm} onOpenChange={open => { if (!open) resetForm() }}>
        <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
          <SheetHeader className="px-6 pt-6 pb-4">
            <SheetTitle>{editingIndex !== null ? 'Edit Rule' : isModelTab ? 'Add Model Rule' : 'Add Rule'}</SheetTitle>
            <SheetDescription>
              {editingIndex !== null
                ? 'Update this governance rule.'
                : isModelTab
                  ? 'Create a governance rule for LLM model calls.'
                  : 'Create a new governance rule for a tool.'}
            </SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-4 space-y-4">
            <div className="space-y-2">
              <Label className="text-xs font-medium">{isModelTab ? 'Model' : 'Tool'}</Label>
              {isModelTab ? (() => {
                const isCustomModel = form.tool && form.tool !== '*' && !availableModels.some(m => m.id === form.tool)
                return isCustomModel ? (
                  <div className="flex items-center gap-1">
                    <Input
                      value={form.tool}
                      placeholder="gpt-*, claude-*, or * for all"
                      className="h-9 text-sm font-mono flex-1"
                      onChange={e => setForm(f => ({ ...f, tool: e.target.value }))}
                    />
                    <button onClick={() => setForm(f => ({ ...f, tool: '*' }))}
                      className="text-xs text-muted-foreground hover:text-foreground cursor-pointer bg-transparent border-0 p-1 shrink-0" title="Switch to dropdown">▾</button>
                  </div>
                ) : (
                  <Select value={form.tool || '*'} onValueChange={v => {
                    if (v === '__custom__') {
                      setForm(f => ({ ...f, tool: '' }))
                    } else if (v === '*') {
                      setForm(f => ({ ...f, tool: '*', server: '' }))
                    } else {
                      // Auto-fill provider only if exactly one provider serves this model
                      const serving = providerList.filter(p =>
                        p.allowed_models && p.allowed_models.length > 0
                          ? p.allowed_models.includes(v)
                          : true // empty allowed_models = accepts any
                      )
                      const autoProvider = serving.length === 1 ? serving[0].name : ''
                      setForm(f => ({ ...f, tool: v, server: autoProvider }))
                    }
                  }}>
                    <SelectTrigger className="h-9 text-sm font-mono"><SelectValue placeholder="Select model..." /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="*">All models (*)</SelectItem>
                      {(() => {
                        const byProvider: Record<string, ModelEntry[]> = {}
                        for (const m of availableModels) {
                          const key = m.owned_by || 'unknown'
                          if (!byProvider[key]) byProvider[key] = []
                          byProvider[key].push(m)
                        }
                        return Object.entries(byProvider).map(([prov, models]) => (
                          models.map(m => (
                            <SelectItem key={m.id} value={m.id}>
                              <span className="font-mono">{m.id}</span>
                              <span className="text-muted-foreground ml-2 text-[10px]">{prov}</span>
                            </SelectItem>
                          ))
                        )).flat()
                      })()}
                      <SelectItem value="__custom__" className="italic text-muted-foreground">Custom pattern...</SelectItem>
                    </SelectContent>
                  </Select>
                )
              })() : (
                <Select value={form.tool || '_none'} onValueChange={v => onToolChange(v === '_none' ? '' : v)}>
                  <SelectTrigger className="h-9 text-sm font-mono"><SelectValue placeholder="Select tool..." /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="_none">Select tool...</SelectItem>
                    {discoveredTools.map(t => (
                      <SelectItem key={t} value={t}>{t}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">{isModelTab ? 'Provider' : 'Server'}</Label>
              {isModelTab ? (() => {
                const isCustomProvider = form.server && !providerList.some(p => p.name === form.server)
                return (<>
                  {isCustomProvider ? (
                    <div className="flex items-center gap-1">
                      <Input
                        value={form.server}
                        placeholder="Provider name or pattern"
                        className="h-9 text-sm font-mono flex-1"
                        onChange={e => setForm(f => ({ ...f, server: e.target.value }))}
                      />
                      <button onClick={() => setForm(f => ({ ...f, server: '' }))}
                        className="text-xs text-muted-foreground hover:text-foreground cursor-pointer bg-transparent border-0 p-1 shrink-0" title="Switch to dropdown">▾</button>
                    </div>
                  ) : (
                    <Select value={form.server || '_all'} onValueChange={v => {
                      if (v === '__custom__') setForm(f => ({ ...f, server: '' }))
                      else setForm(f => ({ ...f, server: v === '_all' ? '' : v }))
                    }}>
                      <SelectTrigger className="h-9 text-sm font-mono"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="_all">All providers</SelectItem>
                        {(() => {
                          const selectedModel = form.tool
                          if (!selectedModel || selectedModel === '*') {
                            return providerList.map(p => (
                              <SelectItem key={p.name} value={p.name}>{p.name}</SelectItem>
                            ))
                          }
                          const filtered = providerList.filter(p => {
                            if (!p.allowed_models || p.allowed_models.length === 0) return true
                            return p.allowed_models.includes(selectedModel)
                          })
                          return (filtered.length > 0 ? filtered : providerList).map(p => (
                            <SelectItem key={p.name} value={p.name}>{p.name}</SelectItem>
                          ))
                        })()}
                        <SelectItem value="__custom__" className="italic text-muted-foreground">Custom pattern...</SelectItem>
                      </SelectContent>
                    </Select>
                  )}
                  {form.server && (
                    <p className="text-[11px] text-muted-foreground leading-tight mt-1.5">
                      This rule only applies when routed to this provider. If the model is available on other providers, calls routed there won't be affected. Leave empty to apply regardless of provider.
                    </p>
                  )}
                </>)
              })() : (
                <Input
                  value={form.server}
                  readOnly
                  className="h-9 text-sm font-mono opacity-70"
                  placeholder="Auto-filled from tool"
                />
              )}
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Agent (optional)</Label>
              <Select value={form.agent || '_all'} onValueChange={v => setForm(f => ({ ...f, agent: v === '_all' ? '' : v }))}>
                <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="_all">All agents</SelectItem>
                  {agents.map(a => (
                    <SelectItem key={a.id} value={a.id}>{a.id}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="space-y-2">
                <Label className="text-xs font-medium">Action</Label>
                <Select value={form.action} onValueChange={v => setForm(f => ({ ...f, action: v }))}>
                  <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {availableActions.map(a => (
                      <SelectItem key={a} value={a}>{actionLabel(a)}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-2">
                <Label className="text-xs font-medium">Reason (optional)</Label>
                <Input value={form.reason} placeholder="Why this rule exists" className="h-9 text-sm"
                  onChange={e => setForm(f => ({ ...f, reason: e.target.value }))} />
              </div>
            </div>

            {/* Rate limit fields */}
            {form.action === 'rate_limit' && (
              <div className="space-y-2">
                <Label className="text-xs font-medium">Rate Limit (e.g., 10/m, 100/h, 5/s)</Label>
                <Input value={form.rateLimit} placeholder="10/m" className="h-9 text-sm font-mono max-w-[200px]"
                  onChange={e => setForm(f => ({ ...f, rateLimit: e.target.value }))} />
              </div>
            )}

            {/* Approval fields */}
            {form.action === 'require_approval' && (
              <div className="space-y-4">
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Notify Webhook</Label>
                  <Input value={form.notify} placeholder="https://..." className="h-9 text-sm"
                    onChange={e => setForm(f => ({ ...f, notify: e.target.value }))} />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Retry Method</Label>
                  <Select value={form.retryMethod} onValueChange={v => setForm(f => ({ ...f, retryMethod: v }))}>
                    <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="poll">Poll (client polls)</SelectItem>
                      <SelectItem value="callback">Callback (status webhook)</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                {form.retryMethod === 'callback' && (
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Status Webhook</Label>
                    <Input value={form.statusWebhook} className="h-9 text-sm"
                      onChange={e => setForm(f => ({ ...f, statusWebhook: e.target.value }))} />
                  </div>
                )}
              </div>
            )}

            {/* Consent fields */}
            {form.action === 'require_consent' && (
              <div className="space-y-4">
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Consent Title</Label>
                  <Input value={form.consentTitle} placeholder="Confirm action" className="h-9 text-sm"
                    onChange={e => setForm(f => ({ ...f, consentTitle: e.target.value }))} />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Consent Description</Label>
                  <Input value={form.consentDescription} placeholder="This action will..." className="h-9 text-sm"
                    onChange={e => setForm(f => ({ ...f, consentDescription: e.target.value }))} />
                </div>
              </div>
            )}

            {error && <p className="text-xs text-destructive">{error}</p>}
          </div>
          <div className="px-6 py-4 flex gap-3 justify-end sticky bottom-0 bg-background">
            <Button variant="outline" size="sm" onClick={resetForm}>Cancel</Button>
            <Button size="sm" onClick={handleSubmit} disabled={loading}>
              {editingIndex !== null ? 'Update Rule' : 'Create Rule'}
            </Button>
          </div>
        </SheetContent>
      </Sheet>

      {/* Policy Effectiveness stats bar */}
      {ruleStats && ruleStats.summary.totalRules > 0 && (
        <div className="flex items-center gap-6 px-5 py-2.5 bg-card border-t border-border text-xs">
          <span className="text-muted-foreground">
            Active: <span className="font-mono text-foreground">{ruleStats.summary.activeRules}</span>/{ruleStats.summary.totalRules}
          </span>
          {ruleStats.summary.deadRules > 0 && (
            <span className="text-muted-foreground">
              Dead: <span className="font-mono" style={{ color: 'var(--red)' }}>{ruleStats.summary.deadRules}</span>
            </span>
          )}
          {ruleStats.summary.highFriction > 0 && (
            <span className="text-muted-foreground">
              High-friction: <span className="font-mono" style={{ color: 'var(--amber)' }}>{ruleStats.summary.highFriction}</span>
            </span>
          )}
          <span className="text-muted-foreground">
            ROI: <span className="font-mono text-foreground">{(ruleStats.summary.governanceROI * 100).toFixed(0)}%</span>
          </span>
        </div>
      )}

      {/* Rules table */}
      {displayRules.length > 0 ? (
        <div className="flex-1 overflow-auto bg-card">
          {/* Table header */}
          <TableHeader
            columns={[isModelTab ? 'Model' : 'Tool', 'Action', isModelTab ? 'Provider' : 'Server', 'Agent', 'Hits', 'Status', '']}
            template="20% 14% 14% 14% 60px 80px 1fr 50px"
            borderTop={false}
          />

          {/* Table rows */}
          {displayRules.map((rule, i) => (
            <RuleRow key={i} rule={rule} index={rule.originalIndex} onDelete={handleDelete} onEdit={handleEdit} toolNames={discoveredTools} serverNames={serverNames} stats={ruleStatsMap.get(rule.originalIndex)} />
          ))}
        </div>
      ) : (
        <div className="flex-1 bg-card py-10 text-center text-sm text-muted-foreground">
          {isModelTab
            ? 'No model rules configured — click + Add Model Rule to create your first.'
            : 'No rules configured — click + Add Rule to create your first.'}
        </div>
      )}
      {confirmModal}
    </div>
  )
}

function RuleRow({ rule, index, onDelete, onEdit, toolNames, serverNames, stats }: {
  rule: RuleEntry & { originalIndex: number }
  index: number
  onDelete: (index: number) => void
  onEdit: (rule: RuleEntry & { originalIndex: number }) => void
  toolNames: string[]
  serverNames: Set<string>
  stats?: RuleStat
}) {
  const [hovered, setHovered] = useState(false)
  const color = actionColor(rule.action)
  const agentDisplay = rule.agents?.length ? rule.agents.join(', ') : 'all'

  return (
    <div
      className="border-b border-border hover:bg-muted/30 transition-colors px-5 py-2.5"
      style={{
        display: 'grid',
        gridTemplateColumns: '20% 14% 14% 14% 60px 80px 1fr 50px',
        alignItems: 'center',
        fontSize: '13px',
      }}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      {/* Tool */}
      <span className="overflow-hidden">
        <span className="font-mono text-foreground block truncate">
          {rule.tool}
        </span>
        {rule.tool.includes('*') && (() => {
          const pattern = new RegExp('^' + rule.tool.replace(/\*/g, '.*') + '$')
          const count = toolNames.filter(t => pattern.test(t)).length
          return count > 0 ? <span className="text-[10px] text-muted-foreground">{count} tool{count !== 1 ? 's' : ''}</span> : null
        })()}
      </span>

      {/* Action badge */}
      <span>
        <span className="inline-block px-2 py-0.5 rounded text-[11px] font-semibold font-mono"
          style={{ background: `color-mix(in srgb, ${color} 15%, transparent)`, color }}>
          {actionLabel(rule.action)}
        </span>
        {rule.action === 'rate_limit' && rule.rate_limit && (
          <span className="text-[10px] text-muted-foreground ml-1 font-mono">
            {rule.rate_limit}
          </span>
        )}
      </span>

      {/* Server */}
      <span className="text-xs font-mono truncate"
        style={{ color: rule.server ? (rule.server && !serverNames.has(rule.server) ? 'var(--amber)' : 'var(--accent)') : 'var(--muted)' }}
        title={rule.server && !serverNames.has(rule.server) ? 'Server no longer exists' : undefined}>
        {rule.server || 'all'}
        {rule.server && !serverNames.has(rule.server) && (
          <span className="text-[10px] ml-1" style={{ color: 'var(--amber)' }}>⚠</span>
        )}
      </span>

      {/* Agent */}
      <span className="text-xs font-mono truncate"
        style={{ color: rule.agents?.length ? 'var(--text)' : 'var(--muted)' }}>
        {agentDisplay}
      </span>

      {/* Hits (7d) */}
      <span className="text-xs font-mono text-muted-foreground">
        {stats ? stats.hitCount : '—'}
      </span>

      {/* Status */}
      <span>
        {stats ? (
          <Badge className="text-[10px] px-1.5 py-0" style={{
            background: stats.status === 'DEAD' ? 'color-mix(in srgb, var(--red) 12%, transparent)'
              : stats.status === 'HIGH_FRICTION' ? 'color-mix(in srgb, var(--amber) 12%, transparent)'
              : 'color-mix(in srgb, var(--green) 12%, transparent)',
            color: stats.status === 'DEAD' ? 'var(--red)' : stats.status === 'HIGH_FRICTION' ? 'var(--amber)' : 'var(--green)',
            border: 'none',
          }}>{stats.status.replace('_', ' ')}</Badge>
        ) : (
          <span className="text-xs text-muted-foreground">—</span>
        )}
      </span>

      {/* Reason */}
      <span className="text-xs text-muted-foreground truncate">
        {rule.reason || ''}
      </span>

      {/* Actions */}
      <span className="flex gap-2 justify-end">
        {hovered && (
          <>
            <span className="text-[11px] text-muted-foreground cursor-pointer hover:text-foreground transition-colors"
              onClick={() => onEdit(rule)}>
              edit
            </span>
            <span className="text-[11px] cursor-pointer hover:opacity-80 transition-colors"
              style={{ color: 'var(--red)' }}
              onClick={() => onDelete(index)}>
              ✕
            </span>
          </>
        )}
      </span>
    </div>
  )
}
