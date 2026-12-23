// Package governance defines the protocol-agnostic governance evaluation interface.
//
// Both the MCP proxy (internal/proxy) and model proxy (internal/models) call
// through the Evaluator interface. Neither knows about the other's protocol.
//
// Phase 3B will implement the full three-pillar evaluator (Safety → Control →
// Admissibility) in governance/evaluator/. Until then, the rules engine
// (governance/rules/) is the only evaluator.
package governance

// Decision represents the outcome of a governance evaluation.
type Decision struct {
	Outcome        Outcome  // EXECUTE, BLOCK, DEFER, PENDING_APPROVAL
	Reason         string   // human-readable explanation
	MatchedRule    string   // identifier of the rule/policy that produced this decision
	Pillar         string   // which pillar produced the decision: safety, control, admissibility
	Attributes     map[string]any // resolved attributes used in evaluation (for audit)
}

// Outcome is the governance decision type, ordered by restrictiveness.
// Most-restrictive-wins: BLOCK(4) > PENDING_APPROVAL(3) > DEFER(2) > EXECUTE(1).
type Outcome int

const (
	Execute         Outcome = 1
	Defer           Outcome = 2
	PendingApproval Outcome = 3
	Block           Outcome = 4
)

// String returns the outcome name.
func (o Outcome) String() string {
	switch o {
	case Execute:
		return "EXECUTE"
	case Defer:
		return "DEFER"
	case PendingApproval:
		return "PENDING_APPROVAL"
	case Block:
		return "BLOCK"
	default:
		return "UNKNOWN"
	}
}

// EvaluationRequest is the protocol-agnostic input to governance evaluation.
// Both MCP tool calls and model completions are normalized to this shape.
type EvaluationRequest struct {
	AgentID    string         // who is making the request
	ToolName   string         // tool name (MCP) or model name (completions)
	ServerName string         // upstream server (MCP) or provider (completions)
	CallType   string         // "tool" or "model"
	Archetype  string         // agent archetype: autonomous, user_embedded, delegated
	Attributes map[string]any // merged attributes from all sources (platform, registry, client)
}

// Evaluator is the governance evaluation interface.
// Phase 3B implements this with three-pillar evaluation.
// The current rules engine satisfies a simpler contract directly.
type Evaluator interface {
	// Evaluate runs the full governance evaluation pipeline.
	// Returns the most-restrictive decision across all pillars.
	Evaluate(req EvaluationRequest) Decision
}
