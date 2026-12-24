package baseline

import (
	"strings"
	"sync"
	"time"
)

// CorrelationEvent records a detected cross-agent impact on a server.
type CorrelationEvent struct {
	ServerName    string    `json:"serverName"`
	TriggerAgent  string    `json:"triggerAgent"`
	AffectedAgent string    `json:"affectedAgent"`
	TriggerSpike  float64   `json:"triggerSpike"`  // calls/min ratio vs baseline
	AffectedError float64   `json:"affectedError"` // error rate delta
	Timestamp     time.Time `json:"timestamp"`
}

// CorrelationTracker detects cross-agent impact on shared servers.
type CorrelationTracker struct {
	mu        sync.RWMutex
	buckets   map[string]*agentServerBucket // key: "agent:server"
	baselines map[string]float64            // key: "agent:server" → mean calls/min
	events    map[string][]CorrelationEvent // serverName → ring buffer (max 20)
}

type agentServerBucket struct {
	calls     int
	errors    int
	minuteEnd time.Time
}

// NewCorrelationTracker creates a cross-agent correlation tracker.
func NewCorrelationTracker() *CorrelationTracker {
	return &CorrelationTracker{
		buckets:   make(map[string]*agentServerBucket),
		baselines: make(map[string]float64),
		events:    make(map[string][]CorrelationEvent),
	}
}

// Record records a tool call for correlation tracking.
func (ct *CorrelationTracker) Record(agentID, serverName string, isError bool) {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	key := agentID + "|" + serverName
	b := ct.buckets[key]
	if b == nil {
		b = &agentServerBucket{minuteEnd: time.Now().Add(time.Minute)}
		ct.buckets[key] = b
	}

	// Roll minute if expired
	if time.Now().After(b.minuteEnd) {
		// Update baseline with EWMA
		rate := float64(b.calls)
		prev := ct.baselines[key]
		if prev == 0 {
			ct.baselines[key] = rate
		} else {
			ct.baselines[key] = 0.2*rate + 0.8*prev // EWMA alpha=0.2
		}

		// Check for correlations before resetting
		ct.detectCorrelations(serverName)

		b.calls = 0
		b.errors = 0
		b.minuteEnd = time.Now().Add(time.Minute)
	}

	b.calls++
	if isError {
		b.errors++
	}
}

// detectCorrelations checks if any agent's spike on this server correlates with
// another agent's error increase on the same server.
func (ct *CorrelationTracker) detectCorrelations(serverName string) {
	// Collect all agents on this server
	type agentMetrics struct {
		agentID   string
		calls     int
		errors    int
		baseline  float64
	}

	var agents []agentMetrics
	for key, b := range ct.buckets {
		// Parse "agent|server" (pipe separator avoids ambiguity with : in IDs)
		if idx := strings.LastIndex(key, "|"); idx >= 0 {
			agent := key[:idx]
			server := key[idx+1:]
			if server == serverName {
				agents = append(agents, agentMetrics{
					agentID:  agent,
					calls:    b.calls,
					errors:   b.errors,
					baseline: ct.baselines[key],
				})
			}
		}
	}

	if len(agents) < 2 {
		return
	}

	// Find spike agents (calls > 3x baseline)
	for _, trigger := range agents {
		if trigger.baseline <= 0 || float64(trigger.calls)/trigger.baseline < 3.0 {
			continue
		}
		spike := float64(trigger.calls) / trigger.baseline

		// Check if any other agent has elevated error rate
		for _, affected := range agents {
			if affected.agentID == trigger.agentID {
				continue
			}
			if affected.calls == 0 {
				continue
			}
			errorRate := float64(affected.errors) / float64(affected.calls)
			if errorRate > 0.3 { // >30% error rate while trigger is spiking
				event := CorrelationEvent{
					ServerName:    serverName,
					TriggerAgent:  trigger.agentID,
					AffectedAgent: affected.agentID,
					TriggerSpike:  spike,
					AffectedError: errorRate,
					Timestamp:     time.Now(),
				}
				events := ct.events[serverName]
				events = append(events, event)
				if len(events) > 20 {
					events = events[len(events)-20:]
				}
				ct.events[serverName] = events
			}
		}
	}
}

// Events returns recent correlation events for a server.
func (ct *CorrelationTracker) Events(serverName string) []CorrelationEvent {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	events := ct.events[serverName]
	result := make([]CorrelationEvent, len(events))
	copy(result, events)
	return result
}
