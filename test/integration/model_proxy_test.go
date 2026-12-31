package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/admin"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
	"github.com/controlisai/recall-mcp-gateway/internal/models"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
	modelopenai "github.com/controlisai/recall-mcp-gateway/internal/models/openai"
	modelanthropic "github.com/controlisai/recall-mcp-gateway/internal/models/anthropic"
	modelollama "github.com/controlisai/recall-mcp-gateway/internal/models/ollama"
	"github.com/controlisai/recall-mcp-gateway/internal/store"
)

// mockLLMServer starts a mock OpenAI-compatible API server.
func mockLLMServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var req models.ChatCompletionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		resp := models.ChatCompletionResponse{
			ID:      "chatcmpl-test-123",
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   req.Model,
			Choices: []models.Choice{{
				Index: 0,
				Message: models.ChatMessage{
					Role:    "assistant",
					Content: json.RawMessage(`"Hello from mock LLM"`),
				},
				FinishReason: "stop",
			}},
			Usage: &models.Usage{
				PromptTokens:     15,
				CompletionTokens: 8,
				TotalTokens:      23,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

// mockAnthropicServer starts a mock Anthropic Messages API server.
func mockAnthropicServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify Anthropic-specific headers
		if r.Header.Get("x-api-key") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing x-api-key"})
			return
		}
		if r.Header.Get("anthropic-version") == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing anthropic-version"})
			return
		}

		resp := map[string]any{
			"id":    "msg-test-456",
			"type":  "message",
			"role":  "assistant",
			"model": "claude-sonnet-4-5-20250514",
			"content": []map[string]string{
				{"type": "text", "text": "Hello from mock Anthropic"},
			},
			"stop_reason": "end_turn",
			"usage": map[string]int{
				"input_tokens":  20,
				"output_tokens": 10,
			},
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
}

// setupTestDB creates a temporary gateway DB for testing.
func setupTestDB(t *testing.T) *store.GatewayDB {
	t.Helper()
	dbPath := t.TempDir() + "/test-gateway.db"
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// setupTestRegistry creates a registry with all adapter factories registered.
func setupTestRegistry() *models.Registry {
	r := models.NewRegistry()
	r.RegisterFactory(models.ProviderOpenAI, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
		return modelopenai.New(cfg, client)
	})
	r.RegisterFactory(models.ProviderAnthropic, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
		return modelanthropic.New(cfg, client)
	})
	r.RegisterFactory(models.ProviderOllama, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
		return modelollama.New(cfg, client)
	})
	return r
}

// --- Config Tests ---

func TestModelConfig_ParseProviders(t *testing.T) {
	yaml := `
proxy:
  port: 9090
servers:
  - name: test
    transport: stdio
    command: echo
providers:
  - name: openai-prod
    type: openai
    api_key: sk-test-123
    is_default: true
  - name: anthropic-prod
    type: anthropic
    api_key: sk-ant-test
    is_default: true
`
	cfg, err := config.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 {
		t.Fatalf("providers = %d, want 2", len(cfg.Providers))
	}
	if cfg.Providers[0].Name != "openai-prod" {
		t.Errorf("provider[0].name = %q", cfg.Providers[0].Name)
	}
	if cfg.Providers[0].Type != "openai" {
		t.Errorf("provider[0].type = %q", cfg.Providers[0].Type)
	}
	if !cfg.Providers[0].IsDefault {
		t.Error("provider[0].is_default should be true")
	}
}

func TestModelConfig_ProviderEnabledDefault(t *testing.T) {
	yaml := `
proxy:
  port: 9090
servers: []
providers:
  - name: test
    type: openai
`
	cfg, err := config.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	// Enabled should default to true when not set
	if !cfg.Providers[0].IsEnabled() {
		t.Error("provider should be enabled by default")
	}
}

// --- DB Seeding Tests ---

func TestSeedProviders_FirstRun(t *testing.T) {
	db := setupTestDB(t)

	providers := []config.ModelProviderConfig{
		{Name: "openai-test", Type: "openai", APIKey: "sk-test", IsDefault: true},
		{Name: "anthropic-test", Type: "anthropic", APIKey: "sk-ant-test"},
	}
	count := db.SeedProviders(providers)
	if count != 2 {
		t.Errorf("seeded = %d, want 2", count)
	}

	// Second call should seed nothing (table not empty)
	count2 := db.SeedProviders(providers)
	if count2 != 0 {
		t.Errorf("second seed = %d, want 0", count2)
	}
}

