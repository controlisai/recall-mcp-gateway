package models

import (
	"testing"
	"time"
)

func TestBudgetChecker_CachesResult(t *testing.T) {
	callCount := 0
	checker := NewBudgetChecker(func(agentID string) (*BudgetSpend, error) {
		callCount++
		return &BudgetSpend{DailyUSD: 1.0, MonthlyUSD: 10.0, FetchedAt: time.Now()}, nil
	})

	// First call — queries
	spend, err := checker.GetSpend("agent-1")
	if err != nil || spend == nil {
		t.Fatal("unexpected error or nil spend")
	}
	if callCount != 1 {
		t.Errorf("expected 1 query, got %d", callCount)
	}

	// Second call — cached
	spend, err = checker.GetSpend("agent-1")
	if err != nil || spend == nil {
		t.Fatal("unexpected error or nil spend on cached call")
	}
	if callCount != 1 {
		t.Errorf("expected still 1 query (cached), got %d", callCount)
	}

	// Different agent — new query
	_, _ = checker.GetSpend("agent-2")
	if callCount != 2 {
		t.Errorf("expected 2 queries for different agent, got %d", callCount)
	}
}

func TestBudgetChecker_CacheExpires(t *testing.T) {
	callCount := 0
	checker := NewBudgetChecker(func(agentID string) (*BudgetSpend, error) {
		callCount++
		return &BudgetSpend{DailyUSD: 1.0, FetchedAt: time.Now()}, nil
	})
	checker.cacheTTL = 10 * time.Millisecond // short TTL for testing

	checker.GetSpend("agent-1")
	if callCount != 1 {
		t.Fatal("expected 1 call")
	}

	time.Sleep(20 * time.Millisecond)
	checker.GetSpend("agent-1")
	if callCount != 2 {
		t.Errorf("expected 2 calls after TTL expiry, got %d", callCount)
	}
}
