# Server Detail: Config/Ops Tab Split

**Status:** Plan  
**Date:** 2026-12-22  
**Depends on:** Phase 3A backend ✅, SectionHeader border-b ✅

---

## Goal

Split the flat server detail panel into Configuration and Operations tabs, matching the Agent and Provider detail patterns. Add governance observability data that's already available but not surfaced.

---

## Current State

Flat panel with:
- Header: status badge, name, era, auth type, latency, error rate, circuit state, action buttons
- Tools (N): chip grid grouped by operational risk (CRITICAL/HIGH/MEDIUM/LOW)
- Connection History: last 5 events

**Problems:**
- Tools (governance setup) and connection events (operational monitoring) are mixed
- No per-server governance coverage metric
- No per-server call activity stats
- No per-server risk profile distribution (like Agent Ops has)
- No agent access visibility ("who calls this server?")
- Connection history has no description

---

## Proposed Tab Split

### Shared Header (above tabs)

Always visible regardless of tab:

```
[connected] filesystem                               Edit  Block All  Remove
modern · default (4) · 390ms avg · 17% err
```

Keep existing: status badge, server name, era badge, auth type badge, latency, error rate. These are identity + at-a-glance health.

### Configuration Tab

What this server provides and how it's set up. The governance SETUP surface.

**Section 1: Server Identity**
Key-value rows: transport, URL/command, era, auth type, MCP header mode, cost per call.
Description: "Connection settings for this upstream server."
Data: from SSE init / gateway store.

**Section 2: Tools (N)**
Existing chip grid grouped by risk — CRITICAL → HIGH → MEDIUM → LOW.
Each chip: tool name, MCP annotations, governed/ungoverned badge, classification label.
Click → ToolPopup (block/hide/acknowledge/add rule).
Description: "Discovered tools grouped by risk classification. Click a tool to manage governance."
Data: from SSE init tools.

**Section 3: Agent Access**
Which agents have access to this server (from agent configs that list this server in `allowedServers`, or all agents if no restrictions).
Compact list: agent name + archetype badge.
Description: "Agents with access to this server's tools."
Data: from `fetchAgentConfigs()`, filter by `hasServerAccess(serverName)`.

### Operations Tab

Is this server healthy and behaving normally? The governance MONITORING surface.

**Section 1: Health Metrics (strip)**
Stats strip at top of ops tab (same pattern as Agent Ops compliance strip):
- Status (connected/error) with colored dot
- Avg latency (ms)
- Error rate (%)
- Circuit state (closed/half_open/open)
- Reconnects (count)

Data: all from SSE `Server` object in gateway store.

**Section 2: Risk Profile (distribution bars)**
Same distribution bar pattern as Agent Ops Risk Profile — but scoped to this server's tools only:
- Risk Classification bar (DESTRUCTIVE → SENSITIVE → LOW)
- Blast Radius bar (CRITICAL → HIGH → MEDIUM → LOW)
- Data Sensitivity bar (PHI → PII → MINIMAL)
- Irreversible count + authority required count

Description: "Governance classification of tools on this server."
Data: from SSE init tools (ToolProfile has governance dimensions from Phase 3A).

**Section 3: Governance Coverage**
Per-server coverage: what % of this server's tools are governed.
- Coverage % with progress bar
- High-risk coverage (DESTRUCTIVE + SENSITIVE)
- Ungoverned high-risk count → Sheet slide-in
- Compliance improvement estimate

Description: "Percentage of this server's tools with governance rules."
Data: computed client-side from tools + rules (same logic as agent coverage, but filtered to this server).

**Section 4: Call Activity (24h)**
Per-server call stats using `fetchAuditStats` with server filter.
- Total calls
- Activity bars: Allowed / Blocked / Errors (same ActivityBar component)
- Outcomes: SUCCESS / FAILURE / ERROR
- Signals: PII / Credentials / Destructive counts
- Hourly activity chart (if ≥2 hours of data)

Description: "Tool call decisions for all agents calling this server."
Data: `fetchAuditStats(from24h, undefined, serverName)` — needs `server` filter param added to audit stats.

**Section 5: Top Callers**
Which agents are calling this server most, with call counts.
Description: "Agents with the most tool calls to this server."
Data: from audit stats `byAgent` (when server-filtered).

**Section 6: Connection History**
Existing timeline, improved:
- Description added: "Connection events — connects, disconnects, idle timeouts, circuit state changes."
- Show all events (not just 5) with "View full history →" link scrolling to Activity page

Data: from `server.events` (SSE).

---

## Backend Changes Needed

| Change | Why | Complexity |
|---|---|---|
| Add `server` filter param to `GET /admin/v1/audit/stats` | Per-server call activity in Ops tab | Small — same pattern as agent filter |

