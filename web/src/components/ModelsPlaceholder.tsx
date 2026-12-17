import { Cpu, Sparkles } from 'lucide-react'
import { PageHeader } from '@/components/ui/page-header'

export function ModelsPlaceholder() {
  return (
    <div className="p-4 space-y-4">
      <PageHeader
        title="Models"
        icon={<Cpu className="w-5 h-5 text-primary" />}
        description="Connect LLM providers to govern AI model calls alongside tool calls."
      />

      <div className="bg-card rounded-lg shadow-[0_0_8px_rgba(0,0,0,0.05)] py-16 text-center">
        <div className="inline-flex p-4 rounded-2xl bg-muted/60 mb-4">
          <Cpu className="w-8 h-8 text-muted-foreground" />
        </div>
        <h3 className="text-base font-semibold mb-1">Model Proxy Coming Soon</h3>
        <p className="text-sm text-muted-foreground max-w-md mx-auto mb-6">
          Model proxy is under development. It will add governance for LLM calls alongside your tool calls.
        </p>

        <div style={{
          textAlign: 'left', padding: '16px 20px', maxWidth: '480px', margin: '0 auto',
          borderRadius: '8px', border: '1px solid var(--border)',
          background: 'var(--bg)',
        }}>
          <div style={{
            display: 'flex', alignItems: 'center', gap: '6px',
            fontSize: '12px', fontWeight: 600, color: 'var(--muted)',
            textTransform: 'uppercase', letterSpacing: '0.05em',
            marginBottom: '12px',
          }}>
            <Sparkles size={14} /> Coming soon
          </div>
          <ul style={{
            listStyle: 'none', padding: 0, margin: 0,
            fontSize: '13px', color: 'var(--text)', lineHeight: 2,
          }}>
            <li>OpenAI-compatible <code style={{ fontFamily: 'var(--mono)', fontSize: '12px', background: 'var(--code-bg)', padding: '1px 4px', borderRadius: '3px' }}>/v1/chat/completions</code> endpoint</li>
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
