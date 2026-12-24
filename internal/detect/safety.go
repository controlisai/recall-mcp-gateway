package detect

import (
	"crypto/sha256"
	"encoding/binary"
	"sort"
	"sync"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

const maxAgentStates = 10000 // cap per-agent state map to prevent memory exhaustion

// SafetyMonitor tracks per-agent structural safety rail state.
// All state is in-memory and resets on restart (by design — safety rails
// detect real-time behavioral anomalies, not historical patterns).
type SafetyMonitor struct {
	mu     sync.RWMutex
	states map[string]*SafetyState
}

// SafetyState holds per-agent safety rail counters.
type SafetyState struct {
	LastSeen time.Time // for LRU eviction

	// B1: Loop Detection
	RecentTools []toolTimestamp
	LoopCount   int
	LastLoopAt  time.Time

	// B2: Repetition Guard
	CallHashes  []hashedCall
	RepeatCount int
	LastRepeatAt time.Time

	// B3: Agentic Depth
	CycleCount    int
	MinuteStart   time.Time
	DepthBreaches int

	// B4: Fan-out Rate
	CallTimes      []time.Time
	FanoutPeak     int
	FanoutBreaches int
}

type toolTimestamp struct {
	Tool      string
	Timestamp time.Time
}

type hashedCall struct {
	Hash      uint64
	Timestamp time.Time
}

// SafetyCheckResult is returned from CheckToolCall.
type SafetyCheckResult struct {
	Blocked    bool
	Violations []SafetyViolation
}

// SafetyViolation describes a single safety rail trigger.
type SafetyViolation struct {
	Rail    string `json:"rail"`    // loop_detection, repetition_guard, agentic_depth, fanout_rate
	Message string `json:"message"`
	Current int    `json:"current"`
	Limit   int    `json:"limit"`
}

// RailStatus is the per-rail snapshot for the API response.
type RailStatus struct {
	Name       string `json:"name"`
	Enabled    bool   `json:"enabled"`
	Mode       string `json:"mode"`    // observe, block
	Current    int    `json:"current"` // current counter value
	Limit      int    `json:"limit"`
	Breaches   int    `json:"breaches"`
	LastBreach string `json:"lastBreach,omitempty"`
	Status     string `json:"status"` // ok, idle, warning, triggered
}

// SafetyRailStatus is the per-agent snapshot returned to the frontend.
type SafetyRailStatus struct {
	AgentID string       `json:"agent_id"`
	Rails   []RailStatus `json:"rails"`
}

// NewSafetyMonitor creates a new safety monitor.
func NewSafetyMonitor() *SafetyMonitor {
	return &SafetyMonitor{states: make(map[string]*SafetyState)}
}

func (m *SafetyMonitor) getState(agentID string) *SafetyState {
	s := m.states[agentID]
	if s == nil {
		// Evict oldest agent if at capacity
		if len(m.states) >= maxAgentStates {
			m.evictOldest()
		}
		s = &SafetyState{MinuteStart: time.Now(), LastSeen: time.Now()}
		m.states[agentID] = s
	}
	s.LastSeen = time.Now()
	return s
}

// evictOldest removes the agent with the oldest LastSeen timestamp.
func (m *SafetyMonitor) evictOldest() {
	oldestID := ""
	oldestTime := time.Now()
	for id, s := range m.states {
		if s.LastSeen.Before(oldestTime) {
			oldestTime = s.LastSeen
			oldestID = id
		}
	}
	if oldestID != "" {
		delete(m.states, oldestID)
	}
}

// CheckToolCall evaluates all safety rails for a tool call.
func (m *SafetyMonitor) CheckToolCall(agentID, tool string, args map[string]any, cfg config.MonitoringConfig) SafetyCheckResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	state := m.getState(agentID)
	now := time.Now()
	var result SafetyCheckResult

	// B1: Loop Detection
	if lc := cfg.LoopDetection; lc != nil && lc.Enabled {
		windowDur := time.Duration(lc.WindowMs) * time.Millisecond
		if v := checkLoop(state, tool, now, windowDur); v != nil {
			result.Violations = append(result.Violations, *v)
			if lc.Mode == "block" {
				result.Blocked = true
			}
		}
	}

	// B2: Repetition Guard
	if rc := cfg.RepetitionGuard; rc != nil && rc.Enabled {
		windowDur := time.Duration(rc.WindowMs) * time.Millisecond
		if v := checkRepetition(state, tool, args, now, windowDur, rc.MaxRepeats); v != nil {
			result.Violations = append(result.Violations, *v)
			if rc.Mode == "block" {
				result.Blocked = true
			}
		}
	}

	// B3: Agentic Depth
	if dc := cfg.AgenticDepth; dc != nil && dc.Enabled {
		if v := checkDepth(state, now, dc.MaxPerMinute); v != nil {
			result.Violations = append(result.Violations, *v)
			if dc.Mode == "block" {
				result.Blocked = true
			}
		}
	}

	// B4: Fan-out Rate
	if fc := cfg.FanoutRate; fc != nil && fc.Enabled {
		if v := checkFanout(state, now, fc.SoftLimit, fc.HardLimit, fc.Mode); v != nil {
			result.Violations = append(result.Violations, *v)
			if fc.Mode == "block" && v.Current >= v.Limit {
				result.Blocked = true
			}
		}
	}

	return result
}

