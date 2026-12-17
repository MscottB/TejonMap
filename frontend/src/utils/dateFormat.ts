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
  const dt = new Date(clean)
  if (Number.isNaN(dt.getTime())) return clean
  return dt.toLocaleDateString(dateLocaleFor(appLocale), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  })
}
