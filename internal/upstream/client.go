package upstream

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/controlisai/recall-mcp-gateway/internal/auth"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
	"github.com/controlisai/recall-mcp-gateway/internal/detect"
)

// Client wraps an mcp-go Client with server metadata.
type Client struct {
	ServerName       string
	mcpClient        *client.Client
	tools            []mcp.Tool
	toolsFreshUntil  time.Time           // tools cache valid until this time; zero = always stale
	AuthProvider     auth.Provider       // stored for refresh/reload on auth errors
	ServerEra        string              // "modern" (2026-07-28+) or "legacy" (pre-2026-07-28), detected at connection time
	HeaderMap        detect.ToolHeaderMap // x-mcp-header annotations per tool (parsed from schemas)
	OnToolsChanged   func()              // callback when upstream sends notifications/tools/list_changed
	stopListen       func()              // stops the upstream subscriptions/listen stream

	// Server-reported metadata (from initialize/discover response)
	ServerInfo         mcp.Implementation // server's self-reported name, version, title, description, websiteUrl
	ServerInstructions string             // server's usage instructions
	ProtocolVersion    string             // exact version string e.g. "2026-07-28"
	Resources          []mcp.Resource     // discovered resources (fetched at connect time if supported)
	Prompts            []mcp.Prompt       // discovered prompts (fetched at connect time if supported)
}

