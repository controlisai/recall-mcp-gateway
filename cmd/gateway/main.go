package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"sync/atomic"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/controlisai/recall-mcp-gateway/internal/admin"
	"github.com/controlisai/recall-mcp-gateway/internal/alerts"
	"github.com/controlisai/recall-mcp-gateway/internal/approval"
	"github.com/controlisai/recall-mcp-gateway/internal/audit"
	proxyauth "github.com/controlisai/recall-mcp-gateway/internal/auth"
	proxyredis "github.com/controlisai/recall-mcp-gateway/internal/redis"
	"github.com/controlisai/recall-mcp-gateway/internal/baseline"
	"github.com/controlisai/recall-mcp-gateway/internal/config"
	"github.com/controlisai/recall-mcp-gateway/internal/dashboard"
	"github.com/controlisai/recall-mcp-gateway/internal/detect"
	"github.com/controlisai/recall-mcp-gateway/internal/engine"
	"github.com/controlisai/recall-mcp-gateway/internal/platform"
	"github.com/controlisai/recall-mcp-gateway/internal/proxy"
	"github.com/controlisai/recall-mcp-gateway/internal/recommend"
	"github.com/controlisai/recall-mcp-gateway/internal/review"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/attributes"
	opaGov "github.com/controlisai/recall-mcp-gateway/internal/governance/opa"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/rules"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/schedule"
	"github.com/controlisai/recall-mcp-gateway/internal/governance/velocity"
	"github.com/controlisai/recall-mcp-gateway/internal/models"
	modelanthropic "github.com/controlisai/recall-mcp-gateway/internal/models/anthropic"
	modelollama "github.com/controlisai/recall-mcp-gateway/internal/models/ollama"
	modelopenai "github.com/controlisai/recall-mcp-gateway/internal/models/openai"
	"github.com/controlisai/recall-mcp-gateway/internal/store"
	"github.com/controlisai/recall-mcp-gateway/internal/tracing"
	"github.com/controlisai/recall-mcp-gateway/internal/upstream"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// version is set by -ldflags at build time
var version = "dev"

