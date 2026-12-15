import { describe, expect, it } from 'vitest'
import { t } from '../i18n'
import type { AccessAccountSummary } from '../types/api'
import { describeRoleMeaning, isRoleSummary, unifyAccessPrincipals } from './roleDescriptions'

function makeAccount(overrides: Partial<AccessAccountSummary> & { id: string; name: string; type: string }): AccessAccountSummary {
  const { id, name, type, ...rest } = overrides
  return {
    principal: {
      id,
      server_id: 'srv-1',
      database_id: rest.database_name ? `db-${rest.database_name}` : '',
      name,
      principal_type: type,
      is_superuser_or_sysadmin: false,
      is_disabled: false,
      metadata_json: '',
    },
    database_name: '',
    is_system: false,
    access_level: 'read',
    inherited_roles: [],
    databases: [],
    routine_count: 0,
    object_count: 0,
    permission_count: 0,
    active_session_count: 0,
    observed_apps: [],
    custody_key: `srv-1/_server/${name}`,
    custody: null,
    ...rest,
  }
}

describe('roleDescriptions & unifyAccessPrincipals', () => {
  it('explains known MSSQL and PostgreSQL fixed roles and returns null for custom roles', () => {
    expect(describeRoleMeaning('db_datareader', t)).toBeTruthy()
    expect(describeRoleMeaning('DB_OWNER', t)).toBeTruthy()
    expect(describeRoleMeaning('pg_monitor', t)).toBeTruthy()
    expect(describeRoleMeaning('rol_personalizado_xyz', t)).toBeNull()
  })

  it('classifies PostgreSQL LOGIN_ROLE as account and GROUP_ROLE as role', () => {
    const pgLogin = makeAccount({ id: 'pg-1', name: 'app_user', type: 'LOGIN_ROLE' })
    const pgGroup = makeAccount({ id: 'pg-2', name: 'analytics_ro', type: 'GROUP_ROLE' })

    expect(isRoleSummary(pgLogin)).toBe(false)
    expect(isRoleSummary(pgGroup)).toBe(true)

    const accountsRes = unifyAccessPrincipals([pgLogin, pgGroup], 'accounts', true)
    expect(accountsRes.rows.map((r) => r.summary.principal.id)).toEqual(['pg-1'])

    const rolesRes = unifyAccessPrincipals([pgLogin, pgGroup], 'roles', true)
    expect(rolesRes.rows.map((r) => r.summary.principal.id)).toEqual(['pg-2'])
  })

  it('folds linked DB users under their matching server login and restores them in raw mode', () => {
    const login = makeAccount({
      id: 'p-login',
      name: 'app_ventas',
      type: 'SQL_LOGIN',
      linked_db_user_count: 2,
      databases: ['CoreERP', 'Reporting'],
      access_level: 'write',
    })
    const db1 = makeAccount({
      id: 'dp-1',
      name: 'app_ventas',
      type: 'SQL_USER',
      database_name: 'CoreERP',
      linked_login_id: 'p-login',
      databases: ['CoreERP'],
    })
    const db2 = makeAccount({
      id: 'dp-2',
      name: 'app_ventas',
      type: 'SQL_USER',
      database_name: 'Reporting',
      linked_login_id: 'p-login',
      databases: ['Reporting'],
    })

    const unified = unifyAccessPrincipals([login, db1, db2], 'accounts', true)
    expect(unified.foldedCount).toBe(2)
    expect(unified.rows).toHaveLength(1)
    expect(unified.rows[0]!.originKind).toBe('server_login')
    expect(unified.rows[0]!.summary.principal.id).toBe('p-login')

    const raw = unifyAccessPrincipals([login, db1, db2], 'accounts', false)
    expect(raw.foldedCount).toBe(0)
    expect(raw.rows).toHaveLength(3)
    expect(raw.rows[1]!.linkedToLogin).toBe(true)
  })

  it('merges repeated orphan DB-only users across databases with highest access level and preserved custody', () => {
    const u1 = makeAccount({
      id: 'dp-o1',
      name: 'svc_legacy',
      type: 'SQL_USER',
      database_name: 'DB_A',
      databases: ['DB_A'],
      access_level: 'read',
      object_count: 2,
      permission_count: 2,
    })
    const u2 = makeAccount({
      id: 'dp-o2',
      name: 'svc_legacy',
      type: 'SQL_USER',
      database_name: 'DB_B',
      databases: ['DB_B'],
      access_level: 'write',
      object_count: 3,
      permission_count: 4,
      custody: { assigned_to: 'Equipo Legacy', owner_area: 'TI', ticket_ref: '', granted_at: '', purpose: '', notes: '', updated_at: '' },
    })
    const u3 = makeAccount({
      id: 'dp-o3',
      name: 'svc_legacy',
      type: 'SQL_USER',
      database_name: 'DB_C',
      databases: ['DB_C'],
      access_level: 'execute',
      routine_count: 5,
      permission_count: 5,
    })

    const res = unifyAccessPrincipals([u1, u2, u3], 'accounts', true)
    expect(res.foldedCount).toBe(2)
    expect(res.rows).toHaveLength(1)
    const row = res.rows[0]!
    expect(row.mergedIds).toEqual(['dp-o1', 'dp-o2', 'dp-o3'])
    expect(row.mergedCount).toBe(3)
    expect(row.summary.access_level).toBe('write')
    expect(row.summary.databases).toEqual(['DB_A', 'DB_B', 'DB_C'])
    expect(row.summary.routine_count).toBe(5)
    expect(row.summary.object_count).toBe(5)
    expect(row.summary.custody?.assigned_to).toBe('Equipo Legacy')
  })

  it('merges same-name database roles across multiple databases in roles mode', () => {
    const r1 = makeAccount({
      id: 'dr-1',
      name: 'rol_consulta',
      type: 'DATABASE_ROLE',
      database_name: 'DB_A',
      databases: ['DB_A'],
      is_role: true,
      member_count: 2,
      permission_count: 4,
    })
    const r2 = makeAccount({
      id: 'dr-2',
      name: 'rol_consulta',
      type: 'DATABASE_ROLE',
      database_name: 'DB_B',
      databases: ['DB_B'],
      is_role: true,
      member_count: 3,
      permission_count: 6,
    })

    const res = unifyAccessPrincipals([r1, r2], 'roles', true)
    expect(res.foldedCount).toBe(1)
    expect(res.rows).toHaveLength(1)
    expect(res.rows[0]!.mergedIds).toEqual(['dr-1', 'dr-2'])
    expect(res.rows[0]!.summary.member_count).toBe(5)
    expect(res.rows[0]!.summary.databases).toEqual(['DB_A', 'DB_B'])
  })
})
