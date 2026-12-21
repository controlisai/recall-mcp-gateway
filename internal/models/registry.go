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
	mu                sync.RWMutex
	providers         []ProviderConfig
	aliases           []ModelAlias
	adapters          map[string]Adapter         // keyed by provider name
	factories         map[ProviderType]AdapterFactory
	selectionStrategy SelectionStrategy
	providerMetrics   map[string]*ProviderMetrics // keyed by provider name
	inferenceFallback bool                        // when true, fall back to type inference if AllowedModels scan finds nothing
}

// NewRegistry creates an empty provider registry.
// Call RegisterFactory to add adapter factories before LoadProviders.
func NewRegistry() *Registry {
	return &Registry{
		adapters:          make(map[string]Adapter),
		factories:         make(map[ProviderType]AdapterFactory),
		selectionStrategy: SelectPriority,
		providerMetrics:   make(map[string]*ProviderMetrics),
		inferenceFallback: true, // default ON for backward compatibility
	}
}

// SetInferenceFallback controls whether type inference is used when AllowedModels scan finds nothing.
func (r *Registry) SetInferenceFallback(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inferenceFallback = enabled
}

// InferenceFallbackEnabled returns whether type inference fallback is active.
func (r *Registry) InferenceFallbackEnabled() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.inferenceFallback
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
// Delegates to ResolveChain and returns the first result.
func (r *Registry) Resolve(modelName string, agentFilter ...AgentAccessFilter) (*ResolveResult, error) {
	chain := r.ResolveChain(modelName, agentFilter...)
	if len(chain) == 0 {
		return nil, fmt.Errorf("no provider found for model %q", modelName)
	}
	return &chain[0], nil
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

// FindProvider returns a copy of a provider config by name, or nil.
func (r *Registry) FindProvider(name string) *ProviderConfig {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for i := range r.providers {
		if r.providers[i].Name == name {
			cp := r.providers[i]
			return &cp
		}
	}
	return nil
}

// GetAdapter returns the adapter for a named provider, or nil.
func (r *Registry) GetAdapter(name string) Adapter {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.adapters[name]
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

	// 1. Enabled aliases — grouped under "aliases" (gateway-level abstractions, not provider-native)
	for _, a := range r.aliases {
		if a.Enabled && !seen[a.Alias] {
			seen[a.Alias] = true
			models = append(models, ModelInfo{ID: a.Alias, OwnedBy: "aliases"})
		}
	}

	// 2. Provider allowed_models entries (only explicit — empty means "accepts any" but nothing to list)
	for _, p := range r.providers {
		if !p.Enabled {
			continue
		}
		for _, m := range p.AllowedModels {
			if !seen[m] {
				seen[m] = true
				models = append(models, ModelInfo{ID: m, OwnedBy: p.Name})
			}
		}
	}

	return models
}

// AgentAccessFilter is called during resolution to check if an agent can use a (provider, model) combination.
// Returns true if access is allowed. When nil, all access is permitted.
type AgentAccessFilter func(providerName, model string) bool

// resolveCandidate pairs a provider config with its adapter for sorting and selection.
type resolveCandidate struct {
	cfg     ProviderConfig
	adapter Adapter
}

// ResolveChain returns an ordered list of (provider, model, adapter) candidates
// for a given model name. Used by the handler for fallback retries.
//
// Resolution order:
//  1. Alias exact match → alias chain (primary + fallbacks)
//  2. Explicit prefix "provider/model" → single provider
//  3. Strategy-based: AllowedModels scan across ALL providers (cross-type)
//  4. Inference-based fallback: type inference for providers with empty AllowedModels
//
// The optional agentFilter narrows candidates at each step.
func (r *Registry) ResolveChain(modelName string, agentFilter ...AgentAccessFilter) []ResolveResult {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var filter AgentAccessFilter
	if len(agentFilter) > 0 {
		filter = agentFilter[0]
	}

	requestedModel := modelName

	// Step 1: Check aliases first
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

		// Apply agent filter to alias chain
		chain = r.applyAgentFilter(chain, filter)
		if len(chain) > 0 {
			return chain
		}
	}

	// Step 2: Explicit provider prefix "provider-name/model-name"
	if idx := strings.Index(modelName, "/"); idx > 0 {
		providerName := modelName[:idx]
		model := modelName[idx+1:]
		if adapter, ok := r.adapters[providerName]; ok {
			if cfg := r.findProvider(providerName); cfg != nil {
				if r.isModelAllowed(cfg, model) {
					chain := []ResolveResult{{
						Adapter: adapter, Provider: *cfg,
						Model: model, RequestedModel: requestedModel,
					}}
					return r.applyAgentFilter(chain, filter)
				}
			}
		}
		return nil
	}

	// Step 3: Strategy-based resolution — scan AllowedModels across ALL providers
	if chain := r.resolveByAllowedModels(modelName, requestedModel, filter); len(chain) > 0 {
		return chain
	}

	// Step 4: Inference-based fallback — type inference for providers with empty AllowedModels
	if r.inferenceFallback {
		if chain := r.resolveByTypeInference(modelName, requestedModel, filter); len(chain) > 0 {
			return chain
		}
	}

	return nil
}

