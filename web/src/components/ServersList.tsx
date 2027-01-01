import { useState, useCallback, useEffect } from 'react'
import { useGatewayStore } from '@/stores/gateway-store'
import { reconnectSSE } from '@/hooks/use-sse'
import { FolderOpen, Github, Database, Brain, Search, MessageSquare, Globe, FlaskConical, HardDrive, Server as ServerIcon, Plus, Wrench, Settings2, BarChart3, Package } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { PageHeader } from '@/components/ui/page-header'
import { DetailTabBar, SubTab } from '@/components/ui/sub-tab'
import { SectionHeader } from '@/components/ui/section-header'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetDescription } from '@/components/ui/sheet'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import type { Server, ToolProfile } from '@/lib/types'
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
  fetchServerResources,
  fetchServerPrompts,
  type ServerConfig,
  type AgentConfig,
  type RuleEntry,
  type BaselineEntry,
  type McpResource,
  type McpPrompt,
} from '@/lib/api'
import ServerOperations from './ServerOpsCards'
import ToolCatalogTab from './ToolCatalogTab'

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

function statusTooltip(status: string): string {
  if (status === 'idle-closed') return 'Connection closed after 5min idle. Reconnects automatically on next tool call.'
  if (status === 'reconnecting') return 'Reconnecting to server...'
  return ''
}

interface AddServerFormState {
  name: string
  description: string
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
  insecureSkipVerify: boolean
  caCert: string
  additionalAuthHeaders: string
  serverHeaders: string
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
  name: '', description: '', transport: 'http', url: '', command: '', args: '', envVars: '',
  serverType: '', mtlsCert: '', mtlsKey: '', mtlsCa: '',
  authType: 'none', authToken: '', authUser: '', authPass: '', authHeaders: '',
  oauthTokenUrl: '', oauthClientId: '', oauthClientSecret: '', oauthScopes: '',
  insecureSkipVerify: false,
  caCert: '',
  additionalAuthHeaders: '',
  serverHeaders: '',
}

