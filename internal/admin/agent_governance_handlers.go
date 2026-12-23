package admin

import (
	"encoding/json"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/alerts"
	"github.com/controlisai/recall-mcp-gateway/internal/audit"
	"github.com/controlisai/recall-mcp-gateway/internal/baseline"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
	"github.com/controlisai/recall-mcp-gateway/internal/detect"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
	"github.com/controlisai/recall-mcp-gateway/internal/proxy"
)

// GovernanceDeps holds dependencies for agent governance endpoints.
type GovernanceDeps struct {
	Profiler      *detect.Profiler
	RuleEngine    *rules.Engine
	Tracker       *baseline.Tracker
	Auditor       audit.AuditStore
	AgentProvider AgentProvider
	// Phase 1 observability: detection features
	ErrorAnalyzer    *detect.ErrorAnalyzer
	DataFlowTracker  *detect.DataFlowTracker
	AlertDetector    *alerts.Detector
	History          *proxy.HistoryBuffer
	WorkflowDetector *detect.WorkflowDetector
	// Phase 2: safety rails
	SafetyMonitor *detect.SafetyMonitor
}

// SetGovernanceDeps wires governance dependencies into agent handlers.
func (h *AgentHandlers) SetGovernanceDeps(deps GovernanceDeps) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.govDeps = &deps
}

// handleGovernanceSubPath routes governance sub-paths from handleByID.
func (h *AgentHandlers) handleGovernanceSubPath(w http.ResponseWriter, r *http.Request, agentID, subPath string) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	if h.govDeps == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "governance dependencies not configured"})
		return
	}

	// Find the agent
	h.mu.RLock()
	var agent *config.AgentConfig
	for i := range h.agents {
		if h.agents[i].ID == agentID {
			a := h.agents[i]
			agent = &a
			break
		}
	}
	h.mu.RUnlock()
	if agent == nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "agent not found"})
		return
	}

	switch subPath {
	case "compliance":
		h.handleAgentCompliance(w, r, agent)
	case "risk-profile":
		h.handleRiskProfile(w, r, agent)
	case "coverage":
		h.handleCoverage(w, r, agent)
	case "drift":
		h.handleDrift(w, r, agent)
	case "error-correlations":
		h.handleErrorCorrelations(w, r, agent)
	case "data-flows":
		h.handleDataFlows(w, r, agent)
	case "workflows":
		h.handleAgentWorkflows(w, r, agent)
	case "decision-quality":
		h.handleDecisionQuality(w, r, agent)
	case "capability":
		h.handleCapabilityProfile(w, r, agent)
	case "safety-rails":
		h.handleSafetyRails(w, r, agent)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// --- Per-Agent Compliance (Item 2) ---

func (h *AgentHandlers) handleAgentCompliance(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	score, band, components := h.computeAgentCompliance(agent)

	var trend []audit.DailyScore
	if sqlStore, ok := h.govDeps.Auditor.(*audit.SQLiteStore); ok {
		trend = sqlStore.AgentComplianceTrend(agent.ID, 7)
	}

	checks := h.agentOpsChecks(agent)

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id":   agent.ID,
		"score":      score,
		"band":       band,
		"components": components,
		"checks":     checks,
		"trend":      trend,
	})
}

func (h *AgentHandlers) computeAgentCompliance(agent *config.AgentConfig) (int, string, audit.AgentComplianceComponents) {
	deps := h.govDeps

	// Pillar 1: Tool Governance (400 pts) — weighted by governance dimensions
	toolGovScore := 0
	if deps.Profiler != nil {
		totalWeight := 0.0
		governedWeight := 0.0
		for _, p := range deps.Profiler.AllProfiles() {
			if !agent.HasServerAccess(p.Server) {
				continue
			}
			w := governanceWeight(p)
			if w == 0 {
				continue // LOW tools don't penalize
			}
			totalWeight += w
			covered, _ := agentHasCoverageShared(deps.RuleEngine, *agent, p.Name)
			if covered {
				governedWeight += w
			}
		}
		if totalWeight > 0 {
			toolGovScore = int(governedWeight / totalWeight * 400)
		}
	}

	// Pillar 2: Signal Safety (300 pts) — this agent's signal rate
	signalSafetyScore := 0
	agentEntries := deps.Auditor.Search(audit.SearchFilter{AgentID: agent.ID, Limit: 200})
	agentSignals := 0
	for _, e := range agentEntries {
		agentSignals += len(e.Signals)
	}
	if len(agentEntries) > 0 {
		rate := float64(agentSignals) / float64(len(agentEntries))
		if rate > 1 {
			rate = 1
		}
		signalSafetyScore = int((1.0 - rate) * 300)
	}

	// Pillar 3: Ops Readiness (300 pts) — 4 agent-specific checks at 75 pts each
	opsScore := 0
	checks := h.agentOpsChecks(agent)
	for _, v := range checks {
		if v {
			opsScore += 75
		}
	}

	score := toolGovScore + signalSafetyScore + opsScore
	if score > 1000 {
		score = 1000
	}

	band := complianceBand(score)

	return score, band, audit.AgentComplianceComponents{
		ToolGovernance: toolGovScore,
		SignalSafety:   signalSafetyScore,
		OpsReadiness:   opsScore,
	}
}

