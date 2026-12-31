import { useState, useEffect } from 'react'
import { Sidebar } from './Sidebar'
import { TopBar } from './TopBar'
import { PageStatsStrip } from './PageStatsStrip'
import { SidebarProvider, SidebarInset } from '@/components/ui/sidebar'
import { ActivityPage } from '@/components/ActivityPage'
import { InsightsPage } from '@/components/InsightsPage'
import { ServersList } from '@/components/ServersList'
import { AgentsList } from '@/components/AgentsList'
import { RulesEditor } from '@/components/RulesEditor'
import { SettingsTab } from '@/components/SettingsTab'
import { DocsTab } from '@/components/DocsTab'
import { ModelsPage } from '@/components/ModelsPage'
import { usePageStats } from '@/hooks/use-page-stats'
import type { PageId } from '@/lib/types'

const sidebarStyle = {
  "--sidebar-width": "13rem",
  "--sidebar-width-icon": "3rem",
} as React.CSSProperties

function getHashPage(): PageId {
  const hash = window.location.hash.slice(1)
  // Handle subtab hashes like #activity-audit
  const basePage = hash.split('-')[0]
  const valid: PageId[] = ['activity', 'insights', 'servers', 'models', 'agents', 'rules', 'settings', 'docs']
  if (valid.includes(basePage as PageId)) return basePage as PageId
  if (valid.includes(hash as PageId)) return hash as PageId
  if (hash === 'discover') return 'activity'
  if (hash === 'understand') return 'insights'
  if (hash === 'control') return 'servers'
  return 'activity'
}

function PageContent({ page }: { page: PageId }) {
  switch (page) {
    case 'activity':
      return <ActivityPage />
    case 'insights':
      return <InsightsPage />
    case 'servers':
      return (
        <div style={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
          <ServersList />
        </div>
      )
    case 'agents':
      return (
        <div style={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
          <AgentsList />
        </div>
      )
    case 'rules':
      return <RulesEditor />
    case 'models':
      return <ModelsPage />
    case 'settings':
      return <SettingsTab />
    case 'docs':
      return <DocsTab />
    default:
      return <ActivityPage />
  }
}

export function Layout() {
  const [page, setPage] = useState<PageId>(getHashPage)
  const pageStats = usePageStats(page)

  useEffect(() => {
    const onHash = () => setPage(getHashPage())
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  const onPageChange = (p: PageId) => {
    setPage(p)
    window.location.hash = p
  }

  return (
    <SidebarProvider style={sidebarStyle}>
      <div className="flex h-screen w-full overflow-hidden">
        <Sidebar page={page} onPageChange={onPageChange} />
        <SidebarInset className="flex flex-col flex-1 min-w-0 overflow-hidden border-l border-border">
          <TopBar />
          {pageStats && <PageStatsStrip stats={pageStats} />}
          <main className="flex-1 min-h-0 overflow-hidden p-0 bg-background">
            <PageContent page={page} />
          </main>
        </SidebarInset>
      </div>
    </SidebarProvider>
  )
}
