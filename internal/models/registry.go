package models

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// SelectionStrategy controls how the best provider is chosen when multiple match.
type SelectionStrategy string

const (
	SelectPriority SelectionStrategy = "priority" // default: is_default + priority number
	SelectCost     SelectionStrategy = "cost"     // prefer lowest input_per_million
	SelectLatency  SelectionStrategy = "latency"  // prefer lowest average latency
)

// ProviderMetrics holds runtime cost and latency data for provider selection.
type ProviderMetrics struct {
	CostPerMillion float64 // input token cost from pricing table
	AvgLatencyMs   float64 // average response latency
}

// Registry manages providers and resolves model names to adapters.
type Registry struct {
	mu               sync.RWMutex
	providers        []ProviderConfig
	aliases          []ModelAlias
	adapters         map[string]Adapter         // keyed by provider name
	factories        map[ProviderType]AdapterFactory
	selectionStrategy SelectionStrategy
	providerMetrics  map[string]*ProviderMetrics // keyed by provider name
}

// NewRegistry creates an empty provider registry.
// Call RegisterFactory to add adapter factories before LoadProviders.
func NewRegistry() *Registry {
	return &Registry{
		adapters:          make(map[string]Adapter),
		factories:         make(map[ProviderType]AdapterFactory),
		selectionStrategy: SelectPriority,
		providerMetrics:   make(map[string]*ProviderMetrics),
	}
}

// SetSelectionStrategy sets the provider selection strategy.
func (r *Registry) SetSelectionStrategy(s SelectionStrategy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.selectionStrategy = s
}

// SelectionStrategyName returns the current strategy name.
func (r *Registry) SelectionStrategyName() SelectionStrategy {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.selectionStrategy
}

// UpdateProviderMetrics sets cost and latency data for a provider.
func (r *Registry) UpdateProviderMetrics(providerName string, metrics *ProviderMetrics) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providerMetrics[providerName] = metrics
}

// UpdateProviderLatency updates just the latency metric for a provider.
func (r *Registry) UpdateProviderLatency(providerName string, latencyMs float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.providerMetrics[providerName]
	if !ok {
		m = &ProviderMetrics{}
		r.providerMetrics[providerName] = m
	}
	// EWMA with alpha 0.3 for responsive latency tracking
	if m.AvgLatencyMs == 0 {
		m.AvgLatencyMs = latencyMs
	} else {
		m.AvgLatencyMs = m.AvgLatencyMs*0.7 + latencyMs*0.3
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
// Selection depends on strategy: priority (default), cost, or latency.
func (r *Registry) findBestProvider(pt ProviderType, model string) *ProviderConfig {
	var best *ProviderConfig
	var bestMetrics *ProviderMetrics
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
			bestMetrics = r.providerMetrics[p.Name]
			continue
		}

		pMetrics := r.providerMetrics[p.Name]

		switch r.selectionStrategy {
		case SelectCost:
			// Lower cost wins; fall back to priority on tie
			pCost := metricCost(pMetrics)
			bCost := metricCost(bestMetrics)
			if pCost < bCost || (pCost == bCost && r.priorityBetter(p, best)) {
				best = p
				bestMetrics = pMetrics
			}
		case SelectLatency:
			// Lower latency wins; fall back to priority on tie
			pLat := metricLatency(pMetrics)
			bLat := metricLatency(bestMetrics)
			if pLat < bLat || (pLat == bLat && r.priorityBetter(p, best)) {
				best = p
				bestMetrics = pMetrics
			}
		default: // SelectPriority
			if r.priorityBetter(p, best) {
				best = p
				bestMetrics = pMetrics
			}
		}
	}
	return best
}

// priorityBetter returns true if p should be preferred over best by priority rules.
func (r *Registry) priorityBetter(p, best *ProviderConfig) bool {
	if p.IsDefault && !best.IsDefault {
		return true
	}
	if !p.IsDefault && best.IsDefault {
		return false
	}
	return p.Priority < best.Priority
}

func metricCost(m *ProviderMetrics) float64 {
	if m == nil {
		return 1e9 // unknown cost sorts last
	}
	return m.CostPerMillion
}

func metricLatency(m *ProviderMetrics) float64 {
	if m == nil {
		return 1e9 // unknown latency sorts last
	}
	return m.AvgLatencyMs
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

// ModelInfo describes a model available through the gateway.
type ModelInfo struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
}

// ListModels returns all models available through enabled providers and aliases.
// Deduplicated by model ID.
func (r *Registry) ListModels() []ModelInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	seen := make(map[string]bool)
	var models []ModelInfo

	// 1. Enabled aliases
	for _, a := range r.aliases {
		if a.Enabled && !seen[a.Alias] {
			seen[a.Alias] = true
			models = append(models, ModelInfo{ID: a.Alias, OwnedBy: a.Provider})
		}
	}

	// 2. Provider models — explicit allowed_models or well-known models for the type
	for _, p := range r.providers {
		if !p.Enabled {
			continue
		}
		modelList := p.AllowedModels
		if len(modelList) == 0 {
			modelList = wellKnownModels(p.Type)
		}
		for _, m := range modelList {
			if !seen[m] {
				seen[m] = true
				models = append(models, ModelInfo{ID: m, OwnedBy: p.Name})
			}
		}
	}

	return models
}

