import type { BaselineCategory } from '../types/api'

export const BASELINE_CATEGORIES: BaselineCategory[] = [
  'pre_deploy',
  'post_deploy',
  'audit',
  'migration',
  'manual',
]

export function baselineCategoryBadgeClass(category: string): string {
  switch ((category || '').trim().toLowerCase()) {
    case 'pre_deploy':
      return 'border-amber-300 bg-amber-50 text-amber-900'
    case 'post_deploy':
      return 'border-emerald-300 bg-emerald-50 text-emerald-900'
    case 'audit':
      return 'border-indigo-300 bg-indigo-50 text-indigo-900'
    case 'migration':
      return 'border-sky-300 bg-sky-50 text-sky-900'
    default:
      return 'border-slate-300 bg-slate-100 text-slate-700'
  }
}

export function baselineCategoryKey(category: string): string {
  const norm = (category || '').trim().toLowerCase()
  if (BASELINE_CATEGORIES.includes(norm as BaselineCategory)) {
    return `history.cat_${norm}`
  }
  return 'history.cat_manual'
}

export function formatBaselineBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  const kb = bytes / 1024
  if (kb < 1024) return `${kb.toFixed(kb >= 100 ? 0 : 1)} KB`
  return `${(kb / 1024).toFixed(2)} MB`
}

export function shortHash(hash: string): string {
  const clean = (hash || '').trim()
  return clean.length > 10 ? clean.slice(0, 10) : clean
}

export function formatBaselineDate(iso: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function localDateBoundToRFC3339(ymd: string, endOfDay: boolean): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec((ymd || '').trim())
  if (!m) return ymd
  const y = Number(m[1])
  const mo = Number(m[2]) - 1
  const d = Number(m[3])
  const dt = endOfDay
    ? new Date(y, mo, d, 23, 59, 59, 999)
    : new Date(y, mo, d, 0, 0, 0, 0)
  return Number.isNaN(dt.getTime()) ? ymd : dt.toISOString()
}

export function formatLocalDateTimeLabel(d: Date = new Date()): string {
  const y = d.getFullYear()
  const mo = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  return `${y}-${mo}-${day} ${hh}:${mm}`
}
