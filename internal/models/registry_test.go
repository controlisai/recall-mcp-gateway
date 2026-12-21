package models

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// mockAdapter is a test adapter that returns a canned response.
type mockAdapter struct {
	name string
}

func (m *mockAdapter) Complete(_ context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	return &ChatCompletionResponse{
		ID:     "mock-123",
		Object: "chat.completion",
		Model:  req.Model,
	}, nil
}

func (m *mockAdapter) StreamComplete(_ context.Context, _ *ChatCompletionRequest, onChunk StreamChunkCallback) (*Usage, error) {
	onChunk([]byte("data: {\"id\":\"mock-123\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
	onChunk([]byte("data: [DONE]\n\n"))
	return &Usage{PromptTokens: 5, CompletionTokens: 1, TotalTokens: 6}, nil
}

func (m *mockAdapter) ProviderName() string { return m.name }

func newTestRegistry(providers ...ProviderConfig) *Registry {
	r := NewRegistry()
	r.RegisterFactory(ProviderOpenAI, func(cfg ProviderConfig, _ *http.Client) Adapter {
		return &mockAdapter{name: cfg.Name}
	})
	r.RegisterFactory(ProviderAnthropic, func(cfg ProviderConfig, _ *http.Client) Adapter {
		return &mockAdapter{name: cfg.Name}
	})
	r.RegisterFactory(ProviderOllama, func(cfg ProviderConfig, _ *http.Client) Adapter {
		return &mockAdapter{name: cfg.Name}
	})
	r.RegisterFactory(ProviderAzure, func(cfg ProviderConfig, _ *http.Client) Adapter {
		return &mockAdapter{name: cfg.Name}
	})
	r.LoadProviders(providers)
	return r
}

func TestResolve_OpenAIModel(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true,
	})

	result, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "openai-prod" {
		t.Errorf("provider = %q, want openai-prod", result.Provider.Name)
	}
	if result.Model != "gpt-4o" {
		t.Errorf("model = %q, want gpt-4o", result.Model)
	}
}

func TestResolve_AnthropicModel(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "anthropic-prod", Type: ProviderAnthropic, Enabled: true, IsDefault: true,
	})

	result, err := r.Resolve("claude-sonnet-4-5-20250514")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "anthropic-prod" {
		t.Errorf("provider = %q, want anthropic-prod", result.Provider.Name)
	}
}

func TestResolve_OllamaModel(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "ollama-local", Type: ProviderOllama, Enabled: true, IsDefault: true,
	})

	result, err := r.Resolve("llama3.1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "ollama-local" {
		t.Errorf("provider = %q, want ollama-local", result.Provider.Name)
	}
}

func TestResolve_ExplicitProvider(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-a", Type: ProviderOpenAI, Enabled: true, IsDefault: true},
		ProviderConfig{Name: "openai-b", Type: ProviderOpenAI, Enabled: true},
	)

	result, err := r.Resolve("openai-b/gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "openai-b" {
		t.Errorf("provider = %q, want openai-b", result.Provider.Name)
	}
	if result.Model != "gpt-4o" {
		t.Errorf("model = %q, want gpt-4o", result.Model)
	}
	if result.RequestedModel != "openai-b/gpt-4o" {
		t.Errorf("requested_model = %q, want openai-b/gpt-4o", result.RequestedModel)
	}
}

func TestResolve_PriorityOrder(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-low", Type: ProviderOpenAI, Enabled: true, Priority: 10},
		ProviderConfig{Name: "openai-high", Type: ProviderOpenAI, Enabled: true, Priority: 1},
	)

	result, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "openai-high" {
		t.Errorf("provider = %q, want openai-high (lower priority number)", result.Provider.Name)
	}
}

func TestResolve_DefaultPreferred(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-other", Type: ProviderOpenAI, Enabled: true, Priority: 0},
		ProviderConfig{Name: "openai-default", Type: ProviderOpenAI, Enabled: true, Priority: 0, IsDefault: true},
	)

	result, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "openai-default" {
		t.Errorf("provider = %q, want openai-default", result.Provider.Name)
	}
}

func TestResolve_DisabledProviderSkipped(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-disabled", Type: ProviderOpenAI, Enabled: false, IsDefault: true},
		ProviderConfig{Name: "openai-enabled", Type: ProviderOpenAI, Enabled: true},
	)

	result, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "openai-enabled" {
		t.Errorf("provider = %q, want openai-enabled (disabled skipped)", result.Provider.Name)
	}
}