func (h *AgentHandlers) agentOpsChecks(agent *config.AgentConfig) map[string]bool {
	deps := h.govDeps
	checks := map[string]bool{}

	// Check 1: baselines active for this agent
	if deps.Tracker != nil {
		checks["baselines_active"] = deps.Tracker.HasBaseline(agent.ID)
	}
	// Check 2: auth configured
	checks["auth_configured"] = agent.TokenHash != "" || agent.AuthMethod != ""
	// Check 3: budget configured
	checks["budget_configured"] = agent.Budget != nil && (agent.Budget.DailyUSD > 0 || agent.Budget.MonthlyUSD > 0)
	// Check 4: server access scoped
	checks["server_access_scoped"] = len(agent.AllowedServers) > 0 || len(agent.BlockedTools) > 0

	return checks
}

// governanceWeight returns the weighted importance for compliance denominator.
func governanceWeight(p *detect.ToolProfile) float64 {
	switch p.RiskTier {
	case "DESTRUCTIVE":
		return 3
	case "SENSITIVE":
		if p.BlastRadius == "HIGH" || p.BlastRadius == "CRITICAL" ||
			p.DataSensitivity == "PII" || p.DataSensitivity == "PHI" {
			return 2
		}
		return 1
	default:
		return 0
	}
}

func complianceBand(score int) string {
	if score > 800 {
		return "HEALTHY"
	}
	if score > 500 {
		return "DEGRADED"
	}
	if score > 200 {
		return "AT_RISK"
	}
	return "CRITICAL"
}

// RecordAllAgentCompliance computes and persists compliance scores for all agents.
// Called periodically (every 5 minutes) from main.go — not on every GET.
func (h *AgentHandlers) RecordAllAgentCompliance() {
	if h.govDeps == nil {
		return
	}
	sqlStore, ok := h.govDeps.Auditor.(*audit.SQLiteStore)
	if !ok {
		return
	}
	h.mu.RLock()
	agents := make([]config.AgentConfig, len(h.agents))
	copy(agents, h.agents)
	h.mu.RUnlock()

	for _, a := range agents {
		if a.ID == "system" || a.ID == "unauthorized" || a.ID == "anonymous" {
			continue
		}
		score, band, components := h.computeAgentCompliance(&a)
		sqlStore.RecordAgentComplianceScore(a.ID, score, band, components)
	}
}

// --- Tool Governance Risk Profile (Item 3 endpoint) ---

func (h *AgentHandlers) handleRiskProfile(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps

	type toolWithAuthority struct {
		detect.ToolProfile
		AuthorityRequirement string `json:"authorityRequirement"`
	}

	var agentTools []toolWithAuthority
	byRisk := map[string]int{}
	byBlastRadius := map[string]int{}
	byDataSens := map[string]int{}
	byAuthority := map[string]int{}
	reversibleCount := 0
	irreversibleCount := 0

	if deps.Profiler != nil {
		for _, p := range deps.Profiler.AllProfiles() {
			if !agent.HasServerAccess(p.Server) {
				continue
			}
			auth := computeAuthorityRequirement(p.Name, deps.RuleEngine.Rules())
			agentTools = append(agentTools, toolWithAuthority{
				ToolProfile:          *p,
				AuthorityRequirement: auth,
			})
			byRisk[p.RiskTier]++
			byBlastRadius[p.BlastRadius]++
			byDataSens[p.DataSensitivity]++
			byAuthority[auth]++
			if p.Reversible {
				reversibleCount++
			} else {
				irreversibleCount++
			}
		}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id": agent.ID,
		"tools":    agentTools,
		"summary": map[string]any{
			"byRisk":            byRisk,
			"byBlastRadius":     byBlastRadius,
			"reversibleCount":   reversibleCount,
			"irreversibleCount": irreversibleCount,
			"byDataSensitivity": byDataSens,
			"byAuthority":       byAuthority,
		},
	})
}

