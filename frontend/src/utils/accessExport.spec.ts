import { describe, expect, it } from 'vitest'
import { buildAccessGovernanceCSV, buildAccessGovernanceMarkdown } from './accessExport'
import type { AccessAccountSummary, AccessGovernanceReport } from '../types/api'

const sampleReport: AccessGovernanceReport = {
  server_id: 'srv-1',
  server_name: 'SQL-CORP-01',
  engine: 'mssql',
  visibility: {
    level: 'partial',
    can_scan_principals: true,
    can_scan_permissions: true,
    can_scan_sessions: false,
    last_scanned_at: '2026-12-16T10:00:00Z',
    limitations: [
      {
        code: 'MISSING_PERM',
        scope: 'server',
        severity: 'warning',
        message: 'Limited on SQL-CORP-01 (10.20.30.40)',
        remediation_sql: "CREATE USER a IDENTIFIED BY 'TopSecret123'",
      },
    ],
    warnings: [],
  },
  summary: {
    total_accounts: 1,
    system_principals: 0,
    admin_accounts: 0,
    write_accounts: 1,
    execute_accounts: 0,
    read_only_accounts: 0,
    documented_accounts: 1,
    undocumented_accounts: 0,
    disabled_accounts: 0,
  },
  databases: [],
  accounts: [],
}

const sampleAccounts: AccessAccountSummary[] = [
  {
    principal: {
      id: 'p1',
      server_id: 'srv-1',
      database_id: '',
      name: 'CORP\\jperez',
      principal_type: 'WINDOWS_LOGIN',
      is_superuser_or_sysadmin: false,
      is_disabled: false,
      metadata_json: '{}',
    },
    database_name: '',
    is_system: false,
    access_level: 'write',
    databases: ['ERP'],
    inherited_roles: ['db_datawriter'],
    routine_count: 5,
    object_count: 10,
    permission_count: 15,
    active_session_count: 1,
    observed_apps: [],
    custody_key: 'srv-1/_server/CORP\\jperez',
    custody: {
      assigned_to: 'Juan Perez (jperez@empresa.cl)',
      owner_area: 'Finanzas SQL-CORP-01',
      ticket_ref: 'INC-100',
      granted_at: '2026-01-01',
      purpose: 'Acceso desde 10.20.30.40',
      notes: 'password=CustodySecret99',
    },
  },
]

describe('accessExport redaction (D8)', () => {
  it('redacts server name, accounts, IPs, emails, and secrets in CSV and Markdown when redactHosts=true', () => {
    const csv = buildAccessGovernanceCSV(sampleReport, sampleAccounts, { redactHosts: true })
    const md = buildAccessGovernanceMarkdown(sampleReport, sampleAccounts, '', { redactHosts: true })

    for (const out of [csv, md]) {
      for (const leaked of ['SQL-CORP-01', 'CORP\\jperez', '10.20.30.40', 'jperez@empresa.cl', 'TopSecret123', 'CustodySecret99']) {
        expect(out.toLowerCase()).not.toContain(leaked.toLowerCase())
      }
      expect(out).toContain('HOST_01')
      expect(out).toContain('LOGIN_01')
    }
  })

  it('F27 includes DENY count column in CSV and DENY column + total in Markdown', () => {
    const accWithDeny: AccessAccountSummary[] = [
      { ...sampleAccounts[0]!, deny_count: 3 },
    ]
    const csv = buildAccessGovernanceCSV(sampleReport, accWithDeny, { redactHosts: false })
    const md = buildAccessGovernanceMarkdown(sampleReport, accWithDeny, '', { redactHosts: false })
    expect(csv.split('\r\n')[0]).toContain('DenyCount')
    expect(csv).toContain(',3,')
    expect(md).toContain('| DENY |')
    expect(md).toContain('Total DENY')
    expect(md).toContain('3')
  })

  it('G23 quotes semicolon CSV values and escapes angle brackets in Markdown', () => {
    const acc: AccessAccountSummary[] = [{
      ...sampleAccounts[0]!,
      custody: { ...sampleAccounts[0]!.custody!, owner_area: 'Ops;Core <script>x</script>' },
    }]
    const csv = buildAccessGovernanceCSV(sampleReport, acc, { redactHosts: false })
    const md = buildAccessGovernanceMarkdown(sampleReport, acc, '', { redactHosts: false })
    expect(csv).toContain('"Ops;Core <script>x</script>"')
    expect(md).not.toContain('<script>')
    expect(md).toContain('&lt;script&gt;')
  })

  it('G29 exports per-database access level when dbFilter is provided', () => {
    const ownerAcc: AccessAccountSummary[] = [{
      ...sampleAccounts[0]!,
      access_level: 'admin',
      databases: ['D1', 'D2'],
      database_levels: { D1: 'admin', D2: 'read' },
    }]
    const csv = buildAccessGovernanceCSV(sampleReport, ownerAcc, { redactHosts: false, dbFilter: 'D2' })
    const md = buildAccessGovernanceMarkdown(sampleReport, ownerAcc, 'D2', { redactHosts: false })
    expect(csv).toContain(',read,')
    expect(csv).not.toContain(',admin,')
    expect(md).toContain('Level (D2)')
    expect(md).toContain('| read |')
    expect(md).not.toContain('| admin |')
  })
})