func TestResolve_AllowedModelsFilter(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "restricted", Type: ProviderOpenAI, Enabled: true, AllowedModels: []string{"gpt-4o-mini"}, IsDefault: true},
		ProviderConfig{Name: "unrestricted", Type: ProviderOpenAI, Enabled: true},
	)

	result, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "unrestricted" {
		t.Errorf("provider = %q, want unrestricted (restricted doesn't allow gpt-4o)", result.Provider.Name)
	}
}

func TestResolve_UnknownModel(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true,
	})

	_, err := r.Resolve("some-unknown-model-xyz")
	if err == nil {
		t.Error("expected error for unknown model, got nil")
	}
}

func TestResolve_NoProviderForType(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true,
	})

	_, err := r.Resolve("claude-sonnet-4-5-20250514")
	if err == nil {
		t.Error("expected error for no anthropic provider, got nil")
	}
}

func TestResolve_ExplicitProviderNotFound(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true,
	})

	_, err := r.Resolve("nonexistent/gpt-4o")
	if err == nil {
		t.Error("expected error for nonexistent provider, got nil")
	}
}

func TestInferProviderType(t *testing.T) {
	tests := []struct {
		model string
		want  ProviderType
	}{
		{"gpt-4o", ProviderOpenAI},
		{"gpt-4o-mini", ProviderOpenAI},
		{"o1", ProviderOpenAI},
		{"o3-mini", ProviderOpenAI},
		{"o4-mini", ProviderOpenAI},
		{"claude-sonnet-4-5-20250514", ProviderAnthropic},
		{"claude-haiku-4-5-20251001", ProviderAnthropic},
		{"gemini-2.0-flash", ProviderGoogle},
		{"llama3.1", ProviderOllama},
		{"mistral-7b", ProviderOllama},
		{"deepseek-coder", ProviderOllama},
		{"qwen2", ProviderOllama},
		{"unknown-model", ""},
	}

	for _, tt := range tests {
		got := InferProviderType(tt.model)
		if got != tt.want {
			t.Errorf("InferProviderType(%q) = %q, want %q", tt.model, got, tt.want)
		}
	}
}

func TestResolve_AliasToProvider(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true},
	)
	r.LoadAliases([]ModelAlias{
		{Alias: "fast", Provider: "openai-prod", Model: "gpt-4o-mini", Enabled: true},
	})

	result, err := r.Resolve("fast")
	if err != nil {
		t.Fatal(err)
	}
	if result.Model != "gpt-4o-mini" {
		t.Errorf("model = %q, want gpt-4o-mini", result.Model)
	}
	if result.Provider.Name != "openai-prod" {
		t.Errorf("provider = %q, want openai-prod", result.Provider.Name)
	}
	if result.RequestedModel != "fast" {
		t.Errorf("requested_model = %q, want fast", result.RequestedModel)
	}
}

func TestResolve_AliasDisabled(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, IsDefault: true},
	)
	r.LoadAliases([]ModelAlias{
		{Alias: "fast", Provider: "openai-prod", Model: "gpt-4o-mini", Enabled: false},
	})

	// "fast" alias is disabled, so it falls through to InferProviderType which won't match
	_, err := r.Resolve("fast")
	if err == nil {
		t.Error("expected error for disabled alias, got nil")
	}
}

func TestResolve_AliasFallback(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "anthropic-prod", Type: ProviderAnthropic, Enabled: true, IsDefault: true},
		// openai-prod is NOT loaded — primary provider missing
	)
	r.LoadAliases([]ModelAlias{
		{Alias: "smart", Provider: "openai-prod", Model: "gpt-4o",
			FallbackProvider: "anthropic-prod", FallbackModel: "claude-sonnet-4-5-20250514", Enabled: true},
	})

	result, err := r.Resolve("smart")
	if err != nil {
		t.Fatal(err)
	}
	if result.Provider.Name != "anthropic-prod" {
		t.Errorf("provider = %q, want anthropic-prod (fallback)", result.Provider.Name)
	}
	if result.Model != "claude-sonnet-4-5-20250514" {
		t.Errorf("model = %q, want claude-sonnet (fallback)", result.Model)
	}
}

func TestAliases_ReturnsCopy(t *testing.T) {
	r := NewRegistry()
	r.LoadAliases([]ModelAlias{{Alias: "test", Provider: "p", Model: "m", Enabled: true}})
	aliases := r.Aliases()
	if len(aliases) != 1 {
		t.Fatalf("got %d aliases", len(aliases))
	}
	aliases[0].Alias = "mutated"
	if r.Aliases()[0].Alias == "mutated" {
		t.Error("Aliases() returned reference, not copy")
	}
}

