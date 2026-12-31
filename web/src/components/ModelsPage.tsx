import { useState, useCallback, useEffect, useMemo } from 'react'
import { Cpu, Settings2, BarChart3, Plus, Pencil, Trash2, Zap, ArrowRightLeft, DollarSign, Layers, Bot } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeader } from '@/components/ui/section-header'
import { SubTabBar, SubTab, DetailTabBar } from '@/components/ui/sub-tab'
import { TableHeader, TableRow, TableAction, CellPrimary, CellSecondary } from '@/components/ui/data-table'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Switch } from '@/components/ui/switch'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogDescription, DialogFooter } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { ActivityBar } from '@/components/ServerOpsCards'
import {
  fetchProviders,
  addProvider,
  updateProvider,
  deleteProvider,
  testProvider,
  fetchAliases,
  addAlias,
  updateAlias,
  deleteAlias,
  fetchPricing,
  updatePricing,
  fetchModelUsageSummary,
  fetchUsageTrend,
  fetchModelErrorCategories,
  fetchRecommendations,
  applyRecommendation,
  dismissRecommendation,
  fetchRuleStats,
  type UsageTrendPoint,
  type Recommendation,
  type RuleStatsResult,
  fetchRouting,
  bulkUpdateRouting,
  fetchProviderCredentials,
  addProviderCredential,
  deleteProviderCredential,
  fetchModelConfig,
  updateModelConfig,
  discoverProviderModels,
  fetchModels,
  type ProviderConfig,
  type ModelAlias,
  type FallbackEntry,
  type ModelPricing,
  type ModelUsageSummary,
  type ModelEntry,
  type RoutingEntry,
  type ProviderCredential,
} from '@/lib/api'

const PROVIDER_TYPES = [
  { value: 'openai', label: 'OpenAI' },
  { value: 'anthropic', label: 'Anthropic' },
  { value: 'ollama', label: 'Ollama' },
  { value: 'azure', label: 'Azure OpenAI' },
  { value: 'bedrock', label: 'AWS Bedrock' },
  { value: 'google', label: 'Google AI' },
]

const PROVIDER_LABELS: Record<string, string> = {
  openai: 'OpenAI', anthropic: 'Anthropic', ollama: 'Ollama',
  azure: 'Azure OpenAI', bedrock: 'AWS Bedrock', google: 'Google AI',
}

