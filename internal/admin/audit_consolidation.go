package admin

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// ConsolidationHandler handles GET /admin/v1/audit/entries (consolidated feed).
type ConsolidationHandler struct {
	store audit.AuditStore
	log   *slog.Logger
}

// NewConsolidationHandler creates a new consolidation handler.
func NewConsolidationHandler(store audit.AuditStore, log *slog.Logger) *ConsolidationHandler {
	return &ConsolidationHandler{
		store: store,
		log:   log,
	}
}

// ServeHTTP implements http.Handler for GET /admin/v1/audit/entries.
func (h *ConsolidationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// TODO: Add authentication check here (admin_key header or session cookie)
	// For now, this is a placeholder - implement auth as per gateway standards

	// Parse query parameters
	cursorStr := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")
	framework := r.URL.Query().Get("framework")
	agentID := r.URL.Query().Get("agent")
	signal := r.URL.Query().Get("signal")
	callType := r.URL.Query().Get("callType")  // "tool" or "model"
	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	// Parse limit
	limit := 50
	if limitStr != "" {
		fmt.Sscanf(limitStr, "%d", &limit)
		if limit <= 0 || limit > 500 {
			limit = 50
		}
	}

	// Parse time range
	var from, to time.Time
	if fromStr != "" {
		from, _ = time.Parse(time.RFC3339, fromStr)
	}
	if toStr != "" {
		to, _ = time.Parse(time.RFC3339, toStr)
	} else {
		to = time.Now()
	}

	// Parse cursor
	var cursor *audit.PaginationCursor
	if cursorStr != "" {
		decoded, err := base64.StdEncoding.DecodeString(cursorStr)
		if err == nil {
			json.Unmarshal(decoded, &cursor)
		}
	}

	// Fetch entries from store
	entries := h.store.Search(audit.SearchFilter{
		AgentID:  agentID,
		From:     from,
		To:       to,
		Limit:    limit * 2, // fetch extra for consolidation
	})

	// Apply framework, callType, and signal filters
	var filtered []audit.Entry
	for _, e := range entries {
		// Skip if framework doesn't match (and filter is set)
		if framework != "" && e.FrameworkType != framework {
			continue
		}
		// Skip if callType doesn't match (and filter is set)
		if callType != "" && e.CallType != callType {
			continue
		}
		// Skip if signal doesn't match (and filter is set)
		if signal != "" {
			found := false
			for _, s := range e.Signals {
				if s.Name == signal {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filtered = append(filtered, e)
	}

	// Prepare result
	result := audit.ConsolidatedResult{
		Entries: filtered,
		Total:   int64(len(filtered)),
	}

	// Generate next cursor if there are more entries
	if len(filtered) >= limit {
		nextCursor := &audit.PaginationCursor{
			Timestamp:   filtered[len(filtered)-1].Timestamp,
			Source:      "calls",  // Default; in production would track which source
			Offset:      limit,
			TotalOffset: limit,
		}
		if encoded, err := json.Marshal(nextCursor); err == nil {
			nextCursorStr := base64.StdEncoding.EncodeToString(encoded)
			result.NextCursor = nextCursor
			_ = nextCursorStr
		}
	}

	// Respond with JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
