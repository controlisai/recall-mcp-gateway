package baseline

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Observation is a single data point recorded by the tracker.
type Observation struct {
	AgentID       string
	Tool          string
	IsError       bool
	OutcomeStatus string // SUCCESS, FAILURE, ERROR, or "" (not applicable)
	SignalCount   int
	Args          map[string]any
	Timestamp     time.Time
	RiskTier      string // LOW, SENSITIVE, DESTRUCTIVE — from tool profiler
}

// Tracker maintains EWMA baselines per (agent, tool).
type Tracker struct {
	mu                 sync.RWMutex
	baselines          map[string]*Baseline       // key: "agent:tool"
	agentHistograms    map[string]*ToolHistogram   // key: agentID → current window histogram
	agentDistributions map[string]*ToolDistribution // key: agentID → baseline distribution
	// Phase 2: sequence drift (A1)
	agentTransitions         map[string]*TransitionMatrix       // key: agentID → current window
	agentTransitionBaselines map[string]*TransitionDistribution // key: agentID → EWMA baseline
	// Phase 2: risk distribution drift (A2)
	agentRiskHistograms    map[string]*RiskHistogram    // key: agentID → current window
	agentRiskDistributions map[string]*RiskDistribution // key: agentID → EWMA baseline
	startTime              time.Time
}

// NewTracker creates a new baseline tracker.
func NewTracker() *Tracker {
	return &Tracker{
		baselines:                make(map[string]*Baseline),
		agentHistograms:          make(map[string]*ToolHistogram),
		agentTransitions:         make(map[string]*TransitionMatrix),
		agentTransitionBaselines: make(map[string]*TransitionDistribution),
		agentRiskHistograms:      make(map[string]*RiskHistogram),
		agentRiskDistributions:   make(map[string]*RiskDistribution),
		agentDistributions: make(map[string]*ToolDistribution),
		startTime:          time.Now(),
	}
}

