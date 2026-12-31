package store

import (
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// OpenPostgres opens a PostgreSQL-backed gateway database.
// connStr is a PostgreSQL connection URL (e.g. "postgres://user:pass@host:5432/recall_gateway").
func OpenPostgres(connStr string, maxConns int) (*GatewayDB, error) {
	db, err := sql.Open("pgx", connStr)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if maxConns <= 0 {
		maxConns = 25
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns / 2)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	postgresFlag = true
	g := &GatewayDB{db: db, isPostgres: true}
	if err := g.createSchemaPG(); err != nil {
		db.Close()
		return nil, fmt.Errorf("create pg schema: %w", err)
	}

	slog.Info("gateway database opened", "backend", "postgres")
	return g, nil
}

// postgresFlag is set once when OpenPostgres is called. Sub-stores check this
// via IsPostgres() without needing a query on every call.
var postgresFlag bool

// IsPostgres returns true if the gateway is using PostgreSQL.
// This is a package-level flag set by OpenPostgres — safe for sub-stores
// that only receive *sql.DB without a GatewayDB reference.
func IsPostgres(db *sql.DB) bool {
	return postgresFlag
}

// ExecDialect executes the appropriate SQL statement based on the database backend.
func ExecDialect(db *sql.DB, sqliteSQL, pgSQL string, args ...any) (sql.Result, error) {
	if IsPostgres(db) {
		return db.Exec(pgSQL, args...)
	}
	return db.Exec(sqliteSQL, args...)
}

// ExecDialectTx executes the appropriate SQL statement in a transaction.
func ExecDialectTx(tx *sql.Tx, sqliteSQL, pgSQL string, isPostgres bool, args ...any) (sql.Result, error) {
	if isPostgres {
		return tx.Exec(pgSQL, args...)
	}
	return tx.Exec(sqliteSQL, args...)
}

// RebindQuery converts a SQLite-style query with `?` placeholders to
// PostgreSQL-style `$1, $2, ...` placeholders when running against PostgreSQL.
// When running against SQLite the query is returned unchanged.
func RebindQuery(db *sql.DB, query string) string {
	if !IsPostgres(db) {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 10)
	n := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			fmt.Fprintf(&b, "$%d", n)
			n++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func (g *GatewayDB) createSchemaPG() error {
	// Split into individual statements — PostgreSQL doesn't support multi-statement exec
	// the same way SQLite does with CREATE TABLE IF NOT EXISTS in a batch.
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS audit (
			id                   BIGSERIAL PRIMARY KEY,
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
			cost_per_call        DOUBLE PRECISION DEFAULT 0,
			engine_decision_id   TEXT DEFAULT '',
			signals              TEXT DEFAULT '',
			identity_source      TEXT DEFAULT '',
			protocol_era         TEXT DEFAULT '',
			trace_id             TEXT DEFAULT '',
			hash                 TEXT DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_timestamp ON audit(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_agent ON audit(agent_id)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_tool ON audit(tool)`,
		`CREATE INDEX IF NOT EXISTS idx_audit_decision ON audit(decision)`,

		`CREATE TABLE IF NOT EXISTS compliance_scores (
			date TEXT PRIMARY KEY,
			score INTEGER NOT NULL,
			band TEXT NOT NULL,
			recorded_at TEXT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS approvals (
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
		)`,
		`CREATE INDEX IF NOT EXISTS idx_approvals_status ON approvals(status)`,
		`CREATE INDEX IF NOT EXISTS idx_approvals_args_hash ON approvals(args_hash)`,

		`CREATE TABLE IF NOT EXISTS revocations (
			hash TEXT PRIMARY KEY,
			expires_at TEXT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS jti_cache (
			jti TEXT PRIMARY KEY,
			expires_at TEXT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS rules (
			position INTEGER NOT NULL,
			tool TEXT NOT NULL,
			server TEXT DEFAULT '',
			action TEXT NOT NULL,
			agents TEXT DEFAULT '',
			data TEXT NOT NULL DEFAULT '{}',
			UNIQUE(tool, server, action, agents)
		)`,

		`CREATE TABLE IF NOT EXISTS agents (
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
			updated_at TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
		)`,

		`CREATE TABLE IF NOT EXISTS reviews (
			tool TEXT PRIMARY KEY,
			status TEXT NOT NULL DEFAULT 'unreviewed',
			reviewed_at TEXT DEFAULT '',
			reviewed_by TEXT DEFAULT '',
			note TEXT DEFAULT '',
			acknowledged_signals TEXT DEFAULT ''
		)`,

		`CREATE TABLE IF NOT EXISTS baselines (
			key TEXT PRIMARY KEY,
			data TEXT NOT NULL,
			updated_at TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
		)`,

		`CREATE TABLE IF NOT EXISTS server_health (
			name TEXT PRIMARY KEY,
			data TEXT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS oauth_tokens (
			token TEXT PRIMARY KEY,
			agent_id TEXT DEFAULT ''
		)`,

		`CREATE TABLE IF NOT EXISTS servers (
			name TEXT PRIMARY KEY,
			transport TEXT NOT NULL DEFAULT 'http',
			url TEXT DEFAULT '',
			command TEXT DEFAULT '',
			args TEXT DEFAULT '[]',
			env TEXT DEFAULT '{}',
			headers TEXT DEFAULT '{}',
			cost_per_call DOUBLE PRECISION DEFAULT 0,
			auth TEXT DEFAULT '',
			server_type TEXT DEFAULT '',
			mcp_header_mode TEXT DEFAULT '',
			tool_annotations TEXT DEFAULT '[]',
			updated_at TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
		)`,

		`CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS providers (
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
			updated_at         TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_providers_type ON providers(provider_type)`,

		`CREATE TABLE IF NOT EXISTS model_pricing (
			model              TEXT NOT NULL,
			provider_type      TEXT NOT NULL,
			input_per_million  DOUBLE PRECISION DEFAULT 0,
			output_per_million DOUBLE PRECISION DEFAULT 0,
			cached_per_million DOUBLE PRECISION DEFAULT 0,
			source             TEXT DEFAULT 'builtin',
			updated_at         TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT,
			PRIMARY KEY (model, provider_type)
		)`,

		`CREATE TABLE IF NOT EXISTS model_usage (
			id                 BIGSERIAL PRIMARY KEY,
			timestamp          TEXT NOT NULL,
			request_id         TEXT NOT NULL,
			agent_id           TEXT NOT NULL DEFAULT '',
			provider           TEXT NOT NULL,
			model              TEXT NOT NULL,
			requested_model    TEXT DEFAULT '',
			input_tokens       INTEGER DEFAULT 0,
			output_tokens      INTEGER DEFAULT 0,
			cached_tokens      INTEGER DEFAULT 0,
			estimated_cost_usd DOUBLE PRECISION DEFAULT 0,
			latency_ms         INTEGER DEFAULT 0,
			streaming          INTEGER DEFAULT 0,
			status             TEXT DEFAULT 'success',
			error_message      TEXT DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_model_usage_timestamp ON model_usage(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_model_usage_agent ON model_usage(agent_id)`,
		`CREATE INDEX IF NOT EXISTS idx_model_usage_model ON model_usage(model)`,
		`CREATE INDEX IF NOT EXISTS idx_model_usage_provider ON model_usage(provider)`,

		`CREATE TABLE IF NOT EXISTS tool_acknowledgments (
			server TEXT NOT NULL,
			tool   TEXT NOT NULL,
			acknowledged_at TEXT NOT NULL,
			PRIMARY KEY (server, tool)
		)`,

		`CREATE TABLE IF NOT EXISTS tool_overrides (
			server TEXT NOT NULL,
			tool   TEXT NOT NULL,
			risk_tier          TEXT DEFAULT '',
			blast_radius       TEXT DEFAULT '',
			reversible         TEXT DEFAULT '',
			data_sensitivity   TEXT DEFAULT '',
			authority_requirement TEXT DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT,
			PRIMARY KEY (server, tool)
		)`,
	}

	for _, stmt := range stmts {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := g.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:min(60, len(stmt))], err)
		}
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
		updated_at         TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
	)`)
	// Add rule_type column to rules table if missing (Phase B migration).
	g.addColumnIfMissing("rules", "rule_type", "TEXT DEFAULT 'mcp'")

	// Create model_config key-value table (Phase 1D migration).
	g.db.Exec(`CREATE TABLE IF NOT EXISTS model_config (
		key        TEXT PRIMARY KEY,
		value      TEXT NOT NULL,
		updated_at TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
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
		created_at         TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT,
		updated_at         TEXT NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC')::TEXT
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

	return nil
}
