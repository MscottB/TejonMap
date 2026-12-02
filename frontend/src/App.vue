<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type Component } from 'vue'
import iconUrl from './assets/tejonmap-icon.png'
import logoUrl from './assets/tejonmap-logo.png'
import AboutModal from './components/AboutModal.vue'
import AISettingsModal from './components/AISettingsModal.vue'
import BundleModal from './components/BundleModal.vue'
import DisclaimerModal from './components/DisclaimerModal.vue'
import HelpModal from './components/HelpModal.vue'
import SidebarNav from './components/SidebarNav.vue'
import UnlockModal from './components/UnlockModal.vue'
import { useI18n } from './i18n'
import { useAppStore, type NavTab } from './stores/app'
import { useServersStore } from './stores/servers'
import ContextBuilderView from './views/ContextBuilderView.vue'
import ExplorerView from './views/ExplorerView.vue'
import MapView from './views/MapView.vue'
import QueriesView from './views/QueriesView.vue'
import ServersView from './views/ServersView.vue'

const appStore = useAppStore()
const serversStore = useServersStore()
const { locale, availableLocales, t } = useI18n()
const showAboutModal = ref(false)

const workspaceTabs: Record<NavTab, Component> = {
  servers: ServersView,
  map: MapView,
  explorer: ExplorerView,
  queries: QueriesView,
  context: ContextBuilderView,
}
const activeWorkspaceComponent = computed(() => workspaceTabs[appStore.activeTab])

onMounted(() => {
  void appStore.loadStatus()
})

const needsDisclaimer = computed(
  () => appStore.loaded && !appStore.status.disclaimer_accepted
)

const needsUnlock = computed(
  () =>
    appStore.loaded &&
    appStore.status.disclaimer_accepted &&
    appStore.status.passphrase_enabled &&
    !appStore.status.vault_unlocked
)

const workspaceReady = computed(
  () =>
    appStore.loaded &&
    appStore.status.disclaimer_accepted &&
    appStore.status.vault_unlocked
)

watch(
  workspaceReady,
  (ready) => {
    if (ready) {
      serversStore.bindScanEvents()
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  serversStore.unbindScanEvents()
})

const unlockModalOpen = computed(() => needsUnlock.value || appStore.showPassphraseSetup)
const unlockModalMode = computed<'unlock' | 'setup'>(() =>
  needsUnlock.value ? 'unlock' : 'setup'
)

async function handleAcceptDisclaimer(): Promise<void> {
  try {
    await appStore.acceptDisclaimer()
  } catch {
    // Error captured in appStore.error for DisclaimerModal
  }
}

async function handleUnlock(passphrase: string): Promise<void> {
  try {
    await appStore.unlockVault(passphrase)
    if (appStore.status.vault_unlocked && appStore.activeTab !== 'servers') {
      void serversStore.fetchServers()
    }
  } catch {
    // Error captured in appStore.error for UnlockModal
  }
}

async function handleSetPassphrase(passphrase: string): Promise<void> {
  try {
    await appStore.setMasterPassphrase(passphrase)
  } catch {
    // Error captured in appStore.error for UnlockModal
  }
}

async function handleBundleImported(): Promise<void> {
  await serversStore.fetchServers()
}
</script>

<template>
  <div class="flex min-h-screen bg-slate-50 text-slate-900">
    <SidebarNav
      :active-tab="appStore.activeTab"
      :vault-unlocked="appStore.status.vault_unlocked"
      :passphrase-enabled="appStore.status.passphrase_enabled"
      :app-version="appStore.status.app_version || '1.0.0-dev'"
      :locale="locale"
      :available-locales="availableLocales"
      @select-tab="appStore.setActiveTab"
      @select-locale="appStore.setLocale"
      @open-bundle="appStore.showBundleModal = true"
      @open-ai-settings="appStore.showAISettingsModal = true"
      @open-passphrase="appStore.showPassphraseSetup = true"
      @open-help="appStore.showHelpModal = true"
      @open-about="showAboutModal = true"
    />

    <main class="relative flex-1 overflow-y-auto p-6 lg:p-8">
      <div
        aria-hidden="true"
        data-testid="app-watermark"
        class="pointer-events-none select-none absolute inset-0 flex items-center justify-center opacity-[0.04]"
      >
        <img :src="logoUrl" alt="" class="h-80 w-80 object-contain" />
      </div>

      <div class="relative z-10">
        <div
          v-if="!appStore.loaded && appStore.error"
          role="alert"
          data-testid="startup-error-banner"
          class="mb-4 rounded-xl border border-red-300 bg-red-50 p-5 text-sm text-red-900 shadow-sm"
        >
          <p class="font-bold">{{ t('app.bridgeErrorTitle') }}</p>
          <p class="mt-1 text-xs">{{ appStore.error }}</p>
        </div>

        <section
          v-if="!workspaceReady"
          data-testid="locked-gate-placeholder"
          class="rounded-xl border border-slate-200 bg-white p-8 text-center shadow-sm"
        >
          <img
            :src="iconUrl"
            alt="TejonMap logo"
            class="mx-auto mb-3 h-16 w-16 rounded-xl border border-slate-200 bg-white object-contain p-1.5"
          />
          <h2 class="text-lg font-bold text-tejon-navy">TejonMap</h2>
          <p class="mt-2 text-sm text-slate-600">
            {{
              !appStore.loaded
                ? appStore.error
                  ? t('app.initFailed')
                  : t('app.checkingCatalog')
                : !appStore.status.disclaimer_accepted
                  ? t('app.acceptDisclaimerPrompt')
                  : t('app.unlockVaultPrompt')
            }}
          </p>
        </section>

        <KeepAlive v-else>
          <component :is="activeWorkspaceComponent" />
        </KeepAlive>
      </div>
    </main>

    <DisclaimerModal
      :open="needsDisclaimer"
      :loading="appStore.loading"
      :error="appStore.error"
      :locale="locale"
      :available-locales="availableLocales"
      @select-locale="appStore.setLocale"
      @accept="handleAcceptDisclaimer"
    />

    <UnlockModal
      :open="unlockModalOpen"
      :mode="unlockModalMode"
      :loading="appStore.loading"
      :error="appStore.error"
      @unlock="handleUnlock"
      @setup="handleSetPassphrase"
      @close="appStore.showPassphraseSetup = false"
    />

    <AISettingsModal
      :open="appStore.showAISettingsModal"
      @close="appStore.showAISettingsModal = false"
    />

    <BundleModal
      :open="appStore.showBundleModal"
      @close="appStore.showBundleModal = false"
      @imported="handleBundleImported"
    />

    <AboutModal
      :open="showAboutModal"
      :app-version="appStore.status.app_version || '1.0.0-dev'"
      :git-commit="appStore.status.git_commit || ''"
      :build-date="appStore.status.build_date || ''"
      @close="showAboutModal = false"
    />

    <HelpModal
      :open="appStore.showHelpModal"
      @close="appStore.showHelpModal = false"
    />
  </div>
</template>
