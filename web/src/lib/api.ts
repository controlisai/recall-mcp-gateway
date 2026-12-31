async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(path, {
    credentials: 'same-origin',
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...init?.headers,
    },
  })
  if (!resp.ok) {
    // Try to extract error details from response body
    try {
      const body = await resp.json()
      const msg = body.error || resp.statusText
      const hint = body.hint ? ` — ${body.hint}` : ''
      throw new Error(`${msg}${hint}`)
    } catch (parseErr) {
      if (parseErr instanceof Error && !parseErr.message.startsWith('API'))
        throw parseErr // re-throw the error we just created
      throw new Error(`API ${resp.status}: ${resp.statusText}`)
    }
  }
  return resp.json()
}

export function fetchStatus() {
  return apiFetch<Record<string, unknown>>('/admin/v1/status')
}

export function fetchRules() {
  return apiFetch<{ rules: Record<string, unknown>[]; count: number }>('/admin/v1/rules')
}

export function fetchAgents() {
  return apiFetch<{ agents: Record<string, unknown>[]; count: number }>('/admin/v1/agents')
}

export function fetchApprovals() {
  return apiFetch<{ approvals: Record<string, unknown>[] | null; count: number; history: Record<string, unknown>[] | null }>(
    '/admin/v1/approvals'
  )
}

export function fetchAuthStatus() {
  return apiFetch<{ authEnabled: boolean }>('/dashboard/auth-status')
}

export interface ModelAccessEntry {
  provider: string  // provider name, "*" (any), or glob
  model: string     // model name, "*" (any), or glob
}

export interface AgentConfig {
  id: string
  archetype?: string
  product?: string
  allowedServers?: string[]
  serverAccessRestricted?: boolean
  blockedTools?: string[]
  hiddenTools?: string[]
  acknowledgedTools?: string[]
  hasToken?: boolean
  source?: string
  orgId?: string
  authRiskAccepted?: boolean
  authMethod?: string // "token", "jwt", "" (unset)
  allowedModelAccess?: ModelAccessEntry[] | null // null=unrestricted, []=locked, entries=explicit
  defaultModel?: string
  billingMode?: string // "api-key", "subscription-passthrough", "mixed"
  budget?: {
    dailyUsd: number
    weeklyUsd: number
    monthlyUsd: number
    action: string // "defer" or "block"
  }
  complianceBand?: string
  complianceScore?: number
  complianceTrend?: string // improving, stable, declining
  monitoring?: {
    toolDistribution?: boolean
    outcome?: boolean
    volume?: boolean
    sequence?: boolean
    riskProfile?: boolean
    loopDetection?: { enabled?: boolean; mode?: string; windowMs?: number }
    repetitionGuard?: { enabled?: boolean; mode?: string; maxRepeats?: number; windowMs?: number }
    agenticDepth?: { enabled?: boolean; mode?: string; maxPerMinute?: number }
    fanoutRate?: { enabled?: boolean; mode?: string; softLimit?: number; hardLimit?: number }
  }
}

export interface ServerConfig {
  name: string
  description?: string
  url?: string
  transport?: string
  command?: string
  args?: string[]
  env?: Record<string, string>
  headers?: Record<string, string>
  costPerCall?: number
  auth?: {
    type: string
    token?: string
    username?: string
    password?: string
    headers?: Record<string, string>
    tokenUrl?: string
    clientId?: string
    clientSecret?: string
    scopes?: string[]
    clientCert?: string
    clientKey?: string
    caCert?: string
    issuer?: string
    insecureSkipVerify?: boolean
    additionalHeaders?: Record<string, string>
  }
  serverType?: string
  toolAnnotations?: Array<{
    tool: string
    title?: string
    readOnlyHint?: boolean
    destructiveHint?: boolean
    idempotentHint?: boolean
    openWorldHint?: boolean
  }>
}

export interface ConnectionEvent {
  type: string
  time: string
  detail?: string
}

export function fetchAgentConfigs() {
  return apiFetch<{ agents: AgentConfig[]; count: number }>('/admin/v1/agents')
}

export interface BaselineEntry {
  agentId: string
  tool: string
  baseline: {
    sampleCount: number
    baselineReady: boolean
    baselineSource?: string
  }
}

export function fetchBaselines() {
  return apiFetch<{ baselines: BaselineEntry[] }>('/admin/v1/baselines')
}

export interface RuleEntry {
  tool: string
  server?: string
  action: string
  actions?: Record<string, string>
  agents?: string[]
  rate_limit?: string
  reason?: string
  notify?: string
  retryMethod?: string
  retryHintMs?: number
  statusWebhook?: string
  consentForm?: { title?: string; description?: string; fields?: string[] }
  delegationNotify?: string
  requiredScopes?: string[]
  rule_type?: string  // "mcp" (default) or "model"
}

