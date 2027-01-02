# Gateway Usage Spec

API endpoints, configuration, dashboard components, and deployment for the recall-mcp-gateway.

For project structure, build commands, and coding standards, see `CLAUDE.md`.
For internal architecture and algorithms, see `docs/gateway-design-spec.md`.

---

## Claude Code LLM Gateway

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

**Agent auto-registration:** Agents are auto-registered on first `/v1/messages` call (same as MCP path), controlled by `auto_registration` setting. `OnAgentSeen` callback fires before budget check and model access check.

**Model access enforcement:** `HasModelAccess(provider, model)` check applies to both billing modes. `OnDeniedModelAction: "use-default"` triggers model downgrade with beta header stripping.

**Transparent compression passthrough:** Gateway uses `Transport.DisableCompression: true` to preserve raw bytes, forwarding client's `Accept-Encoding` and Anthropic's `Content-Encoding` unchanged. No intermediate decompression/recompression.

**Gateway agent settings (Settings page):**
- `auto_registration` (true/false, default: true) — whether agents auto-register on first contact
- `default_model_access` (unrestricted/restricted, default: unrestricted) — model access for auto-registered agents

Stored in `model_config` table (key-value). Runtime-changeable via `PUT /admin/v1/models/config`.

## Server Management API

- `POST /admin/v1/servers/add` — add upstream server
- `DELETE /admin/v1/servers/remove/{name}` — remove server
- `GET /admin/v1/servers/config/{name}` — get server config (secrets redacted, CA cert unredacted)
- `PUT /admin/v1/servers/update/{name}` — update server config (merge semantics)
- `GET /admin/v1/servers/schema-changes/{name}` — tool schema change history
- `GET /admin/v1/servers/correlations/{name}` — cross-agent correlation
- `GET /admin/v1/servers/resources/{name}` — discovered MCP resources (from ListResources at connect time)
- `GET /admin/v1/servers/prompts/{name}` — discovered MCP prompt templates (from ListPrompts at connect time)

**Server config fields:** `name` (required), `description` (optional), `url`, `transport` (http/sse/stdio), `command`+`args`+`env` (stdio), `auth`, `serverType`, `toolAnnotations`. All string fields support `${ENV_VAR}` expansion (resolved at connection time, templates preserved in DB/API).

**`serverType` / `server_type`:** Displayed as **"Baseline Profile"** in the dashboard Server Config tab. Pre-seeds the anomaly detection baselines with expected behavior patterns for that server category, improving drift signal quality from the first call.

**Server headers** (3 layers, all sent on every request):
- `headers: {...}` (top-level, non-auth) — metadata like `X-Tenant-Id`. NOT redacted. Only active as metadata when `auth` block is present (otherwise treated as legacy auth headers).
- `auth.additionalHeaders: {...}` — extra secret headers alongside any auth type. Redacted to `"****"` in GET responses.
- Auth-specific headers (Bearer, OAuth, etc.) — handled by the auth provider.
Layer 1 (metadata) → Layer 2 (extra secrets) → Layer 3 (auth-specific, wins on conflict).

**Server TLS config** (on `auth` object, works with all auth types):
- `insecureSkipVerify: true` — skip TLS certificate verification (dev/staging only)
- `caCert: "..."` — CA certificate for private PKI (inline PEM, file path, or `${ENV_VAR}`)
- Skip-verify takes precedence over CA cert when both are set
- `mergeAuth` uses unconditional assignment for `caCert` — sending empty string clears it

## Model Proxy API

