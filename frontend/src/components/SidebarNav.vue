<script setup lang="ts">
import { computed } from 'vue'
import {
  BookOpen,
  Bot,
  Database,
  FileArchive,
  FileCode2,
  Globe,
  HelpCircle,
  Info,
  Lock,
  Network,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  UserCheck,
} from 'lucide-vue-next'
import iconUrl from '../assets/tejonmap-icon.png'
import WorkspaceSwitcher from './WorkspaceSwitcher.vue'
import { useI18n, type LocaleDefinition } from '../i18n'
import type { NavTab } from '../stores/app'
import type { EnterprisePolicy, WorkspaceInfo } from '../types/api'

defineProps<{
  activeTab: NavTab
  vaultUnlocked: boolean
  passphraseEnabled: boolean
  appVersion?: string
  locale?: string
  availableLocales?: LocaleDefinition[]
  workspaces?: WorkspaceInfo[]
  activeWorkspaceId?: string
  switchingWorkspace?: boolean
  hasActiveScans?: boolean
  enterprisePolicy?: EnterprisePolicy
  updateAvailable?: boolean
  availableUpdateVersion?: string
}>()

const emit = defineEmits<{
  (e: 'select-tab', tab: NavTab): void
  (e: 'select-locale', code: string): void
  (e: 'open-bundle'): void
  (e: 'open-ai-settings'): void
  (e: 'open-passphrase'): void
  (e: 'lock-vault'): void
  (e: 'open-help'): void
  (e: 'open-about'): void
  (e: 'open-updates'): void
  (e: 'switch-workspace', workspaceId: string): void
  (e: 'rename-workspace', workspaceId: string, newName: string): void
  (e: 'delete-workspace', workspaceId: string): void
}>()

const { locale: activeLocale, availableLocales: registryLocales, setLocale: applyLocalLocale, t } = useI18n()

const catalogItems = computed<Array<{ id: NavTab; label: string; icon: typeof Server }>>(() => [
  { id: 'servers', label: t('nav.servers'), icon: Server },
  { id: 'map', label: t('nav.map'), icon: Network },
  { id: 'explorer', label: t('nav.explorer'), icon: Search },
  { id: 'access', label: t('nav.access'), icon: UserCheck },
])

const knowledgeItems = computed<Array<{ id: NavTab; label: string; icon: typeof Server }>>(() => [
  { id: 'logbook', label: t('nav.logbook'), icon: BookOpen },
  { id: 'queries', label: t('nav.queries'), icon: FileCode2 },
  { id: 'context', label: t('nav.context'), icon: Sparkles },
])

function onLocaleChange(code: string): void {
  applyLocalLocale(code)
  emit('select-locale', code)
}
</script>

