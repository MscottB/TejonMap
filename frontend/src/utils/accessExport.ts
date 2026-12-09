import type { AccessAccountSummary, AccessGovernanceReport } from '../types/api'

function escapeCsvCell(raw: string): string {
  const val = String(raw ?? '')
  const safe = /^[=+\-@\t\r]/.test(val) ? `'${val}` : val
  if (/[",\r\n]/.test(safe)) {
    return `"${safe.replace(/"/g, '""')}"`
  }
  return safe
}

function escapeMdCell(raw: string): string {
  return String(raw ?? '')
    .replace(/\|/g, '\\|')
    .replace(/\r?\n/g, ' ')
    .trim()
}

export function buildAccessGovernanceCSV(
  report: AccessGovernanceReport,
  accounts: AccessAccountSummary[]
): string {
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
    'ActiveSessions',
    'Purpose',
    'Notes',
  ]
  const lines = [headers.join(',')]
  for (const acc of accounts) {
    const row = [
      report.server_name,
      acc.principal.name,
      acc.principal.principal_type,
      acc.database_name || '_server',
      acc.access_level,
      acc.principal.is_disabled ? 'true' : 'false',
      acc.custody?.assigned_to ?? '',
      acc.custody?.owner_area ?? '',
      acc.custody?.ticket_ref ?? '',
      acc.custody?.granted_at ?? '',
      acc.databases.join('; '),
      acc.inherited_roles.join('; '),
      String(acc.routine_count),
      String(acc.object_count),
      String(acc.active_session_count),
      acc.custody?.purpose ?? '',
      acc.custody?.notes ?? '',
    ]
    lines.push(row.map(escapeCsvCell).join(','))
  }
  return lines.join('\r\n') + '\r\n'
}

export function buildAccessGovernanceMarkdown(
  report: AccessGovernanceReport,
  accounts: AccessAccountSummary[],
  dbFilter: string
): string {
  const lines: string[] = [
    `# Access & Accounts Report — ${report.server_name} (${report.engine.toUpperCase()})`,
    '',
    `- **Visibility:** ${report.visibility.level}`,
    `- **Last scan:** ${report.visibility.last_scanned_at || 'N/A'}`,
    `- **Database filter:** ${dbFilter || 'All databases'}`,
    `- **Accounts shown:** ${accounts.length}`,
    '',
  ]

  if (report.visibility.limitations.length > 0) {
    lines.push('## Visibility Limitations', '')
    for (const lim of report.visibility.limitations) {
      lines.push(`- **[${lim.severity.toUpperCase()}] ${lim.code}:** ${lim.message}`)
      if (lim.remediation_sql) {
        lines.push(`  - SQL: \`${lim.remediation_sql}\``)
      }
    }
    lines.push('')
  }

  lines.push(
    '| Account | Type | Level | Delivered To | Area / Ticket | Databases | SPs | Objects | Roles |',
    '|---|---|---|---|---|---|---:|---:|---|'
  )
  for (const acc of accounts) {
    const areaTicket = [acc.custody?.owner_area, acc.custody?.ticket_ref].filter(Boolean).join(' · ')
    lines.push(
      `| ${escapeMdCell(acc.principal.name)} | ${escapeMdCell(acc.principal.principal_type)} | ${escapeMdCell(acc.access_level)} | ${escapeMdCell(acc.custody?.assigned_to || '—')} | ${escapeMdCell(areaTicket || '—')} | ${escapeMdCell(acc.databases.join(', ') || acc.database_name || '—')} | ${acc.routine_count} | ${acc.object_count} | ${escapeMdCell(acc.inherited_roles.join(', ') || '—')} |`
    )
  }
  lines.push('')
  return lines.join('\n')
}
