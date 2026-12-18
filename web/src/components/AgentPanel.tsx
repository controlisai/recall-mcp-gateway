import { useMemo, useState, useEffect } from 'react'
import { X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useFeedStore } from '@/stores/feed-store'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchAgentConfigs, fetchBaselines, fetchRulesConfig, type AgentConfig, type BaselineEntry, type RuleEntry } from '@/lib/api'

const archDescriptions: Record<string, string> = {
  autonomous: 'Autonomous — M2M, admin approves',
  user_embedded: 'User-embedded — interactive, consent forms',
  delegated: 'Delegated — acting for user',
}

const classColors: Record<string, { bg: string; color: string; label: string }> = {
  read_only: { bg: 'rgba(34,197,94,0.15)', color: 'var(--green)', label: 'READ' },
  write: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)', label: 'WRITE' },
  destructive: { bg: 'rgba(239,68,68,0.15)', color: 'var(--red)', label: 'DELETE' },
  external_comm: { bg: 'rgba(245,158,11,0.15)', color: 'var(--amber)', label: 'EXTERNAL' },
}

interface AgentPanelProps {
  agentId: string
  onClose: () => void
}

export function AgentPanel({ agentId, onClose }: AgentPanelProps) {
  const entries = useFeedStore(s => s.entries)
  const tools = useGatewayStore(s => s.tools)

  const [agentCfg, setAgentCfg] = useState<AgentConfig | null>(null)
  const [baselines, setBaselines] = useState<BaselineEntry[]>([])
  const [rules, setRules] = useState<RuleEntry[]>([])

  useEffect(() => {
    fetchAgentConfigs().then(d => {
      const cfg = d.agents.find(a => a.id === agentId)
      if (cfg) setAgentCfg(cfg)
    }).catch(() => {})
    fetchBaselines().then(d => {
      setBaselines(d.baselines.filter(b => b.agentId === agentId))
    }).catch(() => {})
    fetchRulesConfig().then(d => {
      setRules((d.rules || []).filter(r =>
        r.tool !== '*' && (!r.agents || r.agents.length === 0 || r.agents.includes(agentId))
      ))
    }).catch(() => {})
  }, [agentId])

  const profile = useMemo(() => {
    const agentEntries = entries.filter(e => e.agentId === agentId)
    const count = agentEntries.length
    const lastSeen = agentEntries.length > 0 ? agentEntries[0].timestamp : null

    const toolCounts: Record<string, number> = {}
    let errors = 0
    for (const e of agentEntries) {
      if (e.tool && e.tool !== 'tools/list') {
        toolCounts[e.tool] = (toolCounts[e.tool] || 0) + 1
      }
      if (e.isError || e.decision === 'block') errors++
    }
    const topTools = Object.entries(toolCounts).sort((a, b) => b[1] - a[1]).slice(0, 8)
    return { count, lastSeen, topTools, errors }
  }, [entries, agentId])

  const toolsByServer = useMemo(() => {
    const map = new Map<string, typeof tools>()
    for (const t of tools) {
      const list = map.get(t.server) || []
      list.push(t)
      map.set(t.server, list)
    }
    return map
  }, [tools])

  const archetype = agentCfg?.archetype || 'autonomous'
  const isRestricted = agentCfg?.serverAccessRestricted
  const allowed = agentCfg?.allowedServers || []
  const accessLabel = (!isRestricted && allowed.length === 0)
    ? 'All servers (no restrictions)'
    : allowed.join(', ') || 'No access (restricted)'

  return (
    <>
      <div onClick={onClose} className="fixed inset-0 bg-black/40 z-[100]" />
      <div className="fixed top-0 right-0 bottom-0 w-[420px] bg-card border-l border-border z-[101] flex flex-col shadow-[-4px_0_24px_rgba(0,0,0,0.3)] overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-border shrink-0">
          <h2 className="text-base font-semibold font-mono">{agentId}</h2>
          <Button variant="ghost" size="icon" className="h-7 w-7" onClick={onClose}>
            <X size={16} />
          </Button>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-auto">
          <Section title="Identity">
            <Row label="Agent ID" value={agentId} />
            <Row label="Archetype" value={archDescriptions[archetype] || archetype} />
            <Row label="Auth" value={agentCfg?.hasToken ? 'Bearer token' : 'JWT (external AS)'} />
            {agentCfg?.source && <Row label="Source" value={agentCfg.source} />}
            {agentCfg?.orgId && <Row label="Org" value={agentCfg.orgId} />}
          </Section>

          <Section title="Access Scope">
            <Row label="Access" value={accessLabel} />
          </Section>

          <Section title="Activity">
            <Row label="Total Calls" value={String(profile.count)} />
            <Row label="Last Seen" value={
              profile.lastSeen ? new Date(profile.lastSeen).toLocaleString() : 'Never'
            } />
            {profile.topTools.length > 0 && (
              <Row label="Top Tools" value={
                profile.topTools.map(([t, c]) => `${t} (${c})`).join(', ')
              } />
            )}
          </Section>

          {baselines.length > 0 && (
            <Section title="Baselines">
              {baselines.map(b => {
                const source = b.baseline.baselineSource || (b.baseline.baselineReady ? 'learned' : 'learning')
                return (
                  <Row key={b.tool} label={b.tool}
                    value={`${source} (${b.baseline.sampleCount} observations)`}
                  />
                )
              })}
            </Section>
          )}

          <Section title={`Effective Permissions (${tools.length} tools)`}>
            {Array.from(toolsByServer.entries()).map(([srv, srvTools]) => (
              <div key={srv} className="mb-2.5">
                <div className="text-xs font-semibold mb-1" style={{ color: 'var(--accent)' }}>
                  {srv}
                </div>
                <div className="flex flex-wrap gap-1">
                  {srvTools.map(t => {
                    const lc = t.classification.toLowerCase()
                    const cls = classColors[lc] || { bg: 'rgba(255,255,255,0.06)', color: 'var(--muted)', label: t.classification }
                    const isHigh = ['critical', 'high', 'destructive', 'external_comm', 'write'].includes(lc)
                    return (
                      <span key={t.name} className="inline-flex items-center gap-1 text-[11px] font-mono px-2 py-0.5 rounded border border-border bg-background">
                        {isHigh && <span className="text-[10px]" style={{ color: 'var(--amber)' }}>&#9650;</span>}
                        {t.name}
                        <span className="text-[9px] font-bold px-1 py-px rounded-sm"
                          style={{ background: cls.bg, color: cls.color }}>
                          {cls.label}
                        </span>
                      </span>
                    )
                  })}
                </div>
              </div>
            ))}
          </Section>

          {/* Rules */}
          {rules.length > 0 && (
            <Section title={`Rules (${rules.length})`}>
              {rules.map((r, i) => {
                const actionColors: Record<string, string> = {
                  block: 'var(--red)', rate_limit: 'var(--amber)',
                  require_approval: 'var(--purple)', require_consent: 'var(--purple)',
                  allow: 'var(--green)', hide: 'var(--muted)',
                }
                return (
                  <div key={i} className="flex items-center gap-2 py-1 text-[13px]">
                    <span className="font-mono font-medium text-foreground">{r.tool}</span>
                    {r.server && (
                      <span className="text-xs" style={{ color: 'var(--accent)' }}>{r.server}</span>
                    )}
                    <span className="text-xs font-semibold"
                      style={{ color: actionColors[r.action] || 'var(--text)' }}>
                      {r.action}
                    </span>
                    {r.action === 'rate_limit' && r.rate_limit && (
                      <span className="text-[11px] text-muted-foreground">{r.rate_limit}</span>
                    )}
                  </div>
                )
              })}
            </Section>
          )}

          {/* Platform disclaimer */}
          <div className="px-5 py-4 border-t border-border flex gap-2 items-start">
            <span className="text-muted-foreground text-sm shrink-0 mt-px">&#9201;</span>
            <span className="text-xs text-muted-foreground leading-snug">
              With Recall Platform: trust levels, compliance bands, cross-product governance
            </span>
          </div>
        </div>
      </div>
    </>
  )
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="border-b border-border">
      <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground px-5 pt-3 pb-1.5">
        {title}
      </div>
      <div className="px-5 pb-3">{children}</div>
    </div>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between items-baseline py-1 text-[13px] gap-3 border-b border-border/40 last:border-b-0">
      <span className="text-muted-foreground shrink-0">{label}</span>
      <span className="text-foreground text-right break-all">{value}</span>
    </div>
  )
}
