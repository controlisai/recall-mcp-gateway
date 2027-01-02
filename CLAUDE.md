# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# recall-mcp-gateway

MCP governance gateway that sits between AI agents and upstream MCP tool servers AND LLM model providers, adding visibility, auto-detection, and control.

## Spec Documents

Read these before modifying the relevant areas:

| Spec | Contents | Read when |
|------|----------|-----------|
| `docs/gateway-design-spec.md` | Architecture, auth model, MCP protocol, security, drift algorithms, storage, model proxy internals | Modifying internal logic |
| `docs/gateway-usage-spec.md` | API endpoints, config format, dashboard components, CSS rules, deployment | Adding features, UI work, API changes |
| `docs/plan-mcp-server-config.md` | Server config enhancement roadmap (P0-1 TLS shipped, P0-2/P0-3/P1-x pending) | Server config changes |
| `docs/plan-advanced-observability.md` | Drift, safety rails, evals plan | Observability work |

## Architecture Overview

```
cmd/gateway/main.go       Entry point — flags, config, HTTP server, wiring (all DI here)

internal/
  proxy/                     Agent-facing MCP server (streamable HTTP). Three-layer eval:
                             L0 safety rails → L1 local rules (fast) → L2 OPA (Phase 3, Enterprise)
                             → engine /decide (connected mode, full policy).
                             Phase 3: SetGovernanceEvaluator, SetAttributeProviders, buildToolAttributes.
  models/                    Model proxy — OpenAI-compatible /v1/chat/completions +
                             Anthropic-native /v1/messages passthrough for Claude Code.
                             Provider adapters (OpenAI, Anthropic, Ollama), registry, cost calc.
                             UsageSummary includes cached tokens, errors, latency, status breakdown.
                             ModelUsageErrorBreakdown categorizes errors from model_usage table.
                             Phase 0: RetryConfig + BackoffConfig (5-class failure classification,
                             exponential backoff with jitter, per-request dead-key tracking).
                             AffinityStore (session-to-provider stickiness, TTL-based, chain reordering).
                             Phase 2: BudgetChecker extended with GetTeamSpend for cascading
                             team+agent budget enforcement. TeamBudgetLookup in HandlerDeps.
    openai/                  OpenAI adapter (passthrough + response parsing)
    anthropic/               Anthropic adapter (OpenAI→Messages API translation, SSE event mapping)
    ollama/                  Ollama adapter (OpenAI-compat passthrough)
  upstream/                  Upstream MCP server pool: mcp-go client wrapper, circuit breaker,
                             auto-reconnect, idle cleanup, merged tool registry, schema diff
  config/                    YAML config loading, validation, persistence
  audit/                     AuditStore interface + SQLite/JSONL/memory impls. Compliance scores.
                             KnownProviders + KnownFrameworks canonical constants.
                             ErrorCategories(server,from) for per-category error breakdown.
                             TopToolStat includes per-tool error counts.
                             TopSignalToolStat tracks signal hotspots by tool+category.
                             Phase 2: ExportHandler (JSON/JSONL streaming with hash+prevHash).
                             WebhookSubscriber (batched delivery, HMAC-SHA256 signed, retry).
    framework/               Leaf package for LLM request context extraction (zero internal deps).
                             ParseAnthropicContext, ParseOpenAIContext — avoids import cycle.
  detect/                    Zero-config auto-detection: tool risk profiling (5 governance dims +
                             authorityRequirement), content regex, workflow discovery, argument
                             diffing, PII tracking, safety rails. Profiler stores user overrides
                             and re-applies after each ProfileTools call (survives reconnects).
  governance/                Governance domain — rule engine, attributes, policies, trust
                             trust.go: ComputeEffectiveTrust (admin floor + computed, auto-promote/demote)
    rules/                   First-match-wins rule engine + sliding-window rate limiter (Layer 1)
    opa/                     Phase 3: OPA evaluator (Layer 2). CompilePolicy, HotReload, Evaluate
                             with 100ms timeout + fail-open. Rego codegen from condition model.
                             ProfileStore (governance_profiles + policies tables). 8 pre-built
                             situations (kill switch, destructive guard, PII oversight, trust ladder,
                             compliance degradation, business hours, velocity guardrail, progressive autonomy).
                             MergeDecisions (most-restrictive-wins across L1+L2).
    velocity/                Phase 3: SlidingWindow counters, VelocityManager. COUNT/SUM aggregation
                             with configurable windows and warn/limit thresholds.
    schedule/                Phase 3: ScheduleEvaluator. Temporal governance windows (cron + timezone +
                             INSIDE/OUTSIDE semantics). Feeds schedule:{name}:active into OPA.
    attributes/              Attribute Registry (Source priority: platform > tool > agent > custom).
                             Phase 3: Extractor — tool arg extraction with dot-notation JSONPath,
                             type coercion (number/string/boolean), registered mappings per team.
  baseline/                  EWMA behavioral baselines + drift scoring (5 dimensions)
  alerts/                    6 anomaly types with cooldown + webhook delivery
  approval/                  Pending approvals with TTL + reviewer webhooks
  recommend/                 7 recommendation generators (4 deterministic: unprotected_critical_tool,
                             pii_exposure, destructive_sql, rate_limit; 3 eval-driven: high_friction_rule,
                             unreliable_tool, dead_rules) + optional LLM via Completer interface
  review/                    Tool review/acknowledgment tracking
  engine/                    Recall engine /decide bridge (connected mode only)
  platform/                  Console-api client (connected mode)
  dashboard/                 go:embed React v2 dashboard + SSE feed
  admin/                     Admin REST API handlers.
                             Phase 0: AdminMCPServer — 18 read-only tools at /admin/mcp
                             for Claude Code self-management via MCP protocol.
                             Phase 2: TeamHandlers — teams CRUD, membership, team budgets.
                             Phase 3: ProfileHandlers — governance profiles + policies CRUD,
                             policy test sandbox, situation listing, Rego validation on save.
  auth/                      6 upstream auth providers: bearer, basic, headers, oauth_cc, mtls.
                             tlsTransportWrapper for skip-verify + custom CA on any auth type.
                             Phase 2: TeamStore (teams + team_members), TeamBudgetStore (team_budgets),
                             WithTeamScope middleware, TeamScopeFromContext for data scoping.
                             Phase 1: UserStore, SessionStore (DB-backed), RoleStore (3 built-in + custom),
                             OIDCProvider (auto-discovery, PKCE S256), OIDCHandlers (redirect/callback/logout),
                             ClaimMapper (first-match-wins with wildcards), LicenseManager (RSA JWT, grace period),
                             RBACEnforcer middleware (RequirePermission), AuthMeHandler.
  tracing/                   OpenTelemetry trace setup (OTLP exporter)
  sanitize/                  Credential redaction for audit/logs
  jsonrpc/                   JSON-RPC 2.0 message types
  metrics/                   Prometheus metrics collectors + /metrics endpoint
  redis/                     Redis client for multi-pod rate limiting + SSE relay
  store/                     DB abstraction: SQLite + PostgreSQL backends, dialect helpers.
                             Tables include tool_overrides (attribute overrides),
                             tool_acknowledgments (ungoverned tool risk acceptance),
                             users, sessions, roles (Phase 1 identity tables).
                             teams, team_members, team_budgets (Phase 2 org model).
                             model_usage.team_id, compliance_scores.team_id (Phase 2 scoping).
                             governance_profiles, policies (Phase 3 OPA governance).
                             velocity_configs, velocity_state (Phase 3 behavioral tracking).
                             schedule_configs (Phase 3 temporal governance).
                             attribute_mappings (Phase 3 custom attr extraction).
                             teams.profile_id, agents.trust_level_floor/effective (Phase 3).

configs/                     Shipping configs (standalone, postgres, multinode) + dev configs
test/integration/            Full lifecycle integration tests
web/                         React dashboard (Vite + React 19 + TypeScript 5 + Tailwind 4 + shadcn/ui)
```

