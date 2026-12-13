import { useCallback, useState } from 'react'

interface ConfirmModalProps {
  title: string
  message: string
  confirmLabel?: string
  variant?: 'danger' | 'default'
  children?: React.ReactNode
  onConfirm: () => void
  onCancel: () => void
}

export function ConfirmModal({ title, message, confirmLabel = 'Confirm', variant = 'default', children, onConfirm, onCancel }: ConfirmModalProps) {
  return (
    <div style={{
      position: 'fixed', inset: 0, background: 'rgba(0,0,0,0.6)', display: 'flex',
      alignItems: 'center', justifyContent: 'center', zIndex: 1000,
    }} onClick={onCancel}>
      <div onClick={e => e.stopPropagation()} style={{
        background: 'var(--surface)', border: '1px solid var(--border)', borderRadius: '8px',
        padding: '24px', maxWidth: '420px', width: '90%',
      }}>
        <div style={{ fontSize: '15px', fontWeight: 600, color: 'var(--text)', marginBottom: '12px' }}>
          {title}
        </div>
        <div style={{ fontSize: '13px', color: 'var(--muted)', marginBottom: '16px' }}>
          {message}
        </div>
        {children}
        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: '8px', marginTop: '16px' }}>
          <button onClick={onCancel} style={{
            padding: '6px 16px', borderRadius: '6px', fontSize: '13px', fontWeight: 500,
            background: 'transparent', border: '1px solid var(--border)', color: 'var(--text)', cursor: 'pointer',
          }}>Cancel</button>
          <button onClick={onConfirm} style={{
            padding: '6px 16px', borderRadius: '6px', fontSize: '13px', fontWeight: 500,
            background: variant === 'danger' ? 'var(--red)' : 'var(--accent)',
            border: 'none', color: '#fff', cursor: 'pointer',
          }}>{confirmLabel}</button>
        </div>
      </div>
    </div>
  )
}

// Hook for simple confirm/cancel flow
export function useConfirmModal() {
  const [state, setState] = useState<{ title: string; message: string; confirmLabel?: string; variant?: 'danger' | 'default'; onConfirm: () => void } | null>(null)

  const confirm = useCallback((opts: { title: string; message: string; confirmLabel?: string; variant?: 'danger' | 'default'; onConfirm: () => void }) => {
    setState(opts)
  }, [])

  const modal = state ? (
    <ConfirmModal
      title={state.title}
      message={state.message}
      confirmLabel={state.confirmLabel}
      variant={state.variant}
      onConfirm={() => { state.onConfirm(); setState(null) }}
      onCancel={() => setState(null)}
    />
  ) : null

  return { confirm, modal }
}