<template>
  <aside class="sticky top-0 flex h-screen w-64 shrink-0 flex-col justify-between overflow-y-auto bg-tejon-navy px-4 py-4 text-white">
    <div class="space-y-4">
      <div class="flex items-center gap-3 border-b border-white/10 pb-3">
        <img
          :src="iconUrl"
          alt="TejonMap logo"
          class="h-9 w-9 rounded-lg border border-tejon-emerald/40 bg-white object-contain p-1"
        />
        <div class="min-w-0">
          <h1 class="truncate text-base font-semibold tracking-tight text-white">TejonMap</h1>
          <p class="truncate text-[11px] text-slate-300">{{ t('app.subtitle') }}</p>
        </div>
      </div>

      <WorkspaceSwitcher
        v-if="vaultUnlocked && (workspaces?.length ?? 0) > 0"
        :workspaces="workspaces || []"
        :active-workspace-id="activeWorkspaceId || 'default'"
        :busy="switchingWorkspace"
        :scanning="hasActiveScans"
        @switch="emit('switch-workspace', $event)"
        @rename="(id, name) => emit('rename-workspace', id, name)"
        @delete="emit('delete-workspace', $event)"
        @open-import="emit('open-bundle')"
      />

      <nav :aria-label="t('nav.ariaLabel')" class="space-y-4">
        <div class="space-y-1">
          <p class="px-3 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            {{ t('nav.sectionCatalog') }}
          </p>
          <button
            v-for="item in catalogItems"
            :key="item.id"
            type="button"
            :data-testid="`nav-${item.id}`"
            :aria-current="activeTab === item.id ? 'page' : undefined"
            class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm font-medium transition-colors"
            :class="
              activeTab === item.id
                ? 'bg-tejon-emerald-dark text-white shadow-sm'
                : 'text-slate-200 hover:bg-white/10 hover:text-white'
            "
            @click="emit('select-tab', item.id)"
          >
            <component :is="item.icon" class="h-4 w-4 shrink-0" />
            <span class="truncate">{{ item.label }}</span>
          </button>
        </div>

        <div class="space-y-1 border-t border-white/10 pt-3">
          <p class="px-3 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            {{ t('nav.sectionKnowledge') }}
          </p>
          <button
            v-for="item in knowledgeItems"
            :key="item.id"
            type="button"
            :data-testid="`nav-${item.id}`"
            :aria-current="activeTab === item.id ? 'page' : undefined"
            class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm font-medium transition-colors"
            :class="
              activeTab === item.id
                ? 'bg-tejon-emerald-dark text-white shadow-sm'
                : 'text-slate-200 hover:bg-white/10 hover:text-white'
            "
            @click="emit('select-tab', item.id)"
          >
            <component :is="item.icon" class="h-4 w-4 shrink-0" />
            <span class="truncate">{{ item.label }}</span>
          </button>
        </div>
      </nav>

      <div class="space-y-1 border-t border-white/10 pt-3">
        <p class="px-3 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
          {{ t('nav.sectionSettings') }}
        </p>
        <button
          type="button"
          data-testid="nav-bundle-modal"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-1.5 text-left text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-bundle')"
        >
          <FileArchive class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.bundle') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-ai-settings"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-1.5 text-left text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-ai-settings')"
        >
          <Bot class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.aiSettings') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-vault-passphrase"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-1.5 text-left text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-passphrase')"
        >
          <Lock class="h-4 w-4 shrink-0 text-slate-300" />
          <span class="truncate">
            {{ passphraseEnabled ? t('vault.managePassphraseBtn') : t('nav.protectVault') }}
          </span>
        </button>
        <button
          v-if="passphraseEnabled && vaultUnlocked"
          type="button"
          data-testid="nav-lock-vault"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-1.5 text-left text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('lock-vault')"
        >
          <Lock class="h-4 w-4 shrink-0 text-amber-300" />
          <span class="truncate">{{ t('vault.lockNowBtn') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-updates"
          class="flex w-full items-center justify-between gap-2 rounded-lg px-3 py-1.5 text-left text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-updates')"
        >
          <span class="flex min-w-0 items-center gap-2.5">
            <RefreshCw class="h-4 w-4 shrink-0 text-tejon-emerald" />
            <span class="truncate">{{ t('nav.updates') }}</span>
          </span>
          <span
            v-if="updateAvailable"
            data-testid="nav-updates-badge"
            class="shrink-0 rounded-full bg-tejon-emerald px-1.5 py-0.5 font-mono text-[10px] font-bold text-slate-950"
          >
            {{ availableUpdateVersion ? `v${availableUpdateVersion}` : '!' }}
          </span>
        </button>
      </div>
    </div>

    <div class="mt-4 space-y-2 border-t border-white/10 pt-3">
      <div class="grid grid-cols-2 gap-1.5">
        <button
          type="button"
          data-testid="nav-help-btn"
          :class="
            activeTab === 'help'
              ? 'border-tejon-emerald bg-tejon-emerald text-white font-semibold'
              : 'border-white/10 text-slate-200 hover:bg-white/10 hover:text-white'
          "
          class="flex items-center justify-center gap-1.5 rounded-lg border px-2 py-1.5 text-xs transition-colors"
          @click="emit('open-help')"
        >
          <HelpCircle
            class="h-3.5 w-3.5 shrink-0"
            :class="activeTab === 'help' ? 'text-white' : 'text-tejon-emerald'"
          />
          <span class="truncate">{{ t('nav.help') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-about-btn"
          class="flex items-center justify-center gap-1.5 rounded-lg border border-white/10 px-2 py-1.5 text-xs text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-about')"
        >
          <Info class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.about') }}</span>
        </button>
      </div>

      <div class="flex items-center justify-between gap-2 px-1">
        <label
          for="sidebar-locale-select"
          class="flex items-center gap-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400"
        >
          <Globe class="h-3 w-3 text-tejon-emerald" />
          <span>{{ t('nav.languageLabel') }}</span>
        </label>
        <select
          id="sidebar-locale-select"
          data-testid="locale-selector"
          :value="locale || activeLocale"
          class="rounded-md border border-white/15 bg-slate-900/70 px-2 py-1 text-[11px] text-white focus:border-tejon-emerald focus:outline-none"
          @change="onLocaleChange(($event.target as HTMLSelectElement).value)"
        >
          <option
            v-for="loc in availableLocales || registryLocales"
            :key="loc.code"
            :value="loc.code"
            class="bg-tejon-navy text-white"
          >
            {{ loc.nativeName }}
          </option>
        </select>
      </div>

      <div
        v-if="enterprisePolicy?.active"
        data-testid="sidebar-enterprise-policy-badge"
        class="rounded-lg border border-amber-400/40 bg-amber-500/15 px-2.5 py-2 text-[11px] text-amber-100"
      >
        <div class="flex items-center gap-1.5 font-semibold text-amber-200">
          <ShieldAlert class="h-3.5 w-3.5 shrink-0 text-amber-300" aria-hidden="true" />
          <span class="truncate">
            {{
              enterprisePolicy.organization_name
                ? t('nav.itPolicyOrg', { org: enterprisePolicy.organization_name })
                : t('nav.itPolicyBadge')
            }}
          </span>
        </div>
        <p v-if="enterprisePolicy.warning" class="mt-0.5 text-[10px] leading-snug text-amber-200/90">
          {{ t('nav.itPolicyWarning') }}
        </p>
      </div>

      <div
        data-testid="readonly-shield-indicator"
        class="rounded-lg border border-tejon-emerald/40 bg-tejon-emerald/15 p-2.5 text-[11px]"
      >
        <div class="flex items-center gap-1.5 font-semibold text-emerald-300">
          <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
          <span>{{ t('nav.shieldTitle') }}</span>
        </div>
        <p class="mt-1 leading-snug text-slate-300">
          {{ t('nav.shieldDescBefore') }} <code class="text-emerald-200">DELETE</code> {{ t('nav.shieldDescAfter') }}
        </p>
      </div>

      <div class="flex items-center justify-between px-1 text-[10px] text-slate-400">
        <span class="flex items-center gap-1">
          <Database class="h-3 w-3" />
          {{ t('nav.sqliteLocal') }}
        </span>
        <span :class="vaultUnlocked ? 'text-emerald-300' : 'text-amber-300'">
          {{ vaultUnlocked ? t('nav.vaultUnlocked') : t('nav.vaultLocked') }}
        </span>
      </div>

      <p
        v-if="appVersion"
        data-testid="sidebar-version-badge"
        class="truncate px-1 font-mono text-[10px] text-slate-400"
      >
        {{ appVersion }}
      </p>
    </div>
  </aside>
</template>
