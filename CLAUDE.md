# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# recall-mcp-gateway

MCP governance gateway that sits between AI agents and upstream MCP tool servers AND LLM model providers, adding visibility, auto-detection, and control.

## Architecture Overview

```
cmd/gateway/main.go       Entry point — flags, config, HTTP server, wiring (all DI here)

internal/
  proxy/                     Agent-facing MCP server (streamable HTTP). Two-layer eval:
                             local rules (fast) → engine /decide (connected mode, full policy)
  models/                    Model proxy — OpenAI-compatible /v1/chat/completions +
                             Anthropic-native /v1/messages passthrough for Claude Code.
                             Provider adapters (OpenAI, Anthropic, Ollama), registry (model→provider
                             resolution with alias support), cost calculator, streaming SSE proxy,
                             session store (MCP→LLM agent correlation).
    openai/                  OpenAI adapter (passthrough + response parsing)
    anthropic/               Anthropic adapter (OpenAI→Messages API translation, SSE event mapping)
    ollama/                  Ollama adapter (OpenAI-compat passthrough)
  upstream/                  Upstream MCP server pool: mcp-go client wrapper, circuit breaker,
                             auto-reconnect, idle cleanup, merged tool registry,
                             schema change detection (DiffTools on refresh)
  config/                    YAML config loading, validation, persistence
  audit/                     AuditStore interface + SQLite (default) and JSONL/memory impls.
                             Compliance score persistence (global + per-agent). outcome_status
                             column (SUCCESS/FAILURE/ERROR). Stats support agent + server filters.
  detect/                    Zero-config auto-detection: tool risk profiling (operational +
                             governance 5-dimension classification), content regex (PII, creds,
                             SQL), suspicious sequences, workflow discovery, argument diffing,
                             PII data flow tracking, error correlation,
                             structural safety rails (loop, repetition, depth, fan-out)
  governance/                Governance domain group — all policy and rule evaluation
    rules/                   First-match-wins rule engine with glob matching + sliding-window
                             rate limiter per (agent, tool)
    attributes/              Attribute registry + resolution (Phase 3B placeholder)
    policies/                Attribute-based policy evaluation (Phase 3B placeholder)
    governance.go            Protocol-agnostic Evaluator interface, Decision, EvaluationRequest
  baseline/                  EWMA behavioral baselines per (agent, tool) + server latency.
                             Drift scoring (5 dimensions: JSD, outcome, volume, sequence,
                             risk distribution). Cross-agent correlation tracker.
                             JSON file persistence.
  alerts/                    6 anomaly types with cooldown + webhook delivery
  approval/                  In-memory pending approvals with TTL + reviewer webhooks
  recommend/                 8 recommendation generators (4 deterministic + 4 eval-driven:
                             high_friction_rule, unreliable_tool, dead_rules,
                             low_capability_agent) + optional LLM, apply/dismiss actions
  review/                    Tool review/acknowledgment tracking
  engine/                    Recall engine /decide bridge (connected mode only)
  platform/                  Console-api client for agent health, drift, orgs (connected mode)
  dashboard/                 go:embed React v2 dashboard + SSE feed
  admin/                     Admin REST API handlers (health, status, reload, rules, approvals,
                             alerts, tool reliability, rules stats, agent rankings,
                             decision quality summary, server schema changes)
  auth/                      5 upstream auth providers: bearer, basic, headers, oauth_client_credentials, mtls
  tracing/                   OpenTelemetry trace setup (OTLP exporter)
  sanitize/                  Credential redaction for audit/logs
  jsonrpc/                   JSON-RPC 2.0 message types
  metrics/                   Prometheus metrics collectors + /metrics endpoint
  redis/                     Redis client for multi-pod rate limiting + SSE relay
  store/                     DB abstraction: SQLite + PostgreSQL backends, dialect helpers,
                             LISTEN/NOTIFY sync, schema migrations

configs/                     Shipping configs (standalone, postgres, multinode) + dev configs in configs/dev/
test/integration/            Full lifecycle integration tests
```

## Build & Test

```bash
make build                  # produces ./recall-mcp-gateway
make test                   # unit tests: go test -race -count=1 ./internal/...
make test-integration       # integration tests: go test -race -count=1 ./test/integration/...
make test-all               # both
make lint                   # golangci-lint run ./...
make clean                  # remove binary
make docker-build           # build Docker image
make docker-up              # docker compose up (standalone profile)
make docker-up-postgres     # docker compose up (postgres profile)
make docker-up-multinode    # docker compose up (multinode profile)
make release                # cross-compile all platforms + package + checksums
make run                    # build + run with configs/standalone.yaml
make run-production         # build + run with configs/postgres.yaml
make vuln-check             # govulncheck ./...
make helm-lint              # lint Helm chart
make helm-template          # render Helm templates
make docker-down            # stop all docker compose profiles

# React dashboard v2 (web/)
make web-install            # cd web && npm install
make web-dev                # cd web && npm run dev (Vite on :5173, proxies to :8090)
make web-build              # cd web && npm run build (outputs to internal/dashboard/static/)
make web-typecheck          # cd web && npx tsc --noEmit
make build-full             # web-build + build (React + Go in one step)

# Run a single test by name
go test -race -run TestName ./internal/package/...

# Run tests in a specific package
go test -race -count=1 ./internal/governance/rules/...

# Build check (no binary output)
go build ./...
```

## Running