## Build & Test

```bash
make build                  # produces ./recall-mcp-gateway
make test                   # unit tests: go test -race -count=1 ./internal/...
make test-integration       # integration tests: go test -race -count=1 ./test/integration/...
make test-all               # both
make lint                   # golangci-lint run ./...
make docker-build           # build Docker image
make docker-up              # docker compose up (standalone profile)
make docker-up-postgres     # docker compose up (postgres profile)
make docker-up-multinode    # docker compose up (multinode profile)
make release                # cross-compile all platforms + package + checksums
make run                    # build + run with configs/standalone.yaml
make run-production         # build + run with configs/postgres.yaml

# React dashboard (web/)
make web-install            # cd web && npm install
make web-dev                # cd web && npm run dev (Vite on :5173, proxies to :8090)
make web-build              # cd web && npm run build (outputs to internal/dashboard/static/)
make web-typecheck          # cd web && npx tsc --noEmit
make build-full             # web-build + build (React + Go in one step)

# Individual tests
go test -race -run TestName ./internal/package/...
go build ./...              # build check (no binary output)
```

## Running

```bash
./recall-mcp-gateway --config configs/standalone.yaml
# Dashboard at http://localhost:8090/dashboard
# MCP endpoint at http://localhost:8090/mcp
```

## Coding Standards

