# Phase 3A UI: Agent Operations Tab Redesign

**Status:** Draft v3 — revised with governance-expert lens  
**Date:** 2026-12-22  
**Depends on:** Phase 3A backend ✅ complete, Step 2.5 ✅ complete  
**Blocks:** Phase 3B (admins need to see governance data before we add policy complexity)

---

## Goal

Redesign the Agent Operations tab from a session-only stats view into a governance operations dashboard that answers five questions:

1. **"Is this agent safe to operate?"** — compliance + risk exposure
2. **"Is something changing?"** — drift with attribution
3. **"What should I fix first?"** — prioritized coverage gaps with improvement estimates
4. **"What happened?"** — unified activity patterns with error correlation
5. **"What's the structural risk?"** — tool classification reference

**Design reference:** Recall tenant console Monitoring tab for layout patterns. But the gateway has richer data — cross-protocol visibility, server health correlation, cost data — so we go further than the platform.

---

## Design Principles

1. **Answers, not data.** "2 DESTRUCTIVE tools with PHI data are ungoverned" > "71% coverage." Every section should answer a question, not display a metric.

2. **Status at a glance, detail on demand.** Compliance band visible in agent list row. Drift composite in card header. Per-tool tables on expand only.

3. **Distribution bars, not tables.** Risk profile as colored segment bars. Tables are reference — bars are insight.

4. **Hierarchy by urgency.** Top = health status (always visible). Row 1 = what's changing + what's exposed. Row 2 = what happened + structural risk. Row 3 = cost + historical trend.

5. **Progressive disclosure for drift.** BUILDING → progress only. SHADOW → scores with badge. ACTIVE → full composite with attribution.

6. **Actionable guidance.** "Add rules for execute_sql → estimated +120 compliance points" turns a dashboard into a decision tool.

---

## Agent List Enhancement

Add compliance band badge to each agent row in the master list:

```
claude-desktop          DEGRADED ▼   142 calls
auto-discovered · user_embedded

pipeline-bot            HEALTHY  ─    89 calls
dashboard · autonomous

new-agent               ·····        3 calls
auto-discovered · autonomous
```

- Band badge: small colored pill (HEALTHY=green, DEGRADED=amber, AT_RISK=orange, CRITICAL=red)
- Trend arrow: ▲ improving, ─ stable, ▼ declining (computed from last 3 days of trend data)
- New agents without data show dots (building)
- Operators scan 10 agents, instantly spot who needs attention

**Backend:** Add `compliance_band` and `compliance_trend_direction` to `GET /admin/v1/agents` list response, populated from latest `agent_compliance_scores` rows.

---

## Operations Tab Layout

### Ops Tab Header: Compliance Score (always visible at top)

The primary health metric — first thing the operator sees, not buried in a card.

```
┌──────────────────────────────────────────────────────────────────┐
│  725 / 1000   DEGRADED ▼                                        │
│  Tool Gov 280/400 · Signal Safety 270/300 · Ops Ready 175/300   │
└──────────────────────────────────────────────────────────────────┘
```

- Large score + band badge + trend arrow
- 3 pillar scores as compact inline text (not bars — this is a summary header, detail is in Row 3)
- Sticky or prominent position — doesn't scroll away easily
- Data: `fetchAgentCompliance(agentId)`

---

### Row 1 (2-column): Drift + Coverage — "What's changing? What's exposed?"

The two most operationally urgent signals side by side.

**Left: Behavioral Drift**

Whether the agent's behavior pattern is changing — with attribution explaining WHY.

```
┌─────────────────────────────────────────────────┐
│ Behavioral Drift               ACTIVE  ELEVATED │
│                                                  │
│ Composite: 0.42  triggered by tool_distribution  │
│                                                  │
│ Tool Distribution  ████████░░  0.42  ELEVATED    │
│   ↑ delete_file +35%  ↓ read_file −30%          │
│ Outcome            ███░░░░░░░  0.15  NOMINAL     │
│ Volume             ██░░░░░░░░  0.10  NOMINAL     │
│                                                  │
│ 2 of 3 tools active · 1 building                │
│                                        per-tool → │
└─────────────────────────────────────────────────┘
```

**Key improvement: Drift attribution.** When tool_distribution is ELEVATED+, show the top 2-3 tools that shifted most (biggest absolute frequency delta between current histogram and baseline distribution). "↑ delete_file +35% ↓ read_file −30%" instantly explains the JSD spike. No attribution needed when NOMINAL.

