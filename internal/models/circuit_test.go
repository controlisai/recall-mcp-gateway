package models

import (
	"testing"
	"time"
)

func TestProviderCircuitBreaker_ClosedAllowsAll(t *testing.T) {
	cb := NewProviderCircuitBreaker("test")
	if !cb.AllowRequest() {
		t.Error("closed circuit should allow requests")
	}
	if cb.State() != ProviderCircuitClosed {
		t.Errorf("state = %v, want closed", cb.State())
	}
}

func TestProviderCircuitBreaker_TripsAfterThreshold(t *testing.T) {
	cb := NewProviderCircuitBreaker("test")
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}
	if cb.State() != ProviderCircuitOpen {
		t.Errorf("state = %v, want open after 3 failures", cb.State())
	}
	if cb.AllowRequest() {
		t.Error("open circuit should reject requests")
	}
}

func TestProviderCircuitBreaker_SuccessResets(t *testing.T) {
	cb := NewProviderCircuitBreaker("test")
	cb.RecordFailure()
	cb.RecordFailure()
	cb.RecordSuccess()
	if cb.State() != ProviderCircuitClosed {
		t.Errorf("state = %v, want closed after success", cb.State())
	}
}

func TestProviderCircuitBreaker_HalfOpenProbe(t *testing.T) {
	cb := NewProviderCircuitBreaker("test")
	for i := 0; i < 3; i++ {
		cb.RecordFailure()
	}
	// Manually fast-forward lastFailure
	cb.mu.Lock()
	cb.lastFailure = time.Now().Add(-31 * time.Second)
	cb.mu.Unlock()

	if cb.State() != ProviderCircuitHalfOpen {
		t.Errorf("state = %v, want half_open after probe interval", cb.State())
	}
	// First request allowed (probe)
	if !cb.AllowRequest() {
		t.Error("half_open should allow one probe")
	}
	// Second request blocked
	if cb.AllowRequest() {
		t.Error("half_open should block second concurrent probe")
	}
}

func TestProviderCircuitManager_GetOrCreate(t *testing.T) {
	m := NewProviderCircuitManager()
	cb1 := m.Get("openai")
	cb2 := m.Get("openai")
	if cb1 != cb2 {
		t.Error("Get should return same instance for same provider")
	}
	cb3 := m.Get("anthropic")
	if cb1 == cb3 {
		t.Error("different providers should have different breakers")
	}
}

func TestProviderCircuitManager_States(t *testing.T) {
	m := NewProviderCircuitManager()
	m.Get("openai")
	m.Get("anthropic")
	for i := 0; i < 3; i++ {
		m.Get("anthropic").RecordFailure()
	}
	states := m.States()
	if states["openai"] != "closed" {
		t.Errorf("openai state = %q, want closed", states["openai"])
	}
	if states["anthropic"] != "open" {
		t.Errorf("anthropic state = %q, want open", states["anthropic"])
	}
}