// computeAuthorityRequirement derives authority from rules at query time.
func computeAuthorityRequirement(toolName string, ruleList []config.RuleConfig) string {
	for _, r := range ruleList {
		if r.Tool == "*" {
			continue
		}
		if !rules.MatchToolGlob(r.Tool, toolName) {
			continue
		}
		if r.Action == "require_approval" {
			return "ALWAYS"
		}
		if r.Action == "require_consent" {
			return "CONDITIONAL"
		}
	}
	return "NONE"
}

// --- Governance Coverage (Item 4) ---

type coverageDetail struct {
	Name               string `json:"name"`
	Server             string `json:"server"`
	RiskLevel          string `json:"riskLevel"`
	RiskTier           string `json:"riskTier,omitempty"`
	DataSensitivity    string `json:"dataSensitivity,omitempty"`
	Governed           bool   `json:"governed"`
	Route              string `json:"route,omitempty"`
}

func (h *AgentHandlers) handleCoverage(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps

	var accessible, governed, ungoverned []coverageDetail
	// Track critical/high tools for risk-weighted coverage
	totalCritical := 0
	governedCritical := 0
	// Track weights for improvement estimate
	totalWeight := 0.0
	governedWeight := 0.0

	if deps.Profiler != nil {
		for _, p := range deps.Profiler.AllProfiles() {
			if !agent.HasServerAccess(p.Server) {
				continue
			}
			covered, route := agentHasCoverageShared(deps.RuleEngine, *agent, p.Name)
			detail := coverageDetail{
				Name:               p.Name,
				Server:             p.Server,
				RiskLevel:          p.RiskLevel,
				RiskTier: p.RiskTier,
				DataSensitivity:    p.DataSensitivity,
				Governed:           covered,
				Route:              route,
			}
			accessible = append(accessible, detail)

			w := governanceWeight(p)
			totalWeight += w
			if covered {
				governed = append(governed, detail)
				governedWeight += w
			} else {
				ungoverned = append(ungoverned, detail)
			}

			if p.RiskTier == "DESTRUCTIVE" || p.RiskTier == "SENSITIVE" {
				totalCritical++
				if covered {
					governedCritical++
				}
			}
		}
	}

	// High-risk ungoverned — filtered by governance classification (DESTRUCTIVE + SENSITIVE)
	var highRiskUngoverned []coverageDetail
	ungovernedWeight := 0.0
	for _, u := range ungoverned {
		if u.RiskTier == "DESTRUCTIVE" || u.RiskTier == "SENSITIVE" {
			highRiskUngoverned = append(highRiskUngoverned, u)
		}
		// Sum ungoverned weight for improvement estimate
		for _, p := range deps.Profiler.AllProfiles() {
			if p.Name == u.Name && p.Server == u.Server {
				ungovernedWeight += governanceWeight(p)
				break
			}
		}
	}

	// Compliance improvement estimate: if all ungoverned tools got rules
	estimatedImprovement := 0
	if totalWeight > 0 {
		estimatedImprovement = int(ungovernedWeight / totalWeight * 400)
	}

	// Risk-weighted coverage
	criticalCoveragePct := 0.0
	if totalCritical > 0 {
		criticalCoveragePct = float64(governedCritical) / float64(totalCritical) * 100
	}

	// Called but ungoverned tools from this agent's audit entries
	var calledUngoverned []string
	agentRecentEntries := deps.Auditor.Search(audit.SearchFilter{AgentID: agent.ID, Limit: 200})
	calledTools := make(map[string]bool)
	for _, e := range agentRecentEntries {
		if e.Tool == "" || e.Tool == "tools/list" {
			continue
		}
		calledTools[e.Tool] = true
	}
	for toolName := range calledTools {
		covered, _ := agentHasCoverageShared(deps.RuleEngine, *agent, toolName)
		if !covered {
			calledUngoverned = append(calledUngoverned, toolName)
		}
	}

	totalAccessible := len(accessible)
	coveragePct := 0.0
	if totalAccessible > 0 {
		coveragePct = float64(len(governed)) / float64(totalAccessible) * 100
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id":               agent.ID,
		"total_accessible":       totalAccessible,
		"governed_count":         len(governed),
		"ungoverned_count":       len(ungoverned),
		"coverage_pct":           coveragePct,
		"critical_total":         totalCritical,
		"critical_governed":      governedCritical,
		"critical_coverage_pct":  criticalCoveragePct,
		"estimated_improvement":  estimatedImprovement,
		"high_risk_ungoverned":   highRiskUngoverned,
		"called_ungoverned":      calledUngoverned,
		"governed":               governed,
		"ungoverned":             ungoverned,
	})
}

