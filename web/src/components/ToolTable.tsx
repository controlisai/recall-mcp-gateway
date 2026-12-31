import { ShieldCheck, ShieldOff } from 'lucide-react'
import {
  SortableTableHeader,
  TableRow,
  CellPrimary,
  CellSecondary,
} from '@/components/ui/data-table'
import type { ToolProfile } from '@/lib/types'

function categoryColor(cat: string): string {
  switch (cat) {
    case 'DESTRUCTIVE':
    case 'CODE_EXECUTION':
      return 'var(--red)'
    case 'WRITE':
    case 'DATA_TRANSFER':
      return 'var(--amber)'
    case 'EXTERNAL_COMM':
      return 'var(--purple)'
    default:
      return 'var(--muted)'
  }
}

function categoryLabel(cat: string): string {
  const labels: Record<string, string> = {
    READ_ONLY: 'READ',
    WRITE: 'WRITE',
    DESTRUCTIVE: 'DELETE',
    CODE_EXECUTION: 'EXEC',
    EXTERNAL_COMM: 'EXTERNAL',
    DATA_TRANSFER: 'TRANSFER',
  }
  return labels[cat] || cat
}

function riskColor(risk: string): string {
  switch (risk) {
    case 'DESTRUCTIVE':
      return 'var(--red)'
    case 'SENSITIVE':
      return 'var(--amber)'
    case 'LOW':
      return 'var(--green)'
    default:
      return 'var(--muted)'
  }
}

function blastColor(blast: string): string {
  switch (blast) {
    case 'CRITICAL':
      return 'var(--red)'
    case 'HIGH':
      return 'var(--amber)'
    case 'MEDIUM':
      return 'var(--accent)'
    case 'LOW':
      return 'var(--green)'
    default:
      return 'var(--muted)'
  }
}

function dataColor(sens: string): string {
  switch (sens) {
    case 'PHI':
      return 'var(--purple)'
    case 'PII':
      return 'var(--amber)'
    case 'MINIMAL':
      return 'var(--muted)'
    default:
      return 'var(--muted)'
  }
}

interface ToolTableProps {
  tools: ToolProfile[]
  isToolGoverned: (toolName: string) => boolean
  onSelectTool: (tool: ToolProfile) => void
  sortBy: 'name' | 'errorRate' | 'riskTier'
  sortAsc: boolean
  onSort: (field: string, asc: boolean) => void
}

// Template for 9-column layout
const TEMPLATE = '2fr 1fr 1fr 1fr 1fr 0.8fr 0.8fr 0.8fr 0.8fr'

export default function ToolTable({
  tools,
  isToolGoverned,
  onSelectTool,
  sortBy,
  sortAsc,
  onSort,
}: ToolTableProps) {
  const columns = [
    { key: 'name', label: 'Tool Name' },
    { key: 'category', label: 'Category' },
    { key: 'riskTier', label: 'Risk Tier' },
    { key: 'blastRadius', label: 'Blast Radius' },
    { key: 'dataSensitivity', label: 'Data Sensitivity' },
    { key: 'reversible', label: 'Reversible' },
    { key: 'governed', label: 'Governed' },
    { key: 'errorRate', label: 'Error Rate' },
  ]

  return (
    <div>
      <div className="px-5 py-3">
        <p className="text-xs text-muted-foreground">
          Showing <span className="font-semibold text-foreground">{tools.length}</span> tool
          {tools.length !== 1 ? 's' : ''}
        </p>
      </div>

      <SortableTableHeader
        columns={columns}
        template={TEMPLATE}
        sortCol={sortBy}
        sortAsc={sortAsc}
        onSort={(key) => onSort(key, sortBy === key ? !sortAsc : true)}
        align={[undefined, undefined, undefined, undefined, undefined, 'center', 'center', 'right']}
      />

      {tools.length === 0 ? (
        <div className="text-center py-8 px-5 text-xs text-muted-foreground border-b border-border">
          No tools match your filters
        </div>
      ) : (
        tools.map((tool) => {
          const governed = isToolGoverned(tool.name)
          const errorPct = tool.errorRate ? (tool.errorRate * 100).toFixed(1) : '0.0'

          return (
            <TableRow
              key={tool.name}
              template={TEMPLATE}
              onClick={() => onSelectTool(tool)}
            >
              {/* Tool Name */}
              <CellPrimary className="text-xs">{tool.name}</CellPrimary>

              {/* Category */}
              <span
                className="inline-flex items-center px-2 py-0.5 rounded text-xs w-fit"
                style={{
                  background: `color-mix(in srgb, ${categoryColor(tool.category || 'READ_ONLY')} 15%, transparent)`,
                  color: categoryColor(tool.category || 'READ_ONLY'),
                }}
                title={`Operation Type: ${tool.category || 'READ_ONLY'}`}
              >
                {categoryLabel(tool.category || 'READ_ONLY')}
              </span>

              {/* Risk Tier */}
              <span
                className="inline-flex items-center px-2 py-0.5 rounded text-xs w-fit"
                style={{
                  background: `color-mix(in srgb, ${riskColor(tool.riskTier || 'LOW')} 15%, transparent)`,
                  color: riskColor(tool.riskTier || 'LOW'),
                }}
                title={`Risk Tier: ${tool.riskTier || 'LOW'}`}
              >
                {tool.riskTier || 'LOW'}
              </span>

              {/* Blast Radius */}
              <span
                className="inline-flex items-center px-2 py-0.5 rounded text-xs w-fit"
                style={{
                  background: `color-mix(in srgb, ${blastColor(tool.blastRadius || 'LOW')} 15%, transparent)`,
                  color: blastColor(tool.blastRadius || 'LOW'),
                }}
                title={`Blast Radius: ${tool.blastRadius || 'LOW'}`}
              >
                {tool.blastRadius || 'LOW'}
              </span>

              {/* Data Sensitivity */}
              <span
                className="inline-flex items-center px-2 py-0.5 rounded text-xs w-fit"
                style={{
                  background: `color-mix(in srgb, ${dataColor(tool.dataSensitivity || 'MINIMAL')} 15%, transparent)`,
                  color: dataColor(tool.dataSensitivity || 'MINIMAL'),
                }}
                title={`Data Sensitivity: ${tool.dataSensitivity || 'MINIMAL'}`}
              >
                {tool.dataSensitivity || 'MINIMAL'}
              </span>

              {/* Reversible */}
              <div
                className="flex items-center justify-center"
                title={tool.reversible === false ? 'Irreversible' : 'Reversible'}
              >
                <span className="text-sm">
                  {tool.reversible === false ? '✗' : '✓'}
                </span>
              </div>

              {/* Governed Status */}
              <span
                className="text-center flex items-center justify-center"
                title={governed ? 'Tool is governed (has rules)' : 'Tool is ungoverned (no rules)'}
                style={{
                  color: governed ? 'var(--green)' : 'var(--amber)',
                }}
              >
                {governed ? <ShieldCheck size={16} /> : <ShieldOff size={16} />}
              </span>

              {/* Error Rate */}
              <CellSecondary className="text-xs text-right">
                <span
                  style={{
                    color: parseFloat(errorPct) > 5 ? 'var(--red)' : 'var(--muted-foreground)',
                  }}
                >
                  {errorPct}%
                </span>
              </CellSecondary>
            </TableRow>
          )
        })
      )}
    </div>
  )
}
