# Audit Display & Provider Abstraction Plan

**Date:** 2026-12-28  
**Status:** Design Phase (ready for refinement)  
**Author:** Claude Code + Kiran Pichika

---

## Overview

Design and implement an audit display system that shows API calls and governance signals in a developer-centric way, while abstracting the display logic to work across multiple LLM providers (Anthropic, OpenAI, Ollama) and agent frameworks (n8n, LangChain).

---

## Problem Statement

Currently, the gateway's audit feed has three issues:

1. **Signals are cumulative** — PII detected in earlier turns shows up on later calls, confusing developers
2. **Calls are poorly grouped** — multiple API calls for the same user input are shown separately without context
3. **Provider-agnostic display is undefined** — Option A (grouped, provider-aware) exists only in concept; not abstracted for multi-provider support

**Goal:** Show developers WHAT Claude Code is doing, WHERE signals came from, and WHY their message was flagged.

**Multi-framework consolidation:** The live feed displays audit entries from multiple agent types (Claude Code, OpenAI, Ollama, n8n, LangChain) for the same user session. Framework-specific grouping happens at the write path; consolidation happens at read time.

---

## Two-Tier API Routing & Feed Consolidation

### Routing Strategy

```
Write Path:
  POST /audit/claude-code        → Claude Code MCP + LLM calls (Anthropic passthrough)
                                   Groups: Option A (System → History → Current calls)
                                   Signals: Scoped to current user message
  
  POST /audit/calls              → All other frameworks (OpenAI, Ollama, n8n, LangChain)
                                   Groups: ConversationGrouping | DAGGrouping | AgentGrouping
                                   Signals: Unified scoping logic per framework

Read Path:
  GET /audit/entries             → Unified consolidated feed
                                   Pagination: Cursor-based, merges both sources
                                   Filtering: Agent, framework, signal, timerange
                                   Ordering: Merged timestamp (most recent first)
                                   Response: Single AuditEntry schema (framework metadata optional)

Dashboard:
  /ws/audit                      → SSE relay of real-time entries (unchanged)
  Single unified feed display    ← Consolidated from both write paths
```

### Why This Design?

| Strategy | Benefit | Trade-off |
|----------|---------|-----------|
| **Separate write paths** | Framework-specific logic isolated; Claude Code can evolve independently | Minor: handlers in different packages |
| **Single read endpoint** | No N+1 problem; UI stays simple; pagination works across sources | Minor: backend aggregation logic |
| **Unified response schema** | Frontend renders all entries through single type; framework-agnostic UI | Optional fields for framework metadata |
| **Cursor-based pagination** | Efficient for large feeds (1000+ calls); next page knows which source to fetch | Cursor format encodes position: `base64(timestamp,source,offset)` |

---

## Design: Option A (Grouped Feed)

### Display Structure

```
User Input Session
├─ System Context (collapsed, greyed, 50% opacity)
│  └─ System Prompts: 2 blocks, 27.5KB
│     [Expandable to view full text for debugging]
│
├─ Conversation History (collapsed, greyed)
│  └─ Prior Turns: 3 exchanges visible
│     [Expandable to review context]
│
└─ Current Turn Calls (expanded by default, normal contrast)
   ├─ Call 1: /v1/messages (stream) — User message
   │  Request ID: msg-... | 2m 42s ago
   │  Agent: claude-local | Model: claude-haiku
   │  Status: ✓ Allowed
   │
   │  Tokens: 10 input · 114 output · $0.000464
   │  Cached: 0 tokens
   │  Governance: No rule matched → default allowed
   │
   │  Signals: ssn [critical] phone_us [warning]
   │  Prompt (from current user input): "here is my ssn ___"
   │
   ├─ Call 2: /v1/messages (stream, internal) — Retry
   │  Request ID: msg-... | 2m 40s ago
   │  Tokens: 10 input · 206 output · $0.003255
   │  Cached: 30,292 tokens [System prompt cached]
   │  Governance: No rule matched → default allowed
   │  Signals: (none — no new user message in this call)
   │
   └─ Call 3: /v1/messages (stream, internal) — Refinement
      Request ID: msg-... | 2m 35s ago
      Tokens: 302 input · 412 output · $0.003255
      Cached: 30,324 tokens
      Governance: No rule matched → default allowed
      Signals: (none — conversation history only)
```

### Key Principles

