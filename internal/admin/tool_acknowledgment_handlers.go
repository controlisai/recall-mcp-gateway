package admin

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/store"
)

// ToolAcknowledgmentHandlers serves tool acknowledgment endpoints.
type ToolAcknowledgmentHandlers struct {
	db *store.GatewayDB
}

// ToolAcknowledgment records a tool acknowledgment.
type ToolAcknowledgment struct {
	Tool           string    `json:"tool"`
	Server         string    `json:"server"`
	AcknowledgedAt time.Time `json:"acknowledged_at"`
}

// NewToolAcknowledgmentHandlers creates tool acknowledgment handlers.
func NewToolAcknowledgmentHandlers(db *store.GatewayDB) *ToolAcknowledgmentHandlers {
	return &ToolAcknowledgmentHandlers{db: db}
}

// RegisterRoutes mounts tool acknowledgment routes.
func (h *ToolAcknowledgmentHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/tools/acknowledge", h.handleAcknowledge)
	mux.HandleFunc("/admin/v1/tools/acknowledge/check", h.handleCheck)
}

type acknowledgeRequest struct {
	Tool   string `json:"tool"`
	Server string `json:"server"`
}

type acknowledgeResponse struct {
	Status         string    `json:"status"`
	Message        string    `json:"message"`
	Tool           string    `json:"tool"`
	Server         string    `json:"server"`
	AcknowledgedAt time.Time `json:"acknowledged_at,omitempty"`
}

func (h *ToolAcknowledgmentHandlers) handleAcknowledge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	var req acknowledgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(acknowledgeResponse{
			Status:  "error",
			Message: "invalid request body",
		})
		return
	}

	if req.Tool == "" || req.Server == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(acknowledgeResponse{
			Status:  "error",
			Message: "tool and server fields are required",
		})
		return
	}

	now, err := h.db.SaveToolAcknowledgment(req.Server, req.Tool)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(acknowledgeResponse{
			Status:  "error",
			Message: "failed to save acknowledgment",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(acknowledgeResponse{
		Status:         "success",
		Message:        "tool acknowledgment recorded",
		Tool:           req.Tool,
		Server:         req.Server,
		AcknowledgedAt: now,
	})
}

func (h *ToolAcknowledgmentHandlers) handleCheck(w http.ResponseWriter, r *http.Request) {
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

	ackTime, found, err := h.db.GetToolAcknowledgment(server, tool)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "lookup failed"})
		return
	}

	if found {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"acknowledged":    true,
			"acknowledged_at": ackTime,
		})
	} else {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]bool{"acknowledged": false})
	}
}