- `POST /v1/chat/completions` — OpenAI-compatible LLM proxy (streaming + non-streaming)
- `GET /v1/models` — model list (aliases + provider models, filtered by agent access)
- `GET/POST/PUT/DELETE /admin/v1/providers` — provider CRUD
- `GET/POST /admin/v1/models/aliases`, `PUT/DELETE /admin/v1/models/aliases/{name}` — alias CRUD
- `GET/PUT /admin/v1/models/pricing` — price table management
- `GET /admin/v1/models/usage` — per-call usage records (filterable)
- `GET /admin/v1/models/usage/summary?provider=X` — aggregated stats with cached tokens, errors, latency, status breakdown
- `GET /admin/v1/models/usage/trend?period=7d&provider=X` — daily cost/token totals (optional provider filter)
- `GET /admin/v1/models/usage/errors?provider=X&from=T` — model error counts by category (timeout, auth, rate_limited, circuit, network, provider_error)
- `GET/PUT /admin/v1/models/config` — global model settings
- `GET /admin/v1/models/budget/status?agent=X` — budget spend vs limits
- `GET /admin/v1/models/routing` — agent→model default mapping
- `PUT /admin/v1/models/routing/bulk` — bulk assign default model
- `POST /admin/v1/providers/{name}/discover` — probe provider for available models
- `GET/POST/DELETE /admin/v1/providers/credentials/{name}[/{credID}]` — credential pool

## Audit API

- `GET /admin/v1/audit/entries` — consolidated audit with framework/provider/callType/signal/agent/tool filtering, cursor pagination
- `GET /admin/v1/audit/stats?from=T&to=T&agent=X&server=X&tool=X` — aggregated stats including topTools (with errors), topAgents, topSignalTools, hourlyActivity, uniqueTools/uniqueAgents counts. Supports `tool` param to scope to a single tool.
- `GET /admin/v1/audit/stats/errors?server=X&from=T` — error counts grouped by category (timeout, auth_error, circuit_open, network, session_error, application_error)
- `GET /admin/v1/audit/verify` — hash chain integrity check

## Alerts API

- `GET /admin/v1/status` — gateway status including `alerts` array (active alerts from in-memory buffer)
- `GET /admin/v1/alerts/recent` — fetch recent alerts (in-memory ring buffer, capped at 50)
  - Optional query param: `?agent=X` — filter alerts for specific agent
  - Returns: `{"alerts": [...]}`
- `POST /admin/v1/alerts/{id}/dismiss` — dismiss an alert by ID, removes from active buffer
  - **Request:** `POST /admin/v1/alerts/alert-3f1a9b2c7e4d05f8/dismiss`
  - **Response:** `{"status": "dismissed"}` on success (200 OK)
  - **Error:** `{"error": "alert not found"}` if ID not found or already dismissed (404 Not Found)
  - **Note:** Dismissed alerts persist for the lifetime of the gateway process and do not reappear on page refresh or polling cycle. Alerts are lost on gateway restart (in-memory only, no persistent storage).

## CI/CD

GitHub Actions workflows in `.github/workflows/`:
- **ci.yml** — runs on push and PR: build, test, vet
- **release.yml** — release workflow: cross-compile, package, Docker image (with `latest` tag for prerelease), Helm chart

## Docker

- Image includes Node.js + Python for stdio MCP servers
- Zero-config mode sets default dashboard auth (admin/admin) with WARN log
- `--reset` flag deletes gateway DB and exits
- Mount volume for persistent state: `-v gateway-data:/data`

---

## React Dashboard (web/)

Sidebar-based layout with 8 pages, shadcn/ui component library.

**Stack:** Vite 6 + React 19 + TypeScript 5 + Tailwind 4 + Zustand 5 + shadcn/ui + Radix UI + Lucide icons

**Architecture:**
```
web/src/
  components/
    layout/     Layout.tsx (sidebar + content), Sidebar.tsx (collapsible nav)
    ui/         shadcn components: Button, Badge, Card, Input, Label, Dialog, Tooltip, etc.
    ActivityPage.tsx, InsightsPage.tsx, ServersList.tsx, AgentsList.tsx,
    AgentOpsCards.tsx, ServerOpsCards.tsx, RulesEditor.tsx, ModelsPage.tsx, SettingsTab.tsx, DocsTab.tsx
  hooks/        use-sse.ts (EventSource + auto-reconnect), use-theme.ts (dark/light)
  stores/       gateway-store.ts (SSE init config), feed-store.ts (live entries), stats-store.ts
  lib/          types.ts, api.ts (typed fetch wrappers), utils.ts (cn() helper), audit-grouping.ts
```

