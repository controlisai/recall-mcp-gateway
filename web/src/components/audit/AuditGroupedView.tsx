import { ChevronRight, Layers } from 'lucide-react'
import type { TurnGroup } from '@/lib/audit-grouping'
import type { PaginationCursor } from '@/lib/types'
import { Button } from '@/components/ui/button'
import { TurnGroupCard } from './TurnGroup'

interface AuditGroupedViewProps {
  groups: TurnGroup[]
  cursor?: PaginationCursor
  onLoadMore: () => void
  loading: boolean
}

export function AuditGroupedView({ groups, cursor, onLoadMore, loading }: AuditGroupedViewProps) {
  if (groups.length === 0) {
    return (
      <div className="p-5">
        <div className="text-center py-8 px-5 border border-dashed border-border rounded-md w-full text-[13px] text-muted-foreground">
          No results found
        </div>
      </div>
    )
  }

  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex-1 min-h-0 overflow-auto px-4 pt-3">
        {/* Group count */}
        <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground mb-3">
          <Layers size={12} />
          {groups.length} conversation {groups.length === 1 ? 'turn' : 'turns'}
        </div>

        {/* Turn groups */}
        {groups.map((group, idx) => (
          <TurnGroupCard
            key={group.contextId}
            group={group}
            defaultExpanded={idx < 5}
          />
        ))}
      </div>

      {/* Pagination */}
      {cursor && (
        <div className="shrink-0 px-4 py-2 border-t border-border">
          <Button size="sm" onClick={onLoadMore} disabled={loading} className="gap-1" variant="outline">
            <ChevronRight size={12} />
            Load more
          </Button>
        </div>
      )}
    </div>
  )
}
