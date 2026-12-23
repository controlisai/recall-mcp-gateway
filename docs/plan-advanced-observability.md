# Advanced Observability, Behavioral Intelligence & Runtime Evals

**Status:** Draft — refining  
**Date:** 2026-12-23  
**Depends on:** Phase 3A (governance observability — shipped)  
**Blocks:** Phase 3B (attribute-based policy engine)  
**Related:** `plan-phase-3a-governance-observability.md`, `plan-platform-consolidation.md`

---

## Goal

Evolve the gateway from a governance enforcement point into a **runtime evaluation engine** for AI agents — adding behavioral drift dimensions, structural safety rails, surfacing hidden detection capabilities, and introducing governance evals that answer questions no other system in the architecture can: "Are my agents behaving well? Are my rules working? Where is sensitive data flowing?"

---

## Context

Phase 3A shipped 3 drift dimensions (tool distribution, outcome, volume), compliance scoring, governance coverage, and risk profiles. But the backend has ~10 detection features that are completely invisible to dashboard users (alerts, workflows, error correlation, data flow tracking, argument diffs). Meanwhile, critical safety features (loop detection, call depth, fan-out limits) don't exist at all.

Additionally, the gateway is already performing **runtime evals** without calling them that — compliance scoring IS an agent governance eval, drift detection IS a behavioral consistency eval, risk profiling IS a tool risk eval. The industry increasingly uses "evals" as the organizing concept for measuring AI system behavior. We should adopt this framing and fill in the eval dimensions we're missing.

### Three Pillars of This Plan

| Pillar | Nature | Timeframe | Action | Maps To |
|--------|--------|-----------|--------|---------|
| **Statistical drift** | "Behavior changed over time" | Hours/days (EWMA) | Observe, alert | Behavioral Eval |
| **Structural safety** | "This is dangerous RIGHT NOW" | Per-request / per-second | Block immediately | Safety Eval |
| **Governance evals** | "Are our decisions and rules working?" | Rolling windows (1h/24h/7d) | Measure, improve | Effectiveness Eval |

All three surface in Operations tabs but are presented with distinct visual languages — drift uses trend bars, safety uses status dots, evals use scorecards and comparisons.

---

## The Eval Framework

The gateway sits at a unique vantage point: it sees every tool call, every model call, every argument, every governance decision, and every outcome. No other system in the architecture has this. This makes the gateway the natural home for **runtime agent evals** — continuous evaluation of agent behavior in production, not pre-deployment benchmarking.

### What We Already Do (rename + enrich)

| Current Name | Eval Name | What It Measures | Status |
|---|---|---|---|
| Compliance Score (3 pillars, 0-1000) | **Agent Governance Score** | Governance readiness: tool coverage, signal safety, ops maturity | Shipped (3A) — rename only |
| Drift Detection (3 dimensions) | **Behavioral Consistency Eval** | Whether agent behavior matches its established baseline | Shipped (3A) — extending to 5 dimensions |
| Risk Profile (5 dimensions) | **Tool Risk Eval** | Per-tool risk/blast/sensitivity/reversibility/authority classification | Shipped (3A) — rename only |
| Governance Coverage | **Coverage Eval** | % of tools with governance rules, weighted by risk | Shipped (3A) — rename only |
| Outcome Tracking | **Outcome Eval** | SUCCESS/FAILURE/ERROR rates per agent per tool | Shipped (3A) — enrich with new metrics below |

### What's New (build)

| Eval | What It Measures | Why Only the Gateway Can Do This | Category |
|---|---|---|---|
| **E1: Decision Quality Eval** | Were our ALLOW/BLOCK decisions correct? False positive and false negative rates. | Gateway made the decision AND sees the outcome. No other system has both. | Governance Effectiveness |
| **E2: Agent Capability Eval** | What is this agent good/bad at? Success rates by tool category and risk level. | Gateway sees every tool call outcome per agent across all servers. | Agent Intelligence |
| **E3: Tool Reliability Eval** | Is this tool failing because of agents or because the tool is broken? | Gateway sees the same tool called by multiple agents — isolates tool-level problems from agent-level ones. | Tool Intelligence |
| **E4: Policy Effectiveness Eval** | Are rules working? Dead rules, friction rules, hit rates, override patterns. | Gateway evaluates every rule and tracks match/no-match. | Governance Effectiveness |
| **E5: Comparative Agent Eval** | How do agents rank against each other on governance, capability, risk? | Gateway scores every agent on the same dimensions with the same methodology. | Agent Intelligence |

### Eval vs Drift vs Safety: How They Relate

```
                        SAFETY (structural)
                        "Stop this NOW"
                        Loop detection, depth limits, fan-out
                        Visual: status dots, hard limits
                             |
                             |
    DRIFT (statistical) -----+------ EVALS (effectiveness)
    "Behavior changed"       |       "Are decisions correct?"
    5 EWMA dimensions        |       Decision quality, capability,
    Visual: trend bars       |       policy effectiveness
                             |       Visual: scorecards, rankings
                             |
                        All three feed the
                        AGENT GOVERNANCE SCORE
                        (the unified number)
```

**Drift** answers: "Is the agent behaving differently than before?"
**Safety** answers: "Is the agent doing something dangerous right now?"
**Evals** answer: "Is the whole system (agent + rules + tools) working well?"

They are complementary, not overlapping. An agent can have zero drift (consistent behavior), no safety violations (within limits), but terrible eval scores (consistently fails at write operations, our rules are blocking legitimate work).

---

## Feature Inventory

### A. New Drift Dimensions (Statistical — extends existing)

| # | Feature | Algorithm | What It Catches | Surface In |
|---|---------|-----------|-----------------|------------|
| A1 | **Sequence drift** | Markov transition matrix P(prev->current) | "Agent changed its tool calling order" | Agent Ops |
| A2 | **Risk distribution drift** | JSD over {LOW, SENSITIVE, DESTRUCTIVE} histogram | "Agent shifted from reads to destructive operations" | Agent Ops |

### B. Structural Safety Rails (NEW)

| # | Feature | Mechanism | What It Catches | Surface In |
|---|---------|-----------|-----------------|------------|
| B1 | **Loop detection** | Circular pattern detector (A->B->A within window) | Infinite tool call loops | Agent Ops, Activity |
| B2 | **Repetition detection** | Same (tool, args_hash) N times in M seconds | Stuck retry loops | Agent Ops, Activity |
| B3 | **Call depth tracking** | Model->tool cycle counter per agent per minute | Runaway ReAct/agentic loops | Agent Ops, Provider Ops |
| B4 | **Fan-out detection** | Concurrent tool calls per agent per second | Flooding/parallel abuse | Agent Ops, Server Ops |

### C. Hidden Features to Surface (Backend exists, no UI)

| # | Feature | Backend Location | What It Provides | Surface In |
|---|---------|-----------------|------------------|------------|
| C1 | **6 alert types** | `internal/alerts/detector.go` | rate_spike, new_tool, new_arg_pattern, off_hours, error_spike, signal_spike | Agent Ops, Activity |
| C2 | **Workflow patterns** (n-gram) | `internal/detect/workflow.go` | Discovered recurring tool sequences with frequencies | Agent Ops |
| C3 | **Error correlation** | `internal/detect/errors.go` | "Tool B fails 80% when preceded by Tool A" | Agent Ops, Server Ops |
| C4 | **PII data flow tracking** | `internal/detect/dataflow.go` | PII entry->exit paths through tool chains | Agent Ops, Insights |
| C5 | **Argument diffs** | `internal/detect/argdiff.go` | How arguments changed between sequential calls | Activity (detail) |
| C6 | **Schema change detection** | NEW (in `internal/upstream/`) | Upstream tool schema changed between refreshes | Server Ops, Activity |

### D. Cross-Entity Correlation (NEW)

