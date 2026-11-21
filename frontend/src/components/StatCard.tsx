import type { ReactNode } from 'react'

interface StatCardProps {
  label: string
  value: ReactNode
  hint?: string
  icon: ReactNode
}

export function StatCard({ label, value, hint, icon }: StatCardProps) {
  return (
    <div className="card flex items-start justify-between gap-3">
      <div>
        <p className="card-title">{label}</p>
        <p className="mt-2 text-2xl font-semibold text-white">{value}</p>
        {hint && <p className="mt-1 text-xs text-muted">{hint}</p>}
      </div>
      <span className="rounded-xl border border-edge bg-panel-strong p-2 text-accent" aria-hidden="true">
        {icon}
      </span>
    </div>
  )
}
