package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// LoadProviders returns all providers from the providers table.
func (g *GatewayDB) LoadProviders() ([]models.ProviderConfig, error) {
	rows, err := g.db.Query(`SELECT name, provider_type, base_url,
		credential_encrypted, credential_hash, allowed_models,
		is_default, priority, enabled, timeout_ms, max_retries, config,
		model_mappings, request_overrides, updated_at
		FROM providers ORDER BY priority, name`)
	if err != nil {
		return nil, fmt.Errorf("query providers: %w", err)
	}
	defer rows.Close()

	var providers []models.ProviderConfig
	for rows.Next() {
		var (
			p                   models.ProviderConfig
			provType            string
			allowedJSON         string
			configJSON          string
			modelMappingsJSON   string
			requestOverridesJSON string
			isDefault           int
			enabled             int
			updatedAt           string
		)
		if err := rows.Scan(&p.Name, &provType, &p.BaseURL,
			&p.APIKey, &p.CredentialHash, &allowedJSON,
			&isDefault, &p.Priority, &enabled, &p.TimeoutMs, &p.MaxRetries,
			&configJSON, &modelMappingsJSON, &requestOverridesJSON, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		p.Type = models.ProviderType(provType)
		p.IsDefault = isDefault != 0
		p.Enabled = enabled != 0
		if allowedJSON != "" && allowedJSON != "[]" {
			json.Unmarshal([]byte(allowedJSON), &p.AllowedModels)
		}
		if configJSON != "" && configJSON != "{}" {
			json.Unmarshal([]byte(configJSON), &p.Config)
		}
		if modelMappingsJSON != "" && modelMappingsJSON != "{}" {
			json.Unmarshal([]byte(modelMappingsJSON), &p.ModelMappings)
		}
		if requestOverridesJSON != "" && requestOverridesJSON != "{}" {
			json.Unmarshal([]byte(requestOverridesJSON), &p.RequestOverrides)
		}
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			p.UpdatedAt = t
		}
		providers = append(providers, p)
	}
	return providers, rows.Err()
}

// SaveProvider upserts a provider configuration.
func (g *GatewayDB) SaveProvider(cfg *models.ProviderConfig) error {
	allowedJSON, _ := json.Marshal(cfg.AllowedModels)
	if cfg.AllowedModels == nil {
		allowedJSON = []byte("[]")
	}
	configJSON, _ := json.Marshal(cfg.Config)
	if cfg.Config == nil {
		configJSON = []byte("{}")
	}
	mappingsJSON, _ := json.Marshal(cfg.ModelMappings)
	if cfg.ModelMappings == nil {
		mappingsJSON = []byte("{}")
	}
	overridesJSON, _ := json.Marshal(cfg.RequestOverrides)
	if cfg.RequestOverrides == nil {
		overridesJSON = []byte("{}")
	}
	isDefault := 0
	if cfg.IsDefault {
		isDefault = 1
	}
	enabled := 0
	if cfg.Enabled {
		enabled = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)

	_, err := ExecDialect(g.db,
		`INSERT INTO providers (name, provider_type, base_url, credential_encrypted, credential_hash,
			allowed_models, is_default, priority, enabled, timeout_ms, max_retries, config,
			model_mappings, request_overrides, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			provider_type=excluded.provider_type, base_url=excluded.base_url,
			credential_encrypted=excluded.credential_encrypted, credential_hash=excluded.credential_hash,
			allowed_models=excluded.allowed_models, is_default=excluded.is_default,
			priority=excluded.priority, enabled=excluded.enabled,
			timeout_ms=excluded.timeout_ms, max_retries=excluded.max_retries,
			config=excluded.config, model_mappings=excluded.model_mappings,
			request_overrides=excluded.request_overrides, updated_at=excluded.updated_at`,
		`INSERT INTO providers (name, provider_type, base_url, credential_encrypted, credential_hash,
			allowed_models, is_default, priority, enabled, timeout_ms, max_retries, config,
			model_mappings, request_overrides, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT(name) DO UPDATE SET
			provider_type=EXCLUDED.provider_type, base_url=EXCLUDED.base_url,
			credential_encrypted=EXCLUDED.credential_encrypted, credential_hash=EXCLUDED.credential_hash,
			allowed_models=EXCLUDED.allowed_models, is_default=EXCLUDED.is_default,
			priority=EXCLUDED.priority, enabled=EXCLUDED.enabled,
			timeout_ms=EXCLUDED.timeout_ms, max_retries=EXCLUDED.max_retries,
			config=EXCLUDED.config, model_mappings=EXCLUDED.model_mappings,
			request_overrides=EXCLUDED.request_overrides, updated_at=EXCLUDED.updated_at`,
		cfg.Name, string(cfg.Type), cfg.BaseURL, cfg.APIKey, cfg.CredentialHash,
		string(allowedJSON), isDefault, cfg.Priority, enabled,
		cfg.TimeoutMs, cfg.MaxRetries, string(configJSON),
		string(mappingsJSON), string(overridesJSON), now,
	)
	return err
}

