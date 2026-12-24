import { useState, useEffect } from 'react'
import { Check, ArrowRight, Server, Radio, Zap, Shield, Bot, Rocket, Cpu } from 'lucide-react'
import { useGatewayStore } from '@/stores/gateway-store'
import { useFeedStore } from '@/stores/feed-store'
import { fetchRulesConfig, fetchAgentConfigs, fetchProviders } from '@/lib/api'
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
  const [hasProvider, setHasProvider] = useState(false)

  useEffect(() => {
    fetchRulesConfig().then(d => setHasRules((d.rules || []).length > 0)).catch(() => {})
    fetchAgentConfigs().then(d => setHasAgentToken((d.agents || []).some(a => a.hasToken))).catch(() => {})
    fetchProviders().then(d => setHasProvider((d.providers || []).length > 0)).catch(() => {})
  }, [])

  useEffect(() => {
    if (totalCount > 0) {
      fetchRulesConfig().then(d => setHasRules((d.rules || []).length > 0)).catch(() => {})
      fetchAgentConfigs().then(d => setHasAgentToken((d.agents || []).some(a => a.hasToken))).catch(() => {})
      fetchProviders().then(d => setHasProvider((d.providers || []).length > 0)).catch(() => {})
    }
  }, [totalCount])

  const steps: Step[] = [
    { id: 'proxy', label: 'Proxy running', doneLabel: 'Proxy running', done: true, icon: <Radio size={14} /> },
    { id: 'servers', label: 'Connect MCP servers', doneLabel: 'MCP servers connected', done: servers.length > 0, action: { label: 'Add server', hash: '#servers' }, icon: <Server size={14} /> },
    { id: 'calls', label: 'Make your first tool call', doneLabel: 'Tool calls received', done: totalCount > 0, action: { label: 'How to connect', hash: '#docs' }, icon: <Zap size={14} /> },
    { id: 'rule', label: 'Add a governance rule', doneLabel: 'Rules configured', done: hasRules, action: { label: 'Add rule', hash: '#rules' }, icon: <Shield size={14} /> },
    { id: 'agent', label: 'Create an agent with token', doneLabel: 'Agent created', done: hasAgentToken, action: { label: 'Create agent', hash: '#agents' }, icon: <Bot size={14} /> },
    { id: 'provider', label: 'Configure a model provider', doneLabel: 'Model provider configured', done: hasProvider, action: { label: 'Add provider', hash: '#models' }, icon: <Cpu size={14} /> },
  ]

  const doneCount = steps.filter(s => s.done).length
  const allDone = doneCount === steps.length

  if (allDone) return null

  return (
    <div className="px-5 py-6">
      {/* Header — flat, no box */}
      <div className="text-center mb-5">
        <Rocket size={22} className="text-primary mx-auto mb-2" />
        <div className="text-sm font-semibold text-foreground">Getting Started</div>
        <div className="text-xs text-muted-foreground mt-0.5">
          Complete these steps to start monitoring your AI agents
        </div>
        <div className="flex items-center justify-center gap-2 mt-3">
          <div className="w-28 h-1 rounded-full bg-border overflow-hidden">
            <div
              className="h-full rounded-full transition-all duration-500 bg-primary"
              style={{ width: `${(doneCount / steps.length) * 100}%` }}
            />
          </div>
          <span className="text-[11px] font-mono text-muted-foreground">{doneCount}/{steps.length}</span>
        </div>
      </div>

      {/* Steps — flat list, border-b separators */}
      <div className="max-w-sm mx-auto">
        {steps.map((step, i) => (
          <div key={step.id} className={cn(
            "flex items-center gap-3 py-3 text-[13px]",
            i < steps.length - 1 && "border-b border-border/50"
          )}>
            <div className={cn(
              "w-5 h-5 rounded-full shrink-0 flex items-center justify-center",
              step.done
                ? "bg-primary text-primary-foreground"
                : "border border-border text-muted-foreground"
            )}>
              {step.done ? <Check size={11} strokeWidth={3} /> : step.icon}
            </div>
            <span className={cn(
              "flex-1",
              step.done ? "text-muted-foreground/50" : "text-foreground"
            )}>
              {step.done ? step.doneLabel : step.label}
            </span>
            {!step.done && step.action && (
              <a href={step.action.hash}
                className="text-xs text-primary hover:underline inline-flex items-center gap-0.5 whitespace-nowrap">
                {step.action.label} <ArrowRight size={11} />
              </a>
            )}
          </div>
        ))}
      </div>
    </div>
  )
}
