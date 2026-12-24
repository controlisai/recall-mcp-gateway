# Platform Consolidation Plan — Governance Data Layer (Step 3)

**Status:** Draft — approved sequence  
**Date:** 2026-12-21  
**Depends on:** Step 2 (model proxy) ✅ complete  
**Blocks:** Agent Operations tab enrichment, enterprise features (Step 4)

---

## Context

The Recall platform consists of 5 services (console-api, engine, identity, vault, embedder) + 2 UIs (tenant, platform) + SDK. The strategic decision (2026-12-15) is to consolidate into recall-mcp-gateway as ONE product.

**The MCP pivot:** SDK approach is dead. Governance is delivered at the protocol layer — MCP for tool calls, OpenAI-compat for model calls. The gateway IS the decision engine. No separate engine, no SDK orchestration, no snapshot polling.

---

## Platform Concept → Gateway Mapping

| Platform Concept | Gateway Equivalent | Status |
|---|---|---|
| Product | Gateway instance (1:1) | Implicit — no entity needed in standalone |
| Agent | Connecting client | ✅ Exists |
| Intent | Tool name (auto-discovered) or model name | Partial — no classification dimensions |
| Action (`sdk.action()`) | `tools/call` or `/v1/chat/completions` request | ✅ Exists |
| Policy (attribute-based) | Rules engine | Needs enrichment (Phase 3B) |
| Governance Profile | Configuration group | Doesn't exist yet (Phase 3C) |
| Org | Context selector | Enterprise only |
| Governance Snapshot | Not needed — gateway evaluates locally | N/A |
| Engine `/decide` | `internal/rules` evaluation (inline) | ✅ Exists (simple) |
| Vault tokenize/detokenize | PII detection (exists) → PII redaction (enterprise) | Partial |
| Embedder | Not needed — EWMA baselines sufficient | Dropped |
| Compliance scoring | 3-pillar scorer | ✅ Exists (global, needs per-agent) |
| Drift detection | EWMA baselines | Partial — no deviation scoring |

---

## Service Disposition

| Platform Service | Disposition |
|---|---|
| **recall-engine** | Absorbed. Gateway IS the engine. No snapshot polling needed. |
| **recall-console-api** | Absorbed. Gateway DB + dashboard replaces it. |
| **recall-identity** | Partially. Built-in auth stays. SSO/RBAC → enterprise (Step 4). |
| **recall-vault** | PII detection (OSS, exists). AES tokenization → enterprise (Step 4). |
| **recall-embedder** | Dropped. EWMA baselines sufficient. Semantic cache not needed in MCP model. |
| **recall-sdk-python** | Dead. MCP + OpenAI-compat replaces SDK. |
| **recall-console-tenant** | Absorbed into gateway dashboard. |
| **recall-console-platform** | Enterprise only. Fleet management (Step 4). |

---

## Execution Sequence

```
Step 3A: Governance Observability       ← no restructure needed, ship fast
    ↓
Step 2.5: Package Restructure           ← informed by 3A, prepares for 3B
    ↓
Step 3B: Attribute-Based Policy Engine  ← new code lands in governance/
    ↓
Step 3C: Profiles + Multi-Context       ← clean extension of governance/
    ↓
Step 4: Enterprise Features             ← SSO, RBAC, vault, HA, fleet
```

---

## Phase 3A: Governance Observability

**Goal:** Make the Agent Operations tab competitive with tenant console's Monitoring tab. No new policy model — just richer data from what already flows through the gateway.

**New packages:** Zero — extends `audit/`, `admin/`, `baseline/`, `detect/`.

### 3A.1: Decision Outcome Tracking

After forwarding a tool call upstream, inspect the MCP response. Record outcome in audit:
- `outcome_status`: `SUCCESS` | `FAILURE` | `ERROR` (new audit column)
- `outcome_error`: error message on failure (new audit column)
- For model calls: HTTP status from provider + error body

**Data flow:** `tools/call` → upstream → response → parse `isError` field → update audit row.

**Enables:** Decision outcome rates per agent (Execute/Block success rates), failure correlation.

### 3A.2: Per-Agent Compliance Scoring

