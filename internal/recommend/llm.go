package recommend

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/config"
)

// Completer sends a prompt to an LLM and returns the text response.
// Implementations are constructed in the wiring layer (main.go), keeping
// the recommend package decoupled from provider-specific HTTP logic.
type Completer interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

// LLMRecommender generates recommendations via LLM analysis.
type LLMRecommender struct {
	provider  string // for logging only
	completer Completer
}

// NewLLMRecommender creates an LLM recommender. Returns nil if completer is nil.
func NewLLMRecommender(provider string, completer Completer) *LLMRecommender {
	if completer == nil {
		return nil
	}
	return &LLMRecommender{
		provider:  provider,
		completer: completer,
	}
}

// LLMInput is the context sent to the LLM for analysis.
type LLMInput struct {
	ToolProfiles     any `json:"tool_profiles"`
	BehaviorSummary  any `json:"behavior_summary"`
	SignalsSummary   any `json:"signals_summary"`
	CurrentRules     any `json:"current_rules"`
}

// LLMOutput is the expected response from the LLM.
type LLMOutput struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	Evidence       string `json:"evidence"`
	SuggestedTool  string `json:"suggested_tool"`
	SuggestedAction string `json:"suggested_action"`
	Severity       string `json:"severity"`
}

// Generate sends context to the LLM and parses recommendations.
func (r *LLMRecommender) Generate(ctx context.Context, input LLMInput) ([]Recommendation, error) {
	prompt := buildPrompt(input)

	content, err := r.completer.Complete(ctx, prompt)
	if err != nil {
		slog.Warn("LLM provider error", "component", "recommend", "provider", r.provider, "error", err)
		return nil, err
	}
	if content == "" {
		return nil, fmt.Errorf("no content in LLM response")
	}

	// Parse JSON array of recommendations
	var outputs []LLMOutput
	if err := json.Unmarshal([]byte(content), &outputs); err != nil {
		return nil, fmt.Errorf("parse LLM output: %w", err)
	}

	var recs []Recommendation
	for _, out := range outputs {
		recs = append(recs, Recommendation{
			ID:          generateRecID(),
			Type:        "llm_insight",
			Severity:    out.Severity,
			Title:       out.Title,
			Description: out.Description,
			Evidence:    out.Evidence,
			SuggestedRule: config.RuleConfig{
				Tool:   out.SuggestedTool,
				Action: out.SuggestedAction,
				Reason: out.Title,
			},
			ImpactScore: 50, // LLM recs get moderate default score
			Source:      "llm",
			Status:      "active",
			CreatedAt:   time.Now(),
		})
	}

	// Tag all as LLM-sourced
	for i := range recs {
		recs[i].Source = "llm"
	}

	return recs, nil
}

func buildPrompt(input LLMInput) string {
	toolsJSON, _ := json.Marshal(input.ToolProfiles)
	behaviorJSON, _ := json.Marshal(input.BehaviorSummary)
	signalsJSON, _ := json.Marshal(input.SignalsSummary)
	rulesJSON, _ := json.Marshal(input.CurrentRules)

	return fmt.Sprintf(`You are a security analyst reviewing AI agent tool usage through an MCP gateway.

The gateway enforces governance in 4 tiers:
- Tier 1 (Access Control): Which agents see which servers (allowed_servers)
- Tier 2 (Tool Visibility): Hide specific tools or classifications from agents (action: "hide")
- Tier 3 (Call Control): Approval, rate limits, argument-based blocking (actions: "require_approval", "rate_limited", "block")
- Tier 4 (Default Action): What happens when no rule matches ("allow" or "block")

When recommending rules, use the MOST APPROPRIATE tier:
- Use "hide" when a tool should NEVER be visible to an agent (e.g., destructive tools for untrusted agents)
- Use "block" ONLY for argument-based conditions (e.g., block when SQL contains DELETE)
- Use "require_approval" for sensitive operations that need human review
- Use "rate_limited" for tools that should be throttled (e.g., "100/hour")
- Use "allow" only in deny-by-default mode to whitelist specific tools

Here are the MCP tools available and their auto-classified risk levels:
%s

Here is a 24-hour behavioral summary:
%s

Here are the signals detected today:
%s

Current rules in place:
%s

Based on this data:
1. What HIGH/CRITICAL tools lack governance rules?
2. What rules would you recommend, using the appropriate tier?
3. Are there behavioral anomalies or suspicious patterns?

Return recommendations as a JSON array with fields: title, description, evidence, suggested_tool, suggested_action, severity.
Return ONLY the JSON array, no markdown or explanation.`, string(toolsJSON), string(behaviorJSON), string(signalsJSON), string(rulesJSON))
}
