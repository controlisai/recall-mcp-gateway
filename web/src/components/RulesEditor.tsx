import { useState, useCallback, useEffect, useMemo } from 'react'
import { Scale, ShieldCheck, Ban, Clock } from 'lucide-react'
import { useConfirmModal } from './ConfirmModal'
import { useGatewayStore } from '@/stores/gateway-store'
import { PageHeader } from '@/components/ui/page-header'
import { Button } from '@/components/ui/button'
import {
  fetchRulesConfig,
  fetchAgentConfigs,
  createRule,
  deleteRule,
  type RuleEntry,
  type AgentConfig,
} from '@/lib/api'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Fira Code', monospace"

function actionColor(action: string): string {
  switch (action) {
    case 'block': return 'var(--red)'
    case 'require_approval': return 'var(--purple)'
    case 'require_consent': return 'var(--purple)'
    case 'rate_limit': return 'var(--amber)'
    case 'hide': return 'var(--muted)'
    default: return 'var(--green)'
  }
}

function actionLabel(action: string): string {
  switch (action) {
    case 'require_approval': return 'approval (admin decides)'
    case 'require_consent': return 'consent (user decides)'
    case 'rate_limit': return 'rate limit'
    default: return action
  }
}

interface RuleFormState {
  tool: string
  server: string
  agent: string
  action: string
  reason: string
  rateLimit: string
  notify: string
  retryMethod: string
  statusWebhook: string
  consentTitle: string
  consentDescription: string
  consentFields: string
}

const emptyRuleForm: RuleFormState = {
  tool: '', server: '', agent: '', action: 'allow', reason: '',
  rateLimit: '', notify: '', retryMethod: 'poll', statusWebhook: '',
  consentTitle: '', consentDescription: '', consentFields: '',
}

