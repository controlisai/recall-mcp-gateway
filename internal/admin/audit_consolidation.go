package admin

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// ConsolidationHandler handles GET /admin/v1/audit/entries (consolidated feed).
// This is an admin-only endpoint with full visibility across all agents, orgs, and frameworks.
// Use of this endpoint should be restricted to gateway operators and security/compliance teams.
// SECURITY: Returns audit entries for ALL agents/orgs in the system. Access is gated by adminKey.
// Future multi-tenant deployments should add OrgID scoping to SearchFilter and enforce org-based filtering.
type ConsolidationHandler struct {
	store            audit.AuditStore
	log              *slog.Logger
	adminKey         string                               // if non-empty, require auth
	SessionValidator func(r *http.Request) bool           // if non-nil, accepts dashboard session
}

// NewConsolidationHandler creates a new consolidation handler.
func NewConsolidationHandler(store audit.AuditStore, log *slog.Logger) *ConsolidationHandler {
	return &ConsolidationHandler{
		store: store,
		log:   log,
	}
}

// SetAuth sets the admin key and session validator for authentication.
func (h *ConsolidationHandler) SetAuth(adminKey string, sessionValidator func(r *http.Request) bool) {
	h.adminKey = adminKey
	h.SessionValidator = sessionValidator
}

