import { useState, useEffect, useCallback } from 'react'
import { useGatewayStore } from '@/stores/gateway-store'
import {
  fetchAgentConfigs,
  fetchRulesConfig,
  fetchInsights,
  fetchProviders,
  fetchAliases,
  fetchModelUsageSummary,
  type AgentConfig,
  type RuleEntry,
  type CompliancePreview,
  type ProviderConfig,
  type ModelAlias,
  type ModelUsageSummary,
} from '@/lib/api'
import type { PageId } from '@/lib/types'

export interface PageStats {
  items: StatItem[]
  trailing?: { defaultAction: string }
  variant?: 'compact' | 'detailed'
}

export interface StatItem {
  /** Lucide icon name — rendered by PageStatsStrip */
  icon?: string
  label: string
  value: string | number
  color?: string
  description?: string
}

interface StatsData {
  agents: AgentConfig[]
  rules: RuleEntry[]
  compliance: CompliancePreview | null
}

interface ModelStatsData {
  providers: ProviderConfig[]
  aliases: ModelAlias[]
  summary: ModelUsageSummary | null
}

export function usePageStats(page: PageId): PageStats | null {
  const servers = useGatewayStore(s => s.servers)
  const tools = useGatewayStore(s => s.tools)
  const defaultAction = useGatewayStore(s => s.defaultAction)

  const [data, setData] = useState<StatsData>({ agents: [], rules: [], compliance: null })
  const [modelData, setModelData] = useState<ModelStatsData>({ providers: [], aliases: [], summary: null })

  const needsData = page === 'servers' || page === 'agents' || page === 'rules' || page === 'insights'
  const needsModelData = page === 'models'

  const loadData = useCallback(async () => {
    if (!needsData) return
    try {
      const [agentsRes, rulesRes, insightsRes] = await Promise.all([
        fetchAgentConfigs(),
        fetchRulesConfig(),
        fetchInsights().catch(() => ({ compliancePreview: null })),
      ])
      setData({
        agents: agentsRes.agents || [],
        rules: rulesRes.rules || [],
        compliance: (insightsRes as { compliancePreview?: CompliancePreview }).compliancePreview || null,
      })
    } catch { /* ignore */ }
  }, [needsData])

  const loadModelData = useCallback(async () => {
    if (!needsModelData) return
    try {
      const [providersRes, aliasesRes, summaryRes] = await Promise.all([
        fetchProviders(),
        fetchAliases(),
        fetchModelUsageSummary(),
      ])
      setModelData({
        providers: providersRes.providers || [],
        aliases: aliasesRes.aliases || [],
        summary: summaryRes,
      })
    } catch { /* ignore */ }
  }, [needsModelData])

  useEffect(() => {
    loadData()
    if (!needsData) return
    const interval = setInterval(loadData, 15000)
    return () => clearInterval(interval)
  }, [loadData, needsData])

  useEffect(() => {
    loadModelData()
    if (!needsModelData) return
    const interval = setInterval(loadModelData, 15000)
    return () => clearInterval(interval)
  }, [loadModelData, needsModelData])

  if (page === 'activity' || page === 'settings' || page === 'docs') {
    return null
  }

  const { agents, rules, compliance } = data

  switch (page) {
    case 'servers': {
      const connectedCount = servers.filter(s => s.status === 'connected').length
      const totalTools = tools.length
      const highRisk = tools.filter(t => t.riskLevel === 'HIGH' || t.riskLevel === 'CRITICAL')
      const governed = highRisk.filter(t => {
        return rules.some(r => {
          if (r.tool === '*') return false
          return r.tool === t.name
        })
      })
      const items: StatItem[] = [
        { icon: 'server', label: 'servers', value: servers.length, description: 'Upstream MCP servers' },
        { icon: 'plug', label: 'connected', value: connectedCount, color: connectedCount > 0 ? 'var(--green)' : undefined, description: 'Active server connections' },
        { icon: 'wrench', label: 'tools', value: totalTools, description: 'Discovered tools across all servers' },
      ]
      if (highRisk.length > 0) {
        items.push({ icon: 'shield', label: 'high-risk governed', value: `${governed.length}/${highRisk.length}`, description: 'HIGH/CRITICAL tools with governance rules' })
      }
      return { items, variant: 'detailed' }
    }

    case 'agents': {
      const realAgents = agents.filter(a => a.id !== 'system' && a.id !== 'unauthorized' && a.id !== 'anonymous')
      const healthyCount = realAgents.filter(a => a.complianceBand === 'HEALTHY').length
      const atRiskCount = realAgents.filter(a => a.complianceBand === 'AT_RISK' || a.complianceBand === 'CRITICAL').length
      const authCount = realAgents.filter(a => a.hasToken || a.authMethod === 'jwt').length
      return {
        items: [
          { icon: 'bot', label: 'agents', value: realAgents.length, description: 'Registered agents' },
          { icon: 'shield-check', label: 'healthy', value: healthyCount, color: healthyCount > 0 ? 'var(--green)' : undefined, description: 'Agents with HEALTHY governance band' },
          { icon: 'alert-triangle', label: 'at risk', value: atRiskCount, color: atRiskCount > 0 ? 'var(--red)' : undefined, description: 'Agents with AT_RISK or CRITICAL band' },
          { icon: 'key-round', label: 'authenticated', value: authCount, color: authCount > 0 ? 'var(--green)' : undefined, description: 'Agents with token or JWT auth' },
        ],
        variant: 'detailed',
      }
    }

    case 'rules': {
      const displayRules = rules.filter(r => r.tool !== '*')
      const blockCount = displayRules.filter(r => r.action === 'block').length
      const approvalCount = displayRules.filter(r => r.action === 'require_approval' || r.action === 'require_consent').length
      const rateLimitCount = displayRules.filter(r => r.action === 'rate_limit').length
      const items: StatItem[] = [
        { icon: 'scale', label: 'rules', value: displayRules.length, description: 'Active governance rules' },
      ]
      if (blockCount > 0) items.push({ icon: 'ban', label: 'blocked', value: blockCount, color: 'var(--red)', description: 'Tools blocked by rules' })
      if (approvalCount > 0) items.push({ icon: 'shield-check', label: 'approval', value: approvalCount, color: 'var(--purple)', description: 'Tools requiring approval or consent' })
      if (rateLimitCount > 0) items.push({ icon: 'clock', label: 'rate limited', value: rateLimitCount, color: 'var(--amber)', description: 'Tools with rate limits' })
      return { items, trailing: { defaultAction: defaultAction || 'allow' }, variant: 'detailed' }
    }

    case 'models': {
      const { providers, aliases, summary } = modelData
      const enabledCount = providers.filter(p => p.enabled).length
      const totalCalls = summary?.total_calls ?? 0
      const totalTokens = (summary?.total_input_tokens ?? 0) + (summary?.total_output_tokens ?? 0) + (summary?.total_cached_tokens ?? 0)
      const totalCost = summary?.total_cost_usd ?? 0
      const fmtTokens = totalTokens >= 1_000_000 ? `${(totalTokens / 1_000_000).toFixed(1)}M`
        : totalTokens >= 1_000 ? `${(totalTokens / 1_000).toFixed(1)}K` : String(totalTokens)
      const fmtCost = totalCost < 0.01 && totalCost > 0 ? '<$0.01' : `$${totalCost.toFixed(2)}`
      return {
        items: [
          { icon: 'cpu', label: 'providers', value: enabledCount, description: `${providers.length} total, ${enabledCount} enabled` },
          { icon: 'arrow-right-left', label: 'aliases', value: aliases.length, description: 'Virtual model names' },
          { icon: 'hash', label: 'calls (24h)', value: totalCalls.toLocaleString(), color: totalCalls > 0 ? 'var(--green)' : undefined, description: 'Model calls in last 24 hours' },
          { icon: 'dollar-sign', label: 'cost (24h)', value: fmtCost, color: totalCost > 0 ? 'var(--amber)' : undefined, description: `${fmtTokens} tokens` },
        ],
        variant: 'detailed',
      }
    }

    case 'insights': {
      const score = compliance?.score ?? 0
      const band = compliance?.band || ''
      const scoreColor = score > 800 ? 'var(--green)' : score > 500 ? 'var(--amber)' : 'var(--red)'
      const items: StatItem[] = [
        { icon: 'gauge', label: 'score', value: score, color: scoreColor, description: 'Governance score out of 1000' },
      ]
      if (band) {
        items.push({ label: band.replace('_', ' '), value: '', color: scoreColor, description: 'Current governance band' })
      }
      return { items, variant: 'detailed' }
    }

    default:
      return null
  }
}
