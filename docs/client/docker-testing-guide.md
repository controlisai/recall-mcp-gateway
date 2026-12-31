# Recall MCP Gateway — Docker Testing Guide

Pull the Docker image, configure MCP servers of every transport type, set up agents with different archetypes, and connect Claude Code / Claude Desktop for end-to-end testing.

---

## Quick Start

### 1. Pull the image

```bash
docker pull controlisai/recall-mcp-gateway:latest
```

### 2. Extract deployment files

```bash
docker run --rm --entrypoint sh controlisai/recall-mcp-gateway \
  -c "tar -cf - /app/configs/ /app/docker-compose.yaml" | tar -xf - --strip-components=1
```

This extracts:

- `configs/standalone.yaml` — SQLite, zero dependencies
- `configs/postgres.yaml` — PostgreSQL backend
- `configs/multinode.yaml` — PostgreSQL + Redis (2 pods)
- `docker-compose.yaml` — compose with profiles

### 3. Run standalone

```bash
docker compose --profile standalone up -d
```

Dashboard: `http://localhost:8090/dashboard/` — login with `admin` / `admin`.

MCP endpoint: `http://localhost:8090/mcp`

### Alternative: Run directly (no config file)

```bash
docker run -p 8090:8090 controlisai/recall-mcp-gateway:latest
```

Starts in dashboard-only mode — add servers, agents, and rules via the UI.

---

## Configuration File Reference

Edit `configs/standalone.yaml` before running. Seed data sections (`servers`, `agents`, `rules`) populate the database on first startup only — after that, manage via dashboard or admin API.

### Infrastructure settings (always read from YAML)

```yaml
proxy:
  port: 8090
  dashboard: true
  dashboard_user: admin
  dashboard_pass_hash: "$2a$10$..."  # bcrypt hash (default = admin)
  log_level: info                     # debug, info, warn, error
  max_body_size: "10MB"
  rate_limit: 100                     # per-IP req/sec (0 = disabled)
  default_action: allow               # allow or block when no rule matches
  client_ttl_ms: 30000                # tool list cache TTL to clients (ms)

  # TLS (optional)
  tls_cert: /path/to/cert.pem
  tls_key: /path/to/key.pem

  # CORS (empty = allow all)
  allowed_origins:
    - "http://localhost:3000"

  # Audit storage
  audit:
    storage: sqlite        # sqlite, jsonl, memory
    retention: 30d         # auto-purge older entries
    max_entries: 100000    # hard cap (0 = unlimited)

  # Approval flow
  approval:
    ttl: "5m"                          # pending approval expiry
    admin_key: "${ADMIN_KEY}"          # shared secret for approval endpoints
    slack_signing_secret: "${SLACK}"   # Slack interactive callback verification

  # Observability
  metrics_enabled: true
  tracing:
    enabled: false
    endpoint: "localhost:4317"         # OTLP collector
```

### External auth server (optional — for JWT agent auth)

```yaml
auth_server:
  issuer: "https://auth.example.com"
  audience: "http://localhost:8090/mcp"
  jwks_url: "https://auth.example.com/.well-known/jwks.json"
  approval_secret: "32-char-random-secret!"  # consent state encryption
  max_delegation_depth: 3
```

### PostgreSQL (single-pod or multi-pod)

```yaml
postgres:
  url: "postgres://recall:recall@postgres:5432/recall_gateway?sslmode=disable"
  max_conns: 25
```

### Redis (multi-pod only)

```yaml
redis:
  url: "redis://redis:6379"
  pool_size: 10
```

### Generate a new dashboard password

```bash
# Using htpasswd
htpasswd -nbBC 10 "" yourpassword | cut -d: -f2

# Using Python
python3 -c "import bcrypt; print(bcrypt.hashpw(b'yourpassword', bcrypt.gensalt()).decode())"
```

---

## MCP Server Types

The gateway supports four transport types. Add servers via YAML seed data or the dashboard UI.

### stdio — Local process (Node.js / Python)

The gateway spawns a subprocess and communicates over stdin/stdout. The Docker image includes Node.js, npm, and Python 3.

