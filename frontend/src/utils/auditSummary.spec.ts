import { afterEach, describe, expect, it } from 'vitest'
import { resetI18nForTests, setLocale, t } from '../i18n'
import type { AuditReport } from '../types/api'
import { summarizeAuditReport } from './auditSummary'

afterEach(() => {
  resetI18nForTests()
})

describe('summarizeAuditReport', () => {
  it('groups repetitive amber server and db/schema privileges into concise plain-language buckets', () => {
    setLocale('es')
    const report: AuditReport = {
      status: 'amber',
      engine_version: '16.15',
      engine_major_version: 16,
      engine_edition: 'PostgreSQL',
      recommended_ro_script: '',
      issues: [
        {
          code: 'EXCESSIVE_SERVER_ROLE',
          severity: 'amber',
          message: 'Role has privileged attribute SUPERUSER',
          detail: 'TejonMap recommends a dedicated read-only login role.',
        },
        {
          code: 'EXCESSIVE_SERVER_ROLE',
          severity: 'amber',
          message: 'Role has privileged attribute CREATEROLE',
          detail: 'TejonMap recommends a dedicated read-only login role.',
        },
        {
          code: 'EXCESSIVE_SERVER_ROLE',
          severity: 'amber',
          message: 'Role has privileged attribute CREATEDB',
          detail: 'TejonMap recommends a dedicated read-only login role.',
        },
        {
          code: 'EXCESSIVE_DB_PRIVILEGE',
          severity: 'amber',
          message: 'Role holds CREATE privilege on database postgres',
          detail: 'Revoke CREATE ON DATABASE for least-privilege scanning.',
        },
        {
          code: 'EXCESSIVE_SCHEMA_PRIVILEGE',
          severity: 'amber',
          message: 'Role holds CREATE privilege on schema "public" in postgres',
          detail: 'Revoke CREATE ON SCHEMA for least-privilege scanning.',
        },
      ],
      warnings: [],
    }

    const summary = summarizeAuditReport('amber', report, t)
    expect(summary.rawCount).toBe(5)
    expect(summary.groups).toHaveLength(2)
    expect(summary.groups[0]?.category).toBe('excessive_server')
    expect(summary.groups[0]?.count).toBe(3)
    expect(summary.groups[0]?.examples).toEqual(['SUPERUSER', 'CREATEROLE', 'CREATEDB'])
    expect(summary.groups[1]?.category).toBe('excessive_db')
    expect(summary.groups[1]?.count).toBe(2)
    expect(summary.headline.toLowerCase()).toContain('permisos elevados')
    expect(summary.actionHint).toContain('tejonmap_ro')
  })

  it('produces English plain-language summary for red missing-metadata audits', () => {
    setLocale('en')
    const report: AuditReport = {
      status: 'red',
      engine_version: '15.0',
      engine_major_version: 15,
      engine_edition: 'Standard',
      recommended_ro_script: '',
      issues: [
        {
          code: 'MISSING_VIEW_ANY_DEFINITION',
          severity: 'red',
          message: 'Login lacks VIEW ANY DEFINITION permission',
          detail: '',
        },
        {
          code: 'MISSING_DB_CONNECT',
          severity: 'red',
          message: 'Database "payroll" cannot be opened',
          detail: '',
        },
      ],
      warnings: [],
    }

    const summary = summarizeAuditReport('red', report, t)
    expect(summary.groups.map((g) => g.category)).toEqual(['missing_metadata', 'missing_connect'])
    expect(summary.headline).toContain('missing')
    expect(summary.actionHint).toContain('partial')
  })
})