// DeleteProvider removes a provider by name.
func (g *GatewayDB) DeleteProvider(name string) error {
	_, err := ExecDialect(g.db,
		"DELETE FROM providers WHERE name = ?",
		"DELETE FROM providers WHERE name = $1",
		name)
	return err
}

// RecordModelUsage inserts a model usage record.
func (g *GatewayDB) RecordModelUsage(r *models.ModelUsageRecord) error {
	streaming := 0
	if r.Streaming {
		streaming = 1
	}
	ts := r.Timestamp.UTC().Format(time.RFC3339)

	_, err := ExecDialect(g.db,
		`INSERT INTO model_usage (timestamp, request_id, agent_id, provider, model,
			requested_model, outbound_model, input_tokens, output_tokens, cached_tokens,
			estimated_cost_usd, latency_ms, streaming, status, error_message, billing_mode, team_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		`INSERT INTO model_usage (timestamp, request_id, agent_id, provider, model,
			requested_model, outbound_model, input_tokens, output_tokens, cached_tokens,
			estimated_cost_usd, latency_ms, streaming, status, error_message, billing_mode, team_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
		ts, r.RequestID, r.AgentID, r.Provider, r.Model,
		r.RequestedModel, r.OutboundModel, r.InputTokens, r.OutputTokens, r.CachedTokens,
		r.EstimatedCostUSD, r.LatencyMs, streaming, r.Status, r.ErrorMessage, r.BillingMode, r.TeamID,
	)
	return err
}

// QueryModelUsage returns usage records filtered by optional agent, model, provider, and time range.
func (g *GatewayDB) QueryModelUsage(agentID, model, provider, from string, limit int) ([]models.ModelUsageRecord, error) {
	query := "SELECT id, timestamp, request_id, agent_id, provider, model, requested_model, outbound_model, input_tokens, output_tokens, cached_tokens, estimated_cost_usd, latency_ms, streaming, status, error_message FROM model_usage WHERE 1=1"
	var args []any
	argN := 0

	addFilter := func(col, val string) {
		if val == "" {
			return
		}
		argN++
		if g.isPostgres {
			query += fmt.Sprintf(" AND %s = $%d", col, argN)
		} else {
			query += fmt.Sprintf(" AND %s = ?", col)
		}
		args = append(args, val)
	}

	addFilter("agent_id", agentID)
	addFilter("model", model)
	addFilter("provider", provider)

	if from != "" {
		argN++
		if g.isPostgres {
			query += fmt.Sprintf(" AND timestamp >= $%d", argN)
		} else {
			query += " AND timestamp >= ?"
		}
		args = append(args, from)
	}

	query += " ORDER BY id DESC"
	if limit > 0 {
		argN++
		if g.isPostgres {
			query += fmt.Sprintf(" LIMIT $%d", argN)
		} else {
			query += " LIMIT ?"
		}
		args = append(args, limit)
	}

	rows, err := g.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query model_usage: %w", err)
	}
	defer rows.Close()

	var records []models.ModelUsageRecord
	for rows.Next() {
		var r models.ModelUsageRecord
		var ts string
		var streaming int
		if err := rows.Scan(&r.ID, &ts, &r.RequestID, &r.AgentID, &r.Provider,
			&r.Model, &r.RequestedModel, &r.OutboundModel, &r.InputTokens, &r.OutputTokens, &r.CachedTokens,
			&r.EstimatedCostUSD, &r.LatencyMs, &streaming, &r.Status, &r.ErrorMessage); err != nil {
			return nil, fmt.Errorf("scan model_usage: %w", err)
		}
		r.Streaming = streaming != 0
		if t, err := time.Parse(time.RFC3339, ts); err == nil {
			r.Timestamp = t
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

// LoadModelPricing returns all pricing entries.
func (g *GatewayDB) LoadModelPricing() ([]models.ModelPricing, error) {
	rows, err := g.db.Query(`SELECT model, provider_type, input_per_million, output_per_million, cached_per_million, source, updated_at FROM model_pricing ORDER BY provider_type, model`)
	if err != nil {
		return nil, fmt.Errorf("query model_pricing: %w", err)
	}
	defer rows.Close()

	var pricing []models.ModelPricing
	for rows.Next() {
		var p models.ModelPricing
		var updatedAt string
		if err := rows.Scan(&p.Model, &p.ProviderType, &p.InputPerMillion, &p.OutputPerMillion, &p.CachedPerMillion, &p.Source, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan model_pricing: %w", err)
		}
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			p.UpdatedAt = t
		}
		pricing = append(pricing, p)
	}
	return pricing, rows.Err()
}

// SaveModelPricing upserts a pricing entry.
func (g *GatewayDB) SaveModelPricing(p *models.ModelPricing) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := ExecDialect(g.db,
		`INSERT INTO model_pricing (model, provider_type, input_per_million, output_per_million, cached_per_million, source, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(model, provider_type) DO UPDATE SET
			input_per_million=excluded.input_per_million, output_per_million=excluded.output_per_million,
			cached_per_million=excluded.cached_per_million, source=excluded.source, updated_at=excluded.updated_at`,
		`INSERT INTO model_pricing (model, provider_type, input_per_million, output_per_million, cached_per_million, source, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT(model, provider_type) DO UPDATE SET
			input_per_million=EXCLUDED.input_per_million, output_per_million=EXCLUDED.output_per_million,
			cached_per_million=EXCLUDED.cached_per_million, source=EXCLUDED.source, updated_at=EXCLUDED.updated_at`,
		p.Model, p.ProviderType, p.InputPerMillion, p.OutputPerMillion, p.CachedPerMillion, p.Source, now,
	)
	return err
}

// ModelUsageSummaryFiltered returns aggregated usage stats with optional agent/provider filters.
func (g *GatewayDB) ModelUsageSummaryFiltered(filter models.UsageFilter) (*models.UsageSummary, error) {
	summary := &models.UsageSummary{
		ByAgent:    make(map[string]*models.AgentUsageSummary),
		ByModel:    make(map[string]*models.ModelUsageSummary),
		ByProvider: make(map[string]*models.ProviderUsageSummary),
	}

	query := `SELECT u.agent_id, u.provider, u.model, COUNT(*), COALESCE(SUM(u.input_tokens),0), COALESCE(SUM(u.output_tokens),0),
		COALESCE(SUM(
			CASE WHEN u.estimated_cost_usd > 0 THEN u.estimated_cost_usd
			ELSE (u.input_tokens * COALESCE(p.input_per_million, 0)
				+ u.output_tokens * COALESCE(p.output_per_million, 0)
				+ u.cached_tokens * COALESCE(p.cached_per_million, 0)) / 1000000.0
			END
		), 0),
		COALESCE(SUM(u.cached_tokens), 0),
		SUM(CASE WHEN u.status != 'success' THEN 1 ELSE 0 END),
		COALESCE(AVG(u.latency_ms), 0)
		FROM model_usage u
		LEFT JOIN providers prov ON u.provider = prov.name
		LEFT JOIN model_pricing p ON u.model = p.model AND prov.provider_type = p.provider_type
		WHERE 1=1`
	var args []any
	argN := 0

	addFilter := func(col, val string) {
		if val == "" {
			return
		}
		argN++
		if g.isPostgres {
			query += fmt.Sprintf(" AND %s = $%d", col, argN)
		} else {
			query += fmt.Sprintf(" AND %s = ?", col)
		}
		args = append(args, val)
	}

	if filter.From != "" {
		argN++
		if g.isPostgres {
			query += fmt.Sprintf(" AND u.timestamp >= $%d", argN)
		} else {
			query += " AND u.timestamp >= ?"
		}
		args = append(args, filter.From)
	}
	addFilter("u.agent_id", filter.AgentID)
	addFilter("u.provider", filter.Provider)
	addFilter("u.billing_mode", filter.BillingMode)

	query += " GROUP BY u.agent_id, u.provider, u.model"

	rows, err := g.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query usage summary: %w", err)
	}
	defer rows.Close()

	var totalLatency float64
	var totalRows int
	for rows.Next() {
		var agentID, prov, model string
		var calls, errors int
		var inputTokens, outputTokens, cachedTokens int64
		var costUSD, avgLatency float64
		if err := rows.Scan(&agentID, &prov, &model, &calls, &inputTokens, &outputTokens, &costUSD, &cachedTokens, &errors, &avgLatency); err != nil {
			return nil, fmt.Errorf("scan usage summary: %w", err)
		}

		summary.TotalCalls += calls
		summary.TotalInputTokens += inputTokens
		summary.TotalOutputTokens += outputTokens
		summary.TotalCachedTokens += cachedTokens
		summary.TotalCostUSD += costUSD
		summary.TotalErrors += errors
		totalLatency += avgLatency * float64(calls)
		totalRows += calls

		if _, ok := summary.ByAgent[agentID]; !ok {
			summary.ByAgent[agentID] = &models.AgentUsageSummary{}
		}
		a := summary.ByAgent[agentID]
		a.Calls += calls
		a.InputTokens += inputTokens
		a.OutputTokens += outputTokens
		a.CachedTokens += cachedTokens
		a.CostUSD += costUSD
		a.Errors += errors

		if _, ok := summary.ByModel[model]; !ok {
			summary.ByModel[model] = &models.ModelUsageSummary{}
		}
		m := summary.ByModel[model]
		m.Calls += calls
		m.InputTokens += inputTokens
		m.OutputTokens += outputTokens
		m.CachedTokens += cachedTokens
		m.CostUSD += costUSD
		m.Errors += errors

		if _, ok := summary.ByProvider[prov]; !ok {
			summary.ByProvider[prov] = &models.ProviderUsageSummary{}
		}
		pr := summary.ByProvider[prov]
		pr.Calls += calls
		pr.InputTokens += inputTokens
		pr.OutputTokens += outputTokens
		pr.CostUSD += costUSD
	}

	if totalRows > 0 {
		summary.AvgLatencyMs = totalLatency / float64(totalRows)
	}

	// Status breakdown
	summary.ByStatus = g.modelUsageStatusBreakdown(filter)

	return summary, rows.Err()
}