1. **Atomicity preserved** — Each HTTP request is displayed separately; tokens/costs are accurate per call, not merged
2. **Signals scoped to current input** — Only the message containing fresh user input shows governance signals
3. **Provider/framework context** — System prompts, conversation structure, caching visibility adapt to provider type
4. **Developer transparency** — Show why a call was made (new input vs internal retry vs optimization)
5. **Progressive disclosure** — System context and history collapsed by default; user can expand for debugging

---

## Implementation Layers

### Layer 1: Data Model (Provider-Agnostic)

```go
type AuditEntry struct {
  // Core identity (all sources)
  RequestID           string
  Timestamp           time.Time
  AgentID             string
  
  // Framework & provider identification (unified for consolidation)
  FrameworkType       string    // "claude-code" | "openai" | "ollama" | "n8n" | "langchain"
  Provider            string    // "anthropic" | "openai" | "ollama" | "n8n" | "langchain" (same as framework for now)
  CallType            string    // "tool" | "model" (MCP vs LLM)
  
  // Governance & decision
  Decision            string    // "allowed" | "blocked" | "rate_limited"
  Signals             []Signal
  RuleMatched         *string
  
  // Tokens (universal)
  InputTokens         int
  OutputTokens        int
  CachedTokens        *int      // nil if unsupported (OpenAI, Ollama, n8n, LangChain)
  Cost                float64
  
  // Grouping metadata (for consolidated feed display)
  ContextID           string    // system context hash | conversation turn | DAG node | agent step
  GroupingType        string    // "conversation_turn" | "dag_node" | "agent_step"
  IsSystemCall        bool      // true for cache checks, internal retries, background operations
  RetrySequence       int       // 0 = first attempt, 1+ = retry number, -1 = not a retry
  
  // Framework-specific context (optional, populated by write path)
  Execution           ExecutionContext  // varies by framework
  
  // Raw metadata for edge cases
  Metadata            map[string]interface{}
}

type Signal struct {
  Type               string    // Framework-agnostic: "PII" | "SQL_INJECTION" | "CREDENTIAL" | "CACHE_HIT" | "NODE_TIMEOUT" | "AGENT_LOOP"
  Severity           string    // "critical" | "warning" | "info"
  IsFromCurrentInput bool      // Does this come from fresh user input (not history/system)?
  Provider           string    // "scanner" | "rule_engine" | "detector"
  Message            string    // Human-readable signal description
  
  // Framework-specific signal types (Claude Code only):
  // - "CACHE_HIT" (Anthropic cache observability)
  // - "INTERNAL_RETRY" (last user msg unchanged)
  // - "STREAMING_ERROR" (SSE parse fail)
  
  // Framework-specific signal types (n8n only):
  // - "NODE_TIMEOUT"
  // - "DAG_CYCLE"
  
  // Framework-specific signal types (LangChain only):
  // - "AGENT_LOOP" (iteration count threshold)
  // - "MEMORY_SATURATION" (context window > 80%)
}

### Grouping & Consolidation Interface

```go
// AuditContextProvider abstracts framework-specific grouping logic
type AuditContextProvider interface {
  // Framework name ("anthropic", "openai", "ollama", "n8n", "langchain")
  Framework() string
  
  // Extract current input from raw request (framework-specific logic)
  DetectCurrentInput(rawRequest []byte) (*MessageContext, error)
  
  // Parse request/response into ExecutionContext (framework-specific)
  ParseContext(request, response []byte) (*ExecutionContext, error)
  
  // Group audit entries by logical unit (varies per framework)
  GroupEntries(entries []AuditEntry) []AuditGroup
  
  // Optional: Framework-specific retry detection (default: check if messages unchanged)
  IsRetryCall(prevEntry, currEntry *AuditEntry) bool
}

type AuditGroup struct {
  ID                  string          // system context hash | conversation turn | DAG node | agent step
  Label               string          // display name: "User input: 'hello'", "Node: query_db", "Step 3: tool call"
  Timestamp           time.Time
  GroupingType        string          // "conversation_turn" | "dag_node" | "agent_step"
  Entries             []AuditEntry    // all calls in this group
  Collapsed           bool            // UI state: true for system context, history; false for current turn calls
  
  // Optional context (varies by framework)
  SystemContext       *MessageContext // nil for n8n, LangChain
  ConversationHistory []MessageContext // nil for n8n, LangChain
  NodeMetadata        *NodeMetadata    // non-nil only for n8n
  AgentMetadata       *AgentMetadata   // non-nil only for LangChain
}

