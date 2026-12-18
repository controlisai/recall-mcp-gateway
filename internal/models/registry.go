package models

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// Registry manages providers and resolves model names to adapters.
type Registry struct {
	mu        sync.RWMutex
	providers []ProviderConfig
	aliases   []ModelAlias
	adapters  map[string]Adapter // keyed by provider name
	factories map[ProviderType]AdapterFactory
}

// NewRegistry creates an empty provider registry.
// Call RegisterFactory to add adapter factories before LoadProviders.
func NewRegistry() *Registry {
	return &Registry{
		adapters:  make(map[string]Adapter),
		factories: make(map[ProviderType]AdapterFactory),
	}
}

// RegisterFactory adds an adapter factory for a provider type.
func (r *Registry) RegisterFactory(pt ProviderType, f AdapterFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[pt] = f
}

// LoadProviders replaces the provider list and rebuilds adapters.
func (r *Registry) LoadProviders(providers []ProviderConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.providers = providers
	r.adapters = make(map[string]Adapter, len(providers))

	for _, p := range providers {
		if !p.Enabled {
			continue
		}
		factory, ok := r.factories[p.Type]
		if !ok {
			continue // unsupported provider type
		}
		client := &http.Client{Timeout: p.EffectiveTimeout()}
		r.adapters[p.Name] = factory(p, client)
	}
}

// Providers returns a copy of the current provider list.
func (r *Registry) Providers() []ProviderConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ProviderConfig, len(r.providers))
	copy(out, r.providers)
	return out
}

// LoadAliases replaces the alias list.
func (r *Registry) LoadAliases(aliases []ModelAlias) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.aliases = aliases
}

// Aliases returns a copy of the current alias list.
func (r *Registry) Aliases() []ModelAlias {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ModelAlias, len(r.aliases))
	copy(out, r.aliases)
	return out
}

// ResolveResult holds the resolved provider and model for a request.
type ResolveResult struct {
	Adapter        Adapter
	Provider       ProviderConfig
	Model          string // actual model name (after alias resolution)
	RequestedModel string // what the agent asked for
}

// Resolve finds the adapter and provider for a given model name.
// Resolution order:
//  1. Exact provider name match if model contains "/" (e.g., "openai-prod/gpt-4o")
//  2. Model name pattern matching → provider type → default provider of that type
//  3. Among multiple providers of the same type: priority (lower wins), then is_default
func (r *Registry) Resolve(modelName string) (*ResolveResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	requestedModel := modelName

	// Check aliases first
	for _, a := range r.aliases {
		if a.Alias == modelName && a.Enabled {
			adapter, ok := r.adapters[a.Provider]
			if !ok {
				// Try fallback
				if a.FallbackProvider != "" {
					adapter, ok = r.adapters[a.FallbackProvider]
					if ok {
						cfg := r.findProvider(a.FallbackProvider)
						if cfg != nil {
							fallbackModel := a.FallbackModel
							if fallbackModel == "" {
								fallbackModel = a.Model // use primary model name if no fallback model specified
							}
							return &ResolveResult{
								Adapter:        adapter,
								Provider:       *cfg,
								Model:          fallbackModel,
								RequestedModel: requestedModel,
							}, nil
						}
					}
				}
				return nil, fmt.Errorf("alias %q: provider %q not found or disabled", a.Alias, a.Provider)
			}
			cfg := r.findProvider(a.Provider)
			if cfg == nil {
				return nil, fmt.Errorf("alias %q: provider %q config not found", a.Alias, a.Provider)
			}
			return &ResolveResult{
				Adapter:        adapter,
				Provider:       *cfg,
				Model:          a.Model,
				RequestedModel: requestedModel,
			}, nil
		}
	}

	// Check for explicit provider prefix: "provider-name/model-name"
	if idx := strings.Index(modelName, "/"); idx > 0 {
		providerName := modelName[:idx]
		model := modelName[idx+1:]
		adapter, ok := r.adapters[providerName]
		if !ok {
			return nil, fmt.Errorf("provider %q not found or disabled", providerName)
		}
		cfg := r.findProvider(providerName)
		if cfg == nil {
			return nil, fmt.Errorf("provider %q config not found", providerName)
		}
		if err := r.checkModelAllowed(cfg, model); err != nil {
			return nil, err
		}
		return &ResolveResult{
			Adapter:        adapter,
			Provider:       *cfg,
			Model:          model,
			RequestedModel: requestedModel,
		}, nil
	}

	// Infer provider type from model name
	providerType := InferProviderType(modelName)
	if providerType == "" {
		return nil, fmt.Errorf("cannot determine provider for model %q", modelName)
	}

	// Find the best provider of this type
	cfg := r.findBestProvider(providerType, modelName)
	if cfg == nil {
		return nil, fmt.Errorf("no enabled provider of type %q for model %q", providerType, modelName)
	}

	adapter, ok := r.adapters[cfg.Name]
	if !ok {
		return nil, fmt.Errorf("adapter not initialized for provider %q", cfg.Name)
	}

	return &ResolveResult{
		Adapter:        adapter,
		Provider:       *cfg,
		Model:          modelName,
		RequestedModel: requestedModel,
	}, nil
}

