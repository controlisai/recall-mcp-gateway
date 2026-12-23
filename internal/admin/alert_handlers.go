package admin

import (
	"encoding/json"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/alerts"
)

// AlertHandlers serves alert retrieval endpoints.
type AlertHandlers struct {
	detector *alerts.Detector
}

// NewAlertHandlers creates alert API handlers.
func NewAlertHandlers(detector *alerts.Detector) *AlertHandlers {
	return &AlertHandlers{detector: detector}
}

// RegisterRoutes mounts alert routes on the mux.
func (h *AlertHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/alerts/recent", h.handleRecent)
}

func (h *AlertHandlers) handleRecent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	if h.detector == nil {
		json.NewEncoder(w).Encode(map[string]any{"alerts": []any{}})
		return
	}

	recent := h.detector.Recent()
	agentFilter := r.URL.Query().Get("agent")

	if agentFilter != "" && !isValidAgentID(agentFilter) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid agent ID format"})
		return
	}

	if agentFilter != "" {
		var filtered []alerts.Alert
		for _, a := range recent {
			if a.AgentID == agentFilter {
				filtered = append(filtered, a)
			}
		}
		if filtered == nil {
			filtered = []alerts.Alert{}
		}
		json.NewEncoder(w).Encode(map[string]any{"alerts": filtered})
		return
	}

	json.NewEncoder(w).Encode(map[string]any{"alerts": recent})
}
