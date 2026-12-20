package models

import (
	"testing"
)

func TestProviderConfig_EffectiveBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		cfg     ProviderConfig
		want    string
	}{
		{"explicit URL", ProviderConfig{BaseURL: "https://custom.api.com", Type: ProviderOpenAI}, "https://custom.api.com"},
		{"openai default", ProviderConfig{Type: ProviderOpenAI}, "https://api.openai.com/v1"},
		{"anthropic default", ProviderConfig{Type: ProviderAnthropic}, "https://api.anthropic.com"},
		{"ollama default", ProviderConfig{Type: ProviderOllama}, "http://localhost:11434"},
		{"azure no default", ProviderConfig{Type: ProviderAzure}, ""},
		{"bedrock no default", ProviderConfig{Type: ProviderBedrock}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.EffectiveBaseURL(); got != tt.want {
				t.Errorf("EffectiveBaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProviderConfig_EffectiveTimeout(t *testing.T) {
	cfg := ProviderConfig{TimeoutMs: 5000}
	if got := cfg.EffectiveTimeout().Milliseconds(); got != 5000 {
		t.Errorf("EffectiveTimeout() = %dms, want 5000ms", got)
	}

	cfg2 := ProviderConfig{}
	if got := cfg2.EffectiveTimeout().Milliseconds(); got != 30000 {
		t.Errorf("EffectiveTimeout() = %dms, want 30000ms (default)", got)
	}
}

func TestProviderConfig_EffectiveMaxRetries(t *testing.T) {
	cfg := ProviderConfig{MaxRetries: 5}
	if got := cfg.EffectiveMaxRetries(); got != 5 {
		t.Errorf("EffectiveMaxRetries() = %d, want 5", got)
	}

	cfg2 := ProviderConfig{}
	if got := cfg2.EffectiveMaxRetries(); got != 2 {
		t.Errorf("EffectiveMaxRetries() = %d, want 2 (default)", got)
	}
}

func TestProviderError_Error(t *testing.T) {
	err := &ProviderError{StatusCode: 429, Body: "rate limited", Provider: "openai"}
	if got := err.Error(); got != "openai returned 429: rate limited" {
		t.Errorf("Error() = %q", got)
	}
}

func TestProviderError_IsRetryable(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{429, true},
		{500, true},
		{502, true},
		{503, true},
		{400, false},
		{401, false},
		{403, false},
		{404, false},
	}

	for _, tt := range tests {
		err := &ProviderError{StatusCode: tt.status, Provider: "test"}
		if got := err.IsRetryable(); got != tt.want {
			t.Errorf("IsRetryable(%d) = %v, want %v", tt.status, got, tt.want)
		}
	}
}

func TestValidProviderTypes(t *testing.T) {
	for _, pt := range []ProviderType{ProviderOpenAI, ProviderAnthropic, ProviderGoogle, ProviderBedrock, ProviderAzure, ProviderOllama} {
		if !ValidProviderTypes[pt] {
			t.Errorf("ValidProviderTypes[%q] = false, want true", pt)
		}
	}
	if ValidProviderTypes["invalid"] {
		t.Error("ValidProviderTypes[\"invalid\"] = true, want false")
	}
}
