// Package velocity provides sliding window counters for behavioral tracking.
package velocity

import (
	"database/sql"
	"encoding/json"
	"sync"
	"time"
)

// Config defines a velocity tracking rule.
type Config struct {
	ID             string `json:"id"`
	TeamID         string `json:"team_id"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Aggregation    string `json:"aggregation"`     // "COUNT" or "SUM"
	MatchCriteria  map[string]any `json:"match_criteria"` // tool/server/risk_tier filters
	WindowSeconds  int    `json:"window_seconds"`
	WarnThreshold  float64 `json:"warn_threshold"`
	LimitThreshold float64 `json:"limit_threshold"`
	SumAttribute   string `json:"sum_attribute,omitempty"` // for SUM: which custom attr
	CreatedAt      time.Time `json:"created_at"`
}

// State represents the current counter state for one agent+config pair.
type State struct {
	Count         float64 `json:"count"`
	WarnExceeded  bool    `json:"warn_exceeded"`
	LimitExceeded bool    `json:"limit_exceeded"`
}

// SlidingWindow tracks events within a time window.
type SlidingWindow struct {
	mu       sync.Mutex
	events   []windowEvent
	windowNs int64 // window duration in nanoseconds
}

type windowEvent struct {
	timestamp int64   // UnixNano
	value     float64 // 1.0 for COUNT, custom value for SUM
}

// NewSlidingWindow creates a sliding window counter.
func NewSlidingWindow(windowSeconds int) *SlidingWindow {
	return &SlidingWindow{
		windowNs: int64(windowSeconds) * int64(time.Second),
	}
}

// Record adds an event to the window.
func (w *SlidingWindow) Record(value float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now().UnixNano()
	w.events = append(w.events, windowEvent{timestamp: now, value: value})
	w.evict(now)
}

// Sum returns the current sum of values within the window.
func (w *SlidingWindow) Sum() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now().UnixNano()
	w.evict(now)
	var total float64
	for _, e := range w.events {
		total += e.value
	}
	return total
}

// Count returns the number of events within the window.
func (w *SlidingWindow) Count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now().UnixNano()
	w.evict(now)
	return len(w.events)
}

func (w *SlidingWindow) evict(nowNano int64) {
	cutoff := nowNano - w.windowNs
	i := 0
	for i < len(w.events) && w.events[i].timestamp < cutoff {
		i++
	}
	if i > 0 {
		w.events = w.events[i:]
	}
}

// Manager tracks velocity counters across agents and configs.
type Manager struct {
	mu       sync.RWMutex
	configs  []*Config
	counters map[string]*SlidingWindow // key: configID + ":" + agentID
	db       *sql.DB
}

// NewManager creates a velocity manager.
func NewManager(db *sql.DB) *Manager {
	return &Manager{
		counters: make(map[string]*SlidingWindow),
		db:       db,
	}
}

// SetConfigs replaces velocity configurations.
func (m *Manager) SetConfigs(configs []*Config) {
	m.mu.Lock()
	m.configs = configs
	m.mu.Unlock()
}

// RecordCall records a tool call against matching velocity configs.
func (m *Manager) RecordCall(agentID, toolName, serverName, riskTier string, customAttrs map[string]any) {
	m.mu.RLock()
	configs := make([]*Config, len(m.configs))
	copy(configs, m.configs)
	m.mu.RUnlock()

	for _, cfg := range configs {
		if !matchesCriteria(cfg.MatchCriteria, toolName, serverName, riskTier) {
			continue
		}

		key := cfg.ID + ":" + agentID
		m.mu.Lock()
		window, ok := m.counters[key]
		if !ok {
			window = NewSlidingWindow(cfg.WindowSeconds)
			m.counters[key] = window
		}
		m.mu.Unlock()

		value := 1.0
		if cfg.Aggregation == "SUM" && cfg.SumAttribute != "" {
			if v, ok := customAttrs[cfg.SumAttribute]; ok {
				if f, ok := toFloat(v); ok {
					value = f
				}
			}
		}
		window.Record(value)
	}
}

// GetState returns the velocity state for an agent across all configs.
func (m *Manager) GetState(agentID string) map[string]*State {
	m.mu.RLock()
	configs := m.configs
	m.mu.RUnlock()

	result := map[string]*State{}
	for _, cfg := range configs {
		key := cfg.ID + ":" + agentID
		m.mu.RLock()
		window, ok := m.counters[key]
		m.mu.RUnlock()

		var count float64
		if ok {
			if cfg.Aggregation == "SUM" {
				count = window.Sum()
			} else {
				count = float64(window.Count())
			}
		}

		result[cfg.Name] = &State{
			Count:         count,
			WarnExceeded:  count >= cfg.WarnThreshold,
			LimitExceeded: count >= cfg.LimitThreshold,
		}
	}
	return result
}

// CreateSchema creates the velocity tables.
func (m *Manager) CreateSchema() error {
	_, err := m.db.Exec(`
		CREATE TABLE IF NOT EXISTS velocity_configs (
			id              TEXT PRIMARY KEY,
			team_id         TEXT NOT NULL,
			name            TEXT NOT NULL,
			description     TEXT DEFAULT '',
			aggregation     TEXT NOT NULL,
			match_criteria  TEXT NOT NULL DEFAULT '{}',
			window_seconds  INTEGER NOT NULL,
			warn_threshold  REAL NOT NULL,
			limit_threshold REAL NOT NULL,
			sum_attribute   TEXT DEFAULT '',
			created_at      TEXT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS velocity_state (
			config_id TEXT NOT NULL,
			agent_id  TEXT NOT NULL,
			count     REAL NOT NULL DEFAULT 0,
			last_reset TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (config_id, agent_id)
		);
	`)
	return err
}

// LoadConfigs loads velocity configs from the database.
func (m *Manager) LoadConfigs() error {
	rows, err := m.db.Query("SELECT id, team_id, name, description, aggregation, match_criteria, window_seconds, warn_threshold, limit_threshold, sum_attribute, created_at FROM velocity_configs")
	if err != nil {
		return err
	}
	defer rows.Close()

	var configs []*Config
	for rows.Next() {
		var c Config
		var matchJSON, createdAt string
		if err := rows.Scan(&c.ID, &c.TeamID, &c.Name, &c.Description, &c.Aggregation,
			&matchJSON, &c.WindowSeconds, &c.WarnThreshold, &c.LimitThreshold, &c.SumAttribute, &createdAt); err != nil {
			return err
		}
		json.Unmarshal([]byte(matchJSON), &c.MatchCriteria)
		c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		configs = append(configs, &c)
	}
	m.SetConfigs(configs)
	return rows.Err()
}

// GetVelocityState returns the velocity state for an agent in the proxy-compatible format.
// Implements the proxy.VelocityProvider interface.
func (m *Manager) GetVelocityState(agentID string) map[string]*State {
	return m.GetState(agentID)
}

func matchesCriteria(criteria map[string]any, toolName, serverName, riskTier string) bool {
	if len(criteria) == 0 {
		return true // no filter = match all
	}
	if names, ok := criteria["tool_name"].([]any); ok {
		found := false
		for _, n := range names {
			if s, ok := n.(string); ok && s == toolName {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if servers, ok := criteria["server"].([]any); ok {
		found := false
		for _, s := range servers {
			if sv, ok := s.(string); ok && sv == serverName {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if tiers, ok := criteria["tool_risk_tier"].([]any); ok {
		found := false
		for _, t := range tiers {
			if tv, ok := t.(string); ok && tv == riskTier {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func toFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	default:
		return 0, false
	}
}