```bash
./recall-mcp-gateway --config configs/standalone.yaml
# Or: make run (builds + runs with configs/standalone.yaml)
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

## Open Source & Licensing

The gateway is open source under **AGPL-3.0**. All standalone features are unconditionally enabled.

| Mode | Config | Features |
|------|--------|----------|
| Standalone | no `engine_url` | Full dashboard, rules, baselines, detection, approval workflows, all auth providers |
| Connected (Recall Platform) | `engine_url` configured | + engine /decide integration, platform policy sync, centralized compliance |

Connected mode code (`internal/engine/`, `internal/platform/`) is in the repo but inert unless `engine_url` is configured with a Recall Platform subscription.

## Claude Code LLM Gateway (shipped)

Anthropic-native `/v1/messages` passthrough — Claude Code routes all LLM calls through the gateway via `ANTHROPIC_BASE_URL`. Two billing modes detected at runtime on first call:
- **API key mode**: agent authenticates with gateway token (`rp_...`), gateway injects Anthropic API key from credential pool. Pay-per-token, full budget enforcement.
- **Subscription passthrough**: developer's claude.ai auth forwarded unchanged, subscription billing, governance + audit only.

**Endpoints:**
- `POST /v1/messages` — Anthropic Messages API passthrough (streaming + non-streaming)
- `GET /v1/models` — model listing (Anthropic format for Claude Code, OpenAI format for others)
- `POST /v1/messages/count_tokens` — returns 501 (Claude Code estimates from character counts)
- `GET /api/hello` — connection warming probe (200 OK)

**Agent identity resolution (3-tier):**
1. Gateway token (`rp_...`) in Authorization or X-Api-Key → token-mapped agent (API key mode)
2. Session store lookup via `X-Claude-Code-Session-Id` → MCP-mapped agent (subscription passthrough)
3. Fallback: `claude-code` (if session header present) or `passthrough` (no session header)

**Session store:** `MemorySessionStore` (in-memory, 30min TTL, touch-on-access). Populated by MCP `tools/list` path — session→agent mapping. Shared between MCP proxy and `/v1/messages` handler.

**Agent auto-registration:** Agents are auto-registered on first `/v1/messages` call (same as MCP path), controlled by `auto_registration` setting. `OnAgentSeen` callback fires before budget check and model access check to ensure agent exists for all governance evaluation.

**Model access enforcement:** `HasModelAccess(provider, model)` check applies to both billing modes. Admin controls which models agents can use regardless of who pays. `OnDeniedModelAction: "use-default"` triggers model downgrade with beta header stripping.

**Model downgrade flow:** When agent lacks access to requested model and `OnDeniedModelAction = "use-default"`:
1. Rewrite `model` field in request body to agent's `DefaultModel`
2. Strip `anthropic-beta` headers (beta features tied to original model may be invalid)
3. Set `X-Recall-Model-Downgrade` response header with details
4. Audit records both `requestedModel` and `outboundModel`

**Beta error enrichment:** When Anthropic returns 400 with "beta" in the error message, the gateway enriches the response with `_recall_gateway` guidance (which model to grant, which plan needed). Only for non-streaming responses.

**Transparent compression passthrough:** Gateway acts as an HTTP proxy for client compression preferences. When client sends `Accept-Encoding: gzip, deflate, br`, the gateway forwards it to Anthropic unchanged. The upstream `http.Client` uses `Transport.DisableCompression: true` to prevent Go's automatic decompression, preserving raw bytes. Gateway forwards `Content-Encoding` header alongside compressed bytes. Result: gzip-capable clients (Claude CLI, tools) get bandwidth-efficient compression without gateway overhead; non-gzip clients get uncompressed responses. No intermediate decompression/recompression — truly transparent proxy.

**Billing mode detection:** `UpdateBillingMode()` observes identity source from model call events. State machine: `""` → `observed` | `current ≠ observed` → `"mixed"`. Auto-sets `OnDeniedModelAction = "use-default"` on first subscription-passthrough detection.

**Duplicate agent prevention:** `clientInfoToAgent` sync.Map in proxy/server.go links clientInfo names to token-authenticated agents. Prevents auto-registering `claude-code` as a separate agent when the same client authenticates via token as a different agent ID. Known limitation: invalid gateway API keys cause auth fallback to clientInfo, potentially creating duplicates — mitigated by admin disabling auto-registration in Settings.

**Gateway agent settings (Settings page):**
- `auto_registration` (true/false, default: true) — whether agents auto-register on first contact
- `default_model_access` (unrestricted/restricted, default: unrestricted) — model access for auto-registered agents
  - Unrestricted: `AllowedModelAccess = nil` → any model
  - Restricted: `AllowedModelAccess = []` → admin must grant per-agent

Stored in `model_config` table (key-value). Runtime-changeable via `PUT /admin/v1/models/config`.

**Future enhancements:**
- `/login` endpoint for subscription passthrough without MCP
- SSO self-registration for enterprise agent provisioning at scale
- Agent groups/teams for collective budgets and dashboard rollup
- Dashboard RBAC (admin/viewer/agent roles)

## Key Design Decisions

1. **Detect first, block later** — default is observe mode, signals shown, nothing blocked
2. **Two-layer evaluation** — proxy rules (fast, local) + engine /decide (connected, full policy)
3. **Proxy rules preserved on upgrade** — standalone to connected adds, never replaces
4. **DB-only architecture** — gateway.db is the single source of truth for servers, agents, rules. config.yaml is infrastructure-only. First-run seeds DB from YAML, then YAML is ignored.
5. **SSE for dashboard** — no WebSocket dependency, EventSource reconnects automatically
6. **mcp-go v1.3.0 for MCP 2026-07-28** — Stateless protocol, dual-era support (modern + legacy clients), server/discover, routable headers, subscriptions/listen
7. **Auto-reconnect on session errors** — detects dead sessions (404, connection reset, etc.), singleflight reconnect per server, retries the failed call once on fresh session. Max 3 concurrent reconnects globally, jittered to prevent thundering herd
8. **Circuit breaker + health check** — per-server circuit breaker (CLOSED→OPEN after 3 failures, HALF_OPEN probe after 30s). Background health check pings every 30s in parallel. Dashboard shows circuit state
9. **Idle cleanup + graceful shutdown** — sessions idle >5min closed automatically, lazy reconnect on next call. Graceful shutdown waits up to 10s for in-flight calls to drain
10. **Observability** — error classification in audit (session_error, auth_error, timeout, network, circuit_open, application_error), per-server reconnect metrics, persistent failure alerts (>5min), circuit state logging
11. **Transparent HTTP proxy for compression** — LLM handler uses `Transport.DisableCompression: true` to preserve raw bytes, forwarding client's `Accept-Encoding` and Anthropic's `Content-Encoding` unchanged. No decompression in the middle. Bandwidth efficient end-to-end.

## Known mcp-go v1.3.0 Workarounds

**MRTP arguments lost on consent retry:** mcp-go v1.3.0 has a bug in `CallToolParams.UnmarshalJSON` where `arguments` are parsed as a JSON array of key names (`["table","id"]`) instead of the actual map (`{"table":"users","id":"..."}`) when `requestState` and `inputResponses` are present in the same request. This causes `req.GetArguments()` to return nil on MRTP retry calls.

**Fix — two-layer workaround:**

1. **HTTP handler wrapper** (`cmd/gateway/main.go`): Intercepts the raw HTTP POST body BEFORE mcp-go reads it. Parses `params.arguments` from the JSON-RPC body and caches them in a `sync.Map` keyed by `"rawargs:" + toolName`. Restores body via `io.NopCloser(bytes.NewReader)` for mcp-go.

2. **Tool handler fallback** (`internal/proxy/server.go`): When `req.GetArguments()` returns nil, retrieves args from the `rawArgsCache` by tool name. Also skips argsHash re-verification when args are still nil (trusts AEAD-encrypted `requestState` which is tamper-proof).

**Why the HTTP wrapper is needed:** mcp-go creates `HTTPRequest` (copies headers) at line 413 of `streamable_http.go` BEFORE calling `httpContextFunc` at line 722. Context values set in `httpContextFunc` don't propagate to the tool handler because mcp-go creates new context chains for session handling. The HTTP wrapper runs at the `net/http` level, before mcp-go's `ServeHTTP`, so the body is parsed while still intact.

**MCP spec compliance:** The MCP 2026-07-28 spec requires "the client retries the original call — same tool name, same arguments, every leg." The HTTP wrapper preserves this contract by extracting the client's args before mcp-go corrupts them.

**Impact:** Consent flow works fully end-to-end. `consentPhase` audit field shows `"requested"` on initial call and `"granted"` on retry. Tool executes on upstream with correct arguments. If mcp-go fixes this in a future version, the workaround is harmless — when `GetArguments()` returns non-nil, the cache is not used.

**Tracking:** This should be reported upstream to github.com/mark3labs/mcp-go as a bug in `CallToolParams.UnmarshalJSON` when `MultiRoundTripParams` fields are present.

## MCP 2026-07-28 Spec Compliance

The gateway implements the MCP 2026-07-28 stateless protocol specification:

- **Dual-era support:** Accepts both modern (2026-07-28, `_meta` per-request) and legacy (pre-2026, `initialize` handshake) clients. Detection is per-request, not per-agent — same agent can upgrade without configuration change.
- **Stateless core:** No session state for modern clients. Agent identity resolved per-request: Bearer token → `_meta.clientInfo.name` → session (legacy) → anonymous.
- **server/discover:** Handled automatically by mcp-go v1.3.0. Returns gateway capabilities, supported versions, and instructions.
- **Routable headers:** `Mcp-Method`, `Mcp-Name`, `MCP-Protocol-Version` validated on incoming requests and emitted on upstream calls (mcp-go handles both).
- **Streamable HTTP:** Single POST endpoint, no GET required for modern. `subscriptions/listen` for tool list change notifications.
- **TTL caching:** Respects upstream `ttlMs`/`cacheScope`. Lazy re-fetch on stale. Emits configurable `client_ttl_ms` to clients.
- **Roots/Sampling:** Not used. Gracefully ignored during deprecation window.
- **OTel trace propagation:** Extracts `traceparent`/`tracestate` from `_meta`, creates child spans, captures trace ID in audit.
- **Auth hardening:** RFC 9207 `iss` validation, credential issuer binding, `application_type` in DCR, PKCE S256 metadata gate.
- **x-mcp-header:** `Mcp-Param-*` headers auto-generated by the MCP protocol layer (mcp-go) for tools with `x-mcp-header` annotations. Gateway auto-discovers annotations from upstream tool schemas at connection time. No configuration needed — mandatory per MCP 2026-07-28 spec. Core routing headers (`Mcp-Method`, `Mcp-Name`, `MCP-Protocol-Version`) also handled automatically.

**Upstream era detection:** Per-server, detected at connection time via `server/discover`. Modern upstreams get 2026-07-28 headers + subscriptions. Legacy upstreams get `initialize` handshake + TTL-only caching.

## Auth Providers (internal/auth/)

6 auth types for upstream MCP server connections:
- **none** — no auth (default)
- **bearer** — `Authorization: Bearer <token>`, env var expansion `${VAR}`
- **basic** — `Authorization: Basic <base64>`, env var expansion
- **headers** — arbitrary static headers, env var expansion
- **oauth_client_credentials** — token fetch from token_url, auto-cache, refresh 30s before expiry, InvalidateToken on 401
- **mtls** — client cert/key + optional CA cert, custom http.Transport via WithHTTPBasicClient, Reload() for cert rotation

Interfaces: `Provider` (Headers/Name), `TransportProvider` (HTTPClient), `RefreshableProvider` (InvalidateToken), `ReloadableProvider` (Reload)

## Auth & Security Features

- External AS JWT validation (RS256/ES256, JWKS cache with stale fallback, full claim validation: aud/iss/exp/nbf/sub/act/may_act)
- Protected Resource Metadata endpoint + 401 challenge (MCP 2026-07-28 spec)
- `auth_server` config entity (issuer, audience, jwks_url, approval_secret, max_delegation_depth)
- `require_consent` rule action — MCP elicitation (InputRequestBuilder, AEAD requestState)
- `require_approval` rule action — admin HITL (webhook, poll/callback, Slack-ready signed URLs)
- Consent fallback: autonomous agents get require_approval instead of elicitation
- Signed approval URLs — HMAC-SHA256 scoped to one approval/action/reviewer, time-limited, single-use
- MCP Tasks extension — async approval for task-capable clients, immediate `_meta` for others
- Slack callback handler — `POST /slack/callback` with HMAC-SHA256 signature verification
- Delegation: ActingFor/DelegationDepth in audit + approvals, may_act validation, configurable depth limits
- RFC 8693 token exchange — ephemeral RSA-2048 signing, `POST /token`, delegated JWT with `act` claim
- Scope step-up — `required_scopes` on rules, `_meta.recall:requiredScopes` hint for re-authorization
- JWT jti replay prevention — `JTICache` with auto-cleanup
- Tamper-proof audit logs — SHA-256 hash chain, `GET /admin/v1/audit/verify`, verified on startup
- Token revocation — `POST /admin/v1/revoke`, SHA-256 hash tracking
- Signed URL replay protection — single-use with expiry-based cleanup
- OAuth token hashing — SHA-256 in memory/DB, plaintext only in HTTP response
- Trusted proxy config — CIDR list for X-Forwarded-For trust
- Admin endpoint auth — `admin_key` Bearer token OR dashboard session cookie
- Agent ID validation — regex rejects path traversal, injection, control characters
- Origin validation middleware — AllowedOrigins config, CORS preflight
- Error message sanitization — `governanceError()` with `_meta.recall:errorCode`, no internal details

## Agent Archetype System

Archetype is configured per agent (`AgentConfig.Archetype`), NOT inferred from JWT claims:

```yaml
agents:
  - id: pipeline-bot
    archetype: autonomous        # admin approves
    auth_method: jwt             # requires JWT from AS
  - id: claude-desktop
    archetype: user_embedded     # consent elicitation
    auth_method: token           # uses gateway token (rp_...)
  - id: alice-service
    archetype: delegated         # user approves