// Record processes an observation and updates the baseline.
func (t *Tracker) Record(obs Observation) {
	key := baselineKey(obs.AgentID, obs.Tool)

	t.mu.Lock()
	defer t.mu.Unlock()

	bl, ok := t.baselines[key]
	if !ok {
		bl = &Baseline{
			KnownArgFields: make(map[string]bool),
			KnownArgValues: make(map[string][]string),
			CreatedAt:      time.Now(),
		}
		t.baselines[key] = bl
	}

	bl.SampleCount++
	bl.LastUpdateAt = obs.Timestamp
	bl.LastSeen = time.Now()

	alpha := t.alpha(bl)

	// Update call rate (calls per hour, estimated from inter-arrival)
	if bl.SampleCount > 1 {
		hoursSinceStart := time.Since(bl.CreatedAt).Hours()
		if hoursSinceStart > 0 {
			currentRate := float64(bl.SampleCount) / hoursSinceStart
			bl.MeanCallsPerHour = ewma(bl.MeanCallsPerHour, currentRate, alpha)
			// Update stddev approximation
			deviation := math.Abs(currentRate - bl.MeanCallsPerHour)
			bl.StdDevCallsPerHour = ewma(bl.StdDevCallsPerHour, deviation, alpha)
		}
	}

	// Update error rate
	errorVal := 0.0
	if obs.IsError {
		errorVal = 1.0
	}
	bl.MeanErrorRate = ewma(bl.MeanErrorRate, errorVal, alpha)

	// Update signal rate
	bl.MeanSignalsPerHour = ewma(bl.MeanSignalsPerHour, float64(obs.SignalCount), alpha)

	// Track argument fields and values
	for k, v := range obs.Args {
		bl.KnownArgFields[k] = true
		strVal := fmt.Sprintf("%v", v)
		if len(bl.KnownArgValues[k]) < MaxKnownValues {
			if !containsStr(bl.KnownArgValues[k], strVal) {
				bl.KnownArgValues[k] = append(bl.KnownArgValues[k], strVal)
			}
		}
	}

	// Track active hours and days (UTC for consistency; dashboard converts to local)
	utc := obs.Timestamp.UTC()
	hour := utc.Hour()
	day := utc.Weekday()
	bl.ActiveHours[hour] = true
	bl.ActiveDays[day] = true

	// Update outcome tracking for drift scoring
	if obs.OutcomeStatus == "SUCCESS" || obs.OutcomeStatus == "FAILURE" || obs.OutcomeStatus == "ERROR" {
		successVal := 0.0
		if obs.OutcomeStatus == "SUCCESS" {
			successVal = 1.0
		}
		bl.MeanSuccessRate = ewma(bl.MeanSuccessRate, successVal, alpha)
		bl.RecentTotalCount++
		if obs.OutcomeStatus == "SUCCESS" {
			bl.RecentSuccessCount++
		}
		if bl.RecentTotalCount > 0 {
			bl.RecentSuccessRate = float64(bl.RecentSuccessCount) / float64(bl.RecentTotalCount)
		}
	}

	// Update recent call rate
	hoursSince := time.Since(bl.CreatedAt).Hours()
	if hoursSince > 0 {
		bl.RecentCallRate = float64(bl.SampleCount) / hoursSince
	}

	// Update per-agent histogram for tool distribution drift
	hist := t.agentHistograms[obs.AgentID]
	if hist == nil {
		hist = &ToolHistogram{
			Counts:    make(map[string]int),
			WindowEnd: time.Now().Add(time.Hour),
		}
		t.agentHistograms[obs.AgentID] = hist
	}
	// Roll window if expired
	if time.Now().After(hist.WindowEnd) {
		t.rollHistogramWindow(obs.AgentID, hist)
	}
	hist.Counts[obs.Tool]++
	hist.Total++

	// Update transition matrix for sequence drift (A1)
	tm := t.agentTransitions[obs.AgentID]
	if tm == nil {
		tm = &TransitionMatrix{
			Counts:    make(map[string]map[string]int),
			TotalFrom: make(map[string]int),
		}
		t.agentTransitions[obs.AgentID] = tm
	}
	if tm.LastTool != "" {
		from := tm.LastTool
		if tm.Counts[from] == nil {
			tm.Counts[from] = make(map[string]int)
		}
		tm.Counts[from][obs.Tool]++
		tm.TotalFrom[from]++
		tm.SampleCount++

		// Initialize baseline when enough transitions accumulated
		if tm.SampleCount == 50 || (tm.SampleCount > 50 && tm.SampleCount%100 == 0) {
			tb := t.agentTransitionBaselines[obs.AgentID]
			currentFlat := flattenTransitions(tm)
			if tb == nil {
				probs := make(map[string]map[string]float64)
				for from, tos := range tm.Counts {
					probs[from] = make(map[string]float64)
					total := tm.TotalFrom[from]
					for to, count := range tos {
						probs[from][to] = float64(count) / float64(total)
					}
				}
				t.agentTransitionBaselines[obs.AgentID] = &TransitionDistribution{
					Probabilities: probs,
					SampleCount:   1,
				}
			} else {
				// EWMA update: merge current flat distribution into baseline
				alpha := AlphaStable
				baseFlat := flattenTransitionDist(tb)
				allKeys := make(map[string]bool)
				for k := range currentFlat {
					allKeys[k] = true
				}
				for k := range baseFlat {
					allKeys[k] = true
				}
				// Rebuild probabilities from merged flat
				newProbs := make(map[string]map[string]float64)
				for k := range allKeys {
					val := ewma(baseFlat[k], currentFlat[k], alpha)
					parts := strings.SplitN(k, "→", 2)
					if len(parts) == 2 {
						if newProbs[parts[0]] == nil {
							newProbs[parts[0]] = make(map[string]float64)
						}
						newProbs[parts[0]][parts[1]] = val
					}
				}
				tb.Probabilities = newProbs
				tb.SampleCount++
			}
		}
	}
	tm.LastTool = obs.Tool

	// Update risk histogram for risk distribution drift (A2)
	if obs.RiskTier != "" {
		rh := t.agentRiskHistograms[obs.AgentID]
		if rh == nil {
			rh = &RiskHistogram{
				Counts:    make(map[string]int),
				WindowEnd: time.Now().Add(time.Hour),
			}
			t.agentRiskHistograms[obs.AgentID] = rh
		}
		if time.Now().After(rh.WindowEnd) {
			t.rollRiskWindow(obs.AgentID, rh)
		}
		rh.Counts[obs.RiskTier]++
		rh.Total++
	}

	// Check if baseline is ready (for non-default baselines)
	if !bl.BaselineReady {
		hours := time.Since(bl.CreatedAt).Hours()
		if bl.SampleCount >= MinSamplesForBaseline || hours >= MinHoursForBaseline {
			bl.BaselineReady = true
		}
	}

	// Flip source from "default" to "learned" once enough real data accumulated
	if bl.BaselineSource == "default" && bl.SampleCount >= MinSamplesForBaseline {
		bl.BaselineSource = "learned"
	}
}

