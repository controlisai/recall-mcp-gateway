import { useState, useEffect, useCallback } from 'react'
import {
  Activity, Lightbulb, Server, Cpu, Bot, ShieldCheck,
  Settings, BookOpen, Moon, Sun, CheckSquare, AlertTriangle,
  LogOut, ChevronRight, ChevronDown,
} from 'lucide-react'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { cn } from '@/lib/utils'
import { useTheme } from '@/hooks/use-theme'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchApprovals, fetchAgentConfigs, type AgentConfig } from '@/lib/api'
import { LOGO_SRC } from '@/lib/logo'
import {
  Sidebar as ShadcnSidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from '@/components/ui/sidebar'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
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
    label: 'Observe',
    items: [
      { id: 'activity', label: 'Activity', icon: Activity },
      { id: 'insights', label: 'Insights', icon: Lightbulb },
    ],
  },
  {
    label: 'Govern',
    items: [
      { id: 'servers', label: 'Servers', icon: Server },
      { id: 'models', label: 'Models', icon: Cpu },
      { id: 'agents', label: 'Agents', icon: Bot },
      { id: 'rules', label: 'Rules', icon: ShieldCheck },
    ],
  },
  {
    label: 'Configure',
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

  const [approvals, setApprovals] = useState<Approval[]>([])
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [dismissedAlerts, setDismissedAlerts] = useState<Set<string>>(new Set())
  const [showApprovals, setShowApprovals] = useState(false)
  const [showAlerts, setShowAlerts] = useState(false)
  const [, setTick] = useState(0)
  const [_agentMap, setAgentMap] = useState<Record<string, AgentConfig>>({})

  const activeAlerts = alerts.filter((_, i) => !dismissedAlerts.has(`${i}-${alerts[i]?.message}`))
  const alertCount = activeAlerts.length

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
    <ShadcnSidebar>
      <SidebarHeader className="p-4">
        <div className="flex items-center gap-3">
          <img src={LOGO_SRC} alt="Recall" className="w-7 h-7 object-contain shrink-0" />
          <div>
            <h1 className="font-semibold text-lg leading-tight">Recall</h1>
            {versionShort && (
              <p className="text-xs text-muted-foreground" style={{ fontFamily: MONO }}>{versionShort}</p>
            )}
          </div>
        </div>
        <div className="mt-3 h-[2px] rounded-full bg-gradient-to-r from-primary/30 via-primary/10 to-transparent" />
      </SidebarHeader>

      <SidebarContent>
        {NAV_GROUPS.map((group) => (
          <CollapsibleNavGroup
            key={group.label}
            group={group}
            page={page}
            onPageChange={onPageChange}
          />
        ))}
      </SidebarContent>

      <SidebarFooter className="p-3 border-t border-sidebar-border">
        {/* Connection status */}
        <div className="flex items-center gap-2 px-2 py-1">
          <span
            className={cn("w-2 h-2 rounded-full shrink-0", connected ? "bg-success" : "bg-danger")}
          />
          <span className="text-[11px] text-muted-foreground">
            {connected ? 'Connected' : 'Disconnected'}
          </span>
        </div>

        {/* Approvals */}
        <div className="relative">
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                onClick={() => { setShowApprovals(!showApprovals); setShowAlerts(false) }}
                isActive={showApprovals}
              >
                <CheckSquare size={16} style={{ color: 'var(--purple)' }} />
                <span className="flex-1">Approvals</span>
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
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>

          {/* Approvals panel */}
          {showApprovals && (
            <>
              <div onClick={() => setShowApprovals(false)} className="fixed inset-0 z-[998]" />
              <div
                className="absolute bottom-full left-full ml-2 mb-0 z-[1000] w-[400px] max-h-[480px] overflow-auto gw-card"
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
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                onClick={() => { setShowAlerts(!showAlerts); setShowApprovals(false) }}
                isActive={showAlerts}
              >
                <AlertTriangle size={16} style={{ color: 'var(--amber)' }} />
                <span className="flex-1">Alerts</span>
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
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>

          {/* Alerts panel */}
          {showAlerts && (
            <>
              <div onClick={() => setShowAlerts(false)} className="fixed inset-0 z-[998]" />
              <div
                className="absolute bottom-full left-full ml-2 mb-0 z-[1000] w-[380px] max-h-[400px] overflow-auto gw-card"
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
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton onClick={toggleTheme}>
              {theme === 'dark' ? <Moon size={16} /> : <Sun size={16} />}
              <span>{theme === 'dark' ? 'Dark mode' : 'Light mode'}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>

        {/* User */}
        {user && (
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <button
                className="flex w-full items-center gap-3 rounded-md px-2 py-2 text-sm hover:bg-sidebar-accent/50 transition-colors cursor-pointer"
              >
                <div
                  className="w-7 h-7 rounded-full flex items-center justify-center text-[11px] font-bold text-white shrink-0"
                  style={{ background: 'hsl(var(--c-primary))' }}
                >
                  {(user || 'A')[0].toUpperCase()}
                </div>
                <span className="flex-1 text-left truncate text-sm font-medium">{user}</span>
                <ChevronDown className="h-4 w-4 text-muted-foreground shrink-0" />
              </button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                className="min-w-[160px] rounded-lg p-1 border border-border shadow-lg z-[1000] bg-popover"
                sideOffset={8}
                side="right"
                align="end"
              >
                <div className="px-3 py-2 text-xs text-muted-foreground">
                  Signed in as <strong className="text-foreground">{user}</strong>
                </div>
                <div className="h-px bg-border my-1" />
                <DropdownMenu.Item
                  className="flex items-center gap-2 px-3 py-1.5 text-sm cursor-pointer rounded-md hover:bg-sidebar-accent outline-none text-foreground"
                  onSelect={() => { window.location.href = '/dashboard/logout' }}
                >
                  <LogOut size={14} /> Sign out
                </DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        )}
      </SidebarFooter>
    </ShadcnSidebar>
  )
}

function CollapsibleNavGroup({ group, page, onPageChange }: {
  group: NavGroup; page: PageId; onPageChange: (p: PageId) => void
}) {
  const [isOpen, setIsOpen] = useState(true)

  return (
    <Collapsible open={isOpen} onOpenChange={setIsOpen}>
      <SidebarGroup>
        <CollapsibleTrigger asChild>
          <SidebarGroupLabel className="cursor-pointer hover:bg-sidebar-accent/50 rounded-md transition-colors flex items-center justify-between gap-2">
            <span>{group.label}</span>
            <ChevronRight
              className={cn(
                "w-3.5 h-3.5 text-primary/60 transition-transform",
                isOpen && "rotate-90"
              )}
            />
          </SidebarGroupLabel>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <SidebarGroupContent>
            <SidebarMenu>
              {group.items.map((item) => {
                const Icon = item.icon
                const active = page === item.id
                return (
                  <SidebarMenuItem key={item.id}>
                    <SidebarMenuButton
                      isActive={active}
                      onClick={() => onPageChange(item.id)}
                    >
                      <Icon className="w-4 h-4" />
                      <span>{item.label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                )
              })}
            </SidebarMenu>
          </SidebarGroupContent>
        </CollapsibleContent>
      </SidebarGroup>
    </Collapsible>
  )
}