```

**Values:** `autonomous` (default for auto-registered), `user_embedded`, `delegated`

**Auth method:** `token` (gateway bearer token), `jwt` (external AS), or empty (no enforcement — any identity source accepted). Set via dashboard or `auth_method` in YAML.

**Simplified rule model:** Rules use specific tool + server + agent. No regex patterns, no classification filters.

| Rule type | Tool | Server | Agent | Actions available |
|-----------|------|--------|-------|-------------------|
| **Specific rule** | exact name (e.g., `delete_record`) | required (e.g., `database`) | optional | All actions incl. governance |
| **Default rule** | `*` | all | all | Allow or Block only |

**Approval flow by archetype:**

| Archetype | MCP Response | Who Decides | Webhooks |
|-----------|-------------|-------------|----------|
| User-embedded | input_required (elicitation) | User (via consent form) | None |
| Autonomous (M2M) | task (async) or _meta (immediate) | Admin (via signed URL) | notify → admin |
| Delegated | task (async) or _meta (immediate) | Delegated user (via signed URL) | delegationNotify → user |

## Server Management (internal/admin/, internal/upstream/)

Dynamic server lifecycle management via dashboard and API:
- **Server Edit** — `PUT /admin/v1/servers/update/{name}` with merge semantics (only non-zero fields overwrite). Secrets redacted in responses.
- **Connection History** — `ConnectionEvent` ring buffer (50 events per server). Events at every state transition.
- **Persistent Metrics** — Connection events logged as audit entries, restored on startup.

## Resilience (internal/upstream/)

- **Auto-reconnect** — detects 12 session error patterns, singleflight per server, retries call once on fresh session
- **Circuit breaker** — per-server, CLOSED→OPEN after 3 failures, HALF_OPEN probe after 30s
- **Health check** — background ping every 30s in parallel, triggers reconnect on circuit open
- **Idle cleanup** — sessions idle >5min closed, lazy reconnect on next call
- **Auth resilience** — OAuth token refresh on 401, mTLS cert reload on TLS error
- **Graceful shutdown** — 10s drain timeout for in-flight calls
- **Concurrency limits** — max 3 concurrent reconnects globally, jittered

## Compliance & Governance Model

- **Score pillars** — 3 GRC-aligned: Tool Governance (400), Signal Safety (300), Ops Readiness (300) = 1000 max
- **Tool Governance** — % of governed tools weighted by governance classification. Per-agent, per-server.
- **Signal Safety** — Inverse of unacknowledged signal rate (PII, credentials, destructive SQL)
- **Ops Readiness** — 4 infra checks at 75 pts each (baselines, audit persistence, agent scoping, observability)
- **Per-agent compliance** — Same 3 pillars scoped to one agent. Stored in `agent_compliance_scores` table. Computed every 5 min.
- **Recommendation engine** — 4 types (unprotected_critical_tool, pii_exposure, destructive_sql, rate_limit)
- **Sequence Alerts** — detected suspicious call sequences (data exfiltration, bulk delete, privilege escalation)
- **Score Trend** — 7-day sparkline, daily high scores persisted in `compliance_scores` table

## Tool Classification (Unified)

The gateway classifies tools using two complementary systems from the same heuristic pass on tool discovery. Field naming was unified for clarity:

### Operational: Category + RiskLevel

Quick triage for dashboard badges, compliance denominator, recommendations.
- **`category`** (renamed from `classification`): READ_ONLY, WRITE, DATA_TRANSFER, EXTERNAL_COMM, CODE_EXECUTION, DESTRUCTIVE
- **`riskLevel`**: LOW, MEDIUM, HIGH, CRITICAL (derived from category, elevated by unbounded inputs)
- **Heuristics:** Keyword matching on `tool.Name + " " + tool.Description`. Input schema analysis elevates risk for unbounded string/array params.

### Governance: 5 Dimensions

Policy-evaluable attributes for proportional governance. Each dimension has independent heuristics.

| Dimension | JSON field | Values | Heuristic |
|---|---|---|---|
| Risk Tier | `riskTier` | LOW / SENSITIVE / DESTRUCTIVE | Verb analysis. Renamed from `riskClassification`. |
| Blast Radius | `blastRadius` | LOW / MEDIUM / HIGH / CRITICAL | Scope keywords, **operation-aware capping** (READ_ONLY max MEDIUM, DATA_TRANSFER max HIGH) |
| Reversible | `reversible` | boolean | Irreversible patterns → false. Default: true. |
| Data Sensitivity | `dataSensitivity` | MINIMAL / PII / PHI | PII/PHI patterns in name/description/schema fields. |
| Authority | `authorityRequirement` | NONE / CONDITIONAL / ALWAYS | Query-time, derived from rules. |

**Backward compatibility:** `RuleConfig.UnmarshalJSON` accepts both old `"classification"` and new `"category"` keys in stored rules JSON.

## Observability & Runtime Evals

The gateway functions as a **runtime evaluation engine** for AI agents. Three pillars of observability, each with distinct visual language in the dashboard:

| Pillar | Nature | Timeframe | Visual | Action |
|--------|--------|-----------|--------|--------|
| **Statistical Drift** | "Behavior changed over time" | Hours/days (EWMA) | Trend bars + bands | Observe, alert |
| **Structural Safety** | "This is dangerous RIGHT NOW" | Per-request | Status dots + limits | Block immediately |
| **Governance Evals** | "Are decisions and rules working?" | Rolling 1h/24h/7d | Scorecards + grades | Measure, improve |

**Authoritative plan:** `docs/plan-advanced-observability.md`

## Drift Scoring

Behavioral drift detection per agent. Measures whether an agent's behavior pattern is changing compared to its established baseline.

### Five Dimensions (all shipped)

| Dimension | Level | Algorithm | What it detects |
|---|---|---|---|
| **Tool Distribution** | Agent | Jensen-Shannon Divergence over tool frequency histogram | "Agent shifted from 80% reads to 60% deletes" |
| **Outcome** | Per-tool | Success rate deviation from EWMA baseline | "Agent's success rate on execute_sql dropped from 95% to 60%" |
| **Volume** | Per-tool | Call rate deviation from EWMA mean, normalized to [0,1] | "Agent is calling execute_sql 4x more than usual" |
| **Sequence** | Agent | Markov transition matrix: P(prevTool → currentTool), JSD over flattened joint distribution | "Agent changed its tool calling order" |
| **Risk Distribution** | Agent | JSD over {LOW, SENSITIVE, DESTRUCTIVE} risk tier histogram | "Agent shifted from reads to destructive operations" |

**Sequence drift** requires 50 transitions to build baseline. **Risk distribution** requires 30 calls. Both use the same EWMA pattern as tool distribution (hourly window, responsive then stable alpha).

## Structural Safety Rails (shipped)

Real-time structural limits in `internal/detect/safety.go`. All observe-only by default (observe-first philosophy). Block mode configurable per-agent via `MonitoringConfig`.

| Rail | Mechanism | Default | Complexity |
|------|-----------|---------|------------|
| **Loop detection** | Circular pattern detector (A→B→A within window) | 60s window, observe | O(W), W=20 |
| **Repetition guard** | SHA-256 hash of tool+args, counts in sliding window | 5 repeats/30s, observe | O(W) |
| **Agentic depth** | Per-minute tool call counter, reset each minute | 20/min, observe | O(1) |
| **Fan-out rate** | Per-second call counter with soft/hard limits | soft 10/s, hard 25/s, observe | O(1) |

**Security:** Agent state map capped at 10,000 with LRU eviction (prevents memory DoS). Safety checks run BEFORE rule engine in hot path. Violations logged as audit signals with `category: "safety"`.

**MonitoringConfig** (`internal/config/config.go`): Per-agent toggles for 5 drift dimensions + 4 safety rail configs (enabled, mode, thresholds). Stored in AgentConfig JSON `data` column. Defaults via `EffectiveMonitoring()`.

## Governance Evals (shipped)

| Eval | What it measures | Surface in | Endpoint |
|------|-----------------|------------|----------|
| **E1: Decision Quality** | ALLOW/BLOCK accuracy, FP/FN rates, friction score | Agent Ops, Insights | `/agents/{id}/decision-quality`, `/evals/decision-quality-summary` |
| **E2: Agent Capability** | Success rates by tool category + risk level, proficiency score | Agent Ops | `/agents/{id}/capability` |
| **E3: Tool Reliability** | Cross-agent failure rates — verdict: healthy/tool_issue/agent_issue | Server Ops | `/tool-reliability/{server}` |
| **E4: Policy Effectiveness** | Rule hit rates, dead rules, friction, governance ROI | Rules page, Insights | `/stats/rules?from=7d` |
| **E5: Comparative Ranking** | Multi-dimensional ranking (governance 40%, capability 30%, stability 30%) | Agents list (Eval View toggle) | `/agents/rankings` |

**Eval-driven recommendations** (4 new types in `recommend/engine.go`): `high_friction_rule`, `unreliable_tool`, `dead_rules`, `low_capability_agent` — generated from audit data, surfaced in Insights.

## Detection Features (all surfaced in dashboard)

| Feature | Backend | Dashboard Surface |
|---------|---------|-------------------|
| 6 alert types | `internal/alerts/detector.go` | AlertsCard in Agent Ops + `/alerts/recent` API |
| Workflow n-gram discovery | `internal/detect/workflow.go` | WorkflowPatternsCard in Agent Ops |
| Error correlation | `internal/detect/errors.go` | ErrorCorrelationCard in Agent Ops |
| PII data flow tracking | `internal/detect/dataflow.go` | Data Flows card in Insights + `/data-flows` API |
| Argument diffs | `internal/detect/argdiff.go` | ArgDiffSection in Activity detail |
| Schema change detection | `internal/upstream/schema_diff.go` | SchemaChangesCard in Server Ops |
| Cross-agent correlation | `internal/baseline/correlation.go` | Wired in proxy, events accessible per-server |
| Safety rail violations | `internal/detect/safety.go` | SafetyBadges in Activity feed entries |

### Aggregation: Two Levels

```
Per-tool:
  volume + outcome → max → per-tool composite + band

