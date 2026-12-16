import { useState, useEffect, useCallback } from 'react'
import {
  Activity, Lightbulb, Server, Cpu, Bot, ShieldCheck,
  Settings, BookOpen, Moon, Sun, CheckSquare, AlertTriangle,
  LogOut, PanelLeftClose, PanelLeft,
} from 'lucide-react'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { cn } from '@/lib/utils'
import { useTheme } from '@/hooks/use-theme'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchApprovals, fetchAgentConfigs, type AgentConfig } from '@/lib/api'
import { LOGO_SRC } from '@/lib/logo'
import type { PageId } from '@/lib/types'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

interface Approval {
  id: string; tool: string; server: string; agentId: string
  status: string; createdAt: string; expiresAt?: string; reason?: string
}

interface Alert {
  type: string; message: string; severity: string; tool?: string
}

interface NavItem {
  id: PageId
  label: string
  icon: React.ComponentType<{ size?: number; className?: string }>
}

interface NavGroup {
  label: string
  items: NavItem[]
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: 'OBSERVE',
    items: [
      { id: 'activity', label: 'Activity', icon: Activity },
      { id: 'insights', label: 'Insights', icon: Lightbulb },
    ],
  },
  {
    label: 'GOVERN',
    items: [
      { id: 'servers', label: 'Servers', icon: Server },
      { id: 'models', label: 'Models', icon: Cpu },
      { id: 'agents', label: 'Agents', icon: Bot },
      { id: 'rules', label: 'Rules', icon: ShieldCheck },
    ],
  },
  {
    label: 'CONFIGURE',
    items: [
      { id: 'settings', label: 'Settings', icon: Settings },
      { id: 'docs', label: 'Docs', icon: BookOpen },
    ],
  },
]

function timeLeft(expiresAt?: string): string {
  if (!expiresAt) return ''
  const ms = new Date(expiresAt).getTime() - Date.now()
  if (ms <= 0) return 'expired'
  const secs = Math.floor(ms / 1000)
  if (secs < 60) return `${secs}s`
  return `${Math.floor(secs / 60)}m ${secs % 60}s`
}

