<script setup lang="ts">
import { computed } from 'vue'
import {
  Bot,
  Database,
  FileArchive,
  FileCode2,
  Globe,
  HelpCircle,
  Info,
  Lock,
  Network,
  Search,
  Server,
  ShieldCheck,
  Sparkles,
} from 'lucide-vue-next'
import iconUrl from '../assets/tejonmap-icon.png'
import { useI18n, type LocaleDefinition } from '../i18n'
import type { NavTab } from '../stores/app'

defineProps<{
  activeTab: NavTab
  vaultUnlocked: boolean
  passphraseEnabled: boolean
  appVersion?: string
  locale?: string
  availableLocales?: LocaleDefinition[]
}>()

const emit = defineEmits<{
  (e: 'select-tab', tab: NavTab): void
  (e: 'select-locale', code: string): void
  (e: 'open-bundle'): void
  (e: 'open-ai-settings'): void
  (e: 'open-passphrase'): void
  (e: 'open-help'): void
  (e: 'open-about'): void
}>()

const { locale: activeLocale, availableLocales: registryLocales, setLocale: applyLocalLocale, t } = useI18n()

const navItems = computed<Array<{ id: NavTab; label: string; icon: typeof Server }>>(() => [
  { id: 'map', label: t('nav.map'), icon: Network },
  { id: 'explorer', label: t('nav.explorer'), icon: Search },
  { id: 'queries', label: t('nav.queries'), icon: FileCode2 },
  { id: 'servers', label: t('nav.servers'), icon: Server },
  { id: 'context', label: t('nav.context'), icon: Sparkles },
])

function onLocaleChange(code: string): void {
  applyLocalLocale(code)
  emit('select-locale', code)
}
</script>

<template>
  <aside class="flex w-64 shrink-0 flex-col justify-between bg-tejon-navy px-4 py-5 text-white">
    <div class="space-y-6">
      <div class="flex items-center gap-3 border-b border-white/10 pb-4">
        <img
          :src="iconUrl"
          alt="TejonMap logo"
          class="h-10 w-10 rounded-lg border border-tejon-emerald/40 bg-white object-contain p-1"
        />
        <div class="min-w-0">
          <h1 class="truncate text-lg font-semibold tracking-tight text-white">TejonMap</h1>
          <p class="truncate text-xs text-slate-300">{{ t('app.subtitle') }}</p>
        </div>
      </div>

      <nav :aria-label="t('nav.ariaLabel')" class="space-y-1">
        <button
          v-for="item in navItems"
          :key="item.id"
          type="button"
          :data-testid="`nav-${item.id}`"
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
      </nav>

      <div class="space-y-1 border-t border-white/10 pt-4">
        <p class="px-3 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
          {{ t('nav.toolsSection') }}
        </p>
        <button
          type="button"
          data-testid="nav-bundle-modal"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-bundle')"
        >
          <FileArchive class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.bundle') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-ai-settings"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-ai-settings')"
        >
          <Bot class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.aiSettings') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-vault-passphrase"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-passphrase')"
        >
          <Lock class="h-4 w-4 shrink-0 text-slate-300" />
          <span class="truncate">
            {{ passphraseEnabled ? t('nav.vaultProtected') : t('nav.protectVault') }}
          </span>
        </button>
        <button
          type="button"
          data-testid="nav-help-btn"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-help')"
        >
          <HelpCircle class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.help') }}</span>
        </button>
        <button
          type="button"
          data-testid="nav-about-btn"
          class="flex w-full items-center gap-2.5 rounded-lg px-3 py-2 text-left text-sm text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-about')"
        >
          <Info class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.about') }}</span>
        </button>

        <div class="px-3 pt-2">
          <label
            for="sidebar-locale-select"
            class="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400"
          >
            <Globe class="h-3 w-3 text-tejon-emerald" />
            <span>{{ t('nav.languageLabel') }}</span>
          </label>
          <select
            id="sidebar-locale-select"
            data-testid="locale-selector"
            :value="locale || activeLocale"
            class="mt-1 w-full rounded-md border border-white/15 bg-slate-900/70 px-2.5 py-1.5 text-xs text-white focus:border-tejon-emerald focus:outline-none"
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
      </div>
    </div>

    <div class="space-y-2 border-t border-white/10 pt-4">
      <div
        data-testid="readonly-shield-indicator"
        class="rounded-lg border border-tejon-emerald/40 bg-tejon-emerald/15 p-3 text-xs"
      >
        <div class="flex items-center gap-2 font-semibold text-emerald-300">
          <ShieldCheck class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <span>{{ t('nav.shieldTitle') }}</span>
        </div>
        <p class="mt-1 leading-relaxed text-slate-300">
          {{ t('nav.shieldDescBefore') }} <code class="text-emerald-200">DELETE</code> {{ t('nav.shieldDescAfter') }}
        </p>
      </div>

      <div class="flex items-center justify-between px-1 text-[11px] text-slate-400">
        <span class="flex items-center gap-1">
          <Database class="h-3.5 w-3.5" />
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