| # | Feature | Mechanism | What It Provides | Surface In |
|---|---------|-----------|------------------|------------|
| D1 | **Server-scoped agent correlation** | Auto-detect: Agent A's spike -> Agent B's errors on same server | Cascading failure visibility | Server Ops |

### E. Governance Evals (NEW)

| # | Feature | Algorithm | What It Measures | Surface In |
|---|---------|-----------|------------------|------------|
| E1 | **Decision Quality Eval** | Correlate ALLOW/BLOCK decisions with outcomes (SUCCESS/FAILURE/ERROR) | "Of 47 blocks, 3 were false positives (similar calls succeeded)" | Agent Ops, Insights |
| E2 | **Agent Capability Eval** | Success rate by tool category + risk level, proficiency scoring | "94% success on reads, 23% on writes — this agent struggles with mutations" | Agent Ops |
| E3 | **Tool Reliability Eval** | Cross-agent failure rate aggregation per tool | "execute_sql fails 30% across ALL agents — the tool is unreliable" | Server Ops |
| E4 | **Policy Effectiveness Eval** | Rule hit rate, dead rule detection, friction scoring | "Rule #7 hasn't matched in 30 days. Rule #3 blocks then gets retried 92% of the time." | Rules page, Insights |
| E5 | **Comparative Agent Eval** | Multi-dimensional ranking across all agents | "Agent A: rank 1/8 governance, rank 3/8 capability. Agent C: rank 8/8 both." | Agents list, Insights |

---

## Eval Design Deep Dives

### E1: Decision Quality Eval

**The question:** "When we BLOCKED a call, would it have succeeded? When we ALLOWED a call, did it fail?"

**How the gateway uniquely answers this:**

The gateway has both the **decision** (ALLOW/BLOCK/DEFER) and the **outcome** (SUCCESS/FAILURE/ERROR) for every call. It can correlate them:

```
Decision Matrix (rolling 24h)

                    Outcome: SUCCESS    Outcome: FAILURE    Outcome: ERROR
Decision: ALLOW     True Positive (TP)   False Negative (FN)  --
Decision: BLOCK     False Positive (FP)  True Negative (TN)   --
Decision: DEFER     --                   --                   --
```

**False positive detection:** A BLOCK is a false positive when the same agent successfully called the same tool (with similar arguments) within the same time window. This isn't perfect (the block may have prevented the failure), but a persistent pattern of "block → retry → succeed" suggests the rule is too aggressive.

**False negative detection:** An ALLOW followed by FAILURE or ERROR. Not every failure is a governance failure (tools can fail for operational reasons), but high failure rates on allowed calls suggest the governance should have caught something.

**Metrics produced:**
- `decisionAccuracy` — (TP + TN) / total decisions (0.0-1.0)
- `falsePositiveRate` — blocked calls where similar calls succeeded / total blocks
- `falseNegativeRate` — allowed calls that failed / total allows
- `frictionScore` — blocked calls immediately retried by same agent / total blocks (rule is fighting the agent)

**Why this matters for governance:** This is the only metric that tells you whether your governance layer is *helping or hurting*. High accuracy = rules are protecting effectively. High false positive rate = rules are creating friction without value. High false negative rate = rules are too permissive.

**Cold start:** Needs ~100 decisions with outcomes to be meaningful. Uses same BUILDING/SHADOW/ACTIVE staging as drift.

**UI presentation:** Scorecard in Agent Ops eval section. Traffic-light color: >90% accuracy = green, 70-90% = amber, <70% = red.

---

### E2: Agent Capability Eval

**The question:** "What is this agent actually good at?"

**How the gateway uniquely answers this:**

The gateway sees every call outcome per agent, per tool, per tool category, per risk level. It can build a **capability profile**:

```
Agent Capability Profile: pipeline-bot

By Tool Category
  READ_ONLY        98% success  (412/420)   [strong]
  WRITE            71% success  (89/125)    [moderate]
  DATA_TRANSFER    45% success  (9/20)      [weak]
  DESTRUCTIVE      —  no calls              [untested]

By Risk Level
  LOW              97% success              [strong]
  SENSITIVE        62% success              [moderate]
  DESTRUCTIVE      —  no calls              [untested]

Proficiency Score: 78/100
  "Strong at read operations. Struggles with data transfers.
   No destructive operations attempted."
```

**Proficiency scoring:**
- Weighted success rate across categories, weighted by risk level (failures on DESTRUCTIVE tools count more than failures on READ_ONLY)
- Minimum call threshold per category to register (5 calls to avoid single-failure distortion)
- "Untested" categories are flagged but don't penalize — they indicate gaps, not failures

**Why this matters for governance:** Capability eval enables *proportional governance*. An agent with 98% success on reads and 45% on transfers should have stricter rules on transfers. In Phase 3B (attribute-based policies), `agent:capabilityBand` could become a policy-evaluable attribute: "If agent's write capability is WEAK, require approval for WRITE operations."

**Evolution over time:** Track capability scores weekly. If an agent's write success rate improves from 45% to 85% over a month, that's progressive autonomy in action — the agent is learning, governance can relax.

---

### E3: Tool Reliability Eval

**The question:** "Is this tool broken, or is the agent using it wrong?"

**How the gateway uniquely answers this:**

The gateway sees the same tool called by multiple agents. If `execute_sql` fails 30% for ALL agents, the tool is unreliable. If it fails 30% for Agent A but 2% for Agent B, Agent A is the problem.

```
Tool Reliability: execute_sql (database server)

Cross-Agent Failure Rate: 8.2%

Per-Agent Breakdown
  pipeline-bot     3.1%  (normal — below global rate)
  data-agent       4.8%  (normal)
  admin-bot       42.0%  (outlier — 5.1x global rate)

Verdict: Agent-specific issue (admin-bot)
  "admin-bot's failure rate is 5.1x the cross-agent average.
   Investigate admin-bot's usage pattern for this tool."
```

Alternatively:
```
Tool Reliability: send_notification (comms server)

Cross-Agent Failure Rate: 34.7%

Per-Agent Breakdown
  pipeline-bot    31.2%
  data-agent      38.1%
  admin-bot       33.9%

Verdict: Tool-level issue
  "All agents fail at similar rates. The tool itself is unreliable.
   Check the upstream comms server health."
```

**Algorithm:**
- Global failure rate = total failures / total calls across all agents
- Per-agent deviation = agent rate / global rate
- Verdict: if stddev of per-agent rates is low (all similar), it's a tool problem. If one agent is >3x global rate, it's an agent problem.

**Why this matters for governance:** Separates governance problems from infrastructure problems. A high-failure tool shouldn't penalize agent compliance scores — the agent isn't at fault. This feeds back into compliance scoring to avoid punishing agents for tool unreliability.

---

### E4: Policy Effectiveness Eval

**The question:** "Are my rules doing what I intended? Am I getting ROI from governance?"

**What it measures per rule:**

```
Rule Effectiveness Report

Rule #3: block execute_sql for agent:untrusted
  Hit rate: 847 matches in 7 days
  Friction score: 0.92 (!!!)
    "92% of blocks are immediately retried by same agent"
  Recommendation: Review if this rule is too broad —
    agent retries suggest legitimate blocked calls.

Rule #7: rate_limit send_email 10/m for all agents
  Hit rate: 0 matches in 30 days
  Status: DEAD RULE
  Recommendation: Remove or verify — this rule hasn't matched
    any traffic in a month.

Rule #12: require_approval delete_records for all agents
  Hit rate: 23 matches in 7 days
  Approval rate: 100% (all 23 approved)
  Avg approval time: 4.2 minutes
  Recommendation: Consider auto-approve — every request
    has been approved, suggesting the rule adds delay
    without catching anything.

Summary (12 rules total)
  Active rules: 8     (matched in last 7 days)
  Dead rules: 3       (no match in 30 days)
  High-friction: 1    (>80% retry rate)
  Governance ROI: 67% (8 active / 12 total)
```

