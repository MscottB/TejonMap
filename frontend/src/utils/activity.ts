import type { MessageKey } from '../i18n'
import type { ActivityStat } from '../types/api'

export type EveryUnit = 'seconds' | 'minutes' | 'hours' | 'days'

// Average gap between runs over the window the server kept statistics for; null when nothing ran.
export function averageInterval(runCount: number, windowSeconds: number): { n: number; unit: EveryUnit } | null {
  if (runCount <= 0 || windowSeconds <= 0) return null
  const s = windowSeconds / runCount
  if (s < 60) return { n: Math.max(1, Math.round(s)), unit: 'seconds' }
  if (s < 3600) return { n: Math.round(s / 60), unit: 'minutes' }
  if (s < 86400) return { n: Math.round(s / 3600), unit: 'hours' }
  return { n: Math.round(s / 86400), unit: 'days' }
}

type Translate = (key: MessageKey, params?: Record<string, string | number>) => string

// "≈ cada 1 h · 24 ejecuciones en 2 días": the counters only cover the server's own window.
export function describeFrequency(stat: ActivityStat, t: Translate): string {
  const every = averageInterval(stat.run_count, stat.window_seconds)
  if (!every) return t('activity.neverRan')
  const span = averageInterval(1, stat.window_seconds)!
  return t('activity.frequency', {
    every: t(`activity.every.${every.unit}`, { n: every.n }),
    runs: stat.run_count,
    span: t(`activity.span.${span.unit}`, { n: span.n }),
  })
}

// The backend sends failed | succeeded | retry | canceled | running.
export function statusLabel(status: string, t: Translate): string {
  return t(`activity.status.${status}` as MessageKey)
}
