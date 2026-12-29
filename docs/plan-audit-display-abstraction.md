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
  RequestID           string
  Timestamp           time.Time
  Agent               string
  Provider            string  // "anthropic" | "openai" | "ollama" | "n8n" | "langchain"
  Decision            string  // "allowed" | "blocked" | "rate_limited"
  
  // Tokens (universal)
  InputTokens         int
  OutputTokens        int
  CachedTokens        *int   // nil if unsupported (OpenAI, Ollama, n8n, LangChain)
  Cost                float64
  
  // Governance (universal)
  Signals             []Signal
  RuleMatched         *string
  
  // Context (provider-specific, abstracted via ExecutionContext)
  Execution           ExecutionContext
  
  // Raw metadata for edge cases
  Metadata            map[string]interface{}
}

type Signal struct {
  Type               string    // "ssn" | "phone_us" | "sql_injection" | etc.
  Severity           string    // "critical" | "warning" | "info"
  IsFromCurrentInput bool      // Does this come from fresh user input (not history/system)?
  Provider           string    // "scanner" | "rule_engine" | "detector"
  Message            string    // Human-readable signal description
}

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

### Layer 2: Provider Adapters

**Interface (provider-agnostic):**

```go
type AuditContextProvider interface {
  // Parse raw request/response into ExecutionContext
  Parse(request, response []byte) (ExecutionContext, error)
  
  // Identify which message is the "current input" (varies by provider)
  DetectCurrentInput(ctx ExecutionContext) *MessageContext
  
  // Determine if this call is internal (retry, optimization, etc)
  IsInternalCall(prevCtx, currCtx ExecutionContext) (bool, string)
  
  // Get cache metadata if supported
  GetCacheMetadata(response []byte) *CacheMetadata
}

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

### Phase 1: Claude + OpenAI (2-3 sessions)

**Goals:**
- Implement `AuditEntry` data model
- Implement `AnthropicContextProvider` and `OpenAIContextProvider`
- Implement `ConversationTurnGrouping`
- Update gateway to emit scoped signals and execution context
- Update dashboard to display Option A grouping

**Effort:** 2-3 days (Claude specialist)
**Tests:** Unit tests for grouping logic, integration tests for Anthropic + OpenAI

### Phase 2: Ollama (1 session)

**Goals:**
- Reuse OpenAI provider adapter (or minimal delta)
- Add Ollama to provider registry
- E2E test

**Effort:** 2-4 hours
**Tests:** E2E with Ollama mock server

### Phase 3: n8n (2 sessions)

**Goals:**
- Design and implement `DAGNodeGrouping`
- Implement `N8nContextProvider`
- Update dashboard for DAG rendering (no system context, different labels)

**Effort:** 4-6 days
**Tests:** Unit tests for DAG logic, integration with n8n mock

### Phase 4: LangChain (2 sessions, optional)

**Goals:**
- Detect execution mode at runtime (agent vs chain)
- Implement `AgentStepGrouping`
- Add LangChain provider detection
- E2E test with LangChain agent

**Effort:** 6-8 days
**Tests:** E2E with LangChain mock agents

---

## Unknowns & Open Questions

1. **N8n workflow grouping:** How do we detect "related nodes" in a DAG? By execution_id + timestamp proximity? By workflow structure?
2. **LangChain agent memory:** How much of ConversationMemory should we display? Full history or just recent N turns?
3. **Multi-step retry detection:** If Claude Code makes 5 calls for one user input, how do we distinguish "optimization" from "error retry"? By observing token deltas? Response status?
4. **UI state persistence:** Should "System context collapsed/expanded" state be per-group or global per session?
5. **Performance at scale:** Dashboard with 100+ calls per session — paginate by group? Lazy load entries?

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

### Phase 1 (Claude/OpenAI)

- [ ] Signals appear ONLY on current user message
- [ ] All calls in a group are visible (not merged)
- [ ] Token counts are accurate per call
- [ ] System context is collapsed and labelled
- [ ] Developer can identify why a call was made (new input vs internal)
- [ ] Dashboard renders without layout jank

### Phase 2+ (Multi-provider)

- [ ] Provider adapter pattern works for Ollama without major changes
- [ ] DAG grouping is distinct from conversation grouping
- [ ] No code duplication between Anthropic/OpenAI providers
- [ ] All providers pass e2e tests

---

## References

- Logs analyzed: `2026-12-28T19:06:27 - 2026-12-28T19:23:15` (SSN detection case)
- Current code: `internal/models/anthropic_handler.go` (line ~214-260)
- Dashboard code: `web/src/components/ActivityPage.tsx`
- Current audit data model: `internal/audit/store.go`
- Anthropic API spec: https://platform.claude.com/docs/en/api/messages

---

## Next Steps (New Session)

1. **Refine unknowns:** Decide on n8n DAG grouping strategy, LangChain memory handling, retry detection logic
2. **Review Phase 1 design:** Get alignment on `AuditEntry` schema before coding
3. **Build data model:** Implement `AuditEntry`, `ExecutionContext`, `Signal` types
4. **Build provider adapters:** Start with `AnthropicContextProvider`
5. **Build grouping logic:** Implement `ConversationTurnGrouping`
6. **Update gateway:** Emit new metadata in audit events
7. **Update dashboard:** Render Option A grouping

---

**Status: Ready for refinement in next session.**