**Metrics per rule:**
- `hitRate` — matches per period (7d rolling)
- `frictionScore` — blocked calls retried within 60s / total blocks (0.0-1.0)
- `approvalRate` — approved / total approval requests (for require_approval rules)
- `avgApprovalTime` — mean time to approve/deny
- `lastMatchedAt` — timestamp of last match (null = dead rule)

**Aggregate metrics:**
- `governanceROI` — active rules / total rules
- `deadRuleCount` — rules with no matches in 30 days
- `highFrictionCount` — rules with friction score > 0.8
- `avgDecisionAccuracy` — from E1, across all rules

**Why this matters for governance:** This is the meta-eval — evaluating the evaluator. Without it, admins accumulate rules over time without knowing which ones are valuable. Dead rules add cognitive overhead. Friction rules annoy agents without preventing harm. 100%-approved approval rules add latency without gatekeeping. This eval enables *governance hygiene*.

---

### E5: Comparative Agent Eval

**The question:** "How do my agents rank against each other?"

**Multi-dimensional ranking:**

```
Agent Rankings (8 agents)

                    Governance  Capability  Risk      Drift     Overall
                    Score       Score       Exposure  Score     Rank
pipeline-bot        920         78          LOW       0.12      #1
data-agent          847         72          MEDIUM    0.18      #2
api-agent           810         85          LOW       0.08      #3
report-bot          790         65          MEDIUM    0.35      #4
admin-bot           620         41          HIGH      0.52      #5 (!)
test-agent          540         90          LOW       0.68      #6
staging-bot         480         55          HIGH      0.42      #7
debug-agent         340         33          CRITICAL  0.78      #8
```

**Side-by-side comparison (select 2 agents):**

```
Comparing: pipeline-bot vs admin-bot

                        pipeline-bot    admin-bot       Delta
Governance Score        920             620             +300
Capability (reads)      98%             76%             +22%
Capability (writes)     71%             23%             +48% (!)
Risk Exposure           LOW             HIGH            --
Drift Composite         0.12            0.52            -0.40
Safety Violations       0               3              +3
Decision Accuracy       94%             71%             +23%

Shared Tools (12 tools in common):
  execute_sql           3.1% fail       42% fail        agent-specific issue
  send_notification     31% fail        34% fail        tool-level issue (both)
```

**Why this matters for governance:** At scale (10+ agents), admins need to know which agents deserve more autonomy and which need tighter governance. Comparative eval enables:
- **Progressive autonomy**: Top-ranked agents earn relaxed rules
- **Investigation priority**: Bottom-ranked agents get attention first
- **Peer benchmarking**: "Agent A does the same work as Agent B but fails 3x more — why?"

**Ranking algorithm:**
- Normalize each dimension to 0-100
- Weights: Governance 30%, Capability 25%, Risk (inverted) 20%, Drift (inverted) 15%, Safety (inverted) 10%
- Overall score = weighted sum
- Rank = sort by overall score descending

---

## Where Each Feature Lives (Complete Map)

### Agent Operations Tab

The primary home for behavioral intelligence and evals. Restructured layout:

```
Proposed:
  Agent Governance Score strip (renamed from Compliance)
    Score + band + 3 pillars + decision accuracy badge (E1)
  
  === BEHAVIORAL INTELLIGENCE ===
  Row 1: [Drift Summary Card]        [Safety Rails Card]
  Row 2: [Workflow Patterns Card]     [Error Correlation Card]
  
  === EVALS ===
  Row 3: [Decision Quality Card (E1)] [Capability Profile Card (E2)]
  
  === GOVERNANCE ===
  Row 4: [Coverage Card]             [Risk Profile Card]
  
  === ACTIVITY ===
  Row 5: [Activity Card]             [Alerts Card]
  
  === TRENDS ===
  Row 6: [Compliance Trend]          [Model Cost]
```

#### Drift Summary Card (extends current Drift Card)

**Current state:** Shows 3 dimension bars (tool_distribution, outcome, volume) + top movers + per-tool expandable.

**Proposed:** Extends to 5 dimensions with one-line descriptions:

```
Behavioral Drift                                    [ELEVATED]
Detects changes in how this agent uses tools        [i tooltip]
compared to its learned baseline.

Statistical Patterns (learned over time)
  tool_distribution  |========----| 0.42  ELEVATED
    "Which tools are called and in what proportions"
  outcome            |====--------| 0.18  NOMINAL
    "Success/failure rate changes per tool"  
  volume             |=====-------| 0.25  ELEVATED
    "Call rate spikes or drops vs baseline"
  sequence      NEW  |=======-----| 0.35  ELEVATED
    "Order in which tools are called (A->B->C patterns)"
  risk_profile  NEW  |===--------=| 0.15  NOMINAL
    "Distribution of calls across risk levels"

Top Movers (biggest changes in last hour)
  ^ external_api +12%    v database_query -8%

Per-Tool Detail                               [expand >]
```

**Key UX decisions:**
- Each dimension has a one-line description below the bar — users learn what it measures without leaving the card
- Group label "Statistical Patterns" distinguishes from structural safety (next card)
- NEW badge on new dimensions for first few weeks, then remove
- Tooltip [i] on card header links to docs explaining drift methodology

#### Safety Rails Card (NEW)

Structural, real-time safety indicators — not statistical trends. Different visual language: status dots, not progress bars.

```
Safety Rails                                        [ACTIVE]
Real-time structural limits that catch dangerous     [i tooltip]
patterns as they happen — not trends, hard stops.

Loop Detection                              [green dot] OK
  "Circular tool sequences (A->B->A) in 60s window"
  Last triggered: never

Repetition Guard                            [green dot] OK
  "Same tool + same arguments called repeatedly"
  Threshold: 5 identical calls / 30s

Agentic Depth                               [green dot] OK
  "Model->tool->model cycle count per minute"
  Current: 3 cycles/min    Limit: 20/min

Fan-out Rate                                [amber dot] ELEVATED
  "Concurrent tool calls per second"
  Current: 8/s    Soft limit: 10/s    Hard limit: 25/s
  Last spike: 2 min ago (12/s for 3s)
```

**Key UX decisions:**
- Status dots (green/amber/red) instead of progress bars — these are binary states, not spectrums
- Each rail shows current value + configured limit
- "Last triggered" gives confidence it's working without noise
- Amber = approaching limit (soft warning), Red = actively blocking
- Tooltip explains that Safety Rails are different from Drift — drift observes over time, rails act immediately

#### Workflow Patterns Card (NEW — surfaces C2)

```
Workflow Patterns                                   [4 discovered]
Recurring tool call sequences this agent follows.    [i tooltip]
Deviations from expected patterns generate alerts.

Observed (top 3 by frequency)
  list_users -> get_profile -> update_record    62%  [mark expected]
  search_docs -> summarize -> send_email        28%  [mark expected]  
  get_config -> validate -> apply_config         8%  [mark expected]

Expected (admin-defined)                        [0 set]
  No expected workflows defined yet.
  "Mark frequent patterns as expected to get
   alerted when the agent deviates."
```

**Key UX decisions:**
- Shows discovered patterns as actionable — admin can "mark expected" to activate deviation alerts
- Frequency percentage gives confidence threshold (62% = very consistent pattern)
- Empty state for "expected" section educates about the feature
- Compact: only top 3 patterns shown, expandable sheet for all

#### Error Correlation Card (NEW — surfaces C3)

```
Error Correlations                                  [2 patterns]
Tools whose failures correlate with preceding        [i tooltip]
calls — helps identify hidden dependencies.

execute_sql                            error rate: 45%
  "Fails 4.2x more when preceded by update_schema"
  Baseline error rate: 11%    After update_schema: 45%
  Suggestion: Add sequencing rule or investigate dependency

send_notification                      error rate: 22%
  "Fails 2.8x more when preceded by bulk_import"
  Baseline error rate: 8%     After bulk_import: 22%
```

