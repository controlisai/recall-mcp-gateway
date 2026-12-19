package models

import (
	"log/slog"
	"sync"
	"time"
)

// ProviderCircuitState represents the state of a provider circuit breaker.
type ProviderCircuitState int

const (
	ProviderCircuitClosed   ProviderCircuitState = iota // normal
	ProviderCircuitOpen                                 // tripped — skip provider
	ProviderCircuitHalfOpen                             // probing — allow one call
)

func (s ProviderCircuitState) String() string {
	switch s {
	case ProviderCircuitClosed:
		return "closed"
	case ProviderCircuitOpen:
		return "open"
	case ProviderCircuitHalfOpen:
		return "half_open"
	default:
		return "unknown"
	}
}

const (
	providerCircuitFailureThreshold = 3
	providerCircuitProbeInterval    = 30 * time.Second
)

// ProviderCircuitBreaker implements a per-provider circuit breaker.
type ProviderCircuitBreaker struct {
	mu                sync.Mutex
	name              string
	state             ProviderCircuitState
	consecutiveErrors int
	lastFailure       time.Time
	lastStateChange   time.Time
	halfOpenInFlight  bool
}

// NewProviderCircuitBreaker creates a circuit breaker in CLOSED state.
func NewProviderCircuitBreaker(name string) *ProviderCircuitBreaker {
	return &ProviderCircuitBreaker{
		name:            name,
		state:           ProviderCircuitClosed,
		lastStateChange: time.Now(),
	}
}

// State returns the current circuit state, auto-transitioning OPEN→HALF_OPEN.
func (cb *ProviderCircuitBreaker) State() ProviderCircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == ProviderCircuitOpen && time.Since(cb.lastFailure) >= providerCircuitProbeInterval {
		cb.state = ProviderCircuitHalfOpen
		cb.lastStateChange = time.Now()
		cb.halfOpenInFlight = false
	}
	return cb.state
}

// AllowRequest returns true if a request should be allowed through.
func (cb *ProviderCircuitBreaker) AllowRequest() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state == ProviderCircuitOpen && time.Since(cb.lastFailure) >= providerCircuitProbeInterval {
		cb.state = ProviderCircuitHalfOpen
		cb.lastStateChange = time.Now()
		cb.halfOpenInFlight = false
	}

	switch cb.state {
	case ProviderCircuitClosed:
		return true
	case ProviderCircuitHalfOpen:
		if cb.halfOpenInFlight {
			return false
		}
		cb.halfOpenInFlight = true
		return true
	default:
		return false
	}
}

// RecordSuccess records a successful call. Resets errors and closes the circuit.
func (cb *ProviderCircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.consecutiveErrors = 0
	cb.halfOpenInFlight = false
	if cb.state != ProviderCircuitClosed {
		prev := cb.state
		cb.state = ProviderCircuitClosed
		cb.lastStateChange = time.Now()
		slog.Info("provider circuit closed", "provider", cb.name, "previous_state", prev)
	}
}

// RecordFailure records a failed call. May trip the circuit to OPEN.
func (cb *ProviderCircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.consecutiveErrors++
	cb.lastFailure = time.Now()

	if cb.consecutiveErrors >= providerCircuitFailureThreshold && cb.state == ProviderCircuitClosed {
		cb.state = ProviderCircuitOpen
		cb.lastStateChange = time.Now()
		slog.Warn("provider circuit opened", "provider", cb.name, "consecutive_failures", cb.consecutiveErrors)
	}
	if cb.state == ProviderCircuitHalfOpen {
		cb.state = ProviderCircuitOpen
		cb.lastStateChange = time.Now()
		cb.halfOpenInFlight = false
		slog.Warn("provider circuit probe failed, reopened", "provider", cb.name)
	}
}

// ProviderCircuitManager manages circuit breakers for all providers.
type ProviderCircuitManager struct {
	mu       sync.RWMutex
	breakers map[string]*ProviderCircuitBreaker
}

// NewProviderCircuitManager creates a new circuit manager.
func NewProviderCircuitManager() *ProviderCircuitManager {
	return &ProviderCircuitManager{
		breakers: make(map[string]*ProviderCircuitBreaker),
	}
}

// Get returns (or creates) the circuit breaker for a provider.
func (m *ProviderCircuitManager) Get(providerName string) *ProviderCircuitBreaker {
	m.mu.RLock()
	cb, ok := m.breakers[providerName]
	m.mu.RUnlock()
	if ok {
		return cb
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	// Double-check after acquiring write lock
	if cb, ok := m.breakers[providerName]; ok {
		return cb
	}
	cb = NewProviderCircuitBreaker(providerName)
	m.breakers[providerName] = cb
	return cb
}

// States returns current circuit state for all known providers.
func (m *ProviderCircuitManager) States() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	states := make(map[string]string, len(m.breakers))
	for name, cb := range m.breakers {
		states[name] = cb.State().String()
	}
	return states
}