That's it — one small backend addition. Everything else uses data already in SSE/gateway store or computed client-side.

---

## Layout

### Configuration Tab
```
┌─────────────────────────────────────────────────────────┐
│ Server Identity                                         │
│ Connection settings for this upstream server.           │
│─────────────────────────────────────────────────────────│
│ Transport    http                                       │
│ URL          http://localhost:3001/mcp                   │
│ Era          modern                                     │
│ Auth         bearer                                     │
│ Cost/call    $0.00                                      │
├─────────────────────────────────────────────────────────┤
│ Tools (18)                                              │
│ Discovered tools grouped by risk. Click to manage.      │
│─────────────────────────────────────────────────────────│
│ CRITICAL (3)                                            │
│ [edit_file ⚠D IK EXEC] [delete_dir ⚠D IK DELETE] ...  │
│ HIGH (5)                                                │
│ [write_file ⚠D IK WRITE] ...                           │
│ MEDIUM (9)                                              │
│ [search_files RO IK READ] ...                           │
│ LOW (1)                                                 │
│ [list_allowed_dirs RO IK READ]                          │
├─────────────────────────────────────────────────────────┤
│ Agent Access                                            │
│ Agents with access to this server's tools.              │
│─────────────────────────────────────────────────────────│
│ claude-code    user_embedded                             │
│ curl-local     autonomous                                │
└─────────────────────────────────────────────────────────┘
```

### Operations Tab
```
┌─────────────────────────────────────────────────────────┐
│ ● connected   390ms avg   17% err   closed   4 reconn  │ ← health strip
├──────────────────────────┬──────────────────────────────┤
│ Risk Profile       18    │ Governance Coverage     60%  │
│ Governance classif...    │ % of tools with rules        │
│────────────────────────  │──────────────────────────────│
│ Risk Classification      │ 11 of 18 governed            │
│ ████████████░░░░         │ High-risk: 5 of 8 (63%)     │
│ DEST 3 · SENS 5 · LOW 10│                              │
│                          │ ⚠ 3 ungoverned high-risk    │
│ Blast Radius             │ ▸ View 3 ungoverned tools   │
│ ████████░░░░░░░░         │                              │
│ CRIT 3 · HIGH 5 · ...   │ Checks:                      │
│                          │ ✓ Auth  ✓ Baselines  ...     │
│ Data Sensitivity         │                              │
│ ██████████████████░      │                              │
│ MIN 17 · PII 1          │                              │
├──────────────────────────┴──────────────────────────────┤
│ Call Activity (24h)                      142 calls      │
│ Tool call decisions for all agents on this server.      │
│─────────────────────────────────────────────────────────│
│ ▁▂▃▅▇█▇▅▃▂▁▁▁▁▁▂▃▅▇▆▅▃  hourly                       │
│ Tool calls  142                                         │
│ ████████████████████░░░░  Allowed 128 · Blocked 8 ...  │
│ Outcomes  SUCCESS 128 · FAILURE 8 · ERROR 6             │
│ Signals  PII 2 · Credentials 1                          │
├──────────────────────────┬──────────────────────────────┤
│ Top Callers              │ Connection History            │
│ Agents calling this srv  │ Connects, disconnects, ...   │
│──────────────────────────│──────────────────────────────│
│ claude-code    89 calls  │ ● 27s ago  connected  18    │
│ curl-local     53 calls  │ · 45m ago  idle closed      │
│                          │ · 1h ago   idle closed       │
└──────────────────────────┴──────────────────────────────┘
```

---

## Implementation Order

1. **Backend:** Add `server` filter to audit stats (same pattern as agent filter)
2. **Tab structure:** Add DetailTabBar to ServerDetail, split existing content
3. **Config tab:** Server Identity section (new) + existing tools + Agent Access section (new)
4. **Ops tab:** Health strip + Risk Profile (reuse DistributionBar) + Coverage + Activity + Top Callers + Connection History
5. **Polish:** descriptions on all sections, empty states, responsive

---

## Components to Reuse from Agent Ops

- `DistributionBar` — risk/blast/data bars (already exported from AgentOpsCards)
- `ActivityBar` — stacked bar for call decisions
- `HourlyChart` — 24-bar mini chart
- `SectionHeader` with border-b (global)

These should be extracted to a shared location if not already importable.

---

## What This Does NOT Include

- Server-to-server latency comparison (fleet view — Phase 4)
- Historical latency trends (needs baseline persistence — future)
- Tool annotation editing (MCP spec compliance — separate effort)
- Server health alerts (exists in alerts system, not in this UI)
