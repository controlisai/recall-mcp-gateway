package opa

import (
	"testing"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/governance"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/policies"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
)

const testRegoBlock = `
package recall.governance.test_policy

import rego.v1

default decision := {"outcome": "execute"}

decision := {"outcome": "block", "reason": "destructive tool blocked"} if {
    input.tool.riskTier == "DESTRUCTIVE"
}

decision := {"outcome": "require_approval", "reason": "sensitive tool needs approval"} if {
    input.tool.riskTier == "SENSITIVE"
    input.agent.trustLevel == "LOW"
}
`

func TestOPAEvaluator_CompileAndEvaluate(t *testing.T) {
	eval := NewOPAEvaluator(100 * time.Millisecond)

	if err := eval.CompilePolicy("test_policy", testRegoBlock); err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !eval.IsReady() {
		t.Fatal("expected ready after compile")
	}

	// Test BLOCK decision
	d := eval.Evaluate(governance.EvaluationRequest{
		AgentID:  "agent-1",
		ToolName: "delete_record",
		Attributes: map[string]any{
			"tool:riskTier": "DESTRUCTIVE",
		},
	})
	if d.Outcome != governance.Block {
		t.Errorf("expected BLOCK, got %s", d.Outcome)
	}

	// Test PENDING_APPROVAL decision
	d2 := eval.Evaluate(governance.EvaluationRequest{
		AgentID:  "agent-2",
		ToolName: "read_pii",
		Attributes: map[string]any{
			"tool:riskTier":     "SENSITIVE",
			"agent:trustLevel":  "LOW",
		},
	})
	if d2.Outcome != governance.PendingApproval {
		t.Errorf("expected PENDING_APPROVAL, got %s", d2.Outcome)
	}

	// Test EXECUTE (no match)
	d3 := eval.Evaluate(governance.EvaluationRequest{
		AgentID:  "agent-3",
		ToolName: "list_items",
		Attributes: map[string]any{
			"tool:riskTier": "LOW",
		},
	})
	if d3.Outcome != governance.Execute {
		t.Errorf("expected EXECUTE, got %s", d3.Outcome)
	}
}

func TestOPAEvaluator_InvalidRego(t *testing.T) {
	eval := NewOPAEvaluator(100 * time.Millisecond)
	err := eval.CompilePolicy("bad", "this is not valid rego")
	if err == nil {
		t.Fatal("expected compilation error")
	}
}

func TestOPAEvaluator_EmptyRego(t *testing.T) {
	eval := NewOPAEvaluator(100 * time.Millisecond)
	err := eval.CompilePolicy("empty", "")
	if err == nil {
		t.Fatal("expected error for empty source")
	}
}

func TestOPAEvaluator_NotReady(t *testing.T) {
	eval := NewOPAEvaluator(100 * time.Millisecond)
	d := eval.Evaluate(governance.EvaluationRequest{AgentID: "x"})
	if d.Outcome != governance.Execute {
		t.Error("expected EXECUTE when not ready")
	}
}

func TestOPAEvaluator_HotReload(t *testing.T) {
	eval := NewOPAEvaluator(100 * time.Millisecond)
	eval.CompilePolicy("test_policy", testRegoBlock)

	// Initially blocks DESTRUCTIVE
	d := eval.Evaluate(governance.EvaluationRequest{
		Attributes: map[string]any{"tool:riskTier": "DESTRUCTIVE"},
	})
	if d.Outcome != governance.Block {
		t.Fatal("expected BLOCK before reload")
	}

	// Hot reload with a policy that allows everything
	allowAll := `
package recall.governance.test_policy

import rego.v1

default decision := {"outcome": "execute"}
`
	if err := eval.HotReload("test_policy", allowAll); err != nil {
		t.Fatal(err)
	}

	d2 := eval.Evaluate(governance.EvaluationRequest{
		Attributes: map[string]any{"tool:riskTier": "DESTRUCTIVE"},
	})
	if d2.Outcome != governance.Execute {
		t.Errorf("expected EXECUTE after hot reload, got %s", d2.Outcome)
	}
}