// modelUsageStatusBreakdown returns call counts grouped by status for the given filter.
func (g *GatewayDB) modelUsageStatusBreakdown(filter models.UsageFilter) map[string]int {
	result := map[string]int{}
	q := "SELECT status, COUNT(*) FROM model_usage WHERE 1=1"
	var args []any
	argN := 0
	addF := func(col, val string) {
		if val == "" {
			return
		}
		argN++
		if g.isPostgres {
			q += fmt.Sprintf(" AND %s = $%d", col, argN)
		} else {
			q += fmt.Sprintf(" AND %s = ?", col)
		}
		args = append(args, val)
	}
	if filter.From != "" {
		argN++
		if g.isPostgres {
			q += fmt.Sprintf(" AND timestamp >= $%d", argN)
		} else {
			q += " AND timestamp >= ?"
		}
		args = append(args, filter.From)
	}
	addF("agent_id", filter.AgentID)
	addF("provider", filter.Provider)
	addF("billing_mode", filter.BillingMode)
	q += " GROUP BY status"
	rows, err := g.db.Query(q, args...)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if rows.Scan(&status, &count) == nil {
			result[status] = count
		}
	}
	return result
}

// ModelUsageTrend returns daily usage aggregates from the given start time, optionally filtered by provider.
func (g *GatewayDB) ModelUsageTrend(from string, provider string) ([]models.UsageTrendPoint, error) {
	var dateExpr string
	if g.isPostgres {
		dateExpr = "LEFT(timestamp, 10)"
	} else {
		dateExpr = "SUBSTR(timestamp, 1, 10)"
	}

	where := " WHERE timestamp >= "
	var args []any
	argN := 0
	argN++
	if g.isPostgres {
		where += fmt.Sprintf("$%d", argN)
	} else {
		where += "?"
	}
	args = append(args, from)

	if provider != "" {
		argN++
		if g.isPostgres {
			where += fmt.Sprintf(" AND provider = $%d", argN)
		} else {
			where += " AND provider = ?"
		}
		args = append(args, provider)
	}

	query := fmt.Sprintf(`SELECT %s as day, COUNT(*), COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(estimated_cost_usd),0)
		FROM model_usage%s GROUP BY day ORDER BY day`, dateExpr, where)

	rows, err := g.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query usage trend: %w", err)
	}
	defer rows.Close()

	var trend []models.UsageTrendPoint
	for rows.Next() {
		var p models.UsageTrendPoint
		if err := rows.Scan(&p.Date, &p.Calls, &p.InputTokens, &p.OutputTokens, &p.CostUSD); err != nil {
			return nil, fmt.Errorf("scan usage trend: %w", err)
		}
		trend = append(trend, p)
	}
	return trend, rows.Err()
}