export function fetchRulesConfig(ruleType?: string) {
  const params = ruleType ? `?rule_type=${ruleType}` : ''
  return apiFetch<{ rules: RuleEntry[]; count: number }>(`/admin/v1/rules${params}`)
}

// --- Providers ---

export interface ProviderConfig {
  name: string
  type: string // openai, anthropic, ollama, azure, bedrock, google
  base_url?: string
  credential_set?: string // "configured" or empty
  allowed_models?: string[]
  is_default: boolean
  priority: number
  enabled: boolean
  timeout_ms: number
  max_retries: number
  config?: Record<string, unknown>
  model_mappings?: Record<string, string>    // canonical → deployment name
  request_overrides?: Record<string, unknown> // injected into outbound request body
  updated_at?: string
}

export function fetchProviders() {
  return apiFetch<{ providers: ProviderConfig[]; circuit_states?: Record<string, string> }>('/admin/v1/providers')
}

export interface ModelEntry {
  id: string
  object: string
  created: number
  owned_by: string
}

export function fetchModels() {
  return apiFetch<{ object: string; data: ModelEntry[] }>('/v1/models')
}

export function addProvider(cfg: Partial<ProviderConfig> & { api_key?: string }) {
  return apiFetch<ProviderConfig>('/admin/v1/providers', {
    method: 'POST',
    body: JSON.stringify(cfg),
  })
}

export function updateProvider(name: string, cfg: Partial<ProviderConfig> & { api_key?: string }) {
  return apiFetch<ProviderConfig>(`/admin/v1/providers/${encodeURIComponent(name)}`, {
    method: 'PUT',
    body: JSON.stringify(cfg),
  })
}

export function deleteProvider(name: string) {
  return apiFetch<{ status: string; name: string }>(
    `/admin/v1/providers/${encodeURIComponent(name)}`,
    { method: 'DELETE' },
  )
}

export function testProvider(name: string) {
  return apiFetch<{ name: string; status: string; type: string; enabled: boolean }>(
    `/admin/v1/providers/${encodeURIComponent(name)}/test`,
    { method: 'POST' },
  )
}

// --- Model Aliases ---

export interface FallbackEntry {
  provider: string
  model: string
}

export interface ModelAlias {
  alias: string
  provider: string
  model: string
  fallback_provider?: string
  fallback_model?: string
  fallbacks?: FallbackEntry[]
  enabled: boolean
  updated_at?: string
}

export function fetchAliases() {
  return apiFetch<{ aliases: ModelAlias[] }>('/admin/v1/models/aliases')
}

export function addAlias(alias: ModelAlias) {
  return apiFetch<ModelAlias>('/admin/v1/models/aliases', {
    method: 'POST',
    body: JSON.stringify(alias),
  })
}

export function updateAlias(name: string, alias: Partial<ModelAlias>) {
  return apiFetch<ModelAlias>(`/admin/v1/models/aliases/${encodeURIComponent(name)}`, {
    method: 'PUT',
    body: JSON.stringify(alias),
  })
}

export function deleteAlias(name: string) {
  return apiFetch<{ status: string; alias: string }>(
    `/admin/v1/models/aliases/${encodeURIComponent(name)}`,
    { method: 'DELETE' },
  )
}

// --- Provider Credentials ---

export interface ProviderCredential {
  id: string
  provider_name: string
  label: string
  key_set: string  // presence indicator hash
  weight: number
  enabled: boolean
  created_at?: string
  updated_at?: string
  call_count?: number
}

export function fetchProviderCredentials(providerName: string) {
  return apiFetch<{ credentials: ProviderCredential[]; count: number }>(
    `/admin/v1/providers/credentials/${encodeURIComponent(providerName)}`,
  )
}

export function addProviderCredential(providerName: string, cred: { label: string; api_key: string; weight: number }) {
  return apiFetch<ProviderCredential>(
    `/admin/v1/providers/credentials/${encodeURIComponent(providerName)}`,
    { method: 'POST', body: JSON.stringify(cred) },
  )
}

export function deleteProviderCredential(providerName: string, credID: string) {
  return apiFetch<{ status: string; id: string }>(
    `/admin/v1/providers/credentials/${encodeURIComponent(providerName)}/${encodeURIComponent(credID)}`,
    { method: 'DELETE' },
  )
}

// --- Provider Discovery ---