// Implementations (write path uses these automatically)
type ConversationTurnGrouping struct{}  // Anthropic, OpenAI, Ollama
type DAGNodeGrouping struct{}           // n8n
type AgentStepGrouping struct{}         // LangChain
```

### Framework-Specific Metadata

```go
type NodeMetadata struct {
  NodeID        string    // n8n node identifier
  ExecutionID   string    // n8n workflow execution ID
  PreviousNode  string    // n8n previous node name
  NodeLabel     string    // n8n node display name
}

type AgentMetadata struct {
  AgentID       string    // LangChain agent identifier
  StepID        string    // agent step or iteration ID
  IterationNum  int       // which iteration this step belongs to
  MemoryState   string    // serialized agent memory (optional, for display)
}
```

type ExecutionContext struct {
  // For conversation-based (Claude, OpenAI, Ollama)
  SystemContext       *MessageContext  // nil if not applicable
  CurrentInput        *MessageContext  // The fresh user message in this call
  ConversationHistory []MessageContext // All prior turns
  
  // For DAG-based (n8n)
  NodeID              string
  WorkflowRunID       string
  NodeLabel           string
  
  // For agent-based (LangChain)
  AgentState          *AgentSnapshot
  
  // For all: metadata
  ExecutionType       string  // "conversation_turn" | "dag_node" | "agent_step"
  IsInternal          bool    // Is this an internal retry/optimization call?
  InternalReason      string  // "caching_optimization" | "retry" | "refinement"
}

type MessageContext struct {
  Role    string  // "user" | "assistant" | "system" | "tool_use" | "tool_result"
  Content string  // Text content (redacted if signals detected)
  Tokens  int     // Approximate token count for this block
  Index   int     // Position in conversation (0-indexed)
}
```

### Layer 2: Write Path - Framework-Specific Handlers

#### Route 1: `/audit/claude-code` (Claude Code MCP + Anthropic LLM)

```go
// Handler: internal/models/anthropic_handler.go (MCP proxy) + internal/models/handler.go (LLM proxy)
// Responsibility:
//   1. Extract current user message from messages array (last user message)
//   2. Scan ONLY current input for signals (IsFromCurrentInput = true)
//   3. Mark internal retries (compare with prior call's messages)
//   4. Populate AuditEntry with:
//      - FrameworkType = "claude-code"
//      - GroupingType = "conversation_turn"
//      - ContextID = hash(system context + conversation turn start)
//      - IsSystemCall = true if messages unchanged (retry/cache check)
//      - RetrySequence = 0 (first) or N (retry number)
//   5. Emit to audit store
//
// Grouping: Option A (System context collapsed → History collapsed → Current turn calls expanded)
// Signals: Scoped to current user message only
// Features: Cache visibility (CachedTokens field), streaming state, Anthropic-native format preservation
```

#### Route 2: `/audit/calls` (OpenAI, Ollama, n8n, LangChain)

```go
// Handlers: internal/models/ (OpenAI/Ollama via ChatCompletionsHandler)
//           internal/proxy/ (n8n/LangChain via CallToolHandler)
// Responsibility:
//   1. Framework detection from request (based on agent config or X-Framework header)
//   2. Use appropriate AuditContextProvider implementation
//   3. Extract current input per framework rules
//   4. Scan current input for signals (IsFromCurrentInput = true)
//   5. Detect internal retries using framework-specific logic
//   6. Populate AuditEntry with:
//      - FrameworkType = auto-detected ("openai" | "ollama" | "n8n" | "langchain")
//      - GroupingType = per framework ("conversation_turn" | "dag_node" | "agent_step")
//      - ContextID = appropriate identifier per framework
//      - IsSystemCall = true for cache checks, node re-execution, agent step retries
//      - RetrySequence = retry number or -1 (not a retry)
//   7. Emit to audit store
//
// Implementations:
//   - OpenAI/Ollama: Reuse 90% of Anthropic logic (no cache tokens)
//   - n8n: DAG grouping by {execution_id, node_id}
//   - LangChain: Agent step grouping by {agent_id, step_id}
```

### Layer 2.5: Read Path - Unified Consolidation

#### Route 3: `GET /audit/entries` (Unified Feed)