// checkLoop detects circular tool sequences (A→B→A) within a time window.
func checkLoop(state *SafetyState, tool string, now time.Time, window time.Duration) *SafetyViolation {
	// Prune old entries
	cutoff := now.Add(-window)
	pruned := state.RecentTools[:0]
	for _, t := range state.RecentTools {
		if t.Timestamp.After(cutoff) {
			pruned = append(pruned, t)
		}
	}
	// Cap at 20 entries
	if len(pruned) > 20 {
		pruned = pruned[len(pruned)-20:]
	}
	state.RecentTools = append(pruned, toolTimestamp{Tool: tool, Timestamp: now})

	// Check for A→B→A pattern (current tool appeared earlier in window)
	tools := state.RecentTools
	n := len(tools)
	if n >= 3 {
		// Simple loop: A→B→A (tools[-1]==tools[-3] and tools[-2]!=tools[-1])
		if tools[n-1].Tool == tools[n-3].Tool && tools[n-2].Tool != tools[n-1].Tool {
			state.LoopCount++
			state.LastLoopAt = now
			return &SafetyViolation{
				Rail:    "loop_detection",
				Message: tools[n-3].Tool + " → " + tools[n-2].Tool + " → " + tool + " loop detected",
				Current: state.LoopCount,
				Limit:   1,
			}
		}
	}
	// Longer cycles: scan backward for current tool
	if n >= 4 {
		for i := n - 3; i >= 0 && i >= n-10; i-- {
			if tools[i].Tool == tool {
				state.LoopCount++
				state.LastLoopAt = now
				cycle := make([]string, 0, n-i)
				for j := i; j < n; j++ {
					cycle = append(cycle, tools[j].Tool)
				}
				return &SafetyViolation{
					Rail:    "loop_detection",
					Message: "cycle detected: " + joinTools(cycle),
					Current: state.LoopCount,
					Limit:   1,
				}
			}
		}
	}
	return nil
}

// checkRepetition detects same (tool, args_hash) repeated N times in M seconds.
func checkRepetition(state *SafetyState, tool string, args map[string]any, now time.Time, window time.Duration, maxRepeats int) *SafetyViolation {
	h := hashToolArgs(tool, args)

	// Prune old entries
	cutoff := now.Add(-window)
	pruned := state.CallHashes[:0]
	for _, c := range state.CallHashes {
		if c.Timestamp.After(cutoff) {
			pruned = append(pruned, c)
		}
	}
	state.CallHashes = append(pruned, hashedCall{Hash: h, Timestamp: now})

	// Count matching hashes
	count := 0
	for _, c := range state.CallHashes {
		if c.Hash == h {
			count++
		}
	}

	if count >= maxRepeats {
		state.RepeatCount++
		state.LastRepeatAt = now
		return &SafetyViolation{
			Rail:    "repetition_guard",
			Message: tool + " called " + itoa(count) + " times with identical arguments",
			Current: count,
			Limit:   maxRepeats,
		}
	}
	return nil
}

// checkDepth tracks tool calls per minute as a proxy for agentic loop depth.
func checkDepth(state *SafetyState, now time.Time, maxPerMinute int) *SafetyViolation {
	// Reset counter each minute
	if now.Sub(state.MinuteStart) > time.Minute {
		state.CycleCount = 0
		state.MinuteStart = now
	}
	state.CycleCount++

	if state.CycleCount > maxPerMinute {
		state.DepthBreaches++
		return &SafetyViolation{
			Rail:    "agentic_depth",
			Message: itoa(state.CycleCount) + " tool calls this minute (limit " + itoa(maxPerMinute) + ")",
			Current: state.CycleCount,
			Limit:   maxPerMinute,
		}
	}
	return nil
}

// checkFanout tracks call rate per second.
func checkFanout(state *SafetyState, now time.Time, softLimit, hardLimit int, mode string) *SafetyViolation {
	// Prune timestamps older than 1 second
	cutoff := now.Add(-time.Second)
	pruned := state.CallTimes[:0]
	for _, t := range state.CallTimes {
		if t.After(cutoff) {
			pruned = append(pruned, t)
		}
	}
	state.CallTimes = append(pruned, now)
	rate := len(state.CallTimes)

	if rate > state.FanoutPeak {
		state.FanoutPeak = rate
	}

	limit := softLimit
	if mode == "block" {
		limit = hardLimit
	}

	if rate >= softLimit {
		if rate >= hardLimit {
			state.FanoutBreaches++
		}
		status := "warning"
		if rate >= hardLimit {
			status = "triggered"
		}
		_ = status // used in Status(), not here
		return &SafetyViolation{
			Rail:    "fanout_rate",
			Message: itoa(rate) + " calls/sec (soft " + itoa(softLimit) + ", hard " + itoa(hardLimit) + ")",
			Current: rate,
			Limit:   limit,
		}
	}
	return nil
}