// --- Drift Scoring (Item 5 endpoint) ---

func (h *AgentHandlers) handleDrift(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	if h.govDeps.Tracker == nil {
		json.NewEncoder(w).Encode(baseline.AgentDrift{
			AgentID: agent.ID,
			Band:    "NOMINAL",
			Stage:   baseline.StageBuilding,
		})
		return
	}

	drift := h.govDeps.Tracker.AgentDrift(agent.ID)
	json.NewEncoder(w).Encode(drift)
}

// --- Error Correlations (Phase 1 — surfaces C3) ---

func (h *AgentHandlers) handleErrorCorrelations(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps
	if deps.ErrorAnalyzer == nil || deps.History == nil {
		json.NewEncoder(w).Encode(map[string]any{
			"agent_id": agent.ID,
			"patterns": []any{},
		})
		return
	}

	// Re-analyze using this agent's history for agent-scoped correlations
	history := deps.History.Get(agent.ID)
	patterns := deps.ErrorAnalyzer.Analyze(history)
	if patterns == nil {
		patterns = []detect.ErrorPattern{}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id": agent.ID,
		"patterns": patterns,
	})
}

// --- Data Flows (Phase 1 — surfaces C4) ---

func (h *AgentHandlers) handleDataFlows(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps
	if deps.DataFlowTracker == nil {
		json.NewEncoder(w).Encode(map[string]any{
			"agent_id": agent.ID,
			"flows":    []any{},
		})
		return
	}

	// DataFlowTracker stores flows globally — filter by tools this agent has called
	allFlows := deps.DataFlowTracker.Flows()
	calledTools := make(map[string]bool)
	if deps.History != nil {
		for _, e := range deps.History.Get(agent.ID) {
			calledTools[e.Tool] = true
		}
	}

	var agentFlows []detect.DataFlow
	for _, f := range allFlows {
		if calledTools[f.EntryTool] {
			agentFlows = append(agentFlows, f)
		}
	}
	if agentFlows == nil {
		agentFlows = []detect.DataFlow{}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id": agent.ID,
		"flows":    agentFlows,
	})
}

// --- Agent Workflows (Phase 1 — surfaces C2) ---

func (h *AgentHandlers) handleAgentWorkflows(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps
	if deps.History == nil || deps.WorkflowDetector == nil {
		json.NewEncoder(w).Encode(map[string]any{
			"agent_id": agent.ID,
			"observed": []any{},
			"expected": [][]string{},
		})
		return
	}

	history := deps.History.Get(agent.ID)
	var observed []detect.WorkflowPattern
	if len(history) >= 5 {
		observed = detect.DiscoverWorkflows(history, 2, 4)
	}
	if observed == nil {
		observed = []detect.WorkflowPattern{}
	}

	expected := deps.WorkflowDetector.GetExpected(agent.ID)
	if expected == nil {
		expected = [][]string{}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id": agent.ID,
		"observed": observed,
		"expected": expected,
	})
}

// --- Decision Quality Eval (Phase 1 — E1) ---