export function Sidebar({ page, onPageChange }: { page: PageId; onPageChange: (p: PageId) => void }) {
  const { theme, toggleTheme } = useTheme()
  const connected = useGatewayStore((s) => s.connected)
  const user = useGatewayStore((s) => s.user)
  const version = useGatewayStore((s) => s.version)

  const [collapsed, setCollapsed] = useState(() => {
    try { return localStorage.getItem('recall-sidebar-collapsed') === 'true' } catch { return false }
  })
  const [approvals, setApprovals] = useState<Approval[]>([])
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [dismissedAlerts, setDismissedAlerts] = useState<Set<string>>(new Set())
  const [showApprovals, setShowApprovals] = useState(false)
  const [showAlerts, setShowAlerts] = useState(false)
  const [, setTick] = useState(0)
  const [_agentMap, setAgentMap] = useState<Record<string, AgentConfig>>({})

  const activeAlerts = alerts.filter((_, i) => !dismissedAlerts.has(`${i}-${alerts[i]?.message}`))
  const alertCount = activeAlerts.length

  const toggleCollapsed = () => {
    const next = !collapsed
    setCollapsed(next)
    try { localStorage.setItem('recall-sidebar-collapsed', String(next)) } catch { /* noop */ }
  }

  const versionShort = version
    ? 'v' + version.replace(/-dirty$/, '').replace(/-\d+-g[0-9a-f]+$/, '')
    : ''

  // Poll approvals
  const loadApprovals = useCallback(async () => {
    try {
      const [data, agentData] = await Promise.all([fetchApprovals(), fetchAgentConfigs()])
      const pending = ((data.approvals || []) as unknown as Approval[]).filter(a => a.status === 'pending')
      setApprovals(pending)
      const map: Record<string, AgentConfig> = {}
      for (const a of (agentData.agents || [])) map[a.id] = a
      setAgentMap(map)
    } catch { /* ignore */ }
  }, [])

  // Poll alerts
  const loadAlerts = useCallback(async () => {
    try {
      const resp = await fetch('/admin/v1/status', { credentials: 'same-origin' })
      if (!resp.ok) return
      const data = await resp.json()
      setAlerts(data.alerts || [])
    } catch { /* ignore */ }
  }, [])

  useEffect(() => {
    loadApprovals()
    const interval = setInterval(loadApprovals, showApprovals ? 3000 : 5000)
    return () => clearInterval(interval)
  }, [showApprovals, loadApprovals])

  useEffect(() => {
    loadAlerts()
    const interval = setInterval(loadAlerts, showAlerts ? 5000 : 15000)
    return () => clearInterval(interval)
  }, [showAlerts, loadAlerts])

  useEffect(() => {
    if (!showApprovals || approvals.length === 0) return
    const t = setInterval(() => setTick(n => n + 1), 1000)
    return () => clearInterval(t)
  }, [showApprovals, approvals.length])

  const handleApprovalAction = async (id: string, action: 'approve' | 'deny') => {
    try {
      await fetch(`/admin/v1/approvals/${id}/${action}`, {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
      })
      await loadApprovals()
    } catch (e) { console.error(e) }
  }

  return (
    <div
      className={cn(
        "flex flex-col h-full border-r border-border bg-sidebar text-sidebar-foreground transition-[width] duration-200",
        collapsed ? "w-[52px]" : "w-[220px]"
      )}
    >
      {/* Header: Logo + collapse toggle */}
      <div className="flex items-center gap-2 px-3 h-[52px] border-b border-sidebar-border shrink-0">
        <img src={LOGO_SRC} alt="Recall" width="22" height="22" className="shrink-0" />
        {!collapsed && (
          <div className="flex items-center gap-2 flex-1 min-w-0">
            <span className="text-sm font-bold text-sidebar-foreground truncate">Recall</span>
            {versionShort && (
              <span className="text-[11px] text-muted-foreground" style={{ fontFamily: MONO }}>{versionShort}</span>
            )}
          </div>
        )}
        <button
          onClick={toggleCollapsed}
          className="shrink-0 w-7 h-7 flex items-center justify-center rounded-md text-muted-foreground hover:text-sidebar-foreground hover:bg-sidebar-accent transition-colors cursor-pointer"
          title={collapsed ? "Expand sidebar" : "Collapse sidebar"}
        >
          {collapsed ? <PanelLeft size={16} /> : <PanelLeftClose size={16} />}
        </button>
      </div>

      {/* Navigation */}
      <nav className="flex-1 overflow-y-auto py-2 px-2">
        {NAV_GROUPS.map((group) => (
          <div key={group.label} className="mb-3">
            {!collapsed && (
              <div className="px-2 py-1.5 text-[10px] font-semibold tracking-[0.08em] text-muted-foreground uppercase">
                {group.label}
              </div>
            )}
            {collapsed && <div className="h-px bg-sidebar-border mx-1 my-1.5" />}
            {group.items.map((item) => {
              const Icon = item.icon
              const active = page === item.id
              return (
                <button
                  key={item.id}
                  onClick={() => onPageChange(item.id)}
                  title={collapsed ? item.label : undefined}
                  className={cn(
                    "w-full flex items-center gap-2.5 rounded-md text-[13px] font-medium transition-colors cursor-pointer",
                    collapsed ? "justify-center px-0 py-2 my-0.5" : "px-2.5 py-[7px] my-px",
                    active
                      ? "bg-sidebar-accent text-sidebar-primary"
                      : "text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground"
                  )}
                >
                  <Icon size={16} className={cn(active ? "text-sidebar-primary" : "text-muted-foreground")} />
                  {!collapsed && <span>{item.label}</span>}
                </button>
              )
            })}
          </div>
        ))}
      </nav>

      {/* Footer: controls */}
      <div className="border-t border-sidebar-border px-2 py-2 space-y-1 shrink-0">
        {/* Connection status */}
        <div className={cn(
          "flex items-center gap-2 px-2 py-1",
          collapsed && "justify-center"
        )}>
          <span
            className={cn("w-2 h-2 rounded-full shrink-0", connected ? "bg-success" : "bg-danger")}
            title={connected ? 'Connected' : 'Disconnected'}
          />
          {!collapsed && (
            <span className="text-[11px] text-muted-foreground">
              {connected ? 'Connected' : 'Disconnected'}
            </span>
          )}
        </div>

        {/* Approvals */}
        <div className="relative">
          <button
            onClick={() => { setShowApprovals(!showApprovals); setShowAlerts(false) }}
            title={collapsed ? `Approvals (${approvals.length})` : undefined}
            className={cn(
              "w-full flex items-center gap-2 rounded-md text-[13px] font-medium transition-colors cursor-pointer",
              collapsed ? "justify-center px-0 py-2" : "px-2.5 py-[7px]",
              showApprovals ? "bg-sidebar-accent" : "hover:bg-sidebar-accent",
              "text-muted-foreground hover:text-sidebar-foreground"
            )}
          >
            <CheckSquare size={16} style={{ color: 'var(--purple)' }} />
            {!collapsed && <span className="flex-1 text-left">Approvals</span>}
            <span
              className="text-[10px] font-bold rounded-full min-w-[18px] h-[18px] flex items-center justify-center px-1"
              style={{
                fontFamily: MONO,
                background: approvals.length > 0 ? 'var(--purple)' : 'hsla(268,65%,60%,0.15)',
                color: approvals.length > 0 ? '#fff' : 'var(--purple)',
              }}
            >
              {approvals.length}
            </span>
          </button>

          {/* Approvals panel */}
          {showApprovals && (
            <>
              <div onClick={() => setShowApprovals(false)} className="fixed inset-0 z-[998]" />
              <div
                className="absolute bottom-full left-full ml-2 mb-0 z-[1000] w-[400px] max-h-[480px] overflow-auto rounded-lg border border-border shadow-lg"
                style={{ background: 'var(--surface)' }}
              >
                <div className="p-3 flex items-center justify-between border-b border-border">
                  <span className="text-sm font-bold" style={{ color: 'var(--purple)' }}>Pending Approvals</span>
                  <span className="text-xs text-muted-foreground" style={{ fontFamily: MONO }}>{approvals.length} pending</span>
                </div>
                {approvals.length === 0 ? (
                  <div className="p-6 text-center text-sm text-muted-foreground">All clear — no pending approvals</div>
                ) : (
                  approvals.map(a => (
                    <div key={a.id} className="p-3 border-b border-border">
                      <div className="flex items-center gap-2 mb-1">
                        <span className="text-[13px] font-bold" style={{ fontFamily: MONO, color: 'var(--text)' }}>{a.tool}</span>
                        <span className="text-[11px] text-muted-foreground">{a.agentId}</span>
                        {a.expiresAt && (
                          <span className="ml-auto text-[11px] text-muted-foreground" style={{ fontFamily: MONO }}>
                            {timeLeft(a.expiresAt)}
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2 mt-2">
                        <button
                          onClick={() => handleApprovalAction(a.id, 'approve')}
                          className="px-3 py-1 rounded-md text-[11px] font-semibold text-white cursor-pointer border-0"
                          style={{ background: 'var(--green)' }}
                        >Approve</button>
                        <button
                          onClick={() => handleApprovalAction(a.id, 'deny')}
                          className="px-3 py-1 rounded-md text-[11px] font-semibold cursor-pointer bg-transparent border"
                          style={{ color: 'var(--red)', borderColor: 'color-mix(in srgb, var(--red) 30%, transparent)' }}
                        >Deny</button>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </>
          )}
        </div>

        {/* Alerts */}
        <div className="relative">
          <button
            onClick={() => { setShowAlerts(!showAlerts); setShowApprovals(false) }}
            title={collapsed ? `Alerts (${alertCount})` : undefined}
            className={cn(
              "w-full flex items-center gap-2 rounded-md text-[13px] font-medium transition-colors cursor-pointer",
              collapsed ? "justify-center px-0 py-2" : "px-2.5 py-[7px]",
              showAlerts ? "bg-sidebar-accent" : "hover:bg-sidebar-accent",
              "text-muted-foreground hover:text-sidebar-foreground"
            )}
          >
            <AlertTriangle size={16} style={{ color: 'var(--amber)' }} />
            {!collapsed && <span className="flex-1 text-left">Alerts</span>}
            <span
              className="text-[10px] font-bold rounded-full min-w-[18px] h-[18px] flex items-center justify-center px-1"
              style={{
                fontFamily: MONO,
                background: alertCount > 0 ? 'var(--amber)' : 'hsla(40,95%,52%,0.15)',
                color: alertCount > 0 ? 'hsl(var(--c-background))' : 'var(--amber)',
              }}
            >
              {alertCount}
            </span>
          </button>

          {/* Alerts panel */}
          {showAlerts && (
            <>
              <div onClick={() => setShowAlerts(false)} className="fixed inset-0 z-[998]" />
              <div
                className="absolute bottom-full left-full ml-2 mb-0 z-[1000] w-[380px] max-h-[400px] overflow-auto rounded-lg border border-border shadow-lg"
                style={{ background: 'var(--surface)' }}
              >
                <div className="p-3 flex items-center justify-between border-b border-border">
                  <span className="text-sm font-bold" style={{ color: 'var(--amber)' }}>Alerts & Signals</span>
                  <span className="text-xs text-muted-foreground" style={{ fontFamily: MONO }}>{alertCount} active</span>
                </div>
                {activeAlerts.length === 0 ? (
                  <div className="p-6 text-center text-sm text-muted-foreground">No alerts — everything looks normal</div>
                ) : (
                  activeAlerts.map((a, i) => {
                    const color = a.severity === 'critical' ? 'var(--red)' : a.severity === 'warning' ? 'var(--amber)' : 'var(--muted)'
                    const key = `${i}-${a.message}`
                    return (
                      <div key={key} className="flex items-center gap-2 px-3 py-2.5 border-b border-border text-xs">
                        <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ background: color }} />
                        <span className="flex-1" style={{ color: 'var(--text)' }}>{a.message}</span>
                        <button
                          onClick={() => setDismissedAlerts(prev => new Set(prev).add(key))}
                          className="text-[10px] px-1.5 py-0.5 rounded border border-border text-muted-foreground hover:text-foreground cursor-pointer bg-transparent"
                        >Dismiss</button>
                      </div>
                    )
                  })
                )}
              </div>
            </>
          )}
        </div>

        {/* Theme toggle */}
        <button
          onClick={toggleTheme}
          title={collapsed ? "Toggle theme" : undefined}
          className={cn(
            "w-full flex items-center gap-2 rounded-md text-[13px] font-medium text-muted-foreground hover:text-sidebar-foreground hover:bg-sidebar-accent transition-colors cursor-pointer",
            collapsed ? "justify-center px-0 py-2" : "px-2.5 py-[7px]"
          )}
        >
          {theme === 'dark' ? <Moon size={16} /> : <Sun size={16} />}
          {!collapsed && <span>{theme === 'dark' ? 'Dark mode' : 'Light mode'}</span>}
        </button>

        {/* User */}
        {user && (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <button
                className={cn(
                  "w-full flex items-center gap-2 rounded-md text-[13px] font-medium text-muted-foreground hover:text-sidebar-foreground hover:bg-sidebar-accent transition-colors cursor-pointer",
                  collapsed ? "justify-center px-0 py-2" : "px-2.5 py-[7px]"
                )}
              >
                <div
                  className="w-6 h-6 rounded-full flex items-center justify-center text-[11px] font-bold text-white shrink-0"
                  style={{ background: 'hsl(var(--c-primary))' }}
                >
                  {(user || 'A')[0].toUpperCase()}
                </div>
                {!collapsed && <span className="truncate">{user}</span>}
              </button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                className="min-w-[160px] rounded-lg p-1 border border-border shadow-lg z-[1000]"
                style={{ background: 'var(--surface)' }}
                sideOffset={8}
                side="right"
                align="end"
              >
                <div className="px-3 py-2 text-xs text-muted-foreground">
                  Signed in as <strong style={{ color: 'var(--text)' }}>{user}</strong>
                </div>
                <div className="h-px bg-border my-1" />
                <DropdownMenu.Item
                  className="flex items-center gap-2 px-3 py-1.5 text-sm cursor-pointer rounded-md hover:bg-sidebar-accent outline-none"
                  style={{ color: 'var(--text)' }}
                  onSelect={() => { window.location.href = '/dashboard/logout' }}
                >
                  <LogOut size={14} /> Sign out
                </DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        )}
      </div>
    </div>
  )
}