func TestProviders_ReturnsCopy(t *testing.T) {
	r := newTestRegistry(ProviderConfig{
		Name: "openai-prod", Type: ProviderOpenAI, Enabled: true,
	})

	providers := r.Providers()
	if len(providers) != 1 {
		t.Fatalf("got %d providers, want 1", len(providers))
	}
	// Mutate the copy — should not affect registry
	providers[0].Name = "mutated"
	original := r.Providers()
	if original[0].Name == "mutated" {
		t.Error("Providers() returned reference, not copy")
	}
}

func TestListModels(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, AllowedModels: []string{"gpt-4o", "gpt-4o-mini"}},
		ProviderConfig{Name: "anthropic-prod", Type: ProviderAnthropic, Enabled: true, AllowedModels: []string{"claude-3-haiku"}},
		ProviderConfig{Name: "disabled", Type: ProviderOllama, Enabled: false, AllowedModels: []string{"llama3"}},
	)
	r.LoadAliases([]ModelAlias{
		{Alias: "fast", Provider: "openai-prod", Model: "gpt-4o-mini", Enabled: true},
		{Alias: "disabled-alias", Provider: "openai-prod", Model: "gpt-4o", Enabled: false},
	})

	models := r.ListModels()

	// Should have: fast (alias) + gpt-4o, gpt-4o-mini (openai) + claude-3-haiku (anthropic) = 4
	// gpt-4o-mini appears in both alias and provider, but alias uses "fast" as ID
	ids := make(map[string]bool)
	for _, m := range models {
		ids[m.ID] = true
	}

	if !ids["fast"] {
		t.Error("missing alias 'fast'")
	}
	if !ids["gpt-4o"] {
		t.Error("missing 'gpt-4o'")
	}
	if !ids["gpt-4o-mini"] {
		t.Error("missing 'gpt-4o-mini'")
	}
	if !ids["claude-3-haiku"] {
		t.Error("missing 'claude-3-haiku'")
	}
	if ids["llama3"] {
		t.Error("disabled provider models should not appear")
	}
	if ids["disabled-alias"] {
		t.Error("disabled aliases should not appear")
	}
}

func TestResolveChain_AliasWithFallbacks(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "primary", Type: ProviderOpenAI, Enabled: true, IsDefault: true},
		ProviderConfig{Name: "fallback1", Type: ProviderAnthropic, Enabled: true},
		ProviderConfig{Name: "fallback2", Type: ProviderOllama, Enabled: true},
	)
	r.LoadAliases([]ModelAlias{
		{
			Alias:    "smart",
			Provider: "primary",
			Model:    "gpt-4o",
			Fallbacks: []FallbackEntry{
				{Provider: "fallback1", Model: "claude-3-haiku"},
				{Provider: "fallback2", Model: "llama3"},
			},
			Enabled: true,
		},
	})

	chain := r.ResolveChain("smart")
	if len(chain) != 3 {
		t.Fatalf("chain length = %d, want 3", len(chain))
	}
	if chain[0].Provider.Name != "primary" || chain[0].Model != "gpt-4o" {
		t.Errorf("chain[0] = %s/%s, want primary/gpt-4o", chain[0].Provider.Name, chain[0].Model)
	}
	if chain[1].Provider.Name != "fallback1" || chain[1].Model != "claude-3-haiku" {
		t.Errorf("chain[1] = %s/%s, want fallback1/claude-3-haiku", chain[1].Provider.Name, chain[1].Model)
	}
	if chain[2].Provider.Name != "fallback2" || chain[2].Model != "llama3" {
		t.Errorf("chain[2] = %s/%s, want fallback2/llama3", chain[2].Provider.Name, chain[2].Model)
	}
}

func TestResolveChain_InferredMultipleProviders(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-primary", Type: ProviderOpenAI, Enabled: true, Priority: 1, IsDefault: true},
		ProviderConfig{Name: "openai-backup", Type: ProviderOpenAI, Enabled: true, Priority: 2},
	)

	chain := r.ResolveChain("gpt-4o")
	if len(chain) != 2 {
		t.Fatalf("chain length = %d, want 2", len(chain))
	}
	if chain[0].Provider.Name != "openai-primary" {
		t.Errorf("chain[0] = %s, want openai-primary", chain[0].Provider.Name)
	}
	if chain[1].Provider.Name != "openai-backup" {
		t.Errorf("chain[1] = %s, want openai-backup", chain[1].Provider.Name)
	}
}

