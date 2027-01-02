package opa

import (
	"github.com/controlisai/recall-mcp-gateway/internal/governance"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
)

// MapRuleAction converts a Layer 1 rule action string to a governance Outcome.
func MapRuleAction(action string) governance.Outcome {
	switch action {
	case "block":
		return governance.Block
	case "require_approval", "require_consent":
		return governance.PendingApproval
	case "rate_limited":
		return governance.Defer
	case "allow", "hide", "":
		return governance.Execute
	default:
		return governance.Execute
	}
}

// MergeDecisions combines Layer 1 (rules) and Layer 2 (OPA) decisions.
// Most-restrictive-wins: the higher Outcome value prevails.
func MergeDecisions(layer1 rules.Decision, layer2 governance.Decision) governance.Decision {
	l1Outcome := MapRuleAction(layer1.Action)

	if layer2.Outcome > l1Outcome {
		return layer2 // OPA is more restrictive
	}

	return governance.Decision{
		Outcome:     l1Outcome,
		Reason:      layer1.Reason,
		MatchedRule: ruleLabel(layer1),
		Pillar:      "admissibility",
	}
}

// ShouldRunLayer2 determines whether OPA evaluation should be skipped.
// Returns false for L1 decisions that short-circuit (block, rate_limited).
func ShouldRunLayer2(l1Action string) bool {
	switch l1Action {
	case "block":
		return false // L1 block short-circuits — no L2 run
	case "rate_limited":
		return false // rate limits are control, not admissibility
	default:
		return true // allow, require_approval, etc. → run L2
	}
}

func ruleLabel(d rules.Decision) string {
	if d.Rule >= 0 {
		return d.Reason
	}
	return ""
}
