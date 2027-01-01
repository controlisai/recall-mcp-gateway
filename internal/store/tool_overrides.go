package store

import (
	"database/sql"
	"time"
)

// ToolOverride represents a user override of auto-detected tool attributes.
type ToolOverride struct {
	Server               string `json:"server"`
	Tool                 string `json:"tool"`
	RiskTier             string `json:"riskTier,omitempty"`
	BlastRadius          string `json:"blastRadius,omitempty"`
	Reversible           string `json:"reversible,omitempty"` // "true", "false", or "" (no override)
	DataSensitivity      string `json:"dataSensitivity,omitempty"`
	AuthorityRequirement string `json:"authorityRequirement,omitempty"`
	UpdatedAt            string `json:"updatedAt,omitempty"`
}

// SaveToolOverride upserts a tool attribute override.
func (g *GatewayDB) SaveToolOverride(o *ToolOverride) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if g.isPostgres {
		_, err := g.db.Exec(`
			INSERT INTO tool_overrides (server, tool, risk_tier, blast_radius, reversible, data_sensitivity, authority_requirement, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (server, tool) DO UPDATE SET
				risk_tier = EXCLUDED.risk_tier,
				blast_radius = EXCLUDED.blast_radius,
				reversible = EXCLUDED.reversible,
				data_sensitivity = EXCLUDED.data_sensitivity,
				authority_requirement = EXCLUDED.authority_requirement,
				updated_at = EXCLUDED.updated_at`,
			o.Server, o.Tool, o.RiskTier, o.BlastRadius, o.Reversible, o.DataSensitivity, o.AuthorityRequirement, now)
		return err
	}
	_, err := g.db.Exec(`
		INSERT OR REPLACE INTO tool_overrides (server, tool, risk_tier, blast_radius, reversible, data_sensitivity, authority_requirement, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		o.Server, o.Tool, o.RiskTier, o.BlastRadius, o.Reversible, o.DataSensitivity, o.AuthorityRequirement, now)
	return err
}

// GetToolOverride returns the override for a specific tool, or nil if none exists.
func (g *GatewayDB) GetToolOverride(server, tool string) (*ToolOverride, error) {
	var o ToolOverride
	var err error
	if g.isPostgres {
		err = g.db.QueryRow(`SELECT server, tool, risk_tier, blast_radius, reversible, data_sensitivity, authority_requirement, updated_at
			FROM tool_overrides WHERE server = $1 AND tool = $2`, server, tool).
			Scan(&o.Server, &o.Tool, &o.RiskTier, &o.BlastRadius, &o.Reversible, &o.DataSensitivity, &o.AuthorityRequirement, &o.UpdatedAt)
	} else {
		err = g.db.QueryRow(`SELECT server, tool, risk_tier, blast_radius, reversible, data_sensitivity, authority_requirement, updated_at
			FROM tool_overrides WHERE server = ? AND tool = ?`, server, tool).
			Scan(&o.Server, &o.Tool, &o.RiskTier, &o.BlastRadius, &o.Reversible, &o.DataSensitivity, &o.AuthorityRequirement, &o.UpdatedAt)
	}
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// ListToolOverrides returns all tool overrides.
func (g *GatewayDB) ListToolOverrides() ([]*ToolOverride, error) {
	rows, err := g.db.Query(`SELECT server, tool, risk_tier, blast_radius, reversible, data_sensitivity, authority_requirement, updated_at FROM tool_overrides`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*ToolOverride
	for rows.Next() {
		var o ToolOverride
		if err := rows.Scan(&o.Server, &o.Tool, &o.RiskTier, &o.BlastRadius, &o.Reversible, &o.DataSensitivity, &o.AuthorityRequirement, &o.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, &o)
	}
	return result, rows.Err()
}
