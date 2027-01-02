package models

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit/framework"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

// AgentResolver extracts agent identity from an HTTP request.
// Returns (agentID, identitySource). AgentID is "anonymous" if no identity found.
type AgentResolver func(r *http.Request) (agentID, identitySource string)

// ModelCallEvent is emitted after each model call for audit logging and SSE broadcast.
// Decoupled from audit.Entry to avoid import cycles — the wiring layer converts.
type ModelCallEvent struct {
	Timestamp      time.Time
	RequestID      string
	AgentID        string
	Model          string
	OutboundModel  string // deployment name when mapped, empty if same as Model
	Provider       string
	Decision       string
	DecisionReason string
	LatencyMs      int
	CostUSD        float64
	IsError        bool
	ErrorMessage   string
	IdentitySource string
	InputTokens    int
	OutputTokens   int
	CachedTokens   int
	PromptPreview  string // first 200 chars of last user message
	ResponsePreview string // first 200 chars of response text
	Signals        []SignalEntry
	OrgID          string // Phase 2: agent's team_id for audit scoping
	OutcomeStatus  string
	BillingMode    string // "subscription-passthrough" or "api-key"
	// Phase 1: Framework metadata — agent client identity (not provider)
	FrameworkType string // "claude-code", "n8n", "langchain", "unknown"
	SessionID     string // layered session identity for feed grouping
	ContextID     string // grouping key
	GroupingType  string // "conversation_turn"
	IsSystemCall  bool   // true for internal retries/cache checks
	RetrySequence int    // 0=first, 1+=retry
}

// EventCallback is called after each model call with the event details.
// The wiring layer (main.go) converts this to audit.Entry and SSE broadcast.
type EventCallback func(event ModelCallEvent)

// SignalEntry represents a detection signal (PII, credentials, etc.).
type SignalEntry struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// ContentScanner detects PII and sensitive content in text.
type ContentScanner interface {
	ScanText(text string) []SignalEntry
}

// RuleDecision is the result of model rule evaluation.
type RuleDecision struct {
	Action string // allow, block, rate_limited, require_approval
	Rule   int    // matched rule index (-1 for default)
	Reason string
}

// RuleEvaluator evaluates model calls against governance rules.
type RuleEvaluator interface {
	EvaluateModel(agentID, model, provider, archetype string) RuleDecision
}

// AgentLookup returns the agent config for a given agent ID, or nil if not found.
type AgentLookup func(agentID string) *config.AgentConfig

// TeamBudgetInfo holds team budget limits for cascading enforcement.
type TeamBudgetInfo struct {
	TeamID     string
	DailyUSD   float64
	WeeklyUSD  float64
	MonthlyUSD float64
	Action     string // "block" or "defer"
}

// TeamBudgetLookupFunc returns the team budget for a given team ID, or nil if none.
type TeamBudgetLookupFunc func(teamID string) *TeamBudgetInfo

// buildModelBlockMessage constructs an enriched 403 message listing allowed models.
func buildModelBlockMessage(ac *config.AgentConfig, requested string) string {
	if ac.AllowedModelAccess == nil {
		return fmt.Sprintf("model %q not allowed for agent", requested)
	}
	if len(ac.AllowedModelAccess) == 0 {
		return "model access not configured for agent — enable access in the dashboard"
	}
	const maxShow = 5
	allowed := make([]string, 0, len(ac.AllowedModelAccess))
	for _, e := range ac.AllowedModelAccess {
		allowed = append(allowed, e.Provider+"/"+e.Model)
	}
	msg := fmt.Sprintf("model %q not allowed for agent. Allowed: ", requested)
	if len(allowed) <= maxShow {
		for i, a := range allowed {
			if i > 0 {
				msg += ", "
			}
			msg += a
		}
	} else {
		for i := 0; i < maxShow; i++ {
			if i > 0 {
				msg += ", "
			}
			msg += allowed[i]
		}
		msg += fmt.Sprintf(" and %d more", len(allowed)-maxShow)
	}
	return msg
}

// DefaultModelResolver returns the global default model, or empty if none configured.
type DefaultModelResolver func() string

