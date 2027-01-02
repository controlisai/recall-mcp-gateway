package auth

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func setupBudgetTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestTeamBudgetCRUD(t *testing.T) {
	db := setupBudgetTestDB(t)
	store := NewTeamBudgetStore(db)
	if err := store.CreateSchema(); err != nil {
		t.Fatal(err)
	}

	// Get non-existent
	b, err := store.Get("team-1")
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Fatal("expected nil for non-existent")
	}

	// Upsert
	budget := &TeamBudget{
		TeamID:     "team-1",
		DailyUSD:   10.0,
		WeeklyUSD:  50.0,
		MonthlyUSD: 200.0,
		ResetMode:  "calendar",
		Action:     "defer",
	}
	if err := store.Upsert(budget); err != nil {
		t.Fatal(err)
	}

	// Get
	got, err := store.Get("team-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.DailyUSD != 10.0 {
		t.Errorf("expected 10.0, got %f", got.DailyUSD)
	}
	if got.ResetMode != "calendar" {
		t.Errorf("expected calendar, got %s", got.ResetMode)
	}
	if got.Action != "defer" {
		t.Errorf("expected defer, got %s", got.Action)
	}

	// Update via upsert
	budget.DailyUSD = 20.0
	if err := store.Upsert(budget); err != nil {
		t.Fatal(err)
	}
	got2, _ := store.Get("team-1")
	if got2.DailyUSD != 20.0 {
		t.Errorf("expected 20.0 after update, got %f", got2.DailyUSD)
	}

	// List
	store.Upsert(&TeamBudget{TeamID: "team-2", DailyUSD: 5.0})
	list, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 budgets, got %d", len(list))
	}

	// Delete
	if err := store.Delete("team-1"); err != nil {
		t.Fatal(err)
	}
	got3, _ := store.Get("team-1")
	if got3 != nil {
		t.Fatal("expected nil after delete")
	}
}

func TestTeamBudgetDefaults(t *testing.T) {
	db := setupBudgetTestDB(t)
	store := NewTeamBudgetStore(db)
	store.CreateSchema()

	// Upsert with empty reset_mode and action — should get defaults
	budget := &TeamBudget{TeamID: "team-1", DailyUSD: 10.0}
	store.Upsert(budget)

	got, _ := store.Get("team-1")
	if got.ResetMode != "rolling" {
		t.Errorf("expected rolling default, got %s", got.ResetMode)
	}
	if got.Action != "block" {
		t.Errorf("expected block default, got %s", got.Action)
	}
}

func TestPeriodStart(t *testing.T) {
	now := time.Now().UTC()

	// Calendar daily should be midnight today
	start := PeriodStart("calendar", "daily")
	if start.Year() != now.Year() || start.Month() != now.Month() || start.Day() != now.Day() {
		t.Errorf("calendar daily: expected today midnight, got %v", start)
	}
	if start.Hour() != 0 || start.Minute() != 0 {
		t.Error("calendar daily: expected 00:00")
	}

	// Calendar monthly should be 1st of month
	mstart := PeriodStart("calendar", "monthly")
	if mstart.Day() != 1 {
		t.Errorf("calendar monthly: expected 1st, got %d", mstart.Day())
	}

	// Rolling daily should be ~24h ago
	rstart := PeriodStart("rolling", "daily")
	diff := now.Sub(rstart)
	if diff < 23*time.Hour || diff > 25*time.Hour {
		t.Errorf("rolling daily: expected ~24h ago, got %v", diff)
	}
}

func TestExceedsBudget(t *testing.T) {
	budget := &TeamBudget{
		DailyUSD:   10.0,
		WeeklyUSD:  50.0,
		MonthlyUSD: 200.0,
	}

	// Under all limits
	spend := &BudgetSpendResult{DailyUSD: 5.0, WeeklyUSD: 25.0, MonthlyUSD: 100.0}
	if p := budget.ExceedsBudget(spend); p != "" {
		t.Errorf("expected no exceedance, got %s", p)
	}

	// Exceeds daily
	spend.DailyUSD = 10.0
	if p := budget.ExceedsBudget(spend); p != "daily" {
		t.Errorf("expected daily, got %s", p)
	}

	// Exceeds monthly (daily under)
	spend.DailyUSD = 5.0
	spend.MonthlyUSD = 200.0
	if p := budget.ExceedsBudget(spend); p != "monthly" {
		t.Errorf("expected monthly, got %s", p)
	}

	// Zero limit = no limit
	budget2 := &TeamBudget{DailyUSD: 0, WeeklyUSD: 0, MonthlyUSD: 0}
	spend2 := &BudgetSpendResult{DailyUSD: 999.0, WeeklyUSD: 999.0, MonthlyUSD: 999.0}
	if p := budget2.ExceedsBudget(spend2); p != "" {
		t.Errorf("expected no limit with zeroes, got %s", p)
	}
}
