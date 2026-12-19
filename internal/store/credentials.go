package store

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// LoadCredentials returns all provider credentials from the database.
func (g *GatewayDB) LoadCredentials() ([]models.ProviderCredential, error) {
	rows, err := g.db.Query(`SELECT id, provider_name, label, api_key_encrypted, key_hash, weight, enabled, created_at, updated_at
		FROM provider_credentials ORDER BY provider_name, weight DESC`)
	if err != nil {
		return nil, fmt.Errorf("query credentials: %w", err)
	}
	defer rows.Close()

	var creds []models.ProviderCredential
	for rows.Next() {
		var c models.ProviderCredential
		var enabled int
		var createdAt, updatedAt string
		if err := rows.Scan(&c.ID, &c.ProviderName, &c.Label, &c.APIKey, &c.KeyHash, &c.Weight, &enabled, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan credential: %w", err)
		}
		c.Enabled = enabled != 0
		if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
			c.CreatedAt = t
		}
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			c.UpdatedAt = t
		}
		creds = append(creds, c)
	}
	return creds, rows.Err()
}

// LoadCredentialsForProvider returns credentials for a specific provider.
func (g *GatewayDB) LoadCredentialsForProvider(providerName string) ([]models.ProviderCredential, error) {
	q := RebindQuery(g.db, `SELECT id, provider_name, label, api_key_encrypted, key_hash, weight, enabled, created_at, updated_at
		FROM provider_credentials WHERE provider_name = ? ORDER BY weight DESC`)
	rows, err := g.db.Query(q, providerName)
	if err != nil {
		return nil, fmt.Errorf("query credentials: %w", err)
	}
	defer rows.Close()

	var creds []models.ProviderCredential
	for rows.Next() {
		var c models.ProviderCredential
		var enabled int
		var createdAt, updatedAt string
		if err := rows.Scan(&c.ID, &c.ProviderName, &c.Label, &c.APIKey, &c.KeyHash, &c.Weight, &enabled, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan credential: %w", err)
		}
		c.Enabled = enabled != 0
		if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
			c.CreatedAt = t
		}
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			c.UpdatedAt = t
		}
		creds = append(creds, c)
	}
	return creds, rows.Err()
}

// SaveCredential upserts a provider credential.
func (g *GatewayDB) SaveCredential(c *models.ProviderCredential) error {
	enabled := 0
	if c.Enabled {
		enabled = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	keyHash := ""
	if c.APIKey != "" {
		h := sha256.Sum256([]byte(c.APIKey))
		keyHash = fmt.Sprintf("%x", h[:8]) // short hash for presence indicator
	}

	_, err := ExecDialect(g.db,
		`INSERT INTO provider_credentials (id, provider_name, label, api_key_encrypted, key_hash, weight, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			label=excluded.label, api_key_encrypted=excluded.api_key_encrypted, key_hash=excluded.key_hash,
			weight=excluded.weight, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		`INSERT INTO provider_credentials (id, provider_name, label, api_key_encrypted, key_hash, weight, enabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT(id) DO UPDATE SET
			label=EXCLUDED.label, api_key_encrypted=EXCLUDED.api_key_encrypted, key_hash=EXCLUDED.key_hash,
			weight=EXCLUDED.weight, enabled=EXCLUDED.enabled, updated_at=EXCLUDED.updated_at`,
		c.ID, c.ProviderName, c.Label, c.APIKey, keyHash, c.Weight, enabled, now, now,
	)
	return err
}

// DeleteCredential removes a credential by ID.
func (g *GatewayDB) DeleteCredential(id string) error {
	q := RebindQuery(g.db, "DELETE FROM provider_credentials WHERE id = ?")
	_, err := g.db.Exec(q, id)
	return err
}
