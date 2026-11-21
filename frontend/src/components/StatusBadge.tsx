import type { ReactNode } from 'react'

export type Tone = 'ok' | 'warn' | 'bad' | 'neutral'

const toneClasses: Record<Tone, string> = {
  ok: 'border-ok/40 bg-ok/10 text-ok',
  warn: 'border-warn/40 bg-warn/10 text-warn',
  bad: 'border-bad/40 bg-bad/10 text-bad',
  neutral: 'border-edge bg-panel-strong text-slate-300',
}

const dotClasses: Record<Tone, string> = {
  ok: 'bg-ok',
  warn: 'bg-warn',
  bad: 'bg-bad',
  neutral: 'bg-slate-400',
}

interface StatusBadgeProps {
  label: string
  tone?: Tone
  dot?: boolean
  children?: ReactNode
}

export function StatusBadge({ label, tone = 'neutral', dot = true, children }: StatusBadgeProps) {
  return (
    <span className={`badge ${toneClasses[tone]}`}>
      {dot && <span className={`size-1.5 rounded-full ${dotClasses[tone]}`} aria-hidden="true" />}
      {children ?? label}
    </span>
  )
}
