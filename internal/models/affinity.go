package models

import (
	"log/slog"
	"sync"
	"time"
)

// AffinityBinding records which provider and credential served a session+model pair.
type AffinityBinding struct {
	Provider     string
	CredentialID string
	Model        string
	BoundAt      time.Time
	LastUsed     time.Time
}

// AffinityStore maintains session-to-provider stickiness for prompt cache reuse.
// Bindings are in-memory with TTL-based expiry (by design — same as safety rail state).
type AffinityStore struct {
	mu       sync.RWMutex
	bindings map[string]*AffinityBinding // key: sessionID + ":" + model
	ttl      time.Duration
	stopCh   chan struct{}
}

// NewAffinityStore creates a store with the given TTL for binding expiry.
func NewAffinityStore(ttl time.Duration) *AffinityStore {
	if ttl <= 0 {
		ttl = time.Hour
	}
	s := &AffinityStore{
		bindings: make(map[string]*AffinityBinding),
		ttl:      ttl,
		stopCh:   make(chan struct{}),
	}
	go s.cleanup()
	return s
}

// Lookup returns the binding for a session+model pair, or nil if not found/expired.
func (s *AffinityStore) Lookup(sessionID, model string) *AffinityBinding {
	if sessionID == "" {
		return nil
	}
	key := sessionID + ":" + model
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.bindings[key]
	if !ok {
		return nil
	}
	if time.Since(b.LastUsed) > s.ttl {
		return nil // expired, cleanup will remove it
	}
	return b
}

// Bind records a successful provider+credential selection for a session+model pair.
// Only called on successful responses — failed requests don't create bindings.
func (s *AffinityStore) Bind(sessionID, model, provider, credentialID string) {
	if sessionID == "" {
		return
	}
	key := sessionID + ":" + model
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.bindings[key]; ok {
		existing.Provider = provider
		existing.CredentialID = credentialID
		existing.LastUsed = now
	} else {
		s.bindings[key] = &AffinityBinding{
			Provider:     provider,
			CredentialID: credentialID,
			Model:        model,
			BoundAt:      now,
			LastUsed:     now,
		}
	}
}

// Invalidate removes the binding for a session+model pair.
// Called when the bound provider is no longer in the chain (circuit open, removed).
func (s *AffinityStore) Invalidate(sessionID, model string) {
	if sessionID == "" {
		return
	}
	key := sessionID + ":" + model
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bindings[key]; ok {
		delete(s.bindings, key)
		slog.Debug("affinity binding invalidated", "session", sessionID, "model", model)
	}
}

// Touch refreshes the LastUsed timestamp for an existing binding.
func (s *AffinityStore) Touch(sessionID, model string) {
	if sessionID == "" {
		return
	}
	key := sessionID + ":" + model
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.bindings[key]; ok {
		b.LastUsed = time.Now()
	}
}

// Count returns the number of active bindings (for testing/metrics).
func (s *AffinityStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.bindings)
}

// Stop halts the background cleanup goroutine.
func (s *AffinityStore) Stop() {
	close(s.stopCh)
}

// cleanup removes expired bindings every 60 seconds.
func (s *AffinityStore) cleanup() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.mu.Lock()
			now := time.Now()
			for key, b := range s.bindings {
				if now.Sub(b.LastUsed) > s.ttl {
					delete(s.bindings, key)
				}
			}
			s.mu.Unlock()
		case <-s.stopCh:
			return
		}
	}
}

// ReorderChainByAffinity moves the bound provider to the front of the chain if present.
// Returns the reordered chain and whether affinity was applied ("hit", "miss", or "new").
func ReorderChainByAffinity(chain []ResolveResult, binding *AffinityBinding) ([]ResolveResult, string) {
	if binding == nil {
		return chain, "new"
	}

	// Find the bound provider in the chain
	boundIdx := -1
	for i, c := range chain {
		if c.Provider.Name == binding.Provider {
			boundIdx = i
			break
		}
	}

	if boundIdx < 0 {
		// Bound provider is not in the chain (removed, circuit open)
		return chain, "miss"
	}

	if boundIdx == 0 {
		// Already at front
		return chain, "hit"
	}

	// Move bound provider to front, preserve order of rest
	reordered := make([]ResolveResult, 0, len(chain))
	reordered = append(reordered, chain[boundIdx])
	reordered = append(reordered, chain[:boundIdx]...)
	reordered = append(reordered, chain[boundIdx+1:]...)
	return reordered, "hit"
}

// ExtractSessionIDFromHeaders extracts a session ID from HTTP headers for affinity binding.
// Priority: X-Session-Id → X-Claude-Code-Session-Id → empty (no affinity).
func ExtractSessionIDFromHeaders(getHeader func(string) string) string {
	if id := getHeader("X-Session-Id"); id != "" {
		if len(id) > 255 {
			return id[:255]
		}
		return id
	}
	if id := getHeader("X-Claude-Code-Session-Id"); id != "" {
		if len(id) > 255 {
			return id[:255]
		}
		return id
	}
	return ""
}
