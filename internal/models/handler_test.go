package models

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type mockUsageStore struct {
	records []*ModelUsageRecord
}

func (m *mockUsageStore) RecordModelUsage(r *ModelUsageRecord) error {
	m.records = append(m.records, r)
	return nil
}

func TestHandler_MissingModel(t *testing.T) {
	deps := HandlerDeps{
		Registry:       NewRegistry(),
		CostCalculator: NewCostCalculator(),
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"messages":[{"role":"user","content":"hello"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	var resp map[string]any
	json.Unmarshal(w.Body.Bytes(), &resp)
	errObj := resp["error"].(map[string]any)
	if !strings.Contains(errObj["message"].(string), "model is required") {
		t.Errorf("error message = %q, want 'model is required'", errObj["message"])
	}
}

func TestHandler_MissingMessages(t *testing.T) {
	deps := HandlerDeps{
		Registry:       NewRegistry(),
		CostCalculator: NewCostCalculator(),
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o"}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_StreamingRejected(t *testing.T) {
	deps := HandlerDeps{
		Registry:       NewRegistry(),
		CostCalculator: NewCostCalculator(),
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}],"stream":true}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_MethodNotAllowed(t *testing.T) {
	deps := HandlerDeps{
		Registry:       NewRegistry(),
		CostCalculator: NewCostCalculator(),
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	req := httptest.NewRequest("GET", "/v1/chat/completions", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandler_InvalidJSON(t *testing.T) {
	deps := HandlerDeps{
		Registry:       NewRegistry(),
		CostCalculator: NewCostCalculator(),
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("{invalid"))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_UnknownModel(t *testing.T) {
	store := &mockUsageStore{}
	deps := HandlerDeps{
		Registry:       newTestRegistry(),
		CostCalculator: NewCostCalculator(),
		UsageStore:     store,
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "test" },
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"unknown-model","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHandler_SuccessfulCall(t *testing.T) {
	store := &mockUsageStore{}
	var eventReceived *ModelCallEvent

	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00},
	})

	deps := HandlerDeps{
		Registry:       r,
		CostCalculator: calc,
		UsageStore:     store,
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "bearer-token" },
		OnModelCall: func(event ModelCallEvent) {
			eventReceived = &event
		},
	}
	handler := ChatCompletionsHandler(deps)

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hello"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d, body = %s", w.Code, http.StatusOK, w.Body.String())
	}

	// Verify usage was recorded
	if len(store.records) != 1 {
		t.Fatalf("got %d usage records, want 1", len(store.records))
	}
	rec := store.records[0]
	if rec.AgentID != "test-agent" {
		t.Errorf("agent_id = %q, want test-agent", rec.AgentID)
	}
	if rec.Model != "gpt-4o" {
		t.Errorf("model = %q, want gpt-4o", rec.Model)
	}
	if rec.Provider != "openai-prod" {
		t.Errorf("provider = %q, want openai-prod", rec.Provider)
	}
	if rec.Status != "success" {
		t.Errorf("status = %q, want success", rec.Status)
	}

	// Verify event callback
	if eventReceived == nil {
		t.Fatal("OnModelCall not called")
	}
	if eventReceived.Decision != "allowed" {
		t.Errorf("event decision = %q, want allowed", eventReceived.Decision)
	}
	if eventReceived.AgentID != "test-agent" {
		t.Errorf("event agent = %q, want test-agent", eventReceived.AgentID)
	}
}
