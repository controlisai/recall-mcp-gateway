package models

import (
	"log/slog"
	"regexp"
	"sync"
)

// CostCalculator computes estimated cost from token usage and a pricing table.
type CostCalculator struct {
	mu      sync.RWMutex
	pricing map[string]ModelPricing // key: "model:providerType"
}

// NewCostCalculator creates a cost calculator.
func NewCostCalculator() *CostCalculator {
	return &CostCalculator{
		pricing: make(map[string]ModelPricing),
	}
}

// LoadPricing replaces the pricing table.
func (c *CostCalculator) LoadPricing(entries []ModelPricing) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pricing = make(map[string]ModelPricing, len(entries))
	for _, p := range entries {
		c.pricing[pricingKey(p.Model, p.ProviderType)] = p
	}
}

// Calculate returns the estimated cost in USD for the given usage.
// Returns 0 if no pricing is found for the model.
func (c *CostCalculator) Calculate(model, providerType string, usage *Usage) float64 {
	if usage == nil {
		return 0
	}

	c.mu.RLock()
	p, ok := c.pricing[pricingKey(model, providerType)]
	if !ok {
		// Try stripping date suffix (e.g., "gpt-5.4-nano-2026-04-21" → "gpt-5.4-nano")
		p, ok = c.fuzzyMatch(model, providerType)
	}
	c.mu.RUnlock()

	if !ok {
		slog.Debug("no pricing for model", "model", model, "provider_type", providerType)
		return 0
	}

	inputCost := float64(usage.PromptTokens) * p.InputPerMillion / 1_000_000
	outputCost := float64(usage.CompletionTokens) * p.OutputPerMillion / 1_000_000
	cachedCost := float64(usage.CachedTokens) * p.CachedPerMillion / 1_000_000

	// Cached tokens are a subset of prompt tokens that were served from cache.
	// Adjust: prompt cost = (prompt - cached) * input_rate + cached * cached_rate.
	if usage.CachedTokens > 0 && usage.CachedTokens <= usage.PromptTokens {
		inputCost = float64(usage.PromptTokens-usage.CachedTokens) * p.InputPerMillion / 1_000_000
	}

	return inputCost + outputCost + cachedCost
}

// PricingModels returns all unique model names from the pricing table with their provider types.
func (c *CostCalculator) PricingModels() []ModelPricing {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]ModelPricing, 0, len(c.pricing))
	for _, p := range c.pricing {
		out = append(out, p)
	}
	return out
}

// dateSuffix matches trailing date patterns like -20260421, -2026-04-21, -20250514
var dateSuffix = regexp.MustCompile(`-\d{4}-?\d{2}-?\d{2}$`)

// fuzzyMatch tries to find pricing by stripping date suffixes from the model name.
// Must be called while c.mu is held (at least RLock).
func (c *CostCalculator) fuzzyMatch(model, providerType string) (ModelPricing, bool) {
	base := dateSuffix.ReplaceAllString(model, "")
	if base != model {
		if p, ok := c.pricing[pricingKey(base, providerType)]; ok {
			return p, true
		}
	}
	return ModelPricing{}, false
}

func pricingKey(model, providerType string) string {
	return model + ":" + providerType
}