Decompose the global 3-pillar scorer into per-agent scores:
- **Tool Governance (400):** % of HIGH/CRITICAL tools THIS agent calls that have rules
- **Signal Safety (300):** Inverse of THIS agent's unacknowledged signal rate
- **Ops Readiness (300):** Per-agent checks (baselines active, auth configured, model budget set)

Store daily in `compliance_scores` with `agent_id` column (currently global only).

**Enables:** Per-agent compliance band (HEALTHY/DEGRADED/AT_RISK/CRITICAL), trend sparklines.

### 3A.3: Tool Classification Dimensions

Extend auto-detection to classify tools on the 5 intent dimensions:
- `riskClassification`: LOW / SENSITIVE / DESTRUCTIVE (detect package already profiles this)
- `blastRadius`: LOW / MEDIUM / HIGH / CRITICAL (infer from tool description + name patterns)
- `reversible`: boolean (detect: write/delete/drop = irreversible)
- `dataSensitivity`: MINIMAL / PII / PHI (detect: PII patterns in args/results)
- `authorityRequirement`: NONE / CONDITIONAL / ALWAYS (from rule actions)

Store on tool metadata in `servers` table (JSON field, per-tool).

**Enables:** Risk profile view per agent, proportional governance recommendations.

### 3A.4: Governance Coverage Metrics

Per-agent metrics computed from `rules` + `audit` tables:
- `governed_tools`: count of tools the agent has called that have rules
- `ungoverned_tools`: count of tools called with no rules
- `coverage_pct`: governed / (governed + ungoverned)
- `risk_ungoverned`: ungoverned tools that are HIGH/CRITICAL risk

**Enables:** Governance coverage % in Ops tab, "ungoverned high-risk tools" alert.

### 3A.5: Drift Scoring

Extend EWMA baselines into deviation scoring:
- Per (agent, tool): compute deviation = |current - baseline| / stddev
- Deviation > 3.0 = anomaly alert
- Composite drift score per agent (weighted average across tools)
- Store daily drift score in new `drift_scores` table or extend `compliance_scores`

**Enables:** Drift score in Ops tab, anomaly timeline, behavioral deviation warnings.

### 3A API Surface (new/extended endpoints)

| Endpoint | Type | Returns |
|---|---|---|
| `GET /admin/v1/agents/{id}/compliance` | New | Per-agent score + band + trend |
| `GET /admin/v1/agents/{id}/outcomes` | New | Decision outcome stats (success/failure rates) |
| `GET /admin/v1/agents/{id}/coverage` | New | Governance coverage % + ungoverned tools |
| `GET /admin/v1/agents/{id}/drift` | New | Drift score + per-tool deviations |
| `GET /admin/v1/agents/{id}/risk-profile` | New | Tool classification breakdown |
| `GET /admin/v1/audit/stats` | Extended | Add `outcome_status` breakdown |

### 3A Ops Tab Unlocked

After Phase 3A, the Agent Operations tab can show:
- Decision outcomes (success/failure rates) ← tenant console's `AgentActivityCard`
- Compliance score + band ← tenant console's `ComplianceFlipCard`
- Governance coverage % ← tenant console's governance health checklist
- Tool risk profile ← tenant console's `RiskProfileCard`
- Drift score ← tenant console's `BehavioralBaselineCard`
- Budget spend (already exists)
- Top tools + top models (already exists)
- Recent activity feed (already exists via audit search)

This matches ~70% of the tenant console's Monitoring tab with zero new policy model.

---

## Step 2.5: Package Restructure (after 3A, before 3B)

**Trigger:** Phase 3B needs `governance/` package group. Restructure creates the homes.

### Architectural Principle: Modular Monolith, Designed for Extraction

The gateway is a **single Go binary** serving MCP proxy, model proxy, governance, and dashboard on one port. This is a deliberate choice, not technical debt.

**Why monolith:**
- **Shared evaluation context.** Tool calls and model calls from the same agent need the same rules engine, baselines, compliance scorer, and audit chain. In-process = zero serialization, zero latency.
- **Single audit chain.** Tamper-proof hash chain requires strict ordering. Distributed audit across services would need coordination.
- **Deployment simplicity IS the product.** `npx recall-gateway` or one Docker container. Every MCP gateway competitor (Bifrost, etc.) is one binary. The moment you need docker-compose with 3 services, you lose the zero-config story.
- **Go handles scale.** A single Go process handles thousands of concurrent proxied connections. The bottleneck is upstream latency, not gateway compute.

