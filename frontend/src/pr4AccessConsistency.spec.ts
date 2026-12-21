import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MapQuickPeekModal from './components/MapQuickPeekModal.vue'
import PermissionLensPanel from './components/PermissionLensPanel.vue'
import RoutineSourceCard from './components/RoutineSourceCard.vue'
import { useServersStore } from './stores/servers'
import { resetApiOverride, setApiOverride, type TejonApi } from './types/api'

describe('PR 4 F27 component consistency', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('PermissionLensPanel warns when capped at 100 principals and re-queries on catalogVersion bump', async () => {
    const hundred = Array.from({ length: 100 }, (_, i) => ({
      id: `p-${i}`,
      server_id: 'srv-1',
      database_id: '',
      name: `user_${i}`,
      principal_type: 'SQL_LOGIN',
      is_superuser_or_sysadmin: false,
      is_disabled: false,
      metadata_json: '{}',
    }))
    const queryPrincipalAccess = vi.fn().mockResolvedValue({
      principal: hundred[0]!,
      inherited_roles: [],
      permissions: [],
    })
    setApiOverride({
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'SQL-1', engine: 'mssql' }]),
      listPrincipals: vi.fn().mockResolvedValue(hundred),
      listServerDatabases: vi.fn().mockResolvedValue([]),
      queryPrincipalAccess,
      queryTargetAccess: vi.fn(),
    } as unknown as TejonApi)

    const wrapper = mount(PermissionLensPanel)
    await flushPromises()

    expect(wrapper.find('[data-testid="lens-principals-capped-banner"]').exists()).toBe(true)

    await wrapper.get('[data-testid="principal-option-p-0"]').trigger('click')
    await flushPromises()
    expect(queryPrincipalAccess).toHaveBeenCalledTimes(1)

    const serversStore = useServersStore()
    serversStore.bumpCatalogVersion()
    await flushPromises()
    expect(queryPrincipalAccess).toHaveBeenCalledTimes(2)
  })

  it('MapQuickPeekModal and RoutineSourceCard pass engine so PG custom role named sysadmin gets no MSSQL description', async () => {
    const pgTargetAccess = {
      server_id: 'srv-pg',
      db_name: 'app',
      object_name: 'public.orders',
      object_kind: 'object',
      entries: [
        {
          principal: {
            id: 'r-sys',
            server_id: 'srv-pg',
            database_id: '',
            name: 'sysadmin',
            principal_type: 'GROUP_ROLE',
            is_superuser_or_sysadmin: false,
            is_disabled: false,
            metadata_json: '{}',
          },
          permission: {
            id: 'perm-1',
            server_id: 'srv-pg',
            database_id: 'd-1',
            principal_id: 'r-sys',
            scope_type: 'TABLE',
            object_name: 'public.orders',
            permission_name: 'SELECT',
            state: 'GRANT',
          },
        },
      ],
    }

    setApiOverride({
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-pg', name: 'PG-1', engine: 'postgres' }]),
      getObjectDetail: vi.fn().mockResolvedValue({
        object: { id: 'o-1', database_id: 'd-1', schema_name: 'public', name: 'orders', object_type: 'table', parent_object_id: '', row_estimate: 10, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' },
        database: { id: 'd-1', server_id: 'srv-pg', name: 'app', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 0, metadata_json: '{}', last_seen_at: '' },
        server: { id: 'srv-pg', name: 'PG-1', engine: 'postgres' },
        columns: [],
        foreign_keys: [],
        annotations: [],
      }),
      queryTargetAccess: vi.fn().mockResolvedValue(pgTargetAccess),
    } as unknown as TejonApi)

    const serversStore = useServersStore()
    serversStore.servers = [{ id: 'srv-pg', name: 'PG-1', engine: 'postgres' } as never]

    const peek = mount(MapQuickPeekModal, {
      props: {
        open: true,
        target: { kind: 'object', id: 'o-1', label: 'public.orders', serverId: 'srv-pg', databaseId: 'd-1', databaseName: 'app' },
      },
    })
    await flushPromises()
    await peek.get('[data-testid="quick-peek-tab-access"]').trigger('click')
    await flushPromises()
    expect(peek.text().toLowerCase()).not.toContain('control total del servidor')
    peek.unmount()

    const card = mount(RoutineSourceCard, {
      props: {
        routine: { id: 'rt-1', database_id: 'd-1', schema_name: 'public', name: 'fn_x', routine_type: 'FUNCTION', signature: '', description: '', definition: 'SELECT 1', is_encrypted: false, content_hash: '', last_seen_at: '' },
        serverId: 'srv-pg',
        databaseId: 'd-1',
        databaseName: 'app',
      },
    })
    await flushPromises()
    expect(card.text().toLowerCase()).not.toContain('control total del servidor')
    card.unmount()
  })
})
