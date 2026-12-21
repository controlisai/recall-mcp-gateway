# Plan: Agent Operations Tab Enhancements

**Status:** Draft — not started  
**Date:** 2026-12-21

---

## Context

The Agent detail Operations tab currently shows two sections: Tool Calls (session) and Model Usage (24h). Both are functional but sparse. The tab should provide a comprehensive operational view of agent activity.

---

## Proposed sections (priority order)

### 1. Model Usage (24h) — move first
- Source: `/admin/v1/models/usage/summary?agent=X`
- Shows: calls, tokens (input/output/cached), cost, top models used
- Already exists, just reorder to top position

### 2. Tool Calls (session) — move second
- Source: SSE feed entries filtered by agent
- Shows: total/allowed/blocked counts
- Already exists

### 3. Top Models
- Source: same usage summary `by_model`
- Shows: bar chart or ranked list of models by calls or cost
- Useful for understanding which models this agent prefers

### 4. Top Tools
- Source: audit entries filtered by agent
- Shows: most-called tools with server names, call counts

### 5. Budget Spend (read-only view)
- Source: `/admin/v1/models/budget/status?agent=X`
- Shows: current spend vs limits as progress bars (same as Config tab but read-only, no edit controls)
- Only shown when agent has budget configured

### 6. Rate Limit Status
- Source: rule engine state
- Shows: current rate counters for active rate-limited rules affecting this agent
- Requires new API endpoint or extending existing rules data

### 7. Signal History
- Source: audit entries with signals
- Shows: PII/credential signals detected in this agent's calls, grouped by type
- Useful for compliance monitoring per agent

### 8. Baseline Anomalies
- Source: baselines data for this agent
- Shows: token/cost spikes vs EWMA baseline, anomaly indicators
- Requires extending baseline API to filter by agent

### 9. Recent Activity (mini-feed)
- Source: `/admin/v1/audit/search?agent=X&limit=20`
- Shows: last N calls (tool + model) as a compact feed
- Quick view without switching to Activity tab

---

## Layout

2-column grid matching provider Operations tab pattern:
- Left: Model Usage + Tool Calls + Signals
- Right: Top Models + Top Tools + Budget Spend

Full-width below: Recent Activity

---

## Not decided yet

- Time range selector (24h, 7d, 30d) — currently hardcoded to 24h/session
- Export capability for agent operational data
- Alerting thresholds per agent