**Key UX decisions:**
- Shows correlation multiplier (4.2x) — immediately communicates severity
- Includes both baseline and conditional rates for context
- Actionable suggestion line
- Only shows significant correlations (>2x multiplier, >10% conditional rate, >3 occurrences)

#### Decision Quality Card (NEW — E1)

```
Decision Quality                                    [94% accurate]
Evaluates whether governance decisions (ALLOW/BLOCK) [i tooltip]
led to correct outcomes.

Decision Accuracy        94%  |====================| 
  "Of 1,247 decisions, 1,172 had expected outcomes"

False Positives          2.1%
  "Blocked calls where similar calls succeeded"
  3 blocks on execute_sql — same tool+agent succeeded 12 times

False Negatives          3.8%
  "Allowed calls that resulted in failures"
  Higher on WRITE operations (8.2%) vs READ (0.4%)

Friction Score           0.15
  "15% of blocks are retried by this agent"
  Low friction — rules are not fighting the agent
```

**Key UX decisions:**
- Decision accuracy is the hero metric — large, color-coded (green >90%, amber 70-90%, red <70%)
- False positive/negative rates show where governance is too tight or too loose
- Friction score is an intuitive proxy: "is governance helping or annoying this agent?"
- Tooltip explains the methodology: "A block is counted as false positive when the same agent successfully called the same tool with similar arguments within the evaluation window"

#### Capability Profile Card (NEW — E2)

```
Agent Capability                                    [78/100]
Success rates across tool categories and risk        [i tooltip]
levels — shows what this agent is good at.

By Category
  READ_ONLY        |====================| 98%  strong
  WRITE            |==============------| 71%  moderate
  DATA_TRANSFER    |==========---------=| 45%  weak
  DESTRUCTIVE      —  no calls                 untested

By Risk Level
  LOW              |===================| 97%   strong
  SENSITIVE        |============-------| 62%   moderate
  DESTRUCTIVE      —  no calls                 untested

Proficiency: 78/100                         [view details >]
  "Strong at read operations. Struggles with data
   transfers. No destructive operations attempted."
```

**Key UX decisions:**
- Capability bars use a different color scheme than drift — blue shading for proficiency levels (strong/moderate/weak)
- "untested" categories are grayed out with an em dash — not penalized, but flagged
- Proficiency score (0-100) is a weighted aggregate, explained in tooltip
- One-sentence natural language summary at the bottom — the eval tells a story, not just numbers
- "view details" opens a sheet with per-tool success/failure counts

#### Alerts Card (NEW — surfaces C1)

```
Alerts (24h)                                        [7 alerts]
Anomalies detected against this agent's learned      [i tooltip]
behavioral baseline.

CRITICAL  signal_spike      3h ago
  "PII signal count 5.2x above baseline (26 vs avg 5)"

WARNING   rate_spike        45m ago  
  "Call rate on execute_sql 3.8x above baseline"

WARNING   off_hours         6h ago
  "Activity detected outside normal hours (02:14 UTC)"

INFO      new_tool          1h ago
  "First use of delete_all_records (baseline exists for 12 tools)"

INFO      new_arg_pattern   2h ago
  "New field 'admin_override' seen in update_user arguments"

                                              [view all >]
```

**Key UX decisions:**
- Severity-colored left border (red/amber/blue)
- Relative timestamps
- Each alert includes the specific numbers (5.2x, 3.8x) — not just "spike detected"
- Currently these only go to webhooks; this makes them visible in dashboard
- Sorted by severity then recency

---

### Server Operations Tab

Current layout:
```
Health strip (connection, latency, error rate, circuit, reconnects, baselines)
Row 1: [Risk Profile] [Coverage]
Full:  [Call Activity]
Row 2: [Top Callers]  [Connection History]
```

**Proposed additions:**

#### Tool Reliability Section (NEW — E3)

Add after Risk Profile row:

```
Tool Reliability                                    [i tooltip]
Cross-agent failure rates — identifies whether failures
are tool problems or agent problems.

Tool                  Global Rate  Verdict          Agents Affected
send_notification     34.7%        Tool issue       3/3 agents similar
execute_sql           8.2%         Agent issue      admin-bot: 42% (outlier)
update_config         2.1%         Healthy          all agents <5%

                                              [view all tools >]
```

**Key UX decisions:**
- Verdict column makes it immediately actionable: "tool issue" vs "agent issue" vs "healthy"
- Outlier agents called out by name with their specific rate
- Only shows tools with >5% failure rate or significant cross-agent variance
- Server Ops is the right home because tool reliability is a server-scoped property

#### Schema Changes Section (NEW — C6)

```
Tool Schema Changes                                 [2 changes]
Detected differences in upstream tool schemas        [i tooltip]
between refreshes.

create_user                              12m ago
  ADDED: first_name (string, required), last_name (string, required)
  REMOVED: name (string, required)
  Impact: 3 agents use this tool

update_config                            2h ago
  CHANGED: timeout type int -> string (breaking)
  Impact: 1 agent uses this tool
```

#### Cross-Agent Impact Section (NEW — D1)

```
Agent Impact Correlation                            [1 pattern]
When one agent's behavior affects others on this     [i tooltip]
server.

pipeline-bot volume spike (4.2x) at 14:30
  -> api-agent error rate jumped 68% -> 92% (14:31-14:35)  
  -> server circuit breaker tripped HALF_OPEN (14:32)
  Likely cause: shared connection pool exhaustion
```

---

### Provider (Model) Operations Tab

Current layout:
```
Left:  [Usage 24h] [Circuit Breaker] [Selection Metrics]
Right: [Top Agents] [Top Models]
```

**Proposed additions:**

#### Agentic Depth (aggregated view — B3)

```
Agentic Loop Activity                               [i tooltip]
Model->tool->model cycles across agents using
this provider.

Agent           Cycles/min (avg)    Peak    Status
pipeline-bot         8               22     [amber] approaching limit
data-agent           3                5     [green] normal
claude-desktop       1                2     [green] normal

Total cycles today: 847    Avg depth: 4.2 calls/cycle
```

#### Sensitive Content in Prompts (surfaces C4)

```
Sensitive Content in Prompts                        [i tooltip]
PII and credentials detected in messages before
forwarding to this provider.

email: 12 detections    phone: 3    ssn: 1 (!)

Data Flow Risk: 1 HIGH flow detected
  "SSN entered via get_patient -> forwarded to claude-3-sonnet"
                                        [view in Insights >]
```

---

### Rules Page — Policy Effectiveness (NEW — E4)

Add a stats section above the rules table:

```
Policy Effectiveness                                [i tooltip]
How well your rules are performing. Dead rules add
overhead. High-friction rules may need adjustment.

Rule Health Summary
  Active rules: 8/12       (matched in last 7 days)
  Dead rules: 3            (no match in 30 days)
  High-friction: 1         (>80% retry rate after block)
  Governance ROI: 67%      (active / total)

                                              [show details]
```

When expanded, each rule in the table gets additional columns:

```
#   Tool            Action    Agent    Hits (7d)  Last Match   Friction  Status
3   execute_sql     block     *        847        2m ago       0.92 (!)  HIGH FRICTION
7   send_email      rate_limit *       0          never        —         DEAD
12  delete_records  approval  *        23         1h ago       —         ALL APPROVED
```

**Key UX decisions:**
- Summary at top gives instant governance health check
- Per-rule status integrates into existing rules table (new columns, not separate page)
- "DEAD" and "HIGH FRICTION" labels are attention magnets — admins see problems immediately
- For approval rules: show approval rate and avg time — 100% approval rate suggests the rule is ceremony, not protection

---

### Agents List Page — Comparative Eval (NEW — E5)

The existing agents list gets an optional "Eval View" toggle:

