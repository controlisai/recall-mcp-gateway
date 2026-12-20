package store

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

// SeedServers populates the servers table from YAML config if the table is empty.
// Returns the number of servers seeded (0 if table already had data).
func (g *GatewayDB) SeedServers(servers []config.ServerConfig) int {
	if len(servers) == 0 || g.ServerCount() > 0 {
		return 0
	}
	if err := g.SaveAllServers(servers); err != nil {
		slog.Error("failed to seed servers", "component", "store", "error", err)
		return 0
	}
	slog.Info("seeded servers from config", "component", "store", "count", len(servers))
	return len(servers)
}

// SeedAgents populates the agents table from YAML config if the table is empty.
// Returns the number of agents seeded (0 if table already had data).
func (g *GatewayDB) SeedAgents(agents []config.AgentConfig) int {
	if len(agents) == 0 {
		return 0
	}
	var count int
	g.db.QueryRow("SELECT COUNT(*) FROM agents").Scan(&count)
	if count > 0 {
		return 0
	}

	tx, err := g.db.Begin()
	if err != nil {
		slog.Error("failed to seed agents", "component", "store", "error", err)
		return 0
	}
	defer tx.Rollback() //nolint:errcheck

	now := time.Now().UTC().Format(time.RFC3339)
	for _, a := range agents {
		data, _ := json.Marshal(a)
		allowedJSON, _ := json.Marshal(a.AllowedServers)
		blockedJSON, _ := json.Marshal(a.BlockedTools)
		hiddenJSON, _ := json.Marshal(a.HiddenTools)
		acknowledgedJSON, _ := json.Marshal(a.AcknowledgedTools)
		restricted := 0
		if a.ServerAccessRestricted {
			restricted = 1
		}
		source := a.Source
		if source == "" {
			source = "config"
		}
		ExecDialectTx(tx, //nolint:errcheck
			`INSERT OR IGNORE INTO agents
			(id, token_hash, archetype, product, org_id, source, expires_at,
			 server_access_restricted, allowed_servers, blocked_tools, hidden_tools,
			 acknowledged_tools, data, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			`INSERT INTO agents
			(id, token_hash, archetype, product, org_id, source, expires_at,
			 server_access_restricted, allowed_servers, blocked_tools, hidden_tools,
			 acknowledged_tools, data, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT (id) DO NOTHING`,
			g.isPostgres,
			a.ID, a.TokenHash, a.Archetype, a.Product, a.OrgID, source, a.ExpiresAt,
			restricted, string(allowedJSON), string(blockedJSON), string(hiddenJSON),
			string(acknowledgedJSON), string(data), now)
	}
	if err := tx.Commit(); err != nil {
		slog.Error("failed to seed agents", "component", "store", "error", err)
		return 0
	}
	slog.Info("seeded agents from config", "component", "store", "count", len(agents))
	return len(agents)
}

// SeedRules populates the rules table from YAML config if the table is empty.
// Returns the number of rules seeded (0 if table already had data).
func (g *GatewayDB) SeedRules(rules []config.RuleConfig) int {
	if len(rules) == 0 {
		return 0
	}
	var count int
	g.db.QueryRow("SELECT COUNT(*) FROM rules").Scan(&count)
	if count > 0 {
		return 0
	}

	tx, err := g.db.Begin()
	if err != nil {
		slog.Error("failed to seed rules", "component", "store", "error", err)
		return 0
	}
	defer tx.Rollback() //nolint:errcheck

	for i, r := range rules {
		data, _ := json.Marshal(r)
		agentsJSON, _ := json.Marshal(r.Agents)
		ExecDialectTx(tx, //nolint:errcheck
			`INSERT OR IGNORE INTO rules (position, tool, server, action, agents, data) VALUES (?, ?, ?, ?, ?, ?)`,
			`INSERT INTO rules (position, tool, server, action, agents, data) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
			g.isPostgres,
			i, r.Tool, r.Server, r.Action, string(agentsJSON), string(data))
	}
	if err := tx.Commit(); err != nil {
		slog.Error("failed to seed rules", "component", "store", "error", err)
		return 0
	}
	slog.Info("seeded rules from config", "component", "store", "count", len(rules))
	return len(rules)
}

// SeedProviders populates the providers table from YAML config if the table is empty.
// Returns the number of providers seeded (0 if table already had data).
func (g *GatewayDB) SeedProviders(providers []config.ModelProviderConfig) int {
	if len(providers) == 0 {
		return 0
	}
	var count int
	g.db.QueryRow("SELECT COUNT(*) FROM providers").Scan(&count)
	if count > 0 {
		return 0
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := g.db.Begin()
	if err != nil {
		slog.Error("failed to seed providers", "component", "store", "error", err)
		return 0
	}
	defer tx.Rollback() //nolint:errcheck

	for _, p := range providers {
		allowedJSON, _ := json.Marshal(p.AllowedModels)
		if p.AllowedModels == nil {
			allowedJSON = []byte("[]")
		}
		configJSON, _ := json.Marshal(p.Config)
		if p.Config == nil {
			configJSON = []byte("{}")
		}
		isDefault := 0
		if p.IsDefault {
			isDefault = 1
		}
		enabled := 1
		if !p.IsEnabled() {
			enabled = 0
		}
		// Store credential as-is for now. Phase A uses plaintext in DB.
		// TODO: encrypt with AES-GCM once credential encryption module is added.
		credHash := ""
		if p.APIKey != "" {
			credHash = "configured" // presence indicator only
		}
		ExecDialectTx(tx, //nolint:errcheck
			`INSERT OR IGNORE INTO providers
			(name, provider_type, base_url, credential_encrypted, credential_hash,
			 allowed_models, is_default, priority, enabled, timeout_ms, max_retries, config, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			`INSERT INTO providers
			(name, provider_type, base_url, credential_encrypted, credential_hash,
			 allowed_models, is_default, priority, enabled, timeout_ms, max_retries, config, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (name) DO NOTHING`,
			g.isPostgres,
			p.Name, p.Type, p.BaseURL, p.APIKey, credHash,
			string(allowedJSON), isDefault, p.Priority, enabled,
			p.TimeoutMs, p.MaxRetries, string(configJSON), now)
	}

	if err := tx.Commit(); err != nil {
		slog.Error("failed to seed providers", "component", "store", "error", err)
		return 0
	}
	slog.Info("seeded providers from config", "component", "store", "count", len(providers))
	return len(providers)
}

// SeedModelPricing populates the model_pricing table with built-in prices.
// Uses INSERT OR IGNORE / ON CONFLICT DO NOTHING so custom prices are never overwritten.
// Runs every startup to backfill new models added in updates.
func (g *GatewayDB) SeedModelPricing() int {

	// Built-in pricing (USD per 1M tokens) — Dec 2026 prices.
	type price struct {
		model, providerType                       string
		inputPerM, outputPerM, cachedPerM float64
	}
	builtinPrices := []price{
		// OpenAI — GPT series
		{"gpt-4o", "openai", 2.50, 10.00, 1.25},
		{"gpt-4o-mini", "openai", 0.15, 0.60, 0.075},
		{"gpt-4o-audio-preview", "openai", 2.50, 10.00, 0},
		{"gpt-4.1", "openai", 2.00, 8.00, 0.50},
		{"gpt-4.1-mini", "openai", 0.40, 1.60, 0.10},
		{"gpt-4.1-nano", "openai", 0.10, 0.40, 0.025},
		{"gpt-5", "openai", 2.00, 8.00, 0.50},
		{"gpt-5-mini", "openai", 0.40, 1.60, 0.10},
		{"gpt-5-nano", "openai", 0.10, 0.40, 0.025},
		{"gpt-5.2-pro", "openai", 3.00, 12.00, 0.75},
		{"gpt-5.3-codex", "openai", 3.00, 12.00, 0.75},
		{"gpt-5.4-nano", "openai", 0.10, 0.40, 0.025},
		{"gpt-5.4-pro", "openai", 3.00, 12.00, 0.75},
		{"gpt-5.5-pro", "openai", 3.00, 12.00, 0.75},
		// OpenAI — o-series reasoning
		{"o1", "openai", 15.00, 60.00, 7.50},
		{"o1-mini", "openai", 3.00, 12.00, 1.50},
		{"o1-pro", "openai", 150.00, 600.00, 0},
		{"o3", "openai", 10.00, 40.00, 2.50},
		{"o3-mini", "openai", 1.10, 4.40, 0.55},
		{"o3-pro", "openai", 20.00, 80.00, 5.00},
		{"o4-mini", "openai", 1.10, 4.40, 0.55},
		// Anthropic
		{"claude-opus-4-5-20250514", "anthropic", 15.00, 75.00, 1.50},
		{"claude-opus-4-5-20250918", "anthropic", 15.00, 75.00, 1.50},
		{"claude-sonnet-4-5-20250514", "anthropic", 3.00, 15.00, 0.30},
		{"claude-haiku-4-5-20251001", "anthropic", 0.80, 4.00, 0.08},
		{"claude-sonnet-4-20250514", "anthropic", 3.00, 15.00, 0.30},
		{"claude-opus-4-6", "anthropic", 15.00, 75.00, 1.50},
		{"claude-opus-4-6-20260801", "anthropic", 15.00, 75.00, 1.50},
		{"claude-sonnet-4-6", "anthropic", 3.00, 15.00, 0.30},
		{"claude-sonnet-4-6-20260610", "anthropic", 3.00, 15.00, 0.30},
		// Google
		{"gemini-2.0-flash", "google", 0.10, 0.40, 0.025},
		{"gemini-2.5-pro", "google", 1.25, 10.00, 0.3125},
		{"gemini-2.5-flash", "google", 0.15, 0.60, 0.0375},
		// Ollama (local — free)
		{"llama3", "ollama", 0, 0, 0},
		{"llama3.1", "ollama", 0, 0, 0},
		{"mistral", "ollama", 0, 0, 0},
		{"mixtral", "ollama", 0, 0, 0},
		{"codellama", "ollama", 0, 0, 0},
		{"phi3:mini", "ollama", 0, 0, 0},
		{"qwen2.5:0.5b", "ollama", 0, 0, 0},
		{"qwen:32b", "ollama", 0, 0, 0},
		{"gemma4:latest", "ollama", 0, 0, 0},
	}

	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := g.db.Begin()
	if err != nil {
		return 0
	}
	defer tx.Rollback() //nolint:errcheck

	for _, p := range builtinPrices {
		ExecDialectTx(tx, //nolint:errcheck
			`INSERT OR IGNORE INTO model_pricing (model, provider_type, input_per_million, output_per_million, cached_per_million, source, updated_at)
			VALUES (?, ?, ?, ?, ?, 'builtin', ?)`,
			`INSERT INTO model_pricing (model, provider_type, input_per_million, output_per_million, cached_per_million, source, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'builtin', $6)
			ON CONFLICT (model, provider_type) DO NOTHING`,
			g.isPostgres,
			p.model, p.providerType, p.inputPerM, p.outputPerM, p.cachedPerM, now)
	}

	if err := tx.Commit(); err != nil {
		return 0
	}
	slog.Info("seeded model pricing", "component", "store", "count", len(builtinPrices))
	return len(builtinPrices)
}

// SeedFromConfig seeds all empty tables from YAML config. Called once at startup.
func (g *GatewayDB) SeedFromConfig(cfg *config.Config) {
	g.SeedServers(cfg.Servers)
	g.SeedAgents(cfg.Agents)
	g.SeedRules(cfg.Rules)
	g.SeedProviders(cfg.Providers)
	g.SeedModelPricing()
}
