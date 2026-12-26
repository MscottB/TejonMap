import { describe, expect, it } from 'vitest'
import { t } from '../i18n'
import type { CatalogBookmarkRecord, PermissionRecord, TargetAccessEntry } from '../types/api'
import {
  classifyPermissionCategory,
  groupBookmarksByFolder,
  groupPermissionsByCategory,
  groupTargetAccessByCategory,
  isRolePrincipalType,
} from './permissionGroups'

describe('permissionGroups', () => {
  it('classifies SQL permissions into clear access categories', () => {
    expect(classifyPermissionCategory('DENY', 'SELECT')).toBe('deny')
    expect(classifyPermissionCategory('GRANT', 'CONTROL')).toBe('admin')
    expect(classifyPermissionCategory('GRANT', 'ALTER ANY TABLE')).toBe('admin')
    expect(classifyPermissionCategory('GRANT', 'UPDATE')).toBe('write')
    expect(classifyPermissionCategory('GRANT', 'DELETE')).toBe('write')
    expect(classifyPermissionCategory('GRANT', 'EXECUTE')).toBe('execute')
    expect(classifyPermissionCategory('GRANT', 'SELECT')).toBe('read')
    expect(classifyPermissionCategory('GRANT', 'VIEW DEFINITION')).toBe('read')
    expect(classifyPermissionCategory('GRANT', 'CONNECT')).toBe('basic')
    expect(classifyPermissionCategory('GRANT', 'USAGE')).toBe('basic')
    expect(classifyPermissionCategory('GRANT', 'SOME_CUSTOM_PRIV')).toBe('other')
  })

  it('classifies role principal types while keeping PostgreSQL LOGIN_ROLE as account', () => {
    expect(isRolePrincipalType('DATABASE_ROLE')).toBe(true)
    expect(isRolePrincipalType('SERVER_ROLE')).toBe(true)
    expect(isRolePrincipalType('GROUP_ROLE')).toBe(true)
    expect(isRolePrincipalType('LOGIN_ROLE')).toBe(false)
    expect(isRolePrincipalType('SQL_LOGIN')).toBe(false)
  })

  it('orders grouped permissions from highest risk/block to lowest', () => {
    const perms: PermissionRecord[] = [
      { id: '1', server_id: 's', database_id: 'd', principal_id: 'p', scope_type: 'DATABASE', object_name: '', permission_name: 'CONNECT', state: 'GRANT' },
      { id: '2', server_id: 's', database_id: 'd', principal_id: 'p', scope_type: 'OBJECT', object_name: 'dbo.A', permission_name: 'SELECT', state: 'GRANT' },
      { id: '3', server_id: 's', database_id: 'd', principal_id: 'p', scope_type: 'OBJECT', object_name: 'dbo.A', permission_name: 'DELETE', state: 'DENY' },
      { id: '4', server_id: 's', database_id: 'd', principal_id: 'p', scope_type: 'OBJECT', object_name: 'dbo.sp1', permission_name: 'EXECUTE', state: 'GRANT' },
      { id: '5', server_id: 's', database_id: 'd', principal_id: 'p', scope_type: 'OBJECT', object_name: 'dbo.A', permission_name: 'INSERT', state: 'GRANT' },
    ]
    const groups = groupPermissionsByCategory(perms)
    expect(groups.map((g) => g.category)).toEqual(['deny', 'write', 'execute', 'read', 'basic'])
  })

  it('consolidates repeated permissions per principal, separates accounts vs roles, and attaches built-in role meanings', () => {
    const entries: TargetAccessEntry[] = [
      {
        principal: { id: 'u1', server_id: 's', database_id: 'd', name: 'app_sales', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        permission: { id: 'p1', server_id: 's', database_id: 'd', principal_id: 'u1', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'INSERT', state: 'GRANT' },
        via_role: 'db_datawriter',
      },
      {
        principal: { id: 'u1', server_id: 's', database_id: 'd', name: 'app_sales', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        permission: { id: 'p2', server_id: 's', database_id: 'd', principal_id: 'u1', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'UPDATE', state: 'GRANT' },
        via_role: 'db_datawriter',
      },
      {
        principal: { id: 'r1', server_id: 's', database_id: 'd', name: 'db_datareader', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        permission: { id: 'p3', server_id: 's', database_id: 'd', principal_id: 'r1', scope_type: 'DATABASE', object_name: 'CoreERP', permission_name: 'SELECT', state: 'GRANT' },
      },
    ]

    const groups = groupTargetAccessByCategory(entries, t)
    expect(groups.map((g) => g.category)).toEqual(['write', 'read'])

    const writeGroup = groups[0]!
    expect(writeGroup.accounts).toHaveLength(1)
    expect(writeGroup.accounts[0]!.permissions.map((p) => p.name)).toEqual(['INSERT', 'UPDATE'])
    expect(writeGroup.accounts[0]!.viaRoles).toEqual(['db_datawriter'])

    const readGroup = groups[1]!
    expect(readGroup.roles).toHaveLength(1)
    expect(readGroup.roles[0]!.roleMeaning).toBeTruthy()
  })

  it('groups bookmarks into sorted named folders with ungrouped last', () => {
    const makeBm = (id: string, group_name: string): CatalogBookmarkRecord => ({
      id,
      target_kind: 'object',
      target_id: id,
      server_id: 's',
      database_id: 'd',
      label: id,
      group_name,
      tags: [],
      is_favorite: true,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    })

    const { folders, groupNames } = groupBookmarksByFolder([
      makeBm('o1', ''),
      makeBm('o2', 'Ventas'),
      makeBm('o3', 'Finanzas'),
      makeBm('o4', 'ventas'),
    ])
    expect(groupNames).toEqual(['Finanzas', 'Ventas'])
    expect(folders.map((f) => ({ name: f.name, ungrouped: f.isUngrouped, count: f.items.length }))).toEqual([
      { name: 'Finanzas', ungrouped: false, count: 1 },
      { name: 'Ventas', ungrouped: false, count: 2 },
      { name: '', ungrouped: true, count: 1 },
    ])
  })

  it('F27.1 classifies MySQL/MariaDB space/underscore admin and monitor permissions identically to backend', () => {
    for (const perm of ['DROP ROLE', 'CREATE ROLE', 'BINLOG ADMIN', 'CONNECTION ADMIN', 'READ_ONLY ADMIN', 'SET USER', 'SET_ANY_DEFINER', 'REPLICATION SLAVE ADMIN']) {
      expect(classifyPermissionCategory('GRANT', perm)).toBe('admin')
    }
    expect(classifyPermissionCategory('GRANT', 'DELETE HISTORY')).toBe('write')
    expect(classifyPermissionCategory('GRANT', 'SLAVE MONITOR')).toBe('read')
    expect(classifyPermissionCategory('GRANT', 'BINLOG MONITOR')).toBe('read')
    expect(classifyPermissionCategory('GRANT', 'SHOW PROCESSLIST')).toBe('read')
    expect(classifyPermissionCategory('GRANT', 'VIEW ANY DATABASE')).toBe('basic')
  })

  it('G26.1 classifies bare CREATE as write while keeping CREATE USER/ROLE/DATABASE as admin', () => {
    expect(classifyPermissionCategory('GRANT', 'CREATE')).toBe('write')
    for (const perm of ['CREATE USER', 'CREATE ROLE', 'CREATE DATABASE', 'CREATE TABLESPACE']) {
      expect(classifyPermissionCategory('GRANT', perm)).toBe('admin')
    }
  })
})