```
Agents (8)                              [List View] [Eval View]

Eval View:
                    Governance  Capability  Risk      Drift     Rank
pipeline-bot        920  [===]  78  [===]   LOW       0.12      #1
data-agent          847  [===]  72  [===]   MEDIUM    0.18      #2
api-agent           810  [===]  85  [===]   LOW       0.08      #3
report-bot          790  [==:]  65  [==:]   MEDIUM    0.35      #4
admin-bot           620  [=::]  41  [=::]   HIGH      0.52      #5
test-agent          540  [=::]  90  [===]   LOW       0.68      #6
staging-bot         480  [:::]  55  [:::]   HIGH      0.42      #7
debug-agent         340  [:::]  33  [:::]   CRITICAL  0.78      #8

[Compare 2 agents]  Select: [pipeline-bot v] vs [admin-bot v]
```

**Compare view** opens a side-by-side sheet showing all dimensions for 2 selected agents (see E5 design above).

**Key UX decisions:**
- Eval View is a toggle, not a replacement — admins who want the simple list keep it
- Mini bar charts in cells give visual ranking at a glance
- Color bands on each cell (green/amber/red) based on thresholds
- "Compare 2 agents" at bottom for detailed side-by-side
- Sortable by any column — "show me agents sorted by capability" or "by drift"

---

### Insights Page — Governance Evals Aggregate

The existing Insights page (Recommendations + Compliance Preview) gets a third section:

```
Left column: Recommendations (existing)

Right column:
  Governance Score (renamed from Compliance Preview, existing)
  
  Decision Quality Summary (NEW — E1 aggregate)
    "Across all agents, governance decisions are 91% accurate"
    False positive rate: 3.2%    False negative rate: 5.1%
    Top friction rule: #3 (execute_sql block — 92% retry rate)
  
  Data Flows (NEW — C4)
    HIGH: 2 flows    LOW: 5 flows
    "SSN flow: get_patient -> send_report (7 occurrences)"

  Policy Health (NEW — E4 summary)
    12 rules: 8 active, 3 dead, 1 high-friction
    Governance ROI: 67%
```

---

### Activity Page

#### Live Tab Enhancements

- **Loop/repetition indicators** — when a call is part of a detected loop, show a looping icon with "Part of detected loop (iteration 7/5 limit)"
- **Depth counter** — for model calls, show cycle count: "Cycle 4 of model->tool chain"
- **Argument diff link** (surfaces C5) — when viewing a call detail, if the same tool was called previously by this agent, show "Arguments changed from previous call" with inline diff
- **Decision quality indicator** — on blocked calls, show if this is a suspected false positive: "Similar calls by this agent succeeded 12 times"

#### Sequences Tab Enhancements

- **Workflow deviations** — when an agent breaks an expected workflow pattern, show it as a sequence event with "DEVIATION" badge
- **Loop events** — detected loops appear here with full tool chain visualization

---

## Multi-Surface Feature Map (Complete)

| Feature | Agent Ops | Server Ops | Provider Ops | Rules | Agents List | Activity | Insights |
|---------|-----------|------------|--------------|-------|-------------|----------|----------|
| **A1: Sequence drift** | Drift Card (5th bar) | - | - | - | - | - | - |
| **A2: Risk distribution drift** | Drift Card (5th bar) | - | - | - | - | - | - |
| **B1: Loop detection** | Safety Rails dot | - | - | - | - | Loop icon | - |
| **B2: Repetition detection** | Safety Rails dot | - | - | - | - | Repeat icon | - |
| **B3: Call depth (agentic)** | Safety Rails dot | - | Agentic Loop table | - | - | Cycle counter | - |
| **B4: Fan-out detection** | Safety Rails dot | Top concurrent callers | - | - | - | - | - |
| **C1: 6 alert types** | Alerts Card | - | - | - | - | Alert badges | - |
| **C2: Workflow patterns** | Workflow Card | - | - | - | - | Deviation events | - |
| **C3: Error correlation** | Error Correlation Card | Failure chains | - | - | - | - | - |
| **C4: PII data flow** | - | - | Sensitive Content | - | - | - | Data Flow section |
| **C5: Argument diffs** | - | - | - | - | - | Diff in detail | - |
| **C6: Schema changes** | - | Schema Changes | - | - | - | Schema events | - |
| **D1: Cross-agent correlation** | - | Agent Impact | - | - | - | - | - |
| **E1: Decision quality** | Decision Quality Card | - | - | - | Eval View col | FP indicator | Aggregate summary |
| **E2: Agent capability** | Capability Profile Card | - | - | - | Eval View col | - | - |
| **E3: Tool reliability** | - | Tool Reliability | - | - | - | - | - |
| **E4: Policy effectiveness** | - | - | - | Stats + columns | - | - | Policy Health summary |
| **E5: Comparative ranking** | - | - | - | - | Eval View | - | - |

---

## Drift Configuration: Active-by-Default with Per-Agent Toggles

### Design Decision

**All drift dimensions AND evals active by default for all agents.** Rationale:
- Observe-first philosophy — drift detection and evals don't block, only report
- Zero-config value — admin sees behavioral intelligence and eval scores immediately
- Cold-start stages (BUILDING->SHADOW->ACTIVE) already prevent premature alerting
- Evals use the same staging — decision quality needs ~100 decisions before scoring

**Per-agent toggles for selective monitoring.** Rationale:
- Some agents are intentionally variable (testing agents, ad-hoc query agents)
- Admin may want to suppress noise for known-chaotic agents
- Toggles disable individual dimensions, not all-or-nothing

### UI: Agent Config Tab — Monitoring Section

```
Monitoring                                          
Configure which behavioral dimensions and evals      [i tooltip]
are tracked for this agent. All enabled by default.

Statistical Drift
  [x] Tool distribution    "Which tools and proportions"
  [x] Outcome             "Success/failure rate changes"
  [x] Volume              "Call rate vs baseline"
  [x] Sequence            "Tool calling order patterns"
  [x] Risk profile        "Risk level distribution"

Structural Safety
  [x] Loop detection      "Circular tool sequences"      Limit: [5] / [30s]
  [x] Repetition guard    "Same tool+args repeated"       Limit: [5] / [30s]
  [x] Agentic depth       "Model->tool cycle limit"       Limit: [20] /min
  [x] Fan-out rate        "Concurrent calls/sec"          Limit: [10] soft [25] hard

Evals
  [x] Decision quality    "Accuracy of ALLOW/BLOCK decisions"
  [x] Capability profile  "Success rates by tool category"
  [x] Workflow discovery   "Discover recurring tool sequences"
  [x] Deviation alerts     "Alert on unexpected workflow changes"
```

**Key UX decisions:**
- Toggles are checkboxes, not switches — consistent with other multi-select patterns in the app
- Structural safety items include inline limit configuration (editable numbers)
- Default limits are sensible for most agents; power users adjust per-agent
- Grouped by category to reinforce statistical vs structural vs eval mental model
- Description text on every toggle — no undocumented checkboxes
- Evals are toggleable because some agents (test agents, one-off debug agents) don't need capability tracking

### Storage

```go
// AgentConfig additions
type MonitoringConfig struct {
    // Statistical drift toggles (all default true)
    DriftToolDistribution bool `json:"driftToolDistribution"`
    DriftOutcome          bool `json:"driftOutcome"`
    DriftVolume           bool `json:"driftVolume"`
    DriftSequence         bool `json:"driftSequence"`
    DriftRiskProfile      bool `json:"driftRiskProfile"`
    
    // Structural safety limits
    LoopDetection     *LoopConfig      `json:"loopDetection,omitempty"`
    RepetitionGuard   *RepetitionConfig `json:"repetitionGuard,omitempty"`
    AgenticDepthLimit int              `json:"agenticDepthLimit,omitempty"` // 0 = default 20
    FanoutSoftLimit   int              `json:"fanoutSoftLimit,omitempty"`   // 0 = default 10
    FanoutHardLimit   int              `json:"fanoutHardLimit,omitempty"`   // 0 = default 25
    
    // Eval toggles (all default true)
    EvalDecisionQuality bool `json:"evalDecisionQuality"`
    EvalCapability      bool `json:"evalCapability"`
    
    // Workflow toggles
    WorkflowDiscovery  bool `json:"workflowDiscovery"`
    WorkflowDeviations bool `json:"workflowDeviations"`
}

type LoopConfig struct {
    Enabled   bool `json:"enabled"`
    MaxCycles int  `json:"maxCycles"` // default 5
    WindowSec int  `json:"windowSec"` // default 30
}

type RepetitionConfig struct {
    Enabled   bool `json:"enabled"`
    MaxRepeat int  `json:"maxRepeat"` // default 5
    WindowSec int  `json:"windowSec"` // default 30
}
```

