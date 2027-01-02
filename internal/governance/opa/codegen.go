package opa

import (
	"fmt"
	"strings"

	"github.com/controlisai/recall-mcp-gateway/internal/governance"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/policies"
)

// GenerateRego converts a policy model (conditions-based rules) into Rego source.
// Each rule becomes a Rego rule body with all conditions as conjuncts.
// Package namespace: recall.governance.{policyID} (collision prevention).
func GenerateRego(policyID string, policy policies.Policy) (string, error) {
	safePID := sanitizePolicyID(policyID)
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("package recall.governance.%s\n\n", safePID))
	sb.WriteString("import rego.v1\n\n")
	sb.WriteString("# Default: allow if no rule matches\n")
	sb.WriteString("default decision := {\"outcome\": \"execute\"}\n\n")

	for i, rule := range policy.Rules {
		outcome := outcomeToString(rule.Action)
		reason := rule.Reason
		if reason == "" {
			reason = fmt.Sprintf("rule %d", i+1)
		}

		sb.WriteString(fmt.Sprintf("# Rule %d: %s\n", i+1, reason))
		sb.WriteString(fmt.Sprintf("decision := {\"outcome\": \"%s\", \"reason\": \"%s\", \"rule\": \"rule_%d\"} if {\n",
			outcome, escapeRego(reason), i+1))

		if len(rule.Conditions) == 0 {
			sb.WriteString("    true\n")
		}
		for _, cond := range rule.Conditions {
			line, err := conditionToRego(cond)
			if err != nil {
				return "", fmt.Errorf("rule %d condition %q: %w", i+1, cond.Attribute, err)
			}
			sb.WriteString("    " + line + "\n")
		}
		sb.WriteString("}\n\n")
	}

	return sb.String(), nil
}

func outcomeToString(o governance.Outcome) string {
	switch o {
	case governance.Block:
		return "block"
	case governance.PendingApproval:
		return "require_approval"
	case governance.Defer:
		return "defer"
	default:
		return "execute"
	}
}

func conditionToRego(c policies.Condition) (string, error) {
	attrPath := attributeToRegoPath(c.Attribute)

	switch c.Operator {
	case "eq", "equals":
		return fmt.Sprintf("%s == %s", attrPath, regoValue(c.Value)), nil
	case "neq", "not_equals":
		return fmt.Sprintf("%s != %s", attrPath, regoValue(c.Value)), nil
	case "gt", "greater_than":
		return fmt.Sprintf("%s > %s", attrPath, regoValue(c.Value)), nil
	case "lt", "less_than":
		return fmt.Sprintf("%s < %s", attrPath, regoValue(c.Value)), nil
	case "gte", "greater_or_equal":
		return fmt.Sprintf("%s >= %s", attrPath, regoValue(c.Value)), nil
	case "lte", "less_or_equal":
		return fmt.Sprintf("%s <= %s", attrPath, regoValue(c.Value)), nil
	case "in":
		vals, ok := toStringSlice(c.Value)
		if !ok {
			return "", fmt.Errorf("'in' operator requires array value")
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = fmt.Sprintf(`"%s"`, escapeRego(v))
		}
		return fmt.Sprintf("%s in {%s}", attrPath, strings.Join(parts, ", ")), nil
	case "not_in":
		vals, ok := toStringSlice(c.Value)
		if !ok {
			return "", fmt.Errorf("'not_in' operator requires array value")
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = fmt.Sprintf(`"%s"`, escapeRego(v))
		}
		return fmt.Sprintf("not %s in {%s}", attrPath, strings.Join(parts, ", ")), nil
	case "contains":
		return fmt.Sprintf("%s in %s", regoValue(c.Value), attrPath), nil
	case "not_contains":
		return fmt.Sprintf("not %s in %s", regoValue(c.Value), attrPath), nil
	case "is_true":
		return fmt.Sprintf("%s == true", attrPath), nil
	case "is_false":
		return fmt.Sprintf("%s == false", attrPath), nil
	default:
		return "", fmt.Errorf("unknown operator: %s", c.Operator)
	}
}

// attributeToRegoPath converts "agent:trustLevel" → "input.agent.trustLevel"
func attributeToRegoPath(attr string) string {
	parts := splitAttribute(attr)
	return "input." + strings.Join(parts, ".")
}

func regoValue(v any) string {
	switch val := v.(type) {
	case string:
		return fmt.Sprintf(`"%s"`, escapeRego(val))
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%g", val)
	case int:
		return fmt.Sprintf("%d", val)
	case int64:
		return fmt.Sprintf("%d", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf(`"%v"`, v)
	}
}

func escapeRego(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "#", " ") // prevent Rego comment injection
	return s
}

func toStringSlice(v any) ([]string, bool) {
	switch val := v.(type) {
	case []string:
		return val, true
	case []any:
		result := make([]string, len(val))
		for i, item := range val {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			result[i] = s
		}
		return result, true
	default:
		return nil, false
	}
}

