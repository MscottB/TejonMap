import type { MessageKey } from '../i18n'
import type { DatabaseActivitySummary, DatabaseActivityVerdict } from '../types/api'
import { formatLocalDateTime } from './dateFormat'

type Translate = (key: MessageKey, params?: Record<string, string | number>) => string

export function activityBadgeClass(act: DatabaseActivitySummary): string {
  switch (act.verdict) {
    case 'active':
      return 'border-emerald-200 bg-emerald-50 text-emerald-800'
    case 'quiet':
      return act.days_since_activity >= 90
        ? 'border-rose-200 bg-rose-50 text-rose-800'
        : 'border-amber-200 bg-amber-50 text-amber-900'
    case 'active_no_date':
      return 'border-sky-200 bg-sky-50 text-sky-800'
    case 'short_window':
      return 'border-slate-200 bg-slate-100 text-slate-600'
    default:
      return 'border-slate-200 bg-slate-50 text-slate-500'
  }
}

export function formatActivityShortLabel(
  act: DatabaseActivitySummary | null | undefined,
  t: Translate,
  locale?: string
): string {
  if (!act || act.verdict === 'unknown') return ''
  if (act.verdict === 'active') {
    if (act.active_sessions > 0) {
      if (act.captured_at) {
        return t('activity.verdict.activeSessionsAt', {
          count: act.active_sessions,
          at: formatLocalDateTime(act.captured_at, locale),
        })
      }
      return t('activity.verdict.activeSessions', { count: act.active_sessions })
    }
    if (act.days_since_activity === 0) return t('activity.verdict.activeToday')
    if (act.days_since_activity > 0) {
      return t('activity.verdict.activeDaysAgo', { days: act.days_since_activity })
    }
    return t('activity.verdict.active')
  }
  if (act.verdict === 'quiet') {
    return act.days_since_activity >= 0
      ? t('activity.verdict.quietDays', { days: act.days_since_activity })
      : t('activity.verdict.quiet')
  }
  if (act.verdict === 'active_no_date') {
    return t('activity.verdict.activeNoDate')
  }
  if (act.verdict === 'short_window') {
    return act.observation_days >= 0
      ? t('activity.verdict.shortWindowDays', { days: act.observation_days })
      : t('activity.verdict.shortWindow')
  }
  return ''
}

export function formatActivityTooltip(
  act: DatabaseActivitySummary | null | undefined,
  t: Translate,
  locale?: string
): string {
  if (!act) return ''
  const parts: string[] = []
  const short = formatActivityShortLabel(act, t, locale)
  if (short) parts.push(short)
  if (act.last_activity_at) {
    const formatted = formatLocalDateTime(act.last_activity_at, locale)
    parts.push(
      act.activity_source === 'delta'
        ? t('activity.verdict.lastUseDelta', { at: formatted })
        : t('activity.verdict.lastUseAt', { at: formatted })
    )
  }
  if (act.observation_since) {
    parts.push(
      t('activity.verdict.observedSince', {
        since: formatLocalDateTime(act.observation_since, locale),
      })
    )
  }
  if (act.captured_at) {
    parts.push(
      t('activity.verdict.capturedAt', {
        at: formatLocalDateTime(act.captured_at, locale),
      })
    )
  }
  if (act.restarted_after_last_use) {
    parts.push(t('activity.verdict.restartedCaveat'))
  }
  if (act.inbound_refs > 0) {
    parts.push(t('activity.verdict.inboundRefsWarn', { count: act.inbound_refs }))
  }
  return parts.join(' · ')
}

const VERDICT_SORT_RANK: Record<DatabaseActivityVerdict, number> = {
  quiet: 0,
  short_window: 1,
  unknown: 2,
  active_no_date: 3,
  active: 4,
}

export function compareActivityIdleFirst(
  a: DatabaseActivitySummary | null | undefined,
  b: DatabaseActivitySummary | null | undefined,
  nameA: string,
  nameB: string
): number {
  const rankA = VERDICT_SORT_RANK[a?.verdict ?? 'unknown'] ?? 2
  const rankB = VERDICT_SORT_RANK[b?.verdict ?? 'unknown'] ?? 2
  if (rankA !== rankB) return rankA - rankB
  if (rankA === 0 || rankA === 4) {
    const daysA = a?.days_since_activity ?? -1
    const daysB = b?.days_since_activity ?? -1
    if (daysA !== daysB) return daysB - daysA
  }
  return nameA.localeCompare(nameB)
}
