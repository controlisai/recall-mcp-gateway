package admin

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/controlisai/recall-mcp-gateway/internal/alerts"
	"github.com/controlisai/recall-mcp-gateway/internal/detect"
)

// AlertHandlers serves alert retrieval and detection endpoints.
type AlertHandlers struct {
	detector    *alerts.Detector
	dataTracker *detect.DataFlowTracker
}

// NewAlertHandlers creates alert API handlers.
func NewAlertHandlers(detector *alerts.Detector, dataTracker *detect.DataFlowTracker) *AlertHandlers {
	return &AlertHandlers{detector: detector, dataTracker: dataTracker}
}

// RegisterRoutes mounts alert routes on the mux.
func (h *AlertHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/alerts/recent", h.handleRecent)
	mux.HandleFunc("/admin/v1/alerts/", h.handleByID)
	mux.HandleFunc("/admin/v1/data-flows", h.handleDataFlows)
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

func (h *AlertHandlers) handleDataFlows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	if h.dataTracker == nil {
		json.NewEncoder(w).Encode(map[string]any{"flows": []any{}})
		return
	}

	flows := h.dataTracker.Flows()
	if flows == nil {
		flows = []detect.DataFlow{}
	}
	json.NewEncoder(w).Encode(map[string]any{"flows": flows})
}

func (h *AlertHandlers) handleByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/alerts/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 || parts[1] != "dismiss" {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := parts[0]
	if h.detector == nil || !h.detector.Dismiss(id) {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "alert not found"})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "dismissed"})
}
