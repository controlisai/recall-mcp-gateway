package store

import (
	"fmt"
	"time"
)

// ModelConfig holds a key-value configuration entry for the model proxy.
type ModelConfig struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	UpdatedAt string `json:"updated_at"`
}

// LoadModelConfig returns all model config entries.
func (g *GatewayDB) LoadModelConfig() (map[string]string, error) {
	rows, err := g.db.Query("SELECT key, value FROM model_config")
	if err != nil {
		return nil, fmt.Errorf("query model_config: %w", err)
	}
	defer rows.Close()

	cfg := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan model_config: %w", err)
		}
		cfg[k] = v
	}
	return cfg, rows.Err()
}

// GetModelConfig returns a single config value, or empty string if not set.
func (g *GatewayDB) GetModelConfig(key string) (string, error) {
	var v string
	q := RebindQuery(g.db, "SELECT value FROM model_config WHERE key = ?")
	err := g.db.QueryRow(q, key).Scan(&v)
	if err != nil {
		return "", nil // not found is not an error — return empty
	}
	return v, nil
}

// SetModelConfig upserts a config key-value pair.
func (g *GatewayDB) SetModelConfig(key, value string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := ExecDialect(g.db,
		`INSERT INTO model_config (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`,
		`INSERT INTO model_config (key, value, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value, updated_at=EXCLUDED.updated_at`,
		key, value, now,
	)
	return err
}