// ModelUsageErrorBreakdown categorizes model errors by parsing error_message patterns.
func (g *GatewayDB) ModelUsageErrorBreakdown(provider string, from string) (map[string]int64, error) {
	cats := map[string]int64{
		"timeout": 0, "auth_error": 0, "rate_limited": 0,
		"circuit_open": 0, "network": 0, "provider_error": 0,
	}
	q := "SELECT error_message FROM model_usage WHERE status != 'success' AND error_message != ''"
	var args []any
	argN := 0
	if provider != "" {
		argN++
		if g.isPostgres {
			q += fmt.Sprintf(" AND provider = $%d", argN)
		} else {
			q += " AND provider = ?"
		}
		args = append(args, provider)
	}
	if from != "" {
		argN++
		if g.isPostgres {
			q += fmt.Sprintf(" AND timestamp >= $%d", argN)
		} else {
			q += " AND timestamp >= ?"
		}
		args = append(args, from)
	}
	rows, err := g.db.Query(q, args...)
	if err != nil {
		return cats, fmt.Errorf("query model error breakdown: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var msg string
		if rows.Scan(&msg) != nil {
			continue
		}
		lower := strings.ToLower(msg)
		switch {
		case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline"):
			cats["timeout"]++
		case strings.Contains(lower, "401") || strings.Contains(lower, "403") || strings.Contains(lower, "auth") || strings.Contains(lower, "key"):
			cats["auth_error"]++
		case strings.Contains(lower, "429") || strings.Contains(lower, "rate"):
			cats["rate_limited"]++
		case strings.Contains(lower, "circuit"):
			cats["circuit_open"]++
		case strings.Contains(lower, "connect") || strings.Contains(lower, "network") || strings.Contains(lower, "dns"):
			cats["network"]++
		default:
			cats["provider_error"]++
		}
	}
	return cats, rows.Err()
}

// ModelUsageSummary returns aggregated usage stats for the given time range.
func (g *GatewayDB) ModelUsageSummary(from string) (*models.UsageSummary, error) {
	return g.ModelUsageSummaryFiltered(models.UsageFilter{From: from})
}

// AgentSpend returns accumulated cost for an agent (daily, weekly, monthly).
// For records where estimated_cost_usd is 0 (recorded before pricing was configured),
// cost is recalculated from tokens using the current pricing table.
// Weekly period is Monday–Sunday (ISO standard).
func (g *GatewayDB) AgentSpend(agentID string) (*models.BudgetSpend, error) {
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	// Week starts Monday (ISO 8601): back up to most recent Monday 00:00 UTC.
	weekday := now.Weekday()
	if weekday == time.Sunday {
		weekday = 7
	}
	daysBack := int(weekday) - int(time.Monday)
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-daysBack, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)

	spend := &models.BudgetSpend{FetchedAt: now}

	// Join with providers + model_pricing to recalculate cost for records stored with $0.
	// CASE: use stored cost if >0, otherwise compute from tokens × pricing.
	spendSQL := `SELECT COALESCE(SUM(
		CASE WHEN u.estimated_cost_usd > 0 THEN u.estimated_cost_usd
		ELSE (u.input_tokens * COALESCE(p.input_per_million, 0)
			+ u.output_tokens * COALESCE(p.output_per_million, 0)
			+ u.cached_tokens * COALESCE(p.cached_per_million, 0)) / 1000000.0
		END
	), 0)
	FROM model_usage u
	LEFT JOIN providers prov ON u.provider = prov.name
	LEFT JOIN model_pricing p ON u.model = p.model AND prov.provider_type = p.provider_type
	WHERE u.agent_id = ? AND u.timestamp >= ?`

	// Daily spend
	dailyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(dailyQ, agentID, dayStart).Scan(&spend.DailyUSD); err != nil {
		return nil, fmt.Errorf("query daily spend: %w", err)
	}

	// Weekly spend (Monday–Sunday)
	weeklyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(weeklyQ, agentID, weekStart).Scan(&spend.WeeklyUSD); err != nil {
		return nil, fmt.Errorf("query weekly spend: %w", err)
	}

	// Monthly spend
	monthlyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(monthlyQ, agentID, monthStart).Scan(&spend.MonthlyUSD); err != nil {
		return nil, fmt.Errorf("query monthly spend: %w", err)
	}

	return spend, nil
}