**Why not microservices (yet):**
- Independent scaling isn't needed — we're not CPU-bound.
- Independent deployment isn't needed — we're pre-1.0, shipping weekly.
- Team scaling isn't a factor — small team.

**Trigger to split (future):** A customer needs model proxy at 10x scale in region A and MCP proxy at 1x in region B. We're nowhere near this.

### Import Boundary Rules

The restructure enforces boundaries that make future extraction mechanical:

```
┌──────────────────────────────────────────┐
│            recall-mcp-gateway            │
├──────────┬───────────────┬───────────────┤
│  mcp/    │  governance/  │   models/     │
│          │  (shared)     │               │
│  ┌───┐   │  ┌──────────┐ │   ┌────────┐  │
│  │MCP│──▶│  │evaluator │ │◀──│OpenAI  │  │
│  │srv│   │  │rules     │ │   │compat  │  │
│  └───┘   │  │policies  │ │   │proxy   │  │
│          │  └──────────┘ │   └────────┘  │
├──────────┴───────────────┴───────────────┤
│  store/  │  audit/  │  auth/  │  config/ │
└──────────────────────────────────────────┘
```

**Hard rules:**
1. **`mcp/` and `models/` NEVER import each other.** They are independent protocol adapters.
2. **Both call `governance/` through interfaces**, not concrete types. `governance/` defines the `Evaluator` interface; callers depend on it.
3. **`governance/` has no knowledge of MCP or OpenAI protocols.** It receives a protocol-agnostic `EvaluationRequest` and returns a `Decision`.
4. **`detection/` feeds `governance/`** (signals, baselines, classifications). It never imports `mcp/` or `models/`.
5. **`store/` and `audit/` are shared infrastructure.** Both proxy layers write audit through the same `audit.Store` interface.
6. **`admin/` is the only package that imports across domains** — it wires handlers for the REST API, reading from all packages. This is acceptable (it's the presentation layer).

**If we ever split:**
- `mcp/` + `upstream/` → standalone MCP proxy service
- `models/` → standalone model proxy service
- `governance/` + `detection/` → shared governance library (or service)
- The interface between them becomes gRPC/HTTP instead of function calls
- `store/` and `audit/` go with whichever service owns the DB (or each gets its own)

**This is not planned.** It's a design constraint that keeps the option open at zero cost.

### Current (23 packages, flat)

```
internal/
  admin/  alerts/  approval/  audit/  auth/  baseline/  config/
  dashboard/  detect/  engine/  jsonrpc/  metrics/  models/
  platform/  proxy/  recommend/  redis/  review/  rules/
  sanitize/  store/  tracing/  upstream/
```

### Target (domain-grouped)

```
internal/
  mcp/                    ← extracted from proxy/ (MCP server, tool handler, consent)
  upstream/               ← stays (MCP server pool, circuit breaker)
  models/                 ← stays (model proxy + adapters)
    openai/  anthropic/  ollama/

  governance/             ← NEW group for all governance concepts
    rules/                - first-match-wins rules (moved from rules/)
    policies/             - attribute-based policies (3B new)
    profiles/             - governance profiles (3C new)
    evaluator/            - three-pillar eval (3B new)
    velocity/             - velocity configs (3B new)
    schedules/            - schedule configs (3B new)
    attributes/           - attribute registry + resolution (3B new)

  detection/              ← NEW group for detection packages
    profiler/             - tool risk profiling (from detect/)
    content/              - PII/credential regex (from detect/)
    baseline/             - EWMA baselines (from baseline/)
    sequence/             - suspicious sequences (from detect/)
    alerts/               - anomaly alerting (from alerts/)

  approval/               ← stays
  vault/                  ← 3B/enterprise new: PII tokenization
  store/                  ← stays
  audit/                  ← stays
  admin/                  ← stays (only package allowed to import across domains)
  dashboard/              ← stays
  auth/                   ← stays
  config/                 ← stays
  enginebridge/           ← renamed from engine/ (avoid collision)
  platform/               ← stays
  ...remaining small packages stay flat...
```

### Constraints

- Pure refactor — no feature changes in this session
- All existing tests must pass after restructure
- **Enforce import rules** — `mcp/` must not import `models/` and vice versa; `governance/` must not import `mcp/` or `models/`
- Update all imports across the codebase
- Update CLAUDE.md architecture section
- Single atomic commit for all moves

---

## Phase 3A UI: Agent Operations Tab

**Goal:** Ship the Agent Ops tab so admins can see the data 3A backend produces. Must happen before 3B — no point adding policy complexity if admins can't see classification, compliance, drift, coverage.

**Depends on:** Phase 3A backend ✅ complete

**Separate implementation plan:** `docs/plan-phase-3a-ui.md`

---

## Phase 3B: Attribute-Enriched Rules Engine

**Goal:** Extend the existing rules engine with context-aware conditions. NOT a parallel policy engine — additive enhancement to what works today.

**Key design decision (2026-12-22):** 3B does NOT build a separate `governance/evaluator` that duplicates the rules engine. Instead, it adds `when:` conditions to existing rules, backed by auto-seeded attributes from 3A's tool classification and agent config. The "three pillars" are evaluation ORDER (Safety → Control → Admissibility), not a separate engine — formalizing what already happens implicitly in proxy/server.go.

### Why this matters — governance stakeholder use cases

The existing rules engine matches `tool + server + agent → action`. It can't express decisions that depend on **context beyond tool name**:

| Scenario | Current gap | Who needs this |
|---|---|---|
| "Block destructive tools for LOW trust agents, allow for HIGH trust" | Rules can't see agent trust level — same tool, different context | Enterprises with progressive autonomy (new agents start restricted, earn trust) |
| "Require approval for PII-touching tools outside business hours" | Rules can't combine tool classification + time window | Regulated industries (finance, healthcare) with temporal compliance windows |
| "If agent exceeds 50 delete calls/hour, escalate to approval" | Rate limiting blocks entirely — no escalation to approval based on velocity | Anomaly-driven governance — catch runaway agents before damage |
| "PHI-touching tools always need approval, regardless of agent" | Need a rule per PHI tool; new PHI tools are ungoverned | Healthcare compliance — governance follows data classification, not tool names |

### What we build

| Item | What | Why |
|---|---|---|
| **Attribute conditions on rules** | `when:` clause on existing rules (optional, additive) | Context-aware decisions without duplicating rule engine |
| **Auto-seeded attributes** | Tool governance dimensions (3A) + agent config → attributes available in `when:` | Admins don't manually register what 3A already auto-detects |
| **Velocity configs** | Sliding-window counters producing attributes (`velocity:deletes:exceeded`) | "50 deletes/hour exceeded" is a fact — rules reference it in `when:` |
| **Schedule configs** | Cron windows producing boolean attributes (`schedule:maintenance:active`) | "inside business hours" is a fact — rules reference it in `when:` |
| **Evaluation ordering** | Safety → Control → Admissibility formalized | Auditability: "which pillar blocked this?" for compliance reports |

### What we do NOT build

- A separate `governance/evaluator` that duplicates the rules engine
- OPA or any external policy language
- A "policy" entity separate from rules — one rule system, enriched
- Anything the existing rules engine already handles well

### 3B.1: Attribute Conditions on Existing Rules

Extend `config.RuleConfig` with optional `when:` conditions:

```yaml
# Current (unchanged, still works):
- tool: delete_record
  server: database
  action: block

# New (attribute-enriched):
- tool: delete_*
  action: require_approval
  when:
    - attribute: agent:trustLevel
      operator: eq
      value: LOW
    - attribute: intent:riskClassification
      operator: eq
      value: DESTRUCTIVE
```

Rules without `when:` work exactly as today. First-match-wins preserved. `when:` is AND — all conditions must match for the rule to fire.

### 3B.2: Attribute Registry (Auto-Seeded)

Register attributes by source with priority. Most are auto-seeded — not manually configured:

| Bucket | Priority | Source | Examples |
|---|---|---|---|
| Platform-Computed | Highest | Gateway-computed, cannot be overridden | `agent:complianceBand`, `velocity:*:count`, `schedule:*:active` |
| Tool-Registry | Medium | Auto-detected from tool metadata (Phase 3A) | `intent:riskClassification`, `intent:blastRadius`, `intent:reversible`, `intent:dataSensitivity` |
| Agent-Registry | Medium | Agent config | `agent:trustLevel`, `agent:archetype`, `agent:authMethod` |
| Client-Provided | Lowest | `_meta` in MCP request or headers | Must be pre-registered (no freeform). Custom business context. |

### 3B.3: Velocity Configs

Extend rate limiter to produce attributes (not just block):
- Sliding window per (agent, tool/model), COUNT or SUM aggregation
- Warn threshold + limit threshold
- Produces attributes: `velocity:{name}:count`, `velocity:{name}:warn_exceeded`, `velocity:{name}:limit_exceeded`
- These attributes usable in `when:` conditions on rules

### 3B.4: Schedule Configs

Temporal governance windows:
- Cron expression + timezone + INSIDE/OUTSIDE semantics
- Produces: `schedule:{name}:active` boolean attribute
- Usable in `when:` conditions: "block destructive tools outside business hours"

### 3B.5: Evaluation Ordering (Safety → Control → Admissibility)

Formalize the implicit evaluation order already in proxy/server.go:
- **Safety (terminal):** Kill switch, circuit breaker. BLOCK is immutable.
- **Control (temporary):** Rate limits, velocity. DEFER/RETRY.
- **Admissibility (contextual):** Attribute-enriched rules. EXECUTE / BLOCK / PENDING_APPROVAL.
- Most-restrictive-wins: BLOCK(4) > PENDING_APPROVAL(3) > DEFER(2) > EXECUTE(1).
- Audit records which pillar produced the decision.

---

## Phase 3C: Profiles + Multi-Context

**Goal:** Configuration grouping for different governance postures. Bridges to enterprise.

### 3C.1: Governance Profiles

Config hub combining:
- Compliance posture (vault mode, logging, redaction)
- Governance modes (admissibility ON/OFF, authority ON/OFF)
- Linked admissibility policy (exactly 1 per profile)
- Agent defaults (default trust level, auto-register)
- Safety (kill switch)

Multiple profiles per gateway. One profile = one governance posture.

### 3C.2: Context Selection

A request attribute selects which profile applies at runtime:
- MCP: `_meta.recall:context` or header
- Model proxy: `X-Recall-Context` header
- Fallback: agent config → default profile

This is the "org" concept, MCP-native. SAAS_PROVIDER gateways use this for per-customer governance.

### 3C.3: Drift Detection (Full)

Behavioral drift scoring using existing EWMA baselines:
- Per-dimension drift (call rate, latency, error rate, token usage)
- Composite drift score per agent
- Deviation thresholds configurable per profile
- Drift signals feed into policy rules as attributes: `agent:driftScore`, `agent:driftBand`

### 3C.4: Authority Workflows (MCP-native)

Three routes to PENDING_APPROVAL mapped to MCP protocol:
- **Route A:** Tool classification `authorityRequirement: ALWAYS` → auto-require approval
- **Route B:** Client `_meta.recall:authorityRequired: true` → client-driven
- **Route C:** Policy rule condition → rule-driven

Already have approval workflows (elicitation, admin HITL, delegation). This wires them to the new policy engine.

---

## What Gets Dropped

| Feature | Reason |
|---|---|
| Snapshot polling (engine → console-api) | Gateway evaluates locally, no remote sync needed |
| SDK orchestration (vault → engine → execute → vault) | Governance is inline at protocol layer |
| Semantic cache (embedder-backed) | EWMA baselines sufficient for drift detection |
| OPA-based policy evaluation | Simpler attribute-condition model covers all use cases |
| Multi-step flow lifecycle | MCP protocol handles multi-turn natively |
| Domain blocks (console-api) | Replaced by attribute-based policy rules |

---

## Success Criteria

### Phase 3A
- [ ] Agent Ops tab shows: outcomes, compliance band, coverage %, risk profile, drift score
- [ ] Per-agent compliance scores stored daily
- [ ] Tool classification dimensions computed on discovery
- [ ] All existing tests pass + new endpoint tests

### Step 2.5
- [ ] All packages in domain-grouped structure
- [ ] Zero test failures
- [ ] CLAUDE.md updated
- [ ] Single session, no features

### Phase 3B
- [ ] Attribute registry with 4 buckets
- [ ] Three-pillar evaluation (Safety → Control → Admissibility)
- [ ] Policy rules with attribute conditions
- [ ] Velocity + schedule configs producing attributes
- [ ] Existing simple rules continue to work (backward compat)

### Phase 3C
- [ ] Governance profiles with linked policies
- [ ] Context selection via `_meta` or headers
- [ ] Drift scoring feeding into policy rules
- [ ] Authority workflows wired to new policy engine

---

## Tenant Console → Gateway Dashboard Feature Map

| Tenant Console Feature | Phase | Gateway Dashboard Section |
|---|---|---|
| Agent Activity Card (decisions) | 3A | Ops tab: Decision Outcomes |
| Compliance Flip Card | 3A | Ops tab: Compliance Score |
| Risk Profile Card | 3A | Ops tab: Risk Profile |
| Behavioral Baseline Card | 3A | Ops tab: Drift Score |
| Governance Health | 3A | Ops tab: Coverage % |
| Intent Distribution | 3A | Ops tab: Top Tools (with classification) |
| Token Usage Flip Card | ✅ | Ops tab: Model Usage (exists) |
| Action Pattern Graph | 3A | Ops tab: Recent Activity |
| Policy Editor | 3B | Rules page (extended) |
| Profile Management | 3C | Settings or new Profiles page |
| Org Management | 3C/4 | Settings or new Contexts page |
| Multi-user RBAC | 4 | Enterprise |
| SSO/OIDC | 4 | Enterprise |
| Compliance Exports | 4 | Enterprise |

---

## Step 4: Enterprise Features (Future Backlog)

Items identified during Advanced Observability and Claude Code gateway integration work. To be implemented in future sessions.

### Claude Code LLM Gateway Enhancements

| Feature | Priority | Context |
|---------|----------|---------|
| **`/login` or `/register` endpoint** | Medium | OAuth-based developer self-registration. Enables subscription passthrough Mode 2 without MCP. Similar to Bifrost's `/login` flow. Currently, subscription passthrough requires MCP to be configured for agent identity. |
| **SSO self-registration** | Medium | Developer authenticates via corporate SSO/OIDC → gateway auto-creates agent with org-default budget/rules → token returned. Scales to 50+ developers without admin creating tokens manually. |
| **Agent groups / teams** | High | Group developer agents (e.g., "engineering-team", "data-team") for collective budget caps, shared rules, and dashboard rollup. Currently each developer is a separate agent — at 20+ agents the list becomes hard to manage. Consider: group-level budgets, group-level rules, collapsed view in dashboard. |
| **Bulk agent provisioning API** | Low | `POST /admin/v1/agents/bulk` accepting array of agent configs. Interim solution before SSO self-registration. |

### Dashboard & UX Enhancements

| Feature | Priority | Context |
|---------|----------|---------|
| **Agent deletion with rule check** | Medium | Warn or block when deleting an agent that has active rules referencing it. Currently allows delete with orphaned rules. |
| **Dashboard RBAC** | High | Currently single `dashboard_auth` credential. Need: admin role (full access), viewer role (read-only), agent role (own agent only). Required for enterprise where developers should see their own stats but not others'. |
| **Token banner UX** | Low | After creating an agent, the token banner could be presented as a modal or toast instead of a full-width bar. |

### Governance Enhancements

| Feature | Priority | Context |
|---------|----------|---------|
| **Phase 3B: Attribute-based policy engine** | High | Policy rules with attribute conditions (IF intent:riskTier == DESTRUCTIVE → BLOCK). Detailed in this plan above. |
| **Phase 3C: Governance profiles** | Medium | Configuration groups for different governance postures. Bridges to enterprise multi-context. |
| **PII redaction (not just detection)** | Medium | Currently gateway detects PII but doesn't redact. Enterprise feature: AES tokenization before forwarding to upstream. |

### Infrastructure

| Feature | Priority | Context |
|---------|----------|---------|
| **HTTP forward proxy mode** | Low | Gateway acts as HTTP proxy (configure `HTTP_PROXY` in apps) to intercept ALL outbound LLM calls regardless of destination. Alternative to `ANTHROPIC_BASE_URL` for platforms that don't support custom base URLs. |
| **Admin endpoint auth** | Medium | Per-handler auth checking (AdminAuthChecker) on write endpoints. Currently admin endpoints rely on dashboard session cookie. Pre-existing gap identified during Phase 1 security review. |