export function discoverProviderModels(providerName: string) {
  return apiFetch<{ provider: string; source: string; models: string[]; count: number }>(
    `/admin/v1/providers/${encodeURIComponent(providerName)}/discover`,
    { method: 'POST' },
  )
}

// --- Model Config ---

export function fetchModelConfig() {
  return apiFetch<Record<string, string>>('/admin/v1/models/config')
}

export function updateModelConfig(config: Record<string, string>) {
  return apiFetch<{ status: string }>('/admin/v1/models/config', {
    method: 'PUT',
    body: JSON.stringify(config),
  })
}

// --- Budget Status ---

export interface BudgetStatus {
  agent: string
  daily_spend: number
  weekly_spend: number
  monthly_spend: number
  daily_limit?: number
  weekly_limit?: number
  monthly_limit?: number
  daily_pct?: number
  weekly_pct?: number
  monthly_pct?: number
  action?: string
}

export function fetchBudgetStatus(agentID: string) {
  return apiFetch<BudgetStatus>(`/admin/v1/models/budget/status?agent=${encodeURIComponent(agentID)}`)
}

// --- Routing ---

export interface RoutingEntry {
  agent_id: string
  default_model: string
  archetype?: string
}

export function fetchRouting() {
  return apiFetch<{ routing: RoutingEntry[]; count: number }>('/admin/v1/models/routing')
}

export function bulkUpdateRouting(defaultModel: string, agentIDs?: string[]) {
  return apiFetch<{ status: string; updated: number }>('/admin/v1/models/routing/bulk', {
    method: 'PUT',
    body: JSON.stringify({ default_model: defaultModel, agent_ids: agentIDs || [] }),
  })
}

// --- Model Pricing ---

export interface ModelPricing {
  model: string
  provider_type: string
  input_per_million: number
  output_per_million: number
  cached_per_million: number
  source: string // "builtin" or "custom"
  updated_at?: string
}

export function fetchPricing() {
  return apiFetch<{ pricing: ModelPricing[] }>('/admin/v1/models/pricing')
}

export function updatePricing(entries: ModelPricing[]) {
  return apiFetch<{ status: string }>('/admin/v1/models/pricing', {
    method: 'PUT',
    body: JSON.stringify(entries),
  })
}

// --- Usage Trend ---

export interface UsageTrendPoint {
  date: string
  calls: number
  input_tokens: number
  output_tokens: number
  cost_usd: number
}

export function fetchUsageTrend(period?: string, provider?: string) {
  const q = new URLSearchParams()
  if (period) q.set('period', period)
  if (provider) q.set('provider', provider)
  const qs = q.toString()
  return apiFetch<{ trend: UsageTrendPoint[]; period: string }>(`/admin/v1/models/usage/trend${qs ? '?' + qs : ''}`)
}

export function fetchModelErrorCategories(provider: string, from: string) {
  const q = new URLSearchParams({ provider, from })
  return apiFetch<{ categories: Record<string, number> }>(`/admin/v1/models/usage/errors?${q.toString()}`)
}

// --- Model Usage ---

export interface ModelUsageSummary {
  total_calls: number
  total_input_tokens: number
  total_output_tokens: number
  total_cached_tokens: number
  total_cost_usd: number
  total_errors: number
  avg_latency_ms: number
  by_status?: Record<string, number>
  by_agent?: Record<string, { calls: number; input_tokens: number; output_tokens: number; cached_tokens: number; cost_usd: number; errors: number }>
  by_model?: Record<string, { calls: number; input_tokens: number; output_tokens: number; cached_tokens: number; cost_usd: number; errors: number }>
  by_provider?: Record<string, { calls: number; input_tokens: number; output_tokens: number; cost_usd: number }>
}

export function fetchModelUsageSummary(params?: { agent?: string; provider?: string; from?: string; billing_mode?: string }) {
  const q = new URLSearchParams()
  if (params?.agent) q.set('agent', params.agent)
  if (params?.provider) q.set('provider', params.provider)
  if (params?.from) q.set('from', params.from)
  if (params?.billing_mode) q.set('billing_mode', params.billing_mode)
  const qs = q.toString()
  return apiFetch<ModelUsageSummary>(`/admin/v1/models/usage/summary${qs ? '?' + qs : ''}`)
}

// --- Audit Stats (dashboard) ---

export interface TopAgentStat {
  id: string
  count: number
  errors: number
}

export interface TopToolStat {
  name: string
  count: number
  server: string
  errors?: number
}

export interface TopSignalToolStat {
  tool: string
  server: string
  category: string
  count: number
}

export interface HourlyBucket {
  hour: string
  total: number
  errors: number
}

