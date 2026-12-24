package baseline

import "time"

// Baseline holds learned behavioral patterns for an (agent, tool) pair.
type Baseline struct {
	// Rate baseline (EWMA)
	MeanCallsPerHour   float64   `json:"meanCallsPerHour"`
	StdDevCallsPerHour float64   `json:"stdDevCallsPerHour"`
	LastUpdateAt       time.Time `json:"lastUpdateAt"`

	// Argument pattern baseline
	KnownArgFields map[string]bool     `json:"knownArgFields"`
	KnownArgValues map[string][]string `json:"knownArgValues"` // top 20 values per field

	// Timing baseline
	ActiveHours [24]bool `json:"activeHours"`
	ActiveDays  [7]bool  `json:"activeDays"`

	// Error baseline
	MeanErrorRate float64 `json:"meanErrorRate"`

	// Signal baseline
	MeanSignalsPerHour float64 `json:"meanSignalsPerHour"`

	// Model-specific baselines (only for model call observations)
	MeanTokensPerCall float64 `json:"meanTokensPerCall,omitempty"`
	MeanCostPerCall   float64 `json:"meanCostPerCall,omitempty"`

	// Outcome tracking for drift scoring (Phase 3A)
	MeanSuccessRate    float64 `json:"meanSuccessRate"`
	RecentCallRate     float64 `json:"recentCallRate"`     // current calls/hour estimate
	RecentSuccessRate  float64 `json:"recentSuccessRate"`  // current success rate (rolling)
	RecentSuccessCount int     `json:"recentSuccessCount"` // successes in recent window
	RecentTotalCount   int     `json:"recentTotalCount"`   // total in recent window

	// Status
	SampleCount    int       `json:"sampleCount"`
	BaselineReady  bool      `json:"baselineReady"`
	BaselineSource string    `json:"baselineSource,omitempty"` // "default" (from profile) or "learned" (from real data)
	CreatedAt      time.Time `json:"createdAt"`
	LastSeen       time.Time `json:"lastSeen"`
}

// ServerHealth tracks latency and error rates for an upstream MCP server.
type ServerHealth struct {
	Name             string  `json:"name"`
	MeanLatencyMs    float64 `json:"meanLatencyMs"`
	CurrentLatencyMs float64 `json:"currentLatencyMs"`
	ErrorRate        float64 `json:"errorRate"`
	Status           string  `json:"status"` // healthy, degraded, down
	SampleCount      int     `json:"sampleCount"`
}

// Drift stages
const (
	StageBuilding = "building"
	StageShadow   = "shadow"
	StageActive   = "active"
)

// DriftDimension holds a single drift dimension's score and context.
type DriftDimension struct {
	Name     string  `json:"name"`     // tool_distribution, outcome, volume
	Score    float64 `json:"score"`    // normalized [0, 1]
	Band     string  `json:"band"`     // NOMINAL, ELEVATED, HIGH, CRITICAL
	Current  float64 `json:"current"`  // current observed value
	Baseline float64 `json:"baseline"` // baseline reference value
}

// ToolDrift holds drift scores for a single tool.
type ToolDrift struct {
	Tool        string           `json:"tool"`
	Dimensions  []DriftDimension `json:"dimensions"`
	Composite   float64          `json:"composite"`
	Band        string           `json:"band"`
	Stage       string           `json:"stage"`
	SampleCount int              `json:"sample_count"`
}

// TopMover represents a tool whose frequency shifted most in the distribution.
type TopMover struct {
	Tool  string  `json:"tool"`
	Delta float64 `json:"delta"` // positive = increased, negative = decreased
}

// AgentDrift holds the aggregate drift scores for an agent.
type AgentDrift struct {
	AgentID        string           `json:"agent_id"`
	Composite      float64          `json:"composite"`
	Band           string           `json:"band"`
	TriggeringType string           `json:"triggering_type"`
	Stage          string           `json:"stage"`
	Dimensions     []DriftDimension `json:"dimensions"`
	TopMovers      []TopMover       `json:"top_movers,omitempty"` // tools that shifted most in distribution
	PerTool        []ToolDrift      `json:"per_tool"`
	ToolCount      int              `json:"tool_count"`
	ActiveCount    int              `json:"active_count"`
	ShadowCount    int              `json:"shadow_count"`
	BuildingCount  int              `json:"building_count"`
}

// TransitionMatrix tracks tool call ordering (Markov transitions) for sequence drift.
type TransitionMatrix struct {
	Counts      map[string]map[string]int `json:"counts"`       // from → to → count
	TotalFrom   map[string]int            `json:"total_from"`   // from → total outgoing
	SampleCount int                       `json:"sample_count"` // total transitions
	LastTool    string                    `json:"last_tool"`    // most recent tool
}

// TransitionDistribution holds EWMA-smoothed baseline transition probabilities.
type TransitionDistribution struct {
	Probabilities map[string]map[string]float64 `json:"probabilities"` // from → to → P(to|from)
	SampleCount   int                           `json:"sample_count"`
}

// RiskHistogram tracks call distribution across risk tiers for an agent.
type RiskHistogram struct {
	Counts    map[string]int `json:"counts"` // riskTier → count (LOW, SENSITIVE, DESTRUCTIVE)
	Total     int            `json:"total"`
	WindowEnd time.Time      `json:"window_end"`
}

// RiskDistribution holds EWMA-smoothed baseline risk tier distribution.
type RiskDistribution struct {
	Frequencies map[string]float64 `json:"frequencies"` // riskTier → proportion
	SampleCount int                `json:"sample_count"`
}

// ToolHistogram tracks tool call distribution for an agent in a rolling window.
type ToolHistogram struct {
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
	WindowEnd time.Time      `json:"window_end"`
}

// ToolDistribution holds the EWMA-smoothed baseline distribution.
type ToolDistribution struct {
	Frequencies map[string]float64 `json:"frequencies"`
	SampleCount int                `json:"sample_count"`
}

const (
	// AlphaResponsive is EWMA alpha during first 24h (responsive to new data).
	AlphaResponsive = 0.3
	// AlphaStable is EWMA alpha after 24h (stable, drift-resistant).
	AlphaStable = 0.1

	// MinSamplesForBaseline is the minimum observations before baseline is ready.
	MinSamplesForBaseline = 50
	// MinHoursForBaseline is the minimum hours of observation.
	MinHoursForBaseline = 24

	// DeviationThreshold is the default z-score threshold for anomaly detection.
	DeviationThreshold = 3.0

	// MaxKnownValues is the max tracked unique values per argument field.
	MaxKnownValues = 20
)