// ModelObservation is a single model call data point for baseline tracking.
type ModelObservation struct {
	AgentID     string
	Model       string
	Tokens      int   // total tokens (input + output)
	CostUSD     float64
	IsError     bool
	SignalCount int
	Timestamp   time.Time
}

// RecordModelCall processes a model call observation.
// Key: "agent:model:{modelName}" to separate from MCP tool baselines.
func (t *Tracker) RecordModelCall(obs ModelObservation) {
	key := baselineKey(obs.AgentID, "model:"+obs.Model)

	t.mu.Lock()
	defer t.mu.Unlock()

	bl, ok := t.baselines[key]
	if !ok {
		bl = &Baseline{
			KnownArgFields: make(map[string]bool),
			KnownArgValues: make(map[string][]string),
			CreatedAt:      time.Now(),
		}
		t.baselines[key] = bl
	}

	bl.SampleCount++
	bl.LastUpdateAt = obs.Timestamp
	bl.LastSeen = time.Now()

	alpha := t.alpha(bl)

	// Update call rate
	if bl.SampleCount > 1 {
		hoursSinceStart := time.Since(bl.CreatedAt).Hours()
		if hoursSinceStart > 0 {
			currentRate := float64(bl.SampleCount) / hoursSinceStart
			bl.MeanCallsPerHour = ewma(bl.MeanCallsPerHour, currentRate, alpha)
			deviation := math.Abs(currentRate - bl.MeanCallsPerHour)
			bl.StdDevCallsPerHour = ewma(bl.StdDevCallsPerHour, deviation, alpha)
		}
	}

	// Update tokens per call
	bl.MeanTokensPerCall = ewma(bl.MeanTokensPerCall, float64(obs.Tokens), alpha)

	// Update cost per call
	bl.MeanCostPerCall = ewma(bl.MeanCostPerCall, obs.CostUSD, alpha)

	// Update error rate
	errorVal := 0.0
	if obs.IsError {
		errorVal = 1.0
	}
	bl.MeanErrorRate = ewma(bl.MeanErrorRate, errorVal, alpha)

	// Update signal rate
	bl.MeanSignalsPerHour = ewma(bl.MeanSignalsPerHour, float64(obs.SignalCount), alpha)

	// Track active hours/days
	utc := obs.Timestamp.UTC()
	bl.ActiveHours[utc.Hour()] = true
	bl.ActiveDays[utc.Weekday()] = true

	if !bl.BaselineReady {
		hours := time.Since(bl.CreatedAt).Hours()
		if bl.SampleCount >= MinSamplesForBaseline || hours >= MinHoursForBaseline {
			bl.BaselineReady = true
		}
	}
	if bl.BaselineSource == "default" && bl.SampleCount >= MinSamplesForBaseline {
		bl.BaselineSource = "learned"
	}
}

// ModelAnomalies checks for anomalies in model call patterns.
// Returns anomaly signals if baseline is ready and values exceed thresholds.
func (t *Tracker) ModelAnomalies(agentID, model string, tokens int, costUSD float64) []string {
	bl := t.Get(agentID, "model:"+model)
	if bl == nil || !bl.BaselineReady || bl.SampleCount < 10 {
		return nil
	}

	var anomalies []string

	// Token count anomaly: > 3x mean
	if bl.MeanTokensPerCall > 0 && float64(tokens) > bl.MeanTokensPerCall*DeviationThreshold {
		anomalies = append(anomalies, fmt.Sprintf("token count %d is %.1fx above mean %.0f",
			tokens, float64(tokens)/bl.MeanTokensPerCall, bl.MeanTokensPerCall))
	}

	// Cost anomaly: > 3x mean
	if bl.MeanCostPerCall > 0 && costUSD > bl.MeanCostPerCall*DeviationThreshold {
		anomalies = append(anomalies, fmt.Sprintf("cost $%.4f is %.1fx above mean $%.4f",
			costUSD, costUSD/bl.MeanCostPerCall, bl.MeanCostPerCall))
	}

	return anomalies
}

// Get returns the baseline for an (agent, tool) pair.
// Falls back to wildcard ("*") baseline if no agent-specific baseline exists
// (used for default profiles applied to all agents).
func (t *Tracker) Get(agentID, tool string) *Baseline {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if bl := t.baselines[baselineKey(agentID, tool)]; bl != nil {
		return bl
	}
	// Fall back to wildcard default
	return t.baselines[baselineKey("*", tool)]
}