func TestFindBestProvider_CostStrategy(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "expensive", Type: ProviderOpenAI, Enabled: true, Priority: 1, IsDefault: true},
		ProviderConfig{Name: "cheap", Type: ProviderOpenAI, Enabled: true, Priority: 2},
	)
	r.SetSelectionStrategy(SelectCost)
	r.UpdateProviderMetrics("expensive", &ProviderMetrics{CostPerMillion: 10.0})
	r.UpdateProviderMetrics("cheap", &ProviderMetrics{CostPerMillion: 1.0})

	resolved, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Provider.Name != "cheap" {
		t.Errorf("expected cheap provider with cost strategy, got %s", resolved.Provider.Name)
	}
}

func TestFindBestProvider_LatencyStrategy(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "slow", Type: ProviderOpenAI, Enabled: true, Priority: 1, IsDefault: true},
		ProviderConfig{Name: "fast", Type: ProviderOpenAI, Enabled: true, Priority: 2},
	)
	r.SetSelectionStrategy(SelectLatency)
	r.UpdateProviderMetrics("slow", &ProviderMetrics{AvgLatencyMs: 500})
	r.UpdateProviderMetrics("fast", &ProviderMetrics{AvgLatencyMs: 50})

	resolved, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Provider.Name != "fast" {
		t.Errorf("expected fast provider with latency strategy, got %s", resolved.Provider.Name)
	}
}

func TestFindBestProvider_PriorityStrategy(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "primary", Type: ProviderOpenAI, Enabled: true, Priority: 1, IsDefault: true},
		ProviderConfig{Name: "secondary", Type: ProviderOpenAI, Enabled: true, Priority: 2},
	)
	// Default strategy is priority
	r.UpdateProviderMetrics("secondary", &ProviderMetrics{CostPerMillion: 0.1}) // cheaper but lower priority

	resolved, err := r.Resolve("gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Provider.Name != "primary" {
		t.Errorf("expected primary with priority strategy, got %s", resolved.Provider.Name)
	}
}

func TestResolveChain_LegacyFallbackBackwardCompat(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "primary", Type: ProviderOpenAI, Enabled: true},
		ProviderConfig{Name: "legacy-fb", Type: ProviderAnthropic, Enabled: true},
	)
	r.LoadAliases([]ModelAlias{
		{
			Alias:            "fast",
			Provider:         "primary",
			Model:            "gpt-4o-mini",
			FallbackProvider: "legacy-fb",
			FallbackModel:    "claude-3-haiku",
			Enabled:          true,
		},
	})

	chain := r.ResolveChain("fast")
	if len(chain) != 2 {
		t.Fatalf("chain length = %d, want 2", len(chain))
	}
	if chain[1].Provider.Name != "legacy-fb" {
		t.Errorf("chain[1] = %s, want legacy-fb", chain[1].Provider.Name)
	}
}

// --- Feature 1: AllowedModels-first resolution (cross-type) ---

func TestResolveChain_CrossTypeByAllowedModels(t *testing.T) {
	// gpt-4o on both OpenAI and Azure providers — both should be in the chain
	r := newTestRegistry(
		ProviderConfig{Name: "openai-primary", Type: ProviderOpenAI, Enabled: true, Priority: 1, AllowedModels: []string{"gpt-4o"}},
		ProviderConfig{Name: "azure-eastus", Type: ProviderAzure, Enabled: true, Priority: 5, AllowedModels: []string{"gpt-4o"}},
	)

	chain := r.ResolveChain("gpt-4o")
	if len(chain) != 2 {
		t.Fatalf("chain length = %d, want 2", len(chain))
	}
	if chain[0].Provider.Name != "openai-primary" {
		t.Errorf("chain[0] = %s, want openai-primary", chain[0].Provider.Name)
	}
	if chain[1].Provider.Name != "azure-eastus" {
		t.Errorf("chain[1] = %s, want azure-eastus", chain[1].Provider.Name)
	}
}

func TestResolveChain_AllowedModelsBeforeInference(t *testing.T) {
	// Provider with explicit AllowedModels should be found even if type doesn't match inference
	r := newTestRegistry(
		ProviderConfig{Name: "azure-deploy", Type: ProviderAzure, Enabled: true, Priority: 1, AllowedModels: []string{"gpt-4o"}},
	)

	chain := r.ResolveChain("gpt-4o")
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1", len(chain))
	}
	if chain[0].Provider.Name != "azure-deploy" {
		t.Errorf("chain[0] = %s, want azure-deploy", chain[0].Provider.Name)
	}
}

