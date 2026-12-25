import { describe, expect, it } from 'vitest'
import {
  analyzeColumnSizing,
  buildDatabaseSizingCSV,
  buildDatabaseSizingMarkdown,
  columnWeightBadgeClass,
  columnWeightLabelKey,
  formatSizeMB,
  objectTotalSizeMB,
  parseDatabaseStorage,
  parseObjectStorage,
  sumDeduplicatedBookmarkSizeMB,
} from './storageSizing'

describe('storageSizing', () => {
  it('formats sizes across KB, MB, GB, TB and empty values', () => {
    expect(formatSizeMB(0)).toBe('')
    expect(formatSizeMB(-5)).toBe('')
    expect(formatSizeMB(Number.NaN)).toBe('')
    expect(formatSizeMB(0.0005)).toBe('< 1 KB')
    expect(formatSizeMB(0.0078)).toBe('8 KB')
    expect(formatSizeMB(0.0156)).toBe('16 KB')
    expect(formatSizeMB(0.0625)).toBe('64 KB')
    expect(formatSizeMB(3.456)).toBe('3.46 MB')
    expect(formatSizeMB(128.4)).toBe('128.4 MB')
    expect(formatSizeMB(2048)).toBe('2.00 GB')
    expect(formatSizeMB(2 * 1024 * 1024)).toBe('2.00 TB')
  })

  it('parses database and object storage JSON safely', () => {
    expect(parseDatabaseStorage('')).toBeNull()
    expect(parseDatabaseStorage('{broken')).toBeNull()
    expect(parseDatabaseStorage('{"compatibility_level":160}')).toBeNull()
    expect(
      parseDatabaseStorage('{"storage":{"data_mb":120.5,"index_mb":20.1,"log_mb":32}}')
    ).toEqual({
      data_mb: 120.5,
      index_mb: 20.1,
      log_mb: 32,
      data_free_mb: 0,
      measured_at: undefined,
    })

    const objJson = JSON.stringify({
      view_def_hash: 'h1',
      storage: { data_mb: 10.2, index_mb: 2.3, lob_mb: 4.5, col_avg_width: { payload: 512.4, zero: 0 } },
    })
    expect(parseObjectStorage(objJson)).toEqual({
      total_mb: 0,
      data_mb: 10.2,
      index_mb: 2.3,
      lob_mb: 4.5,
      data_free_mb: 0,
      col_avg_width: { payload: 512 },
    })
    expect(objectTotalSizeMB({ metadata_json: objJson })).toBe(17)
  })

  it('classifies heavy LOB columns, fixed bytes, and PG avg_width estimates', () => {
    expect(analyzeColumnSizing({ name: 'doc', data_type: 'varbinary(max)' })).toMatchObject({
      category: 'binary',
      isHeavy: true,
      fixedBytes: null,
    })
    expect(analyzeColumnSizing({ name: 'notes', data_type: 'nvarchar(max)' })).toMatchObject({
      category: 'large_text',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'big', data_type: 'varchar(5000)' })).toMatchObject({
      category: 'large_text',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'meta', data_type: 'jsonb' })).toMatchObject({
      category: 'json_xml',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'tags', data_type: 'integer[]' })).toMatchObject({
      category: 'spatial_complex',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'id', data_type: 'uniqueidentifier' })).toMatchObject({
      category: null,
      isHeavy: false,
      fixedBytes: 16,
    })
    expect(analyzeColumnSizing({ name: 'amount', data_type: 'decimal(18,2)' })).toMatchObject({
      category: null,
      fixedBytes: 9,
    })
    expect(analyzeColumnSizing({ name: 'code', data_type: 'nchar(10)' })).toMatchObject({
      fixedBytes: 20,
    })
    expect(analyzeColumnSizing({ name: 'bio', data_type: 'character varying' })).toMatchObject({
      category: 'large_text',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'big_cv', data_type: 'character varying(5000)' })).toMatchObject({
      category: 'large_text',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'note_u16', data_type: 'nvarchar(2000)' })).toMatchObject({
      category: 'large_text',
      isHeavy: true,
    })
    expect(analyzeColumnSizing({ name: 'ts_tz', data_type: 'timestamp(6) with time zone' })).toMatchObject({
      fixedBytes: 8,
    })
    expect(analyzeColumnSizing({ name: 't_ntz', data_type: 'time(3) without time zone' })).toMatchObject({
      fixedBytes: 8,
    })
    expect(analyzeColumnSizing({ name: 'dt2', data_type: 'datetime2(2)' })).toMatchObject({
      fixedBytes: 6,
    })
    expect(analyzeColumnSizing({ name: 'dt2_4', data_type: 'datetime2(4)' })).toMatchObject({
      fixedBytes: 7,
    })
    expect(analyzeColumnSizing({ name: 'dto_2', data_type: 'datetimeoffset(2)' })).toMatchObject({
      fixedBytes: 8,
    })
    expect(analyzeColumnSizing({ name: 'f24', data_type: 'float(24)' })).toMatchObject({
      fixedBytes: 4,
    })
    expect(analyzeColumnSizing({ name: 'f53', data_type: 'float(53)' })).toMatchObject({
      fixedBytes: 8,
    })
    const pg = analyzeColumnSizing(
      { name: 'payload', data_type: 'bytea' },
      { rowEstimate: 1048576, pgAvgWidth: 256 }
    )
    expect(pg.pgAvgWidth).toBe(256)
    expect(pg.estimatedColumnMB).toBeCloseTo(256, 2)
  })

  it('exports sorted CSV and Markdown with formula neutralization and host redaction', () => {
    const input = {
      serverName: 'prod-sql-01.corp.local',
      databaseName: 'ERP',
      databaseSizeMB: 300,
      databaseStorage: { data_mb: 220, index_mb: 30, log_mb: 50 },
      objects: [
        {
          id: 'o1',
          database_id: 'd1',
          schema_name: 'dbo',
          name: 'Small',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 10,
          description: '',
          is_encrypted: false,
          metadata_json: JSON.stringify({ storage: { total_mb: 5, data_mb: 4, index_mb: 1 } }),
          content_hash: '',
          last_seen_at: '',
        },
        {
          id: 'o2',
          database_id: 'd1',
          schema_name: 'dbo',
          name: '=SUM(A1)',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 5000,
          description: '',
          is_encrypted: false,
          metadata_json: JSON.stringify({ storage: { total_mb: 180, data_mb: 150, index_mb: 20, lob_mb: 10 } }),
          content_hash: '',
          last_seen_at: '',
        },
        {
          id: 'v1',
          database_id: 'd1',
          schema_name: 'dbo',
          name: 'vw_EmptyView',
          object_type: 'view',
          parent_object_id: '',
          row_estimate: 0,
          description: '',
          is_encrypted: false,
          metadata_json: '',
          content_hash: '',
          last_seen_at: '',
        },
        {
          id: 'v2',
          database_id: 'd1',
          schema_name: 'dbo',
          name: 'vw_IndexedView',
          object_type: 'view',
          parent_object_id: '',
          row_estimate: 100,
          description: '',
          is_encrypted: false,
          metadata_json: JSON.stringify({ storage: { total_mb: 2.5, data_mb: 2.0, index_mb: 0.5 } }),
          content_hash: '',
          last_seen_at: '',
        },
      ],
    }

    const csv = buildDatabaseSizingCSV(input, { redactHosts: true })
    expect(csv.startsWith('\uFEFF')).toBe(true)
    expect(csv).not.toContain('prod-sql-01.corp.local')
    expect(csv).not.toContain('vw_EmptyView')
    expect(csv).toContain('vw_IndexedView')
    expect(csv).toContain('HOST_01')
    expect(csv).toContain("'=SUM(A1)")
    expect(csv.indexOf('SUM(A1)')).toBeLessThan(csv.indexOf('Small'))

    const md = buildDatabaseSizingMarkdown(input, { redactHosts: true })
    expect(md).not.toContain('prod-sql-01.corp.local')
    expect(md).not.toContain('vw_EmptyView')
    expect(md).toContain('vw_IndexedView')
    expect(md).toContain('HOST_01')
    expect(md).toContain('300.0 MB')
    expect(md).toContain('180.00')
    expect(md.indexOf('=SUM(A1)')).toBeLessThan(md.indexOf('Small'))
  })

  it('G23 quotes semicolon CSV values and escapes HTML angle brackets in Markdown', () => {
    const csv = buildDatabaseSizingCSV({
      serverName: 'srv;main',
      databaseName: 'db;erp',
      databaseSizeMB: 10,
      databaseStorage: null,
      objects: [
        {
          id: 'o1', database_id: 'd1', schema_name: 'dbo', name: 'tbl<script>x</script>',
          object_type: 'table', parent_object_id: '', row_estimate: 1, description: '',
          is_encrypted: false, metadata_json: JSON.stringify({ storage: { total_mb: 1, data_mb: 1 } }),
          content_hash: '', last_seen_at: '',
        },
      ],
    })
    expect(csv).toContain('"srv;main"')
    expect(csv).toContain('"db;erp"')
    const md = buildDatabaseSizingMarkdown({
      serverName: 'srv;main',
      databaseName: 'db<tag>',
      databaseSizeMB: 10,
      databaseStorage: null,
      objects: [
        {
          id: 'o1', database_id: 'd1', schema_name: 'dbo', name: 'tbl<script>x</script>',
          object_type: 'table', parent_object_id: '', row_estimate: 1, description: '',
          is_encrypted: false, metadata_json: JSON.stringify({ storage: { total_mb: 1, data_mb: 1 } }),
          content_hash: '', last_seen_at: '',
        },
      ],
    })
    expect(md).not.toContain('<script>')
    expect(md).not.toContain('<tag>')
    expect(md).toContain('&lt;script&gt;')
  })

  it('deduplicates bookmarked storage across server, database, and object tiers and maps category badges', () => {
    const items = [
      { target_kind: 'server', target_id: 'srv-1', server_id: 'srv-1', database_id: '', size_mb: 2048 },
      // Nested inside srv-1 -> must NOT double-count.
      { target_kind: 'database', target_id: 'db-1', server_id: 'srv-1', database_id: 'db-1', size_mb: 1024 },
      { target_kind: 'object', target_id: 'obj-1', server_id: 'srv-1', database_id: 'db-1', size_mb: 300 },
      // Standalone DB on srv-2 + object inside it -> only db-2 counts.
      { target_kind: 'database', target_id: 'db-2', server_id: 'srv-2', database_id: 'db-2', size_mb: 512 },
      { target_kind: 'object', target_id: 'obj-2', server_id: 'srv-2', database_id: 'db-2', size_mb: 120 },
      // Standalone object on srv-3 -> counts.
      { target_kind: 'object', target_id: 'obj-3', server_id: 'srv-3', database_id: 'db-3', size_mb: 64.5 },
      // Routines never contribute.
      { target_kind: 'routine', target_id: 'rt-1', server_id: 'srv-3', database_id: 'db-3', size_mb: 999 },
    ]
    expect(sumDeduplicatedBookmarkSizeMB(items)).toBe(2624.5)
    expect(columnWeightLabelKey('binary')).toBe('storage.binaryBadge')
    expect(columnWeightLabelKey('large_text')).toBe('storage.lobBadge')
    expect(columnWeightLabelKey('json_xml')).toBe('storage.jsonXmlBadge')
    expect(columnWeightLabelKey('spatial_complex')).toBe('storage.complexBadge')
    expect(columnWeightBadgeClass('binary')).toContain('amber')
    expect(columnWeightBadgeClass('large_text')).toContain('orange')
  })
})