func TestSeedModelPricing_BuiltinPrices(t *testing.T) {
	db := setupTestDB(t)
	count := db.SeedModelPricing()
	if count == 0 {
		t.Error("expected built-in prices to be seeded")
	}

	pricing, err := db.LoadModelPricing()
	if err != nil {
		t.Fatal(err)
	}
	if len(pricing) == 0 {
		t.Error("no pricing loaded after seeding")
	}

	// Verify a known price exists
	found := false
	for _, p := range pricing {
		if p.Model == "gpt-4o" && p.ProviderType == "openai" {
			found = true
			if p.InputPerMillion <= 0 {
				t.Error("gpt-4o input price should be > 0")
			}
			if p.Source != "builtin" {
				t.Errorf("source = %q, want builtin", p.Source)
			}
		}
	}
	if !found {
		t.Error("gpt-4o pricing not found")
	}
}

// --- Provider Store Tests ---

func TestProviderStore_CRUD(t *testing.T) {
	db := setupTestDB(t)

	// Save
	cfg := &models.ProviderConfig{
		Name:      "test-openai",
		Type:      models.ProviderOpenAI,
		BaseURL:   "https://api.openai.com/v1",
		APIKey:    "sk-test-key",
		IsDefault: true,
		Enabled:   true,
		TimeoutMs: 5000,
	}
	if err := db.SaveProvider(cfg); err != nil {
		t.Fatal(err)
	}

	// Load
	providers, err := db.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 {
		t.Fatalf("providers = %d, want 1", len(providers))
	}
	p := providers[0]
	if p.Name != "test-openai" {
		t.Errorf("name = %q", p.Name)
	}
	if p.Type != models.ProviderOpenAI {
		t.Errorf("type = %q", p.Type)
	}
	if !p.IsDefault {
		t.Error("is_default should be true")
	}
	if !p.Enabled {
		t.Error("enabled should be true")
	}

	// Update
	cfg.TimeoutMs = 10000
	if err := db.SaveProvider(cfg); err != nil {
		t.Fatal(err)
	}
	providers, _ = db.LoadProviders()
	if providers[0].TimeoutMs != 10000 {
		t.Errorf("timeout_ms = %d, want 10000", providers[0].TimeoutMs)
	}

	// Delete
	if err := db.DeleteProvider("test-openai"); err != nil {
		t.Fatal(err)
	}
	providers, _ = db.LoadProviders()
	if len(providers) != 0 {
		t.Errorf("providers after delete = %d, want 0", len(providers))
	}
}

// --- Model Usage Store Tests ---

