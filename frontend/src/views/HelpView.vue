<script setup lang="ts">
import {
  ArrowUpRight,
  BookOpen,
  Compass,
  HelpCircle,
  Info,
  Keyboard,
  ListChecks,
  Search,
  Wrench,
  X,
  ZoomIn,
} from 'lucide-vue-next'
import { computed, nextTick, ref, watch } from 'vue'
import { useModalA11y } from '../composables/useModalA11y'
import {
  HELP_CAPABILITIES,
  HELP_GLOSSARY,
  HELP_MODULES,
  HELP_PROCESSES,
  HELP_SHORTCUTS,
  HELP_START_CARDS,
  HELP_TASKS,
  HELP_TROUBLESHOOTING,
  type HelpModuleGuide,
} from '../data/helpContent'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'

const appStore = useAppStore()
const { t } = useI18n()

const searchQuery = ref('')
const selectedLetter = ref<string>('ALL')
const lightboxShot = ref<{ src: string; title: string; caption: string } | null>(null)

function normalizeText(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
}

const normalizedQuery = computed(() => normalizeText(searchQuery.value.trim()))

function matchesQuery(...parts: string[]): boolean {
  if (!normalizedQuery.value) return true
  const haystack = normalizeText(parts.join(' '))
  return normalizedQuery.value
    .split(/\s+/)
    .filter(Boolean)
    .every((token) => haystack.includes(token))
}

const filteredStartCards = computed(() =>
  HELP_START_CARDS.filter((c) => matchesQuery(t(c.titleKey), t(c.bodyKey)))
)

const taskGroups = (['start', 'find'] as const).map((group) => ({
  group,
  titleKey: group === 'start' ? ('helpCenter.tasks.groupStart' as const) : ('helpCenter.tasks.groupFind' as const),
  tasks: HELP_TASKS.filter((task) => task.group === group),
}))

const filteredCapabilities = computed(() =>
  HELP_CAPABILITIES.filter((c) =>
    matchesQuery(t(c.nameKey), t(c.whatKey), t(c.sqlKey), t(c.pgKey), t(c.mysqlKey), t(c.limitsKey))
  )
)

const filteredModules = computed(() =>
  HELP_MODULES.filter((m) =>
    matchesQuery(
      t(m.titleKey),
      t(m.badgeKey),
      t(m.summaryKey),
      t(m.captionKey),
      ...m.bulletKeys.map((k) => t(k))
    )
  )
)

const filteredProcesses = computed(() =>
  HELP_PROCESSES.filter((p) =>
    matchesQuery(t(p.titleKey), t(p.goalKey), ...p.stepKeys.map((k) => t(k)))
  )
)

const glossaryLetters = computed(() => {
  const unique = new Set(HELP_GLOSSARY.map((g) => g.letter))
  return Array.from(unique).sort()
})

const filteredGlossary = computed(() =>
  HELP_GLOSSARY.filter((g) => {
    const letterMatch =
      selectedLetter.value === 'ALL' || Boolean(normalizedQuery.value) || g.letter === selectedLetter.value
    return letterMatch && matchesQuery(t(g.termKey), t(g.defKey))
  })
)

const filteredShortcuts = computed(() =>
  HELP_SHORTCUTS.filter((s) => matchesQuery(t(s.keyKey), t(s.descKey)))
)

const filteredTrouble = computed(() =>
  HELP_TROUBLESHOOTING.filter((tr) => matchesQuery(t(tr.questionKey), t(tr.answerKey)))
)

const totalMatches = computed(
  () =>
    filteredStartCards.value.length +
    filteredCapabilities.value.length +
    filteredModules.value.length +
    filteredProcesses.value.length +
    filteredGlossary.value.length +
    filteredShortcuts.value.length +
    filteredTrouble.value.length
)

function scrollToSection(sectionId: string): void {
  const el = document.getElementById(`help-section-${sectionId}`)
  if (el && typeof el.scrollIntoView === 'function') {
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }
}

function openModule(mod: HelpModuleGuide): void {
  if (mod.targetTab) {
    appStore.setActiveTab(mod.targetTab)
  } else if (mod.targetModal === 'bundle') {
    appStore.showBundleModal = true
  } else if (mod.targetModal === 'updates') {
    appStore.showUpdateModal = true
  }
}

function openLightbox(mod: HelpModuleGuide): void {
  if (!mod.screenshot) return
  lightboxShot.value = {
    src: mod.screenshot,
    title: t(mod.titleKey),
    caption: t(mod.captionKey),
  }
}

