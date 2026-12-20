package models

import (
	"math"
	"testing"
	"time"
)

func TestCostCalculator_BasicPricing(t *testing.T) {
	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00},
	})

	usage := &Usage{PromptTokens: 1000, CompletionTokens: 500, TotalTokens: 1500}
	cost := calc.Calculate("gpt-4o", "openai", usage)

	// 1000 * 2.50/1M + 500 * 10.00/1M = 0.0025 + 0.005 = 0.0075
	expected := 0.0075
	if math.Abs(cost-expected) > 0.0001 {
		t.Errorf("Calculate() = %f, want %f", cost, expected)
	}
}

func TestCostCalculator_CachedTokens(t *testing.T) {
	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00, CachedPerMillion: 1.25},
	})

	usage := &Usage{PromptTokens: 1000, CompletionTokens: 500, CachedTokens: 400}
	cost := calc.Calculate("gpt-4o", "openai", usage)

	// input: (1000-400) * 2.50/1M = 0.0015
	// cached: 400 * 1.25/1M = 0.0005
	// output: 500 * 10.00/1M = 0.005
	// total: 0.007
	expected := 0.007
	if math.Abs(cost-expected) > 0.0001 {
		t.Errorf("Calculate() = %f, want %f", cost, expected)
	}
}

func TestCostCalculator_UnknownModel(t *testing.T) {
	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00},
	})

	usage := &Usage{PromptTokens: 1000, CompletionTokens: 500}
	cost := calc.Calculate("unknown-model", "openai", usage)

	if cost != 0 {
		t.Errorf("Calculate() = %f, want 0 for unknown model", cost)
	}
}

func TestCostCalculator_NilUsage(t *testing.T) {
	calc := NewCostCalculator()
	cost := calc.Calculate("gpt-4o", "openai", nil)
	if cost != 0 {
		t.Errorf("Calculate() = %f, want 0 for nil usage", cost)
	}
}

func TestCostCalculator_ZeroTokens(t *testing.T) {
	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00},
	})

	usage := &Usage{}
	cost := calc.Calculate("gpt-4o", "openai", usage)
	if cost != 0 {
		t.Errorf("Calculate() = %f, want 0 for zero tokens", cost)
	}
}

func TestCostCalculator_ReloadPricing(t *testing.T) {
	calc := NewCostCalculator()
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 2.50, OutputPerMillion: 10.00},
	})

	// Reload with new pricing
	calc.LoadPricing([]ModelPricing{
		{Model: "gpt-4o", ProviderType: "openai", InputPerMillion: 5.00, OutputPerMillion: 20.00},
	})

	usage := &Usage{PromptTokens: 1000, CompletionTokens: 500}
	cost := calc.Calculate("gpt-4o", "openai", usage)

	expected := 0.015 // 1000*5/1M + 500*20/1M
	if math.Abs(cost-expected) > 0.0001 {
		t.Errorf("Calculate() = %f, want %f after reload", cost, expected)
	}
}

func TestModelPricing_Fields(t *testing.T) {
	p := ModelPricing{
		Model:            "gpt-4o",
		ProviderType:     "openai",
		InputPerMillion:  2.50,
		OutputPerMillion: 10.00,
		Source:           "builtin",
		UpdatedAt:        time.Now(),
	}
	if p.Source != "builtin" {
		t.Errorf("Source = %q, want builtin", p.Source)
	}
}