// NewClient creates and initializes an MCP client connection for the given server config.
// For OAuth servers, pass an OAuthConnector; pass nil for non-OAuth transports.
func NewClient(ctx context.Context, cfg config.ServerConfig, oauth *OAuthConnector) (*Client, error) {
	var mcpClient *client.Client
	var err error
	var provider auth.Provider = &auth.NoneProvider{}

	switch cfg.Transport {
	case "stdio":
		env := envSlice(cfg.Env)
		cmd := auth.ExpandEnv(cfg.Command)
		expandedArgs := make([]string, len(cfg.Args))
		for i, a := range cfg.Args {
			expandedArgs[i] = auth.ExpandEnv(a)
		}
		mcpClient, err = client.NewStdioMCPClient(cmd, env, expandedArgs...)
		if err != nil {
			return nil, fmt.Errorf("stdio client for %s: %w", cfg.Name, err)
		}
	case "http":
		opts := []transport.StreamableHTTPCOption{}
		// Build auth provider from structured config or legacy headers map
		var authErr error
		provider, authErr = buildAuthProvider(cfg)
		if authErr != nil {
			return nil, fmt.Errorf("auth for %s: %w", cfg.Name, authErr)
		}
		if provider.Name() != "none" {
			slog.Info("upstream auth configured", "component", "client", "server", cfg.Name, "auth", provider.Name())
		}
		// Transport-level providers (mTLS, insecure TLS) supply a custom http.Client.
		// Header-based providers (bearer, oauth, etc.) inject auth via headerFunc.
		// Both can coexist — mcp-go applies headerFunc to the request, then calls httpClient.Do().
		if tp, ok := provider.(auth.TransportProvider); ok {
			opts = append(opts, transport.WithHTTPBasicClient(tp.HTTPClient()))
		}
		headerFunc := buildMergedHeaderFunc(cfg, provider)
		if headerFunc != nil {
			opts = append(opts, transport.WithHTTPHeaderFunc(headerFunc))
		}
		url := auth.ExpandEnv(cfg.URL)
		mcpClient, err = client.NewStreamableHttpClient(url, opts...)
		if err != nil {
			// Check if this is actually an OAuth server
			if needsOAuth(err) && oauth != nil {
				slog.Info("server requires OAuth, switching to OAuth flow", "component", "client", "server", cfg.Name)
				return newOAuthClient(ctx, cfg, oauth)
			}
			// Auto-detect: try SSE fallback for legacy servers
			slog.Info("streamable HTTP failed, trying SSE transport", "component", "client", "server", cfg.Name, "error", err)
			sseClient, sseErr := newSSEClient(ctx, cfg, provider)
			if sseErr != nil {
				return nil, fmt.Errorf("http client for %s (streamable and SSE both failed): %w", cfg.Name, err)
			}
			mcpClient = sseClient
			slog.Info("connected via SSE transport (legacy)", "component", "client", "server", cfg.Name)
		}
	case "sse":
		// Explicit SSE transport — skip streamable HTTP auto-detect
		var authErr error
		provider, authErr = buildAuthProvider(cfg)
		if authErr != nil {
			return nil, fmt.Errorf("auth for %s: %w", cfg.Name, authErr)
		}
		mcpClient, err = newSSEClient(ctx, cfg, provider)
		if err != nil {
			return nil, fmt.Errorf("sse client for %s: %w", cfg.Name, err)
		}
		slog.Info("connected via SSE transport", "component", "client", "server", cfg.Name)
	case "oauth":
		if oauth == nil {
			return nil, fmt.Errorf("oauth transport for %s requires OAuthConnector", cfg.Name)
		}
		return newOAuthClient(ctx, cfg, oauth)
	default:
		return nil, fmt.Errorf("unsupported transport %q for %s", cfg.Transport, cfg.Name)
	}

	c := &Client{
		ServerName:   cfg.Name,
		mcpClient:    mcpClient,
		AuthProvider: provider,
	}

	if err := c.initialize(ctx); err != nil {
		mcpClient.Close()
		// Auto-detect: if streamable HTTP initialization fails (4xx = likely SSE server),
		// try SSE fallback before giving up
		if cfg.Transport == "http" && strings.Contains(err.Error(), "4xx") {
			slog.Info("streamable HTTP init failed, trying SSE fallback", "component", "client", "server", cfg.Name)
			sseClient, sseErr := newSSEClient(ctx, cfg, provider)
			if sseErr != nil {
				slog.Warn("SSE fallback failed to start", "component", "client", "server", cfg.Name, "error", sseErr)
			} else {
				c.mcpClient = sseClient
				if err2 := c.initialize(ctx); err2 != nil {
					slog.Warn("SSE fallback init failed", "component", "client", "server", cfg.Name, "error", err2)
					sseClient.Close()
				} else {
					c.ServerEra = "legacy" // SSE transport is always legacy
					slog.Info("connected via SSE transport (auto-detected)", "component", "client", "server", cfg.Name)
					if err3 := c.fetchTools(ctx); err3 != nil {
						sseClient.Close()
						return nil, fmt.Errorf("list tools for %s (SSE): %w", cfg.Name, err3)
					}
					dCtx, dCancel := context.WithTimeout(ctx, 10*time.Second)
					c.fetchResources(dCtx)
					c.fetchPrompts(dCtx)
					dCancel()
					return c, nil
				}
			}
		}
		return nil, fmt.Errorf("initialize %s: %w", cfg.Name, err)
	}

	// SSE transport is always legacy, regardless of protocol version reported
	if cfg.Transport == "sse" {
		c.ServerEra = "legacy"
	}

	if err := c.fetchTools(ctx); err != nil {
		mcpClient.Close()
		return nil, fmt.Errorf("list tools for %s: %w", cfg.Name, err)
	}

	// Discover resources and prompts with bounded timeout (non-fatal)
	discoverCtx, discoverCancel := context.WithTimeout(ctx, 10*time.Second)
	c.fetchResources(discoverCtx)
	c.fetchPrompts(discoverCtx)
	discoverCancel()

	return c, nil
}

// newSSEClient creates and starts an MCP client using legacy SSE transport.
// SSE transport requires Start() to connect to the SSE endpoint before Initialize().
func newSSEClient(ctx context.Context, cfg config.ServerConfig, provider auth.Provider) (*client.Client, error) {
	sseOpts := []transport.ClientOption{}
	// Transport + headers can coexist — mcp-go applies both independently.
	if tp, ok := provider.(auth.TransportProvider); ok {
		sseOpts = append(sseOpts, transport.WithHTTPClient(tp.HTTPClient()))
	}
	headerFunc := buildMergedHeaderFunc(cfg, provider)
	if headerFunc != nil {
		sseOpts = append(sseOpts, transport.WithHeaderFunc(headerFunc))
	}
	url := auth.ExpandEnv(cfg.URL)
	c, err := client.NewSSEMCPClient(url, sseOpts...)
	if err != nil {
		return nil, err
	}
	if err := c.Start(ctx); err != nil {
		return nil, fmt.Errorf("sse start: %w", err)
	}
	return c, nil
}

