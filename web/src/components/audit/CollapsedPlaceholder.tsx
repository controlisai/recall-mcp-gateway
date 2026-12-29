import { useState } from 'react'
import { ChevronRight, ChevronDown } from 'lucide-react'

interface CollapsedPlaceholderProps {
  label: string
  detail?: string
}

export function CollapsedPlaceholder({ label, detail }: CollapsedPlaceholderProps) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className="border-t border-border/50 opacity-50">
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full flex items-center gap-1.5 px-4 py-1.5 text-xs text-muted-foreground hover:opacity-80 cursor-pointer"
      >
        {expanded ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
        <span className="font-medium">{label}</span>
      </button>
      {expanded && (
        <div className="px-4 pb-2 text-[11px] text-muted-foreground italic">
          {detail || 'Not available — context data added in future phase'}
        </div>
      )}
    </div>
  )
}