Stored in agent JSON `data` column (same as `AllowedModelAccess`, `Budget`, etc.). Defaults applied at read time when fields are absent — zero-migration for existing agents.

---

## UX Presentation Principles

### 1. Three Visual Languages

| Concept | Visual | Color Meaning | Action |
|---------|--------|---------------|--------|
| Statistical drift | Horizontal progress bars with numeric scores | Green=nominal, Amber=elevated, Red=high/critical | Observe, investigate |
| Structural safety | Status dots with current/limit values | Green=OK, Amber=approaching, Red=blocking | Configure limits |
| Evals | Scorecards with percentage/score + grade | Green=strong, Amber=moderate, Red=weak | Analyze, improve rules |

**Never mix them.** Drift bars show gradual change. Safety dots show binary state. Eval scorecards show effectiveness grades. Users learn: "bars = trends, dots = limits, scores = how well things work."

### 2. Every Metric Has Three Layers

1. **Glanceable** — the number/dot/bar itself (can I ignore this?)
2. **Contextual** — one-line description below (what does this measure?)
3. **Deep** — tooltip or expand link (how is this calculated? what should I do?)

```
Example (drift):
  [BAR] 0.42 ELEVATED          <- glanceable
  "Order in which tools are      <- contextual (always visible)
   called (A->B->C patterns)"
  [i] "Computed using Markov     <- deep (tooltip on hover)
   transition probabilities.
   Compares current tool call
   ordering to baseline. Score
   >0.25 = behavior shifted."

Example (eval):
  Decision Accuracy  94%         <- glanceable
  "Of 1,247 decisions, 1,172     <- contextual
   had expected outcomes"
  [i] "A block is a false        <- deep (tooltip)
   positive when the same agent
   successfully called the same
   tool with similar arguments.
   >90% = green, 70-90% = amber"
```

### 3. Aggregation Transparency

When the same metric appears in multiple places, clearly state the aggregation:

| Location | Label | Aggregation |
|----------|-------|-------------|
| Agent Ops | "Decision Accuracy: 94%" | Per-agent |
| Insights | "Across all agents: 91% accurate" | System-wide |
| Agent Ops | "Agentic Depth: 8 cycles/min" | Per-agent |
| Provider Ops | "Agentic Loop Activity: 847 total cycles" | Across all agents using this provider |
| Server Ops | "Tool Reliability: 34.7% failure" | Across all agents on this server |
| Agent Ops | "execute_sql: 3.1% failure" | Per-agent for this tool |

Use a small "Showing: this agent" / "Showing: all agents" label to disambiguate.

### 4. Progressive Disclosure for Complex Features

**Workflow patterns, error correlation, data flow tracking, and eval cards** are advanced features. Don't overwhelm new users:

- Show cards **only when data exists** (no empty "Error Correlations: none" cards)
- When first detected, animate card entrance with subtle highlight
- Include "What is this?" link on first appearance
- After dismissal, card returns next time new data arrives
- Eval cards show "Building..." state during cold start (same as drift)

### 5. Descriptions and Tooltips (non-negotiable)

Every card header has:
- **Title** — what it is ("Decision Quality", "Safety Rails")
- **Subtitle** — why it matters, one sentence
- **[i] tooltip** — deeper methodology explanation

Every metric row has:
- **One-line description** — always visible, below the bar/dot/score
- **Tooltip** — calculation method, thresholds, what to do

No unlabeled metrics. No "what does 94% mean?" moments.

### 6. The Story Each Section Tells

```
BEHAVIORAL INTELLIGENCE section tells:
  "Here's how this agent is behaving compared to its baseline,
   and here are the safety limits protecting it."

EVALS section tells:
  "Here's how well the governance system is working FOR this agent —
   are decisions correct? What is this agent good at?"

GOVERNANCE section tells:
  "Here's the coverage and risk posture — what's governed, what's exposed."

ACTIVITY section tells:
  "Here's what happened recently — alerts, signals, call patterns."

TRENDS section tells:
  "Here's the trajectory — compliance and cost over time."
```

Each section answers a different question. The page reads top-to-bottom as a narrative: behavior → effectiveness → coverage → events → trends.

### 7. Empty States & Default Messages

Every card, metric, and section must handle the case where data is not yet available. Empty states are not just placeholders — they are **onboarding moments** that explain what the feature does and what needs to happen to activate it.

#### Design Principles for Empty States

1. **Never show a blank card.** Always explain what would appear here and why it's empty.
2. **Distinguish "not enough data yet" from "nothing to show."** Building baseline (temporary) is different from no errors detected (possibly permanent).
3. **Use the empty state to teach.** The first time a user sees a card, it's probably empty. That's the best time to explain what it does.
4. **Show progress when applicable.** If we're building toward a threshold, show how far along we are.
5. **Keep empty state text concise.** One sentence for what, one for why/when.

#### Empty States by Card

**Agent Governance Score Strip (top of Agent Ops)**

```
When no data:
  Score: —    Band: BUILDING
  "Governance score builds as this agent makes tool and model
   calls. First score appears after ~50 calls."
  
  Tool Governance: —/400    Signal Safety: —/300    Ops Readiness: —/300
```

When individual pillars lack data, show `—` with muted text. Ops Readiness can often score immediately (it checks config, not behavior), so it may show a number while the other two show dashes.

**Drift Summary Card**

```
When agent has zero calls:
  Behavioral Drift                                  [NO DATA]
  "No tool calls recorded yet. Drift detection begins
   after this agent's first call and matures through
   three stages."

  BUILDING (0-30 calls)  → Learning baseline patterns
  SHADOW (30-100 calls)  → Scoring but not reporting
  ACTIVE (100+ calls)    → Full drift detection

  Current: 0 calls                    [progress: 0/30]

When agent has <30 calls (BUILDING):
  Show progress bar: "12/30 calls — building baseline..."
  Dimension bars hidden — show checklist of what will appear

When agent has 30-100 calls (SHADOW):
  Show dimension bars in muted/dashed style with "(shadow)" label
  Scores computed but marked: "Shadow mode — scores are provisional"
```

For the two new dimensions specifically:
```
Sequence drift (when <50 sequential calls):
  sequence         |--- building ---|  —
    "Needs ~50 sequential calls to learn tool ordering patterns"

Risk distribution drift (when <30 calls):
  risk_profile     |--- building ---|  —
    "Needs ~30 calls to establish risk level distribution"
```

**Safety Rails Card**

```
When safety rails are enabled but no activity yet:
  Safety Rails                                      [ACTIVE]
  Real-time structural limits protecting this agent.

  Loop Detection                            [green dot] OK
    "No loops detected. Monitoring for circular tool
     sequences (A->B->A) in 60s windows."

  Repetition Guard                          [green dot] OK
    "No repetitions detected. Watching for identical
     calls exceeding 5 in 30 seconds."

  Agentic Depth                             [gray dot] IDLE
    "No model->tool cycles observed yet. Tracking
     begins when this agent makes model calls."

  Fan-out Rate                              [gray dot] IDLE
    "No concurrent calls observed. Tracking begins
     on first tool call."

When safety rails are disabled for this agent:
  Safety Rails                                      [DISABLED]
  "Real-time safety monitoring is turned off for this
   agent. Enable in Configuration > Monitoring."
```