// Tools returns the tools discovered from this server.
func (c *Client) Tools() []mcp.Tool {
	return c.tools
}

// CallTool forwards a tool call to this upstream server.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any, mcpHeaders http.Header) (*mcp.CallToolResult, error) {
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	// Forward agent's Mcp-Param-* headers to upstream (passthrough, not regenerated).
	if len(mcpHeaders) > 0 {
		req.Header = mcpHeaders
	}
	return c.mcpClient.CallTool(ctx, req)
}

// CallToolWithMRTP calls a tool on this upstream server, passing through
// MultiRoundTripParams (InputResponses + RequestState) from the client.
// Used for upstream elicitation passthrough — the client's retry carries
// the upstream's opaque requestState back through the gateway.
func (c *Client) CallToolWithMRTP(ctx context.Context, name string, args map[string]any, mrtp mcp.MultiRoundTripParams, mcpHeaders http.Header) (*mcp.CallToolResult, error) {
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	req.Params.MultiRoundTripParams = mrtp
	// Forward agent's Mcp-Param-* headers to upstream (passthrough, not regenerated).
	if len(mcpHeaders) > 0 {
		req.Header = mcpHeaders
	}
	return c.mcpClient.CallTool(ctx, req)
}

// Close shuts down the MCP client connection and any active subscriptions.
func (c *Client) Close() error {
	if c.stopListen != nil {
		c.stopListen()
		c.stopListen = nil
	}
	return c.mcpClient.Close()
}

// StartToolSubscription opens a subscriptions/listen stream to receive
// notifications/tools/list_changed from modern upstream servers.
// For legacy servers this is a no-op — they don't support subscriptions.
func (c *Client) StartToolSubscription(ctx context.Context) {
	if c.ServerEra != "modern" {
		return
	}

	// Register notification handler for tool list changes
	c.mcpClient.OnNotification(func(n mcp.JSONRPCNotification) {
		if n.Method == string(mcp.MethodNotificationToolsListChanged) {
			slog.Info("upstream tools changed", "component", "client", "server", c.ServerName)
			if c.OnToolsChanged != nil {
				c.OnToolsChanged()
			}
		}
	})

	// Open async subscription stream for tool list changes
	stop, err := c.mcpClient.ListenAsync(ctx, mcp.SubscriptionFilter{
		ToolsListChanged: true,
	}, func(err error) {
		slog.Warn("upstream subscription error", "component", "client", "server", c.ServerName, "error", err)
	})
	if err != nil {
		slog.Warn("failed to start upstream subscription", "component", "client", "server", c.ServerName, "error", err)
		return
	}
	c.stopListen = stop
	slog.Debug("upstream tool subscription started", "component", "client", "server", c.ServerName)
}

// Ping checks if the MCP session is alive.
func (c *Client) Ping(ctx context.Context) error {
	return c.mcpClient.Ping(ctx)
}

func (c *Client) initialize(ctx context.Context) error {
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{
		Name:    "recall-mcp-gateway",
		Version: "1.0.0",
	}
	initReq.Params.Capabilities = mcp.ClientCapabilities{}

	result, err := c.mcpClient.Initialize(ctx, initReq)
	if err != nil {
		return err
	}

	// Detect upstream era from negotiated protocol version.
	// mcp-go v1.3.0 tries server/discover first (modern), falls back to initialize (legacy).
	// The returned ProtocolVersion reflects which path succeeded.
	if mcp.IsModernProtocol(result.ProtocolVersion) {
		c.ServerEra = "modern"
	} else {
		c.ServerEra = "legacy"
	}

	// Capture server-reported metadata
	c.ServerInfo = result.ServerInfo
	c.ProtocolVersion = result.ProtocolVersion
	// Cap instructions to prevent DoS from malicious servers
	if len(result.Instructions) > 4096 {
		c.ServerInstructions = result.Instructions[:4096] + "... (truncated)"
	} else {
		c.ServerInstructions = result.Instructions
	}

	slog.Debug("upstream initialized", "component", "client", "server", c.ServerName,
		"era", c.ServerEra, "version", result.ProtocolVersion,
		"serverName", result.ServerInfo.Name, "serverVersion", result.ServerInfo.Version)

	return nil
}

