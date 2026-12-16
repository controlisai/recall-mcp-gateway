import { Cpu, Sparkles } from 'lucide-react'

export function ModelsPlaceholder() {
  return (
    <div style={{
      height: '100%', display: 'flex', alignItems: 'center', justifyContent: 'center',
      padding: '40px',
    }}>
      <div style={{ maxWidth: '480px', textAlign: 'center' }}>
        <div style={{
          width: '64px', height: '64px', borderRadius: '16px',
          background: 'hsl(var(--c-primary) / 0.1)',
          display: 'flex', alignItems: 'center', justifyContent: 'center',
          margin: '0 auto 24px',
        }}>
          <Cpu size={32} style={{ color: 'hsl(var(--c-primary))' }} />
        </div>

        <h2 style={{
          fontSize: '20px', fontWeight: 700,
          color: 'var(--text)', marginBottom: '8px',
        }}>
          Models
        </h2>

        <p style={{
          fontSize: '14px', color: 'var(--muted)', lineHeight: 1.6,
          marginBottom: '24px',
        }}>
          Connect LLM providers to govern AI model calls alongside tool calls.
          Model proxy is coming soon.
        </p>

        <div style={{
          textAlign: 'left', padding: '16px 20px',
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
