# Plan: Model Routing Enhancements

**Status:** Draft — refining  
**Date:** 2026-12-21

---

## Context

The gateway's model proxy resolves client model requests to providers. Current resolution is: alias → infer provider type from name → pick best provider by priority/cost/latency → call adapter with model name as-is.

This works for simple cases but misses real market needs exposed by research on LiteLLM, Portkey, and Bifrost.

---

## Market Research Findings

### How competitors solve model→provider resolution

**LiteLLM** — The most mature routing model:
- **Deployment concept:** Each config entry is a "deployment" — a unique (model_name, provider, endpoint, key) tuple. Same `model_name` can have N deployments across different providers/regions.
- **Client sends:** `model_name` only (the virtual name). Router picks from all matching deployments.
- **Client has no per-request routing control.** The **operator** sets the routing strategy (priority, cost, latency, least-busy, weighted round-robin) at the system level, and the router applies it to all requests for that model group.
- **Client's only levers:** model name (which group to target), session ID (pin to a deployment for conversation continuity).
- **Outbound rewrite:** `model_name` (client-facing) ≠ `litellm_params.model` (sent to provider). E.g., client sends `gpt-4o`, Azure deployment receives `azure/gpt-4o-eastus`.

**Portkey:**
- **Virtual keys + configs:** Client sends a config ID (via `x-portkey-config` header) that selects a pre-configured routing policy. The config defines the strategy (fallback, load-balance, conditional), not the client.
- **Explicit provider syntax:** `@provider-name/model` to force a specific provider.
- **Strategies:** fallback (ordered), load-balance (weighted), conditional routing.
- **Per-request strategy switching:** Client can pass different config IDs per request, but each config is admin-defined.

**Bifrost:**
- **Per-key deployment mappings:** Each API key carries model→deployment name mappings.
- **Per-key allowed/blocked models:** Key-level model filtering.

### Key insight: routing is an operator decision, not a client decision

All three platforms agree: the client sends a model name. The operator (admin) configures how that model name maps to providers. The client does not express "I want cheap" or "I want fast" per request — that's the operator's routing strategy.

This validates our existing `SelectionStrategy` (priority/cost/latency) as the right abstraction. The gap isn't client-side control — it's that **our router can't see all the providers that serve a given model.**

---

## Two scenarios for same model across providers

### Scenario A: Same model, same provider type (e.g., Azure East US + Azure West EU)

**Client sends:** `gpt-4o`  
**Client expectation:** "Route it to the best available Azure region."

**Current behavior:** Both Azure providers have `gpt-4o` in `AllowedModels`. `InferProviderType` returns "azure" for both. `findBestProvider` picks by priority. Fallback chain includes both.

**Gap:** Works for priority-based failover. Doesn't support deployment name rewriting (`gpt-4o` → `my-gpt4-eastus`).

### Scenario B: Same model, different provider types (e.g., `gpt-4o` on OpenAI + Azure)

**Client sends:** `gpt-4o`  
**Client expectation:** "Use the best one per the operator's strategy."

**Current behavior:** `InferProviderType("gpt-4o")` returns `openai`. Azure providers are **never considered** because type inference picks one type.

**Gap:** Cross-type fallback doesn't work without explicit aliases. LiteLLM handles this natively — all deployments for a model_name are considered regardless of provider type.

### Should we enforce unique model-per-provider?

**No.** Same model across multiple providers is a core market need:
- Geo-redundancy (Azure East + West)
- Cost arbitrage (OpenAI direct vs Azure committed spend)
- Availability (primary OpenAI, fallback Azure)
- Dev/prod (Ollama local vs cloud provider)

---

## What to implement

### Feature 1: AllowedModels-first resolution (strategy-based routing)

**Problem:** When client sends `gpt-4o` and it exists on both an `openai` provider and an `azure` provider, `InferProviderType` picks only `openai`. Azure is unreachable without an explicit alias.

**Root cause:** Resolution uses provider **type** as the primary lookup key. But the real question is: "which providers serve this model?" — answered by `AllowedModels`, not by type inference.

**How LiteLLM/Portkey solve it:** They don't infer provider type from the model name at all. They scan all providers that explicitly list the model, then apply the operator's strategy. Type inference doesn't exist in their model — every model→provider mapping is explicit.

#### Why empty AllowedModels is excluded from strategy-based scan

If included, a provider with empty `AllowedModels` (e.g., an Ollama server) would match **every** model name and appear in chains for `gpt-4o`, `claude-*`, everything. An Ollama server can't run `gpt-4o`.

Rule:
- **Explicit AllowedModels** = "I serve exactly these models" → participates in strategy-based scan
- **Empty AllowedModels** = "I'll try whatever you send" → only reachable via type inference fallback

#### Global setting: inference fallback toggle

The Routing tab already shows the selection strategy. Add a toggle:

**"Enable inference-based fallback"** (default: ON for backward compatibility)
- **ON:** If strategy-based scan finds no results, fall through to type inference
- **OFF:** Only strategy-based scan. Forces admins to be explicit about which providers serve which models.

Stored in `model_config` table as `inference_fallback: "true"/"false"`.

#### Code changes

```go
// New in registry.go
func (r *Registry) findByAllowedModels(modelName string) []ProviderConfig {
    var matches []ProviderConfig
    for _, p := range r.providers {
        if !p.Enabled || len(p.AllowedModels) == 0 {
            continue
        }
        for _, m := range p.AllowedModels {
            if strings.EqualFold(m, modelName) {
                matches = append(matches, p)
                break
            }
        }
    }
    r.sortByStrategy(matches)
    return matches
}
```

No schema changes. Pure logic refactor in `registry.go`.

---

### Feature 2: Agent model access (provider, model) map

