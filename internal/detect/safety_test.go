package detect

import (
	"testing"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

func defaultCfg() config.MonitoringConfig {
	return config.DefaultMonitoringConfig()
}

func TestLoopDetection_ABA(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	m.CheckToolCall("a1", "toolA", nil, cfg)
	m.CheckToolCall("a1", "toolB", nil, cfg)
	result := m.CheckToolCall("a1", "toolA", nil, cfg)

	if len(result.Violations) == 0 {
		t.Fatal("expected loop detection violation for A→B→A")
	}
	if result.Violations[0].Rail != "loop_detection" {
		t.Errorf("rail = %q, want loop_detection", result.Violations[0].Rail)
	}
	if result.Blocked {
		t.Error("should not block in observe mode")
	}
}

func TestLoopDetection_ABCA(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	m.CheckToolCall("a1", "toolA", nil, cfg)
	m.CheckToolCall("a1", "toolB", nil, cfg)
	m.CheckToolCall("a1", "toolC", nil, cfg)
	result := m.CheckToolCall("a1", "toolA", nil, cfg)

	if len(result.Violations) == 0 {
		t.Fatal("expected loop detection violation for A→B→C→A")
	}
}

func TestLoopDetection_NoLoop(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	m.CheckToolCall("a1", "toolA", nil, cfg)
	m.CheckToolCall("a1", "toolB", nil, cfg)
	result := m.CheckToolCall("a1", "toolC", nil, cfg)

	if len(result.Violations) != 0 {
		t.Errorf("expected no violations, got %d", len(result.Violations))
	}
}

func TestLoopDetection_BlockMode(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	cfg.LoopDetection.Mode = "block"

	m.CheckToolCall("a1", "toolA", nil, cfg)
	m.CheckToolCall("a1", "toolB", nil, cfg)
	result := m.CheckToolCall("a1", "toolA", nil, cfg)

	if !result.Blocked {
		t.Error("expected blocked=true in block mode")
	}
}

func TestRepetition_BelowThreshold(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	args := map[string]any{"id": "123"}

	for i := 0; i < 4; i++ {
		result := m.CheckToolCall("a1", "query", args, cfg)
		for _, v := range result.Violations {
			if v.Rail == "repetition_guard" {
				t.Fatalf("unexpected repetition trigger at call %d", i+1)
			}
		}
	}
}

func TestRepetition_AboveThreshold(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	args := map[string]any{"id": "123"}

	var lastResult SafetyCheckResult
	for i := 0; i < 5; i++ {
		lastResult = m.CheckToolCall("a1", "query", args, cfg)
	}

	found := false
	for _, v := range lastResult.Violations {
		if v.Rail == "repetition_guard" {
			found = true
			if v.Current < 5 {
				t.Errorf("current = %d, want >= 5", v.Current)
			}
		}
	}
	if !found {
		t.Error("expected repetition_guard violation")
	}
}

func TestRepetition_DifferentArgs(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	for i := 0; i < 10; i++ {
		args := map[string]any{"id": itoa(i)}
		result := m.CheckToolCall("a1", "query", args, cfg)
		for _, v := range result.Violations {
			if v.Rail == "repetition_guard" {
				t.Fatalf("unexpected repetition trigger with different args at call %d", i+1)
			}
		}
	}
}

func TestDepth_UnderLimit(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	cfg.AgenticDepth.MaxPerMinute = 20

	for i := 0; i < 20; i++ {
		result := m.CheckToolCall("a1", "tool"+itoa(i), nil, cfg)
		for _, v := range result.Violations {
			if v.Rail == "agentic_depth" {
				t.Fatalf("unexpected depth trigger at call %d", i+1)
			}
		}
	}
}

func TestDepth_OverLimit(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	cfg.AgenticDepth.MaxPerMinute = 5

	var lastResult SafetyCheckResult
	for i := 0; i < 7; i++ {
		lastResult = m.CheckToolCall("a1", "tool", nil, cfg)
	}

	found := false
	for _, v := range lastResult.Violations {
		if v.Rail == "agentic_depth" {
			found = true
		}
	}
	if !found {
		t.Error("expected agentic_depth violation")
	}
}

func TestDepth_MinuteReset(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	cfg.AgenticDepth.MaxPerMinute = 5

	// Fill up the minute
	for i := 0; i < 6; i++ {
		m.CheckToolCall("a1", "tool", nil, cfg)
	}

	// Simulate minute passing
	m.mu.Lock()
	m.states["a1"].MinuteStart = time.Now().Add(-2 * time.Minute)
	m.mu.Unlock()

	result := m.CheckToolCall("a1", "tool", nil, cfg)
	for _, v := range result.Violations {
		if v.Rail == "agentic_depth" {
			t.Error("depth should have reset after minute passed")
		}
	}
}

func TestFanout_BelowSoft(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	result := m.CheckToolCall("a1", "tool", nil, cfg)
	for _, v := range result.Violations {
		if v.Rail == "fanout_rate" {
			t.Error("unexpected fanout trigger with 1 call/sec")
		}
	}
}

func TestFanout_SoftLimit(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()
	cfg.FanoutRate.SoftLimit = 3

	var lastResult SafetyCheckResult
	for i := 0; i < 4; i++ {
		lastResult = m.CheckToolCall("a1", "tool"+itoa(i), nil, cfg)
	}

	found := false
	for _, v := range lastResult.Violations {
		if v.Rail == "fanout_rate" {
			found = true
		}
	}
	if !found {
		t.Error("expected fanout_rate warning at soft limit")
	}
	if lastResult.Blocked {
		t.Error("should not block at soft limit in observe mode")
	}
}

func TestStatus_DefaultAgent(t *testing.T) {
	m := NewSafetyMonitor()
	cfg := defaultCfg()

	status := m.Status("new-agent", cfg)
	if len(status.Rails) != 4 {
		t.Fatalf("expected 4 rails, got %d", len(status.Rails))
	}
	for _, r := range status.Rails {
		if !r.Enabled {
			t.Errorf("rail %s should be enabled by default", r.Name)
		}
		if r.Mode != "observe" {
			t.Errorf("rail %s mode = %q, want observe", r.Name, r.Mode)
		}
		if r.Status != "idle" {
			t.Errorf("rail %s status = %q, want idle for new agent", r.Name, r.Status)
		}
	}
}