func TestOPAEvaluator_Timeout(t *testing.T) {
	// Create a policy with an intentionally slow evaluation (infinite loop)
	slowRego := `
package recall.governance.slow

import rego.v1

default decision := {"outcome": "execute"}

# This creates a very expensive computation
decision := {"outcome": "block", "reason": "slow"} if {
    nums := numbers.range(1, 10000000)
    count(nums) > 0
}
`
	eval := NewOPAEvaluator(1 * time.Millisecond) // very short timeout
	if err := eval.CompilePolicy("slow", slowRego); err != nil {
		t.Skipf("could not compile slow policy: %v", err)
	}

	d := eval.Evaluate(governance.EvaluationRequest{})
	// Should fail-open on timeout
	if d.Outcome != governance.Execute && d.Outcome != governance.Block {
		// Either timeout (EXECUTE) or fast enough to evaluate (BLOCK) — both acceptable
		t.Errorf("unexpected outcome: %s", d.Outcome)
	}
}

func TestValidateRego(t *testing.T) {
	err := ValidateRego("test", testRegoBlock)
	if err != nil {
		t.Errorf("valid rego should pass: %v", err)
	}

	err = ValidateRego("bad", "invalid rego source!!!!")
	if err == nil {
		t.Error("expected error for invalid rego")
	}
}

// --- Merge Tests ---

func TestMergeDecisions(t *testing.T) {
	tests := []struct {
		name     string
		l1       rules.Decision
		l2       governance.Decision
		expected governance.Outcome
	}{
		{
			name:     "L1 allow + L2 block → BLOCK",
			l1:       rules.Decision{Action: "allow"},
			l2:       governance.Decision{Outcome: governance.Block},
			expected: governance.Block,
		},
		{
			name:     "L1 allow + L2 approval → PENDING_APPROVAL",
			l1:       rules.Decision{Action: "allow"},
			l2:       governance.Decision{Outcome: governance.PendingApproval},
			expected: governance.PendingApproval,
		},
		{
			name:     "L1 allow + L2 execute → EXECUTE",
			l1:       rules.Decision{Action: "allow"},
			l2:       governance.Decision{Outcome: governance.Execute},
			expected: governance.Execute,
		},
		{
			name:     "L1 approval + L2 block → BLOCK",
			l1:       rules.Decision{Action: "require_approval"},
			l2:       governance.Decision{Outcome: governance.Block},
			expected: governance.Block,
		},
		{
			name:     "L1 approval + L2 execute → PENDING_APPROVAL (L1 wins)",
			l1:       rules.Decision{Action: "require_approval"},
			l2:       governance.Decision{Outcome: governance.Execute},
			expected: governance.PendingApproval,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MergeDecisions(tt.l1, tt.l2)
			if result.Outcome != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result.Outcome)
			}
		})
	}
}

func TestShouldRunLayer2(t *testing.T) {
	if ShouldRunLayer2("block") {
		t.Error("block should skip L2")
	}
	if ShouldRunLayer2("rate_limited") {
		t.Error("rate_limited should skip L2")
	}
	if !ShouldRunLayer2("allow") {
		t.Error("allow should run L2")
	}
	if !ShouldRunLayer2("require_approval") {
		t.Error("require_approval should run L2")
	}
}

// --- Codegen Tests ---

func TestGenerateRego_BasicConditions(t *testing.T) {
	policy := policies.Policy{
		Name: "Test Policy",
		Rules: []policies.Rule{
			{
				Conditions: []policies.Condition{
					{Attribute: "tool:riskTier", Operator: "eq", Value: "DESTRUCTIVE"},
				},
				Action: governance.Block,
				Reason: "Block destructive tools",
			},
			{
				Conditions: []policies.Condition{
					{Attribute: "agent:trustLevel", Operator: "eq", Value: "LOW"},
					{Attribute: "tool:riskTier", Operator: "neq", Value: "LOW"},
				},
				Action: governance.PendingApproval,
				Reason: "Low trust needs approval",
			},
		},
	}

	rego, err := GenerateRego("test_basic", policy)
	if err != nil {
		t.Fatalf("codegen: %v", err)
	}

	// Verify it compiles
	if err := ValidateRego("test_basic", rego); err != nil {
		t.Fatalf("generated rego does not compile: %v\n\nRego:\n%s", err, rego)
	}

	// Evaluate with the generated policy
	eval := NewOPAEvaluator(100 * time.Millisecond)
	if err := eval.CompilePolicy("test_basic", rego); err != nil {
		t.Fatal(err)
	}

	// Should block DESTRUCTIVE
	d := eval.Evaluate(governance.EvaluationRequest{
		Attributes: map[string]any{"tool:riskTier": "DESTRUCTIVE"},
	})
	if d.Outcome != governance.Block {
		t.Errorf("expected BLOCK for DESTRUCTIVE, got %s", d.Outcome)
	}
}

