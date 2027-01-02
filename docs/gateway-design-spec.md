# Gateway Design Spec

Internal architecture, protocols, algorithms, and security model for the recall-mcp-gateway.

For project structure, build commands, and coding standards, see `CLAUDE.md`.
For API endpoints, dashboard components, and configuration, see `docs/gateway-usage-spec.md`.

---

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
- **x-mcp-header:** Gateway forwards the agent's `Mcp-Param-*` headers to upstream servers unchanged (passthrough). Annotation detection from upstream tool schemas runs at connection time for observability — no header generation or rewriting occurs in the gateway. Core routing headers (`Mcp-Method`, `Mcp-Name`, `MCP-Protocol-Version`) are handled automatically by mcp-go.

**Upstream era detection:** Per-server, detected at connection time via `server/discover`. Modern upstreams get 2026-07-28 headers + subscriptions. Legacy upstreams get `initialize` handshake + TTL-only caching.

## Known mcp-go v1.3.0 Workarounds

**MRTP arguments lost on consent retry:** mcp-go v1.3.0 has a bug in `CallToolParams.UnmarshalJSON` where `arguments` are parsed as a JSON array of key names (`["table","id"]`) instead of the actual map (`{"table":"users","id":"..."}`) when `requestState` and `inputResponses` are present in the same request. This causes `req.GetArguments()` to return nil on MRTP retry calls.

**Fix — two-layer workaround:**

1. **HTTP handler wrapper** (`cmd/gateway/main.go`): Intercepts the raw HTTP POST body BEFORE mcp-go reads it. Parses `params.arguments` from the JSON-RPC body and caches them in a `sync.Map` keyed by `"rawargs:" + toolName`. Restores body via `io.NopCloser(bytes.NewReader)` for mcp-go.

2. **Tool handler fallback** (`internal/proxy/server.go`): When `req.GetArguments()` returns nil, retrieves args from the `rawArgsCache` by tool name. Also skips argsHash re-verification when args are still nil (trusts AEAD-encrypted `requestState` which is tamper-proof).

**Why the HTTP wrapper is needed:** mcp-go creates `HTTPRequest` (copies headers) at line 413 of `streamable_http.go` BEFORE calling `httpContextFunc` at line 722. Context values set in `httpContextFunc` don't propagate to the tool handler because mcp-go creates new context chains for session handling. The HTTP wrapper runs at the `net/http` level, before mcp-go's `ServeHTTP`, so the body is parsed while still intact.

**Tracking:** This should be reported upstream to github.com/mark3labs/mcp-go as a bug in `CallToolParams.UnmarshalJSON` when `MultiRoundTripParams` fields are present.

## Auth Providers (internal/auth/)

6 auth types for upstream MCP server connections:
- **none** — no auth (default)
- **bearer** — `Authorization: Bearer <token>`, env var expansion `${VAR}`
- **basic** — `Authorization: Basic <base64>`, env var expansion
- **headers** — arbitrary static headers, env var expansion
- **oauth_client_credentials** — token fetch from token_url, auto-cache, refresh 30s before expiry, InvalidateToken on 401
- **mtls** — client cert/key + optional CA cert, custom http.Transport via WithHTTPBasicClient, Reload() for cert rotation

Interfaces: `Provider` (Headers/Name), `TransportProvider` (HTTPClient), `RefreshableProvider` (InvalidateToken), `ReloadableProvider` (Reload)

**TLS configuration:** `InsecureSkipVerify bool` and `CACert string` on `ServerAuthConfig`. Both work with ALL auth types. `NewProvider()` handles TLS wrapping internally — `wrapTLSTransport()` builds a `tls.Config` with skip-verify and/or custom `RootCAs`. For mTLS, both flags are set directly on the mTLS `tls.Config`. `loadCACert()` supports inline PEM (`-----BEGIN...`), file path, and env var expansion (`${VAR}`). Skip-verify takes precedence over CA cert (CA is not loaded when skip-verify is on, with a warning log). Dashboard: amber warning for skip-verify, emerald indicator for custom CA.