// Status returns the current safety rail snapshot for an agent.
func (m *SafetyMonitor) Status(agentID string, cfg config.MonitoringConfig) SafetyRailStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	state := m.states[agentID]
	if state == nil {
		state = &SafetyState{}
	}

	rails := make([]RailStatus, 0, 4)

	// B1: Loop Detection
	lc := cfg.LoopDetection
	if lc == nil {
		lc = &config.LoopConfig{Enabled: true, Mode: "observe", WindowMs: 60000}
	}
	loopStatus := "ok"
	if state.LoopCount == 0 && len(state.RecentTools) == 0 {
		loopStatus = "idle"
	} else if state.LoopCount > 0 && time.Since(state.LastLoopAt) < 5*time.Minute {
		loopStatus = "triggered"
	}
	rails = append(rails, RailStatus{
		Name: "loop_detection", Enabled: lc.Enabled, Mode: lc.Mode,
		Current: state.LoopCount, Limit: 1, Breaches: state.LoopCount,
		LastBreach: formatTime(state.LastLoopAt), Status: loopStatus,
	})

	// B2: Repetition Guard
	rc := cfg.RepetitionGuard
	if rc == nil {
		rc = &config.RepetitionConfig{Enabled: true, Mode: "observe", MaxRepeats: 5, WindowMs: 30000}
	}
	repStatus := "ok"
	if state.RepeatCount == 0 && len(state.CallHashes) == 0 {
		repStatus = "idle"
	} else if state.RepeatCount > 0 && time.Since(state.LastRepeatAt) < 5*time.Minute {
		repStatus = "triggered"
	}
	rails = append(rails, RailStatus{
		Name: "repetition_guard", Enabled: rc.Enabled, Mode: rc.Mode,
		Current: state.RepeatCount, Limit: rc.MaxRepeats, Breaches: state.RepeatCount,
		LastBreach: formatTime(state.LastRepeatAt), Status: repStatus,
	})

	// B3: Agentic Depth
	dc := cfg.AgenticDepth
	if dc == nil {
		dc = &config.DepthConfig{Enabled: true, Mode: "observe", MaxPerMinute: 20}
	}
	depthStatus := "ok"
	if state.CycleCount == 0 {
		depthStatus = "idle"
	} else if state.CycleCount > dc.MaxPerMinute {
		depthStatus = "triggered"
	}
	rails = append(rails, RailStatus{
		Name: "agentic_depth", Enabled: dc.Enabled, Mode: dc.Mode,
		Current: state.CycleCount, Limit: dc.MaxPerMinute, Breaches: state.DepthBreaches,
		Status: depthStatus,
	})

	// B4: Fan-out Rate
	fc := cfg.FanoutRate
	if fc == nil {
		fc = &config.FanoutConfig{Enabled: true, Mode: "observe", SoftLimit: 10, HardLimit: 25}
	}
	currentRate := 0
	cutoff := time.Now().Add(-time.Second)
	for _, t := range state.CallTimes {
		if t.After(cutoff) {
			currentRate++
		}
	}
	fanoutStatus := "ok"
	if currentRate == 0 {
		fanoutStatus = "idle"
	} else if currentRate >= fc.HardLimit {
		fanoutStatus = "triggered"
	} else if currentRate >= fc.SoftLimit {
		fanoutStatus = "warning"
	}
	rails = append(rails, RailStatus{
		Name: "fanout_rate", Enabled: fc.Enabled, Mode: fc.Mode,
		Current: currentRate, Limit: fc.SoftLimit, Breaches: state.FanoutBreaches,
		Status: fanoutStatus,
	})

	return SafetyRailStatus{AgentID: agentID, Rails: rails}
}

// --- helpers ---

func hashToolArgs(tool string, args map[string]any) uint64 {
	h := sha256.New()
	h.Write([]byte(tool))
	h.Write([]byte{0}) // separator
	// Sort keys for deterministic hashing
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte("="))
		switch v := args[k].(type) {
		case string:
			h.Write([]byte(v))
		default:
			h.Write([]byte(itoa64(v)))
		}
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return binary.LittleEndian.Uint64(sum[:8])
}

func joinTools(tools []string) string {
	if len(tools) == 0 {
		return ""
	}
	result := tools[0]
	for _, t := range tools[1:] {
		result += " → " + t
	}
	return result
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}

func itoa64(v any) string {
	switch n := v.(type) {
	case int:
		return itoa(n)
	case float64:
		return itoa(int(n))
	case bool:
		if n {
			return "true"
		}
		return "false"
	default:
		return "?"
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