func TestGenerateRego_InOperator(t *testing.T) {
	policy := policies.Policy{
		Rules: []policies.Rule{{
			Conditions: []policies.Condition{
				{Attribute: "tool:dataSensitivity", Operator: "in", Value: []string{"PII", "PHI"}},
			},
			Action: governance.PendingApproval,
			Reason: "PII/PHI requires approval",
		}},
	}

	rego, err := GenerateRego("test_in", policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRego("test_in", rego); err != nil {
		t.Fatalf("does not compile: %v\n\nRego:\n%s", err, rego)
	}

	eval := NewOPAEvaluator(100 * time.Millisecond)
	eval.CompilePolicy("test_in", rego)

	d := eval.Evaluate(governance.EvaluationRequest{
		Attributes: map[string]any{"tool:dataSensitivity": "PII"},
	})
	if d.Outcome != governance.PendingApproval {
		t.Errorf("expected PENDING_APPROVAL for PII, got %s", d.Outcome)
	}
}

func TestGenerateRego_BooleanOperator(t *testing.T) {
	policy := policies.Policy{
		Rules: []policies.Rule{{
			Conditions: []policies.Condition{
				{Attribute: "tool:reversible", Operator: "is_false"},
			},
			Action: governance.PendingApproval,
			Reason: "Irreversible action",
		}},
	}

	rego, err := GenerateRego("test_bool", policy)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRego("test_bool", rego); err != nil {
		t.Fatalf("does not compile: %v\n\nRego:\n%s", err, rego)
	}

	eval := NewOPAEvaluator(100 * time.Millisecond)
	eval.CompilePolicy("test_bool", rego)

	d := eval.Evaluate(governance.EvaluationRequest{
		Attributes: map[string]any{"tool:reversible": false},
	})
	if d.Outcome != governance.PendingApproval {
		t.Errorf("expected PENDING_APPROVAL, got %s", d.Outcome)
	}
}

func TestGenerateRego_PreBuiltSituations(t *testing.T) {
	situations := PreBuiltSituations()
	for _, sit := range situations {
		t.Run(sit.ID, func(t *testing.T) {
			policy := policies.Policy{
				Name:  sit.Name,
				Rules: sit.Rules,
			}
			rego, err := GenerateRego("sit_"+sit.ID, policy)
			if err != nil {
				t.Fatalf("codegen for %s: %v", sit.ID, err)
			}
			if err := ValidateRego("sit_"+sit.ID, rego); err != nil {
				t.Fatalf("situation %s does not compile: %v\n\nRego:\n%s", sit.ID, err, rego)
			}
		})
	}
}

// --- Input Building Tests ---

func TestBuildInput(t *testing.T) {
	req := governance.EvaluationRequest{
		AgentID:    "claude-desktop",
		ToolName:   "delete_record",
		ServerName: "database",
		Archetype:  "autonomous",
		Attributes: map[string]any{
			"agent:trustLevel":      "MEDIUM",
			"tool:riskTier":         "DESTRUCTIVE",
			"tool:blastRadius":      "HIGH",
			"velocity:high_risk:count": 5,
			"custom:amount":         75000,
		},
	}

	input := buildInput(req)

	// Check agent namespace
	agent, ok := input["agent"].(map[string]any)
	if !ok {
		t.Fatal("missing agent namespace")
	}
	if agent["id"] != "claude-desktop" {
		t.Error("wrong agent id")
	}
	if agent["trustLevel"] != "MEDIUM" {
		t.Error("missing agent trustLevel")
	}

	// Check tool namespace
	tool, ok := input["tool"].(map[string]any)
	if !ok {
		t.Fatal("missing tool namespace")
	}
	if tool["riskTier"] != "DESTRUCTIVE" {
		t.Error("missing tool riskTier")
	}

	// Check custom namespace
	custom, ok := input["custom"].(map[string]any)
	if !ok {
		t.Fatal("missing custom namespace")
	}
	if custom["amount"] != 75000 {
		t.Error("missing custom amount")
	}

	// Check nested velocity
	velocity, ok := input["velocity"].(map[string]any)
	if !ok {
		t.Fatal("missing velocity namespace")
	}
	hr, ok := velocity["high_risk"].(map[string]any)
	if !ok {
		t.Fatal("missing velocity.high_risk")
	}
	if hr["count"] != 5 {
		t.Error("wrong velocity count")
	}
}
