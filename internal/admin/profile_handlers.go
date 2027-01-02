package admin

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/governance"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/opa"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/policies"
)

// ProfileHandlers serves governance profile and policy management endpoints.
type ProfileHandlers struct {
	store            *opa.ProfileStore
	evaluator        *opa.OPAEvaluator
	adminKey         string
	sessionValidator func(r *http.Request) bool
}

// NewProfileHandlers creates profile and policy API handlers.
func NewProfileHandlers(store *opa.ProfileStore, evaluator *opa.OPAEvaluator) *ProfileHandlers {
	return &ProfileHandlers{store: store, evaluator: evaluator}
}

// SetAuth configures admin key and session validation.
func (h *ProfileHandlers) SetAuth(adminKey string, sv func(r *http.Request) bool) {
	h.adminKey = adminKey
	h.sessionValidator = sv
}

func (h *ProfileHandlers) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	if h.adminKey != "" {
		if r.Header.Get("X-Recall-Key") == h.adminKey {
			return true
		}
	}
	if h.sessionValidator != nil && h.sessionValidator(r) {
		return true
	}
	if h.adminKey == "" {
		return true
	}
	http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
	return false
}

// RegisterRoutes registers profile and policy endpoints.
func (h *ProfileHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/profiles", h.handleProfiles)
	mux.HandleFunc("/admin/v1/profiles/", h.handleProfileByID)
	mux.HandleFunc("/admin/v1/policies", h.handlePolicies)
	mux.HandleFunc("/admin/v1/policies/", h.handlePolicyByID)
	mux.HandleFunc("/admin/v1/governance/situations", h.handleSituations)
}

// --- Profile endpoints ---

