import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { normalizeLocale, setLocale as setI18nLocale } from '../i18n'
import {
  api,
  getApi,
  type AppStatus,
  type EnterprisePolicy,
  type UnsubscribeFn,
  type UpdateActionResult,
  type UpdateCheckResult,
  type UpdateProgressEvent,
  type UpdateSettings,
  type WorkspaceInfo,
} from '../types/api'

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
  disable_update_checks: false,
  warning: '',
}

export type NavTab =
  | 'servers'
  | 'map'
  | 'explorer'
  | 'access'
  | 'applications'
  | 'logbook'
  | 'history'
  | 'queries'
  | 'context'
  | 'reports'
  | 'help'

export interface BaselineCaptureIntent {
  serverId: string
  databaseId: string
  databaseName?: string
}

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

export interface MapCascadeIntent {
  rootKind: 'object' | 'routine'
  rootId: string
  rootLabel?: string
  databaseId?: string
  databaseName?: string
  direction?: 'downstream' | 'upstream' | 'both'
  writesOnly?: boolean
}

export interface ExplorerTargetIntent {
  kind: 'object' | 'routine'
  id: string
  serverId?: string
  databaseId?: string
  databaseName?: string
}

export type VaultModalMode = 'unlock' | 'setup' | 'change' | 'disable' | null
export type UnsavedChangesGuard = (proceed: () => void | Promise<void>) => boolean

