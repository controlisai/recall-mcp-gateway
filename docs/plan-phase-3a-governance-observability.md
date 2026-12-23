# Phase 3A: Governance Observability — Detailed Implementation Plan

**Status:** Draft — ready for review  
**Date:** 2026-12-21  
**Parent:** `docs/plan-platform-consolidation.md` (Step 3A)  
**Depends on:** Step 2 (model proxy) ✅ complete  
**Blocks:** Agent Operations tab redesign, Step 2.5 (package restructure)

---

## Goal

Make the Agent Operations tab competitive with the Recall tenant console's Monitoring tab. No new policy model — enrich data from what already flows through the gateway.

**New packages:** Zero. All work extends existing packages.

**Estimated scope:** 5 work items, each independently shippable. Backend-first, then one UI session.

---

## Work Items

| # | Item | Files touched (backend) | New endpoints | DB migration |
|---|---|---|---|---|
| 1 | Decision outcome tracking | `audit/entry.go`, `store/gateway.go`, `proxy/server.go`, `models/handler.go` | Extend existing stats | 1 column on `audit` |
| 2 | Per-agent compliance scoring | `admin/insights_handlers.go`, `audit/sqlite.go`, `store/gateway.go` | `GET /admin/v1/agents/{id}/compliance` | New `agent_compliance_scores` table |
| 3 | Tool governance classification | `detect/profiler.go`, `detect/signals.go` | `GET /admin/v1/agents/{id}/risk-profile` | None (in-memory, like today) |
| 4 | Governance coverage metrics | `admin/agent_handlers.go` | `GET /admin/v1/agents/{id}/coverage` | None (computed on demand) |
| 5 | Drift scoring (3 dimensions) | `baseline/tracker.go`, `baseline/types.go` | `GET /admin/v1/agents/{id}/drift` | None (extends in-memory baselines) |

---

## 1. Decision Outcome Tracking

### Problem

The gateway logs every tool call and model call in audit, but `IsError` only captures transport failures (session errors, circuit open, timeouts). It doesn't distinguish upstream application-level success vs failure. The tenant console shows outcome stats (success rate, failure rate) — we can't.

### What exists today

**`audit.Entry`** (`internal/audit/entry.go:6-38`):
- `IsError bool` — true on transport error OR `result.IsError` from MCP
- `ErrorMessage string` — error text
- `ErrorCategory string` — `session_error`, `auth_error`, `timeout`, `network`, `circuit_open`, `application_error`

**`proxy/server.go`** (line 1025-1048): After forwarding upstream:
- Transport error → `IsError=true`, `ErrorCategory` from `classifyError()`
- `result.IsError == true` → `IsError=true`, `ErrorCategory="application_error"`
- Success → `IsError=false` (but no explicit "SUCCESS" marker)

**`models/handler.go`**: Model calls set `IsError` on HTTP errors from providers. No outcome classification.

### Design

Add `outcome_status` column to audit. Three values:
- `SUCCESS` — tool call completed without error, or model call returned 2xx
- `FAILURE` — upstream returned error (MCP `isError: true`, or model 4xx/5xx)
- `ERROR` — transport-level failure (never reached upstream)

For **blocked/deferred calls** (never forwarded): `outcome_status` stays empty string (not applicable — no upstream call was made).

### Schema change

```sql
-- internal/store/gateway.go (addColumnIfMissing block)
g.addColumnIfMissing("audit", "outcome_status", "TEXT DEFAULT ''")
```

Single column. No `outcome_error` column needed — `ErrorMessage` already carries that.

### Go changes

**`internal/audit/entry.go`** — add field:
```go
OutcomeStatus string `json:"outcomeStatus,omitempty"` // SUCCESS, FAILURE, ERROR, or "" (not applicable)
```

**`internal/proxy/server.go`** — set outcome after upstream call:

At line ~1025 (transport error path):
```go
entry.OutcomeStatus = "ERROR"
```

At line ~1044 (`result.IsError` check):
```go
entry.OutcomeStatus = "FAILURE"
```

At the success path (after line ~1050, before `s.auditor.Log(entry)`):
```go
if entry.OutcomeStatus == "" && entry.Decision == "allow" {
    entry.OutcomeStatus = "SUCCESS"
}
```

For blocked/deferred calls (early exits at lines 727, 739, 763): `OutcomeStatus` stays `""` — no upstream call was made.

**`internal/models/handler.go`** — set outcome on `ModelCallEvent`:

Add `OutcomeStatus string` to `ModelCallEvent` struct. Set `"SUCCESS"` on 2xx, `"FAILURE"` on 4xx/5xx, `"ERROR"` on transport failure. The `main.go` callback copies it to `audit.Entry`.

**`cmd/gateway/main.go`** — in the `OnModelCall` callback (~line 1083):
```go
entry.OutcomeStatus = event.OutcomeStatus
```

**`internal/audit/sqlite.go`** — update INSERT and SELECT:
- `Log()`: add `outcome_status` to INSERT column list and values
- `Query()`: add `outcome_status` to SELECT and scan
- `Stats()`: add outcome breakdown: `ByOutcome map[string]int` with `GROUP BY outcome_status WHERE outcome_status != ''`

**`internal/store/gateway.go`** — the `addColumnIfMissing` call (migration). Both SQLite and PG.

### API changes

**`GET /admin/v1/audit/stats`** — extend `AuditStats` response:
```json
{
  "byOutcome": {
    "SUCCESS": 142,
    "FAILURE": 8,
    "ERROR": 3
  },
  ...existing fields...
}
```

No new endpoint needed. The existing stats endpoint gets a new field.

**`GET /admin/v1/audit/search`** — add `outcome` query param filter:
```
GET /admin/v1/audit/search?agent=X&outcome=FAILURE&limit=20
```

### Frontend type

```typescript
// web/src/lib/types.ts — extend Entry
outcomeStatus?: string  // SUCCESS | FAILURE | ERROR | ""
```

```typescript
// web/src/lib/api.ts — extend AuditStats
byOutcome?: Record<string, number>
```

### Verification

- `go build ./...`
- `go test ./internal/audit/...` — test INSERT/SELECT with new column
- `go test ./internal/proxy/...` — test outcome is set for allowed/blocked/error paths
- `go test ./test/integration/...` — full lifecycle test: tool call → verify audit has `outcome_status`

---

## 2. Per-Agent Compliance Scoring

### Problem

Current compliance scoring (`internal/admin/insights_handlers.go:155-474`) produces one global score. The tenant console shows per-agent compliance bands. We need per-agent scores to power the Ops tab.

### What exists today

- **Global scorer** in `insights_handlers.go`: 3 pillars (Tool Governance 400, Signal Safety 300, Ops Readiness 300)
- **`compliance_scores` table**: `date TEXT PK, score INTEGER, band TEXT, recorded_at TEXT` — no `agent_id`
- **Per-agent data already available**: audit filterable by agent, `agentHasCoverage()` already per-agent, baselines keyed by `(agent, tool)`

### Design

Extract the scoring logic into a reusable function that accepts an optional `agentID` filter. When `agentID` is set:
- **Tool Governance**: % of HIGH/CRITICAL tools THIS agent has access to (via `HasServerAccess`) that have rules covering THIS agent
- **Signal Safety**: Signal rate from THIS agent's audit entries only
- **Ops Readiness**: Per-agent checks: baselines active for this agent, auth configured, model budget set, server access scoped

Store per-agent scores in `compliance_scores` alongside the global score.

### Schema change

```sql
-- internal/store/gateway.go (addColumnIfMissing block)
g.addColumnIfMissing("compliance_scores", "agent_id", "TEXT DEFAULT ''")
```