Agent-level:
  tool_distribution (agent-wide JSD)
  + sequence (agent-wide Markov divergence)
  + risk_distribution (agent-wide risk histogram JSD)
  + avg(per-tool outcome scores)   ← avg smooths noise within dimension
  + avg(per-tool volume scores)    ← avg smooths noise within dimension
  → max of five                    ← max preserves signal across dimensions
  → agent composite + band + triggering_type
```

**Why avg for per-tool → agent:** If 1 of 10 tools has a volume spike, the agent's volume dimension shouldn't be CRITICAL. The spike is in per-tool detail.

**Why max for across dimensions:** If tool distribution is CRITICAL but all others are NOMINAL, the agent IS in trouble — it's doing something very different. Same philosophy as most-restrictive-wins in the three-pillar evaluator.

### Bands (platform-aligned, 4-band)

```
NOMINAL  (<0.25) — business as usual
ELEVATED (0.25–0.50) — worth watching
HIGH     (0.50–0.75) — investigate
CRITICAL (≥0.75) — alert
```

### Cold-Start Stages (platform-aligned)

| Stage | Observations | Behavior |
|---|---|---|
| **BUILDING** | < 30 | No drift score. UI shows "Building baseline..." |
| **SHADOW** | 30–100 | Score computed, marked shadow. Not used in compliance. |
| **ACTIVE** | > 100 | Full scoring. Used in compliance and policy rules (Phase 3B). |

### New Tool Appearance

A tool entering an agent's call pattern for the first time is captured by **tool distribution drift** (JSD spikes because the new tool has non-zero probability in current but zero in baseline). The new tool's own per-tool baselines enter BUILDING stage. This is why tool distribution is the highest-value dimension — it catches what per-tool baselines can't.

### Scoping

All drift is strictly per-agent. Agent A calling `execute_sql` and Agent B calling `execute_sql` have completely independent baselines, histograms, and drift scores. A tool only enters an agent's drift computation after that agent has actually called it (baseline entry exists).

## Storage Architecture

**DB-only architecture:** The database is the **single source of truth** for servers, agents, rules, and all runtime state. `config.yaml` is infrastructure-only. On first startup, if DB tables are empty, they are seeded from YAML. After that, YAML data sections are ignored.

### Three Deployment Modes

| Mode | Config | Store | Redis | Use Case |
|---|---|---|---|---|
| **Standalone (SQLite)** | no `postgres`, no `redis` | local `~/.recall-mcp-gateway/gateway.db` | none | Dev, single node, zero deps |
| **Single-pod (PostgreSQL)** | `postgres.url` set, no `redis` | PostgreSQL | none | Single node, PG durability |
| **Multi-pod** | `postgres.url` + `redis.url` | PostgreSQL (shared) | rate limit + SSE only | Production HA |

### Database Tables (20 tables, identical schema on both backends)

| Table | Contents |
|-------|----------|
| `servers` | Upstream MCP server configs |
| `agents` | All agent configs |
| `rules` | Governance rules (position-ordered, `rule_type`: mcp or model) |
| `audit` | Audit log entries + hash chain (`call_type`: tool or model) |
| `compliance_scores` | Daily compliance score history |
| `approvals` | Pending/resolved approval entries |
| `revocations` | Revoked token hashes with TTL |
| `jti_cache` | JWT replay prevention cache |
| `reviews` | Tool review/acknowledgment records |
| `baselines` | EWMA behavioral baselines per (agent, tool) |
| `server_health` | Server latency baselines |
| `oauth_tokens` | Built-in OAuth client registrations |
| `schema_version` | Migration tracking |
| `providers` | LLM provider configs (name, type, encrypted API key, allowed models, model_mappings, request_overrides) |
| `model_pricing` | Per-model token pricing (input/output/cached per 1M, builtin or custom) |
| `model_usage` | Per-call LLM usage records (tokens, cost, latency, status, outbound_model) |
| `model_aliases` | Virtual model names → provider + model resolution |
| `model_config` | Key-value global model proxy settings (default_model, selection_strategy, inference_fallback) |
| `provider_credentials` | Multiple API keys per provider (weighted rotation, rate-limit tracking) |
| `agent_compliance_scores` | Per-agent daily compliance scores (3 pillars, band, trend) |

### Multi-Pod Sync (PostgreSQL + LISTEN/NOTIFY)

All pods share one PostgreSQL database. Cross-pod notification via PG `LISTEN/NOTIFY` (channel: `config_changed`).

**Redis** is limited to 2 ephemeral use cases (multi-pod only):
- **Rate limiting** — sorted sets for sliding-window counters
- **SSE live feed relay** — pub/sub to broadcast dashboard events across pods

### SQL Dialect

Both SQLite and PostgreSQL supported via `database/sql` with driver detection at runtime (`store.IsPostgres(db)`). DML divergence handled by:
- `store.ExecDialect(db, sqliteSQL, pgSQL, args...)`
- `store.ExecDialectTx(tx, sqliteSQL, pgSQL, isPG, args...)`
- `store.RebindQuery(db, query)` — rewrites `?` → `$1,$2,...` for PG

### Restart Resilience

All runtime state survives restart via the database. On startup: open DB → seed empty tables from YAML (first-run only) → load servers/agents/rules/baselines → restore audit hash chain → load pending approvals.

**Not persisted (by design):** upstream TCP connections (rebuilt), circuit breaker state (resets to closed), dashboard sessions (re-login required), rate limiter counters (transient), SSE subscriptions (auto-reconnect), MCP→LLM session store (in-memory, 30min TTL — agents re-identified on reconnect).

## React Dashboard (web/)

Sidebar-based layout with 8 pages, shadcn/ui component library.

**Stack:** Vite 6 + React 19 + TypeScript 5 + Tailwind 4 + Zustand 5 + shadcn/ui + Radix UI + Lucide icons

**Architecture:**
```
web/
  src/
    components/
      layout/     Layout.tsx (sidebar + content), Sidebar.tsx (collapsible nav)
      ui/         shadcn components: Button, Badge, Card, Input, Label, Dialog, Tooltip, etc.
      ActivityPage.tsx, InsightsPage.tsx, ServersList.tsx, AgentsList.tsx,
      AgentOpsCards.tsx, ServerOpsCards.tsx,
      RulesEditor.tsx, ModelsPlaceholder.tsx, SettingsTab.tsx, DocsTab.tsx
    hooks/        use-sse.ts (EventSource + auto-reconnect), use-theme.ts (dark/light)
    stores/       gateway-store.ts (SSE init config), feed-store.ts (live entries), stats-store.ts (audit-backed 24h stats)
    lib/          types.ts (Entry, Server, InitMessage, PageId), api.ts (typed fetch wrappers), utils.ts (cn() helper)