// TeamSpend returns the total model spend for a team across daily/weekly/monthly windows.
// Uses the same cost calculation as AgentSpend but aggregates by team_id.
func (g *GatewayDB) TeamSpend(teamID string) (*models.BudgetSpend, error) {
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	weekday := now.Weekday()
	if weekday == time.Sunday {
		weekday = 7
	}
	daysBack := int(weekday) - int(time.Monday)
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-daysBack, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)

	spend := &models.BudgetSpend{FetchedAt: now}

	spendSQL := `SELECT COALESCE(SUM(
		CASE WHEN u.estimated_cost_usd > 0 THEN u.estimated_cost_usd
		ELSE (u.input_tokens * COALESCE(p.input_per_million, 0)
			+ u.output_tokens * COALESCE(p.output_per_million, 0)
			+ u.cached_tokens * COALESCE(p.cached_per_million, 0)) / 1000000.0
		END
	), 0)
	FROM model_usage u
	LEFT JOIN providers prov ON u.provider = prov.name
	LEFT JOIN model_pricing p ON u.model = p.model AND prov.provider_type = p.provider_type
	WHERE u.team_id = ? AND u.timestamp >= ?`

	dailyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(dailyQ, teamID, dayStart).Scan(&spend.DailyUSD); err != nil {
		return nil, fmt.Errorf("query team daily spend: %w", err)
	}
	weeklyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(weeklyQ, teamID, weekStart).Scan(&spend.WeeklyUSD); err != nil {
		return nil, fmt.Errorf("query team weekly spend: %w", err)
	}
	monthlyQ := RebindQuery(g.db, spendSQL)
	if err := g.db.QueryRow(monthlyQ, teamID, monthStart).Scan(&spend.MonthlyUSD); err != nil {
		return nil, fmt.Errorf("query team monthly spend: %w", err)
	}

	return spend, nil
}