The existing `date TEXT PRIMARY KEY` needs to become a composite key. Migration approach:
- Add `agent_id` column (default `''` = global)
- Drop the PK constraint and add a new UNIQUE index on `(date, agent_id)`
- For SQLite: since `addColumnIfMissing` only adds columns, we need a migration step that creates a new index. Use `CREATE UNIQUE INDEX IF NOT EXISTS idx_compliance_date_agent ON compliance_scores(date, agent_id)` and drop the old PK semantics by ensuring INSERT uses `ON CONFLICT(date, agent_id)` instead of `ON CONFLICT(date)`.

Actually, simpler approach: Since SQLite doesn't allow PK changes, and the existing table uses `date TEXT PRIMARY KEY`, we'll create a **new table** `agent_compliance_scores` specifically for per-agent scores:

```sql
CREATE TABLE IF NOT EXISTS agent_compliance_scores (
    date TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    score INTEGER NOT NULL,
    band TEXT NOT NULL,
    tool_governance INTEGER NOT NULL DEFAULT 0,
    signal_safety INTEGER NOT NULL DEFAULT 0,
    ops_readiness INTEGER NOT NULL DEFAULT 0,
    recorded_at TEXT NOT NULL,
    PRIMARY KEY (date, agent_id)
)
```

The global `compliance_scores` table stays untouched. Per-agent scores go in the new table. This avoids migration headaches.

### Go changes

**`internal/admin/insights_handlers.go`** — extract scoring into a function:

```go
// computeAgentCompliance computes compliance for a specific agent.
// Returns (score, band, components).
func computeAgentCompliance(agentID string, deps InsightsDeps) (int, string, AgentComplianceComponents) {
    // Pillar 1: Tool Governance — tools this agent can access with rules covering this agent
    // Pillar 2: Signal Safety — signal rate from this agent's recent entries
    // Pillar 3: Ops Readiness — agent-specific checks
}
```

The existing global `handleInsights` stays as-is. The new per-agent function reuses the same helpers (`agentHasCoverage`, profiler data, etc.) but filters to one agent.

**Pillar 1 (Tool Governance, 400 pts) per-agent:**
- Get all HIGH/CRITICAL tool profiles from `Profiler.AllProfiles()`
- Filter to tools on servers this agent has access to (`agent.HasServerAccess(tool.Server)`)
- For each, check `agentHasCoverage(agent, toolName)` — already exists and works per-agent
- Score = `governed / total * 400`

**Pillar 2 (Signal Safety, 300 pts) per-agent:**
- Filter `Auditor.Recent()` to entries where `AgentID == agentID`
- Same signal rate calculation, but only this agent's entries
- Score = `(1 - adjustedRate) * 300`

**Pillar 3 (Ops Readiness, 300 pts) per-agent:**
Four checks at 75 pts each:
1. `baselines_active` — ≥50% of THIS agent's baselines are started (filter `Tracker.All()` by agent prefix)
2. `auth_configured` — agent has a token hash OR auth_method is set (replaces global `audit_persistent`)
3. `budget_configured` — agent has `Budget.DailyUSD > 0` or `Budget.MonthlyUSD > 0` (replaces global `agent_scoped`)
4. `server_access_scoped` — agent has `AllowedServers` or `BlockedTools` set (replaces global `observability`)

**New handler** in `internal/admin/agent_handlers.go`:

```go
// GET /admin/v1/agents/{id}/compliance
func (h *AgentHandlers) handleAgentCompliance(w http.ResponseWriter, r *http.Request, agentID string) {
    score, band, components := computeAgentCompliance(agentID, h.insightsDeps)
    trend := h.loadAgentComplianceTrend(agentID, 7) // last 7 days
    
    json.NewEncoder(w).Encode(map[string]any{
        "agent_id":   agentID,
        "score":      score,
        "band":       band,
        "components": components,
        "trend":      trend,
    })
}
```

**`AgentHandlers` dependency:** Needs access to `InsightsDeps` (profiler, rule engine, tracker, auditor, etc.). Wire via constructor in `main.go`.

**Persistence** — in `internal/audit/sqlite.go` (or new file `compliance.go`):
```go
func (s *SQLiteStore) RecordAgentComplianceScore(agentID string, score int, band string, components AgentComplianceComponents) error {
    // INSERT OR REPLACE into agent_compliance_scores
}

func (s *SQLiteStore) AgentComplianceTrend(agentID string, days int) ([]CompliancePoint, error) {
    // SELECT from agent_compliance_scores WHERE agent_id = ? ORDER BY date DESC LIMIT ?
}
```

**Periodic scoring:** The existing global score is recorded in the insights handler on every `GET /admin/v1/insights` request (called every 15s by the dashboard). Per-agent scores should be computed on a timer — every 5 minutes, loop through all agents and record scores. Add this to the insights handler's background goroutine or create a new one in `main.go`.

### API response shape

```json
{
  "agent_id": "claude-desktop",
  "score": 725,
  "band": "DEGRADED",
  "components": {
    "tool_governance": 280,
    "signal_safety": 270,
    "ops_readiness": 175
  },
  "checks": {
    "baselines_active": true,
    "auth_configured": true,
    "budget_configured": false,
    "server_access_scoped": true
  },
  "trend": [
    { "date": "2026-12-21", "score": 725, "band": "DEGRADED" },
    { "date": "2026-12-20", "score": 680, "band": "DEGRADED" }
  ]
}
```

### Frontend type

```typescript
// web/src/lib/api.ts
interface AgentCompliance {
  agent_id: string
  score: number
  band: 'HEALTHY' | 'DEGRADED' | 'AT_RISK' | 'CRITICAL'
  components: {
    tool_governance: number
    signal_safety: number
    ops_readiness: number
  }
  checks: Record<string, boolean>
  trend: { date: string; score: number; band: string }[]
}

// fetch function
export async function fetchAgentCompliance(agentId: string): Promise<AgentCompliance> {
  return apiFetch(`/admin/v1/agents/${agentId}/compliance`)
}
```

### Verification

- `go build ./...`
- New test: `TestComputeAgentCompliance` — mock profiler, rules, audit → verify per-agent score
- New test: `TestAgentComplianceTrend` — verify persistence and retrieval
- `go test ./internal/admin/...`

---

## 3. Tool Governance Classification (5 Dimensions)

### Problem

The detect package classifies tools into operational categories (READ_ONLY, WRITE, DESTRUCTIVE, etc.) and risk levels (LOW/MEDIUM/HIGH/CRITICAL). These exist for dashboard triage — "is this tool risky?" The tenant console uses 5 governance dimensions for policy evaluation — "should this tool be allowed in this context?" We need the governance dimensions for proportional governance visibility and to lay the foundation for attribute-based policies (Phase 3B).

### Two Classification Systems — Operational vs Governance

The gateway will produce **both** from the same heuristic pass. They coexist and serve different audiences:

```
Tool discovered → profiler.classifyTool()
    │
    ├── Operational (existing, unchanged)
    │   Classification: READ_ONLY / WRITE / DATA_TRANSFER / EXTERNAL_COMM / CODE_EXECUTION / DESTRUCTIVE
    │   RiskLevel: LOW / MEDIUM / HIGH / CRITICAL
    │   Used by: compliance denominator, recommendations, audit badges, dashboard risk badges
    │
    └── Governance (new, additive)
        riskClassification: LOW / SENSITIVE / DESTRUCTIVE
        blastRadius: LOW / MEDIUM / HIGH / CRITICAL
        reversible: true / false
        dataSensitivity: MINIMAL / PII / PHI
        authorityRequirement: NONE / CONDITIONAL / ALWAYS (query-time, from rules)
        Used by: Ops tab risk profile, per-agent compliance (3A), policy rule attributes (3B)
```

