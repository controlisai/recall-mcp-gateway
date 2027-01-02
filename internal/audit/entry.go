package audit

import "time"

// Entry represents a single audited tool or model call.
type Entry struct {
	Timestamp      time.Time      `json:"timestamp"`
	RequestID      string         `json:"requestId"`
	AgentID        string         `json:"agentId"`
	UserID          string         `json:"userId,omitempty"`         // human user identity from JWT sub (empty for M2M/anonymous)
	ActingFor       string         `json:"actingFor,omitempty"`      // delegation: who the agent is acting for (JWT act.sub)
	DelegationDepth int            `json:"delegationDepth,omitempty"` // delegation chain depth (0 = direct, 1+ = delegated)
	OrgID           string         `json:"orgId,omitempty"`
	Tool           string         `json:"tool"`
	Server         string         `json:"server"`
	Decision       string         `json:"decision"`
	DecisionReason string         `json:"decisionReason,omitempty"`
	MatchedRule       string         `json:"matchedRule,omitempty"`       // tool pattern of the matched rule
	MatchedRuleIndex  int            `json:"matchedRuleIndex"`            // index of matched rule (-1 = no match)
	MatchedRuleAction string         `json:"matchedRuleAction,omitempty"` // action of the matched rule
	LatencyMs      int64          `json:"latencyMs"`
	Arguments      map[string]any `json:"arguments,omitempty"`
	ResultPreview  string         `json:"result_preview,omitempty"`
	IsError        bool           `json:"isError,omitempty"`
	ErrorMessage   string         `json:"errorMessage,omitempty"`
	ErrorCategory  string         `json:"errorCategory,omitempty"` // session_error, auth_error, timeout, network, circuit_open, application_error
	Mode              string         `json:"mode"` // passthrough, rule, engine
	CostPerCall       float64        `json:"costPerCall,omitempty"`
	EngineDecisionID  string         `json:"engineDecisionId,omitempty"` // links to platform audit
	Signals           []SignalEntry  `json:"signals,omitempty"`
	IdentitySource    string         `json:"identitySource,omitempty"`    // bearer-token, meta-client-info, initialize-session, anonymous
	ProtocolEra       string         `json:"protocolEra,omitempty"`       // modern, legacy
	Archetype         string         `json:"archetype,omitempty"`         // autonomous, user_embedded, delegated
	TraceID           string         `json:"traceId,omitempty"`           // W3C trace ID from OTel context (links audit to distributed traces)
	Hash              string         `json:"hash,omitempty"`              // SHA-256 chain hash for tamper detection
	PrevHash          string         `json:"prevHash,omitempty"`          // previous entry's hash (Phase 2: enables independent chain verification in exports)
	ConsentPhase      string         `json:"consentPhase,omitempty"`      // requested (elicitation sent), granted (user accepted), denied (user declined)
	CallType          string         `json:"callType,omitempty"`          // "tool" (default), "model" — distinguishes MCP tool calls from LLM model calls
	OutcomeStatus     string         `json:"outcomeStatus,omitempty"`     // SUCCESS, FAILURE, ERROR, or "" (not applicable — blocked/deferred calls)

	// Framework metadata — agent client identity (not provider, which is in the Provider field)
	FrameworkType string `json:"frameworkType,omitempty"` // "claude-code", "n8n", "langchain", "unknown"
	SessionID     string `json:"sessionId,omitempty"`     // layered session identity for feed grouping
	ContextID     string `json:"contextId,omitempty"`     // grouping key: system hash, turn ID, DAG node, agent step
	GroupingType  string `json:"groupingType,omitempty"`  // "conversation_turn", "dag_node", "agent_step"
	IsSystemCall  bool   `json:"isSystemCall,omitempty"`  // true for internal retries, cache checks, background ops
	RetrySequence int    `json:"retrySequence,omitempty"` // 0=first, 1+=retry, -1=not applicable

	// LLM-specific fields (populated for CallType="model")
	Model              string `json:"model,omitempty"`              // requested model name
	OutboundModel      string `json:"outboundModel,omitempty"`      // mapped/deployment model (if different)
	Provider           string `json:"provider,omitempty"`           // "anthropic", "openai", "ollama" (for LLM calls)
	InputTokens        int    `json:"inputTokens,omitempty"`
	OutputTokens       int    `json:"outputTokens,omitempty"`
	CachedTokens       *int   `json:"cachedTokens,omitempty"`       // nil if unsupported
	Cost               float64 `json:"cost,omitempty"`              // computed cost for this call
	PromptPreview      string `json:"promptPreview,omitempty"`      // first 200 chars of last user message
	ResponsePreview    string `json:"responsePreview,omitempty"`    // first 200 chars of response
	BillingMode        string `json:"billingMode,omitempty"`        // "subscription-passthrough", "api-key"
}

// LabeledValue is a value with its display label, used for providers and frameworks.
type LabeledValue struct {
	Value string
	Label string
}

// KnownProviders is the canonical list of LLM provider identities.
// These identify which model API was called (the LLM backend).
var KnownProviders = []LabeledValue{
	{"openai", "OpenAI"},
	{"anthropic", "Anthropic"},
	{"ollama", "Ollama"},
}

// KnownFrameworks is the canonical list of agent framework/client identities.
// These identify which tool/orchestrator made the call (the caller).
var KnownFrameworks = []LabeledValue{
	{"claude-code", "Claude Code"},
	{"n8n", "n8n"},
	{"langchain", "LangChain"},
	{"unknown", "Unknown"},
}

// KnownProviderSet is a precomputed set of valid provider values for O(1) validation.
var KnownProviderSet = func() map[string]bool {
	m := make(map[string]bool, len(KnownProviders))
	for _, p := range KnownProviders {
		m[p.Value] = true
	}
	return m
}()

// KnownFrameworkSet is a precomputed set of valid framework values for O(1) validation.
var KnownFrameworkSet = func() map[string]bool {
	m := make(map[string]bool, len(KnownFrameworks))
	for _, f := range KnownFrameworks {
		m[f.Value] = true
	}
	return m
}()

// SignalEntry is a signal attached to an audit entry.
type SignalEntry struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}
