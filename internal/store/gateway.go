// Package store provides the unified database for all gateway runtime state.
// Supports two backends: SQLite (standalone) and PostgreSQL (single-pod or multi-pod).
package store

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// GatewayDB wraps the gateway's durable store (SQLite or PostgreSQL).
type GatewayDB struct {
	db         *sql.DB
	path       string // SQLite file path (empty for PostgreSQL)
	isPostgres bool
}

// IsPostgresMode returns true if this GatewayDB is backed by PostgreSQL.
func (g *GatewayDB) IsPostgresMode() bool { return g.isPostgres }

// Open creates or opens the gateway database at the given path.
// Creates all tables if they don't exist.
func Open(dbPath string) (*GatewayDB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create dir: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath+"?_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("set WAL mode: %w", err)
	}

	g := &GatewayDB{db: db, path: dbPath}
	if err := g.createSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}

	slog.Info("gateway database opened", "path", dbPath)
	return g, nil
}

// DB returns the underlying *sql.DB for sub-stores to use.
func (g *GatewayDB) DB() *sql.DB { return g.db }

// Path returns the database file path.
func (g *GatewayDB) Path() string { return g.path }

// Close shuts down the database.
func (g *GatewayDB) Close() error {
	if g.db != nil {
		return g.db.Close()
	}
	return nil
}

// addColumnIfMissing adds a column to a table if it doesn't already exist.
// Works on both SQLite and PostgreSQL. Silently succeeds if the column exists.
func (g *GatewayDB) addColumnIfMissing(table, column, colDef string) {
	if g.isPostgres {
		// PostgreSQL: use DO block for conditional ADD COLUMN
		_, err := g.db.Exec(fmt.Sprintf(
			`DO $$ BEGIN ALTER TABLE %s ADD COLUMN %s %s; EXCEPTION WHEN duplicate_column THEN NULL; END $$`,
			table, column, colDef))
		if err != nil {
			slog.Warn("failed to add column (pg)", "table", table, "column", column, "error", err)
		}
		return
	}
	// SQLite: PRAGMA table_info to check, then ALTER TABLE
	rows, err := g.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt *string
		rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk)
		if name == column {
			return // already exists
		}
	}
	_, err = g.db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, colDef))
	if err != nil {
		slog.Warn("failed to add column (sqlite)", "table", table, "column", column, "error", err)
	}
}

