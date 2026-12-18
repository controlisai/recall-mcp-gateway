package models

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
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
	Signals        []SignalEntry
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

// HandlerDeps holds dependencies for the chat completions handler.
type HandlerDeps struct {
	Registry       *Registry
	CostCalculator *CostCalculator
	UsageStore     UsageRecorder
	AgentResolver  AgentResolver
	OnModelCall    EventCallback    // optional: audit + SSE
	Scanner        ContentScanner   // optional: PII detection on prompts
	Rules          RuleEvaluator    // optional: model governance rules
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

		// Parse request body
		body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20)) // 10MB limit
		if err != nil {
			writeError(w, http.StatusBadRequest, "failed to read request body")
			return
		}

		var req ChatCompletionRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}

		if req.Model == "" {
			writeError(w, http.StatusBadRequest, "model is required")
			return
		}

		if len(req.Messages) == 0 {
			writeError(w, http.StatusBadRequest, "messages is required")
			return
		}

		// Resolve model → provider
		resolved, err := deps.Registry.Resolve(req.Model)
		if err != nil {
			slog.Warn("model resolution failed", "model", req.Model, "agent", agentID, "error", err)
			recordFailedModelCall(deps, requestID, agentID, req.Model, "", "", start, "error", err.Error(), identitySource)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		// Update the model in the request to the resolved name
		req.Model = resolved.Model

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
			// "allow" or no matching rule — continue
		}

		// PII detection on prompt messages
		var signals []SignalEntry
		if deps.Scanner != nil {
			for _, msg := range req.Messages {
				text := msg.ContentString()
				if text != "" {
					signals = append(signals, deps.Scanner.ScanText(text)...)
				}
			}
		}

		// Streaming path
		if req.Stream {
			handleStream(w, r, deps, resolved, &req, requestID, agentID, identitySource, start, signals)
			return
		}

		// Non-streaming: call the provider
		resp, err := resolved.Adapter.Complete(r.Context(), &req)
		latencyMs := int(time.Since(start).Milliseconds())

		if err != nil {
			slog.Error("provider call failed",
				"provider", resolved.Provider.Name,
				"model", resolved.Model,
				"agent", agentID,
				"error", err,
				"latency_ms", latencyMs)

			status := "error"
			httpStatus := http.StatusBadGateway
			if pe, ok := err.(*ProviderError); ok {
				httpStatus = pe.StatusCode
			}

			recordFailedModelCall(deps, requestID, agentID, resolved.Model,
				resolved.RequestedModel, resolved.Provider.Name, start, status, err.Error(), identitySource)

			// Sanitize: don't expose raw provider error body to client
			clientMsg := "model provider returned an error"
			if pe, ok := err.(*ProviderError); ok {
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

		// Record usage
		usageRecord := &ModelUsageRecord{
			Timestamp:        start,
			RequestID:        requestID,
			AgentID:          agentID,
			Provider:         resolved.Provider.Name,
			Model:            resolved.Model,
			RequestedModel:   resolved.RequestedModel,
			EstimatedCostUSD: costUSD,
			LatencyMs:        latencyMs,
			Status:           "success",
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

		// Emit event for audit + SSE
		if deps.OnModelCall != nil {
			event := ModelCallEvent{
				Timestamp:      start.UTC(),
				RequestID:      requestID,
				AgentID:        agentID,
				Model:          resolved.Model,
				Provider:       resolved.Provider.Name,
				Decision:       "allowed",
				LatencyMs:      latencyMs,
				CostUSD:        costUSD,
				IdentitySource: identitySource,
				Signals:        signals,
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

		// Return response
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
}

func handleStream(w http.ResponseWriter, r *http.Request, deps HandlerDeps, resolved *ResolveResult, req *ChatCompletionRequest, requestID, agentID, identitySource string, start time.Time, signals []SignalEntry) {
	// Set SSE headers before first write
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported by server")
		return
	}

	usage, err := resolved.Adapter.StreamComplete(r.Context(), req, func(chunk []byte) error {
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
	usageRecord := &ModelUsageRecord{
		Timestamp:      start,
		RequestID:      requestID,
		AgentID:        agentID,
		Provider:       resolved.Provider.Name,
		Model:          resolved.Model,
		RequestedModel: resolved.RequestedModel,
		LatencyMs:      latencyMs,
		Streaming:      true,
		Status:         "success",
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

	if deps.OnModelCall != nil {
		event := ModelCallEvent{
			Timestamp:      start.UTC(),
			RequestID:      requestID,
			AgentID:        agentID,
			Model:          resolved.Model,
			Provider:       resolved.Provider.Name,
			Decision:       "allowed",
			LatencyMs:      latencyMs,
			CostUSD:        costUSD,
			IdentitySource: identitySource,
			Signals:        signals,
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

	usageRecord := &ModelUsageRecord{
		Timestamp:      start,
		RequestID:      requestID,
		AgentID:        agentID,
		Provider:       provider,
		Model:          model,
		RequestedModel: requestedModel,
		LatencyMs:      latencyMs,
		Status:         status,
		ErrorMessage:   errMsg,
	}
	if deps.UsageStore != nil {
		deps.UsageStore.RecordModelUsage(usageRecord) //nolint:errcheck
	}

	if deps.OnModelCall != nil {
		deps.OnModelCall(ModelCallEvent{
			Timestamp:      start.UTC(),
			RequestID:      requestID,
			AgentID:        agentID,
			Model:          model,
			Provider:       provider,
			Decision:       "error",
			DecisionReason: errMsg,
			LatencyMs:      latencyMs,
			IsError:        true,
			ErrorMessage:   errMsg,
			IdentitySource: identitySource,
		})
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
