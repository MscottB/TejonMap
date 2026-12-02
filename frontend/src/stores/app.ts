import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, type AppStatus } from '../types/api'

export type NavTab = 'map' | 'explorer' | 'servers' | 'context'

export const useAppStore = defineStore('app', () => {
  const status = ref<AppStatus>({
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    passphrase_enabled: false,
    vault_unlocked: true,
  })
  const loaded = ref(false)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const activeTab = ref<NavTab>('servers')
  const showAISettingsModal = ref(false)
  const showBundleModal = ref(false)
  const showPassphraseSetup = ref(false)

  async function loadStatus(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      status.value = await api.getAppStatus()
      loaded.value = true
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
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
    loadStatus,
    acceptDisclaimer,
    unlockVault,
    setMasterPassphrase,
    setActiveTab,
  }
})
