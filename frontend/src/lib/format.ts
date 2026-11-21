export function formatDateTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date)
}

export function formatRelative(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  const seconds = Math.round((date.getTime() - Date.now()) / 1000)
  const formatter = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })
  const thresholds: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ['second', 60],
    ['minute', 60],
    ['hour', 24],
    ['day', 7],
    ['week', 4.35],
    ['month', 12],
    ['year', Number.POSITIVE_INFINITY],
  ]
  let amount = seconds
  for (const [unit, limit] of thresholds) {
    if (Math.abs(amount) < limit) {
      return formatter.format(Math.round(amount), unit)
    }
    amount /= limit
  }
  return formatter.format(Math.round(amount), 'year')
}

export function titleCase(value: string): string {
  return value
    .toLowerCase()
    .split(/[_\s-]+/)
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(' ')
}

export function formatMegabytes(value: number): string {
  if (value >= 1024) {
    const gib = value / 1024
    return `${Number.isInteger(gib) ? gib : gib.toFixed(1)} GiB`
  }
  return `${value} MiB`
}

export function fidelityTone(fidelity: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  switch (fidelity) {
    case 'REAL':
      return 'ok'
    case 'API_EMULATED':
    case 'PARTIAL':
    case 'SIMULATED':
      return 'warn'
    case 'UNSUPPORTED':
      return 'bad'
    default:
      return 'neutral'
  }
}

export function severityTone(severity: string): 'ok' | 'warn' | 'bad' | 'neutral' {
  switch (severity.toUpperCase()) {
    case 'INFO':
      return 'ok'
    case 'WARNING':
      return 'warn'
    case 'ERROR':
      return 'bad'
    default:
      return 'neutral'
  }
}