export interface AuditStatsResponse {
  totalCount: number
  blockedCount: number
  signalCounts: Record<string, number>
  topAgents: TopAgentStat[] | null
  topTools: TopToolStat[] | null
  avgLatencyMs: number
  uniqueTools: number
  uniqueAgents: number
  errorCount: number
  hourlyActivity: HourlyBucket[] | null
  byOutcome?: Record<string, number>
  topSignalTools?: TopSignalToolStat[] | null
}

export function fetchAuditStats(from: string, agentId?: string, serverId?: string, to?: string) {
  const qs = new URLSearchParams()
  qs.set('from', from)
  if (agentId) qs.set('agent', agentId)
  if (serverId) qs.set('server', serverId)
  if (to) qs.set('to', to)
  return apiFetch<AuditStatsResponse>(`/admin/v1/audit/stats?${qs.toString()}`)
}

export function fetchErrorCategories(server: string, from: string) {
  const qs = new URLSearchParams()
  qs.set('server', server)
  qs.set('from', from)
  return apiFetch<{ categories: Record<string, number> }>(`/admin/v1/audit/stats/errors?${qs.toString()}`)
}

export interface AuditSearchParams {
  tool?: string
  agent?: string
  decision?: string
  server?: string
  from?: string
  to?: string
  limit?: number
}

export function fetchAuditSearch(params: AuditSearchParams) {
  const qs = new URLSearchParams()
  if (params.tool) qs.set('tool', params.tool)
  if (params.agent) qs.set('agent', params.agent)
  if (params.decision) qs.set('decision', params.decision)
  if (params.server) qs.set('server', params.server)
  if (params.from) qs.set('from', params.from)
  if (params.to) qs.set('to', params.to)
  if (params.limit) qs.set('limit', String(params.limit))
  return apiFetch<{ entries: import('./types').Entry[]; count: number }>(
    `/admin/v1/audit/search?${qs.toString()}`
  )
}

export interface ConsolidatedAuditParams {
  framework?: string    // agent client: "claude-code", "n8n", "langchain", "unknown"
  provider?: string     // LLM provider: "openai", "anthropic", "ollama"
  agent?: string        // filter by agent ID
  tool?: string         // filter by tool name
  signal?: string       // filter by signal name
  callType?: string     // "tool" or "model"
  limit?: number        // results per page (default 50)
  cursor?: string       // pagination cursor (base64)
  from?: string         // time range start (RFC3339)
  to?: string           // time range end (RFC3339)
}

export function fetchConsolidatedAudit(params: ConsolidatedAuditParams) {
  const qs = new URLSearchParams()
  if (params.framework) qs.set('framework', params.framework)
  if (params.provider) qs.set('provider', params.provider)
  if (params.agent) qs.set('agent', params.agent)
  if (params.tool) qs.set('tool', params.tool)
  if (params.signal) qs.set('signal', params.signal)
  if (params.callType) qs.set('callType', params.callType)
  if (params.limit) qs.set('limit', String(params.limit))
  if (params.cursor) qs.set('cursor', params.cursor)
  if (params.from) qs.set('from', params.from)
  if (params.to) qs.set('to', params.to)
  return apiFetch<import('./types').ConsolidatedResult>(
    `/admin/v1/audit/entries?${qs.toString()}`
  )
}

// --- Understand tab ---

export interface Recommendation {
  id: string
  type: string
  severity: string
  title: string
  description: string
  evidence?: string
  suggestedRule?: { tool: string; action: string; rate_limit?: string; reason?: string; server?: string }
  impactScore: number
  source?: string
  status: string
  actionMode?: string
  createdAt?: string
}

export function fetchRecommendations() {
  return apiFetch<{ recommendations: Recommendation[]; count: number; dismissedCount: number }>('/admin/v1/recommendations')
}

export function dismissRecommendation(id: string) {
  return apiFetch<{ status: string }>(`/admin/v1/recommendations/${encodeURIComponent(id)}/dismiss`, { method: 'POST' })
}

export function applyRecommendation(id: string) {
  return apiFetch<{ status: string }>(`/admin/v1/recommendations/${encodeURIComponent(id)}/apply`, { method: 'POST' })
}

export interface SequenceAlert {
  pattern: string
  agent: string
  tools: string[]
  count: number
  lastSeen?: string
  message?: string
  asserted?: boolean
}

export function fetchSequences() {
  return apiFetch<{ sequences: SequenceAlert[]; count: number }>('/admin/v1/sequences')
}

