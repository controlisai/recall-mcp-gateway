package models

import (
	"context"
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
