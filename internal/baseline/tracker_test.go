package baseline

import (
	"testing"
	"time"
)

func TestTracker_Record_CreatesBaseline(t *testing.T) {
	tracker := NewTracker()
	tracker.Record(Observation{
		AgentID: "agent1", Tool: "query",
		Args: map[string]any{"sql": "SELECT 1"}, Timestamp: time.Now(),
	})

	bl := tracker.Get("agent1", "query")
	if bl == nil {
		t.Fatal("baseline not created")
	}
	if bl.SampleCount != 1 {
		t.Errorf("sampleCount = %d, want 1", bl.SampleCount)
	}
}

func TestTracker_Record_TracksArgFields(t *testing.T) {
	tracker := NewTracker()
	tracker.Record(Observation{
		AgentID: "agent1", Tool: "query",
		Args: map[string]any{"sql": "SELECT 1", "limit": 10}, Timestamp: time.Now(),
	})

	bl := tracker.Get("agent1", "query")
	if !bl.KnownArgFields["sql"] {
		t.Error("sql field not tracked")
	}
	if !bl.KnownArgFields["limit"] {
		t.Error("limit field not tracked")
	}
}

func TestTracker_Record_TracksActiveHours(t *testing.T) {
	tracker := NewTracker()
	now := time.Date(2026, 8, 21, 14, 30, 0, 0, time.UTC) // 2pm
	tracker.Record(Observation{
		AgentID: "agent1", Tool: "query", Timestamp: now,
	})

	bl := tracker.Get("agent1", "query")
	if !bl.ActiveHours[14] {
		t.Error("hour 14 not tracked")
	}
}

func TestTracker_BaselineReady_AfterMinSamples(t *testing.T) {
	tracker := NewTracker()
	for i := 0; i < MinSamplesForBaseline; i++ {
		tracker.Record(Observation{
			AgentID: "agent1", Tool: "query", Timestamp: time.Now(),
		})
	}

	bl := tracker.Get("agent1", "query")
	if !bl.BaselineReady {
		t.Error("baseline should be ready after min samples")
	}
}

func TestTracker_EWMA_Converges(t *testing.T) {
	tracker := NewTracker()
	for i := 0; i < 100; i++ {
		tracker.Record(Observation{
			AgentID: "agent1", Tool: "query", Timestamp: time.Now(),
		})
	}

	bl := tracker.Get("agent1", "query")
	if bl.MeanCallsPerHour == 0 {
		t.Error("mean calls per hour should not be zero after 100 observations")
	}
}

func TestTracker_ErrorRate(t *testing.T) {
	tracker := NewTracker()
	for i := 0; i < 10; i++ {
		tracker.Record(Observation{
			AgentID: "agent1", Tool: "query", IsError: i%5 == 0, Timestamp: time.Now(),
		})
	}

	bl := tracker.Get("agent1", "query")
	if bl.MeanErrorRate == 0 {
		t.Error("error rate should not be zero")
	}
}

func TestTracker_Status(t *testing.T) {
	tracker := NewTracker()
	status := tracker.Status()
	if status != "Waiting for observations..." {
		t.Errorf("status = %q, want waiting", status)
	}

	tracker.Record(Observation{
		AgentID: "agent1", Tool: "query", Timestamp: time.Now(),
	})
	status = tracker.Status()
	if status == "Waiting for observations..." {
		t.Error("status should change after observation")
	}
}

func TestTracker_HasBaseline(t *testing.T) {
	tracker := NewTracker()
	if tracker.HasBaseline("agent1") {
		t.Error("should not have baseline")
	}

	tracker.Record(Observation{AgentID: "agent1", Tool: "query", Timestamp: time.Now()})
	if !tracker.HasBaseline("agent1") {
		t.Error("should have baseline after observation")
	}
	if tracker.HasBaseline("agent2") {
		t.Error("agent2 should not have baseline")
	}
}

// --- Drift Scoring Tests ---

func TestJSD_IdenticalDistributions(t *testing.T) {
	p := map[string]float64{"a": 0.5, "b": 0.3, "c": 0.2}
	q := map[string]float64{"a": 0.5, "b": 0.3, "c": 0.2}
	got := jsd(p, q)
	if got > 0.001 {
		t.Errorf("JSD of identical distributions = %f, want ~0", got)
	}
}

func TestJSD_CompletelyDifferent(t *testing.T) {
	p := map[string]float64{"a": 1.0}
	q := map[string]float64{"b": 1.0}
	got := jsd(p, q)
	if got < 0.9 {
		t.Errorf("JSD of disjoint distributions = %f, want ~1.0", got)
	}
}

func TestJSD_PartialOverlap(t *testing.T) {
	p := map[string]float64{"a": 0.8, "b": 0.2}
	q := map[string]float64{"a": 0.2, "b": 0.8}
	got := jsd(p, q)
	if got < 0.1 || got > 0.9 {
		t.Errorf("JSD of swapped distributions = %f, want 0.1-0.9", got)
	}
}

