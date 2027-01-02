package admin

import (
	"context"
	"fmt"
	"testing"
)

func TestNewAdminMCPServer(t *testing.T) {
	deps := AdminMCPDeps{
		GetStatus: func(ctx context.Context) (any, error) {
			return map[string]any{"status": "ok", "agents": 5}, nil
		},
		ListAgents: func(ctx context.Context) (any, error) {
			return []map[string]any{{"id": "agent-1", "trust_level": "LOW"}}, nil
		},
		GetAgent: func(ctx context.Context, id string) (any, error) {
			if id == "agent-1" {
				return map[string]any{"id": "agent-1", "trust_level": "LOW"}, nil
			}
			return nil, fmt.Errorf("agent not found: %s", id)
		},
		ListRules: func(ctx context.Context) (any, error) {
			return []map[string]any{{"tool": "*", "action": "allow"}}, nil
		},
		GetRuleStats: func(ctx context.Context, from string) (any, error) {
			return map[string]any{"total_evaluations": 100, "from": from}, nil
		},
		SearchAudit: func(ctx context.Context, params map[string]any) (any, error) {
			return []map[string]any{{"id": "entry-1"}}, nil
		},
		GetAuditStats: func(ctx context.Context, from string) (any, error) {
			return map[string]any{"total": 500}, nil
		},
		ListProviders: func(ctx context.Context) (any, error) {
			return []map[string]any{{"name": "openai", "type": "openai"}}, nil
		},
		GetUsageSummary: func(ctx context.Context, from string) (any, error) {
			return map[string]any{"total_cost": 12.50}, nil
		},
		GetUsageTrend: func(ctx context.Context, from string) (any, error) {
			return []map[string]any{{"date": "2027-01-01", "cost": 2.50}}, nil
		},
		GetBudgetStatus: func(ctx context.Context) (any, error) {
			return map[string]any{"agents_over_budget": 0}, nil
		},
		ListAliases: func(ctx context.Context) (any, error) {
			return []map[string]any{{"alias": "best", "target": "gpt-4o"}}, nil
		},
		ListBaselines: func(ctx context.Context) (any, error) {
			return []map[string]any{{"agent": "agent-1", "status": "active"}}, nil
		},
		GetAgentBaseline: func(ctx context.Context, agentID string) (any, error) {
			return map[string]any{"agent": agentID, "drift_band": "NOMINAL"}, nil
		},
		ListAlerts: func(ctx context.Context) (any, error) {
			return []map[string]any{}, nil
		},
		ListApprovals: func(ctx context.Context) (any, error) {
			return []map[string]any{}, nil
		},
		ListRecommendations: func(ctx context.Context) (any, error) {
			return []map[string]any{{"type": "unprotected_critical_tool"}}, nil
		},
		GetAgentRankings: func(ctx context.Context) (any, error) {
			return []map[string]any{{"agent": "agent-1", "rank": 1}}, nil
		},
	}

	srv := NewAdminMCPServer("test-admin-key", deps)
	if srv == nil {
		t.Fatal("expected non-nil server")
	}
	if srv.mcpServer == nil {
		t.Fatal("expected non-nil MCP server")
	}
}

func TestAdminMCPServer_HandlerNotNil(t *testing.T) {
	deps := AdminMCPDeps{}
	srv := NewAdminMCPServer("key", deps)
	handler := srv.Handler()
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}
}