func (c *Client) fetchTools(ctx context.Context) error {
	result, err := c.mcpClient.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		return err
	}
	c.tools = result.Tools

	// Compute freshness from upstream TTL hint.
	// Pre-2026 servers won't include TTLMs → treat as 0 (always stale).
	if ttl, ok := result.TTL(); ok && ttl > 0 {
		c.toolsFreshUntil = time.Now().Add(time.Duration(ttl) * time.Millisecond)
	} else {
		c.toolsFreshUntil = time.Time{} // zero = always stale
	}

	// Parse x-mcp-header annotations from tool schemas
	c.HeaderMap = detect.ParseHeaderAnnotations(result.Tools)
	if len(c.HeaderMap) > 0 {
		slog.Info("x-mcp-header annotations detected", "component", "client", "server", c.ServerName, "tools_with_annotations", len(c.HeaderMap))
	}

	return nil
}

// fetchResources discovers resources from the upstream server if the server supports them.
// Non-fatal — errors are logged but don't block the connection.
func (c *Client) fetchResources(ctx context.Context) {
	caps := c.mcpClient.GetServerCapabilities()
	if caps.Resources == nil {
		return // server doesn't support resources
	}
	result, err := c.mcpClient.ListResources(ctx, mcp.ListResourcesRequest{})
	if err != nil {
		slog.Warn("failed to list resources from upstream", "component", "client", "server", c.ServerName, "error", err)
		return
	}
	c.Resources = result.Resources
	if len(c.Resources) > 0 {
		slog.Info("resources discovered", "component", "client", "server", c.ServerName, "count", len(c.Resources))
	}
}

// fetchPrompts discovers prompt templates from the upstream server if the server supports them.
// Non-fatal — errors are logged but don't block the connection.
func (c *Client) fetchPrompts(ctx context.Context) {
	caps := c.mcpClient.GetServerCapabilities()
	if caps.Prompts == nil {
		return // server doesn't support prompts
	}
	result, err := c.mcpClient.ListPrompts(ctx, mcp.ListPromptsRequest{})
	if err != nil {
		slog.Warn("failed to list prompts from upstream", "component", "client", "server", c.ServerName, "error", err)
		return
	}
	c.Prompts = result.Prompts
	if len(c.Prompts) > 0 {
		slog.Info("prompts discovered", "component", "client", "server", c.ServerName, "count", len(c.Prompts))
	}
}

// ToolsFresh returns true if the cached tool list is still within its TTL.
func (c *Client) ToolsFresh() bool {
	if c.toolsFreshUntil.IsZero() {
		return false // no TTL → always stale
	}
	return time.Now().Before(c.toolsFreshUntil)
}

// InvalidateTools marks the tool cache as stale, forcing a re-fetch on next access.
func (c *Client) InvalidateTools() {
	c.toolsFreshUntil = time.Time{}
}

// RefreshTools re-fetches the tool list from the upstream server.
func (c *Client) RefreshTools(ctx context.Context) error {
	return c.fetchTools(ctx)
}

func newOAuthClient(ctx context.Context, cfg config.ServerConfig, oauth *OAuthConnector) (*Client, error) {
	url := auth.ExpandEnv(cfg.URL)
	mcpClient, err := oauth.Connect(ctx, cfg.Name, url)
	if err != nil {
		return nil, err
	}

	c := &Client{
		ServerName: cfg.Name,
		mcpClient:  mcpClient,
	}

	if err := c.initialize(ctx); err != nil {
		mcpClient.Close()
		// If the token was stale, clear it and force re-auth
		if needsOAuth(err) {
			slog.Warn("stored token invalid, clearing and re-authorizing", "component", "client", "server", cfg.Name)
			tokenStore := NewFileTokenStore(cfg.Name)
			tokenStore.SaveToken(ctx, nil) // clear the stale token
			// Retry — Connect will now trigger the browser flow since no token exists
			mcpClient2, err2 := oauth.Connect(ctx, cfg.Name, url)
			if err2 != nil {
				return nil, fmt.Errorf("oauth re-auth for %s: %w", cfg.Name, err2)
			}
			c.mcpClient = mcpClient2
			if err3 := c.initialize(ctx); err3 != nil {
				mcpClient2.Close()
				return nil, fmt.Errorf("initialize %s after re-auth: %w", cfg.Name, err3)
			}
		} else {
			return nil, fmt.Errorf("initialize %s: %w", cfg.Name, err)
		}
	}

	if err := c.fetchTools(ctx); err != nil {
		c.mcpClient.Close()
		return nil, fmt.Errorf("list tools for %s: %w", cfg.Name, err)
	}
	dCtx2, dCancel2 := context.WithTimeout(ctx, 10*time.Second)
	c.fetchResources(dCtx2)
	c.fetchPrompts(dCtx2)
	dCancel2()

	return c, nil
}