// HandlerDeps holds dependencies for the chat completions handler.
type HandlerDeps struct {
	Registry            *Registry
	CostCalculator      *CostCalculator
	UsageStore          UsageRecorder
	AgentResolver       AgentResolver
	AgentLookup         AgentLookup               // optional: per-agent model access control
	DefaultModelLookup  DefaultModelResolver       // optional: global default model
	CircuitManager      *ProviderCircuitManager    // optional: provider circuit breakers
	BudgetChecker       *BudgetChecker             // optional: per-agent spend caps
	TeamBudgetLookup    TeamBudgetLookupFunc       // optional: Phase 2 team budget lookup (nil = no team budgets)
	CredentialPool      *CredentialPool            // optional: multi-key rotation
	OnModelCall         EventCallback              // optional: audit + SSE
	Scanner             ContentScanner             // optional: PII detection on prompts
	Rules               RuleEvaluator              // optional: model governance rules
	AuthEnforced        func() bool                // optional: returns true when tokens exist (anonymous blocked)
	RetryConfig         *RetryConfig               // optional: retry/fallback behavior (nil = defaults)
	AffinityStore       *AffinityStore             // optional: session-to-provider stickiness
}

// ChatCompletionsHandler returns an http.Handler for POST /v1/chat/completions.
func ChatCompletionsHandler(deps HandlerDeps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":{"message":"method not allowed","type":"invalid_request_error"}}`, http.StatusMethodNotAllowed)
			return
		}

		start := time.Now()
		requestID := fmt.Sprintf("model-%d", start.UnixNano())

		// Resolve agent identity
		agentID, identitySource := deps.AgentResolver(r)

		// Block anonymous callers when auth is enforced (tokens exist)
		if identitySource == "anonymous" && deps.AuthEnforced != nil && deps.AuthEnforced() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"message":"authentication required — provide a valid agent token via Authorization: Bearer header","type":"authentication_error"}}`))
			return
		}

		// Parse request body
		body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20)) // 10MB limit
		if err != nil {
			slog.Error("failed to read request body", "component", "models.handler", "error", err)
			writeError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		slog.Debug("raw request body read", "component", "models.handler", "body_size_bytes", len(body))

		var req ChatCompletionRequest
		if err := json.Unmarshal(body, &req); err != nil {
			slog.Error("json unmarshal failed", "component", "models.handler", "error", err, "body_size", len(body), "body", string(body))
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		slog.Debug("json unmarshal success", "component", "models.handler", "model", req.Model, "message_count", len(req.Messages))

		// DEBUG: Log endpoint and request structure
		slog.Info("=== ENDPOINT: /v1/chat/completions (OpenAI) ===",
			"component", "models.handler",
			"agent_id", agentID,
			"model", req.Model,
			"message_count", len(req.Messages),
		)
		for i, msg := range req.Messages {
			contentPreview := string(msg.Content)
			if len(contentPreview) > 100 {
				contentPreview = contentPreview[:100] + "..."
			}
			slog.Info("message in request",
				"component", "models.handler",
				"index", i,
				"role", msg.Role,
				"content_len", len(msg.Content),
				"content_preview", contentPreview,
			)
		}

		// Default model resolution: agent default → global default → error
		if req.Model == "" || req.Model == "default" {
			if deps.AgentLookup != nil {
				if ac := deps.AgentLookup(agentID); ac != nil && ac.DefaultModel != "" {
					req.Model = ac.DefaultModel
				}
			}
			if (req.Model == "" || req.Model == "default") && deps.DefaultModelLookup != nil {
				if dm := deps.DefaultModelLookup(); dm != "" {
					req.Model = dm
				}
			}
			if req.Model == "" || req.Model == "default" {
				writeError(w, http.StatusBadRequest, "model is required")
				return
			}
		}

		if len(req.Messages) == 0 {
			writeError(w, http.StatusBadRequest, "messages is required")
			return
		}

		// Per-agent budget enforcement
		if deps.BudgetChecker != nil && deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil && ac.Budget != nil {
				budget := ac.Budget
				if budget.DailyUSD > 0 || budget.WeeklyUSD > 0 || budget.MonthlyUSD > 0 {
					spend, err := deps.BudgetChecker.GetSpend(agentID)
					if err == nil && spend != nil {
						exceeded := false
						reason := ""
						if budget.DailyUSD > 0 && spend.DailyUSD >= budget.DailyUSD {
							exceeded = true
							reason = fmt.Sprintf("daily budget exceeded ($%.2f/$%.2f)", spend.DailyUSD, budget.DailyUSD)
						} else if budget.WeeklyUSD > 0 && spend.WeeklyUSD >= budget.WeeklyUSD {
							exceeded = true
							reason = fmt.Sprintf("weekly budget exceeded ($%.2f/$%.2f)", spend.WeeklyUSD, budget.WeeklyUSD)
						} else if budget.MonthlyUSD > 0 && spend.MonthlyUSD >= budget.MonthlyUSD {
							exceeded = true
							reason = fmt.Sprintf("monthly budget exceeded ($%.2f/$%.2f)", spend.MonthlyUSD, budget.MonthlyUSD)
						}
						if exceeded {
							action := budget.Action
							if action == "" {
								action = "defer"
							}
							decision := "budget_exceeded"
							httpStatus := http.StatusTooManyRequests // 429 for defer
							if action == "block" {
								httpStatus = http.StatusForbidden
							}
							// Audit gets detailed reason; agent gets generic message
							recordFailedModelCall(deps, requestID, agentID, req.Model, "", "", start, decision, reason, identitySource)
							writeError(w, httpStatus, "budget exceeded for agent")
							return
						}
					}
				}
			}
		}

		// Phase 2: Per-team budget enforcement (cascading — after agent check)
		if deps.TeamBudgetLookup != nil && deps.BudgetChecker != nil && deps.AgentLookup != nil {
			if ac := deps.AgentLookup(agentID); ac != nil && ac.OrgID != "" {
				if tb := deps.TeamBudgetLookup(ac.OrgID); tb != nil {
					if tb.DailyUSD > 0 || tb.WeeklyUSD > 0 || tb.MonthlyUSD > 0 {
						spend, err := deps.BudgetChecker.GetTeamSpend(ac.OrgID)
						if err == nil && spend != nil {
							exceeded := false
							reason := ""
							if tb.DailyUSD > 0 && spend.DailyUSD >= tb.DailyUSD {
								exceeded = true
								reason = fmt.Sprintf("team daily budget exceeded ($%.2f/$%.2f)", spend.DailyUSD, tb.DailyUSD)
							} else if tb.WeeklyUSD > 0 && spend.WeeklyUSD >= tb.WeeklyUSD {
								exceeded = true
								reason = fmt.Sprintf("team weekly budget exceeded ($%.2f/$%.2f)", spend.WeeklyUSD, tb.WeeklyUSD)
							} else if tb.MonthlyUSD > 0 && spend.MonthlyUSD >= tb.MonthlyUSD {
								exceeded = true
								reason = fmt.Sprintf("team monthly budget exceeded ($%.2f/$%.2f)", spend.MonthlyUSD, tb.MonthlyUSD)
							}
							if exceeded {
								action := tb.Action
								if action == "" {
									action = "defer"
								}
								httpStatus := http.StatusTooManyRequests
								if action == "block" {
									httpStatus = http.StatusForbidden
								}
								recordFailedModelCall(deps, requestID, agentID, req.Model, "", "", start, "budget_exceeded", reason, identitySource)
								writeError(w, httpStatus, "team budget exceeded")
								return
							}
						}
					}
				}
			}
		}

		// Build agent access filter for resolution — filters (provider, model) pairs
		var agentFilter AgentAccessFilter
		var agentCfg *config.AgentConfig
		var agentTeamID string // Phase 2: for model_usage.team_id
		if deps.AgentLookup != nil {
			agentCfg = deps.AgentLookup(agentID)
			if agentCfg != nil {
				agentTeamID = agentCfg.OrgID
				agentFilter = func(providerName, model string) bool {
					return agentCfg.HasModelAccess(providerName, model)
				}
			}
		}

		// Resolve model → provider chain (primary + fallbacks) with agent filtering
		chain := deps.Registry.ResolveChain(req.Model, agentFilter)
		if len(chain) == 0 {
			// Determine if it's an access issue or a resolution issue
			errMsg := fmt.Sprintf("cannot determine provider for model %q", req.Model)
			status := http.StatusBadRequest
			decision := "error"
			if agentFilter != nil {
				// Check if the model exists on any provider without the agent filter
				unfilteredChain := deps.Registry.ResolveChain(req.Model)
				if len(unfilteredChain) > 0 {
					// Model exists but agent can't access it
					errMsg = buildModelBlockMessage(agentCfg, req.Model)
					status = http.StatusForbidden
					decision = "blocked"
				}
			}
			slog.Warn("model resolution failed", "model", req.Model, "agent", agentID, "decision", decision)
			recordFailedModelCall(deps, requestID, agentID, req.Model, "", "", start, decision, errMsg, identitySource)
			writeError(w, status, errMsg)
			return
		}

		// Session affinity: reorder chain to prefer bound provider
		sessionID := ExtractSessionIDFromHeaders(r.Header.Get)
		var affinityStatus string
		if deps.AffinityStore != nil && sessionID != "" {
			binding := deps.AffinityStore.Lookup(sessionID, req.Model)
			chain, affinityStatus = ReorderChainByAffinity(chain, binding)
			if affinityStatus == "miss" {
				// Bound provider no longer in chain — invalidate stale binding
				deps.AffinityStore.Invalidate(sessionID, req.Model)
			}
		} else {
			affinityStatus = "new"
		}

		// Filter chain by circuit breaker state
		var availableChain []ResolveResult
		for _, c := range chain {
			if deps.CircuitManager != nil {
				cb := deps.CircuitManager.Get(c.Provider.Name)
				if !cb.AllowRequest() {
					slog.Debug("provider circuit open, skipping", "provider", c.Provider.Name, "model", c.Model)
					continue
				}
			}
			availableChain = append(availableChain, c)
		}
		if len(availableChain) == 0 {
			// All providers have open circuits — allow probe on first
			availableChain = chain[:1]
		}

		// Use first available provider for rule evaluation
		resolved := &availableChain[0]

		// Evaluate model governance rules
		if deps.Rules != nil {
			decision := deps.Rules.EvaluateModel(agentID, resolved.Model, resolved.Provider.Name, "")
			switch decision.Action {
			case "block":
				recordFailedModelCall(deps, requestID, agentID, resolved.Model,
					resolved.RequestedModel, resolved.Provider.Name, start, "blocked", decision.Reason, identitySource)
				writeError(w, http.StatusForbidden, "model call blocked: "+decision.Reason)
				return
			case "rate_limited":
				recordFailedModelCall(deps, requestID, agentID, resolved.Model,
					resolved.RequestedModel, resolved.Provider.Name, start, "rate_limited", decision.Reason, identitySource)
				writeError(w, http.StatusTooManyRequests, decision.Reason)
				return
			}
		}

		// PII detection on prompt messages (user messages only, skip system + assistant)
		var signals []SignalEntry
		if deps.Scanner != nil {
			for _, msg := range req.Messages {
				if msg.Role != "user" {
					continue // skip system prompt and assistant turns
				}
				text := msg.ContentString()
				if text != "" {
					signals = append(signals, deps.Scanner.ScanText(text)...)
				}
			}
		}

		// Streaming path — uses first available provider (no fallback retry for streams)
		if req.Stream {
			streamOutbound := resolved.Provider.MapModel(resolved.Model)
			req.Model = streamOutbound
			applyRequestOverrides(&req, resolved.Provider.RequestOverrides)
			streamOutboundForAudit := ""
			if streamOutbound != resolved.Model {
				streamOutboundForAudit = streamOutbound
			}
			handleStream(w, r, deps, resolved, &req, requestID, agentID, identitySource, start, signals, streamOutboundForAudit, body)
			return
		}

		// Non-streaming: try chain with classified retry + fallback
		retryCfg := DefaultRetryConfig()
		if deps.RetryConfig != nil {
			retryCfg = *deps.RetryConfig
		}
		var resp *ChatCompletionResponse
		var lastErr error
		var usedProvider *ResolveResult
		var outboundModel string
		var totalAttempts int

		for i, candidate := range availableChain {
			deadKeys := newRequestDeadKeys()
			providerSuccess := false

			// Inner retry loop: retry within same provider on transient errors
			for attempt := 0; attempt <= retryCfg.MaxRetries; attempt++ {
				totalAttempts++
				outboundModel = candidate.Provider.MapModel(candidate.Model)
				req.Model = outboundModel
				if attempt == 0 {
					req.Extra = nil
					applyRequestOverrides(&req, candidate.Provider.RequestOverrides)
				}

				// Select credential (with dead-key exclusion)
				callCtx := r.Context()
				var usedCredID string
				if deps.CredentialPool != nil && deps.CredentialPool.HasCredentials(candidate.Provider.Name) {
					credID, apiKey := deps.CredentialPool.SelectCredentialWithOptions(candidate.Provider.Name, "", deadKeys)
					if apiKey != "" {
						callCtx = context.WithValue(callCtx, CredentialOverrideKey, apiKey)
						usedCredID = credID
					}
				}

				resp, lastErr = candidate.Adapter.Complete(callCtx, &req)
				if lastErr == nil {
					usedProvider = &availableChain[i]
					if usedCredID != "" && deps.CredentialPool != nil {
						deps.CredentialPool.RecordSuccess(usedCredID)
					}
					if deps.CircuitManager != nil {
						deps.CircuitManager.Get(candidate.Provider.Name).RecordSuccess()
					}
					// Bind affinity on success
					if deps.AffinityStore != nil && sessionID != "" {
						deps.AffinityStore.Bind(sessionID, req.Model, candidate.Provider.Name, usedCredID)
					}
					providerSuccess = true
					break
				}

				// Classify the failure
				pe, _ := lastErr.(*ProviderError)
				var body string
				var statusCode int
				if pe != nil {
					body = pe.Body
					statusCode = pe.StatusCode
				}
				failClass := ClassifyError(lastErr, statusCode, body)

				slog.Debug("model call failed",
					"provider", candidate.Provider.Name, "model", candidate.Model,
					"attempt", attempt+1, "failure_class", failClass.String(),
					"error", lastErr)

				switch failClass {
				case FailurePermanentRequest, FailureContentFiltered:
					// Fail immediately — no retry, no fallback
					usedProvider = &availableChain[i]
					goto doneRetrying

				case FailurePermanentKey:
					// Mark this key dead for this request, try next key
					if usedCredID != "" {
						deadKeys.MarkDead(usedCredID)
					}
					if deps.CircuitManager != nil {
						deps.CircuitManager.Get(candidate.Provider.Name).RecordFailure()
					}
					continue // next attempt with different key

				case FailureRateLimited:
					// Mark credential rate-limited, try next key
					if usedCredID != "" && deps.CredentialPool != nil {
						deps.CredentialPool.MarkRateLimited(usedCredID)
					}
					continue // next attempt with different key

				case FailureTransient:
					// Record circuit failure and backoff before retry
					if deps.CircuitManager != nil {
						deps.CircuitManager.Get(candidate.Provider.Name).RecordFailure()
					}
					if attempt < retryCfg.MaxRetries {
						backoff := retryCfg.Backoff.Duration(attempt)
						slog.Debug("transient error, backing off",
							"provider", candidate.Provider.Name,
							"attempt", attempt+1, "backoff", backoff)
						time.Sleep(backoff)
					}
					continue // retry same provider
				}
			}

			if providerSuccess {
				break
			}

			// Provider exhausted — log and try next provider in chain
			if i < len(availableChain)-1 {
				slog.Warn("provider exhausted retries, trying fallback",
					"provider", candidate.Provider.Name, "model", candidate.Model,
					"attempts", totalAttempts, "error", lastErr,
					"next_provider", availableChain[i+1].Provider.Name)
			}
		}
	doneRetrying:
		if usedProvider == nil {
			usedProvider = &availableChain[len(availableChain)-1]
		}
		resolved = usedProvider
		latencyMs := int(time.Since(start).Milliseconds())

		if lastErr != nil {
			slog.Error("provider call failed",
				"provider", resolved.Provider.Name,
				"model", resolved.Model,
				"agent", agentID,
				"error", lastErr,
				"latency_ms", latencyMs)

			httpStatus := http.StatusBadGateway
			if pe, ok := lastErr.(*ProviderError); ok {
				httpStatus = pe.StatusCode
			}

			recordFailedModelCall(deps, requestID, agentID, resolved.Model,
				resolved.RequestedModel, resolved.Provider.Name, start, "error", lastErr.Error(), identitySource)

			clientMsg := "model provider returned an error"
			if pe, ok := lastErr.(*ProviderError); ok {
				clientMsg = fmt.Sprintf("model provider returned HTTP %d", pe.StatusCode)
			}
			writeError(w, httpStatus, clientMsg)
			return
		}

		// Calculate cost
		var costUSD float64
		if resp.Usage != nil {
			costUSD = deps.CostCalculator.Calculate(resolved.Model, string(resolved.Provider.Type), resp.Usage)
		}

		// Record usage — outboundModel only set when it differs from canonical
		outboundForAudit := ""
		if outboundModel != resolved.Model {
			outboundForAudit = outboundModel
		}
		usageRecord := &ModelUsageRecord{
			Timestamp:        start,
			RequestID:        requestID,
			AgentID:          agentID,
			TeamID:           agentTeamID,
			Provider:         resolved.Provider.Name,
			Model:            resolved.Model,
			RequestedModel:   resolved.RequestedModel,
			OutboundModel:    outboundForAudit,
			EstimatedCostUSD: costUSD,
			LatencyMs:        latencyMs,
			Status:           "success",
			BillingMode:      "api-key",
		}
		if resp.Usage != nil {
			usageRecord.InputTokens = resp.Usage.PromptTokens
			usageRecord.OutputTokens = resp.Usage.CompletionTokens
			usageRecord.CachedTokens = resp.Usage.CachedTokens
		}
		if deps.UsageStore != nil {
			if err := deps.UsageStore.RecordModelUsage(usageRecord); err != nil {
				slog.Error("failed to record model usage", "error", err)
			}
		}

		// Phase 1: Extract framework metadata for multi-framework audit display
		frameworkType, contextID, groupingType, isSystemCall, retrySeq := parseOpenAIFrameworkContext(body)

		// Emit event for audit + SSE
		if deps.OnModelCall != nil {
			event := ModelCallEvent{
				Timestamp:      start.UTC(),
				RequestID:      requestID,
				AgentID:        agentID,
				OrgID:          agentTeamID,
				Model:          resolved.Model,
				OutboundModel:  outboundForAudit,
				Provider:       resolved.Provider.Name,
				Decision:       "allowed",
				LatencyMs:      latencyMs,
				CostUSD:        costUSD,
				IdentitySource: identitySource,
				Signals:        signals,
				OutcomeStatus:  "SUCCESS",
				BillingMode:    "api-key", // OpenAI path always injects gateway credentials
				// Phase 1: Framework metadata
				FrameworkType: frameworkType,
				SessionID:     "agent:" + agentID, // OpenAI path uses agent identity (no session header)
				ContextID:     contextID,
				GroupingType:  groupingType,
				IsSystemCall:  isSystemCall,
				RetrySequence: retrySeq,
			}
			if resp.Usage != nil {
				event.InputTokens = resp.Usage.PromptTokens
				event.OutputTokens = resp.Usage.CompletionTokens
				event.CachedTokens = resp.Usage.CachedTokens
			}
			deps.OnModelCall(event)
		}

		slog.Info("model call completed",
			"agent", agentID,
			"model", resolved.Model,
			"provider", resolved.Provider.Name,
			"latency_ms", latencyMs,
			"cost_usd", fmt.Sprintf("%.6f", costUSD))

		// Set retry/fallback/affinity response headers
		if totalAttempts > 1 {
			w.Header().Set("X-Recall-Retry-Count", fmt.Sprintf("%d", totalAttempts-1))
		}
		if resolved.Provider.Name != availableChain[0].Provider.Name {
			w.Header().Set("X-Recall-Fallback-Provider", resolved.Provider.Name)
		}
		if affinityStatus != "" {
			w.Header().Set("X-Recall-Session-Affinity", affinityStatus)
		}
		w.Header().Set("X-Recall-Session-Provider", resolved.Provider.Name)

		// Return response
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
}

func handleStream(w http.ResponseWriter, r *http.Request, deps HandlerDeps, resolved *ResolveResult, req *ChatCompletionRequest, requestID, agentID, identitySource string, start time.Time, signals []SignalEntry, outboundModel ...interface{}) {
	// Extract outbound model and body from varargs
	var streamOutbound string
	var requestBody []byte
	if len(outboundModel) > 0 {
		if s, ok := outboundModel[0].(string); ok {
			streamOutbound = s
		}
	}
	if len(outboundModel) > 1 {
		if b, ok := outboundModel[1].([]byte); ok {
			requestBody = b
		}
	}
	// Set SSE headers before first write
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported by server")
		return
	}

	// Inject credential from pool if available
	streamCtx := r.Context()
	if deps.CredentialPool != nil && deps.CredentialPool.HasCredentials(resolved.Provider.Name) {
		_, apiKey := deps.CredentialPool.SelectCredential(resolved.Provider.Name)
		if apiKey != "" {
			streamCtx = context.WithValue(streamCtx, CredentialOverrideKey, apiKey)
		}
	}

	usage, err := resolved.Adapter.StreamComplete(streamCtx, req, func(chunk []byte) error {
		_, writeErr := w.Write(chunk)
		if writeErr != nil {
			return writeErr
		}
		flusher.Flush()
		return nil
	})

	latencyMs := int(time.Since(start).Milliseconds())

	if err != nil {
		slog.Error("streaming provider call failed",
			"provider", resolved.Provider.Name,
			"model", resolved.Model,
			"agent", agentID,
			"error", err,
			"latency_ms", latencyMs)

		recordFailedModelCall(deps, requestID, agentID, resolved.Model,
			resolved.RequestedModel, resolved.Provider.Name, start, "error", err.Error(), identitySource)
		return
	}

	// Calculate cost from accumulated usage
	var costUSD float64
	outboundForAudit := streamOutbound
	// Resolve agent's team_id for model_usage record
	var streamTeamID string
	if deps.AgentLookup != nil {
		if ac := deps.AgentLookup(agentID); ac != nil {
			streamTeamID = ac.OrgID
		}
	}
	usageRecord := &ModelUsageRecord{
		Timestamp:      start,
		RequestID:      requestID,
		AgentID:        agentID,
		TeamID:         streamTeamID,
		Provider:       resolved.Provider.Name,
		Model:          resolved.Model,
		RequestedModel: resolved.RequestedModel,
		OutboundModel:  outboundForAudit,
		LatencyMs:      latencyMs,
		Streaming:      true,
		Status:         "success",
		BillingMode:    "api-key",
	}

	if usage != nil {
		costUSD = deps.CostCalculator.Calculate(resolved.Model, string(resolved.Provider.Type), usage)
		usageRecord.InputTokens = usage.PromptTokens
		usageRecord.OutputTokens = usage.CompletionTokens
		usageRecord.CachedTokens = usage.CachedTokens
		usageRecord.EstimatedCostUSD = costUSD
	}

	if deps.UsageStore != nil {
		if err := deps.UsageStore.RecordModelUsage(usageRecord); err != nil {
			slog.Error("failed to record streaming model usage", "error", err)
		}
	}

	// Phase 1: Extract framework metadata for multi-framework audit display
	frameworkType, contextID, groupingType, isSystemCall, retrySeq := func() (string, string, string, bool, int) {
		if len(requestBody) > 0 {
			return parseOpenAIFrameworkContext(requestBody)
		}
		return "unknown", "", "conversation_turn", false, 0
	}()

	if deps.OnModelCall != nil {
		event := ModelCallEvent{
			Timestamp:      start.UTC(),
			RequestID:      requestID,
			AgentID:        agentID,
			OrgID:          streamTeamID,
			Model:          resolved.Model,
			OutboundModel:  outboundForAudit,
			Provider:       resolved.Provider.Name,
			Decision:       "allowed",
			LatencyMs:      latencyMs,
			CostUSD:        costUSD,
			IdentitySource: identitySource,
			Signals:        signals,
			OutcomeStatus:  "SUCCESS",
			BillingMode:    "api-key", // OpenAI path always injects gateway credentials
			// Phase 1: Framework metadata
			FrameworkType: frameworkType,
			SessionID:     "agent:" + agentID, // OpenAI path uses agent identity (no session header)
			ContextID:     contextID,
			GroupingType:  groupingType,
			IsSystemCall:  isSystemCall,
			RetrySequence: retrySeq,
		}
		if usage != nil {
			event.InputTokens = usage.PromptTokens
			event.OutputTokens = usage.CompletionTokens
			event.CachedTokens = usage.CachedTokens
		}
		deps.OnModelCall(event)
	}

	slog.Info("streaming model call completed",
		"agent", agentID,
		"model", resolved.Model,
		"provider", resolved.Provider.Name,
		"latency_ms", latencyMs,
		"cost_usd", fmt.Sprintf("%.6f", costUSD))
}

func recordFailedModelCall(deps HandlerDeps, requestID, agentID, model, requestedModel, provider string, start time.Time, status, errMsg, identitySource string) {
	latencyMs := int(time.Since(start).Milliseconds())

	if requestedModel == "" {
		requestedModel = model
	}

	// Resolve agent's team_id for model_usage record
	var teamID string
	if deps.AgentLookup != nil {
		if ac := deps.AgentLookup(agentID); ac != nil {
			teamID = ac.OrgID
		}
	}
	usageRecord := &ModelUsageRecord{
		Timestamp:      start,
		RequestID:      requestID,
		AgentID:        agentID,
		TeamID:         teamID,
		Provider:       provider,
		Model:          model,
		RequestedModel: requestedModel,
		LatencyMs:      latencyMs,
		Status:         status,
		ErrorMessage:   errMsg,
		BillingMode:    "api-key",
	}
	if deps.UsageStore != nil {
		deps.UsageStore.RecordModelUsage(usageRecord) //nolint:errcheck
	}

	if deps.OnModelCall != nil {
		// Distinguish transport errors (never reached provider) from provider failures
		outcomeStatus := "ERROR"
		if status == "blocked" || status == "budget_exceeded" || status == "error" {
			// "error" status from provider HTTP errors = FAILURE (reached provider, got error)
			// "blocked"/"budget_exceeded" = not applicable (never forwarded)
			if status == "error" {
				outcomeStatus = "FAILURE"
			} else {
				outcomeStatus = "" // blocked/budget — not forwarded
			}
		}
		deps.OnModelCall(ModelCallEvent{
			Timestamp:      start.UTC(),
			RequestID:      requestID,
			AgentID:        agentID,
			OrgID:          teamID, // resolved earlier in recordFailedModelCall
			Model:          model,
			Provider:       provider,
			Decision:       "error",
			DecisionReason: errMsg,
			LatencyMs:      latencyMs,
			IsError:        true,
			ErrorMessage:   errMsg,
			IdentitySource: identitySource,
			OutcomeStatus:  outcomeStatus,
		})
	}
}

// applyRequestOverrides merges provider-level overrides into the request.
// Provider values win over client-sent values (shallow merge).
func applyRequestOverrides(req *ChatCompletionRequest, overrides map[string]any) {
	if len(overrides) == 0 {
		return
	}
	if req.Extra == nil {
		req.Extra = make(map[string]any)
	}
	for k, v := range overrides {
		req.Extra[k] = v
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    "invalid_request_error",
		},
	})
}

// parseOpenAIFrameworkContext extracts framework context from OpenAI request body
// using the canonical framework.ParseOpenAIContext() implementation.
// Returns "unknown" as framework — provider identity is set separately via resolved.Provider.Name.
func parseOpenAIFrameworkContext(body []byte) (string, string, string, bool, int) {
	fctx := framework.ParseOpenAIContext(body)
	return "unknown", fctx.ContextID, fctx.GroupingType, fctx.IsSystemCall, 0
}