**Three-layer header system:** Headers flow through 3 layers with priority:
- **Layer 1 (metadata):** `ServerConfig.Headers` — non-secret metadata (X-Tenant-Id, etc.). NOT redacted. Merged in `buildMergedHeaderFunc()` in `client.go`. Only active when `cfg.Auth` is set (otherwise legacy fallback treats them as auth headers).
- **Layer 2 (extra secrets):** `ServerAuthConfig.AdditionalHeaders` — secret headers alongside any auth type. Redacted in API. Merged via `headerMergeWrapper` in `auth/provider.go` (wraps base provider before TLS wrap).
- **Layer 3 (auth-specific):** Bearer token, OAuth, mTLS, etc. — handled by existing auth providers.
Merge order: Layer 1 (base) → Layer 2 → Layer 3 (wins on conflict). All 3 layers reach the upstream request via a single `WithHTTPHeaderFunc` closure.

**Transport + headers coexistence:** `client.go` passes both `WithHTTPBasicClient` and `WithHTTPHeaderFunc` to mcp-go when both apply. mcp-go applies headerFunc to the request object first, then calls `httpClient.Do()`. This means custom transports (mTLS, insecure TLS, custom CA) and all header layers work together.

**Env var expansion (`${VAR}` syntax):** Expanded at `NewClient()` time (runtime), never written back to `pool.configs[]`. This preserves templates in DB/API responses and allows fresh DNS resolution on reconnect. Expanded fields: `URL` (all transports), `Command` and `Args` (stdio), `Env` values (stdio subprocess), all auth fields. Uses `auth.ExpandEnv()` which only handles `${VAR}` syntax (not bare `$VAR`).

**Server metadata discovery:** At connection time, the gateway captures the server's self-reported identity (`Implementation`: name, version, title, description, websiteUrl) and instructions from the MCP `initialize`/`server/discover` response. Capabilities are queried via `GetServerCapabilities()`. If the server supports resources or prompts, `ListResources`/`ListPrompts` are called (10s timeout, non-fatal). Instructions are capped at 4KB to prevent SSE payload bloat from malicious servers. All metadata flows through `ServerStatus` → SSE init → dashboard Config tab.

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

**Per-agent auth method enforcement** (`AgentConfig.AuthMethod`): Each agent can be set to `"token"` or `"jwt"`. Enforced in `makeToolHandler` — if an agent requires JWT but authenticates via session/clientInfo (or vice versa), the tool call is blocked with "agent requires {method} authentication". Switching to JWT clears the token hash.

**Test Authorization Server** (`test/auth-server/server.js`): Generates RSA-2048 key pair on startup, serves JWKS at `/.well-known/jwks.json`, mints JWTs via `GET/POST /token`. Keys are ephemeral — restart invalidates all tokens.

## Resilience (internal/upstream/)

- **Auto-reconnect** — detects 12 session error patterns, singleflight per server, retries call once on fresh session
- **Circuit breaker** — per-server, CLOSED→OPEN after 3 failures, HALF_OPEN probe after 30s
- **Health check** — background ping every 30s in parallel, triggers reconnect on circuit open
- **Idle cleanup** — sessions idle >5min closed, lazy reconnect on next call
- **Auth resilience** — OAuth token refresh on 401, mTLS cert reload on TLS error
- **Graceful shutdown** — 10s drain timeout for in-flight calls
- **Concurrency limits** — max 3 concurrent reconnects globally, jittered

## SSE Transport

- Explicit: `transport: "sse"` in config. Uses `client.NewSSEMCPClient` + `Start()` before `Initialize()`.
- Auto-detect: `transport: "http"` tries streamable HTTP first, falls back to SSE on 4xx at initialization.
- SSE servers always get `ServerEra = "legacy"` regardless of protocol version.
- Era must be set explicitly in both `Pool.Connect()` and `Pool.AddServer()` paths.

## Passthrough Mode Invariant

**Passthrough mode is a transparent proxy.** Request payloads are NEVER mutated, only inspected for governance.

This is a hard rule:
- **Request body:** forwarded exactly as received in its native format (string or array content blocks)
- **Request headers:** gateway-consumed headers are dropped (`X-Recall-Key`, etc.), all business headers forward unchanged
- **Compression:** client's `Accept-Encoding` and upstream's `Content-Encoding` flow through unchanged (no decompression in the middle except for internal event parsing)
- **Governance inspection:** all feature work (audit, PII scanning, rules, budget, model access) is **read-only parsing** — zero mutation of what's forwarded