export function assertWorkflow(agentId: string, steps: string[]) {
  return apiFetch<{ status: string }>('/admin/v1/workflows/expected', {
    method: 'POST',
    body: JSON.stringify({ agentId, steps }),
  })
}

export interface CompliancePreview {
  score?: number
  band?: string
  note?: string
  source?: string
  scoreTrend?: Array<{ date: string; score: number; band: string; filled?: boolean }>
  components?: { toolGovernance: number; signalSafety: number; operationalReadiness: number }
  details?: {
    governedByRule?: number
    governedByBlocked?: number
    governedByAcknowledged?: number
    governedHighCritical?: number
    totalHighCritical?: number
    totalAgents?: number
    toolDetails?: Array<{ name?: string; governed: boolean; dominantRoute?: string }>
    opsChecklist?: Record<string, boolean>
    totalModelsInUse?: number
    governedModels?: number
  }
}

export function fetchInsights() {
  return apiFetch<{ insights: unknown[] | null; compliancePreview: CompliancePreview; count: number }>('/admin/v1/insights')
}

// --- Settings ---

export function saveRuntimeConfig(data: Record<string, string>) {
  return apiFetch<{ status: string }>('/admin/v1/config/runtime', {
    method: 'PUT', body: JSON.stringify(data),
  })
}

export function saveWebhookConfig(data: { approvalWebhookUrl?: string; alertWebhookUrl?: string }) {
  return apiFetch<{ status: string }>('/admin/v1/config/webhook', {
    method: 'PUT', body: JSON.stringify(data),
  })
}

export function testWebhook(url: string) {
  return apiFetch<{ status: string }>('/admin/v1/config/webhook-test', {
    method: 'POST', body: JSON.stringify({ url, message: 'Recall MCP Gateway webhook test' }),
  })
}

export interface AuditInfo {
  storage: string; path?: string; entryCount: number; sizeBytes?: number
  oldestEntry?: string; retention?: string; maxEntries?: number;
}

export function fetchAuditInfo() {
  return apiFetch<AuditInfo>('/admin/v1/audit/info')
}

export function saveAuditConfig(maxEntries: number) {
  return apiFetch<{ status: string }>('/admin/v1/audit/config', {
    method: 'PUT', body: JSON.stringify({ maxEntries }),
  })
}

export function purgeAudit() {
  return apiFetch<{ status: string }>('/admin/v1/audit/purge', { method: 'DELETE' })
}

export function connectPlatform(data: Record<string, string>) {
  return apiFetch<{
    status?: string; error?: string; engineConnected?: boolean
    engineWarning?: string; products?: Array<{ id: string; name: string }>
    consoleUrl?: string
  }>('/admin/v1/platform/connect', { method: 'POST', body: JSON.stringify(data) })
}

export function syncToPlatform(productId: string) {
  return apiFetch<{
    status: string; synced?: Record<string, unknown>
    totals?: { errors?: number }; consoleUrl?: string
  }>('/admin/v1/platform/sync', { method: 'POST', body: JSON.stringify({ productId }) })
}

// --- Server CRUD ---

export function fetchServerConfig(name: string) {
  return apiFetch<ServerConfig>(`/admin/v1/servers/config/${encodeURIComponent(name)}`)
}

export function addServer(config: ServerConfig) {
  return apiFetch<{ status: string; name: string; toolCount: number }>('/admin/v1/servers/add', {
    method: 'POST',
    body: JSON.stringify(config),
  })
}

export function updateServer(name: string, config: Partial<ServerConfig>) {
  return apiFetch<{ status: string; name: string; toolCount: number }>(
    `/admin/v1/servers/update/${encodeURIComponent(name)}`,
    { method: 'PUT', body: JSON.stringify(config) },
  )
}

export function removeServer(name: string) {
  return apiFetch<{ status: string; name: string }>(
    `/admin/v1/servers/remove/${encodeURIComponent(name)}`,
    { method: 'DELETE' },
  )
}

// --- Agent CRUD ---

export function createAgent(data: { id: string; archetype?: string; product?: string; generateToken?: boolean }) {
  return apiFetch<{ status: string; agentId: string; token?: string }>('/admin/v1/agents', {
    method: 'POST',
    body: JSON.stringify(data),
  })
}

export function deleteAgent(id: string) {
  return apiFetch<{ status: string; agentId: string }>(
    `/admin/v1/agents/${encodeURIComponent(id)}`,
    { method: 'DELETE' },
  )
}

export function updateAgentServers(id: string, allowedServers: string[]) {
  return apiFetch<{ status: string; agentId: string; allowedServers: string[] }>(
    `/admin/v1/agents/${encodeURIComponent(id)}/servers`,
    { method: 'PUT', body: JSON.stringify({ allowedServers }) },
  )
}