// wellKnownModels returns common model names for a provider type.
// Used when provider has no explicit allowed_models (accepts all).
func wellKnownModels(pt ProviderType) []string {
	switch pt {
	case ProviderOpenAI:
		return []string{"gpt-4o", "gpt-4o-mini", "gpt-4.1", "gpt-4.1-mini", "gpt-4.1-nano", "o3", "o3-mini", "o4-mini"}
	case ProviderAnthropic:
		return []string{"claude-sonnet-4-5-20250514", "claude-haiku-4-5-20251001", "claude-opus-4-5-20250918", "claude-sonnet-4-6-20260610", "claude-opus-4-6-20260801"}
	case ProviderOllama:
		return []string{"llama3.2", "llama3.1", "mistral", "codellama", "phi3"}
	case ProviderGoogle:
		return []string{"gemini-2.5-pro", "gemini-2.5-flash", "gemini-2.0-flash"}
	default:
		return nil
	}
}

// ResolveChain returns an ordered list of (provider, model, adapter) candidates
// for a given model name. Used by the handler for fallback retries.
// Order: alias primary → alias Fallbacks → alias legacy fallback → (or) inferred providers.
func (r *Registry) ResolveChain(modelName string) []ResolveResult {
	r.mu.RLock()
	defer r.mu.RUnlock()

	requestedModel := modelName

	// Check aliases first
	for _, a := range r.aliases {
		if a.Alias != modelName || !a.Enabled {
			continue
		}

		var chain []ResolveResult

		// Primary
		if adapter, ok := r.adapters[a.Provider]; ok {
			if cfg := r.findProvider(a.Provider); cfg != nil {
				chain = append(chain, ResolveResult{
					Adapter: adapter, Provider: *cfg,
					Model: a.Model, RequestedModel: requestedModel,
				})
			}
		}

		// Ordered fallbacks (new field)
		for _, fb := range a.Fallbacks {
			if adapter, ok := r.adapters[fb.Provider]; ok {
				if cfg := r.findProvider(fb.Provider); cfg != nil {
					model := fb.Model
					if model == "" {
						model = a.Model
					}
					chain = append(chain, ResolveResult{
						Adapter: adapter, Provider: *cfg,
						Model: model, RequestedModel: requestedModel,
					})
				}
			}
		}

		// Legacy single fallback (backward compat)
		if a.FallbackProvider != "" {
			// Skip if already in chain via Fallbacks
			alreadyInChain := false
			for _, c := range chain {
				if c.Provider.Name == a.FallbackProvider {
					alreadyInChain = true
					break
				}
			}
			if !alreadyInChain {
				if adapter, ok := r.adapters[a.FallbackProvider]; ok {
					if cfg := r.findProvider(a.FallbackProvider); cfg != nil {
						model := a.FallbackModel
						if model == "" {
							model = a.Model
						}
						chain = append(chain, ResolveResult{
							Adapter: adapter, Provider: *cfg,
							Model: model, RequestedModel: requestedModel,
						})
					}
				}
			}
		}

		if len(chain) > 0 {
			return chain
		}
	}

	// Not an alias — try explicit provider prefix
	if idx := strings.Index(modelName, "/"); idx > 0 {
		providerName := modelName[:idx]
		model := modelName[idx+1:]
		if adapter, ok := r.adapters[providerName]; ok {
			if cfg := r.findProvider(providerName); cfg != nil {
				if r.isModelAllowed(cfg, model) {
					return []ResolveResult{{
						Adapter: adapter, Provider: *cfg,
						Model: model, RequestedModel: requestedModel,
					}}
				}
			}
		}
		return nil
	}

	// Infer provider type — return all matching providers as chain
	providerType := InferProviderType(modelName)
	if providerType == "" {
		return nil
	}

	var chain []ResolveResult
	// Collect all enabled providers of this type, sorted by priority
	type scored struct {
		cfg     ProviderConfig
		adapter Adapter
	}
	var candidates []scored
	for i := range r.providers {
		p := &r.providers[i]
		if p.Type != providerType || !p.Enabled || !r.isModelAllowed(p, modelName) {
			continue
		}
		if adapter, ok := r.adapters[p.Name]; ok {
			candidates = append(candidates, scored{cfg: *p, adapter: adapter})
		}
	}
	// Sort: is_default first, then lower priority
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			swap := false
			if candidates[j].cfg.IsDefault && !candidates[i].cfg.IsDefault {
				swap = true
			} else if candidates[i].cfg.IsDefault == candidates[j].cfg.IsDefault && candidates[j].cfg.Priority < candidates[i].cfg.Priority {
				swap = true
			}
			if swap {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
	for _, c := range candidates {
		chain = append(chain, ResolveResult{
			Adapter: c.adapter, Provider: c.cfg,
			Model: modelName, RequestedModel: requestedModel,
		})
	}
	return chain
}

