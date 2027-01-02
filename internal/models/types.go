// Package models implements the OpenAI-compatible model proxy.
// It provides a /v1/chat/completions endpoint that translates requests
// to multiple LLM provider formats, with cost tracking and audit logging.
package models

import (
	"encoding/json"
	"time"
)

// ChatCompletionRequest is the inbound request from agents (OpenAI format).
type ChatCompletionRequest struct {
	Model            string          `json:"model"`
	Messages         []ChatMessage   `json:"messages"`
	Stream           bool            `json:"stream,omitempty"`
	Temperature      *float64        `json:"temperature,omitempty"`
	TopP             *float64        `json:"top_p,omitempty"`
	MaxTokens             *int            `json:"max_tokens,omitempty"`
	MaxCompletionTokens   *int            `json:"max_completion_tokens,omitempty"`
	Stop             json.RawMessage `json:"stop,omitempty"`          // string or []string
	Tools            json.RawMessage `json:"tools,omitempty"`         // pass through to provider
	ToolChoice       json.RawMessage `json:"tool_choice,omitempty"`   // pass through to provider
	ResponseFormat   json.RawMessage `json:"response_format,omitempty"`
	N                *int            `json:"n,omitempty"`
	Seed             *int            `json:"seed,omitempty"`
	User             string          `json:"user,omitempty"`
	FrequencyPenalty *float64        `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64        `json:"presence_penalty,omitempty"`
	StreamOptions    json.RawMessage `json:"stream_options,omitempty"`
	Extra            map[string]any  `json:"-"` // provider-level request overrides, merged into outbound JSON
}

// MarshalJSON produces the JSON body with Extra fields merged at the top level.
// Extra values override struct fields with the same JSON key (provider wins over client).
func (r ChatCompletionRequest) MarshalJSON() ([]byte, error) {
	type Alias ChatCompletionRequest
	base, err := json.Marshal(Alias(r))
	if err != nil {
		return nil, err
	}
	if len(r.Extra) == 0 {
		return base, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	// Protect structural fields from override — model and messages are set by the handler
	protected := map[string]bool{"model": true, "messages": true, "stream": true}
	for k, v := range r.Extra {
		if protected[k] {
			continue
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			continue
		}
		m[k] = encoded
	}
	return json.Marshal(m)
}

// ChatMessage is a single message in the conversation.
type ChatMessage struct {
	Role       string          `json:"role"`                   // system, user, assistant, tool
	Content    json.RawMessage `json:"content"`                // string or []ContentPart
	Name       string          `json:"name,omitempty"`
	ToolCalls  json.RawMessage `json:"tool_calls,omitempty"`   // assistant role
	ToolCallID string          `json:"tool_call_id,omitempty"` // tool role
}

// ContentString returns the content as a plain string.
// If content is a string, it returns it directly.
// If content is an array of parts, it concatenates text parts.
func (m *ChatMessage) ContentString() string {
	if len(m.Content) == 0 {
		return ""
	}
	// Try string first
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return s
	}
	// Try array of content parts
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(m.Content, &parts) == nil {
		var result string
		for _, p := range parts {
			if p.Type == "text" {
				result += p.Text
			}
		}
		return result
	}
	return ""
}

// ChatCompletionResponse is the outbound response to agents (OpenAI format).
type ChatCompletionResponse struct {
	ID                string   `json:"id"`
	Object            string   `json:"object"` // "chat.completion"
	Created           int64    `json:"created"`
	Model             string   `json:"model"`
	Choices           []Choice `json:"choices"`
	Usage             *Usage   `json:"usage,omitempty"`
	SystemFingerprint string   `json:"system_fingerprint,omitempty"`
}

// Choice is a single completion choice.
type Choice struct {
	Index        int             `json:"index"`
	Message      ChatMessage     `json:"message"`
	FinishReason string          `json:"finish_reason"`
	Logprobs     json.RawMessage `json:"logprobs,omitempty"`
}

// Usage holds token counts from the provider response.
// PromptTokensDetails holds nested token details from OpenAI's response.
type PromptTokensDetails struct {
	CachedTokens int `json:"cached_tokens"`
}

// Usage holds token counts from a model call. After parsing, PromptTokens is ALWAYS
// normalized to mean "new, non-cached input tokens" (billable at input rate).
// CachedTokens is ALWAYS the cached portion (billable at reduced cache rate).
// Normalization happens at the provider adapter boundary — see NormalizeForCost().
type Usage struct {
	PromptTokens        int                   `json:"prompt_tokens"`
	CompletionTokens    int                   `json:"completion_tokens"`
	TotalTokens         int                   `json:"total_tokens"`
	CachedTokens        int                   `json:"cached_tokens,omitempty"`
	PromptTokensDetails *PromptTokensDetails  `json:"prompt_tokens_details,omitempty"`
}

// NormalizeForCost ensures PromptTokens means "new non-cached input" and CachedTokens
// is populated, regardless of which provider returned the data.
//
// - Anthropic: input_tokens is already non-cached, cache_read_input_tokens is separate → no-op
// - OpenAI: prompt_tokens includes cached, prompt_tokens_details.cached_tokens is the cache count
//   → subtract cached from prompt, populate CachedTokens
//
// Call this after JSON unmarshal, before cost calculation or DB storage.
func (u *Usage) NormalizeForCost() {
	if u == nil {
		return
	}
	// Extract cached tokens from OpenAI's nested details if present and CachedTokens not already set
	if u.PromptTokensDetails != nil && u.PromptTokensDetails.CachedTokens > 0 && u.CachedTokens == 0 {
		u.CachedTokens = u.PromptTokensDetails.CachedTokens
		// OpenAI's prompt_tokens includes cached — subtract to get new input only
		u.PromptTokens = u.PromptTokens - u.CachedTokens
		if u.PromptTokens < 0 {
			u.PromptTokens = 0
		}
	}
}

// ChatCompletionChunk is a single streaming chunk (SSE data).
type ChatCompletionChunk struct {
	ID                string        `json:"id"`
	Object            string        `json:"object"` // "chat.completion.chunk"
	Created           int64         `json:"created"`
	Model             string        `json:"model"`
	Choices           []ChunkChoice `json:"choices"`
	Usage             *Usage        `json:"usage,omitempty"` // only in final chunk
	SystemFingerprint string        `json:"system_fingerprint,omitempty"`
}

// ChunkChoice is a single choice within a streaming chunk.
type ChunkChoice struct {
	Index        int             `json:"index"`
	Delta        ChatMessage     `json:"delta"`
	FinishReason *string         `json:"finish_reason"` // pointer: null until final chunk
	Logprobs     json.RawMessage `json:"logprobs,omitempty"`
}

// ModelUsageRecord is a per-call usage entry stored in the model_usage table.
type ModelUsageRecord struct {
	ID               int64     `json:"id"`
	Timestamp        time.Time `json:"timestamp"`
	RequestID        string    `json:"request_id"`
	AgentID          string    `json:"agent_id"`
	Provider         string    `json:"provider"`
	Model            string    `json:"model"`
	RequestedModel   string    `json:"requested_model"`
	OutboundModel    string    `json:"outbound_model,omitempty"` // deployment name when mapped, empty if same as model
	InputTokens      int       `json:"input_tokens"`
	OutputTokens     int       `json:"output_tokens"`
	CachedTokens     int       `json:"cached_tokens"`
	EstimatedCostUSD float64   `json:"estimated_cost_usd"`
	LatencyMs        int       `json:"latency_ms"`
	Streaming        bool      `json:"streaming"`
	Status           string    `json:"status"` // success, error, blocked, rate_limited
	ErrorMessage     string    `json:"error_message,omitempty"`
	BillingMode      string    `json:"billing_mode,omitempty"` // "api-key" or "subscription-passthrough"
	TeamID           string    `json:"team_id,omitempty"`      // Phase 2: agent's team assignment
}

// ModelPricing holds per-model pricing information.
type ModelPricing struct {
	Model            string    `json:"model"`
	ProviderType     string    `json:"provider_type"`
	InputPerMillion  float64   `json:"input_per_million"`
	OutputPerMillion float64   `json:"output_per_million"`
	CachedPerMillion float64   `json:"cached_per_million"`
	Source           string    `json:"source"` // "builtin" or "custom"
	UpdatedAt        time.Time `json:"updated_at"`
}

// UsageSummary holds aggregated usage statistics.
type UsageSummary struct {
	TotalCalls        int                              `json:"total_calls"`
	TotalInputTokens  int64                            `json:"total_input_tokens"`
	TotalOutputTokens int64                            `json:"total_output_tokens"`
	TotalCachedTokens int64                            `json:"total_cached_tokens"`
	TotalCostUSD      float64                          `json:"total_cost_usd"`
	TotalErrors       int                              `json:"total_errors"`
	AvgLatencyMs      float64                          `json:"avg_latency_ms"`
	ByStatus          map[string]int                   `json:"by_status,omitempty"`
	ByAgent           map[string]*AgentUsageSummary    `json:"by_agent,omitempty"`
	ByModel           map[string]*ModelUsageSummary    `json:"by_model,omitempty"`
	ByProvider        map[string]*ProviderUsageSummary `json:"by_provider,omitempty"`
}

// AgentUsageSummary is usage aggregated per agent.
type AgentUsageSummary struct {
	Calls        int     `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CachedTokens int64   `json:"cached_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	Errors       int     `json:"errors"`
}

// ModelUsageSummary is usage aggregated per model.
type ModelUsageSummary struct {
	Calls        int     `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CachedTokens int64   `json:"cached_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	Errors       int     `json:"errors"`
}

// ProviderUsageSummary is usage aggregated per provider.
type ProviderUsageSummary struct {
	Calls        int     `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
}

