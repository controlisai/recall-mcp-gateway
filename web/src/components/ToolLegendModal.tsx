import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

interface ToolLegendModalProps {
  onClose: () => void
}

export default function ToolLegendModal({ onClose }: ToolLegendModalProps) {
  return (
    <Dialog open={true} onOpenChange={() => onClose()}>
      <DialogContent className="max-w-3xl max-h-[85vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>Tool Badge Legend</DialogTitle>
        </DialogHeader>

        <div className="space-y-6 py-4">
          {/* MCP SERVER ANNOTATIONS */}
          <section className="space-y-3">
            <h3 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              MCP Server Annotations
            </h3>
            <p className="text-xs text-muted-foreground">
              Hints from the upstream MCP server about tool behavior.
            </p>
            <div className="space-y-3 ml-2">
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(59, 130, 246, 0.1)',
                    color: 'var(--accent)',
                  }}
                >
                  RO
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Read-Only</div>
                  <div className="text-xs text-muted-foreground">
                    Server declares this tool has no side effects.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(139, 92, 246, 0.1)',
                    color: '#8b5cf6',
                  }}
                >
                  IK
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Idempotent</div>
                  <div className="text-xs text-muted-foreground">
                    Multiple calls produce the same result.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(245, 158, 11, 0.1)',
                    color: 'var(--amber)',
                  }}
                >
                  OW
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Open World</div>
                  <div className="text-xs text-muted-foreground">
                    Tool can reach external systems (network, APIs, etc).
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(239, 68, 68, 0.1)',
                    color: 'var(--red)',
                  }}
                >
                  ⚠D
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Destructive Signal</div>
                  <div className="text-xs text-muted-foreground">
                    In addition to operation type, MCP server or schema hints destructive behavior.
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* GOVERNANCE STATUS */}
          <section className="space-y-3 pt-2 border-t border-border/30">
            <h3 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Governance Status
            </h3>
            <p className="text-xs text-muted-foreground">Whether rules exist to control this tool.</p>
            <div className="space-y-3 ml-2">
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(34, 197, 94, 0.1)',
                    color: 'var(--green)',
                  }}
                >
                  ✓ governed
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Tool is Governed</div>
                  <div className="text-xs text-muted-foreground">
                    One or more rules exist for this high-risk tool.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'rgba(245, 158, 11, 0.1)',
                    color: 'var(--amber)',
                  }}
                >
                  ⚠ ungoverned
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Tool is Ungoverned</div>
                  <div className="text-xs text-muted-foreground">
                    No rules exist — agents can call this high-risk tool without restrictions.
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* OPERATION TYPE (7 Categories) */}
          <section className="space-y-3 pt-2 border-t border-border/30">
            <h3 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Operation Type (7 Categories)
            </h3>
            <p className="text-xs text-muted-foreground">
              Auto-detected from tool name, description, and schema.
            </p>
            <div className="space-y-3 ml-2">
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--muted) 15%, transparent)',
                    color: 'var(--muted)',
                  }}
                >
                  READ
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Read-Only Retrieval</div>
                  <div className="text-xs text-muted-foreground">
                    List, get, fetch, search, describe — no data modifications.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--amber) 15%, transparent)',
                    color: 'var(--amber)',
                  }}
                >
                  WRITE
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Create or Modify</div>
                  <div className="text-xs text-muted-foreground">
                    Create, update, insert, modify, patch — reversible changes.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--red) 15%, transparent)',
                    color: 'var(--red)',
                  }}
                >
                  DELETE
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Destructive</div>
                  <div className="text-xs text-muted-foreground">
                    Delete, drop, remove, purge, truncate — irreversible operations.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--red) 15%, transparent)',
                    color: 'var(--red)',
                  }}
                >
                  EXEC
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Code Execution</div>
                  <div className="text-xs text-muted-foreground">
                    Execute, run, eval, shell, script — highest risk category.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--purple) 15%, transparent)',
                    color: 'var(--purple)',
                  }}
                >
                  EXTERNAL
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">External Communication</div>
                  <div className="text-xs text-muted-foreground">
                    Send, email, message, post, notify, publish — outbound network calls with side effects.
                  </div>
                </div>
              </div>
              <div className="flex gap-3">
                <span
                  className="text-xs font-semibold px-2 py-1 rounded whitespace-nowrap"
                  style={{
                    background: 'color-mix(in srgb, var(--amber) 15%, transparent)',
                    color: 'var(--amber)',
                  }}
                >
                  TRANSFER
                </span>
                <div>
                  <div className="text-xs font-semibold text-foreground">Data Transfer</div>
                  <div className="text-xs text-muted-foreground">
                    Upload, transfer, export, download, import, sync — data movement and exposure risk.
                  </div>
                </div>
              </div>
            </div>
          </section>

          {/* RISK LEVELS (Group Headers) */}
          <section className="space-y-3 pt-2 border-t border-border/30">
            <h3 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Risk Levels (Group Headers)
            </h3>
            <p className="text-xs text-muted-foreground">Tools are grouped by this overall risk classification.</p>
            <div className="space-y-2 ml-2">
              <div className="text-xs">
                <span
                  className="font-semibold"
                  style={{ color: 'var(--red)' }}
                >
                  CRITICAL
                </span>
                {' '}— Code execution or destructive operations (DELETE, EXEC).
              </div>
              <div className="text-xs">
                <span
                  className="font-semibold"
                  style={{ color: 'var(--amber)' }}
                >
                  HIGH
                </span>
                {' '}— Data writes, transfers, external comms with side effects.
              </div>
              <div className="text-xs">
                <span
                  className="font-semibold"
                  style={{ color: 'var(--accent)' }}
                >
                  MEDIUM
                </span>
                {' '}— Bounded writes, specific record modifications.
              </div>
              <div className="text-xs">
                <span
                  className="font-semibold"
                  style={{ color: 'var(--muted)' }}
                >
                  LOW
                </span>
                {' '}— Read-only operations with no side effects.
              </div>
            </div>
          </section>

          {/* GOVERNANCE DIMENSIONS (5 Recall Alignments) */}
          <section className="space-y-3 pt-2 border-t border-border/30">
            <h3 className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
              Governance Dimensions (5 Recall-Aligned)
            </h3>
            <p className="text-xs text-muted-foreground">
              These dimensions align with the Recall platform intent registry.
            </p>
            <div className="space-y-3 ml-2">
              <div>
                <div className="text-xs font-semibold text-foreground mb-1">Risk Tier</div>
                <div className="text-xs text-muted-foreground">
                  <span className="font-mono">LOW</span> / <span className="font-mono">SENSITIVE</span> /{' '}
                  <span className="font-mono">DESTRUCTIVE</span>
                </div>
              </div>
              <div>
                <div className="text-xs font-semibold text-foreground mb-1">Blast Radius</div>
                <div className="text-xs text-muted-foreground">
                  <span className="font-mono">LOW</span> / <span className="font-mono">MEDIUM</span> /{' '}
                  <span className="font-mono">HIGH</span> / <span className="font-mono">CRITICAL</span>
                </div>
              </div>
              <div>
                <div className="text-xs font-semibold text-foreground mb-1">Reversible</div>
                <div className="text-xs text-muted-foreground">
                  <span className="font-mono">true</span> / <span className="font-mono">false</span>
                </div>
              </div>
              <div>
                <div className="text-xs font-semibold text-foreground mb-1">Data Sensitivity</div>
                <div className="text-xs text-muted-foreground">
                  <span className="font-mono">MINIMAL</span> / <span className="font-mono">PII</span> /{' '}
                  <span className="font-mono">PHI</span>
                </div>
              </div>
              <div>
                <div className="text-xs font-semibold text-foreground mb-1">Authority Requirement</div>
                <div className="text-xs text-muted-foreground">
                  <span className="font-mono">NONE</span> / <span className="font-mono">CONDITIONAL</span> /{' '}
                  <span className="font-mono">ALWAYS</span>
                </div>
              </div>
            </div>
          </section>
        </div>

        <div className="flex justify-end pt-4 border-t border-border/30">
          <button
            onClick={onClose}
            className="px-4 py-2 text-xs font-semibold text-muted-foreground hover:text-foreground transition-colors"
          >
            Close
          </button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