export function RulesEditor() {
  const defaultAction = useGatewayStore(s => s.defaultAction)
  const toolProfiles = useGatewayStore(s => s.tools)
  const servers = useGatewayStore(s => s.servers)
  const serverNames = useMemo(() => new Set(servers.map(sv => sv.name)), [servers])
  const [rules, setRules] = useState<RuleEntry[]>([])
  const [agents, setAgents] = useState<AgentConfig[]>([])
  const [showForm, setShowForm] = useState(false)
  const [editingIndex, setEditingIndex] = useState<number | null>(null)
  const [form, setForm] = useState<RuleFormState>(emptyRuleForm)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const { confirm: showConfirm, modal: confirmModal } = useConfirmModal()

  const loadData = useCallback(async () => {
    try {
      const [rulesData, agentsData] = await Promise.all([fetchRulesConfig(), fetchAgentConfigs()])
      setRules(rulesData.rules || [])
      setAgents(agentsData.agents || [])
    } catch (e) {
      console.error('Failed to load rules data:', e)
    }
  }, [])

  useEffect(() => { loadData() }, [loadData])

  // Check for prefilled rule from recommendations
  useEffect(() => {
    const prefill = sessionStorage.getItem('prefillRule')
    if (prefill) {
      sessionStorage.removeItem('prefillRule')
      try {
        const data = JSON.parse(prefill)
        setForm(f => ({
          ...f,
          tool: data.tool || '', server: data.server || '',
          action: data.action || 'block', reason: data.reason || '',
        }))
        setShowForm(true)
      } catch { /* ignore */ }
    }
  }, [])

  // Filter out default * rule from table
  const displayRules = useMemo(() =>
    rules.filter(r => r.tool !== '*').map(r => ({ ...r, originalIndex: rules.indexOf(r) })),
    [rules],
  )

  // Unique tools from discovered profiles
  const discoveredTools = useMemo(() => {
    const names = new Set(toolProfiles.map(t => t.name))
    return Array.from(names).sort()
  }, [toolProfiles])

  // Map tool -> server
  const toolServerMap = useMemo(() => {
    const map: Record<string, string> = {}
    for (const t of toolProfiles) map[t.name] = t.server
    return map
  }, [toolProfiles])

  // Get archetype of selected agent
  // All governance actions always visible
  const availableActions = ['allow', 'block', 'rate_limit', 'hide', 'require_consent', 'require_approval']

  const onToolChange = (tool: string) => {
    const server = toolServerMap[tool] || ''
    setForm(f => ({ ...f, tool, server }))
  }

  const resetForm = () => {
    setForm(emptyRuleForm)
    setShowForm(false)
    setEditingIndex(null)
    setError(null)
  }

  const handleEdit = (rule: RuleEntry & { originalIndex: number }) => {
    setForm({
      tool: rule.tool, server: rule.server || '', agent: rule.agents?.[0] || '',
      action: rule.action, reason: rule.reason || '', rateLimit: rule.rate_limit || '',
      notify: rule.notify || '', retryMethod: rule.retryMethod || 'poll',
      statusWebhook: rule.statusWebhook || '',
      consentTitle: rule.consentForm?.title || '', consentDescription: rule.consentForm?.description || '',
      consentFields: rule.consentForm?.fields?.join(', ') || '',
    })
    setEditingIndex(rule.originalIndex)
    setShowForm(true)
    setError(null)
  }

  const handleSubmit = async () => {
    if (!form.tool) return
    try {
      setLoading(true); setError(null)
      const payload: Record<string, unknown> = {
        tool: form.tool,
        action: form.action,
      }
      if (form.server) payload.server = form.server
      if (form.agent) payload.agents = [form.agent]
      if (form.reason) payload.reason = form.reason
      if (form.action === 'rate_limit' && form.rateLimit) payload.rate_limit = form.rateLimit
      if ((form.action === 'require_approval') && form.notify) payload.notify = form.notify
      if (form.action === 'require_approval') {
        payload.retry_method = form.retryMethod
        if (form.statusWebhook) payload.status_webhook = form.statusWebhook
      }
      if (form.action === 'require_consent') {
        const cf: Record<string, unknown> = {}
        if (form.consentTitle) cf.title = form.consentTitle
        if (form.consentDescription) cf.description = form.consentDescription
        if (form.consentFields) cf.fields = form.consentFields.split(',').map(s => s.trim()).filter(Boolean)
        if (Object.keys(cf).length > 0) payload.consent_form = cf
      }
      // If editing, delete old rule first
      if (editingIndex !== null) {
        await deleteRule(editingIndex)
      }
      await createRule(payload as unknown as RuleEntry)
      resetForm()
      await loadData()
    } catch (e) {
      setError(String(e))
    } finally {
      setLoading(false)
    }
  }

  const handleDelete = (index: number) => {
    showConfirm({
      title: 'Delete rule',
      message: 'Delete this rule? This cannot be undone.',
      confirmLabel: 'Delete',
      variant: 'danger',
      onConfirm: async () => {
        try {
          await deleteRule(index)
          await loadData()
        } catch (e) {
          setError(String(e))
        }
      },
    })
  }

  const handleDefaultToggle = async (action: 'allow' | 'block') => {
    try {
      // Find and delete existing * rule, then create new one
      const starIdx = rules.findIndex(r => r.tool === '*')
      if (starIdx >= 0) await deleteRule(starIdx)
      await createRule({ tool: '*', action } as Parameters<typeof createRule>[0])
      await loadData()
    } catch (e) {
      setError(String(e))
    }
  }

  const inputStyle: React.CSSProperties = {
    background: 'var(--bg)', border: '1px solid var(--border)', borderRadius: 'var(--radius)',
    color: 'var(--text)', padding: '6px 10px', fontSize: '13px', width: '100%',
    outline: 'none', fontFamily: MONO,
  }

  const labelStyle: React.CSSProperties = {
    fontSize: '11px', color: 'var(--muted)', marginBottom: '4px', display: 'block',
    textTransform: 'uppercase', letterSpacing: '0.05em', fontWeight: 600,
  }

  // Compute stats
  const blockCount = displayRules.filter(r => r.action === 'block').length
  const approvalCount = displayRules.filter(r => r.action === 'require_approval' || r.action === 'require_consent').length
  const rateLimitCount = displayRules.filter(r => r.action === 'rate_limit').length

  return (
    <div className="p-6 space-y-5">
      <PageHeader
        title="Rules"
        icon={<Scale className="w-5 h-5 text-primary" />}
        description="First-match-wins governance rules. Tools without a matching rule use the default action."
        badge={displayRules.length}
      >
        <Button onClick={() => { resetForm(); setShowForm(true) }}>+ Add Rule</Button>
      </PageHeader>

      {/* Stats toolbar */}
      <div className="rounded-lg bg-card shadow-[0_0_8px_rgba(0,0,0,0.05)] px-5 py-3.5">
        <div className="flex items-center gap-5 text-sm">
          <div className="flex items-center gap-1.5">
            <Scale className="w-4 h-4 text-muted-foreground" />
            <span className="font-bold text-lg">{displayRules.length}</span>
            <span className="text-muted-foreground">rules</span>
          </div>
          <div className="h-5 w-px bg-border" />
          {/* Default action toggle */}
          <div style={{ display: 'flex', gap: '0', borderRadius: 'var(--radius)', overflow: 'hidden', border: '1px solid var(--border)' }}>
            <button onClick={() => handleDefaultToggle('allow')} style={{
              padding: '3px 12px', fontSize: '11px', fontWeight: 600, cursor: 'pointer', border: 'none',
              background: defaultAction === 'allow' ? 'color-mix(in srgb, var(--green) 20%, transparent)' : 'transparent',
              color: defaultAction === 'allow' ? 'var(--green)' : 'var(--muted)',
            }}>
              Allow
            </button>
            <button onClick={() => handleDefaultToggle('block')} style={{
              padding: '3px 12px', fontSize: '11px', fontWeight: 600, cursor: 'pointer', border: 'none',
              borderLeft: '1px solid var(--border)',
              background: defaultAction === 'block' ? 'color-mix(in srgb, var(--red) 20%, transparent)' : 'transparent',
              color: defaultAction === 'block' ? 'var(--red)' : 'var(--muted)',
            }}>
              Block
            </button>
          </div>
          <span className="text-xs text-muted-foreground">Default: {defaultAction || 'allow'}</span>
          {blockCount > 0 && (
            <>
              <div className="h-5 w-px bg-border" />
              <div className="flex items-center gap-1.5">
                <Ban className="w-3.5 h-3.5 text-muted-foreground" />
                <span className="font-semibold" style={{ color: 'var(--red)' }}>{blockCount}</span>
                <span className="text-muted-foreground">blocked</span>
              </div>
            </>
          )}
          {approvalCount > 0 && (
            <>
              <div className="h-5 w-px bg-border" />
              <div className="flex items-center gap-1.5">
                <ShieldCheck className="w-3.5 h-3.5 text-muted-foreground" />
                <span className="font-semibold" style={{ color: 'var(--purple)' }}>{approvalCount}</span>
                <span className="text-muted-foreground">approval</span>
              </div>
            </>
          )}
          {rateLimitCount > 0 && (
            <>
              <div className="h-5 w-px bg-border" />
              <div className="flex items-center gap-1.5">
                <Clock className="w-3.5 h-3.5 text-muted-foreground" />
                <span className="font-semibold" style={{ color: 'var(--amber)' }}>{rateLimitCount}</span>
                <span className="text-muted-foreground">rate limited</span>
              </div>
            </>
          )}
        </div>
      </div>

      {/* Add rule form */}
      {showForm && (
        <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)] border border-border p-5">
          {/* Row 1: Tool, Server, Agent */}
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '12px', marginBottom: '12px' }}>
            <div>
              <label style={labelStyle}>Tool</label>
              <select style={inputStyle} value={form.tool} onChange={e => onToolChange(e.target.value)}>
                <option value="">Select tool...</option>
                {discoveredTools.map(t => (
                  <option key={t} value={t}>{t}</option>
                ))}
              </select>
            </div>
            <div>
              <label style={labelStyle}>Server</label>
              <input style={{ ...inputStyle, opacity: 0.7 }} value={form.server} readOnly
                placeholder="Auto-filled from tool" />
            </div>
            <div>
              <label style={labelStyle}>Agent (optional)</label>
              <select style={inputStyle} value={form.agent}
                onChange={e => setForm(f => ({ ...f, agent: e.target.value }))}>
                <option value="">All agents</option>
                {agents.map(a => (
                  <option key={a.id} value={a.id}>{a.id}</option>
                ))}
              </select>
            </div>
          </div>

          {/* Row 2: Action + conditional fields */}
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 2fr', gap: '12px', marginBottom: '12px' }}>
            <div>
              <label style={labelStyle}>Action</label>
              <select style={inputStyle} value={form.action}
                onChange={e => setForm(f => ({ ...f, action: e.target.value }))}>
                {availableActions.map(a => (
                  <option key={a} value={a}>{actionLabel(a)}</option>
                ))}
              </select>
            </div>
            <div>
              <label style={labelStyle}>Reason (optional)</label>
              <input style={inputStyle} value={form.reason} placeholder="Why this rule exists"
                onChange={e => setForm(f => ({ ...f, reason: e.target.value }))} />
            </div>
          </div>

          {/* Rate limit fields */}
          {form.action === 'rate_limit' && (
            <div style={{ marginBottom: '12px' }}>
              <label style={labelStyle}>Rate Limit (e.g., 10/m, 100/h, 5/s)</label>
              <input style={{ ...inputStyle, maxWidth: '200px' }} value={form.rateLimit}
                placeholder="10/m"
                onChange={e => setForm(f => ({ ...f, rateLimit: e.target.value }))} />
            </div>
          )}

          {/* Approval fields */}
          {form.action === 'require_approval' && (
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: '12px', marginBottom: '12px' }}>
              <div>
                <label style={labelStyle}>Notify Webhook</label>
                <input style={inputStyle} value={form.notify} placeholder="https://..."
                  onChange={e => setForm(f => ({ ...f, notify: e.target.value }))} />
              </div>
              <div>
                <label style={labelStyle}>Retry Method</label>
                <select style={inputStyle} value={form.retryMethod}
                  onChange={e => setForm(f => ({ ...f, retryMethod: e.target.value }))}>
                  <option value="poll">Poll (client polls)</option>
                  <option value="callback">Callback (status webhook)</option>
                </select>
              </div>
              {form.retryMethod === 'callback' && (
                <div>
                  <label style={labelStyle}>Status Webhook</label>
                  <input style={inputStyle} value={form.statusWebhook}
                    onChange={e => setForm(f => ({ ...f, statusWebhook: e.target.value }))} />
                </div>
              )}
            </div>
          )}

          {/* Consent fields */}
          {form.action === 'require_consent' && (
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '12px' }}>
              <div>
                <label style={labelStyle}>Consent Title</label>
                <input style={inputStyle} value={form.consentTitle} placeholder="Confirm action"
                  onChange={e => setForm(f => ({ ...f, consentTitle: e.target.value }))} />
              </div>
              <div>
                <label style={labelStyle}>Consent Description</label>
                <input style={inputStyle} value={form.consentDescription} placeholder="This action will..."
                  onChange={e => setForm(f => ({ ...f, consentDescription: e.target.value }))} />
              </div>
            </div>
          )}

          {error && <div style={{ fontSize: '12px', color: 'var(--red)', marginBottom: '8px' }}>{error}</div>}

          <div style={{ display: 'flex', gap: '8px' }}>
            <Button onClick={handleSubmit} disabled={loading}>
              {editingIndex !== null ? 'Update Rule' : 'Create Rule'}
            </Button>
            <Button variant="outline" onClick={resetForm}>Cancel</Button>
          </div>
        </div>
      )}

      {/* Rules table */}
      {displayRules.length > 0 ? (
        <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)]">
          {/* Table header */}
          <div className="grid text-[10px] font-medium text-muted-foreground/60 uppercase tracking-wider px-5 py-3" style={{
            gridTemplateColumns: '22% 16% 16% 16% 1fr 60px',
          }}>
            <span>Tool</span>
            <span>Action</span>
            <span>Server</span>
            <span>Agent</span>
            <span>Reason</span>
            <span></span>
          </div>

          {/* Table rows */}
          {displayRules.map((rule, i) => (
            <RuleRow key={i} rule={rule} index={rule.originalIndex} onDelete={handleDelete} onEdit={handleEdit} toolNames={discoveredTools} serverNames={serverNames} />
          ))}
        </div>
      ) : (
        <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)] py-10 text-center text-sm text-muted-foreground">
          No rules configured — click + Add Rule to create your first.
        </div>
      )}
      {confirmModal}
    </div>
  )
}