```yaml
servers:
  # Filesystem access
  - name: filesystem
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]

  # SQLite database
  - name: sqlite-db
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-sqlite", "/data/mydb.sqlite"]

  # PostgreSQL database
  - name: postgres-db
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-postgres",
           "postgresql://postgres:password@host.docker.internal:5432/mydb"]

  # GitHub (requires GITHUB_TOKEN env var)
  - name: github
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-github"]
    env:
      GITHUB_TOKEN: "${GITHUB_TOKEN}"

  # Slack (requires SLACK_BOT_TOKEN env var)
  - name: slack
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-slack"]
    env:
      SLACK_BOT_TOKEN: "${SLACK_BOT_TOKEN}"

  # Brave Search
  - name: brave-search
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-brave-search"]
    env:
      BRAVE_API_KEY: "${BRAVE_API_KEY}"

  # Memory (persistent key-value store)
  - name: memory
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-memory"]

  # Puppeteer (browser automation)
  - name: puppeteer
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-puppeteer"]

  # Everything (test server with all MCP features)
  - name: everything
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-everything"]
```

### http — Streamable HTTP (modern MCP servers)

Connects to a remote MCP server over HTTP. Supports Server-Sent Events for subscriptions. Auto-detects modern vs legacy protocol.

```yaml
servers:
  - name: my-api
    transport: http
    url: http://host.docker.internal:3000/mcp
    headers:
      Authorization: "Bearer ${API_TOKEN}"
    cost_per_call: 0.04  # optional: cost tracking
```

### sse — Server-Sent Events (legacy MCP servers)

Explicit legacy SSE transport. Use when the server only supports the pre-2026 SSE protocol.

```yaml
servers:
  - name: legacy-server
    transport: sse
    url: http://host.docker.internal:3000/sse
```

### oauth — OAuth-protected servers

The gateway handles the OAuth flow automatically. Supports Google, Atlassian, Azure, and custom OAuth servers.

```yaml
servers:
  - name: atlassian
    transport: oauth
    url: https://mcp.atlassian.com/v1/mcp
```

### Upstream server authentication

Six auth types for connecting to upstream servers:

| Auth Type | Config | Use Case |
|---|---|---|
| `none` | (default) | Local stdio servers, unauthenticated HTTP |
| `bearer` | `token: "${TOKEN}"` | API tokens (GitHub, Brave, etc.) |
| `basic` | `username` + `password` | Basic HTTP auth |
| `headers` | `headers: {X-API-Key: "..."}` | Custom header auth |
| `oauth_client_credentials` | `token_url` + `client_id` + `client_secret` | Machine-to-machine OAuth |
| `mtls` | `client_cert` + `client_key` + `ca_cert` | Mutual TLS |

```yaml
# Bearer token example
servers:
  - name: github-api
    transport: http
    url: https://api.github.com/mcp
    auth:
      type: bearer
      token: "${GITHUB_TOKEN}"  # env var expansion

# OAuth client credentials example
  - name: internal-api
    transport: http
    url: https://internal.example.com/mcp
    auth:
      type: oauth_client_credentials
      token_url: "https://auth.example.com/token"
      client_id: "my-client"
      client_secret: "${CLIENT_SECRET}"
      scopes: ["read", "write"]
```

---

## Agent Setup

Agents are AI clients that connect to the gateway. Each agent has an archetype that determines how governance actions (approval, consent) are handled.

### Three archetypes

| Archetype | Description | Governance behavior |
|---|---|---|
| `autonomous` | M2M bots, pipelines, scheduled tasks | Admin approves via signed URL or webhook |
| `user_embedded` | Human at the keyboard (Claude Desktop, Cursor) | User approves via MCP consent elicitation |
| `delegated` | AI agent with delegated authority | Delegated user approves via signed URL |

### Three auth methods (active simultaneously)

The gateway auto-detects which method an agent uses based on the `Authorization` header format:

| Method | Header format | How it works |
|---|---|---|
| Gateway token | `X-Recall-Key: rp_abc123...` | SHA-256 hash lookup against stored hashes |
| JWT | `Authorization: Bearer eyJhbG...` (3-part) | Validated against configured auth server (JWKS) |
| Anonymous | No header | Agent identified by MCP `clientInfo.name` |

