package auth

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Team represents an organizational grouping for agents and users.
type Team struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TeamStore provides CRUD operations for teams and team membership.
type TeamStore struct {
	db *sql.DB
}

// NewTeamStore creates a team store backed by the given database.
func NewTeamStore(db *sql.DB) *TeamStore {
	return &TeamStore{db: db}
}

// CreateSchema creates the teams and team_members tables if they don't exist.
func (s *TeamStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS teams (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL UNIQUE,
			description TEXT DEFAULT '',
			created_at  TEXT NOT NULL,
			updated_at  TEXT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS team_members (
			team_id     TEXT NOT NULL,
			user_id     TEXT NOT NULL,
			added_at    TEXT NOT NULL,
			PRIMARY KEY (team_id, user_id)
		);
		CREATE INDEX IF NOT EXISTS idx_team_members_user ON team_members(user_id);
	`)
	return err
}

// Create inserts a new team. Generates ID if empty.
func (s *TeamStore) Create(team *Team) error {
	if team.ID == "" {
		team.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	team.CreatedAt = now
	team.UpdatedAt = now

	_, err := s.db.Exec(`
		INSERT INTO teams (id, name, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`,
		team.ID, team.Name, team.Description,
		formatTime(team.CreatedAt), formatTime(team.UpdatedAt),
	)
	return err
}

// Get returns a team by ID, or nil if not found.
func (s *TeamStore) Get(id string) (*Team, error) {
	var t Team
	var createdAt, updatedAt string
	err := s.db.QueryRow("SELECT id, name, description, created_at, updated_at FROM teams WHERE id = ?", id).
		Scan(&t.ID, &t.Name, &t.Description, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt = parseTime(createdAt)
	t.UpdatedAt = parseTime(updatedAt)
	return &t, nil
}

// GetByName returns a team by name, or nil if not found.
func (s *TeamStore) GetByName(name string) (*Team, error) {
	var t Team
	var createdAt, updatedAt string
	err := s.db.QueryRow("SELECT id, name, description, created_at, updated_at FROM teams WHERE name = ?", name).
		Scan(&t.ID, &t.Name, &t.Description, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt = parseTime(createdAt)
	t.UpdatedAt = parseTime(updatedAt)
	return &t, nil
}

// List returns all teams.
func (s *TeamStore) List() ([]*Team, error) {
	rows, err := s.db.Query("SELECT id, name, description, created_at, updated_at FROM teams ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var teams []*Team
	for rows.Next() {
		var t Team
		var createdAt, updatedAt string
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		t.CreatedAt = parseTime(createdAt)
		t.UpdatedAt = parseTime(updatedAt)
		teams = append(teams, &t)
	}
	return teams, rows.Err()
}

// Update modifies a team's name and description.
func (s *TeamStore) Update(team *Team) error {
	team.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec("UPDATE teams SET name = ?, description = ?, updated_at = ? WHERE id = ?",
		team.Name, team.Description, formatTime(team.UpdatedAt), team.ID)
	return err
}

// Delete removes a team by ID. Returns an error if the team has assigned agents.
func (s *TeamStore) Delete(id string) error {
	// Check for assigned agents (agents table has org_id which is now team_id)
	var agentCount int
	err := s.db.QueryRow("SELECT COUNT(*) FROM agents WHERE org_id = ?", id).Scan(&agentCount)
	if err != nil {
		return fmt.Errorf("check agents: %w", err)
	}
	if agentCount > 0 {
		return fmt.Errorf("cannot delete team: %d agents still assigned", agentCount)
	}

	// Check if this is the last team
	var teamCount int
	err = s.db.QueryRow("SELECT COUNT(*) FROM teams").Scan(&teamCount)
	if err != nil {
		return fmt.Errorf("count teams: %w", err)
	}
	if teamCount <= 1 {
		return fmt.Errorf("cannot delete the last team")
	}

	// Delete members first, then team
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM team_members WHERE team_id = ?", id); err != nil {
		return fmt.Errorf("delete members: %w", err)
	}
	result, err := tx.Exec("DELETE FROM teams WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete team: %w", err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("team not found")
	}
	return tx.Commit()
}

// Count returns the number of teams.
func (s *TeamStore) Count() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM teams").Scan(&count)
	return count, err
}

// --- Membership ---

// AddMember adds a user to a team.
func (s *TeamStore) AddMember(teamID, userID string) error {
	now := formatTime(time.Now().UTC())
	_, err := s.db.Exec(`
		INSERT OR IGNORE INTO team_members (team_id, user_id, added_at)
		VALUES (?, ?, ?)`, teamID, userID, now)
	return err
}

// RemoveMember removes a user from a team.
func (s *TeamStore) RemoveMember(teamID, userID string) error {
	_, err := s.db.Exec("DELETE FROM team_members WHERE team_id = ? AND user_id = ?", teamID, userID)
	return err
}

// GetMembers returns all users belonging to a team.
func (s *TeamStore) GetMembers(teamID string) ([]*User, error) {
	rows, err := s.db.Query(`
		SELECT u.id, u.email, u.name, u.role_id, u.status, u.sso_subject, u.sso_issuer, u.last_login, u.created_at, u.updated_at
		FROM users u
		INNER JOIN team_members tm ON u.id = tm.user_id
		WHERE tm.team_id = ?
		ORDER BY u.name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// GetTeamsForUser returns all teams a user belongs to.
func (s *TeamStore) GetTeamsForUser(userID string) ([]*Team, error) {
	rows, err := s.db.Query(`
		SELECT t.id, t.name, t.description, t.created_at, t.updated_at
		FROM teams t
		INNER JOIN team_members tm ON t.id = tm.team_id
		WHERE tm.user_id = ?
		ORDER BY t.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var teams []*Team
	for rows.Next() {
		var t Team
		var createdAt, updatedAt string
		if err := rows.Scan(&t.ID, &t.Name, &t.Description, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		t.CreatedAt = parseTime(createdAt)
		t.UpdatedAt = parseTime(updatedAt)
		teams = append(teams, &t)
	}
	return teams, rows.Err()
}

// GetTeamIDsForUser returns just the team IDs for a user (used for data scoping).
func (s *TeamStore) GetTeamIDsForUser(userID string) ([]string, error) {
	rows, err := s.db.Query("SELECT team_id FROM team_members WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GetTeamForAgent returns the team assigned to an agent, or nil if unassigned.
func (s *TeamStore) GetTeamForAgent(agentID string) (*Team, error) {
	var t Team
	var createdAt, updatedAt string
	err := s.db.QueryRow(`
		SELECT t.id, t.name, t.description, t.created_at, t.updated_at
		FROM teams t
		INNER JOIN agents a ON a.org_id = t.id
		WHERE a.id = ?`, agentID).
		Scan(&t.ID, &t.Name, &t.Description, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.CreatedAt = parseTime(createdAt)
	t.UpdatedAt = parseTime(updatedAt)
	return &t, nil
}

// MemberCount returns the number of members in a team.
func (s *TeamStore) MemberCount(teamID string) (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM team_members WHERE team_id = ?", teamID).Scan(&count)
	return count, err
}

// AgentCount returns the number of agents assigned to a team.
func (s *TeamStore) AgentCount(teamID string) (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM agents WHERE org_id = ?", teamID).Scan(&count)
	return count, err
}

// SeedDefaultTeam creates a "Default" team and assigns all unassigned agents to it.
// Called on first Enterprise startup when teams table is empty.
func (s *TeamStore) SeedDefaultTeam() error {
	count, err := s.Count()
	if err != nil {
		return fmt.Errorf("count teams: %w", err)
	}
	if count > 0 {
		return nil // already have teams
	}

	team := &Team{
		Name:        "Default",
		Description: "Default team — all agents assigned here on first startup",
	}
	if err := s.Create(team); err != nil {
		return fmt.Errorf("create default team: %w", err)
	}

	// Assign all existing agents with empty org_id to the default team
	_, err = s.db.Exec("UPDATE agents SET org_id = ? WHERE org_id = '' OR org_id IS NULL", team.ID)
	if err != nil {
		return fmt.Errorf("assign agents to default team: %w", err)
	}

	return nil
}
