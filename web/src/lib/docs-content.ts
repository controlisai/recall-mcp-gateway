// Auto-generated from vanilla dashboard docs
export const docs: Record<string, string> = {
  quickstart: `<div class="docs-content">
<h2>Quick Start</h2>
<p>Recall MCP Gateway sits between your AI agents and MCP tool servers, adding visibility, rules, and control.</p>

<h3>1. Install</h3>
<pre><code>curl -fsSL https://get.controlis.ai/proxy | sh
# or
brew install controlisai/tap/recall-mcp-gateway</code></pre>

<h3>2. Start the proxy</h3>
<pre><code>recall-mcp-gateway --config config.yaml</code></pre>
<p>The proxy starts on port <code>8090</code>. Add MCP servers via the dashboard or admin API. Servers in config.yaml are seed data — they populate the database on first startup only.</p>

<h3>3. Open the dashboard</h3>
<p>Go to <a href="/dashboard/" target="_blank">http://localhost:8090/dashboard/</a> — you'll see every tool call in real-time.</p>
<p><b>Default login:</b> <code>admin</code> / <code>admin</code>. Change the password hash in your config file (see Configuration below).</p>

<h3>4. Add your first rule</h3>
<p>Go to the <b>Rules</b> → <b>+ Add Rule</b>. Select a tool from the dropdown and choose an action:</p>
<pre><code>Tool: write_file (auto-fills server)
Agent: All agents
Action: Block
Reason: File writes need review</code></pre>
<p>For governance rules (approval, consent), select a specific agent — the action dropdown adapts to the agent's archetype.</p>

<h3>5. Connect agents (Teams)</h3>
<p>For company deployments, create agents with tokens:</p>
<pre><code>curl -X POST http://localhost:8090/admin/v1/agents \\\\
  -H "Content-Type: application/json" \\\\
  -d '{"id":"my-agent","generateToken":true}'</code></pre>
<p>Give the returned <code>rp_xxx</code> token to your agent. It sends it as <code>X-Recall-Key: rp_xxx</code> on every MCP request.</p>
<p><b>The returned token is shown once — copy it immediately.</b> The gateway stores only the SHA-256 hash; it cannot be retrieved later.</p>

<h3>Configuration</h3>
<p>Key config fields in your <code>config.yaml</code>:</p>
<pre><code>proxy:
  dashboard_user: admin
  dashboard_pass_hash: "$2a$10$..."  # bcrypt hash of your password
  max_body_size: "10MB"
  rate_limit: 100                    # req/s per IP, 0=disabled
  log_level: "info"                  # debug/info/warn/error
  metrics_enabled: true              # /metrics endpoint
  skip_local_rules: true             # skip proxy rules when engine connected
  product: "my-gateway"              # informational, shows in logs</code></pre>
<p>To generate a bcrypt hash for <code>dashboard_pass_hash</code>:</p>
<pre><code>htpasswd -bnBC 10 "" "your-password" | tr -d ':'</code></pre>
<h3>Deployment Modes</h3>
<p>Three modes, selected by config:</p>
<ul>
<li><b>Standalone (SQLite)</b> — zero dependencies, all state in local <code>gateway.db</code></li>
<li><b>PostgreSQL</b> — add <code>postgres.url</code> to config for durable production storage</li>
<li><b>Multi-pod HA</b> — add <code>postgres.url</code> + <code>redis.url</code> for multi-pod with cross-pod sync</li>
</ul>
</div>`,
  architecture: `<div class="docs-content">
<h2>Architecture</h2>
<p>Recall MCP Gateway is a transparent control plane that sits between AI agents and upstream MCP tool servers. Every tool call flows through the gateway for visibility, policy evaluation, and approval control.</p>

<div style="overflow-x:auto;padding:12px 0">
<svg viewBox="0 0 780 360" fill="none" style="width:100%;max-width:780px;height:auto;font-family:Outfit,system-ui,sans-serif">
  <!-- Background regions -->
  <rect x="4" y="4" width="772" height="352" rx="12" fill="none" stroke="currentColor" stroke-width="1" opacity="0.08"/>

  <!-- Left: AI Agents -->
  <rect x="24" y="60" width="140" height="240" rx="10" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="94" y="44" text-anchor="middle" fill="currentColor" font-size="12" font-weight="700" letter-spacing="0.05em" opacity="0.5">AI AGENTS</text>
  <rect x="40" y="80" width="108" height="32" rx="6" fill="rgba(59,130,246,0.12)" stroke="rgba(59,130,246,0.35)" stroke-width="1"/>
  <text x="94" y="100" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">Claude</text>
  <rect x="40" y="124" width="108" height="32" rx="6" fill="rgba(59,130,246,0.12)" stroke="rgba(59,130,246,0.35)" stroke-width="1"/>
  <text x="94" y="144" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">Cursor</text>
  <rect x="40" y="168" width="108" height="32" rx="6" fill="rgba(59,130,246,0.12)" stroke="rgba(59,130,246,0.35)" stroke-width="1"/>
  <text x="94" y="188" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">LangChain</text>
  <rect x="40" y="212" width="108" height="32" rx="6" fill="rgba(59,130,246,0.12)" stroke="rgba(59,130,246,0.35)" stroke-width="1"/>
  <text x="94" y="232" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">n8n / CrewAI</text>
  <rect x="40" y="256" width="108" height="32" rx="6" fill="rgba(59,130,246,0.08)" stroke="rgba(59,130,246,0.2)" stroke-width="1" stroke-dasharray="4 3"/>
  <text x="94" y="276" text-anchor="middle" fill="currentColor" font-size="11" opacity="0.4">Any MCP client</text>

  <!-- Arrow: Agents → Gateway -->
  <path d="M164 180 L224 180" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="222,175 232,180 222,185" fill="currentColor" opacity="0.3"/>
  <text x="198" y="172" text-anchor="middle" fill="currentColor" font-size="9" opacity="0.4">POST</text>
  <text x="198" y="162" text-anchor="middle" fill="currentColor" font-size="9" opacity="0.4">/mcp</text>

  <!-- Center: Gateway -->
  <rect x="234" y="30" width="300" height="300" rx="10" fill="rgba(168,85,247,0.04)" stroke="rgba(168,85,247,0.25)" stroke-width="1.5"/>
  <text x="384" y="22" text-anchor="middle" fill="currentColor" font-size="12" font-weight="700" letter-spacing="0.05em" opacity="0.5">RECALL MCP GATEWAY</text>

  <!-- Gateway internals -->
  <rect x="254" y="48" width="260" height="30" rx="5" fill="rgba(59,130,246,0.1)" stroke="rgba(59,130,246,0.3)" stroke-width="1"/>
  <text x="384" y="67" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Identity &amp; Auth (Bearer / mTLS / OAuth)</text>

  <rect x="254" y="88" width="126" height="30" rx="5" fill="rgba(245,158,11,0.1)" stroke="rgba(245,158,11,0.3)" stroke-width="1"/>
  <text x="317" y="107" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Rules Engine</text>
  <rect x="388" y="88" width="126" height="30" rx="5" fill="rgba(239,68,68,0.08)" stroke="rgba(239,68,68,0.3)" stroke-width="1"/>
  <text x="451" y="107" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Rate Limiter</text>

  <rect x="254" y="128" width="126" height="30" rx="5" fill="rgba(34,197,94,0.08)" stroke="rgba(34,197,94,0.3)" stroke-width="1"/>
  <text x="317" y="147" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Auto-Detect</text>
  <rect x="388" y="128" width="126" height="30" rx="5" fill="rgba(168,85,247,0.08)" stroke="rgba(168,85,247,0.3)" stroke-width="1"/>
  <text x="451" y="147" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Approval Flow</text>

  <rect x="254" y="168" width="126" height="30" rx="5" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="317" y="187" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Baselines</text>
  <rect x="388" y="168" width="126" height="30" rx="5" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="451" y="187" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Signals</text>

  <!-- Audit + Dashboard -->
  <rect x="254" y="212" width="260" height="30" rx="5" fill="rgba(245,158,11,0.06)" stroke="rgba(245,158,11,0.2)" stroke-width="1"/>
  <text x="384" y="231" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Audit Log (DB)</text>

  <rect x="254" y="254" width="260" height="30" rx="5" fill="rgba(168,85,247,0.06)" stroke="rgba(168,85,247,0.2)" stroke-width="1"/>
  <text x="384" y="273" text-anchor="middle" fill="currentColor" font-size="11" font-weight="600">Dashboard (SSE real-time)</text>

  <!-- Platform connection (optional) -->
  <rect x="254" y="296" width="260" height="26" rx="5" fill="none" stroke="currentColor" stroke-width="1" stroke-dasharray="4 3" opacity="0.15"/>
  <text x="384" y="313" text-anchor="middle" fill="currentColor" font-size="10" opacity="0.35">Optional: Recall Platform (engine /decide)</text>

  <!-- Arrow: Gateway → Servers -->
  <path d="M534 180 L594 180" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="592,175 602,180 592,185" fill="currentColor" opacity="0.3"/>
  <text x="564" y="172" text-anchor="middle" fill="currentColor" font-size="9" opacity="0.4">MCP</text>

  <!-- Right: Upstream Servers -->
  <rect x="604" y="60" width="152" height="240" rx="10" fill="rgba(34,197,94,0.05)" stroke="rgba(34,197,94,0.2)" stroke-width="1"/>
  <text x="680" y="44" text-anchor="middle" fill="currentColor" font-size="12" font-weight="700" letter-spacing="0.05em" opacity="0.5">MCP SERVERS</text>
  <rect x="618" y="80" width="124" height="32" rx="6" fill="rgba(34,197,94,0.1)" stroke="rgba(34,197,94,0.3)" stroke-width="1"/>
  <text x="680" y="100" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">Filesystem</text>
  <rect x="618" y="124" width="124" height="32" rx="6" fill="rgba(34,197,94,0.1)" stroke="rgba(34,197,94,0.3)" stroke-width="1"/>
  <text x="680" y="144" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">Database</text>
  <rect x="618" y="168" width="124" height="32" rx="6" fill="rgba(34,197,94,0.1)" stroke="rgba(34,197,94,0.3)" stroke-width="1"/>
  <text x="680" y="188" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">GitHub</text>
  <rect x="618" y="212" width="124" height="32" rx="6" fill="rgba(34,197,94,0.1)" stroke="rgba(34,197,94,0.3)" stroke-width="1"/>
  <text x="680" y="232" text-anchor="middle" fill="currentColor" font-size="11" font-weight="500">Slack / Email</text>
  <rect x="618" y="256" width="124" height="32" rx="6" fill="rgba(34,197,94,0.06)" stroke="rgba(34,197,94,0.15)" stroke-width="1" stroke-dasharray="4 3"/>
  <text x="680" y="276" text-anchor="middle" fill="currentColor" font-size="11" opacity="0.4">Any MCP server</text>
</svg>
</div>

<h3>MCP Spec Alignment</h3>
<table>
<tr><th>Capability</th><th>Status</th><th>Details</th></tr>
<tr><td><b>Spec version</b></td><td>MCP 2026-07-28</td><td>Latest stateless protocol specification</td></tr>
<tr><td><b>Transport</b></td><td>Streamable HTTP</td><td>Single <code>POST /mcp</code> endpoint. No SSE GET required for modern clients.</td></tr>
<tr><td><b>Protocol model</b></td><td>Stateless</td><td>No server-side session state for modern clients. Each request is self-contained.</td></tr>
<tr><td><b>Dual-era support</b></td><td>Yes</td><td>Accepts both modern (2026-07-28) and legacy (pre-2026, <code>initialize</code> handshake) clients transparently.</td></tr>
<tr><td><b>server/discover</b></td><td>Automatic</td><td>Returns gateway capabilities, supported protocol versions, and connection instructions.</td></tr>
<tr><td><b>Routable headers</b></td><td>Validated</td><td><code>Mcp-Method</code>, <code>Mcp-Name</code>, <code>MCP-Protocol-Version</code> validated on incoming, emitted on upstream.</td></tr>
<tr><td><b>Tool change notifications</b></td><td>Yes</td><td>Subscribes to upstream <code>notifications/tools/list_changed</code>. Relays to connected clients.</td></tr>
<tr><td><b>TTL caching</b></td><td>Yes</td><td>Respects upstream <code>ttlMs</code> / <code>cacheScope</code>. Lazy re-fetch on stale. Configurable <code>client_ttl_ms</code>.</td></tr>
<tr><td><b>Roots/Sampling</b></td><td>Not used</td><td>Gracefully ignored during deprecation window.</td></tr>
</table>

<h3>Modern vs Legacy Clients</h3>
<p>The gateway auto-detects client protocol era per-request (not per-agent). The same agent can upgrade from legacy to modern without reconfiguration.</p>
<table>
<tr><th>Feature</th><th>Modern (2026-07-28)</th><th>Legacy (pre-2026)</th></tr>
<tr><td>Session state</td><td>None — stateless</td><td>Session via <code>initialize</code> handshake</td></tr>
<tr><td>Identity resolution</td><td>Bearer token → <code>_meta.clientInfo.name</code> → anonymous</td><td>Bearer token → session → anonymous</td></tr>
<tr><td>Headers</td><td><code>Mcp-Method</code>, <code>Mcp-Name</code>, <code>MCP-Protocol-Version</code> required</td><td>No routable headers</td></tr>
<tr><td>Tool list changes</td><td><code>subscriptions/listen</code> SSE stream</td><td>Not supported</td></tr>
<tr><td>Response streaming</td><td>SSE or JSON (client choice)</td><td>JSON only</td></tr>
</table>

<h3>MCP Param Headers</h3>
<p>MCP servers can annotate tool parameters with <code>x-mcp-header</code> in their JSON Schema. This promotes argument values into <code>Mcp-Param-*</code> HTTP headers, so load balancers, WAFs, and reverse proxies can inspect them without parsing the JSON-RPC body.</p>
<p>Example: an upstream server declares <code>"tenant_id": {"type":"string", "x-mcp-header":"TenantId"}</code>. When an agent calls that tool with <code>"tenant_id":"acme"</code>, the MCP protocol layer automatically adds <code>Mcp-Param-TenantId: acme</code> as an HTTP header — both on the agent→gateway request and the gateway→upstream request.</p>
<p><b>No configuration needed.</b> The gateway automatically discovers <code>x-mcp-header</code> annotations when it connects to an upstream server and fetches <code>tools/list</code>. Header generation is handled by the MCP protocol layer (mcp-go) and is mandatory per the MCP 2026-07-28 spec — it cannot be disabled.</p>
<p>Core routing headers (<code>Mcp-Method</code>, <code>Mcp-Name</code>, <code>MCP-Protocol-Version</code>) are also handled automatically by the protocol layer.</p>

<h3>Upstream Server Detection</h3>
<p>Each upstream MCP server is probed at connection time via <code>server/discover</code>:</p>
<ul>
<li><b>Modern upstream:</b> Gets 2026-07-28 headers + tool change subscriptions</li>
<li><b>Legacy upstream:</b> Gets <code>initialize</code> handshake + TTL-only caching</li>
</ul>
<p>Server era is shown in the dashboard (Control → Servers) as a <span style="color:var(--green)">modern</span> or <span style="color:var(--amber)">legacy</span> badge.</p>

<h3>Upstream Auth Providers</h3>
<p>Five authentication methods for upstream MCP server connections:</p>
<table>
<tr><th>Type</th><th>Config Key</th><th>Details</th></tr>
<tr><td><code>bearer</code></td><td><code>auth.token</code></td><td><code>Authorization: Bearer &lt;token&gt;</code>. Supports <code>\\\${ENV_VAR}</code> expansion.</td></tr>
<tr><td><code>basic</code></td><td><code>auth.username</code>, <code>auth.password</code></td><td>HTTP Basic Auth. Supports env var expansion.</td></tr>
<tr><td><code>headers</code></td><td><code>auth.headers</code></td><td>Arbitrary static headers (e.g., <code>X-API-Key</code>). Supports env var expansion.</td></tr>
<tr><td><code>oauth_client_credentials</code></td><td><code>auth.token_url</code>, <code>auth.client_id</code>, <code>auth.client_secret</code></td><td>OAuth2 client credentials flow. Auto-caches tokens, refreshes 30s before expiry.</td></tr>
<tr><td><code>mtls</code></td><td><code>auth.client_cert</code>, <code>auth.client_key</code></td><td>Mutual TLS with client certificate. Optional CA cert for self-signed servers.</td></tr>
</table>

<h3>Resilience</h3>
<ul>
<li><b>Circuit breaker:</b> Per-server. CLOSED → OPEN after 3 consecutive failures. HALF_OPEN probe after 30s. Dashboard shows circuit state.</li>
<li><b>Auto-reconnect:</b> Detects 12 session error patterns. Singleflight per server (no thundering herd). Retries the failed call once on fresh session.</li>
<li><b>Idle cleanup:</b> Sessions idle &gt;5 minutes auto-closed. Lazy reconnect on next call.</li>
<li><b>Graceful shutdown:</b> 10-second drain for in-flight calls before termination.</li>
<li><b>Concurrency limits:</b> Max 3 concurrent reconnects globally, jittered to prevent storms.</li>
</ul>

<h3>Auto-Detection Engine</h3>
<p>The gateway automatically classifies every tool and detects risks without configuration:</p>
<ul>
<li><b>Tool classification:</b> READ_ONLY, WRITE, DESTRUCTIVE, CODE_EXECUTION, EXTERNAL_COMM, DATA_TRANSFER — inferred from tool name and schema</li>
<li><b>Risk levels:</b> CRITICAL, HIGH, MEDIUM, LOW — based on classification + input patterns</li>
<li><b>Content detection:</b> PII (SSN, credit card, email), credentials (API keys, passwords, tokens), SQL injection patterns</li>
<li><b>Sequence tracking:</b> Suspicious multi-tool patterns per agent (e.g., read → write → delete)</li>
<li><b>Behavioral baselines:</b> EWMA-tracked per (agent, tool) pair. Alerts on anomalous call rates, argument drift, new fields</li>
</ul>

<h3>Observability</h3>
<p>The gateway supports OTel tracing (W3C trace propagation from MCP <code>_meta</code>) and Prometheus metrics (<code>/metrics</code> endpoint). See <a style="color:var(--accent);cursor:pointer" onclick="showDoc('observability')">Observability docs</a> for configuration and available metrics.</p>

<h3>Decision Model</h3>
<p>Every tool call is evaluated against rules using <b>first-match-wins</b> ordering:</p>
<table>
<tr><th>Decision</th><th>Meaning</th><th>Agent Experience</th></tr>
<tr><td><code>allow</code></td><td>Proceed to upstream server</td><td>Normal response</td></tr>
<tr><td><code>block</code></td><td>Rejected by rule</td><td>MCP error response with reason</td></tr>
<tr><td><code>rate_limited</code></td><td>Sliding window exceeded</td><td>MCP error with retry hint</td></tr>
<tr><td><code>pending_approval</code></td><td>Waiting for human reviewer</td><td>Connection held open until approved/denied/expired (5min TTL)</td></tr>
</table>
<p>When connected to the Recall Platform, a second evaluation layer (engine <code>/decide</code>) runs after local rules. <b>Most-restrictive-wins</b> across both layers.</p>

<h3>Default Action</h3>
<p>When no rule matches a tool call, the <code>default_action</code> config determines the outcome:</p>
<ul>
<li><code>allow</code> (default) — tool call proceeds. "Detect first, block later" philosophy.</li>
<li><code>block</code> — all unmatched tools are blocked. Explicit allowlist mode.</li>
</ul>
<p>Visible in Settings → Gateway Mode.</p>
</div>`,
  agents: `<div class="docs-content">
<h2>Agents & Tokens</h2>
<p>Agents are the governed actors. Each agent has an identity, optional token (SHA-256 hashed), and server access permissions.</p>

<h3>Agent Recognition</h3>
<table>
<tr><th>Method</th><th>How</th><th>Best For</th></tr>
<tr><td>Bearer token</td><td>Pre-configured hash in dashboard or config</td><td>Company deployments</td></tr>
<tr><td>JWT (external AS)</td><td>RS256/ES256 validated via JWKS endpoint</td><td>Enterprise SSO, OAuth 2.1</td></tr>
<tr><td>Anonymous</td><td>No auth configured</td><td>Local development</td></tr>
</table>
<p style="font-size:12px;color:var(--muted)">JWT agent identity: <code>sub</code> claim → agent ID. If no <code>sub</code>, falls back to <code>client_id</code>. If neither is present, the request is <b>rejected</b> (no anonymous access with external AS). See <a style="color:var(--accent);cursor:pointer" onclick="showDoc('security')">Security</a> for JWT config.</p>

<h3>Agent Archetypes</h3>
<p>Every agent has an <b>archetype</b> that determines its governance flow. Set via the <code>archetype</code> field in agent config.</p>
<table>
<tr><th>Archetype</th><th>Description</th><th>Governance</th><th>Example Clients</th></tr>
<tr><td><code>autonomous</code></td><td>Machine-to-machine. No human in the loop during execution.</td><td>Admin reviews via dashboard or webhook</td><td>CI/CD pipelines, data ingestion bots, scheduled tasks</td></tr>
<tr><td><code>user_embedded</code></td><td>Human user is present and can respond to prompts.</td><td>Consent form shown to user via MCP elicitation</td><td>Claude Desktop, Cursor, IDE extensions</td></tr>
<tr><td><code>delegated</code></td><td>Acting on behalf of another user (delegation chain).</td><td>Delegated user reviews via webhook</td><td>ServiceNow workflows, n8n automations acting for a user</td></tr>
</table>
<p><b>Default:</b> Auto-registered agents get <code>autonomous</code> (most restrictive — requires admin approval for governed tools).</p>
<pre><code>agents:
  - id: claude-desktop
    archetype: user_embedded
  - id: pipeline-bot
    archetype: autonomous
  - id: servicenow-agent
    archetype: delegated</code></pre>

<h3>Creating Agents</h3>
<p><b>Via Dashboard:</b> Agents → + Create Agent. Check "Generate token" to get a Bearer token.</p>
<p><b>Via API:</b></p>
<pre><code>POST /admin/v1/agents
{
  "id": "servicenow-agent",
  "generateToken": true,
  "allowedServers": ["servicenow-mcp"]
}</code></pre>
<p>Response includes the token (shown once):</p>
<pre><code>{"status":"created","agentId":"servicenow-agent","token":"rp_a1b2c3..."}</code></pre>
<p><b>Token is shown once. Store it securely.</b> The gateway stores only the SHA-256 hash and cannot retrieve the plaintext token later.</p>

<h3>Token Management</h3>
<ul>
<li><b>Rotate:</b> <code>POST /admin/v1/agents/{id}/rotate-token</code> — generates a new token (shown once). Old token immediately invalidated.</li>
<li><b>Dashboard:</b> Expand an agent → copy/rotate icons</li>
</ul>

<h3>Config File (token_hash)</h3>
<p>You can pre-configure agents in <code>config.yaml</code> using a pre-computed hash:</p>
<pre><code>agents:
  - id: my-agent
    token_hash: "sha256hexhash..."  # echo -n "your-token" | sha256sum</code></pre>
<p>This lets you provision agents without exposing plaintext tokens in config files.</p>

<h3>Server Access Control</h3>
<p>Each agent can be restricted to specific MCP servers via <code>allowedServers</code>. If empty, the agent can access all servers.</p>
<pre><code>PUT /admin/v1/agents/{id}/servers
{"allowedServers": ["filesystem", "database"]}</code></pre>
<p>Or use the toggle switches in the agent detail view in the dashboard.</p>

<h3>Model Access Control</h3>
<p>Each agent can be restricted to specific (provider, model) combinations. Use the Sheet editor in the agent detail (Model Access section) or set fields directly via API.</p>
<table>
<tr><th>Field</th><th>Type</th><th>Description</th></tr>
<tr><td><code>allowedModelAccess</code></td><td>{provider, model}[]</td><td>List of (provider, model) pairs with glob support. <code>null</code> = unrestricted (routing decides). <code>[]</code> = no access (locked out). Each entry has <code>provider</code> and <code>model</code> fields — use <code>*</code> for any.</td></tr>
<tr><td><code>defaultModel</code></td><td>string</td><td>Model used when the agent's request omits the <code>model</code> field. Falls back to the global <code>default_model</code> setting if not set.</td></tr>
</table>
<pre><code>PUT /admin/v1/agents/my-agent
{
  "allowedModelAccess": [
    {"provider": "azure-eastus", "model": "gpt-4o"},
    {"provider": "*", "model": "claude-*"}
  ],
  "defaultModel": "gpt-4o"
}</code></pre>
<p>Both provider and model fields support case-insensitive glob matching. <code>azure-*</code> matches any provider whose name starts with "azure". <code>*</code> matches any value.</p>

<h3>Budget</h3>
<p>Per-agent daily and monthly USD spend caps. When a cap is reached, the agent receives a 429 (defer) or 403 (block) response before any provider call is made. See the <a style="color:var(--accent);cursor:pointer" onclick="showDoc('budget')">Budget</a> docs for full details.</p>

<h3>Agent Sources</h3>
<table>
<tr><th>Source</th><th>Meaning</th><th>Persists</th></tr>
<tr><td><code>config.yaml</code></td><td>Defined in YAML config file</td><td>Seed only (first run)</td></tr>
<tr><td><code>dashboard</code></td><td>Created via dashboard or API</td><td>Yes (gateway database)</td></tr>
</table>
</div>`,
  rules: `<div class="docs-content">
<h2>Rules</h2>
<p>Rules control what agents can do. First-match-wins evaluation — the first matching rule determines the action.</p>

<h3>Rule Model</h3>
<p>Rules use <b>specific tool + server + agent</b>. No regex patterns — tools are selected from discovered tools, server is auto-filled.</p>
<table>
<tr><th>Rule Type</th><th>Tool</th><th>Server</th><th>Agent</th><th>Actions</th></tr>
<tr><td>Specific</td><td>exact name</td><td>required</td><td>optional</td><td>All actions</td></tr>
<tr><td>Default</td><td><code>*</code></td><td>all</td><td>all</td><td>Allow or Block</td></tr>
</table>

<h3>Actions by Agent Type</h3>
<table>
<tr><th>Agent Selection</th><th>Available Actions</th></tr>
<tr><td>All agents</td><td>Allow, Block, Rate Limit, Hide</td></tr>
<tr><td>Autonomous agent</td><td>+ Require Approval (admin reviews in dashboard or via webhook)</td></tr>
<tr><td>User-embedded agent</td><td>+ Require Consent (MCP elicitation form)</td></tr>
<tr><td>Delegated agent</td><td>+ Require Approval (delegated user reviews)</td></tr>
</table>

<h3>Creating Rules</h3>
<p><b>Via Dashboard:</b> Rules → + Add Rule. Select tool, agent, and action. The default <code>*</code> rule is managed via the Allow/Block toggle in the rules header.</p>
<p><b>Via API:</b></p>
<pre><code>POST /admin/v1/rules
{
  "tool": "delete_record",
  "server": "database",
  "action": "require_approval",
  "agents": ["pipeline-bot"],
  "reason": "Destructive op needs admin approval"
}</code></pre>

<h3>Agent-Scoped Governance</h3>
<p>Approval and consent rules require a specific agent. The agent's archetype determines the governance flow:</p>
<pre><code>{
  "tool": "delete_record",
  "server": "database",
  "action": "require_consent",
  "agents": ["claude-desktop"],
  "consent_form": {
    "title": "Confirm Deletion",
    "description": "This will permanently delete data."
  }
}</code></pre>

<h3>Model Rules</h3>
<p>Rules can govern LLM calls as well as MCP tool calls. Set <code>rule_type: "model"</code> to match against <code>POST /v1/chat/completions</code> requests instead of <code>tools/call</code>.</p>
<table>
<tr><th>Rule field</th><th>Meaning for model rules</th></tr>
<tr><td><code>tool</code></td><td>Model name or glob pattern (e.g. <code>gpt-4.1</code>, <code>claude*</code>, <code>*</code>). Matched against the requested model after alias resolution.</td></tr>
<tr><td><code>server</code></td><td>Provider name (e.g. <code>openai-prod</code>). Leave empty to match all providers.</td></tr>
<tr><td><code>agent</code></td><td>Specific agent ID. Empty = all agents.</td></tr>
<tr><td><code>action</code></td><td><code>allow</code>, <code>block</code>, or <code>rate_limit</code>. Approval/consent are not available for model rules.</td></tr>
</table>
<p>Model rules are evaluated first-match-wins in the same position-ordered list as MCP rules. The Rules page shows two tabs — <b>MCP Tools</b> and <b>Models</b> — which filter the same underlying rule list by <code>rule_type</code>.</p>
<pre><code>POST /admin/v1/rules
{
  "rule_type": "model",
  "tool": "gpt-4*",
  "server": "openai-prod",
  "action": "rate_limit",
  "rate_limit": "50/h",
  "agents": ["pipeline-bot"],
  "reason": "Cap GPT-4 calls per hour per agent"
}</code></pre>

<h3>Persistence</h3>
<p>Rules persist to the gateway database automatically (SQLite or PostgreSQL depending on your deployment mode).</p>
</div>`,
  servers: `<div class="docs-content">
<h2>MCP Servers</h2>
<p>MCP servers are the upstream tool providers. The proxy connects to them and exposes their tools to agents.</p>

<h3>Add via Dashboard</h3>
<p>Servers → + Add. Supports both transport types:</p>
<ul>
<li><b>stdio:</b> Local process (command + args)</li>
<li><b>HTTP:</b> Remote server (URL)</li>
</ul>

<h3>Seed via Config (First Run)</h3>
<pre><code>servers:
  - name: filesystem
    transport: stdio
    command: npx
    args: ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]

  - name: database
    transport: http
    url: http://database-mcp:3100/mcp</code></pre>
<p>Config file servers are seed data — they populate the database on first startup only. After that, manage servers via the dashboard or admin API.</p>

<h3>Server Status</h3>
<p>The dashboard shows server health in real-time:</p>
<ul>
<li><b>Connected</b> (green) — server is reachable and tools are registered</li>
<li><b>Reconnecting</b> (amber) — connection lost, retrying</li>
<li><b>Down</b> (red) — server unreachable</li>
</ul>

<h3>Server Authentication</h3>
<p>Configure auth per server to connect to protected MCP servers:</p>
<pre><code>servers:
  - name: github-mcp
    transport: http
    url: https://mcp.github.com/sse
    auth:
      type: bearer
      token: "\\\${GITHUB_TOKEN}"       # env var expansion

  - name: internal-api
    transport: http
    url: https://internal.corp/mcp
    auth:
      type: oauth_client_credentials
      token_url: https://auth.corp/oauth/token
      client_id: "\\\${CLIENT_ID}"
      client_secret: "\\\${CLIENT_SECRET}"
      scopes: "api read"

  - name: secure-server
    transport: http
    url: https://secure.corp/mcp
    auth:
      type: mtls
      client_cert: /etc/certs/client.pem
      client_key: /etc/certs/client-key.pem
      ca_cert: /etc/certs/ca.pem</code></pre>

<h3>Baseline Profile</h3>
<p>Optional <code>server_type</code> field pre-seeds anomaly detection baselines with traffic patterns typical of that server type. Values: <code>filesystem</code>, <code>github</code>, <code>database</code>, <code>slack</code>, <code>web-search</code>, <code>generic</code>. When set, anomaly detection is active from minute one. When left empty (auto-learn), baselines are learned from actual traffic over time.</p>

<h3>Server Latency Tracking</h3>
<p>The proxy tracks mean latency per server using EWMA (Exponentially Weighted Moving Average). Visible in the dashboard stats and used for health status classification.</p>

<h3>Circuit Breaker</h3>
<p>Each server has an independent circuit breaker. After 3 consecutive failures, the circuit opens (blocking calls) and probes every 30s. Dashboard shows circuit state per server.</p>
<p style="font-size:12px;color:var(--muted);margin-top:8px">For upstream auth configuration (bearer, OAuth, mTLS, etc.), see <a style="color:var(--accent);cursor:pointer" onclick="showDoc('architecture')">Architecture → Upstream Auth Providers</a>.</p>
</div>`,
  approvals: `<div class="docs-content">
<h2>Approval Flow</h2>
<p>When a tool call matches a <code>require_approval</code> rule, the gateway requires human review before executing the tool. The gateway uses a <b>non-blocking, stateless</b> approval model aligned with MCP 2026-07-28.</p>

<h3>How It Works</h3>
<div style="overflow-x:auto;padding:8px 0">
<svg viewBox="0 0 720 380" fill="none" style="width:100%;max-width:720px;height:auto;font-family:Outfit,system-ui,sans-serif">
  <!-- Step 1: Agent calls -->
  <rect x="20" y="12" width="200" height="38" rx="7" fill="rgba(59,130,246,0.1)" stroke="rgba(59,130,246,0.4)" stroke-width="1.5"/>
  <text x="120" y="36" text-anchor="middle" fill="currentColor" font-size="12" font-weight="600">1. Agent calls tool</text>
  <!-- Arrow -->
  <path d="M220 31 L268 31" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="266,26 276,31 266,36" fill="currentColor" opacity="0.3"/>
  <!-- Step 2: Rule match -->
  <rect x="278" y="12" width="200" height="38" rx="7" fill="rgba(245,158,11,0.1)" stroke="rgba(245,158,11,0.4)" stroke-width="1.5"/>
  <text x="378" y="36" text-anchor="middle" fill="currentColor" font-size="12" font-weight="600">2. Rule: require_approval</text>
  <!-- Arrow -->
  <path d="M478 31 L526 31" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="524,26 534,31 524,36" fill="currentColor" opacity="0.3"/>
  <!-- Step 3: Return immediately -->
  <rect x="536" y="12" width="170" height="38" rx="7" fill="rgba(168,85,247,0.1)" stroke="rgba(168,85,247,0.4)" stroke-width="1.5"/>
  <text x="621" y="30" text-anchor="middle" fill="currentColor" font-size="12" font-weight="600">3. Return pending</text>
  <text x="621" y="44" text-anchor="middle" fill="currentColor" font-size="10" opacity="0.5">(non-blocking)</text>

  <!-- Divider -->
  <line x1="20" y1="70" x2="700" y2="70" stroke="currentColor" stroke-width="1" opacity="0.08"/>
  <text x="360" y="88" text-anchor="middle" fill="currentColor" font-size="11" opacity="0.35">Meanwhile: reviewer is notified via dashboard + webhook</text>

  <!-- Poll path -->
  <text x="30" y="122" fill="currentColor" font-size="11" font-weight="700" opacity="0.5">POLL MODE (default)</text>
  <rect x="20" y="132" width="200" height="34" rx="6" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="120" y="153" text-anchor="middle" fill="currentColor" font-size="11">Agent gets retry hint (~30s)</text>
  <path d="M220 149 L268 149" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="266,144 276,149 266,154" fill="currentColor" opacity="0.3"/>
  <rect x="278" y="132" width="200" height="34" rx="6" fill="rgba(34,197,94,0.08)" stroke="rgba(34,197,94,0.25)" stroke-width="1"/>
  <text x="378" y="153" text-anchor="middle" fill="currentColor" font-size="11">Reviewer approves/denies</text>
  <path d="M478 149 L526 149" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="524,144 534,149 524,154" fill="currentColor" opacity="0.3"/>
  <rect x="536" y="132" width="170" height="34" rx="6" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="621" y="153" text-anchor="middle" fill="currentColor" font-size="11">Agent retries same args</text>
  <!-- Arrow down from retry -->
  <path d="M621 166 L621 186" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="616,184 621,194 626,184" fill="currentColor" opacity="0.3"/>
  <!-- Result -->
  <rect x="536" y="196" width="170" height="34" rx="6" fill="rgba(34,197,94,0.12)" stroke="rgba(34,197,94,0.4)" stroke-width="1.5"/>
  <text x="621" y="217" text-anchor="middle" fill="currentColor" font-size="12" font-weight="600">&#x2713; Tool executes</text>

  <!-- Callback path -->
  <text x="30" y="258" fill="currentColor" font-size="11" font-weight="700" opacity="0.5">CALLBACK MODE</text>
  <rect x="20" y="268" width="200" height="34" rx="6" fill="rgba(59,130,246,0.06)" stroke="rgba(59,130,246,0.2)" stroke-width="1"/>
  <text x="120" y="289" text-anchor="middle" fill="currentColor" font-size="11">Agent gets "will be notified"</text>
  <path d="M220 285 L268 285" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="266,280 276,285 266,290" fill="currentColor" opacity="0.3"/>
  <rect x="278" y="268" width="200" height="34" rx="6" fill="rgba(34,197,94,0.08)" stroke="rgba(34,197,94,0.25)" stroke-width="1"/>
  <text x="378" y="289" text-anchor="middle" fill="currentColor" font-size="11">Reviewer approves/denies</text>
  <path d="M478 285 L526 285" stroke="currentColor" stroke-width="1.5" opacity="0.3"/>
  <polygon points="524,280 534,285 524,290" fill="currentColor" opacity="0.3"/>
  <rect x="536" y="268" width="170" height="34" rx="6" fill="rgba(245,158,11,0.08)" stroke="rgba(245,158,11,0.3)" stroke-width="1"/>
  <text x="621" y="289" text-anchor="middle" fill="currentColor" font-size="11">Webhook fires to agent</text>

  <!-- Deny path note -->
  <rect x="20" y="326" width="686" height="38" rx="6" fill="rgba(239,68,68,0.05)" stroke="rgba(239,68,68,0.15)" stroke-width="1"/>
  <text x="360" y="342" text-anchor="middle" fill="currentColor" font-size="11" opacity="0.5">If denied or expired (5 min TTL): agent gets error on next retry (poll) or deny webhook (callback)</text>
  <text x="360" y="356" text-anchor="middle" fill="currentColor" font-size="10" opacity="0.35">Approval matched by SHA-256 hash of (agent + tool + arguments) — same args = same approval</text>
</svg>
</div>

<h3>Retry Methods</h3>
<p>Configure per rule via the <code>retry_method</code> field:</p>
<table>
<tr><th>Method</th><th>Agent Experience</th><th>Config</th></tr>
<tr><td><code>poll</code> (default)</td><td>Gets error with retry hint (default 30s). Retries same call. If approved: tool executes. If denied/expired: error returned.</td><td><code>retry_method: poll</code><br><code>retry_hint_ms: 30000</code></td></tr>
<tr><td><code>callback</code></td><td>Gets error saying "your system will be notified." Gateway fires <code>status_webhook</code> URL on resolution with approval status.</td><td><code>retry_method: callback</code><br><code>status_webhook: https://...</code></td></tr>
</table>

<h3>Key Properties</h3>
<ul>
<li><b>Non-blocking:</b> The gateway returns immediately — no held connections, no sessions. Fully stateless, aligned with MCP 2026-07-28.</li>
<li><b>5-minute TTL:</b> If no reviewer acts within 5 minutes, the approval expires.</li>
<li><b>Args-matched:</b> Approval is tied to the exact (agent + tool + arguments) SHA-256 hash. A retry with the same args matches the existing approval.</li>
<li><b>Idempotent:</b> Multiple retries with the same args return the same result — no duplicate approvals created.</li>
</ul>
<p style="font-size:12px;color:var(--muted);margin-top:8px"><b>Legacy note:</b> Pre-2026 clients that use <code>initialize</code> sessions still get the legacy blocking behavior (connection held open until resolved) for backward compatibility.</p>

<h3>Governance by Archetype</h3>
<p>The agent's archetype determines which governance flow applies:</p>
<table>
<tr><th>Archetype</th><th>Rule Action</th><th>Who Decides</th><th>Mechanism</th></tr>
<tr><td><code>autonomous</code></td><td><code>require_approval</code></td><td>Admin</td><td>Dashboard review or admin webhook</td></tr>
<tr><td><code>user_embedded</code></td><td><code>require_consent</code></td><td>End user</td><td>MCP consent form (elicitation)</td></tr>
<tr><td><code>delegated</code></td><td><code>require_approval</code></td><td>Delegated user</td><td>Webhook with <code>act.sub</code> identity</td></tr>
</table>
<p style="font-size:12px;color:var(--muted)">See <a style="color:var(--accent);cursor:pointer" onclick="showDoc('agents')">Agents → Archetypes</a> for definitions and examples.</p>

<h3>Consent Flow (User-Embedded Agents)</h3>
<p>When a <code>user_embedded</code> agent calls a tool with a <code>require_consent</code> rule, the gateway returns an MCP <b>elicitation</b> (<code>input_required</code>) with a consent form:</p>
<ol>
<li>Agent calls tool → rule matches <code>require_consent</code></li>
<li>Gateway returns <code>input_required</code> with consent form (title + description)</li>
<li>Client shows form to user → user accepts or declines</li>
<li>Agent retries with <code>requestState</code> + user response → tool executes</li>
</ol>
<p>Configure the consent form in the rule:</p>
<pre><code>consent_form:
  title: "Confirm Deletion"
  description: "This will permanently delete data."</code></pre>
<p style="font-size:12px;color:var(--muted)">Unlike approval, consent is in-band — no external webhook or dashboard review needed. The user decides directly.</p>

<h3>Approving/Denying</h3>
<p><b>Via Dashboard:</b> Click the Approvals badge in the header bar → Approve / Deny buttons in the dropdown panel</p>
<p><b>Via API:</b></p>
<pre><code># Approve
POST /admin/v1/approvals/{id}/approve

# Deny
POST /admin/v1/approvals/{id}/deny
{"reason": "Not authorized for this operation"}</code></pre>

<h3>Signed Approval URLs</h3>
<p>Webhook notifications include HMAC-SHA256 signed approve/deny URLs that reviewers can click directly (browser or Slack):</p>
<pre><code>GET /approvals/{id}/approve?reviewer=alice&amp;exp=1700000000&amp;sig=abc123...</code></pre>
<ul>
<li>Each URL is scoped to one approval, one action (approve/deny), one reviewer identity</li>
<li>Time-limited — expires with the approval TTL</li>
<li>Rate-limited to 10 requests/minute per IP</li>
</ul>

<h3>Slack Integration</h3>
<p>When the admin webhook URL points to <code>hooks.slack.com</code>, the gateway sends Block Kit messages with interactive Approve/Deny buttons.</p>
<ul>
<li>Slack clicks are received at <code>POST /slack/callback</code></li>
<li>Signature verified via HMAC-SHA256 (<code>slack_signing_secret</code> config)</li>
<li>Async <code>response_url</code> delivery for guaranteed Slack response</li>
</ul>

<h3>Webhooks</h3>
<table>
<tr><th>Webhook</th><th>Direction</th><th>Purpose</th></tr>
<tr><td><code>notify</code> (rule field)</td><td>Gateway → Admin</td><td>Approval request with signed approve/deny URLs</td></tr>
<tr><td><code>delegation_notify</code> (rule field)</td><td>Gateway → Delegated user</td><td>Same, with user-specific signed URLs</td></tr>
<tr><td><code>status_webhook</code> (rule field)</td><td>Gateway → Agent system</td><td>Resolution notification (callback mode)</td></tr>
<tr><td><code>/slack/callback</code></td><td>Slack → Gateway</td><td>Interactive button clicks</td></tr>
</table>
</div>`,
  security: `<div class="docs-content">
<h2>Security</h2>
<p>The gateway provides layered security for both client-facing (agent authentication) and server-facing (upstream auth) connections.</p>

<h3>Client Authentication (JWT)</h3>
<p>For enterprise deployments, configure an external Authorization Server (AS) to validate agent JWTs:</p>
<pre><code>auth_server:
  issuer: "https://auth.example.com"
  audience: "https://gateway.example.com/mcp"
  jwks_url: "https://auth.example.com/.well-known/jwks.json"
  approval_secret: "32-char-secret-for-signed-urls!!"
  max_delegation_depth: 3</code></pre>
<p>The gateway validates:</p>
<ul>
<li><b>Signature:</b> RS256 or ES256, verified against JWKS endpoint (auto-cached, fallback on failure)</li>
<li><b>Claims:</b> <code>iss</code> (issuer match), <code>aud</code> (audience match), <code>exp</code>/<code>nbf</code> (time validity)</li>
<li><b>Identity:</b> <code>sub</code> → agent ID, <code>act.sub</code> → acting-for (delegation), <code>client_id</code> → M2M fallback</li>
<li><b>Delegation:</b> <code>act</code> (active delegation), <code>may_act</code> (authorized delegation). Depth enforced by <code>max_delegation_depth</code></li>
</ul>

<h3>Token Security</h3>
<ul>
<li><b>JTI replay prevention:</b> JWT <code>jti</code> claim tracked — duplicate JWTs rejected within their expiry window</li>
<li><b>Token revocation:</b> <code>POST /admin/v1/revoke</code> with SHA-256 hash — revoked tokens rejected immediately</li>
<li><b>Static token expiry:</b> <code>expires_at</code> field on agent config (RFC 3339) — expired tokens rejected at auth time</li>
</ul>

<h3>Origin Validation (CORS)</h3>
<p>Restrict which origins can access the MCP endpoint:</p>
<pre><code>proxy:
  allowed_origins:
    - "https://app.example.com"
    - "http://localhost:3000"</code></pre>
<ul>
<li>Requests with disallowed <code>Origin</code> header get HTTP 403</li>
<li>CORS preflight (<code>OPTIONS</code>) handled automatically</li>
<li>Requests with no <code>Origin</code> header (server-to-server) are allowed</li>
</ul>

<h3>Trusted Proxies</h3>
<p>When the gateway runs behind a reverse proxy (Nginx, ALB, Cloudfront), configure trusted proxy CIDRs to correctly identify client IPs from <code>X-Forwarded-For</code>:</p>
<pre><code>proxy:
  trusted_proxies:
    - "10.0.0.0/8"        # Internal network
    - "172.16.0.0/12"     # Docker
    - "192.168.0.0/16"    # Local</code></pre>
<ul>
<li>Empty list (default) = never trust <code>X-Forwarded-For</code> — safe for direct exposure</li>
<li>Only requests from listed CIDRs use <code>X-Forwarded-For</code> for rate limiting</li>
<li>Direct clients always use <code>RemoteAddr</code> regardless of headers</li>
</ul>

<h3>Admin Endpoint Authentication</h3>
<p>When <code>admin_key</code> is configured, all admin API endpoints (<code>/admin/v1/rules</code>, <code>/admin/v1/approvals</code>, etc.) require authentication:</p>
<ul>
<li><b>Admin key:</b> <code>X-Recall-Key: &lt;admin_key&gt;</code> for scripts/webhooks</li>
<li><b>Dashboard session:</b> cookie-based auth for browser access</li>
<li>No <code>admin_key</code> configured = open access (dev/standalone mode)</li>
</ul>

<h3>Protected Resource Metadata</h3>
<p>The gateway publishes OAuth 2.0 Protected Resource Metadata at:</p>
<pre><code>GET /.well-known/oauth-protected-resource</code></pre>
<p>Returns the resource identifier and authorization server URL. Unauthenticated requests to <code>/mcp</code> receive a <code>401</code> with <code>WWW-Authenticate: Bearer resource_metadata="..."</code> header, directing clients to discover the AS.</p>

<h3>Delegation & Token Exchange</h3>
<p>For delegation chains (agent acting on behalf of a user):</p>
<ul>
<li><b>JWT <code>act</code> claim:</b> Nested actor chain — each level has a <code>sub</code> identifying the actor</li>
<li><b>JWT <code>may_act</code> claim:</b> Pre-authorized delegation — gateway validates the subject is allowed to delegate to the actor</li>
<li><b>Depth limit:</b> <code>max_delegation_depth</code> config (default: no limit). Chains exceeding the limit are rejected</li>
<li><b>Audit trail:</b> <code>actingFor</code> and <code>delegationDepth</code> recorded in every audit entry</li>
</ul>
<p><b>RFC 8693 Token Exchange:</b> The gateway can issue delegated tokens via <code>POST /token</code> with <code>grant_type=urn:ietf:params:oauth:grant-type:token-exchange</code>. Validates subject + actor JWTs, issues a new JWT with <code>act</code> claim.</p>
<p style="font-size:12px;color:var(--muted)">The gateway's signing key is ephemeral (regenerated on restart). For persistent delegated tokens, use an external AS.</p>

<h3>Audit Integrity</h3>
<p>Audit entries are chained using SHA-256 hashes — each entry includes the hash of the previous entry, forming a tamper-evident chain.</p>
<pre><code>GET /admin/v1/audit/verify</code></pre>
<p>Returns chain integrity status. Any modified or deleted entry breaks the chain from that point forward.</p>
</div>`,
  platform: `<div class="docs-content">
<h2>Platform Connection</h2>
<p>Connect the proxy to the Recall Platform for full governance — policy engine, compliance scoring, multi-org governance, and audit persistence.</p>

<h3>What You Need</h3>
<table>
<tr><th>Service</th><th>URL</th><th>Auth</th><th>Purpose</th></tr>
<tr><td>Console API</td><td>Cloud</td><td>Service token</td><td>Config sync, dashboard data</td></tr>
<tr><td>Console UI</td><td>Cloud</td><td>—</td><td>Link target for "Open Console"</td></tr>
<tr><td>Engine</td><td>Your infra</td><td>API key</td><td>/decide on every tool call</td></tr>
</table>

<h3>Connect</h3>
<p>Settings tab → Platform Connection → fill in the fields → Connect.</p>
<p>Or via API:</p>
<pre><code>POST /admin/v1/platform/connect
{
  "consoleApiUrl": "https://api.controlis.ai",
  "serviceToken": "your-service-token",
  "tenantId": "your-tenant-id",
  "consoleTenantUrl": "https://console.controlis.ai",
  "engineUrl": "http://recall-engine:8084",
  "apiKey": "cai_rcl_eng_dev_xxx",
  "defaultOrgId": "default"
}</code></pre>

<h3>Sync to Platform</h3>
<p>After connecting, sync your proxy data to the platform:</p>
<pre><code>POST /admin/v1/platform/sync
{"productId": "your-product-id"}</code></pre>
<p>This registers your agents, tools (as intents), and rules (as a starter policy) in the platform.</p>

<h3>Two-Layer Evaluation</h3>
<p>After connecting, every tool call is evaluated twice:</p>
<ul>
<li><b>Layer 1:</b> Proxy rules (fast, local) — if block, stop</li>
<li><b>Layer 2:</b> Engine /decide (full governance policy)</li>
</ul>
<p>Most-restrictive-wins across both layers. Your proxy rules are preserved, not replaced.</p>
<p>When connected, local proxy rules are skipped by default (platform is the single governance authority). Set <code>skip_local_rules: false</code> in your config to keep both layers active.</p>

<h3>Logging Context</h3>
<p>Set <code>product: your-product-name</code> in your config to tag proxy calls with a product identifier. This appears in logs and platform audit records for multi-product deployments.</p>

<h3>What Carries Over</h3>
<ul>
<li>Agents → registered in platform agent registry</li>
<li>Tools → registered as intents with risk classification</li>
<li>Rules → converted to starter admissibility policy</li>
<li>Baselines → exported as behavioral context</li>
</ul>
<p>Your agents don't need any changes — same tokens, same proxy URL.</p>
</div>`,
  observability: `<div class="docs-content">
<h2>Observability</h2>
<p>The gateway exposes two observability channels: OpenTelemetry (OTel) tracing for distributed trace propagation, and Prometheus metrics for operational monitoring.</p>

<h3>OTel Tracing</h3>
<p>When enabled, the gateway participates in distributed traces by extracting and propagating W3C trace context (<code>traceparent</code> / <code>tracestate</code>) from MCP request <code>_meta</code> fields.</p>

<h4>What the gateway does:</h4>
<ul>
<li>Extracts <code>traceparent</code> from incoming modern client requests (<code>_meta</code>)</li>
<li>Creates child spans for each tool call with attributes: tool name, agent, server, decision, latency</li>
<li>Propagates trace context to upstream MCP servers</li>
<li>Records trace IDs in audit entries — links dashboard feed to distributed traces</li>
<li>Exports spans to an OTLP-compatible collector (Jaeger, Grafana Tempo, Datadog, etc.)</li>
</ul>

<h4>Configuration:</h4>
<pre><code>proxy:
  tracing:
    enabled: true
    endpoint: "localhost:4317"          # OTLP gRPC collector
    service_name: "recall-mcp-gateway"  # appears in traces</code></pre>

<h4>Helm values:</h4>
<pre><code>tracing:
  enabled: true
  endpoint: "otel-collector:4317"
  serviceName: "recall-mcp-gateway"</code></pre>

<p>Trace IDs appear in the Live tab as purple badges on each call. Click to expand and see the full trace ID in the detail panel.</p>

<h3>Prometheus Metrics</h3>
<p>The gateway exposes a <code>/metrics</code> endpoint in Prometheus exposition format. Enabled by default.</p>

<h4>Configuration:</h4>
<pre><code>proxy:
  metrics_enabled: true   # default: true
  # Set to false to disable /metrics endpoint</code></pre>

<h4>Available metrics:</h4>
<table>
<tr><th>Metric</th><th>Type</th><th>Description</th></tr>
<tr><td><code>recall_proxy_tool_calls_total</code></td><td>counter</td><td>Total tool calls by tool, agent, decision</td></tr>
<tr><td><code>recall_proxy_tool_latency_ms</code></td><td>histogram</td><td>Tool call latency distribution</td></tr>
<tr><td><code>recall_proxy_active_connections</code></td><td>gauge</td><td>Active upstream server connections</td></tr>
<tr><td><code>recall_proxy_rules_evaluated_total</code></td><td>counter</td><td>Rule evaluations by action</td></tr>
<tr><td><code>recall_proxy_approvals_pending</code></td><td>gauge</td><td>Currently pending approvals</td></tr>
</table>

<h4>Grafana / scraping:</h4>
<pre><code># Prometheus scrape config
- job_name: recall-mcp-gateway
  static_configs:
    - targets: ['recall-mcp-gateway:8090']
  metrics_path: /metrics</code></pre>
<p>The Helm chart includes Prometheus annotations by default (<code>prometheus.io/scrape: "true"</code>).</p>

<h3>Behavioral Intelligence</h3>
<p>The gateway functions as a <b>runtime evaluation engine</b> for AI agents. Three pillars of observability with distinct visual languages:</p>
<table>
<tr><th>Pillar</th><th>What it detects</th><th>Visual</th></tr>
<tr><td><b>Statistical Drift</b></td><td>Behavior changes over time (5 dimensions)</td><td>Trend bars + bands</td></tr>
<tr><td><b>Structural Safety</b></td><td>Dangerous patterns RIGHT NOW</td><td>Status dots + limits</td></tr>
<tr><td><b>Governance Evals</b></td><td>Are decisions and rules working?</td><td>Scorecards + grades</td></tr>
</table>

<h4>Drift Dimensions (Agent Ops → Behavioral Intelligence)</h4>
<ul>
<li><b>Tool distribution:</b> JSD over tool frequency histogram — detects shifts in which tools are called</li>
<li><b>Outcome:</b> Success/failure rate deviation from EWMA baseline per tool</li>
<li><b>Volume:</b> Call rate spikes or drops vs baseline</li>
<li><b>Sequence:</b> Markov transition matrix — detects tool calling order changes</li>
<li><b>Risk profile:</b> JSD over {LOW, SENSITIVE, DESTRUCTIVE} risk tier distribution</li>
</ul>
<p>Cold-start stages: BUILDING (0-30 calls) → SHADOW (30-100) → ACTIVE (100+). Bands: NOMINAL (&lt;0.25) → ELEVATED → HIGH → CRITICAL (≥0.75).</p>

<h4>Safety Rails (Agent Ops → Behavioral Intelligence)</h4>
<p>Real-time structural limits — observe-only by default, configurable to block per agent.</p>
<ul>
<li><b>Loop detection:</b> Circular tool sequences (A→B→A) in configurable window (default 60s)</li>
<li><b>Repetition guard:</b> Same tool + args called repeatedly (default 5 in 30s)</li>
<li><b>Agentic depth:</b> Model→tool cycle counter per minute (default 20/min)</li>
<li><b>Fan-out rate:</b> Concurrent tool calls per second (soft 10, hard 25/s)</li>
</ul>
<p>Configure per agent in <b>Agents → Config → Monitoring</b>. Click the pencil icon to toggle dimensions and adjust thresholds.</p>

<h4>Governance Evals</h4>
<ul>
<li><b>Decision Quality (E1):</b> ALLOW/BLOCK accuracy, false positive/negative rates, friction score — Agent Ops + Insights</li>
<li><b>Capability Profile (E2):</b> Success rates by tool category and risk level, proficiency scoring — Agent Ops</li>
<li><b>Tool Reliability (E3):</b> Cross-agent failure analysis — verdict: tool issue vs agent issue — Server Ops</li>
<li><b>Policy Effectiveness (E4):</b> Per-rule hit rates, dead rules, friction, governance ROI — Rules page</li>
<li><b>Comparative Ranking (E5):</b> Multi-dimensional agent ranking — Agents → Eval View toggle</li>
</ul>

<h4>Detection Features (all surfaced in dashboard)</h4>
<ul>
<li><b>6 alert types:</b> rate spikes, new tools, argument changes, off-hours, error spikes, signal spikes — Alerts Card in Agent Ops</li>
<li><b>Workflow patterns:</b> Discovered n-gram tool sequences — Agent Ops</li>
<li><b>Error correlation:</b> Tool failures correlated with preceding calls — Agent Ops</li>
<li><b>PII data flows:</b> Entry→exit tracking across tool chains — Insights</li>
<li><b>Argument diffs:</b> Before/after comparison on sequential tool calls — Activity detail</li>
<li><b>Schema changes:</b> Tool additions, removals, breaking changes on refresh — Server Ops</li>
<li><b>Cross-agent correlation:</b> Volume spike → error impact on shared servers — Server Ops</li>
</ul>

<h3>Dashboard Visibility</h3>
<p>Current observability status is shown in <b>Settings → Observability</b>:</p>
<ul>
<li><b>OTel Tracing:</b> enabled/disabled with endpoint</li>
<li><b>Prometheus Metrics:</b> enabled/disabled with <code>/metrics</code> path</li>
</ul>
</div>`,
  models: `<div class="docs-content">
<h2>Models &amp; Providers</h2>
<p>The gateway includes an OpenAI-compatible LLM proxy. Agents point their OpenAI SDK at the gateway instead of the provider directly — the gateway holds real API keys, enforces rules, tracks cost, and detects PII before any prompt leaves your network.</p>

<h3>Endpoints</h3>
<table>
<tr><th>Path</th><th>Purpose</th></tr>
<tr><td><code>POST /v1/chat/completions</code></td><td>Governed LLM completions (streaming and non-streaming)</td></tr>
<tr><td><code>GET /v1/models</code></td><td>List available models (aliases + provider allowed_models)</td></tr>
</table>
<p>Agent tokens (<code>rp_xxx</code>) work on both <code>/mcp</code> and <code>/v1</code> endpoints — no separate credentials needed.</p>

<h3>Providers</h3>
<p>Supported provider types: <code>openai</code>, <code>anthropic</code>, <code>ollama</code>, <code>azure</code>, <code>google</code>, <code>bedrock</code>. Add via dashboard (Models → Providers → + Add Provider) or config YAML.</p>
<table>
<tr><th>Field</th><th>Type</th><th>Description</th></tr>
<tr><td><code>name</code></td><td>string</td><td>Unique identifier (e.g. <code>openai-prod</code>)</td></tr>
<tr><td><code>type</code></td><td>string</td><td>Provider type: <code>openai</code>, <code>anthropic</code>, <code>ollama</code>, <code>azure</code>, <code>google</code>, <code>bedrock</code></td></tr>
<tr><td><code>base_url</code></td><td>string</td><td>Override API base URL (optional; uses provider default if omitted)</td></tr>
<tr><td><code>priority</code></td><td>int</td><td>Selection priority — lower number = higher priority</td></tr>
<tr><td><code>is_default</code></td><td>bool</td><td>Default provider when no model matches a specific provider</td></tr>
<tr><td><code>enabled</code></td><td>bool</td><td>Enable/disable without deleting</td></tr>
<tr><td><code>timeout_ms</code></td><td>int</td><td>Per-request timeout in milliseconds (default: 60000)</td></tr>
<tr><td><code>max_retries</code></td><td>int</td><td>Retry attempts on transient errors (default: 2)</td></tr>
<tr><td><code>allowed_models</code></td><td>string[]</td><td>Restrict which models this provider serves (empty = all)</td></tr>
<tr><td><code>model_mappings</code></td><td>object</td><td>Map canonical model names to provider-specific deployment names (e.g. Azure deployment IDs). The gateway sends the mapped name to the provider but uses the canonical name for audit, cost, and rules.</td></tr>
<tr><td><code>request_overrides</code></td><td>object</td><td>Key-value pairs injected into every outbound request body. Provider values override client values. Use for <code>service_tier</code>, <code>reasoning_effort</code>, <code>temperature</code> caps, etc.</td></tr>
</table>
<pre><code>providers:
  - name: openai-prod
    type: openai
    api_key: "\${OPENAI_API_KEY}"
    priority: 1
    is_default: true
    allowed_models: [gpt-4.1, gpt-4.1-mini, gpt-4.1-nano]

  - name: azure-eastus
    type: azure
    api_key: "\${AZURE_API_KEY}"
    base_url: https://eastus.openai.azure.com
    priority: 5
    allowed_models: [gpt-4o, gpt-4o-mini]
    model_mappings:
      gpt-4o: my-gpt4o-eastus-deploy
      gpt-4o-mini: my-mini-eastus

  - name: openai-flex
    type: openai
    api_key: "\${OPENAI_API_KEY}"
    priority: 10
    request_overrides:
      service_tier: flex

  - name: local-ollama
    type: ollama
    base_url: http://localhost:11434
    priority: 10</code></pre>

<h3>Model Resolution</h3>
<p>When an agent sends a model name, the gateway resolves it to a provider using this order:</p>
<ol>
<li><b>Alias match</b> — exact match against configured aliases (with fallback chain)</li>
<li><b>Explicit prefix</b> — <code>provider-name/model</code> syntax targets a specific provider</li>
<li><b>AllowedModels scan</b> — checks all providers with explicit <code>allowed_models</code> containing the model (cross-type, sorted by selection strategy)</li>
<li><b>Inference fallback</b> — infers provider type from model name prefix (e.g. <code>gpt-*</code> → openai). Only for providers with empty <code>allowed_models</code>. Can be disabled in Routing settings.</li>
</ol>
<p>After resolution, <code>model_mappings</code> rewrites the model name for the provider API, and <code>request_overrides</code> are injected into the request body. The canonical model name is preserved for audit, cost tracking, and rules evaluation.</p>

<h3>Credential Pool</h3>
<p>Each provider supports multiple API keys — useful for rotating keys, distributing load, or separating production from fallback credentials.</p>
<ul>
<li><b>Weighted round-robin:</b> Keys are selected proportionally by weight (default: 1 each)</li>
<li><b>Rate-limit awareness:</b> Keys that receive a 429 response are marked unavailable for 60 seconds and skipped automatically</li>
<li><b>Per-key tracking:</b> Dashboard shows call count and last-used time per key</li>
</ul>
<p>Manage via dashboard (Provider → Config → API Keys section) or API:</p>
<pre><code># Add a key
POST /admin/v1/providers/credentials/openai-prod
{"label": "key-2", "apiKey": "sk-...", "weight": 2}

# List keys (values redacted)
GET /admin/v1/providers/credentials/openai-prod

# Remove a key
DELETE /admin/v1/providers/credentials/openai-prod/{credentialId}</code></pre>

<h3>Model Aliases</h3>
<p>Virtual model names that map to a provider + model. Agents use the alias name — the gateway resolves the real provider at call time. Supports fallback chains for resilience.</p>
<pre><code>model_aliases:
  - name: fast
    provider: openai-prod
    model: gpt-4.1-nano

  - name: smart
    provider: anthropic-prod
    model: claude-sonnet-4-5
    fallbacks:
      - provider: openai-prod
        model: gpt-4.1</code></pre>
<p>When the primary provider is unavailable (5xx, 429, circuit open), the gateway automatically tries each fallback in order. Streaming calls use the first available provider only — no mid-stream retries.</p>
<p>Aliases appear in <code>GET /v1/models</code> under <code>owned_by: "aliases"</code>. Manage via dashboard (Models → Aliases) or API:</p>
<pre><code>POST /admin/v1/models/aliases
{"name": "cheap", "provider": "local-ollama", "model": "qwen2.5:0.5b",
 "fallbacks": [{"provider": "openai-prod", "model": "gpt-4.1-nano"}]}</code></pre>

<h3>Model Discovery</h3>
<p>The gateway can probe a provider's API to fetch its available models:</p>
<pre><code>POST /admin/v1/providers/{name}/discover</code></pre>
<p>Returns the list of models the provider reports. Use the dashboard (Provider → Config → "Discover Models" button) to browse and save to <code>allowed_models</code> with checkboxes. Discovery behaviour by provider type:</p>
<table>
<tr><th>Provider</th><th>Method</th></tr>
<tr><td>OpenAI</td><td>Live: <code>GET /models</code></td></tr>
<tr><td>Ollama</td><td>Live: <code>GET /api/tags</code></td></tr>
<tr><td>Anthropic, Azure, Google, Bedrock</td><td>Static: built-in known model list</td></tr>
</table>

<h3>Pricing Table</h3>
<p>The gateway maintains a pricing table used for cost tracking. 40+ models are seeded on startup with approximate default prices. Prices are estimates — update them to match your actual contract rates.</p>
<ul>
<li><b>Fuzzy date-suffix matching:</b> <code>gpt-5.4-nano-2026-04-21</code> automatically matches the <code>gpt-5.4-nano</code> pricing row — no manual entry needed for dated snapshot models</li>
<li><b>Ollama models:</b> Priced at $0.00 (local, free)</li>
<li><b>Custom pricing:</b> Edit via dashboard (Models → Pricing) or <code>PUT /admin/v1/models/pricing</code></li>
<li><b>Pricing tab toggle:</b> Switch between "Allowed models" (models from your providers' allowed_models lists) and "All provider models" (full pricing table)</li>
</ul>
<pre><code># Update pricing for a model
PUT /admin/v1/models/pricing
{
  "model": "gpt-4.1",
  "inputPerMillion": 2.00,
  "outputPerMillion": 8.00,
  "cachedPerMillion": 0.50
}</code></pre>

<h3>Selection Strategy</h3>
<p>When multiple providers can serve a request, the gateway picks one based on the configured strategy:</p>
<table>
<tr><th>Strategy</th><th>Behaviour</th></tr>
<tr><td><code>priority</code> (default)</td><td>Lowest <code>priority</code> number wins. Ties broken by <code>is_default</code>.</td></tr>
<tr><td><code>cost</code></td><td>Lowest cost per million tokens wins. Falls back to priority on tie.</td></tr>
<tr><td><code>latency</code></td><td>Lowest EWMA latency wins (tracked per provider). Falls back to priority on tie.</td></tr>
</table>
<pre><code># Set strategy
PUT /admin/v1/models/config
{"key": "selection_strategy", "value": "cost"}</code></pre>

<h3>Provider Circuit Breakers</h3>
<p>Each provider has an independent circuit breaker, separate from MCP server circuit breakers. After 3 consecutive failures, the circuit opens and that provider is skipped during resolution (fallbacks are used instead). The circuit probes after 30 seconds.</p>
<p>Circuit state is visible in the dashboard (Provider → Operations tab) and in the <code>GET /admin/v1/providers</code> response (<code>circuit_states</code> field).</p>

<h3>Streaming</h3>
<p>Full SSE streaming is supported. The gateway proxies chunks to the agent as they arrive from the provider. The Anthropic adapter translates Anthropic SSE event format to the OpenAI chunk format in real time, so agents using the OpenAI SDK work transparently with Anthropic models.</p>
<p>Token counts for cost tracking are captured from the final chunk's <code>usage</code> field.</p>

<h3>PII Scanning</h3>
<p>All prompt messages are scanned by the content scanner before forwarding to the provider. Detected signals (email addresses, SSNs, credit cards, API keys, passwords) are logged in the audit trail as <code>model</code>-type entries. Scanning is observe-only — it does not block the call. Use model rules (see below) if you need to block requests on detected content.</p>
</div>`,

  budget: `<div class="docs-content">
<h2>Agent Budget</h2>
<p>Per-agent spend caps prevent runaway LLM costs. Budgets are enforced before the provider call — no charges occur for blocked or deferred requests.</p>

<h3>Budget Periods</h3>
<table>
<tr><th>Period</th><th>Resets</th><th>Config key</th></tr>
<tr><td>Daily</td><td>Midnight UTC</td><td><code>daily_usd</code></td></tr>
<tr><td>Monthly</td><td>1st of each calendar month UTC</td><td><code>monthly_usd</code></td></tr>
</table>

<h3>Enforcement Actions</h3>
<table>
<tr><th>Action</th><th>HTTP Status</th><th>Behaviour</th></tr>
<tr><td><code>defer</code></td><td>429</td><td>Soft cap. Agent receives a retry hint. Use when you want to slow down rather than hard-stop.</td></tr>
<tr><td><code>block</code></td><td>403</td><td>Hard cap. Request rejected. No retry.</td></tr>
</table>
<p>Both responses include an <code>X-Budget-Remaining</code> header with the remaining USD balance for the current period.</p>

<h3>Configuration</h3>
<p>Set via dashboard (Agents → select agent → Budget section) or API:</p>
<pre><code># Set budget on an agent
PUT /admin/v1/agents/{id}
{
  "budget": {
    "dailyUSD": 5.00,
    "monthlyUSD": 100.00,
    "action": "defer"
  }
}</code></pre>
<p>YAML seed example:</p>
<pre><code>agents:
  - id: pipeline-bot
    budget:
      daily_usd: 5.00
      monthly_usd: 100.00
      action: defer</code></pre>

<h3>Budget Status API</h3>
<pre><code>GET /admin/v1/models/budget/status?agent=pipeline-bot</code></pre>
<p>Returns current spend versus each cap with percentage consumed:</p>
<pre><code>{
  "agentId": "pipeline-bot",
  "daily": {
    "limitUSD": 5.00,
    "spentUSD": 3.42,
    "percentUsed": 68.4,
    "action": "defer"
  },
  "monthly": {
    "limitUSD": 100.00,
    "spentUSD": 47.80,
    "percentUsed": 47.8,
    "action": "defer"
  }
}</code></pre>

<h3>Dashboard</h3>
<p>The Budget section in agent detail shows colour-coded progress bars:</p>
<ul>
<li><b style="color:var(--green,#22c55e)">Green</b> — under 70% consumed</li>
<li><b style="color:var(--amber,#f59e0b)">Amber</b> — 70–90% consumed</li>
<li><b style="color:var(--red,#ef4444)">Red</b> — over 90% consumed</li>
</ul>
<p>Edit daily limit, monthly limit, and action in a compact inline form. "Remove Budget" clears all caps for the agent.</p>

<h3>Cost Calculation</h3>
<p>Spend is calculated from the <code>model_pricing</code> table: <code>(input_tokens × input_rate + output_tokens × output_rate) / 1,000,000</code>. Cached tokens use <code>cached_rate</code> when available.</p>
<p>Built-in prices are approximate defaults. Update them to match your contract rates via the Pricing tab or <code>PUT /admin/v1/models/pricing</code>.</p>
<p><b>Retroactive calculation:</b> Audit records stored with $0 cost (e.g., from before pricing was configured) are recalculated using the current pricing table when budget status is queried — historical spend is always accurate against the current price list.</p>

<h3>Spend Caching</h3>
<p>Budget checks use a 60-second spend cache to avoid a database query on every call. This means a burst of calls within the same 60-second window may briefly exceed the cap by the number of calls that land before the cache refreshes. If strict enforcement is required, consider setting the cap slightly below your true limit.</p>
</div>`,

  api: `<div class="docs-content">
<h2>API Reference</h2>
<p>All admin endpoints are on <code>http://localhost:8090/admin/v1/</code>. No authentication required by default. When <code>admin_key</code> is configured, all admin endpoints require <code>X-Recall-Key: &lt;admin_key&gt;</code>.</p>

<h3>Health</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/healthz</code></td><td>Liveness check</td></tr>
<tr><td>GET</td><td><code>/readyz</code></td><td>Readiness check (servers connected)</td></tr>
</table>

<h3>Status & Data</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/status</code></td><td>Server status, baseline status, alerts</td></tr>
<tr><td>GET</td><td><code>/admin/v1/baselines</code></td><td>Behavioral baselines per (agent, tool)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/insights</code></td><td>Compliance preview + governance insights</td></tr>
<tr><td>GET</td><td><code>/admin/v1/sequences</code></td><td>Detected tool call sequences</td></tr>
</table>

<h3>Servers</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>POST</td><td><code>/admin/v1/servers/add</code></td><td>Add upstream MCP server (name, transport, url/command, auth)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/servers/config/{name}</code></td><td>Get server config (secrets redacted)</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/servers/update/{name}</code></td><td>Update server config (merge semantics, reconnects)</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/servers/remove/{name}</code></td><td>Remove server and disconnect</td></tr>
</table>

<h3>Agents</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/agents</code></td><td>List all agents</td></tr>
<tr><td>POST</td><td><code>/admin/v1/agents</code></td><td>Create agent (with optional token)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/agents/{id}</code></td><td>Get single agent</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/agents/{id}</code></td><td>Update agent</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/agents/{id}</code></td><td>Delete agent</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/agents/{id}/servers</code></td><td>Update allowed servers</td></tr>
<tr><td>POST</td><td><code>/admin/v1/agents/{id}/rotate-token</code></td><td>Rotate Bearer token (new token shown once)</td></tr>
<tr><td>POST</td><td><code>/admin/v1/agents/{id}/reveal-token</code></td><td>Returns 410 Gone — tokens cannot be revealed (hashed at rest)</td></tr>
</table>

<h3>Rules</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/rules</code></td><td>List all rules</td></tr>
<tr><td>POST</td><td><code>/admin/v1/rules</code></td><td>Create rule</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/rules/{index}</code></td><td>Delete rule by index</td></tr>
</table>

<h3>Approvals</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/approvals</code></td><td>List pending + history</td></tr>
<tr><td>POST</td><td><code>/admin/v1/approvals/{id}/approve</code></td><td>Approve pending request</td></tr>
<tr><td>POST</td><td><code>/admin/v1/approvals/{id}/deny</code></td><td>Deny pending request</td></tr>
</table>

<h3>Tool Reviews</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/tools/reviews</code></td><td>List all tool review statuses</td></tr>
<tr><td>GET</td><td><code>/admin/v1/tools/{name}/review</code></td><td>Get review status for a tool</td></tr>
<tr><td>POST</td><td><code>/admin/v1/tools/{name}/review</code></td><td>Mark tool as reviewed (with optional note, acknowledged signals)</td></tr>
</table>

<h3>Recommendations</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/recommendations</code></td><td>Get recommendations</td></tr>
<tr><td>POST</td><td><code>/admin/v1/recommendations/{id}/apply</code></td><td>Apply recommendation</td></tr>
<tr><td>POST</td><td><code>/admin/v1/recommendations/{id}/dismiss</code></td><td>Dismiss recommendation</td></tr>
</table>

<h3>Runtime Config</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/config/runtime</code></td><td>Get current runtime settings</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/config/runtime</code></td><td>Hot-reload settings without restart. Fields: <code>approvalTtl</code> (e.g. "5m"), <code>allowedOrigins</code> (string array)</td></tr>
</table>

<h3>Platform</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>POST</td><td><code>/admin/v1/platform/connect</code></td><td>Connect to Recall Platform</td></tr>
<tr><td>GET</td><td><code>/admin/v1/platform/products</code></td><td>List platform products</td></tr>
<tr><td>POST</td><td><code>/admin/v1/platform/sync</code></td><td>Sync proxy data to platform</td></tr>
<tr><td>GET</td><td><code>/admin/v1/platform/summary</code></td><td>Platform dashboard data</td></tr>
</table>

<h3>Export</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/export/audit</code></td><td>Export audit log (JSON)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/export-config</code></td><td>Export current config as YAML</td></tr>
</table>

<h3>Webhook Config</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/admin/v1/config/webhook</code></td><td>Get current webhook URL</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/config/webhook</code></td><td>Set webhook URL</td></tr>
<tr><td>POST</td><td><code>/admin/v1/config/webhook-test</code></td><td>Test webhook delivery</td></tr>
</table>

<h3>Observability</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET</td><td><code>/metrics</code></td><td>Prometheus metrics (requires <code>metrics_enabled: true</code> in config)</td></tr>
<tr><td>GET</td><td><code>/dashboard/auth-status</code></td><td>Returns <code>{"authEnabled": true/false}</code></td></tr>
</table>

<h3>Security</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>POST</td><td><code>/admin/v1/revoke</code></td><td>Revoke a bearer token (SHA-256 hash)</td></tr>
<tr><td>POST</td><td><code>/token</code></td><td>RFC 8693 token exchange (delegation)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/audit/verify</code></td><td>Verify audit hash chain integrity</td></tr>
<tr><td>GET</td><td><code>/.well-known/oauth-protected-resource</code></td><td>Protected Resource Metadata</td></tr>
</table>

<h3>Approval (Signed URLs)</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>GET/POST</td><td><code>/approvals/{id}/{action}?sig=...</code></td><td>Signed approval URL (browser click or programmatic)</td></tr>
<tr><td>POST</td><td><code>/slack/callback</code></td><td>Slack interactive payload handler</td></tr>
</table>

<h3>Model Proxy</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>POST</td><td><code>/v1/chat/completions</code></td><td>OpenAI-compatible LLM completions (streaming + non-streaming). Auth required when any agent tokens exist.</td></tr>
<tr><td>GET</td><td><code>/v1/models</code></td><td>List available models. Always open (no auth required).</td></tr>
<tr><td>GET</td><td><code>/admin/v1/providers</code></td><td>List all providers (secrets redacted, circuit states included)</td></tr>
<tr><td>POST</td><td><code>/admin/v1/providers</code></td><td>Create provider</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/providers/{name}</code></td><td>Update provider (merge semantics — only supplied fields overwrite)</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/providers/{name}</code></td><td>Delete provider</td></tr>
<tr><td>POST</td><td><code>/admin/v1/providers/{name}/test</code></td><td>Send a test completion to verify provider connectivity</td></tr>
<tr><td>POST</td><td><code>/admin/v1/providers/{name}/discover</code></td><td>Probe provider API for available models</td></tr>
<tr><td>GET</td><td><code>/admin/v1/providers/credentials/{name}</code></td><td>List credentials for a provider (key values redacted)</td></tr>
<tr><td>POST</td><td><code>/admin/v1/providers/credentials/{name}</code></td><td>Add a credential (label, apiKey, weight)</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/providers/credentials/{name}/{id}</code></td><td>Remove a credential from the pool</td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/aliases</code></td><td>List all model aliases</td></tr>
<tr><td>POST</td><td><code>/admin/v1/models/aliases</code></td><td>Create model alias</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/models/aliases/{name}</code></td><td>Update model alias</td></tr>
<tr><td>DELETE</td><td><code>/admin/v1/models/aliases/{name}</code></td><td>Delete model alias</td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/pricing</code></td><td>Get pricing table (input/output/cached rates per 1M tokens)</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/models/pricing</code></td><td>Update pricing for one or more models</td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/usage</code></td><td>Per-call usage records. Query params: <code>agent</code>, <code>provider</code>, <code>from</code>, <code>limit</code></td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/usage/summary</code></td><td>Aggregated stats. Query params: <code>agent</code>, <code>provider</code></td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/usage/trend</code></td><td>Daily cost + token totals. Query param: <code>period</code> (e.g. <code>7d</code>)</td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/config</code></td><td>Get global model proxy settings (default_model, selection_strategy)</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/models/config</code></td><td>Set a global model proxy setting. Body: <code>{"key":"...","value":"..."}</code></td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/budget/status</code></td><td>Agent spend vs caps. Query param: <code>agent</code></td></tr>
<tr><td>GET</td><td><code>/admin/v1/models/routing</code></td><td>Agent → default model mapping table</td></tr>
<tr><td>PUT</td><td><code>/admin/v1/models/routing/bulk</code></td><td>Assign default model to multiple agents. Body: <code>{"agentIds":[],"model":"..."}</code> (empty <code>agentIds</code> = all)</td></tr>
</table>

<h3>MCP Endpoint</h3>
<table>
<tr><th>Method</th><th>Path</th><th>Description</th></tr>
<tr><td>POST</td><td><code>/mcp</code></td><td>MCP Streamable HTTP endpoint (agents connect here)</td></tr>
</table>
</div>`,
  'claude-code': `<div class="docs-content">
<h2>Claude Code Gateway</h2>
<p>Route all Claude Code LLM calls through the gateway for governance, cost tracking, PII scanning, and audit. The gateway acts as an Anthropic API proxy — Claude Code sends native <code>/v1/messages</code> requests, the gateway inspects and forwards them.</p>

<h3>Two Billing Modes</h3>
<table>
<tr><th>Mode</th><th>How</th><th>Billing</th><th>Budget enforcement</th></tr>
<tr><td><b>API key</b></td><td>Set <code>ANTHROPIC_AUTH_TOKEN</code> to gateway token</td><td>Per-token (gateway's API key)</td><td>Full — daily/monthly caps</td></tr>
<tr><td><b>Subscription passthrough</b></td><td>Sign in with claude.ai (no auth token)</td><td>Subscription plan</td><td>Audit-only (plan limits apply)</td></tr>
</table>
<p>Subscription passthrough requires MCP to be configured for full per-agent governance.</p>

<h3>Quick Setup (Subscription Passthrough)</h3>

<h4>Step 1: Get your gateway agent token</h4>
<p>Your admin provides this. If you're running your own gateway:</p>
<pre><code>curl -X POST http://GATEWAY:8090/admin/v1/agents \\
  -H "Content-Type: application/json" \\
  -d '{"id":"my-name","generateToken":true}' | jq -r .token</code></pre>

<h4>Step 2: Add the gateway as an MCP server</h4>
<pre><code>claude mcp add recall-gateway --transport http \\
  -H "X-Recall-Key: rp_YOUR_TOKEN" \\
  http://GATEWAY:8090/mcp</code></pre>

<h4>Step 3: Route LLM calls through the gateway</h4>
<p>Add to <code>~/.claude/settings.json</code>:</p>
<pre><code>{
  "env": {
    "ANTHROPIC_BASE_URL": "http://GATEWAY:8090",
    "CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY": "1"
  }
}</code></pre>

<h4>Step 4: Use Claude Code normally</h4>
<pre><code>claude
# MCP tools → governed by gateway rules
# LLM calls → subscription billing, gateway governance + audit
# /model → shows gateway models labeled "From gateway"</code></pre>

<h3>Quick Setup (API Key Mode)</h3>
<p>Same as above but set <code>ANTHROPIC_AUTH_TOKEN</code> instead of using subscription:</p>
<pre><code>{
  "env": {
    "ANTHROPIC_BASE_URL": "http://GATEWAY:8090",
    "ANTHROPIC_AUTH_TOKEN": "rp_YOUR_TOKEN",
    "CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY": "1"
  }
}</code></pre>
<p>In this mode, the gateway's Anthropic API key is used for billing. Budget enforcement fully active.</p>

<h3>What You Get</h3>
<ul>
<li>Every LLM call visible in the Activity feed</li>
<li>PII scanning on all prompts before they reach Anthropic</li>
<li>Model governance rules (block, rate-limit, require approval)</li>
<li>Per-agent cost tracking (even on subscription — estimated from usage)</li>
<li>Budget caps (API key mode) or audit-only tracking (subscription mode)</li>
<li>All MCP tool calls governed with same agent identity</li>
<li>Session correlation: LLM calls + tool calls linked by session ID</li>
</ul>

<h3>How Identity Works</h3>
<p>Claude Code sends <code>X-Claude-Code-Session-Id</code> on <b>all</b> requests — both MCP and LLM. The gateway maps sessions to agents:</p>
<ol>
<li>Claude Code starts → connects to gateway MCP with <code>rp_</code> token + session ID</li>
<li>Gateway maps: session → agent (identity established)</li>
<li>User types prompt → LLM call with same session ID</li>
<li>Gateway looks up session → knows the agent → applies governance</li>
</ol>

<h3>Enterprise: Multiple Developers</h3>
<p>Admin creates one agent per developer with specific budgets and model access:</p>
<pre><code>for DEV in alice bob carol; do
  curl -s -X POST http://gateway:8090/admin/v1/agents \\
    -H "Content-Type: application/json" \\
    -d "{\\"id\\":\\"dev-\${DEV}\\",\\"generateToken\\":true}" | jq -r .token
done</code></pre>
<p>Distribute tokens to developers. Each developer configures their Claude Code with their own token. The gateway tracks and governs each developer independently.</p>
</div>`,
  frameworks: `<div class="docs-content">
<h2>Framework Guide</h2>
<p>Connect any MCP-compatible agent to the proxy. The proxy exposes a standard MCP Streamable HTTP endpoint at <code>/mcp</code>.</p>

<h3>Claude Code / Claude Desktop</h3>
<pre><code># Add to claude_desktop_config.json
{
  "mcpServers": {
    "recall-mcp-gateway": {
      "url": "http://localhost:8090/mcp"
    }
  }
}</code></pre>

<h3>Cursor</h3>
<pre><code># Add to .cursor/mcp.json
{
  "mcpServers": {
    "recall-mcp-gateway": {
      "url": "http://localhost:8090/mcp"
    }
  }
}</code></pre>

<h3>LangChain (Python)</h3>
<pre><code>from langchain_mcp_adapters import MCPToolkit

toolkit = MCPToolkit(
    server_url="http://localhost:8090/mcp",
    headers={"X-Recall-Key": "rp_your_token"}
)
tools = toolkit.get_tools()</code></pre>

<h3>CrewAI</h3>
<pre><code>from crewai import Agent
from crewai_tools import MCPTool

mcp_tool = MCPTool(
    server_url="http://localhost:8090/mcp",
    headers={"X-Recall-Key": "rp_your_token"}
)

agent = Agent(
    role="Researcher",
    tools=[mcp_tool]
)</code></pre>

<h3>n8n</h3>
<pre><code>MCP Server Configuration:
  Server URL: http://recall-mcp-gateway:8090/mcp
  Transport: Streamable HTTP
  Authentication: Custom Header
  Header: X-Recall-Key
  Value: rp_your_token</code></pre>

<h3>ServiceNow</h3>
<pre><code>MCP Server Connection:
  URL: http://recall-mcp-gateway:8090/mcp
  Authentication Type: Custom Header
  Header: X-Recall-Key
  Value: rp_your_token</code></pre>

<h3>Model Proxy (OpenAI-compatible)</h3>
<p>Point any OpenAI SDK or LLM framework at the gateway's <code>/v1</code> endpoint. The same agent token works for both <code>/mcp</code> and <code>/v1</code> — no separate credentials needed.</p>
<p><b>Python (openai SDK):</b></p>
<pre><code>from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8090/v1",
    api_key="rp_your_token"   # gateway token, not provider key
)

response = client.chat.completions.create(
    model="fast",             # gateway alias or provider model name
    messages=[{"role": "user", "content": "Summarise this report."}]
)
print(response.choices[0].message.content)</code></pre>

<p><b>Node.js (openai SDK):</b></p>
<pre><code>import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "http://localhost:8090/v1",
  apiKey: "rp_your_token",
});

const response = await client.chat.completions.create({
  model: "smart",
  messages: [{ role: "user", content: "What's the status?" }],
});
console.log(response.choices[0].message.content);</code></pre>

<p><b>LangChain (Python):</b></p>
<pre><code>from langchain_openai import ChatOpenAI

llm = ChatOpenAI(
    base_url="http://localhost:8090/v1",
    api_key="rp_your_token",
    model="fast",
)
response = llm.invoke("Summarise the quarterly report.")</code></pre>

<p><b>curl:</b></p>
<pre><code>curl http://localhost:8090/v1/chat/completions \\
  -H "X-Recall-Key: rp_your_token" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "fast",
    "messages": [{"role": "user", "content": "Hello!"}],
    "stream": false
  }'</code></pre>

<p>Streaming works the same way — set <code>"stream": true</code> and consume the SSE response as normal.</p>

<h3>Custom (Any Language)</h3>
<p>Any MCP client that supports Streamable HTTP transport works. Send requests to <code>POST /mcp</code>.</p>

<p><b>Modern clients (MCP 2026-07-28, stateless):</b></p>
<pre><code>POST /mcp HTTP/1.1
Content-Type: application/json
X-Recall-Key: rp_your_token
Mcp-Protocol-Version: 2026-07-28
Mcp-Method: tools/call
Mcp-Name: read_file

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "read_file",
    "arguments": {"path": "/data/report.txt"},
    "_meta": {
      "clientInfo": {"name": "my-agent", "version": "1.0"}
    }
  }
}</code></pre>
<p>No session, no <code>initialize</code> handshake. Each request is self-contained.</p>

<p><b>Legacy clients (pre-2026, session-based):</b></p>
<pre><code>POST /mcp HTTP/1.1
Content-Type: application/json
X-Recall-Key: rp_your_token

{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "initialize",
  "params": {
    "protocolVersion": "2024-11-05",
    "clientInfo": {"name": "my-agent", "version": "1.0"},
    "capabilities": {}
  }
}</code></pre>
<p>The response includes <code>Mcp-Session-Id</code> header — include it in all subsequent requests. The gateway supports both modes transparently.</p>
</div>`,
};
