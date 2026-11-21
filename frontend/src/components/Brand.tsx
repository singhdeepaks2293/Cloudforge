import { CloudCog } from 'lucide-react'

export function Brand({ subtitle = true }: { subtitle?: boolean }) {
  return (
    <div className="flex items-center gap-3">
      <span className="grid size-10 place-items-center rounded-xl border border-accent/30 bg-accent/10 text-accent">
        <CloudCog className="size-5" aria-hidden="true" />
      </span>
      <div>
        <p className="text-lg font-semibold tracking-tight text-white">CloudForge</p>
        {subtitle && <p className="text-xs text-muted">Local cloud engineering lab</p>}
      </div>
    </div>
  )
}
