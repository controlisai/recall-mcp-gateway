package models

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit/framework"
)

const defaultAnthropicUpstream = "https://api.anthropic.com"

// recallKeyHeader mirrors proxy.RecallKeyHeader to avoid import cycle.
const recallKeyHeader = "X-Recall-Key"

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// anthropicUpstreamClient is a reusable HTTP client for proxying requests to Anthropic.
// DisableCompression: true means we receive raw bytes from Anthropic without Go's
// automatic decompression. This allows us to forward the original Content-Encoding
// header and compressed/uncompressed bytes as-is to downstream clients, acting as
// a true transparent proxy.
// agentTurnTracker tracks the last contextID per agent for retry detection.
// Key: agentID, Value: contextID of last call.
var agentTurnTracker sync.Map

// agentRetryCounter tracks retry sequence per (agent, contextID).
// Key: "agentID:contextID", Value: *int32 (atomic counter).
var agentRetryCounter sync.Map

var anthropicUpstreamClient = &http.Client{
	Timeout: 1800 * time.Second, // 30min for extended thinking
	Transport: &http.Transport{
		DisableCompression: true,
	},
}

// AnthropicPassthroughDeps holds dependencies for the Anthropic passthrough handler.
type AnthropicPassthroughDeps struct {
	Registry       *Registry
	Sessions       SessionStore
	AgentResolver  AgentResolver
	AgentLookup    AgentLookup
	BudgetChecker    *BudgetChecker
	TeamBudgetLookup TeamBudgetLookupFunc // Phase 2: cascading team budget check
	CredentialPool   *CredentialPool
	CircuitManager   *ProviderCircuitManager
	CostCalculator *CostCalculator
	UsageStore     UsageRecorder
	Scanner        ContentScanner
	Rules          RuleEvaluator
	OnModelCall    EventCallback
	AuthEnforced   func() bool
	// OnAgentSeen is called early in the request to ensure the agent is registered
	// before model access checks run. Returns true if a new agent was registered.
	OnAgentSeen    func(agentID string) bool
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
			slog.Error("failed to read request body", "component", "anthropic_handler", "error", err)
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "failed to read request body")
			return
		}
		slog.Debug("raw request body read", "component", "anthropic_handler", "body_size_bytes", len(body), "body_prefix", string(body[:min(len(body), 500)]))

		// 2. Determine auth mode
		agentID, identitySource, isPassthrough := resolveAnthropicAuth(r, deps)

		// Billing mode: determined by whether the developer's auth is forwarded
		// (subscription pays) or the gateway injects its own API key (gateway pays).
		billingMode := "api-key"
		if isPassthrough {
			billingMode = "subscription-passthrough"
		}

		// If auth enforced and no identity resolved
		if agentID == "anonymous" && deps.AuthEnforced != nil && deps.AuthEnforced() {
			anthropicError(w, http.StatusUnauthorized, "authentication_error",
				"authentication required — set ANTHROPIC_CUSTOM_HEADERS=\"X-Recall-Key: rp_TOKEN\" or ANTHROPIC_API_KEY=rp_TOKEN")
			return
		}

		// 3. Lightweight body inspection (extract model + stream flag, preserve raw body)
		// System can be string (old API) or array of content blocks (new API with cache_control).
		// Use json.RawMessage to preserve exact format for passthrough.
		var inspect struct {
			Model    string            `json:"model"`
			Stream   bool              `json:"stream"`
			Messages []json.RawMessage `json:"messages"`
			System   json.RawMessage   `json:"system"` // preserves format: string or array
		}
		if err := json.Unmarshal(body, &inspect); err != nil {
			slog.Error("json unmarshal failed", "component", "anthropic_handler", "error", err, "body_size", len(body), "body", string(body))
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "invalid JSON in request body")
			return
		}
		hasSystem := len(inspect.System) > 0
		slog.Debug("json unmarshal success", "component", "anthropic_handler", "model", inspect.Model, "stream", inspect.Stream, "message_count", len(inspect.Messages), "has_system", hasSystem)
		if inspect.Model == "" {
			anthropicError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
			return
		}

		// DEBUG: Log endpoint and request structure
		slog.Info("=== ENDPOINT: /v1/messages (Anthropic Native) ===",
			"component", "anthropic_handler",
			"agent_id", agentID,
			"model", inspect.Model,
			"message_count", len(inspect.Messages),
			"stream", inspect.Stream,
		)
		for i, rawMsg := range inspect.Messages {
			var msgInspect struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			}
			json.Unmarshal(rawMsg, &msgInspect)
			contentPreview := ""
			if msgInspect.Content != "" && len(msgInspect.Content) > 100 {
				contentPreview = msgInspect.Content[:100] + "..."
			} else {
				contentPreview = msgInspect.Content
			}
			slog.Info("message in request",
				"component", "anthropic_handler",
				"index", i,
				"role", msgInspect.Role,
				"content_len", len(msgInspect.Content),
				"content_preview", contentPreview,
			)
		}

		// 4. Session tracking — cache session→agent for both modes
		sessionID := r.Header.Get("X-Claude-Code-Session-Id")
		if sessionID != "" && deps.Sessions != nil && agentID != "" && agentID != "anonymous" && agentID != "passthrough" {
			deps.Sessions.Set(sessionID, agentID)
		}

		// 5. Ensure agent is registered before governance checks.
		// This triggers auto-registration (if enabled) so the agent exists in
		// the lookup for budget, model access, and governance checks below.
		if deps.OnAgentSeen != nil && agentID != "" && agentID != "anonymous" && agentID != "passthrough" {
			deps.OnAgentSeen(agentID)
		}

		// 6. Budget check (Mode 1 only — gateway pays)
		if !isPassthrough && deps.BudgetChecker != nil && deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil && ac.Budget != nil {
				budget := ac.Budget
				if budget.DailyUSD > 0 || budget.WeeklyUSD > 0 || budget.MonthlyUSD > 0 {
					spend, err := deps.BudgetChecker.GetSpend(agentID)
					if err == nil && spend != nil {
						exceeded := false
						if budget.DailyUSD > 0 && spend.DailyUSD >= budget.DailyUSD {
							exceeded = true
						} else if budget.WeeklyUSD > 0 && spend.WeeklyUSD >= budget.WeeklyUSD {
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
							recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, nil, "budget_exceeded")
							anthropicError(w, code, "rate_limit_error", "agent budget exceeded")
							return
						}
					}
				}
			}
		}

		// Phase 2: Per-team budget enforcement (cascading — after agent check)
		if !isPassthrough && deps.TeamBudgetLookup != nil && deps.BudgetChecker != nil && deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil && ac.OrgID != "" {
				if tb := deps.TeamBudgetLookup(ac.OrgID); tb != nil {
					if tb.DailyUSD > 0 || tb.WeeklyUSD > 0 || tb.MonthlyUSD > 0 {
						spend, err := deps.BudgetChecker.GetTeamSpend(ac.OrgID)
						if err == nil && spend != nil {
							exceeded := false
							if tb.DailyUSD > 0 && spend.DailyUSD >= tb.DailyUSD {
								exceeded = true
							} else if tb.WeeklyUSD > 0 && spend.WeeklyUSD >= tb.WeeklyUSD {
								exceeded = true
							} else if tb.MonthlyUSD > 0 && spend.MonthlyUSD >= tb.MonthlyUSD {
								exceeded = true
							}
							if exceeded {
								code := http.StatusTooManyRequests
								if tb.Action == "block" {
									code = http.StatusForbidden
								}
								emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "budget_exceeded", "", identitySource, start, nil)
								recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, nil, "budget_exceeded")
								anthropicError(w, code, "rate_limit_error", "team budget exceeded")
								return
							}
						}
					}
				}
			}
		}

		// 7. Agent model access check (both modes — admin controls which models agents can use)
		if deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil {
				if !ac.HasModelAccess("anthropic", inspect.Model) {
					msg := buildModelBlockMessage(ac, inspect.Model)
					emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "blocked", msg, identitySource, start, nil)
					recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, nil, "blocked")
					anthropicError(w, http.StatusForbidden, "permission_error", msg)
					return
				}
			}
		}

		// 8. Governance rules (both modes)
		if deps.Rules != nil {
			providerName := "anthropic"
			decision := deps.Rules.EvaluateModel(agentID, inspect.Model, providerName, "")
			if decision.Action == "block" {
				emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "blocked", decision.Reason, identitySource, start, nil)
				recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, nil, "blocked")
				anthropicError(w, http.StatusForbidden, "permission_error", fmt.Sprintf("blocked: %s", decision.Reason))
				return
			}
			if decision.Action == "rate_limited" {
				emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "rate_limited", decision.Reason, identitySource, start, nil)
				recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, nil, "rate_limited")
				anthropicError(w, http.StatusTooManyRequests, "rate_limit_error", fmt.Sprintf("rate limited: %s", decision.Reason))
				return
			}
		}

		// 9. PII scan — scan ONLY the LAST user message (current input), not conversation history.
		// This prevents cumulative signal duplication where signals from prior turns
		// (e.g., SSN mentioned 3 turns ago) appear on every subsequent call.
		var signals []SignalEntry
		if deps.Scanner != nil {
			lastUserText := extractLastUserMessage(inspect.Messages, 0) // 0 = no truncation
			if lastUserText != "" {
				slog.Info("scanning last user message",
					"component", "anthropic_handler",
					"total_messages", len(inspect.Messages),
					"last_user_text_len", len(lastUserText),
				)
				signals = deps.Scanner.ScanText(lastUserText)
			}
		}

		// Extract prompt preview (first 200 chars of last user message)
		promptPreview := extractLastUserMessage(inspect.Messages, 200)

		// 10. Build upstream request
		upstreamURL := resolveAnthropicUpstream(deps.Registry)
		upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL+"/v1/messages", strings.NewReader(string(body)))
		if err != nil {
			anthropicError(w, http.StatusInternalServerError, "api_error", "failed to create upstream request")
			return
		}

		// Forward content-type
		upstreamReq.Header.Set("Content-Type", "application/json")

		// Forward all request headers except hop-by-hop and gateway-consumed ones.
		// Per Claude Code gateway compatibility guide: "Forward as open lists...
		// A gateway pinned to an observed list strips the next capability's header."
		// New headers arrive with Claude Code releases — allowlisting breaks them.
		skipHeaders := map[string]bool{
			"host":              true, // set by http.NewRequest
			"content-length":    true, // set by http transport
			"content-type":      true, // set explicitly above
			"connection":        true, // hop-by-hop
			"x-recall-key":      true, // gateway-consumed, not for upstream
			"transfer-encoding": true, // hop-by-hop
		}
		// Note: accept-encoding is NOT skipped — client's compression preference
		// must reach upstream so responses can be appropriately compressed.
		// DisableCompression: true in anthropicUpstreamClient preserves raw bytes.
		for name, values := range r.Header {
			if skipHeaders[strings.ToLower(name)] {
				continue
			}
			for _, v := range values {
				upstreamReq.Header.Add(name, v)
			}
		}

		// Auth: passthrough → forward developer's auth; API key mode → inject gateway key
		if isPassthrough {
			// Forward the developer's upstream auth headers unchanged.
			// Subscription passthrough: Authorization carries subscription token.
			// API key passthrough: X-Api-Key carries developer's Anthropic key.
			if auth := r.Header.Get("Authorization"); auth != "" {
				upstreamReq.Header.Set("Authorization", auth)
			}
			if apiKey := r.Header.Get("X-Api-Key"); apiKey != "" {
				upstreamReq.Header.Set("X-Api-Key", apiKey)
			}
		} else {
			// API key mode — gateway injects its own Anthropic API key.
			apiKey := resolveAnthropicAPIKey(deps, inspect.Model)
			if apiKey == "" {
				anthropicError(w, http.StatusBadGateway, "api_error",
					"no upstream auth — configure an Anthropic provider with API key in the dashboard, "+
						"or use ANTHROPIC_CUSTOM_HEADERS=\"X-Recall-Key: rp_TOKEN\" with a subscription login for passthrough")
				return
			}
			upstreamReq.Header.Set("X-Api-Key", apiKey)
		}

		// Ensure anthropic-version is set
		if upstreamReq.Header.Get("Anthropic-Version") == "" {
			upstreamReq.Header.Set("Anthropic-Version", "2023-06-01")
		}

		// 11. Execute upstream request
		resp, err := anthropicUpstreamClient.Do(upstreamReq)
		if err != nil {
			emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "error", err.Error(), identitySource, start, nil)
			anthropicError(w, http.StatusBadGateway, "api_error", "upstream request failed")
			return
		}
		defer resp.Body.Close()

		// 12. Forward response headers
		forwardResponseHeaders(w, resp)

		// 13. Beta error enrichment — if Anthropic rejected due to a beta feature,
		// enrich the error with actionable guidance for the admin.
		if resp.StatusCode == http.StatusBadRequest && !inspect.Stream {
			if enriched := enrichBetaError(resp, agentID, inspect.Model); enriched != nil {
				slog.Warn("upstream beta rejection", "component", "anthropic-passthrough",
					"agent", agentID, "model", inspect.Model, "detail", enriched.guidance)
				emitAnthropicEvent(deps, requestID, agentID, inspect.Model, "error", enriched.guidance, identitySource, start, nil)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				w.Write(enriched.body)
				slog.Debug("beta error response sent", "component", "anthropic-passthrough",
					"body", string(enriched.body))
				return
			}
		}

		// 14. Stream or return response
		slog.Debug("anthropic response handling", "component", "anthropic-passthrough",
			"status", resp.StatusCode, "streaming", inspect.Stream)
		var usage *Usage
		var responsePreview string
		if inspect.Stream {
			usage, responsePreview = streamAnthropicResponse(w, resp)
		} else {
			usage, responsePreview = forwardAnthropicResponse(w, resp)
		}

		// 15. Audit + cost tracking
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

		// Phase 1: Extract framework metadata for consolidated audit display
		// Detect agent framework from client signals (provider is set separately)
		frameworkType := "unknown"
		if r.Header.Get("X-Claude-Code-Session-Id") != "" {
			frameworkType = "claude-code"
		}
		fctx := framework.ParseAnthropicContext(body)
		retrySeq := trackRetrySequence(agentID, fctx.ContextID)

		// Layered session identity for cross-call grouping
		auditSessionID := ""
		if sessionID != "" {
			auditSessionID = sessionID // Priority 1: Claude Code session header
		} else {
			auditSessionID = "agent:" + agentID // Priority 3: agent (userId not in this path)
		}

		auditData := &anthropicAuditData{
			latencyMs:       latencyMs,
			costUSD:         costUSD,
			usage:           usage,
			signals:         signals,
			outcomeStatus:   outcomeStatus,
			isError:         resp.StatusCode >= 400,
			billingMode:     billingMode,
			promptPreview:   promptPreview,
			responsePreview: responsePreview,
			frameworkType:   frameworkType,
			sessionID:       auditSessionID,
			contextID:       fctx.ContextID,
			groupingType:    fctx.GroupingType,
			isSystemCall:    fctx.IsSystemCall,
			retrySequence:   retrySeq,
		}
		emitAnthropicEvent(deps, requestID, agentID, inspect.Model, decision, "", identitySource, start, auditData)

		// Record to model_usage table for budget enforcement + usage dashboards
		usageStatus := "success"
		if resp.StatusCode >= 400 {
			usageStatus = "error"
		}
		recordAnthropicUsage(deps, requestID, agentID, inspect.Model, inspect.Stream, start, auditData, usageStatus)
	})
}

