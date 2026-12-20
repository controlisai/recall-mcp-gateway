package models

import (
	"sync"
	"time"
)

// BudgetSpend holds cached spend data for an agent.
type BudgetSpend struct {
	DailyUSD   float64
	WeeklyUSD  float64
	MonthlyUSD float64
	FetchedAt  time.Time
}

// SpendQuerier returns accumulated spend for an agent.
type SpendQuerier func(agentID string) (*BudgetSpend, error)

// BudgetChecker caches agent spend data with a configurable TTL.
type BudgetChecker struct {
	mu       sync.RWMutex
	cache    map[string]*BudgetSpend
	querier  SpendQuerier
	cacheTTL time.Duration
}

// NewBudgetChecker creates a budget checker with 60s cache TTL.
func NewBudgetChecker(querier SpendQuerier) *BudgetChecker {
	return &BudgetChecker{
		cache:    make(map[string]*BudgetSpend),
		querier:  querier,
		cacheTTL: 60 * time.Second,
	}
}

// GetSpend returns cached or freshly queried spend for an agent.
func (b *BudgetChecker) GetSpend(agentID string) (*BudgetSpend, error) {
	b.mu.RLock()
	cached, ok := b.cache[agentID]
	b.mu.RUnlock()

	if ok && time.Since(cached.FetchedAt) < b.cacheTTL {
		return cached, nil
	}

	spend, err := b.querier(agentID)
	if err != nil {
		return nil, err
	}

	b.mu.Lock()
	b.cache[agentID] = spend
	b.mu.Unlock()

	return spend, nil
}
