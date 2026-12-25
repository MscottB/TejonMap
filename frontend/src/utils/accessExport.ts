import type { AccessAccountSummary, AccessGovernanceReport } from '../types/api'
import { effectiveAccountAccessLevel } from './roleDescriptions'

function escapeCsvCell(raw: string): string {
  const val = String(raw ?? '')
  const safe = /^[=+\-@\t\r]/.test(val) ? `'${val}` : val
  if (/[",;\r\n]/.test(safe)) {
    return `"${safe.replace(/"/g, '""')}"`
  }
  return safe
}

function escapeMdCell(raw: string): string {
  return String(raw ?? '')
    .replace(/\|/g, '\\|')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/\r?\n/g, ' ')
    .trim()
}

export interface AccessExportOptions {
  redactHosts?: boolean
  dbFilter?: string
}

function escapeRegExp(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function sanitizeSecretsText(raw: string): string {
  if (!raw) return ''
  let out = raw
  out = out.replace(/(\bAuthorization\s*:\s*(?:Bearer|Basic|Token|ApiKey)\s+)([^\s'";,\r\n}]+)/gi, '$1***REDACTED***')
  out = out.replace(/(\bIDENTIFIED\s+(?:WITH\s+[A-Za-z0-9_'"`-]+\s+)?BY\s+)(?:'(?:''|[^'])*'|"[^"]*"|[^\s;]+)/gi, "$1'***REDACTED***'")
  out = out.replace(
    /(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?(?:password|passwd|passphrase|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|sig)\s*=\s*)(?:'(?:''|[^'])*'|"[^"]*"|[^\s;'",)]+)/gi,
    '$1$2***REDACTED***'
  )
  return out
}

function createExportRedactor(report: AccessGovernanceReport, accounts: AccessAccountSummary[]) {
  const hostMap = new Map<string, string>()
  const loginMap = new Map<string, string>()
  const emailMap = new Map<string, string>()
  let hostSeq = 0
  let ipSeq = 0
  let loginSeq = 0
  let emailSeq = 0

  const isIPv4 = (v: string) => /^(?:\d{1,3}\.){3}\d{1,3}$/.test(v.trim())

  const registerHost = (raw: string): string => {
    const trimmed = raw.trim()
    if (!trimmed) return ''
    const lower = trimmed.toLowerCase()
    const existing = hostMap.get(lower)
    if (existing) return existing
    const alias = isIPv4(trimmed) ? `IP_${String(++ipSeq).padStart(2, '0')}` : `HOST_${String(++hostSeq).padStart(2, '0')}`
    hostMap.set(lower, alias)
    return alias
  }

  const registerLogin = (raw: string): string => {
    const trimmed = raw.trim()
    if (!trimmed) return ''
    const lower = trimmed.toLowerCase()
    const existing = loginMap.get(lower)
    if (existing) return existing
    const alias = `LOGIN_${String(++loginSeq).padStart(2, '0')}`
    loginMap.set(lower, alias)
    return alias
  }

  const registerEmail = (raw: string): string => {
    const trimmed = raw.trim()
    if (!trimmed) return ''
    const lower = trimmed.toLowerCase()
    const existing = emailMap.get(lower)
    if (existing) return existing
    const alias = `EMAIL_${String(++emailSeq).padStart(2, '0')}`
    emailMap.set(lower, alias)
    return alias
  }

  registerHost(report.server_name)
  for (const acc of accounts) {
    registerLogin(acc.principal.name)
  }

  const redactText = (raw: string): string => {
    if (!raw) return ''
    let text = sanitizeSecretsText(raw)
    text = text.replace(/\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b/g, (m) => registerEmail(m))
    text = text.replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, (m) => registerHost(m))
    text = text.replace(/\b([A-Za-z][A-Za-z0-9._-]{1,63})\\([A-Za-z][A-Za-z0-9._$-]{1,63})\b/g, (m, _d, _u, offset, str) => {
      const prev = offset > 0 ? str[offset - 1] : ''
      const next = offset + m.length < str.length ? str[offset + m.length] : ''
      if (prev === '\\' || prev === ':' || next === '\\') return m
      return registerLogin(m)
    })

    const entries: Array<[string, string]> = [
      ...Array.from(hostMap.entries()),
      ...Array.from(loginMap.entries()),
      ...Array.from(emailMap.entries()),
    ].sort((a, b) => b[0].length - a[0].length)

    for (const [needle, alias] of entries) {
      if (!needle) continue
      const re = new RegExp(`(?<![A-Za-z0-9_-])${escapeRegExp(needle)}(?![A-Za-z0-9_-])`, 'gi')
      text = text.replace(re, alias)
    }
    return text
  }

  return { registerHost, registerLogin, redactText }
}

export function buildAccessGovernanceCSV(
  report: AccessGovernanceReport,
  accounts: AccessAccountSummary[],
  options?: AccessExportOptions
): string {
  const redact = Boolean(options?.redactHosts)
  const red = redact ? createExportRedactor(report, accounts) : null
  const clean = (v: string) => (red ? red.redactText(v) : sanitizeSecretsText(v))

  const headers = [
    'Server',
    'Account',
    'Type',
    'ScopeDB',
    'AccessLevel',
    'Disabled',
    'DeliveredTo',
    'OwnerArea',
    'TicketRef',
    'GrantedAt',
    'Databases',
    'InheritedRoles',
    'RoutineCount',
    'ObjectCount',
    'DenyCount',
    'ActiveSessions',
    'Purpose',
    'Notes',
  ]
  const dbFilter = (options?.dbFilter ?? '').trim()
  const serverLabel = red ? red.registerHost(report.server_name) || 'HOST_01' : report.server_name
  const lines = [headers.join(',')]
  for (const acc of accounts) {
    const level = effectiveAccountAccessLevel(acc, dbFilter)
    const row = [
      serverLabel,
      red ? red.registerLogin(acc.principal.name) : acc.principal.name,
      acc.principal.principal_type,
      clean(acc.database_name || '_server'),
      level,
      acc.principal.is_disabled ? 'true' : 'false',
      clean(acc.custody?.assigned_to ?? ''),
      clean(acc.custody?.owner_area ?? ''),
      clean(acc.custody?.ticket_ref ?? ''),
      acc.custody?.granted_at ?? '',
      clean(acc.databases.join('; ')),
      clean(acc.inherited_roles.join('; ')),
      String(acc.routine_count),
      String(acc.object_count),
      String(acc.deny_count ?? 0),
      String(acc.active_session_count),
      clean(acc.custody?.purpose ?? ''),
      clean(acc.custody?.notes ?? ''),
    ]
    lines.push(row.map(escapeCsvCell).join(','))
  }
  return lines.join('\r\n') + '\r\n'
}

export function buildAccessGovernanceMarkdown(
  report: AccessGovernanceReport,
  accounts: AccessAccountSummary[],
  dbFilter: string,
  options?: AccessExportOptions
): string {
  const redact = Boolean(options?.redactHosts)
  const red = redact ? createExportRedactor(report, accounts) : null
  const clean = (v: string) => (red ? red.redactText(v) : sanitizeSecretsText(v))
  const serverLabel = red ? red.registerHost(report.server_name) || 'HOST_01' : report.server_name

  const totalDeny = accounts.reduce((sum, acc) => sum + (acc.deny_count ?? 0), 0)
  const lines: string[] = [
    `# Access & Accounts Report — ${serverLabel} (${report.engine.toUpperCase()})`,
    '',
    `- **Visibility:** ${report.visibility.level}`,
    `- **Last scan:** ${report.visibility.last_scanned_at || 'N/A'}`,
    `- **Database filter:** ${clean(dbFilter) || 'All databases'}`,
    `- **Accounts shown:** ${accounts.length}`,
    `- **Total DENY:** ${totalDeny}`,
  ]
  if (redact) {
    lines.push('- **Hosts anonymized:** true')
  }
  lines.push('')

  if (report.visibility.limitations.length > 0) {
    lines.push('## Visibility Limitations', '')
    for (const lim of report.visibility.limitations) {
      lines.push(`- **[${lim.severity.toUpperCase()}] ${lim.code}:** ${clean(lim.message)}`)
      if (lim.remediation_sql) {
        lines.push(`  - SQL: \`${clean(lim.remediation_sql)}\``)
      }
    }
    lines.push('')
  }

  const levelColHeader = dbFilter.trim()
    ? `Level (${escapeMdCell(clean(dbFilter))})`
    : 'Level'
  lines.push(
    `| Account | Type | ${levelColHeader} | Delivered To | Area / Ticket | Databases | SPs | Objects | DENY | Roles |`,
    '|---|---|---|---|---|---|---:|---:|---:|---|'
  )
  for (const acc of accounts) {
    const areaTicket = [clean(acc.custody?.owner_area ?? ''), clean(acc.custody?.ticket_ref ?? '')].filter(Boolean).join(' · ')
    const acctName = red ? red.registerLogin(acc.principal.name) : acc.principal.name
    const level = effectiveAccountAccessLevel(acc, dbFilter)
    lines.push(
      `| ${escapeMdCell(acctName)} | ${escapeMdCell(acc.principal.principal_type)} | ${escapeMdCell(level)} | ${escapeMdCell(clean(acc.custody?.assigned_to ?? '') || '—')} | ${escapeMdCell(areaTicket || '—')} | ${escapeMdCell(clean(acc.databases.join(', ') || acc.database_name) || '—')} | ${acc.routine_count} | ${acc.object_count} | ${acc.deny_count ?? 0} | ${escapeMdCell(clean(acc.inherited_roles.join(', ')) || '—')} |`
    )
  }
  lines.push('')
  return lines.join('\n')
}