// ApplyDefaults pre-populates baselines for a set of tools using a profile.
// This gives anomaly detection a starting point from minute one.
// Only applies to (agent, tool) pairs that don't already have a baseline.
// The default baselines are marked BaselineReady = true and Source = "default".
// As real observations arrive, EWMA blends them in. After MinSamplesForBaseline
// observations, the source flips to "learned".
func (t *Tracker) ApplyDefaults(agentID string, toolNames []string, profile *Profile) int {
	if profile == nil {
		return 0
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	applied := 0
	now := time.Now()
	for _, tool := range toolNames {
		key := baselineKey(agentID, tool)
		if _, exists := t.baselines[key]; exists {
			continue // don't overwrite existing baseline (learned or previously defaulted)
		}
		t.baselines[key] = &Baseline{
			MeanCallsPerHour:   profile.MeanCallsPerHour,
			StdDevCallsPerHour: profile.StdDevCallsPerHour,
			MeanErrorRate:      profile.MeanErrorRate,
			MeanSignalsPerHour: profile.MeanSignalsPerHour,
			KnownArgFields:     make(map[string]bool),
			KnownArgValues:     make(map[string][]string),
			BaselineReady:      true,
			BaselineSource:     "default",
			CreatedAt:          now,
		}
		applied++
	}
	return applied
}

// All returns all baselines.
func (t *Tracker) All() map[string]*Baseline {
	t.mu.RLock()
	defer t.mu.RUnlock()
	result := make(map[string]*Baseline, len(t.baselines))
	for k, v := range t.baselines {
		result[k] = v
	}
	return result
}

// PruneStale removes baselines not seen within maxAge.
func (t *Tracker) PruneStale(maxAge time.Duration) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	cutoff := time.Now().Add(-maxAge)
	pruned := 0
	for key, bl := range t.baselines {
		if !bl.LastSeen.IsZero() && bl.LastSeen.Before(cutoff) {
			delete(t.baselines, key)
			pruned++
		}
	}
	return pruned
}

// HasBaseline returns true if any baseline exists for this agent.
func (t *Tracker) HasBaseline(agentID string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for k := range t.baselines {
		if len(k) > len(agentID)+1 && k[:len(agentID)+1] == agentID+":" {
			return true
		}
	}
	return false
}

// Status returns a human-readable baseline status.
func (t *Tracker) Status() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	total := len(t.baselines)
	ready := 0
	for _, bl := range t.baselines {
		if bl.BaselineReady {
			ready++
		}
	}
	hours := time.Since(t.startTime).Hours()
	if total == 0 {
		return "Waiting for observations..."
	}
	if hours < 1 {
		return fmt.Sprintf("Learning... (%d observations)", t.totalSamples())
	}
	if ready == 0 {
		return fmt.Sprintf("Baselines forming... (%d observations, %d tools)", t.totalSamples(), total)
	}
	return fmt.Sprintf("Baselines active — %d of %d ready", ready, total)
}

// SetBaselines loads baselines (for persistence restore).
func (t *Tracker) SetBaselines(baselines map[string]*Baseline) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.baselines = baselines
}

// DriftState returns copies of the drift histogram and distribution maps for persistence.
func (t *Tracker) DriftState() (map[string]*ToolHistogram, map[string]*ToolDistribution) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	histograms := make(map[string]*ToolHistogram, len(t.agentHistograms))
	for k, v := range t.agentHistograms {
		histograms[k] = v
	}
	distributions := make(map[string]*ToolDistribution, len(t.agentDistributions))
	for k, v := range t.agentDistributions {
		distributions[k] = v
	}
	return histograms, distributions
}

// SetDriftState restores drift histogram and distribution maps from persistence.
func (t *Tracker) SetDriftState(histograms map[string]*ToolHistogram, distributions map[string]*ToolDistribution) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if histograms != nil {
		t.agentHistograms = histograms
	}
	if distributions != nil {
		t.agentDistributions = distributions
	}
}

func (t *Tracker) totalSamples() int {
	total := 0
	for _, bl := range t.baselines {
		total += bl.SampleCount
	}
	return total
}

