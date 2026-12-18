import { useState, useCallback, useEffect } from 'react'
import { Activity, ClockArrowDown, Link2 } from 'lucide-react'
import { useFeedStore } from '@/stores/feed-store'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchSequences, assertWorkflow, type SequenceAlert } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { StatsStrip } from './StatsStrip'
import { FeedList } from './FeedList'
import { ContextDrawer } from './ContextDrawer'
import { AuditHistory } from './AuditHistory'
import { AgentPanel } from './AgentPanel'

type SubTab = 'live' | 'audit' | 'sequences'

export function ActivityPage() {
  const [subTab, setSubTab] = useState<SubTab>('live')
  const [drawerCollapsed, setDrawerCollapsed] = useState(false)
  const [selectedAgent, setSelectedAgent] = useState<string | null>(null)
  const [toolSearch, setToolSearch] = useState<string | null>(null)
  const toggleDrawer = useCallback(() => setDrawerCollapsed(c => !c), [])
  const totalCount = useFeedStore(s => s.totalCount)
  const [sequences, setSequences] = useState<SequenceAlert[]>([])
  const [dismissedSeqs, setDismissedSeqs] = useState<Set<number>>(new Set())

  useEffect(() => {
    const load = () => { fetchSequences().then(d => setSequences(d.sequences || [])).catch(() => {}) }
    load()
    const interval = setInterval(load, 15000)
    return () => clearInterval(interval)
  }, [])

  const visibleSeqs = sequences.filter((s, i) => !dismissedSeqs.has(i) && !s.asserted)

  return (
    <div className="flex flex-col h-full">
      <StatsStrip />
      {/* Sub-tab bar */}
      <div className="flex items-center border-b border-border px-5 shrink-0 bg-card">
        <SubTabButton active={subTab === 'live'} onClick={() => setSubTab('live')}>
          <Activity size={14} />
          Live{totalCount > 0 && <span className="text-[11px] font-semibold ml-0.5 text-muted-foreground">({totalCount})</span>}
        </SubTabButton>
        <SubTabButton active={subTab === 'audit'} onClick={() => setSubTab('audit')}>
          <ClockArrowDown size={14} />
          Audit History
        </SubTabButton>
        <SubTabButton active={subTab === 'sequences'} onClick={() => setSubTab('sequences')}>
          <Link2 size={14} />
          Sequences{visibleSeqs.length > 0 && <span className="text-[11px] font-semibold ml-0.5" style={{ color: 'var(--red)' }}>({visibleSeqs.length})</span>}
        </SubTabButton>

        <div className="flex-1" />

        {/* Drawer toggle (only on Live) */}
        {subTab === 'live' && (
          <button
            onClick={toggleDrawer}
            title="Toggle context drawer (])"
            className="text-[11px] px-2 py-1 rounded-md border border-border bg-transparent text-muted-foreground cursor-pointer flex items-center gap-1 hover:text-foreground transition-colors"
          >
            {drawerCollapsed ? 'Show' : 'Hide'} panel
            <kbd className="text-[10px] px-1 rounded border border-border text-muted-foreground font-mono">]</kbd>
          </button>
        )}
      </div>

      {/* Content */}
      <div className="flex-1 min-h-0 flex overflow-hidden">
        {subTab === 'live' ? (
          <>
            <div className="flex-1 min-w-0 flex flex-col">
              <FeedList searchOverride={toolSearch} onAgentClick={setSelectedAgent} />
            </div>
            <ContextDrawer collapsed={drawerCollapsed} onToggle={toggleDrawer} onAgentClick={setSelectedAgent} onToolClick={name => setToolSearch(name)} />
          </>
        ) : subTab === 'audit' ? (
          <div className="flex-1 min-w-0">
            <AuditHistory />
          </div>
        ) : (
          <div className="flex-1 min-w-0 overflow-auto">
            <SequencesList sequences={sequences} visibleSeqs={visibleSeqs}
              onAssert={async (agent, tools) => { await assertWorkflow(agent, tools); fetchSequences().then(d => setSequences(d.sequences || [])) }}
              onDismiss={i => setDismissedSeqs(prev => new Set(prev).add(i))}
              getIndex={seq => sequences.indexOf(seq)}
            />
          </div>
        )}
      </div>

      {/* Agent profile panel */}
      {selectedAgent && (
        <AgentPanel agentId={selectedAgent} onClose={() => setSelectedAgent(null)} />
      )}
    </div>
  )
}

