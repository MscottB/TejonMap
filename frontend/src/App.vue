<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type Component } from 'vue'
import iconUrl from './assets/tejonmap-icon.png'
import logoUrl from './assets/tejonmap-logo.png'
import AboutModal from './components/AboutModal.vue'
import AISettingsModal from './components/AISettingsModal.vue'
import BundleModal from './components/BundleModal.vue'
import DisclaimerModal from './components/DisclaimerModal.vue'
import SidebarNav from './components/SidebarNav.vue'
import UnlockModal from './components/UnlockModal.vue'
import UpdateModal from './components/UpdateModal.vue'
import { useI18n } from './i18n'
import { formatLocalDate } from './utils/dateFormat'
import { useAppStore, type NavTab } from './stores/app'
import { useContextBasketStore } from './stores/contextBasket'
import { useServersStore } from './stores/servers'
import AccessGovernanceView from './views/AccessGovernanceView.vue'
import ApplicationsView from './views/ApplicationsView.vue'
import ContextBuilderView from './views/ContextBuilderView.vue'
import ExplorerView from './views/ExplorerView.vue'
import HelpView from './views/HelpView.vue'
import HistoryView from './views/HistoryView.vue'
import LogbookView from './views/LogbookView.vue'
import MapView from './views/MapView.vue'
import QueriesView from './views/QueriesView.vue'
import ReportsView from './views/ReportsView.vue'
import ServersView from './views/ServersView.vue'

const appStore = useAppStore()
const serversStore = useServersStore()
const basketStore = useContextBasketStore()
const { locale, availableLocales, t } = useI18n()
const showAboutModal = ref(false)
const hasActiveScans = computed(() => serversStore.servers.some((s) => s.scanning))

const workspaceTabs: Record<NavTab, Component> = {
  servers: ServersView,
  map: MapView,
  explorer: ExplorerView,
  access: AccessGovernanceView,
  applications: ApplicationsView,
  logbook: LogbookView,
  history: HistoryView,
  queries: QueriesView,
  context: ContextBuilderView,
  reports: ReportsView,
  help: HelpView,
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
      appStore.bindUpdateEvents()
      void appStore.checkForUpdates(true)
    }
  },
  { immediate: true }
)

onUnmounted(() => {
  serversStore.unbindScanEvents()
  appStore.unbindUpdateEvents()
})

const unlockModalOpen = computed(
  () => needsUnlock.value || appStore.showPassphraseSetup || appStore.vaultModalMode !== null
)
const unlockModalMode = computed<'unlock' | 'setup' | 'change' | 'disable'>(() => {
  if (needsUnlock.value) return 'unlock'
  if (appStore.vaultModalMode) return appStore.vaultModalMode
  return appStore.status.passphrase_enabled ? 'change' : 'setup'
})

function openPassphraseModal(): void {
  appStore.error = null
  appStore.vaultModalMode = appStore.status.passphrase_enabled ? 'change' : 'setup'
}

function closeUnlockModal(): void {
  appStore.showPassphraseSetup = false
  appStore.vaultModalMode = null
  appStore.error = null
}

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

async function handleChangePassphrase(currentPass: string, newPass: string): Promise<void> {
  try {
    await appStore.changeMasterPassphrase(currentPass, newPass)
  } catch {
    // Error captured in appStore.error for UnlockModal
  }
}

async function handleDisablePassphrase(currentPass: string): Promise<void> {
  try {
    await appStore.disableMasterPassphrase(currentPass)
  } catch {
    // Error captured in appStore.error for UnlockModal
  }
}

async function handleLockVault(): Promise<void> {
  appStore.runWithUnsavedGuard(async () => {
    try {
      await appStore.lockVault()
    } catch {
      // Error captured in appStore.error
    }
  })
}

function handleDownloadAndInstallUpdate(): void {
  appStore.runWithUnsavedGuard(() => {
    void appStore.downloadAndInstallUpdate().catch(() => {})
  })
}

async function refreshWorkspaceCatalog(): Promise<void> {
  basketStore.clearBasket()
  serversStore.resetForWorkspaceSwitch()
  await serversStore.fetchServers()
  serversStore.bumpCatalogVersion()
}

async function handleSwitchWorkspace(workspaceID: string): Promise<void> {
  if (!workspaceID || workspaceID === appStore.activeWorkspaceId) return
  appStore.runWithUnsavedGuard(async () => {
    try {
      await appStore.switchWorkspace(workspaceID)
      await refreshWorkspaceCatalog()
    } catch {
      // Error captured in appStore.error
    }
  })
}

async function handleRenameWorkspace(workspaceID: string, newName: string): Promise<void> {
  try {
    await appStore.renameWorkspace(workspaceID, newName)
  } catch {
    // Error captured in appStore.error
  }
}

async function handleDeleteWorkspace(workspaceID: string): Promise<void> {
  appStore.runWithUnsavedGuard(async () => {
    try {
      await appStore.deleteWorkspace(workspaceID)
      await refreshWorkspaceCatalog()
    } catch {
      // Error captured in appStore.error
    }
  })
}