```

**Navigation:** Sidebar with 3 sections:
- **OBSERVE:** Activity (#activity), Insights (#insights)
- **GOVERN:** Servers (#servers), Models (#models), Agents (#agents), Rules (#rules)
- **CONFIGURE:** Settings (#settings), Docs (#docs)

**Routing:** Hash-based (`#activity`, `#servers`, etc.) via Layout.tsx page state — no React Router. Legacy hashes (#discover, #control, #understand) auto-redirect.

**Data flow:** `useSSE()` → EventSource `/ws/audit` → `init` event hydrates stores → `entry` events prepend to feed (cap 500). Stats refreshed from `/admin/v1/audit/stats?from=24h` every 60s.

**Serving:** Vite builds to `internal/dashboard/static/`. `//go:embed all:static` picks it up automatically.

**Dev workflow:** Terminal 1: `make run`, Terminal 2: `make web-dev` (Vite on :5173 proxies API to :8090).

**Design system:**
- **Tailwind-first:** All structural layout uses Tailwind classes — `bg-background`, `text-foreground`, `border-border`, `font-mono`, etc. These reference `--c-*` raw HSL triplet vars.
- **Inline styles only for dynamic colors:** `color-mix()`, conditional `var(--red/green/amber)`, `rgba()` badge backgrounds. Never use inline styles for layout, spacing, or typography.
- **Cards:** `border border-border` (no shadows). Shadows only on floating elements (popovers, dropdowns, action menus).
- **Buttons:** Always shadcn `Button` with appropriate variant (`default`, `outline`, `ghost`, `destructive`). Never hand-style buttons.
- **Inputs/Selects:** shadcn `Input` and `Select` components. No native `<select>` or `<input>` (except checkboxes).
- **Page layout pattern:** Padded PageHeader on top → `border-t` separator → edge-to-edge content below. No wrapping card or margin on main content areas.
- **Master-detail pages** (Servers, Agents): `bg-card border-t border-border` full-bleed, no rounded corners or margins.
- **Sidebar:** 13rem width, `border-b` header separator, bg-only active state (no left border bar), `scrollbar-gutter: stable`.
- Font: Inter body, JetBrains Mono for code/numbers (`font-mono` class, not inline `fontFamily`)
- Decision colors: `--c-decision-allow`, `--c-decision-block`, `--c-decision-defer`, `--c-decision-rate-limited`
- Light + dark themes via `data-theme` attribute

**Migration status:** All pages fully redesigned with shadcn/Tailwind. Agent Ops: 5 grouped sections (Behavioral Intelligence with DriftCard + SafetyRailsCard + WorkflowPatternsCard + ErrorCorrelationCard, Evals with DecisionQualityCard + CapabilityProfileCard, Governance with CoverageCard + RiskProfileCard, Activity with ActivityCard + AlertsCard, Trends with GovernanceTrendChart + ModelCostCard). Server Ops: health strip, risk profile, tool reliability (E3), governance coverage, call activity, top callers, connection history, schema changes (C6), agent impact correlation (D1). Rules page: policy effectiveness stats bar (E4) with per-rule hit counts and status. Agents list: Eval View toggle (E5) with multi-dimensional ranking table. Insights: governance score, data flows, policy health, decision quality summary, PII in prompts. Agent Config: MonitoringEditor with per-agent drift dimension toggles + safety rail config (shadcn Switch/Select/Input). Activity feed: safety rail badges on entries. FeedRow, FeedList, AgentPanel, StatsStrip still use `MONO` constant and inline `fontFamily` — convert to `font-mono` class when touching these files.

**CSS scoping rule:** Never use `div[style]` selectors in `<style>` tags — they leak globally. Use `.docs-content` or component-specific class selectors. The `html, body { overflow: hidden }` prevents viewport-level scrollbar shifts.

## UI Components

- **ConfirmModal** (`web/src/components/ConfirmModal.tsx`): shadcn Dialog wrapper for destructive confirmations. Never use native `confirm()`. Use the `useConfirmModal()` hook for simple confirm/cancel flows.
- **PageHeader** (`web/src/components/ui/page-header.tsx`): Shared page header with title, icon, and action slot. Used by all pages (Servers, Agents, Rules, Settings, Docs, Models).
- **SectionCard** (`web/src/components/ui/section-card.tsx`): Bordered card (`border border-border`, no shadow) with optional title/icon/accent bar. `SectionRow` for key-value rows with `py-2` padding and border-t separators.
- **Card** (`web/src/components/ui/card.tsx`): Base card component — `border border-border` (no shadow). Used for general containment.
- **Server Templates** (`ServersList.tsx`): Quick Add grid with Lucide icons. Template click resets entire form via `...emptyForm` spread.
- **Tool Name Display**: Use `displayToolName(toolName, serverName)` to strip server prefix when displaying under server groups. Prefix is required in MCP protocol for collision disambiguation.
- **ModelsPage** (`web/src/components/ModelsPage.tsx`): Full Models page with 3 top-level tabs (Providers/Aliases/Pricing), master-detail providers with Config/Ops sub-tabs.
- **AgentOpsCards** (`web/src/components/AgentOpsCards.tsx`): Agent Operations tab with 5 grouped sections — BEHAVIORAL INTELLIGENCE (DriftCard with 5 dimensions, SafetyRailsCard, WorkflowPatternsCard, ErrorCorrelationCard), EVALS (DecisionQualityCard, CapabilityProfileCard), GOVERNANCE (CoverageCard, RiskProfileCard), ACTIVITY (ActivityCard, AlertsCard), TRENDS (ComplianceTrendChart, ModelCostCard). Compliance strip at top (OpsStatChip with pillar grouping). Three visual languages: trend bars (drift), status dots (safety), scorecards (evals). Progressive disclosure — workflow/error/eval cards hidden until data exists. Empty states on every card with contextual messaging. Exports `ComplianceBandBadge`, `OpsHeader`, `AgentOperationsV2`.
- **ServerOpsCards** (`web/src/components/ServerOpsCards.tsx`): Server Operations tab — health strip, risk profile (DistributionBar), governance coverage, tool reliability (E3 — cross-agent failure analysis with verdict), call activity (ActivityBar + HourlyChart), top callers, connection history, schema changes (C6 — ADDED/REMOVED/CHANGED), agent impact correlation (D1 — progressive disclosure). Exports reusable `DistributionBar`, `ActivityBar`, `HourlyChart`.

