import { useState, useEffect } from 'react'
import { Check, ArrowRight, Server, Radio, Zap, Shield, Bot, Rocket } from 'lucide-react'
import { useGatewayStore } from '@/stores/gateway-store'
import { useFeedStore } from '@/stores/feed-store'
import { fetchRulesConfig, fetchAgentConfigs } from '@/lib/api'
import { cn } from '@/lib/utils'

interface Step {
  id: string
  label: string
  doneLabel: string
  done: boolean
  action?: { label: string; hash: string }
  icon: React.ReactNode
}

export function OnboardingChecklist() {
  const servers = useGatewayStore(s => s.servers)
  const totalCount = useFeedStore(s => s.totalCount)
  const [hasRules, setHasRules] = useState(false)
  const [hasAgentToken, setHasAgentToken] = useState(false)

  useEffect(() => {
    fetchRulesConfig()
      .then(d => setHasRules((d.rules || []).length > 0))
      .catch(() => {})
    fetchAgentConfigs()
      .then(d => setHasAgentToken((d.agents || []).some(a => a.hasToken)))
      .catch(() => {})
  }, [])

  // Re-check when feed gets entries (rules/agents may have been created)
  useEffect(() => {
    if (totalCount > 0) {
      fetchRulesConfig()
        .then(d => setHasRules((d.rules || []).length > 0))
        .catch(() => {})
      fetchAgentConfigs()
        .then(d => setHasAgentToken((d.agents || []).some(a => a.hasToken)))
        .catch(() => {})
    }
  }, [totalCount])

  const steps: Step[] = [
    {
      id: 'proxy',
      label: 'Proxy running',
      doneLabel: 'Proxy running',
      done: true,
      icon: <Radio size={14} />,
    },
    {
      id: 'servers',
      label: 'Connect MCP servers',
      doneLabel: 'MCP servers connected',
      done: servers.length > 0,
      action: { label: 'Add server', hash: '#servers' },
      icon: <Server size={14} />,
    },
    {
      id: 'calls',
      label: 'Make your first tool call',
      doneLabel: 'Tool calls received',
      done: totalCount > 0,
      action: { label: 'How to connect', hash: '#docs' },
      icon: <Zap size={14} />,
    },
    {
      id: 'rule',
      label: 'Add a governance rule',
      doneLabel: 'Rules configured',
      done: hasRules,
      action: { label: 'Add rule', hash: '#rules' },
      icon: <Shield size={14} />,
    },
    {
      id: 'agent',
      label: 'Create an agent with token',
      doneLabel: 'Agent created',
      done: hasAgentToken,
      action: { label: 'Create agent', hash: '#agents' },
      icon: <Bot size={14} />,
    },
  ]

  const doneCount = steps.filter(s => s.done).length
  const allDone = doneCount === steps.length

  if (allDone) return null

  return (
    <div className="p-5">
      <div className="border border-border rounded-lg p-6 bg-card">
        {/* Header */}
        <div className="text-center mb-5">
          <div className="inline-flex items-center justify-center w-10 h-10 rounded-full bg-primary/10 mb-3">
            <Rocket size={20} className="text-primary" />
          </div>
          <h3 className="text-sm font-semibold text-foreground mb-1">Getting Started</h3>
          <p className="text-xs text-muted-foreground">
            Complete these steps to start monitoring your AI agents
          </p>

          {/* Progress bar */}
          <div className="flex items-center justify-center gap-2 mt-3">
            <div className="w-32 h-1.5 rounded-full bg-muted/30 overflow-hidden">
              <div
                className="h-full rounded-full transition-all duration-500"
                style={{ width: `${(doneCount / steps.length) * 100}%`, background: 'var(--green)' }}
              />
            </div>
            <span className="text-[11px] font-mono text-muted-foreground">
              {doneCount}/{steps.length}
            </span>
          </div>
        </div>

        {/* Steps */}
        <div className="max-w-sm mx-auto divide-y divide-border/50">
          {steps.map(step => (
            <div key={step.id} className="flex items-center gap-3 py-2.5 text-[13px]">
              {/* Circle */}
              <div className={cn(
                "w-6 h-6 rounded-full shrink-0 flex items-center justify-center transition-all duration-200",
                step.done
                  ? "bg-green-500 text-white border-2 border-green-500"
                  : "border-2 border-border text-muted-foreground"
              )}>
                {step.done ? <Check size={12} strokeWidth={3} /> : step.icon}
              </div>

              {/* Label */}
              <span className={cn(
                "flex-1",
                step.done ? "text-muted-foreground line-through" : "text-foreground"
              )}>
                {step.done ? step.doneLabel : step.label}
              </span>

              {/* Action */}
              {!step.done && step.action && (
                <a
                  href={step.action.hash}
                  className="text-xs text-primary hover:underline inline-flex items-center gap-0.5 whitespace-nowrap"
                >
                  {step.action.label} <ArrowRight size={11} />
                </a>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