// --- Auth resolution ---
//
// Auth resolution priority for /v1/messages (Anthropic passthrough):
//
//  1. X-Recall-Key header (from ANTHROPIC_CUSTOM_HEADERS) → gateway token
//  2. X-Api-Key with rp_ prefix (from ANTHROPIC_API_KEY=rp_xxx) → promote to gateway token
//  3. X-Api-Key without rp_ prefix (direct Anthropic API key) → passthrough
//  4. Authorization: Bearer rp_... → gateway token (from ANTHROPIC_AUTH_TOKEN=rp_xxx)
//  5. Authorization: Bearer <non-rp_> → subscription passthrough
//  6. Session store (X-Claude-Code-Session-Id) → MCP session correlation
//  7. Anonymous
//
// Passthrough detection:
//  - X-Recall-Key + Authorization (non-rp_) → subscription passthrough (developer's subscription pays)
//  - X-Api-Key without rp_ prefix → API key passthrough (developer's API key pays)
//  - Authorization without gateway identity → subscription passthrough (anonymous agent)

func resolveAnthropicAuth(r *http.Request, deps AnthropicPassthroughDeps) (agentID, identitySource string, isPassthrough bool) {
	recallKey := r.Header.Get(recallKeyHeader) // gateway identity
	auth := r.Header.Get("Authorization")      // upstream passthrough or gateway token
	xApiKey := r.Header.Get("X-Api-Key")       // upstream passthrough or gateway token
	sessionID := r.Header.Get("X-Claude-Code-Session-Id")

	slog.Info("anthropic-auth-headers",
		"component", "anthropic-passthrough",
		"X-Recall-Key", redactToken(recallKey),
		"Authorization", redactToken(auth),
		"X-Api-Key", redactToken(xApiKey),
		"X-Claude-Code-Session-Id", sessionID,
		"Anthropic-Version", r.Header.Get("Anthropic-Version"),
		"User-Agent", r.Header.Get("User-Agent"),
	)

	// --- Step 1: Promote rp_ gateway tokens from standard headers to X-Recall-Key ---

	// X-Api-Key with rp_ prefix → gateway token (ANTHROPIC_API_KEY=rp_xxx)
	if recallKey == "" && strings.HasPrefix(xApiKey, "rp_") {
		recallKey = xApiKey
		r.Header.Set(recallKeyHeader, xApiKey)
		r.Header.Del("X-Api-Key")
		xApiKey = "" // consumed
	}

	// Authorization: Bearer rp_... → gateway token (ANTHROPIC_AUTH_TOKEN=rp_xxx)
	if recallKey == "" {
		bearer := extractBearer(auth)
		if strings.HasPrefix(bearer, "rp_") {
			recallKey = bearer
			r.Header.Set(recallKeyHeader, bearer)
			r.Header.Del("Authorization")
			auth = "" // consumed
		}
	}

	// --- Step 2: Resolve agent identity from gateway token ---

	if recallKey != "" {
		if deps.AgentResolver != nil {
			agentID, identitySource = deps.AgentResolver(r)
		}
		if agentID == "" {
			agentID = "anonymous"
		}

		// Passthrough = subscription auth present in Authorization (non-rp_ bearer token).
		// This is the ANTHROPIC_CUSTOM_HEADERS="X-Recall-Key: rp_xxx" flow:
		// developer's subscription auth stays in Authorization, gateway identity in X-Recall-Key.
		isPassthrough = auth != "" && !strings.HasPrefix(extractBearer(auth), "rp_")

		slog.Info("anthropic-auth-resolved",
			"component", "anthropic-passthrough",
			"agent", agentID,
			"source", identitySource,
			"passthrough", isPassthrough,
		)
		return agentID, identitySource, isPassthrough
	}

	// --- Step 3: X-Api-Key without rp_ prefix → Anthropic API key passthrough ---
	// Developer set ANTHROPIC_API_KEY to their Anthropic key (not a gateway token).
	// Forward it as-is to Anthropic. Agent from session store or anonymous.

	if xApiKey != "" {
		// Try session store for agent identity
		if sessionID != "" && deps.Sessions != nil {
			if mapped, found := deps.Sessions.Get(sessionID); found {
				deps.Sessions.Touch(sessionID)
				return mapped, "session-mapped", true
			}
		}
		return "anonymous", "anonymous", true
	}

	// --- Step 4: Authorization only (no gateway key, no X-Api-Key) ---
	// Developer's subscription token or Anthropic auth. Forward as passthrough.

	if auth != "" {
		// Try session store for agent identity
		if sessionID != "" && deps.Sessions != nil {
			if mapped, found := deps.Sessions.Get(sessionID); found {
				deps.Sessions.Touch(sessionID)
				return mapped, "session-mapped", true
			}
		}
		return "anonymous", "anonymous", true
	}

	// --- Step 5: Session store fallback (no auth headers at all) ---

	if sessionID != "" && deps.Sessions != nil {
		if mapped, found := deps.Sessions.Get(sessionID); found {
			deps.Sessions.Touch(sessionID)
			return mapped, "session-mapped", false
		}
	}

	return "anonymous", "anonymous", false
}

