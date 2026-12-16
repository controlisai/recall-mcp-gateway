import { useState, useEffect } from 'react'
import { Sidebar } from './Sidebar'
import { StatsStrip } from '@/components/StatsStrip'
import { ActivityPage } from '@/components/ActivityPage'
import { InsightsPage } from '@/components/InsightsPage'
import { ServersList } from '@/components/ServersList'
import { AgentsList } from '@/components/AgentsList'
import { RulesEditor } from '@/components/RulesEditor'
import { SettingsTab } from '@/components/SettingsTab'
import { DocsTab } from '@/components/DocsTab'
import { ModelsPlaceholder } from '@/components/ModelsPlaceholder'
import type { PageId } from '@/lib/types'

function getHashPage(): PageId {
  const hash = window.location.hash.slice(1)
  const valid: PageId[] = ['activity', 'insights', 'servers', 'models', 'agents', 'rules', 'settings', 'docs']
  if (valid.includes(hash as PageId)) return hash as PageId
  // Legacy hash migration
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
        <div style={{ height: '100%', overflow: 'auto' }}>
          <ServersList />
        </div>
      )
    case 'agents':
      return (
        <div style={{ height: '100%', overflow: 'auto' }}>
          <AgentsList />
        </div>
      )
    case 'rules':
      return <RulesEditor />
    case 'models':
      return <ModelsPlaceholder />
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
    <div className="flex h-screen overflow-hidden">
      {/* Sidebar */}
      <Sidebar page={page} onPageChange={onPageChange} />

      {/* Main content */}
      <div className="flex-1 flex flex-col min-w-0">
        {/* Stats strip */}
        <StatsStrip />

        {/* Page content */}
        <div className="flex-1 min-h-0 overflow-hidden" style={{ background: 'var(--surface)' }}>
          <PageContent page={page} />
        </div>
      </div>
    </div>
  )
}
