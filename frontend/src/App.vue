<script setup lang="ts">
import { computed, onMounted } from 'vue'
import AISettingsModal from './components/AISettingsModal.vue'
import BundleModal from './components/BundleModal.vue'
import DisclaimerModal from './components/DisclaimerModal.vue'
import SidebarNav from './components/SidebarNav.vue'
import UnlockModal from './components/UnlockModal.vue'
import { useAppStore } from './stores/app'
import { useServersStore } from './stores/servers'
import ServersView from './views/ServersView.vue'

const appStore = useAppStore()
const serversStore = useServersStore()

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

const unlockModalOpen = computed(() => needsUnlock.value || appStore.showPassphraseSetup)
const unlockModalMode = computed<'unlock' | 'setup'>(() =>
  needsUnlock.value ? 'unlock' : 'setup'
)

async function handleUnlock(passphrase: string): Promise<void> {
  await appStore.unlockVault(passphrase)
  if (appStore.status.vault_unlocked) {
    void serversStore.fetchServers()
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
    />

    <main class="flex-1 overflow-y-auto p-6 lg:p-8">
      <ServersView v-if="appStore.activeTab === 'servers'" />

      <section
        v-else-if="appStore.activeTab === 'map'"
        class="rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
      >
        <h2 class="text-lg font-bold text-tejon-navy">Mapa de Arquitectura</h2>
        <p class="mt-1 text-sm text-slate-600">
          Vista interactiva de topología de servidores, bases de datos y relaciones ER (disponible en el siguiente módulo).
        </p>
      </section>

      <section
        v-else-if="appStore.activeTab === 'explorer'"
        class="rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
      >
        <h2 class="text-lg font-bold text-tejon-navy">Explorador</h2>
        <p class="mt-1 text-sm text-slate-600">
          Búsqueda offline en tablas, columnas, procedimientos almacenados y matriz de seguridad.
        </p>
      </section>

      <section
        v-else
        class="rounded-xl border border-slate-200 bg-white p-6 shadow-sm"
      >
        <h2 class="text-lg font-bold text-tejon-navy">Constructor Contexto IA</h2>
        <p class="mt-1 text-sm text-slate-600">
          Selección guiada de contexto, anonimización y exportación segura para asistentes IA.
        </p>
      </section>
    </main>

    <DisclaimerModal
      :open="needsDisclaimer"
      :loading="appStore.loading"
      :error="appStore.error"
      @accept="appStore.acceptDisclaimer"
    />

    <UnlockModal
      :open="unlockModalOpen"
      :mode="unlockModalMode"
      :loading="appStore.loading"
      :error="appStore.error"
      @unlock="handleUnlock"
      @setup="appStore.setMasterPassphrase"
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
  </div>
</template>
