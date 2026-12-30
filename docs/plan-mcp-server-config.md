# MCP Server Configuration Enhancement Plan

Competitive analysis against Bifrost identified gaps in our server add/edit/display experience. This plan tracks all enhancements from "prototype" to "production" quality.

## Context

Our add-server form has 5 fields (name, transport, URL, server type, auth). Bifrost's has 15+. But we're not trying to match knobs — we're fixing gaps that block real deployments and surfacing backend capabilities we already support.

## Priority Matrix

### P0 — Enterprise deployment blockers

| # | Feature | Backend | UI | Status |
|---|---|---|---|---|
| **P0-1** | Skip TLS verification | Not implemented | Not implemented | **SPEC READY** |
| **P0-2** | CA certificate for non-mTLS connections | mTLS auth only (`ca_cert`) | mTLS form only | Not started |
| **P0-3** | Server description field | `ServerConfig.Description` | Form + list + config tab | **SHIPPED** |

### P1 — Surface existing backend capabilities

| # | Feature | Backend | UI | Status |
|---|---|---|---|---|
| **P1-1** | Three-layer header system | 3 layers: metadata + extra secrets + auth | Form + merge + redact | **SHIPPED** |
| **P1-2** | Env var expansion (URL, Command, Args, Env) | Runtime expansion in `NewClient()` | N/A (backend only) | **SHIPPED** |
| **P1-3** | mcpHeaderMode dropdown | ~~removed — violated passthrough principle~~ | Removed | Removed |
| **P1-4** | Server config detail display | Fetched via `GET /admin/v1/servers/config` | Full connection details in Config tab | **SHIPPED** |

### P2 — Won't do

| # | Feature | Decision |
|---|---|---|
| P2-1 | Per-server endpoint slug | Won't do — multiplexing through single `/mcp` is simpler for agents and better for governance |
| P2-2 | OpenAPI spec import | Won't do — MCP ecosystem is native-first, not OpenAPI wrappers |
| P2-3 | Protocol version pinning | Won't do — auto-detect works, pinning is a rare-edge workaround |
| P2-4 | Persistent connection toggle | Won't do — idle cleanup + auto-reconnect is the right default |
| P2-5 | Health check toggle | Won't do — minor UX, revisit if demand appears |

---

## P0-1: Skip TLS Verification

### Problem

Dev/staging environments with self-signed certs can't connect to upstream MCP servers over HTTPS. There is no `InsecureSkipVerify` option anywhere in the codebase. This blocks enterprise POCs where internal MCP servers use corporate PKI or self-signed certs that aren't in the system trust store.

### Design

A boolean `insecure_skip_verify` on `ServerAuthConfig` that creates a custom `http.Transport` with `tls.Config{InsecureSkipVerify: true}`. Applies to both HTTP (streamable) and SSE transports.

**Why on `ServerAuthConfig` (not `ServerConfig`):** TLS config is a connection security concern that belongs with auth. The `auth` column is a JSON blob — zero DB migration needed. Follows the existing pattern where `ca_cert` for mTLS is on `ServerAuthConfig`.

### Key Finding: mcp-go supports both transport AND headers simultaneously

Investigated `mcp-go@v1.3.0` transport internals. `WithHTTPBasicClient` and `WithHTTPHeaderFunc` are **orthogonal** — they set two independent fields on the transport struct:

```
headerFunc(ctx) → writes auth headers onto *http.Request
                            ↓
httpClient.Do(req) → uses custom Transport (our TLS config) to execute
```

The library always applies `headerFunc` to the request object first, then calls `httpClient.Do()`. They fully coexist.

**However**, our `client.go` currently uses an **either/or** pattern:
```go
if tp, ok := provider.(auth.TransportProvider); ok {
    opts = append(opts, WithHTTPBasicClient(tp.HTTPClient()))
} else {
    opts = append(opts, WithHTTPHeaderFunc(provider.Headers))
}
```

This means wrapping a header-based provider (bearer, oauth) in a `TransportProvider` would hit the first branch and lose header injection. The fix: change `client.go` to pass **both** options when both are available. This is safe because mcp-go supports it, and it fixes a latent issue where mTLS + headers would also lose the headers.

### Implementation

**Files to modify (8 files):**

