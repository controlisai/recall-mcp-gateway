package store

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// LoadAliases returns all model aliases from the database.
func (g *GatewayDB) LoadAliases() ([]models.ModelAlias, error) {
	rows, err := g.db.Query(`SELECT alias, provider, model, fallback_provider, fallback_model, enabled, updated_at, fallbacks
		FROM model_aliases ORDER BY alias`)
	if err != nil {
		return nil, fmt.Errorf("query aliases: %w", err)
	}
	defer rows.Close()

	var aliases []models.ModelAlias
	for rows.Next() {
		var a models.ModelAlias
		var enabled int
		var updatedAt string
		var fallbacksJSON string
		if err := rows.Scan(&a.Alias, &a.Provider, &a.Model, &a.FallbackProvider, &a.FallbackModel, &enabled, &updatedAt, &fallbacksJSON); err != nil {
			return nil, fmt.Errorf("scan alias: %w", err)
		}
		a.Enabled = enabled != 0
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			a.UpdatedAt = t
		}
		if fallbacksJSON != "" && fallbacksJSON != "[]" {
			if err := json.Unmarshal([]byte(fallbacksJSON), &a.Fallbacks); err != nil {
				slog.Warn("failed to parse alias fallbacks", "alias", a.Alias, "error", err)
			}
		}
		aliases = append(aliases, a)
	}
	return aliases, rows.Err()
}

// SaveAlias upserts a model alias.
func (g *GatewayDB) SaveAlias(a *models.ModelAlias) error {
	enabled := 0
	if a.Enabled {
		enabled = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	fallbacksJSON := "[]"
	if len(a.Fallbacks) > 0 {
		if b, err := json.Marshal(a.Fallbacks); err == nil {
			fallbacksJSON = string(b)
		}
	}

	_, err := ExecDialect(g.db,
		`INSERT INTO model_aliases (alias, provider, model, fallback_provider, fallback_model, enabled, updated_at, fallbacks)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(alias) DO UPDATE SET
			provider=excluded.provider, model=excluded.model,
			fallback_provider=excluded.fallback_provider, fallback_model=excluded.fallback_model,
			enabled=excluded.enabled, updated_at=excluded.updated_at, fallbacks=excluded.fallbacks`,
		`INSERT INTO model_aliases (alias, provider, model, fallback_provider, fallback_model, enabled, updated_at, fallbacks)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT(alias) DO UPDATE SET
			provider=EXCLUDED.provider, model=EXCLUDED.model,
			fallback_provider=EXCLUDED.fallback_provider, fallback_model=EXCLUDED.fallback_model,
			enabled=EXCLUDED.enabled, updated_at=EXCLUDED.updated_at, fallbacks=EXCLUDED.fallbacks`,
		a.Alias, a.Provider, a.Model, a.FallbackProvider, a.FallbackModel, enabled, now, fallbacksJSON,
	)
	return err
}

// DeleteAlias removes a model alias by name.
func (g *GatewayDB) DeleteAlias(alias string) error {
	_, err := ExecDialect(g.db,
		"DELETE FROM model_aliases WHERE alias = ?",
		"DELETE FROM model_aliases WHERE alias = $1",
		alias)
	return err
}