**Progressive disclosure by stage:**
- **BUILDING (< 30 obs):** "Building baseline... 12/30 observations" with progress bar. No scores.
- **SHADOW (30-100):** Dimension scores with `shadow` badge. "Shadow — not yet used in compliance."
- **ACTIVE (100+):** Full display — composite, all dimensions, attribution, triggering dimension.

Per-tool breakdown on "per-tool →" expand.

**Backend addition needed:** Add top movers (tool name + frequency delta) to `GET /admin/v1/agents/{id}/drift` response. Computed from `agentHistograms[current]` vs `agentDistributions[baseline]` — the data already exists in the tracker.

Data: `fetchAgentDrift(agentId)`, 60s poll.

**Right: Governance Coverage**

What's ungoverned — prioritized by risk, with improvement estimates.

```
┌─────────────────────────────────────────────────┐
│ Governance Coverage                        71%  │
│ ██████████████░░░░░░  10 of 14 governed         │
│ CRITICAL tools: 2 of 4 covered (50%)            │
│                                                  │
│ ⚠ Ungoverned high-risk:                         │
│   execute_sql   DESTRUCTIVE · PHI · database     │
│   drop_table    DESTRUCTIVE · MINIMAL · database │
│   → Add rules → est. +120 compliance points     │
│                                                  │
│ Checks:                                          │
│ ✓ Baselines  ✓ Auth  ✕ Budget  ✓ Scoped         │
└─────────────────────────────────────────────────┘
```

**Key improvements:**

1. **Risk-weighted coverage line.** "CRITICAL tools: 2 of 4 covered (50%)" alongside the overall 71%. The overall % means nothing without risk weighting. If 100% of LOW tools are covered but 0% of CRITICAL tools are covered, that's a governance failure despite 80% overall.

2. **Data sensitivity in ungoverned list.** Each ungoverned tool shows its governance dimensions inline — "DESTRUCTIVE · PHI" is a much louder alarm than just "CRITICAL." An ungoverned DESTRUCTIVE tool with PHI data is a compliance emergency in healthcare.

3. **Compliance improvement estimate.** "Add rules → est. +120 compliance points" computed from: these 2 tools have governance weight 3 each (DESTRUCTIVE), adding them to the governed numerator would increase Tool Governance pillar by ~120 points. The math: `(6 additional weight / total weight) * 400`. This turns the coverage card from informational to a decision tool.

4. **Ops checks embedded.** Moved from compliance card to coverage — these are operational readiness checks, not compliance score components (conceptually they feed compliance, but the actionable framing is "operational readiness").

**Backend addition needed:** Add `risk_weighted_coverage` (coverage of CRITICAL/HIGH tools specifically) and `estimated_improvement` to `GET /admin/v1/agents/{id}/coverage` response.

Data: `fetchAgentCoverage(agentId)` + ops checks from `fetchAgentCompliance(agentId)`.

---

### Row 2 (2-column): Activity + Risk Profile — "What happened? What's the landscape?"

**Left: Unified Activity (24h)**

Tool calls AND model calls unified, with hourly pattern and error correlation.

```
┌─────────────────────────────────────────────────┐
│ Activity (24h)                      242 calls   │
│                                                  │
│ ▁▂▃▃▅▇█▇▅▃▂▁▁▁▁▁▁▂▃▅▇▆▅▃  hourly (errors red) │
│                                                  │
│ Tool calls    Model calls                        │
│ 153 total     89 total                           │
│ ■ Allow 142   ■ Allow 85                         │
│ ■ Block 8     ■ Block 3                          │
│ ■ Defer 3     ■ Error 1                          │
│                                                  │
│ Outcomes: SUCCESS 227 · FAILURE 11 · ERROR 4     │
│ Signals: PII 3 · Credentials 1                   │
│                                                  │
│ ⚡ 3 ERRORs correlate with database (circuit OPEN)│
└─────────────────────────────────────────────────┘
```

**Key improvements:**

1. **Hourly activity mini-chart.** 24 bars showing call volume by hour, errors overlaid in red. Reveals patterns: spikes, quiet hours, sudden drops. Rendered as inline CSS bars (no chart library — 24 `div` elements with proportional height).

2. **Unified tool + model activity.** One card, two columns. The agent's full picture — not artificially split. If model spend spiked while tool blocks increased, the correlation is visible.

3. **Error ↔ server correlation.** When ERROR outcomes are high, check if the corresponding server has circuit OPEN or health degraded. Show inline: "3 ERRORs correlate with database (circuit OPEN)." This tells the operator "it's the server, not the agent" — a unique gateway insight the platform can't offer.

