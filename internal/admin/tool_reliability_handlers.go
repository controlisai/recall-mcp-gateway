package admin

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/audit"
)

// ToolReliabilityHandlers serves tool reliability analysis endpoints.
type ToolReliabilityHandlers struct {
	auditor audit.AuditStore
}

// NewToolReliabilityHandlers creates tool reliability handlers.
func NewToolReliabilityHandlers(auditor audit.AuditStore) *ToolReliabilityHandlers {
	return &ToolReliabilityHandlers{auditor: auditor}
}

// RegisterRoutes mounts tool reliability routes.
func (h *ToolReliabilityHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/admin/v1/tool-reliability/", h.handleToolReliability)
}

type toolReliabilityResult struct {
	Server     string                `json:"server"`
	Tools      []toolReliabilityRow  `json:"tools"`
	AllHealthy bool                  `json:"allHealthy"`
	Stage      string                `json:"stage"`
}

type toolReliabilityRow struct {
	Tool           string  `json:"tool"`
	TotalCalls     int     `json:"totalCalls"`
	GlobalFailRate float64 `json:"globalFailRate"`
	Verdict        string  `json:"verdict"` // healthy, tool_issue, agent_issue
	OutlierAgent   string  `json:"outlierAgent,omitempty"`
	OutlierRate    float64 `json:"outlierRate,omitempty"`
}

func (h *ToolReliabilityHandlers) handleToolReliability(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	serverName := strings.TrimPrefix(r.URL.Path, "/admin/v1/tool-reliability/")
	if serverName == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "server name required"})
		return
	}

	from := time.Now().Add(-24 * time.Hour)
	entries := h.auditor.Search(audit.SearchFilter{
		Server: serverName,
		From:   from,
		Limit:  5000,
	})

	// Group by tool → per-agent counts
	type agentCounts struct {
		total   int
		failures int
	}
	type toolData struct {
		total    int
		failures int
		byAgent  map[string]*agentCounts
	}

	tools := make(map[string]*toolData)
	for _, e := range entries {
		if e.Tool == "" || e.Tool == "tools/list" || e.CallType == "model" {
			continue
		}
		td := tools[e.Tool]
		if td == nil {
			td = &toolData{byAgent: make(map[string]*agentCounts)}
			tools[e.Tool] = td
		}
		td.total++
		isFail := e.OutcomeStatus == "FAILURE" || e.OutcomeStatus == "ERROR"
		if isFail {
			td.failures++
		}
		ac := td.byAgent[e.AgentID]
		if ac == nil {
			ac = &agentCounts{}
			td.byAgent[e.AgentID] = ac
		}
		ac.total++
		if isFail {
			ac.failures++
		}
	}

	// Compute verdicts
	var rows []toolReliabilityRow
	allHealthy := true
	building := false

	for toolName, td := range tools {
		if td.total < 50 {
			building = true
		}
		globalRate := float64(td.failures) / float64(td.total)
		if globalRate < 0.05 {
			continue // healthy, skip
		}
		allHealthy = false

		// Compute per-agent rates and find outlier
		var rates []float64
		outlierAgent := ""
		outlierRate := 0.0
		for agentID, ac := range td.byAgent {
			if ac.total < 3 {
				continue // not enough data
			}
			rate := float64(ac.failures) / float64(ac.total)
			rates = append(rates, rate)
			if rate > outlierRate {
				outlierRate = rate
				outlierAgent = agentID
			}
		}

		verdict := "tool_issue"
		if len(rates) >= 2 {
			sd := stddev(rates)
			if sd > 0.15 {
				verdict = "agent_issue"
			}
		}

		row := toolReliabilityRow{
			Tool:           toolName,
			TotalCalls:     td.total,
			GlobalFailRate: globalRate,
			Verdict:        verdict,
		}
		if verdict == "agent_issue" && outlierAgent != "" {
			row.OutlierAgent = outlierAgent
			row.OutlierRate = outlierRate
		}
		rows = append(rows, row)
	}

	if rows == nil {
		rows = []toolReliabilityRow{}
	}

	stage := "active"
	if building {
		stage = "building"
	}

	json.NewEncoder(w).Encode(toolReliabilityResult{
		Server:     serverName,
		Tools:      rows,
		AllHealthy: allHealthy,
		Stage:      stage,
	})
}

func stddev(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	mean := 0.0
	for _, v := range vals {
		mean += v
	}
	mean /= float64(len(vals))
	variance := 0.0
	for _, v := range vals {
		d := v - mean
		variance += d * d
	}
	variance /= float64(len(vals))
	return math.Sqrt(variance)
}
