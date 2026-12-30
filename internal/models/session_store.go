package models

import (
	"sync"
	"time"
)

// SessionStore maps X-Claude-Code-Session-Id → agentID for subscription passthrough.
// In-memory for standalone/single-pod, Redis for multi-pod.
type SessionStore interface {
	// Set records a session→agent mapping (called from MCP auth path).
	Set(sessionID, agentID string)
	// Get looks up the agent for a session (called from /v1/messages handler).
	Get(sessionID string) (agentID string, found bool)
	// Touch refreshes the TTL (called on every request with known session).
	Touch(sessionID string)
	// Delete removes a mapping (called on MCP session DELETE).
	Delete(sessionID string)
}

// MemorySessionStore is an in-memory session store with TTL-based cleanup.
type MemorySessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*sessionEntry
	ttl      time.Duration
	stopCh   chan struct{}
}

type sessionEntry struct {
	agentID  string
	lastSeen time.Time
}

// NewMemorySessionStore creates an in-memory session store.
// TTL defaults to 30 minutes. Starts a background cleanup goroutine.
func NewMemorySessionStore(ttl time.Duration) *MemorySessionStore {
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	s := &MemorySessionStore{
		sessions: make(map[string]*sessionEntry),
		ttl:      ttl,
		stopCh:   make(chan struct{}),
	}
	go s.cleanupLoop()
	return s
}

func (s *MemorySessionStore) Set(sessionID, agentID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sessionID] = &sessionEntry{
		agentID:  agentID,
		lastSeen: time.Now(),
	}
}

func (s *MemorySessionStore) Get(sessionID string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.sessions[sessionID]
	if !ok {
		return "", false
	}
	return e.agentID, true
}

func (s *MemorySessionStore) Touch(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.sessions[sessionID]; ok {
		e.lastSeen = time.Now()
	}
}

func (s *MemorySessionStore) Delete(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, sessionID)
}

// GetSessionByAgent returns the most recently active session ID for a given agent.
// Used to correlate MCP tool calls (which lack session header) with LLM calls that established the session.
func (s *MemorySessionStore) GetSessionByAgent(agentID string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var bestID string
	var bestTime time.Time
	for id, e := range s.sessions {
		if e.agentID == agentID && e.lastSeen.After(bestTime) {
			bestID = id
			bestTime = e.lastSeen
		}
	}
	return bestID, bestID != ""
}

// Count returns the number of active sessions (for testing/metrics).
func (s *MemorySessionStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.sessions)
}

// Stop terminates the background cleanup goroutine.
func (s *MemorySessionStore) Stop() {
	close(s.stopCh)
}

func (s *MemorySessionStore) cleanupLoop() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-s.stopCh:
			return
		}
	}
}

func (s *MemorySessionStore) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, e := range s.sessions {
		if now.Sub(e.lastSeen) > s.ttl {
			delete(s.sessions, id)
		}
	}
}
