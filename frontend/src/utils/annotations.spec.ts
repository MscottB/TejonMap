import { describe, expect, it } from 'vitest'
import {
  annotationKeyColumn,
  annotationKeyDatabase,
  annotationKeyObject,
  annotationKeyRoutine,
  annotationKeyServer,
  filterObjectAnnotations,
  parseAnnotationKey,
} from './annotations'
import type { ObjectDetail } from '../types/api'

describe('canonical 5-level annotation keys (Go/TS parity)', () => {
  it('builds identical keys for server, database, object, column, and routine', () => {
    expect(annotationKeyServer(' srv-1 ')).toBe('srv-1')
    expect(annotationKeyDatabase('srv-1', 'CoreERP')).toBe('srv-1/CoreERP')
    expect(annotationKeyObject('srv-1', 'CoreERP', 'dbo', 'Orders')).toBe('srv-1/CoreERP/dbo.Orders')
    expect(annotationKeyObject('srv-1', 'CoreERP', '', 'Orders')).toBe('srv-1/CoreERP/Orders')
    expect(annotationKeyColumn('srv-1', 'CoreERP', 'dbo', 'Orders', 'Status')).toBe('srv-1/CoreERP/dbo.Orders.Status')
    expect(annotationKeyRoutine('srv-1', 'CoreERP', 'dbo', 'sp_Close')).toBe('srv-1/CoreERP/dbo.sp_Close')
    expect(annotationKeyColumn('srv-1', '', 'dbo', 'Orders', 'Status')).toBe('')
  })

  it('parses canonical keys and rejects server-less legacy keys', () => {
    expect(parseAnnotationKey('server', 'srv-1')).toEqual({
      serverId: 'srv-1',
      databaseName: '',
      schemaName: '',
      objectOrRoutine: '',
      columnName: '',
    })
    expect(parseAnnotationKey('database', 'srv-1/CoreERP')).toEqual({
      serverId: 'srv-1',
      databaseName: 'CoreERP',
      schemaName: '',
      objectOrRoutine: '',
      columnName: '',
    })
    expect(parseAnnotationKey('object', 'srv-1/CoreERP/dbo.Orders')).toEqual({
      serverId: 'srv-1',
      databaseName: 'CoreERP',
      schemaName: 'dbo',
      objectOrRoutine: 'Orders',
      columnName: '',
    })
    expect(parseAnnotationKey('object', 'srv-1/CoreERP/Orders')).toEqual({
      serverId: 'srv-1',
      databaseName: 'CoreERP',
      schemaName: '',
      objectOrRoutine: 'Orders',
      columnName: '',
    })
    expect(parseAnnotationKey('column', 'srv-1/CoreERP/dbo.Orders.Status')).toEqual({
      serverId: 'srv-1',
      databaseName: 'CoreERP',
      schemaName: 'dbo',
      objectOrRoutine: 'Orders',
      columnName: 'Status',
    })
    expect(parseAnnotationKey('routine', 'srv-1/CoreERP/dbo.sp_Close')).toEqual({
      serverId: 'srv-1',
      databaseName: 'CoreERP',
      schemaName: 'dbo',
      objectOrRoutine: 'sp_Close',
      columnName: '',
    })

    expect(parseAnnotationKey('object', 'CoreERP/dbo.Orders')).toBeNull()
    expect(parseAnnotationKey('object', 'dbo.Orders')).toBeNull()
    expect(parseAnnotationKey('database', 'CoreERP')).toBeNull()
    expect(parseAnnotationKey('column', 'srv-1/CoreERP/Orders')).toBeNull()
  })

  it('excludes server-less db/schema.obj and db.schema.obj fallback keys in filterObjectAnnotations', () => {
    const detail = {
      server: { id: 'srv-1', name: 'SQL-01' },
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP' },
      object: { id: 'obj-1', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table' },
      columns: [{ id: 'col-1', object_id: 'obj-1', ordinal_pos: 1, name: 'Status', data_type: 'varchar' }],
      foreign_keys: [],
      annotations: [
        { id: 'a1', target_kind: 'object', target_key: 'CoreERP/dbo.Orders', notes: 'bad1', source: 'human', revision: 1, updated_at: '' },
        { id: 'a2', target_kind: 'object', target_key: 'CoreERP.dbo.Orders', notes: 'bad2', source: 'human', revision: 1, updated_at: '' },
        { id: 'a3', target_kind: 'object', target_key: 'srv-1/CoreERP/dbo.Orders', notes: 'ok', source: 'human', revision: 1, updated_at: '' },
      ],
    } as unknown as ObjectDetail

    const filtered = filterObjectAnnotations(detail)
    expect(filtered.map((a) => a.id)).toEqual(['a3'])
  })
})
