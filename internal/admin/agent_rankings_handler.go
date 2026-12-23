package admin

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

type agentRanking struct {
	AgentID         string  `json:"agentId"`
	Archetype       string  `json:"archetype"`
	GovernanceScore int     `json:"governanceScore"` // 0-1000
	CapabilityScore int     `json:"capabilityScore"` // 0-100
	DriftScore      float64 `json:"driftScore"`      // 0-1
	OverallScore    float64 `json:"overallScore"`
	Rank            int     `json:"rank"`
	Stage           string  `json:"stage"`
}

type agentRankingsResult struct {
	Rankings []agentRanking `json:"rankings"`
	Count    int            `json:"count"`
}

func (h *AgentHandlers) handleRankings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	if h.govDeps == nil {
		json.NewEncoder(w).Encode(agentRankingsResult{Rankings: []agentRanking{}, Count: 0})
		return
	}

	// Copy agent list under lock, release, then process (avoid holding lock during I/O)
	h.mu.RLock()
	agentsCopy := make([]config.AgentConfig, len(h.agents))
	copy(agentsCopy, h.agents)
	h.mu.RUnlock()

	agents := make([]agentRanking, 0)
	pseudoSet := map[string]bool{"system": true, "unauthorized": true, "anonymous": true}

	for _, a := range agentsCopy {
		if pseudoSet[a.ID] {
			continue
		}

		// Governance score (reuse existing compliance computation)
		govScore, _, _ := h.computeAgentCompliance(&a)

		// Drift score
		var driftComposite float64
		if h.govDeps.Tracker != nil {
			drift := h.govDeps.Tracker.AgentDrift(a.ID)
			driftComposite = drift.Composite
		}

		// Capability score (simplified — count success rate from recent entries)
		capScore := 0
		if h.govDeps.Auditor != nil {
			entries := h.govDeps.Auditor.Search(auditSearchFilter(a.ID))
			total, success := 0, 0
			for _, e := range entries {
				if e.CallType == "model" || e.Tool == "" || e.Tool == "tools/list" {
					continue
				}
				if e.Decision != "allow" || e.OutcomeStatus == "" {
					continue
				}
				total++
				if e.OutcomeStatus == "SUCCESS" {
					success++
				}
			}
			if total >= 5 {
				capScore = int(float64(success) / float64(total) * 100)
			}
		}

		stage := "active"
		if govScore == 0 && capScore == 0 {
			stage = "building"
		}

		// Weighted composite: governance 40% + capability 30% + stability 30% (inverse drift)
		govNorm := float64(govScore) / 10.0        // 0-1000 → 0-100
		driftInv := (1.0 - driftComposite) * 100   // lower drift = better stability
		overall := govNorm*0.40 + float64(capScore)*0.30 + driftInv*0.30

		agents = append(agents, agentRanking{
			AgentID:         a.ID,
			Archetype:       a.Archetype,
			GovernanceScore: govScore,
			CapabilityScore: capScore,
			DriftScore:      driftComposite,
			OverallScore:    overall,
			Stage:           stage,
		})
	}

	// Sort by overall score descending
	sort.Slice(agents, func(i, j int) bool {
		return agents[i].OverallScore > agents[j].OverallScore
	})
	for i := range agents {
		agents[i].Rank = i + 1
	}

	json.NewEncoder(w).Encode(agentRankingsResult{
		Rankings: agents,
		Count:    len(agents),
	})
}

// helper to create a search filter for an agent
func auditSearchFilter(agentID string) audit.SearchFilter {
	return audit.SearchFilter{AgentID: agentID, Limit: 200}
}