func TestModelUsage_RecordAndQuery(t *testing.T) {
	db := setupTestDB(t)

	record := &models.ModelUsageRecord{
		Timestamp:        time.Now().UTC(),
		RequestID:        "req-001",
		AgentID:          "test-agent",
		Provider:         "openai-prod",
		Model:            "gpt-4o",
		RequestedModel:   "gpt-4o",
		InputTokens:      100,
		OutputTokens:     50,
		EstimatedCostUSD: 0.0075,
		LatencyMs:        250,
		Status:           "success",
	}
	if err := db.RecordModelUsage(record); err != nil {
		t.Fatal(err)
	}

	// Query all
	records, err := db.QueryModelUsage("", "", "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	r := records[0]
	if r.AgentID != "test-agent" {
		t.Errorf("agent_id = %q", r.AgentID)
	}
	if r.InputTokens != 100 {
		t.Errorf("input_tokens = %d", r.InputTokens)
	}

	// Query by agent
	records, _ = db.QueryModelUsage("test-agent", "", "", "", 100)
	if len(records) != 1 {
		t.Errorf("by agent = %d, want 1", len(records))
	}

	// Query by model
	records, _ = db.QueryModelUsage("", "gpt-4o", "", "", 100)
	if len(records) != 1 {
		t.Errorf("by model = %d, want 1", len(records))
	}

	// Query non-existent
	records, _ = db.QueryModelUsage("nobody", "", "", "", 100)
	if len(records) != 0 {
		t.Errorf("by nobody = %d, want 0", len(records))
	}
}

func TestModelUsage_Summary(t *testing.T) {
	db := setupTestDB(t)

	// Insert two records for different agents/models
	for _, r := range []*models.ModelUsageRecord{
		{Timestamp: time.Now().UTC(), RequestID: "r1", AgentID: "agent-a", Provider: "openai", Model: "gpt-4o", InputTokens: 100, OutputTokens: 50, EstimatedCostUSD: 0.01, Status: "success"},
		{Timestamp: time.Now().UTC(), RequestID: "r2", AgentID: "agent-b", Provider: "anthropic", Model: "claude-sonnet", InputTokens: 200, OutputTokens: 100, EstimatedCostUSD: 0.02, Status: "success"},
	} {
		if err := db.RecordModelUsage(r); err != nil {
			t.Fatal(err)
		}
	}

	summary, err := db.ModelUsageSummary("")
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalCalls != 2 {
		t.Errorf("total_calls = %d, want 2", summary.TotalCalls)
	}
	if summary.TotalInputTokens != 300 {
		t.Errorf("total_input_tokens = %d, want 300", summary.TotalInputTokens)
	}
	if len(summary.ByAgent) != 2 {
		t.Errorf("by_agent = %d, want 2", len(summary.ByAgent))
	}
	if len(summary.ByModel) != 2 {
		t.Errorf("by_model = %d, want 2", len(summary.ByModel))
	}
	if len(summary.ByProvider) != 2 {
		t.Errorf("by_provider = %d, want 2", len(summary.ByProvider))
	}
}

// --- Full Lifecycle: Handler + Provider + DB ---

func TestModelProxy_FullLifecycle_OpenAI(t *testing.T) {
	// 1. Start mock LLM server
	llm := mockLLMServer(t)
	defer llm.Close()

	// 2. Setup DB
	db := setupTestDB(t)
	db.SeedModelPricing()

	// 3. Setup registry with mock provider pointing to our test server
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name:      "openai-test",
		Type:      models.ProviderOpenAI,
		BaseURL:   llm.URL, // point to mock
		APIKey:    "sk-test",
		Enabled:   true,
		IsDefault: true,
	}})

	// 4. Setup cost calculator
	costCalc := models.NewCostCalculator()
	pricing, _ := db.LoadModelPricing()
	costCalc.LoadPricing(pricing)

	// 5. Track events
	var events []models.ModelCallEvent

	// 6. Create handler
	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: costCalc,
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "test-agent", "bearer-token" },
		OnModelCall: func(e models.ModelCallEvent) {
			events = append(events, e)
		},
	})

	// 7. Make request
	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"Hello, world!"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// 8. Verify HTTP response
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", w.Code, w.Body.String())
	}

	var resp models.ChatCompletionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != "chatcmpl-test-123" {
		t.Errorf("response id = %q", resp.ID)
	}
	if resp.Usage == nil {
		t.Fatal("usage is nil")
	}
	if resp.Usage.PromptTokens != 15 {
		t.Errorf("prompt_tokens = %d, want 15", resp.Usage.PromptTokens)
	}

	// 9. Verify usage recorded in DB
	records, err := db.QueryModelUsage("test-agent", "", "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("usage records = %d, want 1", len(records))
	}
	ur := records[0]
	if ur.Model != "gpt-4o" {
		t.Errorf("usage model = %q", ur.Model)
	}
	if ur.Provider != "openai-test" {
		t.Errorf("usage provider = %q", ur.Provider)
	}
	if ur.InputTokens != 15 {
		t.Errorf("usage input_tokens = %d", ur.InputTokens)
	}
	if ur.OutputTokens != 8 {
		t.Errorf("usage output_tokens = %d", ur.OutputTokens)
	}
	if ur.Status != "success" {
		t.Errorf("usage status = %q", ur.Status)
	}
	if ur.EstimatedCostUSD <= 0 {
		t.Errorf("usage cost = %f, want > 0", ur.EstimatedCostUSD)
	}

	// 10. Verify event callback fired
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.Decision != "allowed" {
		t.Errorf("event decision = %q", ev.Decision)
	}
	if ev.AgentID != "test-agent" {
		t.Errorf("event agent = %q", ev.AgentID)
	}
	if ev.Model != "gpt-4o" {
		t.Errorf("event model = %q", ev.Model)
	}
	if ev.CostUSD <= 0 {
		t.Errorf("event cost = %f, want > 0", ev.CostUSD)
	}
}