// resolveByAllowedModels scans all providers with explicit AllowedModels for the given model.
// Returns candidates sorted by selection strategy. Providers with empty AllowedModels are skipped
// (they mean "accept anything" and would match every model name).
func (r *Registry) resolveByAllowedModels(modelName, requestedModel string, filter AgentAccessFilter) []ResolveResult {
	var candidates []resolveCandidate

	for i := range r.providers {
		p := &r.providers[i]
		if !p.Enabled || len(p.AllowedModels) == 0 {
			continue
		}
		for _, m := range p.AllowedModels {
			if strings.EqualFold(m, modelName) {
				if adapter, ok := r.adapters[p.Name]; ok {
					candidates = append(candidates, resolveCandidate{cfg: *p, adapter: adapter})
				}
				break
			}
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	r.sortCandidates(candidates)
	chain := r.buildChain(candidates, modelName, requestedModel)
	return r.applyAgentFilter(chain, filter)
}

// resolveByTypeInference uses model name prefix to infer provider type, then collects
// all enabled providers of that type. This is the fallback for providers with empty AllowedModels.
func (r *Registry) resolveByTypeInference(modelName, requestedModel string, filter AgentAccessFilter) []ResolveResult {
	providerType := InferProviderType(modelName)
	if providerType == "" {
		return nil
	}

	var candidates []resolveCandidate

	for i := range r.providers {
		p := &r.providers[i]
		if p.Type != providerType || !p.Enabled || !r.isModelAllowed(p, modelName) {
			continue
		}
		if adapter, ok := r.adapters[p.Name]; ok {
			candidates = append(candidates, resolveCandidate{cfg: *p, adapter: adapter})
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	r.sortCandidates(candidates)
	chain := r.buildChain(candidates, modelName, requestedModel)
	return r.applyAgentFilter(chain, filter)
}

// sortCandidates sorts providers by the current selection strategy.
func (r *Registry) sortCandidates(candidates []resolveCandidate) {
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			if r.shouldSwap(&candidates[i].cfg, &candidates[j].cfg) {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
}

// shouldSwap returns true if b should come before a in the sorted order.
func (r *Registry) shouldSwap(a, b *ProviderConfig) bool {
	switch r.selectionStrategy {
	case SelectCost:
		aCost := metricCost(r.providerMetrics[a.Name])
		bCost := metricCost(r.providerMetrics[b.Name])
		if bCost < aCost {
			return true
		}
		if bCost == aCost {
			return r.priorityBetter(b, a)
		}
		return false
	case SelectLatency:
		aLat := metricLatency(r.providerMetrics[a.Name])
		bLat := metricLatency(r.providerMetrics[b.Name])
		if bLat < aLat {
			return true
		}
		if bLat == aLat {
			return r.priorityBetter(b, a)
		}
		return false
	default: // SelectPriority
		return r.priorityBetter(b, a)
	}
}

// buildChain converts sorted candidates into a ResolveResult slice.
func (r *Registry) buildChain(candidates []resolveCandidate, model, requestedModel string) []ResolveResult {
	chain := make([]ResolveResult, 0, len(candidates))
	for _, c := range candidates {
		chain = append(chain, ResolveResult{
			Adapter: c.adapter, Provider: c.cfg,
			Model: model, RequestedModel: requestedModel,
		})
	}
	return chain
}

// applyAgentFilter removes candidates the agent is not permitted to use.
func (r *Registry) applyAgentFilter(chain []ResolveResult, filter AgentAccessFilter) []ResolveResult {
	if filter == nil {
		return chain
	}
	filtered := make([]ResolveResult, 0, len(chain))
	for _, c := range chain {
		if filter(c.Provider.Name, c.Model) {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