**Why not replace operational with governance?** Different granularity for different purposes:
- A tool can be `RiskLevel: HIGH` (operational — worth watching) but `riskClassification: SENSITIVE, blastRadius: LOW, reversible: true` (governance — it writes data but scope is narrow and reversible). The operational level is a quick summary; governance dimensions are the breakdown.
- Operational classification feeds the existing compliance scorer denominator (HIGH/CRITICAL tools). Governance dimensions will feed the richer per-agent compliance scorer.
- Operational stays for backward compat — existing audit entries, dashboard badges, recommendation engine all reference it.

**How they relate across phases:**

| Phase | Operational (existing) | Governance (new) |
|---|---|---|
| **3A** | Unchanged. Continues to feed global compliance, recommendations, audit. | Auto-detected. Shown read-only in Ops tab. Feeds per-agent compliance scoring. |
| **3B** | Unchanged. | Becomes registered attributes in attribute registry. Admins can override auto-detected values. Policy rules reference them: `IF intent:riskClassification == DESTRUCTIVE → BLOCK`. |
| **3C** | May retire from compliance scoring (governance dimensions are richer). | Profile defaults: "In this governance profile, all DESTRUCTIVE tools require approval." |

### Design: Classify Directly Against 5 Dimensions (Not Mapped)

**Decision:** Each governance dimension gets its own focused heuristic, analyzing tool name + description + input schema directly. We do NOT derive governance dimensions from operational classification — that would be a lossy mapping through an intermediate representation.

**Why direct classification is better than mapping:**
1. `blastRadius` can't be derived from operational category. A `WRITE` tool could be "update one user's email" (LOW) or "bulk update all records" (CRITICAL). Blast radius depends on scope indicators in description/schema.
2. `dataSensitivity` has no relationship to operational category. A `READ_ONLY` tool reading medical records is PHI. A `DESTRUCTIVE` tool dropping an empty temp table is MINIMAL.
3. Each dimension answers a specific governance question — cleaner to have one heuristic per question than a matrix mapping.

### Heuristic Design Per Dimension

| Dimension | Values | Signal sources | Heuristic |
|---|---|---|---|
| **riskClassification** | LOW / SENSITIVE / DESTRUCTIVE | Tool name + description | Verb analysis: destructive verbs (`delete`, `drop`, `terminate`, `kill`, `destroy`, `purge`, `truncate`) → DESTRUCTIVE. Mutation verbs (`write`, `update`, `create`, `modify`, `execute`, `send`, `transfer`, `deploy`) → SENSITIVE. Everything else → LOW. |
| **blastRadius** | LOW / MEDIUM / HIGH / CRITICAL | Tool name + description + input schema | Scope indicators: `all`, `bulk`, `batch`, `database`, `system`, `global`, `recursive` → HIGH/CRITICAL. `table`, `collection`, `namespace` → MEDIUM. `single`, `one`, `by_id`, specific ID params → LOW. Unbounded array inputs without limit → elevate one band. |
| **reversible** | boolean | Tool name + description | Irreversible patterns: `delete`, `drop`, `truncate`, `purge`, `destroy`, `remove permanently`, `force` → false. Presence of `soft_delete`, `trash`, `archive` → true (recoverable). Default: true (conservative — assume reversible unless proven otherwise). |
| **dataSensitivity** | MINIMAL / PII / PHI | Tool name + description + input field names | PII: field names or description containing `email`, `phone`, `ssn`, `credit_card`, `address`, `name` (in data context), `social_security`, `passport`, `license_number`. PHI: `patient`, `diagnosis`, `medical`, `health_record`, `treatment`, `prescription`, `clinical`, `hipaa`. PHI > PII if both match. Reuses existing `detect/content.go` PII patterns plus new PHI list. |
| **authorityRequirement** | NONE / CONDITIONAL / ALWAYS | Rules (query-time) | Tool has `require_approval` rule → ALWAYS. Has `require_consent` rule → CONDITIONAL. Else → NONE. NOT stored on profile — computed at API response time from current rules. |

### Visibility: Show Auto-Detected, Read-Only

**Phase 3A:** Governance dimensions are shown in the Agent Ops tab risk profile as **read-only "Auto-detected"** values. Not editable.

**Why show:**
- Admins need to see why the compliance scorer rates their agent the way it does
- "Your agent calls 3 DESTRUCTIVE tools without governance rules" is actionable
- Transparency builds trust in auto-detection before we ask admins to write policies against these attributes (3B)

**Why not editable:**
- Tool profiles are in-memory, recomputed on every tool discovery
- Editing requires persisting per-tool overrides in DB — that's what Phase 3B's attribute registry provides
- Following the platform pattern: auto-suggest → show for review → human confirms → used in policy. 3A is the "show for review" step.

### Go changes

**`internal/detect/signals.go`** — extend `ToolProfile`:

```go
type ToolProfile struct {
    // Existing — operational classification (unchanged)
    Name           string   `json:"name"`
    Server         string   `json:"server"`
    Classification string   `json:"classification"`    // READ_ONLY, WRITE, etc.
    RiskLevel      string   `json:"riskLevel"`          // LOW, MEDIUM, HIGH, CRITICAL
    RiskReasons    []string `json:"riskReasons"`
    InputRisk      string   `json:"inputRisk"`
    // New — governance classification (5 dimensions)
    RiskClassification string `json:"riskClassification"` // LOW, SENSITIVE, DESTRUCTIVE
    BlastRadius        string `json:"blastRadius"`        // LOW, MEDIUM, HIGH, CRITICAL
    Reversible         bool   `json:"reversible"`
    DataSensitivity    string `json:"dataSensitivity"`    // MINIMAL, PII, PHI
}
```

`AuthorityRequirement` is NOT on the struct — computed at query time from rules.

**`internal/detect/profiler.go`** — new function `classifyGovernanceDimensions()`:

Called from `classifyTool()` after operational classification. Operates on the **same** `toolText` (name + description) but runs independent heuristics:

```go
func classifyGovernanceDimensions(p *ToolProfile, toolText string, inputSchema map[string]any) {
    // Each dimension is an independent analysis of the tool text + schema
    p.RiskClassification = classifyRisk(toolText)
    p.BlastRadius = classifyBlastRadius(toolText, inputSchema)
    p.Reversible = classifyReversibility(toolText)
    p.DataSensitivity = classifyDataSensitivity(toolText, inputSchema)
}

func classifyRisk(text string) string {
    // Check destructive verbs first (highest priority)
    destructiveVerbs := []string{"delete", "drop", "terminate", "kill", "destroy", "purge", "truncate", "wipe", "erase"}
    for _, v := range destructiveVerbs {
        if strings.Contains(text, v) { return "DESTRUCTIVE" }
    }
    // Check mutation/sensitive verbs
    sensitiveVerbs := []string{"write", "update", "create", "modify", "execute", "send", "transfer", "deploy", "insert", "move", "rename", "configure"}
    for _, v := range sensitiveVerbs {
        if strings.Contains(text, v) { return "SENSITIVE" }
    }
    return "LOW"
}

func classifyBlastRadius(text string, schema map[string]any) string {
    // Global scope indicators
    criticalScope := []string{"all ", "every ", "entire ", "system-wide", "global", "database", "cluster", "recursive"}
    highScope := []string{"bulk", "batch", "table", "collection", "namespace", "schema", "multiple"}
    
    for _, s := range criticalScope {
        if strings.Contains(text, s) { return "CRITICAL" }
    }
    for _, s := range highScope {
        if strings.Contains(text, s) { return "HIGH" }
    }
    
    // Check for unbounded array inputs
    if hasUnboundedArrayInput(schema) { return "MEDIUM" }
    
    // Single-item indicators
    singleScope := []string{"by_id", "single", "one ", "specific"}
    for _, s := range singleScope {
        if strings.Contains(text, s) { return "LOW" }
    }
    return "LOW" // default
}

func classifyReversibility(text string) bool {
    // Recoverable overrides (check first)
    recoverablePatterns := []string{"soft_delete", "soft delete", "trash", "archive", "recycle"}
    for _, p := range recoverablePatterns {
        if strings.Contains(text, p) { return true }
    }
    // Irreversible patterns
    irreversiblePatterns := []string{"delete", "drop", "truncate", "purge", "destroy", "remove permanently", "force", "wipe", "erase"}
    for _, p := range irreversiblePatterns {
        if strings.Contains(text, p) { return false }
    }
    return true // conservative default
}

func classifyDataSensitivity(text string, schema map[string]any) string {
    // PHI takes priority over PII
    phiPatterns := []string{"patient", "diagnosis", "medical", "health_record", "treatment", "prescription", "clinical", "hipaa", "health record", "medical record"}
    for _, p := range phiPatterns {
        if strings.Contains(text, p) { return "PHI" }
    }
    // Check field names from input schema too
    if schemaFieldsMatch(schema, phiPatterns) { return "PHI" }
    
    // PII patterns (reuse existing detect/content.go patterns + extras)
    piiPatterns := []string{"email", "phone", "ssn", "social_security", "credit_card", "address", "passport", "license_number", "date_of_birth", "personal"}
    for _, p := range piiPatterns {
        if strings.Contains(text, p) { return "PII" }
    }
    if schemaFieldsMatch(schema, piiPatterns) { return "PII" }
    
    return "MINIMAL"
}
```