func TestModelProxy_FullLifecycle_Anthropic(t *testing.T) {
	llm := mockAnthropicServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	db.SeedModelPricing()

	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name:      "anthropic-test",
		Type:      models.ProviderAnthropic,
		BaseURL:   llm.URL, // mock server
		APIKey:    "sk-ant-test",
		Enabled:   true,
		IsDefault: true,
	}})

	costCalc := models.NewCostCalculator()
	pricing, _ := db.LoadModelPricing()
	costCalc.LoadPricing(pricing)

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: costCalc,
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "claude-agent", "jwt" },
	})

	body := `{"model":"claude-sonnet-4-5-20250514","messages":[{"role":"system","content":"You are helpful"},{"role":"user","content":"Hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var resp models.ChatCompletionResponse
	json.Unmarshal(w.Body.Bytes(), &resp)

	// Verify Anthropic → OpenAI translation
	if resp.Object != "chat.completion" {
		t.Errorf("object = %q, want chat.completion", resp.Object)
	}
	if resp.Usage == nil {
		t.Fatal("usage is nil")
	}
	if resp.Usage.PromptTokens != 20 {
		t.Errorf("prompt_tokens = %d, want 20", resp.Usage.PromptTokens)
	}

	// Verify DB
	records, _ := db.QueryModelUsage("claude-agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	if records[0].Provider != "anthropic-test" {
		t.Errorf("provider = %q", records[0].Provider)
	}
}

func TestModelProxy_ProviderDown(t *testing.T) {
	// Server that always returns 500
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal server error"}`))
	}))
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "broken", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}

	// Error should be recorded in usage
	records, _ := db.QueryModelUsage("agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if records[0].Status != "error" {
		t.Errorf("status = %q, want error", records[0].Status)
	}
	if records[0].ErrorMessage == "" {
		t.Error("error_message should not be empty")
	}
}

func TestModelProxy_UnknownModel(t *testing.T) {
	db := setupTestDB(t)
	registry := setupTestRegistry()
	// No providers loaded

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	body := `{"model":"nonexistent-model-xyz","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestModelProxy_ExplicitProviderRoute(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{
		{Name: "openai-a", Type: models.ProviderOpenAI, BaseURL: llm.URL, APIKey: "sk-a", Enabled: true, IsDefault: true},
		{Name: "openai-b", Type: models.ProviderOpenAI, BaseURL: llm.URL, APIKey: "sk-b", Enabled: true},
	})

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	// Route explicitly to openai-b
	body := `{"model":"openai-b/gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	records, _ := db.QueryModelUsage("agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	if records[0].Provider != "openai-b" {
		t.Errorf("provider = %q, want openai-b", records[0].Provider)
	}
	if records[0].Model != "gpt-4o" {
		t.Errorf("model = %q, want gpt-4o (prefix stripped)", records[0].Model)
	}
	if records[0].RequestedModel != "openai-b/gpt-4o" {
		t.Errorf("requested_model = %q, want openai-b/gpt-4o", records[0].RequestedModel)
	}
}

// --- Admin API Tests ---

func TestAdminAPI_ProviderCRUD(t *testing.T) {
	db := setupTestDB(t)
	registry := setupTestRegistry()
	costCalc := models.NewCostCalculator()

	handlers := admin.NewProviderHandlers(admin.ProviderHandlerDeps{
		Store:    db,
		Registry: registry,
		Cost:     costCalc,
		Usage:    db,
		Pricing:  db,
	})

	mux := http.NewServeMux()
	handlers.RegisterRoutes(mux)

	// POST — add provider
	addBody := `{"name":"test-prov","type":"openai","api_key":"sk-secret","is_default":true,"enabled":true}`
	req := httptest.NewRequest("POST", "/admin/v1/providers", strings.NewReader(addBody))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, body = %s", w.Code, w.Body.String())
	}

	// Verify credential is redacted in response
	var addResp models.ProviderConfig
	json.Unmarshal(w.Body.Bytes(), &addResp)
	if addResp.APIKey != "" {
		t.Error("api_key should be redacted in response")
	}

	// GET — list providers
	req = httptest.NewRequest("GET", "/admin/v1/providers", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET status = %d", w.Code)
	}
	var listResp struct {
		Providers []models.ProviderConfig `json:"providers"`
	}
	json.Unmarshal(w.Body.Bytes(), &listResp)
	if len(listResp.Providers) != 1 {
		t.Fatalf("providers = %d", len(listResp.Providers))
	}
	if listResp.Providers[0].APIKey != "" {
		t.Error("api_key should be redacted in list")
	}

	// PUT — update provider
	updateBody := `{"type":"openai","timeout_ms":10000,"enabled":true}`
	req = httptest.NewRequest("PUT", "/admin/v1/providers/test-prov", strings.NewReader(updateBody))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", w.Code, w.Body.String())
	}

	// DELETE — remove provider
	req = httptest.NewRequest("DELETE", "/admin/v1/providers/test-prov", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d", w.Code)
	}

	// Verify deleted
	req = httptest.NewRequest("GET", "/admin/v1/providers", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	json.Unmarshal(w.Body.Bytes(), &listResp)
	if len(listResp.Providers) != 0 {
		t.Errorf("providers after delete = %d", len(listResp.Providers))
	}
}