When adding new features to passthrough handlers:
1. Use `json.RawMessage` to preserve payload format
2. Parse a copy for governance decision-making (never modify original)
3. Forward the original bytes unchanged
4. Emit audit signals and decisions without altering the request

## Compliance & Governance Model

- **Score pillars** — 3 GRC-aligned: Tool Governance (400), Signal Safety (300), Ops Readiness (300) = 1000 max
- **Tool Governance** — % of governed tools weighted by governance classification. Per-agent, per-server.
- **Signal Safety** — Inverse of unacknowledged signal rate (PII, credentials, destructive SQL)
- **Ops Readiness** — 4 infra checks at 75 pts each (baselines, audit persistence, agent scoping, observability)
- **Per-agent compliance** — Same 3 pillars scoped to one agent. Stored in `agent_compliance_scores` table. Computed every 5 min.
- **Recommendation engine** — 7 types: 4 deterministic (`unprotected_critical_tool`, `pii_exposure`, `destructive_sql`, `rate_limit`) + 3 eval-driven (`high_friction_rule`, `unreliable_tool`, `dead_rules`) + optional LLM generator via `Completer` interface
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

| Dimension | JSON field | Values | Heuristic |
|---|---|---|---|
| Risk Tier | `riskTier` | LOW / SENSITIVE / DESTRUCTIVE | Verb analysis |
| Blast Radius | `blastRadius` | LOW / MEDIUM / HIGH / CRITICAL | Scope keywords, operation-aware capping |
| Reversible | `reversible` | boolean | Irreversible patterns → false |
| Data Sensitivity | `dataSensitivity` | MINIMAL / PII / PHI | PII/PHI patterns in name/description/schema |
| Authority | `authorityRequirement` | NONE / CONDITIONAL / ALWAYS | Derived from riskTier + blastRadius + dataSensitivity |

**Authority Requirement Heuristic:** Destructive riskTier or Critical blastRadius → ALWAYS. Sensitive riskTier, High blastRadius, or PHI data → CONDITIONAL. Otherwise → NONE.

**Attribute Overrides:** Users can override any governance dimension via the dashboard. Overrides persist to the `tool_overrides` table and are stored in the `Profiler.overrides` map. After every `ProfileTools` call (server connect/reconnect), stored overrides are automatically re-applied, so they survive re-profiling.

**Backward compatibility:** `RuleConfig.UnmarshalJSON` accepts both old `"classification"` and new `"category"` keys in stored rules JSON.

## Observability & Runtime Evals

Three pillars of observability, each with distinct visual language in the dashboard:

| Pillar | Nature | Timeframe | Visual | Action |
|--------|--------|-----------|--------|--------|
| **Statistical Drift** | "Behavior changed over time" | Hours/days (EWMA) | Trend bars + bands | Observe, alert |
| **Structural Safety** | "This is dangerous RIGHT NOW" | Per-request | Status dots + limits | Block immediately |
| **Governance Evals** | "Are decisions and rules working?" | Rolling 1h/24h/7d | Scorecards + grades | Measure, improve |

**Authoritative plan:** `docs/plan-advanced-observability.md`

### Drift Scoring — Five Dimensions

| Dimension | Level | Algorithm | What it detects |
|---|---|---|---|
| **Tool Distribution** | Agent | Jensen-Shannon Divergence over tool frequency histogram | "Agent shifted from 80% reads to 60% deletes" |
| **Outcome** | Per-tool | Success rate deviation from EWMA baseline | "Agent's success rate on execute_sql dropped from 95% to 60%" |
| **Volume** | Per-tool | Call rate deviation from EWMA mean, normalized to [0,1] | "Agent is calling execute_sql 4x more than usual" |
| **Sequence** | Agent | Markov transition matrix: P(prevTool → currentTool), JSD over flattened joint distribution | "Agent changed its tool calling order" |
| **Risk Distribution** | Agent | JSD over {LOW, SENSITIVE, DESTRUCTIVE} risk tier histogram | "Agent shifted from reads to destructive operations" |