func TestDriftBands(t *testing.T) {
	tests := []struct {
		score float64
		want  string
	}{
		{0.0, "NOMINAL"},
		{0.24, "NOMINAL"},
		{0.25, "ELEVATED"},
		{0.49, "ELEVATED"},
		{0.50, "HIGH"},
		{0.74, "HIGH"},
		{0.75, "CRITICAL"},
		{1.0, "CRITICAL"},
	}
	for _, tt := range tests {
		got := driftBand(tt.score)
		if got != tt.want {
			t.Errorf("driftBand(%f) = %q, want %q", tt.score, got, tt.want)
		}
	}
}

func TestColdStart_Stages(t *testing.T) {
	if computeStage(10) != StageBuilding {
		t.Error("10 samples should be building")
	}
	if computeStage(30) != StageShadow {
		t.Error("30 samples should be shadow")
	}
	if computeStage(100) != StageActive {
		t.Error("100 samples should be active")
	}
}

func TestAgentDrift_NoBaseline(t *testing.T) {
	tracker := NewTracker()
	drift := tracker.AgentDrift("unknown-agent")
	if drift.AgentID != "unknown-agent" {
		t.Errorf("agentID = %q", drift.AgentID)
	}
	if drift.Composite != 0 {
		t.Errorf("composite = %f, want 0", drift.Composite)
	}
	if drift.Band != "NOMINAL" {
		t.Errorf("band = %q, want NOMINAL", drift.Band)
	}
	if len(drift.PerTool) != 0 {
		t.Errorf("perTool should be empty, got %d", len(drift.PerTool))
	}
}

func TestAgentDrift_SingleTool_Building(t *testing.T) {
	tracker := NewTracker()
	for i := 0; i < 10; i++ {
		tracker.Record(Observation{
			AgentID: "a1", Tool: "read_file", OutcomeStatus: "SUCCESS", Timestamp: time.Now(),
		})
	}
	drift := tracker.AgentDrift("a1")
	if drift.ToolCount != 1 {
		t.Errorf("toolCount = %d, want 1", drift.ToolCount)
	}
	if drift.BuildingCount != 1 {
		t.Errorf("buildingCount = %d, want 1", drift.BuildingCount)
	}
	if len(drift.PerTool) != 1 {
		t.Fatalf("perTool len = %d, want 1", len(drift.PerTool))
	}
	if drift.PerTool[0].Stage != StageBuilding {
		t.Errorf("tool stage = %q, want building", drift.PerTool[0].Stage)
	}
}

func TestDriftCompositeMax(t *testing.T) {
	// Test that composite is max of dimensions, not average
	dims := []DriftDimension{
		{Name: "tool_distribution", Score: 0.1},
		{Name: "outcome", Score: 0.8},
		{Name: "volume", Score: 0.3},
	}
	triggering := triggeringDimension(dims)
	if triggering != "outcome" {
		t.Errorf("triggering = %q, want outcome", triggering)
	}
}

func TestVolumeDrift(t *testing.T) {
	tracker := NewTracker()
	// Build a baseline with steady calls
	for i := 0; i < 50; i++ {
		tracker.Record(Observation{
			AgentID: "a1", Tool: "read_file", OutcomeStatus: "SUCCESS",
			Timestamp: time.Now(),
		})
	}
	drift := tracker.AgentDrift("a1")
	// With steady rate, volume drift should be low
	for _, d := range drift.Dimensions {
		if d.Name == "volume" && d.Score > 0.5 {
			t.Errorf("volume drift score = %f, expected low for steady rate", d.Score)
		}
	}
}

func TestOutcomeDrift(t *testing.T) {
	tracker := NewTracker()
	// First build a baseline of success
	for i := 0; i < 50; i++ {
		tracker.Record(Observation{
			AgentID: "a1", Tool: "execute_sql", OutcomeStatus: "SUCCESS",
			Timestamp: time.Now(),
		})
	}
	bl := tracker.Get("a1", "execute_sql")
	if bl.MeanSuccessRate < 0.9 {
		t.Fatalf("baseline success rate = %f, expected > 0.9", bl.MeanSuccessRate)
	}
	// Now inject failures
	for i := 0; i < 20; i++ {
		tracker.Record(Observation{
			AgentID: "a1", Tool: "execute_sql", OutcomeStatus: "FAILURE",
			Timestamp: time.Now(),
		})
	}
	drift := tracker.AgentDrift("a1")
	// Outcome dimension should show drift
	for _, d := range drift.Dimensions {
		if d.Name == "outcome" {
			if d.Score < 0.1 {
				t.Errorf("outcome drift = %f after failures, expected > 0.1", d.Score)
			}
		}
	}
}
