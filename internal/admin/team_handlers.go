package admin

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	proxyauth "github.com/controlisai/recall-mcp-gateway/internal/auth"
)

// TeamHandlers serves team management endpoints.
type TeamHandlers struct {
	teamStore        *proxyauth.TeamStore
	userStore        *proxyauth.UserStore
	agentStore       AgentTeamUpdater
	teamBudgetStore  *proxyauth.TeamBudgetStore
	adminKey         string
	sessionValidator func(r *http.Request) bool
}

// AgentTeamUpdater updates an agent's team assignment.
type AgentTeamUpdater interface {
	SetAgentTeam(agentID, teamID string) error
	GetAgentTeamID(agentID string) (string, error)
}

// NewTeamHandlers creates team API handlers.
func NewTeamHandlers(ts *proxyauth.TeamStore, us *proxyauth.UserStore, atu AgentTeamUpdater) *TeamHandlers {
	return &TeamHandlers{teamStore: ts, userStore: us, agentStore: atu}
}

// SetTeamBudgetStore wires the team budget store for budget CRUD endpoints.
func (h *TeamHandlers) SetTeamBudgetStore(tbs *proxyauth.TeamBudgetStore) {
	h.teamBudgetStore = tbs
}

// SetAuth configures admin key and session validation for auth enforcement.
func (h *TeamHandlers) SetAuth(adminKey string, sessionValidator func(r *http.Request) bool) {
	h.adminKey = adminKey
	h.sessionValidator = sessionValidator
}

// checkAuth validates the request has admin credentials (admin key or valid session).
func (h *TeamHandlers) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	// Admin key check
	if h.adminKey != "" {
		if r.Header.Get("X-Recall-Key") == h.adminKey {
			return true
		}
	}
	// Session check
	if h.sessionValidator != nil && h.sessionValidator(r) {
		return true
	}
	// No admin key configured = open access (backward compat)
	if h.adminKey == "" {
		return true
	}
	http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
	return false
}

// RegisterRoutes registers team management endpoints on the mux.
func (h *TeamHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/teams", h.handleList)
	mux.HandleFunc("/admin/v1/teams/", h.handleByID)
}