**Aggregation:** Per-tool scores averaged within dimension (smooths noise), then max across dimensions (preserves signal). Bands: NOMINAL (<0.25), ELEVATED (0.25-0.50), HIGH (0.50-0.75), CRITICAL (>=0.75).

**Cold-start:** BUILDING (<30 obs, no score), SHADOW (30-100, score computed but not in compliance), ACTIVE (>100, full scoring).

### Structural Safety Rails

Real-time structural limits in `internal/detect/safety.go`. All observe-only by default. Block mode configurable per-agent via `MonitoringConfig`.

| Rail | Mechanism | Default |
|------|-----------|---------|
| **Loop detection** | Circular pattern detector (A→B→A within window) | 60s window, observe |
| **Repetition guard** | SHA-256 hash of tool+args, counts in sliding window | 5 repeats/30s, observe |
| **Agentic depth** | Per-minute tool call counter | 20/min, observe |
| **Fan-out rate** | Per-second call counter with soft/hard limits | soft 10/s, hard 25/s, observe |

**Security:** Agent state map capped at 10,000 with LRU eviction. Safety checks run BEFORE rule engine in hot path.

### Governance Evals

| Eval | What it measures | Endpoint |
|------|-----------------|----------|
| **E1: Decision Quality** | ALLOW/BLOCK accuracy, FP/FN rates, friction score | `/agents/{id}/decision-quality` |
| **E2: Agent Capability** | Success rates by tool category + risk level | `/agents/{id}/capability` |
| **E3: Tool Reliability** | Cross-agent failure rates — verdict: healthy/tool_issue/agent_issue | `/tool-reliability/{server}` |
| **E4: Policy Effectiveness** | Rule hit rates, dead rules, friction, governance ROI | `/stats/rules?from=7d` |
| **E5: Comparative Ranking** | Multi-dimensional ranking (governance 40%, capability 30%, stability 30%) | `/agents/rankings` |

## Storage Architecture

**DB-only architecture:** The database is the single source of truth for servers, agents, rules, and all runtime state. `config.yaml` is infrastructure-only. First-run seeds DB from YAML, then YAML is ignored.

### Three Deployment Modes

| Mode | Config | Store | Redis |
|---|---|---|---|
| **Standalone (SQLite)** | no `postgres`, no `redis` | local `~/.recall-mcp-gateway/gateway.db` | none |
| **Single-pod (PostgreSQL)** | `postgres.url` set, no `redis` | PostgreSQL | none |
| **Multi-pod** | `postgres.url` + `redis.url` | PostgreSQL (shared) | rate limit + SSE only |

### Database Tables (31 tables, identical schema on both backends)

`servers`, `agents`, `rules`, `audit`, `compliance_scores`, `approvals`, `revocations`, `jti_cache`, `reviews`, `baselines`, `server_health`, `oauth_tokens`, `schema_version`, `providers`, `model_pricing`, `model_usage`, `model_aliases`, `model_config`, `provider_credentials`, `agent_compliance_scores`, `tool_overrides`, `tool_acknowledgments`

### SQL Dialect

Both SQLite and PostgreSQL supported via `database/sql` with driver detection at runtime (`store.IsPostgres(db)`). DML divergence handled by `store.ExecDialect()`, `store.ExecDialectTx()`, `store.RebindQuery()`.

### Multi-Pod Sync

PG `LISTEN/NOTIFY` (channel: `config_changed`). Redis limited to rate limiting (sorted sets) and SSE relay (pub/sub).

### Restart Resilience

All runtime state survives restart via DB. **Not persisted (by design):** upstream TCP connections, circuit breaker state, dashboard sessions, rate limiter counters, SSE subscriptions, MCP→LLM session store.

## Model Proxy Architecture (internal/models/)

OpenAI-compatible LLM proxy at `POST /v1/chat/completions` + Anthropic passthrough at `POST /v1/messages`.

**Provider adapters:** OpenAI (passthrough), Anthropic (OpenAI→Messages API translation), Ollama (OpenAI-compat). Each implements `Adapter` interface with `Complete()` and `StreamComplete()`.

**Token normalization contract:** The `Usage` struct has a canonical semantic: `PromptTokens` ALWAYS means "new, non-cached input tokens" (billable at input rate), `CachedTokens` ALWAYS means "cached tokens" (billable at reduced cache rate). Providers report tokens differently — normalization happens at the adapter boundary via `Usage.NormalizeForCost()`:

