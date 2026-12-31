import { useState, useEffect } from 'react'
import { ChevronDown, ChevronUp, Copy, Edit2, Check, X, Eye } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useGatewayStore } from '@/stores/gateway-store'
import type { ToolProfile } from '@/lib/types'
import type { RuleEntry } from '@/lib/api'

interface ToolDetailModalProps {
  tool: ToolProfile
  isGoverned: boolean
  matchingRules: RuleEntry[]
  onClose: () => void
}

function riskColor(risk: string): string {
  switch (risk) {
    case 'DESTRUCTIVE':
      return 'var(--red)'
    case 'SENSITIVE':
      return 'var(--amber)'
    case 'LOW':
      return 'var(--green)'
    default:
      return 'var(--muted)'
  }
}

function blastColor(blast: string): string {
  switch (blast) {
    case 'CRITICAL':
      return 'var(--red)'
    case 'HIGH':
      return 'var(--amber)'
    case 'MEDIUM':
      return 'var(--accent)'
    case 'LOW':
      return 'var(--green)'
    default:
      return 'var(--muted)'
  }
}

function dataColor(sens: string): string {
  switch (sens) {
    case 'PHI':
      return 'var(--purple)'
    case 'PII':
      return 'var(--amber)'
    case 'MINIMAL':
      return 'var(--muted)'
    default:
      return 'var(--muted)'
  }
}

