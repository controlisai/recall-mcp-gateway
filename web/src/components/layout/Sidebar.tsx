import { useState } from 'react'
import {
  Activity, Lightbulb, Server, Cpu, Bot, ShieldCheck,
  Settings, BookOpen, LogOut, ChevronRight, ChevronDown,
} from 'lucide-react'
import * as DropdownMenu from '@radix-ui/react-dropdown-menu'
import { cn } from '@/lib/utils'
import { useGatewayStore } from '@/stores/gateway-store'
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


export function Sidebar({ page, onPageChange }: { page: PageId; onPageChange: (p: PageId) => void }) {
  const user = useGatewayStore((s) => s.user)
  const version = useGatewayStore((s) => s.version)

  const versionShort = version
    ? 'v' + version.replace(/-dirty$/, '').replace(/-\d+-g[0-9a-f]+$/, '')
    : ''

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
