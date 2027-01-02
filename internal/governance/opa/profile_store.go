package opa

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// GovernanceProfile is a reusable configuration bundle assigned to teams.
type GovernanceProfile struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	PolicyID    string          `json:"policy_id,omitempty"` // linked OPA policy
	Config      ProfileConfig   `json:"config"`
	Status      string          `json:"status"`  // draft, active
	Version     int             `json:"version"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// ProfileConfig holds the profile's governance configuration.
type ProfileConfig struct {
	Compliance      *ComplianceConfig   `json:"compliance,omitempty"`
	GovernanceModes *GovernanceModesConfig `json:"governance_modes,omitempty"`
	AgentDefaults   *AgentDefaultsConfig `json:"agent_defaults,omitempty"`
	Safety          *SafetyConfig       `json:"safety,omitempty"`
	TrustProgression *TrustProgressionConfig `json:"trust_progression,omitempty"`
}

// ComplianceConfig defines compliance posture settings.
type ComplianceConfig struct {
	VaultMode             string `json:"vaultMode,omitempty"`             // required, optional, disabled
	PromptLoggingAllowed  bool   `json:"promptLoggingAllowed,omitempty"`
	RedactionMode         string `json:"redactionMode,omitempty"`         // observe, enforce
	ResponseLoggingAllowed bool  `json:"responseLoggingAllowed,omitempty"`
}

// GovernanceModesConfig defines evaluation mode toggles.
type GovernanceModesConfig struct {
	AdmissibilityMode string `json:"admissibilityMode,omitempty"` // on, off
	AuthorityMode     string `json:"authorityMode,omitempty"`     // on, off
}

// AgentDefaultsConfig defines defaults for agents governed by this profile.
type AgentDefaultsConfig struct {
	DefaultTrustLevel  string `json:"defaultTrustLevel,omitempty"` // LOW, MEDIUM, HIGH
	AutoRegisterAgents bool   `json:"autoRegisterAgents,omitempty"`
}

// SafetyConfig defines safety controls.
type SafetyConfig struct {
	KillSwitchEnabled bool `json:"killSwitchEnabled,omitempty"`
}

// TrustProgressionConfig defines auto-promote/demote rules.
type TrustProgressionConfig struct {
	PromoteToMedium *TrustPromotionRule `json:"promote_to_medium,omitempty"`
	PromoteToHigh   *TrustPromotionRule `json:"promote_to_high,omitempty"`
	DemoteToLow     *TrustDemotionRule  `json:"demote_to_low,omitempty"`
}

// TrustPromotionRule defines conditions for trust promotion.
type TrustPromotionRule struct {
	MinAgeDays     int      `json:"min_age_days"`
	ComplianceBand string   `json:"compliance_band"` // HEALTHY
	DriftBand      string   `json:"drift_band,omitempty"`
	MinSuccessRate float64  `json:"min_success_rate,omitempty"` // 0.0-1.0
}

// TrustDemotionRule defines triggers for trust demotion.
type TrustDemotionRule struct {
	ComplianceBands []string `json:"compliance_bands,omitempty"` // e.g., ["CRITICAL"]
	DriftBands      []string `json:"drift_bands,omitempty"`
}

// PolicyRecord is a stored OPA policy with versioning.
type PolicyRecord struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	RegoSource   string    `json:"rego_source"`
	CompiledHash string    `json:"compiled_hash,omitempty"`
	Situations   []string  `json:"situations,omitempty"` // situation IDs used
	Status       string    `json:"status"`               // draft, active
	Version      int       `json:"version"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ProfileStore provides CRUD for governance profiles and policies.
type ProfileStore struct {
	db *sql.DB
}

// NewProfileStore creates a profile store.
func NewProfileStore(db *sql.DB) *ProfileStore {
	return &ProfileStore{db: db}
}

// CreateSchema creates governance_profiles and policies tables.
func (s *ProfileStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS governance_profiles (
			id              TEXT PRIMARY KEY,
			name            TEXT NOT NULL UNIQUE,
			description     TEXT DEFAULT '',
			policy_id       TEXT DEFAULT '',
			config          TEXT NOT NULL DEFAULT '{}',
			status          TEXT DEFAULT 'draft',
			version         INTEGER DEFAULT 1,
			created_at      TEXT NOT NULL,
			updated_at      TEXT NOT NULL
		);

		CREATE TABLE IF NOT EXISTS policies (
			id              TEXT PRIMARY KEY,
			name            TEXT NOT NULL,
			description     TEXT DEFAULT '',
			rego_source     TEXT NOT NULL DEFAULT '',
			compiled_hash   TEXT DEFAULT '',
			situations      TEXT DEFAULT '[]',
			status          TEXT DEFAULT 'draft',
			version         INTEGER DEFAULT 1,
			created_at      TEXT NOT NULL,
			updated_at      TEXT NOT NULL
		);
	`)
	return err
}

// --- Profile CRUD ---

// CreateProfile inserts a new governance profile.
func (s *ProfileStore) CreateProfile(p *GovernanceProfile) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.Status == "" {
		p.Status = "draft"
	}
	p.Version = 1

	configJSON, _ := json.Marshal(p.Config)
	_, err := s.db.Exec(`
		INSERT INTO governance_profiles (id, name, description, policy_id, config, status, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.PolicyID, string(configJSON),
		p.Status, p.Version, formatTime(now), formatTime(now),
	)
	return err
}

