<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  BookOpen,
  Bot,
  ChevronRight,
  Database,
  FileArchive,
  FileBarChart2,
  FileCode2,
  HelpCircle,
  History,
  Info,
  Layers,
  Lock,
  MoreHorizontal,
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
import { computeVisibleNavCount } from '../utils/sidebarOverflow'

interface NavItem {
  id: NavTab
  group: 'catalog' | 'knowledge'
  label: string
  icon: typeof Server
}

const props = defineProps<{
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

const allNavItems = computed<NavItem[]>(() => [
  { id: 'servers', group: 'catalog', label: t('nav.servers'), icon: Server },
  { id: 'map', group: 'catalog', label: t('nav.map'), icon: Network },
  { id: 'explorer', group: 'catalog', label: t('nav.explorer'), icon: Search },
  { id: 'access', group: 'catalog', label: t('nav.access'), icon: UserCheck },
  { id: 'applications', group: 'knowledge', label: t('nav.applications'), icon: Layers },
  { id: 'logbook', group: 'knowledge', label: t('nav.logbook'), icon: BookOpen },
  { id: 'history', group: 'knowledge', label: t('nav.history'), icon: History },
  { id: 'queries', group: 'knowledge', label: t('nav.queries'), icon: FileCode2 },
  { id: 'context', group: 'knowledge', label: t('nav.context'), icon: Sparkles },
  { id: 'reports', group: 'knowledge', label: t('nav.reports'), icon: FileBarChart2 },
])

const navContainerRef = ref<HTMLElement | null>(null)
const moreBtnRef = ref<HTMLButtonElement | null>(null)
const moreMenuRef = ref<HTMLElement | null>(null)
const navHeight = ref(0)
const moreOpen = ref(false)
const moreMenuTop = ref(160)

let resizeObserver: ResizeObserver | null = null

const visibleCount = computed(() => computeVisibleNavCount(allNavItems.value.length, navHeight.value))
const visibleItems = computed(() => allNavItems.value.slice(0, visibleCount.value))
const overflowItems = computed(() => allNavItems.value.slice(visibleCount.value))

const visibleCatalogItems = computed(() => visibleItems.value.filter((i) => i.group === 'catalog'))
const visibleKnowledgeItems = computed(() => visibleItems.value.filter((i) => i.group === 'knowledge'))
const overflowHasActiveTab = computed(() => overflowItems.value.some((i) => i.id === props.activeTab))

const shieldTooltip = computed(
  () => `${t('nav.shieldDescBefore')} DELETE ${t('nav.shieldDescAfter')}`
)

watch(overflowItems, (items) => {
  if (items.length === 0) moreOpen.value = false
})

function updateMoreMenuPosition(): void {
  const btn = moreBtnRef.value
  if (!btn || typeof window === 'undefined') return
  const rect = btn.getBoundingClientRect()
  const approxHeight = Math.max(120, overflowItems.value.length * 36 + 24)
  moreMenuTop.value = Math.max(12, Math.min(rect.top, window.innerHeight - approxHeight - 12))
}

function toggleMoreMenu(): void {
  if (moreOpen.value) {
    moreOpen.value = false
    return
  }
  updateMoreMenuPosition()
  moreOpen.value = true
}

function selectOverflowTab(tab: NavTab): void {
  moreOpen.value = false
  emit('select-tab', tab)
}

function handleDocumentPointerDown(evt: MouseEvent): void {
  if (!moreOpen.value) return
  const target = evt.target as Node | null
  if (!target) return
  if (moreBtnRef.value?.contains(target) || moreMenuRef.value?.contains(target)) return
  moreOpen.value = false
}

function handleDocumentKeydown(evt: KeyboardEvent): void {
  if (evt.key === 'Escape' && moreOpen.value) {
    moreOpen.value = false
  }
}

function handleWindowBlur(): void {
  if (moreOpen.value) {
    moreOpen.value = false
  }
}

onMounted(() => {
  const el = navContainerRef.value
  if (el) {
    navHeight.value = el.clientHeight
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver((entries) => {
        const next = entries[0]?.contentRect?.height ?? el.clientHeight
        navHeight.value = next
      })
      resizeObserver.observe(el)
    }
  }
  if (typeof document !== 'undefined') {
    document.addEventListener('mousedown', handleDocumentPointerDown)
    document.addEventListener('keydown', handleDocumentKeydown)
  }
  if (typeof window !== 'undefined') {
    window.addEventListener('blur', handleWindowBlur)
  }
})

onUnmounted(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  if (typeof document !== 'undefined') {
    document.removeEventListener('mousedown', handleDocumentPointerDown)
    document.removeEventListener('keydown', handleDocumentKeydown)
  }
  if (typeof window !== 'undefined') {
    window.removeEventListener('blur', handleWindowBlur)
  }
})