### Standardized UI Primitives

Three shared components enforce visual consistency across all dashboard pages. **Always use these** — never inline equivalent styles.

**SubTab** (`web/src/components/ui/sub-tab.tsx`): Underline-style tab buttons.
- `SubTabBar` — container with `border-b border-border px-5 bg-card`. Accepts `trailing` slot for right-aligned controls.
- `SubTab` — individual tab: `text-sm font-medium`, icon `size={14}`, active = `border-b-primary font-semibold`.
- `DetailTabBar` — variant for master-detail right panels (adds `-mx-5 px-5 mb-5` to span full panel width).
- Used by: Activity (Live/Audit/Sequences), Rules (MCP Tools/Models), Models (Providers/Aliases/Pricing), Agent detail (Config/Ops), Provider detail (Config/Ops), Server detail (Config/Ops).

**DataTable** (`web/src/components/ui/data-table.tsx`): Flat table primitives — no outer border, no rounded corners.
- `TableHeader` — grid header: `text-[11px] font-medium text-muted-foreground uppercase tracking-wider`, `px-5 py-2.5`, `border-b border-border`.
- `TableRow` — grid row: `fontSize: 13px`, `px-5 py-3`, `border-t border-border`, `hover:bg-muted/30`.
- `TableAction` — inline action button: `text-xs font-medium`, variants: `default` (muted), `primary` (blue), `danger` (red on hover). Icon size `14px`.
- `CellPrimary` — `font-mono font-medium text-foreground truncate` (identifiers, first column).
- `CellSecondary` — `font-mono text-muted-foreground truncate` (supporting data).
- Both accept `template` (CSS grid `gridTemplateColumns` string) for column layout.
- Used by: Rules table, Pricing table, Aliases table.

**StatsStrip** (page-level): Rendered by `Layout.tsx` via `usePageStats` hook + `PageStatsStrip`.
- All pages with stats use `variant: 'detailed'` (large number, icon, label, description line).
- Stats data fetched in the hook, not in the page component. Pages that need stats add a case in `use-page-stats.ts`.
- Never render an inline stats strip inside a page — always go through the hook.

**SectionHeader** (`web/src/components/ui/section-header.tsx`): Section title + description for detail panels and content areas.
- Title: `text-sm font-semibold text-foreground`. Description: `text-xs text-muted-foreground`.
- Default `border-b border-border pb-2` on every section header (horizontal divider line).
- Optional `children` slot for right-aligned actions (buttons, links). Border stops before trailing content.
- Always use this for section headers in detail panels — never use `text-[10px] uppercase tracking-wider`.
- Used by: Provider Config/Ops, Agent Config/Ops, Server Config/Ops, Aliases/Pricing/Routing tabs.

### Content Area Layout Patterns

Detail panels and content areas follow these layout rules:

**Section headers — normal case, not screaming:**
- `text-sm font-semibold text-foreground` for titles (use `SectionHeader` component)
- Description line under each header explaining what the section controls
- Never use `text-[10px] uppercase tracking-wider` — that pattern is retired

**Row separators — light dividers:**
- Key-value rows use `divide-y divide-border/50` (50% opacity border)
- No `rounded-lg border border-border` section wrappers in detail panels
- Bordered cards only for interactive form areas (add-credential form) or floating elements

**Section content alignment — flush-left:**
- All section content aligns flush-left with the section title (no `px-3` or `px-4` indentation)
- Rows use `py-2` (or `py-2.5` for taller rows like progress bars) for vertical spacing
- The `divide-y divide-border/50` borders provide visual structure without horizontal padding
- This applies to key-value rows, tag lists, progress bars, and all other section content
- Exception: Sheet/Dialog internal content and page-level containers (`px-5`) keep their own padding

**Section spacing:**
- `space-y-7` (28px) between sections within a column
- `gap-8` (32px) between columns in 2-column layouts
- `mb-7` between full-width sections

**Table content — no bold:**
- Values in key-value rows use `font-mono` without `font-medium` or `font-semibold`
- Section headers are the only bold elements — content stays regular weight

**Two-column vs single-column — based on content growth:**
- Analyze which sections are fixed-height vs growing (lists, credentials, models)
- Fixed config goes in one column, growing lists in the other
- Sections needing full width (tool chip wrapping, progress bars, data tables) stay single-column
- Same tab can mix: 2-column row → 2-column row → single-column section

**Current page layouts:**

| Page | Tab | Layout |
|------|-----|--------|
| Provider Config | Left: Connection + Limits + Edit/Test. Right: Allowed Models (Sheet) + API Keys | 2-col |
| Provider Ops | Left: Usage + Circuit + Metrics. Right: Top Agents + Top Models | 2-col |
| Agent Config | Row 1 (2-col): Identity + Auth. Row 2 (2-col): Server Access (Sheet) + Model Access (Sheet). Row 3+: Budget, Permissions, Rules (1-col) | Mixed |
| Agent Ops | 5 sections: Behavioral Intelligence (drift+safety+workflow+errors), Evals (decision quality+capability), Governance (coverage+risk), Activity (activity+alerts), Trends (compliance+model cost). See `docs/plan-advanced-observability.md` | Grouped 2-col rows |
| Server Detail | Tools (1-col, full width for chip wrapping). Connection History (1-col) | 1-col |
| Aliases/Pricing/Routing | Section header + DataTable (full width) | 1-col |
| Settings | Left: Gateway Mode, Auth, Audit Storage. Right: Connect Agent, Approvals, Notifications, Observability. Bottom collapsed: Platform Connection | 2-col + collapsed |
| Insights | Left: Recommendations (bg-card). Right: Compliance Preview (bg-card) | 2-col |
| Activity | Feed (bg-card) + ContextDrawer sidebar (bg-card) | Main + sidebar |

**Sheet pattern for growing lists:** Server Access, Model Access, and Provider Allowed Models all use slide-in Sheets for editing. View mode shows compact tags; pencil icon opens the Sheet. Changes are batched and saved together.

**Provider API key management:** API keys are stored exclusively in the `provider_credentials` table (credential pool), never on `ProviderConfig.APIKey`. When creating a provider with an API key, the backend auto-creates a credential entry with label "default" and weight 1. The Connection section shows no API key row — key management lives in the API Keys section.

**Model proxy auth enforcement:** When agent tokens exist in the system, anonymous callers are blocked on `/v1/chat/completions` (401). Same behavior as MCP `tools/call`. `/v1/models` remains open (like `tools/list`). Enforced via `AuthEnforced` func on `HandlerDeps`.

**Streaming credential injection:** Both streaming and non-streaming model calls inject credentials from the `CredentialPool` into the request context. The Anthropic adapter sets `stream: true` in the request body for streaming calls.

**OpenAI max_tokens compatibility:** The OpenAI adapter auto-converts `max_tokens` → `max_completion_tokens` for newer models. If client sends `max_completion_tokens` directly, it takes precedence.

**Model list filtering:** `GET /v1/models` returns aliases (grouped under `owned_by: "aliases"`) + provider `allowed_models`. Pricing table models are only included for provider types where NO provider of that type has explicit `allowed_models` configured. Discovery endpoint (`/admin/v1/providers/{name}/discover`) injects credentials from the pool for live API discovery.

## Passthrough Mode Invariant

**Passthrough mode is a transparent proxy.** Request payloads are NEVER mutated, only inspected for governance.

This is a hard rule:
- **Request body:** forwarded exactly as received in its native format (string or array content blocks)
- **Request headers:** gateway-consumed headers are dropped (`X-Recall-Key`, etc.), all business headers forward unchanged
- **Compression:** client's `Accept-Encoding` and upstream's `Content-Encoding` flow through unchanged (no decompression in the middle except for internal event parsing)
- **Governance inspection:** all feature work (audit, PII scanning, rules, budget, model access) is **read-only parsing** — zero mutation of what's forwarded
- **Example:** If Claude Code sends `system` as an array of content blocks, it arrives at Anthropic as an array of blocks, unchanged

