import { useState, useEffect, useCallback } from 'react'
import { Settings, Cloud } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { useGatewayStore } from '@/stores/gateway-store'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeader } from '@/components/ui/section-header'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import {
  saveRuntimeConfig,
  saveWebhookConfig,
  testWebhook,
  fetchAuditInfo,
  saveAuditConfig,
  purgeAudit,
  connectPlatform,
  syncToPlatform,
  fetchModelConfig,
  updateModelConfig,
  type AuditInfo,
} from '@/lib/api'

function SettingsBadge({ text, color }: { text: string; color: string }) {
  return (
    <span className="text-[11px] font-semibold px-1.5 py-0.5 rounded"
      style={{ background: `color-mix(in srgb, ${color} 12%, transparent)`, color }}>
      {text}
    </span>
  )
}

function SettingsRow({ label, description, children }: {
  label: string; description?: React.ReactNode; children?: React.ReactNode
}) {
  return (
    <div className="flex items-center justify-between px-3 py-2 text-sm">
      <div>
        <div className="text-foreground">{label}</div>
        {description && <div className="text-xs text-muted-foreground mt-0.5">{description}</div>}
      </div>
      {children}
    </div>
  )
}

export function SettingsTab() {
  const gw = useGatewayStore()
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()
  const [auditInfo, setAuditInfo] = useState<AuditInfo | null>(null)
  const [maxEntries, setMaxEntries] = useState('')
  const [approvalWebhook, setApprovalWebhook] = useState('')
  const [alertWebhook, setAlertWebhook] = useState('')
  const [webhookStatus, setWebhookStatus] = useState<string | null>(null)
  const [alertWebhookStatus, setAlertWebhookStatus] = useState<string | null>(null)
  const [savedField, setSavedField] = useState<string | null>(null)

  // Agent defaults
  const [autoRegistration, setAutoRegistration] = useState('true')
  const [defaultModelAccess, setDefaultModelAccess] = useState('unrestricted')

  // Platform connection
  const [platformConnected, setPlatformConnected] = useState(false)
  const [connectUrl, setConnectUrl] = useState('')
  const [connectToken, setConnectToken] = useState('')
  const [connectTenantId, setConnectTenantId] = useState('')
  const [connectConsoleUrl, setConnectConsoleUrl] = useState('')
  const [connectEngineUrl, setConnectEngineUrl] = useState('')
  const [connectApiKey, setConnectApiKey] = useState('')
  const [connectOrgId, setConnectOrgId] = useState('')
  const [connectError, setConnectError] = useState<string | null>(null)
  const [connectResult, setConnectResult] = useState<{ engineConnected?: boolean; engineWarning?: string; products?: Array<{ id: string; name: string }>; consoleUrl?: string } | null>(null)
  const [syncProductId, setSyncProductId] = useState('')
  const [syncResult, setSyncResult] = useState<string | null>(null)
  const [syncing, setSyncing] = useState(false)

  const loadAudit = useCallback(async () => {
    try {
      const info = await fetchAuditInfo()
      setAuditInfo(info)
      if (info.maxEntries != null) setMaxEntries(String(info.maxEntries))
    } catch { /* ignore */ }
  }, [])

  const loadAgentDefaults = useCallback(async () => {
    try {
      const cfg = await fetchModelConfig()
      if (cfg.auto_registration !== undefined) setAutoRegistration(cfg.auto_registration)
      if (cfg.default_model_access !== undefined) setDefaultModelAccess(cfg.default_model_access)
    } catch { /* ignore */ }
  }, [])

  useEffect(() => { loadAudit(); loadAgentDefaults() }, [loadAudit, loadAgentDefaults])

  const handleAgentDefaultSave = async (key: string, value: string) => {
    try {
      await updateModelConfig({ [key]: value })
      if (key === 'auto_registration') setAutoRegistration(value)
      if (key === 'default_model_access') setDefaultModelAccess(value)
      setSavedField(key)
      setTimeout(() => setSavedField(null), 2000)
    } catch (e) {
      console.error(e)
    }
  }

  const handleRuntimeSave = async (key: string, value: string) => {
    try {
      await saveRuntimeConfig({ [key]: value })
      useGatewayStore.setState({ [key]: value } as Record<string, unknown>)
      setSavedField(key)
      setTimeout(() => setSavedField(null), 2000)
    } catch (e) {
      console.error(e)
    }
  }

  const handleSaveApprovalWebhook = async () => {
    try {
      await saveWebhookConfig({ approvalWebhookUrl: approvalWebhook })
      setWebhookStatus('Saved')
      setTimeout(() => setWebhookStatus(null), 2000)
    } catch { setWebhookStatus('Error') }
  }

  const handleTestWebhook = async () => {
    if (!approvalWebhook) return
    try {
      await testWebhook(approvalWebhook)
      setWebhookStatus('✓ Test delivered')
      setTimeout(() => setWebhookStatus(null), 3000)
    } catch { setWebhookStatus('✕ Test failed'); setTimeout(() => setWebhookStatus(null), 3000) }
  }

  const handleSaveAlertWebhook = async () => {
    try {
      await saveWebhookConfig({ alertWebhookUrl: alertWebhook })
      setAlertWebhookStatus('Saved')
      setTimeout(() => setAlertWebhookStatus(null), 2000)
    } catch { setAlertWebhookStatus('Error') }
  }

  const handleSaveAuditMax = async () => {
    const val = parseInt(maxEntries, 10)
    if (isNaN(val)) return
    try {
      await saveAuditConfig(val)
      await loadAudit()
    } catch (e) { console.error(e) }
  }

  const handlePurge = () => {
    showConfirm({
      title: 'Purge audit log',
      message: 'Delete all audit entries? This cannot be undone.',
      confirmLabel: 'Purge',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await purgeAudit()
          const { useFeedStore } = await import('@/stores/feed-store')
          useFeedStore.getState().loadRecent([])
          await loadAudit()
        } catch (e) { console.error(e) }
      },
    })
  }

  const handleConnect = async () => {
    if (!connectUrl.trim()) { setConnectError('Console API URL is required'); return }
    try {
      setConnectError(null)
      const resp = await connectPlatform({
        url: connectUrl, token: connectToken, tenantId: connectTenantId,
        consoleTenantUrl: connectConsoleUrl, engineUrl: connectEngineUrl,
        engineApiKey: connectApiKey, defaultOrgId: connectOrgId,
      })
      if (resp.error) { setConnectError(resp.error); return }
      setPlatformConnected(true)
      setConnectResult(resp)
    } catch (e) { setConnectError(String(e)) }
  }

  const handleSync = async () => {
    if (!syncProductId) return
    try {
      setSyncing(true); setSyncResult(null)
      const resp = await syncToPlatform(syncProductId)
      setSyncResult(resp.status === 'complete' ? 'Sync complete' : `Sync ${resp.status}`)
    } catch (e) { setSyncResult(`Error: ${e}`) }
    finally { setSyncing(false) }
  }

  const proxyEndpoint = `${window.location.protocol}//${window.location.host}/mcp`

  return (
    <div className="flex flex-col h-full">
      <div className="p-4 pb-3">
        <PageHeader
          title="Settings"
          icon={<Settings className="w-5 h-5 text-primary" />}
          description="Gateway configuration, notifications, audit storage, and platform connection."
        />
      </div>

      <div className="flex-1 overflow-auto border-t border-border bg-card p-5">
        <div className="grid grid-cols-2 gap-8" style={{ alignContent: 'start' }}>
          {/* Left column */}
          <div className="space-y-7">
            {/* Gateway Mode */}
            <div>
              <SectionHeader title="Gateway Mode" description="Operating mode and default behavior.">
                <SettingsBadge text={gw.clusterMode ? 'Cluster (Redis)' : 'Standalone'} color={gw.clusterMode ? 'var(--accent)' : 'var(--muted)'} />
              </SectionHeader>
              <div className="divide-y divide-border/50">
                <SettingsRow label="Default Action" description="via Control → Rules">
                  <SettingsBadge text={gw.defaultAction || 'allow'} color={gw.defaultAction === 'block' ? 'var(--red)' : 'var(--green)'} />
                </SettingsRow>
                <SettingsRow label="MCP Param Headers" description="from x-mcp-header annotations">
                  <span className="text-xs text-foreground">Auto-generated</span>
                </SettingsRow>
              </div>
            </div>

            {/* Agent Defaults */}
            <div>
              <SectionHeader title="Agent Defaults" description="Controls how new agents are onboarded and what access they receive." />
              <div className="divide-y divide-border/50">
                <SettingsRow label="Auto-Registration" description="Register new agents on first contact">
                  <div className="flex items-center gap-2">
                    <Select value={autoRegistration} onValueChange={v => handleAgentDefaultSave('auto_registration', v)}>
                      <SelectTrigger className="h-8 text-xs w-24"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="true">On</SelectItem>
                        <SelectItem value="false">Off</SelectItem>
                      </SelectContent>
                    </Select>
                    {savedField === 'auto_registration' && <span className="text-[11px]" style={{ color: 'var(--green)' }}>Saved</span>}
                  </div>
                </SettingsRow>
                <SettingsRow label="Default Model Access" description="Model access for auto-registered agents">
                  <div className="flex items-center gap-2">
                    <Select value={defaultModelAccess} onValueChange={v => handleAgentDefaultSave('default_model_access', v)}>
                      <SelectTrigger className="h-8 text-xs w-32"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="unrestricted">Unrestricted</SelectItem>
                        <SelectItem value="restricted">Restricted</SelectItem>
                      </SelectContent>
                    </Select>
                    {savedField === 'default_model_access' && <span className="text-[11px]" style={{ color: 'var(--green)' }}>Saved</span>}
                  </div>
                </SettingsRow>
              </div>
              <div className="px-3 py-1.5 text-[10px] text-muted-foreground">
                <strong>Unrestricted:</strong> agents can use any model immediately. <strong>Restricted:</strong> admin must grant model access per agent.
              </div>
            </div>

            {/* Authentication */}
            <div>
              <SectionHeader title="Authentication" description="Agent identity and secret configuration." />
              <div className="divide-y divide-border/50">
                <SettingsRow label="Auth Mode">
                  <div className="flex items-center gap-1.5 text-xs">
                    <span className="w-2 h-2 rounded-full bg-foreground" />
                    <span>{gw.authMode || 'built-in'}</span>
                  </div>
                </SettingsRow>
                <SettingsRow label="Approval Secret">
                  {gw.approvalSecretConfigured
                    ? <SettingsBadge text="configured" color="var(--green)" />
                    : <span className="text-xs" style={{ color: 'var(--amber)' }}>not set</span>}
                </SettingsRow>
                <SettingsRow label="Slack Secret">
                  {gw.slackSecretConfigured
                    ? <SettingsBadge text="configured" color="var(--green)" />
                    : <span className="text-xs text-muted-foreground">not set</span>}
                </SettingsRow>
                {gw.allowedOrigins.length > 0 && (
                  <SettingsRow label="Allowed Origins">
                    <div className="flex flex-wrap gap-1">
                      {gw.allowedOrigins.map(o => (
                        <span key={o} className="text-xs font-mono text-muted-foreground">{o}</span>
                      ))}
                    </div>
                  </SettingsRow>
                )}
              </div>
              {gw.authIssuer && (
                <div className="mt-3 divide-y divide-border/50">
                  <div className="text-xs font-semibold text-foreground px-3 py-2">Authorization Server</div>
                  <div className="px-3 py-2 text-xs grid gap-1" style={{ gridTemplateColumns: '100px 1fr' }}>
                    <span className="text-muted-foreground">Issuer</span><span className="font-mono text-foreground">{gw.authIssuer}</span>
                    {gw.authAudience && <><span className="text-muted-foreground">Audience</span><span className="font-mono text-foreground">{gw.authAudience}</span></>}
                    {gw.authJwksUrl && <><span className="text-muted-foreground">JWKS URL</span><span className="font-mono text-foreground break-all">{gw.authJwksUrl}</span></>}
                    {gw.maxDelegationDepth > 0 && <><span className="text-muted-foreground">Max delegation</span><span className="text-foreground">{gw.maxDelegationDepth}</span></>}
                  </div>
                  <div className="px-3 py-1.5 text-[10px] text-muted-foreground">
                    Configured via <code className="font-mono text-[10px] bg-muted px-1 py-0.5 rounded">auth_server</code> in config file. Requires restart to change.
                  </div>
                </div>
              )}
            </div>

            {/* Audit Storage */}
            <div>
              <SectionHeader title="Audit Storage" description="Audit log storage and retention." />
              {auditInfo && (
                <div className="divide-y divide-border/50">
                  <SettingsRow label="Storage">
                    <span className="text-xs font-mono">{auditInfo.storage}</span>
                  </SettingsRow>
                  {auditInfo.path && (
                    <SettingsRow label="Path">
                      <span className="text-xs font-mono">{auditInfo.path}</span>
                    </SettingsRow>
                  )}
                  <SettingsRow label="Entries">
                    <span className="text-xs">{auditInfo.entryCount}</span>
                  </SettingsRow>
                  <SettingsRow label="Size">
                    <span className="text-xs">{auditInfo.sizeBytes != null ? `${(auditInfo.sizeBytes / 1024).toFixed(0)} KB` : 'unknown'}</span>
                  </SettingsRow>
                  {auditInfo.oldestEntry && (
                    <SettingsRow label="Oldest">
                      <span className="text-xs">{new Date(auditInfo.oldestEntry).toLocaleString()}</span>
                    </SettingsRow>
                  )}
                  {auditInfo.retention && (
                    <SettingsRow label="Retention">
                      <span className="text-xs">{auditInfo.retention}</span>
                    </SettingsRow>
                  )}
                </div>
              )}
              <div className="mt-3 pt-3 border-t border-border/50">
                <div className="text-xs text-muted-foreground mb-3">
                  Entries are automatically purged when they exceed the max entries limit or are older than the retention period.
                </div>
                <div className="flex items-center gap-2">
                  <Label className="text-xs text-muted-foreground whitespace-nowrap">Max entries</Label>
                  <Input type="number" value={maxEntries} onChange={e => setMaxEntries(e.target.value)}
                    placeholder="0 = unlimited" className="h-8 text-xs font-mono w-28" />
                  <Button size="sm" className="h-8" onClick={handleSaveAuditMax}>Save</Button>
                  <Button size="sm" variant="destructive" className="h-8" onClick={handlePurge}>Purge All</Button>
                </div>
              </div>
            </div>
          </div>

          {/* Right column */}
          <div className="space-y-7">
            {/* Connect Your Agent */}
            <div>
              <SectionHeader title="Connect Your Agent" description="Your gateway's MCP proxy endpoint." />
              <div className="divide-y divide-border/50">
                <div className="px-3 py-2.5">
                  <div className="text-xs text-muted-foreground mb-1">Proxy Endpoint</div>
                  <div className="text-sm font-mono text-foreground break-all">{proxyEndpoint}</div>
                  <div className="text-[11px] text-muted-foreground mt-1.5">
                    See <a href="#docs" className="text-primary hover:underline">Docs → Framework Guide</a> for connection snippets
                  </div>
                </div>
              </div>
            </div>

            {/* Approval Settings */}
            <div>
              <SectionHeader title="Approval Settings" description="Human-in-the-loop approval configuration." />
              <div className="divide-y divide-border/50">
                <SettingsRow label="Approval TTL" description="Time before unanswered approvals expire">
                  <div className="flex items-center gap-2">
                    <Select value={gw.approvalTtl || '10m'} onValueChange={v => handleRuntimeSave('approvalTtl', v)}>
                      <SelectTrigger className="h-8 text-xs w-24"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        {['1m', '5m', '10m', '30m', '1h', '4h', '24h'].map(v => (
                          <SelectItem key={v} value={v}>{v}</SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    {savedField === 'approvalTtl' && <span className="text-[11px]" style={{ color: 'var(--green)' }}>Saved</span>}
                  </div>
                </SettingsRow>
                <SettingsRow label="Approval Storage" description={<>Set via <code className="font-mono text-[10px] bg-muted px-1 py-0.5 rounded">approval_storage</code> in config.</>}>
                  <SettingsBadge text={gw.approvalStorage || 'memory'} color="var(--muted)" />
                </SettingsRow>
              </div>
            </div>

            {/* Notifications */}
            <div>
              <SectionHeader title="Notifications" description="Webhook endpoints for approvals and alerts." />
              <div className="space-y-4">
                <div>
                  <Label className="text-xs font-medium">Approval Webhook</Label>
                  <div className="text-[11px] text-muted-foreground mb-1.5">Notified when a tool call needs human approval.</div>
                  <div className="flex gap-1.5">
                    <Input value={approvalWebhook} placeholder="https://hooks.slack.com/..."
                      className="h-8 text-xs font-mono flex-1"
                      onChange={e => setApprovalWebhook(e.target.value)} />
                    <Button size="sm" className="h-8" onClick={handleSaveApprovalWebhook}>Save</Button>
                    <Button size="sm" variant="outline" className="h-8" onClick={handleTestWebhook}>Test</Button>
                  </div>
                  {webhookStatus && <div className="text-[11px] mt-1" style={{ color: webhookStatus.startsWith('✕') ? 'var(--red)' : 'var(--green)' }}>{webhookStatus}</div>}
                </div>
                <div className="pt-3 border-t border-border/50">
                  <Label className="text-xs font-medium">Alert Webhook</Label>
                  <div className="text-[11px] text-muted-foreground mb-1.5">Notified when anomalies are detected.</div>
                  <div className="flex gap-1.5">
                    <Input value={alertWebhook} placeholder="https://hooks.slack.com/..."
                      className="h-8 text-xs font-mono flex-1"
                      onChange={e => setAlertWebhook(e.target.value)} />
                    <Button size="sm" className="h-8" onClick={handleSaveAlertWebhook}>Save</Button>
                  </div>
                  {alertWebhookStatus && <div className="text-[11px] mt-1" style={{ color: 'var(--green)' }}>{alertWebhookStatus}</div>}
                </div>
              </div>
            </div>

            {/* Observability */}
            <div>
              <SectionHeader title="Observability" description="Tracing and metrics configuration." />
              <div className="divide-y divide-border/50">
                <SettingsRow label="OTel Tracing" description={<>W3C traceparent from MCP <code className="font-mono text-[10px] bg-muted px-1 py-0.5 rounded">_meta</code>. <a href="#docs" className="text-primary hover:underline">Docs →</a></>}>
                  <div className="flex items-center gap-1.5 text-xs">
                    <span className="w-2 h-2 rounded-full" style={{ background: gw.tracingEnabled ? 'var(--green)' : 'var(--muted)' }} />
                    <span>{gw.tracingEnabled ? 'enabled' : 'disabled'}</span>
                    {gw.tracingEnabled && gw.tracingEndpoint && (
                      <span className="text-muted-foreground font-mono">({gw.tracingEndpoint})</span>
                    )}
                  </div>
                </SettingsRow>
                <SettingsRow label="Prometheus Metrics" description={<>Exposed at <code className="font-mono text-[10px] bg-muted px-1 py-0.5 rounded">/metrics</code>.</>}>
                  <div className="flex items-center gap-1.5 text-xs">
                    <span className="w-2 h-2 rounded-full" style={{ background: gw.metricsEnabled ? 'var(--green)' : 'var(--muted)' }} />
                    <span>{gw.metricsEnabled ? 'enabled' : 'disabled'}</span>
                  </div>
                </SettingsRow>
              </div>
            </div>
          </div>
        </div>

        {/* Platform Connection — collapsed by default */}
        <details className="group mt-8 pt-6 border-t border-border/50">
          <summary className="flex items-center gap-2 cursor-pointer text-sm text-muted-foreground hover:text-foreground transition-colors py-2 list-none [&::-webkit-details-marker]:hidden">
            <Cloud className="w-4 h-4" />
            <span className="font-medium">Platform Connection</span>
            <span className="text-xs">— {platformConnected ? 'Connected' : 'Not connected (standalone mode)'}</span>
            <span className="ml-auto text-xs group-open:rotate-90 transition-transform">▸</span>
          </summary>
          <div className="pt-4 max-w-xl space-y-4">
            {!platformConnected ? (
              <>
                <div className="space-y-3">
                  <div className="text-xs font-semibold text-foreground">Console API (Recall Cloud)</div>
                  <div>
                    <Label className="text-xs">Console API URL</Label>
                    <Input value={connectUrl} placeholder="https://api.controlis.ai" className="h-8 text-xs font-mono mt-1"
                      onChange={e => setConnectUrl(e.target.value)} />
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <Label className="text-xs">Service Token</Label>
                      <Input type="password" value={connectToken} className="h-8 text-xs font-mono mt-1"
                        onChange={e => setConnectToken(e.target.value)} />
                    </div>
                    <div>
                      <Label className="text-xs">Tenant ID</Label>
                      <Input value={connectTenantId} className="h-8 text-xs font-mono mt-1"
                        onChange={e => setConnectTenantId(e.target.value)} />
                    </div>
                  </div>
                  <div>
                    <Label className="text-xs">Console UI URL (optional)</Label>
                    <Input value={connectConsoleUrl} placeholder="http://localhost:8083" className="h-8 text-xs font-mono mt-1"
                      onChange={e => setConnectConsoleUrl(e.target.value)} />
                  </div>
                </div>

                <div className="space-y-3">
                  <div className="text-xs font-semibold text-foreground">Engine (Your Infrastructure)</div>
                  <div>
                    <Label className="text-xs">Engine URL</Label>
                    <Input value={connectEngineUrl} placeholder="http://recall-engine:8084" className="h-8 text-xs font-mono mt-1"
                      onChange={e => setConnectEngineUrl(e.target.value)} />
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <Label className="text-xs">Engine API Key</Label>
                      <Input type="password" value={connectApiKey} className="h-8 text-xs font-mono mt-1"
                        onChange={e => setConnectApiKey(e.target.value)} />
                    </div>
                    <div>
                      <Label className="text-xs">Default Org ID (optional)</Label>
                      <Input value={connectOrgId} className="h-8 text-xs font-mono mt-1"
                        onChange={e => setConnectOrgId(e.target.value)} />
                    </div>
                  </div>
                </div>

                {connectError && <p className="text-xs text-destructive">{connectError}</p>}
                <Button onClick={handleConnect}>Connect</Button>
              </>
            ) : (
              <div className="space-y-2">
                <div className="flex items-center gap-2 text-sm">
                  <span style={{ color: 'var(--green)' }}>✓</span>
                  <span className="font-semibold text-foreground">Connected to {connectUrl}</span>
                </div>
                {connectResult?.engineConnected && (
                  <p className="text-xs" style={{ color: 'var(--green)' }}>Engine connected — two-layer evaluation active</p>
                )}
                {connectResult?.engineWarning && (
                  <p className="text-xs" style={{ color: 'var(--amber)' }}>⚠ {connectResult.engineWarning}</p>
                )}
                {connectResult?.products && connectResult.products.length > 0 && (
                  <div className="pt-3 mt-2 border-t border-border/50">
                    <div className="text-xs font-semibold text-foreground mb-2">Sync to Platform</div>
                    <div className="flex items-center gap-2">
                      <Select value={syncProductId || '__none__'} onValueChange={v => setSyncProductId(v === '__none__' ? '' : v)}>
                        <SelectTrigger className="h-8 text-xs flex-1"><SelectValue placeholder="Select a product..." /></SelectTrigger>
                        <SelectContent>
                          <SelectItem value="__none__" disabled>(select product)</SelectItem>
                          {connectResult.products.map(p => (
                            <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                      <Button size="sm" className="h-8" onClick={handleSync} disabled={syncing || !syncProductId}>
                        {syncing ? 'Syncing...' : 'Sync'}
                      </Button>
                    </div>
                    {syncResult && <p className="text-xs mt-1" style={{ color: 'var(--green)' }}>{syncResult}</p>}
                  </div>
                )}
                {connectResult?.consoleUrl && (
                  <a href={connectResult.consoleUrl} target="_blank" rel="noopener noreferrer"
                    className="text-xs text-primary hover:underline inline-block mt-2">
                    Open Console →
                  </a>
                )}
              </div>
            )}
          </div>
        </details>
      </div>
      {confirmModal}
    </div>
  )
}