**Backend additions needed:**
- Add `agent` filter to `GET /admin/v1/audit/stats` (for agent-scoped 24h stats + hourly activity)
- Error-server correlation: computed client-side by cross-referencing error entries' `server` field with server circuit states from the existing SSE init data

Data: `fetchAuditStats` with agent filter + SSE feed for server state.

**Right: Risk Profile**

Structural risk landscape — what kind of tools this agent can access.

```
┌─────────────────────────────────────────────────┐
│ Risk Profile                          14 tools  │
│                                                  │
│ Risk Classification                              │
│ ████████████████░░░░  LOW 8 · SENS 4 · DEST 2   │
│                                                  │
│ Blast Radius                                     │
│ ████████████░░░░░░░░  L 6 · M 4 · H 3 · C 1    │
│                                                  │
│ Data Sensitivity                                 │
│ ████████████████████░  MIN 11 · PII 2 · PHI 1   │
│                                                  │
│ 4 irreversible · 2 require authority (ALWAYS)    │
│                                       all tools → │
└─────────────────────────────────────────────────┘
```

**Improvement over v2:** Three distribution bars instead of two — added Data Sensitivity as its own bar. PHI/PII tools are a compliance hotspot that deserves visual prominence, not a text footnote.

Reversibility and authority as compact summary line. Full per-tool table on "all tools →" expand.

Data: `fetchAgentRiskProfile(agentId)`.

---

### Row 3 (2-column): Compliance Trend + Model Cost — "Historical performance"

**Left: Compliance Trend (7 days)**

How the agent's governance health has tracked over time.

```
┌─────────────────────────────────────────────────┐
│ Compliance Trend                                 │
│                                                  │
│  900 ┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄ HEALTHY           │
│      │          ___---___                        │
│  700 │    __---         ___                      │
│      │ --                   --___                │
│  500 ┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄ DEGRADED          │
│      │                              --           │
│  300 │                                           │
│  200 ┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄ AT_RISK           │
│       16  17  18  19  20  21  22                 │
│                                                  │
│  Pillar breakdown:                               │
│  Tool Gov   ████████░░  280/400                  │
│  Signal     █████████░  270/300                  │
│  Ops Ready  ███████░░░  175/300                  │
└─────────────────────────────────────────────────┘
```

- Inline SVG area chart with 3 dashed threshold lines at 800/500/200 (HEALTHY/DEGRADED/AT_RISK boundaries — matches platform pattern)
- 7 data points, area fill colored by current band
- 3 pillar breakdown bars below the chart
- Data: `fetchAgentCompliance(agentId)`, 60s poll

**Right: Model Cost & Usage (24h)**

Existing model usage data, enhanced with budget context.

```
┌─────────────────────────────────────────────────┐
│ Model Cost (24h)                                 │
│                                                  │
│ Spend: $0.42 / $5.00 daily budget        8%     │
│ ████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░  │
│                                                  │
│ 89 calls · 125k input / 32k output tokens        │
│                                                  │
│ Top Models                                       │
│ gpt-4o          45 calls    $0.12                │
│ claude-sonnet   38 calls    $0.08                │
│ ollama/llama     6 calls    $0.00                │
└─────────────────────────────────────────────────┘
```

**Improvement:** When budget is configured, show spend vs budget with progress bar. "8% of daily budget" is immediately meaningful. When no budget, show raw cost only.

Data: `fetchModelUsageSummary({ agent: agentId })` + budget from agent config (already in agent detail).

---

### Expandable Detail Sections (below rows, on demand)

**Per-Tool Drift Table** — via "per-tool →" in Drift card:

```
Tool            Composite  Band      Stage     Samples
execute_sql     0.37       ELEVATED  active    150
read_file       0.05       NOMINAL   active    300
new_tool        —          —         building  12/30
```

**Per-Tool Risk Table** — via "all tools →" in Risk Profile card:

```
Tool            Server    Risk         Blast   Rev  Data     Authority
delete_record   database  DESTRUCTIVE  HIGH    ✕    MINIMAL  ALWAYS
execute_sql     database  SENSITIVE    MEDIUM  ✓    MINIMAL  NONE
send_email      comms     SENSITIVE    LOW     ✓    PII      COND.
get_patient     medical   LOW          LOW     ✓    PHI      NONE
```

Dimension values as color-coded badges. Sorted by risk (DESTRUCTIVE first). Only one expandable open at a time.

---

## Page-Level Stats Strip

Governance-focused fleet health indicators:

| Stat | Source |
|---|---|
| **Agents** | Total count |
| **Healthy** | Count with band HEALTHY (green) |
| **At Risk** | Count with band AT_RISK or CRITICAL (red accent if > 0) |
| **Avg Coverage** | Average governance coverage % across all agents |

