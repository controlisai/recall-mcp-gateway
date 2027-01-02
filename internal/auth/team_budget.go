package auth

import (
	"database/sql"
	"time"
)

// TeamBudget holds per-team model spend limits.
type TeamBudget struct {
	TeamID     string  `json:"team_id"`
	DailyUSD   float64 `json:"daily_usd"`   // 0 = no limit
	WeeklyUSD  float64 `json:"weekly_usd"`  // 0 = no limit
	MonthlyUSD float64 `json:"monthly_usd"` // 0 = no limit
	ResetMode  string  `json:"reset_mode"`  // "rolling" or "calendar"
	Action     string  `json:"action"`      // "block" or "defer"
	UpdatedAt  time.Time `json:"updated_at"`
}

// TeamBudgetStore provides CRUD for team budgets.
type TeamBudgetStore struct {
	db *sql.DB
}

// NewTeamBudgetStore creates a team budget store.
func NewTeamBudgetStore(db *sql.DB) *TeamBudgetStore {
	return &TeamBudgetStore{db: db}
}

// CreateSchema creates the team_budgets table.
func (s *TeamBudgetStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS team_budgets (
			team_id       TEXT PRIMARY KEY,
			daily_usd     REAL DEFAULT 0,
			weekly_usd    REAL DEFAULT 0,
			monthly_usd   REAL DEFAULT 0,
			reset_mode    TEXT DEFAULT 'rolling',
			action        TEXT DEFAULT 'block',
			updated_at    TEXT NOT NULL
		)
	`)
	return err
}

// Get returns the budget for a team, or nil if not configured.
func (s *TeamBudgetStore) Get(teamID string) (*TeamBudget, error) {
	var b TeamBudget
	var updatedAt string
	err := s.db.QueryRow(
		"SELECT team_id, daily_usd, weekly_usd, monthly_usd, reset_mode, action, updated_at FROM team_budgets WHERE team_id = ?",
		teamID,
	).Scan(&b.TeamID, &b.DailyUSD, &b.WeeklyUSD, &b.MonthlyUSD, &b.ResetMode, &b.Action, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.UpdatedAt = parseTime(updatedAt)
	return &b, nil
}

// Upsert creates or updates a team's budget.
func (s *TeamBudgetStore) Upsert(b *TeamBudget) error {
	if b.ResetMode == "" {
		b.ResetMode = "rolling"
	}
	if b.Action == "" {
		b.Action = "block"
	}
	b.UpdatedAt = time.Now().UTC()

	_, err := s.db.Exec(`
		INSERT INTO team_budgets (team_id, daily_usd, weekly_usd, monthly_usd, reset_mode, action, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (team_id) DO UPDATE SET
			daily_usd = excluded.daily_usd,
			weekly_usd = excluded.weekly_usd,
			monthly_usd = excluded.monthly_usd,
			reset_mode = excluded.reset_mode,
			action = excluded.action,
			updated_at = excluded.updated_at`,
		b.TeamID, b.DailyUSD, b.WeeklyUSD, b.MonthlyUSD, b.ResetMode, b.Action, formatTime(b.UpdatedAt),
	)
	return err
}

// Delete removes a team's budget configuration.
func (s *TeamBudgetStore) Delete(teamID string) error {
	_, err := s.db.Exec("DELETE FROM team_budgets WHERE team_id = ?", teamID)
	return err
}

// List returns all configured team budgets.
func (s *TeamBudgetStore) List() ([]*TeamBudget, error) {
	rows, err := s.db.Query("SELECT team_id, daily_usd, weekly_usd, monthly_usd, reset_mode, action, updated_at FROM team_budgets")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var budgets []*TeamBudget
	for rows.Next() {
		var b TeamBudget
		var updatedAt string
		if err := rows.Scan(&b.TeamID, &b.DailyUSD, &b.WeeklyUSD, &b.MonthlyUSD, &b.ResetMode, &b.Action, &updatedAt); err != nil {
			return nil, err
		}
		b.UpdatedAt = parseTime(updatedAt)
		budgets = append(budgets, &b)
	}
	return budgets, rows.Err()
}

// PeriodStart computes the start time for a budget period based on reset mode.
func PeriodStart(resetMode, period string) time.Time {
	now := time.Now().UTC()
	switch resetMode + ":" + period {
	case "calendar:daily":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	case "calendar:weekly":
		weekday := now.Weekday()
		if weekday == time.Sunday {
			weekday = 7
		}
		daysBack := int(weekday) - int(time.Monday)
		return time.Date(now.Year(), now.Month(), now.Day()-daysBack, 0, 0, 0, 0, time.UTC)
	case "calendar:monthly":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	case "rolling:daily":
		return now.Add(-24 * time.Hour)
	case "rolling:weekly":
		return now.Add(-7 * 24 * time.Hour)
	case "rolling:monthly":
		return now.Add(-30 * 24 * time.Hour)
	default:
		return now.Add(-24 * time.Hour) // fallback: rolling daily
	}
}

// ExceedsBudget checks if spend exceeds any configured limit.
// Returns the exceeded period name ("daily", "weekly", "monthly") or empty string.
func (b *TeamBudget) ExceedsBudget(spend *BudgetSpendResult) string {
	if b.DailyUSD > 0 && spend.DailyUSD >= b.DailyUSD {
		return "daily"
	}
	if b.WeeklyUSD > 0 && spend.WeeklyUSD >= b.WeeklyUSD {
		return "weekly"
	}
	if b.MonthlyUSD > 0 && spend.MonthlyUSD >= b.MonthlyUSD {
		return "monthly"
	}
	return ""
}

// BudgetSpendResult holds spend amounts for budget checking.
type BudgetSpendResult struct {
	DailyUSD   float64
	WeeklyUSD  float64
	MonthlyUSD float64
}

// TeamBudgetStatus is the API response for a team's budget status.
type TeamBudgetStatus struct {
	TeamID   string  `json:"team_id"`
	TeamName string  `json:"team_name"`
	Daily    *BudgetPeriodStatus `json:"daily,omitempty"`
	Weekly   *BudgetPeriodStatus `json:"weekly,omitempty"`
	Monthly  *BudgetPeriodStatus `json:"monthly,omitempty"`
}

// BudgetPeriodStatus shows limit vs spent for a time period.
type BudgetPeriodStatus struct {
	Limit     float64 `json:"limit"`
	Spent     float64 `json:"spent"`
	Remaining float64 `json:"remaining"`
}

