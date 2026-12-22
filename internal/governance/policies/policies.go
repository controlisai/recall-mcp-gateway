// Package policies implements attribute-based policy evaluation (Phase 3B).
//
// Policies extend the existing rules engine with attribute conditions:
//
//	# Current (tool-level, rules package):
//	- tool: delete_record
//	  action: block
//
//	# New (attribute-based, policies package):
//	- conditions:
//	    - attribute: agent:trustLevel
//	      operator: eq
//	      value: LOW
//	    - attribute: intent:riskClassification
//	      operator: eq
//	      value: DESTRUCTIVE
//	  action: block
//	  priority: 10
//
// Policies are evaluated in the admissibility pillar of three-pillar evaluation.
// The existing first-match-wins rules continue to work alongside attribute policies.
package policies

import "github.com/controlisai/recall-mcp-gateway/internal/governance"

// Condition is a single attribute comparison in a policy rule.
type Condition struct {
	Attribute string `json:"attribute"` // e.g. "agent:trustLevel"
	Operator  string `json:"operator"`  // eq, neq, gt, lt, gte, lte, in, contains
	Value     any    `json:"value"`
}

// Rule is an attribute-based policy rule with priority ordering.
type Rule struct {
	Conditions []Condition        `json:"conditions"`
	Action     governance.Outcome `json:"action"`
	Priority   int                `json:"priority"`
	Reason     string             `json:"reason,omitempty"`
}

// Policy is an ordered set of attribute-based rules linked to a governance profile.
type Policy struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Rules    []Rule `json:"rules"`
	Priority int    `json:"priority"` // evaluation order among policies
}