Data: Requires `GET /admin/v1/agents/governance-summary` or computed from agent list compliance bands.

---

## Backend Additions Needed

| Change | Why | Complexity |
|---|---|---|
| `compliance_band` + `compliance_trend_direction` on `GET /admin/v1/agents` list | List row badges without N+1 calls | Small — query latest `agent_compliance_scores` per agent |
| `agent` filter on `GET /admin/v1/audit/stats` | Activity card needs 24h stats scoped to one agent | Small — add `AgentID` to `StatsFilter`, filter in SQL |
| `top_movers` on `GET /admin/v1/agents/{id}/drift` | Drift attribution — which tools shifted | Medium — compute freq deltas from histogram vs distribution |
| `risk_weighted_coverage` + `estimated_improvement` on coverage response | Risk-weighted coverage line + compliance improvement estimate | Small — computed from existing profiler + weight data |
| `data_sensitivity` on ungoverned tools in coverage response | PHI/PII flags on ungoverned list | Small — already on ToolProfile from 3A |
| Optional: `GET /admin/v1/agents/governance-summary` | Page stats strip aggregate | Small |

---

## Component Breakdown

| Component | What | Approx lines |
|---|---|---|
| `OpsHeader` | Compliance score + band + trend arrow + 3 pillar inline | ~40 |
| `DriftCard` | Progressive stage, 3 dimensions, attribution (top movers), expand link | ~130 |
| `CoverageCard` | Risk-weighted %, ungoverned list with dimensions, improvement estimate, ops checks | ~120 |
| `ActivityCard` | Hourly mini-chart, unified tool+model counts, outcomes, error-server correlation | ~140 |
| `RiskProfileCard` | 3 distribution bars, compact summary, expand link | ~90 |
| `ComplianceTrendChart` | Inline SVG area chart with threshold lines | ~80 |
| `ModelCostCard` | Spend vs budget bar, tokens, top models | ~70 |
| `HourlyChart` | 24-bar inline chart with error overlay | ~50 |
| `DistributionBar` | Reusable colored segment bar | ~40 |
| `PerToolDriftTable` | Expandable drift detail | ~60 |
| `PerToolRiskTable` | Expandable classification detail | ~80 |
| Agent list band badge + trend arrow | List row enhancement | ~20 |

Total: ~920 lines of new component code.

---

## Implementation Order

1. **Backend additions** — compliance on agent list, agent filter on stats, drift top_movers, coverage enhancements
2. **Agent list badges** — compliance band + trend arrow in list rows
3. **Ops header** — compliance score + band at top of Ops tab
4. **Coverage Card** — most actionable section (ungoverned tools + improvement estimates)
5. **Activity Card** — unified tool+model, hourly chart, error correlation
6. **Drift Card** — progressive disclosure + attribution
7. **Risk Profile Card** — 3 distribution bars
8. **Compliance Trend Chart** — inline SVG with thresholds
9. **Model Cost Card** — budget context
10. **Expandable detail tables** (per-tool drift, per-tool risk)
11. **Page stats strip** — fleet governance health
12. **Polish** — loading skeletons, empty states, responsive

---

## What This Does NOT Include

- **Configuration changes from Ops tab** — read-only. Creating rules happens on the Rules page.
- **Full-page charts with date pickers** — 7-day inline SVG chart only. Historical deep-dives are Phase 4.
- **Drill-down modals** — expandable sections inline, not modal popups.
- **Real-time SSE-driven drift** — 60s poll, not SSE. Optimization for later.
- **Cross-agent comparison** — per-agent only. Fleet views are Phase 4.
- **Flip card animations** — view toggles and expandable sections, not flips.

---

## Success Criteria

- [ ] Agent list rows show compliance band + trend arrow (scan 10 agents, spot problems instantly)
- [ ] Ops tab header shows compliance score + band prominently
- [ ] Row 1: Drift with attribution (which tools shifted) + Coverage with risk-weighted %, improvement estimates, PHI/PII flags
- [ ] Row 2: Unified activity (tool+model) with hourly chart + error-server correlation. Risk profile with 3 distribution bars.
- [ ] Row 3: Compliance trend (SVG chart with band thresholds) + Model cost with budget context
- [ ] Per-tool detail tables available on expand
- [ ] All data persists across page refresh (API-backed)
- [ ] Progressive drift disclosure by stage (BUILDING/SHADOW/ACTIVE)
- [ ] Page stats strip shows fleet governance health
- [ ] Empty/building states handled
- [ ] TypeScript compiles clean