func (h *TeamHandlers) handleList(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		h.listTeams(w, r)
	case http.MethodPost:
		h.createTeam(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *TeamHandlers) handleByID(w http.ResponseWriter, r *http.Request) {
	if !h.checkAuth(w, r) {
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/admin/v1/teams/")
	parts := strings.SplitN(path, "/", 3)
	teamID := parts[0]

	if teamID == "" {
		http.Error(w, `{"error":"team ID required"}`, http.StatusBadRequest)
		return
	}

	// /admin/v1/teams/{id}/members or /admin/v1/teams/{id}/members/{userId}
	if len(parts) >= 2 && parts[1] == "members" {
		if len(parts) == 3 && parts[2] != "" {
			// /admin/v1/teams/{id}/members/{userId}
			h.handleMemberByID(w, r, teamID, parts[2])
			return
		}
		h.handleMembers(w, r, teamID)
		return
	}

	// /admin/v1/teams/{id}/budget
	if len(parts) >= 2 && parts[1] == "budget" {
		h.handleBudget(w, r, teamID)
		return
	}

	// /admin/v1/teams/{id}
	switch r.Method {
	case http.MethodGet:
		h.getTeam(w, r, teamID)
	case http.MethodPut:
		h.updateTeam(w, r, teamID)
	case http.MethodDelete:
		h.deleteTeam(w, r, teamID)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *TeamHandlers) listTeams(w http.ResponseWriter, _ *http.Request) {
	teams, err := h.teamStore.List()
	if err != nil {
		slog.Error("list teams", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if teams == nil {
		teams = []*proxyauth.Team{}
	}

	// Enrich with counts
	type teamWithCounts struct {
		*proxyauth.Team
		MemberCount int `json:"member_count"`
		AgentCount  int `json:"agent_count"`
	}
	result := make([]teamWithCounts, len(teams))
	for i, t := range teams {
		mc, _ := h.teamStore.MemberCount(t.ID)
		ac, _ := h.teamStore.AgentCount(t.ID)
		result[i] = teamWithCounts{Team: t, MemberCount: mc, AgentCount: ac}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (h *TeamHandlers) createTeam(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		http.Error(w, `{"error":"name is required"}`, http.StatusBadRequest)
		return
	}
	if len(req.Name) > 100 {
		http.Error(w, `{"error":"name must be 100 chars or less"}`, http.StatusBadRequest)
		return
	}

	team := &proxyauth.Team{
		Name:        req.Name,
		Description: req.Description,
	}
	if err := h.teamStore.Create(team); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "unique") {
			http.Error(w, `{"error":"team name already exists"}`, http.StatusConflict)
			return
		}
		slog.Error("create team", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(team)
}

func (h *TeamHandlers) getTeam(w http.ResponseWriter, _ *http.Request, id string) {
	team, err := h.teamStore.Get(id)
	if err != nil {
		slog.Error("get team", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if team == nil {
		http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
		return
	}

	mc, _ := h.teamStore.MemberCount(id)
	ac, _ := h.teamStore.AgentCount(id)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":           team.ID,
		"name":         team.Name,
		"description":  team.Description,
		"created_at":   team.CreatedAt,
		"updated_at":   team.UpdatedAt,
		"member_count": mc,
		"agent_count":  ac,
	})
}

func (h *TeamHandlers) updateTeam(w http.ResponseWriter, r *http.Request, id string) {
	team, err := h.teamStore.Get(id)
	if err != nil {
		slog.Error("get team for update", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if team == nil {
		http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}
	if req.Name != nil {
		if *req.Name == "" {
			http.Error(w, `{"error":"name cannot be empty"}`, http.StatusBadRequest)
			return
		}
		if len(*req.Name) > 100 {
			http.Error(w, `{"error":"name must be 100 chars or less"}`, http.StatusBadRequest)
			return
		}
		team.Name = *req.Name
	}
	if req.Description != nil {
		team.Description = *req.Description
	}

	if err := h.teamStore.Update(team); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") || strings.Contains(err.Error(), "unique") {
			http.Error(w, `{"error":"team name already exists"}`, http.StatusConflict)
			return
		}
		slog.Error("update team", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(team)
}

func (h *TeamHandlers) deleteTeam(w http.ResponseWriter, _ *http.Request, id string) {
	if err := h.teamStore.Delete(id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
			return
		}
		if strings.Contains(err.Error(), "cannot delete") {
			// Safe: use json.Marshal for the error message to prevent injection
			errMsg, _ := json.Marshal(err.Error())
			http.Error(w, `{"error":`+string(errMsg)+`}`, http.StatusConflict)
			return
		}
		slog.Error("delete team", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Membership ---

func (h *TeamHandlers) handleMembers(w http.ResponseWriter, r *http.Request, teamID string) {
	switch r.Method {
	case http.MethodGet:
		h.listMembers(w, r, teamID)
	case http.MethodPost:
		h.addMember(w, r, teamID)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *TeamHandlers) handleMemberByID(w http.ResponseWriter, r *http.Request, teamID, userID string) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	h.removeMember(w, r, teamID, userID)
}

func (h *TeamHandlers) listMembers(w http.ResponseWriter, _ *http.Request, teamID string) {
	team, err := h.teamStore.Get(teamID)
	if err != nil || team == nil {
		http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
		return
	}

	members, err := h.teamStore.GetMembers(teamID)
	if err != nil {
		slog.Error("list members", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if members == nil {
		members = []*proxyauth.User{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(members)
}

func (h *TeamHandlers) addMember(w http.ResponseWriter, r *http.Request, teamID string) {
	team, err := h.teamStore.Get(teamID)
	if err != nil || team == nil {
		http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
		return
	}

	var req struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}
	if req.UserID == "" {
		http.Error(w, `{"error":"user_id is required"}`, http.StatusBadRequest)
		return
	}

	// Verify user exists
	user, err := h.userStore.GetByID(req.UserID)
	if err != nil || user == nil {
		http.Error(w, `{"error":"user not found"}`, http.StatusNotFound)
		return
	}

	if err := h.teamStore.AddMember(teamID, req.UserID); err != nil {
		slog.Error("add member", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *TeamHandlers) removeMember(w http.ResponseWriter, _ *http.Request, teamID, userID string) {
	if err := h.teamStore.RemoveMember(teamID, userID); err != nil {
		slog.Error("remove member", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Budget ---

func (h *TeamHandlers) handleBudget(w http.ResponseWriter, r *http.Request, teamID string) {
	if h.teamBudgetStore == nil {
		http.Error(w, `{"error":"team budgets not configured"}`, http.StatusNotImplemented)
		return
	}

	// Verify team exists
	team, err := h.teamStore.Get(teamID)
	if err != nil || team == nil {
		http.Error(w, `{"error":"team not found"}`, http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getBudget(w, teamID)
	case http.MethodPut:
		h.upsertBudget(w, r, teamID)
	case http.MethodDelete:
		h.deleteBudget(w, teamID)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (h *TeamHandlers) getBudget(w http.ResponseWriter, teamID string) {
	budget, err := h.teamBudgetStore.Get(teamID)
	if err != nil {
		slog.Error("get team budget", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if budget == nil {
		// No budget configured — return zeroes
		budget = &proxyauth.TeamBudget{TeamID: teamID, ResetMode: "rolling", Action: "block"}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(budget)
}

func (h *TeamHandlers) upsertBudget(w http.ResponseWriter, r *http.Request, teamID string) {
	var req struct {
		DailyUSD   *float64 `json:"daily_usd"`
		WeeklyUSD  *float64 `json:"weekly_usd"`
		MonthlyUSD *float64 `json:"monthly_usd"`
		ResetMode  *string  `json:"reset_mode"`
		Action     *string  `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}

	// Validate non-negative budget values
	if req.DailyUSD != nil && *req.DailyUSD < 0 {
		http.Error(w, `{"error":"daily_usd must be non-negative"}`, http.StatusBadRequest)
		return
	}
	if req.WeeklyUSD != nil && *req.WeeklyUSD < 0 {
		http.Error(w, `{"error":"weekly_usd must be non-negative"}`, http.StatusBadRequest)
		return
	}
	if req.MonthlyUSD != nil && *req.MonthlyUSD < 0 {
		http.Error(w, `{"error":"monthly_usd must be non-negative"}`, http.StatusBadRequest)
		return
	}
	// Validate reset_mode
	if req.ResetMode != nil && *req.ResetMode != "rolling" && *req.ResetMode != "calendar" {
		http.Error(w, `{"error":"reset_mode must be 'rolling' or 'calendar'"}`, http.StatusBadRequest)
		return
	}
	// Validate action
	if req.Action != nil && *req.Action != "block" && *req.Action != "defer" {
		http.Error(w, `{"error":"action must be 'block' or 'defer'"}`, http.StatusBadRequest)
		return
	}

	// Get existing or create new
	budget, _ := h.teamBudgetStore.Get(teamID)
	if budget == nil {
		budget = &proxyauth.TeamBudget{TeamID: teamID, ResetMode: "rolling", Action: "block"}
	}
	if req.DailyUSD != nil {
		budget.DailyUSD = *req.DailyUSD
	}
	if req.WeeklyUSD != nil {
		budget.WeeklyUSD = *req.WeeklyUSD
	}
	if req.MonthlyUSD != nil {
		budget.MonthlyUSD = *req.MonthlyUSD
	}
	if req.ResetMode != nil {
		budget.ResetMode = *req.ResetMode
	}
	if req.Action != nil {
		budget.Action = *req.Action
	}

	if err := h.teamBudgetStore.Upsert(budget); err != nil {
		slog.Error("upsert team budget", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(budget)
}

func (h *TeamHandlers) deleteBudget(w http.ResponseWriter, teamID string) {
	if err := h.teamBudgetStore.Delete(teamID); err != nil {
		slog.Error("delete team budget", "error", err)
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
