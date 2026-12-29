package models

import (
	"testing"
	"time"
)

func TestMemorySessionStore_SetGet(t *testing.T) {
	s := NewMemorySessionStore(5 * time.Minute)
	defer s.Stop()

	s.Set("session-1", "agent-alice")
	agent, found := s.Get("session-1")
	if !found {
		t.Fatal("expected session to be found")
	}
	if agent != "agent-alice" {
		t.Errorf("agent = %q, want agent-alice", agent)
	}
}

func TestMemorySessionStore_NotFound(t *testing.T) {
	s := NewMemorySessionStore(5 * time.Minute)
	defer s.Stop()

	_, found := s.Get("nonexistent")
	if found {
		t.Error("expected session to not be found")
	}
}

func TestMemorySessionStore_Delete(t *testing.T) {
	s := NewMemorySessionStore(5 * time.Minute)
	defer s.Stop()

	s.Set("session-1", "agent-alice")
	s.Delete("session-1")

	_, found := s.Get("session-1")
	if found {
		t.Error("expected session to be deleted")
	}
}

func TestMemorySessionStore_TTLExpiry(t *testing.T) {
	s := NewMemorySessionStore(50 * time.Millisecond)
	defer s.Stop()

	s.Set("session-1", "agent-alice")

	// Should exist immediately
	if _, found := s.Get("session-1"); !found {
		t.Fatal("expected session to exist")
	}

	// Wait for TTL
	time.Sleep(100 * time.Millisecond)
	s.cleanup() // force cleanup

	if _, found := s.Get("session-1"); found {
		t.Error("expected session to be expired")
	}
}

func TestMemorySessionStore_TouchRefreshesTTL(t *testing.T) {
	s := NewMemorySessionStore(100 * time.Millisecond)
	defer s.Stop()

	s.Set("session-1", "agent-alice")

	// Touch after 60ms (before 100ms expiry)
	time.Sleep(60 * time.Millisecond)
	s.Touch("session-1")

	// Wait another 60ms (120ms total, but Touch reset the clock)
	time.Sleep(60 * time.Millisecond)
	s.cleanup()

	if _, found := s.Get("session-1"); !found {
		t.Error("expected session to survive after Touch")
	}
}

func TestMemorySessionStore_OverwriteAgent(t *testing.T) {
	s := NewMemorySessionStore(5 * time.Minute)
	defer s.Stop()

	s.Set("session-1", "agent-alice")
	s.Set("session-1", "agent-bob")

	agent, _ := s.Get("session-1")
	if agent != "agent-bob" {
		t.Errorf("agent = %q, want agent-bob (overwritten)", agent)
	}
}

func TestMemorySessionStore_MultipleSessions(t *testing.T) {
	s := NewMemorySessionStore(5 * time.Minute)
	defer s.Stop()

	s.Set("s1", "alice")
	s.Set("s2", "bob")
	s.Set("s3", "carol")

	if s.Count() != 3 {
		t.Errorf("count = %d, want 3", s.Count())
	}

	a1, _ := s.Get("s1")
	a2, _ := s.Get("s2")
	a3, _ := s.Get("s3")

	if a1 != "alice" || a2 != "bob" || a3 != "carol" {
		t.Errorf("got %q %q %q, want alice bob carol", a1, a2, a3)
	}
}