export function updateAgentTools(id: string, tools: { blockedTools?: string[]; hiddenTools?: string[]; acknowledgedTools?: string[] }) {
  return apiFetch<{ status: string; agentId: string }>(
    `/admin/v1/agents/${encodeURIComponent(id)}/tools`,
    { method: 'PUT', body: JSON.stringify(tools) },
  )
}

export function updateAgentProduct(id: string, product: string) {
  return apiFetch<{ status: string; agentId: string }>(
    `/admin/v1/agents/${encodeURIComponent(id)}`,
    { method: 'PUT', body: JSON.stringify({ product }) },
  )
}

export function updateAgent(id: string, fields: { archetype?: string; allowedServers?: string[]; blockedTools?: string[]; hiddenTools?: string[]; allowedModelAccess?: ModelAccessEntry[] | null; defaultModel?: string; budget?: { dailyUsd: number; weeklyUsd: number; monthlyUsd: number; action: string }; monitoring?: AgentConfig['monitoring'] }) {
  return apiFetch<{ status: string; agentId: string }>(
    `/admin/v1/agents/${encodeURIComponent(id)}`,
    { method: 'PUT', body: JSON.stringify(fields) },
  )
}

export function rotateAgentToken(id: string) {
  return apiFetch<{ status: string; agentId: string; token: string }>(
    `/admin/v1/agents/${encodeURIComponent(id)}/rotate-token`,
    { method: 'POST' },
  )
}

// --- Rules CRUD ---

export function createRule(rule: RuleEntry) {
  return apiFetch<{ status: string; rule: RuleEntry; index: number }>('/admin/v1/rules', {
    method: 'POST',
    body: JSON.stringify(rule),
  })
}

export function deleteRule(index: number) {
  return apiFetch<{ status: string }>(`/admin/v1/rules/${index}`, { method: 'DELETE' })
}

export function setDefaultAction(action: 'allow' | 'block') {
  return apiFetch<{ status: string }>('/admin/v1/rules', {
    method: 'POST',
    body: JSON.stringify({ tool: '*', action }),
  })
}

// --- Phase 3A: Agent Governance Observability ---

export interface AgentCompliance {
  agent_id: string
  score: number
  band: 'HEALTHY' | 'DEGRADED' | 'AT_RISK' | 'CRITICAL'
  components: {
    tool_governance: number
    signal_safety: number
    ops_readiness: number
  }
  checks: Record<string, boolean>
  trend: Array<{ date: string; score: number; band: string }> | null
}

export function fetchAgentCompliance(agentId: string) {
  return apiFetch<AgentCompliance>(`/admin/v1/agents/${encodeURIComponent(agentId)}/compliance`)
}

export interface ToolProfileDimensions {
  name: string
  server: string
  category: string
  riskLevel: string
  riskTier: 'LOW' | 'SENSITIVE' | 'DESTRUCTIVE'
  blastRadius: 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
  reversible: boolean
  dataSensitivity: 'MINIMAL' | 'PII' | 'PHI'
  authorityRequirement: 'NONE' | 'CONDITIONAL' | 'ALWAYS'
}

export interface AgentRiskProfile {
  agent_id: string
  tools: ToolProfileDimensions[]
  summary: {
    byRisk: Record<string, number>
    byBlastRadius: Record<string, number>
    reversibleCount: number
    irreversibleCount: number
    byDataSensitivity: Record<string, number>
    byAuthority: Record<string, number>
  }
}

export function fetchAgentRiskProfile(agentId: string) {
  return apiFetch<AgentRiskProfile>(`/admin/v1/agents/${encodeURIComponent(agentId)}/risk-profile`)
}

export interface CoverageDetail {
  name: string
  server: string
  riskLevel: string
  riskTier?: string
  dataSensitivity?: string
  governed: boolean
  route?: string
}

export interface AgentCoverage {
  agent_id: string
  total_accessible: number
  governed_count: number
  ungoverned_count: number
  coverage_pct: number
  critical_total: number
  critical_governed: number
  critical_coverage_pct: number
  estimated_improvement: number
  high_risk_ungoverned: CoverageDetail[] | null
  called_ungoverned: string[] | null
  governed: CoverageDetail[] | null
  ungoverned: CoverageDetail[] | null
}

export function fetchAgentCoverage(agentId: string) {
  return apiFetch<AgentCoverage>(`/admin/v1/agents/${encodeURIComponent(agentId)}/coverage`)
}

