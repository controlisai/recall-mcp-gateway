package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// validProviderName rejects path traversal, injection, and control characters.
var validProviderName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_\-\.]{0,62}$`)

// providerRequest wraps ProviderConfig to capture api_key from JSON requests.
// ProviderConfig uses json:"-" on APIKey to prevent leaking in responses,
// but we need to read it from create/update request bodies.
type providerRequest struct {
	models.ProviderConfig
	APIKeyField string `json:"api_key"`
}

// ModelConfigStore manages global model proxy configuration.
type ModelConfigStore interface {
	LoadModelConfig() (map[string]string, error)
	SetModelConfig(key, value string) error
}

// ProviderHandlerDeps holds dependencies for provider admin handlers.
type ProviderHandlerDeps struct {
	Store          models.ProviderStore
	Registry       *models.Registry
	Cost           *models.CostCalculator
	Usage          UsageStore
	Auditor        AuditStoreReader // optional: fallback for model usage from audit entries
	Pricing        models.PricingStore
	Aliases        AliasStore
	ModelConfig    ModelConfigStore             // optional: global model config
	CircuitManager *models.ProviderCircuitManager // optional: provider circuit breakers
	BudgetChecker  *models.BudgetChecker          // optional: budget spend queries
	AgentProvider  AgentProvider                   // optional: agent configs for budget status
	AgentUpdater    func(agentIDs []string, defaultModel string) int  // optional: bulk update agent default models
	CredentialStore CredentialStore                                   // optional: multi-key credential management
	CredentialPool  *models.CredentialPool                            // optional: runtime credential pool
}

// CredentialStore manages provider credentials in the database.
type CredentialStore interface {
	LoadCredentialsForProvider(providerName string) ([]models.ProviderCredential, error)
	SaveCredential(c *models.ProviderCredential) error
	DeleteCredential(id string) error
}

// AliasStore manages model aliases in the database.
type AliasStore interface {
	LoadAliases() ([]models.ModelAlias, error)
	SaveAlias(a *models.ModelAlias) error
	DeleteAlias(alias string) error
}

// AuditStoreReader provides read access to audit entries for fallback usage summaries.
type AuditStoreReader interface {
	Search(filter audit.SearchFilter) []audit.Entry
}

// UsageStore provides model usage queries.
type UsageStore interface {
	QueryModelUsage(agentID, model, provider, from string, limit int) ([]models.ModelUsageRecord, error)
	ModelUsageSummary(from string) (*models.UsageSummary, error)
	ModelUsageSummaryFiltered(filter models.UsageFilter) (*models.UsageSummary, error)
	ModelUsageTrend(from string, provider string) ([]models.UsageTrendPoint, error)
	ModelUsageErrorBreakdown(provider string, from string) (map[string]int64, error)
}

// ProviderHandlers provides HTTP handlers for provider management.
type ProviderHandlers struct {
	deps ProviderHandlerDeps
}

// NewProviderHandlers creates provider management handlers.
func NewProviderHandlers(deps ProviderHandlerDeps) *ProviderHandlers {
	return &ProviderHandlers{deps: deps}
}

// RegisterRoutes mounts provider management routes on the mux.
func (h *ProviderHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/providers", h.handleProviders)
	mux.HandleFunc("/admin/v1/providers/", h.handleProviderByName)
	mux.HandleFunc("/admin/v1/models/pricing", h.handlePricing)
	mux.HandleFunc("/admin/v1/models/aliases", h.handleAliases)
	mux.HandleFunc("/admin/v1/models/aliases/", h.handleAliasByName)
	mux.HandleFunc("/admin/v1/models/usage", h.handleUsage)
	mux.HandleFunc("/admin/v1/models/usage/summary", h.handleUsageSummary)
	mux.HandleFunc("/admin/v1/models/usage/trend", h.handleUsageTrend)
	mux.HandleFunc("/admin/v1/models/usage/errors", h.handleModelErrorBreakdown)
	mux.HandleFunc("/admin/v1/models/config", h.handleModelConfig)
	mux.HandleFunc("/admin/v1/models/budget/status", h.handleBudgetStatus)
	mux.HandleFunc("/admin/v1/models/routing", h.handleRouting)
	mux.HandleFunc("/admin/v1/models/routing/bulk", h.handleRoutingBulk)
	mux.HandleFunc("/admin/v1/providers/credentials/", h.handleProviderCredentials)
}

func (h *ProviderHandlers) handleProviders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		h.listProviders(w, r)
	case http.MethodPost:
		h.addProvider(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) listProviders(w http.ResponseWriter, _ *http.Request) {
	providers := h.deps.Registry.Providers()
	// Redact credentials — also check credential pool for providers using pool-only keys
	for i := range providers {
		providers[i].APIKey = ""
		if providers[i].CredentialHash != "" {
			providers[i].CredentialHash = "configured"
		} else if h.deps.CredentialPool != nil && h.deps.CredentialPool.HasCredentials(providers[i].Name) {
			providers[i].CredentialHash = "configured"
		}
	}
	resp := map[string]any{
		"providers": providers,
	}
	if h.deps.CircuitManager != nil {
		resp["circuit_states"] = h.deps.CircuitManager.States()
	}
	json.NewEncoder(w).Encode(resp)
}

func (h *ProviderHandlers) addProvider(w http.ResponseWriter, r *http.Request) {
	var req providerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	cfg := req.ProviderConfig
	cfg.APIKey = req.APIKeyField

	if cfg.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "name is required"})
		return
	}
	if !validProviderName.MatchString(cfg.Name) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid provider name: must be alphanumeric with hyphens/underscores/dots, 1-63 chars"})
		return
	}
	if !models.ValidProviderTypes[cfg.Type] {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid provider type"})
		return
	}

	// Store the API key to create a credential entry, but don't persist it on the provider config
	apiKey := cfg.APIKey
	cfg.APIKey = ""
	cfg.CredentialHash = ""
	cfg.UpdatedAt = time.Now().UTC()

	if err := h.deps.Store.SaveProvider(&cfg); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to save provider"})
		return
	}

	// Auto-create a credential entry from the provided API key
	if apiKey != "" && h.deps.CredentialStore != nil {
		cred := &models.ProviderCredential{
			ID:           fmt.Sprintf("%s-%d", cfg.Name, time.Now().UnixNano()),
			ProviderName: cfg.Name,
			Label:        "default",
			APIKey:       apiKey,
			Weight:       1,
			Enabled:      true,
		}
		if err := h.deps.CredentialStore.SaveCredential(cred); err != nil {
			slog.Error("failed to auto-create credential for new provider", "provider", cfg.Name, "error", err)
			// Non-fatal: provider is created, credential can be added manually
		} else {
			h.reloadCredentials(cfg.Name)
			// Update provider to reflect that credentials exist
			cfg.CredentialHash = "configured"
			_ = h.deps.Store.SaveProvider(&cfg)
		}
	}

	h.reloadProviders()

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(cfg)
}

func (h *ProviderHandlers) handleProviderByName(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Extract name from path: /admin/v1/providers/{name} or /admin/v1/providers/{name}/test
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/providers/")
	if path == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "provider name required"})
		return
	}

	// Check for /test suffix
	if strings.HasSuffix(path, "/test") {
		name := strings.TrimSuffix(path, "/test")
		h.testProvider(w, r, name)
		return
	}

	// Check for /discover suffix
	if strings.HasSuffix(path, "/discover") {
		name := strings.TrimSuffix(path, "/discover")
		h.discoverModels(w, r, name)
		return
	}

	name := path

	switch r.Method {
	case http.MethodPut:
		h.updateProvider(w, r, name)
	case http.MethodDelete:
		h.deleteProvider(w, r, name)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) updateProvider(w http.ResponseWriter, r *http.Request, name string) {
	// Parse the raw JSON to detect which fields were explicitly sent
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to read body"})
		return
	}
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawFields); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	// Load existing provider config as base
	existing := h.deps.Registry.FindProvider(name)
	if existing == nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "provider not found"})
		return
	}
	merged := *existing // copy

	// Apply only fields present in the request
	var req providerRequest
	json.Unmarshal(body, &req)

	if _, ok := rawFields["type"]; ok {
		merged.Type = req.Type
	}
	if _, ok := rawFields["base_url"]; ok {
		merged.BaseURL = req.BaseURL
	}
	if _, ok := rawFields["allowed_models"]; ok {
		merged.AllowedModels = req.AllowedModels
	}
	if _, ok := rawFields["is_default"]; ok {
		merged.IsDefault = req.IsDefault
	}
	if _, ok := rawFields["priority"]; ok {
		merged.Priority = req.Priority
	}
	if _, ok := rawFields["enabled"]; ok {
		merged.Enabled = req.Enabled
	}
	if _, ok := rawFields["timeout_ms"]; ok {
		merged.TimeoutMs = req.TimeoutMs
	}
	if _, ok := rawFields["max_retries"]; ok {
		merged.MaxRetries = req.MaxRetries
	}
	if _, ok := rawFields["config"]; ok {
		merged.Config = req.Config
	}
	if _, ok := rawFields["model_mappings"]; ok {
		merged.ModelMappings = req.ModelMappings
	}
	if _, ok := rawFields["request_overrides"]; ok {
		merged.RequestOverrides = req.RequestOverrides
	}
	if req.APIKeyField != "" {
		merged.APIKey = req.APIKeyField
		merged.CredentialHash = "configured"
	}

	merged.Name = name
	merged.UpdatedAt = time.Now().UTC()

	if err := h.deps.Store.SaveProvider(&merged); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to update provider"})
		return
	}

	h.reloadProviders()

	merged.APIKey = ""
	json.NewEncoder(w).Encode(merged)
}

func (h *ProviderHandlers) deleteProvider(w http.ResponseWriter, _ *http.Request, name string) {
	if err := h.deps.Store.DeleteProvider(name); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to delete provider"})
		return
	}

	h.reloadProviders()

	json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "name": name})
}

func (h *ProviderHandlers) testProvider(w http.ResponseWriter, _ *http.Request, name string) {
	providers := h.deps.Registry.Providers()
	for _, p := range providers {
		if p.Name == name {
			json.NewEncoder(w).Encode(map[string]any{
				"name":    name,
				"status":  "reachable",
				"type":    p.Type,
				"enabled": p.Enabled,
			})
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(map[string]string{"error": "provider not found"})
}

func (h *ProviderHandlers) handlePricing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		pricing, err := h.deps.Pricing.LoadModelPricing()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to load pricing"})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"pricing": pricing})

	case http.MethodPut:
		var entries []models.ModelPricing
		if err := json.NewDecoder(r.Body).Decode(&entries); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		for i := range entries {
			entries[i].Source = "custom"
			entries[i].UpdatedAt = time.Now().UTC()
			if err := h.deps.Pricing.SaveModelPricing(&entries[i]); err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "failed to save pricing"})
				return
			}
		}
		// Reload cost calculator
		allPricing, _ := h.deps.Pricing.LoadModelPricing()
		h.deps.Cost.LoadPricing(allPricing)
		json.NewEncoder(w).Encode(map[string]string{"status": "updated"})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) handleUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	q := r.URL.Query()
	agentID := q.Get("agent")
	model := q.Get("model")
	provider := q.Get("provider")
	from := q.Get("from")
	limit := 100

	records, err := h.deps.Usage.QueryModelUsage(agentID, model, provider, from, limit)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query usage"})
		return
	}
	if records == nil {
		records = []models.ModelUsageRecord{}
	}
	json.NewEncoder(w).Encode(map[string]any{"usage": records})
}

func (h *ProviderHandlers) handleUsageSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	q := r.URL.Query()
	from := q.Get("from")
	if from == "" {
		from = time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	}

	filter := models.UsageFilter{
		From:        from,
		AgentID:     q.Get("agent"),
		Provider:    q.Get("provider"),
		BillingMode: q.Get("billing_mode"),
	}

	summary, err := h.deps.Usage.ModelUsageSummaryFiltered(filter)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query summary"})
		return
	}

	// Migration safety net: if model_usage table is empty (data recorded before Anthropic handler
	// fix that added RecordModelUsage), fall back to building summary from audit entries.
	// New deployments will always have model_usage populated for all providers.
	if summary.TotalCalls == 0 && h.deps.Auditor != nil {
		fromTime, _ := time.Parse(time.RFC3339, from)
		entries := h.deps.Auditor.Search(audit.SearchFilter{From: fromTime, Limit: 5000})
		fallback := &models.UsageSummary{
			ByAgent:  make(map[string]*models.AgentUsageSummary),
			ByModel:  make(map[string]*models.ModelUsageSummary),
			ByProvider: make(map[string]*models.ProviderUsageSummary),
			ByStatus: make(map[string]int),
		}
		var totalLatency int64
		for _, e := range entries {
			if e.CallType != "model" {
				continue
			}
			if filter.Provider != "" && e.Provider != filter.Provider {
				continue
			}
			if filter.AgentID != "" && e.AgentID != filter.AgentID {
				continue
			}
			fallback.TotalCalls++
			fallback.TotalInputTokens += int64(e.InputTokens)
			fallback.TotalOutputTokens += int64(e.OutputTokens)
			if e.CachedTokens != nil {
				fallback.TotalCachedTokens += int64(*e.CachedTokens)
			}
			fallback.TotalCostUSD += e.Cost
			totalLatency += e.LatencyMs
			if e.IsError {
				fallback.TotalErrors++
			}
			status := "success"
			if e.IsError {
				status = "error"
			} else if e.Decision == "block" {
				status = "blocked"
			} else if e.Decision == "rate_limited" {
				status = "rate_limited"
			}
			fallback.ByStatus[status]++

			if _, ok := fallback.ByAgent[e.AgentID]; !ok {
				fallback.ByAgent[e.AgentID] = &models.AgentUsageSummary{}
			}
			a := fallback.ByAgent[e.AgentID]
			a.Calls++
			a.InputTokens += int64(e.InputTokens)
			a.OutputTokens += int64(e.OutputTokens)
			a.CostUSD += e.Cost
			if e.IsError { a.Errors++ }

			if e.Model != "" {
				if _, ok := fallback.ByModel[e.Model]; !ok {
					fallback.ByModel[e.Model] = &models.ModelUsageSummary{}
				}
				m := fallback.ByModel[e.Model]
				m.Calls++
				m.InputTokens += int64(e.InputTokens)
				m.OutputTokens += int64(e.OutputTokens)
				m.CostUSD += e.Cost
				if e.IsError { m.Errors++ }
			}

			if e.Provider != "" {
				if _, ok := fallback.ByProvider[e.Provider]; !ok {
					fallback.ByProvider[e.Provider] = &models.ProviderUsageSummary{}
				}
				pr := fallback.ByProvider[e.Provider]
				pr.Calls++
				pr.InputTokens += int64(e.InputTokens)
				pr.OutputTokens += int64(e.OutputTokens)
				pr.CostUSD += e.Cost
			}
		}
		if fallback.TotalCalls > 0 {
			fallback.AvgLatencyMs = float64(totalLatency) / float64(fallback.TotalCalls)
			summary = fallback
		}
	}

	json.NewEncoder(w).Encode(summary)
}

func (h *ProviderHandlers) handleUsageTrend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	period := r.URL.Query().Get("period")
	if period == "" {
		period = "7d"
	}

	// Parse period to determine start date
	days := 7
	switch period {
	case "24h", "1d":
		days = 1
	case "7d":
		days = 7
	case "30d":
		days = 30
	}
	from := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)

	provider := r.URL.Query().Get("provider")
	trend, err := h.deps.Usage.ModelUsageTrend(from, provider)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query trend"})
		return
	}
	if trend == nil {
		trend = []models.UsageTrendPoint{}
	}

	// Migration safety net: build trend from audit when model_usage has no data.
	if len(trend) == 0 && h.deps.Auditor != nil {
		fromTime, _ := time.Parse(time.RFC3339, from)
		entries := h.deps.Auditor.Search(audit.SearchFilter{From: fromTime, Limit: 5000})
		dayMap := map[string]*models.UsageTrendPoint{}
		for _, e := range entries {
			if e.CallType != "model" {
				continue
			}
			if provider != "" && e.Provider != provider {
				continue
			}
			day := e.Timestamp.UTC().Format("2006-01-02")
			p := dayMap[day]
			if p == nil {
				p = &models.UsageTrendPoint{Date: day}
				dayMap[day] = p
			}
			p.Calls++
			p.InputTokens += int64(e.InputTokens)
			p.OutputTokens += int64(e.OutputTokens)
			p.CostUSD += e.Cost
		}
		trend = make([]models.UsageTrendPoint, 0, len(dayMap))
		for _, p := range dayMap {
			trend = append(trend, *p)
		}
		// Sort by date
		for i := 0; i < len(trend); i++ {
			for j := i + 1; j < len(trend); j++ {
				if trend[j].Date < trend[i].Date {
					trend[i], trend[j] = trend[j], trend[i]
				}
			}
		}
	}

	json.NewEncoder(w).Encode(map[string]any{"trend": trend, "period": period})
}

// GET /admin/v1/models/usage/errors?provider=X&from=T — model error counts by category.
func (h *ProviderHandlers) handleModelErrorBreakdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	provider := q.Get("provider")
	from := q.Get("from")
	if from == "" {
		from = time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	}
	categories, err := h.deps.Usage.ModelUsageErrorBreakdown(provider, from)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query error breakdown"})
		return
	}

	// Migration safety net: check audit entries if model_usage has no error data.
	total := int64(0)
	for _, v := range categories {
		total += v
	}
	if total == 0 && h.deps.Auditor != nil {
		fromTime, _ := time.Parse(time.RFC3339, from)
		entries := h.deps.Auditor.Search(audit.SearchFilter{From: fromTime, Limit: 5000})
		for _, e := range entries {
			if e.CallType != "model" || !e.IsError {
				continue
			}
			if provider != "" && e.Provider != provider {
				continue
			}
			cat := e.ErrorCategory
			if cat == "" {
				cat = "provider_error"
			}
			categories[cat]++
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"categories": categories})
}

func (h *ProviderHandlers) handleAliases(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if h.deps.Aliases == nil {
		json.NewEncoder(w).Encode(map[string]any{"aliases": []any{}})
		return
	}

	switch r.Method {
	case http.MethodGet:
		aliases, err := h.deps.Aliases.LoadAliases()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to load aliases"})
			return
		}
		if aliases == nil {
			aliases = []models.ModelAlias{}
		}
		json.NewEncoder(w).Encode(map[string]any{"aliases": aliases})

	case http.MethodPost:
		var alias models.ModelAlias
		if err := json.NewDecoder(r.Body).Decode(&alias); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		if alias.Alias == "" || alias.Provider == "" || alias.Model == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "alias, provider, and model are required"})
			return
		}
		alias.UpdatedAt = time.Now().UTC()
		if err := h.deps.Aliases.SaveAlias(&alias); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to save alias"})
			return
		}
		h.reloadAliases()
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(alias)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) handleAliasByName(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	alias := strings.TrimPrefix(r.URL.Path, "/admin/v1/models/aliases/")
	if alias == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "alias name required"})
		return
	}

	switch r.Method {
	case http.MethodPut:
		var update models.ModelAlias
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		update.Alias = alias
		update.UpdatedAt = time.Now().UTC()
		if err := h.deps.Aliases.SaveAlias(&update); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to update alias"})
			return
		}
		h.reloadAliases()
		json.NewEncoder(w).Encode(update)

	case http.MethodDelete:
		if err := h.deps.Aliases.DeleteAlias(alias); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to delete alias"})
			return
		}
		h.reloadAliases()
		json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "alias": alias})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) reloadAliases() {
	if h.deps.Aliases == nil {
		return
	}
	aliases, err := h.deps.Aliases.LoadAliases()
	if err != nil {
		slog.Error("failed to reload aliases", "error", err)
		return
	}
	h.deps.Registry.LoadAliases(aliases)
}

// reloadProviders reloads provider configs from DB into the registry.
func (h *ProviderHandlers) reloadProviders() {
	providers, err := h.deps.Store.LoadProviders()
	if err != nil {
		slog.Error("failed to reload providers", "error", err)
		return
	}
	h.deps.Registry.LoadProviders(providers)
}

// handleModelConfig handles GET/PUT /admin/v1/models/config.
func (h *ProviderHandlers) handleModelConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if h.deps.ModelConfig == nil {
		w.WriteHeader(http.StatusNotImplemented)
		json.NewEncoder(w).Encode(map[string]string{"error": "model config not available"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		cfg, err := h.deps.ModelConfig.LoadModelConfig()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to load config"})
			return
		}
		json.NewEncoder(w).Encode(cfg)

	case http.MethodPut:
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		for k, v := range body {
			if err := h.deps.ModelConfig.SetModelConfig(k, v); err != nil {
				slog.Error("failed to set model config", "key", k, "error", err)
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "failed to save config"})
				return
			}
			// Validate known keys
			switch k {
			case "auto_registration":
				if v != "true" && v != "false" {
					w.WriteHeader(http.StatusBadRequest)
					json.NewEncoder(w).Encode(map[string]string{"error": "auto_registration must be 'true' or 'false'"})
					return
				}
			case "default_model_access":
				if v != "unrestricted" && v != "restricted" {
					w.WriteHeader(http.StatusBadRequest)
					json.NewEncoder(w).Encode(map[string]string{"error": "default_model_access must be 'unrestricted' or 'restricted'"})
					return
				}
			}

			// Apply runtime changes immediately
			switch k {
			case "selection_strategy":
				h.deps.Registry.SetSelectionStrategy(models.SelectionStrategy(v))
			case "inference_fallback":
				h.deps.Registry.SetInferenceFallback(v != "false")
			}
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// handleBudgetStatus handles GET /admin/v1/models/budget/status?agent=X.
func (h *ProviderHandlers) handleBudgetStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	agentID := r.URL.Query().Get("agent")
	if agentID == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "agent parameter required"})
		return
	}

	if h.deps.BudgetChecker == nil {
		json.NewEncoder(w).Encode(map[string]any{
			"agent": agentID, "daily_spend": 0, "monthly_spend": 0,
			"daily_limit": 0, "monthly_limit": 0,
		})
		return
	}

	spend, err := h.deps.BudgetChecker.GetSpend(agentID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query spend"})
		return
	}

	resp := map[string]any{
		"agent":         agentID,
		"daily_spend":   spend.DailyUSD,
		"weekly_spend":  spend.WeeklyUSD,
		"monthly_spend": spend.MonthlyUSD,
	}

	// Look up budget limits from agent config
	if h.deps.AgentProvider != nil {
		for _, a := range h.deps.AgentProvider() {
			if a.ID == agentID && a.Budget != nil {
				resp["daily_limit"] = a.Budget.DailyUSD
				resp["weekly_limit"] = a.Budget.WeeklyUSD
				resp["monthly_limit"] = a.Budget.MonthlyUSD
				resp["action"] = a.Budget.Action
				if a.Budget.DailyUSD > 0 {
					resp["daily_pct"] = spend.DailyUSD / a.Budget.DailyUSD * 100
				}
				if a.Budget.WeeklyUSD > 0 {
					resp["weekly_pct"] = spend.WeeklyUSD / a.Budget.WeeklyUSD * 100
				}
				if a.Budget.MonthlyUSD > 0 {
					resp["monthly_pct"] = spend.MonthlyUSD / a.Budget.MonthlyUSD * 100
				}
				break
			}
		}
	}

	json.NewEncoder(w).Encode(resp)
}

// handleRouting handles GET /admin/v1/models/routing — agent→model mapping.
func (h *ProviderHandlers) handleRouting(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if h.deps.AgentProvider == nil {
		json.NewEncoder(w).Encode(map[string]any{"routing": []any{}, "count": 0})
		return
	}

	type routeEntry struct {
		AgentID      string `json:"agent_id"`
		DefaultModel string `json:"default_model"`
		Archetype    string `json:"archetype,omitempty"`
	}
	var routes []routeEntry
	for _, a := range h.deps.AgentProvider() {
		if a.ID == "system" || a.ID == "unauthorized" || a.ID == "anonymous" {
			continue
		}
		routes = append(routes, routeEntry{
			AgentID:      a.ID,
			DefaultModel: a.DefaultModel,
			Archetype:    a.Archetype,
		})
	}
	json.NewEncoder(w).Encode(map[string]any{"routing": routes, "count": len(routes)})
}

// handleRoutingBulk handles PUT /admin/v1/models/routing/bulk — bulk assign default model.
func (h *ProviderHandlers) handleRoutingBulk(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		DefaultModel string   `json:"default_model"`
		AgentIDs     []string `json:"agent_ids"` // empty = all agents
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
		return
	}
	if body.DefaultModel == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "default_model is required"})
		return
	}

	if h.deps.AgentUpdater == nil {
		w.WriteHeader(http.StatusNotImplemented)
		json.NewEncoder(w).Encode(map[string]string{"error": "agent updater not available"})
		return
	}

	updated := h.deps.AgentUpdater(body.AgentIDs, body.DefaultModel)
	json.NewEncoder(w).Encode(map[string]any{"status": "ok", "updated": updated})
}

// handleProviderCredentials handles GET/POST/DELETE /admin/v1/providers/credentials/{providerName}[/{credID}].
func (h *ProviderHandlers) handleProviderCredentials(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if h.deps.CredentialStore == nil {
		w.WriteHeader(http.StatusNotImplemented)
		json.NewEncoder(w).Encode(map[string]string{"error": "credential management not available"})
		return
	}

	// Parse path: /admin/v1/providers/credentials/{providerName}[/{credID}]
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/providers/credentials/")
	parts := strings.SplitN(path, "/", 2)
	providerName := parts[0]
	credID := ""
	if len(parts) > 1 {
		credID = parts[1]
	}

	if providerName == "" || !validProviderName.MatchString(providerName) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid provider name"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		// Return credentials for provider (redacted)
		if h.deps.CredentialPool != nil {
			creds := h.deps.CredentialPool.CredentialsForProvider(providerName)
			callCounts := h.deps.CredentialPool.CallCounts()
			type credResp struct {
				models.ProviderCredential
				CallCount int64 `json:"call_count"`
			}
			resp := make([]credResp, len(creds))
			for i, c := range creds {
				resp[i] = credResp{ProviderCredential: c, CallCount: callCounts[c.ID]}
			}
			json.NewEncoder(w).Encode(map[string]any{"credentials": resp, "count": len(resp)})
		} else {
			creds, err := h.deps.CredentialStore.LoadCredentialsForProvider(providerName)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(map[string]string{"error": "failed to load credentials"})
				return
			}
			for i := range creds {
				creds[i].APIKey = ""
			}
			json.NewEncoder(w).Encode(map[string]any{"credentials": creds, "count": len(creds)})
		}

	case http.MethodPost:
		var body struct {
			Label  string `json:"label"`
			APIKey string `json:"api_key"`
			Weight int    `json:"weight"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		if body.APIKey == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "api_key required"})
			return
		}
		if body.Weight <= 0 {
			body.Weight = 1
		}

		cred := &models.ProviderCredential{
			ID:           fmt.Sprintf("%s-%d", providerName, time.Now().UnixNano()),
			ProviderName: providerName,
			Label:        body.Label,
			APIKey:       body.APIKey,
			Weight:       body.Weight,
			Enabled:      true,
		}
		if err := h.deps.CredentialStore.SaveCredential(cred); err != nil {
			slog.Error("failed to save credential", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to save"})
			return
		}

		// Reload into pool
		h.reloadCredentials(providerName)

		cred.APIKey = ""
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(cred)

	case http.MethodDelete:
		if credID == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "credential ID required"})
			return
		}
		if err := h.deps.CredentialStore.DeleteCredential(credID); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": "failed to delete"})
			return
		}
		h.reloadCredentials(providerName)
		json.NewEncoder(w).Encode(map[string]string{"status": "deleted", "id": credID})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *ProviderHandlers) reloadCredentials(providerName string) {
	if h.deps.CredentialStore == nil || h.deps.CredentialPool == nil {
		return
	}
	creds, err := h.deps.CredentialStore.LoadCredentialsForProvider(providerName)
	if err != nil {
		slog.Error("failed to reload credentials", "provider", providerName, "error", err)
		return
	}
	h.deps.CredentialPool.LoadCredentials(providerName, creds)
}