export function ServersList() {
  const servers = useGatewayStore(s => s.servers)
  const tools = useGatewayStore(s => s.tools)
  const [selectedServer, setSelectedServer] = useState<string | null>(null)
  const [configVersion, setConfigVersion] = useState(0) // bumped after edit to refresh config detail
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

  // Auto-select first server
  useEffect(() => {
    if (!selectedServer && servers.length > 0) {
      setSelectedServer(servers[0].name)
    }
  }, [servers, selectedServer])

  const toolsByServer = (serverName: string): ToolProfile[] =>
    tools.filter(t => t.server === serverName)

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
        description: cfg.description || '',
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
        mtlsCert: cfg.auth?.clientCert || '',
        mtlsKey: cfg.auth?.clientKey || '',
        mtlsCa: cfg.auth?.caCert || '',
        insecureSkipVerify: cfg.auth?.insecureSkipVerify || false,
        caCert: cfg.auth?.caCert || '',
        additionalAuthHeaders: cfg.auth?.additionalHeaders ? Object.entries(cfg.auth.additionalHeaders).map(([k, v]) => `${k}: ${v}`).join('\n') : '',
        serverHeaders: cfg.headers ? Object.entries(cfg.headers).map(([k, v]) => `${k}: ${v}`).join('\n') : '',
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
      if (selectedServer === confirmRemove.name) setSelectedServer(null)
      setTimeout(() => reconnectSSE(), 500)
      fetchRulesConfig().then(d => setRules(d.rules || [])).catch(() => {})
    } catch (e) {
      setError(String(e))
    }
    setConfirmRemove(null)
  }

  const buildConfig = (): ServerConfig => {
    const cfg: ServerConfig & { server_type?: string } = { name: form.name }
    if (form.description.trim()) cfg.description = form.description.trim()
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
    if (form.authType !== 'none' || form.insecureSkipVerify || form.caCert.trim()) {
      cfg.auth = { type: form.authType === 'none' ? '' : form.authType }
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
      if (form.insecureSkipVerify) cfg.auth.insecureSkipVerify = true
      // Always send caCert (empty string clears it on the backend)
      if (!form.insecureSkipVerify) cfg.auth.caCert = form.caCert.trim()
      // Additional auth headers (secrets, redacted)
      if (form.additionalAuthHeaders.trim()) {
        cfg.auth.additionalHeaders = {}
        for (const line of form.additionalAuthHeaders.split('\n')) {
          const colon = line.indexOf(':')
          if (colon > 0) cfg.auth.additionalHeaders[line.slice(0, colon).trim()] = line.slice(colon + 1).trim()
        }
      }
    }
    // Non-auth metadata headers (plaintext, not secrets)
    if (form.serverHeaders.trim()) {
      cfg.headers = {}
      for (const line of form.serverHeaders.split('\n')) {
        const colon = line.indexOf(':')
        if (colon > 0) cfg.headers[line.slice(0, colon).trim()] = line.slice(colon + 1).trim()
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
      setConfigVersion(v => v + 1) // trigger config detail refresh
      setTimeout(() => reconnectSSE(), 500)
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  const handleBlockAll = useCallback((serverName: string) => {
    showConfirm({
      title: 'Block all tools',
      message: `Block all tools on "${serverName}"? This will create a block rule for each tool.`,
      confirmLabel: 'Block all',
      variant: 'danger',
      onConfirm: async () => {
        const serverTools = toolsByServer(serverName)
        for (const t of serverTools) {
          try { await createRule({ tool: t.name, action: 'block', server: serverName } as Parameters<typeof createRule>[0]) } catch { /* ignore */ }
        }
      },
    })
  }, [tools, showConfirm])

  const selected = servers.find(s => s.name === selectedServer)
  const selectedTools = selectedServer ? toolsByServer(selectedServer) : []
  const selectedBl = selectedServer ? serverBaselines(selectedServer) : []

  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <div className="p-4 pb-3">
        <PageHeader
          title="Servers & Tools"
          icon={<ServerIcon className="w-5 h-5 text-primary" />}
          description="Upstream MCP servers and their discovered tools. Add servers, review risk profiles, and govern tool access."
        >
          <Button onClick={() => { resetForm(); setShowForm(true) }}>
            <Plus className="w-4 h-4 mr-1.5" /> Add Server
          </Button>
        </PageHeader>
      </div>

      {/* Add/Edit sheet */}
      <Sheet open={showForm} onOpenChange={open => { if (!open) resetForm() }}>
        <SheetContent side="right" className="sm:max-w-xl overflow-y-auto p-0">
          <SheetHeader className="px-6 pt-6 pb-4">
            <SheetTitle>{editingServer ? `Edit — ${editingServer}` : 'Add Server'}</SheetTitle>
            <SheetDescription>
              {editingServer ? 'Update connection settings and authentication.' : 'Connect a new upstream MCP server.'}
            </SheetDescription>
          </SheetHeader>
          <ServerForm
            form={form} setForm={setForm} editingServer={editingServer}
            loading={loading} error={error}
            onSubmit={handleSubmit} onCancel={resetForm}
          />
        </SheetContent>
      </Sheet>

      {/* Empty state */}
      {servers.length === 0 && !showForm && (
        <div className="px-4">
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
        </div>
      )}

      {/* Master-detail split */}
      {servers.length > 0 && (
        <div style={{ display: 'flex', flex: 1, overflow: 'hidden' }} className="bg-card border-t border-border">
          {/* Left: Server list */}
          <div style={{ width: '240px', flexShrink: 0, overflow: 'auto', borderRight: '1px solid var(--border)' }}>
            {servers.map(server => {
              const sColor = statusColor(server.status)
              const isSelected = server.name === selectedServer
              return (
                <div
                  key={server.name}
                  onClick={() => setSelectedServer(server.name)}
                  className={cn(
                    "px-4 py-3 cursor-pointer transition-colors border-b border-border",
                    isSelected ? "bg-muted/50" : "hover:bg-muted/30"
                  )}
                >
                  <div className="flex items-center gap-2 mb-0.5">
                    <span style={{
                      width: '6px', height: '6px', borderRadius: '50%',
                      background: sColor, flexShrink: 0,
                    }} />
                    <span className={cn("text-sm truncate", isSelected ? "font-semibold text-foreground" : "text-foreground")}>
                      {server.name}
                    </span>
                  </div>
                  {server.description && (
                    <div className="text-[11px] text-muted-foreground truncate ml-4 mb-0.5">{server.description}</div>
                  )}
                  <div className="flex items-center gap-2 ml-4">
                    <span className="text-[11px] text-muted-foreground">
                      {server.tool_count} {server.tool_count === 1 ? 'tool' : 'tools'}
                    </span>
                    {server.server_era && (
                      <Badge variant={server.server_era === 'modern' ? 'success' : 'warning'} className="text-[9px] px-1 py-0 font-normal">
                        {server.server_era}
                      </Badge>
                    )}
                  </div>
                </div>
              )
            })}
          </div>

          {/* Right: Detail panel */}
          <div style={{ flex: 1, overflow: 'auto' }}>
            {selected ? (
              <ServerDetail
                server={selected}
                configVersion={configVersion}
                tools={selectedTools}
                baselines={selectedBl}
                agents={agents}
                rules={rules}
                onEdit={() => handleEdit(selected.name)}
                onRemove={() => handleRemove(selected.name)}
                onBlockAll={() => handleBlockAll(selected.name)}
              />
            ) : (
              <div className="flex items-center justify-center h-full text-sm text-muted-foreground">
                Select a server to view details
              </div>
            )}
          </div>
        </div>
      )}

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
   Server Detail Panel (right side)
   ═══════════════════════════════════════════════════════════════ */

function ServerDetail({ server, configVersion, tools, baselines, agents, rules, onEdit, onRemove, onBlockAll }: {
  server: Server
  configVersion: number
  tools: ToolProfile[]
  baselines: BaselineEntry[]
  agents: AgentConfig[]
  rules: RuleEntry[]
  onEdit: () => void
  onRemove: () => void
  onBlockAll: () => void
}) {
  const [detailTab, setDetailTab] = useState<'config' | 'catalog' | 'operations'>('config')
  const [serverConfig, setServerConfig] = useState<ServerConfig | null>(null)
  const [showResourcesSheet, setShowResourcesSheet] = useState(false)
  const [resources, setResources] = useState<McpResource[]>([])
  const [showPromptsSheet, setShowPromptsSheet] = useState(false)
  const [prompts, setPrompts] = useState<McpPrompt[]>([])

  // Fetch full server config on selection or after edit (sub-ms — reads from in-memory pool)
  useEffect(() => {
    setServerConfig(null)
    fetchServerConfig(server.name).then(setServerConfig).catch(() => {})
  }, [server.name, configVersion])

  const sColor = statusColor(server.status)
  const sLabel = statusLabel(server.status)
  const sTooltip = statusTooltip(server.status)

  return (
    <div className="p-5">
      {/* Server header */}
      <div className="flex items-start justify-between mb-4">
        <div>
          <div className="flex items-center gap-2 mb-1">
            <span title={sTooltip || undefined} style={{
              fontSize: '11px', padding: '3px 8px', borderRadius: '6px',
              background: `color-mix(in srgb, ${sColor} 10%, transparent)`, color: sColor,
              fontWeight: 600, cursor: sTooltip ? 'help' : undefined,
            }}>
              {sLabel}
            </span>
            <h3 className="text-base font-semibold text-foreground">{server.name}</h3>
          </div>
          <div className="flex items-center gap-2 flex-wrap text-xs text-muted-foreground">
            {server.server_era && <span>{server.server_era}</span>}
            {server.auth_type && <><span>&middot;</span><span>{server.auth_type === 'oauth_client_credentials' ? 'oauth' : server.auth_type}</span></>}
            {server.meanLatencyMs != null && server.meanLatencyMs > 0 && (
              <><span>&middot;</span><span>{Math.round(server.meanLatencyMs)}ms avg</span></>
            )}
            {server.errorRate != null && server.errorRate > 0.01 && (
              <><span>&middot;</span><span style={{ color: 'var(--red)' }}>{(server.errorRate * 100).toFixed(0)}% err</span></>
            )}
            {server.circuit_state && server.circuit_state !== 'closed' && (
              <><span>&middot;</span><Badge variant={server.circuit_state === 'open' ? 'danger' : 'warning'} className="text-xs px-1.5 py-0 font-normal">
                circuit {server.circuit_state.replace('_', '-')}
              </Badge></>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={onEdit}>Edit</Button>
          <Button variant="outline" size="sm" onClick={onBlockAll}>Block All</Button>
          <Button variant="destructive" size="sm" onClick={onRemove}>Remove</Button>
        </div>
      </div>

      {/* Config / Tool Catalog / Operations tabs */}
      <DetailTabBar>
        <SubTab active={detailTab === 'config'} onClick={() => setDetailTab('config')}>
          <Settings2 size={14} /> Configuration
        </SubTab>
        <SubTab active={detailTab === 'catalog'} onClick={() => setDetailTab('catalog')}>
          <Package size={14} /> Tool Catalog
        </SubTab>
        <SubTab active={detailTab === 'operations'} onClick={() => setDetailTab('operations')}>
          <BarChart3 size={14} /> Operations
        </SubTab>
      </DetailTabBar>

      {/* Configuration tab */}
      {detailTab === 'config' && (
        <>
          {/* Server Identity + Connection Details — 2-column layout */}
          <div className="grid grid-cols-2 gap-8 mb-7">
          <div>
            <SectionHeader title="Server Identity" description="Connection settings for this upstream server." />
            <div className="divide-y divide-border/50">
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">Description</span>
                <span className="text-foreground">{server.description || '—'}</span>
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">Transport</span>
                <span className="font-mono text-foreground">{server.transport || (server.status === 'connected' ? 'http' : '—')}</span>
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">Protocol era</span>
                {server.server_era
                  ? <Badge variant={server.server_era === 'modern' ? 'success' : 'warning'} className="text-xs px-1.5 py-0 font-normal">{server.server_era}</Badge>
                  : <span className="font-mono text-muted-foreground">—</span>}
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">Auth</span>
                <span className="font-mono text-foreground">
                  {server.auth_type
                    ? (server.auth_type === 'oauth_client_credentials' ? 'oauth' : server.auth_type)
                    : 'none'}
                </span>
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">TLS verification</span>
                <span className={`font-mono ${server.insecure_skip_verify ? 'text-amber-500' : 'text-foreground'}`}>
                  {server.insecure_skip_verify ? 'Disabled (insecure)' : 'Enabled'}
                </span>
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">CA certificate</span>
                <span className={`font-mono ${server.has_ca_cert ? 'text-emerald-500' : 'text-muted-foreground'}`}>
                  {server.has_ca_cert ? 'Custom CA configured' : '—'}
                </span>
              </div>
              <div className="flex items-center justify-between py-2 text-xs">
                <span className="text-muted-foreground">Tools discovered</span>
                <span className="font-mono text-foreground">{tools.length}</span>
              </div>
            </div>
          </div>

          {/* Connection Details — right column */}
          <div>
          {serverConfig ? (
            <>
              <SectionHeader title="Connection Details" description="Upstream server connection and authentication configuration." />
              <div className="divide-y divide-border/50">
                {/* URL (http/sse) or Command+Args (stdio) */}
                {(serverConfig.transport === 'http' || serverConfig.transport === 'sse' || serverConfig.url) && (
                  <div className="flex items-center justify-between py-2 text-xs">
                    <span className="text-muted-foreground">URL</span>
                    <span className="font-mono text-foreground break-all text-right max-w-[75%]">{serverConfig.url || '—'}</span>
                  </div>
                )}
                {(serverConfig.transport === 'stdio' || serverConfig.command) && (
                  <>
                    <div className="flex items-center justify-between py-2 text-xs">
                      <span className="text-muted-foreground">Command</span>
                      <span className="font-mono text-foreground">{serverConfig.command || '—'}</span>
                    </div>
                    <div className="flex items-center justify-between py-2 text-xs">
                      <span className="text-muted-foreground">Args</span>
                      <span className="font-mono text-foreground break-all text-right max-w-[75%]">{serverConfig.args?.join(' ') || '—'}</span>
                    </div>
                  </>
                )}
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Baseline profile</span>
                  <span className="font-mono text-foreground">{serverConfig.serverType || 'auto-learn'}</span>
                </div>
                {/* Auth details */}
                {serverConfig.auth?.type === 'oauth_client_credentials' && (
                  <div className="flex items-center justify-between py-2 text-xs">
                    <span className="text-muted-foreground">Token URL</span>
                    <span className="font-mono text-foreground break-all text-right max-w-[75%]">{serverConfig.auth.tokenUrl || '—'}</span>
                  </div>
                )}
                {serverConfig.auth?.type === 'mtls' && (
                  <>
                    <div className="flex items-center justify-between py-2 text-xs">
                      <span className="text-muted-foreground">Client cert</span>
                      <span className="font-mono text-foreground break-all text-right max-w-[75%]">{serverConfig.auth.clientCert || '—'}</span>
                    </div>
                    <div className="flex items-center justify-between py-2 text-xs">
                      <span className="text-muted-foreground">Client key</span>
                      <span className="font-mono text-foreground break-all text-right max-w-[75%]">{serverConfig.auth.clientKey || '—'}</span>
                    </div>
                  </>
                )}
                {/* Additional auth headers (show keys only — values redacted) */}
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Auth headers</span>
                  <span className="font-mono text-foreground">
                    {serverConfig.auth?.additionalHeaders && Object.keys(serverConfig.auth.additionalHeaders).length > 0
                      ? Object.keys(serverConfig.auth.additionalHeaders).join(', ')
                      : '—'}
                  </span>
                </div>
                {/* Non-auth metadata headers */}
                <div className="flex items-start justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Metadata headers</span>
                  {serverConfig.headers && Object.keys(serverConfig.headers).length > 0 ? (
                    <div className="font-mono text-foreground text-right">
                      {Object.entries(serverConfig.headers).map(([k, v]) => (
                        <div key={k}>{k}: {v}</div>
                      ))}
                    </div>
                  ) : (
                    <span className="font-mono text-muted-foreground">—</span>
                  )}
                </div>
                {/* Env vars for stdio */}
                {(serverConfig.transport === 'stdio' || serverConfig.command) && (
                  <div className="flex items-start justify-between py-2 text-xs">
                    <span className="text-muted-foreground">Environment</span>
                    {serverConfig.env && Object.keys(serverConfig.env).length > 0 ? (
                      <div className="font-mono text-foreground text-right">
                        {Object.entries(serverConfig.env).map(([k, v]) => (
                          <div key={k}>{k}={v.length > 20 ? v.slice(0, 20) + '...' : v}</div>
                        ))}
                      </div>
                    ) : (
                      <span className="font-mono text-muted-foreground">—</span>
                    )}
                  </div>
                )}
              </div>
            </>
          ) : (
            <div>
              <SectionHeader title="Connection Details" description="Loading connection configuration..." />
              <div className="text-xs text-muted-foreground py-4">Loading...</div>
            </div>
          )}
          </div>
          </div>

          {/* Row 2: Server Info + Capabilities — 2-column layout */}
          <div className="grid grid-cols-2 gap-8 mb-7">
            {/* Server Info — left column */}
            <div>
              <SectionHeader title="Server Info" description="Reported by the MCP server at connection time." />
              <div className="divide-y divide-border/50">
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Name</span>
                  <span className="font-mono text-foreground">{server.server_self_name || '—'}</span>
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Version</span>
                  <span className="font-mono text-foreground">{server.server_version || '—'}</span>
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Title</span>
                  <span className="font-mono text-foreground">{server.server_title || '—'}</span>
                </div>
                <div className="flex items-start justify-between py-2 text-xs gap-4">
                  <span className="text-muted-foreground shrink-0">Description</span>
                  <span className="font-mono text-foreground text-right">{server.server_description || '—'}</span>
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Website</span>
                  {server.server_website_url
                    ? <a href={server.server_website_url} target="_blank" rel="noopener noreferrer" className="text-blue-500 hover:underline font-mono text-xs truncate max-w-[65%]">{server.server_website_url}</a>
                    : <span className="font-mono text-muted-foreground">—</span>
                  }
                </div>
                <div className="flex items-start justify-between py-2 text-xs gap-4">
                  <span className="text-muted-foreground shrink-0">Instructions</span>
                  {server.server_instructions ? (
                    server.server_instructions.length > 100 ? (
                      <details className="text-right">
                        <summary className="cursor-pointer text-blue-500 hover:underline">Show more</summary>
                        <span className="font-mono text-foreground block mt-1 text-left whitespace-pre-wrap">{server.server_instructions}</span>
                      </details>
                    ) : (
                      <span className="font-mono text-foreground text-right">{server.server_instructions}</span>
                    )
                  ) : (
                    <span className="font-mono text-muted-foreground">—</span>
                  )}
                </div>
              </div>
            </div>

            {/* Capabilities — right column */}
            <div>
              <SectionHeader title="Capabilities" description="MCP protocol features supported by this server." />
              <div className="divide-y divide-border/50">
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Protocol</span>
                  <span className="font-mono text-foreground">{server.protocol_version || '—'}</span>
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Tools</span>
                  <span className="font-mono text-emerald-500">✓ {tools.length} tools</span>
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Resources</span>
                  {server.supports_resources ? (
                    <span className="flex items-center gap-1">
                      <span className="font-mono text-emerald-500">✓ {server.resource_count ?? 0} resources</span>
                      <button
                        onClick={() => {
                          fetchServerResources(server.name)
                            .then(r => { setResources(r.resources || []); setShowResourcesSheet(true) })
                            .catch(() => { setResources([]); setShowResourcesSheet(true) })
                        }}
                        className="text-xs text-blue-500 hover:underline cursor-pointer ml-1"
                      >View</button>
                    </span>
                  ) : (
                    <span className="font-mono text-muted-foreground">— not supported</span>
                  )}
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Prompts</span>
                  {server.supports_prompts ? (
                    <span className="flex items-center gap-1">
                      <span className="font-mono text-emerald-500">✓ {server.prompt_count ?? 0} prompts</span>
                      <button
                        onClick={() => {
                          fetchServerPrompts(server.name)
                            .then(p => { setPrompts(p.prompts || []); setShowPromptsSheet(true) })
                            .catch(() => { setPrompts([]); setShowPromptsSheet(true) })
                        }}
                        className="text-xs text-blue-500 hover:underline cursor-pointer ml-1"
                      >View</button>
                    </span>
                  ) : (
                    <span className="font-mono text-muted-foreground">— not supported</span>
                  )}
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Logging</span>
                  {server.supports_logging
                    ? <span className="font-mono text-emerald-500">✓ supported</span>
                    : <span className="font-mono text-muted-foreground">—</span>
                  }
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Elicitation</span>
                  {server.supports_elicitation
                    ? <span className="font-mono text-emerald-500">✓ supported</span>
                    : <span className="font-mono text-muted-foreground">—</span>
                  }
                </div>
                <div className="flex items-center justify-between py-2 text-xs">
                  <span className="text-muted-foreground">Completions</span>
                  {server.supports_completions
                    ? <span className="font-mono text-emerald-500">✓ supported</span>
                    : <span className="font-mono text-muted-foreground">—</span>
                  }
                </div>
              </div>
            </div>
          </div>

          {/* Tools footer note — moved to Tool Catalog tab */}
          <div className="bg-muted/20 border border-border/30 rounded-lg p-4">
            <p className="text-xs text-muted-foreground">
              <strong>Tools are managed in the Tool Catalog tab.</strong> View all {tools.length} tool
              {tools.length !== 1 ? 's' : ''}, their classifications, and governance status there.
            </p>
          </div>


          {/* Resources sheet */}
          <Sheet open={showResourcesSheet} onOpenChange={open => { if (!open) setShowResourcesSheet(false) }}>
            <SheetContent side="right" className="sm:max-w-xl overflow-y-auto p-0">
              <SheetHeader className="px-6 pt-6 pb-4">
                <SheetTitle>Resources — {server.name}</SheetTitle>
                <SheetDescription>{resources.length} resource{resources.length !== 1 ? 's' : ''} discovered from upstream server.</SheetDescription>
              </SheetHeader>
              <div className="px-6 pb-6">
                <div className="divide-y divide-border/50">
                  {resources.map(r => (
                    <div key={r.uri} className="py-3">
                      <div className="font-mono text-xs text-foreground break-all">{r.uri}</div>
                      <div className="text-xs text-muted-foreground mt-1">
                        {r.name}{r.mimeType ? ` · ${r.mimeType}` : ''}{r.size != null ? ` · ${(r.size / 1024).toFixed(1)} KB` : ''}
                      </div>
                      {r.description && <div className="text-xs text-muted-foreground mt-0.5">{r.description}</div>}
                    </div>
                  ))}
                  {resources.length === 0 && <div className="py-4 text-xs text-muted-foreground">No resources found.</div>}
                </div>
              </div>
            </SheetContent>
          </Sheet>

          {/* Prompts sheet */}
          <Sheet open={showPromptsSheet} onOpenChange={open => { if (!open) setShowPromptsSheet(false) }}>
            <SheetContent side="right" className="sm:max-w-xl overflow-y-auto p-0">
              <SheetHeader className="px-6 pt-6 pb-4">
                <SheetTitle>Prompts — {server.name}</SheetTitle>
                <SheetDescription>{prompts.length} prompt template{prompts.length !== 1 ? 's' : ''} discovered from upstream server.</SheetDescription>
              </SheetHeader>
              <div className="px-6 pb-6">
                <div className="divide-y divide-border/50">
                  {prompts.map(p => (
                    <div key={p.name} className="py-3">
                      <div className="font-mono text-xs font-medium text-foreground">{p.name}</div>
                      {p.description && <div className="text-xs text-muted-foreground mt-0.5">{p.description}</div>}
                      {p.arguments && p.arguments.length > 0 && (
                        <div className="text-xs text-muted-foreground mt-1">
                          Args: {p.arguments.map(a => `${a.name}${a.required ? '' : '?'}`).join(', ')}
                        </div>
                      )}
                    </div>
                  ))}
                  {prompts.length === 0 && <div className="py-4 text-xs text-muted-foreground">No prompts found.</div>}
                </div>
              </div>
            </SheetContent>
          </Sheet>

        </>
      )}

      {/* Tool Catalog tab */}
      {detailTab === 'catalog' && (
        <ToolCatalogTab
          tools={tools}
          rules={rules}
          agents={agents}
          serverName={server.name}
        />
      )}

      {/* Operations tab */}
      {detailTab === 'operations' && (
        <ServerOperations server={server} tools={tools} baselines={baselines} rules={rules} />
      )}
    </div>
  )
}

/* ═══════════════════════════════════════════════════════════════
   Server Form (Add/Edit)
   ═══════════════════════════════════════════════════════════════ */

function ServerForm({ form, setForm, editingServer, loading, error, onSubmit, onCancel }: {
  form: AddServerFormState
  setForm: React.Dispatch<React.SetStateAction<AddServerFormState>>
  editingServer: string | null
  loading: boolean
  error: string | null
  onSubmit: () => void
  onCancel: () => void
}) {
  return (
    <div>
      {/* Quick Add templates — only show for new servers */}
      {!editingServer && (
        <>
          <div className="px-6 pb-2">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-muted-foreground">
              <Wrench className="w-3.5 h-3.5" /> Quick Add
            </div>
          </div>
          <div className="px-6 pb-4">
            <div className="grid grid-cols-3 gap-2.5">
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
                  className="flex flex-col items-center gap-1.5 py-3 px-2 rounded-lg border border-border bg-background text-center transition-all hover:border-primary/40 hover:shadow-sm cursor-pointer"
                >
                  <span className="text-muted-foreground">{t.icon}</span>
                  <span className="text-[12px] font-semibold text-foreground">{t.name}</span>
                  <span className="text-[10px] text-muted-foreground leading-tight">{t.description}</span>
                </button>
              ))}
            </div>
          </div>
        </>
      )}

      {/* Connection section */}
      <div className="px-6 pt-5 pb-2">
        <div className="text-xs font-semibold text-muted-foreground">Connection</div>
      </div>
      <div className="px-6 pb-4 space-y-4">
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
          <Label className="text-xs font-medium">Description <span className="font-normal text-muted-foreground">(optional)</span></Label>
          <Input
            value={form.description}
            className="text-xs h-9"
            onChange={e => setForm(f => ({ ...f, description: e.target.value }))}
            placeholder="e.g., Read-write access to project knowledge graph"
          />
        </div>
        <div className="grid grid-cols-2 gap-4">
          <div className="space-y-2">
            <Label className="text-xs font-medium">Transport</Label>
            <Select value={form.transport} disabled={!!editingServer}
              onValueChange={v => setForm(f => ({ ...f, transport: v as 'http' | 'sse' | 'stdio' }))}>
              <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="http">http (URL)</SelectItem>
                <SelectItem value="sse">sse (legacy URL)</SelectItem>
                <SelectItem value="stdio">stdio (command)</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-2">
            <Label className="text-xs font-medium">Baseline Profile</Label>
            <Select value={form.serverType || '_auto'} onValueChange={v => setForm(f => ({ ...f, serverType: v === '_auto' ? '' : v }))}>
              <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="_auto">Auto-learn</SelectItem>
                <SelectItem value="filesystem">Filesystem</SelectItem>
                <SelectItem value="github">GitHub</SelectItem>
                <SelectItem value="database">Database</SelectItem>
                <SelectItem value="slack">Slack</SelectItem>
                <SelectItem value="web-search">Web Search</SelectItem>
                <SelectItem value="generic">Generic</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>

        {form.transport !== 'stdio' ? (
          <div className="space-y-3">
            <div className="space-y-2">
              <Label className="text-xs font-medium">URL</Label>
              <Input value={form.url} placeholder="https://mcp.example.com/sse"
                autoComplete="off" className="font-mono text-xs h-9"
                onChange={e => {
                  const url = e.target.value
                  setForm(f => ({
                    ...f, url,
                    // Clear TLS options when URL is not HTTPS
                    insecureSkipVerify: url.startsWith('https') ? f.insecureSkipVerify : false,
                    caCert: url.startsWith('https') ? f.caCert : '',
                  }))
                }}
              />
            </div>
            {form.url.startsWith('https') && (
              <div className="space-y-1">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input type="checkbox" checked={form.insecureSkipVerify}
                    onChange={e => setForm(f => ({ ...f, insecureSkipVerify: e.target.checked }))}
                    className="rounded border-border"
                  />
                  <span className="text-xs">Skip TLS verification</span>
                </label>
                {form.insecureSkipVerify && (
                  <p className="text-xs text-amber-500 pl-5">
                    Disables certificate verification. Use only in trusted dev/staging environments.
                  </p>
                )}
              </div>
            )}
            {form.url.startsWith('https') && !form.insecureSkipVerify && form.authType !== 'mtls' && (
              <div className="space-y-2">
                <Label className="text-xs font-medium">CA Certificate <span className="font-normal text-muted-foreground">(optional)</span></Label>
                <textarea
                  value={form.caCert}
                  onChange={e => setForm(f => ({ ...f, caCert: e.target.value }))}
                  placeholder={"-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----\n\nor file path: /etc/ssl/certs/internal-ca.pem"}
                  rows={3}
                  className="w-full rounded-md border border-border bg-background px-3 py-2 text-xs font-mono resize-y min-h-[60px] placeholder:text-muted-foreground/50"
                />
                <p className="text-xs text-muted-foreground">
                  PEM-encoded CA certificate for verifying upstream server connections with private PKI.
                </p>
              </div>
            )}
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

      {/* Authentication section */}
      <div className="px-6 pt-5 pb-2">
        <div className="text-xs font-semibold text-muted-foreground">Authentication</div>
      </div>
      <div className="px-6 pb-4 space-y-4">
        <div className="space-y-2">
          <Label className="text-xs font-medium">Auth Type</Label>
          <Select value={form.authType} onValueChange={v => setForm(f => ({ ...f, authType: v }))}>
            <SelectTrigger className="h-9 text-sm"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="none">None</SelectItem>
              <SelectItem value="bearer">Bearer Token</SelectItem>
              <SelectItem value="basic">Basic Auth</SelectItem>
              <SelectItem value="headers">Custom Headers</SelectItem>
              <SelectItem value="oauth_client_credentials">OAuth Client Credentials</SelectItem>
              <SelectItem value="mtls">mTLS (Client Certificate)</SelectItem>
            </SelectContent>
          </Select>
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

        {/* Additional Auth Headers — secrets, redacted in API (Layer 2) */}
        {form.authType !== 'none' && (
          <div className="space-y-2 pt-2">
            <Label className="text-xs font-medium">Additional Auth Headers <span className="font-normal text-muted-foreground">(optional, secrets)</span></Label>
            <textarea
              value={form.additionalAuthHeaders}
              onChange={e => setForm(f => ({ ...f, additionalAuthHeaders: e.target.value }))}
              placeholder={"x-internal-key: sk-secret-value\nx-custom-auth: token123"}
              rows={2}
              className="w-full rounded-md border border-border bg-background px-3 py-2 text-xs font-mono resize-y min-h-[48px] placeholder:text-muted-foreground/50"
            />
            <p className="text-xs text-muted-foreground">
              Secret headers sent alongside {form.authType} auth. Values are redacted in API responses.
            </p>
          </div>
        )}
      </div>

      {/* Additional Headers — non-secret metadata (Layer 1) */}
      <div className="px-6 pb-4">
        <div className="text-xs font-semibold text-muted-foreground mb-3">Additional Headers</div>
        <div className="space-y-2">
          <textarea
            value={form.serverHeaders}
            onChange={e => setForm(f => ({ ...f, serverHeaders: e.target.value }))}
            placeholder={"X-Tenant-Id: acme-corp\nX-Environment: production"}
            rows={2}
            className="w-full rounded-md border border-border bg-background px-3 py-2 text-xs font-mono resize-y min-h-[48px] placeholder:text-muted-foreground/50"
          />
          <p className="text-xs text-muted-foreground">
            Non-secret metadata headers sent with every request. Visible in API responses and audit logs.
          </p>
        </div>
      </div>

      {/* Footer */}
      <div className="px-6 py-4 flex items-center gap-3 sticky bottom-0 bg-background">
        {error && <p className="text-xs text-destructive mr-auto">{error}</p>}
        <div className="flex gap-3 ml-auto">
          <Button variant="outline" size="sm" onClick={onCancel}>Cancel</Button>
          <Button size="sm" onClick={onSubmit} disabled={loading}>
            {editingServer ? 'Save & Reconnect' : 'Connect & Save'}
          </Button>
        </div>
      </div>
    </div>
  )
}

