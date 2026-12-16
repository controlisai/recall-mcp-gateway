import { useState, useCallback, useEffect } from 'react'
import { useGatewayStore } from '@/stores/gateway-store'
import { reconnectSSE } from '@/hooks/use-sse'
import { ClipboardList, Clock, EyeOff, TriangleAlert, Info, FolderOpen, Github, Database, Brain, Search, MessageSquare, Globe, FlaskConical, HardDrive, Server as ServerIcon, ChevronDown, Plus, Wrench, Shield } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { PageHeader } from '@/components/ui/page-header'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import type { Server, ToolProfile, ToolAnnotation, ConnectionEvent } from '@/lib/types'
import {
  addServer,
  removeServer,
  fetchServerConfig,
  updateServer,
  fetchBaselines,
  fetchAgentConfigs,
  fetchRulesConfig,
  createRule,
  deleteRule,
  type ServerConfig,
  type AgentConfig,
  type RuleEntry,
  type BaselineEntry,
} from '@/lib/api'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

function statusColor(status: string): string {
  if (status === 'connected') return 'var(--green)'
  if (status === 'idle-closed') return 'var(--muted)'
  if (status === 'reconnecting') return 'var(--amber)'
  return 'var(--red)'
}

function statusLabel(status: string): string {
  if (status === 'idle-closed') return 'standby'
  return status
}

function displayToolName(toolName: string, serverName: string): string {
  const prefix = serverName + '__'
  return toolName.startsWith(prefix) ? toolName.slice(prefix.length) : toolName
}

function statusTooltip(status: string): string {
  if (status === 'idle-closed') return 'Connection closed after 5min idle. Reconnects automatically on next tool call.'
  if (status === 'reconnecting') return 'Reconnecting to server...'
  return ''
}

function riskColor(risk: string): string {
  switch (risk?.toUpperCase()) {
    case 'CRITICAL': return 'var(--red)'
    case 'HIGH': return 'var(--amber)'
    case 'MEDIUM': return 'var(--accent)'
    default: return 'var(--muted)'
  }
}

const classLabels: Record<string, string> = {
  READ_ONLY: 'READ', WRITE: 'WRITE', DESTRUCTIVE: 'DELETE',
  EXTERNAL_COMM: 'EXTERNAL', CODE_EXECUTION: 'EXEC', DATA_TRANSFER: 'TRANSFER',
}

function classificationColor(cls: string): string {
  switch (cls) {
    case 'DESTRUCTIVE': case 'CODE_EXECUTION': return 'var(--red)'
    case 'WRITE': case 'DATA_TRANSFER': return 'var(--amber)'
    case 'EXTERNAL_COMM': return 'var(--purple)'
    default: return 'var(--muted)'
  }
}

function toolIsGoverned(
  toolName: string, toolServer: string,
  agents: AgentConfig[], rules: RuleEntry[],
): boolean {
  const pseudoSet = new Set(['system', 'unauthorized', 'anonymous'])
  const relevant = agents.filter(a => {
    if (pseudoSet.has(a.id)) return false
    if ((!a.allowedServers || a.allowedServers.length === 0) && !a.serverAccessRestricted) return true
    if (a.serverAccessRestricted && (!a.allowedServers || a.allowedServers.length === 0)) return false
    return (a.allowedServers || []).includes(toolServer)
  })
  if (relevant.length === 0) return true
  return relevant.every(a => {
    if ((a.blockedTools || []).includes(toolName) || (a.acknowledgedTools || []).includes(toolName)) return true
    return rules.some(r => {
      if (r.tool === '*') return false
      let matches = r.tool === toolName
      if (!matches && r.tool?.includes('*')) {
        try { matches = new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(toolName) } catch { /* ignore */ }
      }
      if (!matches) return false
      const ra = r.agents || []
      return ra.length === 0 || ra.includes(a.id)
    })
  })
}

interface AddServerFormState {
  name: string
  transport: 'http' | 'sse' | 'stdio'
  url: string
  command: string
  args: string
  envVars: string
  authType: string
  authToken: string
  authUser: string
  authPass: string
  authHeaders: string
  oauthTokenUrl: string
  oauthClientId: string
  oauthClientSecret: string
  oauthScopes: string
  serverType: string
  mtlsCert: string
  mtlsKey: string
  mtlsCa: string
  mcpHeaderMode: string
}

interface ServerTemplate {
  name: string
  transport: 'stdio' | 'http' | 'sse'
  command: string
  args: string
  url: string
  envHint: string
  description: string
  icon: React.ReactNode
}

const ICON_PROPS = { size: 18, strokeWidth: 1.5 } as const

