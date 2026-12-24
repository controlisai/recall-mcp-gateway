package admin

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
)

// RulesStatsHandlers serves policy effectiveness endpoints.
type RulesStatsHandlers struct {
	auditor    audit.AuditStore
	ruleEngine *rules.Engine
}

// NewRulesStatsHandlers creates rules stats handlers.
func NewRulesStatsHandlers(auditor audit.AuditStore, ruleEngine *rules.Engine) *RulesStatsHandlers {
	return &RulesStatsHandlers{auditor: auditor, ruleEngine: ruleEngine}
}

// RegisterRoutes mounts rules stats routes.
func (h *RulesStatsHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/stats/rules", h.handleRuleStats)
}

type ruleStatsResult struct {
	Rules   []ruleStat  `json:"rules"`
	Summary ruleSummary `json:"summary"`
}

type ruleStat struct {
	Index         int     `json:"index"`
	Tool          string  `json:"tool"`
	Action        string  `json:"action"`
	HitCount      int     `json:"hitCount"`
	LastMatchedAt string  `json:"lastMatchedAt,omitempty"`
	FrictionScore float64 `json:"frictionScore"`
	ApprovalRate  float64 `json:"approvalRate"`
	Status        string  `json:"status"` // ACTIVE, DEAD, HIGH_FRICTION
}

type ruleSummary struct {
	TotalRules    int     `json:"totalRules"`
	ActiveRules   int     `json:"activeRules"`
	DeadRules     int     `json:"deadRules"`
	HighFriction  int     `json:"highFriction"`
	GovernanceROI float64 `json:"governanceROI"`
}

func (h *RulesStatsHandlers) handleRuleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	// Parse time range
	fromStr := r.URL.Query().Get("from")
	fromDuration := 7 * 24 * time.Hour // default 7d
	switch fromStr {
	case "24h":
		fromDuration = 24 * time.Hour
	case "30d":
		fromDuration = 30 * 24 * time.Hour
	}
	from := time.Now().Add(-fromDuration)

	currentRules := h.ruleEngine.Rules()
	entries := h.auditor.Search(audit.SearchFilter{From: from, Limit: 10000})

	// Bucket by matched rule index
	type ruleHit struct {
		hitCount      int
		lastMatched   time.Time
		tool          string
		action        string
		blockRetries  int // blocks followed by retry
		totalBlocks   int
		approvals     int
		approvalTotal int
	}

	hits := make(map[int]*ruleHit)
	totalMatched := 0

	for _, e := range entries {
		if e.CallType == "model" {
			continue
		}
		if e.MatchedRuleIndex >= 0 {
			totalMatched++
			rh := hits[e.MatchedRuleIndex]
			if rh == nil {
				rh = &ruleHit{tool: e.MatchedRule, action: e.MatchedRuleAction}
				hits[e.MatchedRuleIndex] = rh
			}
			rh.hitCount++
			if e.Timestamp.After(rh.lastMatched) {
				rh.lastMatched = e.Timestamp
			}
			// Track blocks for friction
			if e.Decision == "block" || e.Decision == "rate_limited" {
				rh.totalBlocks++
			}
			// Track approvals
			if e.MatchedRuleAction == "require_approval" {
				rh.approvalTotal++
				if e.Decision == "allow" {
					rh.approvals++
				}
			}
		}
	}

	// Friction detection: for blocked entries, check if same agent+tool retried within 60s
	for _, e := range entries {
		if e.Decision != "block" && e.Decision != "rate_limited" {
			continue
		}
		if e.MatchedRuleIndex < 0 {
			continue
		}
		for _, e2 := range entries {
			if e2.AgentID == e.AgentID && e2.Tool == e.Tool && e2.RequestID != e.RequestID {
				if e2.Timestamp.After(e.Timestamp) && e2.Timestamp.Sub(e.Timestamp) < 60*time.Second {
					if rh := hits[e.MatchedRuleIndex]; rh != nil {
						rh.blockRetries++
					}
					break
				}
			}
		}
	}

	// Build per-rule stats
	deadThreshold := time.Now().Add(-30 * 24 * time.Hour)
	var stats []ruleStat
	activeCount, deadCount, frictionCount := 0, 0, 0

	for i, rule := range currentRules {
		if rule.Tool == "*" {
			continue // skip default rule
		}
		rh := hits[i]
		rs := ruleStat{
			Index:  i,
			Tool:   rule.Tool,
			Action: rule.Action,
		}

		if rh != nil {
			rs.HitCount = rh.hitCount
			if !rh.lastMatched.IsZero() {
				rs.LastMatchedAt = rh.lastMatched.UTC().Format(time.RFC3339)
			}
			if rh.totalBlocks > 0 {
				fs := float64(rh.blockRetries) / float64(rh.totalBlocks)
				if fs > 1.0 {
					fs = 1.0
				}
				rs.FrictionScore = fs
			}
			if rh.approvalTotal > 0 {
				rs.ApprovalRate = float64(rh.approvals) / float64(rh.approvalTotal)
			}
		}

		// Status
		if rh == nil || (rh.hitCount == 0 && rh.lastMatched.Before(deadThreshold)) {
			rs.Status = "DEAD"
			deadCount++
		} else if rs.FrictionScore > 0.8 {
			rs.Status = "HIGH_FRICTION"
			frictionCount++
			activeCount++
		} else {
			rs.Status = "ACTIVE"
			activeCount++
		}

		stats = append(stats, rs)
	}

	if stats == nil {
		stats = []ruleStat{}
	}

	totalRules := len(stats)
	roi := 0.0
	if len(entries) > 0 {
		roi = float64(totalMatched) / float64(len(entries))
	}

	json.NewEncoder(w).Encode(ruleStatsResult{
		Rules: stats,
		Summary: ruleSummary{
			TotalRules:    totalRules,
			ActiveRules:   activeCount,
			DeadRules:     deadCount,
			HighFriction:  frictionCount,
			GovernanceROI: roi,
		},
	})
}