**Key difference from old plan:** Each dimension is a standalone function analyzing the raw tool text. No intermediate mapping from operational categories.

**New endpoint** in `internal/admin/agent_handlers.go`:

```go
// GET /admin/v1/agents/{id}/risk-profile
func (h *AgentHandlers) handleRiskProfile(w http.ResponseWriter, r *http.Request, agentID string) {
    agent := h.findAgent(agentID)
    profiles := h.profiler.AllProfiles()
    
    // Filter to tools this agent can access
    var agentTools []ToolProfileWithAuthority
    for _, p := range profiles {
        if agent.HasServerAccess(p.Server) {
            auth := computeAuthorityRequirement(p.Name, h.ruleEngine.Rules())
            agentTools = append(agentTools, ToolProfileWithAuthority{
                ToolProfile:          p,
                AuthorityRequirement: auth,
            })
        }
    }
    
    // Aggregate by dimension
    summary := aggregateRiskProfile(agentTools)
    
    json.NewEncoder(w).Encode(map[string]any{
        "agent_id": agentID,
        "tools":    agentTools,
        "summary":  summary,
    })
}
```

### API response shape

```json
{
  "agent_id": "claude-desktop",
  "tools": [
    {
      "name": "delete_record",
      "server": "database",
      "classification": "DESTRUCTIVE",
      "riskLevel": "CRITICAL",
      "riskClassification": "DESTRUCTIVE",
      "blastRadius": "HIGH",
      "reversible": false,
      "dataSensitivity": "MINIMAL",
      "authorityRequirement": "ALWAYS"
    }
  ],
  "summary": {
    "byRisk": { "LOW": 8, "SENSITIVE": 4, "DESTRUCTIVE": 2 },
    "byBlastRadius": { "LOW": 6, "MEDIUM": 4, "HIGH": 3, "CRITICAL": 1 },
    "reversibleCount": 10,
    "irreversibleCount": 4,
    "byDataSensitivity": { "MINIMAL": 11, "PII": 2, "PHI": 1 },
    "byAuthority": { "NONE": 10, "CONDITIONAL": 2, "ALWAYS": 2 }
  }
}
```

Note: Response includes BOTH operational (`classification`, `riskLevel`) and governance dimensions. Both visible in the tool detail, serving different purposes.

### Impact on Per-Agent Compliance (Item 2)

Phase 3A Pillar 1 (Tool Governance, 400 pts) uses governance dimensions as a **richer denominator**:

**Current (operational):** Count HIGH/CRITICAL risk tools. Binary: either it's high-risk or it's not.