const SERVER_TEMPLATES: ServerTemplate[] = [
  { name: 'filesystem', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-filesystem /tmp', url: '', envHint: '', description: 'Read/write local files', icon: <FolderOpen {...ICON_PROPS} /> },
  { name: 'github-npm', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-github', url: '', envHint: 'GITHUB_TOKEN=ghp_...', description: 'Repos, issues, PRs (npm)', icon: <Github {...ICON_PROPS} /> },
  { name: 'sqlite', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-sqlite /path/to/db.sqlite', url: '', envHint: '', description: 'Query SQLite databases', icon: <Database {...ICON_PROPS} /> },
  { name: 'memory', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-memory', url: '', envHint: '', description: 'Persistent key-value store', icon: <Brain {...ICON_PROPS} /> },
  { name: 'brave-search', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-brave-search', url: '', envHint: 'BRAVE_API_KEY=...', description: 'Web search via Brave', icon: <Search {...ICON_PROPS} /> },
  { name: 'postgres', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-postgres postgresql://user:pass@localhost/db', url: '', envHint: '', description: 'Query PostgreSQL', icon: <HardDrive {...ICON_PROPS} /> },
  { name: 'slack', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-slack', url: '', envHint: 'SLACK_BOT_TOKEN=xoxb-...', description: 'Channels and messages', icon: <MessageSquare {...ICON_PROPS} /> },
  { name: 'puppeteer', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-puppeteer', url: '', envHint: '', description: 'Browser automation', icon: <Globe {...ICON_PROPS} /> },
  { name: 'everything', transport: 'stdio', command: 'npx', args: '-y @modelcontextprotocol/server-everything', url: '', envHint: '', description: 'Test server (all features)', icon: <FlaskConical {...ICON_PROPS} /> },
]

const emptyForm: AddServerFormState = {
  name: '', transport: 'http', url: '', command: '', args: '', envVars: '',
  serverType: '', mtlsCert: '', mtlsKey: '', mtlsCa: '', mcpHeaderMode: '',
  authType: 'none', authToken: '', authUser: '', authPass: '', authHeaders: '',
  oauthTokenUrl: '', oauthClientId: '', oauthClientSecret: '', oauthScopes: '',
}

/* ───────── Native select styled to match shadcn Input ───────── */
function StyledSelect({ value, onChange, disabled, children, className }: {
  value: string
  onChange: (v: string) => void
  disabled?: boolean
  children: React.ReactNode
  className?: string
}) {
  return (
    <select
      value={value}
      disabled={disabled}
      onChange={e => onChange(e.target.value)}
      className={cn(
        "flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-sm transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50",
        className
      )}
    >
      {children}
    </select>
  )
}

export function ServersList() {
  const servers = useGatewayStore(s => s.servers)
  const tools = useGatewayStore(s => s.tools)
  const toolAnnotations = useGatewayStore(s => s.toolAnnotations)
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [showForm, setShowForm] = useState(false)
  const [editingServer, setEditingServer] = useState<string | null>(null)
  const [form, setForm] = useState<AddServerFormState>(emptyForm)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [baselines, setBaselines] = useState<BaselineEntry[]>([])
  const [agents, setAgents] = useState<AgentConfig[]>([])
  const [rules, setRules] = useState<RuleEntry[]>([])
  const [confirmRemove, setConfirmRemove] = useState<{ name: string; ruleCount: number } | null>(null)
  const [deleteOrphanedRules, setDeleteOrphanedRules] = useState(true)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  useEffect(() => {
    fetchBaselines().then(d => setBaselines(d.baselines || [])).catch(() => {})
    fetchAgentConfigs().then(d => setAgents(d.agents || [])).catch(() => {})
    fetchRulesConfig().then(d => setRules(d.rules || [])).catch(() => {})
  }, [])

  const toggleExpand = useCallback((name: string) => {
    setExpanded(prev => {
      const next = new Set(prev)
      if (next.has(name)) next.delete(name)
      else next.add(name)
      return next
    })
  }, [])

  const toolsByServer = (serverName: string): ToolProfile[] =>
    tools.filter(t => t.server === serverName)

  const toolsByRisk = (serverTools: ToolProfile[]) => {
    const groups: Record<string, ToolProfile[]> = {}
    for (const t of serverTools) {
      const risk = t.riskLevel || 'LOW'
      if (!groups[risk]) groups[risk] = []
      groups[risk].push(t)
    }
    return groups
  }

  const serverBaselines = (serverName: string) => {
    return baselines.filter(b => {
      return tools.some(t => t.name === b.tool && t.server === serverName)
    })
  }

  const resetForm = () => { setForm(emptyForm); setShowForm(false); setEditingServer(null); setError(null) }

  const handleEdit = async (name: string) => {
    try {
      setLoading(true)
      const cfg = await fetchServerConfig(name)
      setForm({
        name: cfg.name,
        transport: (cfg.transport as 'http' | 'sse' | 'stdio') || 'http',
        url: cfg.url || '',
        command: cfg.command || '',
        args: cfg.args?.join(' ') || '',
        envVars: cfg.env ? Object.entries(cfg.env).map(([k, v]) => `${k}=${v}`).join('\n') : '',
        authType: cfg.auth?.type || 'none',
        authToken: cfg.auth?.token || '',
        authUser: cfg.auth?.username || '',
        authPass: cfg.auth?.password || '',
        authHeaders: cfg.auth?.headers ? Object.entries(cfg.auth.headers).map(([k, v]) => `${k}: ${v}`).join('\n') : '',
        oauthTokenUrl: cfg.auth?.tokenUrl || '',
        oauthClientId: cfg.auth?.clientId || '',
        oauthClientSecret: cfg.auth?.clientSecret || '',
        oauthScopes: cfg.auth?.scopes?.join(', ') || '',
        serverType: cfg.serverType || '',
        mcpHeaderMode: cfg.mcpHeaderMode || '',
        mtlsCert: cfg.auth?.clientCert || '',
        mtlsKey: cfg.auth?.clientKey || '',
        mtlsCa: cfg.auth?.caCert || '',
      })
      setEditingServer(name)
      setShowForm(true)
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  const handleRemove = (name: string) => {
    const ruleCount = rules.filter(r => r.server === name).length
    setConfirmRemove({ name, ruleCount })
  }

  const doRemove = async () => {
    if (!confirmRemove) return
    try {
      if (deleteOrphanedRules && confirmRemove.ruleCount > 0) {
        const orphanedIndices = rules
          .map((r, i) => r.server === confirmRemove.name ? i : -1)
          .filter(i => i >= 0)
          .reverse()
        for (const idx of orphanedIndices) {
          try { await deleteRule(idx) } catch { /* ignore */ }
        }
      }
      await removeServer(confirmRemove.name)
      setTimeout(() => reconnectSSE(), 500)
      fetchRulesConfig().then(d => setRules(d.rules || [])).catch(() => {})
    } catch (e) {
      setError(String(e))
    }
    setConfirmRemove(null)
  }

  const buildConfig = (): ServerConfig => {
    const cfg: ServerConfig & { server_type?: string } = { name: form.name }
    if (form.serverType) cfg.server_type = form.serverType
    if (form.transport === 'http' || form.transport === 'sse') {
      cfg.transport = form.transport
      cfg.url = form.url
    } else {
      cfg.transport = 'stdio'
      cfg.command = form.command
      if (form.args.trim()) cfg.args = form.args.trim().split(/\s+/).filter(Boolean)
      if (form.envVars.trim()) {
        cfg.env = {}
        for (const line of form.envVars.split('\n')) {
          const eq = line.indexOf('=')
          if (eq > 0) cfg.env[line.slice(0, eq)] = line.slice(eq + 1)
        }
      }
    }
    if (form.mcpHeaderMode) cfg.mcpHeaderMode = form.mcpHeaderMode
    if (form.authType !== 'none') {
      cfg.auth = { type: form.authType }
      if (form.authType === 'bearer') cfg.auth.token = form.authToken
      if (form.authType === 'basic') { cfg.auth.username = form.authUser; cfg.auth.password = form.authPass }
      if (form.authType === 'headers' && form.authHeaders.trim()) {
        cfg.auth.headers = {}
        for (const line of form.authHeaders.split('\n')) {
          const colon = line.indexOf(':')
          if (colon > 0) cfg.auth.headers[line.slice(0, colon).trim()] = line.slice(colon + 1).trim()
        }
      }
      if (form.authType === 'oauth_client_credentials') {
        cfg.auth.tokenUrl = form.oauthTokenUrl
        cfg.auth.clientId = form.oauthClientId
        cfg.auth.clientSecret = form.oauthClientSecret
        if (form.oauthScopes.trim()) cfg.auth.scopes = form.oauthScopes.split(',').map(s => s.trim())
      }
      if (form.authType === 'mtls') {
        cfg.auth.clientCert = form.mtlsCert
        cfg.auth.clientKey = form.mtlsKey
        if (form.mtlsCa.trim()) cfg.auth.caCert = form.mtlsCa
      }
    }
    return cfg
  }

  const handleSubmit = async () => {
    try {
      setLoading(true)
      setError(null)
      const cfg = buildConfig()
      if (editingServer) {
        await updateServer(editingServer, cfg)
      } else {
        await addServer(cfg)
      }
      resetForm()
      setTimeout(() => reconnectSSE(), 500)
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  // Aggregate stats
  const totalTools = tools.length
  const connectedCount = servers.filter(s => s.status === 'connected').length
  const highRiskCount = tools.filter(t => t.riskLevel === 'HIGH' || t.riskLevel === 'CRITICAL').length
  const governedCount = tools.filter(t => {
    const isHigh = t.riskLevel === 'HIGH' || t.riskLevel === 'CRITICAL'
    return isHigh && toolIsGoverned(t.name, t.server, agents, rules)
  }).length

  return (
    <div className="flex flex-col">
      <div className="p-6 space-y-5">
        <PageHeader
          title="Servers & Tools"
          icon={<ServerIcon className="w-5 h-5 text-primary" />}
          description="Upstream MCP servers and their discovered tools. Add servers, review risk profiles, and govern tool access."
        >
          <Button onClick={() => { resetForm(); setShowForm(true) }}>
            <Plus className="w-4 h-4 mr-1.5" /> Add Server
          </Button>
        </PageHeader>
        {/* ── Add/Edit form ───────────────────────────────── */}
        {showForm && (
          <div className="rounded-lg border border-border bg-card">
            {/* Quick Add templates — only show for new servers */}
            {!editingServer && (
              <>
                <div className="px-4 pt-4 pb-2">
                  <div className="flex items-center gap-1.5 text-xs font-semibold text-muted-foreground">
                    <Wrench className="w-3.5 h-3.5" /> Quick Add
                  </div>
                </div>
                <div className="px-4 pb-4">
                  <div className="grid grid-cols-5 gap-3">
                    {SERVER_TEMPLATES.map(t => (
                      <button key={t.name} type="button"
                        onClick={() => setForm({
                          ...emptyForm,
                          name: t.name,
                          transport: t.transport,
                          command: t.command,
                          args: t.args,
                          url: t.url,
                          envVars: t.envHint,
                        })}
                        className="flex flex-col items-center gap-2 py-4 px-3 rounded-lg border border-border bg-background text-center transition-all hover:border-primary/40 hover:shadow-sm cursor-pointer"
                      >
                        <span className="text-muted-foreground">{t.icon}</span>
                        <span className="text-[13px] font-semibold text-foreground">{t.name}</span>
                        <span className="text-[10px] text-muted-foreground leading-tight">{t.description}</span>
                      </button>
                    ))}
                  </div>
                </div>
                <div className="border-t border-border" />
              </>
            )}

            {/* Connection section */}
            <div className="px-4 pt-4 pb-2">
              <div className="text-xs font-semibold text-muted-foreground">Connection</div>
            </div>
            <div className="px-4 pb-4 space-y-4">
              <div className="grid grid-cols-3 gap-4">
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Server Name</Label>
                  <Input
                    value={form.name} readOnly={!!editingServer}
                    className={cn("font-mono text-xs h-9", editingServer && "opacity-50")}
                    onChange={e => setForm(f => ({ ...f, name: e.target.value }))}
                    placeholder="e.g., github-mcp"
                  />
                </div>
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Transport</Label>
                  <StyledSelect value={form.transport} disabled={!!editingServer}
                    onChange={v => setForm(f => ({ ...f, transport: v as 'http' | 'sse' | 'stdio' }))}>
                    <option value="http">http (URL)</option>
                    <option value="sse">sse (legacy URL)</option>
                    <option value="stdio">stdio (command)</option>
                  </StyledSelect>
                  <p className="text-[10px] text-muted-foreground leading-snug mt-1">
                    {form.transport === 'stdio' ? 'Gateway spawns and manages the process'
                      : form.transport === 'sse' ? 'Legacy SSE transport (e.g. GitHub MCP)'
                      : 'Streamable HTTP, auto-fallback to SSE'}
                  </p>
                </div>
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Server Type</Label>
                  <StyledSelect value={form.serverType}
                    onChange={v => setForm(f => ({ ...f, serverType: v }))}>
                    <option value="">Auto-detect</option>
                    <option value="filesystem">Filesystem</option>
                    <option value="github">GitHub</option>
                    <option value="database">Database</option>
                    <option value="slack">Slack</option>
                    <option value="web-search">Web Search</option>
                    <option value="generic">Generic</option>
                  </StyledSelect>
                </div>
              </div>

              {form.transport !== 'stdio' ? (
                <div className="space-y-2">
                  <Label className="text-xs font-medium">URL</Label>
                  <Input value={form.url} placeholder="https://mcp.example.com/sse"
                    autoComplete="off" className="font-mono text-xs h-9"
                    onChange={e => setForm(f => ({ ...f, url: e.target.value }))}
                  />
                </div>
              ) : (
                <>
                  <div className="grid grid-cols-2 gap-4">
                    <div className="space-y-2">
                      <Label className="text-xs font-medium">Command</Label>
                      <Input value={form.command} placeholder="e.g., npx"
                        className="font-mono text-xs h-9"
                        onChange={e => setForm(f => ({ ...f, command: e.target.value }))}
                      />
                    </div>
                    <div className="space-y-2">
                      <Label className="text-xs font-medium">Args</Label>
                      <Input value={form.args} placeholder="e.g., -y @modelcontextprotocol/server-github"
                        className="font-mono text-xs h-9"
                        onChange={e => setForm(f => ({ ...f, args: e.target.value }))}
                      />
                    </div>
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Env Vars <span className="font-normal text-muted-foreground">(optional, KEY=VALUE per line)</span></Label>
                    <Input value={form.envVars} className="font-mono text-xs h-9"
                      placeholder="KEY=value (one per line)"
                      onChange={e => setForm(f => ({ ...f, envVars: e.target.value }))}
                    />
                  </div>
                </>
              )}
            </div>

            <div className="border-t border-border" />

            {/* Authentication section */}
            <div className="px-4 pt-4 pb-2">
              <div className="text-xs font-semibold text-muted-foreground">Authentication</div>
            </div>
            <div className="px-4 pb-4 space-y-4">
              <div className="max-w-xs space-y-2">
                <Label className="text-xs font-medium">Auth Type</Label>
                <StyledSelect value={form.authType}
                  onChange={v => setForm(f => ({ ...f, authType: v }))}>
                  <option value="none">None</option>
                  <option value="bearer">Bearer Token</option>
                  <option value="basic">Basic Auth</option>
                  <option value="headers">Custom Headers</option>
                  <option value="oauth_client_credentials">OAuth Client Credentials</option>
                  <option value="mtls">mTLS (Client Certificate)</option>
                </StyledSelect>
              </div>

              {form.authType === 'bearer' && (
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Token</Label>
                  <Input type="password" value={form.authToken} placeholder="${API_TOKEN}"
                    autoComplete="new-password" data-1p-ignore className="font-mono text-xs h-9"
                    onChange={e => setForm(f => ({ ...f, authToken: e.target.value }))}
                  />
                </div>
              )}
              {form.authType === 'basic' && (
                <div className="grid grid-cols-2 gap-4">
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Username</Label>
                    <Input value={form.authUser} autoComplete="off" data-1p-ignore className="h-9"
                      onChange={e => setForm(f => ({ ...f, authUser: e.target.value }))} />
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Password</Label>
                    <Input type="password" value={form.authPass} className="h-9"
                      autoComplete="new-password" data-1p-ignore
                      onChange={e => setForm(f => ({ ...f, authPass: e.target.value }))} />
                  </div>
                </div>
              )}
              {form.authType === 'oauth_client_credentials' && (
                <div className="grid grid-cols-2 gap-4">
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Token URL</Label>
                    <Input value={form.oauthTokenUrl} autoComplete="off" className="h-9"
                      onChange={e => setForm(f => ({ ...f, oauthTokenUrl: e.target.value }))} />
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Client ID</Label>
                    <Input value={form.oauthClientId} autoComplete="off" data-1p-ignore className="h-9"
                      onChange={e => setForm(f => ({ ...f, oauthClientId: e.target.value }))} />
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Client Secret</Label>
                    <Input type="password" value={form.oauthClientSecret} className="h-9"
                      autoComplete="new-password" data-1p-ignore
                      onChange={e => setForm(f => ({ ...f, oauthClientSecret: e.target.value }))} />
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">Scopes</Label>
                    <Input value={form.oauthScopes} placeholder="read, write" className="h-9"
                      onChange={e => setForm(f => ({ ...f, oauthScopes: e.target.value }))} />
                  </div>
                </div>
              )}
              {form.authType === 'headers' && (
                <div className="space-y-2">
                  <Label className="text-xs font-medium">Headers (one per line, Key: Value)</Label>
                  <textarea
                    className="flex w-full rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-sm transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring font-mono min-h-[80px] resize-y"
                    value={form.authHeaders}
                    onChange={e => setForm(f => ({ ...f, authHeaders: e.target.value }))}
                    placeholder="X-API-Key: my-key"
                  />
                </div>
              )}
              {form.authType === 'mtls' && (
                <>
                  <div className="grid grid-cols-2 gap-4">
                    <div className="space-y-2">
                      <Label className="text-xs font-medium">Client Cert Path</Label>
                      <Input value={form.mtlsCert} placeholder="/etc/certs/client.pem"
                        className="font-mono text-xs h-9"
                        onChange={e => setForm(f => ({ ...f, mtlsCert: e.target.value }))} />
                    </div>
                    <div className="space-y-2">
                      <Label className="text-xs font-medium">Client Key Path</Label>
                      <Input value={form.mtlsKey} placeholder="/etc/certs/client-key.pem"
                        className="font-mono text-xs h-9"
                        onChange={e => setForm(f => ({ ...f, mtlsKey: e.target.value }))} />
                    </div>
                  </div>
                  <div className="space-y-2">
                    <Label className="text-xs font-medium">CA Cert Path <span className="font-normal text-muted-foreground">(optional, for self-signed servers)</span></Label>
                    <Input value={form.mtlsCa} placeholder="/etc/certs/ca.pem"
                      className="font-mono text-xs h-9"
                      onChange={e => setForm(f => ({ ...f, mtlsCa: e.target.value }))} />
                  </div>
                </>
              )}
            </div>

            {/* Footer */}
            <div className="border-t border-border px-4 py-3.5 flex items-center gap-3">
              {error && (
                <p className="text-xs text-destructive mr-auto">{error}</p>
              )}
              <div className="flex gap-3 ml-auto">
                <Button variant="outline" size="sm" onClick={resetForm}>Cancel</Button>
                <Button size="sm" onClick={handleSubmit} disabled={loading}>
                  {editingServer ? 'Save & Reconnect' : 'Connect & Save'}
                </Button>
              </div>
            </div>
          </div>
        )}

        {/* ── Empty state ─────────────────────────────────── */}
        {servers.length === 0 && !showForm && (
          <div className="gw-card py-16 text-center">
            <div className="inline-flex p-4 rounded-2xl bg-muted/60 mb-4">
              <ServerIcon className="h-8 w-8 text-muted-foreground" />
            </div>
            <h3 className="font-semibold text-lg mb-1">No MCP servers connected</h3>
            <p className="text-sm text-muted-foreground mb-6 max-w-sm mx-auto">
              Connect an upstream MCP server to start discovering and governing AI tools.
            </p>
            <Button onClick={() => setShowForm(true)}>
              <Plus className="w-4 h-4 mr-1.5" /> Add Server
            </Button>
          </div>
        )}

        {/* ── Stats toolbar ───────────────────────────────── */}
        {servers.length > 0 && (
          <div className="rounded-lg border border-border bg-card px-5 py-3.5">
            <div className="flex items-center gap-5 text-sm">
              <div className="flex items-center gap-1.5">
                <ServerIcon className="w-4 h-4 text-muted-foreground" />
                <span className="font-bold text-lg">{servers.length}</span>
                <span className="text-muted-foreground">servers</span>
              </div>
              <div className="h-5 w-px bg-border" />
              <div className="flex items-center gap-1.5">
                <span className="font-semibold text-success">{connectedCount}</span>
                <span className="text-muted-foreground">connected</span>
              </div>
              <div className="h-5 w-px bg-border" />
              <div className="flex items-center gap-1.5">
                <Wrench className="w-3.5 h-3.5 text-muted-foreground" />
                <span className="font-semibold">{totalTools}</span>
                <span className="text-muted-foreground">tools</span>
              </div>
              {highRiskCount > 0 && (
                <>
                  <div className="h-5 w-px bg-border" />
                  <div className="flex items-center gap-1.5">
                    <Shield className="w-3.5 h-3.5 text-muted-foreground" />
                    <span className="font-semibold">{governedCount}/{highRiskCount}</span>
                    <span className="text-muted-foreground">high-risk governed</span>
                  </div>
                </>
              )}
            </div>
          </div>
        )}

        {/* ── Server list ─────────────────────────────────── */}
        {servers.length > 0 && (
          <div className="rounded-lg border border-border bg-card">
            {/* Table header */}
            <div className="grid grid-cols-[1fr_auto] gap-3 px-5 py-3 text-[10px] font-medium text-muted-foreground/60 uppercase tracking-wider">
              <span>Server</span>
              <span>Tools</span>
            </div>

            {/* Server rows */}
            <div>
              {servers.map((server, i) => (
                <ServerRow
                  key={server.name}
                  server={server}
                  tools={toolsByServer(server.name)}
                  toolsByRisk={toolsByRisk(toolsByServer(server.name))}
                  annotations={toolAnnotations}
                  baselines={serverBaselines(server.name)}
                  agents={agents}
                  rules={rules}
                  isExpanded={expanded.has(server.name)}
                  isFirst={i === 0}
                  onToggle={() => toggleExpand(server.name)}
                  onEdit={() => handleEdit(server.name)}
                  onRemove={() => handleRemove(server.name)}
                  onBlockAll={() => {
                    showConfirm({
                      title: 'Block all tools',
                      message: `Block all tools on "${server.name}"? This will create a block rule for each tool.`,
                      confirmLabel: 'Block all',
                      variant: 'danger',
                      onConfirm: async () => {
                        const serverTools = toolsByServer(server.name)
                        for (const t of serverTools) {
                          try { await createRule({ tool: t.name, action: 'block', server: server.name } as Parameters<typeof createRule>[0]) } catch { /* ignore */ }
                        }
                      },
                    })
                  }}
                />
              ))}
            </div>
          </div>
        )}
      </div>

      {confirmModal}

      {/* Confirm remove modal */}
      {confirmRemove && (
        <div className="fixed inset-0 z-50 flex items-center justify-center"
          style={{ background: 'rgba(0,0,0,0.5)' }}
          onClick={() => setConfirmRemove(null)}>
          <div className="gw-card max-w-[420px] w-[90%] p-6"
            onClick={e => e.stopPropagation()}>
            <h3 className="text-base font-semibold mb-3">Remove server</h3>
            <p className="text-sm text-muted-foreground mb-4">
              Remove <strong className="text-foreground">{confirmRemove.name}</strong>? This will disconnect and remove all its tools.
            </p>
            {confirmRemove.ruleCount > 0 && (
              <div className="text-xs rounded-md px-3 py-2.5 mb-4 border border-warning/20 bg-warning/5 text-warning">
                {confirmRemove.ruleCount} rule{confirmRemove.ruleCount !== 1 ? 's' : ''} reference this server.
                <label className="flex items-center gap-1.5 mt-2 cursor-pointer text-xs text-foreground">
                  <input type="checkbox" checked={deleteOrphanedRules} onChange={e => setDeleteOrphanedRules(e.target.checked)} />
                  Also delete orphaned rules
                </label>
              </div>
            )}
            <div className="flex justify-end gap-3 pt-1">
              <Button variant="outline" size="sm" onClick={() => setConfirmRemove(null)}>Cancel</Button>
              <Button variant="destructive" size="sm" onClick={doRemove}>Remove</Button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Server Row
   ═══════════════════════════════════════════════════════════════ */

function eventDot(evt: ConnectionEvent): { symbol: string; color: string } {
  switch (evt.type) {
    case 'connected': case 'reconnected': return { symbol: '●', color: 'var(--green)' }
    case 'disconnected': case 'auth_failed': return { symbol: '○', color: 'var(--red)' }
    case 'reconnecting': return { symbol: '◌', color: 'var(--amber)' }
    case 'circuit_opened': return { symbol: '◉', color: 'var(--red)' }
    case 'circuit_closed': return { symbol: '●', color: 'var(--green)' }
    case 'idle_closed': return { symbol: '·', color: 'var(--muted)' }
    default: return { symbol: '·', color: 'var(--muted)' }
  }
}

function timeAgo(ts: string): string {
  const diff = Date.now() - new Date(ts).getTime()
  const secs = Math.floor(diff / 1000)
  if (secs < 60) return `${secs}s ago`
  const mins = Math.floor(secs / 60)
  if (mins < 60) return `${mins}m ago`
  const hrs = Math.floor(mins / 60)
  if (hrs < 24) return `${hrs}h ago`
  return `${Math.floor(hrs / 24)}d ago`
}

function ServerRow({ server, tools, toolsByRisk, annotations, baselines, agents, rules, isExpanded, isFirst, onToggle, onEdit, onRemove, onBlockAll }: {
  server: Server
  tools: ToolProfile[]
  toolsByRisk: Record<string, ToolProfile[]>
  annotations: Record<string, ToolAnnotation>
  baselines: BaselineEntry[]
  agents: AgentConfig[]
  rules: RuleEntry[]
  isExpanded: boolean
  isFirst: boolean
  onToggle: () => void
  onEdit: () => void
  onRemove: () => void
  onBlockAll: () => void
}) {
  const [hovered, setHovered] = useState(false)
  const [popupTool, setPopupTool] = useState<string | null>(null)
  const [popupPos, setPopupPos] = useState<{ x: number; y: number }>({ x: 0, y: 0 })
  const riskOrder = ['CRITICAL', 'HIGH', 'MEDIUM', 'LOW']

  const learned = baselines.filter(b => b.baseline?.baselineSource === 'learned').length
  const totalBl = baselines.length
  const blLabel = totalBl > 0
    ? (learned === totalBl ? `learned (${totalBl})` : learned > 0 ? `${learned}/${totalBl} learned` : `default (${totalBl})`)
    : null

  const sColor = statusColor(server.status)
  const sLabel = statusLabel(server.status)
  const sTooltip = statusTooltip(server.status)

  return (
    <div
      className={cn(
        "transition-colors hover:bg-muted/30",
        !isFirst && "border-t border-border"
      )}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      {/* Header row */}
      <div
        onClick={onToggle}
        className="flex items-center justify-between px-5 py-3.5 cursor-pointer gap-3"
      >
        <div className="flex items-center gap-2 min-w-0 flex-wrap">
          {/* Status badge — inline for dynamic color-mix */}
          <span title={sTooltip || undefined} style={{
            fontSize: '11px', padding: '3px 8px', borderRadius: '6px',
            background: `color-mix(in srgb, ${sColor} 10%, transparent)`, color: sColor,
            fontWeight: 600, cursor: sTooltip ? 'help' : undefined,
            letterSpacing: '0.01em',
          }}>
            {sLabel}
          </span>
          <span className="text-sm font-medium text-foreground truncate">{server.name}</span>
          {server.server_era && (
            <Badge variant={server.server_era === 'modern' ? 'success' : 'warning'} className="text-[10px] px-1.5 py-0 font-normal">
              {server.server_era}
            </Badge>
          )}
          {server.auth_type && (
            <Badge variant="secondary" className="text-[10px] px-1.5 py-0 font-normal">
              {server.auth_type === 'oauth_client_credentials' ? 'oauth' : server.auth_type}
            </Badge>
          )}
          {blLabel && (
            <Badge variant="secondary" className="text-[10px] px-1.5 py-0 font-normal">
              {blLabel}
            </Badge>
          )}
          {server.meanLatencyMs != null && server.meanLatencyMs > 0 && (
            <span className="text-xs text-muted-foreground">
              {Math.round(server.meanLatencyMs)}ms avg
              {server.errorRate != null && server.errorRate > 0.01 && ` · ${(server.errorRate * 100).toFixed(0)}% err`}
            </span>
          )}
          {server.circuit_state && server.circuit_state !== 'closed' && (
            <Badge variant={server.circuit_state === 'open' ? 'danger' : 'warning'} className="text-[10px] px-1.5 py-0 font-normal">
              circuit {server.circuit_state.replace('_', '-')}
            </Badge>
          )}
        </div>

        <div className="flex items-center gap-2 shrink-0">
          {hovered && (
            <>
              <Button variant="ghost" size="sm" className="h-6 px-2 text-[11px] text-destructive hover:text-destructive hover:bg-destructive/10"
                onClick={e => { e.stopPropagation(); onBlockAll() }}>block all</Button>
              <Button variant="ghost" size="sm" className="h-6 px-2 text-[11px]"
                onClick={e => { e.stopPropagation(); onEdit() }}>edit</Button>
              <Button variant="ghost" size="sm" className="h-6 px-2 text-[11px] text-destructive hover:text-destructive hover:bg-destructive/10"
                onClick={e => { e.stopPropagation(); onRemove() }}>remove</Button>
            </>
          )}
          <span className="text-xs text-muted-foreground">
            {server.tool_count} {server.tool_count === 1 ? 'tool' : 'tools'}
          </span>
          <ChevronDown size={14} className={cn(
            "text-muted-foreground transition-transform",
            isExpanded && "rotate-180"
          )} />
        </div>
      </div>

      {/* Expanded content */}
      {isExpanded && (
        <div className="px-5 pb-5">
          {/* Tools grouped by risk */}
          {riskOrder.map(risk => {
            const riskTools = toolsByRisk[risk]
            if (!riskTools?.length) return null
            return (
              <div key={risk} className="mb-4">
                <div className="text-[10px] font-semibold uppercase tracking-wider mb-2" style={{ color: riskColor(risk) }}>
                  {risk} ({riskTools.length})
                </div>
                <div className="flex flex-wrap gap-2.5">
                  {riskTools.map(tool => {
                    const ann = annotations[tool.name]
                    const isHighRisk = risk === 'CRITICAL' || risk === 'HIGH'
                    const governed = isHighRisk ? toolIsGoverned(tool.name, tool.server, agents, rules) : null
                    const clsLabel = classLabels[tool.classification] || tool.classification || 'READ'
                    const clsColor = classificationColor(tool.classification)
                    return (
                      <span key={tool.name}
                        onClick={e => {
                          e.stopPropagation()
                          const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
                          setPopupPos({ x: rect.left, y: rect.bottom + 4 })
                          setPopupTool(popupTool === tool.name ? null : tool.name)
                        }}
                        style={{
                          display: 'inline-flex', alignItems: 'center', gap: '5px',
                          padding: '5px 10px', borderRadius: '6px', fontSize: '12px',
                          background: popupTool === tool.name ? 'color-mix(in srgb, var(--accent) 10%, var(--bg))' : 'var(--bg)',
                          border: `1px solid ${popupTool === tool.name ? 'var(--accent)' : 'var(--border)'}`,
                          fontFamily: MONO, color: 'var(--text)', cursor: 'pointer',
                          transition: 'border-color 0.15s',
                        }}>
                        {displayToolName(tool.name, tool.server)}
                        {ann?.readOnlyHint && <span style={{ fontSize: '9px', padding: '1px 4px', borderRadius: '2px', background: 'rgba(59,130,246,0.1)', color: 'var(--accent)' }}>RO</span>}
                        {ann?.destructiveHint && <span style={{ fontSize: '9px', padding: '1px 4px', borderRadius: '2px', background: 'rgba(239,68,68,0.1)', color: 'var(--red)' }}>⚠D</span>}
                        {ann?.idempotentHint && <span style={{ fontSize: '9px', padding: '1px 4px', borderRadius: '2px', background: 'rgba(139,92,246,0.1)', color: '#8b5cf6' }}>IK</span>}
                        {ann?.openWorldHint && <span style={{ fontSize: '9px', padding: '1px 4px', borderRadius: '2px', background: 'rgba(245,158,11,0.1)', color: 'var(--amber)' }}>OW</span>}
                        {governed !== null && (
                          governed
                            ? <span style={{ fontSize: '10px', padding: '1px 5px', borderRadius: '3px', background: 'rgba(34,197,94,0.1)', color: 'var(--green)', fontWeight: 500 }}>✓ governed</span>
                            : <span style={{ fontSize: '10px', padding: '1px 5px', borderRadius: '3px', background: 'rgba(245,158,11,0.1)', color: 'var(--amber)', fontWeight: 500 }}>⚠ ungoverned</span>
                        )}
                        <span style={{
                          fontSize: '9px', fontWeight: 700, padding: '1px 5px',
                          borderRadius: '2px',
                          background: `color-mix(in srgb, ${clsColor} 15%, transparent)`,
                          color: clsColor,
                        }}>
                          {clsLabel}
                        </span>
                      </span>
                    )
                  })}
                </div>
              </div>
            )
          })}

          {tools.length === 0 && (
            <p className="text-xs text-muted-foreground py-2">No tools discovered</p>
          )}

          {/* Tool popup */}
          {popupTool && (
            <ToolPopup
              toolName={popupTool}
              tool={tools.find(t => t.name === popupTool)}
              agents={agents}
              rules={rules}
              position={popupPos}
              onClose={() => setPopupTool(null)}
              onNavigateRules={(action) => {
                const t = tools.find(t => t.name === popupTool)
                sessionStorage.setItem('prefillRule', JSON.stringify({
                  tool: popupTool, server: t?.server || server.name, action,
                }))
                setPopupTool(null)
                window.location.hash = 'rules'
              }}
            />
          )}

          {/* Connection events timeline */}
          {server.events && server.events.length > 0 && (
            <div className="mt-4 pt-4 border-t border-border">
              <div className="flex items-center justify-between mb-2.5">
                <span className="text-[10px] font-semibold text-muted-foreground/70 uppercase tracking-wider">Connection History</span>
                <button
                  onClick={e => { e.stopPropagation(); window.location.hash = 'activity' }}
                  className="text-[11px] text-primary hover:underline"
                >
                  View full history →
                </button>
              </div>
              <div className="flex flex-col gap-1.5">
                {server.events.slice(-10).reverse().map((evt: ConnectionEvent, i: number) => {
                  const dot = eventDot(evt)
                  return (
                    <div key={i} className="flex items-center gap-2 text-[11px]">
                      <span className="w-3.5 text-center font-mono text-xs" style={{ color: dot.color }}>
                        {dot.symbol}
                      </span>
                      <span className="text-muted-foreground font-mono text-[11px] min-w-[50px]">
                        {timeAgo(evt.timestamp)}
                      </span>
                      <span className="text-xs" style={{ color: dot.color }}>
                        {evt.type.replace(/_/g, ' ')}
                      </span>
                      {evt.details && (
                        <span className="text-[11px] text-muted-foreground truncate">
                          {evt.details}
                        </span>
                      )}
                    </div>
                  )
                })}
              </div>
              {server.reconnect_count > 0 && (
                <p className="text-[10px] text-muted-foreground mt-1.5">
                  {server.reconnect_count} reconnect{server.reconnect_count !== 1 ? 's' : ''} total
                </p>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Tool Popup
   ═══════════════════════════════════════════════════════════════ */

function ToolPopup({ toolName, tool, agents, rules, position, onClose, onNavigateRules }: {
  toolName: string
  tool?: ToolProfile
  agents: AgentConfig[]
  rules: RuleEntry[]
  position: { x: number; y: number }
  onClose: () => void
  onNavigateRules: (action: string) => void
}) {
  const pseudoSet = new Set(['system', 'unauthorized', 'anonymous'])
  const risk = tool?.riskLevel || 'LOW'
  const cls = tool?.classification || 'READ_ONLY'
  const clsLabel = classLabels[cls] || cls
  const governed = tool ? toolIsGoverned(toolName, tool.server, agents, rules) : false

  const relevantAgents = agents.filter(a => {
    if (pseudoSet.has(a.id)) return false
    if ((!a.allowedServers || a.allowedServers.length === 0) && !a.serverAccessRestricted) return true
    if (a.serverAccessRestricted && (!a.allowedServers || a.allowedServers.length === 0)) return false
    return tool ? (a.allowedServers || []).includes(tool.server) : false
  })

  const coveredAgents = relevantAgents.filter(a => {
    if ((a.blockedTools || []).includes(toolName) || (a.acknowledgedTools || []).includes(toolName)) return true
    return rules.some(r => {
      if (r.tool === '*') return false
      let m = r.tool === toolName
      if (!m && r.tool?.includes('*')) {
        try { m = new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(toolName) } catch { /* ignore */ }
      }
      if (!m) return false
      const ra = r.agents || []
      return ra.length === 0 || ra.includes(a.id)
    })
  })

  const coverageDetail = (() => {
    if (coveredAgents.length === relevantAgents.length && relevantAgents.length > 0) {
      const matchingRule = rules.find(r => {
        if (r.tool === '*') return false
        let m = r.tool === toolName
        if (!m && r.tool?.includes('*')) {
          try { m = new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(toolName) } catch { /* ignore */ }
        }
        return m && (!r.agents || r.agents.length === 0)
      })
      if (matchingRule) return `${relevantAgents.length} agents: all rule: ${matchingRule.action}`
    }
    return `${coveredAgents.length} of ${relevantAgents.length} agents covered`
  })()

  const riskLevels = ['LOW', 'MEDIUM', 'HIGH', 'CRITICAL']

  return (
    <>
      <div onClick={onClose} className="fixed inset-0 z-[999]" />
      <div className="gw-card fixed z-[1000] w-[340px]" style={{
        left: Math.min(position.x, window.innerWidth - 360),
        top: Math.min(position.y, window.innerHeight - 400),
        boxShadow: '0 8px 30px rgba(0,0,0,0.12)',
      }}>
        {/* Header */}
        <div className="px-4 py-3.5 border-b border-border">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="text-sm font-semibold font-mono text-foreground">{toolName}</span>
            {governed
              ? <Badge variant="success" className="text-[10px] px-1.5 py-0">✓ governed</Badge>
              : <Badge variant="warning" className="text-[10px] px-1.5 py-0">⚠ ungoverned</Badge>
            }
            <span className="text-[10px] px-1.5 py-0.5 rounded bg-muted text-muted-foreground font-semibold">{clsLabel}</span>
            <span className="text-[10px] px-1.5 py-0.5 rounded bg-muted font-semibold" style={{ color: riskColor(risk) }}>{risk}</span>
          </div>
        </div>

        {/* Agent coverage */}
        <div className="px-4 py-3.5 border-b border-border">
          <div className="flex justify-between items-center mb-1.5">
            <span className="text-[10px] font-medium text-muted-foreground uppercase tracking-wide">Agent Coverage</span>
            <span className={cn("text-[11px] font-semibold", coveredAgents.length === relevantAgents.length ? "text-success" : "text-warning")}>
              {coveredAgents.length}/{relevantAgents.length} covered
            </span>
          </div>
          <div className="text-xs text-foreground flex items-center gap-1">
            <span style={{ color: governed ? 'var(--green)' : 'var(--amber)' }}>{governed ? '✓' : '⚠'}</span>
            {coverageDetail}
          </div>
        </div>

        {/* Actions */}
        <div className="border-b border-border py-1.5">
          {([
            { label: 'Add rule...', icon: <ClipboardList size={18} strokeWidth={1.5} />, action: 'block' },
            { label: 'Rate limit...', icon: <Clock size={18} strokeWidth={1.5} />, action: 'rate_limit' },
            { label: 'Hide from agents', icon: <EyeOff size={18} strokeWidth={1.5} />, action: 'hide' },
          ]).map(({ label, icon, action }) => (
            <div key={label} onClick={e => { e.stopPropagation(); onNavigateRules(action) }}
              className="flex items-center gap-3 px-4 py-2.5 cursor-pointer text-sm text-foreground hover:text-primary hover:bg-muted/30 transition-colors">
              <span className="w-5 flex justify-center opacity-50">{icon}</span>
              {label}
            </div>
          ))}
        </div>

        {/* Risk level */}
        <div className="px-4 py-3 border-b border-border flex items-center gap-3">
          <TriangleAlert size={16} strokeWidth={1.5} className="text-muted-foreground shrink-0" />
          {riskLevels.map(level => (
            <span key={level} onClick={async e => {
              e.stopPropagation()
              try {
                const resp = await fetch('/admin/v1/tools/risk-override', {
                  method: 'POST', credentials: 'same-origin',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({ tool: toolName, riskLevel: level }),
                })
                if (resp.ok) {
                  const currentTools = useGatewayStore.getState().tools
                  useGatewayStore.setState({
                    tools: currentTools.map(t => t.name === toolName ? { ...t, riskLevel: level } : t),
                  })
                }
                onClose()
              } catch { /* ignore */ }
            }} className={cn(
              "text-[11px] cursor-pointer",
              level === risk ? "font-bold underline" : "text-muted-foreground"
            )} style={{ color: level === risk ? riskColor(level) : undefined }}>
              {level}
            </span>
          ))}
        </div>

        {/* View details */}
        <div onClick={e => { e.stopPropagation(); onClose() }}
          className="px-4 py-2.5 flex items-center gap-1.5 text-xs text-primary cursor-pointer hover:bg-muted/30 rounded-b-lg transition-colors">
          <Info size={14} strokeWidth={1.5} /> View details...
        </div>
      </div>
    </>
  )
}
