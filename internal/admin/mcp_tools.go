package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// AdminMCPDeps provides the data sources the admin MCP tools need.
// Each method returns JSON-serializable data. This decouples tool handlers
// from HTTP handlers, following the Dependency Inversion principle.
type AdminMCPDeps struct {
	GetStatus          func(ctx context.Context) (any, error)
	ListAgents         func(ctx context.Context) (any, error)
	GetAgent           func(ctx context.Context, id string) (any, error)
	ListRules          func(ctx context.Context) (any, error)
	GetRuleStats       func(ctx context.Context, from string) (any, error)
	SearchAudit        func(ctx context.Context, params map[string]any) (any, error)
	GetAuditStats      func(ctx context.Context, from string) (any, error)
	ListProviders      func(ctx context.Context) (any, error)
	GetUsageSummary    func(ctx context.Context, from string) (any, error)
	GetUsageTrend      func(ctx context.Context, from string) (any, error)
	GetBudgetStatus    func(ctx context.Context) (any, error)
	ListAliases        func(ctx context.Context) (any, error)
	ListBaselines      func(ctx context.Context) (any, error)
	GetAgentBaseline   func(ctx context.Context, agentID string) (any, error)
	ListAlerts         func(ctx context.Context) (any, error)
	ListApprovals      func(ctx context.Context) (any, error)
	ListRecommendations func(ctx context.Context) (any, error)
	GetAgentRankings   func(ctx context.Context) (any, error)
}

// AdminMCPServer serves gateway admin operations as MCP tools at /admin/mcp.
// All tools are read-only in Phase 0. Write tools are added in Phase 1+ with RBAC.
type AdminMCPServer struct {
	mcpServer *server.MCPServer
	adminKey  string
}

// NewAdminMCPServer creates the admin MCP server with all read-only tools registered.
func NewAdminMCPServer(adminKey string, deps AdminMCPDeps) *AdminMCPServer {
	s := &AdminMCPServer{
		adminKey: adminKey,
	}

	mcpSrv := server.NewMCPServer(
		"recall-gateway-admin",
		"1.0.0",
		server.WithToolCapabilities(false),
	)

	// Register all read-only tools
	registerTools(mcpSrv, deps)

	s.mcpServer = mcpSrv
	return s
}

// Handler returns an HTTP handler for the /admin/mcp endpoint.
func (s *AdminMCPServer) Handler() http.Handler {
	sseServer := server.NewSSEServer(s.mcpServer)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Auth check: require admin key
		if s.adminKey != "" {
			key := r.Header.Get("X-Recall-Key")
			if key != s.adminKey {
				http.Error(w, `{"error":"authentication required for admin MCP tools"}`, http.StatusUnauthorized)
				return
			}
		}
		sseServer.ServeHTTP(w, r)
	})
}