func (t *Tracker) alpha(bl *Baseline) float64 {
	if time.Since(bl.CreatedAt).Hours() < MinHoursForBaseline {
		return AlphaResponsive
	}
	return AlphaStable
}

func ewma(prev, current, alpha float64) float64 {
	if prev == 0 {
		return current
	}
	return alpha*current + (1-alpha)*prev
}

func baselineKey(agentID, tool string) string {
	return agentID + ":" + tool
}

func containsStr(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

// --- Drift Scoring ---

// rollHistogramWindow converts current histogram to distribution, EWMA-updates baseline, resets window.
func (t *Tracker) rollHistogramWindow(agentID string, hist *ToolHistogram) {
	if hist.Total == 0 {
		hist.WindowEnd = time.Now().Add(time.Hour)
		return
	}

	// Convert current histogram to distribution
	currentDist := make(map[string]float64, len(hist.Counts))
	for tool, count := range hist.Counts {
		currentDist[tool] = float64(count) / float64(hist.Total)
	}

	// EWMA-update baseline distribution
	dist := t.agentDistributions[agentID]
	if dist == nil {
		dist = &ToolDistribution{
			Frequencies: currentDist,
			SampleCount: 1,
		}
		t.agentDistributions[agentID] = dist
	} else {
		alpha := AlphaResponsive
		if dist.SampleCount > 10 {
			alpha = AlphaStable
		}
		// Merge keys
		allKeys := make(map[string]bool)
		for k := range dist.Frequencies {
			allKeys[k] = true
		}
		for k := range currentDist {
			allKeys[k] = true
		}
		merged := make(map[string]float64, len(allKeys))
		for k := range allKeys {
			merged[k] = ewma(dist.Frequencies[k], currentDist[k], alpha)
		}
		dist.Frequencies = merged
		dist.SampleCount++
	}

	// Reset histogram for next window
	hist.Counts = make(map[string]int)
	hist.Total = 0
	hist.WindowEnd = time.Now().Add(time.Hour)
}

// rollRiskWindow converts current risk histogram to distribution, EWMA-updates baseline, resets.
func (t *Tracker) rollRiskWindow(agentID string, hist *RiskHistogram) {
	if hist.Total == 0 {
		hist.WindowEnd = time.Now().Add(time.Hour)
		return
	}

	currentDist := make(map[string]float64, len(hist.Counts))
	for tier, count := range hist.Counts {
		currentDist[tier] = float64(count) / float64(hist.Total)
	}

	dist := t.agentRiskDistributions[agentID]
	if dist == nil {
		dist = &RiskDistribution{
			Frequencies: currentDist,
			SampleCount: 1,
		}
		t.agentRiskDistributions[agentID] = dist
	} else {
		alpha := AlphaResponsive
		if dist.SampleCount > 10 {
			alpha = AlphaStable
		}
		allKeys := make(map[string]bool)
		for k := range dist.Frequencies {
			allKeys[k] = true
		}
		for k := range currentDist {
			allKeys[k] = true
		}
		merged := make(map[string]float64, len(allKeys))
		for k := range allKeys {
			merged[k] = ewma(dist.Frequencies[k], currentDist[k], alpha)
		}
		dist.Frequencies = merged
		dist.SampleCount++
	}

	hist.Counts = make(map[string]int)
	hist.Total = 0
	hist.WindowEnd = time.Now().Add(time.Hour)
}

// ForAgent returns all baselines for a specific agent.
func (t *Tracker) ForAgent(agentID string) map[string]*Baseline {
	t.mu.RLock()
	defer t.mu.RUnlock()
	result := make(map[string]*Baseline)
	prefix := agentID + ":"
	for k, v := range t.baselines {
		if strings.HasPrefix(k, prefix) {
			result[k] = v
		}
	}
	return result
}

// AgentDrift computes the aggregate drift score for an agent.
func (t *Tracker) AgentDrift(agentID string) AgentDrift {
	t.mu.RLock()
	defer t.mu.RUnlock()

	baselines := make(map[string]*Baseline)
	prefix := agentID + ":"
	for k, v := range t.baselines {
		if strings.HasPrefix(k, prefix) {
			// Skip model baselines
			toolPart := k[len(prefix):]
			if strings.HasPrefix(toolPart, "model:") {
				continue
			}
			baselines[k] = v
		}
	}

	// 1. Tool Distribution drift (agent-level)
	var distScore float64
	var topMovers []TopMover
	hist := t.agentHistograms[agentID]
	dist := t.agentDistributions[agentID]
	if dist != nil && hist != nil && hist.Total >= 30 {
		currentDist := normalizeHistogram(hist)
		distScore = jsd(currentDist, dist.Frequencies)
		topMovers = computeTopMovers(currentDist, dist.Frequencies, 3)
	}

	// 2. Per-tool drift (outcome + volume)
	var perTool []ToolDrift
	var agentOutcomeScores, agentVolumeScores []float64

	for key, bl := range baselines {
		toolName := key[len(prefix):]
		stage := computeStage(bl.SampleCount)

		var dims []DriftDimension

		// Volume drift
		volumeScore := 0.0
		if bl.MeanCallsPerHour > 0 {
			volumeScore = math.Min(math.Abs(bl.RecentCallRate-bl.MeanCallsPerHour)/(bl.MeanCallsPerHour*3), 1.0)
		}
		dims = append(dims, DriftDimension{
			Name: "volume", Score: volumeScore, Band: driftBand(volumeScore),
			Current: bl.RecentCallRate, Baseline: bl.MeanCallsPerHour,
		})

		// Outcome drift
		outcomeScore := 0.0
		if bl.MeanSuccessRate > 0 && bl.RecentTotalCount > 0 {
			outcomeScore = math.Min(math.Abs(bl.RecentSuccessRate-bl.MeanSuccessRate)/math.Max(bl.MeanSuccessRate, 0.1), 1.0)
		}
		dims = append(dims, DriftDimension{
			Name: "outcome", Score: outcomeScore, Band: driftBand(outcomeScore),
			Current: bl.RecentSuccessRate, Baseline: bl.MeanSuccessRate,
		})

		composite := math.Max(volumeScore, outcomeScore)

		if stage != StageBuilding {
			agentVolumeScores = append(agentVolumeScores, volumeScore)
			agentOutcomeScores = append(agentOutcomeScores, outcomeScore)
		}

		perTool = append(perTool, ToolDrift{
			Tool: toolName, Dimensions: dims,
			Composite: composite, Band: driftBand(composite),
			Stage: stage, SampleCount: bl.SampleCount,
		})
	}

	// 3. Agent-level composite = max(toolDistribution, avg(outcome), avg(volume))
	agentOutcome := avgFloat(agentOutcomeScores)
	agentVolume := avgFloat(agentVolumeScores)

	// 4. Sequence drift (A1) — JSD over flattened transition matrices
	var seqScore float64
	tm := t.agentTransitions[agentID]
	tb := t.agentTransitionBaselines[agentID]
	if tm != nil && tb != nil && tm.SampleCount >= 50 && tb.SampleCount > 0 {
		currentFlat := flattenTransitions(tm)
		baselineFlat := flattenTransitionDist(tb)
		seqScore = jsd(currentFlat, baselineFlat)
	}

	// 5. Risk distribution drift (A2) — JSD over risk tier distribution
	var riskDistScore float64
	rh := t.agentRiskHistograms[agentID]
	rd := t.agentRiskDistributions[agentID]
	if rh != nil && rd != nil && rh.Total >= 30 && rd.SampleCount > 0 {
		currentRisk := make(map[string]float64, len(rh.Counts))
		for tier, count := range rh.Counts {
			currentRisk[tier] = float64(count) / float64(rh.Total)
		}
		riskDistScore = jsd(currentRisk, rd.Frequencies)
	}

	agentDims := []DriftDimension{
		{Name: "tool_distribution", Score: distScore, Band: driftBand(distScore)},
		{Name: "outcome", Score: agentOutcome, Band: driftBand(agentOutcome)},
		{Name: "volume", Score: agentVolume, Band: driftBand(agentVolume)},
		{Name: "sequence", Score: seqScore, Band: driftBand(seqScore)},
		{Name: "risk_profile", Score: riskDistScore, Band: driftBand(riskDistScore)},
	}

	composite := math.Max(distScore, math.Max(agentOutcome, math.Max(agentVolume, math.Max(seqScore, riskDistScore))))
	triggering := triggeringDimension(agentDims)

	// Stage: building if any tool is building, shadow if any shadow, else active
	building, shadow, active := countStages(perTool)
	agentStage := StageActive
	if building > 0 {
		agentStage = StageBuilding
	} else if shadow > 0 {
		agentStage = StageShadow
	}

	return AgentDrift{
		AgentID:        agentID,
		Composite:      composite,
		Band:           driftBand(composite),
		TriggeringType: triggering,
		Stage:          agentStage,
		Dimensions:     agentDims,
		TopMovers:      topMovers,
		PerTool:        perTool,
		ToolCount:      len(baselines),
		ActiveCount:    active,
		ShadowCount:    shadow,
		BuildingCount:  building,
	}
}

// jsd computes Jensen-Shannon Divergence between two probability distributions.
func jsd(p, q map[string]float64) float64 {
	allKeys := make(map[string]bool)
	for k := range p {
		allKeys[k] = true
	}
	for k := range q {
		allKeys[k] = true
	}

	m := make(map[string]float64, len(allKeys))
	for k := range allKeys {
		m[k] = (p[k] + q[k]) / 2
	}

	klPM := klDivergence(p, m)
	klQM := klDivergence(q, m)
	return (klPM + klQM) / 2
}

func klDivergence(p, q map[string]float64) float64 {
	var sum float64
	for k, pk := range p {
		if pk == 0 {
			continue
		}
		qk := q[k]
		if qk == 0 {
			qk = 1e-10
		}
		sum += pk * math.Log2(pk/qk)
	}
	return sum
}

func normalizeHistogram(hist *ToolHistogram) map[string]float64 {
	if hist.Total == 0 {
		return nil
	}
	result := make(map[string]float64, len(hist.Counts))
	for tool, count := range hist.Counts {
		result[tool] = float64(count) / float64(hist.Total)
	}
	return result
}

func driftBand(score float64) string {
	if score >= 0.75 {
		return "CRITICAL"
	}
	if score >= 0.50 {
		return "HIGH"
	}
	if score >= 0.25 {
		return "ELEVATED"
	}
	return "NOMINAL"
}

func computeStage(sampleCount int) string {
	if sampleCount >= 100 {
		return StageActive
	}
	if sampleCount >= 30 {
		return StageShadow
	}
	return StageBuilding
}

func avgFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func triggeringDimension(dims []DriftDimension) string {
	best := ""
	bestScore := -1.0
	for _, d := range dims {
		if d.Score > bestScore {
			bestScore = d.Score
			best = d.Name
		}
	}
	return best
}

// computeTopMovers returns the N tools with the biggest absolute frequency delta.
func computeTopMovers(current, baseline map[string]float64, n int) []TopMover {
	allKeys := make(map[string]bool)
	for k := range current {
		allKeys[k] = true
	}
	for k := range baseline {
		allKeys[k] = true
	}

	var movers []TopMover
	for k := range allKeys {
		delta := current[k] - baseline[k]
		if delta == 0 {
			continue
		}
		movers = append(movers, TopMover{Tool: k, Delta: delta})
	}

	// Sort by absolute delta descending
	for i := 0; i < len(movers); i++ {
		for j := i + 1; j < len(movers); j++ {
			if math.Abs(movers[j].Delta) > math.Abs(movers[i].Delta) {
				movers[i], movers[j] = movers[j], movers[i]
			}
		}
	}

	if len(movers) > n {
		movers = movers[:n]
	}
	return movers
}

// flattenTransitions converts a TransitionMatrix into a flat probability distribution (sums to 1).
func flattenTransitions(tm *TransitionMatrix) map[string]float64 {
	result := make(map[string]float64)
	if tm.SampleCount == 0 {
		return result
	}
	for from, tos := range tm.Counts {
		for to, count := range tos {
			key := from + "→" + to
			result[key] = float64(count)
		}
	}
	// Normalize to sum to 1
	total := 0.0
	for _, v := range result {
		total += v
	}
	if total > 0 {
		for k, v := range result {
			result[k] = v / total
		}
	}
	return result
}

// flattenTransitionDist converts a TransitionDistribution into a flat probability distribution.
func flattenTransitionDist(td *TransitionDistribution) map[string]float64 {
	result := make(map[string]float64)
	for from, tos := range td.Probabilities {
		for to, prob := range tos {
			key := from + "→" + to
			result[key] = prob
		}
	}
	// Normalize to sum to 1
	total := 0.0
	for _, v := range result {
		total += v
	}
	if total > 0 {
		for k, v := range result {
			result[k] = v / total
		}
	}
	return result
}

func countStages(tools []ToolDrift) (building, shadow, active int) {
	for _, t := range tools {
		switch t.Stage {
		case StageBuilding:
			building++
		case StageShadow:
			shadow++
		case StageActive:
			active++
		}
	}
	return
}
