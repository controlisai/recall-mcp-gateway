import { useState, useEffect, useCallback } from 'react'
import { Settings } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { useGatewayStore } from '@/stores/gateway-store'
import { PageHeader } from '@/components/ui/page-header'
import { Button } from '@/components/ui/button'
import {
  saveRuntimeConfig,
  saveWebhookConfig,
  testWebhook,
  fetchAuditInfo,
  saveAuditConfig,
  purgeAudit,
  connectPlatform,
  syncToPlatform,
  type AuditInfo,
} from '@/lib/api'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Fira Code', monospace"

const badge = (text: string, color: string) => (
  <span style={{
    fontSize: '11px', padding: '2px 7px', borderRadius: '3px',
    background: `color-mix(in srgb, ${color} 12%, transparent)`, color,
    fontWeight: 600,
  }}>
    {text}
  </span>
)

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

  useEffect(() => { loadAudit() }, [loadAudit])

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

  const selectStyle: React.CSSProperties = {
    background: 'var(--bg)', border: '1px solid var(--border)', borderRadius: 'var(--radius)',
    color: 'var(--text)', padding: '6px 10px', fontSize: '13px', width: '100%', outline: 'none',
  }

  const inputStyle: React.CSSProperties = {
    ...selectStyle, fontFamily: MONO,
  }

  const fieldLabel: React.CSSProperties = {
    fontSize: '11px', fontWeight: 600, color: 'var(--muted)',
    textTransform: 'uppercase', letterSpacing: '0.05em', marginBottom: '4px', display: 'block',
  }

  const readOnly: React.CSSProperties = {
    fontSize: '13px', color: 'var(--text)', padding: '6px 0',
  }

  return (
    <div className="p-6 space-y-5">
      <PageHeader
        title="Settings"
        icon={<Settings className="w-5 h-5 text-primary" />}
        description="Gateway configuration, notifications, audit storage, and platform connection."
      />

      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px' }}>
        {/* Left column: Configuration */}
        <div className="space-y-5">

          {/* Gateway Mode */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Gateway Mode</h3>
            </div>
            <div className="px-5 pb-5">
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '12px' }}>
                {badge(gw.clusterMode ? 'Cluster (Redis)' : 'Standalone', gw.clusterMode ? 'var(--accent)' : 'var(--muted)')}
              </div>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px' }}>
                <div>
                  <label style={fieldLabel}>Default Action</label>
                  <div style={readOnly}>
                    {badge(gw.defaultAction || 'allow', gw.defaultAction === 'block' ? 'var(--red)' : 'var(--green)')}
                    <span style={{ fontSize: '11px', color: 'var(--muted)', marginLeft: '6px' }}>via Control → Rules</span>
                  </div>
                </div>
                <div>
                  <label style={fieldLabel}>MCP Param Headers</label>
                  <div style={readOnly}>
                    <span style={{ fontSize: '12px', color: 'var(--text)' }}>Auto-generated</span>
                    <span style={{ fontSize: '11px', color: 'var(--muted)', marginLeft: '6px' }}>from x-mcp-header annotations</span>
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* Authentication */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Authentication</h3>
            </div>
            <div className="px-5 pb-5">
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px', marginBottom: '6px' }}>
                <div>
                  <label style={fieldLabel}>Auth Mode</label>
                  <div style={{ fontSize: '13px', color: 'var(--text)', display: 'flex', alignItems: 'center', gap: '6px' }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', background: 'var(--text)' }} />
                    {gw.authMode || 'built-in'}
                  </div>
                </div>
                <div>
                  <label style={fieldLabel}>Secrets</label>
                  <div style={{ fontSize: '12px', color: 'var(--muted)' }}>
                    Approval secret: {gw.approvalSecretConfigured ? badge('configured', 'var(--green)') : <span style={{ color: 'var(--amber)' }}>not set</span>}
                  </div>
                  <div style={{ fontSize: '12px', color: 'var(--muted)' }}>
                    Slack secret: {gw.slackSecretConfigured ? badge('configured', 'var(--green)') : 'not set'}
                  </div>
                </div>
              </div>
              <div>
                {gw.allowedOrigins.length > 0 && (
                  <div style={{ fontSize: '12px', color: 'var(--muted)' }}>
                    Allowed origins: {gw.allowedOrigins.map(o => <span key={o} style={{ fontFamily: MONO, marginRight: '6px' }}>{o}</span>)}
                  </div>
                )}
                {gw.authIssuer && (
                  <div style={{
                    marginTop: '10px', padding: '10px 12px', borderRadius: 'var(--radius)',
                    background: 'var(--bg)', border: '1px solid var(--border)', fontSize: '12px',
                  }}>
                    <div style={{ fontWeight: 600, color: 'var(--text)', marginBottom: '6px' }}>Authorization Server</div>
                    <div style={{ display: 'grid', gridTemplateColumns: '120px 1fr', gap: '4px 12px', color: 'var(--muted)' }}>
                      <span>Issuer:</span><span style={{ fontFamily: MONO, color: 'var(--text)' }}>{gw.authIssuer}</span>
                      {gw.authAudience && <><span>Audience:</span><span style={{ fontFamily: MONO, color: 'var(--text)' }}>{gw.authAudience}</span></>}
                      {gw.authJwksUrl && <><span>JWKS URL:</span><span style={{ fontFamily: MONO, color: 'var(--text)', wordBreak: 'break-all' }}>{gw.authJwksUrl}</span></>}
                      {gw.maxDelegationDepth > 0 && <><span>Max delegation:</span><span style={{ color: 'var(--text)' }}>{gw.maxDelegationDepth}</span></>}
                    </div>
                    <div style={{ fontSize: '10px', color: 'var(--muted)', marginTop: '6px' }}>
                      Configured via <code style={{ fontFamily: MONO }}>auth_server</code> in config file. Requires restart to change.
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* Approval Settings */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Approval Settings</h3>
            </div>
            <div className="px-5 pb-5">
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px' }}>
                <div>
                  <label style={fieldLabel}>
                    Approval TTL{' '}
                    {savedField === 'approvalTtl' && <span style={{ color: 'var(--green)', fontWeight: 400 }}>Saved</span>}
                  </label>
                  <select style={selectStyle} value={gw.approvalTtl || '10m'}
                    onChange={e => handleRuntimeSave('approvalTtl', e.target.value)}>
                    {['1m', '5m', '10m', '30m', '1h', '4h', '24h'].map(v => (
                      <option key={v} value={v}>{v}</option>
                    ))}
                  </select>
                  <div style={{ fontSize: '10px', color: 'var(--muted)', marginTop: '2px' }}>Time before unanswered approvals expire</div>
                </div>
                <div>
                  <label style={fieldLabel}>Approval Storage</label>
                  <div style={readOnly}>{badge(gw.approvalStorage || 'memory', 'var(--muted)')}</div>
                  <div style={{ fontSize: '10px', color: 'var(--muted)' }}>memory or sqlite. Set via <code style={{ fontFamily: MONO }}>approval_storage</code> in config.</div>
                </div>
              </div>
            </div>
          </div>

          {/* Notifications */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Notifications</h3>
            </div>
            <div className="px-5 pb-5 space-y-4">
              <div>
                <label style={fieldLabel}>Approval Webhook</label>
                <div style={{ fontSize: '11px', color: 'var(--muted)', marginBottom: '6px' }}>Notified via Slack, Teams, or any webhook when a tool call needs human approval.</div>
                <div className="flex gap-1.5">
                  <input style={{ ...inputStyle, flex: 1 }} value={approvalWebhook} placeholder="https://hooks.slack.com/..."
                    onChange={e => setApprovalWebhook(e.target.value)} />
                  <Button size="sm" onClick={handleSaveApprovalWebhook}>Save</Button>
                  <Button size="sm" variant="outline" onClick={handleTestWebhook}>Test</Button>
                </div>
                {webhookStatus && <div style={{ fontSize: '11px', color: webhookStatus.startsWith('✕') ? 'var(--red)' : 'var(--green)', marginTop: '4px' }}>{webhookStatus}</div>}
              </div>
              <div>
                <label style={fieldLabel}>Alert Webhook</label>
                <div style={{ fontSize: '11px', color: 'var(--muted)', marginBottom: '6px' }}>Notified when anomalies are detected (PII exposure, rate spikes, off-hours activity).</div>
                <div className="flex gap-1.5">
                  <input style={{ ...inputStyle, flex: 1 }} value={alertWebhook} placeholder="https://hooks.slack.com/..."
                    onChange={e => setAlertWebhook(e.target.value)} />
                  <Button size="sm" onClick={handleSaveAlertWebhook}>Save</Button>
                </div>
                {alertWebhookStatus && <div style={{ fontSize: '11px', color: 'var(--green)', marginTop: '4px' }}>{alertWebhookStatus}</div>}
              </div>
            </div>
          </div>

          {/* Observability */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Observability</h3>
            </div>
            <div className="px-5 pb-5">
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px' }}>
                <div>
                  <label style={fieldLabel}>OTel Tracing</label>
                  <div style={{ fontSize: '13px', color: 'var(--text)', display: 'flex', alignItems: 'center', gap: '6px' }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', background: gw.tracingEnabled ? 'var(--green)' : 'var(--muted)' }} />
                    {gw.tracingEnabled ? 'enabled' : 'disabled'}
                    {gw.tracingEnabled && gw.tracingEndpoint && (
                      <span style={{ fontSize: '12px', color: 'var(--muted)', fontFamily: MONO }}>({gw.tracingEndpoint})</span>
                    )}
                  </div>
                  <div style={{ fontSize: '10px', color: 'var(--muted)', marginTop: '2px' }}>
                    W3C traceparent from MCP <code style={{ fontFamily: MONO }}>_meta</code>. <a href="#docs" style={{ color: 'var(--accent)' }}>Docs →</a>
                  </div>
                </div>
                <div>
                  <label style={fieldLabel}>Prometheus Metrics</label>
                  <div style={{ fontSize: '13px', color: 'var(--text)', display: 'flex', alignItems: 'center', gap: '6px' }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', background: gw.metricsEnabled ? 'var(--green)' : 'var(--muted)' }} />
                    {gw.metricsEnabled ? 'enabled' : 'disabled'}
                  </div>
                  <div style={{ fontSize: '10px', color: 'var(--muted)', marginTop: '2px' }}>
                    Exposed at <code style={{ fontFamily: MONO }}>/metrics</code>. Disable with <code style={{ fontFamily: MONO }}>metrics_enabled: false</code>.
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* Audit Storage */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Audit Storage</h3>
            </div>
            <div className="px-5 pb-5">
              {auditInfo && (
                <div style={{
                  display: 'grid', gridTemplateColumns: '80px 1fr', gap: '4px 12px',
                  fontSize: '13px', color: 'var(--muted)', marginBottom: '12px',
                }}>
                  <span>Storage:</span><span style={{ fontFamily: MONO, color: 'var(--text)' }}>{auditInfo.storage}</span>
                  {auditInfo.path && <><span>Path:</span><span style={{ fontFamily: MONO, color: 'var(--text)' }}>{auditInfo.path}</span></>}
                  <span>Entries:</span><span style={{ color: 'var(--text)' }}>{auditInfo.entryCount}</span>
                  <span>Size:</span><span style={{ color: 'var(--text)' }}>{auditInfo.sizeBytes != null ? `${(auditInfo.sizeBytes / 1024).toFixed(0)} KB` : 'unknown'}</span>
                  {auditInfo.oldestEntry && <><span>Oldest:</span><span style={{ color: 'var(--text)' }}>{new Date(auditInfo.oldestEntry).toLocaleString()}</span></>}
                  {auditInfo.retention && <><span>Retention:</span><span style={{ color: 'var(--text)' }}>{auditInfo.retention}</span></>}
                </div>
              )}
              <div style={{ fontSize: '11px', color: 'var(--muted)', marginBottom: '12px' }}>
                Entries are automatically purged when they exceed the max entries limit or are older than the retention period (checked hourly).
              </div>
              <div className="flex items-center gap-2">
                <span style={{ fontSize: '12px', color: 'var(--muted)' }}>Max entries:</span>
                <input type="number" style={{ ...inputStyle, width: '120px' }} value={maxEntries}
                  onChange={e => setMaxEntries(e.target.value)} placeholder="0 = unlimited" />
                <Button size="sm" onClick={handleSaveAuditMax}>Save</Button>
                <Button size="sm" variant="destructive" onClick={handlePurge}>Purge All</Button>
              </div>
            </div>
          </div>
        </div>

        {/* Right column: Connect Agent + Platform */}
        <div className="space-y-5">

          {/* Connect Your Agent */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Connect Your Agent</h3>
            </div>
            <div className="px-5 pb-5">
              <div style={{
                padding: '12px 16px', borderRadius: 'var(--radius)',
                border: '1px solid var(--border)', background: 'var(--bg)',
              }}>
                <div style={{ fontSize: '12px', color: 'var(--muted)', marginBottom: '6px' }}>Proxy Endpoint</div>
                <div style={{ fontSize: '14px', fontFamily: MONO, color: 'var(--text)', wordBreak: 'break-all' }}>
                  {proxyEndpoint}
                </div>
                <div style={{ fontSize: '11px', color: 'var(--muted)', marginTop: '6px' }}>
                  See <a href="#docs" style={{ color: 'var(--accent)' }}>Docs → Framework Guide</a> for connection snippets
                </div>
              </div>
            </div>
          </div>

          {/* Platform Connection */}
          <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
            <div className="px-5 pt-5 pb-3">
              <h3 className="text-xs font-semibold text-muted-foreground">Platform Connection</h3>
            </div>
            <div className="px-5 pb-5">
              {!platformConnected ? (
                <div style={{
                  padding: '16px', borderRadius: 'var(--radius)',
                  border: '1px solid var(--border)',
                }}>
                  <div style={{ fontSize: '12px', color: 'var(--muted)', marginBottom: '12px' }}>Not connected — standalone mode</div>
                  {/* Console API fields */}
                  <div style={{ fontSize: '11px', fontWeight: 600, color: 'var(--muted)', marginBottom: '8px' }}>Console API (Recall Cloud)</div>
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', marginBottom: '16px' }}>
                    <div>
                      <label style={fieldLabel}>Console API URL</label>
                      <input style={inputStyle} value={connectUrl} placeholder="https://api.controlis.ai"
                        onChange={e => setConnectUrl(e.target.value)} />
                    </div>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '8px' }}>
                      <div>
                        <label style={fieldLabel}>Service Token</label>
                        <input type="password" style={inputStyle} value={connectToken}
                          onChange={e => setConnectToken(e.target.value)} />
                      </div>
                      <div>
                        <label style={fieldLabel}>Tenant ID</label>
                        <input style={inputStyle} value={connectTenantId}
                          onChange={e => setConnectTenantId(e.target.value)} />
                      </div>
                    </div>
                    <div>
                      <label style={fieldLabel}>Console UI URL (optional)</label>
                      <input style={inputStyle} value={connectConsoleUrl} placeholder="http://localhost:8083"
                        onChange={e => setConnectConsoleUrl(e.target.value)} />
                    </div>
                  </div>

                  {/* Engine fields */}
                  <div style={{ fontSize: '11px', fontWeight: 600, color: 'var(--muted)', marginBottom: '8px' }}>Engine (Your Infrastructure)</div>
                  <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', marginBottom: '16px' }}>
                    <div>
                      <label style={fieldLabel}>Engine URL</label>
                      <input style={inputStyle} value={connectEngineUrl} placeholder="http://recall-engine:8084"
                        onChange={e => setConnectEngineUrl(e.target.value)} />
                    </div>
                    <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '8px' }}>
                      <div>
                        <label style={fieldLabel}>Engine API Key</label>
                        <input type="password" style={inputStyle} value={connectApiKey}
                          onChange={e => setConnectApiKey(e.target.value)} />
                      </div>
                      <div>
                        <label style={fieldLabel}>Default Org ID (optional)</label>
                        <input style={inputStyle} value={connectOrgId}
                          onChange={e => setConnectOrgId(e.target.value)} />
                      </div>
                    </div>
                  </div>

                  {/* Benefits note */}
                  <div style={{
                    fontSize: '12px', color: 'var(--muted)', padding: '10px 12px',
                    background: 'var(--bg)', borderRadius: 'var(--radius)', marginBottom: '12px',
                  }}>
                    Your local rules are preserved. Platform adds:
                    <ul style={{ margin: '4px 0 0 16px', padding: 0 }}>
                      <li>Two-layer evaluation (local rules + engine policies)</li>
                      <li>Per-org governance profiles</li>
                      <li>Compliance scoring (0-1000 EWMA)</li>
                      <li>Audit persistence for regulators</li>
                    </ul>
                  </div>

                  {connectError && <div style={{ fontSize: '12px', color: 'var(--red)', marginBottom: '8px' }}>{connectError}</div>}

                  <Button onClick={handleConnect}>Connect</Button>
                </div>
              ) : (
                <div style={{
                  padding: '16px', borderRadius: 'var(--radius)',
                  border: '1px solid color-mix(in srgb, var(--green) 30%, var(--border))',
                }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
                    <span style={{ color: 'var(--green)' }}>✓</span>
                    <span style={{ fontSize: '13px', fontWeight: 600, color: 'var(--text)' }}>Connected to {connectUrl}</span>
                  </div>
                  {connectResult?.engineConnected && (
                    <div style={{ fontSize: '12px', color: 'var(--green)', marginBottom: '4px' }}>
                      Engine connected — two-layer evaluation active
                    </div>
                  )}
                  {connectResult?.engineWarning && (
                    <div style={{ fontSize: '12px', color: 'var(--amber)', marginBottom: '4px' }}>
                      ⚠ {connectResult.engineWarning}
                    </div>
                  )}
                  {/* Sync to Platform */}
                  {connectResult?.products && connectResult.products.length > 0 && (
                    <div style={{ marginTop: '12px', paddingTop: '12px', borderTop: '1px solid var(--border)' }}>
                      <div style={{ fontSize: '11px', fontWeight: 600, color: 'var(--muted)', textTransform: 'uppercase', marginBottom: '6px' }}>
                        Sync to Platform
                      </div>
                      <div style={{ display: 'flex', gap: '6px', alignItems: 'center' }}>
                        <select style={{ ...selectStyle, flex: 1 }} value={syncProductId}
                          onChange={e => setSyncProductId(e.target.value)}>
                          <option value="">Select a product...</option>
                          {connectResult.products.map(p => (
                            <option key={p.id} value={p.id}>{p.name}</option>
                          ))}
                        </select>
                        <Button size="sm" onClick={handleSync} disabled={syncing || !syncProductId}>
                          {syncing ? 'Syncing...' : 'Sync'}
                        </Button>
                      </div>
                      {syncResult && (
                        <div style={{ fontSize: '12px', color: 'var(--green)', marginTop: '6px' }}>{syncResult}</div>
                      )}
                    </div>
                  )}

                  {connectResult?.consoleUrl && (
                    <a href={connectResult.consoleUrl} target="_blank" rel="noopener noreferrer" style={{
                      fontSize: '12px', color: 'var(--accent)', display: 'inline-block', marginTop: '8px',
                    }}>
                      Open Console →
                    </a>
                  )}
                </div>
              )}
            </div>
          </div>
        </div>
      </div>
      {confirmModal}
    </div>
  )
}
