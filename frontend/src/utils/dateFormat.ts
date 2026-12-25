export function dateLocaleFor(appLocale?: string): string {
  return (appLocale || '').toLowerCase().startsWith('en') ? 'en-US' : 'es-ES'
}

export function formatLocalDateTime(
  raw: string | null | undefined,
  appLocale?: string
): string {
  const clean = (raw || '').trim()
  if (!clean) return ''
  const dt = new Date(clean)
  if (Number.isNaN(dt.getTime())) return clean
  return dt.toLocaleString(dateLocaleFor(appLocale), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatLocalDate(
  raw: string | null | undefined,
  appLocale?: string
): string {
  const clean = (raw || '').trim()
  if (!clean) return ''
  // G18: parse date-only ISO strings as local calendar dates so UTC-3/UTC-4 never shifts back 1 day.
  const dateOnly = /^(\d{4})-(\d{2})-(\d{2})$/.exec(clean)
  const dt = dateOnly
    ? new Date(Number(dateOnly[1]), Number(dateOnly[2]) - 1, Number(dateOnly[3]))
    : new Date(clean)
  if (Number.isNaN(dt.getTime())) return clean
  return dt.toLocaleDateString(dateLocaleFor(appLocale), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  })
}