func TestAdminAPI_UsageSummary(t *testing.T) {
	db := setupTestDB(t)

	// Insert usage data
	db.RecordModelUsage(&models.ModelUsageRecord{
		Timestamp: time.Now().UTC(), RequestID: "r1", AgentID: "agent-x",
		Provider: "openai", Model: "gpt-4o", InputTokens: 100, OutputTokens: 50,
		EstimatedCostUSD: 0.01, Status: "success",
	})

	handlers := admin.NewProviderHandlers(admin.ProviderHandlerDeps{
		Store:    db,
		Registry: setupTestRegistry(),
		Cost:     models.NewCostCalculator(),
		Usage:    db,
		Pricing:  db,
	})

	mux := http.NewServeMux()
	handlers.RegisterRoutes(mux)

	req := httptest.NewRequest("GET", "/admin/v1/models/usage/summary", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	var summary models.UsageSummary
	json.Unmarshal(w.Body.Bytes(), &summary)
	if summary.TotalCalls != 1 {
		t.Errorf("total_calls = %d, want 1", summary.TotalCalls)
	}
}

func TestAdminAPI_Pricing(t *testing.T) {
	db := setupTestDB(t)
	db.SeedModelPricing()

	handlers := admin.NewProviderHandlers(admin.ProviderHandlerDeps{
		Store:    db,
		Registry: setupTestRegistry(),
		Cost:     models.NewCostCalculator(),
		Usage:    db,
		Pricing:  db,
	})

	mux := http.NewServeMux()
	handlers.RegisterRoutes(mux)

	// GET pricing
	req := httptest.NewRequest("GET", "/admin/v1/models/pricing", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	var pricingResp struct {
		Pricing []models.ModelPricing `json:"pricing"`
	}
	json.Unmarshal(w.Body.Bytes(), &pricingResp)
	if len(pricingResp.Pricing) == 0 {
		t.Error("no pricing returned")
	}

	// PUT custom pricing
	customPricing := `[{"model":"custom-model","provider_type":"openai","input_per_million":1.0,"output_per_million":2.0}]`
	req = httptest.NewRequest("PUT", "/admin/v1/models/pricing", strings.NewReader(customPricing))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", w.Code, w.Body.String())
	}

	// Verify custom price was saved
	pricing, _ := db.LoadModelPricing()
	found := false
	for _, p := range pricing {
		if p.Model == "custom-model" {
			found = true
			if p.Source != "custom" {
				t.Errorf("source = %q, want custom", p.Source)
			}
		}
	}
	if !found {
		t.Error("custom pricing not found")
	}
}

// --- Agent Identity Tests ---

func TestModelProxy_AnonymousAgent(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "anonymous", "anonymous" },
	})

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	records, _ := db.QueryModelUsage("anonymous", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	if records[0].AgentID != "anonymous" {
		t.Errorf("agent_id = %q, want anonymous", records[0].AgentID)
	}
}

// --- DB Restart Resilience ---