**Navigation:** Sidebar with 3 sections: OBSERVE (Activity, Insights), GOVERN (Servers, Models, Agents, Rules), CONFIGURE (Settings, Docs)

**Routing:** Hash-based (`#activity`, `#servers`, etc.) via Layout.tsx page state — no React Router.

**Data flow:** `useSSE()` → EventSource `/ws/audit` → `init` event hydrates stores → `entry` events inserted in timestamp-sorted order (newest first, cap 500) to handle out-of-order SSE delivery. Stats refreshed from `/admin/v1/audit/stats?from=24h` every 60s.

**Serving:** Vite builds to `internal/dashboard/static/`. `//go:embed all:static` picks it up automatically.

**Dev workflow:** Terminal 1: `make run`, Terminal 2: `make web-dev` (Vite on :5173 proxies API to :8090).

### Design System

- **Tailwind-first:** All structural layout uses Tailwind classes. These reference `--c-*` raw HSL triplet vars.
- **Inline styles only for dynamic colors:** `color-mix()`, conditional `var(--red/green/amber)`, `rgba()` badge backgrounds. Never use inline styles for layout, spacing, or typography.
- **Cards:** `border border-border` (no shadows). Shadows only on floating elements.
- **Buttons:** Always shadcn `Button` with appropriate variant. Never hand-style buttons.
- **Inputs/Selects:** shadcn `Input` and `Select` components. No native elements (except checkboxes).
- **Page layout pattern:** Padded PageHeader on top → `border-t` separator → edge-to-edge content below.
- **Master-detail pages** (Servers, Agents): `bg-card border-t border-border` full-bleed.
- **Sidebar:** 13rem width, `border-b` header separator, bg-only active state, `scrollbar-gutter: stable`.
- Font: Inter body, JetBrains Mono for code/numbers (`font-mono` class, not inline `fontFamily`)
- Decision colors: `--c-decision-allow`, `--c-decision-block`, `--c-decision-defer`, `--c-decision-rate-limited`
- Light + dark themes via `data-theme` attribute

**CSS scoping rule:** Never use `div[style]` selectors in `<style>` tags — they leak globally. Use `.docs-content` or component-specific class selectors.

### Standardized UI Primitives

**SubTab** (`web/src/components/ui/sub-tab.tsx`): Underline-style tab buttons. `SubTabBar` for containers, `SubTab` for individual tabs, `DetailTabBar` variant for master-detail panels.

**DataTable** (`web/src/components/ui/data-table.tsx`): Flat table primitives — `TableHeader`, `TableRow`, `TableAction`, `CellPrimary`, `CellSecondary`. Grid-based with `template` prop.

**StatsStrip** (page-level): Rendered by `Layout.tsx` via `usePageStats` hook. All pages use `variant: 'detailed'`. Never render inline stats inside a page.

**SectionHeader** (`web/src/components/ui/section-header.tsx`): Title + description for detail panels. Default `border-b border-border pb-2`. Always use this — never use `text-[10px] uppercase tracking-wider`.

### Content Area Layout Patterns

**Section headers:** `text-sm font-semibold text-foreground` (use `SectionHeader` component). Description line under each.

**Row separators:** `divide-y divide-border/50`. No bordered section wrappers in detail panels.

**Section content:** Flush-left with title. `py-2` rows. `divide-y divide-border/50` for structure.

**Section spacing:** `space-y-7` within column, `gap-8` between columns, `mb-7` between full-width sections.

**Two-column vs single-column:** Based on content growth. Fixed config in one column, growing lists in the other.

**Sheet pattern:** Server Access, Model Access, Provider Allowed Models use slide-in Sheets for editing.

### Key Component Catalog

