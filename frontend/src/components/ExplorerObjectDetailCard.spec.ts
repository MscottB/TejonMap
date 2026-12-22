import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ExplorerObjectDetailCard from './ExplorerObjectDetailCard.vue'
import type { ObjectDetail } from '../types/api'

describe('ExplorerObjectDetailCard storage sizing', () => {
  it('renders table storage breakdown, heavy LOB alert, and PG avg_width hints', () => {
    const detail: ObjectDetail = {
      object: {
        id: 'obj-docs',
        database_id: 'db-1',
        schema_name: 'public',
        name: 'documents',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 10000,
        description: '',
        is_encrypted: false,
        metadata_json: JSON.stringify({
          storage: {
            total_mb: 145.5,
            data_mb: 100,
            index_mb: 25.5,
            lob_mb: 20,
            col_avg_width: { payload: 512 },
          },
        }),
        content_hash: 'h1',
        last_seen_at: '2026-12-21T18:00:00Z',
      },
      database: {
        id: 'db-1',
        server_id: 'srv-1',
        name: 'erp',
        state: 'ONLINE',
        accessible: true,
        owner: 'postgres',
        collation: 'en_US.utf8',
        size_mb: 500,
        metadata_json: '',
        last_seen_at: '2026-12-21T18:00:00Z',
      },
      server: {
        id: 'srv-1',
        name: 'pg-prod',
        engine: 'postgres',
        engine_version: '16.2',
        engine_major_version: 16,
        engine_edition: '',
        host: 'pg.local',
        port: 5432,
        instance_name: '',
        default_db: 'postgres',
        auth_mode: 'pg_password',
        username: 'ro',
        tls_mode: 'disable',
        trust_server_cert: false,
        save_password: false,
        has_saved_password: false,
        ro_override_allowed: false,
        last_audit_status: 'green',
        last_audit_json: '',
        last_scanned_at: '2026-12-21T18:00:00Z',
        database_count: 1,
        scanning: false,
      },
      columns: [
        {
          id: 'c1',
          object_id: 'obj-docs',
          ordinal_pos: 1,
          name: 'id',
          data_type: 'bigint',
          is_nullable: false,
          is_pk: true,
          default_expr: '',
          description: '',
          check_or_enum_values: '',
        },
        {
          id: 'c2',
          object_id: 'obj-docs',
          ordinal_pos: 2,
          name: 'payload',
          data_type: 'bytea',
          is_nullable: true,
          is_pk: false,
          default_expr: '',
          description: '',
          check_or_enum_values: '',
        },
      ],
      foreign_keys: [],
      annotations: [],
      annotation_key: 'object|srv-1|erp|public|documents',
      column_annotation_keys: {},
    }

    const wrapper = mount(ExplorerObjectDetailCard, {
      props: {
        detail,
        qualifiedObjectName: 'public.documents',
        bookmark: null,
      },
    })

    const strip = wrapper.get('[data-testid="explorer-object-storage-strip"]')
    expect(strip.text()).toContain('145.5 MB')
    expect(strip.text()).toContain('100.0 MB')
    expect(strip.text()).toContain('25.5 MB')
    expect(strip.text()).toContain('20.0 MB')
    expect(strip.text()).toContain('1')
    expect(wrapper.text()).toContain('~8 B')
    expect(wrapper.text()).toContain('~512 B/fila')
  })
})