```go
// Handler: internal/admin/audit_handlers.go
// Query params:
//   cursor?        - base64(timestamp,source,offset) for pagination
//   limit=50       - 50 default, max 500
//   framework?     - filter: "claude-code,openai" or empty (all)
//   agent?         - filter by agent ID
//   signal?        - filter by signal type
//   from, to?      - time range filter
//
// Response:
// {
//   entries: [
//     // All entries merged and timestamp-sorted, most recent first
//     {
//       requestId: "model-1234567890",
//       timestamp: "2026-12-28T19:30:45Z",
//       agentId: "claude-code",
//       frameworkType: "claude-code",
//       callType: "model",
//       decision: "allowed",
//       signals: [...],
//       contextId: "ctx-abc123",           // system context hash
//       groupingType: "conversation_turn",
//       isSystemCall: false,
//       retrySequence: 0,
//       inputTokens: 150,
//       outputTokens: 320,
//       cachedTokens: 0,
//       cost: 0.00123
//     },
//     {
//       requestId: "api-9876543210",
//       timestamp: "2026-12-28T19:30:40Z",
//       agentId: "openai-agent-1",
//       frameworkType: "openai",
//       callType: "model",
//       decision: "allowed",
//       signals: [],
//       contextId: "turn-2",
//       groupingType: "conversation_turn",
//       isSystemCall: false,
//       retrySequence: -1,  // not a retry
//       inputTokens: 200,
//       outputTokens: 150,
//       cachedTokens: null,  // OpenAI has no cache support
//       cost: 0.00089
//     }
//   ],
//   nextCursor: "eyJ0cyI6IjE2OWE5YjMxIiwic3JjIjoiY2FsbHMiLCJvZmYiOjUwfQ==",
//   total: 5234
// }
//
// Implementation strategy:
//   1. Query both audit stores (Claude Code entries, Common entries) separately
//   2. Load limit entries from each with cursor position tracking
//   3. Merge results by timestamp (descending)
//   4. Apply filters (framework, agent, signal, time range)
//   5. Return limit entries + next cursor encoding merged position
```

### Internal Consistency: Signal Scoping & Detection

```go
// Shared detector pipeline (used by both write paths):
type ContentScanner interface {
  ScanText(text string) []SignalEntry
}

// Framework-agnostic signals detected:
// - PII (SSN, credit card, phone, email patterns)
// - SQL_INJECTION (command patterns)
// - CREDENTIAL (API key, token patterns)

// Framework-specific signals (optional, added per framework):
type RetryDetector interface {
  IsRetry(prevEntry, currEntry *AuditEntry) bool
}

// Implementations:
// - AnthropicRetryDetector: Compare messages arrays
// - OpenAIRetryDetector: Compare messages arrays (same logic)
// - OllamaRetryDetector: Compare messages arrays (same logic)
// - N8nRetryDetector: Compare node input hashes
// - LangChainRetryDetector: Compare tool name + step counter
```

### Provider Adapters (Original Interface - Refined)

type CacheMetadata struct {
  ReadTokens       int    // Tokens read from cache
  CreationTokens   int    // Tokens written to cache
  CacheTTLSeconds  int    // TTL (if applicable)
  CacheKey         string // Identifier for cached block
}
```

**Implementations:**

| Provider | Current Input Detection | Internal Call Detection | Cache Support |
|----------|------------------------|------------------------|----------------|
| **Anthropic** | Last user message in array | Compare message_count + system_bytes | ✓ native |
| **OpenAI** | Last message with role "user" | Same logic | ✗ none |
| **Ollama** | Last message with role "user" | Same logic | ✗ none |
| **n8n** | Node output (DAG context) | Detect node re-execution | ✗ none |
| **LangChain** | Agent input field (varies by agent type) | Detect step retry | ✗ none |

### Layer 3: Grouping Strategy (Provider-Specific)

**Interface:**

```go
type GroupingStrategy interface {
  // Group entries into logical audit "sessions" or "turns"
  Group(entries []AuditEntry) []AuditGroup
}