- **ConfirmModal** — shadcn Dialog for destructive confirmations. Never use native `confirm()`.
- **PageHeader** — shared page header with title, icon, action slot.
- **SectionCard** — bordered card with optional title/icon/accent bar.
- **AgentOpsCards** — 5 grouped sections: Behavioral Intelligence, Evals, Governance, Activity, Trends.
- **ServerOpsCards** — health strip, risk profile, tool reliability, call activity, schema changes.
- **ModelsPage** — 3 top-level tabs (Providers/Aliases/Pricing), master-detail providers.

### Server Detail Panel Layout

**Server Config tab** uses a 2-row mixed layout:
- **Row 1 (2-column):** Admin Config (name, description, Baseline Profile/serverType, transport, URL/command) | Connection Details (auth type, TLS settings, headers)
- **Row 2 (2-column):** Server Info | Capabilities

**Server Info section** (right panel row 2): Populated from server-reported MCP `initialize` response — name, version, title, description, website URL, instructions. Shows "Not reported" for absent fields. Read-only; reflects what the upstream server declared at connection time.

**Capabilities section** (right panel row 2): Displays protocol version, tool/resource/prompt counts with "View →" links that open detail Sheets. Flags: logging support, elicitation support, completions support. All sourced from `ServerCapabilities` returned during `initialize`.

**Resources Sheet** (slide-in): Lazy-fetched via `GET /admin/v1/servers/resources/{name}` on first open. Shows resource URI, name, description, MIME type. Empty state if server reported no resources.

**Prompts Sheet** (slide-in): Lazy-fetched via `GET /admin/v1/servers/prompts/{name}` on first open. Shows prompt name, description, argument list. Empty state if server reported no prompt templates.

**Server Operations tab** shows operational insights for the selected server:

- **Health Strip:** Connection status, mean latency with trend arrow (↑↓→ comparing current vs previous 24h), error rate with trend arrow, circuit state, reconnect count, clickable baseline progress toggle
- **Baseline Readiness Detail (expandable):** Per-baseline learning progress with tool name, agent, progress bar (sampleCount/50), READY/learning badge
- **Risk Profile + Governance Coverage (2-column):**
  - Left: Risk Tier, Blast Radius, Data Sensitivity distribution bars + irreversible count
  - Right: Coverage percentage bar, governed/total counts, **ungoverned high-risk tool names** with risk tier + blast radius badges (max 5, "+N more"), **rule effectiveness summary** (active/dead/high-friction counts + governance ROI%)
- **Tool Reliability:** Cross-agent failure rate analysis with verdict badges (tool_issue/agent_issue/healthy)
- **Recommendations (progressive disclosure):** Server-scoped recommendations filtered from `/admin/v1/recommendations` with Apply Rule/Dismiss actions. Only shown when matching recommendations exist.
- **Call Activity (24h):** Total calls + unique tools/agents count header, hourly chart, Decisions bar (Allowed/Blocked), Outcomes bar (Success/Failure/Error), **Error Categories bar** (Timeout/Auth/Circuit/Network/Session/Application — from `/audit/stats/errors`), Signals with **signal hotspots** (top 3 tools by signal count with category badges)
- **Top Callers + Top Tools (left column):** Top 5 agents with error rate, Top 5 tools with error rate. **Connection History (right column):** Last 8 connection events
- **Tool Schema Changes:** ADDED/REMOVED/CHANGED with breaking impact badges
- **Agent Impact Correlation (progressive disclosure):** Cross-agent volume spike → error rate patterns

### SSE Init Message Wiring

`dashboard/handler.go` builds the SSE init message as a manual `map[string]any` — it does NOT auto-serialize `ServerStatus`. When adding new fields to `ServerStatus` in `pool.go`, they must be explicitly added to the `srv` map in `handler.go` near the `auth_type` and `insecure_skip_verify` entries. Otherwise the dashboard will never see the new field.