func (h *AgentHandlers) handleDecisionQuality(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps

	// Get recent decisions with outcomes for this agent
	entries := deps.Auditor.Search(audit.SearchFilter{AgentID: agent.ID, Limit: 500})

	totalDecisions := 0
	truePositive := 0  // allowed + success
	falseNegative := 0 // allowed + failure/error
	trueNegative := 0  // blocked + (inferred correct)
	falsePositive := 0 // blocked but similar calls succeeded
	retried := 0       // blocked then same tool called again within 60s

	// Track successful tool calls for false positive detection
	successfulTools := make(map[string]int) // tool -> success count
	for _, e := range entries {
		if e.CallType == "model" {
			continue
		}
		if e.Decision == "allow" && e.OutcomeStatus == "SUCCESS" {
			successfulTools[e.Tool]++
		}
	}

	for _, e := range entries {
		if e.CallType == "model" || e.Tool == "" || e.Tool == "tools/list" {
			continue
		}
		if e.Decision == "" {
			continue
		}

		totalDecisions++

		switch e.Decision {
		case "allow":
			switch e.OutcomeStatus {
			case "SUCCESS":
				truePositive++
			case "FAILURE", "ERROR":
				falseNegative++
			default:
				truePositive++ // no outcome = assume correct
			}
		case "block", "rate_limited":
			// Check if this tool also succeeded for this agent (false positive signal)
			if successfulTools[e.Tool] > 0 {
				falsePositive++
			} else {
				trueNegative++
			}
		}
	}

	// Friction: count blocks that were retried (same tool within 60s)
	for i, e := range entries {
		if e.Decision != "block" && e.Decision != "rate_limited" {
			continue
		}
		for j := i + 1; j < len(entries) && j < i+10; j++ {
			if entries[j].Tool == e.Tool && entries[j].Timestamp.Sub(e.Timestamp).Abs() < 60*1000000000 {
				retried++
				break
			}
		}
	}

	stage := "active"
	if totalDecisions < 100 {
		stage = "building"
	}

	accuracy := 0.0
	fpRate := 0.0
	fnRate := 0.0
	frictionScore := 0.0
	totalBlocks := trueNegative + falsePositive

	if totalDecisions > 0 {
		accuracy = float64(truePositive+trueNegative) / float64(totalDecisions)
	}
	if totalBlocks > 0 {
		fpRate = float64(falsePositive) / float64(totalBlocks)
		frictionScore = float64(retried) / float64(totalBlocks)
	}
	totalAllows := truePositive + falseNegative
	if totalAllows > 0 {
		fnRate = float64(falseNegative) / float64(totalAllows)
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id":         agent.ID,
		"stage":            stage,
		"total_decisions":  totalDecisions,
		"accuracy":         accuracy,
		"false_positive_rate": fpRate,
		"false_negative_rate": fnRate,
		"friction_score":   frictionScore,
		"true_positive":    truePositive,
		"true_negative":    trueNegative,
		"false_positive":   falsePositive,
		"false_negative":   falseNegative,
		"total_blocks":     totalBlocks,
		"retried_blocks":   retried,
	})
}

// --- Capability Profile Eval (Phase 1 — E2) ---