**Problem:** Current `AllowedModels` is model-name only with a separate `ModelAccessRestricted` bool. With cross-type resolution making more providers visible for the same model, there's no way for an agent to say "I can use gpt-4o, but only on azure-eastus." Separate `AllowedModels` + `AllowedProviders` fields can't express "gpt-4o only on azure, but claude-* on any provider" without splitting into two agents.

**Use cases:**
- Data residency: "PII agent must only use EU-region Azure, never US OpenAI"
- Cost control: "Intern bot gets Ollama only, not the expensive OpenAI key"
- Security: "Internal agent must never hit external APIs"
- Mixed policies: "gpt-4o on azure-eastus only, but claude-* on any provider"

**Design: `AllowedModelAccess` — a list of (provider, model) pairs**

```go
type ModelAccessEntry struct {
    Provider string `json:"provider" yaml:"provider"` // provider name, "*" (any), or glob
    Model    string `json:"model" yaml:"model"`       // model name, "*" (any), or glob
}
```

Replaces the current `AllowedModels []string` + `ModelAccessRestricted bool` on `AgentConfig`. No backward compatibility needed — feature just rolled out, not in use.

**Semantics:**
- `AllowedModelAccess: null/omitted` → **unrestricted** — routing decides, any model on any provider
- `AllowedModelAccess: []` (empty array, explicitly set) → **no model access** (locked out)
- `AllowedModelAccess: [{provider: "*", model: "gpt-4o"}]` → gpt-4o on any provider
- `AllowedModelAccess: [{provider: "azure-eastus", model: "gpt-4o"}]` → gpt-4o only on azure-eastus
- `AllowedModelAccess: [{provider: "ollama-local", model: "*"}]` → any model on ollama-local
- `AllowedModelAccess: [{provider: "*", model: "*"}]` → explicitly unrestricted (same as null, but intentional)

**Examples:**

```json
// Agent: "data-pipeline" — gpt-4o only on Azure EU, claude anything
{
  "allowedModelAccess": [
    { "provider": "azure-eastus", "model": "gpt-4o" },
    { "provider": "azure-eastus", "model": "gpt-4o-mini" },
    { "provider": "*", "model": "claude-*" }
  ]
}

// Agent: "intern-bot" — only Ollama, any model
{
  "allowedModelAccess": [
    { "provider": "ollama-local", "model": "*" }
  ]
}

// Agent: "unrestricted-agent" — no config needed
{
  "allowedModelAccess": null
}

// Agent: "locked-out" — explicitly no access
{
  "allowedModelAccess": []
}
```

**Access check method:**

```go
func (a AgentConfig) HasModelAccess(provider, model string) bool {
    if a.AllowedModelAccess == nil {
        return true // unrestricted
    }
    if len(a.AllowedModelAccess) == 0 {
        return false // explicitly locked out
    }
    for _, entry := range a.AllowedModelAccess {
        if matchGlob(entry.Provider, provider) && matchGlob(entry.Model, model) {
            return true
        }
    }
    return false
}
```

**Where filtering happens:** Inside the resolution chain — after finding candidate providers, before sorting by strategy. See full resolution chain below.

**DB changes:** Stored in agent JSON `data` column (like all AgentConfig extensions). No migration needed. Remove old `AllowedModels` and `ModelAccessRestricted` fields.

**API changes:**
- `GET/PUT /admin/v1/agents/{id}` — `allowedModelAccess` field (replaces `allowedModels` + `modelAccessRestricted`)
- Dashboard: table with two columns (Provider, Model) in Agent Config tab. Provider column = dropdown of known providers + "*" (Any). Model column = text input with glob support. Sheet pattern for editing.

---

### Feature 3: Model Mappings (deployment name rewriting)

**What:** `ProviderConfig.ModelMappings map[string]string` — optional outbound rewriting from canonical model name to provider-specific deployment name.

**Use case:** Azure OpenAI uses deployment names, not model IDs. Self-hosted vLLM/TGI endpoints expose models under custom paths. The gateway translates canonical names to provider-specific identifiers at the last mile.

**Example:**
```yaml
providers:
  - name: azure-eastus
    type: azure
    base_url: https://eastus.openai.azure.com
    model_mappings:
      "gpt-4o": "my-gpt4o-eastus-deploy"
      "gpt-4o-mini": "my-mini-eastus"
    allowed_models: ["gpt-4o", "gpt-4o-mini"]
```

**Behavior:**
- Client sends `gpt-4o` → resolution picks `azure-eastus` → outbound API call uses `my-gpt4o-eastus-deploy`
- All internal tracking (audit, rules, budget, cost) uses canonical name `gpt-4o`
- Rewrite happens at the last mile, after resolution, before adapter call
- If no mapping entry for the model, name passes through unchanged (backward compatible)
- Mappings are directional: gateway→provider only. Never affects client-facing names.

**New method on ProviderConfig:**
```go
func (p ProviderConfig) MapModel(canonical string) string {
    if p.ModelMappings != nil {
        if mapped, ok := p.ModelMappings[canonical]; ok {
            return mapped
        }
    }
    return canonical
}
```

**Storage:** Dedicated `model_mappings` column on `providers` table (TEXT, JSON-encoded map).

**DB migration:**
```sql
ALTER TABLE providers ADD COLUMN model_mappings TEXT DEFAULT '{}';
```

**API changes:**
- `GET/POST/PUT /admin/v1/providers` — `model_mappings` field in request/response
- Validation: warn (not error) if mapping keys aren't in `allowed_models`

**Dashboard:** Editable key-value table in Provider Config tab, below Allowed Models. Each row: canonical name → deployment name. Add/remove rows.

---

### Feature 4: Request Overrides (provider-level)