func TestModelUsage_SurvivesRestart(t *testing.T) {
	dbPath := t.TempDir() + "/restart-test.db"

	// First "run" — write data
	db1, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	db1.RecordModelUsage(&models.ModelUsageRecord{
		Timestamp: time.Now().UTC(), RequestID: "r1", AgentID: "agent",
		Provider: "openai", Model: "gpt-4o", InputTokens: 100,
		EstimatedCostUSD: 0.01, Status: "success",
	})
	db1.Close()

	// Second "run" — read data back
	db2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	records, err := db2.QueryModelUsage("", "", "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records after restart = %d, want 1", len(records))
	}
	if records[0].InputTokens != 100 {
		t.Errorf("input_tokens = %d, want 100", records[0].InputTokens)
	}
}

// --- Phase B: Streaming Integration Tests ---

// mockStreamingLLMServer returns SSE chunks in OpenAI format.
func mockStreamingLLMServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req models.ChatCompletionRequest
		json.NewDecoder(r.Body).Decode(&req)

		if !req.Stream {
			// Non-streaming fallback
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(models.ChatCompletionResponse{
				ID: "chatcmpl-ns", Object: "chat.completion", Model: req.Model,
				Choices: []models.Choice{{Message: models.ChatMessage{Role: "assistant", Content: json.RawMessage(`"hi"`)}, FinishReason: "stop"}},
				Usage:   &models.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15},
			})
			return
		}

		// Streaming response
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)

		// Chunk 1: content
		w.Write([]byte("data: {\"id\":\"chatcmpl-s1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"Hello\"}}]}\n\n"))
		flusher.Flush()

		// Chunk 2: more content
		w.Write([]byte("data: {\"id\":\"chatcmpl-s1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\" world\"}}]}\n\n"))
		flusher.Flush()

		// Chunk 3: finish + usage
		w.Write([]byte("data: {\"id\":\"chatcmpl-s1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":4,\"total_tokens\":16}}\n\n"))
		flusher.Flush()

		// Done
		w.Write([]byte("data: [DONE]\n\n"))
		flusher.Flush()
	}))
}

func TestModelProxy_Streaming_EndToEnd(t *testing.T) {
	llm := mockStreamingLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	db.SeedModelPricing()

	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai-stream", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	costCalc := models.NewCostCalculator()
	pricing, _ := db.LoadModelPricing()
	costCalc.LoadPricing(pricing)

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: costCalc,
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "stream-agent", "token" },
	})

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hello"}],"stream":true}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	// Verify SSE content type
	if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content-type = %q", ct)
	}

	// Verify chunks were proxied
	respBody := w.Body.String()
	if !strings.Contains(respBody, "Hello") {
		t.Error("response should contain 'Hello' chunk")
	}
	if !strings.Contains(respBody, "[DONE]") {
		t.Error("response should contain [DONE]")
	}

	// Verify usage recorded with tokens
	records, _ := db.QueryModelUsage("stream-agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	r := records[0]
	if !r.Streaming {
		t.Error("should be marked as streaming")
	}
	if r.InputTokens != 12 {
		t.Errorf("input_tokens = %d, want 12", r.InputTokens)
	}
	if r.OutputTokens != 4 {
		t.Errorf("output_tokens = %d, want 4", r.OutputTokens)
	}
	if r.EstimatedCostUSD <= 0 {
		t.Errorf("cost = %f, want > 0", r.EstimatedCostUSD)
	}
}

// --- Phase B: Model Rules Integration Tests ---

func TestModelProxy_RuleBlocksModel(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	// Rule evaluator that blocks gpt-4o
	blocker := &testRuleEvaluator{blockModel: "gpt-4o"}

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		Rules:          blocker,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	// Blocked model
	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("blocked model: status = %d, want 403", w.Code)
	}

	// Verify blocked call was recorded
	records, _ := db.QueryModelUsage("agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	if records[0].Status != "blocked" {
		t.Errorf("status = %q, want blocked", records[0].Status)
	}
}

