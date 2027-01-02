package models

import (
	"testing"
	"time"
)

func TestAffinityStore_LookupMiss(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	if b := store.Lookup("session1", "gpt-4o"); b != nil {
		t.Error("expected nil for unknown session")
	}
}

func TestAffinityStore_BindAndLookup(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")

	b := store.Lookup("session1", "gpt-4o")
	if b == nil {
		t.Fatal("expected binding for session1:gpt-4o")
	}
	if b.Provider != "openai" {
		t.Errorf("Provider = %q, want %q", b.Provider, "openai")
	}
	if b.CredentialID != "cred-1" {
		t.Errorf("CredentialID = %q, want %q", b.CredentialID, "cred-1")
	}
}

func TestAffinityStore_DifferentModels(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")
	store.Bind("session1", "claude-3", "anthropic", "cred-2")

	b1 := store.Lookup("session1", "gpt-4o")
	b2 := store.Lookup("session1", "claude-3")

	if b1.Provider != "openai" {
		t.Errorf("gpt-4o Provider = %q, want openai", b1.Provider)
	}
	if b2.Provider != "anthropic" {
		t.Errorf("claude-3 Provider = %q, want anthropic", b2.Provider)
	}
}

func TestAffinityStore_Invalidate(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")
	store.Invalidate("session1", "gpt-4o")

	if b := store.Lookup("session1", "gpt-4o"); b != nil {
		t.Error("expected nil after invalidation")
	}
}

func TestAffinityStore_TTLExpiry(t *testing.T) {
	store := NewAffinityStore(50 * time.Millisecond) // very short TTL
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")

	// Should exist immediately
	if b := store.Lookup("session1", "gpt-4o"); b == nil {
		t.Fatal("expected binding before TTL")
	}

	// Wait for expiry
	time.Sleep(60 * time.Millisecond)

	// Should be expired
	if b := store.Lookup("session1", "gpt-4o"); b != nil {
		t.Error("expected nil after TTL expiry")
	}
}

func TestAffinityStore_TouchRefreshesTTL(t *testing.T) {
	store := NewAffinityStore(100 * time.Millisecond)
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")

	// Touch at 50ms (before expiry)
	time.Sleep(50 * time.Millisecond)
	store.Touch("session1", "gpt-4o")

	// At 80ms from bind (30ms after touch) — should still be alive
	time.Sleep(30 * time.Millisecond)
	if b := store.Lookup("session1", "gpt-4o"); b == nil {
		t.Error("expected binding to survive after touch")
	}
}

func TestAffinityStore_EmptySessionID(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	// Empty session ID should be a no-op
	store.Bind("", "gpt-4o", "openai", "cred-1")
	if b := store.Lookup("", "gpt-4o"); b != nil {
		t.Error("expected nil for empty session ID")
	}
	if store.Count() != 0 {
		t.Error("expected 0 bindings for empty session ID")
	}
}

func TestAffinityStore_BindUpdatesExisting(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	store.Bind("session1", "gpt-4o", "openai", "cred-1")
	store.Bind("session1", "gpt-4o", "anthropic", "cred-2") // fallback happened

	b := store.Lookup("session1", "gpt-4o")
	if b.Provider != "anthropic" {
		t.Errorf("Provider after rebind = %q, want anthropic", b.Provider)
	}
	if b.CredentialID != "cred-2" {
		t.Errorf("CredentialID after rebind = %q, want cred-2", b.CredentialID)
	}
	if store.Count() != 1 {
		t.Errorf("Count = %d, want 1 (should not create duplicate)", store.Count())
	}
}

func TestAffinityStore_Count(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	if store.Count() != 0 {
		t.Errorf("Count = %d, want 0", store.Count())
	}

	store.Bind("s1", "m1", "p1", "c1")
	store.Bind("s2", "m1", "p1", "c1")
	if store.Count() != 2 {
		t.Errorf("Count = %d, want 2", store.Count())
	}
}

func TestReorderChainByAffinity_Hit(t *testing.T) {
	chain := []ResolveResult{
		{Provider: ProviderConfig{Name: "openai"}, Model: "gpt-4o"},
		{Provider: ProviderConfig{Name: "anthropic"}, Model: "claude-3"},
		{Provider: ProviderConfig{Name: "ollama"}, Model: "llama"},
	}

	binding := &AffinityBinding{Provider: "anthropic"}
	reordered, status := ReorderChainByAffinity(chain, binding)

	if status != "hit" {
		t.Errorf("status = %q, want hit", status)
	}
	if reordered[0].Provider.Name != "anthropic" {
		t.Errorf("first provider = %q, want anthropic", reordered[0].Provider.Name)
	}
	if len(reordered) != 3 {
		t.Errorf("chain length = %d, want 3", len(reordered))
	}
}

func TestReorderChainByAffinity_AlreadyFirst(t *testing.T) {
	chain := []ResolveResult{
		{Provider: ProviderConfig{Name: "openai"}, Model: "gpt-4o"},
		{Provider: ProviderConfig{Name: "anthropic"}, Model: "claude-3"},
	}

	binding := &AffinityBinding{Provider: "openai"}
	reordered, status := ReorderChainByAffinity(chain, binding)

	if status != "hit" {
		t.Errorf("status = %q, want hit", status)
	}
	if reordered[0].Provider.Name != "openai" {
		t.Errorf("first provider = %q, want openai", reordered[0].Provider.Name)
	}
}

func TestReorderChainByAffinity_Miss(t *testing.T) {
	chain := []ResolveResult{
		{Provider: ProviderConfig{Name: "openai"}, Model: "gpt-4o"},
	}

	binding := &AffinityBinding{Provider: "anthropic"} // not in chain
	_, status := ReorderChainByAffinity(chain, binding)

	if status != "miss" {
		t.Errorf("status = %q, want miss", status)
	}
}

func TestReorderChainByAffinity_NoBinding(t *testing.T) {
	chain := []ResolveResult{
		{Provider: ProviderConfig{Name: "openai"}, Model: "gpt-4o"},
	}

	_, status := ReorderChainByAffinity(chain, nil)

	if status != "new" {
		t.Errorf("status = %q, want new", status)
	}
}

func TestExtractSessionIDFromHeaders(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		expected string
	}{
		{"X-Session-Id takes priority", map[string]string{"X-Session-Id": "s1", "X-Claude-Code-Session-Id": "s2"}, "s1"},
		{"fallback to Claude Code header", map[string]string{"X-Claude-Code-Session-Id": "s2"}, "s2"},
		{"empty when no headers", map[string]string{}, ""},
		{"truncated at 255 chars", map[string]string{"X-Session-Id": string(make([]byte, 300))}, string(make([]byte, 255))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getter := func(key string) string { return tt.headers[key] }
			got := ExtractSessionIDFromHeaders(getter)
			if got != tt.expected {
				t.Errorf("ExtractSessionIDFromHeaders() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestAffinityStore_ConcurrentAccess(t *testing.T) {
	store := NewAffinityStore(time.Hour)
	defer store.Stop()

	done := make(chan struct{})
	for i := 0; i < 100; i++ {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			session := "session"
			model := "model"
			store.Bind(session, model, "provider", "cred")
			store.Lookup(session, model)
			store.Touch(session, model)
			store.Count()
		}(i)
	}
	for i := 0; i < 100; i++ {
		<-done
	}
}