func (h *AgentHandlers) handleCapabilityProfile(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	deps := h.govDeps

	entries := deps.Auditor.Search(audit.SearchFilter{AgentID: agent.ID, Limit: 500})

	// Build tool -> classification lookup
	toolCategory := make(map[string]string)
	toolRiskLevel := make(map[string]string)
	if deps.Profiler != nil {
		for _, p := range deps.Profiler.AllProfiles() {
			toolCategory[p.Name] = p.Category
			toolRiskLevel[p.Name] = p.RiskTier
		}
	}

	type catStats struct {
		Total   int `json:"total"`
		Success int `json:"success"`
	}

	byCategory := make(map[string]*catStats)
	byRiskLevel := make(map[string]*catStats)
	totalCalls := 0

	for _, e := range entries {
		if e.CallType == "model" || e.Tool == "" || e.Tool == "tools/list" {
			continue
		}
		if e.Decision != "allow" {
			continue
		}
		if e.OutcomeStatus == "" {
			continue
		}
		totalCalls++

		cat := toolCategory[e.Tool]
		if cat == "" {
			cat = "UNKNOWN"
		}
		risk := toolRiskLevel[e.Tool]
		if risk == "" {
			risk = "UNKNOWN"
		}

		if byCategory[cat] == nil {
			byCategory[cat] = &catStats{}
		}
		byCategory[cat].Total++
		if e.OutcomeStatus == "SUCCESS" {
			byCategory[cat].Success++
		}

		if byRiskLevel[risk] == nil {
			byRiskLevel[risk] = &catStats{}
		}
		byRiskLevel[risk].Total++
		if e.OutcomeStatus == "SUCCESS" {
			byRiskLevel[risk].Success++
		}
	}

	// Compute proficiency score (weighted by risk)
	riskWeights := map[string]float64{"LOW": 1, "SENSITIVE": 2, "DESTRUCTIVE": 3, "UNKNOWN": 1}
	totalWeight := 0.0
	weightedSuccess := 0.0
	for risk, stats := range byRiskLevel {
		if stats.Total < 5 {
			continue // need minimum calls
		}
		w := riskWeights[risk]
		if w == 0 {
			w = 1
		}
		totalWeight += w * float64(stats.Total)
		weightedSuccess += w * float64(stats.Success)
	}

	proficiency := 0
	if totalWeight > 0 {
		proficiency = int(weightedSuccess / totalWeight * 100)
	}

	stage := "active"
	if totalCalls < 20 {
		stage = "building"
	}

	// Convert to response format with rates
	type catResponse struct {
		Total       int     `json:"total"`
		Success     int     `json:"success"`
		SuccessRate float64 `json:"successRate"`
		Grade       string  `json:"grade"`
	}
	byCatResp := make(map[string]catResponse)
	for cat, stats := range byCategory {
		rate := 0.0
		if stats.Total > 0 {
			rate = float64(stats.Success) / float64(stats.Total)
		}
		grade := "untested"
		if stats.Total >= 5 {
			if rate >= 0.85 {
				grade = "strong"
			} else if rate >= 0.5 {
				grade = "moderate"
			} else {
				grade = "weak"
			}
		} else if stats.Total > 0 {
			grade = "building"
		}
		byCatResp[cat] = catResponse{Total: stats.Total, Success: stats.Success, SuccessRate: rate, Grade: grade}
	}
	byRiskResp := make(map[string]catResponse)
	for risk, stats := range byRiskLevel {
		rate := 0.0
		if stats.Total > 0 {
			rate = float64(stats.Success) / float64(stats.Total)
		}
		grade := "untested"
		if stats.Total >= 5 {
			if rate >= 0.85 {
				grade = "strong"
			} else if rate >= 0.5 {
				grade = "moderate"
			} else {
				grade = "weak"
			}
		} else if stats.Total > 0 {
			grade = "building"
		}
		byRiskResp[risk] = catResponse{Total: stats.Total, Success: stats.Success, SuccessRate: rate, Grade: grade}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"agent_id":      agent.ID,
		"stage":         stage,
		"total_calls":   totalCalls,
		"proficiency":   proficiency,
		"by_category":   byCatResp,
		"by_risk_level": byRiskResp,
	})
}

// --- Shared helper ---

// agentHasCoverageShared checks if an agent has governance coverage for a tool.
// Shared between compliance scoring and coverage metrics.
func agentHasCoverageShared(engine *rules.Engine, agent config.AgentConfig, toolName string) (bool, string) {
	for _, r := range engine.Rules() {
		if r.Tool == "*" {
			continue
		}
		if !rules.MatchToolGlob(r.Tool, toolName) {
			continue
		}
		if len(r.Agents) == 0 || containsStr(r.Agents, agent.ID) {
			return true, "rule"
		}
	}
	if containsStr(agent.BlockedTools, toolName) {
		return true, "blocked"
	}
	if containsStr(agent.AcknowledgedTools, toolName) {
		return true, "acknowledged"
	}
	return false, ""
}

// --- Safety Rails (Phase 2 — B1-B4) ---

func (h *AgentHandlers) handleSafetyRails(w http.ResponseWriter, _ *http.Request, agent *config.AgentConfig) {
	if h.govDeps.SafetyMonitor == nil {
		json.NewEncoder(w).Encode(detect.SafetyRailStatus{
			AgentID: agent.ID,
			Rails:   []detect.RailStatus{},
		})
		return
	}
	cfg := agent.EffectiveMonitoring()
	status := h.govDeps.SafetyMonitor.Status(agent.ID, cfg)
	json.NewEncoder(w).Encode(status)
}