func TestModelProxy_RuleAllowsOtherModel(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	// Only blocks gpt-4o, allows everything else
	blocker := &testRuleEvaluator{blockModel: "gpt-4o"}

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		Rules:          blocker,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	body := `{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("allowed model: status = %d, want 200", w.Code)
	}
}

// --- Phase B: PII Detection Integration Tests ---

func TestModelProxy_PIIDetected_InAudit(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})

	var capturedSignals []models.SignalEntry

	scanner := models.ScannerFunc(func(text string) []models.SignalEntry {
		if strings.Contains(text, "4111") {
			return []models.SignalEntry{{
				Name: "credit_card", Category: "pii", Severity: "high",
				Message: "credit card number detected",
			}}
		}
		return nil
	})

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		Scanner:        scanner,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
		OnModelCall: func(e models.ModelCallEvent) {
			capturedSignals = e.Signals
		},
	})

	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"My card is 4111-1111-1111-1111"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// Call should still succeed (PII detection is observe-only in Phase B)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	// But signals should be captured in the event
	if len(capturedSignals) != 1 {
		t.Fatalf("signals = %d, want 1", len(capturedSignals))
	}
	if capturedSignals[0].Name != "credit_card" {
		t.Errorf("signal name = %q", capturedSignals[0].Name)
	}
}

// --- Phase C: Alias Integration Tests ---

func TestAlias_CRUD(t *testing.T) {
	db := setupTestDB(t)

	// Save
	alias := &models.ModelAlias{
		Alias:    "fast",
		Provider: "openai-prod",
		Model:    "gpt-4o-mini",
		Enabled:  true,
	}
	if err := db.SaveAlias(alias); err != nil {
		t.Fatal(err)
	}

	// Load
	aliases, err := db.LoadAliases()
	if err != nil {
		t.Fatal(err)
	}
	if len(aliases) != 1 {
		t.Fatalf("aliases = %d, want 1", len(aliases))
	}
	if aliases[0].Model != "gpt-4o-mini" {
		t.Errorf("model = %q", aliases[0].Model)
	}

	// Update
	alias.Model = "gpt-4o"
	db.SaveAlias(alias)
	aliases, _ = db.LoadAliases()
	if aliases[0].Model != "gpt-4o" {
		t.Errorf("model after update = %q", aliases[0].Model)
	}

	// Delete
	db.DeleteAlias("fast")
	aliases, _ = db.LoadAliases()
	if len(aliases) != 0 {
		t.Errorf("aliases after delete = %d", len(aliases))
	}
}

func TestAlias_ResolvesInFullLifecycle(t *testing.T) {
	llm := mockLLMServer(t)
	defer llm.Close()

	db := setupTestDB(t)
	db.SeedModelPricing()

	registry := setupTestRegistry()
	registry.LoadProviders([]models.ProviderConfig{{
		Name: "openai-test", Type: models.ProviderOpenAI, BaseURL: llm.URL,
		APIKey: "sk-test", Enabled: true, IsDefault: true,
	}})
	registry.LoadAliases([]models.ModelAlias{
		{Alias: "fast", Provider: "openai-test", Model: "gpt-4o-mini", Enabled: true},
	})

	handler := models.ChatCompletionsHandler(models.HandlerDeps{
		Registry:       registry,
		CostCalculator: models.NewCostCalculator(),
		UsageStore:     db,
		AgentResolver:  func(_ *http.Request) (string, string) { return "agent", "test" },
	})

	body := `{"model":"fast","messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	records, _ := db.QueryModelUsage("agent", "", "", "", 100)
	if len(records) != 1 {
		t.Fatalf("records = %d", len(records))
	}
	if records[0].Model != "gpt-4o-mini" {
		t.Errorf("model = %q, want gpt-4o-mini (resolved from alias)", records[0].Model)
	}
	if records[0].RequestedModel != "fast" {
		t.Errorf("requested_model = %q, want fast", records[0].RequestedModel)
	}
}

func TestAlias_AdminAPI(t *testing.T) {
	db := setupTestDB(t)
	registry := setupTestRegistry()

	handlers := admin.NewProviderHandlers(admin.ProviderHandlerDeps{
		Store: db, Registry: registry, Cost: models.NewCostCalculator(),
		Usage: db, Pricing: db, Aliases: db,
	})
	mux := http.NewServeMux()
	handlers.RegisterRoutes(mux)

	// POST alias
	body := `{"alias":"fast","provider":"openai","model":"gpt-4o-mini","enabled":true}`
	req := httptest.NewRequest("POST", "/admin/v1/models/aliases", strings.NewReader(body))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST status = %d, body = %s", w.Code, w.Body.String())
	}

	// GET aliases
	req = httptest.NewRequest("GET", "/admin/v1/models/aliases", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	var listResp struct {
		Aliases []models.ModelAlias `json:"aliases"`
	}
	json.Unmarshal(w.Body.Bytes(), &listResp)
	if len(listResp.Aliases) != 1 {
		t.Fatalf("aliases = %d", len(listResp.Aliases))
	}

	// DELETE alias
	req = httptest.NewRequest("DELETE", "/admin/v1/models/aliases/fast", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d", w.Code)
	}
}

// --- Phase C: Trend + Filtered Summary Tests ---

func TestUsageTrend(t *testing.T) {
	db := setupTestDB(t)

	// Insert data
	db.RecordModelUsage(&models.ModelUsageRecord{
		Timestamp: time.Now().UTC(), RequestID: "r1", AgentID: "agent",
		Provider: "openai", Model: "gpt-4o", InputTokens: 100, OutputTokens: 50,
		EstimatedCostUSD: 0.01, Status: "success",
	})

	from := time.Now().UTC().AddDate(0, 0, -1).Format(time.RFC3339)
	trend, err := db.ModelUsageTrend(from, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(trend) != 1 {
		t.Fatalf("trend points = %d, want 1", len(trend))
	}
	if trend[0].Calls != 1 {
		t.Errorf("calls = %d", trend[0].Calls)
	}
	if trend[0].CostUSD != 0.01 {
		t.Errorf("cost = %f", trend[0].CostUSD)
	}
}

func TestUsageSummary_AgentFilter(t *testing.T) {
	db := setupTestDB(t)

	db.RecordModelUsage(&models.ModelUsageRecord{
		Timestamp: time.Now().UTC(), RequestID: "r1", AgentID: "agent-a",
		Provider: "openai", Model: "gpt-4o", InputTokens: 100, EstimatedCostUSD: 0.01, Status: "success",
	})
	db.RecordModelUsage(&models.ModelUsageRecord{
		Timestamp: time.Now().UTC(), RequestID: "r2", AgentID: "agent-b",
		Provider: "openai", Model: "gpt-4o", InputTokens: 200, EstimatedCostUSD: 0.02, Status: "success",
	})

	// Filter by agent-a
	summary, err := db.ModelUsageSummaryFiltered(models.UsageFilter{AgentID: "agent-a"})
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalCalls != 1 {
		t.Errorf("total_calls = %d, want 1 (agent-a only)", summary.TotalCalls)
	}

	// No filter — should get both
	summary, _ = db.ModelUsageSummaryFiltered(models.UsageFilter{})
	if summary.TotalCalls != 2 {
		t.Errorf("total_calls = %d, want 2", summary.TotalCalls)
	}
}

func TestRuleTypeFilter_API(t *testing.T) {
	// This tests that rule_type filtering works at the rules engine level
	eng := rules.NewEngine([]config.RuleConfig{
		{Tool: "read_file", Action: "allow"},
		{Tool: "gpt-*", Action: "block", RuleType: "model"},
		{Tool: "*", Action: "allow", RuleType: "model"},
	})

	// MCP evaluation should only see the first rule
	d := eng.Evaluate("agent", "read_file")
	if d.Action != "allow" {
		t.Errorf("MCP read_file = %q, want allow", d.Action)
	}

	// Model evaluation should see model rules
	d = eng.EvaluateWithContext("agent", "gpt-4o", rules.EvalContext{RuleType: "model"})
	if d.Action != "block" {
		t.Errorf("model gpt-4o = %q, want block", d.Action)
	}

	d = eng.EvaluateWithContext("agent", "claude-sonnet", rules.EvalContext{RuleType: "model"})
	if d.Action != "allow" {
		t.Errorf("model claude-sonnet = %q, want allow (wildcard)", d.Action)
	}
}

// testRuleEvaluator blocks a specific model, allows everything else.
type testRuleEvaluator struct {
	blockModel string
}

func (e *testRuleEvaluator) EvaluateModel(_, model, _, _ string) models.RuleDecision {
	if model == e.blockModel {
		return models.RuleDecision{Action: "block", Rule: 0, Reason: "model blocked by test rule"}
	}
	return models.RuleDecision{Action: "allow", Rule: -1}
}