| Provider | Raw `prompt_tokens` means | Raw `cached_tokens` source | Normalization |
|---|---|---|---|
| Anthropic | Non-cached input only | `cache_read_input_tokens` (separate) | No-op — already correct |
| OpenAI | Total (includes cached) | `prompt_tokens_details.cached_tokens` (nested) | Subtract: `PromptTokens -= CachedTokens` |
| Ollama | Total (no caching) | N/A | No-op |

**Cost formula (single, provider-agnostic):** `cost = PromptTokens × inputRate + CachedTokens × cachedRate + CompletionTokens × outputRate`. No conditional logic — normalization ensures each bucket is clean.

**Resolution flow:** Alias → explicit prefix → strategy-based scan → inference fallback. Agent access filter applied at every step.

**Key features:** Model mappings (Azure deployment names), request overrides, credential pool (weighted round-robin), provider circuit breakers, budget enforcement, model baselines, cost-aware selection, fallback chains.

**Recommend LLM:** Uses `Completer` interface (decoupled from models/). Adapter wired in `main.go` via `buildLLMCompleter()`.

**Usage statistics extensions:**
- `UsageSummary` includes `TotalCachedTokens`, `TotalErrors`, `AvgLatencyMs`, `ByStatus` (success/error/blocked/rate_limited breakdown)
- `AgentUsageSummary` and `ModelUsageSummary` include `CachedTokens` and `Errors` per entity
- `ModelUsageTrend` accepts optional `provider` filter for per-provider daily trends
- `ModelUsageErrorBreakdown(provider, from)` categorizes model errors by parsing `model_usage.error_message` patterns (timeout, auth_error, rate_limited, circuit_open, network, provider_error). Served via `GET /admin/v1/models/usage/errors`.

## Dual-Table Model Call Architecture

Model calls write to **two tables with distinct purposes**. Both MUST be populated for every model call, regardless of provider or billing mode.

| Dimension | `audit` table (46 fields) | `model_usage` table (15 fields) |
|---|---|---|
| **Purpose** | Governance trail — who called what, was it blocked, what signals fired, tamper-proof hash chain | Metering ledger — how much was consumed, what did it cost |
| **Unique data** | Decision/rule matching, PII signals, delegation chain, framework metadata, hash chain, prompt/response previews, session grouping | `requested_model` (pre-mapping), `streaming` flag, `status` (success/error/blocked/rate_limited) |
| **Retention** | Immutable, hash-chained, compliance-auditable | Transactional, purgeable, aggregatable |
| **Query pattern** | Search by agent/tool/decision/signal, dashboard SSE feed | SUM/AVG/GROUP BY for cost, tokens, latency, budget enforcement |
| **Written by** | `auditor.Log(entry)` via `OnModelCall` callback | `UsageStore.RecordModelUsage(record)` directly in handler |

**Design rules:**
1. **Every model handler** (OpenAI `ChatCompletionsHandler`, Anthropic `AnthropicPassthroughHandler`) MUST call both `emitEvent` → audit AND `RecordModelUsage` → model_usage.
2. **Budget enforcement** queries `model_usage` synchronously during requests. If a handler skips `RecordModelUsage`, budget limits won't accumulate and agents can exceed spend caps.
3. **`model_usage` is the single source of truth** for usage summaries, trends, error breakdowns, and budget spend. Provider ops endpoints query ONLY `model_usage` — no audit fallback. If data is missing from `model_usage`, the fix is to ensure the handler writes there, not to query audit as a workaround.
4. **Never merge the tables.** They serve different retention, query, and compliance needs.
5. **`billing_mode` column** on `model_usage` enables filtering by `api-key` (operator pays) vs `subscription-passthrough` (client subscription covers cost). Dashboard provides All / API Key / Passthrough toggle.
6. **Token data in audit is a denormalized copy** (`input_tokens`, `output_tokens`, `cached_tokens`, `cost` — 32 bytes/row). Kept for display performance: the audit feed, history table, SSE broadcast, search, and export all read from audit directly without joining `model_usage`. Cost: ~1MB/month per 1K daily calls. Alternative (JOIN on `request_id`) would require a new index + touching 6+ read paths + adding latency to real-time SSE. `model_usage` remains the authoritative metering source for budget, summaries, and trends.

