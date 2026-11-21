interface MeterProps {
  value: number
  max: number
  label?: string
}

export function Meter({ value, max, label }: MeterProps) {
  const safeMax = max > 0 ? max : 1
  const percent = Math.min(100, Math.max(0, Math.round((value / safeMax) * 100)))
  return (
    <div>
      {label && (
        <div className="mb-1.5 flex items-center justify-between text-xs text-muted">
          <span>{label}</span>
          <span className="font-mono text-slate-300">
            {value} / {max}
          </span>
        </div>
      )}
      <div
        className="h-2 overflow-hidden rounded-full bg-panel-strong"
        role="progressbar"
        aria-valuenow={value}
        aria-valuemin={0}
        aria-valuemax={max}
        aria-label={label ?? 'Usage'}
      >
        <div
          className={`h-full rounded-full transition-all ${percent >= 90 ? 'bg-bad' : percent >= 70 ? 'bg-warn' : 'bg-accent'}`}
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  )
}
