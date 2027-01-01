package admin

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/detect"
	"github.com/controlisai/recall-mcp-gateway/internal/store"
)

// ToolOverrideHandlers serves tool attribute override endpoints.
type ToolOverrideHandlers struct {
	db       *store.GatewayDB
	profiler *detect.Profiler
}

// NewToolOverrideHandlers creates tool override handlers.
func NewToolOverrideHandlers(db *store.GatewayDB, profiler *detect.Profiler) *ToolOverrideHandlers {
	return &ToolOverrideHandlers{db: db, profiler: profiler}
}

// RegisterRoutes mounts tool override routes.
func (h *ToolOverrideHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/tools/override", h.handleOverride)
	mux.HandleFunc("/admin/v1/tools/override/get", h.handleGet)
}

type overrideRequest struct {
	Server               string `json:"server"`
	Tool                 string `json:"tool"`
	RiskTier             string `json:"riskTier,omitempty"`
	BlastRadius          string `json:"blastRadius,omitempty"`
	Reversible           string `json:"reversible,omitempty"` // "true", "false", or ""
	DataSensitivity      string `json:"dataSensitivity,omitempty"`
	AuthorityRequirement string `json:"authorityRequirement,omitempty"`
}

func (h *ToolOverrideHandlers) handleOverride(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	var req overrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "invalid request body"})
		return
	}

	if req.Tool == "" || req.Server == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "tool and server fields are required"})
		return
	}

	// Validate attribute values
	validRiskTier := map[string]bool{"": true, "LOW": true, "SENSITIVE": true, "DESTRUCTIVE": true}
	validBlastRadius := map[string]bool{"": true, "LOW": true, "MEDIUM": true, "HIGH": true, "CRITICAL": true}
	validReversible := map[string]bool{"": true, "true": true, "false": true}
	validDataSens := map[string]bool{"": true, "MINIMAL": true, "PII": true, "PHI": true}
	validAuthReq := map[string]bool{"": true, "NONE": true, "CONDITIONAL": true, "ALWAYS": true}

	if !validRiskTier[req.RiskTier] || !validBlastRadius[req.BlastRadius] ||
		!validReversible[req.Reversible] || !validDataSens[req.DataSensitivity] ||
		!validAuthReq[req.AuthorityRequirement] {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "invalid attribute value"})
		return
	}

	// Persist to DB
	dbOverride := &store.ToolOverride{
		Server:               req.Server,
		Tool:                 req.Tool,
		RiskTier:             req.RiskTier,
		BlastRadius:          req.BlastRadius,
		Reversible:           req.Reversible,
		DataSensitivity:      req.DataSensitivity,
		AuthorityRequirement: req.AuthorityRequirement,
	}
	if err := h.db.SaveToolOverride(dbOverride); err != nil {
		slog.Error("tool override save failed", "tool", req.Tool, "server", req.Server, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"status": "error", "message": "save failed"})
		return
	}

	// Apply to in-memory profiler
	if h.profiler != nil {
		h.profiler.ApplyOverride(req.Tool, detect.ToolAttributeOverride{
			RiskTier:             req.RiskTier,
			BlastRadius:          req.BlastRadius,
			Reversible:           req.Reversible,
			DataSensitivity:      req.DataSensitivity,
			AuthorityRequirement: req.AuthorityRequirement,
		})
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "success", "message": "override saved"})
}

func (h *ToolOverrideHandlers) handleGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	tool := r.URL.Query().Get("tool")
	server := r.URL.Query().Get("server")

	if tool == "" || server == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "tool and server query params required"})
		return
	}

	override, err := h.db.GetToolOverride(server, tool)
	if err != nil {
		slog.Error("tool override lookup failed", "tool", tool, "server", server, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "lookup failed"})
		return
	}

	if override != nil {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(override)
	} else {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{"server": server, "tool": tool})
	}
}

// LoadPersistedOverrides loads all saved overrides from DB and applies them to the profiler.
func (h *ToolOverrideHandlers) LoadPersistedOverrides() {
	if h.profiler == nil || h.db == nil {
		return
	}
	overrides, err := h.db.ListToolOverrides()
	if err != nil {
		return
	}
	for _, o := range overrides {
		h.profiler.ApplyOverride(o.Tool, detect.ToolAttributeOverride{
			RiskTier:             o.RiskTier,
			BlastRadius:          o.BlastRadius,
			Reversible:           o.Reversible,
			DataSensitivity:      o.DataSensitivity,
			AuthorityRequirement: o.AuthorityRequirement,
		})
	}
}
