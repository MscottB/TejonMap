import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App.vue'
import BundleImportPanel from './components/BundleImportPanel.vue'
import CatalogBookmarkControl from './components/CatalogBookmarkControl.vue'
import { setLocale } from './i18n'
import { useAppStore } from './stores/app'
import { setApiOverride } from './types/api'
import { createFallbackMockApi } from './types/mockApi'

describe('PR 3 G20 & G21 frontend safeguards', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
    vi.clearAllMocks()
  })

  it('G21.2: CatalogBookmarkControl preserves custom bookmark label when toggling favorite or saving', async () => {
    const upsertCatalogBookmark = vi.fn(async (rec) => ({ ...rec, id: rec.id || 'bm-1' }))
    setApiOverride({ ...createFallbackMockApi(), upsertCatalogBookmark })

    const wrapper = mount(CatalogBookmarkControl, {
      props: {
        targetKind: 'object',
        targetId: 'obj-1',
        serverId: 'srv-1',
        databaseId: 'db-1',
        label: 'dbo.Orders',
        bookmark: {
          id: 'bm-1',
          target_kind: 'object',
          target_id: 'obj-1',
          server_id: 'srv-1',
          database_id: 'db-1',
          label: 'Órdenes Principales',
          group_name: 'Core',
          tags: ['important'],
          is_favorite: false,
          recommended_account: '',
          notes: 'Nota',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
      },
    })

    await wrapper.get('[data-testid="bookmark-fav-object"]').trigger('click')
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({ label: 'Órdenes Principales', is_favorite: true })
    )
  })

  it('G20: BundleImportPanel guards separate_workspace imports before calling importTeamBundle', async () => {
    const previewTeamBundle = vi.fn(async () => ({
      status: 'ready_to_merge' as const,
      bundle_id: 'bnd-1',
      exported_by: 'alice',
      exported_at: '2026-12-20T00:00:00Z',
      content_sha256: 'abc123def4567890',
      diff_summary: {
        servers_added: 1, servers_updated: 0,
        objects_added: 0, objects_updated: 0,
        routines_added: 0, routines_updated: 0,
        annotations_added: 0, annotations_updated: 0,
        manual_links_added: 0, presets_added: 0,
      },
      annotation_collisions: 0,
    }))
    const importTeamBundle = vi.fn(async () => ({
      preview: await previewTeamBundle(),
      switched_workspace: true,
      workspace: { id: 'ws-2', name: 'Imported', is_default: false, is_active: true, server_count: 0, annotation_count: 0 },
    }))
    setApiOverride({ ...createFallbackMockApi(), previewTeamBundle, importTeamBundle, selectBundleFile: vi.fn(async () => 'C:\\tmp\\pkg.tejonmap') })

    const appStore = useAppStore()
    let pendingProceed: (() => void | Promise<void>) | null = null
    appStore.registerUnsavedGuard('logbook', (proceed) => {
      pendingProceed = proceed
      return true
    })

    const wrapper = mount(BundleImportPanel, {
      props: { open: true, activeWorkspaceName: 'Principal', localServers: [] },
    })

    await wrapper.get('[data-testid="select-bundle-file-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="bundle-import-passphrase"]').setValue('bundle-pass-123')
    await wrapper.get('[data-testid="bundle-preview-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="bundle-mode-separate"]').setValue(true)
    await wrapper.get('[data-testid="bundle-workspace-name"]').setValue('WS Import')
    await wrapper.get('[data-testid="bundle-apply-btn"]').trigger('click')
    await flushPromises()

    expect(importTeamBundle).not.toHaveBeenCalled()
    expect(pendingProceed).not.toBeNull()

    // Proceeding from unsaved dialog runs the import.
    await pendingProceed!()
    await flushPromises()
    expect(importTeamBundle).toHaveBeenCalledTimes(1)
  })

  it('G20: App.vue guards lockVault and downloadAndInstallUpdate when unsaved notes exist', async () => {
    const lockVault = vi.fn(async () => {})
    const downloadAndInstallUpdate = vi.fn(async () => ({
      launched: true, target_version: '2.40.4', installer_name: 'setup.exe', sha256: 'abc', install_mode: 'installed' as const,
    }))
    setApiOverride({
      ...createFallbackMockApi(),
      getAppStatus: vi.fn(async () => ({
        disclaimer_accepted: true,
        disclaimer_accepted_at: '2026-01-01T00:00:00Z',
        eula_version: '2026-12-inkun-v1',
        passphrase_enabled: true,
        vault_unlocked: true,
        app_version: '2.40.3',
        git_commit: 'abc',
        build_date: '',
        locale: 'es',
      })),
      lockVault,
      downloadAndInstallUpdate,
    })

    const wrapper = mount(App, {
      global: {
        stubs: {
          ServersView: { template: '<div />' },
          AISettingsModal: { template: '<div />' },
          BundleModal: { template: '<div />' },
          AboutModal: { template: '<div />' },
          UpdateModal: {
            props: ['open'],
            emits: ['download-install', 'close', 'check', 'toggle-auto-check', 'cancel-download', 'open-release-page'],
            template: '<button data-testid="stub-install-btn" @click="$emit(\'download-install\')">install</button>',
          },
          SidebarNav: {
            emits: ['lock-vault'],
            template: '<button data-testid="stub-lock-btn" @click="$emit(\'lock-vault\')">lock</button>',
          },
        },
      },
    })
    await flushPromises()

    const appStore = useAppStore()
    let blockedCount = 0
    appStore.registerUnsavedGuard('logbook', () => {
      blockedCount++
      return true
    })

    await wrapper.get('[data-testid="stub-lock-btn"]').trigger('click')
    await flushPromises()
    expect(lockVault).not.toHaveBeenCalled()
    expect(blockedCount).toBe(1)

    await wrapper.get('[data-testid="stub-install-btn"]').trigger('click')
    await flushPromises()
    expect(downloadAndInstallUpdate).not.toHaveBeenCalled()
    expect(blockedCount).toBe(2)
  })
})