When no agents have tokens configured, anonymous mode is enabled — all agents connect without auth.

### Seed agents in YAML

```yaml
agents:
  # Autonomous bot — restricted to database + filesystem
  - id: data-pipeline
    token_hash: "d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5"
    archetype: autonomous
    allowed_servers: [postgres-db, filesystem]

  # User-embedded — Claude Desktop user, full access
  - id: claude-desktop
    token_hash: "c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4"
    archetype: user_embedded

  # Delegated agent — can delegate to sub-agents
  - id: orchestrator
    token_hash: "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6"
    archetype: delegated
    allowed_servers: [github, slack]

  # Unrestricted admin agent
  - id: admin-agent
    token_hash: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2"
    archetype: autonomous
```

### Generate a token hash

```bash
# Pick a token (must start with rp_)
TOKEN="rp_my-secret-token-here"

# Generate SHA-256 hash for the YAML
echo -n "$TOKEN" | sha256sum | cut -d' ' -f1
```

### Access control options

```yaml
agents:
  - id: restricted-bot
    token_hash: "..."
    allowed_servers: ["database", "slack"]   # only these servers (empty = all)
    server_access_restricted: true             # explicit restriction flag
    blocked_tools: ["delete_*", "drop_*"]     # glob patterns — cannot call
    hidden_tools: ["internal_*"]              # hidden from tools/list
    acknowledged_tools: ["risky_operation"]   # risk accepted by admin
    expires_at: "2027-06-30T23:59:59Z"        # token expiry (empty = never)
```

Alternatively, create agents via the dashboard: **Control tab → Agents → + Create Agent**. The token is shown once — copy it immediately.

---

## Connecting Claude

### Claude Code (CLI)

```bash
# Anonymous (local dev — no token needed)
claude mcp add --transport http recall-proxy http://localhost:8090/mcp

# With token auth
claude mcp add --transport http -H "X-Recall-Key: rp_your_token_here" \
  recall-proxy http://localhost:8090/mcp

# Update (remove + re-add)
claude mcp remove recall-proxy
claude mcp add --transport http -H "X-Recall-Key: rp_new_token" \
  recall-proxy http://localhost:8090/mcp
```

After adding, Claude Code sees all tools from all upstream servers merged into one `recall-proxy` MCP connection.

### Claude Desktop / Cursor / Windsurf

Edit the MCP config file (`mcp.json` or equivalent):

```json
{
  "mcpServers": {
    "recall-proxy": {
      "type": "http",
      "url": "http://localhost:8090/mcp",
      "headers": {
        "X-Recall-Key": "rp_your_token_here"
      }
    }
  }
}
```

Config file locations:

- **Claude Desktop (macOS):** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Claude Desktop (Windows):** `%APPDATA%\Claude\claude_desktop_config.json`
- **Cursor:** Settings → MCP → Add Server
- **Windsurf:** Settings → MCP Servers

### Any MCP client (curl)

```bash
# List available tools
curl http://localhost:8090/mcp \
  -H "Content-Type: application/json" \
  -H "X-Recall-Key: rp_your_token_here" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'

# Call a tool
curl http://localhost:8090/mcp \
  -H "Content-Type: application/json" \
  -H "X-Recall-Key: rp_your_token_here" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"filesystem__read_file","arguments":{"path":"/tmp/test.txt"}}}'
```

Tool names are prefixed with the server name and `__` for collision disambiguation (e.g., `filesystem__read_file`). The dashboard strips the prefix when displaying under server groups.

---

## Full Test Scenario

This config exercises all transport types, multiple agents with different archetypes, and several rule types. Save as `configs/standalone.yaml` and run.

