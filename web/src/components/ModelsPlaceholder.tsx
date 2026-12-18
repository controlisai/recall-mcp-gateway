import { Cpu, Sparkles } from 'lucide-react'
import { PageHeader } from '@/components/ui/page-header'

export function ModelsPlaceholder() {
  return (
    <div className="flex flex-col h-full">
      <div className="p-4 pb-3">
        <PageHeader
          title="Models"
          icon={<Cpu className="w-5 h-5 text-primary" />}
          description="Connect LLM providers to govern AI model calls alongside tool calls."
        />
      </div>

      <div className="flex-1 border-t border-border bg-card py-16 text-center">
        <div className="inline-flex p-4 rounded-2xl bg-muted/60 mb-4">
          <Cpu className="w-8 h-8 text-muted-foreground" />
        </div>
        <h3 className="text-base font-semibold mb-1">Model Proxy Coming Soon</h3>
        <p className="text-sm text-muted-foreground max-w-md mx-auto mb-6">
          Model proxy is under development. It will add governance for LLM calls alongside your tool calls.
        </p>

        <div className="text-left px-5 py-4 max-w-[480px] mx-auto rounded-lg border border-border bg-muted/30">
          <div className="flex items-center gap-1.5 text-xs font-semibold text-muted-foreground uppercase tracking-wider mb-3">
            <Sparkles size={14} /> Coming soon
          </div>
          <ul className="list-none p-0 m-0 text-[13px] text-foreground leading-8">
            <li>OpenAI-compatible <code className="font-mono text-xs bg-muted px-1 py-0.5 rounded">/v1/chat/completions</code> endpoint</li>
            <li>Cost tracking per agent per model</li>
            <li>PII detection on prompts and responses</li>
            <li>Rate limiting and cost caps per agent</li>
            <li>Unified audit trail — tool calls + model calls in one timeline</li>
          </ul>
        </div>
      </div>
    </div>
  )
}