export const useAppStore = defineStore('app', () => {
  const status = ref<AppStatus>({
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    eula_version: '2026-12-inkun-v1',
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
  const applicationsVersion = ref(0)
  function bumpApplicationsVersion(): void {
    applicationsVersion.value++
  }
  const activeTab = ref<NavTab>('servers')
  const showAISettingsModal = ref(false)
  const showBundleModal = ref(false)
  const showPassphraseSetup = ref(false)
  const vaultModalMode = ref<VaultModalMode>(null)
  const pendingHelpSection = ref<string | null>(null)
  const showUpdateModal = ref(false)
  const updateSettings = ref<UpdateSettings>({
    auto_check_updates: true,
    blocked_by_policy: false,
    current_version: '1.0.0-dev',
    install_mode: 'installed',
    repo_url: 'https://github.com/MscottB/TejonMap/releases',
  })
  const updateCheck = ref<UpdateCheckResult | null>(null)
  const updateChecking = ref(false)
  const updateDownloading = ref(false)
  const updateProgress = ref<UpdateProgressEvent | null>(null)
  const updateError = ref<string | null>(null)
  let unsubUpdateProgress: UnsubscribeFn | null = null
  let silentUpdateCheckAttempted = false
  let updateDownloadCancelRequested = false
  const pendingQueryDraft = ref<QueryDraftIntent | null>(null)
  const pendingLogbookTarget = ref<LogbookTargetIntent | null>(null)
  const pendingBaselineCapture = ref<BaselineCaptureIntent | null>(null)
  const pendingMapCascade = ref<MapCascadeIntent | null>(null)
  const pendingExplorerTarget = ref<ExplorerTargetIntent | null>(null)
  const pendingApplicationId = ref<string | null>(null)
  const pendingQueriesServerId = ref<string | null>(null)
  const pendingSavedQueryId = ref<string | null>(null)
  const unsavedGuards = new Map<string, UnsavedChangesGuard>()
  const unsavedSources = new Set<string>()
  const unsavedPromptActive = ref(false)
  function registerUnsavedGuard(id: string, guard: UnsavedChangesGuard): void {
    unsavedGuards.set(id, guard)
  }
  function unregisterUnsavedGuard(id: string): void {
    unsavedGuards.delete(id)
  }
  function setUnsavedPromptActive(active: boolean): void {
    unsavedPromptActive.value = active
  }
  function setUnsavedState(sourceId: string, dirty: boolean): void {
    if (dirty) unsavedSources.add(sourceId)
    else unsavedSources.delete(sourceId)
    const fn = getApi().setUnsavedChanges
    if (typeof fn === 'function') {
      void Promise.resolve(fn(unsavedSources.size > 0)).catch(() => {})
    }
  }
  function runWithUnsavedGuard(action: () => void | Promise<void>): boolean {
    for (const guard of unsavedGuards.values()) {
      if (guard(action)) return false
    }
    void action()
    return true
  }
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

  const updateAvailable = computed<boolean>(() => Boolean(updateCheck.value?.update_available))

  function bindUpdateEvents(): void {
    if (unsubUpdateProgress) return
    try {
      unsubUpdateProgress = api.eventsOn<UpdateProgressEvent>('update:progress', (ev) => {
        updateProgress.value = ev
      })
    } catch {
      // Ignore when running without Wails event bridge
    }
  }

  function unbindUpdateEvents(): void {
    if (unsubUpdateProgress) {
      unsubUpdateProgress()
      unsubUpdateProgress = null
    }
  }

  async function loadUpdateSettings(): Promise<UpdateSettings | null> {
    try {
      const fn = getApi().getUpdateSettings
      if (typeof fn !== 'function') return null
      const res = await fn()
      updateSettings.value = res
      return res
    } catch {
      return null
    }
  }

  async function setAutoCheckUpdates(enabled: boolean): Promise<void> {
    updateError.value = null
    try {
      const fn = getApi().setAutoCheckUpdates
      if (typeof fn !== 'function') return
      updateSettings.value = await fn(enabled)
    } catch (err) {
      updateError.value = err instanceof Error ? err.message : String(err)
      throw err
    }
  }

  async function checkForUpdates(silent = false): Promise<UpdateCheckResult | null> {
    if (silent) {
      if (silentUpdateCheckAttempted) return updateCheck.value
      silentUpdateCheckAttempted = true
    }
    try {
      const getSettingsFn = getApi().getUpdateSettings
      const checkFn = getApi().checkForUpdates
      if (typeof checkFn !== 'function') return null

      if (typeof getSettingsFn === 'function') {
        const s = await getSettingsFn()
        updateSettings.value = s
        if (silent && (!s.auto_check_updates || s.blocked_by_policy)) {
          return null
        }
      }
      if (enterprisePolicy.value.disable_update_checks) {
        if (silent) return null
      }

      updateChecking.value = true
      if (!silent) {
        updateError.value = null
      }
      const res = await checkFn()
      updateCheck.value = res
      return res
    } catch (err) {
      if (!silent) {
        updateError.value = err instanceof Error ? err.message : String(err)
      }
      return null
    } finally {
      updateChecking.value = false
    }
  }

  function isUpdateCancelledError(err: unknown): boolean {
    const raw = (err instanceof Error ? err.message : String(err ?? '')).toLowerCase()
    return (
      raw.includes('context canceled') ||
      raw.includes('download cancelled') ||
      raw.includes('descarga cancelada') ||
      raw.includes('abort')
    )
  }

  async function downloadAndInstallUpdate(): Promise<UpdateActionResult> {
    updateDownloadCancelRequested = false
    updateDownloading.value = true
    updateError.value = null
    updateProgress.value = { phase: 'downloading', percent: 0, downloaded_bytes: 0, total_bytes: 0 }
    try {
      const res = await api.downloadAndInstallUpdate()
      return res
    } catch (err) {
      updateProgress.value = null
      if (updateDownloadCancelRequested || isUpdateCancelledError(err)) {
        updateError.value = null
        return {
          launched: false,
          target_version: '',
          installer_name: '',
          sha256: '',
          install_mode: updateSettings.value.install_mode,
        }
      }
      updateError.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      updateDownloadCancelRequested = false
      updateDownloading.value = false
    }
  }

  async function cancelUpdateDownload(): Promise<void> {
    updateDownloadCancelRequested = true
    updateError.value = null
    try {
      const fn = getApi().cancelUpdateDownload
      if (typeof fn === 'function') {
        await fn()
      }
    } finally {
      updateDownloading.value = false
      updateProgress.value = null
    }
  }

  async function openReleasePage(rawURL?: string): Promise<void> {
    updateError.value = null
    try {
      const fn = getApi().openReleasePage
      if (typeof fn === 'function') {
        await fn(rawURL || updateCheck.value?.release_url || updateSettings.value.repo_url)
      }
    } catch (err) {
      updateError.value = err instanceof Error ? err.message : String(err)
    }
  }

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

  function openHelpSection(sectionId?: string): void {
    pendingHelpSection.value = sectionId ?? null
    activeTab.value = 'help'
  }

  function openBaselineCapture(intent: BaselineCaptureIntent): void {
    pendingBaselineCapture.value = { ...intent }
    activeTab.value = 'history'
  }

  function consumePendingBaselineCapture(): BaselineCaptureIntent | null {
    const intent = pendingBaselineCapture.value
    pendingBaselineCapture.value = null
    return intent
  }

  function openInMapCascade(intent: MapCascadeIntent): void {
    pendingMapCascade.value = { ...intent }
    activeTab.value = 'map'
  }

  function consumePendingMapCascade(): MapCascadeIntent | null {
    const intent = pendingMapCascade.value
    pendingMapCascade.value = null
    return intent
  }

  function openInExplorer(intent: ExplorerTargetIntent): void {
    pendingExplorerTarget.value = { ...intent }
    activeTab.value = 'explorer'
  }

  function consumePendingExplorerTarget(): ExplorerTargetIntent | null {
    const intent = pendingExplorerTarget.value
    pendingExplorerTarget.value = null
    return intent
  }

  function openApplication(appId: string): void {
    pendingApplicationId.value = appId
    activeTab.value = 'applications'
  }

  function consumePendingApplicationId(): string | null {
    const id = pendingApplicationId.value
    pendingApplicationId.value = null
    return id
  }

  function consumePendingHelpSection(): string | null {
    const section = pendingHelpSection.value
    pendingHelpSection.value = null
    return section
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
    pendingHelpSection,
    showUpdateModal,
    updateSettings,
    updateCheck,
    updateChecking,
    updateDownloading,
    updateProgress,
    updateError,
    updateAvailable,
    pendingQueryDraft,
    pendingLogbookTarget,
    pendingBaselineCapture,
    pendingMapCascade,
    pendingExplorerTarget,
    pendingApplicationId,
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
    openHelpSection,
    consumePendingHelpSection,
    openBaselineCapture,
    consumePendingBaselineCapture,
    openInMapCascade,
    consumePendingMapCascade,
    openInExplorer,
    consumePendingExplorerTarget,
    openApplication,
    consumePendingApplicationId,
    applicationsVersion,
    bumpApplicationsVersion,
    unsavedPromptActive,
    setUnsavedPromptActive,
    setUnsavedState,
    registerUnsavedGuard,
    unregisterUnsavedGuard,
    runWithUnsavedGuard,
    bindUpdateEvents,
    unbindUpdateEvents,
    loadUpdateSettings,
    setAutoCheckUpdates,
    checkForUpdates,
    downloadAndInstallUpdate,
    cancelUpdateDownload,
    openReleasePage,
  }
})