**Revised (governance):** Weighted count based on governance dimensions:
- DESTRUCTIVE tools: weight 3
- SENSITIVE tools with HIGH+ blast radius OR PII+ data sensitivity: weight 2
- Other SENSITIVE tools: weight 1
- LOW tools: weight 0 (don't penalize for being ungoverned)

This makes the compliance score more meaningful: an agent with 2 ungoverned DESTRUCTIVE tools scores worse than one with 2 ungoverned SENSITIVE/LOW-blast tools.

### Frontend type

```typescript
interface ToolProfileDimensions {
  name: string
  server: string
  // Operational (existing)
  classification: string  // READ_ONLY, WRITE, DESTRUCTIVE, etc.
  riskLevel: string       // LOW, MEDIUM, HIGH, CRITICAL
  // Governance (new)
  riskClassification: 'LOW' | 'SENSITIVE' | 'DESTRUCTIVE'
  blastRadius: 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL'
  reversible: boolean
  dataSensitivity: 'MINIMAL' | 'PII' | 'PHI'
  authorityRequirement: 'NONE' | 'CONDITIONAL' | 'ALWAYS'
}

interface AgentRiskProfile {
  agent_id: string
  tools: ToolProfileDimensions[]
  summary: {
    byRisk: Record<string, number>
    byBlastRadius: Record<string, number>
    reversibleCount: number
    irreversibleCount: number
    byDataSensitivity: Record<string, number>
    byAuthority: Record<string, number>
  }
}
```

### Verification

- `go build ./...`
- `go test ./internal/detect/...` — test each dimension's heuristic independently:
  - `TestClassifyRisk` — destructive verbs, mutation verbs, read-only tools
  - `TestClassifyBlastRadius` — scope indicators, unbounded array inputs, single-item tools
  - `TestClassifyReversibility` — irreversible patterns, soft_delete override, default true
  - `TestClassifyDataSensitivity` — PII field names, PHI keywords, schema field matching
  - `TestGovernanceDimensionsIndependent` — verify no dimension depends on another's output

---

## 4. Governance Coverage Metrics

### Problem

No per-agent governance coverage API. The global insights endpoint computes coverage across all agents, but we need "what % of tools agent X calls are governed?"

### What exists today

- `agentHasCoverage(agent, toolName)` in `insights_handlers.go` — already per-agent
- `Profiler.AllProfiles()` — all tool profiles with risk levels
- `agent.HasServerAccess(server)` — checks server access
- Audit `ByAgent` and `ByTool` — call counts per agent and tool

### Design

Compute governance coverage per-agent on demand. Two data sources:
1. **Static coverage** — tools the agent CAN call (based on server access) that have rules
2. **Active coverage** — tools the agent HAS called (from audit) that have rules

Both are useful. Static tells you "are we ready?", active tells you "are we protected in practice?"

### Go changes

**New handler** in `internal/admin/agent_handlers.go`:

```go
// GET /admin/v1/agents/{id}/coverage
func (h *AgentHandlers) handleCoverage(w http.ResponseWriter, r *http.Request, agentID string) {
    agent := h.findAgent(agentID)
    
    // Static: tools agent CAN access
    var accessible, governed, ungoverned []CoverageDetail
    for _, p := range h.profiler.AllProfiles() {
        if !agent.HasServerAccess(p.Server) {
            continue
        }
        covered, route := agentHasCoverage(agent, p.Name)
        detail := CoverageDetail{
            Name:      p.Name,
            Server:    p.Server,
            RiskLevel: p.RiskLevel,
            Governed:  covered,
            Route:     route,
        }
        accessible = append(accessible, detail)
        if covered {
            governed = append(governed, detail)
        } else {
            ungoverned = append(ungoverned, detail)
        }
    }
    
    // Active: tools agent HAS called (from audit stats)
    stats, _ := h.auditor.Stats(audit.StatsFilter{AgentID: agentID, From: time24hAgo()})
    var calledUngoverned []string
    for toolName := range stats.ByTool {
        covered, _ := agentHasCoverage(agent, toolName)
        if !covered {
            calledUngoverned = append(calledUngoverned, toolName)
        }
    }
    
    totalAccessible := len(accessible)
    coveragePct := 0.0
    if totalAccessible > 0 {
        coveragePct = float64(len(governed)) / float64(totalAccessible) * 100
    }
    
    // High-risk ungoverned (most actionable)
    var highRiskUngoverned []CoverageDetail
    for _, u := range ungoverned {
        if u.RiskLevel == "HIGH" || u.RiskLevel == "CRITICAL" {
            highRiskUngoverned = append(highRiskUngoverned, u)
        }
    }
    
    json.NewEncoder(w).Encode(map[string]any{
        "agent_id":              agentID,
        "total_accessible":      totalAccessible,
        "governed_count":        len(governed),
        "ungoverned_count":      len(ungoverned),
        "coverage_pct":          coveragePct,
        "high_risk_ungoverned":  highRiskUngoverned,
        "called_ungoverned":     calledUngoverned,
        "governed":              governed,
        "ungoverned":            ungoverned,
    })
}
```

### API response shape

```json
{
  "agent_id": "claude-desktop",
  "total_accessible": 14,
  "governed_count": 10,
  "ungoverned_count": 4,
  "coverage_pct": 71.4,
  "high_risk_ungoverned": [
    { "name": "execute_sql", "server": "database", "riskLevel": "CRITICAL", "governed": false }
  ],
  "called_ungoverned": ["read_file", "list_directory"],
  "governed": [...],
  "ungoverned": [...]
}
```

### Frontend type

```typescript
interface CoverageDetail {
  name: string
  server: string
  riskLevel: string
  governed: boolean
  route?: string // "rule" | "blocked" | "acknowledged"
}

interface AgentCoverage {
  agent_id: string
  total_accessible: number
  governed_count: number
  ungoverned_count: number
  coverage_pct: number
  high_risk_ungoverned: CoverageDetail[]
  called_ungoverned: string[]
}
```

### Verification

- `go build ./...`
- `go test ./internal/admin/...` — test with mock profiler + rules

---

## 5. Drift Scoring

### Problem

Baselines exist (EWMA per agent+tool) but there's no drift score computation. The tenant console shows per-dimension drift scores with 24h timeline. The current baseline tracker only detects volume anomalies (3x mean for model token/cost). It misses **pattern drift** — the most valuable signal for detecting compromised agents or prompt injection.

### Platform Drift Model (5 dimensions — reference)

The Recall engine implements 5 drift dimensions with sophisticated algorithms:

| Dimension | Algorithm | What it detects |
|---|---|---|
| **INTENT** | Jensen-Shannon Divergence over tool frequency distribution | "Agent shifted from 80% read_file to 60% delete_file" |
| **RISK** | JSD over risk classification distribution | "Agent's calls shifted from 90% LOW to 60% DESTRUCTIVE" |
| **BEHAVIORAL** | Markov transition matrix: P(prevTool → currentTool) | "Agent now calls execute_sql right after read_credentials" |
| **OUTCOME** | Success rate deviation from EWMA | "Agent's success rate dropped from 95% to 60%" |
| **REASONING** | Cosine distance of MiniLM-L6-v2 embedding vs centroid | "Semantic content of agent's actions has shifted" |

Bands: NOMINAL (<0.25) / ELEVATED (0.25-0.50) / HIGH (0.50-0.75) / CRITICAL (≥0.75)
Cold-start: BUILDING (0-30 obs) → SHADOW (30-100) → ACTIVE (100+)
Composite: weighted sum of EWMA-smoothed per-dimension scores

### What we implement in Phase 3A vs later phases

| Dimension | Phase | Rationale |
|---|---|---|
| **Tool Distribution** (≈ INTENT) | **3A** | Highest-value single drift signal. Catches behavioral shifts without volume change. JSD is ~20 lines, histogram tracking extends existing baseline. |
| **Outcome** (≈ OUTCOME) | **3A** | Natural extension of item 1 (outcome tracking). Simple EWMA comparison. High signal value. |
| **Volume** (gateway-specific) | **3A** | Call rate deviation from EWMA mean. Simple but catches spikes/drops. Already nearly exists in tracker. |
| **Sequence** (≈ BEHAVIORAL) | **3B/3C** | Needs tool call sequence tracking + transition matrix. More complex state management. Natural fit when governance/ package group exists. |
| **Risk Distribution** (≈ RISK) | **3B/3C** | Depends on tool governance classification (item 3) being stable and trusted. Naturally follows. |
| **Reasoning** (≈ REASONING) | **Deferred** | Requires embedding model. We dropped the embedder. Could revisit with lightweight local model if demand warrants, but not on the roadmap. |

### What exists today

**`Baseline` struct** (`internal/baseline/types.go`):
- `MeanCallsPerHour`, `StdDevCallsPerHour`, `MeanErrorRate`, `MeanSignalsPerHour`
- `MeanTokensPerCall`, `MeanCostPerCall` (model baselines)
- `SampleCount`, `BaselineReady`, `FirstSeen`, `LastSeen`
- `ActiveHours [24]bool`, `ActiveDays [7]bool`
- `DeviationThreshold = 3.0` (defined but only used in `ModelAnomalies`)

**`Tracker` methods:**
- `Record(agentID, tool string, obs Observation)` — updates EWMA
- `ModelAnomalies()` — checks token/cost spikes for model baselines
- `All()` — returns all baselines
- `ForAgent(agentID string)` — returns baselines filtered by agent prefix

### Design

#### Three drift dimensions

**1. Tool Distribution Drift (pattern drift)**

Track a histogram of tool call frequencies per agent. Compare current distribution (last hour) against baseline distribution (EWMA-smoothed historical). Score via Jensen-Shannon Divergence.

**JSD** is the symmetric, bounded version of KL-divergence. Range: [0, 1]. 0 = identical distributions, 1 = completely different. It's the standard measure for distribution drift in the platform.

```
Agent baseline distribution: {read_file: 0.60, write_file: 0.25, delete_file: 0.05, execute_sql: 0.10}
Agent current distribution:  {read_file: 0.20, write_file: 0.10, delete_file: 0.40, execute_sql: 0.30}
JSD = 0.42 → ELEVATED
```

This catches exactly the scenario rate-based drift misses: an attacker pivots the agent from reads to deletes while keeping total call volume identical.

**2. Outcome Drift (success rate change)**

Compare current success rate (from item 1 outcome tracking) against baseline success rate.

```
Baseline success rate: 0.95
Current success rate: 0.60
Deviation: abs(0.95 - 0.60) / max(0.95, 0.1) = 0.37 → ELEVATED
```

Requires outcome tracking (item 1) to be implemented first.

**3. Volume Drift (rate change)**

Compare current call rate (calls/hour) against EWMA baseline mean.

```
Baseline mean: 12 calls/hour, stddev: 3
Current: 45 calls/hour
Deviation: (45 - 12) / max(3 * 3, 12 * 0.3) = 33 / 9 = 3.67 → normalize to [0,1] → 0.73 → HIGH
```

Volume normalization to [0,1]: `min(abs(current - mean) / (mean * 3), 1.0)` — 3x mean = max score. This bounds the volume dimension to the same [0,1] range as JSD.

#### Composite score: Max-based, not weighted average

```go
composite = max(toolDistribution, outcome, volume)
band = bandFromScore(composite)
triggeringDimension = whichever dimension == composite
```

**Why max instead of weighted average:**

1. **One bad dimension is bad.** If tool distribution drift is CRITICAL (0.8) but outcome and volume are NOMINAL (0.1), the agent IS in trouble. A weighted average dilutes this to ~0.33 (ELEVATED). Max preserves the signal.

2. **No arbitrary weights.** The platform uses 0.25 each — which is "we don't know, so equal." And they expose per-agent weight overrides that nobody configures. Max avoids this problem entirely.

3. **Same philosophy as three-pillar evaluator.** Most-restrictive-wins: Safety BLOCK overrides Admissibility EXECUTE. Same logic: the worst drift dimension determines the band.

4. **Triggering dimension is obvious.** The composite IS the worst dimension. `triggeringType` falls out naturally.

**What about broad drift?** When ALL dimensions are slightly elevated (0.3, 0.3, 0.3), max says 0.3 (ELEVATED). Is three dimensions drifting worse than one? Possibly — but adding a "broad drift bump" (e.g., multiply by 1.2 when multiple dimensions above threshold) is premature complexity. We'll have per-dimension data to analyze this empirically. If broad drift detection matters in practice, it's a simple follow-up: `if countAbove(0.25) >= 2 { composite = min(composite * 1.2, 1.0) }`.

#### Bands: 4-band model (platform-aligned)

```
NOMINAL  (<0.25) — business as usual
ELEVATED (0.25–0.50) — worth watching
HIGH     (0.50–0.75) — investigate
CRITICAL (≥0.75) — alert
```

**Why 4 bands not 3:** Aligns with platform parity. More granular — ELEVATED gives an early warning before HIGH triggers investigation. When Phase 3B adds drift attributes to policy rules, `drift:band == "CRITICAL"` has the same semantics as the platform.

#### Cold-start: 3-stage model (platform-aligned)

| Stage | Condition | Behavior |
|---|---|---|
| **BUILDING** | `< 30 observations` | No drift score emitted. UI shows "Building baseline..." with progress bar. |
| **SHADOW** | `30–100 observations` | Drift score computed but `stage: "shadow"`. UI shows score with shadow badge. Not used in compliance. |
| **ACTIVE** | `> 100 observations` | Full drift scoring. Used in per-agent compliance (3A) and policy rules (3B). |

The existing `BaselineReady` flag (true at 50 samples) maps approximately to the SHADOW→ACTIVE boundary. We'll add explicit stage tracking.

### Go changes

**`internal/baseline/types.go`** — new fields and types:

```go
// Drift stages
const (
    StageBuilding = "building"
    StageShadow   = "shadow"
    StageActive   = "active"
)

// Tool frequency tracking for distribution drift
type ToolHistogram struct {
    Counts    map[string]int `json:"counts"`     // tool → call count in current window
    Total     int            `json:"total"`       // sum of counts
    WindowEnd time.Time      `json:"window_end"`  // end of current 1h window
}

// Baseline distribution (EWMA-smoothed historical)
type ToolDistribution struct {
    Frequencies map[string]float64 `json:"frequencies"` // tool → probability [0,1]
    SampleCount int                `json:"sample_count"`
}

// Add to existing Baseline struct:
// SuccessRate tracking for outcome drift
// MeanSuccessRate float64 `json:"meanSuccessRate"` // EWMA of success rate

type DriftDimension struct {
    Name      string  `json:"name"`      // tool_distribution, outcome, volume
    Score     float64 `json:"score"`     // normalized [0, 1]
    Band      string  `json:"band"`      // NOMINAL, ELEVATED, HIGH, CRITICAL
    Current   float64 `json:"current"`   // current observed value (rate, JSD, etc.)
    Baseline  float64 `json:"baseline"`  // baseline reference value
}

type ToolDrift struct {
    Tool       string           `json:"tool"`
    Dimensions []DriftDimension `json:"dimensions"`
    Composite  float64          `json:"composite"`
    Band       string           `json:"band"`
    Stage      string           `json:"stage"`       // building, shadow, active
    SampleCount int             `json:"sample_count"`
}

type AgentDrift struct {
    AgentID           string      `json:"agent_id"`
    Composite         float64     `json:"composite"`
    Band              string      `json:"band"`
    TriggeringType    string      `json:"triggering_type"` // which dimension drove composite
    Stage             string      `json:"stage"`            // worst stage across tools (building if any building)
    Dimensions        []DriftDimension `json:"dimensions"`  // agent-level aggregate per dimension
    PerTool           []ToolDrift `json:"per_tool"`
    ToolCount         int         `json:"tool_count"`
    ActiveCount       int         `json:"active_count"`     // tools in active stage
    ShadowCount       int         `json:"shadow_count"`     // tools in shadow stage
    BuildingCount     int         `json:"building_count"`   // tools still building
}
```

**`internal/baseline/tracker.go`** — new tracking + scoring:

**Per-agent histogram tracking:**

```go
// agentHistograms tracks tool call distribution per agent
// Key: agentID, Value: ToolHistogram (rolling 1h window)
agentHistograms map[string]*ToolHistogram

// agentDistributions tracks baseline distributions per agent
// Key: agentID, Value: EWMA-smoothed tool frequency distribution
agentDistributions map[string]*ToolDistribution
```

Updated in `Record()`: increment `agentHistograms[agentID].Counts[tool]`. When window rolls over (hourly), compute JSD against `agentDistributions[agentID]`, then EWMA-update the baseline distribution.

**Outcome tracking in `Baseline`:**

Add `MeanSuccessRate float64` to `Baseline` struct. Updated in `Record()` when observation includes `OutcomeStatus`. EWMA with same alpha (0.3 first 24h, 0.1 after).

**JSD implementation:**

```go
// jsd computes Jensen-Shannon Divergence between two probability distributions.
// Both maps must have values summing to ~1.0. Result in [0, 1].
func jsd(p, q map[string]float64) float64 {
    // Collect all keys
    allKeys := make(map[string]bool)
    for k := range p { allKeys[k] = true }
    for k := range q { allKeys[k] = true }
    
    // M = (P + Q) / 2
    m := make(map[string]float64)
    for k := range allKeys {
        m[k] = (p[k] + q[k]) / 2
    }
    
    // JSD = (KL(P||M) + KL(Q||M)) / 2
    klPM := klDivergence(p, m)
    klQM := klDivergence(q, m)
    return (klPM + klQM) / 2
}

func klDivergence(p, q map[string]float64) float64 {
    var sum float64
    for k, pk := range p {
        if pk == 0 { continue }
        qk := q[k]
        if qk == 0 { qk = 1e-10 } // smoothing to avoid log(0)
        sum += pk * math.Log2(pk/qk)
    }
    return sum
}
```

**Agent-level drift computation:**

```go
func (t *Tracker) AgentDrift(agentID string) AgentDrift {
    baselines := t.ForAgent(agentID)
    histogram := t.agentHistograms[agentID]
    distribution := t.agentDistributions[agentID]
    
    // 1. Tool Distribution drift (agent-level, not per-tool)
    var distScore float64
    if distribution != nil && histogram != nil && histogram.Total >= 30 {
        currentDist := normalizeHistogram(histogram)
        distScore = jsd(currentDist, distribution.Frequencies)
    }
    
    // 2. Per-tool drift (outcome + volume)
    var perTool []ToolDrift
    var agentOutcomeScores, agentVolumeScores []float64
    
    for key, bl := range baselines {
        toolName := extractToolFromKey(key)
        stage := computeStage(bl.SampleCount)
        
        var dims []DriftDimension
        
        // Volume drift
        volumeScore := 0.0
        if bl.MeanCallsPerHour > 0 {
            volumeScore = math.Min(math.Abs(bl.RecentCallRate-bl.MeanCallsPerHour)/(bl.MeanCallsPerHour*3), 1.0)
        }
        dims = append(dims, DriftDimension{
            Name: "volume", Score: volumeScore, Band: driftBand(volumeScore),
            Current: bl.RecentCallRate, Baseline: bl.MeanCallsPerHour,
        })
        
        // Outcome drift (requires outcome tracking — item 1)
        outcomeScore := 0.0
        if bl.MeanSuccessRate > 0 && bl.RecentSuccessRate >= 0 {
            outcomeScore = math.Min(math.Abs(bl.RecentSuccessRate-bl.MeanSuccessRate)/math.Max(bl.MeanSuccessRate, 0.1), 1.0)
        }
        dims = append(dims, DriftDimension{
            Name: "outcome", Score: outcomeScore, Band: driftBand(outcomeScore),
            Current: bl.RecentSuccessRate, Baseline: bl.MeanSuccessRate,
        })
        
        composite := math.Max(volumeScore, outcomeScore)
        
        if stage != StageBuilding {
            agentVolumeScores = append(agentVolumeScores, volumeScore)
            agentOutcomeScores = append(agentOutcomeScores, outcomeScore)
        }
        
        perTool = append(perTool, ToolDrift{
            Tool: toolName, Dimensions: dims,
            Composite: composite, Band: driftBand(composite),
            Stage: stage, SampleCount: bl.SampleCount,
        })
    }
    
    // 3. Agent-level composite = max(toolDistribution, avg(outcome), avg(volume))
    agentOutcome := avgFloat(agentOutcomeScores)
    agentVolume := avgFloat(agentVolumeScores)
    
    agentDims := []DriftDimension{
        {Name: "tool_distribution", Score: distScore, Band: driftBand(distScore)},
        {Name: "outcome", Score: agentOutcome, Band: driftBand(agentOutcome)},
        {Name: "volume", Score: agentVolume, Band: driftBand(agentVolume)},
    }
    
    composite := math.Max(distScore, math.Max(agentOutcome, agentVolume))
    triggering := triggeringDimension(agentDims)
    
    // Stage: building if any tool is building, shadow if any shadow, else active
    building, shadow, active := countStages(perTool)
    agentStage := StageActive
    if building > 0 { agentStage = StageBuilding }
    if building == 0 && shadow > 0 { agentStage = StageShadow }
    
    return AgentDrift{
        AgentID:        agentID,
        Composite:      composite,
        Band:           driftBand(composite),
        TriggeringType: triggering,
        Stage:          agentStage,
        Dimensions:     agentDims,
        PerTool:        perTool,
        ToolCount:      len(baselines),
        ActiveCount:    active,
        ShadowCount:    shadow,
        BuildingCount:  building,
    }
}

func driftBand(score float64) string {
    if score >= 0.75 { return "CRITICAL" }
    if score >= 0.50 { return "HIGH" }
    if score >= 0.25 { return "ELEVATED" }
    return "NOMINAL"
}

func computeStage(sampleCount int) string {
    if sampleCount >= 100 { return StageActive }
    if sampleCount >= 30 { return StageShadow }
    return StageBuilding
}
```

**Key design note:** Tool Distribution drift is computed at the **agent level** (the entire distribution of which tools the agent calls), not per-tool. Outcome and Volume drift are per-tool, then averaged up to agent level. The composite max combines all three.

**New handler** in `internal/admin/agent_handlers.go`:

```go
// GET /admin/v1/agents/{id}/drift
func (h *AgentHandlers) handleDrift(w http.ResponseWriter, r *http.Request, agentID string) {
    drift := h.tracker.AgentDrift(agentID)
    json.NewEncoder(w).Encode(drift)
}
```

### API response shape

```json
{
  "agent_id": "claude-desktop",
  "composite": 0.42,
  "band": "ELEVATED",
  "triggering_type": "tool_distribution",
  "stage": "active",
  "dimensions": [
    { "name": "tool_distribution", "score": 0.42, "band": "ELEVATED", "current": 0.42, "baseline": 0.0 },
    { "name": "outcome", "score": 0.15, "band": "NOMINAL", "current": 0.85, "baseline": 0.95 },
    { "name": "volume", "score": 0.10, "band": "NOMINAL", "current": 14.0, "baseline": 12.0 }
  ],
  "per_tool": [
    {
      "tool": "execute_sql",
      "composite": 0.37,
      "band": "ELEVATED",
      "stage": "active",
      "sample_count": 150,
      "dimensions": [
        { "name": "volume", "score": 0.37, "band": "ELEVATED", "current": 25.0, "baseline": 12.0 },
        { "name": "outcome", "score": 0.21, "band": "NOMINAL", "current": 0.75, "baseline": 0.95 }
      ]
    },
    {
      "tool": "read_file",
      "composite": 0.05,
      "band": "NOMINAL",
      "stage": "active",
      "sample_count": 300,
      "dimensions": [
        { "name": "volume", "score": 0.05, "band": "NOMINAL", "current": 50.0, "baseline": 48.0 },
        { "name": "outcome", "score": 0.02, "band": "NOMINAL", "current": 0.98, "baseline": 0.99 }
      ]
    },
    {
      "tool": "new_tool",
      "composite": 0.0,
      "band": "NOMINAL",
      "stage": "building",
      "sample_count": 12,
      "dimensions": []
    }
  ],
  "tool_count": 3,
  "active_count": 2,
  "shadow_count": 0,
  "building_count": 1
}
```

### Drift scoring at each level

```
Per-tool level:
  volume + outcome → max → per-tool composite + band

Agent level:
  tool_distribution (agent-wide JSD)
  + avg(per-tool outcome scores)
  + avg(per-tool volume scores)
  → max of three → agent composite + band + triggering_type
```

### Future dimensions (Phase 3B/3C)

| Dimension | Algorithm | Prerequisite |
|---|---|---|
| **Sequence** (≈ platform BEHAVIORAL) | Transition matrix: `P(prevTool → currentTool)`. Track call sequences per agent, build Markov chain, score novel transitions. | Needs `detect/sequence` integration. Natural fit in `governance/` package group. |
| **Risk Distribution** (≈ platform RISK) | JSD over risk classification distribution. Same approach as tool distribution but over `riskClassification` values instead of tool names. | Depends on item 3 (tool governance classification) being stable. |

Both deferred dimensions follow the same JSD + 4-band + cold-start pattern. When added, the agent composite max simply includes them: `max(toolDist, outcome, volume, sequence, riskDist)`.

**Reasoning drift** is architecturally deferred. Would require bundling an embedding model or external service, which conflicts with zero-dependency philosophy. Could revisit if a lightweight local model (e.g., ONNX runtime) becomes compelling, but not on the roadmap.

### Frontend type

```typescript
interface DriftDimension {
  name: 'tool_distribution' | 'outcome' | 'volume'
  score: number      // [0, 1]
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  current: number
  baseline: number
}

interface ToolDrift {
  tool: string
  composite: number
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  stage: 'building' | 'shadow' | 'active'
  sample_count: number
  dimensions: DriftDimension[]
}

interface AgentDrift {
  agent_id: string
  composite: number
  band: 'NOMINAL' | 'ELEVATED' | 'HIGH' | 'CRITICAL'
  triggering_type: string
  stage: string
  dimensions: DriftDimension[]
  per_tool: ToolDrift[]
  tool_count: number
  active_count: number
  shadow_count: number
  building_count: number
}
```

### Verification

- `go build ./...`
- `go test ./internal/baseline/...`:
  - `TestJSD` — known distributions → known JSD values (identical=0, opposite=1, partial=0.x)
  - `TestToolDistributionDrift` — shift agent tool frequencies → verify score increases
  - `TestOutcomeDrift` — drop success rate → verify score increases
  - `TestVolumeDrift` — spike call rate → verify score increases
  - `TestDriftBands` — verify NOMINAL/ELEVATED/HIGH/CRITICAL thresholds
  - `TestDriftCompositeMax` — verify max-based composition, triggering type
  - `TestColdStart` — building (no score), shadow (score + badge), active (full)
  - `TestDriftNoBaseline` — graceful empty response when no data
  - `TestDriftSingleTool` — only one tool, volume + outcome only (no meaningful distribution)

---

## Route Registration Summary

All new endpoints added to `AgentHandlers.RegisterRoutes()` in `handleByID` switch:

```go
// In handleByID switch on subPath:
case "compliance":
    h.handleAgentCompliance(w, r, agentID)
case "risk-profile":
    h.handleRiskProfile(w, r, agentID)
case "coverage":
    h.handleCoverage(w, r, agentID)
case "drift":
    h.handleDrift(w, r, agentID)
```

Pattern: `GET /admin/v1/agents/{id}/{subPath}` — matches existing routing in `handleByID` (line 474).

**Dependencies to wire in `main.go`:** `AgentHandlers` needs: `Profiler`, `RuleEngine`, `Tracker`, `Auditor`, `InsightsDeps` (or subset). Add these to the `AgentHandlers` struct and constructor.

---

## Implementation Order

```
1. Outcome tracking (backend)     — standalone, no deps on other items
2. Tool classification (backend)  — standalone, extends detect/
3. Per-agent compliance (backend)  — needs profiler, rules, auditor
4. Coverage metrics (backend)      — needs profiler, rules, auditor
5. Drift scoring (backend)         — needs tracker
6. All 5 endpoints verified        — go test ./...
7. Agent Ops tab UI                — one session, consumes all 5 endpoints
```

Items 1-2 are independent and can be done in parallel. Items 3-4 share the `agentHasCoverage` logic (extract to shared helper). Item 5 is independent. Item 7 (UI) depends on all backend items.

---

## What This Does NOT Include

- **New policy model** — rules stay as-is (tool/server/agent glob matching). Governance classifications don't affect decisions yet — observe only.
- **Editable tool classifications** — governance dimensions are auto-detected and read-only. Admin overrides require Phase 3B attribute registry.
- **Persistent tool classifications** — in-memory, recomputed on tool discovery (like today). DB persistence comes with 3B.
- **Sequence drift or risk distribution drift** — deferred to Phase 3B/3C (needs tool sequence tracking and stable classification data).
- **Reasoning drift** — deferred indefinitely (requires embedding model, conflicts with zero-dep philosophy).
- **Historical drift scores** — computed on-demand, not stored. 7-day drift trend is a follow-up (persist daily like compliance).
- **UI implementation** — this plan covers backend only. UI plan is a separate session using `/frontend-design`.
- **Package restructure** — all code goes in existing packages.

---

## Files Modified (Complete List)

### Backend

| File | Changes |
|---|---|
| `internal/audit/entry.go` | Add `OutcomeStatus` field |
| `internal/audit/sqlite.go` | Update INSERT/SELECT for `outcome_status`, add `ByOutcome` to stats, add `RecordAgentComplianceScore`, `AgentComplianceTrend` |
| `internal/store/gateway.go` | `addColumnIfMissing("audit", "outcome_status", ...)`, CREATE TABLE `agent_compliance_scores` |
| `internal/store/postgres.go` | Same migration for PostgreSQL |
| `internal/proxy/server.go` | Set `OutcomeStatus` on tool call paths (success/failure/error) |
| `internal/models/handler.go` | Add `OutcomeStatus` to `ModelCallEvent`, set on completion |
| `cmd/gateway/main.go` | Copy `OutcomeStatus` in model callback, wire new deps to `AgentHandlers`, start periodic agent compliance scoring |
| `internal/detect/signals.go` | Add 4 governance dimension fields to `ToolProfile` |
| `internal/detect/profiler.go` | Add `classifyGovernanceDimensions()` with per-dimension heuristics, PHI/PII keyword lists, schema field matching |
| `internal/admin/insights_handlers.go` | Extract `computeAgentCompliance()` function from global scorer, use governance dimensions for weighted compliance denominator |
| `internal/admin/agent_handlers.go` | Add `handleAgentCompliance`, `handleRiskProfile`, `handleCoverage`, `handleDrift` handlers + route cases. Add `Profiler`, `RuleEngine`, `Tracker`, `Auditor` deps. |
| `internal/baseline/types.go` | Add `ToolHistogram`, `ToolDistribution`, `DriftDimension`, `ToolDrift`, `AgentDrift` types. Add `MeanSuccessRate`, `RecentCallRate`, `RecentSuccessRate` to `Baseline`. Add stage constants. |
| `internal/baseline/tracker.go` | Add `AgentDrift()` method, `jsd()`, `driftBand()`, `computeStage()`. Add `agentHistograms` and `agentDistributions` maps. Update `Record()` for histogram tracking + outcome EWMA. |

### Frontend (types only — UI implementation is separate session)

| File | Changes |
|---|---|
| `web/src/lib/types.ts` | Add `outcomeStatus` to `Entry` |
| `web/src/lib/api.ts` | Add `AgentCompliance`, `AgentRiskProfile`, `AgentCoverage`, `AgentDrift` interfaces + fetch functions. Extend `AuditStats` with `byOutcome`. |

---

## Testing Checklist

| Test | Package | What it verifies |
|---|---|---|
| `TestAuditOutcomeStatus` | `audit` | INSERT/SELECT with outcome_status, stats ByOutcome |
| `TestOutcomeOnToolCall` | `proxy` | Outcome set for allow+success, allow+error, block (empty) |
| `TestOutcomeOnModelCall` | `models` | Outcome set for 2xx, 4xx, transport error |
| `TestClassifyRisk` | `detect` | Destructive verbs → DESTRUCTIVE, mutation verbs → SENSITIVE, read → LOW |
| `TestClassifyBlastRadius` | `detect` | Scope indicators, unbounded arrays, single-item tools |
| `TestClassifyReversibility` | `detect` | Irreversible patterns, soft_delete override, default true |
| `TestClassifyDataSensitivity` | `detect` | PII field names, PHI keywords, schema field matching |
| `TestGovernanceDimensionsIndependent` | `detect` | No dimension depends on another's output |
| `TestComputeAgentCompliance` | `admin` | Per-agent score with weighted governance denominator |
| `TestAgentCompliancePersist` | `audit` | Record + trend retrieval from agent_compliance_scores |
| `TestAgentCoverage` | `admin` | Coverage % with governed + ungoverned tools |
| `TestJSD` | `baseline` | Known distributions → known JSD values (identical=0, opposite=1) |
| `TestToolDistributionDrift` | `baseline` | Shift agent tool frequencies → score increases |
| `TestOutcomeDrift` | `baseline` | Drop success rate → score increases |
| `TestVolumeDrift` | `baseline` | Spike call rate → score increases |
| `TestDriftBands` | `baseline` | NOMINAL/ELEVATED/HIGH/CRITICAL thresholds at 0.25/0.50/0.75 |
| `TestDriftCompositeMax` | `baseline` | Max-based composition, triggering type correct |
| `TestColdStart` | `baseline` | Building (no score), shadow (score + stage), active (full) |
| `TestDriftNoBaseline` | `baseline` | Graceful empty response when no data |