**What:** `ProviderConfig.RequestOverrides map[string]any` — optional key-value pairs injected into the outbound request body before calling the provider API.

**Use cases and examples:**

| Override key | Value | Purpose |
|---|---|---|
| `service_tier` | `"flex"` | OpenAI flex pricing (50% cheaper, higher latency) |
| `service_tier` | `"scale"` | OpenAI reserved capacity |
| `reasoning_effort` | `"low"` | Cap reasoning tokens on cost-optimized provider |
| `temperature` | `0.0` | Force deterministic output on a compliance provider |
| `max_tokens` | `4096` | Cap output length on a cost-sensitive provider |
| `stream` | `false` | Force non-streaming on a provider that handles it better |

**Example config:**
```yaml
providers:
  - name: openai-flex
    type: openai
    request_overrides:
      service_tier: "flex"
    allowed_models: ["gpt-4o", "gpt-4o-mini"]

  - name: openai-reasoning-light
    type: openai
    request_overrides:
      reasoning_effort: "low"
    allowed_models: ["o4-mini"]
```

**Behavior:**
- Overrides merged into request body **after** client's request is parsed, **before** adapter sends it
- Provider-level overrides **win** over client-sent values for the same key (operator intent takes precedence)
- If `request_overrides` is empty/nil, client's request passes through unchanged (backward compatible)
- Applied generically — no adapter-specific code per override key

**Merge point:** In `handler.go`, merge into `CompletionRequest` before passing to adapter. Shallow merge (top-level keys only).

**Storage:** Dedicated `request_overrides` column on `providers` table (TEXT, JSON-encoded map).

**DB migration:**
```sql
ALTER TABLE providers ADD COLUMN request_overrides TEXT DEFAULT '{}';
```

