package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/controlisai/recall-mcp-gateway/internal/detect"
)

// DetectionHandlerDeps provides dependencies for detection configuration handlers.
type DetectionHandlerDeps struct {
	// Detector exposes GetConfig and UpdateConfig methods for runtime configuration.
	Detector interface {
		GetConfig() detect.DetectionConfig
		UpdateConfig(detect.DetectionConfig)
	}

	// DB provides get/set access to persisted configuration.
	DB interface {
		GetModelConfig(key string) (string, error)
		SetModelConfig(key, value string) error
	}
}

// DetectionHandlers handles admin API endpoints for detection configuration.
type DetectionHandlers struct {
	deps DetectionHandlerDeps
}

// NewDetectionHandlers creates handlers for detection configuration.
func NewDetectionHandlers(deps DetectionHandlerDeps) *DetectionHandlers {
	return &DetectionHandlers{deps: deps}
}

// RegisterRoutes registers all detection configuration routes.
func (h *DetectionHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/detection/config", h.handleConfig)
	mux.HandleFunc("/admin/v1/detection/patterns", h.handlePatterns)
}

// handleConfig handles GET/PUT /admin/v1/detection/config
func (h *DetectionHandlers) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		h.getConfig(w, r)
	case "PUT":
		h.putConfig(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// getConfig returns the current detection configuration.
func (h *DetectionHandlers) getConfig(w http.ResponseWriter, r *http.Request) {
	cfg := h.deps.Detector.GetConfig()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(cfg)
}

// putConfig updates the detection configuration.
func (h *DetectionHandlers) putConfig(w http.ResponseWriter, r *http.Request) {
	var req detect.DetectionConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid request: %v", err), http.StatusBadRequest)
		return
	}

	// Persist to database
	cfgJSON, err := json.Marshal(req)
	if err != nil {
		http.Error(w, fmt.Sprintf("marshal error: %v", err), http.StatusInternalServerError)
		return
	}

	if err := h.deps.DB.SetModelConfig("detection_config", string(cfgJSON)); err != nil {
		http.Error(w, fmt.Sprintf("db error: %v", err), http.StatusInternalServerError)
		return
	}

	// Apply immediately
	h.deps.Detector.UpdateConfig(req)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handlePatterns handles GET/POST/DELETE /admin/v1/detection/patterns[/{name}]
func (h *DetectionHandlers) handlePatterns(w http.ResponseWriter, r *http.Request) {
	// Extract optional pattern name from path: /admin/v1/detection/patterns/{name}
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/detection/patterns")
	patternName := strings.TrimPrefix(path, "/")

	switch r.Method {
	case "GET":
		if patternName != "" {
			// Not implemented: get single pattern
			http.Error(w, "get single pattern not implemented", http.StatusNotImplemented)
		} else {
			h.listPatterns(w, r)
		}
	case "POST":
		h.addPattern(w, r)
	case "DELETE":
		if patternName == "" {
			http.Error(w, "pattern name required", http.StatusBadRequest)
		} else {
			h.deletePattern(w, r, patternName)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// listPatterns returns all active patterns (built-in + custom) with metadata.
func (h *DetectionHandlers) listPatterns(w http.ResponseWriter, r *http.Request) {
	type PatternInfo struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		Severity    string `json:"severity"`
		Description string `json:"description"`
		IsCustom    bool   `json:"is_custom"`
	}

	var patterns []PatternInfo

	// Add built-in patterns
	for _, def := range detect.PIIPatterns {
		patterns = append(patterns, PatternInfo{
			Name:        def.Name,
			Category:    def.Category,
			Severity:    def.Severity,
			Description: def.Description,
			IsCustom:    false,
		})
	}
	for _, def := range detect.PHIPatterns {
		patterns = append(patterns, PatternInfo{
			Name:        def.Name,
			Category:    def.Category,
			Severity:    def.Severity,
			Description: def.Description,
			IsCustom:    false,
		})
	}
	for _, def := range detect.CredentialPatterns {
		patterns = append(patterns, PatternInfo{
			Name:        def.Name,
			Category:    def.Category,
			Severity:    def.Severity,
			Description: def.Description,
			IsCustom:    false,
		})
	}
	for _, def := range detect.SensitivePatterns {
		patterns = append(patterns, PatternInfo{
			Name:        def.Name,
			Category:    def.Category,
			Severity:    def.Severity,
			Description: def.Description,
			IsCustom:    false,
		})
	}

	// Add custom patterns
	cfg := h.deps.Detector.GetConfig()
	for _, def := range cfg.CustomPatterns {
		patterns = append(patterns, PatternInfo{
			Name:        def.Name,
			Category:    def.Category,
			Severity:    def.Severity,
			Description: def.Description,
			IsCustom:    true,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"patterns": patterns,
		"count":    len(patterns),
	})
}

// addPattern adds a custom pattern.
func (h *DetectionHandlers) addPattern(w http.ResponseWriter, r *http.Request) {
	type PatternRequest struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		Severity    string `json:"severity"`
		PatternText string `json:"pattern"`
		Description string `json:"description,omitempty"`
	}

	var req PatternRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, fmt.Sprintf("invalid request: %v", err), http.StatusBadRequest)
		return
	}

	// Validate required fields
	if req.Name == "" || req.Category == "" || req.Severity == "" || req.PatternText == "" {
		http.Error(w, "name, category, severity, and pattern are required", http.StatusBadRequest)
		return
	}

	// Compile regex to validate it doesn't have catastrophic backtracking
	compiled, err := regexp.Compile(req.PatternText)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid regex: %v", err), http.StatusBadRequest)
		return
	}

	// Add to custom patterns in config
	cfg := h.deps.Detector.GetConfig()

	// Check if pattern already exists (by name)
	for _, existing := range cfg.CustomPatterns {
		if existing.Name == req.Name {
			http.Error(w, "pattern name already exists", http.StatusConflict)
			return
		}
	}

	newPattern := detect.PatternDef{
		Name:        req.Name,
		Category:    req.Category,
		Severity:    req.Severity,
		Pattern:     compiled,
		Confidence:  1.0,
		Description: req.Description,
	}

	cfg.CustomPatterns = append(cfg.CustomPatterns, newPattern)

	// Persist and apply
	cfgJSON, _ := json.Marshal(cfg)
	h.deps.DB.SetModelConfig("detection_config", string(cfgJSON))
	h.deps.Detector.UpdateConfig(cfg)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "created",
		"name":   req.Name,
	})
}

// deletePattern removes a custom pattern by name.
func (h *DetectionHandlers) deletePattern(w http.ResponseWriter, r *http.Request, patternName string) {
	cfg := h.deps.Detector.GetConfig()

	// Find and remove the pattern
	found := false
	var newCustomPatterns []detect.PatternDef
	for _, pat := range cfg.CustomPatterns {
		if pat.Name == patternName {
			found = true
		} else {
			newCustomPatterns = append(newCustomPatterns, pat)
		}
	}

	if !found {
		http.Error(w, "pattern not found", http.StatusNotFound)
		return
	}

	cfg.CustomPatterns = newCustomPatterns

	// Persist and apply
	cfgJSON, _ := json.Marshal(cfg)
	h.deps.DB.SetModelConfig("detection_config", string(cfgJSON))
	h.deps.Detector.UpdateConfig(cfg)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "deleted",
		"name":   patternName,
	})
}
