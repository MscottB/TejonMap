import { afterEach, describe, expect, it } from 'vitest'
import { api, resetApiOverride, setApiOverride } from './api'
import { createFallbackMockApi } from './mockApi'

describe('mockApi logbook search and overview', () => {
  afterEach(() => {
    resetApiOverride()
  })

  it('indexes saved servers, notes, drafts, bookmarks, dependencies, and saved queries in memory', async () => {
    setApiOverride(createFallbackMockApi())

    const srv = await api.saveServer({
      id: 'srv-erp',
      name: 'ERP Principal',
      engine: 'mssql',
      host: '10.0.0.10',
      port: 1433,
      instance_name: '',
      default_db: 'CoreERP',
      auth_mode: 'sql',
      username: 'tejon_ro',
      password: '',
      tls_mode: 'true',
      trust_server_cert: false,
      save_password: false,
      ro_override_allowed: false,
    })

    await api.upsertAnnotation({
      target_kind: 'server',
      target_key: srv.id,
      notes: 'Controla facturación mensual y cierres',
      source: 'human',
    })
    await api.upsertCatalogBookmark({
      id: '',
      target_kind: 'server',
      target_id: srv.id,
      server_id: srv.id,
      database_id: '',
      label: srv.name,
      group_name: 'Core',
      tags: ['marker:critical'],
      is_favorite: true,
      recommended_account: 'tejon_ro',
      notes: '',
      created_at: '',
      updated_at: '',
    })
    await api.saveSavedQuery({
      id: 'sq-fact',
      server_id: srv.id,
      database_id: '',
      database_name: 'CoreERP',
      title: 'Resumen diario',
      description: 'Consulta operativa',
      sql_text: 'SELECT 1 AS ok',
      group_name: 'Finanzas',
      tags: ['cierre'],
      is_favorite: true,
      related_routine_id: '',
      recommended_account: 'tejon_ro',
      created_at: '',
      updated_at: '',
    })

    const exact = await api.searchLogbook({ query: 'facturacion', doc_status: 'human_only', marker: 'critical' })
    expect(exact.total).toBe(1)
    expect(exact.relaxed_match).toBe(false)
    expect(exact.items[0]?.canonical_key).toBe('srv-erp')
    expect(exact.items[0]?.snippet_field).toBe('human_note')
    expect(exact.items[0]?.snippet_segments.some((s) => s.match && s.text.toLowerCase().includes('factur'))).toBe(true)

    const relaxed = await api.searchLogbook({ query: 'facturacion inexistente' })
    expect(relaxed.relaxed_match).toBe(true)
    expect(relaxed.total).toBe(1)

    const queriesOnly = await api.searchLogbook({ kinds: ['saved_query'] })
    expect(queriesOnly.total).toBe(1)
    expect(queriesOnly.items[0]?.saved_query_id).toBe('sq-fact')

    const ov = await api.getLogbookOverview(srv.id, '')
    expect(ov.databases).toEqual([])
    expect(ov.active_database).toBeNull()
  })
})