- Go 1.26+ (see go.mod)
- Standard library preferred over external dependencies
- Error wrapping with `fmt.Errorf("context: %w", err)`
- Package-level types exported, internal helpers unexported
- No `log.Fatal` outside of `main()`
- All HTTP handlers return JSON with `Content-Type: application/json`
- Health endpoints return only `{"status":"ok"}` — no version, no internals
- Tests in every package, `go test -race` clean
- HTTP: stdlib `net/http` (NOT Fiber). Admin/dashboard routes via `http.ServeMux`
- Key dependency: `github.com/mark3labs/mcp-go v1.3.0` for MCP protocol handling
- Storage: `modernc.org/sqlite` (pure Go, no CGO) for audit + compliance persistence
- Observability: OpenTelemetry (OTLP trace export), Prometheus metrics at `/metrics`
- Policy engine: `github.com/open-policy-agent/opa/v1` for embedded Rego evaluation (Phase 3)

## Open Source & Licensing

The gateway is open source under **AGPL-3.0**. All standalone features are unconditionally enabled.

| Mode | Config | Features |
|------|--------|----------|
| Standalone (OSS) | no `engine_url`, no license | Full dashboard, rules, baselines, detection, approval workflows, all auth providers, retry/fallback, session affinity, admin MCP tools |
| Standalone (Enterprise) | no `engine_url`, valid license | + SSO/OIDC, users, RBAC (25 perms), teams, team budgets, data scoping, governance profiles, OPA policies (3-layer eval), velocity tracking, schedule governance, custom attributes, trust levels, audit export (JSON/JSONL + webhook), compliance reports |
| Connected (Recall Platform) | `engine_url` configured | + engine /decide integration, platform policy sync, centralized compliance |

## Key Design Decisions

