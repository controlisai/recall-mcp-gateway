package models

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// ProviderType identifies the LLM provider backend.
type ProviderType string

const (
	ProviderOpenAI    ProviderType = "openai"
	ProviderAnthropic ProviderType = "anthropic"
	ProviderGoogle    ProviderType = "google"
	ProviderBedrock   ProviderType = "bedrock"
	ProviderAzure     ProviderType = "azure"
	ProviderOllama    ProviderType = "ollama"
)

// ValidProviderTypes is the set of supported provider types.
var ValidProviderTypes = map[ProviderType]bool{
	ProviderOpenAI:    true,
	ProviderAnthropic: true,
	ProviderGoogle:    true,
	ProviderBedrock:   true,
	ProviderAzure:     true,
	ProviderOllama:    true,
}

// ProviderConfig holds the configuration for an upstream LLM provider instance.
type ProviderConfig struct {
	Name             string            `json:"name" yaml:"name"`
	Type             ProviderType      `json:"type" yaml:"type"`
	BaseURL          string            `json:"base_url,omitempty" yaml:"base_url"`
	APIKey           string            `json:"-" yaml:"api_key"`                          // never in JSON responses
	CredentialHash   string            `json:"credential_set,omitempty" yaml:"-"`         // SHA-256 presence indicator
	AllowedModels    []string          `json:"allowed_models,omitempty" yaml:"allowed_models"`
	IsDefault        bool              `json:"is_default" yaml:"is_default"`
	Priority         int               `json:"priority" yaml:"priority"`
	Enabled          bool              `json:"enabled" yaml:"enabled"`
	TimeoutMs        int               `json:"timeout_ms" yaml:"timeout_ms"`
	MaxRetries       int               `json:"max_retries" yaml:"max_retries"`
	Config           map[string]any    `json:"config,omitempty" yaml:"config"`
	ModelMappings    map[string]string `json:"model_mappings,omitempty" yaml:"model_mappings"`       // canonical → deployment name (gateway→provider rewrite)
	RequestOverrides map[string]any    `json:"request_overrides,omitempty" yaml:"request_overrides"` // injected into outbound request body (provider wins over client)
	UpdatedAt        time.Time         `json:"updated_at" yaml:"-"`
}

// MapModel translates a canonical model name to the provider-specific deployment name.
// Returns the canonical name unchanged if no mapping exists.
func (pc *ProviderConfig) MapModel(canonical string) string {
	if pc.ModelMappings != nil {
		if mapped, ok := pc.ModelMappings[canonical]; ok {
			return mapped
		}
	}
	return canonical
}

// DefaultBaseURL returns the default API base URL for a provider type.
func DefaultBaseURL(pt ProviderType) string {
	switch pt {
	case ProviderOpenAI:
		return "https://api.openai.com/v1"
	case ProviderAnthropic:
		return "https://api.anthropic.com"
	case ProviderGoogle:
		return "https://generativelanguage.googleapis.com/v1beta"
	case ProviderAzure:
		return "" // requires per-instance config: https://{resource}.openai.azure.com
	case ProviderBedrock:
		return "" // constructed from region: https://bedrock-runtime.{region}.amazonaws.com
	case ProviderOllama:
		return "http://localhost:11434"
	default:
		return ""
	}
}

// EffectiveBaseURL returns the configured base URL or the default for the provider type.
func (pc *ProviderConfig) EffectiveBaseURL() string {
	if pc.BaseURL != "" {
		return pc.BaseURL
	}
	return DefaultBaseURL(pc.Type)
}

// EffectiveTimeout returns the configured timeout or the default (30s).
func (pc *ProviderConfig) EffectiveTimeout() time.Duration {
	if pc.TimeoutMs > 0 {
		return time.Duration(pc.TimeoutMs) * time.Millisecond
	}
	return 30 * time.Second
}

// EffectiveMaxRetries returns the configured max retries or the default (2).
func (pc *ProviderConfig) EffectiveMaxRetries() int {
	if pc.MaxRetries > 0 {
		return pc.MaxRetries
	}
	return 2
}

// StreamChunkCallback is called for each SSE chunk during streaming.
// The raw SSE line (including "data: " prefix) is passed for proxying.
// Return a non-nil error to abort the stream.
type StreamChunkCallback func(chunk []byte) error

// Adapter translates between OpenAI-format requests and a specific provider's API.
// Each provider type (OpenAI, Anthropic, Ollama, etc.) implements this interface.
type Adapter interface {
	// Complete sends a non-streaming chat completion request and returns the response.
	Complete(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error)

	// StreamComplete sends a streaming request. Calls onChunk for each SSE line.
	// Returns accumulated usage from the final chunk (or estimated if provider doesn't report).
	StreamComplete(ctx context.Context, req *ChatCompletionRequest, onChunk StreamChunkCallback) (*Usage, error)

	// ProviderName returns the provider instance name (e.g., "openai-prod").
	ProviderName() string
}

// ModelDiscoverer is optionally implemented by adapters that can list available models.
type ModelDiscoverer interface {
	// DiscoverModels probes the provider API and returns available model IDs.
	DiscoverModels(ctx context.Context) ([]string, error)
}

// KnownModelsForType returns a static list of known models for provider types
// that don't support live discovery (e.g., Anthropic).
func KnownModelsForType(pt ProviderType) []string {
	switch pt {
	case ProviderAnthropic:
		return []string{
			"claude-opus-4-6-20260801", "claude-sonnet-4-6-20260610",
			"claude-opus-4-5-20250918", "claude-sonnet-4-5-20250514",
			"claude-haiku-4-5-20251001",
		}
	case ProviderAzure:
		return []string{"gpt-4o", "gpt-4o-mini", "gpt-4.1", "gpt-4.1-mini", "o3-mini", "o4-mini"}
	case ProviderBedrock:
		return []string{
			"anthropic.claude-sonnet-4-5-20250514-v1:0", "anthropic.claude-haiku-4-5-20251001-v1:0",
			"amazon.nova-pro-v1:0", "amazon.nova-lite-v1:0",
		}
	default:
		return nil
	}
}

// AdapterFactory creates an Adapter for a given provider configuration.
type AdapterFactory func(cfg ProviderConfig, client *http.Client) Adapter

// UsageRecorder persists model usage records.
type UsageRecorder interface {
	RecordModelUsage(record *ModelUsageRecord) error
}

// PricingStore loads and saves model pricing data.
type PricingStore interface {
	LoadModelPricing() ([]ModelPricing, error)
	SaveModelPricing(pricing *ModelPricing) error
}

// ProviderStore manages provider configurations in the database.
type ProviderStore interface {
	LoadProviders() ([]ProviderConfig, error)
	SaveProvider(cfg *ProviderConfig) error
	DeleteProvider(name string) error
}

// ProviderError represents an error response from an upstream LLM provider.
type ProviderError struct {
	StatusCode int
	Body       string
	Provider   string
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("%s returned %d: %s", e.Provider, e.StatusCode, e.Body)
}

// IsRetryable returns true if the error is likely transient (5xx, 429).
func (e *ProviderError) IsRetryable() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= 500
}