Key distinction: `green OK` means "monitoring, nothing detected" (good news). `gray IDLE` means "feature active but no relevant data yet" (neutral). `DISABLED` means admin turned it off (requires action to enable).

**Workflow Patterns Card**

```
When no workflows discovered:
  [Card hidden — progressive disclosure]

When agent has calls but no recurring patterns yet:
  Workflow Patterns                                 [0 discovered]
  "No recurring patterns detected yet. Workflow
   discovery needs repeated tool sequences to
   identify patterns. Patterns appear after this
   agent establishes consistent calling sequences."

When workflows exist but none marked expected:
  Expected (admin-defined)                      [0 set]
  "No expected workflows defined. Mark frequent patterns
   above as 'expected' to get alerted when this agent
   deviates from its normal behavior."
```

**Error Correlation Card**

```
When no correlations detected:
  [Card hidden — progressive disclosure]

When card first appears (data exists):
  Error Correlations                                [1 pattern]  NEW
  Tools whose failures correlate with preceding calls.
  [What is this?]  <- link to docs, shown on first appearance only
```

The "NEW" badge and "What is this?" link appear only the first time the card shows up for this agent. After the user clicks or the card has been visible for 3 sessions, they disappear.

**Decision Quality Card (E1)**

```
When <100 decisions:
  Decision Quality                                  [BUILDING]
  "Evaluating governance decision accuracy. Needs
   ~100 decisions with outcomes to produce meaningful
   scores. Progress: 34/100 decisions tracked."
  
  [progress bar: 34%]

When 100+ decisions but <10 blocks (can't compute FP rate):
  Decision Accuracy        94%
  
  False Positives          — insufficient blocks
    "Fewer than 10 blocks recorded — not enough data
     to evaluate false positive rate."
  
  False Negatives          3.8%
    "Allowed calls that resulted in failures"
```

**Capability Profile Card (E2)**

```
When <5 calls total:
  Agent Capability                                  [BUILDING]
  "Capability profile builds as this agent makes calls
   across different tool categories. First profile
   appears after ~20 calls across at least 2 categories."

When some categories have data, others don't:
  By Category
    READ_ONLY        |====================| 98%  strong
    WRITE            |==============------| 71%  moderate
    DATA_TRANSFER    —  fewer than 5 calls         building
    DESTRUCTIVE      —  no calls                   untested

  Proficiency: 84/100 (based on 2 of 4 categories)
    "Score is provisional — only READ_ONLY and WRITE
     categories have enough data."
```

"building" (gray, italic) = we have some calls but not enough to score. "untested" (gray) = zero calls in this category.

**Alerts Card (C1)**

```
When no alerts in 24h:
  Alerts (24h)                                      [0 alerts]
  "No anomalies detected in the last 24 hours.
   Monitoring 6 behavioral signals: rate spikes,
   new tools, argument changes, off-hours activity,
   error spikes, and sensitive content spikes."

When alerts exist but all are INFO:
  Show alerts normally, but add:
  "All clear — only informational observations."
```

**Tool Reliability — Server Ops (E3)**

```
When server has <50 total calls:
  Tool Reliability                                  [BUILDING]
  "Cross-agent failure analysis needs ~50 calls per
   tool to produce meaningful reliability verdicts.
   Currently tracking: 23 calls across 4 tools."

When all tools are healthy (<5% failure):
  Tool Reliability                                  [ALL HEALTHY]
  "All tools on this server have failure rates below
   5% across all calling agents. No reliability
   concerns detected."
```

**Schema Changes — Server Ops (C6)**

```
When no schema changes detected:
  Tool Schema Changes                               [none detected]
  "No tool schema differences detected between the
   last two upstream refreshes. Checked on every
   tool list refresh (default: on reconnect)."
```

**Cross-Agent Impact — Server Ops (D1)**

```
When no correlations detected:
  [Card hidden — progressive disclosure]
  
  Only appears when: temporal correlation between
  Agent A's metric spike and Agent B's metric change
  on the same server within 60s window.
```

**Agentic Loop Activity — Provider Ops (B3)**

```
When no model->tool cycles detected:
  Agentic Loop Activity                             [no cycles]
  "No model->tool->model cycles detected for agents
   using this provider. This tracks agentic loops
   where model responses trigger tool calls that
   feed back into model calls."
```

**Sensitive Content in Prompts — Provider Ops (C4)**

```
When no PII detected:
  Sensitive Content in Prompts                      [clean]
  "No PII, credentials, or sensitive patterns
   detected in prompts forwarded to this provider."
```

**Policy Effectiveness — Rules Page (E4)**

```
When no rules exist:
  Policy Effectiveness                              [no rules]
  "Add governance rules to see effectiveness metrics.
   Policy effectiveness tracks hit rates, dead rules,
   and friction scores for each rule."

When rules exist but no traffic yet:
  Policy Effectiveness
  Rule Health Summary
    Active rules: 0/4        (none matched yet)
    Dead rules: —            (need 7+ days of data)
    High-friction: —         (need blocked calls to measure)
    Governance ROI: —        (building)
  
  "Rules are active but no matching traffic recorded yet.
   Effectiveness metrics appear after rules start matching."
```

**Comparative Eval View — Agents List (E5)**

```
When <2 agents:
  [Eval View toggle hidden — need 2+ agents to compare]

When agents exist but all are BUILDING:
  Eval View:
                      Governance  Capability  Risk      Drift     Rank
  pipeline-bot        building    building    —         building   —
  data-agent          building    building    —         building   —
  
  "Agent evals are building baselines. Rankings appear
   when at least 2 agents have active governance scores."
```

**Data Flows — Insights (C4)**

```
When no data flows detected:
  Sensitive Data Flows                              [none detected]
  "No PII or credential movement detected across
   tool call chains. Data flow tracking monitors
   how sensitive content enters through one tool
   and exits through another."
```

**Decision Quality Summary — Insights (E1 aggregate)**

```
When system-wide <100 decisions:
  Decision Quality Summary                          [BUILDING]
  "System-wide decision quality eval building.
   Need ~100 governance decisions with outcomes
   across all agents. Progress: 67/100."
```

**Policy Health — Insights (E4 summary)**

```
When no rules:
  Policy Health
  "No governance rules configured. Add rules to
   see policy health metrics."
```

#### Stats Strip Empty States

The Agent Governance Score strip at the top of Agent Ops shows `—` for metrics that haven't computed yet:

```
Full empty state (new agent, zero calls):
  Score: —       Band: —       Tool Gov: —/400    Signal: —/300    Ops: 75/300
  "Governance score builds after first tool calls"
```

Note: Ops Readiness often has a score immediately (checks config state, not behavior). So the strip might show `— | — | — | 75` on first load.

#### Activity Feed Empty States

```
When no calls recorded:
  Activity (24h)
  [empty hourly chart with gray placeholder bars]
  "No tool or model calls recorded in the last 24 hours.
   Activity appears here as this agent makes calls."

When calls exist but no signals:
  Signals section:
  "No PII, credentials, or destructive patterns detected."
  (single line, muted text — not a card, just inline note)

When calls exist but no errors:
  Error server section hidden (progressive disclosure)
```

#### Monitoring Config Empty State (Agent Config)

```
When agent is newly created and has default config:
  Monitoring
  "All monitoring is enabled by default. Toggle
   individual dimensions to customize what's tracked
   for this agent."
  
  All checkboxes pre-checked with default values.
  No "empty" state per se — config always has defaults.
```

---

## How Evals Feed Back Into Governance

Evals are not just dashboards — they create a **feedback loop**:

### Phase 3B Integration (attribute-based policies)

When evals mature, their outputs become policy-evaluable attributes:

| Eval Metric | Attribute Name | Policy Use |
|---|---|---|
| Capability proficiency score | `agent:capabilityScore` | "If capability < 50, require approval for WRITE operations" |
| Decision accuracy | `agent:decisionAccuracy` | "If accuracy < 70%, escalate all decisions to admin review" |
| Tool reliability | `tool:reliabilityScore` | "If tool reliability < 80%, add retry/fallback rule" |
| Drift composite | `agent:driftScore` | "If drift > 0.5, temporarily tighten governance" |

This is **progressive autonomy**: agents with high capability and high governance accuracy earn relaxed rules. Agents struggling earn tighter guardrails. The system self-tunes based on evidence.

### Recommendation Engine Enhancement

The existing recommendation engine (4 types: unprotected_critical_tool, pii_exposure, destructive_sql, rate_limit) can consume eval data to generate smarter recommendations:

- **From E1 (decision quality):** "Rule #3 has 92% friction score — consider relaxing or converting to rate_limit"
- **From E2 (capability):** "admin-bot has 23% success on writes — recommend adding approval requirement for WRITE tools"
- **From E3 (tool reliability):** "send_notification fails 35% — recommend adding circuit breaker or fallback"
- **From E4 (policy effectiveness):** "3 dead rules detected — recommend cleanup"

---

## Implementation Order

### Phase 1: Surface Hidden Features + Rename to Eval Language

Low risk — backend already computes most of these. Frontend + minor backend.

| Item | Effort | Dependencies |
|------|--------|-------------|
| Rename "Compliance Score" → "Agent Governance Score" across UI | Small | None |
| C1: Alerts Card in Agent Ops | Small | New component, calls `/admin/v1/status` |
| C2: Workflow Patterns Card | Small | Calls existing `/admin/v1/workflows/observed` |
| C3: Error Correlation Card | Medium | New endpoint: `GET /admin/v1/agents/{id}/error-correlations` |
| C4: PII Data Flow in Insights | Medium | New endpoint: `GET /admin/v1/agents/{id}/data-flows` |
| C5: Argument diffs in Activity detail | Small | Calls existing `/admin/v1/calls/{id}/diff` |
| Agent Ops section restructure (4 groups) | Medium | Reorganize existing cards into sections |

### Phase 2: Drift Dimensions + Structural Safety

Medium risk — extends existing infrastructure.

| Item | Effort | Dependencies |
|------|--------|-------------|
| A1: Sequence drift (Markov backend + UI) | Medium | Extend `baseline/tracker.go` |
| A2: Risk distribution drift (JSD backend + UI) | Small | Same JSD algo, different source |
| B1-B4: Safety rails backend (4 detectors) | Medium | New files in `internal/detect/` |
| Safety Rails Card UI | Medium | New component |
| Monitoring config (backend + Agent Config UI) | Small | `MonitoringConfig` struct |

### Phase 3: Governance Evals

Medium risk — new computation logic, but all data already in audit.

| Item | Effort | Dependencies |
|------|--------|-------------|
| E1: Decision Quality backend + Card | Medium | Correlate audit decisions with outcomes |
| E2: Agent Capability backend + Card | Medium | Aggregate outcomes by tool category |
| E3: Tool Reliability in Server Ops | Small | Cross-agent aggregation query |
| E4: Policy Effectiveness in Rules page | Medium | Rule hit tracking + friction detection |
| E5: Comparative Eval View in Agents list | Medium | Multi-dimension scoring + ranking |

### Phase 4: Cross-Entity Features + Integration

| Item | Effort | Dependencies |
|------|--------|-------------|
| C6: Schema change detection | Medium | Diff tool schemas on refresh |
| D1: Cross-agent server correlation | Medium | Temporal correlation |
| Insights page aggregate evals | Small | Combines E1, E4 summaries |
| Activity page annotations (loops, diffs, FP indicators) | Small | Consumes detection + eval data |
| Eval metrics as recommendation engine inputs | Medium | Extends existing recommend/ |

---

## Overlap Analysis: Drifts vs Safety Rails vs Evals

| Concern | Drift | Safety Rail | Eval | How They Differ |
|---------|-------|-------------|------|-----------------|
| "Agent calling too much" | Volume drift (EWMA) | Fan-out (calls/sec) | — | Drift: gradual. Rail: instant. |
| "Agent doing something new" | Tool distribution JSD | Loop/repetition | — | Drift: new tool in mix. Rail: stuck in cycle. |
| "Agent calling in wrong order" | Sequence drift (Markov) | Loop detection (A->B->A) | — | Drift: order changed over days. Rail: circular now. |
| "Agent doing risky things" | Risk distribution drift | — | Capability eval | Drift: risk shift trend. Eval: proficiency grade. |
| "Agent failing more" | Outcome drift | — | Decision quality, capability | Drift: success rate dropped. Eval: why and whose fault. |
| "Rules not working" | — | — | Policy effectiveness | Evals only — meta-evaluation. |
| "Tools are broken" | — | — | Tool reliability | Evals only — cross-agent analysis. |
| "Which agent is best" | — | — | Comparative ranking | Evals only — multi-agent comparison. |

**No reinvention.** Each pillar answers different questions at different timescales. Drift observes change. Safety prevents harm. Evals measure effectiveness.

---

## Open Questions

1. **Alert retention:** How long to keep alerts in the ring buffer? Currently 50. Should we persist to audit table for history?
2. **Loop detection action:** Should loops block by default or just alert? Recommendation: alert-only initially (observe-first philosophy), admin can enable blocking per-agent.
3. **Workflow pattern minimum frequency:** What percentage threshold for "discovered" pattern? 5%? 10%?
4. **Cross-agent correlation sensitivity:** How tight should the temporal window be? 30s? 60s?
5. **Schema change impact scope:** Should we auto-notify agents using the changed tool, or just show in Server Ops?
6. **Decision quality false positive definition:** "Same agent, same tool, similar args, succeeded within window" — how wide is "similar"? Same tool only? Same tool + same arg keys?
7. **Eval cold start threshold:** 100 decisions for decision quality, 50 calls per category for capability. Too high? Too low?
8. **Comparative eval weights:** Governance 30%, Capability 25%, Risk 20%, Drift 15%, Safety 10% — should these be admin-configurable?
9. **Policy effectiveness: dead rule threshold:** 30 days with no match = dead? Some rules protect against rare-but-critical events.
10. **Eval terminology in UI:** Use "Evals" explicitly in section headers, or keep it implicit? "Evals" is industry jargon — does it help or confuse non-technical admins?

---

## Risks

| Risk | Mitigation |
|------|-----------|
| Hot path latency from structural detection | Loop/repetition checks are O(1) hash lookups. Depth counter is atomic increment. No measurable impact. |
| Alert fatigue from drift + safety + evals + alerts | Progressive disclosure — cards hidden until data exists. Cooldown (5 min). Per-agent toggles. |
| UX complexity — too many cards in Agent Ops | Section headers create scannable groups. Advanced cards only appear when data exists. |
| Sequence drift cold start | Same BUILDING->SHADOW->ACTIVE stages. Markov matrix needs ~50 sequential calls. |
| Fan-out false positives | Per-agent configurable limits. Default soft limit is generous (10/s). |
| Decision quality accuracy | False positive detection is heuristic — "similar calls succeeded" doesn't prove the block was wrong. Clear tooltip explaining methodology. |
| Policy effectiveness misidentifying critical-but-rare rules as "dead" | 30-day threshold with admin override — admin can mark a rule as "rare but intentional" to suppress dead-rule warnings. |
| Comparative eval gaming | Agents ranked by weighted score could incentivize optimizing metrics over substance. Weights should be transparent and adjustable. |
| Eval terminology alienating non-technical admins | Test with users. Fallback: use descriptive names ("Decision Quality", "Agent Capability") without the word "eval" in headers, but use it in docs/tooltips. |