func main() {
	cfgPath := flag.String("config", "", "Path to configuration file")
	showVersion := flag.Bool("version", false, "Print version and exit")
	resetDB := flag.Bool("reset", false, "Delete gateway database and exit with clean state")
	flag.Parse()

	if *showVersion {
		fmt.Printf("recall-mcp-gateway %s\n", version)
		os.Exit(0)
	}

	if *resetDB {
		dataDir := config.DataDir()
		dbPath := filepath.Join(dataDir, "gateway.db")
		removed := false
		if err := os.Remove(dbPath); err == nil {
			fmt.Printf("Deleted %s\n", dbPath)
			removed = true
		}
		// Also remove WAL/SHM files
		for _, suffix := range []string{"-wal", "-shm"} {
			if err := os.Remove(dbPath + suffix); err == nil {
				fmt.Printf("Deleted %s%s\n", dbPath, suffix)
			}
		}
		if !removed {
			fmt.Printf("No database found at %s (already clean)\n", dbPath)
		} else {
			fmt.Println("Gateway reset complete. Restart to begin fresh.")
		}
		os.Exit(0)
	}

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	// Initialize structured logging (before any slog calls)
	if v := os.Getenv("RECALL_LOG_LEVEL"); v != "" {
		cfg.Proxy.LogLevel = v
	}
	var logLevel slog.LevelVar
	switch strings.ToLower(cfg.Proxy.LogLevel) {
	case "debug":
		logLevel.Set(slog.LevelDebug)
	case "warn":
		logLevel.Set(slog.LevelWarn)
	case "error":
		logLevel.Set(slog.LevelError)
	default:
		logLevel.Set(slog.LevelInfo)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: &logLevel})))

	// Env var overrides for config fields
	if v := os.Getenv("RECALL_DASHBOARD_PASS_HASH"); v != "" {
		cfg.Proxy.DashboardPassHash = v
	}
	if v := os.Getenv("RECALL_MAX_BODY_SIZE"); v != "" {
		cfg.Proxy.MaxBodySize = v
	}
	if v := os.Getenv("RECALL_RATE_LIMIT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Proxy.RateLimit = n
		} else {
			slog.Warn("invalid env var", "var", "RECALL_RATE_LIMIT", "value", v)
		}
	}
	if v := os.Getenv("RECALL_METRICS_ENABLED"); v != "" {
		enabled := v == "true" || v == "1"
		cfg.Proxy.MetricsEnabled = &enabled
	}
	if v := os.Getenv("RECALL_SKIP_LOCAL_RULES"); v != "" {
		skip := v == "true" || v == "1"
		cfg.Proxy.SkipLocalRules = &skip
	}
	if v := os.Getenv("RECALL_PRODUCT"); v != "" {
		cfg.Proxy.Product = v
	}
	logAttrs := []any{"version", version}
	if cfg.Proxy.Product != "" {
		logAttrs = append(logAttrs, "product", cfg.Proxy.Product)
	}
	slog.Info("configuration", logAttrs...)

	// Initialize OpenTelemetry tracing (before any spans are created).
	// Also supports OTEL_EXPORTER_OTLP_ENDPOINT env var override.
	tracingEndpoint := cfg.Proxy.Tracing.Endpoint
	if v := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); v != "" {
		tracingEndpoint = v
	}
	serviceName := cfg.Proxy.Tracing.ServiceName
	if serviceName == "" {
		serviceName = "recall-mcp-gateway"
	}
	if cfg.Proxy.Tracing.Enabled || tracingEndpoint != "" {
		shutdownTracing, err := tracing.InitTracing(context.Background(), serviceName, tracingEndpoint)
		if err != nil {
			slog.Error("failed to initialize tracing", "error", err)
		} else {
			defer shutdownTracing(context.Background())
		}
	}

	// Gateway database — PostgreSQL (shared, multi-pod) or SQLite (standalone).
	// Opens FIRST so servers/agents/rules can be loaded from DB before wiring.
	var gwDB *store.GatewayDB
	var pgNotifier *store.Notifier
	if cfg.HasPostgres() {
		pgURL := os.ExpandEnv(cfg.Postgres.URL)
		gwDB, err = store.OpenPostgres(pgURL, cfg.Postgres.MaxConns)
		if err != nil {
			log.Fatalf("postgres: %v", err)
		}
		pgNotifier, err = store.NewNotifier(pgURL)
		if err != nil {
			log.Fatalf("pg notifier: %v", err)
		}
		defer pgNotifier.Close()
		slog.Info("gateway database ready", "backend", "postgres")
	} else {
		gwDBPath := filepath.Join(filepath.Dir(config.SavedConfigPath()), "gateway.db")
		gwDB, err = store.Open(gwDBPath)
		if err != nil {
			log.Fatalf("gateway database: %v", err)
		}
		slog.Info("gateway database ready", "backend", "sqlite", "path", gwDBPath)
	}
	defer gwDB.Close()

	// Phase 1: Create auth tables (users, sessions, roles) — idempotent
	userStore := proxyauth.NewUserStore(gwDB.DB())
	if err := userStore.CreateSchema(); err != nil {
		slog.Warn("failed to create users schema", "error", err)
	}
	sessionTTL := 8 * time.Hour
	sessionStore := proxyauth.NewSessionStore(gwDB.DB(), sessionTTL)
	if err := sessionStore.CreateSchema(); err != nil {
		slog.Warn("failed to create sessions schema", "error", err)
	}
	defer sessionStore.Stop()
	roleStore := proxyauth.NewRoleStore(gwDB.DB())
	if err := roleStore.CreateSchema(); err != nil {
		slog.Warn("failed to create roles schema", "error", err)
	}

	// Phase 1: License manager
	licenseManager := proxyauth.NewLicenseManager(cfg.LicenseFile, filepath.Dir(config.SavedConfigPath()), nil)

	// Phase 1: RBAC enforcer
	rbacEnforcer := proxyauth.NewRBACEnforcer(roleStore, userStore, sessionStore, cfg.Proxy.Approval.AdminKey)

	// Phase 1: OIDC provider + handlers (if configured)
	var oidcHandlers *proxyauth.OIDCHandlers
	if cfg.Auth != nil && cfg.Auth.OIDC != nil && cfg.Auth.OIDC.Enabled {
		oidcCfg := proxyauth.OIDCConfig{
			Enabled:         true,
			Issuer:          cfg.Auth.OIDC.Issuer,
			ClientID:        cfg.Auth.OIDC.ClientID,
			ClientSecret:    cfg.Auth.OIDC.ClientSecret,
			RedirectURI:     cfg.Auth.OIDC.RedirectURI,
			Scopes:          cfg.Auth.OIDC.Scopes,
			AutoCreateUsers: cfg.Auth.OIDC.AutoCreateUsers,
			DefaultRole:     cfg.Auth.OIDC.DefaultRole,
		}
		oidcProvider, err := proxyauth.NewOIDCProvider(oidcCfg)
		if err != nil {
			slog.Warn("OIDC provider init failed — SSO disabled", "error", err)
		} else {
			var claimMapper *proxyauth.ClaimMapper
			if cfg.Auth.ClaimMapping != nil {
				var rules []proxyauth.MappingRule
				for _, r := range cfg.Auth.ClaimMapping.Rules {
					rules = append(rules, proxyauth.MappingRule{ClaimValue: r.ClaimValue, Role: r.Role})
				}
				claimMapper = proxyauth.NewClaimMapper(proxyauth.ClaimMappingConfig{
					RoleClaim:   cfg.Auth.ClaimMapping.RoleClaim,
					Rules:       rules,
					DefaultRole: cfg.Auth.ClaimMapping.DefaultRole,
				})
			}
			oidcHandlers = proxyauth.NewOIDCHandlers(oidcProvider, userStore, sessionStore, claimMapper)
			slog.Info("OIDC authentication enabled", "issuer", oidcCfg.Issuer)
		}
	}

	// Seed empty tables from YAML config (first-run migration).
	// Once DB has data, YAML servers/agents/rules are ignored — DB is authoritative.
	gwDB.SeedFromConfig(cfg)

	// Load servers from DB (authoritative source)
	dbServers, err := gwDB.LoadServers()
	if err != nil {
		log.Fatalf("load servers from DB: %v", err)
	}
	slog.Info("servers loaded from DB", "count", len(dbServers))

	// Load agents from DB (authoritative source)
	dbAgents, err := gwDB.LoadAgents()
	if err != nil {
		log.Fatalf("load agents from DB: %v", err)
	}
	slog.Info("agents loaded from DB", "count", len(dbAgents))

	// Load rules from DB (authoritative source)
	dbRules, err := gwDB.LoadRules()
	if err != nil {
		log.Fatalf("load rules from DB: %v", err)
	}
	slog.Info("rules loaded from DB", "count", len(dbRules))

	// Connect to upstream MCP servers (with OAuth support)
	oauthConnector := upstream.NewOAuthConnector(cfg.Proxy.OAuthCallbackPort)
	pool := upstream.NewPool(dbServers, oauthConnector)

	// Wire per-server tool annotation overrides
	annotOverrides := make(map[string][]config.ToolAnnotationOverride)
	for _, s := range dbServers {
		if len(s.ToolAnnotations) > 0 {
			annotOverrides[s.Name] = s.ToolAnnotations
		}
	}
	if len(annotOverrides) > 0 {
		pool.Registry().SetAnnotationOverrides(annotOverrides)
		slog.Info("tool annotation overrides configured", "servers", len(annotOverrides))
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := pool.Connect(ctx); err != nil {
		log.Fatalf("upstream pool: %v", err)
	}

	// Audit store
	var auditor audit.AuditStore
	auditCfg := cfg.Proxy.Audit
	// Env var overrides
	if envPath := os.Getenv("RECALL_AUDIT_PATH"); envPath != "" {
		auditCfg.Path = envPath
	}
	if envRet := os.Getenv("RECALL_AUDIT_RETENTION"); envRet != "" {
		auditCfg.Retention = envRet
	}
	switch auditCfg.Storage {
	case "sqlite", "db":
		retention, err := config.ParseRetention(auditCfg.Retention)
		if err != nil {
			log.Fatalf("audit retention: %v", err)
		}
		if auditCfg.Path == "" {
			// No separate path — use shared gateway.db
			auditor, err = audit.NewSQLiteStoreWithDB(gwDB.DB(), audit.SQLiteConfig{
				Retention:  retention,
				MaxEntries: auditCfg.MaxEntries,
			})
			if err != nil {
				log.Fatalf("audit sqlite (gateway.db): %v", err)
			}
			slog.Info("audit configured", "storage", "sqlite", "path", "gateway.db (shared)", "retention", auditCfg.Retention)
		} else {
			auditor, err = audit.NewSQLiteStore(audit.SQLiteConfig{
				Path:       auditCfg.Path,
				Retention:  retention,
				MaxEntries: auditCfg.MaxEntries,
			})
			if err != nil {
				log.Fatalf("audit sqlite: %v", err)
			}
			slog.Info("audit configured", "storage", "sqlite", "path", auditCfg.Path, "retention", auditCfg.Retention)
		}
	case "jsonl":
		if auditCfg.Path != "" {
			auditor, err = audit.NewFileLogger(auditCfg.Path)
			if err != nil {
				log.Fatalf("audit log: %v", err)
			}
			slog.Info("audit configured", "storage", "jsonl", "path", auditCfg.Path)
		} else {
			auditor = audit.NewLogger(os.Stderr)
			slog.Info("audit configured", "storage", "jsonl", "path", "stderr")
		}
	case "memory":
		auditor = audit.NewLogger(os.Stderr)
		slog.Info("audit configured", "storage", "memory")
	default:
		slog.Warn("unknown audit storage, falling back to memory", "storage", auditCfg.Storage)
		auditor = audit.NewLogger(os.Stderr)
	}

	// Verify audit hash chain integrity on startup (last 100 entries)
	if recentEntries := auditor.RecentN(100); len(recentEntries) > 1 {
		if tampered := audit.VerifyChain(recentEntries); tampered >= 0 {
			slog.Warn("audit hash chain integrity check failed", "component", "audit", "tampered_at_index", tampered, "entries_checked", len(recentEntries))
		} else {
			slog.Info("audit hash chain verified", "component", "audit", "entries_checked", len(recentEntries))
		}
	}

	// Wire auditor to pool for persistent connection events
	pool.SetAuditor(auditor)
	pool.LoadEventsFromAudit()

	// Alert on persistent server failures (>5 min down) — log + audit entry
	pool.SetOnServerDown(func(serverName string, downSince time.Time) {
		slog.Warn("server down for >5 minutes", "component", "alert", "server", serverName, "downSince", downSince.Format("15:04:05"))
		auditor.Log(audit.Entry{
			Timestamp:     time.Now().UTC(),
			RequestID:     fmt.Sprintf("alert-%s-%d", serverName, time.Now().UnixMilli()),
			AgentID:       "system",
			Tool:          "(server-health)",
			Server:        serverName,
			Decision:      "block",
			DecisionReason: fmt.Sprintf("Server %s has been down for >5 minutes", serverName),
			IsError:       true,
			ErrorMessage:  fmt.Sprintf("persistent failure since %s", downSince.Format("15:04:05")),
			ErrorCategory: "network",
			Mode:          "health-check",
		})
	})

	// Agent auth — loaded from DB (authoritative source)
	auth := proxy.NewAgentAuthenticator(dbAgents)
	if auth.IsAnonymous() {
		slog.Info("auth configured", "mode", "anonymous")
	} else {
		slog.Info("auth configured", "agents", len(dbAgents))
	}

	// Rule engine — loaded from DB (authoritative source)
	ruleEngine := rules.NewEngine(dbRules)
	ruleEngine.SetPersistDB(gwDB.DB())
	if cfg.Proxy.DefaultAction != "" {
		ruleEngine.SetDefaultAction(cfg.Proxy.DefaultAction)
		slog.Info("default action configured", "action", cfg.Proxy.DefaultAction)
	}
	// Redis client (optional — for multi-pod shared state)
	var redisClient *proxyredis.Client
	if cfg.Redis != nil && cfg.Redis.URL != "" {
		var err error
		redisClient, err = proxyredis.NewClient(proxyredis.Config{
			URL:      os.ExpandEnv(cfg.Redis.URL),
			PoolSize: cfg.Redis.PoolSize,
			Password: os.ExpandEnv(cfg.Redis.Password),
			TLS:      cfg.Redis.TLS,
		})
		if err != nil {
			slog.Warn("redis connection failed, running in standalone mode", "error", err)
		} else {
			slog.Info("gateway mode", "mode", "cluster", "redis", cfg.Redis.URL)
			defer redisClient.Close()
		}
	}
	if redisClient == nil {
		slog.Info("gateway mode", "mode", "standalone")
	}

	// Cross-pod config sync via PG LISTEN/NOTIFY (multi-pod only).
	if pgNotifier != nil {
		ruleEngine.SetConfigNotifier(pgNotifier.For("rules"))
		slog.Info("config sync configured", "backend", "pg-notify")
	}
	// Redis: rate limiting only (multi-pod). SSE relay wired in dashboard section.
	if redisClient != nil {
		ruleEngine.SetRateLimiter(proxyredis.NewRedisRateLimiter(redisClient.Unwrap()))
		slog.Info("rate limiter configured", "storage", "redis")
	}

	approvalTTL, _ := config.ParseRetention(cfg.Proxy.Approval.TTL)
	if approvalTTL == 0 {
		approvalTTL = 5 * time.Minute
	}
	var approvalStore approval.StoreInterface
	switch cfg.Proxy.Approval.Storage {
	case "memory":
		approvalStore = approval.NewStore(approvalTTL)
		slog.Info("approval store configured", "storage", "memory", "ttl", approvalTTL)
	default: // "sqlite" or "" — persist by default for restart resilience
		approvalPath := cfg.Proxy.Approval.Path
		if approvalPath == "" {
			// No separate path — use shared gateway.db
			sqliteStore, err := approval.NewSQLiteStoreWithDB(gwDB.DB(), approvalTTL)
			if err != nil {
				slog.Warn("approval sqlite (gateway.db) failed, falling back to memory", "error", err)
				approvalStore = approval.NewStore(approvalTTL)
			} else {
				approvalStore = sqliteStore
				slog.Info("approval store configured", "storage", "sqlite", "path", "gateway.db (shared)", "ttl", approvalTTL)
			}
		} else {
			sqliteStore, err := approval.NewSQLiteStore(approval.SQLiteStoreConfig{
				Path: approvalPath,
				TTL:  approvalTTL,
			})
			if err != nil {
				slog.Warn("approval sqlite failed, falling back to memory", "error", err)
				approvalStore = approval.NewStore(approvalTTL)
			} else {
				approvalStore = sqliteStore
				slog.Info("approval store configured", "storage", "sqlite", "path", approvalPath, "ttl", approvalTTL)
			}
		}
	}
	reviewStore := review.NewDBStore(gwDB.DB())
	if pgNotifier != nil {
		reviewStore.SetConfigNotifier(pgNotifier.For("reviews"))
	}
	baseURL := fmt.Sprintf("http://localhost:%d", cfg.Proxy.Port)

	// Approval secret for requestState AEAD encryption
	approvalSecret := ""
	if cfg.AuthServer != nil {
		approvalSecret = cfg.AuthServer.ApprovalSecret
	}
	if cfg.HasExternalAS() && approvalSecret == "" {
		slog.Warn("approval_secret is empty — consent tokens use ephemeral key and will not survive restart",
			"component", "config")
	}
	if len(cfg.Proxy.AllowedOrigins) == 0 && cfg.HasExternalAS() {
		slog.Warn("allowed_origins is empty — all origins are allowed; configure for production",
			"component", "config")
	}

	// Token revocation store and JTI cache — declared here so Redis relay can reference them.
	// Both are always SQLite-backed (durable per pod); Redis pub/sub replicates mutations.
	var tokenRevocations *proxyauth.RevocationStore
	var jtiCache *proxyauth.JTICache

	// Auth server configuration: external AS (JWT validation) or built-in OAuth
	oauthServer := admin.NewOAuthServer(baseURL)
	if cfg.HasExternalAS() {
		// External AS mode: validate JWTs, PRM points to external issuer
		as := cfg.AuthServer
		jwksURL := as.JWKSURL
		if jwksURL == "" {
			jwksURL = strings.TrimRight(as.Issuer, "/") + "/.well-known/jwks.json"
		}
		jwksFetcher := proxyauth.NewJWKSFetcher(jwksURL)
		jwtValidator := proxyauth.NewJWTValidator(as.Issuer, as.Audience, jwksFetcher)
		if as.MaxDelegationDepth > 0 {
			jwtValidator.SetMaxDelegationDepth(as.MaxDelegationDepth)
		} else {
			slog.Warn("delegation depth unlimited — consider setting max_delegation_depth for production",
				"component", "auth", "issuer", as.Issuer)
		}
		// Revocation store — backed by shared gateway.db.
		// Redis pub/sub replicates revocations across pods (wired below after auth setup).
		tokenRevocations = proxyauth.NewRevocationStoreWithDB(gwDB.DB())
		jwtValidator.SetRevocationStore(tokenRevocations)
		slog.Info("revocation store configured", "storage", "gateway.db (shared)")
		// JTI cache — backed by shared gateway.db.
		// Redis pub/sub replicates JTI entries across pods (wired below after auth setup).
		jtiCache = proxyauth.NewJTICacheWithDB(gwDB.DB())
		jwtValidator.SetJTICache(jtiCache)
		slog.Info("jti cache configured", "storage", "gateway.db (shared)")
		auth.SetJWTValidator(jwtValidator)
		oauthServer.SetExternalAS(as.Issuer)
		oauthServer.SetJWTValidator(jwtValidator)
		// Token issuer for RFC 8693 token exchange (delegation)
		var tokenIssuer *proxyauth.TokenIssuer
		var tokenIssuerErr error
		if as.SigningKeyFile != "" {
			tokenIssuer, tokenIssuerErr = proxyauth.NewTokenIssuerFromPEM(baseURL, as.SigningKeyFile)
			if tokenIssuerErr == nil {
				slog.Info("token exchange enabled", "component", "oauth", "issuer", baseURL, "key", "persistent (PEM)")
			} else {
				slog.Warn("failed to load signing key from PEM, falling back to ephemeral", "error", tokenIssuerErr)
			}
		}
		if tokenIssuer == nil {
			tokenIssuer, tokenIssuerErr = proxyauth.NewTokenIssuer(baseURL)
			if tokenIssuerErr == nil {
				slog.Info("token exchange enabled", "component", "oauth", "issuer", baseURL, "key", "ephemeral (regenerated on restart)")
			}
		}
		if tokenIssuer != nil {
			oauthServer.SetTokenIssuer(tokenIssuer)
		}
		slog.Info("auth configured", "mode", "external-as", "issuer", as.Issuer, "audience", as.Audience)
	} else {
		// Built-in OAuth AS mode
		if gwDB != nil {
			oauthServer.SetPersistDB(gwDB.DB())
		} else {
			oauthTokensPath := filepath.Join(filepath.Dir(config.SavedConfigPath()), "oauth-tokens.json")
			oauthServer.SetPersistPath(oauthTokensPath)
		}
		auth.SetOAuthValidator(oauthServer)
	}
	approvalNotif := approval.NewWebhookNotifier("", baseURL)

	// Cross-pod security state sync (revocations, JTI) via PG LISTEN/NOTIFY.
	if pgNotifier != nil && cfg.HasExternalAS() {
		if tokenRevocations != nil {
			tokenRevocations.SetOnRevoke(func(hash string, expiresAt time.Time) {
				pgNotifier.Publish(ctx, "revocations") //nolint:errcheck
			})
		}
		if jtiCache != nil {
			jtiCache.SetOnRecord(func(jti string, expiresAt time.Time) {
				pgNotifier.Publish(ctx, "jti") //nolint:errcheck
			})
		}
		slog.Info("security state sync configured", "backend", "pg-notify")
	}

	// Baseline tracker — load persisted state from gateway.db if available.
	tracker := baseline.NewTracker()
	latencyTracker := baseline.NewLatencyTracker()
	if state, err := baseline.LoadStateFromDB(gwDB.DB()); err == nil && state != nil {
		tracker.SetBaselines(state.Baselines)
		tracker.SetDriftState(state.AgentHistograms, state.AgentDistributions)
		latencyTracker.SetServers(state.ServerHealth)
	} else if err != nil {
		slog.Warn("failed to load baseline state from gateway.db", "component", "baseline", "error", err)
	}

	// Apply baseline defaults for servers with server_type configured.
	// Gives anomaly detection behavioral expectations from minute one.
	for _, sc := range dbServers {
		if sc.ServerType == "" {
			continue
		}
		profile := baseline.GetProfile(sc.ServerType)
		if profile == nil {
			slog.Warn("unknown server_type for baseline profile", "server", sc.Name, "server_type", sc.ServerType)
			continue
		}
		// Get tool names for this server from the registry
		serverTools := pool.Registry().ServerTools(sc.Name)
		toolNames := make([]string, len(serverTools))
		for i, t := range serverTools {
			toolNames[i] = t.Name
		}
		// Apply defaults for a wildcard agent "*" — applies to any agent using these tools
		if n := tracker.ApplyDefaults("*", toolNames, profile); n > 0 {
			slog.Info("applied baseline defaults", "server", sc.Name, "profile", sc.ServerType, "tools", n)
		}
	}

	// Alert detector + webhook
	alertDetector := alerts.NewDetector(tracker)
	alertWebhookURL := ""
	if len(cfg.Alerts) > 0 && cfg.Alerts[0].Notify != "" {
		alertWebhookURL = cfg.Alerts[0].Notify
	}
	alertWebhook := alerts.NewWebhookSender(alertWebhookURL, baseURL+"/dashboard")

	// Safety monitor (structural safety rails)
	safetyMonitor := detect.NewSafetyMonitor()

	// Cross-agent correlation tracker (D1)
	correlationTracker := baseline.NewCorrelationTracker()

	// Engine bridge (connected mode)
	var bridge *engine.Bridge
	if cfg.IsConnectedMode() {
		bridge = engine.NewBridge(engine.BridgeConfig{
			EngineURL:                cfg.Proxy.EngineURL,
			ConsoleAPIURL:            cfg.Proxy.ConsoleAPIURL,
			APIKey:                   cfg.Proxy.APIKey,
			OrgID:                    cfg.Proxy.DefaultOrgID,
			BlockOnEngineUnavailable: false,
			AutoRegister:             true,
		})
		slog.Info("engine connected", "url", cfg.Proxy.EngineURL)
	}

	// Platform client (connected mode)
	platformClient := platform.NewClient(cfg.Proxy.ConsoleAPIURL, cfg.Proxy.ServiceToken)

	// Create MCP proxy server — wires ALL components into the hot path
	proxyServer := proxy.NewServer(proxy.ServerConfig{
		Pool:          pool,
		Auth:          auth,
		Auditor:       auditor,
		Servers:       dbServers,
		Rules:         dbRules,
		RuleEngine:    ruleEngine,
		Agents:        dbAgents,
		Products:      cfg.Products,
		ApprovalStore:  approvalStore,
		ApprovalNotif:  approvalNotif,
		BaseURL:        baseURL,
		ApprovalSecret: approvalSecret,
		EngineBridge:  bridge,
		DefaultOrgID:  cfg.Proxy.DefaultOrgID,
		Tracker:       tracker,
		Latency:       latencyTracker,
		AlertDetector: alertDetector,
		AlertWebhook:  alertWebhook,
		SafetyMonitor:      safetyMonitor,
		CorrelationTracker: correlationTracker,
		SkipLocalRules:     cfg.ShouldSkipLocalRules(),
		ClientTTLMs:    cfg.Proxy.ClientTTLMs,
	})

	// Wire upstream tool change notifications → proxy tool refresh.
	// When a modern upstream server sends notifications/tools/list_changed,
	// the pool triggers RefreshTools which re-registers tools with mcp-go
	// (which in turn notifies subscribed clients automatically).
	pool.SetOnToolsChanged(func(serverName string) {
		slog.Info("upstream tool change detected, refreshing tools", "component", "pool", "server", serverName)
		proxyServer.RefreshTools()
	})

	// Re-profile tools whenever the registry is rebuilt (connect, reconnect, tool change)
	pool.SetOnRegistryRebuilt(func() {
		for _, status := range pool.Statuses() {
			tools := pool.Registry().ServerTools(status.Name)
			proxyServer.Profiler().ProfileTools(status.Name, tools)
		}
	})

	// Start baseline persistence (save every 5 min + on shutdown) using shared gateway.db.
	stopPersist := make(chan struct{})
	baseline.StartPeriodicSaveToDB(gwDB.DB(), tracker, latencyTracker, 5*time.Minute, stopPersist)

	// Recommendation engine (+ optional LLM)
	recEngine := recommend.NewEngine(proxyServer.Profiler(), tracker, ruleEngine)
	if cfg.LLM != nil && cfg.LLM.Enabled {
		completer := buildLLMCompleter(*cfg.LLM)
		llmRec := recommend.NewLLMRecommender(cfg.LLM.Provider, completer)
		if llmRec != nil {
			recEngine.SetLLM(llmRec)
			slog.Info("recommendations LLM enabled", "provider", cfg.LLM.Provider, "model", cfg.LLM.Model)
		}
	}

	// Periodic recommendation generation
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				recent := auditor.Recent()
				if len(recent) == 0 {
					continue
				}
				// Build signal summaries from recent entries
				sigCounts := make(map[string]map[string]int) // category:tool -> count
				for _, entry := range recent {
					for _, sig := range entry.Signals {
						key := sig.Category + ":" + entry.Tool
						if sigCounts[key] == nil {
							sigCounts[key] = map[string]int{"count": 0}
						}
						sigCounts[key]["count"]++
					}
				}
				var signals []recommend.SignalSummary
				seen := make(map[string]bool)
				for _, entry := range recent {
					for _, sig := range entry.Signals {
						key := sig.Category + ":" + entry.Tool
						if seen[key] {
							continue
						}
						seen[key] = true
						signals = append(signals, recommend.SignalSummary{
							Category: sig.Category,
							Tool:     entry.Tool,
							Count:    sigCounts[key]["count"],
						})
					}
				}
				recEngine.Generate(signals)
			}
		}
	}()

	// HTTP mux
	mux := http.NewServeMux()
	if cfg.HasExternalAS() {
		// External AS: only register PRM endpoint (no /register, /authorize, /token)
		oauthServer.RegisterPRM(mux)
	} else {
		// Built-in OAuth: register all OAuth endpoints
		oauthServer.RegisterRoutes(mux)
	}
	mux.Handle("/healthz", admin.HealthHandler())
	mux.Handle("/readyz", admin.ReadyHandler(pool.IsReady))
	if cfg.IsMetricsEnabled() {
		mux.Handle("/metrics", promhttp.Handler())
		slog.Info("metrics endpoint enabled", "path", "/metrics")
	}

	// PII/credential detector (used by admin detection handler + model proxy later)
	contentDetector := detect.NewContentDetector()
	// Load detection config from database
	detectionCfg := detect.DefaultDetectionConfig()
	if cfgJSON, _ := gwDB.GetModelConfig("detection_config"); cfgJSON != "" {
		json.Unmarshal([]byte(cfgJSON), &detectionCfg)
	}
	if customJSON, _ := gwDB.GetModelConfig("detection_custom_patterns"); customJSON != "" {
		var custom []detect.PatternDef
		json.Unmarshal([]byte(customJSON), &custom)
		detectionCfg.CustomPatterns = custom
	}
	contentDetector.UpdateConfig(detectionCfg)

	// Admin APIs
	admin.NewAuditHandlers(auditor).RegisterRoutes(mux)
	approvalHandlers := admin.NewApprovalHandlers(approvalStore, cfg.Proxy.Approval.AdminKey)
	approvalHandlers.TrustedProxies = admin.ParseTrustedProxies(cfg.Proxy.TrustedProxies)
	if approvalSecret != "" && baseURL != "" {
		approvalHandlers.SetSigner(approval.NewSignedURLGenerator(approvalSecret, baseURL))
	}
	approvalHandlers.RegisterRoutes(mux)
	if tokenRevocations != nil {
		admin.NewRevocationHandler(tokenRevocations, cfg.Proxy.Approval.AdminKey).RegisterRoutes(mux)
	}
	if cfg.Proxy.Approval.SlackSigningSecret != "" {
		admin.NewSlackHandler(approvalStore, cfg.Proxy.Approval.SlackSigningSecret).RegisterRoutes(mux)
		slog.Info("slack callback enabled", "endpoint", "/slack/callback")
	}
	admin.NewReviewHandlers(reviewStore).RegisterRoutes(mux)
	admin.NewWebhookHandlers(approvalNotif, alertWebhook).RegisterRoutes(mux)
	admin.NewRecommendHandlers(recEngine, ruleEngine).RegisterRoutes(mux)
	rulesHandlers := admin.NewRulesHandlers(ruleEngine, proxyServer.Profiler(), cfg.Proxy.Approval.AdminKey)
	rulesHandlers.RegisterRoutes(mux)
	platformHandlers := admin.NewPlatformHandlers(platformClient, "", cfg.Proxy.ConsoleAPIURL)
	platformHandlers.SetOnConnect(func(params admin.ConnectParams) {
		slog.Info("platform connected", "component", "platform", "console", params.ConsoleAPIURL)

		// Wire engine bridge for two-layer evaluation
		if params.EngineURL != "" {
			newBridge := engine.NewBridge(engine.BridgeConfig{
				EngineURL:                params.EngineURL,
				ConsoleAPIURL:            params.ConsoleAPIURL,
				APIKey:                   params.APIKey,
				OrgID:                    params.DefaultOrgID,
				BlockOnEngineUnavailable: false,
				AutoRegister:             true,
			})
			proxyServer.SetEngineBridge(newBridge)
			slog.Info("engine bridge wired", "component", "platform", "url", params.EngineURL)
		}
	})
	platformHandlers.RegisterRoutes(mux)
	admin.NewWorkflowHandlers(proxyServer.WorkflowDetector(), proxyServer.History()).RegisterRoutes(mux)
	serverMgmt := admin.NewServerManagementHandlers(pool, gwDB, proxyServer.RefreshTools)
	if pgNotifier != nil {
		serverMgmt.SetConfigNotifier(pgNotifier.For("servers"))
	}
	serverMgmt.SetCorrelationTracker(correlationTracker)
	serverMgmt.RegisterRoutes(mux)
	admin.NewBaselineHandlers(tracker).RegisterRoutes(mux)
	admin.NewSequenceHandlers(auditor).RegisterRoutes(mux)
	admin.NewToolReliabilityHandlers(auditor).RegisterRoutes(mux)
	admin.NewToolAcknowledgmentHandlers(gwDB).RegisterRoutes(mux)
	toolOverrideHandlers := admin.NewToolOverrideHandlers(gwDB, proxyServer.Profiler())
	toolOverrideHandlers.RegisterRoutes(mux)
	toolOverrideHandlers.LoadPersistedOverrides()
	admin.NewRulesStatsHandlers(auditor, ruleEngine).RegisterRoutes(mux)
	admin.NewExportHandlers(auditor).RegisterRoutes(mux)
	// PII/PHI detection configuration
	admin.NewDetectionHandlers(admin.DetectionHandlerDeps{
		Detector: contentDetector,
		DB:       gwDB,
	}).RegisterRoutes(mux)
	// Phase 4: aggregate evals
	var evalsAgentProvider admin.AgentProvider
	// Set after agentHandlers creation below
	evalsHandlers := admin.NewEvalsHandlers(auditor, func() []config.AgentConfig { return evalsAgentProvider() })
	evalsHandlers.RegisterRoutes(mux)
	// Runtime config handler — hot-reload header mode, approval TTL, origins
	configHandlers := admin.NewConfigHandlers(admin.ConfigHandlersConfig{
		ProxyServer:   proxyServer,
		ApprovalStore: approvalStore,
	})
	configHandlers.RegisterRoutes(mux)
	auditPersistent := cfg.Proxy.Audit.Storage == "sqlite" || cfg.Proxy.Audit.Storage == "jsonl"
	metricsOn := cfg.Proxy.MetricsEnabled == nil || *cfg.Proxy.MetricsEnabled // default true
	tracingOn := cfg.Proxy.Tracing.Enabled // only true when explicitly enabled, not just endpoint present

	// InsightsDeps — AgentProvider set below after agentHandlers creation
	var insightsAgentProvider admin.AgentProvider
	agentHandlers := admin.NewAgentHandlers(dbAgents, func(agents []config.AgentConfig) {
		proxyServer.UpdateToolFilter(agents)
		auth.Swap(agents) // update token→agent mapping
	})
	// Enable agent persistence using shared DB.
	agentHandlers.SetPersistDB(gwDB.DB())
	agentHandlers.SetSettingGetter(func(key string) (string, error) {
		return gwDB.GetModelConfig(key)
	})
	if pgNotifier != nil {
		agentHandlers.SetConfigNotifier(pgNotifier.For("agents"))
	}
	// Re-sync auth after loading persisted agents
	auth.Swap(agentHandlers.Agents())
	// Wire agent provider so recommendation engine and insights consider blockedTools
	recEngine.SetAgentProvider(agentHandlers.Agents)
	recEngine.SetAuditor(auditor)
	evalsAgentProvider = agentHandlers.Agents
	insightsAgentProvider = agentHandlers.Agents
	// Wire Phase 3A governance observability dependencies + Phase 1 detection features
	agentHandlers.SetGovernanceDeps(admin.GovernanceDeps{
		Profiler:         proxyServer.Profiler(),
		RuleEngine:       ruleEngine,
		Tracker:          tracker,
		Auditor:          auditor,
		AgentProvider:    agentHandlers.Agents,
		ErrorAnalyzer:    proxyServer.ErrorAnalyzer(),
		DataFlowTracker:  proxyServer.DataFlow(),
		AlertDetector:    alertDetector,
		History:          proxyServer.History(),
		WorkflowDetector: proxyServer.WorkflowDetector(),
		SafetyMonitor:    safetyMonitor,
	})
	agentHandlers.RegisterRoutes(mux)
	admin.NewAlertHandlers(alertDetector, proxyServer.DataFlow()).RegisterRoutes(mux)

	// Subscribe to config changes from other pods.
	// PG mode: LISTEN/NOTIFY — reload from shared DB on each notification.
	// Redis mode: pub/sub — apply full JSON payload directly.
	if pgNotifier != nil {
		go func() {
			changeCh := pgNotifier.Subscribe(ctx)
			for {
				select {
				case <-ctx.Done():
					return
				case change, ok := <-changeCh:
					if !ok {
						return
					}
					switch change.Type {
					case "servers":
						if servers, err := gwDB.LoadServers(); err == nil {
							// Diff: add new servers, remove deleted ones
							current := make(map[string]bool)
							for _, s := range pool.Configs() {
								current[s.Name] = true
							}
							incoming := make(map[string]bool)
							for _, s := range servers {
								incoming[s.Name] = true
								if !current[s.Name] {
									pool.AddServer(ctx, s) //nolint:errcheck
								}
							}
							for name := range current {
								if !incoming[name] {
									pool.RemoveServer(name) //nolint:errcheck
								}
							}
							proxyServer.RefreshTools()
							slog.Info("servers synced from peer pod", "component", "pg-notify", "count", len(servers))
						}
					case "rules":
						if rules, err := gwDB.LoadRules(); err == nil {
							ruleEngine.SetRules(rules)
							slog.Info("rules synced from peer pod", "component", "pg-notify", "count", len(rules))
						}
					case "agents":
						if agents, err := gwDB.LoadAgents(); err == nil {
							agentHandlers.ReplaceAll(agents)
							auth.Swap(agents)
							slog.Info("agents synced from peer pod", "component", "pg-notify", "count", len(agents))
						}
					case "reviews":
						reviewStore.ReloadFromDB()
						slog.Info("reviews synced from peer pod", "component", "pg-notify")
					case "revocations":
						if tokenRevocations != nil {
							tokenRevocations.ReloadFromDB()
						}
					case "jti":
						if jtiCache != nil {
							jtiCache.ReloadFromDB()
						}
					}
				}
			}
		}()
		slog.Info("config sync subscriber started", "component", "pg-notify")
	}

	// Periodic per-agent compliance scoring (every 5 minutes)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				agentHandlers.RecordAllAgentCompliance()
			}
		}
	}()

	// Periodic cleanup: prune stale baselines and auto-discovered agents (every 24h)
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				pruneAge := 7 * 24 * time.Hour
				if n := tracker.PruneStale(pruneAge); n > 0 {
					slog.Info("pruned stale baselines", "count", n, "maxAge", "7d")
				}
				if n := agentHandlers.PruneAutoDiscovered(pruneAge); n > 0 {
					slog.Info("pruned stale auto-discovered agents", "count", n, "maxAge", "7d")
				}
			}
		}
	}()

	// Sync handler (platform migration)
	admin.NewSyncHandlers(admin.SyncDeps{
		PlatformHandlers: platformHandlers,
		AgentHandlers:    agentHandlers,
		Profiler:         proxyServer.Profiler(),
		RuleEngine:       ruleEngine,
		Tracker:          tracker,
		Latency:          latencyTracker,
		Version:          version,
	}).RegisterRoutes(mux)
	// Phase 1: Auto-register agents discovered from MCP initialize
	// Skip auto-registration for anonymous/system agent IDs
	proxyServer.SetOnAgentDiscovered(func(agentID string) {
		if agentID == "" || agentID == "anonymous" || agentID == "mcp" {
			return
		}
		agentHandlers.AutoRegister(agentID) // respects auto_registration setting internally
	})
	mux.Handle("/admin/v1/status", admin.StatusHandler(admin.StatusDeps{
		Pool: pool, RuleEngine: ruleEngine, Tracker: tracker,
		Latency: latencyTracker, AlertDetector: alertDetector, AgentCount: len(dbAgents),
	}))
	mux.Handle("/admin/v1/reload", admin.ReloadHandler(admin.ReloadDeps{
		ConfigPath: *cfgPath, RuleEngine: ruleEngine,
		OnReload: func(newCfg *config.Config) {
			// Reload re-reads infrastructure config (proxy settings, auth_server, etc.).
			// Agents and rules are DB-only — reload doesn't affect them.
			// Note: auth_server changes (JWT validator, PRM issuer) are NOT re-wired on reload.
			// Changing auth_server requires a restart.
			slog.Info("config reloaded", "component", "reload")
		},
	}))
	replayHandler := admin.ReplayHandler(admin.ReplayDeps{Pool: pool, Auditor: auditor})
	diffHandler := admin.DiffHandler(proxyServer.History())
	mux.HandleFunc("/admin/v1/calls/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/diff") {
			diffHandler(w, r)
		} else {
			replayHandler(w, r)
		}
	})
	mux.Handle("/admin/v1/export-config", admin.ExportConfigHandler(cfg.Proxy.Port))
	mux.HandleFunc("/admin/v1/servers/", admin.ReauthHandler(admin.ReauthDeps{
		Pool:        pool,
		OnReconnect: proxyServer.RefreshTools,
	}))

	// MCP server — wrap with X-Accel-Buffering: no to prevent nginx/reverse proxy
	// from buffering SSE responses (subscriptions/listen, streaming tool results).
	// Also intercept POST body to extract raw tool arguments BEFORE mcp-go parses them.
	// Workaround for mcp-go v1.3.0 bug where arguments are corrupted on MRTP retries.
	mcpHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Accel-Buffering", "no")
		if r.Method == http.MethodPost && r.Body != nil {
			bodyBytes, err := io.ReadAll(r.Body)
			if err == nil {
				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				// Parse JSON-RPC id and tool arguments from raw body
				var msg struct {
					ID     any `json:"id"`
					Params struct {
						Arguments map[string]any `json:"arguments"`
					} `json:"params"`
				}
				if json.Unmarshal(bodyBytes, &msg) == nil && msg.Params.Arguments != nil {
					// Key by tool name — the tool handler looks up by "rawargs:<toolName>"
					// This caches the LATEST args for each tool, which is sufficient
					// because consent retries happen within seconds of the original call.
					if name, ok := msg.Params.Arguments["__name__"]; ok {
						_ = name // unused, name is in the params not arguments
					}
					var nameMsg struct {
						Params struct {
							Name string `json:"name"`
						} `json:"params"`
					}
					if json.Unmarshal(bodyBytes, &nameMsg) == nil && nameMsg.Params.Name != "" {
						proxy.StashRawArgs("rawargs:"+nameMsg.Params.Name, msg.Params.Arguments)
					}
				}
			}
		}
		proxyServer.Handler().ServeHTTP(w, r)
	})
	if cfg.HasExternalAS() {
		// Wrap with 401 challenge middleware for MCP spec OAuth discovery
		prmURL := baseURL + "/.well-known/oauth-protected-resource"
		mux.Handle("/mcp", authChallengeMiddleware(prmURL, mcpHandler))
	} else {
		mux.Handle("/mcp", mcpHandler)
	}

	// Model proxy — /v1/chat/completions
	modelRegistry := models.NewRegistry()
	providerCircuits := models.NewProviderCircuitManager()
	credentialPool := models.NewCredentialPool()
	var costCalc *models.CostCalculator
	var budgetChecker *models.BudgetChecker
	// Phase 2: teamBudgetStore is set after model handler block; closure captures the pointer
	var teamBudgetStoreRef *proxyauth.TeamBudgetStore
	teamBudgetLookup := func(teamID string) *models.TeamBudgetInfo {
		if teamBudgetStoreRef == nil {
			return nil
		}
		b, err := teamBudgetStoreRef.Get(teamID)
		if err != nil || b == nil {
			return nil
		}
		return &models.TeamBudgetInfo{
			TeamID: b.TeamID, DailyUSD: b.DailyUSD, WeeklyUSD: b.WeeklyUSD,
			MonthlyUSD: b.MonthlyUSD, Action: b.Action,
		}
	}
	{
		modelRegistry.RegisterFactory(models.ProviderOpenAI, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
			return modelopenai.New(cfg, client)
		})
		modelRegistry.RegisterFactory(models.ProviderAnthropic, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
			return modelanthropic.New(cfg, client)
		})
		modelRegistry.RegisterFactory(models.ProviderOllama, func(cfg models.ProviderConfig, client *http.Client) models.Adapter {
			return modelollama.New(cfg, client)
		})

		// Load providers from DB (returns []models.ProviderConfig directly)
		dbProviders, err := gwDB.LoadProviders()
		if err != nil {
			slog.Error("failed to load providers from DB", "error", err)
		} else {
			modelRegistry.LoadProviders(dbProviders)
			if len(dbProviders) > 0 {
				slog.Info("model proxy providers loaded", "count", len(dbProviders))
			}

			// Load provider credentials for multi-key rotation
			if allCreds, err := gwDB.LoadCredentials(); err != nil {
				slog.Warn("failed to load provider credentials", "error", err)
			} else if len(allCreds) > 0 {
				credentialPool.LoadAll(allCreds)
				slog.Info("provider credentials loaded", "count", len(allCreds))
			}
		}

		// Load model aliases from DB
		dbAliases, err := gwDB.LoadAliases()
		if err != nil {
			slog.Error("failed to load model aliases from DB", "error", err)
		} else if len(dbAliases) > 0 {
			modelRegistry.LoadAliases(dbAliases)
			slog.Info("model aliases loaded", "count", len(dbAliases))
		}

		// Cost calculator
		costCalc = models.NewCostCalculator()
		pricing, err := gwDB.LoadModelPricing()
		if err != nil {
			slog.Error("failed to load model pricing", "error", err)
		} else {
			costCalc.LoadPricing(pricing)
			// Seed provider cost metrics from pricing table
			for _, p := range pricing {
				for _, prov := range modelRegistry.Providers() {
					if string(prov.Type) == p.ProviderType && prov.Enabled {
						modelRegistry.UpdateProviderMetrics(prov.Name, &models.ProviderMetrics{
							CostPerMillion: p.InputPerMillion,
						})
						break
					}
				}
			}
		}

		// Selection strategy from model config
		if strategy, _ := gwDB.GetModelConfig("selection_strategy"); strategy != "" {
			modelRegistry.SetSelectionStrategy(models.SelectionStrategy(strategy))
		}

		// Inference fallback toggle from model config (default: ON)
		if fallback, _ := gwDB.GetModelConfig("inference_fallback"); fallback == "false" {
			modelRegistry.SetInferenceFallback(false)
		}

		// PII/credential scanner for prompts (contentDetector already created earlier)
		promptScanner := models.ScannerFunc(func(text string) []models.SignalEntry {
			args := map[string]any{"content": text}
			detectSignals := contentDetector.Scan(args)
			var signals []models.SignalEntry
			for _, s := range detectSignals {
				signals = append(signals, models.SignalEntry{
					Name:     s.Name,
					Category: s.Category,
					Severity: s.Severity,
					Message:  s.Message,
				})
			}
			return signals
		})

		// Model rule evaluator — bridges rules.Engine to models.RuleEvaluator
		modelRuleEval := modelRuleEvaluator{engine: ruleEngine}
		budgetChecker = models.NewBudgetChecker(func(agentID string) (*models.BudgetSpend, error) {
			return gwDB.AgentSpend(agentID)
		})

		// Shared model call callback — audit + latency tracking + baselines
		modelOnCall := func(event models.ModelCallEvent) {
			// Token usage is sent as top-level Entry fields (inputTokens, outputTokens, cachedTokens) only
			// Preview fields go in Arguments for display in the UI
			args := map[string]any{}
			if event.OutboundModel != "" {
				args["outbound_model"] = event.OutboundModel
			}
			if event.PromptPreview != "" {
				args["prompt_preview"] = event.PromptPreview
			}
			if event.ResponsePreview != "" {
				args["response_preview"] = event.ResponsePreview
			}
			entry := audit.Entry{
				Timestamp: event.Timestamp, RequestID: event.RequestID,
				AgentID: event.AgentID, OrgID: event.OrgID, Tool: event.Model, Server: event.Provider,
				Decision: event.Decision, DecisionReason: event.DecisionReason,
				LatencyMs: int64(event.LatencyMs), Arguments: args,
				CostPerCall: event.CostUSD, IsError: event.IsError,
				ErrorMessage: event.ErrorMessage, IdentitySource: event.IdentitySource,
				CallType: "model", OutcomeStatus: event.OutcomeStatus,
				Mode: event.BillingMode,
				// Phase 1: Framework metadata for multi-framework audit display
				FrameworkType: event.FrameworkType,
				SessionID:     event.SessionID,
				ContextID:     event.ContextID,
				GroupingType:  event.GroupingType,
				IsSystemCall:  event.IsSystemCall,
				RetrySequence: event.RetrySequence,
				// LLM-specific fields
				Model:        event.Model,
				OutboundModel: event.OutboundModel,
				Provider:      event.Provider,
				InputTokens:  event.InputTokens,
				OutputTokens: event.OutputTokens,
				Cost:         event.CostUSD,
				PromptPreview: event.PromptPreview,
				ResponsePreview: event.ResponsePreview,
				BillingMode:  event.BillingMode,
			}
			if event.CachedTokens > 0 {
				entry.CachedTokens = &event.CachedTokens
			}
			for _, s := range event.Signals {
				entry.Signals = append(entry.Signals, audit.SignalEntry{
					Name: s.Name, Category: s.Category, Severity: s.Severity, Message: s.Message,
				})
			}
			auditor.Log(entry)
			if !event.IsError && event.Provider != "" {
				modelRegistry.UpdateProviderLatency(event.Provider, float64(event.LatencyMs))
			}
			if tracker != nil && !event.IsError {
				tracker.RecordModelCall(baseline.ModelObservation{
					AgentID: event.AgentID, Model: event.Model,
					Tokens: event.InputTokens + event.OutputTokens,
					CostUSD: event.CostUSD, SignalCount: len(event.Signals),
					Timestamp: event.Timestamp,
				})
			}
			// Auto-register agent on model call (same as MCP path)
			if event.AgentID != "" && event.AgentID != "anonymous" && event.AgentID != "passthrough" {
				agentHandlers.AutoRegister(event.AgentID)
			}
			// Set billing mode from event (determined by handler based on auth flow)
			if event.BillingMode != "" {
				agentHandlers.UpdateBillingMode(event.AgentID, event.BillingMode)
			}
		}

		// Phase 0: Session affinity store for model proxy (1h TTL, in-memory)
		affinityStore := models.NewAffinityStore(time.Hour)
		defer affinityStore.Stop()

		modelHandler := models.ChatCompletionsHandler(models.HandlerDeps{
			Registry:       modelRegistry,
			CostCalculator: costCalc,
			UsageStore:     gwDB,
			Scanner:        promptScanner,
			Rules:            &modelRuleEval,
			CircuitManager:   providerCircuits,
			BudgetChecker:    budgetChecker,
			TeamBudgetLookup: teamBudgetLookup,
			CredentialPool:   credentialPool,
			AuthEnforced:     func() bool { return !auth.IsAnonymous() },
			AgentResolver: func(r *http.Request) (string, string) {
				res := auth.AuthenticateWithClaims(r)
				if !res.OK {
					return "anonymous", "anonymous"
				}
				return res.AgentID, res.Source
			},
			AgentLookup: func(agentID string) *config.AgentConfig {
				for _, a := range agentHandlers.Agents() {
					if a.ID == agentID {
						return &a
					}
				}
				return nil
			},
			DefaultModelLookup: func() string {
				v, _ := gwDB.GetModelConfig("default_model")
				return v
			},
			OnModelCall:   modelOnCall,
			RetryConfig:   &models.RetryConfig{MaxRetries: 2, Backoff: models.DefaultBackoffConfig()},
			AffinityStore: affinityStore,
		})

		mux.Handle("/v1/chat/completions", modelHandler)

		// GET /v1/models — OpenAI-compatible model listing, filtered by agent access
		modelsListHandler := models.ModelsListHandler(models.ModelsListDeps{
			Registry:      modelRegistry,
			PricingModels: costCalc.PricingModels,
			AgentResolver: func(r *http.Request) (string, string) {
				res := auth.AuthenticateWithClaims(r)
				if !res.OK {
					return "anonymous", "anonymous"
				}
				return res.AgentID, res.Source
			},
			AgentLookup: func(agentID string) *config.AgentConfig {
				for _, a := range agentHandlers.Agents() {
					if a.ID == agentID {
						return &a
					}
				}
				return nil
			},
		})
		mux.Handle("/v1/models", modelsListHandler)

		// Anthropic-native passthrough for Claude Code (POST /v1/messages)
		mcpSessionStore := models.NewMemorySessionStore(30 * time.Minute)
		anthropicHandler := models.AnthropicPassthroughHandler(models.AnthropicPassthroughDeps{
			Registry:       modelRegistry,
			Sessions:       mcpSessionStore,
			AgentResolver: func(r *http.Request) (string, string) {
				res := auth.AuthenticateWithClaims(r)
				if !res.OK {
					return "anonymous", "anonymous"
				}
				return res.AgentID, res.Source
			},
			AgentLookup: func(id string) *config.AgentConfig {
				for _, a := range agentHandlers.Agents() {
					if a.ID == id {
						return &a
					}
				}
				return nil
			},
			BudgetChecker:    budgetChecker,
			TeamBudgetLookup: teamBudgetLookup,
			CredentialPool:   credentialPool,
			CircuitManager:   providerCircuits,
			CostCalculator: costCalc,
			UsageStore:     gwDB,
			Scanner:     promptScanner,
			Rules:       &modelRuleEval,
			OnModelCall: modelOnCall,
			AuthEnforced: func() bool { return len(agentHandlers.Agents()) > 0 },
			OnAgentSeen: func(agentID string) bool {
				return agentHandlers.AutoRegister(agentID)
			},
		})
		mux.Handle("/v1/messages", anthropicHandler)
		mux.HandleFunc("/v1/messages/count_tokens", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			w.Write([]byte(`{"type":"error","error":{"type":"not_supported_error","message":"token counting not supported — Claude Code will estimate from character counts"}}`))
		})
		mux.HandleFunc("/api/hello", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK) // connection warming probe
		})

		// Wire session store into proxy for MCP→LLM session correlation
		proxyServer.SetSessionStore(mcpSessionStore)

		slog.Info("model proxy endpoints registered", "paths", []string{"/v1/chat/completions", "/v1/models", "/v1/messages"})

		// Admin API for providers/usage/pricing
		admin.NewProviderHandlers(admin.ProviderHandlerDeps{
			Store:          gwDB,
			Registry:       modelRegistry,
			Cost:           costCalc,
			Usage:          gwDB,
			Pricing:        gwDB,
			Aliases:        gwDB,
			ModelConfig:    gwDB,
			CircuitManager: providerCircuits,
			BudgetChecker:   budgetChecker,
			AgentProvider:   insightsAgentProvider,
			CredentialStore: gwDB,
			CredentialPool:  credentialPool,
			AgentUpdater: func(agentIDs []string, defaultModel string) int {
				agents := agentHandlers.Agents()
				updated := 0
				for _, a := range agents {
					if a.ID == "system" || a.ID == "unauthorized" || a.ID == "anonymous" {
						continue
					}
					if len(agentIDs) > 0 {
						found := false
						for _, id := range agentIDs {
							if id == a.ID {
								found = true
								break
							}
						}
						if !found {
							continue
						}
					}
					agentHandlers.UpdateDefaultModel(a.ID, defaultModel)
					updated++
				}
				return updated
			},
		}).RegisterRoutes(mux)
	}

	// Consolidation handler for unified audit feed across frameworks (Phase 1)
	consolidationHandler := admin.NewConsolidationHandler(auditor, slog.Default())
	mux.Handle("/admin/v1/audit/entries", consolidationHandler)

	// Phase 2: Audit export endpoint
	auditExportHandler := audit.NewExportHandler(auditor)
	auditExportHandler.SetAuth(cfg.Proxy.Approval.AdminKey, nil) // session validator wired after dashboard
	mux.Handle("/admin/v1/audit/export", auditExportHandler)

	// Phase 2: Audit webhook subscribers (from config)
	var webhookSubs []*audit.WebhookSubscriber
	if cfg.Proxy.Audit.Webhooks != nil {
		for _, whCfg := range cfg.Proxy.Audit.Webhooks {
			flushInterval := 30 * time.Second
			if whCfg.FlushIntervalS > 0 {
				flushInterval = time.Duration(whCfg.FlushIntervalS) * time.Second
			}
			retryBackoff := time.Second
			if whCfg.RetryBackoffMs > 0 {
				retryBackoff = time.Duration(whCfg.RetryBackoffMs) * time.Millisecond
			}
			ws := audit.NewWebhookSubscriber(audit.WebhookConfig{
				Name:          whCfg.Name,
				URL:           whCfg.URL,
				Format:        whCfg.Format,
				Headers:       whCfg.Headers,
				BatchSize:     whCfg.BatchSize,
				FlushInterval: flushInterval,
				RetryMax:      whCfg.RetryMax,
				RetryBackoff:  retryBackoff,
				Secret:        whCfg.Secret,
			})
			webhookSubs = append(webhookSubs, ws)
			// Subscribe to audit events
			auditor.Subscribe(func(e audit.Entry) {
				ws.Receive(e)
			})
			slog.Info("audit webhook configured", "name", whCfg.Name, "url", whCfg.URL)
		}
	}

	// Insights handler — after model proxy setup so modelRegistry and providerCircuits are available
	mux.Handle("/admin/v1/insights", admin.InsightsHandler(admin.InsightsDeps{
		Tracker: tracker, Profiler: proxyServer.Profiler(),
		RuleEngine: ruleEngine, Auditor: auditor,
		ReviewStore:     reviewStore,
		AgentProvider:   insightsAgentProvider,
		AuditPersistent: auditPersistent,
		MetricsEnabled:  metricsOn,
		TracingEnabled:  tracingOn,
		ModelRegistry:       modelRegistry,
		ModelCircuitManager: providerCircuits,
	}))

	// Phase 0: Admin API as MCP tools at /admin/mcp (read-only)
	adminMCPServer := admin.NewAdminMCPServer(cfg.Proxy.Approval.AdminKey, admin.AdminMCPDeps{
		GetStatus: func(ctx context.Context) (any, error) {
			return map[string]any{
				"status":  "ok",
				"agents":  len(agentHandlers.Agents()),
				"servers": len(pool.Statuses()),
			}, nil
		},
		ListAgents: func(ctx context.Context) (any, error) {
			return agentHandlers.Agents(), nil
		},
		GetAgent: func(ctx context.Context, id string) (any, error) {
			for _, a := range agentHandlers.Agents() {
				if a.ID == id {
					return a, nil
				}
			}
			return nil, fmt.Errorf("agent %q not found", id)
		},
		ListRules: func(ctx context.Context) (any, error) {
			return ruleEngine.Rules(), nil
		},
		GetRuleStats: func(ctx context.Context, from string) (any, error) {
			stats := auditor.Stats(audit.StatsFilter{})
			return stats, nil
		},
		SearchAudit: func(ctx context.Context, params map[string]any) (any, error) {
			return auditor.Recent(), nil
		},
		GetAuditStats: func(ctx context.Context, from string) (any, error) {
			stats := auditor.Stats(audit.StatsFilter{})
			return stats, nil
		},
		ListProviders: func(ctx context.Context) (any, error) {
			return modelRegistry.Providers(), nil
		},
		GetUsageSummary: func(ctx context.Context, from string) (any, error) {
			return gwDB.ModelUsageSummary(from)
		},
		GetUsageTrend: func(ctx context.Context, from string) (any, error) {
			return gwDB.ModelUsageTrend(from, "")
		},
		GetBudgetStatus: func(ctx context.Context) (any, error) {
			return map[string]any{"status": "ok"}, nil
		},
		ListAliases: func(ctx context.Context) (any, error) {
			return modelRegistry.Aliases(), nil
		},
		ListBaselines: func(ctx context.Context) (any, error) {
			return tracker.All(), nil
		},
		GetAgentBaseline: func(ctx context.Context, agentID string) (any, error) {
			return tracker.ForAgent(agentID), nil
		},
		ListAlerts: func(ctx context.Context) (any, error) {
			return alertDetector.Recent(), nil
		},
		ListApprovals: func(ctx context.Context) (any, error) {
			return approvalStore.Pending(), nil
		},
		ListRecommendations: func(ctx context.Context) (any, error) {
			return recEngine.Active(), nil
		},
		GetAgentRankings: func(ctx context.Context) (any, error) {
			return map[string]any{"rankings": "not yet computed"}, nil
		},
	})
	mux.Handle("/admin/mcp", adminMCPServer.Handler())
	mux.Handle("/admin/mcp/", adminMCPServer.Handler())

	// Phase 1: Auth endpoints
	if oidcHandlers != nil {
		oidcHandlers.RegisterRoutes(mux)
	}
	mux.Handle("/admin/v1/auth/me", proxyauth.AuthMeHandler(userStore, roleStore, sessionStore, cfg.Proxy.Approval.AdminKey))
	mux.Handle("/admin/v1/license", proxyauth.LicenseStatusHandler(licenseManager))

	// Phase 2: Team store + handlers
	teamStore := proxyauth.NewTeamStore(gwDB.DB())
	if err := teamStore.CreateSchema(); err != nil {
		slog.Warn("failed to create teams schema", "error", err)
	}
	if err := teamStore.SeedDefaultTeam(); err != nil {
		slog.Warn("failed to seed default team", "error", err)
	}
	teamBudgetStore := proxyauth.NewTeamBudgetStore(gwDB.DB())
	if err := teamBudgetStore.CreateSchema(); err != nil {
		slog.Warn("failed to create team_budgets schema", "error", err)
	}
	teamBudgetStoreRef = teamBudgetStore // populate closure reference for model handler
	teamHandlers := admin.NewTeamHandlers(teamStore, userStore, agentHandlers)
	teamHandlers.SetTeamBudgetStore(teamBudgetStore)
	teamHandlers.SetAuth(cfg.Proxy.Approval.AdminKey, nil) // session validator wired after dashboard
	teamHandlers.RegisterRoutes(mux)

	// Phase 3: Governance profiles + policies + OPA evaluator
	profileStore := opaGov.NewProfileStore(gwDB.DB())
	if err := profileStore.CreateSchema(); err != nil {
		slog.Warn("failed to create governance profiles schema", "error", err)
	}
	opaEvaluator := opaGov.NewOPAEvaluator(100 * time.Millisecond)
	proxyServer.SetGovernanceEvaluator(opaEvaluator)

	// Phase 3: Load active policy from DB on startup
	if profiles, err := profileStore.ListProfiles(); err == nil {
		for _, p := range profiles {
			if p.Status == "active" && p.PolicyID != "" {
				if pol, err := profileStore.GetPolicy(p.PolicyID); err == nil && pol != nil && pol.RegoSource != "" {
					if err := opaEvaluator.CompilePolicy(pol.ID, pol.RegoSource); err != nil {
						slog.Warn("failed to compile active policy on startup", "policy", pol.ID, "error", err)
					} else {
						slog.Info("OPA policy loaded on startup", "policy", pol.Name, "profile", p.Name)
					}
					break // load first active profile's policy
				}
			}
		}
	}

	profileHandlers := admin.NewProfileHandlers(profileStore, opaEvaluator)
	profileHandlers.SetAuth(cfg.Proxy.Approval.AdminKey, nil)
	profileHandlers.RegisterRoutes(mux)

	// Phase 3: Velocity, schedule, and attribute extractor
	velocityMgr := velocity.NewManager(gwDB.DB())
	if err := velocityMgr.CreateSchema(); err != nil {
		slog.Warn("failed to create velocity schema", "error", err)
	}
	velocityMgr.LoadConfigs()

	scheduleEval := schedule.NewEvaluator(gwDB.DB())
	if err := scheduleEval.CreateSchema(); err != nil {
		slog.Warn("failed to create schedule schema", "error", err)
	}
	scheduleEval.LoadConfigs()

	attrExtractor := attributes.NewExtractor(gwDB.DB())
	if err := attrExtractor.CreateSchema(); err != nil {
		slog.Warn("failed to create attribute_mappings schema", "error", err)
	}
	attrExtractor.LoadMappings()

	// Phase 3: Wire attribute providers into proxy server for OPA context building
	proxyServer.SetAttributeProviders(
		func(agentID string) map[string]*proxy.VelocityState {
			state := velocityMgr.GetState(agentID)
			result := make(map[string]*proxy.VelocityState, len(state))
			for k, v := range state {
				result[k] = &proxy.VelocityState{
					Count:         v.Count,
					WarnExceeded:  v.WarnExceeded,
					LimitExceeded: v.LimitExceeded,
				}
			}
			return result
		},
		scheduleEval,
		attrExtractor,
	)

	// Phase 2: Wire team spend querier into budget checker for cascading enforcement
	budgetChecker.SetTeamQuerier(func(teamID string) (*models.BudgetSpend, error) {
		return gwDB.TeamSpend(teamID)
	})

	// Suppress unused variable warnings for Phase 1 infrastructure
	_ = rbacEnforcer
	_ = licenseManager

	// Dashboard (with optional basic auth)
	if cfg.Proxy.Dashboard {
		dash, err := dashboard.NewHandler(pool, auditor, proxyServer.Profiler(), latencyTracker, version, cfg.Proxy.DashboardUser, cfg.Proxy.DashboardPassHash, ctx)
		if err != nil {
			log.Fatalf("dashboard: %v", err)
		}
		dash.SetModeConfig(cfg.Proxy.DefaultAction)
		metricsOn := cfg.Proxy.MetricsEnabled == nil || *cfg.Proxy.MetricsEnabled
		dash.SetObservabilityConfig(cfg.Proxy.Tracing.Enabled, cfg.Proxy.Tracing.Endpoint, metricsOn)
		authMode := "built-in"
		authIssuer := ""
		if cfg.HasExternalAS() {
			authMode = "external"
			authIssuer = cfg.AuthServer.Issuer
		}
		dash.SetAuthConfig(authMode, authIssuer)
		if cfg.AuthServer != nil {
			dash.SetAuthServerDetails(cfg.AuthServer.Audience, cfg.AuthServer.JWKSURL, cfg.AuthServer.MaxDelegationDepth)
		}
		approvalSecretSet := cfg.AuthServer != nil && cfg.AuthServer.ApprovalSecret != ""
		slackSecretSet := cfg.Proxy.Approval.SlackSigningSecret != ""
		approvalTtl := "5m"
		if cfg.Proxy.Approval.TTL != "" {
			approvalTtl = cfg.Proxy.Approval.TTL
		}
		approvalStorage := "memory"
		if cfg.Proxy.Approval.Storage != "" {
			approvalStorage = cfg.Proxy.Approval.Storage
		}
		dash.SetSecurityConfig(approvalSecretSet, slackSecretSet, cfg.Proxy.AllowedOrigins, approvalTtl, approvalStorage)
		if redisClient != nil {
			dash.SetClusterMode(true, cfg.Redis.URL)
			dash.SetSSERelay(proxyredis.NewRedisSSERelay(redisClient.Unwrap()))
		}
		dash.RegisterRoutes(mux)
		slog.Info("dashboard enabled", "url", fmt.Sprintf("http://localhost:%d/dashboard/", cfg.Proxy.Port))
		// Wire dashboard session validation into admin handlers
		approvalHandlers.SessionValidator = dash.IsValidSession
		rulesHandlers.SetSessionValidator(dash.IsValidSession)
		consolidationHandler.SetAuth(cfg.Proxy.Approval.AdminKey, dash.IsValidSession)
		teamHandlers.SetAuth(cfg.Proxy.Approval.AdminKey, dash.IsValidSession)
		auditExportHandler.SetAuth(cfg.Proxy.Approval.AdminKey, dash.IsValidSession)
		profileHandlers.SetAuth(cfg.Proxy.Approval.AdminKey, dash.IsValidSession)
	} else {
		// No dashboard: consolidation handler uses adminKey only
		consolidationHandler.SetAuth(cfg.Proxy.Approval.AdminKey, nil)
	}

	// Parse body size limit
	maxBodyBytes, err := config.ParseBodySize(cfg.Proxy.MaxBodySize)
	if err != nil {
		log.Fatalf("max_body_size: %v", err)
	}

	// Build middleware chain: recover → requestID → origin → body limit → rate limit → mux
	var handler http.Handler = mux
	if cfg.Proxy.RateLimit > 0 {
		rl := newRateLimiter(cfg.Proxy.RateLimit)
		handler = rateLimitMiddleware(rl, handler)
		slog.Info("rate limit enabled", "ratePerSecond", cfg.Proxy.RateLimit)
	}
	handler = bodyLimitMiddleware(maxBodyBytes, handler)
	origins := newOriginGuard(cfg.Proxy.AllowedOrigins)
	handler = originMiddleware(origins, handler)
	handler = requestIDMiddleware(handler)
	handler = recoverMiddleware(handler)

	// Wire runtime config callbacks now that dash + origins are available
	configHandlers.OriginsUpdater = func(newOrigins []string) {
		origins.SetOrigins(newOrigins)
	}

	addr := fmt.Sprintf(":%d", cfg.Proxy.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 0, // SSE
		IdleTimeout:  120 * time.Second,
	}

	// TLS: enforce minimum version 1.2
	if cfg.Proxy.TLSCert != "" && cfg.Proxy.TLSKey != "" {
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	go func() {
		if cfg.Proxy.TLSCert != "" && cfg.Proxy.TLSKey != "" {
			slog.Info("listening", "addr", addr, "tls", "1.2+")
			if err := srv.ListenAndServeTLS(cfg.Proxy.TLSCert, cfg.Proxy.TLSKey); err != nil && err != http.ErrServerClosed {
				log.Fatalf("https server: %v", err)
			}
		} else {
			slog.Info("listening", "addr", addr)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Fatalf("http server: %v", err)
			}
		}
	}()

	slog.Info("ready", "servers", len(dbServers), "tools", pool.ToolCount(), "agents", len(dbAgents))

	<-ctx.Done()
	slog.Info("shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	// Shut down HTTP server first (drains in-flight requests)
	if err := srv.Shutdown(shutdownCtx); err != nil && err.Error() != "context deadline exceeded" {
		slog.Error("shutdown error", "error", err)
	}
	// Drain pending webhook notifications before closing stores
	proxyServer.DrainWebhooks(5 * time.Second)
	// Phase 2: Stop audit webhook subscribers (flush remaining entries)
	for _, ws := range webhookSubs {
		ws.Stop()
	}
	pool.Close()
	approvalStore.Close()
	auditor.Close()

	// Save baselines AFTER all requests drained
	close(stopPersist)
	time.Sleep(100 * time.Millisecond) // allow final save goroutine to complete

	slog.Info("stopped")
}