const patternColor: Record<string, string> = {
  data_exfiltration: 'var(--red)', bulk_delete: 'var(--red)', privilege_escalation: 'var(--amber)',
}
const classLabels: Record<string, string> = {
  READ_ONLY: 'READ', WRITE: 'WRITE', DESTRUCTIVE: 'DELETE',
  EXTERNAL_COMM: 'EXT', CODE_EXECUTION: 'EXEC', DATA_TRANSFER: 'XFER',
}
const classColors: Record<string, string> = {
  READ_ONLY: 'var(--muted)', WRITE: 'var(--amber)', DESTRUCTIVE: 'var(--red)',
  EXTERNAL_COMM: 'var(--purple)', CODE_EXECUTION: 'var(--red)', DATA_TRANSFER: 'var(--amber)',
}

function SequencesList({ sequences, visibleSeqs, onAssert, onDismiss, getIndex }: {
  sequences: SequenceAlert[]
  visibleSeqs: SequenceAlert[]
  onAssert: (agent: string, tools: string[]) => void
  onDismiss: (index: number) => void
  getIndex: (seq: SequenceAlert) => number
}) {
  const tools = useGatewayStore(s => s.tools)
  const toolClassMap = Object.fromEntries(tools.map(t => [t.name, t.classification]))

  if (visibleSeqs.length === 0) {
    return (
      <div className="text-center py-16 px-5">
        <Link2 size={32} strokeWidth={1} className="text-muted-foreground opacity-30 mx-auto mb-3" />
        <div className="text-[13px] text-muted-foreground">No suspicious sequences detected</div>
        <div className="text-xs text-muted-foreground opacity-70 mt-1">
          Patterns are monitored as agents use tools — data exfiltration, bulk deletes, and privilege escalation
        </div>
      </div>
    )
  }

  return (
    <div className="px-5">
      <div className="py-3 pb-2 text-[11px] text-muted-foreground">
        {visibleSeqs.length} suspicious {visibleSeqs.length === 1 ? 'pattern' : 'patterns'} detected
        {sequences.filter(s => s.asserted).length > 0 && (
          <span> · {sequences.filter(s => s.asserted).length} marked legitimate</span>
        )}
      </div>
      {visibleSeqs.map((seq) => {
        const idx = getIndex(seq)
        const color = patternColor[seq.pattern] || 'var(--accent)'
        return (
          <div key={idx} className="py-3 pl-3 border-b border-border"
            style={{ borderLeft: `3px solid ${color}` }}>
            {/* Pattern + agent */}
            <div className="flex items-center gap-1.5 mb-1">
              <span className="text-[13px] font-medium capitalize" style={{ color }}>
                {seq.pattern.replace(/_/g, ' ')}
              </span>
              <span className="text-[11px] text-muted-foreground font-mono">{seq.agent}</span>
              <span className="text-[10px] text-muted-foreground ml-auto">
                {seq.count}× detected
              </span>
            </div>

            {/* Tool flow with classification badges */}
            <div className="flex items-center gap-1 flex-wrap mb-1.5">
              {seq.tools.map((tool, i) => {
                const cls = toolClassMap[tool] || 'READ_ONLY'
                const clsLabel = classLabels[cls] || cls
                const clsColor = classColors[cls] || 'var(--muted)'
                return (
                  <span key={i} className="inline-flex items-center gap-1">
                    {i > 0 && <span className="text-muted-foreground text-[11px]">→</span>}
                    <span className="inline-flex items-center gap-1 text-[11px] font-mono px-1.5 py-0.5 rounded-sm border border-border bg-background text-foreground">
                      {tool}
                      <span className="text-[9px] font-bold px-1 py-px rounded-sm"
                        style={{
                          background: `color-mix(in srgb, ${clsColor} 15%, transparent)`,
                          color: clsColor,
                        }}>
                        {clsLabel}
                      </span>
                    </span>
                  </span>
                )
              })}
            </div>

            {/* Message */}
            {seq.message && (
              <div className="text-[11px] text-muted-foreground mb-1.5">{seq.message}</div>
            )}

            {/* Actions */}
            <div className="flex gap-1.5">
              <Button variant="outline" size="sm" onClick={() => onAssert(seq.agent, seq.tools)}
                className="text-xs font-medium" style={{ color: 'var(--green)', borderColor: 'color-mix(in srgb, var(--green) 30%, transparent)' }}>
                Mark as Legitimate
              </Button>
              <Button variant="outline" size="sm" onClick={() => onDismiss(idx)}
                className="text-xs text-muted-foreground">
                Dismiss
              </Button>
            </div>
          </div>
        )
      })}
    </div>
  )
}

function SubTabButton({
  active, onClick, children,
}: {
  active: boolean; onClick: () => void; children: React.ReactNode
}) {
  return (
    <button
      onClick={onClick}
      className={`inline-flex items-center gap-1.5 px-4 py-3 text-sm font-medium border-b-2 cursor-pointer transition-colors bg-transparent border-0 ${
        active
          ? 'text-foreground border-b-primary font-semibold'
          : 'text-muted-foreground border-b-transparent hover:text-foreground'
      }`}
    >
      {children}
    </button>
  )
}
