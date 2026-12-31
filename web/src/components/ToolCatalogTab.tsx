import { useState, useMemo } from 'react'
import { Search, Filter } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { ToolProfile } from '@/lib/types'
import { DistributionBar } from './ServerOpsCards'
import ToolTable from './ToolTable'
import ToolDetailModal from './ToolDetailModal'
import ToolLegendModal from './ToolLegendModal'

interface ToolCatalogTabProps {
  tools: ToolProfile[]
  rules: any[]
  agents: any[]
  serverName: string
}

export default function ToolCatalogTab({
  tools,
  rules,
}: ToolCatalogTabProps) {
  const [selectedTool, setSelectedTool] = useState<ToolProfile | null>(null)
  const [showLegend, setShowLegend] = useState(false)
  const [search, setSearch] = useState('')
  const [categoryFilter, setCategoryFilter] = useState('all')
  const [riskTierFilter, setRiskTierFilter] = useState('all')
  const [dataSensFilter, setDataSensFilter] = useState('all')
  const [governedFilter, setGovernedFilter] = useState('all')
  const [sortBy, setSortBy] = useState<'name' | 'errorRate' | 'riskTier'>('name')
  const [sortAsc, setSortAsc] = useState(true)

  // Governance status check
  const isToolGoverned = (toolName: string): boolean => {
    return rules.some((r) => {
      if (r.tool === '*') return false
      if (r.tool === toolName) return true
      if (r.tool?.includes('*')) {
        try {
          return new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(toolName)
        } catch {
          return false
        }
      }
      return false
    })
  }

  // Filter & sort logic
  const filtered = useMemo(() => {
    let result = tools

    // Search
    if (search) {
      result = result.filter((t) =>
        t.name.toLowerCase().includes(search.toLowerCase()) ||
        t.description?.toLowerCase().includes(search.toLowerCase())
      )
    }

    // Category filter
    if (categoryFilter !== 'all') {
      result = result.filter((t) => t.category === categoryFilter)
    }

    // Risk tier filter
    if (riskTierFilter !== 'all') {
      result = result.filter((t) => t.riskTier === riskTierFilter)
    }

    // Data sensitivity filter
    if (dataSensFilter !== 'all') {
      result = result.filter((t) => t.dataSensitivity === dataSensFilter)
    }

    // Governed filter
    if (governedFilter === 'governed') {
      result = result.filter((t) => isToolGoverned(t.name))
    } else if (governedFilter === 'ungoverned') {
      result = result.filter((t) => !isToolGoverned(t.name))
    }

    // Sort
    result.sort((a, b) => {
      let aVal: any = a.name
      let bVal: any = b.name

      if (sortBy === 'errorRate') {
        aVal = (a.errorRate || 0) * 100
        bVal = (b.errorRate || 0) * 100
      } else if (sortBy === 'riskTier') {
        const riskOrder = { DESTRUCTIVE: 0, SENSITIVE: 1, LOW: 2 }
        aVal = riskOrder[a.riskTier as keyof typeof riskOrder] ?? 99
        bVal = riskOrder[b.riskTier as keyof typeof riskOrder] ?? 99
      }

      if (aVal < bVal) return sortAsc ? -1 : 1
      if (aVal > bVal) return sortAsc ? 1 : -1
      return 0
    })

    return result
  }, [tools, search, categoryFilter, riskTierFilter, dataSensFilter, governedFilter, sortBy, sortAsc])

  // Distribution bars
  const categoryDist = tools.reduce(
    (acc, t) => {
      acc[t.category || 'READ_ONLY'] = (acc[t.category || 'READ_ONLY'] || 0) + 1
      return acc
    },
    {} as Record<string, number>
  )

  const riskDist = tools.reduce(
    (acc, t) => {
      acc[t.riskTier || 'LOW'] = (acc[t.riskTier || 'LOW'] || 0) + 1
      return acc
    },
    {} as Record<string, number>
  )

  const blastDist = tools.reduce(
    (acc, t) => {
      acc[t.blastRadius || 'LOW'] = (acc[t.blastRadius || 'LOW'] || 0) + 1
      return acc
    },
    {} as Record<string, number>
  )

  const dataDist = tools.reduce(
    (acc, t) => {
      acc[t.dataSensitivity || 'MINIMAL'] = (acc[t.dataSensitivity || 'MINIMAL'] || 0) + 1
      return acc
    },
    {} as Record<string, number>
  )

  const governedCount = tools.filter((t) => isToolGoverned(t.name)).length

  return (
    <div className="space-y-6">
      {/* Overview Stats */}
      <div>
        <div className="flex items-center justify-between mb-6">
          <div>
            <h3 className="text-sm font-semibold text-foreground mb-1">Tool Inventory</h3>
            <p className="text-xs text-muted-foreground">
              Total Tools: <span className="font-mono text-foreground">{tools.length}</span> · Governed:{' '}
              <span className="font-mono text-emerald-500">{governedCount}</span> ({Math.round((governedCount / tools.length) * 100)}%) ·
              Ungoverned: <span className="font-mono text-amber-500">{tools.length - governedCount}</span>
            </p>
          </div>
          <button
            onClick={() => setShowLegend(true)}
            className="p-1.5 hover:bg-muted rounded transition-colors"
            title="View badge legend"
            aria-label="View badge legend"
          >
            <Filter size={18} className="text-muted-foreground hover:text-foreground" />
          </button>
        </div>

        {/* 2-Column Layout: Operational (left) + Governance (right) */}
        <div className="grid grid-cols-2 gap-8">
          {/* Operational Categories */}
          <div className="space-y-4">
            <h4 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Operational Categories (6)
            </h4>
            <div className="space-y-3">
              {(() => {
                const categories = ['READ_ONLY', 'WRITE', 'DESTRUCTIVE', 'CODE_EXECUTION', 'EXTERNAL_COMM', 'DATA_TRANSFER']
                const colorMap: Record<string, string> = {
                  READ_ONLY: 'var(--muted)',
                  WRITE: 'var(--amber)',
                  DESTRUCTIVE: 'var(--red)',
                  CODE_EXECUTION: 'var(--red)',
                  EXTERNAL_COMM: 'var(--purple)',
                  DATA_TRANSFER: 'var(--amber)',
                }
                const maxCount = Math.max(...categories.map(cat => categoryDist[cat] || 0), 1)

                return categories.map((cat) => {
                  const count = categoryDist[cat] || 0
                  const percentage = count > 0 ? (count / maxCount) * 100 : 0

                  return (
                    <div key={cat}>
                      <div className="flex items-center gap-2 mb-1">
                        <span className="w-2 h-2 rounded-full" style={{ background: colorMap[cat] }} />
                        <span className="text-xs text-muted-foreground">{cat}</span>
                        <span className="text-xs font-mono text-foreground">{count}</span>
                      </div>
                      <div className="h-2 rounded-full overflow-hidden bg-muted/20">
                        {count > 0 && (
                          <div
                            style={{
                              width: `${percentage}%`,
                              height: '100%',
                              background: colorMap[cat],
                              minWidth: '3px',
                            }}
                          />
                        )}
                      </div>
                    </div>
                  )
                })
              })()}
            </div>
          </div>

          {/* Governance Dimensions */}
          <div className="space-y-4">
            <h4 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Governance Dimensions (5)
            </h4>
            <div className="space-y-4">
              <div className="space-y-1">
                <div className="text-xs font-semibold text-foreground">Risk Tier</div>
                <DistributionBar
                  data={riskDist}
                  colorMap={{ LOW: 'var(--green)', SENSITIVE: 'var(--amber)', DESTRUCTIVE: 'var(--red)' }}
                  label=""
                  description="Governance risk classification"
                  order={['LOW', 'SENSITIVE', 'DESTRUCTIVE']}
                />
              </div>
              <div className="space-y-1">
                <div className="text-xs font-semibold text-foreground">Blast Radius</div>
                <DistributionBar
                  data={blastDist}
                  colorMap={{
                    LOW: 'var(--green)',
                    MEDIUM: 'var(--accent)',
                    HIGH: 'var(--amber)',
                    CRITICAL: 'var(--red)',
                  }}
                  label=""
                  description="Scope of impact if executed"
                  order={['LOW', 'MEDIUM', 'HIGH', 'CRITICAL']}
                />
              </div>
              <div className="space-y-1">
                <div className="text-xs font-semibold text-foreground">Data Sensitivity</div>
                <DistributionBar
                  data={dataDist}
                  colorMap={{ MINIMAL: 'var(--muted)', PII: 'var(--amber)', PHI: 'var(--purple)' }}
                  label=""
                  description="Sensitive data exposure risk"
                  order={['MINIMAL', 'PII', 'PHI']}
                />
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Filters & Search — Compact horizontal layout */}
      <div className="flex items-center gap-2 flex-wrap">
        <div className="relative flex-1 min-w-80">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground" />
          <Input
            placeholder="Search tools..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="pl-9 text-xs"
          />
        </div>

        <Select value={categoryFilter} onValueChange={setCategoryFilter}>
          <SelectTrigger className="w-36 text-xs">
            <SelectValue placeholder="All Categories" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Categories</SelectItem>
            <SelectItem value="READ_ONLY">READ</SelectItem>
            <SelectItem value="WRITE">WRITE</SelectItem>
            <SelectItem value="DESTRUCTIVE">DELETE</SelectItem>
            <SelectItem value="CODE_EXECUTION">EXEC</SelectItem>
            <SelectItem value="EXTERNAL_COMM">EXTERNAL</SelectItem>
            <SelectItem value="DATA_TRANSFER">TRANSFER</SelectItem>
          </SelectContent>
        </Select>

        <Select value={riskTierFilter} onValueChange={setRiskTierFilter}>
          <SelectTrigger className="w-32 text-xs">
            <SelectValue placeholder="All Tiers" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Tiers</SelectItem>
            <SelectItem value="LOW">LOW</SelectItem>
            <SelectItem value="SENSITIVE">SENSITIVE</SelectItem>
            <SelectItem value="DESTRUCTIVE">DESTRUCTIVE</SelectItem>
          </SelectContent>
        </Select>

        <Select value={dataSensFilter} onValueChange={setDataSensFilter}>
          <SelectTrigger className="w-28 text-xs">
            <SelectValue placeholder="All Data" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Data</SelectItem>
            <SelectItem value="MINIMAL">MINIMAL</SelectItem>
            <SelectItem value="PII">PII</SelectItem>
            <SelectItem value="PHI">PHI</SelectItem>
          </SelectContent>
        </Select>

        <Select value={governedFilter} onValueChange={setGovernedFilter}>
          <SelectTrigger className="w-28 text-xs">
            <SelectValue placeholder="All Status" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Status</SelectItem>
            <SelectItem value="governed">Governed</SelectItem>
            <SelectItem value="ungoverned">Ungoverned</SelectItem>
          </SelectContent>
        </Select>

        {(search || categoryFilter !== 'all' || riskTierFilter !== 'all' || dataSensFilter !== 'all' || governedFilter !== 'all') && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              setSearch('')
              setCategoryFilter('all')
              setRiskTierFilter('all')
              setDataSensFilter('all')
              setGovernedFilter('all')
            }}
          >
            Clear All
          </Button>
        )}
      </div>

      {/* Tool Table - Edge to Edge */}
      <div className="-mx-5 -mb-5">
        <ToolTable
          tools={filtered}
          isToolGoverned={isToolGoverned}
          onSelectTool={setSelectedTool}
          sortBy={sortBy}
          sortAsc={sortAsc}
          onSort={(field, asc) => {
            setSortBy(field as any)
            setSortAsc(asc)
          }}
        />
      </div>

      {/* Tool Detail Modal */}
      {selectedTool && (
        <ToolDetailModal
          tool={selectedTool}
          isGoverned={isToolGoverned(selectedTool.name)}
          matchingRules={rules.filter(
            (r) =>
              r.tool === '*' ||
              r.tool === selectedTool.name ||
              (r.tool?.includes('*') && new RegExp('^' + r.tool.replace(/\*/g, '.*') + '$').test(selectedTool.name))
          )}
          onClose={() => setSelectedTool(null)}
        />
      )}

      {/* Legend Modal */}
      {showLegend && <ToolLegendModal onClose={() => setShowLegend(false)} />}
    </div>
  )
}