// PreBuiltSituations returns the 8 pre-built governance situations.
func PreBuiltSituations() []Situation {
	return []Situation{
		{ID: "kill_switch", Name: "Kill Switch", Domain: "safety",
			Rules: []policies.Rule{{
				Conditions: []policies.Condition{{Attribute: "safety:killSwitchEnabled", Operator: "is_true"}},
				Action:     governance.Block,
				Reason:     "Kill switch is enabled — all operations blocked",
			}}},
		{ID: "destructive_tool_guard", Name: "Destructive Tool Guard", Domain: "safety",
			Rules: []policies.Rule{{
				Conditions: []policies.Condition{{Attribute: "tool:riskTier", Operator: "eq", Value: "DESTRUCTIVE"}},
				Action:     governance.PendingApproval,
				Reason:     "Destructive tool requires human approval",
			}}},
		{ID: "pii_tool_oversight", Name: "PII Tool Oversight", Domain: "safety",
			Rules: []policies.Rule{{
				Conditions: []policies.Condition{
					{Attribute: "tool:dataSensitivity", Operator: "in", Value: []string{"PII", "PHI"}},
				},
				Action: governance.PendingApproval,
				Reason: "PII/PHI-sensitive tool requires approval",
			}}},
		{ID: "trust_ladder", Name: "Trust Ladder", Domain: "admissibility",
			Rules: []policies.Rule{
				{
					Conditions: []policies.Condition{
						{Attribute: "agent:trustLevel", Operator: "eq", Value: "LOW"},
						{Attribute: "tool:riskTier", Operator: "neq", Value: "LOW"},
					},
					Action: governance.PendingApproval,
					Reason: "Low-trust agent requires approval for non-low-risk tools",
				},
				{
					Conditions: []policies.Condition{
						{Attribute: "agent:trustLevel", Operator: "eq", Value: "MEDIUM"},
						{Attribute: "tool:riskTier", Operator: "eq", Value: "DESTRUCTIVE"},
					},
					Action: governance.PendingApproval,
					Reason: "Medium-trust agent requires approval for destructive tools",
				},
			}},
		{ID: "compliance_degradation", Name: "Compliance Degradation", Domain: "admissibility",
			Rules: []policies.Rule{{
				Conditions: []policies.Condition{
					{Attribute: "agent:complianceBand", Operator: "in", Value: []string{"AT_RISK", "CRITICAL"}},
					{Attribute: "tool:riskTier", Operator: "neq", Value: "LOW"},
				},
				Action: governance.PendingApproval,
				Reason: "Agent compliance degraded — requires approval for non-low-risk tools",
			}}},
		{ID: "business_hours_only", Name: "Business Hours Only", Domain: "control",
			Rules: []policies.Rule{
				{
					Conditions: []policies.Condition{
						{Attribute: "schedule:business_hours:active", Operator: "is_false"},
						{Attribute: "tool:riskTier", Operator: "eq", Value: "DESTRUCTIVE"},
					},
					Action: governance.Block,
					Reason: "Destructive operations blocked outside business hours",
				},
				{
					Conditions: []policies.Condition{
						{Attribute: "schedule:business_hours:active", Operator: "is_false"},
						{Attribute: "tool:riskTier", Operator: "eq", Value: "SENSITIVE"},
					},
					Action: governance.PendingApproval,
					Reason: "Sensitive operations require approval outside business hours",
				},
			}},
		{ID: "velocity_guardrail", Name: "Velocity Guardrail", Domain: "control",
			Rules: []policies.Rule{
				{
					Conditions: []policies.Condition{{Attribute: "velocity:high_risk_ops:limit_exceeded", Operator: "is_true"}},
					Action:     governance.Block,
					Reason:     "High-risk operation velocity limit exceeded",
				},
				{
					Conditions: []policies.Condition{{Attribute: "velocity:high_risk_ops:warn_exceeded", Operator: "is_true"}},
					Action:     governance.PendingApproval,
					Reason:     "High-risk operation velocity warning threshold — requires approval",
				},
			}},
		{ID: "progressive_autonomy", Name: "Progressive Autonomy", Domain: "admissibility",
			Rules: []policies.Rule{{
				Conditions: []policies.Condition{
					{Attribute: "agent:trustLevel", Operator: "eq", Value: "LOW"},
					{Attribute: "agent:complianceBand", Operator: "eq", Value: "CRITICAL"},
				},
				Action: governance.Block,
				Reason: "Critical compliance with low trust — all non-trivial operations blocked",
			}}},
	}
}

// Situation represents a pre-built governance situation bundle.
type Situation struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Domain string         `json:"domain"` // safety, admissibility, control
	Rules  []policies.Rule `json:"rules"`
}