// registerTools adds all 18 read-only tools to the MCP server.
func registerTools(srv *server.MCPServer, deps AdminMCPDeps) {
	// Status
	addTool(srv, "get_gateway_status", "Get gateway health, server count, agent count, and uptime", nil, deps.GetStatus,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	// Agents
	addTool(srv, "list_agents", "List all agents with trust levels and compliance bands", nil, deps.ListAgents,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addToolWithParam(srv, "get_agent", "Get single agent detail by ID",
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
		func(ctx context.Context, args map[string]any) (any, error) {
			id, _ := args["agent_id"].(string)
			if id == "" {
				return nil, fmt.Errorf("agent_id is required")
			}
			return deps.GetAgent(ctx, id)
		})

	addTool(srv, "get_agent_rankings", "Get comparative agent ranking across governance, capability, and stability", nil, deps.GetAgentRankings,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	// Rules
	addTool(srv, "list_rules", "List all governance rules", nil, deps.ListRules,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addToolWithParam(srv, "get_rule_stats", "Get rule hit rates and effectiveness metrics",
		mcp.WithString("from", mcp.Description("Time range, e.g. '7d', '24h'")),
		func(ctx context.Context, args map[string]any) (any, error) {
			from, _ := args["from"].(string)
			if from == "" {
				from = "7d"
			}
			return deps.GetRuleStats(ctx, from)
		})

	// Audit
	addToolWithParam(srv, "search_audit", "Search audit entries with filters",
		mcp.WithString("agent", mcp.Description("Filter by agent ID")),
		func(ctx context.Context, args map[string]any) (any, error) {
			return deps.SearchAudit(ctx, args)
		})

	addToolWithParam(srv, "get_audit_stats", "Get audit statistics",
		mcp.WithString("from", mcp.Description("Time range, e.g. '7d', '24h'")),
		func(ctx context.Context, args map[string]any) (any, error) {
			from, _ := args["from"].(string)
			if from == "" {
				from = "7d"
			}
			return deps.GetAuditStats(ctx, from)
		})

	// Models
	addTool(srv, "list_providers", "List configured LLM providers", nil, deps.ListProviders,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addToolWithParam(srv, "get_usage_summary", "Get model usage summary with costs",
		mcp.WithString("from", mcp.Description("Time range, e.g. '7d', '24h'")),
		func(ctx context.Context, args map[string]any) (any, error) {
			from, _ := args["from"].(string)
			if from == "" {
				from = "7d"
			}
			return deps.GetUsageSummary(ctx, from)
		})

	addToolWithParam(srv, "get_usage_trend", "Get model usage trend over time",
		mcp.WithString("from", mcp.Description("Time range, e.g. '7d', '30d'")),
		func(ctx context.Context, args map[string]any) (any, error) {
			from, _ := args["from"].(string)
			if from == "" {
				from = "7d"
			}
			return deps.GetUsageTrend(ctx, from)
		})

	addTool(srv, "get_budget_status", "Get budget utilization for all agents", nil, deps.GetBudgetStatus,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addTool(srv, "list_aliases", "List model aliases", nil, deps.ListAliases,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	// Baselines & Drift
	addTool(srv, "list_baselines", "List drift baselines for all agents", nil, deps.ListBaselines,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addToolWithParam(srv, "get_agent_baseline", "Get drift baseline detail for a specific agent",
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
		func(ctx context.Context, args map[string]any) (any, error) {
			id, _ := args["agent_id"].(string)
			if id == "" {
				return nil, fmt.Errorf("agent_id is required")
			}
			return deps.GetAgentBaseline(ctx, id)
		})

	// Alerts & Approvals
	addTool(srv, "list_alerts", "List recent anomaly alerts", nil, deps.ListAlerts,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	addTool(srv, "list_approvals", "List pending approval requests", nil, deps.ListApprovals,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })

	// Recommendations
	addTool(srv, "list_recommendations", "List active governance recommendations", nil, deps.ListRecommendations,
		func(_ map[string]any) (context.Context, map[string]any, error) { return context.Background(), nil, nil })
}

// addTool registers a parameterless tool with a simple data fetcher.
func addTool(
	srv *server.MCPServer,
	name, description string,
	_ any, // reserved for future tool options
	fetcher func(ctx context.Context) (any, error),
	_ func(map[string]any) (context.Context, map[string]any, error),
) {
	tool := mcp.NewTool(name,
		mcp.WithDescription(description),
	)

	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if fetcher == nil {
			return mcp.NewToolResultError("not implemented"), nil
		}
		data, err := fetcher(ctx)
		if err != nil {
			slog.Error("admin MCP tool failed", "tool", name, "error", err)
			return mcp.NewToolResultError(fmt.Sprintf("error: %s", err.Error())), nil
		}
		jsonBytes, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return mcp.NewToolResultError("failed to marshal response"), nil
		}
		return mcp.NewToolResultText(string(jsonBytes)), nil
	})
}

// addToolWithParam registers a tool with parameters and a custom handler.
func addToolWithParam(
	srv *server.MCPServer,
	name, description string,
	paramOpt mcp.ToolOption,
	handler func(ctx context.Context, args map[string]any) (any, error),
) {
	opts := []mcp.ToolOption{
		mcp.WithDescription(description),
	}
	if paramOpt != nil {
		opts = append(opts, paramOpt)
	}

	tool := mcp.NewTool(name, opts...)

	srv.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		data, err := handler(ctx, args)
		if err != nil {
			slog.Error("admin MCP tool failed", "tool", name, "error", err)
			return mcp.NewToolResultError(fmt.Sprintf("error: %s", err.Error())), nil
		}
		jsonBytes, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return mcp.NewToolResultError("failed to marshal response"), nil
		}
		return mcp.NewToolResultText(string(jsonBytes)), nil
	})
}

