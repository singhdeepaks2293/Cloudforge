import { AlertTriangle, Loader2, RotateCw } from 'lucide-react'

export function LoadingState({ label = 'Loading…' }: { label?: string }) {
  return (
    <div className="flex items-center justify-center gap-3 py-16 text-sm text-muted" role="status">
      <Loader2 className="size-4 animate-spin" aria-hidden="true" />
      {label}
    </div>
  )
}

interface ErrorStateProps {
  message: string
  onRetry?: () => void
  retryLabel?: string
}

export function ErrorState({ message, onRetry, retryLabel = 'Try again' }: ErrorStateProps) {
  return (
    <div className="card border-bad/30 bg-bad/5" role="alert">
      <div className="flex items-start gap-3">
        <AlertTriangle className="mt-0.5 size-5 shrink-0 text-bad" aria-hidden="true" />
        <div className="flex-1">
          <p className="font-semibold text-bad">Something went wrong</p>
          <p className="mt-1 text-sm text-slate-300">{message}</p>
          {onRetry && (
            <button type="button" className="btn-ghost mt-4" onClick={onRetry}>
              <RotateCw className="size-4" aria-hidden="true" />
              {retryLabel}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