// authChallengeMiddleware returns HTTP 401 with WWW-Authenticate header when
// a request to the MCP endpoint has no Bearer token. This enables MCP spec
// OAuth discovery: client receives 401 → reads PRM URL → discovers AS → authenticates.
func authChallengeMiddleware(prmURL string, next http.Handler) http.Handler {
	challenge := fmt.Sprintf(`Bearer resource_metadata="%s"`, prmURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recallKey := r.Header.Get(proxy.RecallKeyHeader)
		if recallKey == "" {
			w.Header().Set("WWW-Authenticate", challenge)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"unauthorized","error_description":"gateway token required via X-Recall-Key header"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoverMiddleware catches panics in HTTP handlers and returns 500.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				slog.Error("panic recovered", "error", err)
			slog.Debug("panic stack trace", "stack", string(debug.Stack()))
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// requestIDMiddleware generates a unique request ID and threads it through context + response header.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := generateRequestID()
		w.Header().Set("X-Request-Id", id)
		ctx := proxy.ContextWithRequestID(r.Context(), id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func generateRequestID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// bodyLimitMiddleware limits request body size.
func bodyLimitMiddleware(maxBytes int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// originMiddleware validates the Origin header against an allow list.
// Empty allowedOrigins means allow all origins (no restriction).
// originGuard holds a hot-reloadable allowed origins set.
type originGuard struct {
	allowed atomic.Value // map[string]bool
}

func newOriginGuard(origins []string) *originGuard {
	g := &originGuard{}
	g.SetOrigins(origins)
	return g
}

func (g *originGuard) SetOrigins(origins []string) {
	m := make(map[string]bool, len(origins))
	for _, o := range origins {
		m[strings.TrimRight(o, "/")] = true
	}
	g.allowed.Store(m)
}

func (g *originGuard) isAllowed(origin string) bool {
	m, _ := g.allowed.Load().(map[string]bool)
	return m[strings.TrimRight(origin, "/")]
}

func (g *originGuard) isEmpty() bool {
	m, _ := g.allowed.Load().(map[string]bool)
	return len(m) == 0
}

func originMiddleware(guard *originGuard, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if guard.isEmpty() {
			next.ServeHTTP(w, r)
			return
		}
		// Handle CORS preflight
		if r.Method == http.MethodOptions {
			origin := r.Header.Get("Origin")
			if origin != "" && guard.isAllowed(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Recall-Key, Mcp-Method, Mcp-Name, MCP-Protocol-Version")
				w.Header().Set("Access-Control-Max-Age", "86400")
				w.Header().Set("Vary", "Origin")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !guard.isAllowed(origin) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"origin not allowed"}`))
			return
		}
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		next.ServeHTTP(w, r)
	})
}

// rateLimiter implements a per-IP token bucket rate limiter.
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    int // tokens per second
}

type bucket struct {
	tokens    float64
	lastFill  time.Time
}

func newRateLimiter(ratePerSecond int) *rateLimiter {
	rl := &rateLimiter{
		buckets: make(map[string]*bucket),
		rate:    ratePerSecond,
	}
	// Cleanup stale IPs every 60s
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			rl.mu.Lock()
			cutoff := time.Now().Add(-2 * time.Minute)
			for ip, b := range rl.buckets {
				if b.lastFill.Before(cutoff) {
					delete(rl.buckets, ip)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

func (rl *rateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, ok := rl.buckets[ip]
	if !ok {
		b = &bucket{tokens: float64(rl.rate), lastFill: now}
		rl.buckets[ip] = b
	}

	// Refill tokens based on elapsed time
	elapsed := now.Sub(b.lastFill).Seconds()
	b.tokens += elapsed * float64(rl.rate)
	if b.tokens > float64(rl.rate) {
		b.tokens = float64(rl.rate)
	}
	b.lastFill = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// rateLimitMiddleware returns HTTP 429 when rate exceeded.
func rateLimitMiddleware(rl *rateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip == "" {
			ip = r.RemoteAddr
		}
		if !rl.allow(ip) {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func loadConfig(path string) (*config.Config, error) {
	if path == "" {
		// No flag: try saved config, then config.yaml in cwd, then empty dashboard mode
		if config.HasSavedConfig() {
			fmt.Printf("loading saved config from %s\n", config.SavedConfigPath())
			return config.LoadSavedConfig()
		}
		if _, err := os.Stat("config.yaml"); err == nil {
			path = "config.yaml"
		} else {
			fmt.Printf("\n  Recall MCP Gateway %s\n", version)
			fmt.Printf("  MCP tool monitoring & control\n\n")
			fmt.Printf("  No servers configured. Get started:\n\n")
			fmt.Printf("  Option 1: Open the dashboard and add servers\n")
			fmt.Printf("    Dashboard: http://localhost:8090/dashboard\n\n")
			fmt.Printf("  Option 2: Provide a config file\n")
			fmt.Printf("    recall-mcp-gateway --config path/to/config.yaml\n\n")
			fmt.Printf("  Docker:\n")
			fmt.Printf("    docker run -v ./config.yaml:/app/config.yaml controlisai/recall-mcp-gateway --config /app/config.yaml\n\n")
			fmt.Printf("  Docs:\n")
			fmt.Printf("    http://localhost:8090/dashboard/#docs — full config reference\n\n")
			fmt.Printf("  Starting with empty config (dashboard-only mode)...\n\n")
			slog.Warn("dashboard using default credentials (admin/admin) — change password before exposing to network")
			return &config.Config{
				Proxy: config.ProxyConfig{
					Port:          8090,
					Dashboard:     true,
					DashboardUser: "admin",
					// bcrypt hash of "admin" — matches configs/standalone.yaml default
					DashboardPassHash: "$2a$10$xOSN3VOa3TPlwd/1znuNPe3XJN3GZkv12tmCVfo7Hy7MyPLy7cZX2",
					Audit: config.AuditConfig{Storage: "sqlite"},
				},
			}, nil
		}
	}
	return config.Load(path)
}

// modelRuleEvaluator adapts rules.Engine to the models.RuleEvaluator interface.
// It evaluates rules with rule_type="model", matching tool→model and server→provider.
type modelRuleEvaluator struct {
	engine *rules.Engine
}

func (m *modelRuleEvaluator) EvaluateModel(agentID, model, provider, archetype string) models.RuleDecision {
	d := m.engine.EvaluateWithContext(agentID, model, rules.EvalContext{
		ServerName: provider,
		Archetype:  archetype,
		RuleType:   "model",
	})
	return models.RuleDecision{
		Action: d.Action,
		Rule:   d.Rule,
		Reason: d.Reason,
	}
}

// buildLLMCompleter constructs a recommend.Completer from LLM config using the
// existing model adapter infrastructure. This keeps the recommend package decoupled
// from provider-specific HTTP logic.
func buildLLMCompleter(cfg config.LLMConfig) recommend.Completer {
	// Validate provider
	var providerType models.ProviderType
	switch cfg.Provider {
	case "openai":
		providerType = models.ProviderOpenAI
	case "anthropic":
		providerType = models.ProviderAnthropic
	case "ollama":
		providerType = models.ProviderOllama
	default:
		slog.Error("invalid LLM provider for recommender", "provider", cfg.Provider)
		return nil
	}

	// Warn about missing API key (not required for Ollama)
	if cfg.Provider != "ollama" && cfg.APIKeyEnv == "" {
		slog.Warn("LLM api_key_env not set — LLM calls will fail", "component", "recommend", "provider", cfg.Provider)
	}

	// Build provider config
	provCfg := models.ProviderConfig{
		Name:    "llm-recommender-" + cfg.Provider,
		Type:    providerType,
		BaseURL: cfg.URL,
	}

	// Create adapter via the registered factory pattern
	client := &http.Client{Timeout: 30 * time.Second}
	var adapter models.Adapter
	switch providerType {
	case models.ProviderOpenAI:
		adapter = modelopenai.New(provCfg, client)
	case models.ProviderAnthropic:
		adapter = modelanthropic.New(provCfg, client)
	case models.ProviderOllama:
		adapter = modelollama.New(provCfg, client)
	}

	return &llmCompleterAdapter{
		adapter:   adapter,
		model:     cfg.Model,
		apiKeyEnv: cfg.APIKeyEnv,
	}
}

// llmCompleterAdapter wraps a models.Adapter to satisfy recommend.Completer.
type llmCompleterAdapter struct {
	adapter   models.Adapter
	model     string
	apiKeyEnv string
}

func (a *llmCompleterAdapter) Complete(ctx context.Context, prompt string) (string, error) {
	apiKey := os.Getenv(a.apiKeyEnv)
	if apiKey == "" && a.apiKeyEnv != "" {
		return "", fmt.Errorf("LLM API key not set: env %s", a.apiKeyEnv)
	}

	// Inject API key via credential context (same mechanism as the model proxy handler)
	if apiKey != "" {
		ctx = context.WithValue(ctx, models.CredentialOverrideKey, apiKey)
	}

	temp := 0.3
	promptJSON, _ := json.Marshal(prompt)
	req := &models.ChatCompletionRequest{
		Model: a.model,
		Messages: []models.ChatMessage{
			{Role: "user", Content: json.RawMessage(promptJSON)},
		},
		Temperature: &temp,
	}

	resp, err := a.adapter.Complete(ctx, req)
	if err != nil {
		return "", fmt.Errorf("LLM request: %w", err)
	}
	if resp == nil || len(resp.Choices) == 0 {
		return "", nil
	}

	return resp.Choices[0].Message.ContentString(), nil
}
