import { defineStore } from 'pinia'
import { ref } from 'vue'
import { normalizeLocale, setLocale as setI18nLocale } from '../i18n'
import { api, getApi, type AppStatus } from '../types/api'

export type NavTab = 'map' | 'explorer' | 'servers' | 'context'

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
  const showHelpModal = ref(false)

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

  return {
    status,
    loaded,
    loading,
    error,
    activeTab,
    showAISettingsModal,
    showBundleModal,
    showPassphraseSetup,
    showHelpModal,
    loadStatus,
    setLocale,
    acceptDisclaimer,
    unlockVault,
    setMasterPassphrase,
    setActiveTab,
  }
})