// buildAuthProvider creates an auth provider from server config.
// Priority: structured Auth config > legacy Headers map (when no Auth) > none.
// When both Auth and Headers are set, Auth handles authentication and Headers
// become non-auth metadata (merged separately via buildMergedHeaderFunc).
func buildAuthProvider(cfg config.ServerConfig) (auth.Provider, error) {
	if cfg.Auth != nil {
		return auth.NewProvider(&auth.Config{
			Type:               cfg.Auth.Type,
			Token:              cfg.Auth.Token,
			Username:           cfg.Auth.Username,
			Password:           cfg.Auth.Password,
			Headers:            cfg.Auth.Headers,
			TokenURL:           cfg.Auth.TokenURL,
			ClientID:           cfg.Auth.ClientID,
			ClientSecret:       cfg.Auth.ClientSecret,
			Scopes:             cfg.Auth.Scopes,
			ClientCert:         cfg.Auth.ClientCert,
			ClientKey:          cfg.Auth.ClientKey,
			CACert:             cfg.Auth.CACert,
			AdditionalHeaders:  cfg.Auth.AdditionalHeaders,
			InsecureSkipVerify: cfg.Auth.InsecureSkipVerify,
		})
	}
	// Backward compat: legacy headers map → HeadersProvider with env var expansion
	// Only when no Auth block is configured — preserves existing YAML configs.
	if len(cfg.Headers) > 0 {
		expanded := make(map[string]string, len(cfg.Headers))
		for k, v := range cfg.Headers {
			expanded[k] = auth.ExpandEnv(v)
		}
		return auth.NewProvider(&auth.Config{Type: "headers", Headers: expanded})
	}
	return &auth.NoneProvider{}, nil
}

// buildMergedHeaderFunc creates a header function that merges all 3 layers:
// Layer 1 (non-auth metadata from cfg.Headers) → Layer 2+3 (auth provider headers).
// Auth headers win on key collision. Returns nil if no headers to inject.
func buildMergedHeaderFunc(cfg config.ServerConfig, provider auth.Provider) func(context.Context) map[string]string {
	hasAuthHeaders := provider.Name() != "none"
	// When Auth is configured, cfg.Headers become Layer 1 metadata (not legacy auth fallback)
	hasMetadata := cfg.Auth != nil && len(cfg.Headers) > 0

	if !hasAuthHeaders && !hasMetadata {
		return nil
	}

	// Pre-expand metadata headers once at construction time
	var metadata map[string]string
	if hasMetadata {
		metadata = make(map[string]string, len(cfg.Headers))
		for k, v := range cfg.Headers {
			metadata[k] = auth.ExpandEnv(v)
		}
		slog.Info("non-auth metadata headers configured", "component", "client", "server", cfg.Name, "count", len(metadata))
	}

	return func(ctx context.Context) map[string]string {
		m := make(map[string]string)
		// Layer 1: non-auth metadata (lowest priority)
		for k, v := range metadata {
			m[k] = v
		}
		// Layers 2+3: auth headers (additional secrets + auth-specific, win on conflict)
		for k, v := range provider.Headers(ctx) {
			m[k] = v
		}
		return m
	}
}

func envSlice(env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	result := make([]string, 0, len(env))
	for k, v := range env {
		result = append(result, fmt.Sprintf("%s=%s", k, auth.ExpandEnv(v)))
	}
	return result
}