type AuditGroup struct {
  ID                  string          // Unique identifier for this group
  Label               string          // "User Input: 'here is my ssn...'" or "DAG Node: Classify Email"
  Timestamp           time.Time
  SystemContext       *MessageContext // nil for n8n
  ConversationHistory []MessageContext // nil for n8n
  Entries             []AuditEntry    // All calls in this group
  IsExpanded          bool            // UI state
}
```

**Implementations:**

**ConversationTurnGrouping (Claude, OpenAI, Ollama):**
- Group by: last message count where a USER message was added
- System context: shown once, collapsed
- History: shown once, collapsed
- All calls within group shown expanded

**DAGNodeGrouping (n8n):**
- Group by: node_id + execution_id
- No system context or history (not applicable)
- Each node execution is its own group

**AgentStepGrouping (LangChain):**
- Group by: agent_step_id or agent_iteration
- Context: memory state from ConversationBuffer (if present)
- Detect execution mode and use appropriate logic

### Layer 4: Signal Scoping

**Current behavior (broken):**
```go
// All messages in request → signals
for i, msg := range request.Messages {
  signals = append(signals, scanner.Scan(msg.Content))
}
// Result: Signals from messages[0] (old context) appear on current call
```

**New behavior (correct):**
```go
// Only current user input → signals
ctx := provider.Parse(request, response)
currentInput := provider.DetectCurrentInput(ctx)
if currentInput != nil {
  signals := scanner.Scan(currentInput.Content)
  for sig := range signals {
    sig.IsFromCurrentInput = true
  }
}
// Result: Signals only from messages[N] (fresh user input)
```

**Implementation in gateway:**

In `internal/models/anthropic_handler.go` (line ~260):

```go
// Before: Scan all messages
for i, rawMsg := range inspect.Messages {
  signals = append(signals, deps.Scanner.ScanText(extractText(rawMsg))...)
}

// After: Scan only current user message
currentUserIdx := findLastUserMessageIndex(inspect.Messages)
if currentUserIdx >= 0 {
  signals := deps.Scanner.ScanText(extractText(inspect.Messages[currentUserIdx]))
  // Mark signals as from current input
  for i := range signals {
    signals[i].IsFromCurrentInput = true
  }
}

// In audit event: Emit with metadata
emitAnthropicEvent(deps, requestID, agentID, inspect.Model, decision, "", identitySource, start, &anthropicAuditData{
  signals: signals,
  executionContext: ctx,  // new field
  isInternal: isInternalCall,  // new field
})
```

### Layer 5: Dashboard Rendering

**Component: AuditGroupRenderer**

```tsx
// Pseudo-code for React component
<AuditGroup group={group}>
  {/* System context, collapsed by default */}
  <SystemContextBlock context={group.SystemContext} />
  
  {/* Conversation history, collapsed by default */}
  <HistoryBlock history={group.ConversationHistory} />
  
  {/* All calls in this group, expanded */}
  {group.Entries.map((entry) => (
    <AuditEntryCard
      entry={entry}
      showSignals={entry.Execution.ExecutionType === "conversation_turn"}
      isInternal={entry.Execution.IsInternal}
    />
  ))}
