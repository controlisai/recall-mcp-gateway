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

// TeamSpendQuerier returns accumulated spend for a team.
type TeamSpendQuerier func(teamID string) (*BudgetSpend, error)

// BudgetChecker caches agent and team spend data with a configurable TTL.
type BudgetChecker struct {
	mu           sync.RWMutex
	cache        map[string]*BudgetSpend // "agent:{id}" or "team:{id}" → cached spend
	querier      SpendQuerier
	teamQuerier  TeamSpendQuerier
	cacheTTL     time.Duration
}

// NewBudgetChecker creates a budget checker with 60s cache TTL.
func NewBudgetChecker(querier SpendQuerier) *BudgetChecker {
	return &BudgetChecker{
		cache:    make(map[string]*BudgetSpend),
		querier:  querier,
		cacheTTL: 60 * time.Second,
	}
}

// SetTeamQuerier sets the team spend query function (Phase 2).
func (b *BudgetChecker) SetTeamQuerier(q TeamSpendQuerier) {
	b.mu.Lock()
	b.teamQuerier = q
	b.mu.Unlock()
}

// GetSpend returns cached or freshly queried spend for an agent.
func (b *BudgetChecker) GetSpend(agentID string) (*BudgetSpend, error) {
	return b.getCachedSpend("agent:"+agentID, func() (*BudgetSpend, error) {
		return b.querier(agentID)
	})
}

// GetTeamSpend returns cached or freshly queried spend for a team.
func (b *BudgetChecker) GetTeamSpend(teamID string) (*BudgetSpend, error) {
	b.mu.RLock()
	q := b.teamQuerier
	b.mu.RUnlock()
	if q == nil {
		return nil, nil // no team querier configured
	}
	return b.getCachedSpend("team:"+teamID, func() (*BudgetSpend, error) {
		return q(teamID)
	})
}

func (b *BudgetChecker) getCachedSpend(key string, fetch func() (*BudgetSpend, error)) (*BudgetSpend, error) {
	b.mu.RLock()
	cached, ok := b.cache[key]
	b.mu.RUnlock()

	if ok && time.Since(cached.FetchedAt) < b.cacheTTL {
		return cached, nil
	}

	spend, err := fetch()
	if err != nil {
		return nil, err
	}

	b.mu.Lock()
	b.cache[key] = spend
	b.mu.Unlock()

	return spend, nil
}
