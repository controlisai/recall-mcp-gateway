package models

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const defaultAnthropicUpstream = "https://api.anthropic.com"

// AnthropicPassthroughDeps holds dependencies for the Anthropic passthrough handler.
type AnthropicPassthroughDeps struct {
	Registry       *Registry
	Sessions       SessionStore
	AgentResolver  AgentResolver
	AgentLookup    AgentLookup
	BudgetChecker  *BudgetChecker
	CredentialPool *CredentialPool
	CircuitManager *ProviderCircuitManager
	CostCalculator *CostCalculator
	UsageStore     UsageRecorder
	Scanner        ContentScanner
	Rules          RuleEvaluator
	OnModelCall    EventCallback
	AuthEnforced   func() bool
}

// AnthropicPassthroughHandler returns an http.Handler for POST /v1/messages.
// It proxies Anthropic-native requests to upstream, applying governance without transforming the payload.
func AnthropicPassthroughHandler(deps AnthropicPassthroughDeps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"type":"error","error":{"type":"invalid_request_error","message":"method not allowed"}}`, http.StatusMethodNotAllowed)
			return
		}

		start := time.Now()
		requestID := fmt.Sprintf("msg-%d", start.UnixNano())

		// 1. Read raw body (preserve for passthrough)
		body, err := io.ReadAll(io.LimitReader(r.Body, 10*1024*1024)) // 10MB limit
		if err != nil {
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "failed to read request body")
			return
		}

		// 2. Determine auth mode
		agentID, identitySource, isPassthrough := resolveAnthropicAuth(r, deps)

		// If auth enforced and no identity resolved
		if agentID == "anonymous" && deps.AuthEnforced != nil && deps.AuthEnforced() && !isPassthrough {
			anthropicError(w, http.StatusUnauthorized, "authentication_error", "authentication required — provide agent token or sign in")
			return
		}

		// 3. Lightweight body inspection (extract model + stream flag, preserve raw body)
		var inspect struct {
			Model    string            `json:"model"`
			Stream   bool              `json:"stream"`
			Messages []json.RawMessage `json:"messages"`
		}
		if err := json.Unmarshal(body, &inspect); err != nil {
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON in request body")
			return
		}
		if inspect.Model == "" {
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
			return
		}

		// 4. Session tracking — cache session→agent for both modes
		sessionID := r.Header.Get("X-Claude-Code-Session-Id")
		if sessionID != "" && deps.Sessions != nil && agentID != "" && agentID != "anonymous" && agentID != "passthrough" {
			deps.Sessions.Set(sessionID, agentID)
		}

		// 5. Budget check (Mode 1 only — gateway pays)
		if !isPassthrough && deps.BudgetChecker != nil && deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil && ac.Budget != nil {
				budget := ac.Budget
				if budget.DailyUSD > 0 || budget.MonthlyUSD > 0 {
					spend, err := deps.BudgetChecker.GetSpend(agentID)
					if err == nil && spend != nil {
						exceeded := false
						if budget.DailyUSD > 0 && spend.DailyUSD >= budget.DailyUSD {
							exceeded = true
						} else if budget.MonthlyUSD > 0 && spend.MonthlyUSD >= budget.MonthlyUSD {
							exceeded = true
						}
						if exceeded {
							code := http.StatusTooManyRequests
							if budget.Action == "block" {
								code = http.StatusForbidden
							}
							emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "budget_exceeded", "", identitySource, start, nil)
							anthropicError(w, code, "rate_limit_error", "agent budget exceeded")
							return
						}
					}
				}
			}
		}

		// 6. Agent model access check (both modes — admin controls which models agents can use)
		if deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil {
				if !ac.HasModelAccess("anthropic", inspect.Model) {
					emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "blocked", "model not allowed for agent", identitySource, start, nil)
					anthropicError(w, http.StatusForbidden, "permission_error", "model not allowed for agent")
					return
				}
			}
		}

		// 7. Governance rules (both modes)
		if deps.Rules != nil {
			providerName := "anthropic"
			decision := deps.Rules.EvaluateModel(agentID, inspect.Model, providerName, "")
			if decision.Action == "block" {
				emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "blocked", decision.Reason, identitySource, start, nil)
				anthropicError(w, http.StatusForbidden, "permission_error", fmt.Sprintf("blocked: %s", decision.Reason))
				return
			}
			if decision.Action == "rate_limited" {
				emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "rate_limited", decision.Reason, identitySource, start, nil)
				anthropicError(w, http.StatusTooManyRequests, "rate_limit_error", fmt.Sprintf("rate limited: %s", decision.Reason))
				return
			}
		}

		// 8. PII scan on messages (both modes)
		var signals []SignalEntry
		if deps.Scanner != nil {
			for _, rawMsg := range inspect.Messages {
				text := extractAnthropicMessageText(rawMsg)
				if text != "" {
					signals = append(signals, deps.Scanner.ScanText(text)...)
				}
			}
		}

		// 9. Build upstream request
		upstreamURL := resolveAnthropicUpstream(deps.Registry)
		upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL+"/v1/messages", strings.NewReader(string(body)))
		if err != nil {
			anthropicError(w, http.StatusInternalServerError, "api_error", "failed to create upstream request")
			return
		}

		// Forward content-type
		upstreamReq.Header.Set("Content-Type", "application/json")

		// Forward anthropic-* headers unchanged
		for name, values := range r.Header {
			lname := strings.ToLower(name)
			if strings.HasPrefix(lname, "anthropic-") {
				for _, v := range values {
					upstreamReq.Header.Add(name, v)
				}
			}
		}

		// Auth: Mode 1 → inject gateway API key; Mode 2 → forward developer's auth
		if isPassthrough {
			// Forward Authorization header unchanged (subscription token)
			if auth := r.Header.Get("Authorization"); auth != "" {
				upstreamReq.Header.Set("Authorization", auth)
			}
			if apiKey := r.Header.Get("X-Api-Key"); apiKey != "" {
				upstreamReq.Header.Set("X-Api-Key", apiKey)
			}
		} else {
			// Inject gateway's Anthropic API key
			apiKey := resolveAnthropicAPIKey(deps, inspect.Model)
			if apiKey == "" {
				anthropicError(w, http.StatusBadGateway, "api_error", "no Anthropic API key configured — add an Anthropic provider in the dashboard")
				return
			}
			upstreamReq.Header.Set("X-Api-Key", apiKey)
		}

		// Ensure anthropic-version is set
		if upstreamReq.Header.Get("Anthropic-Version") == "" {
			upstreamReq.Header.Set("Anthropic-Version", "2023-06-01")
		}

		// 10. Execute upstream request
		client := &http.Client{Timeout: 1800 * time.Second} // 30min for extended thinking
		resp, err := client.Do(upstreamReq)
		if err != nil {
			emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "error", err.Error(), identitySource, start, nil)
			anthropicError(w, http.StatusBadGateway, "api_error", "upstream request failed")
			return
		}
		defer resp.Body.Close()

		// 11. Forward response headers
		forwardResponseHeaders(w, resp)

		// 12. Stream or return response
		var usage *Usage
		if inspect.Stream {
			usage = streamAnthropicResponse(w, resp)
		} else {
			usage = forwardAnthropicResponse(w, resp)
		}

		// 13. Audit + cost tracking
		latencyMs := int(time.Since(start).Milliseconds())
		costUSD := 0.0
		if usage != nil && deps.CostCalculator != nil {
			costUSD = deps.CostCalculator.Calculate(inspect.Model, string(ProviderAnthropic), usage)
		}

		decision := "allowed"
		outcomeStatus := "SUCCESS"
		if resp.StatusCode >= 400 {
			decision = "error"
			outcomeStatus = "ERROR"
		}

		emitAnthropicEvent(deps, requestID, agentID, inspect.Model, decision, "", identitySource, start, &anthropicAuditData{
			latencyMs:     latencyMs,
			costUSD:       costUSD,
			usage:         usage,
			signals:       signals,
			outcomeStatus: outcomeStatus,
			isError:       resp.StatusCode >= 400,
		})
	})
}

// --- Auth resolution ---

func resolveAnthropicAuth(r *http.Request, deps AnthropicPassthroughDeps) (agentID, identitySource string, isPassthrough bool) {
	auth := r.Header.Get("Authorization")
	apiKey := r.Header.Get("X-Api-Key")

	// Mode 1: gateway agent token (rp_ prefix)
	if strings.HasPrefix(auth, "Bearer rp_") || strings.HasPrefix(apiKey, "rp_") {
		if deps.AgentResolver != nil {
			agentID, identitySource = deps.AgentResolver(r)
		}
		if agentID == "" {
			agentID = "anonymous"
		}
		return agentID, identitySource, false
	}

	// Mode 2: subscription passthrough (non-rp_ auth present)
	if auth != "" || apiKey != "" {
		sessionID := r.Header.Get("X-Claude-Code-Session-Id")

		// First: try session store (populated by MCP tools/call path)
		if sessionID != "" && deps.Sessions != nil {
			if mapped, found := deps.Sessions.Get(sessionID); found {
				deps.Sessions.Touch(sessionID)
				return mapped, "subscription-passthrough", true
			}
		}

		// No session mapping — use stable "claude-code" ID when session header
		// is present (the header itself identifies this as a Claude Code client).
		// Fall back to "passthrough" for non-Claude Code clients.
		if sessionID != "" {
			agentID = "claude-code"
		} else {
			agentID = "passthrough"
		}
		return agentID, "subscription-passthrough", true
	}

	return "anonymous", "anonymous", false
}

// --- Upstream resolution ---

func resolveAnthropicUpstream(registry *Registry) string {
	if registry != nil {
		for _, p := range registry.Providers() {
			if p.Type == ProviderAnthropic && p.Enabled {
				return p.EffectiveBaseURL()
			}
		}
	}
	return defaultAnthropicUpstream
}

func resolveAnthropicAPIKey(deps AnthropicPassthroughDeps, model string) string {
	if deps.Registry == nil {
		return ""
	}
	for _, p := range deps.Registry.Providers() {
		if p.Type != ProviderAnthropic || !p.Enabled {
			continue
		}
		// Try credential pool first
		if deps.CredentialPool != nil && deps.CredentialPool.HasCredentials(p.Name) {
			_, key := deps.CredentialPool.SelectCredential(p.Name)
			if key != "" {
				return key
			}
		}
		if p.APIKey != "" {
			return p.APIKey
		}
	}
	return ""
}

// --- Message text extraction for PII scanning ---

func extractAnthropicMessageText(rawMsg json.RawMessage) string {
	var msg struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(rawMsg, &msg); err != nil {
		return ""
	}
	// Content can be a string or array of content blocks
	var textStr string
	if err := json.Unmarshal(msg.Content, &textStr); err == nil {
		return textStr
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(msg.Content, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" && b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// --- Response forwarding ---

var anthropicForwardHeaders = []string{
	"content-type",
	"retry-after",
	"x-should-retry",
	"anthropic-ratelimit-unified-requests-limit",
	"anthropic-ratelimit-unified-requests-remaining",
	"anthropic-ratelimit-unified-requests-reset",
	"anthropic-ratelimit-unified-tokens-limit",
	"anthropic-ratelimit-unified-tokens-remaining",
	"anthropic-ratelimit-unified-tokens-reset",
}

func forwardResponseHeaders(w http.ResponseWriter, resp *http.Response) {
	for _, h := range anthropicForwardHeaders {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
}

func streamAnthropicResponse(w http.ResponseWriter, resp *http.Response) *Usage {
	flusher, ok := w.(http.Flusher)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return nil
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(resp.StatusCode)

	var usage Usage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024) // 1MB buffer

	for scanner.Scan() {
		line := scanner.Text()
		fmt.Fprintf(w, "%s\n", line)
		flusher.Flush()

		// Extract usage from message_delta event
		if strings.HasPrefix(line, "data: ") {
			extractAnthropicUsage(line[6:], &usage)
		}
	}
	if err := scanner.Err(); err != nil {
		slog.Warn("anthropic stream read error", "component", "models", "error", err)
	}

	if usage.TotalTokens > 0 {
		return &usage
	}
	return nil
}

func forwardAnthropicResponse(w http.ResponseWriter, resp *http.Response) *Usage {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return nil
	}

	w.WriteHeader(resp.StatusCode)
	w.Write(body)

	// Extract usage from response body
	if resp.StatusCode == http.StatusOK {
		var respBody struct {
			Usage struct {
				InputTokens              int `json:"input_tokens"`
				OutputTokens             int `json:"output_tokens"`
				CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(body, &respBody) == nil && respBody.Usage.InputTokens > 0 {
			return &Usage{
				PromptTokens:     respBody.Usage.InputTokens,
				CompletionTokens: respBody.Usage.OutputTokens,
				TotalTokens:      respBody.Usage.InputTokens + respBody.Usage.OutputTokens,
				CachedTokens:     respBody.Usage.CacheReadInputTokens,
			}
		}
	}
	return nil
}

func extractAnthropicUsage(data string, usage *Usage) {
	var event struct {
		Type  string `json:"type"`
		Usage struct {
			InputTokens              int `json:"input_tokens"`
			OutputTokens             int `json:"output_tokens"`
			CacheReadInputTokens     int `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal([]byte(data), &event) == nil {
		if event.Type == "message_start" || event.Type == "message_delta" {
			if event.Usage.InputTokens > 0 {
				usage.PromptTokens = event.Usage.InputTokens
			}
			if event.Usage.OutputTokens > 0 {
				usage.CompletionTokens = event.Usage.OutputTokens
			}
			usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
			if event.Usage.CacheReadInputTokens > 0 {
				usage.CachedTokens = event.Usage.CacheReadInputTokens
			}
		}
	}
}