export interface DriftDimension {
  name: 'tool_distribution' | 'outcome' | 'volume' | 'sequence' | 'risk_profile'
  score: number
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  current: number
  baseline: number
}

export interface ToolDrift {
  tool: string
  composite: number
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  stage: 'building' | 'shadow' | 'active'
  sample_count: number
  dimensions: DriftDimension[]
}

export interface TopMover {
  tool: string
  delta: number // positive = increased, negative = decreased
}

export interface AgentDrift {
  agent_id: string
  composite: number
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  triggering_type: string
  stage: string
  dimensions: DriftDimension[]
  top_movers: TopMover[] | null
  per_tool: ToolDrift[] | null
  tool_count: number
  active_count: number
  shadow_count: number
  building_count: number
}

export function fetchAgentDrift(agentId: string) {
  return apiFetch<AgentDrift>(`/admin/v1/agents/${encodeURIComponent(agentId)}/drift`)
}

// --- Phase 1: Advanced Observability Types ---

export interface ErrorPattern {
  failingTool: string
  errorRate: number
  correlatedWith: string
  correlation: number
  suggestion: string
}

export interface AgentErrorCorrelations {
  agent_id: string
  patterns: ErrorPattern[]
}

export function fetchAgentErrorCorrelations(agentId: string) {
  return apiFetch<AgentErrorCorrelations>(`/admin/v1/agents/${encodeURIComponent(agentId)}/error-correlations`)
}

export interface DataFlow {
  dataType: string
  entryTool: string
  exitTools: string[]
  occurrences: number
  risk: string
}

export interface AgentDataFlows {
  agent_id: string
  flows: DataFlow[]
}

export function fetchAgentDataFlows(agentId: string) {
  return apiFetch<AgentDataFlows>(`/admin/v1/agents/${encodeURIComponent(agentId)}/data-flows`)
}

export interface WorkflowPattern {
  steps: string[]
  count: number
  frequency: number
  avgMs: number
}

export interface AgentWorkflows {
  agent_id: string
  observed: WorkflowPattern[]
  expected: string[][]
}

export function fetchAgentWorkflows(agentId: string) {
  return apiFetch<AgentWorkflows>(`/admin/v1/agents/${encodeURIComponent(agentId)}/workflows`)
}

export interface Alert {
  id: string
  type: string // rate_spike, new_tool, new_arg_pattern, off_hours, error_spike, signal_spike
  severity: string // info, warning, critical
  agentId: string
  tool: string
  message: string
  current?: number
  baseline?: number
  deviation?: number
  timestamp: string
}

export interface AlertsResponse {
  alerts: Alert[]
}

export function fetchRecentAlerts(agentId?: string) {
  const params = agentId ? `?agent=${encodeURIComponent(agentId)}` : ''
  return apiFetch<AlertsResponse>(`/admin/v1/alerts/recent${params}`)
}

export interface DecisionQuality {
  agent_id: string
  stage: string // "building" | "active"
  total_decisions: number
  accuracy: number
  false_positive_rate: number
  false_negative_rate: number
  friction_score: number
  true_positive: number
  true_negative: number
  false_positive: number
  false_negative: number
  total_blocks: number
  retried_blocks: number
}

export function fetchDecisionQuality(agentId: string) {
  return apiFetch<DecisionQuality>(`/admin/v1/agents/${encodeURIComponent(agentId)}/decision-quality`)
}

export interface CategoryStats {
  total: number
  success: number
  successRate: number
  grade: string // "strong" | "moderate" | "weak" | "building" | "untested"
}

export interface CapabilityProfile {
  agent_id: string
  stage: string // "building" | "active"
  total_calls: number
  proficiency: number
  by_category: Record<string, CategoryStats>
  by_risk_level: Record<string, CategoryStats>
}

export function fetchCapabilityProfile(agentId: string) {
  return apiFetch<CapabilityProfile>(`/admin/v1/agents/${encodeURIComponent(agentId)}/capability`)
}

// --- C5: Argument Diff ---

export interface ArgumentChange {
  before: unknown
  after: unknown
}

export interface CallDiff {
  tool: string
  agent: string
  diff: {
    added?: Record<string, unknown>
    removed?: Record<string, unknown>
    changed?: Record<string, ArgumentChange>
  } | null
  note?: string
}

export function fetchCallDiff(agentId: string, tool: string) {
  return apiFetch<CallDiff>(`/admin/v1/calls/_/diff?agentId=${encodeURIComponent(agentId)}&tool=${encodeURIComponent(tool)}`)
}

// --- Phase 2: Safety Rails ---