## Audit Display & Governance Signals

**Signal scoping rule:** PII scanner scans ONLY the last user message, not all messages. Eliminates signal duplication from prior turns.

**Two audit dimensions (separated):**
- `Entry.Provider` — which LLM API was called (openai, anthropic, ollama). Set by model proxy resolution.
- `Entry.FrameworkType` — which agent client made the call (claude-code, n8n, langchain, unknown). NOT provider.

**Framework metadata on every audit entry:**
- `contextId` — hash of system prompt + last user message (groups calls by conversation turn)
- `retrySequence` — 0 for first call, 1+ for retries within same turn
- `isSystemCall` — true when no user messages in request
- `frameworkType` — agent client identity (NOT provider)
- `promptPreview` / `responsePreview` — first 200 chars, redacted by backend. `promptPreview` skips synthetic Claude Code injections (`<system-reminder>`, `<local-command>`, `<command-name>`, `<task-notification>`) to surface the actual user input.
- `sessionId` — layered identity for feed grouping: (1) `X-Claude-Code-Session-Id` header value if present, (2) JWT `sub` claim as `user:{sub}` for JWT-authenticated agents, (3) `agent:{agentId}` as final fallback. Stored on audit entries and used by the dashboard to group calls by session.

**Context extraction:** `internal/audit/framework/` leaf package (zero internal deps) provides `ParseAnthropicContext()` and `ParseOpenAIContext()`. Used by models/ handlers to avoid import cycle with audit/.

**Audit statistics extensions:**
- `TopToolStat` includes `Errors` count — per-tool error rate available in `/audit/stats` response
- `TopSignalToolStat` — tracks which tools generate the most governance signals (tool, server, category, count). Populated by LIKE-based SQL grouping on the `signals` JSON column (SQLite) or in-memory iteration (Logger).
- `ErrorCategories(server, from)` — interface method on `AuditStore`. Returns error counts grouped by `error_category` column: timeout, auth_error, circuit_open, network, session_error, application_error. Served via `GET /admin/v1/audit/stats/errors`.

## Rate Limiting

Format: `N/period` where period is `s`, `m`, or `h`. Key: `agentID:toolName`. Both `2/m` and `2/1m` work.

## Model Proxy Retry/Fallback (internal/models/retry.go)

**Failure Classification** — 5-class taxonomy drives distinct retry strategies:
- **Transient** (5xx, network, DNS, timeout): same-key retry with exponential backoff (`min(initial×2^attempt, max) × jitter`)
- **RateLimited** (429): rotate to next credential, then backoff
- **PermanentKey** (401, 403, 402, 404, `insufficient_quota`): mark key dead for this request, try next key or fallback provider
- **PermanentRequest** (400, 413, 422): fail immediately, no retry, no fallback
- **ContentFiltered** (400 with `content_filter`/`content_policy`): fail immediately

**Retry loop:** Inner retry loop per provider (up to `MaxRetries` attempts with backoff), then outer fallback to next provider in chain. `requestDeadKeys` tracks keys marked dead within a single request — prevents retrying known-bad credentials.

**Config:** `RetryConfig{MaxRetries: 2, Backoff: {InitialMs: 500, MaxMs: 5000, JitterMin: 0.8, JitterMax: 1.2}}`

**Response headers:** `X-Recall-Retry-Count`, `X-Recall-Fallback-Provider`

## Session Affinity (internal/models/affinity.go)

**Purpose:** Multi-turn conversations stick to the same provider and credential for prompt cache reuse.

**Mechanism:** `AffinityStore` maps `sessionID:model` → `{Provider, CredentialID, BoundAt, LastUsed}`. In-memory with TTL (default 1h), cleanup goroutine every 60s.

**Integration:** After `ResolveChain()` builds the provider chain, `ReorderChainByAffinity()` moves the bound provider to front (if present in chain). Binding written only on successful response. Invalidated when bound provider leaves chain (circuit open, removed).

**Session ID resolution:** `X-Session-Id` → `X-Claude-Code-Session-Id` → empty (no affinity). Max 255 chars.

