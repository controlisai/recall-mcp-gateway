package admin

import (
	"encoding/json"
	"net/http"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// EvalsHandlers serves aggregate eval endpoints.
type EvalsHandlers struct {
	auditor       audit.AuditStore
	agentProvider AgentProvider
}

// NewEvalsHandlers creates aggregate eval handlers.
func NewEvalsHandlers(auditor audit.AuditStore, agentProvider AgentProvider) *EvalsHandlers {
	return &EvalsHandlers{auditor: auditor, agentProvider: agentProvider}
}

// RegisterRoutes mounts eval endpoints.
func (h *EvalsHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/evals/decision-quality-summary", h.handleDecisionQualitySummary)
}

type agentQuality struct {
	AgentID  string  `json:"agent_id"`
	Accuracy float64 `json:"accuracy"`
	Total    int     `json:"total"`
}

func (h *EvalsHandlers) handleDecisionQualitySummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	pseudoSet := map[string]bool{"system": true, "unauthorized": true, "anonymous": true}

	// Single search, group by agent in memory
	allEntries := h.auditor.Search(audit.SearchFilter{Limit: 10000})

	type agentData struct {
		tp, fp, tn, fn, total int
		successTools          map[string]int
	}
	agentMap := make(map[string]*agentData)

	// First pass: build success tool maps per agent
	for _, e := range allEntries {
		if pseudoSet[e.AgentID] || e.CallType == "model" || e.Tool == "" {
			continue
		}
		ad := agentMap[e.AgentID]
		if ad == nil {
			ad = &agentData{successTools: make(map[string]int)}
			agentMap[e.AgentID] = ad
		}
		if e.Decision == "allow" && e.OutcomeStatus == "SUCCESS" {
			ad.successTools[e.Tool]++
		}
	}

	// Second pass: compute TP/FP/TN/FN per agent
	for _, e := range allEntries {
		if pseudoSet[e.AgentID] || e.CallType == "model" || e.Tool == "" || e.Tool == "tools/list" || e.Decision == "" {
			continue
		}
		ad := agentMap[e.AgentID]
		if ad == nil {
			continue
		}
		ad.total++
		switch e.Decision {
		case "allow":
			if e.OutcomeStatus == "FAILURE" || e.OutcomeStatus == "ERROR" {
				ad.fn++
			} else {
				ad.tp++
			}
		case "block", "rate_limited":
			if ad.successTools[e.Tool] > 0 {
				ad.fp++
			} else {
				ad.tn++
			}
		}
	}

	totalDecisions := 0
	totalTP, totalFP, totalTN, totalFN := 0, 0, 0, 0
	var perAgent []agentQuality

	for agentID, ad := range agentMap {
		totalDecisions += ad.total
		totalTP += ad.tp
		totalFP += ad.fp
		totalTN += ad.tn
		totalFN += ad.fn
		if ad.total > 0 {
			perAgent = append(perAgent, agentQuality{
				AgentID:  agentID,
				Accuracy: float64(ad.tp+ad.tn) / float64(ad.total),
				Total:    ad.total,
			})
		}
	}

	stage := "active"
	if totalDecisions < 100 {
		stage = "building"
	}

	accuracy := 0.0
	fpRate := 0.0
	fnRate := 0.0
	if totalDecisions > 0 {
		accuracy = float64(totalTP+totalTN) / float64(totalDecisions)
	}
	totalBlocks := totalTN + totalFP
	if totalBlocks > 0 {
		fpRate = float64(totalFP) / float64(totalBlocks)
	}
	totalAllows := totalTP + totalFN
	if totalAllows > 0 {
		fnRate = float64(totalFN) / float64(totalAllows)
	}

	if perAgent == nil {
		perAgent = []agentQuality{}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"total_decisions":     totalDecisions,
		"accuracy":            accuracy,
		"false_positive_rate": fpRate,
		"false_negative_rate": fnRate,
		"friction_score":      0, // system-wide friction needs rule-level analysis
		"stage":               stage,
		"per_agent":           perAgent,
	})
}