func TestResolveChain_EmptyAllowedModelsUsesInference(t *testing.T) {
	// Provider with empty AllowedModels should only be found via type inference
	r := newTestRegistry(
		ProviderConfig{Name: "ollama-local", Type: ProviderOllama, Enabled: true, Priority: 1},
	)

	chain := r.ResolveChain("llama-3.1-70b")
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1 (via inference)", len(chain))
	}
	if chain[0].Provider.Name != "ollama-local" {
		t.Errorf("chain[0] = %s, want ollama-local", chain[0].Provider.Name)
	}
}

func TestResolveChain_EmptyAllowedModelsNotMatchedByAllowedModelsScan(t *testing.T) {
	// Ollama with empty AllowedModels should NOT appear for gpt-4o (wrong type)
	r := newTestRegistry(
		ProviderConfig{Name: "ollama-local", Type: ProviderOllama, Enabled: true, Priority: 1},
		ProviderConfig{Name: "openai-prod", Type: ProviderOpenAI, Enabled: true, Priority: 5, AllowedModels: []string{"gpt-4o"}},
	)

	chain := r.ResolveChain("gpt-4o")
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1", len(chain))
	}
	if chain[0].Provider.Name != "openai-prod" {
		t.Errorf("chain[0] = %s, want openai-prod", chain[0].Provider.Name)
	}
}

func TestResolveChain_InferenceFallbackDisabled(t *testing.T) {
	// When inference fallback is OFF, providers with empty AllowedModels are unreachable
	r := newTestRegistry(
		ProviderConfig{Name: "ollama-local", Type: ProviderOllama, Enabled: true, Priority: 1},
	)
	r.SetInferenceFallback(false)

	chain := r.ResolveChain("llama-3.1-70b")
	if len(chain) != 0 {
		t.Fatalf("chain length = %d, want 0 (inference disabled)", len(chain))
	}
}

func TestResolveChain_AllowedModelsCaseInsensitive(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai", Type: ProviderOpenAI, Enabled: true, Priority: 1, AllowedModels: []string{"GPT-4o"}},
	)

	chain := r.ResolveChain("gpt-4o")
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1", len(chain))
	}
}

// --- Feature 2: Agent access filter in resolution ---

func TestResolveChain_AgentFilterRemovesProviders(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai-primary", Type: ProviderOpenAI, Enabled: true, Priority: 1, AllowedModels: []string{"gpt-4o"}},
		ProviderConfig{Name: "azure-eastus", Type: ProviderAzure, Enabled: true, Priority: 5, AllowedModels: []string{"gpt-4o"}},
		ProviderConfig{Name: "azure-westeu", Type: ProviderAzure, Enabled: true, Priority: 10, AllowedModels: []string{"gpt-4o"}},
	)

	// Agent can only use azure providers
	filter := AgentAccessFilter(func(provider, model string) bool {
		return provider == "azure-eastus" || provider == "azure-westeu"
	})

	chain := r.ResolveChain("gpt-4o", filter)
	if len(chain) != 2 {
		t.Fatalf("chain length = %d, want 2", len(chain))
	}
	if chain[0].Provider.Name != "azure-eastus" {
		t.Errorf("chain[0] = %s, want azure-eastus", chain[0].Provider.Name)
	}
	if chain[1].Provider.Name != "azure-westeu" {
		t.Errorf("chain[1] = %s, want azure-westeu", chain[1].Provider.Name)
	}
}

func TestResolveChain_AgentFilterBlocksAll(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai", Type: ProviderOpenAI, Enabled: true, Priority: 1, AllowedModels: []string{"gpt-4o"}},
	)

	// Agent locked out
	filter := AgentAccessFilter(func(provider, model string) bool {
		return false
	})

	chain := r.ResolveChain("gpt-4o", filter)
	if len(chain) != 0 {
		t.Fatalf("chain length = %d, want 0 (agent blocked)", len(chain))
	}
}

