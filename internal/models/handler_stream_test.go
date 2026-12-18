package models

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler_StreamingCall(t *testing.T) {
	store := &mockUsageStore{}
	var eventReceived *ModelCallEvent

	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: NewCostCalculator(),
		UsageStore:     store,
		AgentResolver:  func(_ *http.Request) (string, string) { return "stream-agent", "bearer-token" },
		OnModelCall: func(e ModelCallEvent) {
			eventReceived = &e
		},
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hello"}],"stream":true}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	// Verify SSE content type
	ct := w.Header().Get("Content-Type")
	if ct != "text/event-stream" {
		t.Errorf("content-type = %q, want text/event-stream", ct)
	}

	// Verify SSE body contains data lines
	respBody := w.Body.String()
	if !strings.Contains(respBody, "data: ") {
		t.Errorf("response should contain SSE data lines, got: %s", respBody)
	}
	if !strings.Contains(respBody, "[DONE]") {
		t.Errorf("response should contain [DONE], got: %s", respBody)
	}

	// Verify usage was recorded
	if len(store.records) != 1 {
		t.Fatalf("got %d usage records, want 1", len(store.records))
	}
	rec := store.records[0]
	if !rec.Streaming {
		t.Error("usage record should have streaming=true")
	}
	if rec.Status != "success" {
		t.Errorf("status = %q, want success", rec.Status)
	}
	if rec.InputTokens != 5 {
		t.Errorf("input_tokens = %d, want 5 (from mock)", rec.InputTokens)
	}

	// Verify event callback
	if eventReceived == nil {
		t.Fatal("OnModelCall not called for streaming")
	}
	if eventReceived.Decision != "allowed" {
		t.Errorf("event decision = %q", eventReceived.Decision)
	}
}

func TestHandler_PIIDetection(t *testing.T) {
	store := &mockUsageStore{}
	var eventSignals []SignalEntry

	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	scanner := ScannerFunc(func(text string) []SignalEntry {
		if strings.Contains(text, "123-45-6789") {
			return []SignalEntry{{
				Name:     "ssn_detected",
				Category: "pii",
				Severity: "high",
				Message:  "SSN pattern found",
			}}
		}
		return nil
	})

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: NewCostCalculator(),
		UsageStore:     store,
		Scanner:        scanner,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
		OnModelCall: func(e ModelCallEvent) {
			eventSignals = e.Signals
		},
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"My SSN is 123-45-6789"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	// Verify signals were captured
	if len(eventSignals) != 1 {
		t.Fatalf("signals = %d, want 1", len(eventSignals))
	}
	if eventSignals[0].Name != "ssn_detected" {
		t.Errorf("signal name = %q", eventSignals[0].Name)
	}
	if eventSignals[0].Category != "pii" {
		t.Errorf("signal category = %q", eventSignals[0].Category)
	}
}

func TestHandler_ModelRuleBlocks(t *testing.T) {
	store := &mockUsageStore{}

	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	blocker := &mockRuleEvaluator{decision: RuleDecision{
		Action: "block",
		Rule:   0,
		Reason: "model blocked by policy",
	}}

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: NewCostCalculator(),
		UsageStore:     store,
		Rules:          blocker,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}

	// Verify blocked call recorded in usage
	if len(store.records) != 1 {
		t.Fatalf("records = %d", len(store.records))
	}
	if store.records[0].Status != "blocked" {
		t.Errorf("status = %q, want blocked", store.records[0].Status)
	}
}

func TestHandler_ModelRuleRateLimited(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	limiter := &mockRuleEvaluator{decision: RuleDecision{
		Action: "rate_limited",
		Rule:   0,
		Reason: "rate limit exceeded: 10/h",
	}}

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: NewCostCalculator(),
		UsageStore:     &mockUsageStore{},
		Rules:          limiter,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", w.Code)
	}

	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	errObj := resp["error"].(map[string]any)
	if !strings.Contains(errObj["message"].(string), "rate limit") {
		t.Errorf("error = %q, should mention rate limit", errObj["message"])
	}
}

func TestHandler_ModelRuleAllowsThrough(t *testing.T) {
	store := &mockUsageStore{}
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	allower := &mockRuleEvaluator{decision: RuleDecision{
		Action: "allow",
		Rule:   0,
	}}

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: NewCostCalculator(),
		UsageStore:     store,
		Rules:          allower,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// Should pass through to provider (mock returns 200)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if len(store.records) != 1 {
		t.Fatalf("records = %d", len(store.records))
	}
	if store.records[0].Status != "success" {
		t.Errorf("status = %q, want success", store.records[0].Status)
	}
}

// mockRuleEvaluator always returns a fixed decision.
type mockRuleEvaluator struct {
	decision RuleDecision
}

func (m *mockRuleEvaluator) EvaluateModel(_, _, _, _ string) RuleDecision {
	return m.decision
}