// extractBearer returns the token from "Bearer <token>", or empty string.
func extractBearer(auth string) string {
	if strings.HasPrefix(auth, "Bearer ") {
		return auth[7:]
	}
	return ""
}

// redactToken shows the prefix and last 4 chars for log troubleshooting.
func redactToken(s string) string {
	if s == "" {
		return "(empty)"
	}
	if len(s) <= 8 {
		return s[:2] + "***"
	}
	// Show prefix up to first _ or 6 chars, plus last 4
	cut := 6
	if idx := strings.Index(s, "_"); idx > 0 && idx < 10 {
		cut = idx + 1
	}
	return s[:cut] + "***" + s[len(s)-4:]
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

// extractLastUserMessage finds the last user-role message and returns first `limit` chars.
// Skips synthetic messages injected by Claude Code (system-reminder, local-command) since
// those are framework scaffolding, not actual user input.
func extractLastUserMessage(msgs []json.RawMessage, limit int) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		var msg struct{ Role string `json:"role"` }
		if json.Unmarshal(msgs[i], &msg) != nil || msg.Role != "user" {
			continue
		}
		text := extractAnthropicMessageText(msgs[i])
		trimmed := strings.TrimSpace(text)
		// Skip Claude Code injected blocks that aren't real user input
		if strings.HasPrefix(trimmed, "<system-reminder>") ||
			strings.HasPrefix(trimmed, "<local-command") ||
			strings.HasPrefix(trimmed, "<command-name>") ||
			strings.HasPrefix(trimmed, "<task-notification>") {
			continue
		}
		if limit > 0 && len(text) > limit {
			return text[:limit] + "…"
		}
		return text
	}
	return ""
}