**Key rule:** Affinity is a preference, not an override. Circuit breaker wins over affinity.

**Response headers:** `X-Recall-Session-Affinity` (hit/miss/new), `X-Recall-Session-Provider`

## Admin MCP Tools (internal/admin/mcp_tools.go)

18 read-only tools at `/admin/mcp` expose gateway admin API as MCP protocol. Enables Claude Code to manage the gateway via tool calls.

Auth: `X-Recall-Key` header (same as admin endpoints). `AdminMCPDeps` struct provides data source functions — decoupled from HTTP handlers (Dependency Inversion).

Tools: `get_gateway_status`, `list_agents`, `get_agent`, `get_agent_rankings`, `list_rules`, `get_rule_stats`, `search_audit`, `get_audit_stats`, `list_providers`, `get_usage_summary`, `get_usage_trend`, `get_budget_status`, `list_aliases`, `list_baselines`, `get_agent_baseline`, `list_alerts`, `list_approvals`, `list_recommendations`.

## Identity & Auth (Phase 1 — internal/auth/)

**Users:** `users` table (id, email, name, role_id, status, sso_subject, sso_issuer, last_login, timestamps). `UserStore` provides CRUD + `UpsertBySSO` for OIDC callback flow.

**Sessions:** `sessions` table replacing in-memory session map. DB-backed, survives restarts. 256-bit `crypto/rand` tokens, 64-char hex. HttpOnly + Secure + SameSite=Strict cookies. Background cleanup every 5 min.

**Roles:** `roles` table with permissions as JSON array. 3 built-in roles seeded on startup:
- Admin: 25 permissions (all)
- Operator: 16 permissions (manage agents/servers/rules, view everything)
- Viewer: 6 permissions (read-only)
Custom roles supported. Built-in roles cannot be deleted.

**RBAC:** `RBACEnforcer.RequirePermission(perm, handler)` middleware. Admin key bypass via `crypto/subtle.ConstantTimeCompare`. No-auth passthrough when no admin key configured (backward compat).

**OIDC:** Generic provider with auto-discovery from `{issuer}/.well-known/openid-configuration`. Authorization code + PKCE S256 flow. Server-side verifier storage (10-min TTL). Claim extraction from id_token (sub, email, name, groups).

**Claim Mapping:** `ClaimMapper` resolves SSO claims → Recall roles. First-match-wins with wildcard suffix (`gateway-*`). Configurable claim name and default role.

**License:** RSA-signed JWT, local validation only (no phone-home). Features array + limits (max_agents, max_teams, max_users). 30-day grace after expiry. `LicenseRequiredHandler` returns HTTP 402 for gated features.

**Config:** `auth.oidc` (issuer, client_id, client_secret, redirect_uri, scopes), `auth.basic` (fallback), `auth.claim_mapping` (role_claim, rules), `license_file`.

## Tool Registration (Infinite Loop Prevention)

- `RefreshTools()` debounced (500ms), change guard skips if unchanged
- `registerTools()` uses batch `AddTools()` for single notification
- `rebuildRegistry()` hash guard skips `onRegistryRebuilt` if tool names unchanged
- Track `registeredTools` slice to delete ALL old names on refresh

## Teams & Org Model (Phase 2 — internal/auth/)

**Teams:** `teams` table (id, name, description, profile_id, timestamps). `TeamStore` provides CRUD + membership. Agent-to-team via `agents.org_id` column (repurposed, JSON alias `teamId`). Default team created on first startup with all unassigned agents.

**Team Members:** `team_members` table (team_id, user_id, added_at). Many-to-many. User sees data from all their teams.

**Data Scoping:** `TeamIDs []string` on `SearchFilter`, `StatsFilter`, `FrameworkFilter`. `nil` = admin (no filter), `[]string{}` = sees nothing. `WithTeamScope` middleware resolves user → team membership. Query builders add `AND org_id IN (?,?)`.

**Team Budgets:** `team_budgets` table (team_id PK, daily/weekly/monthly limits, reset_mode, action). Cascading enforcement: request blocked if EITHER agent OR team budget exceeded. `BudgetChecker` caches team spend keyed as `"team:{id}"` with 60s TTL. `PeriodStart()` computes rolling or calendar-aligned windows.