</AuditGroup>
```

**Entry card structure:**

```
┌─ Call 1: /v1/messages (stream) — User message
│
├─ Request: msg-... | 2m 42s ago
├─ Agent: claude-local | Model: claude-haiku
├─ Status: ✓ Allowed
│
├─ Tokens: 10 in · 114 out · $0.000464 | Cached: 0
├─ Governance: No rule matched
│
├─ Signals:
│  ├─ ssn [critical]
│  └─ phone_us [warning]
│
└─ Prompt: "here is my ssn ___" [redacted]
```

---

## Applicability Across Providers

### Full Support (90%+ code reuse)

**Anthropic, OpenAI, Ollama**
- Conversation-based message structure
- Shared `ConversationTurnGrouping`
- Different `AuditContextProvider` implementations (mostly copy-paste)
- OpenAI & Ollama: Set `CachedTokens = nil`

### Partial Support (60% code reuse)

**LangChain**
- Two modes: conversation agent vs simple chain
- Need runtime mode detection
- Reuse conversation logic when available
- Fallback to simple node-step grouping for chains

### Requires New Design (30% code reuse)

**n8n**
- DAG-based execution (not conversation-based)
- New `DAGNodeGrouping` strategy
- New `ExecutionContext` variant (NodeID, WorkflowRunID, etc)
- Reuse Signal, Token, Decision, Governance logic

---

## Implementation Roadmap

### Phase 0: Foundation (THIS SESSION - In Progress)

**Goals:**
- Create plan document ✓ (you're reading it)
- Update CLAUDE.md with audit display requirements
- Fix passthrough mode invariant (preserve request format) ✓
- Identify current input message per request (gateway-side logic)

**Files:**
- `docs/plan-audit-display-abstraction.md` (this file)
- `CLAUDE.md` (audit section)
- `internal/models/anthropic_handler.go` (signal scoping)

### Phase 1: Claude Code + OpenAI + Consolidation (3-4 sessions)

**Goals:**
- Implement extended `AuditEntry` data model with framework metadata (FrameworkType, ContextID, GroupingType, RetrySequence)
- Implement write path: `/audit/claude-code` (Option A grouping) with signal scoping
- Implement write path: `/audit/calls` (common handler for OpenAI/Ollama; n8n/LangChain stubbed out)
- Implement read path: `GET /audit/entries` with cursor-based pagination and consolidation
- Implement `AnthropicContextProvider` and `OpenAIContextProvider` (90% reuse)
- Implement `ConversationTurnGrouping` for Anthropic and OpenAI
- Implement retry detection for both frameworks
- Update gateway to emit scoped signals with execution context
- Update dashboard to display merged feed with framework-aware rendering
- Implement per-framework tabs (Claude Code, OpenAI, All Activity)

**Key Files:**
- `/internal/audit/entry.go` — extend schema
- `/internal/audit/context.go` — ContextProvider interface + implementations
- `/internal/audit/handlers.go` — new consolidation endpoint
- `/internal/models/handler.go` — write path routing
- `/internal/proxy/server.go` — write path for n8n/LangChain (stubbed, populate framework fields)
- `/web/src/components/AuditHistory.tsx` — merged feed rendering
- `/web/src/lib/api.ts` — cursor pagination, multi-endpoint fetch

**Effort:** 3-4 days
**Tests:** Unit tests for grouping + pagination, integration tests for Anthropic + OpenAI + consolidation, E2E feed rendering

### Phase 2: Ollama (1 session)

**Goals:**
- Reuse `OpenAIContextProvider` (identical implementation)
- Register OllamaRetryDetector (same logic as OpenAI: messages comparison)
- Verify consolidation endpoint aggregates correctly
- Update dashboard: Ollama appears in framework filter
- E2E test with Ollama mock

**Effort:** 2-4 hours
**Tests:** E2E with Ollama mock server + consolidation end-to-end

### Phase 3: n8n + LangChain (2-3 sessions)

**Prerequisites:** Phase 1 consolidation layer complete

**Goals (n8n):**
- Implement `N8nContextProvider` and `DAGNodeGrouping`
- Implement `N8nRetryDetector` (node input hash comparison)
- Implement framework-specific signal types (NODE_TIMEOUT, DAG_CYCLE)
- Update write path `/audit/calls` to route n8n requests to N8nContextProvider
- Dashboard: n8n tab with DAG flow visualization (optional in phase 3; phase 3B)
- E2E test with n8n mock

**Goals (LangChain):**
- Implement `LangChainContextProvider` with mode detection (agent vs chain)
- Implement `AgentStepGrouping` for agent mode
- Implement `LangChainRetryDetector` (tool name + step counter)
- Implement framework-specific signal types (AGENT_LOOP, MEMORY_SATURATION)
- Update write path `/audit/calls` to route LangChain requests
- Dashboard: LangChain tab with agent state visualization (optional in phase 3B)
- E2E test with LangChain mock

**Effort:** 4-6 days (n8n 2-3 days, LangChain 2-3 days)
**Tests:** Unit tests for DAG/agent logic, integration tests with mocks, consolidation verification

### Phase 4: Dashboard Enhancements (1-2 sessions, optional)

**Goals:**
- DAG flow visualization for n8n (draw node connections, highlight current execution path)
- Agent memory visualization for LangChain (show tool calling history, state transitions)
- Drift/anomaly indicators across frameworks (unified signal badging)
- Framework-specific stats aggregation (call volume by framework, top frameworks by cost)
- Advanced filtering (multi-select frameworks, complex signal combinations)

**Effort:** 3-5 days
**Tests:** E2E with dashboard rendering validation

---

## Live Feed Consolidation Strategy

### Dashboard Display Pattern

The unified feed displays entries from all frameworks with framework-aware rendering:

```
Activity Feed (All Agents)
├─ Entry: Claude Code → "User input: 'explain regex' at 19:30:45"
│  ├─ System: 2 blocks, 27.5KB (collapsed)
│  ├─ History: 3 prior exchanges (collapsed)
│  └─ Calls: 3 current calls (expanded)
│     ├─ /v1/messages — 150 tokens in, 320 out, $0.00123
│     ├─ /v1/messages (internal retry) — 10 tokens in, 206 out, $0.00089
│     └─ /v1/messages (internal cache check) — 0 tokens in, 0 out, $0.00000
│
├─ Entry: OpenAI → "User: 'summarize this' at 19:30:40"
│  ├─ Conversation: 2 prior exchanges (collapsed)
│  └─ Call: 1 current call (expanded)
│     └─ /v1/chat/completions — 200 tokens in, 150 out, $0.00089
│
├─ Entry: n8n → "Workflow: query_database → process_results at 19:30:35"
│  ├─ DAG: query_database (node info)
│  │  └─ Inputs: FROM users WHERE id = ? → 1 result
│  ├─ DAG: process_results (node info)
│  │  └─ Inputs: 1 user record → processing
│  └─ Signals: SQL_INJECTION [warning] (detected in WHERE clause)
│
└─ Entry: LangChain → "Agent Step 5: tool_use at 19:30:25"
   ├─ Agent Iteration: 5
   ├─ Memory: Last 3 messages (collapsed)
   └─ Call: 1 tool invocation
      └─ calculator.multiply(2, 3)