function closeLightbox(): void {
  lightboxShot.value = null
}

const lightboxRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => Boolean(lightboxShot.value),
  containerRef: lightboxRef,
  onClose: closeLightbox,
})

watch(
  () => appStore.pendingHelpSection,
  async (section) => {
    if (!section) return
    await nextTick()
    scrollToSection(section)
    appStore.consumePendingHelpSection()
  },
  { immediate: true }
)
</script>

<template>
  <div data-testid="help-view" class="mx-auto max-w-6xl space-y-6 pb-12">
    <!-- Header + Instant Search -->
    <header class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
      <p class="text-[11px] font-bold uppercase tracking-wider text-tejon-emerald">
        {{ t('helpCenter.eyebrow') }}
      </p>
      <h1 class="mt-1 text-2xl font-bold tracking-tight text-slate-900">
        {{ t('helpCenter.title') }}
      </h1>
      <p class="mt-1.5 max-w-3xl text-sm text-slate-600">
        {{ t('helpCenter.subtitle') }}
      </p>

      <div class="mt-4 flex flex-wrap items-center gap-3">
        <div class="relative min-w-[200px] flex-1">
          <Search
            class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
            aria-hidden="true"
          />
          <input
            v-model="searchQuery"
            type="search"
            data-testid="help-search-input"
            :placeholder="t('helpCenter.searchPlaceholder')"
            class="w-full rounded-xl border border-slate-300 bg-slate-50 py-2.5 pl-9 pr-9 text-sm text-slate-900 placeholder:text-slate-400 focus:border-tejon-emerald focus:bg-white focus:outline-none focus:ring-2 focus:ring-tejon-emerald/20"
          />
          <button
            v-if="searchQuery"
            type="button"
            data-testid="help-search-clear"
            :aria-label="t('helpCenter.searchClear')"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-md p-1 text-slate-400 hover:bg-slate-200/70 hover:text-slate-700"
            @click="searchQuery = ''"
          >
            <X class="h-3.5 w-3.5" />
          </button>
        </div>

        <span
          v-if="normalizedQuery"
          data-testid="help-search-count"
          class="rounded-full bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-800"
        >
          {{ t('helpCenter.searchResults', { count: totalMatches }) }}
        </span>
      </div>
    </header>

    <!-- Task index: hidden while searching, when the results are the index -->
    <nav
      v-if="!normalizedQuery"
      data-testid="help-task-index"
      :aria-label="t('helpCenter.tasks.title')"
      class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
    >
      <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.tasks.title') }}</h2>
      <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.tasks.lead') }}</p>
      <div class="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
        <div
          v-for="grp in taskGroups"
          :key="grp.group"
          class="rounded-xl border border-slate-200/80 bg-slate-50/70 p-4"
        >
          <h3 class="text-sm font-semibold text-slate-900">{{ t(grp.titleKey) }}</h3>
          <ul class="mt-2 space-y-1">
            <li v-for="task in grp.tasks" :key="task.id">
              <button
                type="button"
                :data-testid="`help-task-${task.id}`"
                class="flex w-full items-start gap-2 rounded-lg px-2 py-1.5 text-left text-xs font-semibold text-emerald-800 hover:bg-emerald-50 hover:text-emerald-900"
                @click="scrollToSection(task.target)"
              >
                <ListChecks class="mt-0.5 h-3.5 w-3.5 shrink-0 text-tejon-emerald" aria-hidden="true" />
                <span>{{ t(task.labelKey) }}</span>
              </button>
            </li>
          </ul>
        </div>
      </div>
    </nav>

    <!-- Main 2-column layout -->
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-[230px_minmax(0,1fr)]">
      <!-- Sticky Sidebar TOC -->
      <aside class="lg:sticky lg:top-6 lg:self-start">
        <nav
          aria-label="Help Center TOC"
          class="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm"
        >
          <p class="px-2 text-[11px] font-bold uppercase tracking-wider text-slate-400">
            {{ t('helpCenter.tocTitle') }}
          </p>
          <ul class="mt-2 space-y-1 text-xs font-medium text-slate-700">
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('start')"
              >
                <Compass class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocStart') }}</span>
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('capabilities')"
              >
                <Info class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocCapabilities') }}</span>
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('modules')"
              >
                <BookOpen class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocModules') }}</span>
              </button>
            </li>
            <li v-for="mod in HELP_MODULES" :key="mod.id" class="pl-5">
              <button
                type="button"
                class="w-full truncate rounded-md px-2 py-1 text-left text-[11px] text-slate-500 hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection(mod.id)"
              >
                {{ t(mod.titleKey) }}
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('processes')"
              >
                <ListChecks class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocProcesses') }}</span>
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('glossary')"
              >
                <HelpCircle class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocGlossary') }}</span>
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('shortcuts')"
              >
                <Keyboard class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocShortcuts') }}</span>
              </button>
            </li>
            <li>
              <button
                type="button"
                class="flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left hover:bg-slate-100 hover:text-slate-900"
                @click="scrollToSection('troubleshooting')"
              >
                <Wrench class="h-3.5 w-3.5 text-tejon-emerald" />
                <span>{{ t('helpCenter.tocTroubleshooting') }}</span>
              </button>
            </li>
          </ul>
        </nav>
      </aside>

      <!-- Main content column -->
      <div class="min-w-0 space-y-8">
        <div
          v-if="normalizedQuery && totalMatches === 0"
          data-testid="help-search-empty"
          class="rounded-2xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-600"
        >
          {{ t('helpCenter.searchEmpty', { query: searchQuery.trim() }) }}
        </div>

        <!-- Section 1: Getting Started -->
        <section
          v-if="filteredStartCards.length > 0"
          id="help-section-start"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.start.title') }}</h2>
          <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.start.lead') }}</p>
          <div class="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
            <article
              v-for="card in filteredStartCards"
              :key="card.id"
              class="rounded-xl border border-slate-200/80 bg-slate-50/70 p-4"
            >
              <h3 class="text-sm font-semibold text-slate-900">{{ t(card.titleKey) }}</h3>
              <p class="mt-1.5 text-xs leading-relaxed text-slate-600">{{ t(card.bodyKey) }}</p>
            </article>
          </div>
        </section>

        <!-- Capabilities and considerations -->
        <section
          v-if="filteredCapabilities.length > 0"
          id="help-section-capabilities"
          data-testid="help-capabilities"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.caps.title') }}</h2>
          <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.caps.lead') }}</p>
          <div class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[760px] border-collapse text-left text-xs">
              <thead>
                <tr class="border-b border-slate-200 text-[11px] uppercase text-slate-500">
                  <th scope="col" class="py-2 pr-3">{{ t('helpCenter.caps.colCap') }}</th>
                  <th scope="col" class="py-2 pr-3">{{ t('helpCenter.caps.colSql') }}</th>
                  <th scope="col" class="py-2 pr-3">{{ t('helpCenter.caps.colPg') }}</th>
                  <th scope="col" class="py-2 pr-3">{{ t('helpCenter.caps.colMysql') }}</th>
                  <th scope="col" class="py-2">{{ t('helpCenter.caps.colLimits') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="cap in filteredCapabilities"
                  :key="cap.id"
                  :data-testid="`help-capability-${cap.id}`"
                  class="border-b border-slate-100 align-top leading-relaxed last:border-b-0"
                >
                  <th scope="row" class="py-2.5 pr-3 font-normal">
                    <span class="block font-semibold text-slate-900">{{ t(cap.nameKey) }}</span>
                    <span class="mt-0.5 block text-slate-600">{{ t(cap.whatKey) }}</span>
                  </th>
                  <td class="py-2.5 pr-3 text-slate-700">{{ t(cap.sqlKey) }}</td>
                  <td class="py-2.5 pr-3 text-slate-700">{{ t(cap.pgKey) }}</td>
                  <td class="py-2.5 pr-3 text-slate-700">{{ t(cap.mysqlKey) }}</td>
                  <td class="py-2.5 text-slate-700">{{ t(cap.limitsKey) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Section 2: 8 Module Guides with Real Screenshots -->
        <section
          v-if="filteredModules.length > 0"
          id="help-section-modules"
          class="space-y-4"
        >
          <div>
            <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.modules.title') }}</h2>
            <p class="mt-0.5 text-sm text-slate-600">{{ t('helpCenter.modules.lead') }}</p>
          </div>

          <article
            v-for="mod in filteredModules"
            :id="`help-section-${mod.id}`"
            :key="mod.id"
            :data-testid="`help-module-${mod.id}`"
            class="overflow-hidden rounded-2xl border border-slate-200 bg-white p-5 shadow-sm"
          >
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div>
                <div class="flex flex-wrap items-center gap-2">
                  <h3 class="text-base font-bold text-slate-900">{{ t(mod.titleKey) }}</h3>
                  <span
                    class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-800"
                  >
                    {{ t(mod.badgeKey) }}
                  </span>
                </div>
                <p class="mt-1 text-sm text-slate-600">{{ t(mod.summaryKey) }}</p>
              </div>
              <button
                type="button"
                :data-testid="`help-goto-${mod.id}`"
                class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:border-tejon-emerald hover:bg-emerald-50 hover:text-emerald-900"
                @click="openModule(mod)"
              >
                <span>{{ t('helpCenter.openModuleBtn') }}</span>
                <ArrowUpRight class="h-3.5 w-3.5" />
              </button>
            </div>

            <div
              class="mt-4 grid grid-cols-1 gap-4"
              :class="mod.screenshot ? 'xl:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)]' : ''"
            >
              <ul class="space-y-2 text-xs leading-relaxed text-slate-700">
                <li
                  v-for="bKey in mod.bulletKeys"
                  :key="bKey"
                  class="flex items-start gap-2 rounded-lg bg-slate-50 px-3 py-2"
                >
                  <span class="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-tejon-emerald" />
                  <span>{{ t(bKey) }}</span>
                </li>
              </ul>

              <figure v-if="mod.screenshot" class="space-y-1.5">
                <button
                  type="button"
                  :data-testid="`help-shot-${mod.id}`"
                  :aria-label="`${t(mod.titleKey)} — ${t('helpCenter.zoomHint')}`"
                  class="group relative block w-full overflow-hidden rounded-xl border border-slate-200 bg-slate-900 text-left shadow-sm focus:outline-none focus:ring-2 focus:ring-tejon-emerald"
                  @click="openLightbox(mod)"
                >
                  <img
                    :src="mod.screenshot"
                    :alt="t(mod.captionKey)"
                    loading="lazy"
                    class="block w-full object-cover transition duration-200 group-hover:scale-[1.01]"
                  />
                  <span
                    class="pointer-events-none absolute bottom-2 right-2 inline-flex items-center gap-1 rounded-full bg-slate-900/85 px-2.5 py-1 text-[11px] font-medium text-white opacity-90 shadow"
                  >
                    <ZoomIn class="h-3 w-3 text-tejon-emerald" />
                    {{ t('helpCenter.zoomHint') }}
                  </span>
                </button>
                <figcaption class="text-[11px] text-slate-500">
                  {{ t(mod.captionKey) }}
                </figcaption>
              </figure>
            </div>
          </article>
        </section>

        <!-- Section 3: Step-by-step Processes -->
        <section
          v-if="filteredProcesses.length > 0"
          id="help-section-processes"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.processes.title') }}</h2>
          <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.processes.lead') }}</p>

          <div class="mt-4 space-y-4">
            <article
              v-for="proc in filteredProcesses"
              :id="`help-section-${proc.id}`"
              :key="proc.id"
              :data-testid="`help-process-${proc.id}`"
              class="rounded-xl border border-slate-200 bg-slate-50/70 p-4"
            >
              <h3 class="text-sm font-bold text-slate-900">{{ t(proc.titleKey) }}</h3>
              <p class="mt-0.5 text-xs font-medium text-emerald-800">{{ t(proc.goalKey) }}</p>
              <ol class="mt-3 space-y-2 text-xs text-slate-700">
                <li
                  v-for="(sKey, idx) in proc.stepKeys"
                  :key="sKey"
                  class="flex items-start gap-2.5"
                >
                  <span
                    class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-tejon-navy text-[11px] font-bold text-white"
                  >
                    {{ idx + 1 }}
                  </span>
                  <span class="pt-0.5 leading-relaxed">{{ t(sKey) }}</span>
                </li>
              </ol>
            </article>
          </div>
        </section>

        <!-- Section 4: Glossary A-Z -->
        <section
          v-if="filteredGlossary.length > 0"
          id="help-section-glossary"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <div class="flex flex-wrap items-end justify-between gap-3">
            <div>
              <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.glossary.title') }}</h2>
              <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.glossary.lead') }}</p>
            </div>
            <div
              role="group"
              :aria-label="t('helpCenter.glossaryFilterLabel')"
              class="flex flex-wrap gap-1"
            >
              <button
                type="button"
                class="rounded-md px-2 py-1 text-[11px] font-semibold transition"
                :class="
                  selectedLetter === 'ALL'
                    ? 'bg-tejon-navy text-white'
                    : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
                "
                @click="selectedLetter = 'ALL'"
              >
                {{ t('helpCenter.glossaryAll') }}
              </button>
              <button
                v-for="letter in glossaryLetters"
                :key="letter"
                type="button"
                class="rounded-md px-2 py-1 text-[11px] font-semibold transition"
                :class="
                  selectedLetter === letter
                    ? 'bg-tejon-navy text-white'
                    : 'bg-slate-100 text-slate-600 hover:bg-slate-200'
                "
                @click="selectedLetter = letter"
              >
                {{ letter }}
              </button>
            </div>
          </div>

          <dl class="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
            <div
              v-for="item in filteredGlossary"
              :key="item.id"
              data-testid="help-glossary-item"
              class="rounded-xl border border-slate-200/80 bg-slate-50/70 p-3.5"
            >
              <dt class="text-xs font-bold text-slate-900">{{ t(item.termKey) }}</dt>
              <dd class="mt-1 text-xs leading-relaxed text-slate-600">{{ t(item.defKey) }}</dd>
            </div>
          </dl>
        </section>

        <!-- Section 5: Keyboard Shortcuts -->
        <section
          v-if="filteredShortcuts.length > 0"
          id="help-section-shortcuts"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.shortcuts.title') }}</h2>
          <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.shortcuts.lead') }}</p>
          <div class="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2">
            <div
              v-for="sc in filteredShortcuts"
              :key="sc.id"
              class="flex items-center justify-between gap-3 rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5"
            >
              <span class="text-xs text-slate-700">{{ t(sc.descKey) }}</span>
              <kbd
                class="shrink-0 rounded-md border border-slate-300 bg-white px-2 py-1 font-mono text-[11px] font-semibold text-slate-800 shadow-xs"
              >
                {{ t(sc.keyKey) }}
              </kbd>
            </div>
          </div>
        </section>

        <!-- Section 6: Troubleshooting -->
        <section
          v-if="filteredTrouble.length > 0"
          id="help-section-troubleshooting"
          class="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm"
        >
          <h2 class="text-lg font-bold text-slate-900">{{ t('helpCenter.trouble.title') }}</h2>
          <p class="mt-1 text-sm text-slate-600">{{ t('helpCenter.trouble.lead') }}</p>
          <div class="mt-4 space-y-2.5">
            <details
              v-for="item in filteredTrouble"
              :key="item.id"
              class="rounded-xl border border-slate-200 bg-slate-50/60 p-3.5 open:bg-white"
            >
              <summary class="cursor-pointer text-xs font-bold text-slate-900">
                {{ t(item.questionKey) }}
              </summary>
              <p class="mt-2 text-xs leading-relaxed text-slate-600">
                {{ t(item.answerKey) }}
              </p>
            </details>
          </div>
        </section>
      </div>
    </div>

    <!-- Screenshot Lightbox -->
    <div
      v-if="lightboxShot"
      role="dialog"
      aria-modal="true"
      :aria-label="t('helpCenter.lightboxAria')"
      data-testid="help-lightbox"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4"
      @click.self="closeLightbox"
    >
      <div ref="lightboxRef" tabindex="-1" class="max-h-[92vh] w-full max-w-5xl overflow-hidden rounded-2xl border border-white/15 bg-slate-900 shadow-2xl">
        <div class="flex items-center justify-between border-b border-white/10 px-4 py-3 text-white">
          <p class="truncate text-sm font-semibold">{{ lightboxShot.title }}</p>
          <button
            type="button"
            data-testid="help-lightbox-close"
            :aria-label="t('helpCenter.lightboxClose')"
            class="rounded-lg p-1.5 text-slate-300 hover:bg-white/10 hover:text-white"
            @click="closeLightbox"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <div class="max-h-[76vh] overflow-auto bg-slate-950 p-3">
          <img
            :src="lightboxShot.src"
            :alt="lightboxShot.caption"
            class="mx-auto max-h-[72vh] w-auto rounded-lg object-contain"
          />
        </div>
        <p class="border-t border-white/10 px-4 py-2.5 text-xs text-slate-300">
          {{ lightboxShot.caption }}
        </p>
      </div>
    </div>
  </div>
</template>