```yaml
proxy:
  port: 8090
  dashboard: true
  dashboard_user: admin
  dashboard_pass_hash: "$2a$10$xOSN3VOa3TPlwd/1znuNPe3XJN3GZkv12tmCVfo7Hy7MyPLy7cZX2"
  log_level: debug   # verbose for testing
  rate_limit: 100
  audit:
    storage: sqlite
    retention: 7d
  approval:
    ttl: "10m"

# ── MCP Servers (all transport types) ────────────────────────
servers:
  # stdio: Filesystem access
  - name: filesystem
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]

  # stdio: SQLite database
  - name: sqlite-db
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-sqlite", "/data/test.sqlite"]

  # stdio: GitHub (set GITHUB_TOKEN env var before running)
  - name: github
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-github"]
    env:
      GITHUB_TOKEN: "${GITHUB_TOKEN}"

  # stdio: Slack (set SLACK_BOT_TOKEN env var before running)
  - name: slack
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-slack"]
    env:
      SLACK_BOT_TOKEN: "${SLACK_BOT_TOKEN}"

  # stdio: Memory (key-value store)
  - name: memory
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-memory"]

  # stdio: Brave Search (set BRAVE_API_KEY env var)
  - name: brave-search
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-brave-search"]
    env:
      BRAVE_API_KEY: "${BRAVE_API_KEY}"

  # stdio: Everything (MCP test server with all features)
  - name: everything
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-everything"]

  # stdio: Puppeteer (browser automation)
  - name: puppeteer
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-puppeteer"]

  # stdio: PostgreSQL (if you have a PG instance running)
  # - name: postgres-db
  #   transport: stdio
  #   command: npx
  #   args: ["-y", "@modelcontextprotocol/server-postgres",
  #          "postgresql://postgres:password@host.docker.internal:5432/mydb"]

  # http: Remote MCP server (uncomment if you have one)
  # - name: remote-api
  #   transport: http
  #   url: http://host.docker.internal:3000/mcp
  #   auth:
  #     type: bearer
  #     token: "${API_TOKEN}"

  # oauth: Atlassian (uncomment to test OAuth flow)
  # - name: atlassian
  #   transport: oauth
  #   url: https://mcp.atlassian.com/v1/mcp

# ── Agents (all archetypes) ──────────────────────────────────
# Generate token hashes:
#   echo -n "rp_claude-code-token" | sha256sum | cut -d' ' -f1
#   echo -n "rp_pipeline-token" | sha256sum | cut -d' ' -f1
#   echo -n "rp_orchestrator-token" | sha256sum | cut -d' ' -f1

agents:
  # User-embedded: Claude Code / Claude Desktop user (full access)
  - id: claude-user
    token_hash: "b03329a184dbf73dabe0c0ad934903e53e0b2c2c69e1a0c4e8c3e3e4dc2e1fa9"
    archetype: user_embedded

  # Autonomous: CI/CD pipeline (restricted to db + filesystem)
  - id: data-pipeline
    token_hash: "d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5"
    archetype: autonomous
    allowed_servers: [sqlite-db, filesystem, memory]

  # Delegated: orchestrator agent (slack + github only)
  - id: orchestrator
    token_hash: "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6"
    archetype: delegated
    allowed_servers: [github, slack]

# ── Rules (governance) ───────────────────────────────────────
rules:
  # Block all destructive operations
  - tool: "*delete*"
    action: block
    reason: "Destructive operations blocked in test environment"

  # Slack messages require approval
  - tool: "slack__*"
    server: slack
    action: require_approval
    reason: "External communication requires human approval"

  # Rate limit database queries
  - tool: "sqlite-db__*"
    server: sqlite-db
    action: allow
    rate_limit: "10/m"

  # Filesystem writes need consent from user-embedded agents
  - tool: "filesystem__write_file"
    server: filesystem
    actions:
      user_embedded: require_consent
      autonomous: block
      delegated: require_approval
    consent_form:
      title: "Confirm File Write"
      description: "This will write to the filesystem. Are you sure?"

  # Default: allow everything else
  - tool: "*"
    action: allow
    rate_limit: "200/m"

# ── Alerts (anomaly detection) ───────────────────────────────
alerts:
  - tool: "*"
    auto_detect: true
    window: "5m"
```

### Running the full scenario

```bash
# Set env vars for servers that need API keys
export GITHUB_TOKEN="ghp_your_token"
export SLACK_BOT_TOKEN="xoxb-your-token"
export BRAVE_API_KEY="your-brave-key"

# Start the gateway
docker compose --profile standalone up -d

# Watch logs
docker compose logs -f gateway

# Connect Claude Code (anonymous — for quick testing)
claude mcp add --transport http recall-proxy http://localhost:8090/mcp

# Or connect with the claude-user token
claude mcp add --transport http -H "X-Recall-Key: rp_claude-code-token" \
  recall-proxy http://localhost:8090/mcp
```