// FallbackEntry defines a fallback provider and model for an alias.
type FallbackEntry struct {
	Provider string `json:"provider" yaml:"provider"`
	Model    string `json:"model" yaml:"model"`
}

// ModelAlias maps a virtual model name to a specific provider and model.
type ModelAlias struct {
	Alias            string          `json:"alias" yaml:"alias"`
	Provider         string          `json:"provider" yaml:"provider"`
	Model            string          `json:"model" yaml:"model"`
	FallbackProvider string          `json:"fallback_provider,omitempty" yaml:"fallback_provider"`
	FallbackModel    string          `json:"fallback_model,omitempty" yaml:"fallback_model"`
	Fallbacks        []FallbackEntry `json:"fallbacks,omitempty" yaml:"fallbacks"`
	Enabled          bool            `json:"enabled" yaml:"enabled"`
	UpdatedAt        time.Time       `json:"updated_at" yaml:"-"`
}

// UsageFilter holds optional filters for usage summary queries.
type UsageFilter struct {
	From        string // RFC3339 timestamp
	AgentID     string // filter by agent (empty = all)
	Provider    string // filter by provider (empty = all)
	BillingMode string // filter by billing mode: "api-key", "subscription-passthrough" (empty = all)
}

// UsageTrendPoint is a single data point in a usage trend (one per day).
type UsageTrendPoint struct {
	Date         string  `json:"date"`          // YYYY-MM-DD
	Calls        int     `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
}
