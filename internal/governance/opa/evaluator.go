// Package opa provides an OPA-based governance evaluator for Layer 2 policy evaluation.
// Compiles Rego policies into in-memory evaluators for sub-millisecond evaluation.
package opa

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/governance"
	"github.com/open-policy-agent/opa/v1/rego"
)

// OPAEvaluator implements governance.Evaluator using embedded OPA.
type OPAEvaluator struct {
	mu            sync.RWMutex
	preparedQuery *rego.PreparedEvalQuery
	policyRaw     string
	policyID      string
	lastCompiled  time.Time
	timeout       time.Duration // default 100ms
}

// NewOPAEvaluator creates a new OPA evaluator with the given timeout.
func NewOPAEvaluator(timeout time.Duration) *OPAEvaluator {
	if timeout <= 0 {
		timeout = 100 * time.Millisecond
	}
	return &OPAEvaluator{timeout: timeout}
}

// CompilePolicy parses and compiles a Rego policy. Returns an error if invalid.
func (e *OPAEvaluator) CompilePolicy(policyID, regoSource string) error {
	if regoSource == "" {
		return fmt.Errorf("empty rego source")
	}

	query := fmt.Sprintf("data.recall.governance.%s.decision", sanitizePolicyID(policyID))

	r := rego.New(
		rego.Query(query),
		rego.Module(policyID+".rego", regoSource),
	)

	prepared, err := r.PrepareForEval(context.Background())
	if err != nil {
		return fmt.Errorf("compile policy %s: %w", policyID, err)
	}

	e.mu.Lock()
	e.preparedQuery = &prepared
	e.policyRaw = regoSource
	e.policyID = policyID
	e.lastCompiled = time.Now()
	e.mu.Unlock()

	return nil
}

// HotReload atomically swaps the compiled policy. Zero-downtime reload.
func (e *OPAEvaluator) HotReload(policyID, regoSource string) error {
	return e.CompilePolicy(policyID, regoSource)
}

// IsReady returns true if a policy is compiled and ready for evaluation.
func (e *OPAEvaluator) IsReady() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.preparedQuery != nil
}

// PolicyID returns the current policy ID.
func (e *OPAEvaluator) PolicyID() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.policyID
}

// Evaluate runs the OPA policy against the evaluation request.
// Implements governance.Evaluator.
func (e *OPAEvaluator) Evaluate(req governance.EvaluationRequest) governance.Decision {
	e.mu.RLock()
	pq := e.preparedQuery
	e.mu.RUnlock()

	if pq == nil {
		return governance.Decision{Outcome: governance.Execute, Reason: "no policy compiled"}
	}

	// Build input document from attributes
	input := buildInput(req)

	// Evaluate with timeout
	ctx, cancel := context.WithTimeout(context.Background(), e.timeout)
	defer cancel()

	results, err := pq.Eval(ctx, rego.EvalInput(input))
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			slog.Warn("OPA evaluation timeout — fail-open",
				"policy", e.policyID, "agent", req.AgentID, "tool", req.ToolName)
			return governance.Decision{
				Outcome:  governance.Execute,
				Reason:   "opa_timeout",
				Pillar:   "admissibility",
			}
		}
		slog.Error("OPA evaluation error — fail-open",
			"policy", e.policyID, "error", err)
		return governance.Decision{
			Outcome: governance.Execute,
			Reason:  fmt.Sprintf("opa_error: %v", err),
			Pillar:  "admissibility",
		}
	}

	return parseResult(results, e.policyID)
}

// buildInput constructs the OPA input document from the evaluation request.
func buildInput(req governance.EvaluationRequest) map[string]any {
	input := map[string]any{
		"agent": map[string]any{
			"id":        req.AgentID,
			"archetype": req.Archetype,
		},
		"tool": map[string]any{
			"name":   req.ToolName,
			"server": req.ServerName,
		},
	}

	// Merge attributes into namespaced sections
	if req.Attributes != nil {
		for k, v := range req.Attributes {
			setNestedAttribute(input, k, v)
		}
	}

	return input
}

// setNestedAttribute sets a value in the input document using namespaced keys.
// e.g., "agent:trustLevel" → input["agent"]["trustLevel"]
// e.g., "tool:riskTier" → input["tool"]["riskTier"]
// e.g., "velocity:high_risk:count" → input["velocity"]["high_risk"]["count"]
// e.g., "custom:amount" → input["custom"]["amount"]
func setNestedAttribute(input map[string]any, key string, value any) {
	parts := splitAttribute(key)
	if len(parts) < 2 {
		return
	}

	namespace := parts[0]
	if _, ok := input[namespace]; !ok {
		input[namespace] = map[string]any{}
	}
	section, ok := input[namespace].(map[string]any)
	if !ok {
		return
	}

	if len(parts) == 2 {
		section[parts[1]] = value
	} else if len(parts) == 3 {
		// e.g., velocity:high_risk:count
		subsection, ok := section[parts[1]].(map[string]any)
		if !ok {
			subsection = map[string]any{}
			section[parts[1]] = subsection
		}
		subsection[parts[2]] = value
	}
}

// splitAttribute splits "agent:trustLevel" into ["agent", "trustLevel"].
func splitAttribute(key string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == ':' {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	parts = append(parts, key[start:])
	return parts
}

// parseResult extracts the governance decision from OPA evaluation results.
func parseResult(results rego.ResultSet, policyID string) governance.Decision {
	if len(results) == 0 || len(results[0].Expressions) == 0 {
		return governance.Decision{Outcome: governance.Execute, Reason: "no result from policy"}
	}

	val := results[0].Expressions[0].Value
	resultMap, ok := val.(map[string]any)
	if !ok {
		return governance.Decision{Outcome: governance.Execute, Reason: "unexpected result type"}
	}

	outcome := governance.Execute
	reason := ""

	if outcomeStr, ok := resultMap["outcome"].(string); ok {
		switch outcomeStr {
		case "block":
			outcome = governance.Block
		case "defer":
			outcome = governance.Defer
		case "require_approval", "pending_approval":
			outcome = governance.PendingApproval
		case "execute", "allow":
			outcome = governance.Execute
		}
	}

	if r, ok := resultMap["reason"].(string); ok {
		reason = r
	}

	rule := ""
	if r, ok := resultMap["rule"].(string); ok {
		rule = r
	}

	return governance.Decision{
		Outcome:     outcome,
		Reason:      reason,
		MatchedRule: rule,
		Pillar:      "admissibility",
	}
}

// sanitizePolicyID makes a policy ID safe for use in Rego package names.
func sanitizePolicyID(id string) string {
	result := make([]byte, 0, len(id))
	for _, c := range id {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			result = append(result, byte(c))
		} else {
			result = append(result, '_')
		}
	}
	if len(result) == 0 {
		return "default_policy"
	}
	return string(result)
}

// ValidateRego attempts to compile a Rego policy and returns any compilation error.
// Does not modify the evaluator state.
func ValidateRego(policyID, regoSource string) error {
	query := fmt.Sprintf("data.recall.governance.%s.decision", sanitizePolicyID(policyID))
	r := rego.New(
		rego.Query(query),
		rego.Module(policyID+".rego", regoSource),
	)
	_, err := r.PrepareForEval(context.Background())
	if err != nil {
		return fmt.Errorf("rego compilation failed: %w", err)
	}
	return nil
}
