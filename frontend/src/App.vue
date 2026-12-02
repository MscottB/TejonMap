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

const workspaceReady = computed(
  () =>
    appStore.loaded &&
    appStore.status.disclaimer_accepted &&
    appStore.status.vault_unlocked
)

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
    />

    <main class="flex-1 overflow-y-auto p-6 lg:p-8">
      <section
        v-if="!workspaceReady"
        data-testid="locked-gate-placeholder"
        class="rounded-xl border border-slate-200 bg-white p-8 text-center shadow-sm"
      >
        <h2 class="text-lg font-bold text-tejon-navy">TejonMap</h2>
        <p class="mt-2 text-sm text-slate-600">
          {{
            !appStore.loaded
              ? 'Verificando estado del catálogo cifrado local...'
              : !appStore.status.disclaimer_accepted
                ? 'Acepta el aviso de uso AS-IS para inicializar el entorno.'
                : 'Desbloquea la bóveda local para acceder a servidores y metadatos.'
          }}
        </p>
      </section>

      <ServersView v-else-if="appStore.activeTab === 'servers'" />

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
  </div>
</template>