// discoverModels probes the provider API for available models.
// For providers that support live discovery (OpenAI, Ollama), calls the API.
// For others (Anthropic, Azure, Bedrock), returns a known models list.
func (h *ProviderHandlers) discoverModels(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	providers := h.deps.Registry.Providers()
	var provider *models.ProviderConfig
	for i := range providers {
		if providers[i].Name == name {
			provider = &providers[i]
			break
		}
	}
	if provider == nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "provider not found"})
		return
	}

	// Try live discovery first via adapter
	adapter := h.deps.Registry.GetAdapter(name)
	if discoverer, ok := adapter.(models.ModelDiscoverer); ok && adapter != nil {
		ctx := r.Context()
		// Inject credential from pool so the adapter can authenticate
		if h.deps.CredentialPool != nil && h.deps.CredentialPool.HasCredentials(name) {
			_, apiKey := h.deps.CredentialPool.SelectCredential(name)
			if apiKey != "" {
				ctx = context.WithValue(ctx, models.CredentialOverrideKey, apiKey)
			}
		}
		discovered, err := discoverer.DiscoverModels(ctx)
		if err != nil {
			slog.Warn("model discovery failed, falling back to known list", "provider", name, "error", err)
		} else {
			json.NewEncoder(w).Encode(map[string]any{
				"provider": name,
				"source":   "live",
				"models":   discovered,
				"count":    len(discovered),
			})
			return
		}
	}

	// Fall back to known models for the provider type
	known := models.KnownModelsForType(provider.Type)
	json.NewEncoder(w).Encode(map[string]any{
		"provider": name,
		"source":   "known",
		"models":   known,
		"count":    len(known),
	})
}