// extractAnthropicDeltaText parses SSE event data and extracts text from content_block_delta events
func extractAnthropicDeltaText(data string) string {
	var event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	}
	if json.Unmarshal([]byte(data), &event) == nil && event.Type == "content_block_delta" && event.Delta.Type == "text_delta" {
		return event.Delta.Text
	}
	return ""
}

// --- Response forwarding ---

var anthropicForwardHeaders = []string{
	"content-type",
	"content-encoding", // forward compression info so clients can decompress appropriately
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

func streamAnthropicResponse(w http.ResponseWriter, resp *http.Response) (*Usage, string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		slog.Error("http.Flusher not available for streaming", "component", "anthropic-passthrough")
		w.WriteHeader(http.StatusInternalServerError)
		return nil, ""
	}

	contentEncoding := resp.Header.Get("Content-Encoding")
	slog.Debug("anthropic stream started", "component", "anthropic-passthrough",
		"status", resp.StatusCode,
		"content-type", resp.Header.Get("Content-Type"),
		"content-encoding", contentEncoding)

	// Forward streaming headers, but remove Content-Encoding if we're decompressing
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// If response is gzip-compressed, we'll decompress and send plain text,
	// so remove the Content-Encoding header to avoid client re-decompression
	if contentEncoding == "gzip" {
		w.Header().Del("Content-Encoding")
	}

	w.WriteHeader(resp.StatusCode)

	// If response is gzip-compressed, decompress for SSE parsing.
	// DisableCompression on Transport preserves raw bytes, so we need to
	// manually decompress if Anthropic sent gzipped SSE events.
	var body io.Reader = resp.Body
	if contentEncoding == "gzip" {
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			slog.Error("failed to create gzip reader for streaming", "component", "anthropic-passthrough", "error", err)
			slog.Warn("falling back to uncompressed parsing", "component", "anthropic-passthrough")
			// Fallback: continue without decompression in case gzip header is misleading
			body = resp.Body
		} else {
			defer gr.Close()
			body = gr
		}
	}

	var usage Usage
	var responseText string
	var lineCount int
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024) // 1MB buffer

	for scanner.Scan() {
		line := scanner.Text()
		fmt.Fprintf(w, "%s\n", line)
		flusher.Flush()
		lineCount++

		if lineCount%10 == 0 {
			slog.Debug("anthropic stream chunk", "component", "anthropic-passthrough", "lines_sent", lineCount)
		}

		// Extract usage and response text from SSE events
		if strings.HasPrefix(line, "data: ") {
			eventData := line[6:]
			extractAnthropicUsage(eventData, &usage)
			// Accumulate response text from content_block_delta events (up to 200 chars)
			if len(responseText) < 200 {
				responseText += extractAnthropicDeltaText(eventData)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		slog.Warn("anthropic stream read error", "component", "anthropic-passthrough", "error", err, "lines_sent", lineCount)
	}

	slog.Info("anthropic stream completed", "component", "anthropic-passthrough", "lines_sent", lineCount, "usage_prompt_tokens", usage.PromptTokens, "usage_completion_tokens", usage.CompletionTokens, "usage_total_tokens", usage.TotalTokens)

	// Truncate response preview if needed
	if len(responseText) > 200 {
		responseText = responseText[:200] + "…"
	}

	if usage.TotalTokens > 0 {
		slog.Info("anthropic streaming usage captured", "component", "anthropic-passthrough", "prompt_tokens", usage.PromptTokens, "completion_tokens", usage.CompletionTokens, "total_tokens", usage.TotalTokens, "cached_tokens", usage.CachedTokens)
		return &usage, responseText
	}
	slog.Warn("anthropic streaming response had no usage tokens", "component", "anthropic-passthrough", "lines_sent", lineCount)
	return nil, responseText
}

func forwardAnthropicResponse(w http.ResponseWriter, resp *http.Response) (*Usage, string) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		slog.Error("failed to read anthropic response body", "component", "anthropic-passthrough", "error", err)
		w.WriteHeader(http.StatusBadGateway)
		return nil, ""
	}

	slog.Debug("anthropic response received", "component", "anthropic-passthrough",
		"status", resp.StatusCode,
		"content-type", resp.Header.Get("Content-Type"),
		"body_size_bytes", len(body),
		"body", string(body))

	// forwardResponseHeaders already set Content-Type (and Content-Encoding if present)
	w.WriteHeader(resp.StatusCode)
	bytesWritten, err := w.Write(body)

	slog.Debug("anthropic response forwarded", "component", "anthropic-passthrough",
		"status", resp.StatusCode,
		"bytes_written", bytesWritten,
		"write_error", err)

	// Extract usage and response preview from response body
	var usage *Usage
	var responsePreview string
	if resp.StatusCode == http.StatusOK {
		var respBody struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Usage struct {
				InputTokens              int `json:"input_tokens"`
				OutputTokens             int `json:"output_tokens"`
				CacheReadInputTokens     int `json:"cache_read_input_tokens"`
				CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(body, &respBody) == nil {
			// Extract response preview from first content block
			if len(respBody.Content) > 0 && respBody.Content[0].Type == "text" {
				text := respBody.Content[0].Text
				if len(text) > 200 {
					responsePreview = text[:200] + "…"
				} else {
					responsePreview = text
				}
			}
			// Extract usage
			if respBody.Usage.InputTokens > 0 {
				usage = &Usage{
					PromptTokens:     respBody.Usage.InputTokens,
					CompletionTokens: respBody.Usage.OutputTokens,
					TotalTokens:      respBody.Usage.InputTokens + respBody.Usage.OutputTokens,
					CachedTokens:     respBody.Usage.CacheReadInputTokens,
				}
			}
		}
	}
	return usage, responsePreview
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
	err := json.Unmarshal([]byte(data), &event)
	if err != nil {
		slog.Debug("anthropic SSE parse error", "component", "anthropic-passthrough", "error", err)
		return
	}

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

// --- Beta error enrichment ---

type betaEnrichment struct {
	body     []byte
	guidance string
}

// enrichBetaError reads a 400 response body and checks if the error is beta-related.
// If so, it returns an enriched response body with gateway guidance appended.
// Returns nil if the error is not beta-related, allowing normal forwarding.
func enrichBetaError(resp *http.Response, agentID, requestedModel string) *betaEnrichment {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil
	}

	var apiErr struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &apiErr) != nil {
		return nil
	}

	msg := strings.ToLower(apiErr.Error.Message)
	if !strings.Contains(msg, "beta") {
		// Not beta-related — restore body for normal forwarding
		resp.Body = io.NopCloser(strings.NewReader(string(body)))
		return nil
	}

	guidance := fmt.Sprintf("Upstream rejected beta feature for model %q. "+
		"To resolve: grant agent %q access to the requested model, "+
		"or upgrade your Anthropic plan to enable this beta.",
		requestedModel, agentID)

	// Build enriched response — preserve original error, add gateway context
	enriched := map[string]any{
		"type": "error",
		"error": map[string]string{
			"type":    apiErr.Error.Type,
			"message": apiErr.Error.Message,
		},
		"_recall_gateway": map[string]string{
			"guidance": guidance,
			"agent":    agentID,
			"model":    requestedModel,
		},
	}
	enrichedBody, err := json.Marshal(enriched)
	if err != nil {
		return nil
	}

	return &betaEnrichment{body: enrichedBody, guidance: guidance}
}