// InferProviderType determines the provider type from a model name.
func InferProviderType(model string) ProviderType {
	m := strings.ToLower(model)
	switch {
	case strings.HasPrefix(m, "gpt-") ||
		strings.HasPrefix(m, "o1") ||
		strings.HasPrefix(m, "o3") ||
		strings.HasPrefix(m, "o4") ||
		strings.HasPrefix(m, "chatgpt-") ||
		strings.HasPrefix(m, "dall-e") ||
		strings.HasPrefix(m, "tts-") ||
		strings.HasPrefix(m, "whisper"):
		return ProviderOpenAI
	case strings.HasPrefix(m, "claude-"):
		return ProviderAnthropic
	case strings.HasPrefix(m, "gemini-"):
		return ProviderGoogle
	case strings.HasPrefix(m, "llama") ||
		strings.HasPrefix(m, "mistral") ||
		strings.HasPrefix(m, "mixtral") ||
		strings.HasPrefix(m, "codellama") ||
		strings.HasPrefix(m, "phi-") ||
		strings.HasPrefix(m, "qwen") ||
		strings.HasPrefix(m, "deepseek") ||
		strings.HasPrefix(m, "command-r"):
		return ProviderOllama
	default:
		return ""
	}
}

// findProvider returns the config for a named provider.
func (r *Registry) findProvider(name string) *ProviderConfig {
	for i := range r.providers {
		if r.providers[i].Name == name {
			return &r.providers[i]
		}
	}
	return nil
}

// findBestProvider finds the best enabled provider for a given type and model.
// Priority: enabled + model allowed + (is_default > lower priority number).
func (r *Registry) findBestProvider(pt ProviderType, model string) *ProviderConfig {
	var best *ProviderConfig
	for i := range r.providers {
		p := &r.providers[i]
		if p.Type != pt || !p.Enabled {
			continue
		}
		if !r.isModelAllowed(p, model) {
			continue
		}
		if best == nil {
			best = p
			continue
		}
		// Prefer is_default
		if p.IsDefault && !best.IsDefault {
			best = p
			continue
		}
		if !p.IsDefault && best.IsDefault {
			continue
		}
		// Same default status: prefer lower priority number
		if p.Priority < best.Priority {
			best = p
		}
	}
	return best
}

// isModelAllowed checks if a model is in the provider's allowed list.
// Empty allowed list means all models are permitted.
func (r *Registry) isModelAllowed(cfg *ProviderConfig, model string) bool {
	if len(cfg.AllowedModels) == 0 {
		return true
	}
	for _, allowed := range cfg.AllowedModels {
		if allowed == model {
			return true
		}
	}
	return false
}

// checkModelAllowed returns an error if the model is not in the provider's allowed list.
func (r *Registry) checkModelAllowed(cfg *ProviderConfig, model string) error {
	if !r.isModelAllowed(cfg, model) {
		return fmt.Errorf("model %q not allowed on provider %q", model, cfg.Name)
	}
	return nil
}