export interface RailStatusItem {
  name: string
  enabled: boolean
  mode: 'observe' | 'block'
  current: number
  limit: number
  breaches: number
  lastBreach: string | null
  status: 'ok' | 'idle' | 'warning' | 'triggered'
}

export interface SafetyRailsResponse {
  agent_id: string
  rails: RailStatusItem[]
}

export function fetchSafetyRails(agentId: string) {
  return apiFetch<SafetyRailsResponse>(`/admin/v1/agents/${encodeURIComponent(agentId)}/safety-rails`)
}

// --- C4: All Data Flows (system-wide for Insights) ---

export function fetchAllDataFlows() {
  return apiFetch<{ flows: DataFlow[] }>('/admin/v1/data-flows')
}

// --- Phase 3: Governance Evals ---

// E3: Tool Reliability
export interface ToolReliabilityRow {
  tool: string
  totalCalls: number
  globalFailRate: number
  verdict: string // "healthy" | "tool_issue" | "agent_issue"
  outlierAgent?: string
  outlierRate?: number
}
export interface ToolReliabilityResult {
  server: string
  tools: ToolReliabilityRow[]
  allHealthy: boolean
  stage: string
}
export function fetchToolReliability(serverName: string) {
  return apiFetch<ToolReliabilityResult>(`/admin/v1/tool-reliability/${encodeURIComponent(serverName)}`)
}

// E4: Policy Effectiveness
export interface RuleStat {
  index: number
  tool: string
  action: string
  hitCount: number
  lastMatchedAt: string | null
  frictionScore: number
  approvalRate: number
  status: string // "ACTIVE" | "DEAD" | "HIGH_FRICTION"
}
export interface RuleStatsSummary {
  totalRules: number
  activeRules: number
  deadRules: number
  highFriction: number
  governanceROI: number
}
export interface RuleStatsResult {
  rules: RuleStat[]
  summary: RuleStatsSummary
}
export function fetchRuleStats(from?: string) {
  const params = from ? `?from=${from}` : ''
  return apiFetch<RuleStatsResult>(`/admin/v1/stats/rules${params}`)
}

// E5: Comparative Agent Eval
export interface AgentRanking {
  agentId: string
  archetype: string
  governanceScore: number
  capabilityScore: number
  driftScore: number
  overallScore: number
  rank: number
  stage: string
}
export interface AgentRankingsResult {
  rankings: AgentRanking[]
  count: number
}
export function fetchAgentRankings() {
  return apiFetch<AgentRankingsResult>('/admin/v1/agents/rankings')
}

// --- Phase 4: Cross-Entity Features ---

// C6: Schema Change Detection
export interface SchemaChange {
  serverName: string
  toolName: string
  changeType: 'ADDED' | 'REMOVED' | 'CHANGED'
  details?: string
  timestamp: string
  impact: number // 0=cosmetic, 1=minor, 2=breaking
}

// D1: Cross-Agent Correlation
export interface CorrelationEvent {
  serverName: string
  triggerAgent: string
  affectedAgent: string
  triggerSpike: number
  affectedError: number
  timestamp: string
  confidence: number
}

export function fetchSchemaChanges(serverName: string) {
  return apiFetch<{ changes: SchemaChange[] }>(`/admin/v1/servers/schema-changes/${encodeURIComponent(serverName)}`)
}

// Insights: Decision Quality Summary
export interface DecisionQualitySummary {
  total_decisions: number
  accuracy: number
  false_positive_rate: number
  false_negative_rate: number
  friction_score: number
  stage: string
  per_agent: Array<{ agent_id: string; accuracy: number; total: number }>
}

export function fetchServerCorrelations(serverName: string) {
  return apiFetch<{ events: CorrelationEvent[] }>(`/admin/v1/servers/correlations/${encodeURIComponent(serverName)}`)
}

export function fetchDecisionQualitySummary() {
  return apiFetch<DecisionQualitySummary>('/admin/v1/evals/decision-quality-summary')
}

// --- Server Resources and Prompts ---

export interface McpResource {
  uri: string
  name: string
  title?: string
  description?: string
  mimeType?: string
  size?: number
}

export interface McpPrompt {
  name: string
  title?: string
  description?: string
  arguments?: Array<{ name: string; title?: string; description?: string; required?: boolean }>
}

export function fetchServerResources(name: string) {
  return apiFetch<{ resources: McpResource[] }>(`/admin/v1/servers/resources/${encodeURIComponent(name)}`)
}

export function fetchServerPrompts(name: string) {
  return apiFetch<{ prompts: McpPrompt[] }>(`/admin/v1/servers/prompts/${encodeURIComponent(name)}`)
}