**Audit Export:** `ExportHandler` streams JSON or JSONL with date range and team filters. Entries include `hash` + `prevHash` for independent chain verification. Content-Disposition attachment header for download.

**Webhook Delivery:** `WebhookSubscriber` subscribes to `AuditStore`, batches entries (configurable size + flush interval), POSTs to configured URL with retry (exponential backoff), dead-letter logging. HMAC-SHA256 signature via `X-Recall-Signature` header.

## Governance Profiles & OPA (Phase 3 — internal/governance/opa/)

**OPA Evaluator:** Embedded OPA via `github.com/open-policy-agent/opa/v1/rego`. `PreparedEvalQuery` for sub-ms evaluation. 100ms hard timeout with fail-open + `opa_timeout` audit flag. Atomic hot-reload via `CompilePolicy()`.

**Three-Layer Evaluation:**
1. **L0 Safety Rails** — structural hard-blocks (loops, depth, fan-out). No override.
2. **L1 Rule Engine** — first-match-wins, glob patterns, rate limiting. Fast.
3. **L2 OPA Governance** — attribute-based admissibility. Enterprise only.

L1 `block`/`rate_limited` short-circuits (no L2). L1 `allow`/`require_approval` → L2 evaluates. `MergeDecisions` picks most-restrictive: `BLOCK(4) > PENDING_APPROVAL(3) > DEFER(2) > EXECUTE(1)`. No profile assigned → L2 skipped entirely (zero overhead for OSS).

**Governance Profiles:** `governance_profiles` table. Links compliance posture + governance modes + agent defaults + trust progression config + one policy. Assigned to team via `teams.profile_id`. Resolution: agent → team → profile → policy → compiled evaluator.

**Policies:** `policies` table. Versioned (append-only, highest = active). Rego source stored + compiled hash. Per-policy namespace: `package recall.governance.{policyID}`.

**Rego Codegen:** `GenerateRego()` converts condition model (`policies.Condition` — attribute, operator, value) to Rego source. Operators use visual conditions; backend generates + compiles + stores. `escapeRego()` prevents injection (strips newlines, `#`). 256KB source limit. `ValidateRego()` checks compilation before persist.

**8 Pre-Built Situations:** Kill Switch (safety), Destructive Tool Guard (safety), PII Tool Oversight (safety), Trust Ladder (admissibility), Compliance Degradation (admissibility), Business Hours Only (control), Velocity Guardrail (control), Progressive Autonomy (admissibility).

## Velocity Tracking (Phase 3 — internal/governance/velocity/)

**Sliding Window Counters:** In-memory `SlidingWindow` per (config, agent). COUNT or SUM aggregation. Match criteria filter by tool name, server, risk tier. Warn/limit thresholds feed `velocity:{name}:warn_exceeded` and `velocity:{name}:limit_exceeded` into OPA input.

**Config:** `velocity_configs` table (team_id, name, aggregation, match_criteria JSON, window_seconds, warn_threshold, limit_threshold). Loaded at startup.

## Schedule Governance (Phase 3 — internal/governance/schedule/)

**Temporal Windows:** Simplified cron format (`HH-HH DOW`, e.g., "09-17 1-5" = Mon-Fri 9am-5pm). Timezone support. INSIDE/OUTSIDE semantics. Feeds `schedule:{name}:active` boolean into OPA input.

## Custom Attribute Extraction (Phase 3 — internal/governance/attributes/)

**Tool Arg Extraction:** `attribute_mappings` table maps tool call arguments to governance attributes. Dot-notation JSONPath (`payload.transaction.amount`). Type coercion (number/string/boolean) prevents policy bypass via type confusion. Feeds `custom:{name}` into OPA input.

## Trust Level Computation (Phase 3 — internal/governance/)

**Effective Trust:** `ComputeEffectiveTrust()` = max(admin floor, computed). Admin floor in `agents.trust_level_floor`. Computed from compliance band + drift band + agent age + success rate. Auto-promote (7 days HEALTHY → MEDIUM, 30 days + 95% success → HIGH). Auto-demote (CRITICAL compliance → LOW). Configurable per profile via `TrustProgressionConfig`.