### What to test

- **tools/list** — verify all servers' tools appear merged under `recall-proxy`
- **Filesystem read** — should succeed (allowed by default rule)
- **Filesystem write** — should trigger consent form for `claude-user` (user_embedded)
- **Delete operations** — should be blocked by the `*delete*` rule
- **Slack tools** — should require admin approval
- **SQLite queries** — should work but rate-limited to 10/minute
- **Dashboard** — open `http://localhost:8090/dashboard/` to watch audit feed in real time
- **Anomaly alerts** — trigger burst calls to see auto-detection

---

## Dashboard & Admin API

### Dashboard

Open `http://localhost:8090/dashboard/` and log in with your credentials (default: `admin` / `admin`).

Five tabs:

- **Discover** — real-time audit feed, server status, tool registry
- **Control** — agents, rules, approval queue
- **Understand** — compliance scores, baselines, anomaly alerts, recommendations
- **Settings** — server management, connection snippets for Claude/Cursor/etc.
- **Docs** — inline documentation

The dashboard uses SSE (`/ws/audit`) for live updates — no WebSocket needed.

### Admin API

All admin endpoints require the dashboard session cookie or `admin_key` Bearer token.

```bash
# Health check
curl http://localhost:8090/healthz
# → {"status":"ok"}

# Readiness (all servers connected)
curl http://localhost:8090/readyz

# List servers
curl http://localhost:8090/admin/v1/servers \
  -H "Cookie: session=YOUR_SESSION_COOKIE"

# Add a server dynamically
curl -X POST http://localhost:8090/admin/v1/servers \
  -H "Content-Type: application/json" \
  -H "Cookie: session=YOUR_SESSION_COOKIE" \
  -d '{
    "name": "new-server",
    "transport": "stdio",
    "command": "npx",
    "args": ["-y", "@modelcontextprotocol/server-memory"]
  }'

# Create an agent and generate a token
curl -X POST http://localhost:8090/admin/v1/agents \
  -H "Content-Type: application/json" \
  -H "Cookie: session=YOUR_SESSION_COOKIE" \
  -d '{
    "id": "new-agent",
    "archetype": "autonomous",
    "generateToken": true
  }'
# → response includes the token (shown once)

# Add a rule
curl -X POST http://localhost:8090/admin/v1/rules \
  -H "Content-Type: application/json" \
  -H "Cookie: session=YOUR_SESSION_COOKIE" \
  -d '{
    "tool": "dangerous_*",
    "action": "block",
    "reason": "Blocked by policy"
  }'

# View audit log
curl "http://localhost:8090/admin/v1/audit?limit=20" \
  -H "Cookie: session=YOUR_SESSION_COOKIE"

# Audit stats (last 24h)
curl "http://localhost:8090/admin/v1/audit/stats?from=24h" \
  -H "Cookie: session=YOUR_SESSION_COOKIE"

# Verify audit chain integrity
curl http://localhost:8090/admin/v1/audit/verify \
  -H "Cookie: session=YOUR_SESSION_COOKIE"

# Prometheus metrics
curl http://localhost:8090/metrics

# Reload config (hot reload)
curl -X POST http://localhost:8090/admin/v1/reload \
  -H "Cookie: session=YOUR_SESSION_COOKIE"
```

---

## Deployment Modes

| Mode | Command | Config | Database | Redis | Use case |
|---|---|---|---|---|---|
| Standalone | `docker compose --profile standalone up -d` | `configs/standalone.yaml` | SQLite (local file) | None | Dev, testing, single node |
| PostgreSQL | `docker compose --profile postgres up -d` | `configs/postgres.yaml` | PostgreSQL container | None | Single node with PG durability |
| Multi-pod HA | `docker compose --profile multinode up -d` | `configs/multinode.yaml` | PostgreSQL (shared) | Redis (rate limit + SSE) | HA testing (2 pods) |

### Standalone (recommended for local testing)

Zero external dependencies. All state in `~/.recall-mcp-gateway/gateway.db`.

```bash
docker compose --profile standalone up -d
# Dashboard: http://localhost:8090/dashboard/
```

