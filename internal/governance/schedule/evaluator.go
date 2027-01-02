// Package schedule provides temporal governance window evaluation.
package schedule

import (
	"database/sql"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Config defines a schedule governance window.
type Config struct {
	ID             string `json:"id"`
	TeamID         string `json:"team_id"`
	Name           string `json:"name"`
	CronExpression string `json:"cron_expression"` // simplified: "HH-HH DOW" (e.g., "09-17 1-5" = Mon-Fri 9am-5pm)
	Timezone       string `json:"timezone"`
	Semantics      string `json:"semantics"` // "INSIDE" or "OUTSIDE"
	CreatedAt      time.Time `json:"created_at"`
}

// Evaluator evaluates schedule configs against the current time.
type Evaluator struct {
	mu      sync.RWMutex
	configs []*Config
	db      *sql.DB
}

// NewEvaluator creates a schedule evaluator.
func NewEvaluator(db *sql.DB) *Evaluator {
	return &Evaluator{db: db}
}

// SetConfigs replaces schedule configurations.
func (e *Evaluator) SetConfigs(configs []*Config) {
	e.mu.Lock()
	e.configs = configs
	e.mu.Unlock()
}

// IsActive checks if a named schedule is currently active.
func (e *Evaluator) IsActive(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, cfg := range e.configs {
		if cfg.Name == name {
			return e.evaluateConfig(cfg)
		}
	}
	return false // unknown schedule → inactive
}

// GetState returns the active state of all schedules.
func (e *Evaluator) GetState() map[string]bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := map[string]bool{}
	for _, cfg := range e.configs {
		result[cfg.Name] = e.evaluateConfig(cfg)
	}
	return result
}

func (e *Evaluator) evaluateConfig(cfg *Config) bool {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	inWindow := isInWindow(cfg.CronExpression, now)

	switch cfg.Semantics {
	case "OUTSIDE":
		return !inWindow // active when OUTSIDE the window
	default: // "INSIDE"
		return inWindow // active when INSIDE the window
	}
}

// isInWindow checks if the current time falls within the simplified schedule.
// Format: "startHour-endHour dayStart-dayEnd" (e.g., "09-17 1-5" = Mon-Fri 9am-5pm).
// Also supports just hours: "09-17" (all days).
func isInWindow(expr string, now time.Time) bool {
	var startHour, endHour, dayStart, dayEnd int
	n, _ := parseScheduleExpr(expr, &startHour, &endHour, &dayStart, &dayEnd)
	if n < 2 {
		return true // can't parse → treat as always active
	}

	hour := now.Hour()
	hourOK := hour >= startHour && hour < endHour

	if n >= 4 {
		// Day-of-week check (1=Monday, 7=Sunday, matching Go's time.Weekday)
		dow := int(now.Weekday())
		if dow == 0 {
			dow = 7 // Sunday = 7
		}
		return hourOK && dow >= dayStart && dow <= dayEnd
	}

	return hourOK
}

func parseScheduleExpr(expr string, startH, endH, dayS, dayE *int) (int, error) {
	count := 0
	// Simple parser for "HH-HH" or "HH-HH D-D"
	parts := splitSpaces(expr)
	if len(parts) >= 1 {
		if n, _ := parseRange(parts[0], startH, endH); n == 2 {
			count = 2
		}
	}
	if len(parts) >= 2 {
		if n, _ := parseRange(parts[1], dayS, dayE); n == 2 {
			count = 4
		}
	}
	return count, nil
}

func parseRange(s string, a, b *int) (int, error) {
	for i := 0; i < len(s); i++ {
		if s[i] == '-' {
			*a = atoi(s[:i])
			*b = atoi(s[i+1:])
			return 2, nil
		}
	}
	return 0, nil
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}

func splitSpaces(s string) []string {
	var parts []string
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' {
			if start >= 0 {
				parts = append(parts, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return parts
}

// CreateSchema creates the schedule_configs table.
func (e *Evaluator) CreateSchema() error {
	_, err := e.db.Exec(`
		CREATE TABLE IF NOT EXISTS schedule_configs (
			id              TEXT PRIMARY KEY,
			team_id         TEXT NOT NULL,
			name            TEXT NOT NULL,
			cron_expression TEXT NOT NULL,
			timezone        TEXT NOT NULL DEFAULT 'UTC',
			semantics       TEXT NOT NULL DEFAULT 'INSIDE',
			created_at      TEXT NOT NULL
		)
	`)
	return err
}

// LoadConfigs loads schedule configs from the database.
func (e *Evaluator) LoadConfigs() error {
	rows, err := e.db.Query("SELECT id, team_id, name, cron_expression, timezone, semantics, created_at FROM schedule_configs")
	if err != nil {
		return err
	}
	defer rows.Close()

	var configs []*Config
	for rows.Next() {
		var c Config
		var createdAt string
		if err := rows.Scan(&c.ID, &c.TeamID, &c.Name, &c.CronExpression, &c.Timezone, &c.Semantics, &createdAt); err != nil {
			return err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		configs = append(configs, &c)
	}
	e.SetConfigs(configs)
	return rows.Err()
}

// SaveConfig persists a schedule config.
func (e *Evaluator) SaveConfig(c *Config) error {
	if c.ID == "" {
		c.ID = uuid.New().String()
	}
	if c.Timezone == "" {
		c.Timezone = "UTC"
	}
	if c.Semantics == "" {
		c.Semantics = "INSIDE"
	}
	c.CreatedAt = time.Now().UTC()

	_, err := e.db.Exec(`
		INSERT OR REPLACE INTO schedule_configs (id, team_id, name, cron_expression, timezone, semantics, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.TeamID, c.Name, c.CronExpression, c.Timezone, c.Semantics,
		c.CreatedAt.Format(time.RFC3339),
	)
	return err
}