#### 1. `internal/config/config.go` — Add field to ServerAuthConfig

```go
InsecureSkipVerify bool `yaml:"insecure_skip_verify,omitempty" json:"insecureSkipVerify,omitempty"`
```

No DB migration — `auth` column is a JSON blob. Old data without the field deserializes to `false` (Go zero value).

#### 2. `internal/auth/provider.go` — Add to Config, wrap with insecure transport

Add `InsecureSkipVerify bool` to `Config` struct.

Add wrapper type (implements `TransportProvider`):
```go
type insecureTransportWrapper struct {
    Provider
    client *http.Client
}
func (w *insecureTransportWrapper) HTTPClient() *http.Client { return w.client }
```

At the end of `NewProvider()`, after constructing the base provider:
```go
if cfg.InsecureSkipVerify {
    if tp, ok := p.(TransportProvider); ok {
        // mTLS path — InsecureSkipVerify handled inside buildMTLSClient
        _ = tp
    } else {
        p = &insecureTransportWrapper{
            Provider: p,
            client: &http.Client{
                Timeout: 30 * time.Second,
                Transport: &http.Transport{
                    TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
                },
            },
        }
    }
    slog.Warn("TLS verification disabled for upstream", "component", "auth")
}
```

#### 3. `internal/auth/mtls.go` — Support flag on mTLS path

Add `InsecureSkipVerify bool` to `MTLSConfig`.
In `buildMTLSClient()`: set `tlsConfig.InsecureSkipVerify` from config.
Store flag in `MTLSProvider` for `Reload()`.

#### 4. `internal/upstream/client.go` — Fix either/or to both-when-needed

**Critical change.** Replace the either/or pattern in both HTTP and SSE paths:

```go
// Before (either/or):
if tp, ok := provider.(auth.TransportProvider); ok {
    opts = append(opts, transport.WithHTTPBasicClient(tp.HTTPClient()))
} else {
    opts = append(opts, transport.WithHTTPHeaderFunc(provider.Headers))
}

// After (both when needed):
if tp, ok := provider.(auth.TransportProvider); ok {
    opts = append(opts, transport.WithHTTPBasicClient(tp.HTTPClient()))
}
if provider.Name() != "none" {
    opts = append(opts, transport.WithHTTPHeaderFunc(provider.Headers))
}
```

This is safe because mcp-go applies headerFunc to the request, then calls httpClient.Do(). Both paths are independent. This also fixes a latent bug where mTLS providers with additional headers would lose those headers.

Also pass `InsecureSkipVerify` in `buildAuthProvider()`:
```go
InsecureSkipVerify: cfg.Auth.InsecureSkipVerify,
```

#### 5. `internal/upstream/pool.go` — Merge the boolean

In `mergeAuth()`: `old.InsecureSkipVerify = newAuth.InsecureSkipVerify`

#### 6. `web/src/components/ServersList.tsx` — Add checkbox + display

Form state: add `insecureSkipVerify: boolean` (default `false`).
Populate from server config in `handleEdit()`.
Include in `buildConfig()` auth payload.

Render checkbox in Connection section (below URL, only for http/sse transport):
- shadcn Checkbox component with amber warning text when checked
- Only visible when transport is http or sse (not stdio — no TLS)

Config tab: show `TLS verification: Disabled` row with amber color when enabled.

#### 7. `web/src/lib/types.ts` — Add field to Server type

Add `insecureSkipVerify?: boolean` to the auth config type if it exists, or to the server config interface.

#### 8. `internal/admin/server_management.go` — No changes needed

The `handleAdd` and `handleUpdate` already decode the full `ServerConfig` including `Auth` as a JSON blob. The new field serializes/deserializes automatically. `redactConfig()` doesn't need to redact a boolean.

### Safety

- `slog.Warn` on every connection with skip-verify enabled
- Amber warning in dashboard UI (checkbox + config tab)
- Outbound only — no effect on gateway's own HTTPS listener
- Default `false` — opt-in only
- Only visible for http/sse transports (stdio has no TLS)

### Verification

```bash
go build ./...
go test ./internal/auth/...
go test ./internal/upstream/...
go test ./test/integration/...
cd web && npx tsc --noEmit
# Manual: add server with self-signed cert URL, verify connection succeeds
```