### PostgreSQL

Starts a PostgreSQL 16 container alongside the gateway. Data survives container recreation.

```bash
docker compose --profile postgres up -d
# Gateway: http://localhost:8090
# PostgreSQL: recall:recall@localhost:5432/recall_gateway
```

### Multi-pod HA

Two gateway pods sharing PostgreSQL + Redis. Tests cross-pod sync via `LISTEN/NOTIFY`.

```bash
docker compose --profile multinode up -d
# Pod 1: http://localhost:8090/dashboard/
# Pod 2: http://localhost:8091/dashboard/
# Changes on one pod appear on the other automatically
```

### Volume management

| Volume | Mount point | Contents |
|---|---|---|
| `gateway-state` | `/home/gateway/.recall-mcp-gateway` | SQLite DB (servers, agents, rules, baselines) |
| `gateway-data` | `/data` | Audit log database |
| `pgdata` | `/var/lib/postgresql/data` | PostgreSQL data (postgres/multinode modes) |

```bash
# Stop and keep data
docker compose --profile standalone down

# Stop and delete all data (clean slate)
docker compose --profile standalone down -v

# Restart (state persists)
docker compose --profile standalone restart
```

---

## Troubleshooting

### Health checks

```bash
# Is the gateway running?
curl http://localhost:8090/healthz
# → {"status":"ok"}

# Are all upstream servers connected?
curl http://localhost:8090/readyz
# → {"status":"ok"} or {"status":"degraded","servers":{...}}
```

### Logs

```bash
# Docker Compose logs
docker compose logs -f gateway

# Debug-level logging (set in YAML or env)
RECALL_LOG_LEVEL=debug docker compose --profile standalone up -d
```

Key log messages to look for:

- `server connected` — upstream server successfully connected
- `server connection failed` — check URL, auth, or network
- `circuit opened` — server failed 3+ times, temporarily disabled
- `tools refreshed` — tool registry updated from upstream
- `agent authenticated` — agent token or JWT validated

### Reset to clean state

```bash
# Option 1: Reset flag (deletes gateway.db, keeps container)
docker exec <container-name> /app/recall-mcp-gateway --reset

# Option 2: Remove volumes entirely
docker compose --profile standalone down -v
docker compose --profile standalone up -d
```

### Common issues

| Problem | Cause | Fix |
|---|---|---|
| Dashboard login fails | Wrong password hash | Regenerate: `htpasswd -nbBC 10 "" yourpassword \| cut -d: -f2` |
| Server shows "disconnected" | URL unreachable from container | Use `host.docker.internal` instead of `localhost` for host services |
| stdio server won't start | npx not found or package missing | Verify Docker image has Node.js: `docker exec gateway node --version` |
| Tools not appearing | Server connected but tools not discovered | Check dashboard Discover tab; try `POST /admin/v1/reload` |
| "No auth" warning on agent | No token configured for that agent | Generate token in dashboard: Control → Agents → agent → Generate |
| Rate limit errors | Too many calls in window | Adjust `rate_limit` in rules or remove it |
| Config changes not applied | YAML seed data only read on first run | Use dashboard or admin API after first run; or reset DB |
| Claude Code can't connect | Wrong transport or URL | Must use `--transport http` and `http://localhost:8090/mcp` |
| Container exits immediately | Config file syntax error | Check `docker compose logs gateway` for YAML parse errors |
| Permission denied on /data | Volume ownership mismatch | Gateway runs as UID 1000; ensure volume is writable |

### Environment variables

Override any config value via env vars passed to the container:

```bash
docker run -p 8090:8090 \
  -e RECALL_LOG_LEVEL=debug \
  -e GITHUB_TOKEN=ghp_xxx \
  -e SLACK_BOT_TOKEN=xoxb-xxx \
  -e BRAVE_API_KEY=xxx \
  -v ./config.yaml:/app/config.yaml:ro \
  controlisai/recall-mcp-gateway:latest
```

All `${VAR}` references in YAML are expanded from the container's environment. Server connection fields (URL, command, args, auth) are expanded at connection time — enabling fresh DNS resolution on reconnect. Global fields (admin key, postgres URL) are expanded at startup.
