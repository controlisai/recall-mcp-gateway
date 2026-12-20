package baseline

import (
	"testing"
	"time"
)

func TestRecordModelCall_CreatesBaseline(t *testing.T) {
	tracker := NewTracker()
	tracker.RecordModelCall(ModelObservation{
		AgentID: "agent-1", Model: "gpt-4o", Tokens: 100, CostUSD: 0.01, Timestamp: time.Now(),
	})

	bl := tracker.Get("agent-1", "model:gpt-4o")
	if bl == nil {
		t.Fatal("expected baseline to exist")
	}
	if bl.SampleCount != 1 {
		t.Errorf("SampleCount = %d, want 1", bl.SampleCount)
	}
	if bl.MeanTokensPerCall == 0 {
		t.Error("MeanTokensPerCall should be non-zero")
	}
}

func TestRecordModelCall_UpdatesEWMA(t *testing.T) {
	tracker := NewTracker()
	for i := 0; i < 10; i++ {
		tracker.RecordModelCall(ModelObservation{
			AgentID: "agent-1", Model: "claude-3", Tokens: 200, CostUSD: 0.005, Timestamp: time.Now(),
		})
	}

	bl := tracker.Get("agent-1", "model:claude-3")
	if bl.SampleCount != 10 {
		t.Errorf("SampleCount = %d, want 10", bl.SampleCount)
	}
	if bl.MeanTokensPerCall < 100 {
		t.Errorf("MeanTokensPerCall = %.1f, expected > 100", bl.MeanTokensPerCall)
	}
	if bl.MeanCostPerCall < 0.001 {
		t.Errorf("MeanCostPerCall = %.6f, expected > 0.001", bl.MeanCostPerCall)
	}
}

func TestModelAnomalies_NotReadyReturnsNil(t *testing.T) {
	tracker := NewTracker()
	// Only 5 samples — not ready
	for i := 0; i < 5; i++ {
		tracker.RecordModelCall(ModelObservation{
			AgentID: "agent-1", Model: "gpt-4o", Tokens: 100, CostUSD: 0.01, Timestamp: time.Now(),
		})
	}
	anomalies := tracker.ModelAnomalies("agent-1", "gpt-4o", 10000, 1.0)
	if anomalies != nil {
		t.Errorf("expected nil anomalies when baseline not ready, got %v", anomalies)
	}
}

func TestModelAnomalies_DetectsTokenSpike(t *testing.T) {
	tracker := NewTracker()
	now := time.Now()
	// Build baseline with 100 tokens per call
	for i := 0; i < 60; i++ {
		tracker.RecordModelCall(ModelObservation{
			AgentID: "agent-1", Model: "gpt-4o", Tokens: 100, CostUSD: 0.01,
			Timestamp: now.Add(time.Duration(i) * time.Minute),
		})
	}

	// Force baseline ready
	bl := tracker.Get("agent-1", "model:gpt-4o")
	if bl == nil || !bl.BaselineReady {
		t.Fatal("baseline should be ready after 60 samples")
	}

	// 10x tokens should trigger anomaly
	anomalies := tracker.ModelAnomalies("agent-1", "gpt-4o", 1000, 0.01)
	if len(anomalies) == 0 {
		t.Error("expected token anomaly for 10x spike")
	}
}

func TestModelAnomalies_NormalTrafficNoAnomaly(t *testing.T) {
	tracker := NewTracker()
	now := time.Now()
	for i := 0; i < 60; i++ {
		tracker.RecordModelCall(ModelObservation{
			AgentID: "agent-1", Model: "gpt-4o", Tokens: 100, CostUSD: 0.01,
			Timestamp: now.Add(time.Duration(i) * time.Minute),
		})
	}

	// Normal range — no anomaly
	anomalies := tracker.ModelAnomalies("agent-1", "gpt-4o", 150, 0.015)
	if len(anomalies) > 0 {
		t.Errorf("expected no anomalies for normal traffic, got %v", anomalies)
	}
}