---

## P0-2: CA Certificate for Non-mTLS Connections

**Status:** SHIPPED (feat/optimization)

**Solution:** Generalized `insecureTransportWrapper` into `tlsTransportWrapper` that handles both `InsecureSkipVerify` AND custom CA certs. Moved all TLS wrapping INTO `NewProvider()` — `client.go` no longer wraps externally.

**Key changes:**
- `NewProvider()` handles TLS config for ALL auth types after the switch (not just mTLS)
- `wrapTLSTransport()` builds `tls.Config` with skip-verify and/or custom `RootCAs`
- `loadCACert()` supports inline PEM (`-----BEGIN...`), file path, and env var expansion
- Dashboard: PEM textarea below URL (hidden for mTLS which has its own CA field, hidden when skip-verify is on)
- Config tab shows "Custom CA configured" (emerald) when CA cert is set
- `has_ca_cert` boolean on `ServerStatus` → SSE init → dashboard

---

## P0-3: Server Description Field

**Status:** SHIPPED (feat/optimization)

**Solution:** `Description string` on `ServerConfig`. DB column via `addColumnIfMissing`. Flows through `ServerStatus` → SSE init → dashboard. Shown as subtitle in server list panel + row in Config tab. Optional text input in add/edit form after server name.

---

## P1-1: Three-Layer Header System

**Status:** SHIPPED (feat/optimization)

**Solution:** Three-layer header merge with distinct security treatment:
- Layer 1: `ServerConfig.Headers` — non-auth metadata, plaintext in API, logged in audit
- Layer 2: `ServerAuthConfig.AdditionalHeaders` — extra secret headers, redacted, works with any auth type
- Layer 3: Auth-specific (Bearer/OAuth/mTLS/Headers provider) — handled by existing auth system

`headerMergeWrapper` in `auth/provider.go` merges Layer 2 into provider. `buildMergedHeaderFunc` in `client.go` merges Layer 1 underneath. Auth wins on conflict. Legacy backward compat: `cfg.Headers` without `cfg.Auth` still creates HeadersProvider (legacy YAML configs).

---

## P1-2: Env Var Expansion for Server Config Fields

**Status:** SHIPPED (feat/optimization)

**Solution:** Runtime expansion at `NewClient()` time using `auth.ExpandEnv()`. Never writes back to `pool.configs[]` — templates preserved in DB and API responses. Expanded fields: `URL` (HTTP, SSE, OAuth paths), `Command` (stdio), `Args` elements (stdio), `Env` values (stdio subprocess), `Issuer` (OAuth).

**Key design decision:** NOT expanded at parse time (`expandSecrets`) because: (1) resolved secrets would leak through `GET /admin/v1/servers/config` which only redacts `Auth.*` fields, (2) dynamic DNS failover via env var rotation wouldn't work, (3) DB would store environment-specific resolved values.

---

## P1-3: mcpHeaderMode Dropdown

**Status:** Removed — feature violated passthrough principle.

Gateway now forwards the agent's `Mcp-Param-*` headers to upstream servers unchanged. The gateway never re-generates or rewrites these headers. Annotation detection from upstream tool schemas continues to run at connection time for observability purposes only.

---

## P1-4: Server Config Detail Display

**Status:** SHIPPED (feat/optimization)

**Solution:** `useEffect` fetches `ServerConfig` via `GET /admin/v1/servers/config/{name}` on server selection (sub-ms, in-memory read). No caching — always fresh. `configVersion` counter triggers re-fetch after edit.

New "Connection Details" section in Config tab shows: URL (http/sse), Command+Args (stdio), server type, OAuth token URL, mTLS cert paths, additional auth header keys (values redacted), metadata headers (with values), env vars (truncated to 20 chars).

---

## Implementation Order

1. **P0-1** Skip TLS verification (spec ready above)
2. **P0-3** Server description (simple, quick win)
3. **P0-2** CA certificate for all auth types
4. **P1-4** Server config detail display (pure UI, no backend)
5. **P1-1** Static headers in form (pure UI, backend ready)
6. **P1-2** URL env var expansion (one-line backend fix)
7. ~~**P1-3** mcpHeaderMode dropdown~~ (removed — violated passthrough principle)
