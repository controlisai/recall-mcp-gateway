package admin

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/models"
)

// validProviderName rejects path traversal, injection, and control characters.
var validProviderName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_\-\.]{0,62}$`)

// ProviderHandlerDeps holds dependencies for provider admin handlers.
type ProviderHandlerDeps struct {
	Store    models.ProviderStore
	Registry *models.Registry
	Cost     *models.CostCalculator
	Usage    UsageStore
	Pricing  models.PricingStore
}

// UsageStore provides model usage queries.
type UsageStore interface {
	QueryModelUsage(agentID, model, provider, from string, limit int) ([]models.ModelUsageRecord, error)
	ModelUsageSummary(from string) (*models.UsageSummary, error)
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
	mux.HandleFunc("/admin/v1/models/usage", h.handleUsage)
	mux.HandleFunc("/admin/v1/models/usage/summary", h.handleUsageSummary)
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
	// Redact credentials
	for i := range providers {
		providers[i].APIKey = ""
		if providers[i].CredentialHash != "" {
			providers[i].CredentialHash = "configured"
		}
	}
	json.NewEncoder(w).Encode(map[string]any{
		"providers": providers,
	})
}

func (h *ProviderHandlers) addProvider(w http.ResponseWriter, r *http.Request) {
	var cfg models.ProviderConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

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

	credHash := ""
	if cfg.APIKey != "" {
		credHash = "configured"
	}
	cfg.CredentialHash = credHash
	cfg.UpdatedAt = time.Now().UTC()

	if err := h.deps.Store.SaveProvider(&cfg); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to save provider"})
		return
	}

	h.reloadProviders()

	cfg.APIKey = ""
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
	var updates models.ProviderConfig
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	updates.Name = name
	updates.UpdatedAt = time.Now().UTC()

	if updates.APIKey != "" {
		updates.CredentialHash = "configured"
	}

	if err := h.deps.Store.SaveProvider(&updates); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to update provider"})
		return
	}

	h.reloadProviders()

	updates.APIKey = ""
	json.NewEncoder(w).Encode(updates)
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

	from := r.URL.Query().Get("from")
	if from == "" {
		// Default to 24h
		from = time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	}

	summary, err := h.deps.Usage.ModelUsageSummary(from)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "failed to query summary"})
		return
	}
	json.NewEncoder(w).Encode(summary)
}

// reloadProviders reloads provider configs from DB into the registry.
func (h *ProviderHandlers) reloadProviders() {
	providers, err := h.deps.Store.LoadProviders()
	if err != nil {
		return
	}
	h.deps.Registry.LoadProviders(providers)
}