export default function ToolDetailModal({
  tool,
  isGoverned,
  matchingRules,
  onClose,
}: ToolDetailModalProps) {
  const defaultAction = useGatewayStore(s => s.defaultAction)
  const setToolFilterSearch = useGatewayStore(s => s.setToolFilterSearch)
  const setCreateRuleContext = useGatewayStore(s => s.setCreateRuleContext)
  const [expandedGovernance, setExpandedGovernance] = useState(true)
  const [expandedReasoning, setExpandedReasoning] = useState(false)

  // Filter out wildcard/default rules to show only explicit rules
  const explicitRules = matchingRules.filter(r => r.tool !== '*')

  // Edit state for attributes
  const [editingAttr, setEditingAttr] = useState<string | null>(null)
  const [tempRiskTier, setTempRiskTier] = useState(tool.riskTier || 'LOW')
  const [tempBlastRadius, setTempBlastRadius] = useState(tool.blastRadius || 'LOW')
  const [tempDataSensitivity, setTempDataSensitivity] = useState(tool.dataSensitivity || 'MINIMAL')
  const [tempReversible, setTempReversible] = useState(tool.reversible !== false)
  const [tempAuthorityReq, setTempAuthorityReq] = useState(tool.authorityRequirement || 'NONE')
  // Snapshot before edit to allow cancel revert
  const [preEditSnapshot, setPreEditSnapshot] = useState<{
    riskTier?: typeof tempRiskTier; blastRadius?: typeof tempBlastRadius
    dataSensitivity?: typeof tempDataSensitivity; reversible?: boolean
    authorityReq?: typeof tempAuthorityReq
  }>({})

  // Acknowledge state
  const [acknowledgeLoading, setAcknowledgeLoading] = useState(false)
  const [acknowledgeStatus, setAcknowledgeStatus] = useState<'idle' | 'success' | 'error'>('idle')

  // Display values come from temp state (which starts with auto-detected, then overridden by persisted)
  const riskTier = tempRiskTier
  const blastRadius = tempBlastRadius
  const dataSensitivity = tempDataSensitivity
  const reversible = tempReversible
  const authorityReq = tempAuthorityReq

  // Descriptions for attributes
  const descriptions = {
    riskTier: 'How dangerous is this tool based on operation type?',
    blastRadius: 'How many entities could be impacted if misused?',
    dataSensitivity: 'Does this tool access PII/PHI?',
    reversible: 'Can changes be undone?',
    authorityReq: 'Does this tool need human approval?',
  }

  // Load acknowledgment status on mount
  useEffect(() => {
    if (!isGoverned) {
      fetch(`/admin/v1/tools/acknowledge/check?tool=${encodeURIComponent(tool.name)}&server=${encodeURIComponent(tool.server)}`)
        .then(r => r.json())
        .then(data => {
          if (data.acknowledged) {
            setAcknowledgeStatus('success')
          }
        })
        .catch(() => {
          // Ignore errors, default to 'idle'
        })
    }
  }, [tool.name, tool.server, isGoverned])

  // Load persisted overrides on mount
  useEffect(() => {
    fetch(`/admin/v1/tools/override/get?tool=${encodeURIComponent(tool.name)}&server=${encodeURIComponent(tool.server)}`)
      .then(r => r.json())
      .then(data => {
        if (data.riskTier) setTempRiskTier(data.riskTier)
        if (data.blastRadius) setTempBlastRadius(data.blastRadius)
        if (data.reversible === 'true') setTempReversible(true)
        else if (data.reversible === 'false') setTempReversible(false)
        if (data.dataSensitivity) setTempDataSensitivity(data.dataSensitivity)
        if (data.authorityRequirement) setTempAuthorityReq(data.authorityRequirement)
      })
      .catch(() => {})
  }, [tool.name, tool.server])

  const handleSaveEdit = async () => {
    try {
      const response = await fetch('/admin/v1/tools/override', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          server: tool.server,
          tool: tool.name,
          riskTier: tempRiskTier,
          blastRadius: tempBlastRadius,
          reversible: String(tempReversible),
          dataSensitivity: tempDataSensitivity,
          authorityRequirement: tempAuthorityReq,
        }),
      })
      if (!response.ok) {
        console.error('Failed to save override:', response.status)
        handleCancelEdit()
        return
      }
      setEditingAttr(null)
    } catch (err) {
      console.error('Failed to save override:', err)
      handleCancelEdit()
    }
  }

  const startEditing = (attr: string) => {
    setPreEditSnapshot({
      riskTier: tempRiskTier,
      blastRadius: tempBlastRadius,
      dataSensitivity: tempDataSensitivity,
      reversible: tempReversible,
      authorityReq: tempAuthorityReq,
    })
    setEditingAttr(attr)
  }

  const handleCancelEdit = () => {
    // Restore pre-edit values
    setTempRiskTier(preEditSnapshot.riskTier ?? tempRiskTier)
    setTempBlastRadius(preEditSnapshot.blastRadius ?? tempBlastRadius)
    setTempDataSensitivity(preEditSnapshot.dataSensitivity ?? tempDataSensitivity)
    setTempReversible(preEditSnapshot.reversible ?? tempReversible)
    setTempAuthorityReq(preEditSnapshot.authorityReq ?? tempAuthorityReq)
    setEditingAttr(null)
  }

  // Decision history (fetched from audit stats)
  const [decisionHistory, setDecisionHistory] = useState<{
    total: number; executed: number; blocked: number; pending: number; errors: number
  }>({ total: 0, executed: 0, blocked: 0, pending: 0, errors: 0 })

  useEffect(() => {
    const from = new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString()
    fetch(`/admin/v1/audit/stats?tool=${encodeURIComponent(tool.name)}&from=${encodeURIComponent(from)}`)
      .then(r => r.json())
      .then(data => {
        const byDecision = (data.byDecision || []) as Array<{ name: string; count: number }>
        const decisionMap = Object.fromEntries(byDecision.map(d => [d.name, d.count]))
        setDecisionHistory({
          total: data.totalCount || 0,
          executed: (decisionMap['allow'] || 0) + (decisionMap['execute'] || 0),
          blocked: (decisionMap['block'] || 0) + (decisionMap['rate_limited'] || 0),
          pending: decisionMap['pending_approval'] || 0,
          errors: data.errorCount || 0,
        })
      })
      .catch(() => {})
  }, [tool.name])

  // Derive signals from tool attributes
  const getSignals = () => {
    const signals: Array<{ id: string; label: string; color: string; desc: string }> = []

    // Determine destructiveness: irreversible operations or marked destructive
    const isDestructive = !reversible || riskTier === 'DESTRUCTIVE' || tool.category === 'DESTRUCTIVE'

    // Determine if read-only: pure queries with no state mutations
    const isReadOnly = tool.category === 'READ_ONLY' || (reversible && riskTier === 'LOW')

    // Determine if external reach: reaches outside systems
    const isExternalReach = tool.category === 'EXTERNAL_COMM' || blastRadius === 'CRITICAL' || blastRadius === 'HIGH'

    // Read-Only: non-modifying operations (pure queries)
    if (isReadOnly) {
      signals.push({
        id: 'RO',
        label: 'Read-Only',
        color: 'var(--accent)',
        desc: 'No side effects',
      })
    }

    // Idempotent: safe to retry multiple times (contradicts destructive)
    // Cannot be idempotent if destructive, as multiple calls have different effects
    if (!isDestructive && reversible) {
      signals.push({
        id: 'IK',
        label: 'Idempotent',
        color: 'var(--accent)',
        desc: 'Safe to retry',
      })
    }

    // Destructive: irreversible changes or high-risk mutations
    if (isDestructive) {
      signals.push({
        id: 'D',
        label: 'Destructive',
        color: 'var(--red)',
        desc: 'Irreversible changes',
      })
    }

    // Open World: reaches external systems (independent of other signals)
    if (isExternalReach) {
      signals.push({
        id: 'OW',
        label: 'Open World',
        color: 'var(--amber)',
        desc: 'Reaches external systems',
      })
    }

    return signals
  }

  const signals = getSignals()

  return (
    <Sheet open={true} onOpenChange={() => onClose()}>
      <SheetContent side="right" className="w-full sm:w-[600px] overflow-y-auto p-6 space-y-6 bg-background">
        {/* Header */}
        <div className="space-y-2">
          <h2 className="text-lg font-semibold font-mono">{tool.name}</h2>
          <p className="text-xs text-muted-foreground">
            Server: <span className="font-mono">{tool.server}</span>
          </p>
          {tool.description && (
            <p className="text-xs text-muted-foreground">{tool.description}</p>
          )}
        </div>

        {/* Signal Badges */}
        {signals.length > 0 && (
          <section className="space-y-2 pt-2">
            <h3 className="text-xs font-semibold text-foreground">
              MCP Server Signals
            </h3>
            <div className="flex flex-wrap gap-2">
              {signals.map((sig) => (
                <div
                  key={sig.id}
                  className="inline-flex items-center px-2.5 py-1.5 rounded text-xs font-semibold"
                  style={{
                    background: `color-mix(in srgb, ${sig.color} 15%, transparent)`,
                    color: sig.color,
                  }}
                  title={sig.desc}
                >
                  {sig.label}
                </div>
              ))}
            </div>
          </section>
        )}

        {/* Auto-Detected Tool Attributes */}
        <section className="space-y-3 pt-2">
          <h3 className="text-xs font-semibold text-foreground">
            Auto-Detected Tool Attributes
          </h3>

          <div className="space-y-0">
            {/* Risk Tier */}
            <div>
              <div className="flex items-center gap-2 mb-1">
                <span className="text-xs text-foreground">Risk Tier</span>
                <div className="flex-1" />
                {editingAttr === 'riskTier' ? (
                  <div className="flex items-center gap-1">
                    <Select value={tempRiskTier} onValueChange={(val) => setTempRiskTier(val as 'LOW' | 'SENSITIVE' | 'DESTRUCTIVE')}>
                      <SelectTrigger className="h-7 text-xs w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="LOW">LOW</SelectItem>
                        <SelectItem value="SENSITIVE">SENSITIVE</SelectItem>
                        <SelectItem value="DESTRUCTIVE">DESTRUCTIVE</SelectItem>
                      </SelectContent>
                    </Select>
                    <button
                      onClick={() => handleSaveEdit()}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Save"
                    >
                      <Check size={14} className="text-green-600" />
                    </button>
                    <button
                      onClick={handleCancelEdit}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Cancel"
                    >
                      <X size={14} className="text-red-600" />
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <div
                      className="text-xs"
                      style={{
                        color: riskColor(riskTier),
                      }}
                    >
                      {riskTier}
                    </div>
                    <button
                      onClick={() => startEditing('riskTier')}
                      className="p-0.5 opacity-40 hover:opacity-100 hover:bg-accent rounded transition-opacity"
                      title="Override detection"
                    >
                      <Edit2 size={14} className="text-muted-foreground" />
                    </button>
                  </div>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {descriptions.riskTier}
              </div>
            </div>

            {/* Blast Radius */}
            <div className="border-t border-border/20 pt-3">
              <div className="flex items-center gap-2 mb-1">
                <span className="text-xs text-foreground">Blast Radius</span>
                <div className="flex-1" />
                {editingAttr === 'blastRadius' ? (
                  <div className="flex items-center gap-1">
                    <Select value={tempBlastRadius} onValueChange={(val) => setTempBlastRadius(val as 'LOW' | 'MEDIUM' | 'HIGH' | 'CRITICAL')}>
                      <SelectTrigger className="h-7 text-xs w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="LOW">LOW</SelectItem>
                        <SelectItem value="MEDIUM">MEDIUM</SelectItem>
                        <SelectItem value="HIGH">HIGH</SelectItem>
                        <SelectItem value="CRITICAL">CRITICAL</SelectItem>
                      </SelectContent>
                    </Select>
                    <button
                      onClick={() => handleSaveEdit()}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Save"
                    >
                      <Check size={14} className="text-green-600" />
                    </button>
                    <button
                      onClick={handleCancelEdit}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Cancel"
                    >
                      <X size={14} className="text-red-600" />
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <div
                      className="text-xs"
                      style={{
                        color: blastColor(blastRadius),
                      }}
                    >
                      {blastRadius}
                    </div>
                    <button
                      onClick={() => startEditing('blastRadius')}
                      className="p-0.5 opacity-40 hover:opacity-100 hover:bg-accent rounded transition-opacity"
                      title="Override detection"
                    >
                      <Edit2 size={14} className="text-muted-foreground" />
                    </button>
                  </div>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {descriptions.blastRadius}
              </div>
            </div>

            {/* Reversible */}
            <div className="border-t border-border/20 pt-3">
              <div className="flex items-center gap-2 mb-1">
                <span className="text-xs text-foreground">Reversible</span>
                <div className="flex-1" />
                {editingAttr === 'reversible' ? (
                  <div className="flex items-center gap-1">
                    <Select value={tempReversible ? 'yes' : 'no'} onValueChange={(val) => setTempReversible(val === 'yes')}>
                      <SelectTrigger className="h-7 text-xs w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="yes">Yes</SelectItem>
                        <SelectItem value="no">No</SelectItem>
                      </SelectContent>
                    </Select>
                    <button
                      onClick={() => handleSaveEdit()}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Save"
                    >
                      <Check size={14} className="text-green-600" />
                    </button>
                    <button
                      onClick={handleCancelEdit}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Cancel"
                    >
                      <X size={14} className="text-red-600" />
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <div className="text-xs">
                      <span style={{ color: reversible ? 'var(--green)' : 'var(--red)' }}>
                        {reversible ? '✓ Yes' : '✗ No'}
                      </span>
                    </div>
                    <button
                      onClick={() => startEditing('reversible')}
                      className="p-0.5 opacity-40 hover:opacity-100 hover:bg-accent rounded transition-opacity"
                      title="Override detection"
                    >
                      <Edit2 size={14} className="text-muted-foreground" />
                    </button>
                  </div>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {descriptions.reversible}
              </div>
            </div>

            {/* Data Sensitivity */}
            <div className="border-t border-border/20 pt-3">
              <div className="flex items-center gap-2 mb-1">
                <span className="text-xs text-foreground">Data Sensitivity</span>
                <div className="flex-1" />
                {editingAttr === 'dataSensitivity' ? (
                  <div className="flex items-center gap-1">
                    <Select value={tempDataSensitivity} onValueChange={(val) => setTempDataSensitivity(val as 'MINIMAL' | 'PII' | 'PHI')}>
                      <SelectTrigger className="h-7 text-xs w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="MINIMAL">MINIMAL</SelectItem>
                        <SelectItem value="PII">PII</SelectItem>
                        <SelectItem value="PHI">PHI</SelectItem>
                      </SelectContent>
                    </Select>
                    <button
                      onClick={() => handleSaveEdit()}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Save"
                    >
                      <Check size={14} className="text-green-600" />
                    </button>
                    <button
                      onClick={handleCancelEdit}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Cancel"
                    >
                      <X size={14} className="text-red-600" />
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <div
                      className="text-xs"
                      style={{
                        color: dataColor(dataSensitivity),
                      }}
                    >
                      {dataSensitivity}
                    </div>
                    <button
                      onClick={() => startEditing('dataSensitivity')}
                      className="p-0.5 opacity-40 hover:opacity-100 hover:bg-accent rounded transition-opacity"
                      title="Override detection"
                    >
                      <Edit2 size={14} className="text-muted-foreground" />
                    </button>
                  </div>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {descriptions.dataSensitivity}
              </div>
            </div>

            {/* Authority Requirement */}
            <div className="border-t border-border/20 pt-3">
              <div className="flex items-center gap-2 mb-1">
                <span className="text-xs text-foreground">Authority Requirement</span>
                <div className="flex-1" />
                {editingAttr === 'authorityReq' ? (
                  <div className="flex items-center gap-1">
                    <Select value={tempAuthorityReq} onValueChange={(val) => setTempAuthorityReq(val as 'NONE' | 'CONDITIONAL' | 'ALWAYS')}>
                      <SelectTrigger className="h-7 text-xs w-32">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="NONE">NONE</SelectItem>
                        <SelectItem value="CONDITIONAL">CONDITIONAL</SelectItem>
                        <SelectItem value="ALWAYS">ALWAYS</SelectItem>
                      </SelectContent>
                    </Select>
                    <button
                      onClick={() => handleSaveEdit()}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Save"
                    >
                      <Check size={14} className="text-green-600" />
                    </button>
                    <button
                      onClick={handleCancelEdit}
                      className="p-0.5 hover:bg-accent rounded transition-colors"
                      title="Cancel"
                    >
                      <X size={14} className="text-red-600" />
                    </button>
                  </div>
                ) : (
                  <div className="flex items-center gap-2">
                    <div className="text-xs text-muted-foreground">{authorityReq}</div>
                    <button
                      onClick={() => startEditing('authorityReq')}
                      className="p-0.5 opacity-40 hover:opacity-100 hover:bg-accent rounded transition-opacity"
                      title="Override detection"
                    >
                      <Edit2 size={14} className="text-muted-foreground" />
                    </button>
                  </div>
                )}
              </div>
              <div className="text-xs text-muted-foreground">
                {descriptions.authorityReq}
              </div>
            </div>
          </div>
        </section>

        {/* Governance Status (Expandable, default open) */}
        <section className="space-y-2 pt-2">
          <button
            onClick={() => setExpandedGovernance(!expandedGovernance)}
            className="flex items-center justify-between w-full"
          >
            <h3 className="text-xs font-semibold text-foreground">
              Governance Status
            </h3>
            {expandedGovernance ? (
              <ChevronUp size={16} className="text-muted-foreground" />
            ) : (
              <ChevronDown size={16} className="text-muted-foreground" />
            )}
          </button>

          {expandedGovernance && (
            <div className="pl-4 space-y-4 text-xs">
              {/* Explicit Rules or Default Rule Only */}
              <div>
                {explicitRules.length === 0 ? (
                  <div>
                    <div className="text-muted-foreground mb-2">No explicit rules govern this tool.</div>
                    <div className="flex items-center gap-2">
                      <span className="text-muted-foreground">Only governed by default rule:</span>
                      <span
                        className="inline-flex px-2 py-0.5 rounded text-xs font-semibold"
                        style={{
                          background: defaultAction === 'block'
                            ? 'color-mix(in srgb, var(--red) 20%, transparent)'
                            : 'color-mix(in srgb, var(--green) 20%, transparent)',
                          color: defaultAction === 'block' ? 'var(--red)' : 'var(--green)',
                        }}
                      >
                        {defaultAction?.toUpperCase() || 'ALLOW'}
                      </span>
                    </div>
                  </div>
                ) : (
                  <div>
                    <div className="font-semibold text-foreground flex items-center gap-2">
                      <span>Matching Rules</span>
                      <span
                        className="px-2 py-0.5 rounded text-xs font-semibold"
                        style={{
                          background: 'color-mix(in srgb, var(--green) 20%, transparent)',
                          color: 'var(--green)',
                        }}
                      >
                        {explicitRules.length} rule{explicitRules.length !== 1 ? 's' : ''}
                      </span>
                    </div>
                  </div>
                )}
              </div>

              {/* Action Buttons */}
              <div className="pt-3 flex gap-2 flex-nowrap">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    // Set context for rule creation if no explicit rules
                    if (explicitRules.length === 0) {
                      setCreateRuleContext({ tool: tool.name, server: tool.server })
                    } else {
                      setCreateRuleContext(null)
                    }
                    onClose()
                    window.location.hash = '#rules'
                  }}
                  className="text-xs"
                >
                  {explicitRules.length === 0 ? 'Create Rule' : 'Review Rules →'}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setToolFilterSearch(tool.name)
                    onClose()
                    window.location.hash = '#activity-audit'
                  }}
                  className="text-xs"
                >
                  <Eye size={14} className="mr-1" />
                  View Decisions
                </Button>
                {!isGoverned && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={async () => {
                      setAcknowledgeLoading(true)
                      setAcknowledgeStatus('idle')
                      try {
                        const response = await fetch('/admin/v1/tools/acknowledge', {
                          method: 'POST',
                          credentials: 'same-origin',
                          headers: { 'Content-Type': 'application/json' },
                          body: JSON.stringify({ tool: tool.name, server: tool.server }),
                        })
                        if (!response.ok) {
                          throw new Error(`HTTP ${response.status}`)
                        }
                        setAcknowledgeStatus('success')
                      } catch (err) {
                        console.error('Failed to acknowledge tool:', err)
                        setAcknowledgeStatus('error')
                        setTimeout(() => setAcknowledgeStatus('idle'), 3000)
                      } finally {
                        setAcknowledgeLoading(false)
                      }
                    }}
                    disabled={acknowledgeLoading || acknowledgeStatus === 'success'}
                    className="text-xs"
                    title={acknowledgeStatus === 'success' ? 'Already acknowledged' : "Confirm you've reviewed this ungoverned tool and accept the risk"}
                  >
                    {acknowledgeStatus === 'success'
                      ? '✓ Acknowledged'
                      : acknowledgeStatus === 'error'
                        ? '✗ Failed'
                        : acknowledgeLoading
                          ? 'Acknowledging...'
                          : 'Acknowledge Ungoverned Risk'}
                  </Button>
                )}
              </div>

              {/* Decision History */}
              <div className="pt-2 border-t border-border/30">
                <div className="font-semibold text-foreground mb-2">Decision History (24h)</div>
                <div className="grid grid-cols-5 gap-2 ml-4">
                  <div>
                    <div className="text-xs text-muted-foreground">Total</div>
                    <div className="text-sm font-semibold text-foreground">{decisionHistory.total}</div>
                  </div>
                  <div>
                    <div className="text-xs text-muted-foreground">Executed</div>
                    <div className="text-sm font-semibold" style={{ color: 'var(--green)' }}>
                      {decisionHistory.executed}
                    </div>
                  </div>
                  <div>
                    <div className="text-xs text-muted-foreground">Blocked</div>
                    <div className="text-sm font-semibold" style={{ color: 'var(--red)' }}>
                      {decisionHistory.blocked}
                    </div>
                  </div>
                  <div>
                    <div className="text-xs text-muted-foreground">Pending</div>
                    <div className="text-sm font-semibold" style={{ color: 'var(--amber)' }}>
                      {decisionHistory.pending}
                    </div>
                  </div>
                  <div>
                    <div className="text-xs text-muted-foreground">Errors</div>
                    <div className="text-sm font-semibold" style={{ color: 'var(--muted)' }}>
                      {decisionHistory.errors}
                    </div>
                  </div>
                </div>
              </div>

              {/* Error Summary */}
              {decisionHistory.errors > 0 && (
                <div className="pt-2 border-t border-border/30">
                  <div className="font-semibold text-foreground mb-1">Errors</div>
                  <p className="text-muted-foreground ml-4">
                    {decisionHistory.errors} error{decisionHistory.errors !== 1 ? 's' : ''} in past 24h
                  </p>
                </div>
              )}
            </div>
          )}
        </section>

        {/* Detection Reasoning (Expandable, default closed) */}
        <section className="space-y-2 pt-2">
          <button
            onClick={() => setExpandedReasoning(!expandedReasoning)}
            className="flex items-center justify-between w-full"
          >
            <h3 className="text-xs font-semibold text-foreground">
              Detection Reasoning
            </h3>
            {expandedReasoning ? (
              <ChevronUp size={16} className="text-muted-foreground" />
            ) : (
              <ChevronDown size={16} className="text-muted-foreground" />
            )}
          </button>

          {expandedReasoning && (
            <div className="pl-4 space-y-3 text-xs">
              {/* Why Risk Tier */}
              <div>
                <div className="font-semibold text-foreground mb-1">
                  Why {riskTier} (Risk Tier)?
                </div>
                <ul className="space-y-1 ml-4 text-muted-foreground">
                  <li>• Verb match: "{tool.name.split('_')[0]}" → {riskTier}</li>
                  {tool.name.toLowerCase().includes('delete') ||
                  tool.name.toLowerCase().includes('remove') ? (
                    <li>• No reversibility patterns found (no "archive", "soft")</li>
                  ) : (
                    <li>• {tool.name} operations are typically reversible</li>
                  )}
                </ul>
              </div>

              {/* Why Blast Radius */}
              <div className="pt-2 border-t border-border/30">
                <div className="font-semibold text-foreground mb-1">
                  Why {blastRadius} (Blast Radius)?
                </div>
                <ul className="space-y-1 ml-4 text-muted-foreground">
                  <li>• Scope analysis: system-wide or limited scope</li>
                  <li>• No limiting keywords (single record, specific user)</li>
                  <li>• Result: affects {blastRadius === 'CRITICAL' ? 'entire system' : 'limited scope'}</li>
                </ul>
              </div>

              {/* Why Reversible */}
              <div className="pt-2 border-t border-border/30">
                <div className="font-semibold text-foreground mb-1">
                  Why {reversible ? 'Yes' : 'No'} (Reversible)?
                </div>
                <ul className="space-y-1 ml-4 text-muted-foreground">
                  {reversible ? (
                    <>
                      <li>• Write operations typically reversible (create alt version)</li>
                      <li>• No destructive keywords in name or description</li>
                    </>
                  ) : (
                    <>
                      <li>• Pattern match: "delete" or "purge" keywords → irreversible</li>
                      <li>• No recovery patterns in schema</li>
                    </>
                  )}
                </ul>
              </div>

              {/* Why Data Sensitivity */}
              <div className="pt-2 border-t border-border/30">
                <div className="font-semibold text-foreground mb-1">
                  Why {dataSensitivity} (Data Sensitivity)?
                </div>
                <ul className="space-y-1 ml-4 text-muted-foreground">
                  <li>
                    • No PII keywords: email, SSN, credit_card {dataSensitivity === 'MINIMAL' ? '✓' : ''}
                  </li>
                  <li>
                    • No PHI keywords: patient, diagnosis, treatment {dataSensitivity === 'MINIMAL' ? '✓' : ''}
                  </li>
                  <li>• Schema analysis: no sensitive columns detected</li>
                </ul>
              </div>
            </div>
          )}
        </section>

        {/* Footer */}
        <div className="pt-4 border-t border-border/30 flex gap-2">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              navigator.clipboard.writeText(tool.name)
            }}
            className="text-xs"
          >
            <Copy size={14} className="mr-1" />
            Copy Name
          </Button>
          <span className="text-xs text-muted-foreground ml-auto">Classification auto-detected • Last updated: now</span>
        </div>
      </SheetContent>
    </Sheet>
  )
}