When adding new features to passthrough handlers:
1. Use `json.RawMessage` to preserve payload format
2. Parse a copy for governance decision-making (never modify original)
3. Forward the original bytes unchanged
4. Emit audit signals and decisions without altering the request

This ensures:
- Future Anthropic API evolutions don't break the gateway (we're not reformatting)
- Developer's exact payload reaches their auth'd upstream
- Forensics and debugging remain unambiguous ("what did we really send?")

---

## Audit Display & Governance Signals (Shipped)

**Signal scoping rule:** PII scanner scans ONLY the last user message in the conversation, not all messages. Eliminates signal duplication from prior turns. Implementation in `anthropic_handler.go` uses `extractLastUserMessage(inspect.Messages, 0)`.

**Current input detection:**
- **Conversation-based (Claude, OpenAI, Ollama):** Last message with `role == "user"` in messages array
- **DAG-based (n8n):** Node output in current execution context (Phase 3)
- **Agent-based (LangChain):** Agent input field (Phase 3)

**Framework metadata on every audit entry:**
- `contextId` — hash of system prompt + last user message (groups calls by conversation turn)
- `retrySequence` — 0 for first call, 1+ for retries within same turn (per-agent sync.Map tracker)
- `isSystemCall` — true when no user messages in request
- `frameworkType` — "claude-code", "openai", "ollama", etc.
- `promptPreview` / `responsePreview` — first 200 chars, redacted by backend

**Live feed display (Option A - Shipped):**
1. `shouldShowSignals(entry)` gates signal rendering — signals hidden on retries/internal calls
2. `buildFlowGroups()` groups by contextId (falls back to 10s time-window for entries without contextId)
3. `callLabelBadge()` shows "Internal" or "Retry #N" badge on model calls
4. FlowGroupRow header shows "Turn: {prompt preview}" for contextId groups
5. FeedDetail shows "Role: User message/Internal/Retry #N" and "Context: {contextId}" in metadata
6. Hover action buttons removed from list view — available in expanded detail panel only

**Audit History display (Shipped):**
1. Grouped view: TurnGroupCard → CollapsedPlaceholder (System Context, History) → CallCards
2. Flat view toggle: [Grouped] [Flat] view mode
3. Consolidation endpoint: `GET /admin/v1/audit/entries` with framework/callType/signal/agent filtering, cursor pagination
4. CSV export with framework metadata (always flat regardless of view mode)

**Shared utilities** (`web/src/lib/audit-grouping.ts`):
- `groupEntriesByTurn()` — client-side grouping by contextId
- `shouldShowSignals()` — checks isSystemCall and retrySequence
- `getCallLabel()` — returns "User message" / "Internal" / "Retry #N"

**Detailed plan:** See `docs/plan-audit-display-abstraction.md`
**Next phases:** Ollama (Phase 2), n8n + LangChain (Phase 3), Dashboard Enhancements (Phase 4)

---

## Agent Authentication

**Gateway auth header:** `X-Recall-Key` — single custom header for all gateway identity, all paths. Value is the raw token (no `Bearer ` prefix). `Authorization` is reserved for upstream/passthrough auth.

**Value detection** (same header, format-based):
- **Gateway token** (`rp_...`): SHA-256 hash lookup. Generated via dashboard or API.
- **JWT** (3-part dot-separated): Validated against configured Authorization Server (JWKS). All validation is local — JWKS public key fetched once, cached 1 hour, kid-miss triggers immediate re-fetch.
- **Anonymous** (no header): Agent identified by `clientInfo.name` from MCP `initialize` handshake.

When no agents have tokens, anonymous mode is enabled (`auth.go:Swap()` checks `len(hashMap) == 0`). When tokens exist, anonymous callers are blocked on tool calls and model completions.

`tools/list` is never blocked for unauthorized clients — only `tools/call` requires auth.

**Anthropic passthrough** (`/v1/messages`) — billing mode detected by header combination:
- **API key mode** (`X-Recall-Key` only, no `Authorization`): Gateway resolves agent → injects Anthropic API key from credential pool.
- **Subscription passthrough** (`X-Recall-Key` + `Authorization: Bearer <upstream-token>`): Gateway resolves agent from `X-Recall-Key`, forwards `Authorization` unchanged to Anthropic.
- **Session fallback** (no `X-Recall-Key`, has `X-Claude-Code-Session-Id`): Agent resolved from MCP session store.

Both modes subject to model access governance. Billing mode (`api-key`, `subscription-passthrough`, `mixed`) tracked per-agent via `BillingMode` field.

**Admin API auth:** Same `X-Recall-Key: <admin_key>` header OR dashboard session cookie.

**Per-agent auth method enforcement** (`AgentConfig.AuthMethod`): Each agent can be set to `"token"` or `"jwt"`. Enforced in `makeToolHandler` — if an agent requires JWT but authenticates via session/clientInfo (or vice versa), the tool call is blocked with "agent requires {method} authentication". Switching to JWT clears the token hash. Dashboard shows three auth states: Token (with rotate/switch), JWT (with issuer info/switch), No Auth (with generate token/use JWT/accept risk options).

**Test Authorization Server** (`test/auth-server/server.js`): Generates RSA-2048 key pair on startup, serves JWKS at `/.well-known/jwks.json`, mints JWTs via `GET/POST /token`. Keys are ephemeral — restart invalidates all tokens. Long-lived tokens (TTL > 5min) omit `jti` to avoid replay false positives.

**Test Header Server** (`test/header-server/server.js`): MCP server with `x-mcp-header` annotations on tool parameters. Returns received `Mcp-Param-*` headers in tool response for verification.

## SSE Transport

- Explicit: `transport: "sse"` in config. Uses `client.NewSSEMCPClient` + `Start()` before `Initialize()`.
- Auto-detect: `transport: "http"` tries streamable HTTP first, falls back to SSE on 4xx at initialization.
- SSE servers always get `ServerEra = "legacy"` regardless of protocol version.
- Era must be set explicitly in both `Pool.Connect()` and `Pool.AddServer()` paths.

## Model Proxy (internal/models/)

OpenAI-compatible LLM proxy at `POST /v1/chat/completions`. Agents hit the gateway instead of providers directly.

**Architecture:** Same agent identity resolution as MCP path (Bearer token, JWT, anonymous). Gateway holds real provider API keys — agents never see them (virtual keys).

**Provider adapters:** OpenAI (passthrough), Anthropic (OpenAI→Messages API translation), Ollama (OpenAI-compat). Each implements `Adapter` interface with `Complete()` and `StreamComplete()`.

**Resolution flow (4-step):**
1. Alias exact match → alias chain (primary + fallbacks)
2. Explicit prefix `provider/model` → single provider
3. Strategy-based: scan ALL providers with explicit `AllowedModels` (cross-type, sorted by `SelectionStrategy`)
4. Inference fallback (togglable): `InferProviderType` from name prefix for providers with empty `AllowedModels`

Agent access filter (`AgentAccessFilter`) applied at every step — removes candidates the agent can't use.

**Model mappings:** `ProviderConfig.ModelMappings map[string]string` rewrites canonical model names to provider-specific deployment names at the last mile (Azure deployment names, vLLM paths). `MapModel()` method. Canonical name preserved for audit/cost/rules.

**Request overrides:** `ProviderConfig.RequestOverrides map[string]any` injected into outbound request body via custom `MarshalJSON` on `ChatCompletionRequest.Extra`. Provider values win over client values. Covers service_tier, reasoning_effort, temperature caps.

**Agent model access:** `AgentConfig.AllowedModelAccess []ModelAccessEntry{Provider, Model}` — (provider, model) pairs with glob support. `nil`=unrestricted (routing decides), `[]`=locked out, entries=explicit. Replaces old `AllowedModels`+`ModelAccessRestricted`.

**Inference fallback toggle:** `model_config.inference_fallback` (default `"true"`). When OFF, only providers with explicit `AllowedModels` are considered. Applied at startup from DB and runtime via `PUT /admin/v1/models/config`.

**Model governance rules:** Same rules engine, `rule_type: "model"`. Rule matching: tool→model (glob), server→provider, agent. Actions: allow, block, rate_limit. Evaluated before provider call.

**PII detection:** `ContentScanner` scans all prompt messages before forwarding. Signals logged in audit (observe-only, not blocking).

**Cost tracking:** `CostCalculator` with built-in price table (22 models seeded). Per-call usage in `model_usage` table. Cost computed from `model_pricing` table.