```

### Pagination Strategy

**Problem:** 1000 Claude Code entries + 5000 OpenAI entries = merged cursor pagination

**Solution:** Encode both sources in cursor

```
Cursor Format: base64({
  timestamp: "2026-12-28T19:30:45Z",
  source: "claude-code" | "calls",           // which write path to fetch from next
  offset: 50,                                 // position within source
  total_offset: 1234                          // global position for counting
})

Example flow:
1. Request: GET /audit/entries?limit=50 (no cursor)
   → Fetch 25 from claude-code (most recent first)
   → Fetch 25 from calls (most recent first)
   → Merge by timestamp, return 50
   → NextCursor: { ts: ..., source: "calls", offset: 25, total_offset: 50 }

2. Request: GET /audit/entries?cursor=...&limit=50
   → Cursor indicates last fetch got 25 from calls, so start there
   → Fetch 25 more from calls (offset 25-50)
   → If calls exhausted, switch to claude-code, fetch more
   → Merge remaining + new batch, return 50
```

### UI Tab Structure

```
Dashboard Tabs:
  [All Activity]  ← unified stream, merged, timestamp-sorted
  [Claude Code]   ← /audit/entries?framework=claude-code (Option A grouping)
  [OpenAI]        ← /audit/entries?framework=openai (conversation grouping)
  [Ollama]        ← /audit/entries?framework=ollama (conversation grouping)
  [n8n]           ← /audit/entries?framework=n8n (DAG tree view)
  [LangChain]     ← /audit/entries?framework=langchain (agent step view)