// GetProfile returns a profile by ID.
func (s *ProfileStore) GetProfile(id string) (*GovernanceProfile, error) {
	var p GovernanceProfile
	var configJSON, createdAt, updatedAt string
	err := s.db.QueryRow(`
		SELECT id, name, description, policy_id, config, status, version, created_at, updated_at
		FROM governance_profiles WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Description, &p.PolicyID, &configJSON, &p.Status, &p.Version, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(configJSON), &p.Config)
	p.CreatedAt = parseTime(createdAt)
	p.UpdatedAt = parseTime(updatedAt)
	return &p, nil
}

// ListProfiles returns all governance profiles.
func (s *ProfileStore) ListProfiles() ([]*GovernanceProfile, error) {
	rows, err := s.db.Query(`
		SELECT id, name, description, policy_id, config, status, version, created_at, updated_at
		FROM governance_profiles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var profiles []*GovernanceProfile
	for rows.Next() {
		var p GovernanceProfile
		var configJSON, createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.PolicyID, &configJSON, &p.Status, &p.Version, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(configJSON), &p.Config)
		p.CreatedAt = parseTime(createdAt)
		p.UpdatedAt = parseTime(updatedAt)
		profiles = append(profiles, &p)
	}
	return profiles, rows.Err()
}

// UpdateProfile modifies a profile (increments version).
func (s *ProfileStore) UpdateProfile(p *GovernanceProfile) error {
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	configJSON, _ := json.Marshal(p.Config)
	_, err := s.db.Exec(`
		UPDATE governance_profiles SET name = ?, description = ?, policy_id = ?, config = ?,
			status = ?, version = ?, updated_at = ?
		WHERE id = ?`,
		p.Name, p.Description, p.PolicyID, string(configJSON),
		p.Status, p.Version, formatTime(p.UpdatedAt), p.ID,
	)
	return err
}

// DeleteProfile removes a profile. Fails if assigned to any team.
func (s *ProfileStore) DeleteProfile(id string) error {
	var teamCount int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM teams WHERE profile_id = ?", id).Scan(&teamCount); err != nil {
		return fmt.Errorf("check team assignments: %w", err)
	}
	if teamCount > 0 {
		return fmt.Errorf("cannot delete profile: assigned to %d teams", teamCount)
	}
	_, err := s.db.Exec("DELETE FROM governance_profiles WHERE id = ?", id)
	return err
}

// --- Policy CRUD ---

// CreatePolicy inserts a new OPA policy.
func (s *ProfileStore) CreatePolicy(p *PolicyRecord) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.Status == "" {
		p.Status = "draft"
	}
	p.Version = 1

	situationsJSON, _ := json.Marshal(p.Situations)
	_, err := s.db.Exec(`
		INSERT INTO policies (id, name, description, rego_source, compiled_hash, situations, status, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.RegoSource, p.CompiledHash,
		string(situationsJSON), p.Status, p.Version, formatTime(now), formatTime(now),
	)
	return err
}

// GetPolicy returns a policy by ID.
func (s *ProfileStore) GetPolicy(id string) (*PolicyRecord, error) {
	var p PolicyRecord
	var situationsJSON, createdAt, updatedAt string
	err := s.db.QueryRow(`
		SELECT id, name, description, rego_source, compiled_hash, situations, status, version, created_at, updated_at
		FROM policies WHERE id = ?`, id).
		Scan(&p.ID, &p.Name, &p.Description, &p.RegoSource, &p.CompiledHash,
			&situationsJSON, &p.Status, &p.Version, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(situationsJSON), &p.Situations)
	p.CreatedAt = parseTime(createdAt)
	p.UpdatedAt = parseTime(updatedAt)
	return &p, nil
}

// ListPolicies returns all policies.
func (s *ProfileStore) ListPolicies() ([]*PolicyRecord, error) {
	rows, err := s.db.Query(`
		SELECT id, name, description, rego_source, compiled_hash, situations, status, version, created_at, updated_at
		FROM policies ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var policies []*PolicyRecord
	for rows.Next() {
		var p PolicyRecord
		var situationsJSON, createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.RegoSource, &p.CompiledHash,
			&situationsJSON, &p.Status, &p.Version, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(situationsJSON), &p.Situations)
		p.CreatedAt = parseTime(createdAt)
		p.UpdatedAt = parseTime(updatedAt)
		policies = append(policies, &p)
	}
	return policies, rows.Err()
}

// UpdatePolicy modifies a policy (increments version — append-only).
func (s *ProfileStore) UpdatePolicy(p *PolicyRecord) error {
	p.Version++
	p.UpdatedAt = time.Now().UTC()
	situationsJSON, _ := json.Marshal(p.Situations)
	_, err := s.db.Exec(`
		UPDATE policies SET name = ?, description = ?, rego_source = ?, compiled_hash = ?,
			situations = ?, status = ?, version = ?, updated_at = ?
		WHERE id = ?`,
		p.Name, p.Description, p.RegoSource, p.CompiledHash,
		string(situationsJSON), p.Status, p.Version, formatTime(p.UpdatedAt), p.ID,
	)
	return err
}

// DeletePolicy removes a policy. Fails if linked to any profile.
func (s *ProfileStore) DeletePolicy(id string) error {
	var profileCount int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM governance_profiles WHERE policy_id = ?", id).Scan(&profileCount); err != nil {
		return fmt.Errorf("check profile links: %w", err)
	}
	if profileCount > 0 {
		return fmt.Errorf("cannot delete policy: linked to %d profiles", profileCount)
	}
	_, err := s.db.Exec("DELETE FROM policies WHERE id = ?", id)
	return err
}

// --- Helpers ---

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
