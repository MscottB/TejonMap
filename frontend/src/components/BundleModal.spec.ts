import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import BundleModal from './BundleModal.vue'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { resetApiOverride, setApiOverride } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

describe('BundleModal (.tejonmap Option C)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('requires mandatory >=8 char passphrase and matching confirmation on export and clears secrets afterwards', async () => {
    const exportTeamBundle = vi.fn().mockResolvedValue('C:/tmp/team.tejonmap')
    setApiOverride({ ...createFallbackMockApi(), exportTeamBundle })

    const wrapper = mount(BundleModal, { props: { open: true } })

    await wrapper.find('[data-testid="bundle-export-passphrase"]').setValue('short')
    await wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').setValue('short')
    await wrapper.find('[data-testid="bundle-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(exportTeamBundle).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="bundle-export-error"]').exists()).toBe(true)

    await wrapper.find('[data-testid="bundle-export-passphrase"]').setValue('strong-secret-99')
    await wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').setValue('different-99')
    await wrapper.find('[data-testid="bundle-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(exportTeamBundle).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').setValue('strong-secret-99')
    await wrapper.find('[data-testid="bundle-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(exportTeamBundle).toHaveBeenCalledWith(
      expect.objectContaining({ passphrase: 'strong-secret-99' })
    )
    expect((wrapper.find('[data-testid="bundle-export-passphrase"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })

  it('supports Option C merge (server mapping + annotation combine) and separate_workspace even on no_changes', async () => {
    const serversStore = useServersStore()
    serversStore.servers = [
      {
        id: 'srv-local-1',
        name: 'Local Core SQL',
        engine: 'mssql',
        engine_version: '16.0',
        engine_major_version: 16,
        engine_edition: 'Standard',
        host: '10.0.0.10',
        port: 1433,
        instance_name: '',
        default_db: 'master',
        auth_mode: 'sql',
        username: 'ro',
        tls_mode: 'true',
        trust_server_cert: false,
        save_password: false,
        has_saved_password: false,
        ro_override_allowed: false,
        last_audit_status: 'green',
        last_audit_json: '',
        last_scanned_at: '',
        database_count: 1,
        scanning: false,
      },
    ]

    const previewTeamBundle = vi.fn().mockResolvedValue({
      status: 'no_changes',
      bundle_id: 'b-optc',
      exported_at: '2026-12-03T12:00:00Z',
      exported_by: 'carlos',
      content_sha256: 'sha-optc-1',
      annotation_collisions: 2,
      package_summary: {
        servers: 1,
        databases: 2,
        objects: 8,
        routines: 4,
        annotations: 3,
        dependencies: 1,
        manual_links: 0,
        presets: 1,
        bookmarks: 2,
        saved_queries: 1,
      },
      server_matches: [
        {
          bundle_server_id: 'srv-remote-b',
          bundle_server_name: 'ERP Colega',
          bundle_engine: 'mssql',
          bundle_host: '10.0.0.10',
          suggested_local_server_id: 'srv-local-1',
          suggested_local_name: 'Local Core SQL',
          match_reason: 'endpoint',
        },
      ],
      diff_summary: {
        servers_added: 0,
        servers_updated: 1,
        objects_added: 0,
        objects_updated: 8,
        routines_added: 0,
        routines_updated: 4,
        annotations_added: 1,
        annotations_updated: 2,
        manual_links_added: 0,
        presets_added: 1,
        bookmarks_added: 2,
        saved_queries_added: 1,
      },
    })
    const importTeamBundle = vi.fn().mockResolvedValue({
      switched_workspace: true,
      workspace: {
        id: 'ws-carlos',
        name: 'ERP de Carlos',
        is_default: false,
        is_active: true,
        server_count: 1,
        annotation_count: 3,
      },
      preview: {
        status: 'no_changes',
        bundle_id: 'b-optc',
        exported_at: '2026-12-03T12:00:00Z',
        exported_by: 'carlos',
        content_sha256: 'sha-optc-1',
        diff_summary: {
          servers_added: 0,
          servers_updated: 0,
          objects_added: 0,
          objects_updated: 0,
          routines_added: 0,
          routines_updated: 0,
          annotations_added: 0,
          annotations_updated: 0,
          manual_links_added: 0,
          presets_added: 0,
        },
      },
    })
    setApiOverride({
      ...createFallbackMockApi(),
      selectBundleFile: vi.fn().mockResolvedValue('carlos.tejonmap'),
      previewTeamBundle,
      importTeamBundle,
    })

    const wrapper = mount(BundleModal, { props: { open: true } })
    await wrapper.find('[data-testid="bundle-tab-import"]').trigger('click')
    await wrapper.find('[data-testid="select-bundle-file-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="bundle-import-passphrase"]').setValue('carlos-pass-8')
    await wrapper.find('[data-testid="bundle-preview-btn"]').trigger('click')
    await flushPromises()

    // In merge mode, no_changes keeps apply disabled.
    expect((wrapper.find('[data-testid="bundle-apply-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    // Switch to separate_workspace: now apply is enabled even when merge status was no_changes!
    await wrapper.find('[data-testid="bundle-mode-separate"]').setValue(true)
    await wrapper.find('[data-testid="bundle-workspace-name"]').setValue('ERP de Carlos')
    await flushPromises()
    expect((wrapper.find('[data-testid="bundle-apply-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    await wrapper.find('[data-testid="bundle-apply-btn"]').trigger('click')
    await flushPromises()

    expect(importTeamBundle).toHaveBeenCalledWith(
      expect.objectContaining({
        passphrase: 'carlos-pass-8',
        expected_sha256: 'sha-optc-1',
        import_mode: 'separate_workspace',
        workspace_name: 'ERP de Carlos',
      })
    )
    expect(wrapper.emitted('imported')?.[0]).toEqual([true])
    expect(wrapper.find('[data-testid="bundle-import-success"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="bundle-import-passphrase"]').element as HTMLInputElement).value).toBe('')
    wrapper.unmount()
  })

  it('enforces enterprise_policy enforce_host_redaction by locking anonymize_hosts checked and disabled', async () => {
    const exportTeamBundle = vi.fn().mockResolvedValue('C:/tmp/team-policy.tejonmap')
    setApiOverride({ ...createFallbackMockApi(), exportTeamBundle })

    const appStore = useAppStore()
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'file',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: false,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: true,
      },
    }

    const wrapper = mount(BundleModal, { props: { open: true } })
    await flushPromises()

    expect(wrapper.find('[data-testid="bundle-redaction-policy-banner"]').exists()).toBe(true)
    const checkbox = wrapper.find('#bundle-anonymize-checkbox').element as HTMLInputElement
    expect(checkbox.checked).toBe(true)
    expect(checkbox.disabled).toBe(true)

    // Reopening modal keeps anonymize_hosts locked true and exports with anonymize_hosts: true
    await wrapper.setProps({ open: false })
    await flushPromises()
    await wrapper.setProps({ open: true })
    await flushPromises()
    expect(checkbox.checked).toBe(true)
    expect(checkbox.disabled).toBe(true)

    await wrapper.find('[data-testid="bundle-export-passphrase"]').setValue('strong-secret-99')
    await wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').setValue('strong-secret-99')
    await wrapper.find('[data-testid="bundle-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(exportTeamBundle).toHaveBeenCalledWith(
      expect.objectContaining({ anonymize_hosts: true })
    )
    wrapper.unmount()
  })
})
