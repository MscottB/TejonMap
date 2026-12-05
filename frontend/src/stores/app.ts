import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { normalizeLocale, setLocale as setI18nLocale } from '../i18n'
import { api, getApi, type AppStatus, type EnterprisePolicy, type WorkspaceInfo } from '../types/api'

const EMPTY_ENTERPRISE_POLICY: EnterprisePolicy = {
  active: false,
  source: 'none',
  organization_name: '',
  block_amber_override: false,
  disable_adhoc_queries: false,
  require_ticket_for_amber: false,
  require_tls_strict: false,
  disable_remote_ai: false,
  enforce_host_redaction: false,
  warning: '',
}

export type NavTab = 'servers' | 'map' | 'explorer' | 'logbook' | 'queries' | 'context'

export interface LogbookTargetIntent {
  kind: 'server' | 'database' | 'object' | 'routine' | 'column'
  serverId: string
  databaseId?: string
  objectId?: string
  routineId?: string
  columnName?: string
}

export interface QueryDraftIntent {
  serverId: string
  databaseId: string
  databaseName: string
  title: string
  relatedRoutineId?: string
  recommendedAccount?: string
  sqlText?: string
}

export type VaultModalMode = 'unlock' | 'setup' | 'change' | 'disable' | null

export const useAppStore = defineStore('app', () => {
  const status = ref<AppStatus>({
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    eula_version: '2026-12-pergamio-v1',
    passphrase_enabled: false,
    vault_unlocked: true,
    app_version: '1.0.0-dev',
    git_commit: '',
    build_date: '',
    locale: 'es',
    enterprise_policy: { ...EMPTY_ENTERPRISE_POLICY },
  })
  const loaded = ref(false)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const activeTab = ref<NavTab>('servers')
  const showAISettingsModal = ref(false)
  const showBundleModal = ref(false)
  const showPassphraseSetup = ref(false)
  const vaultModalMode = ref<VaultModalMode>(null)
  const showHelpModal = ref(false)
  const pendingQueryDraft = ref<QueryDraftIntent | null>(null)
  const pendingLogbookTarget = ref<LogbookTargetIntent | null>(null)
  const pendingQueriesServerId = ref<string | null>(null)
  const pendingSavedQueryId = ref<string | null>(null)
  const workspaces = ref<WorkspaceInfo[]>([])
  const switchingWorkspace = ref(false)

  const activeWorkspaceId = computed<string>(() => {
    if (status.value.active_workspace_id) return status.value.active_workspace_id
    const active = workspaces.value.find((w) => w.is_active)
    return active?.id || 'default'
  })

  const activeWorkspace = computed<WorkspaceInfo | null>(() => {
    return workspaces.value.find((w) => w.id === activeWorkspaceId.value || w.is_active) ?? null
  })

  const enterprisePolicy = computed<EnterprisePolicy>(() => ({
    ...EMPTY_ENTERPRISE_POLICY,
    ...(status.value.enterprise_policy ?? {}),
  }))

  async function loadWorkspaces(): Promise<void> {
    if (!status.value.vault_unlocked) {
      workspaces.value = []
      return
    }
    try {
      const fn = getApi().listWorkspaces
      if (typeof fn === 'function') {
        workspaces.value = (await fn()) ?? []
      }
    } catch {
      // Fail-soft if test mock omits listWorkspaces
    }
  }

  async function switchWorkspace(workspaceID: string): Promise<WorkspaceInfo> {
    switchingWorkspace.value = true
    error.value = null
    try {
      const res = await api.switchWorkspace(workspaceID)
      status.value = {
        ...status.value,
        active_workspace_id: res.id,
        active_workspace_name: res.name,
      }
      await loadWorkspaces()
      return res
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      switchingWorkspace.value = false
    }
  }

  async function renameWorkspace(workspaceID: string, newName: string): Promise<WorkspaceInfo> {
    switchingWorkspace.value = true
    error.value = null
    try {
      const res = await api.renameWorkspace(workspaceID, newName)
      if (res.id === activeWorkspaceId.value) {
        status.value = { ...status.value, active_workspace_name: res.name }
      }
      await loadWorkspaces()
      return res
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      switchingWorkspace.value = false
    }
  }

  async function deleteWorkspace(workspaceID: string): Promise<void> {
    switchingWorkspace.value = true
    error.value = null
    try {
      await api.deleteWorkspace(workspaceID)
      status.value = await api.getAppStatus()
      await loadWorkspaces()
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      switchingWorkspace.value = false
    }
  }

  async function loadStatus(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const next = await api.getAppStatus()
      status.value = next
      if (next.locale) {
        setI18nLocale(next.locale)
      }
      if (next.vault_unlocked) {
        await loadWorkspaces()
      }
      loaded.value = true
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function setLocale(code: string): Promise<void> {
    const normalized = setI18nLocale(code)
    status.value = { ...status.value, locale: normalizeLocale(normalized) }
    try {
      const fn = getApi().setLocale
      if (typeof fn === 'function') {
        const persisted = await fn(normalized)
        const finalCode = setI18nLocale(persisted)
        status.value = { ...status.value, locale: finalCode }
      }
    } catch {
      // Keep optimistic frontend locale if bridge or test mock omits SetLocale
    }
  }

  async function acceptDisclaimer(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.acceptDisclaimer()
      status.value = await api.getAppStatus()
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function unlockVault(passphrase: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.unlockVault(passphrase)
      status.value = await api.getAppStatus()
      if (status.value.vault_unlocked) {
        await loadWorkspaces()
      }
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function setMasterPassphrase(passphrase: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.setMasterPassphrase(passphrase)
      status.value = await api.getAppStatus()
      showPassphraseSetup.value = false
      vaultModalMode.value = null
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function lockVault(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.lockVault()
      status.value = await api.getAppStatus()
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function changeMasterPassphrase(currentPass: string, newPass: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.changeMasterPassphrase(currentPass, newPass)
      status.value = await api.getAppStatus()
      showPassphraseSetup.value = false
      vaultModalMode.value = null
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  async function disableMasterPassphrase(currentPass: string): Promise<void> {
    loading.value = true
    error.value = null
    try {
      await api.disableMasterPassphrase(currentPass)
      status.value = await api.getAppStatus()
      showPassphraseSetup.value = false
      vaultModalMode.value = null
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      loading.value = false
    }
  }

  function setActiveTab(tab: NavTab): void {
    activeTab.value = tab
  }

  function openNewQueryDraft(draft: QueryDraftIntent): void {
    pendingQueryDraft.value = draft
    activeTab.value = 'queries'
  }

  function consumePendingQueryDraft(): QueryDraftIntent | null {
    const d = pendingQueryDraft.value
    pendingQueryDraft.value = null
    return d
  }

  function openInLogbook(target: LogbookTargetIntent): void {
    pendingLogbookTarget.value = target
    activeTab.value = 'logbook'
  }

  function consumePendingLogbookTarget(): LogbookTargetIntent | null {
    const target = pendingLogbookTarget.value
    pendingLogbookTarget.value = null
    return target
  }

  function openQueriesForServer(serverId: string): void {
    pendingQueriesServerId.value = serverId
    activeTab.value = 'queries'
  }

  function consumePendingQueriesServerId(): string | null {
    const id = pendingQueriesServerId.value
    pendingQueriesServerId.value = null
    return id
  }

  function openSavedQueryById(savedQueryId: string): void {
    const cleanId = savedQueryId.trim()
    if (!cleanId) return
    pendingSavedQueryId.value = cleanId
    activeTab.value = 'queries'
  }

  function consumePendingSavedQueryId(): string | null {
    const id = pendingSavedQueryId.value
    pendingSavedQueryId.value = null
    return id
  }

  return {
    status,
    loaded,
    loading,
    error,
    activeTab,
    showAISettingsModal,
    showBundleModal,
    showPassphraseSetup,
    vaultModalMode,
    showHelpModal,
    pendingQueryDraft,
    pendingLogbookTarget,
    pendingQueriesServerId,
    pendingSavedQueryId,
    workspaces,
    switchingWorkspace,
    activeWorkspaceId,
    activeWorkspace,
    enterprisePolicy,
    loadWorkspaces,
    switchWorkspace,
    renameWorkspace,
    deleteWorkspace,
    loadStatus,
    setLocale,
    acceptDisclaimer,
    unlockVault,
    setMasterPassphrase,
    lockVault,
    changeMasterPassphrase,
    disableMasterPassphrase,
    setActiveTab,
    openNewQueryDraft,
    consumePendingQueryDraft,
    openInLogbook,
    consumePendingLogbookTarget,
    openQueriesForServer,
    consumePendingQueriesServerId,
    openSavedQueryById,
    consumePendingSavedQueryId,
  }
})