func (h *ProfileHandlers) handleProfiles(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		profiles, err := h.store.ListProfiles()
		if err != nil {
			slog.Error("list profiles", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		if profiles == nil {
			profiles = []*opa.GovernanceProfile{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(profiles)

	case http.MethodPost:
		var req opa.GovernanceProfile
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Name == "" {
			http.Error(w, `{"error":"name is required"}`, http.StatusBadRequest)
			return
		}
		if err := h.store.CreateProfile(&req); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				http.Error(w, `{"error":"profile name already exists"}`, http.StatusConflict)
				return
			}
			slog.Error("create profile", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(req)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ProfileHandlers) handleProfileByID(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/admin/v1/profiles/")
	if id == "" {
		http.Error(w, `{"error":"profile ID required"}`, http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, err := h.store.GetProfile(id)
		if err != nil {
			slog.Error("get profile", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		if p == nil {
			http.Error(w, `{"error":"profile not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p)

	case http.MethodPut:
		p, err := h.store.GetProfile(id)
		if err != nil || p == nil {
			http.Error(w, `{"error":"profile not found"}`, http.StatusNotFound)
			return
		}
		var req opa.GovernanceProfile
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Name != "" {
			p.Name = req.Name
		}
		if req.Description != "" {
			p.Description = req.Description
		}
		if req.PolicyID != "" {
			p.PolicyID = req.PolicyID
		}
		if req.Status != "" {
			p.Status = req.Status
		}
		p.Config = req.Config

		if err := h.store.UpdateProfile(p); err != nil {
			slog.Error("update profile", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		// Hot-reload policy if profile has one
		if p.PolicyID != "" {
			h.reloadProfilePolicy(p.PolicyID)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p)

	case http.MethodDelete:
		if err := h.store.DeleteProfile(id); err != nil {
			if strings.Contains(err.Error(), "cannot delete") {
				errMsg, _ := json.Marshal(err.Error())
				http.Error(w, `{"error":`+string(errMsg)+`}`, http.StatusConflict)
				return
			}
			slog.Error("delete profile", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// --- Policy endpoints ---

func (h *ProfileHandlers) handlePolicies(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		pols, err := h.store.ListPolicies()
		if err != nil {
			slog.Error("list policies", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		if pols == nil {
			pols = []*opa.PolicyRecord{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(pols)

	case http.MethodPost:
		var req opa.PolicyRecord
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Name == "" {
			http.Error(w, `{"error":"name is required"}`, http.StatusBadRequest)
			return
		}
		// Validate Rego source length (prevent DoS via compilation of huge modules)
		if len(req.RegoSource) > 256*1024 {
			http.Error(w, `{"error":"rego source exceeds 256KB limit"}`, http.StatusBadRequest)
			return
		}
		// Validate Rego compilation if source provided
		if req.RegoSource != "" {
			if err := opa.ValidateRego(req.ID, req.RegoSource); err != nil {
				http.Error(w, `{"error":"rego compilation failed"}`, http.StatusBadRequest)
				return
			}
		}
		if err := h.store.CreatePolicy(&req); err != nil {
			slog.Error("create policy", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(req)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *ProfileHandlers) handlePolicyByID(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/policies/")
	parts := strings.SplitN(path, "/", 2)
	id := parts[0]

	if id == "" {
		http.Error(w, `{"error":"policy ID required"}`, http.StatusBadRequest)
		return
	}

	// POST /admin/v1/policies/{id}/test
	if len(parts) == 2 && parts[1] == "test" {
		h.handlePolicyTest(w, r, id)
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, err := h.store.GetPolicy(id)
		if err != nil {
			slog.Error("get policy", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		if p == nil {
			http.Error(w, `{"error":"policy not found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p)

	case http.MethodPut:
		p, err := h.store.GetPolicy(id)
		if err != nil || p == nil {
			http.Error(w, `{"error":"policy not found"}`, http.StatusNotFound)
			return
		}
		var req opa.PolicyRecord
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		if req.Name != "" {
			p.Name = req.Name
		}
		if req.Description != "" {
			p.Description = req.Description
		}
		if req.RegoSource != "" {
			if len(req.RegoSource) > 256*1024 {
				http.Error(w, `{"error":"rego source exceeds 256KB limit"}`, http.StatusBadRequest)
				return
			}
			if err := opa.ValidateRego(id, req.RegoSource); err != nil {
				http.Error(w, `{"error":"rego compilation failed"}`, http.StatusBadRequest)
				return
			}
			p.RegoSource = req.RegoSource
		}
		if req.Status != "" {
			p.Status = req.Status
		}
		if req.Situations != nil {
			p.Situations = req.Situations
		}

		if err := h.store.UpdatePolicy(p); err != nil {
			slog.Error("update policy", "error", err)
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
			return
		}
		// Hot-reload into evaluator
		if p.RegoSource != "" && h.evaluator != nil {
			h.evaluator.HotReload(id, p.RegoSource)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(p)

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// handlePolicyTest simulates policy evaluation with given inputs.
func (h *ProfileHandlers) handlePolicyTest(w http.ResponseWriter, r *http.Request, policyID string) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	p, err := h.store.GetPolicy(policyID)
	if err != nil || p == nil {
		http.Error(w, `{"error":"policy not found"}`, http.StatusNotFound)
		return
	}
	if p.RegoSource == "" {
		http.Error(w, `{"error":"policy has no rego source"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		AgentID    string         `json:"agent_id"`
		ToolName   string         `json:"tool_name"`
		ServerName string         `json:"server_name"`
		Attributes map[string]any `json:"attributes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}

	// Compile and evaluate in a temporary evaluator
	testEval := opa.NewOPAEvaluator(100 * time.Millisecond)
	if err := testEval.CompilePolicy(policyID, p.RegoSource); err != nil {
		slog.Warn("policy test compilation failed", "policy", policyID, "error", err)
		http.Error(w, `{"error":"policy compilation failed"}`, http.StatusBadRequest)
		return
	}

	decision := testEval.Evaluate(governance.EvaluationRequest{
		AgentID:    req.AgentID,
		ToolName:   req.ToolName,
		ServerName: req.ServerName,
		Attributes: req.Attributes,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"decision":    decision.Outcome.String(),
		"reason":      decision.Reason,
		"matched_rule": decision.MatchedRule,
		"pillar":      decision.Pillar,
		"policy_id":   policyID,
		"policy_version": p.Version,
	})
}

// handleSituations returns the pre-built governance situations.
func (h *ProfileHandlers) handleSituations(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(opa.PreBuiltSituations())
}

// GeneratePolicyFromSituations creates a policy from selected situation IDs.
func (h *ProfileHandlers) GeneratePolicyFromSituations(name string, situationIDs []string) (*opa.PolicyRecord, error) {
	allSituations := opa.PreBuiltSituations()
	sitMap := map[string]opa.Situation{}
	for _, s := range allSituations {
		sitMap[s.ID] = s
	}

	var allRules []policies.Rule
	for _, id := range situationIDs {
		sit, ok := sitMap[id]
		if !ok {
			return nil, fmt.Errorf("unknown situation: %s", id)
		}
		allRules = append(allRules, sit.Rules...)
	}

	policy := policies.Policy{Name: name, Rules: allRules}

	policyID := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	regoSource, err := opa.GenerateRego(policyID, policy)
	if err != nil {
		return nil, fmt.Errorf("rego generation: %w", err)
	}

	// Validate compilation
	if err := opa.ValidateRego(policyID, regoSource); err != nil {
		return nil, fmt.Errorf("generated rego does not compile: %w", err)
	}

	record := &opa.PolicyRecord{
		Name:       name,
		RegoSource: regoSource,
		Situations: situationIDs,
		Status:     "draft",
	}
	if err := h.store.CreatePolicy(record); err != nil {
		return nil, err
	}
	return record, nil
}

func (h *ProfileHandlers) reloadProfilePolicy(policyID string) {
	if h.evaluator == nil {
		return
	}
	p, err := h.store.GetPolicy(policyID)
	if err != nil || p == nil || p.RegoSource == "" {
		return
	}
	if err := h.evaluator.HotReload(policyID, p.RegoSource); err != nil {
		slog.Warn("failed to hot-reload policy", "policy", policyID, "error", err)
	}
}