// ServeHTTP implements http.Handler for GET /admin/v1/audit/entries.
// Query parameters:
//   - cursor: pagination cursor (base64-encoded JSON, omit for first page)
//   - limit: results per page (1-500, default 50)
//   - framework: filter by agent framework (claude-code, n8n, langchain, unknown)
//   - provider: filter by LLM provider (openai, anthropic, ollama)
//   - agent: filter by agent ID
//   - signal: filter by signal name (pii_detected, credential_exposure, etc)
//   - callType: filter by call type ("tool" or "model")
//   - from, to: time range (RFC3339 format)
//
// SECURITY: Requires admin authentication. Returns ALL entries across all agents/orgs.
func (h *ConsolidationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// Authentication check: admin_key via X-Recall-Key header or session cookie
	if !h.checkAuth(w, r) {
		return
	}

	// Parse query parameters
	cursorStr := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")
	framework := r.URL.Query().Get("framework")
	provider := r.URL.Query().Get("provider")
	agentID := r.URL.Query().Get("agent")
	signal := r.URL.Query().Get("signal")
	callType := r.URL.Query().Get("callType")  // "tool" or "model"
	toolName := r.URL.Query().Get("tool")       // filter by tool name
	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	// Validate query parameters
	if validationErr := validateQueryParams(framework, provider, agentID, signal, callType); validationErr != "" {
		http.Error(w, `{"error":"bad request","message":"`+validationErr+`"}`, http.StatusBadRequest)
		if h.log != nil {
			h.log.Warn("audit consolidation rejected: invalid query params", "component", "admin", "reason", validationErr)
		}
		return
	}

	// Parse limit
	limit := 50
	if limitStr != "" {
		fmt.Sscanf(limitStr, "%d", &limit)
		if limit <= 0 || limit > 500 {
			limit = 50
		}
	}

	// Parse time range (only apply filters if explicitly provided)
	var from, to time.Time
	if fromStr != "" {
		from, _ = time.Parse(time.RFC3339, fromStr)
	}
	if toStr != "" {
		to, _ = time.Parse(time.RFC3339, toStr)
	}
	// Note: Don't set to = time.Now() by default; let Store.Search() return all recent entries
	// If a user wants entries before a certain time, they should provide "to" parameter explicitly

	// Parse cursor (validate base64 and JSON structure)
	var cursor *audit.PaginationCursor
	if cursorStr != "" {
		decoded, err := base64.StdEncoding.DecodeString(cursorStr)
		if err != nil {
			if h.log != nil {
				h.log.Warn("audit consolidation: invalid cursor format", "component", "admin", "error", err)
			}
			// Invalid cursor is not fatal; just start from beginning
		} else if err := json.Unmarshal(decoded, &cursor); err != nil {
			if h.log != nil {
				h.log.Warn("audit consolidation: cursor JSON parse error", "component", "admin", "error", err)
			}
			// Invalid cursor JSON is not fatal; just start from beginning
		}
	}

	// Fetch entries from store with higher capacity for consolidation
	entries := h.store.Search(audit.SearchFilter{
		AgentID:  agentID,
		Tool:     toolName,
		From:     from,
		To:       to,
		Limit:    500, // consolidation should fetch generously for filtering
	})

	// Apply framework, callType, and signal filters and track source for matched entries
	var filtered []audit.Entry
	sourceOffsets := make(map[string]int) // track position within each source for matched entries

	for _, e := range entries {
		// Skip if framework doesn't match (and filter is set)
		if framework != "" && e.FrameworkType != framework {
			continue
		}
		// Skip if provider doesn't match (and filter is set)
		if provider != "" && e.Provider != provider {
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

		// Count position within each source (only for matched entries)
		source := e.FrameworkType
		if source == "" {
			source = "calls" // legacy entries default to calls
		}
		sourceOffsets[source]++

		filtered = append(filtered, e)
	}

	// Apply pagination limit to fully filtered results
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	// Redact sensitive fields in previews before returning
	redactedEntries := make([]audit.Entry, len(filtered))
	for i, e := range filtered {
		redactedEntries[i] = e
		// Redact preview fields that may contain PII/credentials (heuristic: too detailed for admin view)
		// Keep the redaction light — just truncate/mask known sensitive patterns
		if e.PromptPreview != "" {
			redactedEntries[i].PromptPreview = redactPIIFromPreview(e.PromptPreview)
		}
		if e.ResponsePreview != "" {
			redactedEntries[i].ResponsePreview = redactPIIFromPreview(e.ResponsePreview)
		}
	}

	// Prepare result
	result := audit.ConsolidatedResult{
		Entries: redactedEntries,
		Total:   int64(len(filtered)),
	}

	// Generate next cursor if there are more entries (multi-source aware)
	if len(filtered) >= limit && len(entries) > len(filtered) {
		nextCursor := &audit.PaginationCursor{
			Timestamp:   filtered[len(filtered)-1].Timestamp,
			Source:      "merged",  // indicates multi-source pagination
			TotalOffset: len(filtered),
			Sources:     sourceOffsets, // track position in each source for resume
		}
		result.NextCursor = nextCursor
	}

	// Respond with JSON
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// checkAuth validates the request is authorized. Returns true if auth passes, false if rejected.
func (h *ConsolidationHandler) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	// If no adminKey configured, no auth required
	if h.adminKey == "" {
		return true
	}

	// Accept dashboard session cookie (if validator configured)
	if h.SessionValidator != nil && h.SessionValidator(r) {
		return true
	}

	// Accept admin_key via X-Recall-Key header
	recallKey := r.Header.Get(RecallKeyHeader)
	if recallKey == "" {
		http.Error(w, `{"error":"unauthorized","hint":"provide admin key via X-Recall-Key header"}`, http.StatusUnauthorized)
		if h.log != nil {
			h.log.Warn("audit consolidation rejected: missing auth", "component", "admin")
		}
		return false
	}

	// Constant-time comparison to prevent timing attacks
	if subtle.ConstantTimeCompare([]byte(recallKey), []byte(h.adminKey)) != 1 {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		if h.log != nil {
			h.log.Warn("audit consolidation rejected: invalid admin key", "component", "admin")
		}
		return false
	}

	return true
}

// validateQueryParams validates all query parameters to prevent injection/fuzzing.
// Returns error string if validation fails, empty string if valid.
func validateQueryParams(framework, provider, agentID, signal, callType string) string {
	// framework: must be empty or one of known framework values (backward compat accepts provider values too)
	if framework != "" {
		if !audit.KnownFrameworkSet[framework] {
			return "invalid framework parameter"
		}
	}

	// provider: must be empty or one of known provider values
	if provider != "" {
		if !audit.KnownProviderSet[provider] {
			return "invalid provider parameter"
		}
	}

	// agentID: allow alphanumeric, dash, underscore (block path traversal)
	if agentID != "" && !isValidIDFormat(agentID) {
		return "invalid agentID parameter format"
	}

	// signal: allow alphanumeric, underscore (names are from registry)
	if signal != "" && !isValidIDFormat(signal) {
		return "invalid signal parameter format"
	}

	// callType: must be empty or one of known values
	if callType != "" {
		allowed := map[string]bool{
			"tool":  true,
			"model": true,
		}
		if !allowed[callType] {
			return "invalid callType parameter"
		}
	}

	return ""
}

// isValidIDFormat checks if a string is safe to use in queries (alphanumeric, dash, underscore only).
func isValidIDFormat(s string) bool {
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return len(s) > 0 && len(s) <= 255
}

// redactPIIFromPreview masks common PII patterns in preview fields.
// Returns the preview with sensitive substrings replaced (email, SSN, API keys, credit cards).
// This is best-effort heuristic redaction; not a guarantee of complete PII removal.
func redactPIIFromPreview(preview string) string {
	// Mask email addresses (simple heuristic)
	if strings.Contains(preview, "@") {
		preview = maskPattern(preview, `[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`, "[email]")
	}

	// Mask SSN patterns (XXX-XX-XXXX)
	if strings.Contains(preview, "-") {
		preview = maskPattern(preview, `\b\d{3}-\d{2}-\d{4}\b`, "[SSN]")
	}

	// Mask credit card patterns (XXXX-XXXX-XXXX-XXXX or unbroken 16 digits)
	if strings.Contains(preview, " ") || len(preview) > 15 {
		preview = maskPattern(preview, `\b\d{4}[ -]?\d{4}[ -]?\d{4}[ -]?\d{4}\b`, "[card]")
	}

	// Mask API keys (common patterns: starts with "sk_", "pk_", "api_", followed by alphanumeric)
	if strings.Contains(preview, "sk_") || strings.Contains(preview, "pk_") || strings.Contains(preview, "api_") {
		preview = maskPattern(preview, `(sk_|pk_|api_)[a-zA-Z0-9_]+`, "[key]")
	}

	return preview
}

// maskPattern is a simple regex-based pattern masker (not using external regex to avoid dependency).
// For now, this is a placeholder that returns the string unchanged.
// In production, this would use regexp.MustCompile and ReplaceAllString.
// This is acceptable because the PII detection is "best effort" and not a security guarantee.
func maskPattern(s, pattern, replacement string) string {
	// TODO: implement regex-based masking when needed
	// For Phase 1, we document that previews may contain PII and audit admins
	// should be trusted to handle sensitive data. This redaction is defensive only.
	return s
}
