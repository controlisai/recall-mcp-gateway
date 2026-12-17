import { useState, useEffect, useCallback } from 'react'
import { useGatewayStore } from '@/stores/gateway-store'
import {
  fetchAgentConfigs,
  fetchRulesConfig,
  fetchInsights,
  type AgentConfig,
  type RuleEntry,
  type CompliancePreview,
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

export function usePageStats(page: PageId): PageStats | null {
  const servers = useGatewayStore(s => s.servers)
  const tools = useGatewayStore(s => s.tools)
  const defaultAction = useGatewayStore(s => s.defaultAction)

  const [data, setData] = useState<StatsData>({ agents: [], rules: [], compliance: null })

  const needsData = page === 'servers' || page === 'agents' || page === 'rules' || page === 'insights'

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

  useEffect(() => {
    loadData()
    if (!needsData) return
    const interval = setInterval(loadData, 15000)
    return () => clearInterval(interval)
  }, [loadData, needsData])

  if (page === 'activity' || page === 'settings' || page === 'docs' || page === 'models') {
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
      const authCount = agents.filter(a => a.hasToken || a.authMethod === 'jwt').length
      const totalPerms = agents.reduce((sum, a) => {
        const accessible = !a.serverAccessRestricted && (!a.allowedServers || a.allowedServers.length === 0)
          ? tools : tools.filter(t => (a.allowedServers || []).includes(t.server))
        return sum + accessible.length
      }, 0)
      return {
        items: [
          { icon: 'bot', label: 'agents', value: agents.length, description: 'Registered agents' },
          { icon: 'key-round', label: 'authenticated', value: authCount, color: authCount > 0 ? 'var(--green)' : undefined, description: 'Agents with token or JWT auth' },
          { icon: 'shield', label: 'tool permissions', value: totalPerms, description: 'Total tool access grants across agents' },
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

    case 'insights': {
      const score = compliance?.score ?? 0
      const band = compliance?.band || ''
      const scoreColor = score > 800 ? 'var(--green)' : score > 500 ? 'var(--amber)' : 'var(--red)'
      const items: StatItem[] = [
        { icon: 'gauge', label: 'score', value: score, color: scoreColor, description: 'Compliance score out of 1000' },
      ]
      if (band) {
        items.push({ label: band.replace('_', ' '), value: '', color: scoreColor, description: 'Current compliance band' })
      }
      return { items, variant: 'detailed' }
    }

    default:
      return null
  }
}
