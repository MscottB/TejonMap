import { defineStore } from 'pinia'
import { ref } from 'vue'
import { normalizeLocale, setLocale as setI18nLocale } from '../i18n'
import { api, getApi, type AppStatus } from '../types/api'

export type NavTab = 'servers' | 'map' | 'explorer' | 'logbook' | 'queries' | 'context'

export interface LogbookTargetIntent {
  kind: 'server' | 'database' | 'object' | 'column'
  serverId: string
  databaseId?: string
  objectId?: string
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
    passphrase_enabled: false,
    vault_unlocked: true,
    app_version: '1.0.0-dev',
    git_commit: '',
    build_date: '',
    locale: 'es',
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

  async function loadStatus(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const next = await api.getAppStatus()
      status.value = next
      if (next.locale) {
        setI18nLocale(next.locale)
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
  }
})
