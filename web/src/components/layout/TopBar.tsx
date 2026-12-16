import { useState, useEffect, useCallback } from 'react'
import { CheckSquare, AlertTriangle, Moon, Sun } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTheme } from '@/hooks/use-theme'
import { useGatewayStore } from '@/stores/gateway-store'
import { fetchApprovals } from '@/lib/api'

const MONO = "'JetBrains Mono', 'Cascadia Code', 'SF Mono', 'Consolas', monospace"

interface Approval {
  id: string; tool: string; server: string; agentId: string
  status: string; createdAt: string; expiresAt?: string; reason?: string
}

function timeLeft(expiresAt?: string): string {
  if (!expiresAt) return ''
  const ms = new Date(expiresAt).getTime() - Date.now()
  if (ms <= 0) return 'expired'
  const secs = Math.floor(ms / 1000)
  if (secs < 60) return `${secs}s`
  return `${Math.floor(secs / 60)}m ${secs % 60}s`
}

export function TopBar() {
  const { theme, toggleTheme } = useTheme()
  const connected = useGatewayStore((s) => s.connected)

  const [approvals, setApprovals] = useState<Approval[]>([])
  const [alerts, setAlerts] = useState<Array<{ type: string; message: string; severity: string }>>([])
  const [dismissedAlerts, setDismissedAlerts] = useState<Set<string>>(new Set())
  const [showApprovals, setShowApprovals] = useState(false)
  const [showAlerts, setShowAlerts] = useState(false)
  const [, setTick] = useState(0)

  const activeAlerts = alerts.filter((_, i) => !dismissedAlerts.has(`${i}-${alerts[i]?.message}`))
  const alertCount = activeAlerts.length

  const loadApprovals = useCallback(async () => {
    try {
      const data = await fetchApprovals()
      const pending = ((data.approvals || []) as unknown as Approval[]).filter(a => a.status === 'pending')
      setApprovals(pending)
    } catch { /* ignore */ }
  }, [])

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
    <div className="flex items-center justify-end gap-1 px-4 py-1.5 border-b border-border bg-card shrink-0">
      {/* Theme toggle */}
      <button
        onClick={toggleTheme}
        className="p-1.5 rounded-md text-muted-foreground hover:text-foreground hover:bg-muted/50 transition-colors cursor-pointer"
        title={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
      >
        {theme === 'dark' ? <Moon size={15} /> : <Sun size={15} />}
      </button>

      <div className="w-px h-4 bg-border mx-1" />

      {/* Approvals */}
      <div className="relative">
        <button
          onClick={() => { setShowApprovals(!showApprovals); setShowAlerts(false) }}
          className={cn(
            "flex items-center gap-1.5 px-2 py-1 rounded-md text-sm transition-colors cursor-pointer",
            showApprovals ? "bg-muted/50" : "hover:bg-muted/50",
            "text-muted-foreground hover:text-foreground"
          )}
        >
          <CheckSquare size={14} style={{ color: 'var(--purple)' }} />
          <span className="text-xs font-medium">Approvals</span>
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

        {showApprovals && (
          <>
            <div onClick={() => setShowApprovals(false)} className="fixed inset-0 z-[998]" />
            <div className="absolute top-full right-0 mt-1 z-[1000] w-[400px] max-h-[480px] overflow-auto rounded-lg border border-border bg-card shadow-lg">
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
                      <span className="text-[13px] font-bold font-mono text-foreground">{a.tool}</span>
                      <span className="text-[11px] text-muted-foreground">{a.agentId}</span>
                      {a.expiresAt && (
                        <span className="ml-auto text-[11px] text-muted-foreground font-mono">{timeLeft(a.expiresAt)}</span>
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
          className={cn(
            "flex items-center gap-1.5 px-2 py-1 rounded-md text-sm transition-colors cursor-pointer",
            showAlerts ? "bg-muted/50" : "hover:bg-muted/50",
            "text-muted-foreground hover:text-foreground"
          )}
        >
          <AlertTriangle size={14} style={{ color: 'var(--amber)' }} />
          <span className="text-xs font-medium">Alerts</span>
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

        {showAlerts && (
          <>
            <div onClick={() => setShowAlerts(false)} className="fixed inset-0 z-[998]" />
            <div className="absolute top-full right-0 mt-1 z-[1000] w-[380px] max-h-[400px] overflow-auto rounded-lg border border-border bg-card shadow-lg">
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
                      <span className="flex-1 text-foreground">{a.message}</span>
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

      <div className="w-px h-4 bg-border mx-1" />

      {/* Connection status */}
      <span
        className={cn("w-2 h-2 rounded-full", connected ? "bg-success" : "bg-danger")}
        title={connected ? 'Connected' : 'Disconnected'}
      />
    </div>
  )
}
