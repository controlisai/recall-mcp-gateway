export interface SignalEntry {
  name: string
  category: string
  severity: string
  message: string
}

export interface Entry {
  timestamp: string
  requestId: string
  agentId: string
  userId?: string
  actingFor?: string
  delegationDepth?: number
  orgId?: string
  tool: string
  server: string
  decision: string
  decisionReason?: string
  matchedRule?: string
  matchedRuleIndex: number
  matchedRuleAction?: string
  latencyMs: number
  arguments?: Record<string, unknown>
  result_preview?: string
  isError?: boolean
  errorMessage?: string
  errorCategory?: string
  mode: string
  costPerCall?: number
  engineDecisionId?: string
  signals?: SignalEntry[]
  identitySource?: string
  protocolEra?: string
  archetype?: string
  traceId?: string
  hash?: string
  consentPhase?: string
  callType?: string    // "tool" (default) or "model"
  outcomeStatus?: string // SUCCESS | FAILURE | ERROR | ""
  // Framework metadata — agent client identity (provider is in the 'provider' field)
  frameworkType?: string    // "claude-code", "n8n", "langchain", "unknown"
  sessionId?: string        // Layered session identity for grouping (Claude Code session → JWT userId → agentId fallback)
  contextId?: string        // Conversation turn / execution context ID
  groupingType?: string     // "conversation_turn", "dag_node", "agent_input", etc.
  isSystemCall?: boolean    // true for system prompts, false for user messages
  retrySequence?: number    // Sequence number for multi-round trips (MRTP)
  // Phase 1: LLM-specific fields
  model?: string            // Model name (e.g., "gpt-4", "claude-3-sonnet")
  outboundModel?: string    // Actual model used if downgraded
  provider?: string         // Provider name (e.g., "openai", "anthropic")
  inputTokens?: number      // Prompt tokens
  outputTokens?: number     // Completion tokens
  cachedTokens?: number     // Cached tokens
  cost?: number             // Cost in USD
  promptPreview?: string    // Redacted prompt preview
  responsePreview?: string  // Redacted response preview
  billingMode?: string      // "api-key", "subscription-passthrough", etc.
}

export interface PaginationCursor {
  timestamp: string
  source?: string
  totalOffset?: number
  sources?: Record<string, number>
}

export interface ConsolidatedResult {
  entries: Entry[]
  nextCursor?: PaginationCursor
  total: number
}

export interface ConnectionEvent {
  type: string
  timestamp: string
  details?: string
}

export interface Server {
  name: string
  description?: string
  status: string
  tool_count: number
  circuit_state: string
  reconnect_count: number
  server_era?: string
  last_reconnect_at?: string
  meanLatencyMs?: number
  errorRate?: number
  healthStatus?: string
  sampleCount?: number
  auth_type?: string
  insecure_skip_verify?: boolean
  has_ca_cert?: boolean
  transport?: string
  // Server identity fields (reported by upstream MCP server at connection time)
  server_self_name?: string
  server_version?: string
  server_title?: string
  server_description?: string
  server_website_url?: string
  server_instructions?: string
  protocol_version?: string
  // Capability flags
  supports_resources?: boolean
  supports_prompts?: boolean
  supports_logging?: boolean
  supports_elicitation?: boolean
  supports_completions?: boolean
  // Resource/prompt counts
  resource_count?: number
  prompt_count?: number
  events?: ConnectionEvent[]
}

export interface ToolProfile {
  name: string
  server: string
  category: string
  description?: string
  riskLevel?: string
  riskReasons?: string[]
  inputRisk?: string
  errorRate?: number
  // Governance dimensions (Phase 3A)
  riskTier?: 'LOW' | 'SENSITIVE' | 'DESTRUCTIVE'
  blastRadius?: 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
  reversible?: boolean
  dataSensitivity?: 'MINIMAL' | 'PII' | 'PHI'
  authorityRequirement?: 'NONE' | 'CONDITIONAL' | 'ALWAYS'
}

export interface ToolAnnotation {
  readOnlyHint?: boolean
  destructiveHint?: boolean
  idempotentHint?: boolean
  openWorldHint?: boolean
  title?: string
  description?: string
}

export interface InitMessage {
  type: 'init'
  version: string
  servers: Server[]
  tools: ToolProfile[]
  toolAnnotations: Record<string, ToolAnnotation>
  toolProfiles?: Record<string, string[]>
  recent: Entry[]
  user: string
  defaultAction?: string
  authMode?: string
  tracingEnabled: boolean
  tracingEndpoint?: string
  metricsEnabled: boolean
  approvalSecretConfigured: boolean
  slackSecretConfigured: boolean
  allowedOrigins?: string[]
  approvalTtl?: string
  approvalStorage?: string
  clusterMode: boolean
  dashboardAuth?: boolean
  authIssuer?: string
  authAudience?: string
  authJwksUrl?: string
  maxDelegationDepth?: number
}

export interface EntryMessage {
  type: 'entry'
  entry: Entry
}

export type SSEMessage = InitMessage | EntryMessage

// KnownProviders identifies which LLM API was called (the model backend).
// Keep in sync with internal/audit/entry.go KnownProviders.
export const KnownProviders = [
  { value: 'openai', label: 'OpenAI' },
  { value: 'anthropic', label: 'Anthropic' },
  { value: 'ollama', label: 'Ollama' },
] as const

// KnownFrameworks identifies which agent client/orchestrator made the call (the caller).
// Keep in sync with internal/audit/entry.go KnownFrameworks.
export const KnownFrameworks = [
  { value: 'claude-code', label: 'Claude Code' },
  { value: 'n8n', label: 'n8n' },
  { value: 'langchain', label: 'LangChain' },
  { value: 'unknown', label: 'Unknown' },
] as const

/** Sidebar page routing */
export type PageId = 'activity' | 'insights' | 'servers' | 'models' | 'agents' | 'rules' | 'settings' | 'docs'