**Streaming:** SSE proxy — chunks forwarded to agent via `http.Flusher`, tokens accumulated from final chunk for cost tracking. Anthropic SSE events translated to OpenAI chunk format on the fly.

**Admin API:**
- `GET/POST/PUT/DELETE /admin/v1/providers` — provider CRUD
- `GET/POST /admin/v1/models/aliases`, `PUT/DELETE /admin/v1/models/aliases/{name}` — alias CRUD
- `GET/PUT /admin/v1/models/pricing` — price table management
- `GET /admin/v1/models/usage` — per-call usage records (filterable)
- `GET /admin/v1/models/usage/summary` — aggregated stats (agent/provider filters)
- `GET /admin/v1/models/usage/trend?period=7d` — daily cost/token totals

**Provider API key handling:** `ProviderConfig.APIKey` uses `json:"-"` to prevent leaking in responses. Create/update handlers use `providerRequest` wrapper struct to decode `api_key` from request bodies, then assign it to the config before saving.

**Config:** `providers` section in YAML with `${ENV_VAR}` expansion. `model_aliases` section. DB-only architecture — YAML seeds on first run, DB is authoritative.

**Per-agent model access control:** `AgentConfig` has `AllowedModelAccess` (provider, model glob pairs), `DefaultModel` (fallback when request omits model), `OnDeniedModelAction` ("block" or "use-default"). `HasModelAccess()` method with case-insensitive glob matching. Enforced in both `handler.go` (OpenAI path) and `anthropic_handler.go` (passthrough path) before model resolution — 403 if denied. Fields auto-persist via JSON `data` column.

**Gateway agent defaults:** `auto_registration` and `default_model_access` settings in `model_config` table control auto-registered agent behavior. Default: auto-registration ON, model access unrestricted. Admin changes via Settings page or `PUT /admin/v1/models/config`.

**Model discovery:** `GET /v1/models` returns OpenAI-compatible model list. Sources: enabled aliases + provider `allowed_models`. Filtered by calling agent's `AllowedModels` patterns. Handler in `internal/models/models_list.go`.

**Global model config:** `model_config` key-value table. `GET/PUT /admin/v1/models/config`. Supports `default_model` key — used when agent request has no model and agent has no `DefaultModel`. Handler resolution: agent default → global default → error.

**Fallback provider chain:** `ModelAlias.Fallbacks` ordered list of `FallbackEntry{Provider, Model}`. Backward compat with legacy `fallback_provider`/`fallback_model`. `Registry.ResolveChain()` returns ordered list of candidates. Handler iterates chain, retrying on `IsRetryable()` errors (5xx, 429). Streaming uses first available provider only (no mid-stream retry).

**Provider circuit breaker:** `ProviderCircuitManager` in `internal/models/circuit.go`. Per-provider, 3 consecutive failures → open, 30s probe. `AllowRequest()` filters chain before provider call. Circuit states exposed in `GET /admin/v1/providers` response (`circuit_states` field). Dashboard shows circuit state indicator on provider Operations tab.

**Budget enforcement (Phase 2A):** `ModelBudget` on `AgentConfig` with `DailyUSD`, `MonthlyUSD`, `Action` (defer/block). `BudgetChecker` in `internal/models/budget.go` caches agent spend (60s TTL) via `AgentSpend()` query. Enforced in handler before model resolution — 429 (defer) or 403 (block) with `X-Budget-Remaining` header. `GET /admin/v1/models/budget/status?agent=X` returns spend vs limits. Budget config saved via agent update endpoint.

**Model baselines (Phase 2B):** `RecordModelCall()` and `ModelObservation` in `internal/baseline/tracker.go`. Tracks per (agent, model) EWMA for tokens per call, cost per call, call rate. Key format: `"agent:model:{modelName}"`. `ModelAnomalies()` detects 3x-mean spikes in tokens or cost. Recorded in OnModelCall callback alongside audit.

**Model compliance scoring (Phase 2C):** Extends 3 existing pillars in `internal/admin/insights_handlers.go`:
- Tool Governance (400): model rules count alongside tool rules (governed = has `rule_type:"model"` rule)
- Signal Safety (300): PII from model calls already in audit pipeline (no change)
- Ops Readiness (300): 4 model checks in checklist: `provider_credentials`, `circuits_healthy`, `fallbacks_configured`, `budgets_configured`

**Routing policies (Phase 3A):** `GET /admin/v1/models/routing` returns agent→model default mapping. `PUT /admin/v1/models/routing/bulk` assigns default model to agents (empty `agent_ids` = all). `UpdateDefaultModel()` on `AgentHandlers`.

**Cost-aware provider selection (Phase 3B):** `SelectionStrategy` on `Registry` — `priority` (default), `cost`, `latency`. `ProviderMetrics` with `CostPerMillion` and `AvgLatencyMs`. `findBestProvider()` extended to compare by selected strategy with priority fallback on ties. Latency tracked via EWMA (alpha 0.3) in OnModelCall callback. Cost seeded from pricing table on startup. Strategy configurable via `model_config` key `selection_strategy`.

**Multiple keys per provider (Phase 3C):** `ProviderCredential` model with ID, label, weight, enabled. `CredentialPool` in `internal/models/credentials.go` — weighted round-robin selection, 429 rate-limit marking (60s cooldown), per-key call counts. `CredentialFromContext` injects override API key via `context.Context`. All 3 adapters (openai, anthropic, ollama) check context before using stored key. `provider_credentials` table (SQLite + PostgreSQL). Admin API: `GET/POST/DELETE /admin/v1/providers/credentials/{name}[/{credID}]`. Credentials loaded from DB on startup, reloaded on CRUD operations.

**Provider model discovery:** `POST /admin/v1/providers/{name}/discover` probes provider APIs for available models. `ModelDiscoverer` interface on adapters (optional). OpenAI adapter: `GET /models`. Ollama adapter: `GET /api/tags`. Anthropic/Azure/Bedrock: `KnownModelsForType()` static fallback. Dashboard: "Discover Models" button on Provider Config tab → checkbox list → save to `allowed_models`. `/v1/models` only lists aliases + explicit `allowed_models` + pricing table models — no guessing.

**Provider update merge semantics:** `PUT /admin/v1/providers/{name}` uses merge — loads existing config from registry, applies only fields present in request body. Prevents partial updates from zeroing out unrelated fields. `FindProvider()` on Registry returns safe copy.

**Dashboard UI patterns (Model Proxy):**
- Agent Model Access: Sheet-based editor with provider-grouped checkboxes, per-provider all/none, manual glob input, default model dropdown from `/v1/models`
- Agent Budget: Bordered card with 2px progress bars (green/amber/red), compact edit form (daily+monthly+action on one row), Remove Budget action
- Alias form: `ProviderModelSelect` component — Select dropdown from provider's `allowed_models` when available, falls back to text input
- Routing tab: Global default model + selection strategy settings, bulk assign with confirmation dialog, agent table with inherited/override indicators
- Provider Config: Discover Models button, Allowed Models with tags, API Keys credential list with weights and call counts
- Provider Operations: Circuit breaker always visible (defaults to "closed"), selection metrics (cost/token, count, avg cost/call)

## Rate Limiting

Format: `N/period` where period is `s`, `m`, or `h`. Leading digits in period are stripped (`1m` → `m`).
Examples: `10/m` (10 per minute), `100/h`, `5/s`. Both `2/m` and `2/1m` work.
Key: `agentID:toolName`. Rate limit rule action is `rate_limit`; blocked action is `rate_limited`.

## Tool Registration (Infinite Loop Prevention)

- `RefreshTools()` is debounced (500ms) to coalesce rapid calls
- `doRefreshTools()` has a change guard — skips if tool set unchanged
- `registerTools()` uses batch `AddTools()` for single notification to clients
- `rebuildRegistry()` has a hash guard — skips `onRegistryRebuilt` if tool names unchanged
- Track `registeredTools` slice to delete ALL old names on refresh (handles collision name changes)

## CI/CD

GitHub Actions workflows in `.github/workflows/`:
- **ci.yml** — runs on push and PR: build, test, vet
- **release.yml** — release workflow: cross-compile, package, Docker image (with `latest` tag for prerelease), Helm chart

## Docker

- Image includes Node.js + Python for stdio MCP servers
- Zero-config mode sets default dashboard auth (admin/admin) with WARN log
- `--reset` flag deletes gateway DB and exits
- Mount volume for persistent state: `-v gateway-data:/data`

## Module Path

`github.com/controlisai/recall-mcp-gateway`