func TestResolveChain_AgentFilterOnAlias(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "openai", Type: ProviderOpenAI, Enabled: true},
		ProviderConfig{Name: "azure", Type: ProviderAzure, Enabled: true},
	)
	r.LoadAliases([]ModelAlias{
		{
			Alias: "fast", Provider: "openai", Model: "gpt-4o-mini",
			Fallbacks: []FallbackEntry{{Provider: "azure", Model: "gpt-4o-mini"}},
			Enabled:   true,
		},
	})

	// Agent can only use azure
	filter := AgentAccessFilter(func(provider, model string) bool {
		return provider == "azure"
	})

	chain := r.ResolveChain("fast", filter)
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1 (openai filtered out)", len(chain))
	}
	if chain[0].Provider.Name != "azure" {
		t.Errorf("chain[0] = %s, want azure", chain[0].Provider.Name)
	}
}

func TestResolveChain_AgentFilterOnInference(t *testing.T) {
	r := newTestRegistry(
		ProviderConfig{Name: "ollama-a", Type: ProviderOllama, Enabled: true, Priority: 1},
		ProviderConfig{Name: "ollama-b", Type: ProviderOllama, Enabled: true, Priority: 5},
	)

	// Agent can only use ollama-b
	filter := AgentAccessFilter(func(provider, model string) bool {
		return provider == "ollama-b"
	})

	chain := r.ResolveChain("llama-3.1", filter)
	if len(chain) != 1 {
		t.Fatalf("chain length = %d, want 1", len(chain))
	}
	if chain[0].Provider.Name != "ollama-b" {
		t.Errorf("chain[0] = %s, want ollama-b", chain[0].Provider.Name)
	}
}

// --- Feature 3: Model Mappings ---

func TestMapModel(t *testing.T) {
	p := ProviderConfig{
		Name: "azure-eastus",
		ModelMappings: map[string]string{
			"gpt-4o":      "my-gpt4o-eastus",
			"gpt-4o-mini": "my-mini-eastus",
		},
	}

	if got := p.MapModel("gpt-4o"); got != "my-gpt4o-eastus" {
		t.Errorf("MapModel(gpt-4o) = %q, want my-gpt4o-eastus", got)
	}
	if got := p.MapModel("gpt-4o-mini"); got != "my-mini-eastus" {
		t.Errorf("MapModel(gpt-4o-mini) = %q, want my-mini-eastus", got)
	}
	// No mapping — passthrough
	if got := p.MapModel("claude-3"); got != "claude-3" {
		t.Errorf("MapModel(claude-3) = %q, want claude-3 (passthrough)", got)
	}
	// Nil mappings — passthrough
	p2 := ProviderConfig{Name: "openai"}
	if got := p2.MapModel("gpt-4o"); got != "gpt-4o" {
		t.Errorf("MapModel on nil mappings = %q, want gpt-4o", got)
	}
}

// --- Feature 4: Request Overrides via MarshalJSON ---

func TestRequestOverrides_MarshalJSON(t *testing.T) {
	req := ChatCompletionRequest{
		Model:    "gpt-4o",
		Messages: []ChatMessage{{Role: "user", Content: []byte(`"hello"`)}},
		Extra: map[string]any{
			"service_tier":     "flex",
			"reasoning_effort": "low",
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]json.RawMessage
	json.Unmarshal(data, &m)

	if string(m["service_tier"]) != `"flex"` {
		t.Errorf("service_tier = %s, want \"flex\"", string(m["service_tier"]))
	}
	if string(m["reasoning_effort"]) != `"low"` {
		t.Errorf("reasoning_effort = %s, want \"low\"", string(m["reasoning_effort"]))
	}
	if string(m["model"]) != `"gpt-4o"` {
		t.Errorf("model = %s, want \"gpt-4o\"", string(m["model"]))
	}
}

func TestRequestOverrides_MarshalJSON_NoExtra(t *testing.T) {
	req := ChatCompletionRequest{
		Model:    "gpt-4o",
		Messages: []ChatMessage{{Role: "user", Content: []byte(`"hello"`)}},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]json.RawMessage
	json.Unmarshal(data, &m)

	if _, ok := m["service_tier"]; ok {
		t.Error("service_tier should not be present when Extra is nil")
	}
}

func TestRequestOverrides_OverridesClientValues(t *testing.T) {
	temp := 0.9
	req := ChatCompletionRequest{
		Model:       "gpt-4o",
		Messages:    []ChatMessage{{Role: "user", Content: []byte(`"hello"`)}},
		Temperature: &temp,
		Extra: map[string]any{
			"temperature": 0.0, // provider override wins
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]json.RawMessage
	json.Unmarshal(data, &m)

	// Extra temperature (0.0) should override struct field (0.9)
	if string(m["temperature"]) != `0` {
		t.Errorf("temperature = %s, want 0 (provider override)", string(m["temperature"]))
	}
}