1. **Detect first, block later** — default is observe mode, signals shown, nothing blocked
2. **Two-layer evaluation** — proxy rules (fast, local) + engine /decide (connected, full policy)
3. **DB-only architecture** — gateway.db is single source of truth. config.yaml is infrastructure-only. First-run seeds, then YAML is ignored.
4. **SSE for dashboard** — no WebSocket dependency, EventSource reconnects automatically
5. **mcp-go v1.3.0 for MCP 2026-07-28** — Stateless protocol, dual-era support (modern + legacy)
6. **Transparent HTTP proxy** — LLM passthrough never mutates request payloads, only inspects for governance
7. **Provider/framework separation** — `Entry.Provider` (openai/anthropic/ollama) vs `Entry.FrameworkType` (claude-code/n8n/langchain/unknown) are independent audit dimensions
8. **Transport + headers coexist** — `WithHTTPBasicClient` and `WithHTTPHeaderFunc` are orthogonal in mcp-go; always pass both when needed
9. **Recommend decoupled from models** — `Completer` interface in recommend/, adapter wired in main.go
10. **Context extraction via leaf package** — `audit/framework/` has zero internal deps, avoids import cycle audit→store→models
11. **Mcp-Param header passthrough** — agent's `Mcp-Param-*` headers forwarded to upstream unchanged. Gateway detects x-mcp-header annotations for observability but never re-generates or rewrites headers. `mcpHeaderMode` removed (was no-op)
12. **Server metadata discovery** — gateway captures server identity (name, version, title, description, instructions), capabilities (tools, resources, prompts, logging, elicitation, completions), and resource/prompt lists from MCP initialize response. Instructions capped at 4KB. Discovery calls have 10s timeout.
13. **Dual-table model calls** — Every model call writes to BOTH `audit` (governance journal: 46 fields, hash-chained, immutable) AND `model_usage` (metering ledger: 16 fields incl billing_mode, aggregatable, purgeable). `model_usage` is the **single source of truth** for usage summaries, trends, budget enforcement — no audit fallback. All model handlers (OpenAI + Anthropic) must call both `emitEvent` → audit and `RecordModelUsage` → model_usage. `billing_mode` column enables API Key vs Passthrough filtering.
14. **Token normalization at adapter boundary** — `Usage.PromptTokens` ALWAYS means "new non-cached input". Providers report differently (Anthropic: already non-cached; OpenAI: total including cached). Each adapter calls `Usage.NormalizeForCost()` after JSON unmarshal. Cost formula is provider-agnostic: `PromptTokens × inputRate + CachedTokens × cachedRate + CompletionTokens × outputRate`. No conditional adjustment.
15. **Tool attribute overrides survive re-profiling** — `Profiler.overrides` map stores user overrides keyed by tool name. After every `ProfileTools` call (server connect/reconnect), stored overrides are automatically re-applied. `ApplyOverride` stores even when tool isn't profiled yet, so overrides loaded at startup apply correctly when servers later connect. Persisted in `tool_overrides` table, loaded via `LoadPersistedOverrides()` in main.go.
16. **Tool acknowledgments DB-persisted** — `tool_acknowledgments` table replaces in-memory map. Acknowledgments survive gateway restarts. Handler takes `*store.GatewayDB` dependency.