**API changes:**
- `GET/POST/PUT /admin/v1/providers` — `request_overrides` field
- No validation on keys (provider-specific, gateway doesn't understand them)

**Dashboard:** Key-value editor in Provider Config tab. Suggested presets (service_tier, reasoning_effort) shown as quick-add buttons. Free-form key + value input for custom overrides.

---

## Full Resolution Chain

This is the complete model resolution pipeline with all four features integrated. Every model proxy request (`POST /v1/chat/completions`) follows this chain.

### Phase 1: Request Preparation

```
┌─────────────────────────────────────────────────────────────────┐
│ 1.1  PARSE REQUEST                                              │
│      Extract: model, messages, stream flag, agent identity      │
│      Agent identity: Bearer token → JWT → clientInfo → anon     │
├─────────────────────────────────────────────────────────────────┤
│ 1.2  DEFAULT MODEL RESOLUTION                                   │
│      If model is "" or "default":                               │
│        → agent's DefaultModel (AgentConfig.DefaultModel)        │
│        → global default (model_config.default_model)            │
│        → 400 error                                              │
├─────────────────────────────────────────────────────────────────┤
│ 1.3  BUDGET CHECK                                               │
│      If agent has Budget config:                                │
│        Check daily/weekly/monthly spend vs limits               │
│        → 429 (defer) or 403 (block) if exceeded                │
│        → PASS if within limits                                  │
└─────────────────────────────────────────────────────────────────┘
```

Note: Agent model access check moves into Phase 2 (integrated with resolution) — it can no longer be a standalone pre-check because it now needs the provider name, which isn't known until resolution finds candidates.

### Phase 2: Model Resolution (`ResolveChain`)

Input: `modelName` (from request), `agentID` (from identity)  
Output: ordered list of `ResolveResult{Adapter, Provider, Model, RequestedModel}`

```
┌─────────────────────────────────────────────────────────────────┐
│ 2.1  ALIAS MATCH                                                │
│      Exact match: modelName == alias.Alias                      │
│      If match:                                                  │
│        → Rewrite model to alias.Model (e.g., "fast" → "gpt-4o")│
│        → Build chain: primary + fallbacks                       │
│        → Agent filter: for each candidate in chain,             │
│          check agent.HasModelAccess(candidate.provider,         │
│          candidate.model) — remove if denied                    │
│        → Return filtered chain                                  │
│      If no match → continue                                     │
├─────────────────────────────────────────────────────────────────┤
│ 2.2  EXPLICIT PROVIDER PREFIX                                   │
│      If modelName contains "/": split "provider-name/model"     │
│      Find provider by name                                      │
│      Check provider.isModelAllowed(model)                       │
│      Agent filter: agent.HasModelAccess(provider, model)        │
│        → 403 if denied                                          │
│        → Return single-entry chain                              │
│      If no "/" → continue                                       │
├─────────────────────────────────────────────────────────────────┤
│ 2.3  STRATEGY-BASED RESOLUTION (AllowedModels scan)             │
│      Scan ALL enabled providers:                                │
│        Skip providers with empty AllowedModels (defer to 2.4)   │
│        For each provider with explicit AllowedModels:           │
│          if modelName ∈ provider.AllowedModels → add to pool    │
│                                                                 │
│      Agent filter: for each candidate in pool,                  │
│        check agent.HasModelAccess(candidate.provider,           │
│        candidate.model) — remove if denied                      │
│                                                                 │
│      If pool is non-empty:                                      │
│        Sort by SelectionStrategy:                               │
│          priority → IsDefault first, then lower Priority wins   │
│          cost     → lower CostPerMillion wins, priority tiebreak│
│          latency  → lower AvgLatencyMs wins, priority tiebreak  │
│        Return ordered chain                                     │
│      If pool is empty → continue                                │
├─────────────────────────────────────────────────────────────────┤
│ 2.4  INFERENCE-BASED FALLBACK (type inference)                  │
│      Guard: if model_config.inference_fallback == "false" → skip│
│                                                                 │
│      InferProviderType(modelName):                              │
│        gpt-* / o1 / o3 / o4  → openai                          │
│        claude-*               → anthropic                       │
│        gemini-*               → google                          │
│        llama / mistral / etc  → ollama                          │
│                                                                 │
│      Collect enabled providers of that type                     │
│      (these are providers with empty AllowedModels)             │
│                                                                 │
│      Agent filter: for each candidate,                          │
│        check agent.HasModelAccess(candidate.provider,           │
│        candidate.model) — remove if denied                      │
│                                                                 │
│      If pool is non-empty:                                      │
│        Sort by SelectionStrategy                                │
│        Return ordered chain                                     │
│      If pool is empty → continue                                │
├─────────────────────────────────────────────────────────────────┤
│ 2.5  NO MATCH                                                   │
│      → 400 "model not found" error                              │
│      Log: model name, agent ID, whether inference was disabled  │
└─────────────────────────────────────────────────────────────────┘
```

### Phase 3: Provider Selection & Call

```
┌─────────────────────────────────────────────────────────────────┐
│ 3.1  CIRCUIT BREAKER FILTER                                     │
│      For each candidate in chain:                               │
│        CircuitManager.AllowRequest(provider.Name)               │
│        Remove providers with open circuits                      │
│      If all open → allow first as probe                         │
├─────────────────────────────────────────────────────────────────┤
│ 3.2  RULE EVALUATION                                            │
│      EvaluateModel(agentID, model, provider, archetype)         │
│      → allow, block, rate_limit                                 │
│      If blocked → 403                                           │
│      If rate_limited → 429                                      │
├─────────────────────────────────────────────────────────────────┤
│ 3.3  CREDENTIAL INJECTION                                       │
│      CredentialPool.SelectCredential(provider.Name)             │
│      → Weighted round-robin, skip rate-limited keys             │
│      Inject via context (CredentialOverrideKey)                 │
├─────────────────────────────────────────────────────────────────┤
│ 3.4  MODEL MAPPING (deployment name rewrite)                    │
│      outboundModel = provider.MapModel(canonicalModel)          │
│      e.g., "gpt-4o" → "my-gpt4o-eastus-deploy"                │
│      req.Model = outboundModel                                  │
│      (canonical name preserved for audit/cost/rules)            │
├─────────────────────────────────────────────────────────────────┤
│ 3.5  REQUEST OVERRIDES                                          │
│      If provider.RequestOverrides is non-empty:                 │
│        Shallow-merge into request body                          │
│        Provider values win over client values                   │
│        e.g., service_tier: "flex" overrides client's "auto"     │
├─────────────────────────────────────────────────────────────────┤
│ 3.6  PII SCAN                                                   │
│      ContentScanner scans all prompt messages                   │
│      Signals logged in audit (observe-only, not blocking)       │
├─────────────────────────────────────────────────────────────────┤
│ 3.7  ADAPTER CALL                                               │
│      Non-streaming: adapter.Complete(ctx, req, provider)        │
│      Streaming: adapter.StreamComplete(ctx, req, w, provider)   │
│      Adapter uses CredentialFromContext for API key              │
│      Adapter uses req.Model (already rewritten by 3.4)          │
├─────────────────────────────────────────────────────────────────┤
│ 3.8  FALLBACK ON RETRYABLE ERROR                                │
│      If IsRetryable(err) — 5xx, 429, timeout:                  │
│        Move to next candidate in chain                          │
│        Repeat 3.3 → 3.7 with next provider                     │
│        (each provider gets its own mappings + overrides)        │
│      Non-streaming: iterate full chain                          │
│      Streaming: no retry (can't restart mid-stream)             │
└─────────────────────────────────────────────────────────────────┘
```

### Phase 4: Post-Call

```
┌─────────────────────────────────────────────────────────────────┐
│ 4.1  COST CALCULATION                                           │
│      CostCalculator using CANONICAL model name (not deployment) │
│      Input/output/cached tokens from response                   │
├─────────────────────────────────────────────────────────────────┤
│ 4.2  AUDIT RECORD                                               │
│      model_usage entry:                                         │
│        model: canonical name ("gpt-4o")                         │
│        provider: provider name ("azure-eastus")                 │
│        agent: agent ID                                          │
│        tokens, cost, latency, status                            │
│        outbound_model: deployment name (if mapped)              │
├─────────────────────────────────────────────────────────────────┤
│ 4.3  BASELINE TRACKING                                          │
│      RecordModelCall for (agent, model) EWMA                    │
│      Anomaly detection: 3x-mean spike in tokens or cost         │
├─────────────────────────────────────────────────────────────────┤
│ 4.4  RESPONSE TO CLIENT                                         │
│      OpenAI-compatible response format                          │
│      model field: canonical name (what client sent)             │
│      No deployment names or provider details exposed            │
└─────────────────────────────────────────────────────────────────┘
```

---

### Resolution walkthrough: 5 scenarios

#### Scenario 1: Strategy-based, cross-type, with agent (provider, model) filtering

```
Providers configured:
  openai-primary:  type=openai,  priority=1,  allowed_models=["gpt-4o", "gpt-4o-mini"]
  azure-eastus:    type=azure,   priority=5,  allowed_models=["gpt-4o"], model_mappings={"gpt-4o":"gpt4o-east"}
  azure-westeu:    type=azure,   priority=10, allowed_models=["gpt-4o"], model_mappings={"gpt-4o":"gpt4o-west"}

Agent: "data-pipeline"
  allowedModelAccess: [
    {provider: "azure-eastus", model: "gpt-4o"},
    {provider: "azure-westeu", model: "gpt-4o"},
    {provider: "*",            model: "claude-*"}
  ]

Client sends: model="gpt-4o"

Phase 2:
  2.1 Alias: no match
  2.2 Prefix: no "/"
  2.3 AllowedModels scan:
      openai-primary: "gpt-4o" ∈ allowed → candidate
      azure-eastus:   "gpt-4o" ∈ allowed → candidate
      azure-westeu:   "gpt-4o" ∈ allowed → candidate
      Pool: [openai-primary, azure-eastus, azure-westeu]

      Agent filter:
        openai-primary: HasModelAccess("openai-primary", "gpt-4o")
          → check entries: {azure-eastus, gpt-4o} NO, {azure-westeu, gpt-4o} NO, {*, claude-*} NO
          → DENIED, remove
        azure-eastus: HasModelAccess("azure-eastus", "gpt-4o")
          → check entries: {azure-eastus, gpt-4o} YES → ALLOWED
        azure-westeu: HasModelAccess("azure-westeu", "gpt-4o")
          → check entries: {azure-westeu, gpt-4o} YES → ALLOWED
      Pool: [azure-eastus, azure-westeu]

      Sort by priority: [azure-eastus(5), azure-westeu(10)]
      Return chain

Phase 3:
  Pick azure-eastus
  3.4 MapModel("gpt-4o") → "gpt4o-east"
  3.7 Call Azure: model="gpt4o-east"
  If fails → retry azure-westeu: MapModel → "gpt4o-west"

Phase 4:
  Audit: model="gpt-4o", provider="azure-eastus"
```

#### Scenario 2: Inference-based fallback (empty AllowedModels)

```
Providers configured:
  ollama-local:  type=ollama, priority=1, allowed_models=[]
  ollama-gpu:    type=ollama, priority=5, allowed_models=[]

Agent: unrestricted (allowedModelAccess: null)

Client sends: model="llama-3.1-70b"

Phase 2:
  2.1 Alias: no match
  2.2 Prefix: no "/"
  2.3 AllowedModels scan: both empty → skip both → Pool: []
  2.4 Inference fallback (enabled):
      InferProviderType("llama-3.1-70b") → "ollama"
      Filter type=="ollama": [ollama-local, ollama-gpu]
      Agent filter: unrestricted → all pass
      Sort by priority: [ollama-local(1), ollama-gpu(5)]
      Return chain

Phase 3:
  Pick ollama-local, no mappings, no overrides
  Call Ollama: model="llama-3.1-70b"
```

#### Scenario 3: Alias with fallbacks

```
Aliases configured:
  "fast" → provider=openai-primary, model=gpt-4o-mini
           fallbacks: [{provider: azure-eastus, model: gpt-4o-mini}]

Agent: unrestricted

Client sends: model="fast"

Phase 2:
  2.1 Alias: "fast" matches
      Primary: {openai-primary, gpt-4o-mini}
      Fallback: {azure-eastus, gpt-4o-mini}
      Chain: [openai-primary/gpt-4o-mini, azure-eastus/gpt-4o-mini]
      Agent filter: unrestricted → all pass
      Return chain
```

#### Scenario 4: Explicit provider prefix

```
Agent: allowedModelAccess: [{provider: "azure-eastus", model: "*"}]

Client sends: model="azure-eastus/gpt-4o"

Phase 2:
  2.2 Prefix: "/" found → provider="azure-eastus", model="gpt-4o"
      Provider exists, model allowed
      Agent filter: HasModelAccess("azure-eastus", "gpt-4o")
        → {azure-eastus, *} YES → ALLOWED
      Return single-entry chain
```

#### Scenario 5: Locked-out agent

```
Agent: allowedModelAccess: []  (empty array — explicitly no access)

Client sends: model="gpt-4o"

Phase 2:
  2.3 AllowedModels scan:
      Pool: [openai-primary, azure-eastus, azure-westeu]
      Agent filter:
        HasModelAccess(any, any) → AllowedModelAccess is empty → false for all
      Pool: []
  2.4 Inference fallback:
      Agent filter → still empty → Pool: []
  2.5 → 403 "model not allowed for agent"
```

---

## Governance control separation: rules vs agent config vs budget

The gateway has three control mechanisms that govern model calls. They are **not duplicates** — each answers a different question at a different layer.

### Control map

| Concern | Agent Config | Model Rules (Rules tab) | Budget |
|---|---|---|---|
| **What it answers** | "Is this agent structurally permitted to use this model on this provider?" | "Given current context (time, archetype, rate), should this specific call proceed?" | "Has this agent spent too much?" |
| **Nature** | Static whitelist (guardrail) | Dynamic policy (contextual) | Spend-based limit |
| **When evaluated** | Phase 2 — during resolution, filters candidate providers | Phase 3.2 — after resolution picks a provider, before the call | Phase 1.3 — before resolution |
| **Granularity** | (provider, model) pairs with glob | model + provider + agent + archetype + schedule + rate + params | Daily/weekly/monthly USD per agent |

### What only rules can do (not in agent config)

| Capability | Example |
|---|---|
| **Rate limiting** | `rate_limit: "10/m"` per (agent, model) — call-count throttling |
| **Schedule windows** | Block model calls outside business hours |
| **Per-archetype actions** | `autonomous: block, user_embedded: allow` for same model |
| **Approval/consent workflows** | `require_approval` for specific model+agent combos |
| **Scope step-up** | `required_scopes: ["admin"]` triggers re-auth |
| **Param-based conditions** | Block based on request content patterns |
| **Default action** | "Block everything unless explicitly allowed" (global posture) |

### What only agent config can do (not in rules)

| Capability | Example |
|---|---|
| **(provider, model) pairing** | "gpt-4o only on azure-eastus" — rules match model and provider separately |
| **Resolution-time filtering** | Removes providers from candidate pool before strategy sorts them |
| **Budget (USD spend caps)** | Daily/weekly/monthly dollar limits |
| **Default model** | Fallback when request omits model |

### Why they're not duplicates

**Agent config is a guardrail** — it shapes the resolution pool before routing runs. An agent restricted to `azure-eastus/gpt-4o` will never see `openai-primary` in its candidate chain, regardless of rules.

**Rules are policy** — they evaluate after a provider is picked, applying contextual logic (time of day, archetype, rate). A rule saying `block gpt-4o for autonomous agents during off-hours` doesn't remove gpt-4o from the resolution pool — it blocks the call after resolution picks it.

**Budget is economic** — it doesn't care about model or provider, just total spend.

They layer cleanly:
```
Budget gate (Phase 1.3) → Agent access filter (Phase 2) → Rules evaluation (Phase 3.2)
   "Can you afford it?"     "Are you allowed there?"       "Should it proceed now?"
```

### Rate limiting: rules only, not agent config

Rate limiting (`N/period` per agent+model) lives exclusively in rules. This is correct because:
- Rate limits are **policy** (operator sets them, context-dependent), not structural access
- Rules can rate-limit by schedule, archetype, or specific model+provider combos
- Agent config is for access control, not traffic shaping
- No duplication needed

### Inference-based fallback: keep as a toggle

**Keep inference fallback, default ON.** Reasoning:

Inference fallback serves the **zero-config onboarding** story: add an OpenAI API key, create a provider, send `model="gpt-4o"` — it works without configuring `allowed_models`. Removing it would force operators to populate `allowed_models` on every provider before anything works.

**But make it a toggle** (`model_config.inference_fallback`, default `"true"`):
- **ON (default):** Strategy-based scan first (step 2.3), then type inference fallback (step 2.4). Best for getting started.
- **OFF:** Strategy-based only. Forces explicit `allowed_models` on every provider. Best for production environments where you want strict, auditable routing.

**Dashboard UI:** Toggle in the Routing tab (Settings → Routing section) with explanation: "When enabled, the gateway infers which provider to use based on model name prefixes (e.g., gpt-* → OpenAI). When disabled, only providers with the model in their Allowed Models list are considered."

Over time, as the dashboard makes it easy to discover and assign models to providers, operators will naturally move to explicit-only mode. Inference fallback becomes training wheels — available but not needed.

### UI labeling for unrestricted agents

When `AllowedModelAccess` is null (unrestricted), the Agent Config tab should clearly label this:

**"Model Access: Routing decides"** — with description: "This agent can use any model on any provider. The routing strategy (priority, cost, or latency) determines which provider handles each request."

This distinguishes from:
- **Empty array `[]`**: "Model Access: No access" (locked out)
- **Entries present**: "Model Access: Restricted" (shows the table)

---

## Dashboard UI/UX Specification

All UI changes follow the established design system: SectionHeader for titles, divide-y rows for key-value, Sheet for growing lists, 2-column grid for related config, DetailTabBar for entity sub-tabs, DataTable for flat lists, font-mono for identifiers.

### Provider Config tab changes

Current layout (2-column grid):
- Left: Connection + Limits + Edit/Test
- Right: Allowed Models (Sheet) + API Keys (credential list + add form)

**Add two new sections to the right column, below API Keys:**

#### Model Mappings section

Position: Right column, below API Keys, `space-y-7` spacing.

**View mode:**
```
SectionHeader: "Deployment Mappings"
  description: "Map canonical model names to provider-specific deployment names.
                Used for Azure OpenAI, vLLM, and custom endpoints."
  children: [pencil icon button to open Sheet]

divide-y divide-border/50 rows:
  gpt-4o          → my-gpt4o-eastus-deploy        [font-mono both sides]
  gpt-4o-mini     → my-mini-eastus                 [font-mono both sides]

(empty state): "No mappings — model names pass through unchanged."
```

**Sheet (slide-in editor):**
```
Sheet title: "Edit Deployment Mappings"
Sheet description: "Map model names sent by clients to deployment-specific identifiers
                    used by this provider's API."

Existing mappings as editable rows:
  [Input: canonical name]  →  [Input: deployment name]  [X delete]
  [Input: canonical name]  →  [Input: deployment name]  [X delete]

[+ Add Mapping] button at bottom

If provider has AllowedModels:
  Quick-add: show unmapped AllowedModels as suggestions below the add button
  "Unmapped models: gpt-4o-mini" — click to add a row pre-filled with the canonical name

Footer: [Cancel] [Save]
```

Pattern: Same Sheet pattern as AllowedModels and Server Access. View shows compact read-only rows, Sheet opens for editing.

#### Request Overrides section

Position: Right column, below Model Mappings, `space-y-7` spacing.

**View mode:**
```
SectionHeader: "Request Overrides"
  description: "Key-value pairs injected into every outbound request.
                Provider values override client-sent values."
  children: [pencil icon button to open Sheet]

divide-y divide-border/50 rows:
  service_tier       flex                    [font-mono both sides]
  reasoning_effort   low                     [font-mono both sides]

(empty state): "No overrides — client requests pass through unchanged."
```

**Sheet (slide-in editor):**
```
Sheet title: "Edit Request Overrides"
Sheet description: "These values are injected into every request sent to this provider.
                    They override any values the client sends for the same keys."

Existing overrides as editable rows:
  [Input: key]   [Input: value]   [X delete]

[+ Add Override] button

Suggested presets (shown as clickable chips when no override with that key exists):
  [service_tier]  [reasoning_effort]  [temperature]  [max_tokens]
  Clicking a preset adds a row pre-filled with the key, cursor in value field.

Footer: [Cancel] [Save]
```

#### Updated right column layout

```
Right column (space-y-7):
  1. Allowed Models section (existing — Sheet pattern)
  2. API Keys section (existing — credential list + add form)
  3. Deployment Mappings section (new — Sheet pattern)
  4. Request Overrides section (new — Sheet pattern)
```

Sections 3 and 4 only appear when relevant — always visible (even when empty, showing empty state text). Operators need to know these options exist.

### Agent Config tab changes

Current layout Row 2 (2-column grid):
- Left: Server Access (Sheet with server switches)
- Right: Model Access (Sheet with provider-grouped checkboxes + manual patterns)

**Replace right column Model Access with the new (provider, model) map UI.**

#### Model Access section — 3 states

**State 1: Unrestricted (allowedModelAccess: null)**
```
SectionHeader: "Model Access"
  description: "Routing decides — this agent can use any model on any provider."
  children: [Configure button (outline variant)]

No content below header. The description makes it clear routing strategy is in charge.
Clicking "Configure" switches to State 3 with an empty entry pre-added.
```

**State 2: Locked out (allowedModelAccess: [])**
```
SectionHeader: "Model Access"
  description: "No access — this agent cannot use any models."
  children: [Configure button (outline variant)]

Badge below header: "Locked out" (destructive variant)
```

**State 3: Restricted (allowedModelAccess has entries)**
```
SectionHeader: "Model Access"
  description: "N access rules configured."
  children: [pencil icon to open Sheet]  [Reset link — sets to null/unrestricted]

View mode — compact rows (divide-y divide-border/50):
  azure-eastus    gpt-4o           [provider: font-mono, model: font-mono]
  azure-eastus    gpt-4o-mini      [provider: font-mono, model: font-mono]
  *               claude-*         [provider shows "Any provider" in muted text]

If provider is "*" and model is "*": show "Any provider / Any model" in muted text
```

**Sheet (slide-in editor):**
```
Sheet title: "Edit Model Access"
Sheet description: "Define which (provider, model) combinations this agent can use.
                    Both fields support glob patterns (e.g., claude-*, ollama-*)."

Status toggle at top:
  ( ) Routing decides (unrestricted)   — sets allowedModelAccess to null
  ( ) Restricted (use rules below)     — enables the rules table
  ( ) No access (locked out)           — sets allowedModelAccess to []

When "Restricted" is selected:

Access rules table:
  Provider               Model                    [X]
  [Select: provider ▼]   [Input: model pattern]   [delete]
  [Select: provider ▼]   [Input: model pattern]   [delete]

  [+ Add Rule] button

Provider Select options:
  — Any Provider (*) —       ← always first
  ─────────────────────
  openai                     ← grouped by type
  azure-eastus
  azure-westeu
  ─────────────────────
  anthropic-prod
  ─────────────────────
  ollama-local

Model Input:
  Text input with placeholder "e.g., gpt-4o, claude-*, *"
  font-mono styling

Footer: [Cancel] [Save]
```

**Default model** (existing feature, unchanged): Shown below the Model Access section as a separate `divide-y` row: "Default Model" label + Select dropdown from `/v1/models`. This stays outside the Sheet.

### Routing tab changes

Current layout: Global Settings (default model + selection strategy + bulk assign) + Agent table.

**Add inference fallback toggle to Global Settings section.**

```
Global Settings (existing grid):
  Row 1: Default Model    [Select dropdown]
  Row 2: Selection Strategy [Select dropdown]
  Row 3 (NEW): Inference Fallback  [Toggle switch]
    Label: "Inference-based fallback"
    Description (text-xs text-muted-foreground):
      "When enabled, the gateway infers which provider to use based on model name
       prefixes (e.g., gpt-* → OpenAI) if no provider explicitly lists the model.
       Disable for strict routing — only providers with the model in their
       Allowed Models will be considered."
    Toggle: shadcn Switch component, default ON
```

Position: After Selection Strategy, before the dashed separator and bulk assign section. Same `grid-cols-[auto_1fr]` layout as the other rows.

### Activity / Audit changes

**Model call audit entries** should show `outbound_model` when it differs from the canonical model:

In the ContextDrawer (right panel when clicking an audit entry):
```
Model        gpt-4o                    [canonical — always shown]
Deployment   my-gpt4o-eastus-deploy    [only shown when mapped, text-muted-foreground]
Provider     azure-eastus
```

This requires a new `outbound_model` field in the `model_usage` table and in the audit entry JSON.

### No changes needed

- **Rules tab**: Model rules (`rule_type: "model"`) are unchanged. They match on tool→model, server→provider, agent. No new fields.
- **Pricing tab**: Unchanged — prices are per canonical model name.
- **Aliases tab**: Unchanged — aliases rewrite client-facing model names, independent of deployment mappings.
- **Insights/Compliance**: Unchanged — compliance scoring uses canonical model names.
- **Settings tab**: No changes beyond the Routing tab toggle.

---

## Backend changes summary

### Schema changes

```sql
-- providers table (Feature 3 + 4)
ALTER TABLE providers ADD COLUMN model_mappings TEXT DEFAULT '{}';
ALTER TABLE providers ADD COLUMN request_overrides TEXT DEFAULT '{}';

-- model_usage table (audit)
ALTER TABLE model_usage ADD COLUMN outbound_model TEXT DEFAULT '';
```

### Go struct changes

```go
// internal/models/provider.go — ProviderConfig
type ProviderConfig struct {
    // ... existing fields ...
    ModelMappings    map[string]string `json:"model_mappings,omitempty" yaml:"model_mappings"`
    RequestOverrides map[string]any   `json:"request_overrides,omitempty" yaml:"request_overrides"`
}

func (p ProviderConfig) MapModel(canonical string) string { ... }

// internal/config/config.go — AgentConfig
type ModelAccessEntry struct {
    Provider string `json:"provider" yaml:"provider"`
    Model    string `json:"model" yaml:"model"`
}

type AgentConfig struct {
    // REMOVE: AllowedModels []string, ModelAccessRestricted bool
    // ADD:
    AllowedModelAccess []ModelAccessEntry `json:"allowedModelAccess,omitempty" yaml:"allowed_model_access"`
    // null = unrestricted, [] = no access, entries = explicit pairs
}

func (a AgentConfig) HasModelAccess(provider, model string) bool { ... }
```

### API endpoint changes

| Endpoint | Change |
|---|---|
| `GET/POST/PUT /admin/v1/providers` | Add `model_mappings`, `request_overrides` fields |
| `GET/PUT /admin/v1/agents/{id}` | Replace `allowedModels` + `modelAccessRestricted` with `allowedModelAccess` |
| `GET/PUT /admin/v1/models/config` | Add `inference_fallback` key |
| `GET /admin/v1/models/usage` | Add `outbound_model` field in response |

### Files to modify

**Backend (Go):**

| File | Changes |
|---|---|
| `internal/models/registry.go` | Add `findByAllowedModels()`, modify `ResolveChain()` to scan AllowedModels first, add agent filter parameter |
| `internal/models/provider.go` | Add `ModelMappings`, `RequestOverrides` fields to `ProviderConfig`, add `MapModel()` method |
| `internal/models/handler.go` | Move agent access check into resolution, add model mapping + request override application before adapter call |
| `internal/config/config.go` | Add `ModelAccessEntry`, replace `AllowedModels`/`ModelAccessRestricted` with `AllowedModelAccess` on `AgentConfig`, update `HasModelAccess()` signature to `(provider, model)` |
| `internal/admin/provider_handlers.go` | Handle `model_mappings` and `request_overrides` in CRUD |
| `internal/admin/agent_handlers.go` | Handle `allowedModelAccess` in CRUD, remove old `allowedModels`/`modelAccessRestricted` |
| `internal/admin/routing_handlers.go` | Handle `inference_fallback` in model config CRUD |
| `internal/store/providers.go` | Read/write `model_mappings`, `request_overrides` columns |
| `internal/store/migrations.go` | Add migration for new columns |
| `cmd/gateway/main.go` | Wire agent lookup into resolution chain |

**Frontend (React/TypeScript):**

| File | Changes |
|---|---|
| `web/src/lib/types.ts` | Add `ModelAccessEntry`, `model_mappings`, `request_overrides` to provider type, replace `allowedModels`/`modelAccessRestricted` with `allowedModelAccess` on agent type |
| `web/src/lib/api.ts` | Update provider and agent API calls |
| `web/src/components/ModelsPage.tsx` | Add `ModelMappingsSection` and `RequestOverridesSection` components in Provider Config tab, add inference fallback toggle to Routing tab |
| `web/src/components/AgentsList.tsx` | Replace Model Access section with new (provider, model) map UI, 3 states, Sheet editor with status toggle |

### Test changes

| File | Changes |
|---|---|
| `internal/models/registry_test.go` | Tests for `findByAllowedModels()`, cross-type resolution, agent filtering |
| `internal/models/handler_test.go` | Tests for model mapping application, request override merge |
| `internal/config/config_test.go` | Tests for `HasModelAccess(provider, model)` with globs, null vs empty semantics |
| `test/integration/model_proxy_test.go` | End-to-end tests for cross-type routing, deployment name rewriting |

---

## Resolved open questions

1. **Model mappings UX:** Sheet pattern — view shows compact rows, pencil opens editable sheet. Consistent with Allowed Models and Server Access.

2. **AllowedModels scan performance:** Linear scan. <100 providers max. No index needed now.

3. **Request overrides merge:** Shallow (top-level keys only). No deep merge.

4. **Validation/warnings:** Dashboard hint when same model, same priority across providers. Not blocking.

5. **Provider discover + mappings:** Not in v1. Future nice-to-have.

6. **Agent model access UI:** (provider, model) table with Sheet editor, 3-state design (unrestricted / restricted / locked out).

7. **Audit outbound model:** New `outbound_model` field in `model_usage` table. Shown in ContextDrawer when different from canonical.

---

## Implementation order

1. **Feature 1: AllowedModels-first resolution** — fixes routing blind spot, pure logic refactor, no schema changes
2. **Feature 2: Agent model access map** — replaces AllowedModels/ModelAccessRestricted with (provider, model) pairs, integrates with resolution chain, no DB migration (JSON data column)
3. **Feature 3: Model Mappings** — enables Azure/custom endpoints, schema migration + API + UI
4. **Feature 4: Request Overrides** — lowest urgency (passthrough works today), schema migration + API + UI

Features 1 + 2 ship together (resolution + agent filtering). Features 3 + 4 ship together (provider config extensions).

---

## Not implementing

- **Per-key model restrictions** — stay at provider level
- **Per-key deployment mappings** — stay at provider level
- **Batch API support** — separate initiative, different execution mode
- **Deployment as first-class entity** — our provider-with-AllowedModels+ModelMappings approach gives deployment semantics without deployment objects
- **Client-side routing hints** — market consensus: routing is an operator decision. Our `SelectionStrategy` is the right abstraction
- **Per-model-group routing strategies** — Portkey supports different strategies per config. We use one global strategy. Revisit if demand emerges
- **Rate limiting on agent config** — stays in rules only. Rate limits are policy (contextual, operator-defined), not structural access control
- **Budget in rules** — stays on agent config only. Spend caps are per-agent economic limits, not contextual policy