Fields currently wired into the `srv` map (reference list — update this when adding new ones):
- `name`, `url`, `transport`, `description`, `server_type`
- `auth_type`, `insecure_skip_verify`, `ca_cert`
- `connected`, `tool_count`, `error`, `circuit_state`
- `server_info` (object: `name`, `version`, `title`, `description`, `website`, `instructions`)
- `capabilities` (object: `tools`, `resources`, `prompts`, `logging`, `elicitation`, `completions`, `protocol_version`)

### Model Proxy Dashboard Patterns

- Agent Model Access: Sheet-based editor with provider-grouped checkboxes
- Agent Budget: Bordered card with 2px progress bars, compact edit form
- Alias form: `ProviderModelSelect` — Select dropdown or text input fallback
- Routing tab: Global default model + selection strategy + bulk assign
- Provider Config: Discover Models, Allowed Models tags, API Keys credential list
- Provider Operations: 3-category layout (USAGE / OPERATIONS / GOVERNANCE) with health strip, token breakdown with cache hit rate, 7-day cost trend chart, status/error breakdowns, circuit breaker, top agents/models with error rate + Sheet slide-ins, model rule coverage, recommendations

### Tool Catalog UI

**Tool Catalog Tab** (Server detail panel, third tab): Displays all MCP tools from a server with governance status and risk classification.

**Governance Rule Display Logic:**

When a tool is selected, the detail Sheet shows governance status as follows:

1. **Explicit Rules (tool-specific or wildcard rules with tool !== '*'):**
   - Shows "Matching Rules: N" with count badge
   - Lists user-created rules that apply to this tool
   - Button: "Review Rules →" navigates to `#rules` for editing

2. **Default Rule Only (no explicit rules, only system default):**
   - Shows "No explicit rules govern this tool. Only governed by default rule: ALLOW/BLOCK"
   - Displays the global `defaultAction` setting (`allow` or `block`) from gateway config
   - Color-coded: green for ALLOW, red for BLOCK
   - Button: "Create Rule" navigates to `#rules` to add an explicit rule

**Default Rule Semantics:**

- Backend does NOT return the default rule in the `/admin/v1/rules` endpoint response
- Frontend filters matching rules to exclude wildcard rules (`tool === '*'`)
- When `explicitRules.length === 0`, the tool is explicitly ungoverned — only the default rule applies
- Default rule is a system-wide fallback: if no explicit rule matches, the `defaultAction` determines the outcome
- Note: Default ALLOW is permissive (may not be secure for sensitive tools); default BLOCK requires explicit rules for all tools

**Tool Acknowledgment** (persisted to `tool_acknowledgments` table):

- `POST /admin/v1/tools/acknowledge` — records that a user has reviewed an ungoverned tool
  - Request: `{ tool: string, server: string }`
  - Response: `{ status: "success", tool, server, acknowledged_at }`
- `GET /admin/v1/tools/acknowledge/check?tool=X&server=Y` — checks acknowledgment status
  - Response: `{ acknowledged: true, acknowledged_at }` or `{ acknowledged: false }`
- Button appears only for ungoverned tools (no explicit rules)
- After acknowledgment, button shows "✓ Acknowledged" and remains disabled
- Acknowledgments survive gateway restarts (DB-persisted)

**Tool Attribute Overrides** (persisted to `tool_overrides` table):

The gateway auto-detects 5 governance attributes for each tool. Users can override any of these via the tool detail slide-in. Overrides persist to DB and survive both gateway restarts and server reconnects.

- `POST /admin/v1/tools/override` — saves attribute overrides
  - Request: `{ server, tool, riskTier?, blastRadius?, reversible?, dataSensitivity?, authorityRequirement? }`
  - Validates values: riskTier (LOW/SENSITIVE/DESTRUCTIVE), blastRadius (LOW/MEDIUM/HIGH/CRITICAL), reversible ("true"/"false"), dataSensitivity (MINIMAL/PII/PHI), authorityRequirement (NONE/CONDITIONAL/ALWAYS)
  - Response: `{ status: "success" }`
  - Persists to DB and applies to in-memory profiler
- `GET /admin/v1/tools/override/get?tool=X&server=Y` — loads saved overrides
  - Response: `{ server, tool, riskTier, blastRadius, reversible, dataSensitivity, authorityRequirement, updatedAt }`
