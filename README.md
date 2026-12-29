# Recall MCP Gateway

[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)
[![Status: Beta](https://img.shields.io/badge/status-beta-yellow)]()
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8.svg)](https://go.dev/)
[![MCP](https://img.shields.io/badge/MCP-2026--07--28-purple.svg)]()
[![npm](https://img.shields.io/npm/v/@controlisai/recall-mcp-gateway)](https://www.npmjs.com/package/@controlisai/recall-mcp-gateway)
[![Docker](https://img.shields.io/docker/v/controlisai/recall-mcp-gateway?label=docker)](https://hub.docker.com/r/controlisai/recall-mcp-gateway)
[![Homebrew](https://img.shields.io/badge/homebrew-controlisai%2Ftap-orange)](https://github.com/controlisai/homebrew-tap)
[![Website](https://img.shields.io/badge/website-controlis.ai-green)](https://controlis.ai/#/gateway)

**Know what your AI agents do. Control what they're allowed to do.**

An open-source governance gateway for MCP tool servers **and LLM providers**. Sits between AI agents and upstream tools + models, adding real-time visibility, behavioral detection, cost tracking, and policy control.

One binary. Zero config to start. Full governance when you need it.

```
AI Agents (Claude, Cursor, n8n, LangChain, ServiceNow, ...)
    |
    ├── MCP tools    POST /mcp
    │     |-- Sees every tool call in real time
    │     |-- Auto-detects risk (PII, credentials, destructive SQL)
    │     |-- Blocks, approves, rate-limits based on rules
    │     v
    │   Upstream MCP Servers (databases, APIs, SaaS tools)
    │
    └── LLM models   POST /v1/chat/completions
          |-- OpenAI-compatible API — drop-in replacement
          |-- Routes to any provider (OpenAI, Anthropic, Ollama, ...)
          |-- Per-agent model access, budget caps, cost tracking
          |-- PII scanning on prompts, model governance rules
          v
        LLM Providers (OpenAI, Anthropic, Ollama, Azure, Google, Bedrock)
```

## Quick Start

### npx (zero install)

```bash
npx @controlisai/recall-mcp-gateway@latest
```

### Homebrew (macOS / Linux)

```bash
brew tap controlisai/tap
brew trust controlisai/tap
brew install recall-mcp-gateway
recall-mcp-gateway
```

### Docker

```bash
docker run -p 8090:8090 controlisai/recall-mcp-gateway:latest
```

### From Source

```bash
git clone https://github.com/controlisai/recall-mcp-gateway.git
cd recall-mcp-gateway
make build
./recall-mcp-gateway
```

Open http://localhost:8090/dashboard — no config needed. Add MCP servers, create agents, and set rules from the dashboard. The Settings tab has copy-paste connection snippets for Claude Desktop, Cursor, n8n, and other frameworks.

## Claude Code LLM Gateway

**Route Claude Code's AI calls through the gateway** for governance, cost tracking, and visibility.

Configure in Claude Code's `settings.yaml`:

```yaml
env:
  ANTHROPIC_BASE_URL: "http://localhost:8090"
  ANTHROPIC_CUSTOM_HEADERS: "X-Recall-Key: rp_your_gateway_token"
  CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY: "1"
```

**Two billing modes:**
- **API key mode** — Gateway holds your Anthropic API key, injects it transparently. Full budget enforcement, cost tracking, model access control. Set token in `X-Recall-Key`.
- **Subscription passthrough** — Claude Code's claude.ai session forwarded unchanged. Developer's subscription pays. Gateway adds governance, audit, compression optimization.

**Features:**
- Real-time visibility into every Claude Code LLM call
- Per-agent budget caps (daily/monthly spend limits)
- Model access control — restrict which models Claude Code can use
- PII scanning on prompts before sending to Anthropic
- Cost tracking with built-in Anthropic pricing
- Compression optimization (gzip) for bandwidth efficiency
- Governance rules (block, rate-limit, require approval for specific models)

See [Claude Code LLM Gateway Setup](docs/client/deployment-guide.md#claude-code-llm-gateway) for detailed configuration.

## Documentation

| Guide | Covers |
|-------|--------|
| [Docker Testing Guide](docs/client/docker-testing-guide.md) | Pull image, configure all MCP server types, set up agents, connect Claude end-to-end |
| [Deployment Guide](docs/client/deployment-guide.md) | Production setup: Docker, Helm, TLS, auth, PostgreSQL, full config reference |
| [Usage Guide](docs/client/usage-guide.md) | Agents, rules, approval workflows, framework connection, dashboard |
| [Compliance Guide](docs/client/compliance-guide.md) | Compliance scoring, recommendations, governance gap analysis |
| [Security Hardening](docs/client/security-hardening-guide.md) | Production security checklist, JWT, CORS, audit integrity |

## Features

### Model Proxy (LLM Gateway)
- **OpenAI-compatible API** — `POST /v1/chat/completions`, `GET /v1/models`. Drop-in replacement for any OpenAI SDK
- **Multi-provider** — route to OpenAI, Anthropic, Ollama, Azure, Google, Bedrock from a single endpoint
- **Cross-type routing** — same model across multiple providers (e.g., gpt-4o on OpenAI + Azure) with automatic failover
- **Model aliases** — virtual model names (`cheap`, `best-coder`) with fallback chains
- **Deployment mappings** — translate canonical model names to provider-specific deployment IDs (Azure, vLLM)
- **Request overrides** — inject provider-level parameters (service_tier, reasoning_effort, temperature caps)
- **Credential pool** — multiple API keys per provider with weighted round-robin rotation
- **Per-agent model access** — (provider, model) pairs with glob patterns restrict which models each agent can use on which providers
- **Budget enforcement** — daily/weekly/monthly spend caps per agent (defer 429 or block 403)
- **Cost tracking** — built-in pricing table, automatic cost calculation, usage dashboards
- **PII scanning** — detects sensitive content in prompts before forwarding
- **Model governance rules** — block, rate-limit, or require approval for specific models
- **Provider circuit breakers** — automatic failover on provider errors
- **Streaming SSE** — full streaming support with chunk-by-chunk forwarding
- **Selection strategies** — priority, cost-optimized, or latency-optimized provider selection
- **Inference fallback** — togglable type-inference for zero-config onboarding; disable for strict explicit routing

### Zero-Config Detection
- **Tool risk profiling** — 5 governance dimensions: risk tier, blast radius (operation-aware), reversibility, data sensitivity, authority requirement
- **PII detection** — SSN, credit cards, emails, phone numbers in tool arguments
- **Credential detection** — API keys, tokens, passwords in arguments
- **Destructive SQL detection** — DELETE, DROP, TRUNCATE patterns
- **Suspicious sequences** — data exfiltration, bulk delete, privilege escalation patterns
- **Behavioral baselines** — EWMA-based anomaly detection with alerting
- **Schema change detection** — detects tool additions, removals, and schema changes on upstream refresh

### Behavioral Intelligence
- **5-dimension drift scoring** — tool distribution (JSD), outcome, volume, sequence (Markov), risk distribution
- **Structural safety rails** — loop detection, repetition guard, agentic depth limits, fan-out rate — observe or block mode per agent
- **Per-agent monitoring config** — toggle individual drift dimensions and safety rail thresholds via dashboard
- **Cross-agent correlation** — detects when one agent's volume spike causes errors for another on the same server

### Governance Evals
- **Decision Quality (E1)** — accuracy, false positive/negative rates, friction score per agent
- **Agent Capability (E2)** — success rates by tool category and risk level, proficiency scoring
- **Tool Reliability (E3)** — cross-agent failure rates with verdict (tool issue vs agent issue)
- **Policy Effectiveness (E4)** — per-rule hit rates, dead rule detection, friction scoring, governance ROI
- **Comparative Ranking (E5)** — multi-dimensional agent ranking with Eval View toggle
- **Eval-driven recommendations** — high-friction rules, unreliable tools, dead rules, low-capability agents

### Governance Rules

Rules apply to both MCP tool calls (`rule_type: mcp`) and model proxy calls (`rule_type: model`):

```yaml
rules:
  # Block destructive database tools
  - tool: "db_*_delete"
    action: block
    reason: "Destructive database operations blocked"

  # Require approval for Slack messages from pipeline bot
  - tool: "slack_send_message"
    action: require_approval
    agents: ["pipeline-bot"]

  # Rate-limit model calls
  - tool: "gpt-4o"
    rule_type: model
    action: rate_limit
    rate: "10/m"
    reason: "Limit expensive model usage"

  # Block a model for specific agents
  - tool: "claude-opus-*"
    rule_type: model
    action: block
    agents: ["junior-agent"]
    reason: "Use smaller models"
```

Rules persist across restarts. Create from dashboard, feed actions, or YAML config.

### Approval Workflows
- **Consent elicitation** — MCP-native input_required for user-embedded agents
- **Admin approval** — HMAC-signed URLs via webhook or Slack interactive buttons
- **Delegated approval** — route to the acting user, not the admin
- **MCP Tasks** — async approval for task-capable clients
- **Three archetypes** — autonomous (admin approves), user_embedded (user consents), delegated (user approves)

### Agent Management
- Auto-discovered from MCP handshake (zero config)
- Bearer token or JWT authentication
- Per-agent server access control and model access control
- Per-agent budget caps (daily/weekly/monthly) with enforcement actions
- Per-agent rule scoping
- Three archetypes with archetype-aware governance

### Security
- External Authorization Server JWT validation (RS256/ES256, JWKS)
- Protected Resource Metadata (MCP 2026-07-28 spec)
- RFC 8693 token exchange for delegation
- Tamper-proof audit logs (SHA-256 hash chain)
- Token revocation, JTI replay prevention
- Credential redaction in all logs and audit entries
- Origin validation (CORS), trusted proxy config

### Dashboard

Live dashboard at `http://localhost:8090/dashboard` with sidebar navigation:

- **Activity** — real-time feed with safety rail badges, audit history, suspicious sequences
- **Insights** — governance score (0-1000), recommendations (8 types), data flows, policy health, decision quality summary
- **Servers** — upstream MCP servers, tool risk profile, tool reliability (E3), schema changes, agent impact correlation, connection history
- **Models** — LLM providers, aliases, pricing, routing, cost tracking
- **Agents** — Config tab (identity, auth, budget, monitoring config) + Ops tab (5-section behavioral intelligence: drift, safety rails, evals, governance, activity, trends) + Eval View (comparative ranking)
- **Rules** — MCP + model rules with policy effectiveness stats bar (hit rates, dead/friction detection, ROI)
- **Settings** — gateway config, auth, webhooks, observability
- **Docs** — built-in guides and API reference

#### Activity — Real-time visibility into every tool call and model completion
![Activity](docs/screenshots/activity.png)

#### Insights — Compliance scoring and actionable recommendations
![Insights](docs/screenshots/insights.png)

#### Servers — Upstream MCP servers with risk-classified tools
![Servers](docs/screenshots/servers.png)

#### Models — LLM providers, cost tracking, and model routing
![Models](docs/screenshots/models.png)

#### Agents — Identity, access control, budgets, and permissions
![Agents](docs/screenshots/agents.png)

### Framework Support

**MCP tools** — point at `http://localhost:8090/mcp`:

| Framework | Status |
|-----------|--------|
| Claude Desktop / Claude Code | Supported |
| Cursor / Windsurf | Supported |
| LangChain / LangGraph | Supported |
| CrewAI | Supported |
| ServiceNow AI Agent Studio | Supported |
| Salesforce Agentforce | Supported |
| Microsoft Copilot Studio | Supported |
| n8n | Supported |
| Any MCP client | Supported |

**LLM models** — point at `http://localhost:8090/v1`:

| SDK / Framework | Connection |
|-----------------|------------|
| OpenAI Python SDK | `OpenAI(base_url="http://localhost:8090/v1")` |
| OpenAI Node SDK | `new OpenAI({ baseURL: "http://localhost:8090/v1" })` |
| LangChain `ChatOpenAI` | `ChatOpenAI(base_url="http://localhost:8090/v1")` |
| curl | `curl http://localhost:8090/v1/chat/completions` |
| Any OpenAI-compatible client | Set `base_url` to gateway |

## Deployment

Three deployment modes — same binary, different backing stores:

| Mode | Config | Dependencies | Use Case |
|------|--------|--------------|----------|
| **Standalone** | Default | None (SQLite) | Dev, single node |
| **PostgreSQL** | `postgres.url` | PostgreSQL | Single node, durable |
| **Multi-pod** | `postgres.url` + `redis.url` | PostgreSQL + Redis | Production HA |

### Docker Compose

```bash
# Standalone (SQLite)
docker compose --profile standalone up -d

# PostgreSQL
docker compose --profile postgres up -d

# Multi-pod
docker compose --profile multinode up -d
```

### Kubernetes (Helm)

```bash
# From GHCR
helm install recall-mcp-gateway oci://ghcr.io/controlisai/charts/recall-mcp-gateway

# From Docker Hub
helm install recall-mcp-gateway oci://registry-1.docker.io/controlisai/recall-mcp-gateway

# From local chart (with overrides)
helm install recall-mcp-gateway charts/recall-mcp-gateway \
  --set tls.enabled=true \
  --set ingress.host=proxy.company.com
```

## Configuration

The gateway uses a YAML config file for infrastructure settings. Servers, agents, and rules are managed via the dashboard or admin API after first startup.

See `configs/standalone.yaml` for a fully commented example, or the [.env.example](.env.example) for environment variable overrides.

Key settings:

```yaml
proxy:
  port: 8090
  dashboard: true
  log_level: info              # debug, info, warn, error
  rate_limit: 100              # global per-IP rate limit (req/s)

auth_server:                   # optional — enables JWT auth
  issuer: "https://auth.example.com"
  audience: "http://localhost:8090/mcp"
  jwks_url: "https://auth.example.com/.well-known/jwks.json"
```

## Admin API

**Core:**

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/healthz` | GET | Liveness probe |
| `/readyz` | GET | Readiness probe |
| `/admin/v1/status` | GET | Server health, alerts, baselines |
| `/admin/v1/rules` | GET/POST | List/create rules |
| `/admin/v1/rules/:index` | DELETE | Remove a rule |
| `/admin/v1/agents` | GET/POST | List/create agents |
| `/admin/v1/agents/:id` | PUT/DELETE | Update/delete agent |
| `/admin/v1/servers/add` | POST | Add MCP server |
| `/admin/v1/servers/remove/:name` | DELETE | Remove MCP server |
| `/admin/v1/approvals` | GET | List pending approvals |
| `/admin/v1/approvals/:id/approve` | GET/POST | Approve (signed URL) |
| `/admin/v1/approvals/:id/deny` | GET/POST | Deny (signed URL) |
| `/admin/v1/recommendations` | GET | Governance recommendations |
| `/admin/v1/insights` | GET | Compliance score + details |
| `/admin/v1/audit/recent` | GET | Recent audit entries |
| `/admin/v1/audit/verify` | GET | Verify audit hash chain |
| `/admin/v1/config/runtime` | PUT | Hot-reload config |
| `/metrics` | GET | Prometheus metrics |

**Model Proxy:**

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/v1/chat/completions` | POST | OpenAI-compatible chat completions |
| `/v1/models` | GET | List available models (filtered by agent access) |
| `/admin/v1/providers` | GET/POST | List/create LLM providers |
| `/admin/v1/providers/:name` | PUT/DELETE | Update/delete provider |
| `/admin/v1/providers/:name/discover` | POST | Discover models from provider API |
| `/admin/v1/providers/credentials/:name` | GET/POST | Manage provider API key pool |
| `/admin/v1/models/aliases` | GET/POST | Model alias management |
| `/admin/v1/models/pricing` | GET/PUT | Pricing table management |
| `/admin/v1/models/usage/summary` | GET | Usage stats (by agent/model/provider) |
| `/admin/v1/models/budget/status` | GET | Per-agent budget spend vs. caps |
| `/admin/v1/models/routing` | GET | Per-agent model routing |
| `/admin/v1/models/config` | GET/PUT | Global model settings |

**Governance Evals:**

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/admin/v1/agents/:id/drift` | GET | 5-dimension drift scoring |
| `/admin/v1/agents/:id/decision-quality` | GET | Decision accuracy, FP/FN rates |
| `/admin/v1/agents/:id/capability` | GET | Proficiency by category + risk |
| `/admin/v1/agents/:id/safety-rails` | GET | Safety rail status per agent |
| `/admin/v1/agents/:id/compliance` | GET | Governance score + 3 pillars |
| `/admin/v1/agents/rankings` | GET | Comparative agent rankings |
| `/admin/v1/tool-reliability/:server` | GET | Cross-agent tool failure analysis |
| `/admin/v1/stats/rules` | GET | Per-rule hit rates, friction, ROI |
| `/admin/v1/alerts/recent` | GET | Recent anomaly alerts |
| `/admin/v1/data-flows` | GET | PII data flow tracking |
| `/admin/v1/evals/decision-quality-summary` | GET | System-wide decision accuracy |

The dashboard also exposes `/ws/audit` (SSE live feed) when `dashboard: true` is configured.

## Connected Mode (Recall Platform)

The gateway can optionally connect to the [Recall Platform](https://controlis.ai/#/gateway) for centralized governance across multiple gateways:

- Centralized policy management
- Fleet-wide compliance scoring
- Aggregated audit across all gateways
- Console UI for policy authoring

Connected mode activates when `engine_url` is configured. All standalone features continue to work — platform integration is additive.

## Build

```bash
make build          # local binary
make test           # unit tests
make test-all       # unit + integration tests
make lint           # golangci-lint
make release        # cross-compile all platforms
make docker-build   # Docker image
make helm-lint      # Helm chart validation
make build-full     # React dashboard + Go binary
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for development setup, coding standards, and PR process.

## Security

To report a security vulnerability, see [SECURITY.md](SECURITY.md).

## License

[AGPL-3.0](LICENSE). Copyright 2026 ControlisAI.

All standalone features are free and open source. The [Recall Platform](https://controlis.ai/#/gateway) (centralized governance, fleet management) is a separate commercial product.