```

### Scalability Measures

| Scenario | Strategy |
|----------|----------|
| **Realtime feed** | Cursor pagination (50 entries/page), no full merge in memory |
| **Large feeds** | Pre-computed hourly summaries in separate `audit_summaries` table, stats queries use these |
| **Per-framework deep dives** | Tab-specific API endpoint with framework-specific rendering (DAG tree for n8n, etc.) |
| **Search/filter across all** | Merged cursor endpoint with optional framework filter reduces result set |

---

## Unknowns & Open Questions

### Resolved (via architect review)

✅ **Feed consolidation strategy:** Use Option C (separate write paths, single read endpoint) with cursor-based pagination  
✅ **Response schema:** Single AuditEntry with optional framework metadata (FrameworkType, ContextID, GroupingType, RetrySequence)  
✅ **UI integration:** Merged feed with per-framework tabs and framework-aware rendering  
✅ **Retry detection:** Framework-specific detectors (messages unchanged for conversation-based, node input hash for n8n, etc.)  
✅ **Scalability:** Cursor pagination + hourly summary tables for pre-aggregated stats  

### Still To Refine

1. **N8n DAG grouping:** Group by {execution_id, node_id}? Or {execution_id, workflow_id}? How to show node dependencies in UI (flow diagram)?
2. **LangChain memory serialization:** How to safely serialize AgentState memory? Full history or summary? Redaction for sensitive data?
3. **Cursor pagination edge cases:** What happens if both sources have entries at same timestamp? Deterministic ordering by source name?
4. **UI state persistence:** Should collapsed/expanded state be per-entry-group or per-entry-type or global per session?
5. **Realtime feed updates:** SSE at `/ws/audit` currently broadcasts single entry. Should it emit grouped entries or keep flat?

---

## Risks & Mitigations

| Risk | Mitigation |
|------|-----------|
| Abstraction is premature (n8n/LangChain never happen) | Design for Anthropic first; mark n8n/LangChain parts as "future" with feature flags |
| Provider adapters diverge over time | Establish clear interface contract; write golden integration tests per provider |
| Signals become too noisy if we scan all messages | Phase 0 fix: only scan current input; revisit in Phase 1 if needed |
| Dashboard rendering becomes complex | Build reusable group/card components; test with Storybook |

---

## Success Criteria

### Phase 1 (Claude Code + OpenAI + Consolidation)

**Claude Code (Option A):**
- [ ] Signals appear ONLY on current user message
- [ ] System context is collapsed and labelled
- [ ] Conversation history is collapsed and labelled
- [ ] Current turn calls are expanded and grouped
- [ ] Developer can identify why a call was made (new input vs internal retry vs cache check)
- [ ] All calls in a group are visible (not merged)
- [ ] Token counts are accurate per call
- [ ] Cache visibility shows correctly (Anthropic only)

**OpenAI & Consolidation:**
- [ ] `/audit/calls` endpoint returns OpenAI entries with correct metadata (FrameworkType, ContextID, GroupingType)
- [ ] `/audit/entries` consolidation endpoint merges Claude Code + OpenAI entries by timestamp
- [ ] Cursor-based pagination works correctly across both sources
- [ ] Framework filter reduces result set properly
- [ ] No N+1 problem when fetching merged feed
- [ ] Dashboard renders merged feed without layout jank
- [ ] "All Activity" tab shows unified stream
- [ ] "Claude Code" tab shows only Claude entries with Option A grouping
- [ ] "OpenAI" tab shows only OpenAI entries with conversation grouping

**Common Abstractions:**
- [ ] `AuditEntry` schema supports all frameworks (FrameworkType, ContextID, GroupingType, RetrySequence)
- [ ] `AuditContextProvider` interface allows framework-specific logic
- [ ] Signal scoping logic is framework-agnostic
- [ ] Retry detection works for Anthropic and OpenAI

### Phase 2+ (Multi-provider)

- [ ] Ollama provider reuses 95%+ of OpenAI implementation
- [ ] n8n DAG grouping is distinct from conversation grouping
- [ ] LangChain agent step grouping works with mode detection
- [ ] No code duplication between conversation-based providers (Anthropic, OpenAI, Ollama)
- [ ] Consolidation endpoint aggregates all 5 frameworks correctly
- [ ] All providers pass e2e tests

---

## References

- Logs analyzed: `2026-12-28T19:06:27 - 2026-12-28T19:23:15` (SSN detection case)
- Current code: `internal/models/anthropic_handler.go` (line ~214-260)
- Dashboard code: `web/src/components/ActivityPage.tsx`
- Current audit data model: `internal/audit/store.go`
- Anthropic API spec: https://platform.claude.com/docs/en/api/messages

---

## Implementation Next Steps

### Session 2: Phase 1 Execution (Claude Code + OpenAI + Consolidation)

**Week 1: Data Model & Write Paths**
1. Extend `audit/entry.go`: Add FrameworkType, ContextID, GroupingType, RetrySequence fields
2. Create `audit/context.go`: Define AuditContextProvider interface + AuditGroup type
3. Implement `AnthropicContextProvider`: Frame detection, signal scoping, retry detection
4. Implement `OpenAIContextProvider`: Frame detection, signal scoping, retry detection
5. Update `/audit/claude-code` write handler: Populate framework metadata, emit grouped entries
6. Create `audit/handlers.go` stub for `/audit/calls`: Placeholder for multi-framework routing

**Week 2: Consolidation & Dashboard**
1. Implement `GET /audit/entries` consolidation endpoint: Cursor pagination, framework filter, timestamp merge
2. Update dashboard `AuditHistory.tsx`: Fetch from `/audit/entries`, render merged feed
3. Create framework tabs: "All Activity", "Claude Code", "OpenAI"
4. Implement framework-aware rendering: Option A for Claude Code, flat list for OpenAI
5. Write integration tests: Consolidation merging, pagination, filtering

**Week 3: Hardening & Refinement**
1. Performance testing: 1000+ entries, pagination latency
2. Edge case handling: Same timestamp across sources, cursor boundaries
3. SSE relay for `/ws/audit`: Ensure realtime updates still work
4. Documentation: API contracts, schema evolution
5. Refinement of remaining unknowns based on Phase 1 experience

---

## Plan Document Status

**Status: Ready for implementation in Phase 1 (next session)**

**Reviewed by:** Plan architect (AI design review completed)
**Two-tier architecture:** Approved (Option C: separate write paths, single read endpoint)
**Multi-framework consolidation:** Designed with cursor pagination and framework metadata
**Dashboard display pattern:** Approved (All Activity tab with per-framework tabs)

**Recommendation:** Start Phase 1 immediately. Framework abstraction is solid enough to implement without further refinement. Unknown questions (DAG grouping specifics, LangChain memory serialization) can be refined in Phase 3 when actually building those providers.