function onLocaleChange(code: string): void {
  applyLocalLocale(code)
  emit('select-locale', code)
}
</script>

<template>
  <aside
    data-testid="sidebar-nav"
    class="sticky top-0 flex h-screen w-64 shrink-0 flex-col justify-between overflow-hidden bg-tejon-navy px-3 py-2.5 text-white"
  >
    <div class="shrink-0 space-y-2">
      <div class="flex items-center justify-between gap-2 border-b border-white/10 pb-2">
        <div class="flex min-w-0 items-center gap-2.5">
          <img
            :src="iconUrl"
            alt="TejonMap logo"
            class="h-8 w-8 shrink-0 rounded-lg border border-tejon-emerald/40 bg-white object-contain p-0.5"
          />
          <div class="min-w-0">
            <h1 class="truncate text-sm font-semibold leading-tight tracking-tight text-white">TejonMap</h1>
            <p
              v-if="appVersion"
              data-testid="sidebar-version-badge"
              class="truncate font-mono text-[10px] leading-tight text-slate-400"
            >
              {{ appVersion }}
            </p>
            <p v-else class="truncate text-[10px] leading-tight text-slate-300">{{ t('app.subtitle') }}</p>
          </div>
        </div>

        <select
          id="sidebar-locale-select"
          data-testid="locale-selector"
          :aria-label="t('nav.languageLabel')"
          :title="t('nav.languageLabel')"
          :value="locale || activeLocale"
          class="shrink-0 rounded-md border border-white/15 bg-slate-900/70 px-1.5 py-1 text-[10px] font-semibold text-white focus:border-tejon-emerald focus:outline-none"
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
    </div>

    <nav
      ref="navContainerRef"
      :aria-label="t('nav.ariaLabel')"
      class="min-h-0 flex-1 overflow-hidden py-2"
    >
      <div class="space-y-2">
        <div v-if="visibleCatalogItems.length > 0" class="space-y-0.5">
          <p class="px-2.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            {{ t('nav.sectionCatalog') }}
          </p>
          <button
            v-for="item in visibleCatalogItems"
            :key="item.id"
            type="button"
            :data-testid="`nav-${item.id}`"
            :aria-current="activeTab === item.id ? 'page' : undefined"
            class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] font-medium transition-colors"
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

        <div v-if="visibleKnowledgeItems.length > 0" class="space-y-0.5 border-t border-white/10 pt-2">
          <p class="px-2.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            {{ t('nav.sectionKnowledge') }}
          </p>
          <button
            v-for="item in visibleKnowledgeItems"
            :key="item.id"
            type="button"
            :data-testid="`nav-${item.id}`"
            :aria-current="activeTab === item.id ? 'page' : undefined"
            class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] font-medium transition-colors"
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

        <div v-if="overflowItems.length > 0" class="border-t border-white/10 pt-1.5">
          <button
            ref="moreBtnRef"
            type="button"
            data-testid="nav-more-btn"
            :aria-expanded="moreOpen"
            :aria-label="t('nav.moreModulesAria')"
            class="flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] font-medium transition-colors"
            :class="
              overflowHasActiveTab || moreOpen
                ? 'bg-tejon-emerald-dark text-white shadow-sm'
                : 'text-slate-200 hover:bg-white/10 hover:text-white'
            "
            @click="toggleMoreMenu"
          >
            <span class="flex min-w-0 items-center gap-2">
              <MoreHorizontal class="h-4 w-4 shrink-0" />
              <span class="truncate">{{ t('nav.moreModules', { count: overflowItems.length }) }}</span>
            </span>
            <ChevronRight class="h-3.5 w-3.5 shrink-0" />
          </button>
        </div>
      </div>
    </nav>

    <Teleport to="body">
      <div
        v-if="moreOpen && overflowItems.length > 0"
        ref="moreMenuRef"
        data-testid="nav-more-menu"
        role="menu"
        class="fixed left-[16.25rem] z-50 w-56 space-y-1 rounded-xl border border-white/15 bg-tejon-navy p-2 text-white shadow-xl"
        :style="{ top: `${moreMenuTop}px` }"
      >
        <button
          v-for="item in overflowItems"
          :key="item.id"
          type="button"
          role="menuitem"
          :data-testid="`nav-${item.id}`"
          :aria-current="activeTab === item.id ? 'page' : undefined"
          class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-[13px] font-medium transition-colors"
          :class="
            activeTab === item.id
              ? 'bg-tejon-emerald-dark text-white shadow-sm'
              : 'text-slate-200 hover:bg-white/10 hover:text-white'
          "
          @click="selectOverflowTab(item.id)"
        >
          <component :is="item.icon" class="h-4 w-4 shrink-0" />
          <span class="truncate">{{ item.label }}</span>
        </button>
      </div>
    </Teleport>

    <div class="shrink-0 space-y-1.5 border-t border-white/10 pt-2">
      <p class="px-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
        {{ t('nav.sectionSettings') }}
      </p>

      <div class="grid grid-cols-2 gap-1">
        <button
          type="button"
          data-testid="nav-bundle-modal"
          :title="t('nav.bundle')"
          class="flex items-center gap-1.5 rounded-lg border border-white/10 px-2 py-1.5 text-left text-[11px] text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-bundle')"
        >
          <FileArchive class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.bundle') }}</span>
        </button>

        <button
          type="button"
          data-testid="nav-ai-settings"
          :title="t('nav.aiSettings')"
          class="flex items-center gap-1.5 rounded-lg border border-white/10 px-2 py-1.5 text-left text-[11px] text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-ai-settings')"
        >
          <Bot class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.aiSettings') }}</span>
        </button>

        <button
          type="button"
          data-testid="nav-vault-passphrase"
          :title="passphraseEnabled ? t('vault.managePassphraseBtn') : t('nav.protectVault')"
          class="flex items-center gap-1.5 rounded-lg border border-white/10 px-2 py-1.5 text-left text-[11px] text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-passphrase')"
        >
          <Lock class="h-3.5 w-3.5 shrink-0 text-slate-300" />
          <span class="truncate">
            {{ passphraseEnabled ? t('vault.managePassphraseBtn') : t('nav.protectVault') }}
          </span>
        </button>

        <button
          type="button"
          data-testid="nav-updates"
          :title="t('nav.updates')"
          class="flex items-center justify-between gap-1 rounded-lg border border-white/10 px-2 py-1.5 text-left text-[11px] text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-updates')"
        >
          <span class="flex min-w-0 items-center gap-1.5">
            <RefreshCw class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
            <span class="truncate">{{ t('nav.updates') }}</span>
          </span>
          <span
            v-if="updateAvailable"
            data-testid="nav-updates-badge"
            class="shrink-0 rounded-full bg-tejon-emerald px-1 py-0.2 font-mono text-[9px] font-bold text-slate-950"
          >
            {{ availableUpdateVersion ? `v${availableUpdateVersion}` : '!' }}
          </span>
        </button>

        <button
          type="button"
          data-testid="nav-help-btn"
          :title="t('nav.help')"
          :class="
            activeTab === 'help'
              ? 'border-tejon-emerald bg-tejon-emerald text-white font-semibold'
              : 'border-white/10 text-slate-200 hover:bg-white/10 hover:text-white'
          "
          class="flex items-center gap-1.5 rounded-lg border px-2 py-1.5 text-left text-[11px] transition-colors"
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
          :title="t('nav.about')"
          class="flex items-center gap-1.5 rounded-lg border border-white/10 px-2 py-1.5 text-left text-[11px] text-slate-200 transition-colors hover:bg-white/10 hover:text-white"
          @click="emit('open-about')"
        >
          <Info class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
          <span class="truncate">{{ t('nav.about') }}</span>
        </button>
      </div>

      <button
        v-if="passphraseEnabled && vaultUnlocked"
        type="button"
        data-testid="nav-lock-vault"
        class="flex w-full items-center justify-center gap-1.5 rounded-lg border border-amber-400/30 bg-amber-500/10 px-2 py-1 text-[11px] font-medium text-amber-200 transition-colors hover:bg-amber-500/20"
        @click="emit('lock-vault')"
      >
        <Lock class="h-3.5 w-3.5 shrink-0 text-amber-300" />
        <span class="truncate">{{ t('vault.lockNowBtn') }}</span>
      </button>

      <div
        v-if="enterprisePolicy?.active"
        data-testid="sidebar-enterprise-policy-badge"
        :title="enterprisePolicy.warning ? t('nav.itPolicyWarning') : undefined"
        class="flex items-center gap-1.5 rounded-lg border border-amber-400/40 bg-amber-500/15 px-2 py-1 text-[10px] font-semibold text-amber-200"
      >
        <ShieldAlert class="h-3.5 w-3.5 shrink-0 text-amber-300" aria-hidden="true" />
        <span class="truncate">
          {{
            enterprisePolicy.organization_name
              ? t('nav.itPolicyOrg', { org: enterprisePolicy.organization_name })
              : t('nav.itPolicyBadge')
          }}
        </span>
      </div>

      <div
        data-testid="readonly-shield-indicator"
        :title="shieldTooltip"
        class="flex items-center gap-1.5 rounded-lg border border-tejon-emerald/40 bg-tejon-emerald/15 px-2 py-1.5 text-[11px] font-semibold text-emerald-300"
      >
        <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
        <span class="truncate">{{ t('nav.shieldTitle') }}</span>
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
    </div>
  </aside>
</template>