17. **Classified retry with failure taxonomy** — 5 failure classes (transient, rate_limited, permanent_key, permanent_request, content_filtered) drive distinct retry strategies. Transient: same-key with exponential backoff. Rate-limited: rotate key. Permanent-key: mark dead for request, try next. Permanent-request/content-filtered: fail immediately. Per-request dead-key tracking via `requestDeadKeys` prevents retrying known-bad credentials within a single call.
18. **Session affinity reorders, never overrides** — `AffinityStore` binds session+model to provider+credential. On lookup, bound provider moves to front of chain but circuit breaker still wins. Bindings written only on success (failed requests don't create bindings). Invalidated when bound provider leaves chain. In-memory with TTL (same design as safety rail state).
19. **Admin MCP tools at /admin/mcp** — 18 read-only tools expose gateway admin API as MCP protocol, enabling Claude Code to manage the gateway via tool calls. Auth via X-Recall-Key. `AdminMCPDeps` interface decouples tools from HTTP handlers (Dependency Inversion). Write tools deferred until RBAC gates them.
20. **Phase 1 identity — same binary, two tiers** — Users, sessions, roles tables created idempotently on startup (CREATE IF NOT EXISTS). OIDC provider auto-discovers endpoints from issuer URL. PKCE S256 with server-side verifier storage (10-min TTL). 25 permissions across 8 resource categories. RBACEnforcer middleware wraps admin endpoints. Admin key bypass via constant-time comparison for backward compat. License gate via RSA-signed JWT (no phone-home, 30-day grace). All identity features are Enterprise-gated; OSS mode runs with admin key only.
21. **Phase 2 teams repurpose org_id** — `agents.org_id` column semantically becomes `team_id`. JSON API accepts both `orgId` and `teamId` (teamId takes precedence). Agent belongs to exactly one team (or none = global). On first startup, a "Default" team is created and all unassigned agents are assigned to it. `team_members` table is many-to-many (user ↔ team). Data scoping via `TeamIDs []string` on `SearchFilter`, `StatsFilter` — empty = admin sees all. `WithTeamScope` middleware resolves user → team membership for downstream filtering.
22. **Phase 2 team budgets cascade** — `team_budgets` table (daily/weekly/monthly limits, rolling or calendar reset, block or defer action). `BudgetChecker` caches both agent and team spend with 60s TTL keyed as `"agent:{id}"` and `"team:{id}"`. Cascading enforcement: request blocked if EITHER agent OR team budget exceeded. `TeamSpend` query aggregates `model_usage` by `team_id` column.
23. **Phase 2 audit export** — `GET /admin/v1/audit/export` streams JSON or JSONL with date range, team, and agent filters. `Content-Disposition: attachment` for download. Includes `hash` and `prevHash` fields for independent chain verification. Webhook delivery via `WebhookSubscriber`: batched, retry with exponential backoff, HMAC-SHA256 signed (`X-Recall-Signature`). Dead-letter logging for permanently failed deliveries. Config via `audit.webhooks[]` in YAML.
24. **Phase 3 OPA embeds, not runs** — OPA evaluator is an in-process Go library (`github.com/open-policy-agent/opa/v1/rego`), not a sidecar. Compiled policies (`rego.PreparedEvalQuery`) evaluate in sub-millisecond. 100ms timeout with fail-open + `opa_timeout` audit flag. Hot reload via `CompilePolicy` atomic swap. Per-policy Rego namespace: `package recall.governance.{policyID}`.
25. **Phase 3 three-layer evaluation** — L0 safety rails (hard-block, no override) → L1 rule engine (first-match-wins, fast) → L2 OPA (attribute-based admissibility, Enterprise). L1 `block`/`rate_limited` short-circuits (no L2). L1 `allow` → L2 evaluates. Most-restrictive-wins merge: `BLOCK(4) > PENDING_APPROVAL(3) > DEFER(2) > EXECUTE(1)`. No profile assigned → L2 skipped entirely (zero overhead for OSS).
26. **Phase 3 governance profiles link config to policy** — `governance_profiles` table holds compliance posture, governance modes, agent defaults, safety toggles, trust progression config. Each profile links to one `policies` record (Rego source). Profile assigned to team via `teams.profile_id`. Resolution: agent → team → profile → policy → compiled OPA evaluator.
27. **Phase 3 Rego codegen, no raw Rego for operators** — `GenerateRego()` converts condition model (`policies.Condition` — attribute, operator, value) to Rego source. Operators use visual conditions; backend generates + compiles + stores Rego. 8 pre-built situations cover safety/admissibility/control domains. `ValidateRego()` checks compilation before persist.
28. **Phase 3 trust level = max(admin floor, computed)** — `ComputeEffectiveTrust()` merges admin-set floor (`agents.trust_level_floor`) with computed level based on compliance band, drift band, agent age, and success rate. Auto-promote (7 days HEALTHY → MEDIUM, 30 days + 95% → HIGH) and auto-demote (CRITICAL → LOW) configurable per profile.
29. **Phase 3 velocity sliding windows** — `VelocityManager` tracks tool call rates per agent with configurable windows (COUNT or SUM aggregation). Match criteria filter by tool name, server, risk tier, or custom attributes. Warn/limit thresholds feed `velocity:{name}:warn_exceeded` and `velocity:{name}:limit_exceeded` into OPA input.
30. **Phase 3 schedule temporal governance** — `ScheduleEvaluator` with simplified cron (`HH-HH DOW` format), timezone support, INSIDE/OUTSIDE semantics. Feeds `schedule:{name}:active` boolean into OPA. Business hours enforcement via pre-built situation.
31. **Phase 3 custom attributes via tool arg extraction** — `AttributeExtractor` maps tool call arguments to governance attributes using dot-notation JSONPath (`payload.transaction.amount`). Type coercion (number/string/boolean) prevents policy bypass via type confusion. Registered per team in `attribute_mappings` table.

## Module Path

`github.com/controlisai/recall-mcp-gateway`