- Overrides are re-applied after each `ProfileTools` call (server reconnect), so they survive re-profiling

**Audit Stats Tool Filter:**

- `GET /admin/v1/audit/stats?tool=X&from=T` — supports `tool` query parameter to scope stats to a single tool. Used by the tool detail slide-in to show real Decision History (24h).

**Tool Detail Slide-In Actions:**

- "Create Rule" / "Review Rules →" — closes slide-in, navigates to `#rules`, prefills tool/server in rule form via `createRuleContext` store
- "View Decisions" — closes slide-in, navigates to `#activity-audit` with tool filter
- "Acknowledge Ungoverned Risk" — appears only for ungoverned tools, persists acknowledgment

---

## Phase 0: Model Proxy Enhancements

### Retry/Fallback Response Headers

When the model proxy retries or falls back to another provider, these headers are added to the response:

- `X-Recall-Retry-Count: N` — number of additional attempts (only present when retries occurred)
- `X-Recall-Fallback-Provider: <name>` — provider that served the request when different from primary

### Session Affinity Headers

Session affinity for prompt cache reuse:

- Request: `X-Session-Id: <string>` (max 255 chars) — explicit session ID
- Fallback: `X-Claude-Code-Session-Id` header from Claude Code
- Response: `X-Recall-Session-Affinity: hit|miss|new` — whether affinity binding was used
- Response: `X-Recall-Session-Provider: <name>` — provider that served this request

### Admin MCP Tools

18 read-only tools at `POST /admin/mcp` via MCP JSON-RPC protocol:

- `get_gateway_status`, `list_agents`, `get_agent`, `get_agent_rankings`
- `list_rules`, `get_rule_stats`
- `search_audit`, `get_audit_stats`
- `list_providers`, `get_usage_summary`, `get_usage_trend`, `get_budget_status`, `list_aliases`
- `list_baselines`, `get_agent_baseline`
- `list_alerts`, `list_approvals`, `list_recommendations`

Auth: `X-Recall-Key` header required (same as admin endpoints).

---

## Phase 1: Identity & Auth Endpoints

### Auth Endpoints

- `GET /auth/sso` — initiates OIDC authorization flow (redirects to IdP)
- `GET /auth/callback` — OIDC callback (exchanges code, creates session, redirects to dashboard)
- `POST /auth/logout` — revokes session, clears cookie
- `POST /auth/login` — basic auth login (fallback)

### Auth API

- `GET /admin/v1/auth/me` — returns current user identity + role + permissions array
  - Session cookie auth: returns `{user, role, permissions, auth_method: "session"}`
  - Admin key auth: returns synthetic admin with all permissions
  - No auth: returns 401

### License API

- `GET /admin/v1/license` — returns license status
  - Response: `{valid, tier, features[], limits, expires_at, is_grace, days_remaining, message}`
  - OSS mode: `{valid: false, tier: "oss", message: "No license — running in OSS mode..."}`

### Configuration

```yaml
auth:
  oidc:
    enabled: true
    issuer: "https://your-org.okta.com"
    client_id: "abc123"
    client_secret: "${OIDC_CLIENT_SECRET}"
    redirect_uri: "https://gateway.example.com/auth/callback"
    scopes: ["openid", "email", "profile", "groups"]
    auto_create_users: true
    default_role: "viewer"
  basic:
    enabled: true
    user: "admin"
    pass_hash: "$2a$10$..."
  claim_mapping:
    role_claim: "groups"
    rules:
      - claim_value: "gateway-admins"
        role: "admin"
      - claim_value: "gateway-ops"
        role: "operator"
      - claim_value: "gateway-*"
        role: "viewer"
    default_role: "viewer"
license_file: "/path/to/license.key"
```

## Teams & Org Model (Phase 2)

### Endpoints