function formatCost(usd: number): string {
  if (usd === 0) return '$0.00'
  if (usd >= 1) return `$${usd.toFixed(2)}`
  if (usd >= 0.01) return `$${usd.toFixed(4)}`
  return `$${usd.toFixed(6)}`
}

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`
  return String(n)
}

type TopTab = 'providers' | 'aliases' | 'pricing' | 'routing'

export function ModelsPage() {
  const [providers, setProviders] = useState<ProviderConfig[]>([])
  const [aliases, setAliases] = useState<ModelAlias[]>([])
  const [pricing, setPricing] = useState<ModelPricing[]>([])
  const [summary, setSummary] = useState<ModelUsageSummary | null>(null)
  const [circuitStates, setCircuitStates] = useState<Record<string, string>>({})
  const [topTab, setTopTab] = useState<TopTab>('providers')
  const [selectedProvider, setSelectedProvider] = useState<string | null>(null)
  const [showAddProvider, setShowAddProvider] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const loadProviders = useCallback(async () => {
    try {
      const res = await fetchProviders()
      setProviders(res.providers || [])
      setCircuitStates(res.circuit_states || {})
    } catch { /* ignore */ }
  }, [])

  const loadAliases = useCallback(async () => {
    try {
      const res = await fetchAliases()
      setAliases(res.aliases || [])
    } catch { /* ignore */ }
  }, [])

  const loadPricing = useCallback(async () => {
    try {
      const res = await fetchPricing()
      setPricing(res.pricing || [])
    } catch { /* ignore */ }
  }, [])

  const loadSummary = useCallback(async () => {
    try {
      const res = await fetchModelUsageSummary()
      setSummary(res)
    } catch { /* ignore */ }
  }, [])

  useEffect(() => {
    loadProviders()
    loadAliases()
    loadSummary()
  }, [loadProviders, loadAliases, loadSummary])

  useEffect(() => {
    if (topTab === 'pricing') loadPricing()
  }, [topTab, loadPricing])

  // Auto-select first provider
  useEffect(() => {
    if (!selectedProvider && providers.length > 0) {
      setSelectedProvider(providers[0].name)
    }
  }, [providers, selectedProvider])

  const selected = providers.find(p => p.name === selectedProvider)

  const handleDeleteProvider = (name: string) => {
    showConfirm({
      title: 'Delete provider',
      message: `Delete provider "${name}"? This cannot be undone.`,
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteProvider(name)
          if (selectedProvider === name) setSelectedProvider(null)
          await loadProviders()
        } catch (e) { setError(String(e)) }
      },
    })
  }

  const providerCount = providers.length

  const tabIcons: Record<TopTab, React.ReactNode> = {
    providers: <Layers size={14} />,
    aliases: <ArrowRightLeft size={14} />,
    pricing: <DollarSign size={14} />,
    routing: <Bot size={14} />,
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <div className="p-4 pb-3">
        <PageHeader
          title="Models"
          icon={<Cpu className="w-5 h-5 text-primary" />}
          description="LLM providers, model routing, usage, and cost tracking."
          badge={providerCount}
        >
          {topTab === 'providers' && (
            <Button onClick={() => { setShowAddProvider(true); setError(null) }}>
              <Plus size={14} className="mr-1" /> Add Provider
            </Button>
          )}
        </PageHeader>
      </div>

      {/* Top-level tabs */}
      <SubTabBar>
        {(['providers', 'aliases', 'pricing', 'routing'] as TopTab[]).map(tab => (
          <SubTab key={tab} active={topTab === tab} onClick={() => setTopTab(tab)}>
            {tabIcons[tab]}
            <span className="capitalize">{tab}</span>
          </SubTab>
        ))}
      </SubTabBar>

      {/* Tab content */}
      {topTab === 'providers' && (
        <ProvidersTab
          providers={providers}
          summary={summary}
          selectedProvider={selectedProvider}
          selected={selected || null}
          onSelect={setSelectedProvider}
          onDelete={handleDeleteProvider}
          onUpdate={async () => { await loadProviders(); await loadSummary() }}
          error={error}
          setError={setError}
          circuitStates={circuitStates}
        />
      )}

      {topTab === 'aliases' && (
        <AliasesTab
          aliases={aliases}
          providers={providers}
          onUpdate={async () => { await loadAliases(); await loadSummary() }}
        />
      )}

      {topTab === 'pricing' && (
        <PricingTab
          pricing={pricing}
          providers={providers}
          onUpdate={loadPricing}
        />
      )}

      {topTab === 'routing' && (
        <RoutingTab />
      )}

      {/* Add provider sheet */}
      <AddProviderSheet
        open={showAddProvider}
        onOpenChange={setShowAddProvider}
        error={error}
        setError={setError}
        onCreated={async () => { await loadProviders(); await loadSummary() }}
      />

      {confirmModal}
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Providers Tab — master-detail
   ═══════════════════════════════════════════════════════════════ */

function ProvidersTab({ providers, summary, selectedProvider, selected, onSelect, onDelete, onUpdate, error, setError, circuitStates }: {
  providers: ProviderConfig[]
  summary: ModelUsageSummary | null
  selectedProvider: string | null
  selected: ProviderConfig | null
  onSelect: (name: string) => void
  onDelete: (name: string) => void
  onUpdate: () => Promise<void>
  error: string | null
  setError: (e: string | null) => void
  circuitStates: Record<string, string>
}) {
  if (providers.length === 0) {
    return (
      <div className="flex-1 bg-card py-16 text-center">
        <div className="inline-flex p-4 rounded-2xl bg-muted/60 mb-4">
          <Cpu className="h-8 w-8 text-muted-foreground" />
        </div>
        <h3 className="font-semibold text-lg mb-1">No providers configured</h3>
        <p className="text-sm text-muted-foreground mb-6 max-w-sm mx-auto">
          Add an LLM provider to start routing model calls through the gateway.
        </p>
      </div>
    )
  }

  const providerCost = (name: string) => {
    const bp = summary?.by_provider
    if (!bp || !bp[name]) return 0
    return bp[name].cost_usd
  }

  return (
    <div style={{ display: 'flex', flex: 1, overflow: 'hidden' }} className="bg-card">
      {/* Left: Provider list */}
      <div style={{ width: '240px', flexShrink: 0, overflow: 'auto', borderRight: '1px solid var(--border)' }}>
        {providers.map(p => {
          const isSelected = p.name === selectedProvider
          const cost = providerCost(p.name)
          return (
            <div
              key={p.name}
              onClick={() => onSelect(p.name)}
              className={cn(
                "px-4 py-3 cursor-pointer transition-colors border-b border-border",
                isSelected ? "bg-muted/50" : "hover:bg-muted/30"
              )}
            >
              <div className="flex items-center gap-2 mb-1">
                <span className={cn("text-sm truncate font-mono", isSelected ? "font-semibold text-foreground" : "text-foreground")}>
                  {p.name}
                </span>
                {!p.enabled && (
                  <Badge variant="outline" className="text-[10px] px-1.5 py-0 h-4">disabled</Badge>
                )}
              </div>
              <div className="flex items-center gap-2 text-[11px] text-muted-foreground">
                <span>{PROVIDER_LABELS[p.type] || p.type}</span>
                {cost > 0 && <span>· {formatCost(cost)} today</span>}
              </div>
            </div>
          )
        })}
      </div>

      {/* Right: Detail panel */}
      <div style={{ flex: 1, overflow: 'auto' }}>
        {selected ? (
          <ProviderDetail
            provider={selected}
            onDelete={() => onDelete(selected.name)}
            onUpdate={onUpdate}
            error={error}
            setError={setError}
            circuitState={circuitStates[selected.name]}
          />
        ) : (
          <div className="flex items-center justify-center h-full text-sm text-muted-foreground">
            Select a provider to view details
          </div>
        )}
      </div>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Provider Detail Panel
   ═══════════════════════════════════════════════════════════════ */

function ProviderDetail({ provider, onDelete, onUpdate, error, setError, circuitState }: {
  provider: ProviderConfig
  onDelete: () => void
  onUpdate: () => Promise<void>
  error: string | null
  circuitState?: string
  setError: (e: string | null) => void
}) {
  const [detailTab, setDetailTab] = useState<'config' | 'operations'>('config')
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  const [editForm, setEditForm] = useState({
    enabled: provider.enabled,
    is_default: provider.is_default,
    priority: provider.priority,
    timeout_ms: provider.timeout_ms,
    max_retries: provider.max_retries,
    base_url: provider.base_url || '',
  })
  const [saving, setSaving] = useState(false)

  // Reset state when provider changes
  useEffect(() => {
    setDetailTab('config')
    setEditing(false)
    setTestResult(null)
    setEditForm({
      enabled: provider.enabled,
      is_default: provider.is_default,
      priority: provider.priority,
      timeout_ms: provider.timeout_ms,
      max_retries: provider.max_retries,
      base_url: provider.base_url || '',
    })
  }, [provider.name, provider.enabled, provider.is_default, provider.priority, provider.timeout_ms, provider.max_retries, provider.base_url])

  const handleTest = async () => {
    setTesting(true)
    setTestResult(null)
    try {
      const res = await testProvider(provider.name)
      setTestResult(res.status === 'reachable' ? 'reachable' : 'unreachable')
    } catch {
      setTestResult('error')
    }
    setTesting(false)
  }

  const handleSave = async () => {
    setSaving(true)
    setError(null)
    try {
      const updates: Record<string, unknown> = {
        enabled: editForm.enabled,
        is_default: editForm.is_default,
        priority: editForm.priority,
        timeout_ms: editForm.timeout_ms,
        max_retries: editForm.max_retries,
      }
      if (editForm.base_url !== (provider.base_url || '')) {
        updates.base_url = editForm.base_url
      }
      await updateProvider(provider.name, updates as Partial<ProviderConfig>)
      setEditing(false)
      await onUpdate()
    } catch (e) {
      setError(String(e))
    }
    setSaving(false)
  }

  return (
    <div className="p-5">
      {/* Header */}
      <div className="flex items-start justify-between mb-4">
        <div>
          <div className="flex items-center gap-2 mb-1">
            <h3 className="text-base font-semibold text-foreground font-mono">{provider.name}</h3>
            <Badge variant="secondary" className="text-[10px]">{PROVIDER_LABELS[provider.type] || provider.type}</Badge>
            {!provider.enabled && <Badge variant="outline" className="text-[10px]">disabled</Badge>}
          </div>
          <div className="text-xs text-muted-foreground">
            {provider.credential_set ? 'API key configured' : 'No API key'}
            {provider.is_default && ' · default'}
            {provider.priority > 0 && ` · priority ${provider.priority}`}
          </div>
        </div>
        <Button variant="destructive" size="sm" onClick={onDelete}>Delete</Button>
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

      {/* Configuration tab */}
      {detailTab === 'config' && (
        <div className="grid grid-cols-2 gap-8">
          {/* Left column — fixed config */}
          <div className="space-y-7">
            {/* Connection */}
            <div>
              <SectionHeader title="Connection" description="Endpoint and authentication." />
              <div className="divide-y divide-border/50">
                <ConfigRow label="Type" value={PROVIDER_LABELS[provider.type] || provider.type} />
                <ConfigRow label="Base URL" value={
                  editing
                    ? <Input value={editForm.base_url} onChange={e => setEditForm(f => ({ ...f, base_url: e.target.value }))} placeholder="Leave empty for default" className="h-7 text-xs font-mono w-full" />
                    : <span className="font-mono text-xs">{provider.base_url || '(default)'}</span>
                } />
                <ConfigRow label="Default" value={
                  editing
                    ? <Switch checked={editForm.is_default} onCheckedChange={v => setEditForm(f => ({ ...f, is_default: v }))} />
                    : <span className="text-xs">{provider.is_default ? 'Yes' : 'No'}</span>
                } />
                <ConfigRow label="Enabled" value={
                  editing
                    ? <Switch checked={editForm.enabled} onCheckedChange={v => setEditForm(f => ({ ...f, enabled: v }))} />
                    : <span className="text-xs">{provider.enabled ? 'Yes' : 'No'}</span>
                } />
                <ConfigRow label="Priority" value={
                  editing
                    ? <Input type="number" value={editForm.priority} onChange={e => setEditForm(f => ({ ...f, priority: parseInt(e.target.value) || 0 }))} className="h-7 text-xs font-mono w-20" />
                    : <span className="font-mono text-xs">{provider.priority}</span>
                } />
              </div>
            </div>

            {/* Limits */}
            <div>
              <SectionHeader title="Limits" description="Timeout and retry settings." />
              <div className="divide-y divide-border/50">
                <ConfigRow label="Timeout" value={
                  editing
                    ? <Input type="number" value={editForm.timeout_ms} onChange={e => setEditForm(f => ({ ...f, timeout_ms: parseInt(e.target.value) || 30000 }))} className="h-7 text-xs font-mono w-24" />
                    : <span className="font-mono text-xs">{(provider.timeout_ms / 1000).toFixed(0)}s</span>
                } />
                <ConfigRow label="Max Retries" value={
                  editing
                    ? <Input type="number" value={editForm.max_retries} onChange={e => setEditForm(f => ({ ...f, max_retries: parseInt(e.target.value) || 0 }))} className="h-7 text-xs font-mono w-20" />
                    : <span className="font-mono text-xs">{provider.max_retries}</span>
                } />
              </div>
            </div>

            {/* Actions */}
            <div className="flex items-center gap-2">
              {editing ? (
                <>
                  <Button size="sm" onClick={handleSave} disabled={saving}>
                    {saving ? 'Saving...' : 'Save'}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setEditing(false)}>Cancel</Button>
                </>
              ) : (
                <>
                  <Button variant="outline" size="sm" onClick={() => setEditing(true)}>
                    <Pencil size={12} className="mr-1" /> Edit
                  </Button>
                  <Button variant="outline" size="sm" onClick={handleTest} disabled={testing}>
                    <Zap size={12} className="mr-1" /> {testing ? 'Testing...' : 'Test Connection'}
                  </Button>
                </>
              )}
              {testResult && (
                <span className={cn("text-xs font-semibold", testResult === 'reachable' ? 'text-green-500' : 'text-red-500')}>
                  {testResult === 'reachable' ? 'Reachable' : 'Unreachable'}
                </span>
              )}
            </div>
            {error && <p className="text-xs text-destructive">{error}</p>}
          </div>

          {/* Right column — growing lists */}
          <div className="space-y-7">
            <AllowedModelsSection provider={provider} onUpdate={onUpdate} />
            <CredentialSection providerName={provider.name} />
            <ModelMappingsSection provider={provider} onUpdate={onUpdate} />
            <RequestOverridesSection provider={provider} onUpdate={onUpdate} />
          </div>
        </div>
      )}

      {/* Operations tab */}
      {detailTab === 'operations' && (
        <ProviderOperations provider={provider} circuitState={circuitState} />
      )}
    </div>
  )
}

function ConfigRow({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between py-2">
      <span className="text-xs text-muted-foreground">{label}</span>
      <div className="flex items-center">{value}</div>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Provider Operations (right panel, Operations tab)
   ═══════════════════════════════════════════════════════════════ */

const errorCatColor: Record<string, string> = {
  timeout: 'var(--amber)', auth_error: 'var(--red)', rate_limited: 'var(--amber)',
  circuit_open: 'var(--red)', network: 'var(--purple)', provider_error: 'var(--primary)',
}
const errorCatLabel: Record<string, string> = {
  timeout: 'Timeout', auth_error: 'Auth', rate_limited: 'Rate Limited',
  circuit_open: 'Circuit', network: 'Network', provider_error: 'Provider',
}
const statusColor: Record<string, string> = {
  success: 'var(--green)', error: 'var(--red)', blocked: 'var(--red)', rate_limited: 'var(--amber)',
}

function ProviderSectionGroupHeader({ title }: { title: string }) {
  return (
    <div className="flex items-center gap-3 mb-4">
      <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">{title}</span>
      <div className="flex-1 h-px bg-border" />
    </div>
  )
}

function ProviderOperations({ provider, circuitState }: {
  provider: ProviderConfig
  circuitState?: string
}) {
  const [providerSummary, setProviderSummary] = useState<ModelUsageSummary | null>(null)
  const [prevSummary, setPrevSummary] = useState<ModelUsageSummary | null>(null)
  const [trend, setTrend] = useState<UsageTrendPoint[] | null>(null)
  const [errorCats, setErrorCats] = useState<Record<string, number> | null>(null)
  const [recommendations, setRecommendations] = useState<Recommendation[]>([])
  const [ruleStats, setRuleStats] = useState<RuleStatsResult | null>(null)
  const [showAgentsSheet, setShowAgentsSheet] = useState(false)
  const [showModelsSheet, setShowModelsSheet] = useState(false)
  const [billingFilter, setBillingFilter] = useState<string>('') // '' = all, 'api-key', 'subscription-passthrough'

  useEffect(() => {
    const now = Date.now()
    const from24h = new Date(now - 24 * 60 * 60 * 1000).toISOString()
    const from48h = new Date(now - 48 * 60 * 60 * 1000).toISOString()
    const bm = billingFilter || undefined

    fetchModelUsageSummary({ provider: provider.name, billing_mode: bm }).then(setProviderSummary).catch(() => null)
    fetchModelUsageSummary({ provider: provider.name, from: from48h, billing_mode: bm }).then(setPrevSummary).catch(() => null)
    fetchUsageTrend('7d', provider.name).then(r => setTrend(r.trend ?? [])).catch(() => null)
    fetchModelErrorCategories(provider.name, from24h).then(r => setErrorCats(r.categories)).catch(() => null)
    fetchRecommendations().then(r => {
      const filtered = (r.recommendations || []).filter(rec =>
        rec.suggestedRule?.server === provider.name || rec.source === 'model'
      ).slice(0, 3)
      setRecommendations(filtered)
    }).catch(() => {})
    fetchRuleStats('7d').then(setRuleStats).catch(() => null)
  }, [provider.name, billingFilter]) // eslint-disable-line react-hooks/exhaustive-deps

  const ps = providerSummary
  const totalCalls = ps?.total_calls ?? 0
  const totalCost = ps?.total_cost_usd ?? 0
  const totalErrors = ps?.total_errors ?? 0
  const avgLatency = ps?.avg_latency_ms ?? 0
  const inputTokens = ps?.total_input_tokens ?? 0
  const outputTokens = ps?.total_output_tokens ?? 0
  const cachedTokens = ps?.total_cached_tokens ?? 0
  const cacheRate = (inputTokens + cachedTokens) > 0 ? (cachedTokens / (inputTokens + cachedTokens)) * 100 : 0
  const errorRate = totalCalls > 0 ? totalErrors / totalCalls : 0

  // Trend computation
  const computeTrend = (prev48Total: number, current24: number): { arrow: string; color: string } | null => {
    const previous = prev48Total - current24
    if (previous <= 0) return null
    const change = (current24 - previous) / previous
    if (change > 0.1) return { arrow: '↑', color: 'var(--red)' }
    if (change < -0.1) return { arrow: '↓', color: 'var(--green)' }
    return { arrow: '→', color: 'var(--muted-foreground)' }
  }
  const costTrend = prevSummary ? computeTrend(prevSummary.total_cost_usd, totalCost) : null
  const prevErrRate = prevSummary && prevSummary.total_calls > 0 ? (prevSummary.total_errors ?? 0) / prevSummary.total_calls : 0
  const errorTrend = prevSummary && prevErrRate > 0 ? (() => {
    const change = prevErrRate > 0 ? (errorRate - prevErrRate) / prevErrRate : 0
    if (change > 0.1) return { arrow: '↑', color: 'var(--red)' }
    if (change < -0.1) return { arrow: '↓', color: 'var(--green)' }
    return { arrow: '→', color: 'var(--muted-foreground)' }
  })() : null

  // Top agents & models
  const topAgents = useMemo(() => {
    if (!ps?.by_agent) return []
    return Object.entries(ps.by_agent).sort((a, b) => b[1].cost_usd - a[1].cost_usd)
  }, [ps])
  const topModels = useMemo(() => {
    if (!ps?.by_model) return []
    return Object.entries(ps.by_model).sort((a, b) => b[1].cost_usd - a[1].cost_usd)
  }, [ps])

  // Model rule stats
  const modelRules = ruleStats?.rules.filter(r => r.tool && r.action) || [] // all rules visible to this provider
  const activeModelRules = modelRules.filter(r => r.status === 'ACTIVE').length
  const deadModelRules = modelRules.filter(r => r.status === 'DEAD').length

  const handleApplyRec = async (id: string) => {
    try { await applyRecommendation(id); setRecommendations(prev => prev.filter(r => r.id !== id)) } catch { /* */ }
  }
  const handleDismissRec = async (id: string) => {
    try { await dismissRecommendation(id); setRecommendations(prev => prev.filter(r => r.id !== id)) } catch { /* */ }
  }

  const circState = circuitState || 'closed'

  return (
    <div>
      {/* Health strip + billing mode filter */}
      <div className="flex items-center gap-4 mb-5 text-xs">
        <span className="flex items-center gap-1.5">
          <span className={cn("w-2 h-2 rounded-full",
            circState === 'closed' ? 'bg-green-500' : circState === 'half_open' ? 'bg-amber-500' : 'bg-red-500'
          )} />
          <span className="text-foreground font-medium">
            {circState === 'closed' ? 'Healthy' : circState === 'half_open' ? 'Probing' : 'Tripped'}
          </span>
        </span>
        {totalCalls > 0 && (
          <span className="text-muted-foreground font-mono">{totalCalls.toLocaleString()} calls</span>
        )}
        {totalCost > 0 && (
          <span className="font-mono" style={{ color: 'var(--amber)' }}>
            {formatCost(totalCost)}
            {costTrend && <span className="ml-0.5" style={{ color: costTrend.color }}>{costTrend.arrow}</span>}
          </span>
        )}
        {errorRate > 0.01 && (
          <span className="font-mono" style={{ color: 'var(--red)' }}>
            {(errorRate * 100).toFixed(0)}% err
            {errorTrend && <span className="ml-0.5" style={{ color: errorTrend.color }}>{errorTrend.arrow}</span>}
          </span>
        )}
        {avgLatency > 0 && (
          <span className="text-muted-foreground font-mono">{Math.round(avgLatency)}ms avg</span>
        )}
        <span className="ml-auto" />
        <div className="flex items-center gap-0.5 border border-border/50 rounded-md p-0.5">
          {[
            { value: '', label: 'All' },
            { value: 'api-key', label: 'API Key' },
            { value: 'subscription-passthrough', label: 'Passthrough' },
          ].map(opt => (
            <button key={opt.value}
              className={cn("px-2 py-0.5 rounded text-[10px] transition-colors",
                billingFilter === opt.value ? "bg-primary text-primary-foreground" : "text-muted-foreground hover:text-foreground"
              )}
              onClick={() => setBillingFilter(opt.value)}>
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {/* ═══ USAGE ═══ */}
      <ProviderSectionGroupHeader title="Usage" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        {/* Left: Usage Summary + Trend */}
        <div>
          <SectionHeader title="Usage (24h)" description={billingFilter === 'subscription-passthrough' ? 'Estimated costs — billed to client subscription, not your API keys.' : 'Request volume, tokens, and cost.'} />
          <div className="divide-y divide-border/50">
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Calls</span>
              <span className="font-mono text-foreground">{totalCalls.toLocaleString()}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Cost</span>
              <span className="font-mono" style={{ color: totalCost > 0 ? 'var(--amber)' : undefined }}>{formatCost(totalCost)}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Avg Cost/Call</span>
              <span className="font-mono">{totalCalls > 0 ? formatCost(totalCost / totalCalls) : '—'}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Avg Latency</span>
              <span className="font-mono">{avgLatency > 0 ? `${Math.round(avgLatency)}ms` : '—'}</span>
            </div>
          </div>
          {/* 7-day cost trend */}
          {trend && trend.length > 1 && (
            <div className="mt-4">
              <div className="text-xs text-muted-foreground font-semibold mb-1">Cost Trend (7d)</div>
              <div className="flex items-end gap-px h-8">
                {(() => {
                  const maxCost = Math.max(...trend.map(p => p.cost_usd), 0.001)
                  return trend.map((p, i) => (
                    <div key={i} className="flex-1 relative" style={{ height: '100%' }}
                      title={`${p.date}: ${p.calls} calls, ${formatCost(p.cost_usd)}`}>
                      <div className="absolute bottom-0 left-0 right-0 rounded-t-sm opacity-40"
                        style={{ height: `${Math.max((p.cost_usd / maxCost) * 100, 2)}%`, background: 'var(--amber)' }} />
                    </div>
                  ))
                })()}
              </div>
            </div>
          )}
        </div>

        {/* Right: Token Breakdown + Top Models */}
        <div>
          <SectionHeader title="Token Breakdown" description="Input, output, and cached token distribution." />
          <div className="divide-y divide-border/50">
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Input <span className="text-[10px]">(new, non-cached)</span></span>
              <span className="font-mono">{formatTokens(inputTokens)}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Output</span>
              <span className="font-mono">{formatTokens(outputTokens)}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground">Cached <span className="text-[10px]">(served from prompt cache)</span></span>
              <span className="font-mono">{formatTokens(cachedTokens)}</span>
            </div>
            <div className="flex items-center justify-between py-2 text-xs">
              <span className="text-muted-foreground font-semibold">Cache Hit Rate</span>
              <span className="font-mono font-semibold" style={{
                color: cacheRate > 30 ? 'var(--green)' : cacheRate > 10 ? 'var(--amber)' : cacheRate > 0 ? 'var(--red)' : undefined
              }}>{(inputTokens + cachedTokens) > 0 ? `${cacheRate.toFixed(1)}%` : '—'}</span>
            </div>
          </div>
          <div className="text-[10px] text-muted-foreground mt-1">Cached tokens are charged at reduced rates. Higher cache hit rate = lower cost per call.</div>

          {/* Top Models */}
          <div className="mt-5">
            <SectionHeader title="Top Models" description="Models with the most calls on this provider.">
              {topModels.length > 5 && (
                <Button variant="link" className="text-xs h-auto p-0" onClick={() => setShowModelsSheet(true)}>
                  View all {topModels.length} →
                </Button>
              )}
            </SectionHeader>
            {topModels.length > 0 ? (
              <div className="divide-y divide-border/50">
                {topModels.slice(0, 5).map(([model, stats]) => {
                  const mErrRate = stats.calls > 0 ? (stats.errors / stats.calls) : 0
                  return (
                    <div key={model} className="flex items-center justify-between py-1.5 text-xs">
                      <span className="font-mono text-foreground truncate mr-2">{model}</span>
                      <div className="flex items-center gap-2 shrink-0 text-muted-foreground">
                        <span className="font-mono">{stats.calls} calls</span>
                        <span className="font-mono" style={{ color: 'var(--amber)' }}>{formatCost(stats.cost_usd)}</span>
                        {mErrRate > 0.01 && <span className="font-mono" style={{ color: 'var(--red)' }}>{(mErrRate * 100).toFixed(0)}% err</span>}
                      </div>
                    </div>
                  )
                })}
              </div>
            ) : (
              <div className="text-xs text-muted-foreground">No model activity in the last 24 hours.</div>
            )}
            <Sheet open={showModelsSheet} onOpenChange={setShowModelsSheet}>
              <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
                <SheetHeader className="px-6 pt-6 pb-4">
                  <SheetTitle>All Models ({topModels.length})</SheetTitle>
                  <SheetDescription>Models used on {provider.name} in the last 24 hours.</SheetDescription>
                </SheetHeader>
                <div className="divide-y divide-border">
                  {topModels.map(([model, stats]) => (
                    <div key={model} className="flex items-center justify-between px-6 py-2.5 text-xs">
                      <span className="font-mono text-foreground truncate mr-2">{model}</span>
                      <div className="flex items-center gap-3 shrink-0 text-muted-foreground">
                        <span>{stats.calls} calls</span>
                        <span className="font-mono" style={{ color: 'var(--amber)' }}>{formatCost(stats.cost_usd)}</span>
                      </div>
                    </div>
                  ))}
                </div>
              </SheetContent>
            </Sheet>
          </div>
        </div>
      </div>

      {/* ═══ OPERATIONS ═══ */}
      <ProviderSectionGroupHeader title="Operations" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        {/* Left: Status + Errors + Circuit */}
        <div>
          {/* Status breakdown */}
          <div className="mb-5">
            <ActivityBar label="Call Status" description="Outcome of model calls to this provider."
              emptyMessage="No call data in the last 24 hours."
              segments={ps?.by_status ? Object.entries(ps.by_status)
                .filter(([, v]) => v > 0)
                .map(([k, v]) => ({ label: k.charAt(0).toUpperCase() + k.slice(1), value: v, color: statusColor[k] || 'var(--muted)' })) : []} />
          </div>
          {/* Error categories */}
          <div className="mb-5">
            <ActivityBar label="Error Categories" description="Breakdown of model errors by root cause."
              emptyMessage="No errors in the last 24 hours."
              segments={errorCats ? Object.entries(errorCats)
                .filter(([, v]) => v > 0)
                .map(([k, v]) => ({ label: errorCatLabel[k] || k, value: v, color: errorCatColor[k] || 'var(--muted)' })) : []} />
          </div>
          {/* Circuit Breaker */}
          <SectionHeader title="Circuit Breaker" description="Provider health gate — opens after consecutive failures, probes before full recovery." />
          <div className="flex items-center justify-between py-2 text-xs">
            <div className="flex items-center gap-2">
              <span className={cn("w-2 h-2 rounded-full",
                circState === 'closed' ? 'bg-green-500' : circState === 'half_open' ? 'bg-amber-500' : 'bg-red-500'
              )} />
              <span className="text-sm text-foreground">
                {circState === 'closed' ? 'Healthy' : circState === 'half_open' ? 'Probing' : 'Open (tripped)'}
              </span>
            </div>
            <Badge variant="outline" className="text-xs px-1.5 py-0 h-4 font-mono">{circState}</Badge>
          </div>
          {/* Selection Metrics */}
          <div className="mt-4">
            <div className="text-xs text-muted-foreground font-semibold mb-1">Selection Metrics</div>
            <div className="divide-y divide-border/50">
              <div className="flex items-center justify-between py-1.5 text-xs">
                <span className="text-muted-foreground">Blended Cost/Token</span>
                <span className="font-mono">{(() => {
                  const allTokens = inputTokens + outputTokens + cachedTokens
                  return allTokens > 0 ? `$${(totalCost / allTokens * 1_000_000).toFixed(2)}/M` : '—'
                })()}</span>
              </div>
            </div>
            <div className="text-[10px] text-muted-foreground mt-1">Weighted average of input (${ inputTokens > 0 ? 'full rate' : '—'}), output, and cached (reduced rate) token costs.</div>
          </div>
        </div>

        {/* Right: Top Agents */}
        <div>
          <SectionHeader title="Top Agents" description="Agents with the most calls to this provider.">
            {topAgents.length > 5 && (
              <Button variant="link" className="text-xs h-auto p-0" onClick={() => setShowAgentsSheet(true)}>
                View all {topAgents.length} →
              </Button>
            )}
          </SectionHeader>
          {topAgents.length > 0 ? (
            <div className="divide-y divide-border/50">
              {topAgents.slice(0, 5).map(([agentId, stats]) => {
                const aErrRate = stats.calls > 0 ? (stats.errors / stats.calls) : 0
                return (
                  <div key={agentId} className="flex items-center justify-between py-1.5 text-xs">
                    <span className="font-mono text-foreground truncate mr-2">{agentId}</span>
                    <div className="flex items-center gap-2 shrink-0 text-muted-foreground">
                      <span className="font-mono">{stats.calls} calls</span>
                      <span className="font-mono" style={{ color: 'var(--amber)' }}>{formatCost(stats.cost_usd)}</span>
                      {aErrRate > 0.01 && <span className="font-mono" style={{ color: 'var(--red)' }}>{(aErrRate * 100).toFixed(0)}% err</span>}
                    </div>
                  </div>
                )
              })}
            </div>
          ) : (
            <div className="text-xs text-muted-foreground">No agent activity in the last 24 hours.</div>
          )}
          <Sheet open={showAgentsSheet} onOpenChange={setShowAgentsSheet}>
            <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
              <SheetHeader className="px-6 pt-6 pb-4">
                <SheetTitle>All Agents ({topAgents.length})</SheetTitle>
                <SheetDescription>Agents using {provider.name} in the last 24 hours.</SheetDescription>
              </SheetHeader>
              <div className="divide-y divide-border">
                {topAgents.map(([agentId, stats]) => {
                  const aErrRate = stats.calls > 0 ? (stats.errors / stats.calls) : 0
                  return (
                    <div key={agentId} className="flex items-center justify-between px-6 py-2.5 text-xs">
                      <span className="font-mono text-foreground truncate mr-2">{agentId}</span>
                      <div className="flex items-center gap-3 shrink-0 text-muted-foreground">
                        <span>{stats.calls} calls</span>
                        <span className="font-mono" style={{ color: 'var(--amber)' }}>{formatCost(stats.cost_usd)}</span>
                        {aErrRate > 0.01 && <span className="font-mono" style={{ color: 'var(--red)' }}>{(aErrRate * 100).toFixed(0)}% err</span>}
                      </div>
                    </div>
                  )
                })}
              </div>
            </SheetContent>
          </Sheet>
        </div>
      </div>

      {/* ═══ GOVERNANCE ═══ */}
      <ProviderSectionGroupHeader title="Governance" />
      <div className="grid grid-cols-2 gap-8 mb-7">
        <div>
          <SectionHeader title="Model Rules" description="Governance rules covering model calls." />
          {modelRules.length > 0 ? (
            <>
              <div className="text-xs text-muted-foreground">
                <span className="font-mono" style={{ color: 'var(--green)' }}>{activeModelRules}</span> active
                {deadModelRules > 0 && <span className="ml-3"><span className="font-mono text-muted-foreground">{deadModelRules}</span> dead</span>}
              </div>
              {ruleStats?.summary && ruleStats.summary.governanceROI > 0 && (
                <div className="text-xs text-muted-foreground mt-0.5">ROI: <span className="font-mono text-foreground">{(ruleStats.summary.governanceROI * 100).toFixed(0)}%</span> of calls matched a rule</div>
              )}
            </>
          ) : (
            <div className="text-xs text-muted-foreground">No model rules configured.</div>
          )}
        </div>
        <div>
          <SectionHeader title="Recommendations" description="Suggested governance actions.">
            {recommendations.length > 0 && <span className="text-xs font-mono text-muted-foreground">{recommendations.length}</span>}
          </SectionHeader>
          {recommendations.length > 0 ? (
            <div className="divide-y divide-border/50">
              {recommendations.map(rec => {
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
          ) : (
            <div className="text-xs text-muted-foreground">No recommendations at this time.</div>
          )}
        </div>
      </div>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Add Provider Sheet
   ═══════════════════════════════════════════════════════════════ */

function AddProviderSheet({ open, onOpenChange, error, setError, onCreated }: {
  open: boolean
  onOpenChange: (open: boolean) => void
  error: string | null
  setError: (e: string | null) => void
  onCreated: () => Promise<void>
}) {
  const [form, setForm] = useState({
    name: '', type: 'openai', base_url: '', api_key: '',
    is_default: false, priority: 0, timeout_ms: 30000, max_retries: 2,
    enabled: true,
  })
  const [loading, setLoading] = useState(false)

  const needsApiKey = form.type !== 'ollama'
  const needsBaseUrl = form.type === 'ollama' || form.type === 'azure'

  const handleCreate = async () => {
    if (!form.name.trim()) { setError('Name is required'); return }
    setLoading(true)
    setError(null)
    try {
      await addProvider({
        name: form.name.trim(),
        type: form.type,
        base_url: form.base_url || undefined,
        api_key: form.api_key || undefined,
        is_default: form.is_default,
        priority: form.priority,
        timeout_ms: form.timeout_ms,
        max_retries: form.max_retries,
        enabled: form.enabled,
      } as ProviderConfig & { api_key?: string })
      onOpenChange(false)
      setForm({ name: '', type: 'openai', base_url: '', api_key: '', is_default: false, priority: 0, timeout_ms: 30000, max_retries: 2, enabled: true })
      await onCreated()
    } catch (e) {
      setError(String(e))
    }
    setLoading(false)
  }

  return (
    <Sheet open={open} onOpenChange={o => { if (!o) { onOpenChange(false); setError(null) } }}>
      <SheetContent side="right" className="sm:max-w-lg overflow-y-auto p-0">
        <SheetHeader className="px-6 pt-6 pb-4">
          <SheetTitle>Add Provider</SheetTitle>
          <SheetDescription>Configure an LLM provider to route model calls through the gateway.</SheetDescription>
        </SheetHeader>
        <div className="px-6 pb-4 space-y-4">
          <div className="space-y-2">
            <Label className="text-xs font-medium">Name</Label>
            <Input value={form.name} placeholder="e.g., openai-prod" className="h-9 text-sm font-mono"
              onChange={e => setForm(f => ({ ...f, name: e.target.value }))} />
          </div>

          <div className="space-y-2">
            <Label className="text-xs font-medium">Provider Type</Label>
            <Select value={form.type} onValueChange={v => setForm(f => ({ ...f, type: v }))}>
              <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>
                {PROVIDER_TYPES.map(pt => (
                  <SelectItem key={pt.value} value={pt.value}>{pt.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {needsBaseUrl && (
            <div className="space-y-2">
              <Label className="text-xs font-medium">Base URL</Label>
              <Input value={form.base_url}
                placeholder={form.type === 'ollama' ? 'http://localhost:11434' : 'https://your-resource.openai.azure.com'}
                className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, base_url: e.target.value }))} />
            </div>
          )}

          {needsApiKey && (
            <div className="space-y-2">
              <Label className="text-xs font-medium">API Key</Label>
              <Input value={form.api_key} type="password"
                placeholder="sk-... or ${OPENAI_API_KEY}"
                className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, api_key: e.target.value }))} />
              <p className="text-[11px] text-muted-foreground">
                Use <code className="font-mono text-[10px] bg-muted px-1 py-0.5 rounded">{`\${ENV_VAR}`}</code> for environment variable expansion.
              </p>
            </div>
          )}

          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label className="text-xs font-medium">Priority</Label>
              <Input type="number" value={form.priority} className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, priority: parseInt(e.target.value) || 0 }))} />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Timeout (ms)</Label>
              <Input type="number" value={form.timeout_ms} className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, timeout_ms: parseInt(e.target.value) || 30000 }))} />
            </div>
          </div>

          <div className="flex items-center justify-between">
            <Label className="text-xs font-medium">Default provider for type</Label>
            <Switch checked={form.is_default} onCheckedChange={v => setForm(f => ({ ...f, is_default: v }))} />
          </div>

          <div className="flex items-center justify-between">
            <Label className="text-xs font-medium">Enabled</Label>
            <Switch checked={form.enabled} onCheckedChange={v => setForm(f => ({ ...f, enabled: v }))} />
          </div>

          {error && <p className="text-xs text-destructive">{error}</p>}
        </div>
        <div className="px-6 py-4 flex gap-3 justify-end sticky bottom-0 bg-background">
          <Button variant="outline" size="sm" onClick={() => { onOpenChange(false); setError(null) }}>Cancel</Button>
          <Button size="sm" onClick={handleCreate} disabled={loading}>
            {loading ? 'Adding...' : 'Add Provider'}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Aliases Tab
   ═══════════════════════════════════════════════════════════════ */

function AliasesTab({ aliases, providers, onUpdate }: {
  aliases: ModelAlias[]
  providers: ProviderConfig[]
  onUpdate: () => Promise<void>
}) {
  const [showAdd, setShowAdd] = useState(false)
  const [editingAlias, setEditingAlias] = useState<ModelAlias | null>(null)
  const [error, setError] = useState<string | null>(null)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const handleDelete = (alias: string) => {
    showConfirm({
      title: 'Delete alias',
      message: `Delete alias "${alias}"? This cannot be undone.`,
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteAlias(alias)
          await onUpdate()
        } catch (e) { setError(String(e)) }
      },
    })
  }

  return (
    <div className="flex-1 bg-card overflow-auto">
      <div className="px-5 py-3">
        <SectionHeader title={`Model Aliases (${aliases.length})`} description="Virtual model names that map to provider models.">
          <Button size="sm" className="h-7 text-xs" onClick={() => { setShowAdd(true); setEditingAlias(null) }}>
            <Plus size={12} className="mr-1" /> Add Alias
          </Button>
        </SectionHeader>
      </div>

        {aliases.length === 0 ? (
          <div className="text-sm text-muted-foreground text-center py-12">
            <ArrowRightLeft className="h-6 w-6 mx-auto mb-2 text-muted-foreground/50" />
            No aliases configured. Create one to route virtual model names to specific providers.
          </div>
        ) : (
          <>
            <TableHeader columns={['Alias', 'Provider', 'Model', 'Fallbacks', 'Status', '']} template="15% 18% 22% 25% 60px 80px" />
            {aliases.map(a => {
              const fbCount = (a.fallbacks?.length || 0) + (a.fallback_provider && !a.fallbacks?.length ? 1 : 0)
              const fbLabel = fbCount === 0 ? '—'
                : fbCount === 1 ? (a.fallbacks?.[0] ? `${a.fallbacks[0].provider}/${a.fallbacks[0].model}` : `${a.fallback_provider}/${a.fallback_model}`)
                : `${fbCount} providers`
              return (
              <TableRow key={a.alias} template="15% 18% 22% 25% 60px 80px">
                <CellPrimary>{a.alias}</CellPrimary>
                <CellSecondary>{a.provider}</CellSecondary>
                <CellSecondary>{a.model}</CellSecondary>
                <CellSecondary>{fbLabel}</CellSecondary>
                <span>
                  {a.enabled
                    ? <Badge variant="secondary" className="text-[9px] px-1.5 py-0 h-4 bg-green-500/10 text-green-600 border-0">on</Badge>
                    : <Badge variant="outline" className="text-[9px] px-1.5 py-0 h-4">off</Badge>
                  }
                </span>
                <div className="flex items-center gap-1 justify-end">
                  <TableAction onClick={() => { setEditingAlias(a); setShowAdd(true) }}>
                    <Pencil size={14} />
                  </TableAction>
                  <TableAction variant="danger" onClick={() => handleDelete(a.alias)}>
                    <Trash2 size={14} />
                  </TableAction>
                </div>
              </TableRow>
              )
            })}
          </>
        )}

      {error && <p className="text-xs text-destructive px-5 mt-2">{error}</p>}

      {/* Add/Edit alias dialog */}
      <AliasDialog
        open={showAdd}
        onOpenChange={setShowAdd}
        alias={editingAlias}
        providers={providers}
        onSaved={async () => { setShowAdd(false); setEditingAlias(null); await onUpdate() }}
      />

      {confirmModal}
    </div>
  )
}

function AliasDialog({ open, onOpenChange, alias, providers, onSaved }: {
  open: boolean
  onOpenChange: (open: boolean) => void
  alias: ModelAlias | null
  providers: ProviderConfig[]
  onSaved: () => Promise<void>
}) {
  const isEdit = !!alias
  const [form, setForm] = useState({
    alias: '', provider: '', model: '',
    fallback_provider: '', fallback_model: '',
    fallbacks: [] as FallbackEntry[],
    enabled: true,
  })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (alias) {
      setForm({
        alias: alias.alias,
        provider: alias.provider,
        model: alias.model,
        fallback_provider: alias.fallback_provider || '',
        fallback_model: alias.fallback_model || '',
        fallbacks: alias.fallbacks || [],
        enabled: alias.enabled,
      })
    } else {
      setForm({ alias: '', provider: providers[0]?.name || '', model: '', fallback_provider: '', fallback_model: '', fallbacks: [], enabled: true })
    }
    setError(null)
  }, [alias, providers, open])

  const handleSave = async () => {
    if (!form.alias.trim() || !form.provider || !form.model.trim()) {
      setError('Alias, provider, and model are required')
      return
    }
    setLoading(true)
    setError(null)
    try {
      const payload: ModelAlias = {
        alias: form.alias.trim(),
        provider: form.provider,
        model: form.model.trim(),
        fallback_provider: form.fallback_provider || undefined,
        fallback_model: form.fallback_model || undefined,
        fallbacks: form.fallbacks.length > 0 ? form.fallbacks : undefined,
        enabled: form.enabled,
      }
      if (isEdit) {
        await updateAlias(alias!.alias, payload)
      } else {
        await addAlias(payload)
      }
      await onSaved()
    } catch (e) {
      setError(String(e))
    }
    setLoading(false)
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) onOpenChange(false) }}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{isEdit ? 'Edit Alias' : 'Add Alias'}</DialogTitle>
          <DialogDescription>
            Map a virtual model name to a specific provider and model.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4 py-2">
          <div className="space-y-2">
            <Label className="text-xs font-medium">Alias Name</Label>
            <Input value={form.alias} placeholder="e.g., fast"
              className="h-9 text-sm font-mono" disabled={isEdit}
              onChange={e => setForm(f => ({ ...f, alias: e.target.value }))} />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-2">
              <Label className="text-xs font-medium">Provider</Label>
              <Select value={form.provider} onValueChange={v => setForm(f => ({ ...f, provider: v, model: '' }))}>
                <SelectTrigger className="h-9 text-sm"><SelectValue placeholder="Select..." /></SelectTrigger>
                <SelectContent>
                  {providers.map(p => (
                    <SelectItem key={p.name} value={p.name}>{p.name}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Model</Label>
              <ProviderModelSelect
                provider={form.provider}
                providers={providers}
                value={form.model}
                onChange={v => setForm(f => ({ ...f, model: v }))}
                className="h-9 text-sm"
              />
            </div>
          </div>
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <Label className="text-xs font-medium">Fallback Chain</Label>
              <Button variant="outline" size="sm" className="h-6 px-2 text-[11px]"
                onClick={() => setForm(f => ({ ...f, fallbacks: [...f.fallbacks, { provider: providers[0]?.name || '', model: '' }] }))}>
                <Plus size={12} className="mr-1" /> Add Fallback
              </Button>
            </div>
            {form.fallbacks.length === 0 && (
              <p className="text-xs text-muted-foreground italic">No fallbacks configured. Primary provider will be used exclusively.</p>
            )}
            {form.fallbacks.map((fb, i) => (
              <div key={i} className="flex items-center gap-2">
                <span className="text-[10px] text-muted-foreground font-mono w-4 shrink-0">{i + 1}.</span>
                <Select value={fb.provider} onValueChange={v => {
                  const updated = [...form.fallbacks]
                  updated[i] = { ...updated[i], provider: v, model: '' }
                  setForm(f => ({ ...f, fallbacks: updated }))
                }}>
                  <SelectTrigger className="h-7 text-xs flex-1"><SelectValue /></SelectTrigger>
                  <SelectContent>
                    {providers.map(p => (
                      <SelectItem key={p.name} value={p.name}>{p.name}</SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <ProviderModelSelect
                  provider={fb.provider}
                  providers={providers}
                  value={fb.model}
                  onChange={v => {
                    const updated = [...form.fallbacks]
                    updated[i] = { ...updated[i], model: v }
                    setForm(f => ({ ...f, fallbacks: updated }))
                  }}
                  className="h-7 text-xs flex-1"
                />
                <button onClick={() => setForm(f => ({ ...f, fallbacks: f.fallbacks.filter((_, j) => j !== i) }))}
                  className="p-1 rounded hover:bg-destructive/10 text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0">
                  <Trash2 size={12} />
                </button>
              </div>
            ))}
          </div>
          <div className="flex items-center justify-between">
            <Label className="text-xs font-medium">Enabled</Label>
            <Switch checked={form.enabled} onCheckedChange={v => setForm(f => ({ ...f, enabled: v }))} />
          </div>
          {error && <p className="text-xs text-destructive">{error}</p>}
        </div>
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button size="sm" onClick={handleSave} disabled={loading}>
            {loading ? 'Saving...' : isEdit ? 'Update' : 'Add Alias'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Pricing Tab
   ═══════════════════════════════════════════════════════════════ */

function PricingTab({ pricing, providers, onUpdate }: {
  pricing: ModelPricing[]
  providers: ProviderConfig[]
  onUpdate: () => void
}) {
  const [editingRow, setEditingRow] = useState<string | null>(null) // "model|provider_type"
  const [editValues, setEditValues] = useState({ input: 0, output: 0, cached: 0 })
  const [saving, setSaving] = useState(false)
  const [showAdd, setShowAdd] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [showAll, setShowAll] = useState(false)

  // Build model→providerType map from configured providers' allowed_models
  const providerModelMap = useMemo(() => {
    const map = new Map<string, string>() // model → provider_type
    for (const p of providers) {
      if (p.allowed_models) {
        for (const m of p.allowed_models) map.set(m, p.type)
      }
    }
    return map
  }, [providers])

  // Set of configured provider types (for "all provider models" filter)
  const configuredTypes = useMemo(() => {
    const set = new Set<string>()
    for (const p of providers) set.add(p.type)
    return set
  }, [providers])

  // Filter + sort
  const sorted = useMemo(() => {
    if (providerModelMap.size === 0) {
      // No allowed_models on any provider — show all pricing for configured types
      const filtered = pricing.filter(row => configuredTypes.has(row.provider_type) || row.source === 'custom')
      return [...filtered].sort((a, b) => {
        if (a.source !== b.source) return a.source === 'custom' ? -1 : 1
        return a.model.localeCompare(b.model)
      })
    }
    if (showAll) {
      // All models from configured provider types + custom
      const filtered = pricing.filter(row => configuredTypes.has(row.provider_type) || row.source === 'custom')
      return [...filtered].sort((a, b) => {
        if (a.source !== b.source) return a.source === 'custom' ? -1 : 1
        return a.model.localeCompare(b.model)
      })
    }
    // Allowed models only: pricing rows matching provider allowed_models + custom
    const matched = pricing.filter(row => providerModelMap.has(row.model) || row.source === 'custom')
    const pricedModels = new Set(pricing.map(r => r.model))
    // Add placeholder rows for provider models missing from pricing table
    const placeholders: ModelPricing[] = []
    for (const [model, provType] of providerModelMap) {
      if (!pricedModels.has(model)) {
        placeholders.push({
          model, provider_type: provType,
          input_per_million: 0, output_per_million: 0, cached_per_million: 0,
          source: 'unpriced',
        })
      }
    }
    return [...matched, ...placeholders].sort((a, b) => {
      // Unpriced first so they're visible, then custom, then builtin
      const order = (s: string) => s === 'unpriced' ? 0 : s === 'custom' ? 1 : 2
      if (a.source !== b.source) return order(a.source) - order(b.source)
      return a.model.localeCompare(b.model)
    })
  }, [pricing, showAll, providerModelMap])

  const handleEdit = (row: ModelPricing) => {
    setEditingRow(`${row.model}|${row.provider_type}`)
    setEditValues({
      input: row.input_per_million,
      output: row.output_per_million,
      cached: row.cached_per_million,
    })
  }

  const handleSave = async (row: ModelPricing) => {
    setSaving(true)
    setError(null)
    try {
      await updatePricing([{
        model: row.model,
        provider_type: row.provider_type,
        input_per_million: editValues.input,
        output_per_million: editValues.output,
        cached_per_million: editValues.cached,
        source: 'custom',
      }])
      setEditingRow(null)
      onUpdate()
    } catch (e) {
      setError(String(e))
    }
    setSaving(false)
  }

  const COL = '1fr 130px 110px 110px 110px 120px'

  return (
    <div className="flex-1 bg-card overflow-auto">
      <div className="px-5 py-3">
        <SectionHeader title={`Model Pricing (${sorted.length})`} description="Built-in prices are approximate defaults. Update them to reflect your actual provider rates.">
          <div className="flex items-center gap-3">
            {providerModelMap.size > 0 && (
              <label className="flex items-center gap-2 cursor-pointer">
                <span className="text-xs text-muted-foreground">{showAll ? 'All provider models' : 'Allowed models'}</span>
                <Switch checked={showAll} onCheckedChange={setShowAll} />
              </label>
            )}
            <Button size="sm" className="h-7 text-xs" onClick={() => setShowAdd(true)}>
              <Plus size={12} className="mr-1" /> Add Custom Price
            </Button>
          </div>
        </SectionHeader>
      </div>

      {sorted.length === 0 ? (
        <div className="text-sm text-muted-foreground text-center py-12">
          {pricing.length === 0 ? 'No pricing data loaded.' : 'No pricing entries match configured provider models.'}
        </div>
      ) : (
        <>
          <TableHeader
            columns={['Model', 'Provider', 'Input $/1M', 'Output $/1M', 'Cached $/1M', '']}
            template={COL}
            align={[undefined, undefined, 'right', 'right', 'right']}
          />
          {sorted.map(row => {
            const rowKey = `${row.model}|${row.provider_type}`
            const isEditing = editingRow === rowKey
            return (
              <TableRow key={rowKey} template={COL}>
                <span className="font-mono text-foreground truncate flex items-center gap-1.5">
                  {row.model}
                  {row.source === 'custom' && (
                    <Badge variant="secondary" className="text-[9px] px-1.5 py-0 h-4 bg-blue-500/10 text-blue-600 border-0 shrink-0">custom</Badge>
                  )}
                  {row.source === 'unpriced' && (
                    <Badge variant="secondary" className="text-[9px] px-1.5 py-0 h-4 bg-amber-500/10 text-amber-600 border-0 shrink-0">needs pricing</Badge>
                  )}
                </span>
                <CellSecondary>{row.provider_type}</CellSecondary>
                {isEditing ? (
                  <>
                    <Input type="number" step="0.01" value={editValues.input}
                      className="h-7 text-xs font-mono text-right px-1.5"
                      onChange={e => setEditValues(v => ({ ...v, input: parseFloat(e.target.value) || 0 }))} />
                    <Input type="number" step="0.01" value={editValues.output}
                      className="h-7 text-xs font-mono text-right px-1.5"
                      onChange={e => setEditValues(v => ({ ...v, output: parseFloat(e.target.value) || 0 }))} />
                    <Input type="number" step="0.01" value={editValues.cached}
                      className="h-7 text-xs font-mono text-right px-1.5"
                      onChange={e => setEditValues(v => ({ ...v, cached: parseFloat(e.target.value) || 0 }))} />
                  </>
                ) : (
                  <>
                    <CellSecondary className="text-right">{row.input_per_million.toFixed(2)}</CellSecondary>
                    <CellSecondary className="text-right">{row.output_per_million.toFixed(2)}</CellSecondary>
                    <CellSecondary className="text-right">{row.cached_per_million.toFixed(2)}</CellSecondary>
                  </>
                )}
                <div className="flex items-center justify-end">
                  {isEditing ? (
                    <div className="flex items-center gap-1">
                      <TableAction variant="primary" onClick={() => handleSave(row)} disabled={saving}>
                        {saving ? '...' : 'Save'}
                      </TableAction>
                      <TableAction onClick={() => setEditingRow(null)}>Cancel</TableAction>
                    </div>
                  ) : (
                    <TableAction onClick={() => handleEdit(row)}>
                      <Pencil size={14} />
                    </TableAction>
                  )}
                </div>
              </TableRow>
            )
          })}
        </>
      )}

      {error && <p className="text-xs text-destructive px-5 mt-2">{error}</p>}

      {/* Add custom price dialog */}
      <AddPricingDialog
        open={showAdd}
        onOpenChange={setShowAdd}
        onSaved={() => { setShowAdd(false); onUpdate() }}
      />
    </div>
  )
}

function AddPricingDialog({ open, onOpenChange, onSaved }: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSaved: () => void
}) {
  const [form, setForm] = useState({
    model: '', provider_type: 'openai',
    input: 0, output: 0, cached: 0,
  })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (open) {
      setForm({ model: '', provider_type: 'openai', input: 0, output: 0, cached: 0 })
      setError(null)
    }
  }, [open])

  const handleSave = async () => {
    if (!form.model.trim()) { setError('Model name is required'); return }
    setLoading(true)
    setError(null)
    try {
      await updatePricing([{
        model: form.model.trim(),
        provider_type: form.provider_type,
        input_per_million: form.input,
        output_per_million: form.output,
        cached_per_million: form.cached,
        source: 'custom',
      }])
      onSaved()
    } catch (e) {
      setError(String(e))
    }
    setLoading(false)
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) onOpenChange(false) }}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Add Custom Price</DialogTitle>
          <DialogDescription>Set custom pricing for a model not in the built-in table.</DialogDescription>
        </DialogHeader>
        <div className="space-y-4 py-2">
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-2">
              <Label className="text-xs font-medium">Model</Label>
              <Input value={form.model} placeholder="e.g., gpt-4o-mini" className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, model: e.target.value }))} />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Provider Type</Label>
              <Select value={form.provider_type} onValueChange={v => setForm(f => ({ ...f, provider_type: v }))}>
                <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {PROVIDER_TYPES.map(pt => (
                    <SelectItem key={pt.value} value={pt.value}>{pt.label}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="space-y-2">
              <Label className="text-xs font-medium">Input $/1M</Label>
              <Input type="number" step="0.01" value={form.input} className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, input: parseFloat(e.target.value) || 0 }))} />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Output $/1M</Label>
              <Input type="number" step="0.01" value={form.output} className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, output: parseFloat(e.target.value) || 0 }))} />
            </div>
            <div className="space-y-2">
              <Label className="text-xs font-medium">Cached $/1M</Label>
              <Input type="number" step="0.01" value={form.cached} className="h-9 text-sm font-mono"
                onChange={e => setForm(f => ({ ...f, cached: parseFloat(e.target.value) || 0 }))} />
            </div>
          </div>
          {error && <p className="text-xs text-destructive">{error}</p>}
        </div>
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button size="sm" onClick={handleSave} disabled={loading}>
            {loading ? 'Saving...' : 'Add Price'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Routing Tab (Phase 3A)
   ═══════════════════════════════════════════════════════════════ */

function RoutingTab() {
  const [routing, setRouting] = useState<RoutingEntry[]>([])
  const [bulkModel, setBulkModel] = useState('')
  const [bulkSaving, setBulkSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [globalConfig, setGlobalConfig] = useState<Record<string, string>>({})
  const [globalSaving, setGlobalSaving] = useState(false)
  const [availableModels, setAvailableModels] = useState<ModelEntry[]>([])
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const loadRouting = useCallback(async () => {
    try {
      const res = await fetchRouting()
      setRouting(res.routing || [])
    } catch { /* ignore */ }
  }, [])

  const loadConfig = useCallback(async () => {
    try {
      const cfg = await fetchModelConfig()
      setGlobalConfig(cfg)
    } catch { /* ignore */ }
  }, [])

  const loadModels = useCallback(async () => {
    try {
      const res = await fetchModels()
      setAvailableModels(res.data || [])
    } catch { /* ignore */ }
  }, [])

  useEffect(() => { loadRouting(); loadConfig(); loadModels() }, [loadRouting, loadConfig, loadModels])

  const handleBulkAssign = () => {
    if (!bulkModel) return
    const agentsWithOverride = routing.filter(r => r.default_model && r.default_model !== bulkModel)
    const msg = agentsWithOverride.length > 0
      ? `This will override ${agentsWithOverride.length} agent${agentsWithOverride.length > 1 ? 's' : ''} that ${agentsWithOverride.length > 1 ? 'have' : 'has'} a different default model. All ${routing.length} agents will be set to "${bulkModel}".`
      : `Set "${bulkModel}" as default model for all ${routing.length} agents.`
    showConfirm({
      title: 'Assign default model to all agents',
      message: msg,
      confirmLabel: 'Assign All',
      variant: agentsWithOverride.length > 0 ? 'danger' : undefined,
      onConfirm: async () => {
        setBulkSaving(true)
        setError(null)
        try {
          await bulkUpdateRouting(bulkModel)
          setBulkModel('')
          await loadRouting()
        } catch (e) {
          setError(String(e))
        }
        setBulkSaving(false)
      },
    })
  }

  const handleGlobalSave = async (key: string, value: string) => {
    setGlobalSaving(true)
    try {
      await updateModelConfig({ [key]: value })
      await loadConfig()
    } catch { /* ignore */ }
    setGlobalSaving(false)
  }

  const globalDefault = globalConfig.default_model || ''

  return (
    <div className="bg-card border-t border-border">
      {confirmModal}
      {/* Global config + bulk action */}
      <div className="px-5 py-3 space-y-3">
        <SectionHeader title="Global Settings" description="Default model and selection strategy for all agents." />
        <div className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2.5 items-center text-xs">
          <span className="text-muted-foreground">Default Model</span>
          <div className="flex items-center gap-2">
            <Select
              value={globalConfig.default_model || '__none__'}
              onValueChange={v => {
                const val = v === '__none__' ? '' : v
                setGlobalConfig(c => ({ ...c, default_model: val }))
                handleGlobalSave('default_model', val)
              }}
              disabled={globalSaving}
            >
              <SelectTrigger className="h-7 text-xs font-mono w-64"><SelectValue placeholder="(none)" /></SelectTrigger>
              <SelectContent>
                <SelectItem value="__none__">(none)</SelectItem>
                {availableModels.map(m => (
                  <SelectItem key={m.id} value={m.id}>{m.id}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <span className="text-[10px] text-muted-foreground">Fallback when agent has no default</span>
          </div>

          <span className="text-muted-foreground">Selection Strategy</span>
          <Select value={globalConfig.selection_strategy || 'priority'} onValueChange={v => { setGlobalConfig(c => ({ ...c, selection_strategy: v })); handleGlobalSave('selection_strategy', v) }}>
            <SelectTrigger className="h-7 text-xs w-28"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="priority">Priority</SelectItem>
              <SelectItem value="cost">Cost</SelectItem>
              <SelectItem value="latency">Latency</SelectItem>
            </SelectContent>
          </Select>

          <span className="text-muted-foreground">Inference Fallback</span>
          <div className="flex items-center gap-3">
            <Switch
              checked={globalConfig.inference_fallback !== 'false'}
              onCheckedChange={v => {
                const val = v ? 'true' : 'false'
                setGlobalConfig(c => ({ ...c, inference_fallback: val }))
                handleGlobalSave('inference_fallback', val)
              }}
              disabled={globalSaving}
            />
            <span className="text-[10px] text-muted-foreground leading-tight max-w-xs">
              When enabled, infers provider from model name prefix (gpt-* &rarr; OpenAI). Disable for strict routing.
            </span>
          </div>
        </div>

        {/* Bulk assign — action, not a setting */}
        <div className="flex items-center gap-2 pt-2 border-t border-dashed border-border">
          <span className="text-xs text-muted-foreground">Bulk Action</span>
          <span className="text-xs text-muted-foreground">Assign default to all agents:</span>
          <Select value={bulkModel || '__pick__'} onValueChange={v => setBulkModel(v === '__pick__' ? '' : v)}>
            <SelectTrigger className="h-7 text-xs font-mono w-64"><SelectValue placeholder="Select model..." /></SelectTrigger>
            <SelectContent>
              <SelectItem value="__pick__" disabled className="text-muted-foreground">(select model)</SelectItem>
              {availableModels.map(m => (
                <SelectItem key={m.id} value={m.id}>{m.id}</SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button size="sm" className="h-7 px-3 text-[11px]" disabled={bulkSaving || !bulkModel} onClick={handleBulkAssign}>
            {bulkSaving ? '...' : 'Assign All'}
          </Button>
          {error && <span className="text-xs text-destructive">{error}</span>}
        </div>
      </div>

      {routing.length === 0 ? (
        <div className="py-16 text-center text-sm text-muted-foreground">
          No agents configured. Agents will appear here as they connect.
        </div>
      ) : (
        <>
          <TableHeader columns={['Agent', 'Archetype', 'Default Model', '']} template="30% 18% 38% 14%" />
          {routing.map(r => {
            const hasOwnDefault = !!r.default_model
            const effectiveModel = r.default_model || globalDefault
            const isInherited = !hasOwnDefault && !!globalDefault
            return (
              <TableRow key={r.agent_id} template="30% 18% 38% 14%">
                <CellPrimary>{r.agent_id}</CellPrimary>
                <CellSecondary>{r.archetype || 'autonomous'}</CellSecondary>
                <span className="font-mono text-sm truncate" style={{ color: effectiveModel ? undefined : 'var(--muted)' }}>
                  {effectiveModel || '—'}
                </span>
                <span>
                  {isInherited && (
                    <Badge variant="outline" className="text-[9px] px-1.5 py-0 h-4 text-muted-foreground">inherited</Badge>
                  )}
                  {hasOwnDefault && (
                    <Badge variant="secondary" className="text-[9px] px-1.5 py-0 h-4 bg-primary/10 text-primary border-0">override</Badge>
                  )}
                </span>
              </TableRow>
            )
          })}
        </>
      )}
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Credential Section for Provider Config tab (Phase 3C)
   ═══════════════════════════════════════════════════════════════ */

function CredentialSection({ providerName }: { providerName: string }) {
  const [creds, setCreds] = useState<ProviderCredential[]>([])
  const [newLabel, setNewLabel] = useState('')
  const [newKey, setNewKey] = useState('')
  const [newWeight, setNewWeight] = useState(1)
  const [adding, setAdding] = useState(false)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const loadCreds = useCallback(async () => {
    try {
      const res = await fetchProviderCredentials(providerName)
      setCreds(res.credentials || [])
    } catch { /* ignore */ }
  }, [providerName])

  useEffect(() => { loadCreds() }, [loadCreds])

  const handleAdd = async () => {
    if (!newKey.trim()) return
    setAdding(true)
    try {
      await addProviderCredential(providerName, { label: newLabel, api_key: newKey, weight: newWeight })
      setNewLabel(''); setNewKey(''); setNewWeight(1)
      await loadCreds()
    } catch { /* ignore */ }
    setAdding(false)
  }

  const handleDelete = (id: string) => {
    showConfirm({
      title: 'Delete credential',
      message: `Remove credential "${id}"? This cannot be undone.`,
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteProviderCredential(providerName, id)
          await loadCreds()
        } catch { /* ignore */ }
      },
    })
  }

  return (
    <div>
      {confirmModal}
      <SectionHeader title={`API Keys (${creds.length})`} description="Credentials for weighted round-robin rotation." />

      {creds.length > 0 && (
        <div className="divide-y divide-border/50 mb-3">
          {creds.map((c) => (
            <div key={c.id} className="flex items-center gap-3 py-2 text-xs">
              <span className={cn("w-2 h-2 rounded-full shrink-0", c.enabled ? 'bg-green-500' : 'bg-muted-foreground/30')} />
              <span className="font-mono font-medium text-foreground truncate flex-1">{c.label || c.id}</span>
              <Badge variant="outline" className="text-[9px] px-1.5 py-0 h-4 font-mono">w:{c.weight}</Badge>
              {c.call_count !== undefined && c.call_count > 0 && (
                <span className="text-muted-foreground font-mono">{c.call_count} calls</span>
              )}
              <span className="text-muted-foreground font-mono">{c.key_set ? '••••' + c.key_set.slice(0, 4) : '—'}</span>
              <button onClick={() => handleDelete(c.id)}
                className="p-1 rounded hover:bg-destructive/10 text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0">
                <Trash2 size={12} />
              </button>
            </div>
          ))}
        </div>
      )}

      {/* Add credential form */}
      <div className="flex items-end gap-2">
        <div className="flex-1">
          <Label className="text-[9px] text-muted-foreground">Label</Label>
          <Input value={newLabel} onChange={e => setNewLabel(e.target.value)} placeholder="prod-key-2" className="h-7 text-xs font-mono mt-0.5" />
        </div>
        <div className="flex-1">
          <Label className="text-[9px] text-muted-foreground">API Key</Label>
          <Input value={newKey} onChange={e => setNewKey(e.target.value)} placeholder="sk-..." type="password" className="h-7 text-xs font-mono mt-0.5" />
        </div>
        <div className="w-16">
          <Label className="text-[9px] text-muted-foreground">Weight</Label>
          <Input type="number" min={1} value={newWeight} onChange={e => setNewWeight(parseInt(e.target.value) || 1)} className="h-7 text-xs font-mono mt-0.5" />
        </div>
        <Button size="sm" className="h-7 px-2.5 text-[11px]" disabled={adding || !newKey.trim()} onClick={handleAdd}>
          {adding ? '...' : 'Add'}
        </Button>
      </div>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Deployment Mappings Section (Provider Config tab)
   ═══════════════════════════════════════════════════════════════ */

function ModelMappingsSection({ provider, onUpdate }: { provider: ProviderConfig; onUpdate: () => Promise<void> }) {
  const [sheetOpen, setSheetOpen] = useState(false)
  const [entries, setEntries] = useState<{ canonical: string; deployment: string }[]>([])
  const [saving, setSaving] = useState(false)

  const openSheet = () => {
    const mappings = provider.model_mappings || {}
    setEntries(Object.entries(mappings).map(([canonical, deployment]) => ({ canonical, deployment })))
    setSheetOpen(true)
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      const obj: Record<string, string> = {}
      for (const e of entries) {
        if (e.canonical.trim() && e.deployment.trim()) obj[e.canonical.trim()] = e.deployment.trim()
      }
      await updateProvider(provider.name, { model_mappings: obj })
      await onUpdate()
      setSheetOpen(false)
    } catch { /* ignore */ }
    setSaving(false)
  }

  const mappings = provider.model_mappings || {}
  const mappingEntries = Object.entries(mappings)

  return (
    <div>
      <SectionHeader title="Deployment Mappings" description="Map model names to provider-specific deployment identifiers.">
        <button onClick={openSheet}
          className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit deployment mappings">
          <Pencil size={12} />
        </button>
      </SectionHeader>

      {mappingEntries.length > 0 ? (
        <div className="divide-y divide-border/50">
          {mappingEntries.map(([canonical, deployment]) => (
            <div key={canonical} className="flex items-center gap-2 py-2 text-xs">
              <span className="font-mono text-foreground">{canonical}</span>
              <span className="text-muted-foreground">&rarr;</span>
              <span className="font-mono text-muted-foreground">{deployment}</span>
            </div>
          ))}
        </div>
      ) : (
        <span className="text-xs text-muted-foreground">No mappings — model names pass through unchanged.</span>
      )}

      <Sheet open={sheetOpen} onOpenChange={o => { if (!o) setSheetOpen(false) }}>
        <SheetContent side="right" className="w-[380px] sm:w-[420px] flex flex-col">
          <SheetHeader>
            <SheetTitle>Edit Deployment Mappings</SheetTitle>
            <SheetDescription>Map canonical model names to provider-specific deployment names.</SheetDescription>
          </SheetHeader>
          <div className="flex-1 overflow-y-auto space-y-3 py-4">
            {entries.map((e, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input value={e.canonical} placeholder="Canonical name" className="h-8 text-xs font-mono flex-1"
                  onChange={ev => { const next = [...entries]; next[i] = { ...next[i], canonical: ev.target.value }; setEntries(next) }} />
                <span className="text-muted-foreground text-xs">&rarr;</span>
                <Input value={e.deployment} placeholder="Deployment name" className="h-8 text-xs font-mono flex-1"
                  onChange={ev => { const next = [...entries]; next[i] = { ...next[i], deployment: ev.target.value }; setEntries(next) }} />
                <button onClick={() => setEntries(entries.filter((_, j) => j !== i))}
                  className="text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0 p-0 text-sm">&times;</button>
              </div>
            ))}
            <Button variant="outline" size="sm" className="w-full" onClick={() => setEntries([...entries, { canonical: '', deployment: '' }])}>
              <Plus size={12} className="mr-1" /> Add Mapping
            </Button>
          </div>
          <div className="flex items-center gap-2 pt-4 border-t border-border">
            <Button className="flex-1" disabled={saving} onClick={handleSave}>
              {saving ? 'Saving...' : `Save (${entries.filter(e => e.canonical.trim() && e.deployment.trim()).length} mappings)`}
            </Button>
            <Button variant="outline" onClick={() => setSheetOpen(false)}>Cancel</Button>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Request Overrides Section (Provider Config tab)
   ═══════════════════════════════════════════════════════════════ */

const OVERRIDE_PRESETS = ['service_tier', 'reasoning_effort', 'temperature', 'max_tokens']

function RequestOverridesSection({ provider, onUpdate }: { provider: ProviderConfig; onUpdate: () => Promise<void> }) {
  const [sheetOpen, setSheetOpen] = useState(false)
  const [entries, setEntries] = useState<{ key: string; value: string }[]>([])
  const [saving, setSaving] = useState(false)

  const openSheet = () => {
    const overrides = provider.request_overrides || {}
    setEntries(Object.entries(overrides).map(([key, value]) => ({ key, value: String(value) })))
    setSheetOpen(true)
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      const obj: Record<string, unknown> = {}
      for (const e of entries) {
        if (e.key.trim()) {
          // Try to parse as number or boolean
          const v = e.value.trim()
          if (v === 'true') obj[e.key.trim()] = true
          else if (v === 'false') obj[e.key.trim()] = false
          else if (/^-?\d+(\.\d+)?$/.test(v)) obj[e.key.trim()] = parseFloat(v)
          else obj[e.key.trim()] = v
        }
      }
      await updateProvider(provider.name, { request_overrides: obj })
      await onUpdate()
      setSheetOpen(false)
    } catch { /* ignore */ }
    setSaving(false)
  }

  const overrides = provider.request_overrides || {}
  const overrideEntries = Object.entries(overrides)
  const usedKeys = new Set(entries.map(e => e.key.trim()))
  const availablePresets = OVERRIDE_PRESETS.filter(p => !usedKeys.has(p))

  return (
    <div>
      <SectionHeader title="Request Overrides" description="Key-value pairs injected into outbound requests. Provider values override client values.">
        <button onClick={openSheet}
          className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit request overrides">
          <Pencil size={12} />
        </button>
      </SectionHeader>

      {overrideEntries.length > 0 ? (
        <div className="divide-y divide-border/50">
          {overrideEntries.map(([key, value]) => (
            <div key={key} className="flex items-center justify-between py-2 text-xs">
              <span className="font-mono text-foreground">{key}</span>
              <span className="font-mono text-muted-foreground">{String(value)}</span>
            </div>
          ))}
        </div>
      ) : (
        <span className="text-xs text-muted-foreground">No overrides — requests pass through unchanged.</span>
      )}

      <Sheet open={sheetOpen} onOpenChange={o => { if (!o) setSheetOpen(false) }}>
        <SheetContent side="right" className="w-[380px] sm:w-[420px] flex flex-col">
          <SheetHeader>
            <SheetTitle>Edit Request Overrides</SheetTitle>
            <SheetDescription>Key-value pairs injected into every outbound request to this provider.</SheetDescription>
          </SheetHeader>
          <div className="flex-1 overflow-y-auto space-y-3 py-4">
            {entries.map((e, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input value={e.key} placeholder="Key" className="h-8 text-xs font-mono w-[40%]"
                  onChange={ev => { const next = [...entries]; next[i] = { ...next[i], key: ev.target.value }; setEntries(next) }} />
                <Input value={e.value} placeholder="Value" className="h-8 text-xs font-mono flex-1"
                  onChange={ev => { const next = [...entries]; next[i] = { ...next[i], value: ev.target.value }; setEntries(next) }} />
                <button onClick={() => setEntries(entries.filter((_, j) => j !== i))}
                  className="text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0 p-0 text-sm">&times;</button>
              </div>
            ))}

            {/* Preset chips */}
            {availablePresets.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {availablePresets.map(preset => (
                  <button key={preset} onClick={() => setEntries([...entries, { key: preset, value: '' }])}
                    className="inline-flex items-center px-2 py-0.5 rounded text-[11px] font-mono bg-muted/50 border border-border hover:bg-muted text-muted-foreground hover:text-foreground transition-colors cursor-pointer">
                    + {preset}
                  </button>
                ))}
              </div>
            )}

            <Button variant="outline" size="sm" className="w-full" onClick={() => setEntries([...entries, { key: '', value: '' }])}>
              <Plus size={12} className="mr-1" /> Add Override
            </Button>
          </div>
          <div className="flex items-center gap-2 pt-4 border-t border-border">
            <Button className="flex-1" disabled={saving} onClick={handleSave}>
              {saving ? 'Saving...' : `Save (${entries.filter(e => e.key.trim()).length} overrides)`}
            </Button>
            <Button variant="outline" onClick={() => setSheetOpen(false)}>Cancel</Button>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Allowed Models Section with Discovery (Provider Config tab)
   ═══════════════════════════════════════════════════════════════ */

function AllowedModelsSection({ provider, onUpdate }: { provider: ProviderConfig; onUpdate: () => Promise<void> }) {
  const [discovering, setDiscovering] = useState(false)
  const [discovered, setDiscovered] = useState<string[] | null>(null)
  const [discoverySource, setDiscoverySource] = useState<string>('')
  const [selected, setSelected] = useState<Set<string>>(new Set(provider.allowed_models || []))
  const [manualModel, setManualModel] = useState('')
  const [saving, setSaving] = useState(false)

  const handleDiscover = async () => {
    setDiscovering(true)
    try {
      const res = await discoverProviderModels(provider.name)
      setDiscovered(res.models || [])
      setDiscoverySource(res.source)
      // Pre-select currently allowed models
      const sel = new Set(provider.allowed_models || [])
      for (const m of (res.models || [])) {
        if (provider.allowed_models?.includes(m)) sel.add(m)
      }
      setSelected(sel)
    } catch {
      setDiscovered([])
      setDiscoverySource('error')
    }
    setDiscovering(false)
  }

  const toggleModel = (model: string) => {
    setSelected(prev => {
      const next = new Set(prev)
      if (next.has(model)) next.delete(model)
      else next.add(model)
      return next
    })
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      await updateProvider(provider.name, { allowed_models: Array.from(selected) })
      await onUpdate()
      setDiscovered(null)
      setSheetOpen(false)
    } catch { /* ignore */ }
    setSaving(false)
  }

  const handleAddManual = () => {
    if (manualModel.trim()) {
      setSelected(prev => new Set([...prev, manualModel.trim()]))
      setManualModel('')
    }
  }

  const [sheetOpen, setSheetOpen] = useState(false)

  const openSheet = async () => {
    setSheetOpen(true)
    // Auto-discover when opening
    if (!discovered) {
      handleDiscover()
    }
  }

  return (
    <div>
      <SectionHeader title={`Allowed Models (${provider.allowed_models?.length || 0})`} description="Models this provider can serve.">
        <button onClick={openSheet}
          className="p-0.5 rounded hover:bg-muted/50 text-muted-foreground hover:text-foreground transition-colors cursor-pointer bg-transparent border-0" title="Edit allowed models">
          <Pencil size={12} />
        </button>
      </SectionHeader>

      {/* Current allowed models */}
      <div className="flex flex-wrap gap-1.5">
        {(provider.allowed_models && provider.allowed_models.length > 0) ? (
          provider.allowed_models.map(m => (
            <span key={m} className="inline-flex items-center px-2 py-0.5 rounded text-xs font-mono bg-muted/50 border border-border">{m}</span>
          ))
        ) : (
          <span className="text-xs text-muted-foreground italic">No models specified — provider accepts any model name</span>
        )}
      </div>

      {/* Allowed Models Sheet */}
      <Sheet open={sheetOpen} onOpenChange={o => { if (!o) { setSheetOpen(false); setDiscovered(null) } }}>
        <SheetContent side="right" className="w-[380px] sm:w-[420px] flex flex-col">
          <SheetHeader>
            <SheetTitle>Allowed Models — {provider.name}</SheetTitle>
            <SheetDescription>Select which models this provider can serve, or add manually.</SheetDescription>
          </SheetHeader>
          <div className="flex-1 overflow-y-auto space-y-4 py-4">
            {/* Selected models */}
            <div>
              <Label className="text-xs font-medium text-muted-foreground">Selected ({selected.size})</Label>
              <div className="flex flex-wrap gap-1.5 mt-1.5">
                {Array.from(selected).map(m => (
                  <Badge key={m} variant="secondary" className="gap-1 font-mono font-normal cursor-default">
                    {m}
                    <button onClick={() => toggleModel(m)}
                      className="text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0 p-0 leading-none text-sm">&times;</button>
                  </Badge>
                ))}
                {selected.size === 0 && <span className="text-xs text-muted-foreground italic">No models selected — provider accepts any model name</span>}
              </div>
            </div>

            {/* Manual entry */}
            <div>
              <Label className="text-xs font-medium text-muted-foreground">Add Manually</Label>
              <div className="flex items-center gap-2 mt-1">
                <Input value={manualModel} onChange={e => setManualModel(e.target.value)}
                  onKeyDown={e => { if (e.key === 'Enter' && manualModel.trim()) handleAddManual() }}
                  placeholder="e.g. gpt-4o-mini" className="h-8 text-xs font-mono flex-1" />
                <Button size="sm" variant="outline" className="h-8 px-3 text-xs" disabled={!manualModel.trim()} onClick={handleAddManual}>Add</Button>
              </div>
            </div>

            {/* Discovered / known models */}
            {discovering && (
              <div className="text-xs text-muted-foreground py-4 text-center">Discovering models...</div>
            )}
            {discovered !== null && discovered.length > 0 && (
              <div>
                <div className="flex items-center justify-between">
                  <Label className="text-xs font-medium text-muted-foreground">
                    {discoverySource === 'live' ? 'From Provider API' : 'Known Models'} ({discovered.length})
                  </Label>
                  <div className="flex items-center gap-2">
                    {selected.size < discovered.length && (
                      <button onClick={() => { const next = new Set(selected); discovered.forEach(m => next.add(m)); setSelected(next) }}
                        className="text-[11px] text-primary hover:underline cursor-pointer bg-transparent border-0 p-0">Select all</button>
                    )}
                    {selected.size > 0 && (
                      <button onClick={() => { const next = new Set(selected); discovered.forEach(m => next.delete(m)); setSelected(next) }}
                        className="text-[11px] text-muted-foreground hover:text-destructive cursor-pointer bg-transparent border-0 p-0">Clear</button>
                    )}
                  </div>
                </div>
                <div className="space-y-0.5 mt-1.5">
                  {discovered.map(m => {
                    const checked = selected.has(m)
                    return (
                      <label key={m} className="flex items-center gap-2.5 py-1 px-2 rounded cursor-pointer hover:bg-muted/40 transition-colors">
                        <Checkbox checked={checked} onCheckedChange={() => toggleModel(m)} />
                        <span className="text-xs font-mono text-foreground">{m}</span>
                      </label>
                    )
                  })}
                </div>
              </div>
            )}

            {/* Discover button if not yet discovered */}
            {!discovering && discovered === null && (
              <Button variant="outline" size="sm" className="w-full" onClick={handleDiscover}>
                Discover Models from Provider
              </Button>
            )}
          </div>

          {/* Footer */}
          <div className="flex items-center gap-2 pt-4 border-t border-border">
            <Button className="flex-1" disabled={saving} onClick={handleSave}>
              {saving ? 'Saving...' : `Save ${selected.size > 0 ? `(${selected.size} models)` : '(unrestricted)'}`}
            </Button>
            <Button variant="outline" onClick={() => { setSheetOpen(false); setDiscovered(null) }}>Cancel</Button>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  )
}


/* ═══════════════════════════════════════════════════════════════
   Provider Model Select — dropdown from allowed_models or free text
   ═══════════════════════════════════════════════════════════════ */

function ProviderModelSelect({ provider, providers, value, onChange, className }: {
  provider: string
  providers: ProviderConfig[]
  value: string
  onChange: (v: string) => void
  className?: string
}) {
  const provCfg = providers.find(p => p.name === provider)
  const models = provCfg?.allowed_models || []

  // If provider has allowed_models configured, show Select dropdown
  if (models.length > 0) {
    return (
      <Select value={value || '__pick__'} onValueChange={v => onChange(v === '__pick__' ? '' : v)}>
        <SelectTrigger className={cn('font-mono', className)}><SelectValue placeholder="Select model..." /></SelectTrigger>
        <SelectContent>
          <SelectItem value="__pick__" disabled className="text-muted-foreground">(select model)</SelectItem>
          {models.map(m => (
            <SelectItem key={m} value={m}>{m}</SelectItem>
          ))}
        </SelectContent>
      </Select>
    )
  }

  // No allowed_models — free text input
  return (
    <Input value={value} placeholder="e.g., gpt-4o-mini"
      className={cn('font-mono', className)}
      onChange={e => onChange(e.target.value)} />
  )
}