// --- Error response (Anthropic format) ---

func anthropicError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"type": "error",
		"error": map[string]string{
			"type":    errType,
			"message": message,
		},
	})
}

// --- Audit event emission ---

type anthropicAuditData struct {
	latencyMs     int
	costUSD       float64
	usage         *Usage
	signals       []SignalEntry
	outcomeStatus string
	isError       bool
}

func emitAnthropicEvent(deps AnthropicPassthroughDeps, requestID, agentID, model, decision, reason, identitySource string, start time.Time, data *anthropicAuditData) {
	if deps.OnModelCall == nil {
		return
	}
	event := ModelCallEvent{
		Timestamp:      start,
		RequestID:      requestID,
		AgentID:        agentID,
		Model:          model,
		Provider:       "anthropic",
		Decision:       decision,
		DecisionReason: reason,
		IdentitySource: identitySource,
	}
	if data != nil {
		event.LatencyMs = data.latencyMs
		event.CostUSD = data.costUSD
		event.IsError = data.isError
		event.OutcomeStatus = data.outcomeStatus
		event.Signals = data.signals
		if data.usage != nil {
			event.InputTokens = data.usage.PromptTokens
			event.OutputTokens = data.usage.CompletionTokens
			event.CachedTokens = data.usage.CachedTokens
		}
	}
	deps.OnModelCall(event)

	slog.Debug("anthropic passthrough", "component", "models",
		"agent", agentID, "model", model, "decision", decision,
		"identity", identitySource, "latency", event.LatencyMs)
}