async function handleBundleImported(switched = false): Promise<void> {
  await appStore.loadWorkspaces()
  if (switched) {
    const nextStatus = await appStore.loadStatus().catch(() => null)
    void nextStatus
    await refreshWorkspaceCatalog()
    return
  }
  await serversStore.fetchServers()
  serversStore.bumpCatalogVersion()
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
      :workspaces="appStore.workspaces"
      :active-workspace-id="appStore.activeWorkspaceId"
      :switching-workspace="appStore.switchingWorkspace"
      :has-active-scans="hasActiveScans"
      :enterprise-policy="appStore.enterprisePolicy"
      :update-available="appStore.updateAvailable"
      :available-update-version="appStore.updateCheck?.latest_version || ''"
      @select-tab="appStore.setActiveTab"
      @select-locale="appStore.setLocale"
      @open-bundle="appStore.showBundleModal = true"
      @open-ai-settings="appStore.showAISettingsModal = true"
      @open-passphrase="openPassphraseModal"
      @lock-vault="handleLockVault"
      @open-help="appStore.openHelpSection()"
      @open-about="showAboutModal = true"
      @open-updates="appStore.showUpdateModal = true"
      @switch-workspace="handleSwitchWorkspace"
      @rename-workspace="handleRenameWorkspace"
      @delete-workspace="handleDeleteWorkspace"
    />

    <main class="relative min-w-0 flex-1 overflow-x-hidden overflow-y-auto p-4 sm:p-6 lg:p-8">
      <div
        aria-hidden="true"
        data-testid="app-watermark"
        class="pointer-events-none select-none absolute inset-0 flex items-center justify-center opacity-[0.04]"
      >
        <img :src="logoUrl" alt="" class="h-80 w-80 object-contain" />
      </div>

      <div class="relative z-10 min-w-0">
        <div
          v-if="!appStore.loaded && appStore.error"
          role="alert"
          data-testid="startup-error-banner"
          class="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-red-300 bg-red-50 p-5 text-sm text-red-900 shadow-sm"
        >
          <div>
            <p class="font-bold">{{ t('app.bridgeErrorTitle') }}</p>
            <p class="mt-1 text-xs">{{ appStore.error }}</p>
          </div>
          <button
            type="button"
            data-testid="startup-retry-btn"
            :disabled="appStore.loading"
            class="rounded-lg border border-red-300 bg-white px-3 py-1.5 text-xs font-semibold text-red-800 hover:bg-red-100 disabled:opacity-50"
            @click="void appStore.loadStatus()"
          >
            {{ t('app.retryInitBtn') }}
          </button>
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

        <div v-else class="min-w-0 space-y-4">
          <div
            v-if="appStore.activeWorkspace && !appStore.activeWorkspace.is_default"
            data-testid="imported-workspace-banner"
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-300 bg-amber-50 px-4 py-2.5 text-xs text-amber-950 shadow-sm"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span class="font-semibold">{{ t('workspace.bannerText') }}</span>
              <span class="rounded bg-amber-200/80 px-2 py-0.5 font-bold">{{ appStore.activeWorkspace.name }}</span>
              <span v-if="appStore.activeWorkspace.source_author" class="text-amber-900">
                {{
                  t('workspace.bannerAuthor', {
                    author: appStore.activeWorkspace.source_author,
                    date: formatLocalDate(appStore.activeWorkspace.source_exported_at, locale) || '—',
                  })
                }}
              </span>
            </div>
            <button
              type="button"
              data-testid="return-default-workspace-btn"
              :disabled="appStore.switchingWorkspace || hasActiveScans"
              class="rounded-lg border border-amber-400 bg-white px-3 py-1 text-xs font-semibold text-amber-950 hover:bg-amber-100 disabled:opacity-50"
              @click="handleSwitchWorkspace('default')"
            >
              {{ t('workspace.returnDefaultBtn') }}
            </button>
          </div>
          <KeepAlive :key="appStore.activeWorkspaceId">
            <component :is="activeWorkspaceComponent" />
          </KeepAlive>
        </div>
      </div>
    </main>

    <DisclaimerModal
      :open="needsDisclaimer"
      :loading="appStore.loading"
      :error="appStore.error"
      :locale="locale"
      :eula-version="appStore.status.eula_version"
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
      @change="handleChangePassphrase"
      @disable="handleDisablePassphrase"
      @switch-mode="appStore.error = null; appStore.vaultModalMode = $event"
      @close="closeUnlockModal"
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
      :enterprise-policy="appStore.enterprisePolicy"
      @close="showAboutModal = false"
      @open-updates="showAboutModal = false; appStore.showUpdateModal = true"
      @open-url="void appStore.openReleasePage($event)"
    />

    <UpdateModal
      :open="appStore.showUpdateModal"
      :app-version="appStore.status.app_version || '1.0.0-dev'"
      :settings="appStore.updateSettings"
      :check-result="appStore.updateCheck"
      :checking="appStore.updateChecking"
      :downloading="appStore.updateDownloading"
      :progress="appStore.updateProgress"
      :error="appStore.updateError"
      :suppressed="appStore.unsavedPromptActive"
      @close="appStore.showUpdateModal = false"
      @check="void appStore.checkForUpdates(false)"
      @toggle-auto-check="void appStore.setAutoCheckUpdates($event)"
      @download-install="handleDownloadAndInstallUpdate"
      @cancel-download="void appStore.cancelUpdateDownload()"
      @open-release-page="void appStore.openReleasePage($event)"
    />
  </div>
</template>