function RuleRow({ rule, index, onDelete, onEdit, toolNames, serverNames }: {
  rule: RuleEntry & { originalIndex: number }
  index: number
  onDelete: (index: number) => void
  onEdit: (rule: RuleEntry & { originalIndex: number }) => void
  toolNames: string[]
  serverNames: Set<string>
}) {
  const [hovered, setHovered] = useState(false)
  const color = actionColor(rule.action)
  const agentDisplay = rule.agents?.length ? rule.agents.join(', ') : 'all'

  return (
    <div
      className="border-t border-border hover:bg-muted/30 transition-colors px-5 py-3.5"
      style={{
        display: 'grid',
        gridTemplateColumns: '22% 16% 16% 16% 1fr 60px',
        alignItems: 'center',
        fontSize: '13px',
      }}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      {/* Tool */}
      <span style={{ overflow: 'hidden' }}>
        <span style={{ fontFamily: MONO, color: 'var(--text)', display: 'block', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
          {rule.tool}
        </span>
        {rule.tool.includes('*') && (() => {
          const pattern = new RegExp('^' + rule.tool.replace(/\*/g, '.*') + '$')
          const count = toolNames.filter(t => pattern.test(t)).length
          return count > 0 ? <span style={{ fontSize: '10px', color: 'var(--muted)' }}>{count} tool{count !== 1 ? 's' : ''}</span> : null
        })()}
      </span>

      {/* Action badge */}
      <span>
        <span style={{
          display: 'inline-block', padding: '2px 8px', borderRadius: '3px', fontSize: '11px',
          fontWeight: 600, fontFamily: MONO,
          background: `color-mix(in srgb, ${color} 15%, transparent)`, color,
        }}>
          {actionLabel(rule.action)}
        </span>
        {rule.action === 'rate_limit' && rule.rate_limit && (
          <span style={{ fontSize: '10px', color: 'var(--muted)', marginLeft: '4px', fontFamily: MONO }}>
            {rule.rate_limit}
          </span>
        )}
      </span>

      {/* Server */}
      <span style={{
        color: rule.server ? (rule.server && !serverNames.has(rule.server) ? 'var(--amber)' : 'var(--accent)') : 'var(--muted)',
        fontSize: '12px',
        fontFamily: MONO, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
      }} title={rule.server && !serverNames.has(rule.server) ? 'Server no longer exists' : undefined}>
        {rule.server || 'all'}
        {rule.server && !serverNames.has(rule.server) && (
          <span style={{ fontSize: '10px', color: 'var(--amber)', marginLeft: '4px' }}>⚠</span>
        )}
      </span>

      {/* Agent */}
      <span style={{
        color: rule.agents?.length ? 'var(--text)' : 'var(--muted)', fontSize: '12px',
        fontFamily: MONO, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
      }}>
        {agentDisplay}
      </span>

      {/* Reason */}
      <span style={{
        color: 'var(--muted)', fontSize: '12px',
        overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
      }}>
        {rule.reason || ''}
      </span>

      {/* Actions */}
      <span style={{ display: 'flex', gap: '4px', justifyContent: 'flex-end' }}>
        {hovered && (
          <>
            <button onClick={() => onEdit(rule)} style={{
              padding: '2px 8px', borderRadius: 'var(--radius)', fontSize: '11px',
              background: 'transparent', color: 'var(--muted)', border: '1px solid var(--border)',
              cursor: 'pointer', fontWeight: 500,
            }}>
              edit
            </button>
            <button onClick={() => onDelete(index)} style={{
              padding: '2px 8px', borderRadius: 'var(--radius)', fontSize: '11px',
              background: 'color-mix(in srgb, var(--red) 10%, transparent)',
              color: 'var(--red)', border: '1px solid color-mix(in srgb, var(--red) 30%, transparent)',
              cursor: 'pointer', fontWeight: 500,
            }}>
              ✕
            </button>
          </>
        )}
      </span>
    </div>
  )
}