func (g *GatewayDB) createSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS audit (
		id                   INTEGER PRIMARY KEY AUTOINCREMENT,
		timestamp            TEXT NOT NULL,
		request_id           TEXT NOT NULL,
		agent_id             TEXT NOT NULL DEFAULT '',
		user_id              TEXT DEFAULT '',
		acting_for           TEXT DEFAULT '',
		delegation_depth     INTEGER DEFAULT 0,
		org_id               TEXT DEFAULT '',
		tool                 TEXT NOT NULL,
		server               TEXT DEFAULT '',
		decision             TEXT NOT NULL,
		decision_reason      TEXT DEFAULT '',
		matched_rule         TEXT DEFAULT '',
		matched_rule_index   INTEGER DEFAULT -1,
		matched_rule_action  TEXT DEFAULT '',
		mode                 TEXT DEFAULT '',
		latency_ms           INTEGER DEFAULT 0,
		arguments            TEXT DEFAULT '',
		result_preview       TEXT DEFAULT '',
		is_error             INTEGER DEFAULT 0,
		error_message        TEXT DEFAULT '',
		error_category       TEXT DEFAULT '',
		cost_per_call        REAL DEFAULT 0,
		engine_decision_id   TEXT DEFAULT '',
		signals              TEXT DEFAULT '',
		identity_source      TEXT DEFAULT '',
		protocol_era         TEXT DEFAULT '',
		trace_id             TEXT DEFAULT '',
		hash                 TEXT DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit(timestamp);
	CREATE INDEX IF NOT EXISTS idx_audit_agent ON audit(agent_id);
	CREATE INDEX IF NOT EXISTS idx_audit_tool ON audit(tool);
	CREATE INDEX IF NOT EXISTS idx_audit_decision ON audit(decision);

	CREATE TABLE IF NOT EXISTS compliance_scores (
		date TEXT PRIMARY KEY,
		score INTEGER NOT NULL,
		band TEXT NOT NULL,
		recorded_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS approvals (
		id TEXT PRIMARY KEY,
		agent_id TEXT NOT NULL,
		tool TEXT NOT NULL,
		arguments TEXT DEFAULT '',
		args_hash TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		reason TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		expires_at TEXT NOT NULL,
		resolved_at TEXT DEFAULT '',
		resolved_by TEXT DEFAULT '',
		retry_method TEXT DEFAULT '',
		status_webhook TEXT DEFAULT '',
		mcp_method TEXT DEFAULT '',
		mcp_name TEXT DEFAULT '',
		acting_for TEXT DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_approvals_status ON approvals(status);
	CREATE INDEX IF NOT EXISTS idx_approvals_args_hash ON approvals(args_hash);

	CREATE TABLE IF NOT EXISTS revocations (
		hash TEXT PRIMARY KEY,
		expires_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS jti_cache (
		jti TEXT PRIMARY KEY,
		expires_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS rules (
		position INTEGER NOT NULL,
		tool TEXT NOT NULL,
		server TEXT DEFAULT '',
		action TEXT NOT NULL,
		agents TEXT DEFAULT '',
		data TEXT NOT NULL DEFAULT '{}',
		UNIQUE(tool, server, action, agents)
	);

	CREATE TABLE IF NOT EXISTS agents (
		id TEXT PRIMARY KEY,
		token_hash TEXT DEFAULT '',
		archetype TEXT DEFAULT 'autonomous',
		product TEXT DEFAULT '',
		org_id TEXT DEFAULT '',
		source TEXT DEFAULT '',
		expires_at TEXT DEFAULT '',
		server_access_restricted INTEGER DEFAULT 0,
		allowed_servers TEXT DEFAULT '',
		blocked_tools TEXT DEFAULT '',
		hidden_tools TEXT DEFAULT '',
		acknowledged_tools TEXT DEFAULT '',
		data TEXT DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	);

	CREATE TABLE IF NOT EXISTS reviews (
		tool TEXT PRIMARY KEY,
		status TEXT NOT NULL DEFAULT 'unreviewed',
		reviewed_at TEXT DEFAULT '',
		reviewed_by TEXT DEFAULT '',
		note TEXT DEFAULT '',
		acknowledged_signals TEXT DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS baselines (
		key TEXT PRIMARY KEY,
		data TEXT NOT NULL,
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	);

	CREATE TABLE IF NOT EXISTS server_health (
		name TEXT PRIMARY KEY,
		data TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS oauth_tokens (
		token TEXT PRIMARY KEY,
		agent_id TEXT DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS servers (
		name TEXT PRIMARY KEY,
		description TEXT DEFAULT '',
		transport TEXT NOT NULL DEFAULT 'http',
		url TEXT DEFAULT '',
		command TEXT DEFAULT '',
		args TEXT DEFAULT '[]',
		env TEXT DEFAULT '{}',
		headers TEXT DEFAULT '{}',
		cost_per_call REAL DEFAULT 0,
		auth TEXT DEFAULT '',
		server_type TEXT DEFAULT '',
		mcp_header_mode TEXT DEFAULT '',
		tool_annotations TEXT DEFAULT '[]',
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	);

	CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS providers (
		name               TEXT PRIMARY KEY,
		provider_type      TEXT NOT NULL,
		base_url           TEXT DEFAULT '',
		credential_encrypted TEXT DEFAULT '',
		credential_hash    TEXT DEFAULT '',
		allowed_models     TEXT DEFAULT '[]',
		is_default         INTEGER DEFAULT 0,
		priority           INTEGER DEFAULT 0,
		enabled            INTEGER DEFAULT 1,
		timeout_ms         INTEGER DEFAULT 30000,
		max_retries        INTEGER DEFAULT 2,
		config             TEXT DEFAULT '{}',
		updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	);
	CREATE INDEX IF NOT EXISTS idx_providers_type ON providers(provider_type);

	CREATE TABLE IF NOT EXISTS model_pricing (
		model              TEXT NOT NULL,
		provider_type      TEXT NOT NULL,
		input_per_million  REAL DEFAULT 0,
		output_per_million REAL DEFAULT 0,
		cached_per_million REAL DEFAULT 0,
		source             TEXT DEFAULT 'builtin',
		updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
		PRIMARY KEY (model, provider_type)
	);

	CREATE TABLE IF NOT EXISTS model_usage (
		id                 INTEGER PRIMARY KEY AUTOINCREMENT,
		timestamp          TEXT NOT NULL,
		request_id         TEXT NOT NULL,
		agent_id           TEXT NOT NULL DEFAULT '',
		provider           TEXT NOT NULL,
		model              TEXT NOT NULL,
		requested_model    TEXT DEFAULT '',
		input_tokens       INTEGER DEFAULT 0,
		output_tokens      INTEGER DEFAULT 0,
		cached_tokens      INTEGER DEFAULT 0,
		estimated_cost_usd REAL DEFAULT 0,
		latency_ms         INTEGER DEFAULT 0,
		streaming          INTEGER DEFAULT 0,
		status             TEXT DEFAULT 'success',
		error_message      TEXT DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_model_usage_timestamp ON model_usage(timestamp);
	CREATE INDEX IF NOT EXISTS idx_model_usage_agent ON model_usage(agent_id);
	CREATE INDEX IF NOT EXISTS idx_model_usage_model ON model_usage(model);
	CREATE INDEX IF NOT EXISTS idx_model_usage_provider ON model_usage(provider);

	CREATE TABLE IF NOT EXISTS tool_acknowledgments (
		server TEXT NOT NULL,
		tool   TEXT NOT NULL,
		acknowledged_at TEXT NOT NULL,
		PRIMARY KEY (server, tool)
	);

	CREATE TABLE IF NOT EXISTS tool_overrides (
		server TEXT NOT NULL,
		tool   TEXT NOT NULL,
		risk_tier          TEXT DEFAULT '',
		blast_radius       TEXT DEFAULT '',
		reversible         TEXT DEFAULT '',
		data_sensitivity   TEXT DEFAULT '',
		authority_requirement TEXT DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
		PRIMARY KEY (server, tool)
	);
	`
	_, err := g.db.Exec(schema)
	if err != nil {
		return err
	}

	// Add call_type column to audit table if missing (migration for existing DBs).
	g.addColumnIfMissing("audit", "call_type", "TEXT DEFAULT 'tool'")

	// Create model_aliases table if missing (Phase C migration).
	g.db.Exec(`CREATE TABLE IF NOT EXISTS model_aliases (
		alias              TEXT PRIMARY KEY,
		provider           TEXT NOT NULL,
		model              TEXT NOT NULL,
		fallback_provider  TEXT DEFAULT '',
		fallback_model     TEXT DEFAULT '',
		enabled            INTEGER DEFAULT 1,
		updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`)
	// Add rule_type column to rules table if missing (Phase B migration).
	g.addColumnIfMissing("rules", "rule_type", "TEXT DEFAULT 'mcp'")

	// Create model_config key-value table (Phase 1D migration).
	g.db.Exec(`CREATE TABLE IF NOT EXISTS model_config (
		key        TEXT PRIMARY KEY,
		value      TEXT NOT NULL,
		updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`)

	// Add fallbacks column to model_aliases table (Phase 1C migration).
	g.addColumnIfMissing("model_aliases", "fallbacks", "TEXT DEFAULT '[]'")

	// Create provider_credentials table (Phase 3C migration).
	g.db.Exec(`CREATE TABLE IF NOT EXISTS provider_credentials (
		id                 TEXT PRIMARY KEY,
		provider_name      TEXT NOT NULL,
		label              TEXT DEFAULT '',
		api_key_encrypted  TEXT NOT NULL,
		key_hash           TEXT DEFAULT '',
		weight             INTEGER DEFAULT 1,
		enabled            INTEGER DEFAULT 1,
		created_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
		updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
	)`)

	// Add model_mappings and request_overrides columns to providers table (routing enhancements migration).
	g.addColumnIfMissing("providers", "model_mappings", "TEXT DEFAULT '{}'")
	g.addColumnIfMissing("providers", "request_overrides", "TEXT DEFAULT '{}'")

	// Add outbound_model column to model_usage table (deployment name audit trail).
	g.addColumnIfMissing("model_usage", "outbound_model", "TEXT DEFAULT ''")

	// Add billing_mode column to model_usage for passthrough vs api-key filtering.
	g.addColumnIfMissing("model_usage", "billing_mode", "TEXT DEFAULT ''")

	// Backfill empty billing_mode: Anthropic → subscription-passthrough, others → api-key.
	g.db.Exec("UPDATE model_usage SET billing_mode = 'subscription-passthrough' WHERE billing_mode = '' AND provider = 'anthropic'")
	g.db.Exec("UPDATE model_usage SET billing_mode = 'api-key' WHERE billing_mode = '' AND provider != 'anthropic'")

	// Phase 3A: Add outcome_status to audit table.
	g.addColumnIfMissing("audit", "outcome_status", "TEXT DEFAULT ''")
	g.addColumnIfMissing("servers", "description", "TEXT DEFAULT ''")

	// Phase 3A: Create agent_compliance_scores table.
	g.db.Exec(`CREATE TABLE IF NOT EXISTS agent_compliance_scores (
		date TEXT NOT NULL,
		agent_id TEXT NOT NULL,
		score INTEGER NOT NULL,
		band TEXT NOT NULL,
		tool_governance INTEGER NOT NULL DEFAULT 0,
		signal_safety INTEGER NOT NULL DEFAULT 0,
		ops_readiness INTEGER NOT NULL DEFAULT 0,
		recorded_at TEXT NOT NULL,
		PRIMARY KEY (date, agent_id)
	)`)

	// Phase 2: Add org_id index on audit table (column exists, index missing).
	g.db.Exec("CREATE INDEX IF NOT EXISTS idx_audit_org_id ON audit(org_id)")

	// Phase 2: Add team_id column to model_usage table.
	g.addColumnIfMissing("model_usage", "team_id", "TEXT DEFAULT ''")
	g.db.Exec("CREATE INDEX IF NOT EXISTS idx_model_usage_team ON model_usage(team_id)")

	// Phase 2: Add team_id column to compliance_scores table.
	g.addColumnIfMissing("compliance_scores", "team_id", "TEXT DEFAULT ''")
	g.db.Exec("CREATE INDEX IF NOT EXISTS idx_compliance_team ON compliance_scores(team_id)")

	// Phase 2: Add team_id column to agent_compliance_scores table.
	g.addColumnIfMissing("agent_compliance_scores", "team_id", "TEXT DEFAULT ''")
	g.db.Exec("CREATE INDEX IF NOT EXISTS idx_agent_compliance_team ON agent_compliance_scores(team_id)")

	// Phase 2: Add prev_hash column to audit table for export chain verification.
	g.addColumnIfMissing("audit", "prev_hash", "TEXT DEFAULT ''")

	// Phase 3: Add profile_id column to teams table.
	g.addColumnIfMissing("teams", "profile_id", "TEXT DEFAULT ''")

	// Phase 3: Add trust level columns to agents table.
	g.addColumnIfMissing("agents", "trust_level_floor", "TEXT DEFAULT 'LOW'")
	g.addColumnIfMissing("agents", "trust_level_effective", "TEXT DEFAULT 'LOW'")

	return nil
}
