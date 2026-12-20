package models

import (
	"context"
	"testing"
	"time"
)

func TestCredentialPool_SelectWeighted(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 3, Enabled: true},
		{ID: "key-2", ProviderName: "openai", APIKey: "sk-2", Weight: 1, Enabled: true},
	})

	counts := map[string]int{}
	for i := 0; i < 1000; i++ {
		id, key := pool.SelectCredential("openai")
		if key == "" {
			t.Fatal("expected non-empty key")
		}
		counts[id]++
	}

	// key-1 should be selected ~3x more often than key-2
	if counts["key-1"] < counts["key-2"] {
		t.Errorf("key-1 (weight 3) should be selected more than key-2 (weight 1): %v", counts)
	}
}

func TestCredentialPool_SkipsDisabled(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: false},
		{ID: "key-2", ProviderName: "openai", APIKey: "sk-2", Weight: 1, Enabled: true},
	})

	for i := 0; i < 100; i++ {
		id, _ := pool.SelectCredential("openai")
		if id == "key-1" {
			t.Fatal("disabled key should not be selected")
		}
	}
}

func TestCredentialPool_SkipsRateLimited(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: true},
		{ID: "key-2", ProviderName: "openai", APIKey: "sk-2", Weight: 1, Enabled: true},
	})

	pool.MarkRateLimited("key-1")

	for i := 0; i < 100; i++ {
		id, _ := pool.SelectCredential("openai")
		if id == "key-1" {
			t.Fatal("rate-limited key should not be selected")
		}
	}
}

func TestCredentialPool_NoCredentials(t *testing.T) {
	pool := NewCredentialPool()
	id, key := pool.SelectCredential("nonexistent")
	if id != "" || key != "" {
		t.Errorf("expected empty for unknown provider, got id=%q key=%q", id, key)
	}
}

func TestCredentialPool_HasCredentials(t *testing.T) {
	pool := NewCredentialPool()
	if pool.HasCredentials("openai") {
		t.Error("should not have credentials before loading")
	}
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: true},
	})
	if !pool.HasCredentials("openai") {
		t.Error("should have credentials after loading")
	}
}

func TestCredentialPool_CallCounts(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: true},
	})

	for i := 0; i < 5; i++ {
		pool.SelectCredential("openai")
	}

	counts := pool.CallCounts()
	if counts["key-1"] != 5 {
		t.Errorf("expected 5 calls, got %d", counts["key-1"])
	}
}

func TestCredentialFromContext(t *testing.T) {
	ctx := context.Background()
	if v := CredentialFromContext(ctx); v != "" {
		t.Error("empty context should return empty string")
	}

	ctx = context.WithValue(ctx, CredentialOverrideKey, "sk-override")
	if v := CredentialFromContext(ctx); v != "sk-override" {
		t.Errorf("expected sk-override, got %q", v)
	}
}

func TestCredentialPool_RecordSuccess(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: true},
		{ID: "key-2", ProviderName: "openai", APIKey: "sk-2", Weight: 1, Enabled: true},
	})

	pool.MarkRateLimited("key-1")
	pool.RecordSuccess("key-1")

	// key-1 should be selectable again
	selected := false
	for i := 0; i < 100; i++ {
		id, _ := pool.SelectCredential("openai")
		if id == "key-1" {
			selected = true
			break
		}
	}
	if !selected {
		t.Error("key-1 should be selectable after RecordSuccess")
	}
}

func TestCredentialPool_AllRateLimitedFallback(t *testing.T) {
	pool := NewCredentialPool()
	pool.LoadCredentials("openai", []ProviderCredential{
		{ID: "key-1", ProviderName: "openai", APIKey: "sk-1", Weight: 1, Enabled: true},
	})

	pool.MarkRateLimited("key-1")

	// All rate-limited — should still return a key (best effort)
	_, key := pool.SelectCredential("openai")
	if key == "" {
		t.Error("all rate-limited should still return a key as fallback")
	}
}

// Suppress unused import warning for time package
var _ = time.Now