- `GET /admin/v1/teams` — list all teams (enriched with member_count, agent_count)
- `POST /admin/v1/teams` — create team (`{name, description}`)
- `GET /admin/v1/teams/{id}` — team detail
- `PUT /admin/v1/teams/{id}` — update team name/description
- `DELETE /admin/v1/teams/{id}` — delete team (fails if agents assigned or last team)
- `GET /admin/v1/teams/{id}/members` — list team members
- `POST /admin/v1/teams/{id}/members` — add member (`{user_id}`)
- `DELETE /admin/v1/teams/{id}/members/{userId}` — remove member
- `GET /admin/v1/teams/{id}/budget` — get team budget
- `PUT /admin/v1/teams/{id}/budget` — set budget (`{daily_usd, weekly_usd, monthly_usd, reset_mode, action}`)
- `DELETE /admin/v1/teams/{id}/budget` — remove team budget
- `PUT /admin/v1/agents/{id}` — now accepts `teamId` (alias for `orgId`, takes precedence)

### Audit Export

- `GET /admin/v1/audit/export?format=jsonl&from=2027-01-01&to=2027-01-31` — stream audit entries
  - Parameters: `format` (json|jsonl), `from`, `to` (required, ISO8601), `agent_id`, `decision`, `tool`, `team_id`, `limit` (max 100000)
  - Response: Content-Disposition attachment, Content-Type application/x-ndjson or application/json
  - Each entry includes `hash` and `prevHash` for independent chain verification

### Webhook Configuration

```yaml
audit:
  webhooks:
    - name: "splunk-siem"
      url: "https://splunk.example.com/services/collector/event"
      format: "jsonl"
      headers:
        Authorization: "Splunk ${SPLUNK_HEC_TOKEN}"
      batch_size: 100
      flush_interval_s: 30
      retry_max: 3
      retry_backoff_ms: 1000
      secret: "${WEBHOOK_HMAC_SECRET}"
```

Deliveries include `X-Recall-Signature: sha256=<hmac>` header when secret configured.

## Governance Profiles & OPA Policies (Phase 3)

### Profile Endpoints

- `GET /admin/v1/profiles` — list governance profiles
- `POST /admin/v1/profiles` — create profile (`{name, description, policy_id, config, status}`)
- `GET /admin/v1/profiles/{id}` — profile detail
- `PUT /admin/v1/profiles/{id}` — update profile (increments version)
- `DELETE /admin/v1/profiles/{id}` — delete (fails if assigned to teams)

### Policy Endpoints

- `GET /admin/v1/policies` — list OPA policies
- `POST /admin/v1/policies` — create policy (validates Rego compilation, 256KB limit)
- `GET /admin/v1/policies/{id}` — policy detail
- `PUT /admin/v1/policies/{id}` — update policy (recompiles, hot-reloads evaluator)
- `POST /admin/v1/policies/{id}/test` — test policy with simulated input
  - Request: `{agent_id, tool_name, server_name, attributes: {...}}`
  - Response: `{decision, reason, matched_rule, pillar, policy_id, policy_version}`

### Pre-Built Situations

- `GET /admin/v1/governance/situations` — list 8 pre-built governance situations
  - Kill Switch, Destructive Tool Guard, PII Tool Oversight, Trust Ladder,
    Compliance Degradation, Business Hours Only, Velocity Guardrail, Progressive Autonomy

### Profile Config JSON Structure

```json
{
  "compliance": {"vaultMode": "required", "promptLoggingAllowed": true, "redactionMode": "observe"},
  "governance_modes": {"admissibilityMode": "on", "authorityMode": "on"},
  "agent_defaults": {"defaultTrustLevel": "LOW", "autoRegisterAgents": true},
  "safety": {"killSwitchEnabled": false},
  "trust_progression": {
    "promote_to_medium": {"min_age_days": 7, "compliance_band": "HEALTHY"},
    "promote_to_high": {"min_age_days": 30, "compliance_band": "HEALTHY", "min_success_rate": 0.95},
    "demote_to_low": {"compliance_bands": ["CRITICAL"]}
  }
}
```