// --- Error response (Anthropic format) ---

func anthropicError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	errResp := map[string]any{
		"type": "error",
		"error": map[string]string{
			"type":    errType,
			"message": message,
		},
	}
	body, _ := json.Marshal(errResp)
	w.Write(body)
	slog.Debug("anthropic error response", "component", "anthropic-passthrough",
		"status", status, "error_type", errType, "body", string(body))
}

// --- Audit event emission ---

type anthropicAuditData struct {
	latencyMs       int
	costUSD         float64
	usage           *Usage
	signals         []SignalEntry
	outcomeStatus   string
	isError         bool
	billingMode     string
	promptPreview   string
	responsePreview string
	// Phase 1: Framework metadata for multi-framework audit display
	frameworkType   string // "claude-code"
	sessionID       string // layered session identity for feed grouping
	contextID       string // grouping key (system hash + turn)
	groupingType    string // "conversation_turn"
	isSystemCall    bool   // true for internal retries/cache checks
	retrySequence   int    // 0=first, 1+=retry, -1=not applicable
}

// recordAnthropicUsage writes a ModelUsageRecord for Anthropic model calls.
// Called for both success and error/blocked paths to ensure budget enforcement
// and usage dashboards see all Anthropic traffic.
func recordAnthropicUsage(deps AnthropicPassthroughDeps, requestID, agentID, model string, streaming bool, start time.Time, data *anthropicAuditData, status string) {
	if deps.UsageStore == nil {
		return
	}
	billingMode := "api-key"
	if data != nil && data.billingMode != "" {
		billingMode = data.billingMode
	}
	record := &ModelUsageRecord{
		Timestamp:        start,
		RequestID:        requestID,
		AgentID:          agentID,
		Provider:         "anthropic",
		Model:            model,
		RequestedModel:   model, // Anthropic passthrough doesn't remap models
		Streaming:        streaming,
		Status:           status,
		BillingMode:      billingMode,
	}
	if data != nil {
		record.LatencyMs = data.latencyMs
		record.EstimatedCostUSD = data.costUSD
		if data.usage != nil {
			record.InputTokens = data.usage.PromptTokens
			record.OutputTokens = data.usage.CompletionTokens
			record.CachedTokens = data.usage.CachedTokens
		}
		if data.isError {
			record.ErrorMessage = data.outcomeStatus
		}
	}
	deps.UsageStore.RecordModelUsage(record) //nolint:errcheck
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
		event.BillingMode = data.billingMode
		event.Signals = data.signals
		event.PromptPreview = data.promptPreview
		event.ResponsePreview = data.responsePreview
		// Phase 1: Pass framework metadata through event
		event.FrameworkType = data.frameworkType
		event.SessionID = data.sessionID
		event.ContextID = data.contextID
		event.GroupingType = data.groupingType
		event.IsSystemCall = data.isSystemCall
		event.RetrySequence = data.retrySequence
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

// trackRetrySequence detects if this call is a retry within the same conversation turn.
// Returns retrySequence: 0 = first call in turn, 1+ = retry number.
// Uses agentTurnTracker to compare current contextID with the agent's last call.
func trackRetrySequence(agentID, contextID string) int {
	retryKey := agentID + ":" + contextID

	// Check if this is the same turn as the last call
	prevCtx, existed := agentTurnTracker.Swap(agentID, contextID)

	if existed && prevCtx.(string) == contextID {
		// Same turn — increment retry counter
		counterVal, _ := agentRetryCounter.LoadOrStore(retryKey, new(int32))
		counter := counterVal.(*int32)
		seq := int(atomic.AddInt32(counter, 1))
		return seq
	}

	// New turn — reset retry counter
	agentRetryCounter.Store(retryKey, new(int32))
	return 0
}
