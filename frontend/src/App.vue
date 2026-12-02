<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type Component } from 'vue'
import logoUrl from './assets/tejonmap-logo.png'
import AboutModal from './components/AboutModal.vue'
import AISettingsModal from './components/AISettingsModal.vue'
import BundleModal from './components/BundleModal.vue'
import DisclaimerModal from './components/DisclaimerModal.vue'
import SidebarNav from './components/SidebarNav.vue'
import UnlockModal from './components/UnlockModal.vue'
import { useAppStore, type NavTab } from './stores/app'
import { useServersStore } from './stores/servers'
import ContextBuilderView from './views/ContextBuilderView.vue'
import ExplorerView from './views/ExplorerView.vue'
import MapView from './views/MapView.vue'
import ServersView from './views/ServersView.vue'

const appStore = useAppStore()
const serversStore = useServersStore()
const showAboutModal = ref(false)

const workspaceTabs: Record<NavTab, Component> = {
  servers: ServersView,
  map: MapView,
  explorer: ExplorerView,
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
      @select-tab="appStore.setActiveTab"
      @open-bundle="appStore.showBundleModal = true"
      @open-ai-settings="appStore.showAISettingsModal = true"
      @open-passphrase="appStore.showPassphraseSetup = true"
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
          <p class="font-bold">Error al conectar con el puente nativo de TejonMap</p>
          <p class="mt-1 text-xs">{{ appStore.error }}</p>
        </div>

        <section
          v-if="!workspaceReady"
          data-testid="locked-gate-placeholder"
          class="rounded-xl border border-slate-200 bg-white p-8 text-center shadow-sm"
        >
          <img
            :src="logoUrl"
            alt="TejonMap logo"
            class="mx-auto mb-3 h-16 w-16 rounded-xl border border-slate-200 object-contain p-1"
          />
          <h2 class="text-lg font-bold text-tejon-navy">TejonMap</h2>
          <p class="mt-2 text-sm text-slate-600">
            {{
              !appStore.loaded
                ? appStore.error
                  ? 'No se pudo inicializar el motor local.'
                  : 'Verificando estado del catálogo cifrado local...'
                : !appStore.status.disclaimer_accepted
                  ? 'Acepta el aviso de uso AS-IS para inicializar el entorno.'
                  : 'Desbloquea la bóveda local para acceder a servidores y metadatos.'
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
      @close="showAboutModal = false"
    />
  </div>
</template>
