<script setup lang="ts">
import {
  AlertOctagon,
  AlertTriangle,
  AppWindow,
  Check,
  CheckCircle2,
  Code2,
  Copy,
  Download,
  GitFork,
  Info,
  Layers,
  Search,
  ShieldCheck,
  Sparkles,
  Table2,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import type { DiffReport, RoutineDiff } from '../types/api'

const PAGE_SIZE = 50

const props = defineProps<{
  report: DiffReport
  exporting?: boolean
}>()

const emit = defineEmits<{
  (e: 'export', format: 'markdown' | 'html' | 'json'): void
  (e: 'send-to-ai'): void
}>()

const { t } = useI18n()
const appStore = useAppStore()

function appCritClass(crit: string): string {
  switch (crit) {
    case 'critical':
      return 'border-red-300 bg-red-50 text-red-900'
    case 'high':
      return 'border-amber-300 bg-amber-50 text-amber-900'
    default:
      return 'border-indigo-200 bg-indigo-50 text-indigo-900'
  }
}

function impactedScopeLabel(scope: string): string {
  if (scope === 'direct') return t('history.impactedScope_direct')
  if (scope === 'database') return t('history.impactedScope_database')
  if (scope === 'server') return t('history.impactedScope_server')
  return scope
}

type DiffTab = 'objects' | 'fks' | 'routines' | 'permissions'
const activeTab = ref<DiffTab>('objects')
const severityFilter = ref<'' | 'breaking' | 'warning' | 'info'>('')
const changeFilter = ref<'' | 'removed' | 'modified' | 'added'>('')
const searchQuery = ref('')
const visibleLimit = ref(PAGE_SIZE)
const copiedRoutineKey = ref('')

watch(
  () => props.report.generated_at,
  () => {
    severityFilter.value = ''
    changeFilter.value = ''
    searchQuery.value = ''
    visibleLimit.value = PAGE_SIZE
    if (props.report.objects.length > 0) activeTab.value = 'objects'
    else if (props.report.routines.length > 0) activeTab.value = 'routines'
    else if (props.report.foreign_keys.length > 0) activeTab.value = 'fks'
    else if (props.report.permissions.length + props.report.role_memberships.length > 0)
      activeTab.value = 'permissions'
    else activeTab.value = 'objects'
  },
  { immediate: true }
)

watch([activeTab, severityFilter, changeFilter, searchQuery], () => {
  visibleLimit.value = PAGE_SIZE
})

function severityBadgeClass(sev: string): string {
  if (sev === 'breaking') return 'border-red-300 bg-red-50 text-red-800'
  if (sev === 'warning') return 'border-amber-300 bg-amber-50 text-amber-900'
  return 'border-sky-300 bg-sky-50 text-sky-900'
}

function changeBadgeClass(ch: string): string {
  if (ch === 'removed') return 'bg-red-100 text-red-800'
  if (ch === 'added') return 'bg-emerald-100 text-emerald-800'
  return 'bg-amber-100 text-amber-900'
}

function translateReason(code: string): string {
  const key = `history.reason_${code}`
  const translated = t(key as never)
  return translated === key ? code : translated
}

function matchesCommon(sev: string, ch: string, text: string): boolean {
  if (severityFilter.value && sev !== severityFilter.value) return false
  if (changeFilter.value && ch !== changeFilter.value) return false
  const q = searchQuery.value.trim().toLowerCase()
  if (q && !text.toLowerCase().includes(q)) return false
  return true
}

const filteredObjects = computed(() =>
  props.report.objects.filter((o) =>
    matchesCommon(
      o.severity,
      o.change,
      `${o.key} ${o.object_type} ${o.column_diffs.map((c) => c.column_name).join(' ')}`
    )
  )
)

const filteredFKs = computed(() =>
  props.report.foreign_keys.filter((fk) =>
    matchesCommon(fk.severity, fk.change, `${fk.key} ${fk.constraint_name}`)
  )
)

const filteredRoutines = computed(() =>
  props.report.routines.filter((r) =>
    matchesCommon(r.severity, r.change, `${r.key} ${r.routine_type} ${r.signature_before || ''} ${r.signature_after || ''}`)
  )
)

const filteredPermissions = computed(() =>
  props.report.permissions.filter((p) =>
    matchesCommon(
      p.severity,
      p.change,
      `${p.principal_name} ${p.scope_type} ${p.object_name} ${p.permission_name} ${p.state_before || ''} ${p.state_after || ''}`
    )
  )
)

const filteredMemberships = computed(() =>
  props.report.role_memberships.filter((m) =>
    matchesCommon(m.severity, m.change, `${m.member_name} ${m.role_name} ${m.scope}`)
  )
)

const hasCollisionNote = computed(() =>
  props.report.notes?.includes('schema_name_collision_when_ignored')
)
const hasViewDefNotComparedNote = computed(() =>
  props.report.notes?.includes('view_definitions_not_compared')
)

const copyError = ref<string | null>(null)
async function copyHunk(rt: RoutineDiff): Promise<void> {
  copyError.value = null
  const text = rt.hunks
    .map((l) => `${l.kind === 'add' ? '+' : l.kind === 'remove' ? '-' : ' '} ${l.text}`)
    .join('\n')
  try {
    if (!navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(text)
    copiedRoutineKey.value = rt.key
    setTimeout(() => {
      if (copiedRoutineKey.value === rt.key) copiedRoutineKey.value = ''
    }, 1500)
  } catch {
    copyError.value = t('common.clipboardCopyFailed')
  }
}

function toggleSeverityKpi(sev: 'breaking' | 'warning' | 'info' | ''): void {
  severityFilter.value = severityFilter.value === sev ? '' : sev
}
</script>

<template>
  <section data-testid="baseline-diff-report" class="space-y-4">
    <p v-if="copyError" role="alert" data-testid="diff-copy-error" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700">
      {{ copyError }}
    </p>
    <!-- Export & AI actions toolbar -->
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-xs shadow-xs">
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="font-semibold text-slate-600">{{ t('history.exportLabel') }}</span>
        <button
          type="button"
          data-testid="diff-export-md"
          :disabled="exporting"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('export', 'markdown')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('history.exportMdBtn') }}
        </button>
        <button
          type="button"
          data-testid="diff-export-html"
          :disabled="exporting"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('export', 'html')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('history.exportHtmlBtn') }}
        </button>
        <button
          type="button"
          data-testid="diff-export-json"
          :disabled="exporting"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('export', 'json')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('history.exportJsonBtn') }}
        </button>
      </div>

      <button
        type="button"
        data-testid="diff-send-ai-btn"
        :disabled="exporting"
        class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1 font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        @click="emit('send-to-ai')"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {{ t('history.sendToAiBtn') }}
      </button>
    </div>

    <!-- Cross-DB / Cross-engine / Collision / View-definition notices -->
    <div
      v-if="report.summary.cross_database || report.summary.cross_engine || hasCollisionNote || hasViewDefNotComparedNote"
      class="space-y-2 text-xs"
    >
      <div
        v-if="report.summary.cross_database"
        data-testid="diff-cross-db-badge"
        class="flex items-center gap-2 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 font-semibold text-indigo-950"
      >
        <Layers class="h-4 w-4 shrink-0 text-indigo-600" />
        <span>
          {{
            t('history.diffCrossDbBadge', {
              left: `${report.left.server_name}/${report.left.database_name}`,
              right: `${report.right.server_name}/${report.right.database_name}`,
            })
          }}
        </span>
      </div>
      <p
        v-if="report.summary.cross_engine"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-amber-950"
      >
        {{
          t('history.diffCrossEngineNotice', {
            leftEngine: String(report.left.engine).toUpperCase(),
            rightEngine: String(report.right.engine).toUpperCase(),
          })
        }}
      </p>
      <p
        v-if="hasCollisionNote"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-amber-950"
      >
        {{ t('history.diffCollisionNotice') }}
      </p>
      <p
        v-if="hasViewDefNotComparedNote"
        data-testid="diff-view-def-notice"
        class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-amber-950"
      >
        {{ t('history.diffViewDefNotComparedNotice') }}
      </p>
    </div>

    <!-- Zero changes banner -->
    <div
      v-if="report.summary.total_changes === 0"
      data-testid="diff-no-changes"
      class="flex items-start gap-3 rounded-xl border border-emerald-200 bg-emerald-50/80 p-4 text-xs text-emerald-950"
    >
      <CheckCircle2 class="mt-0.5 h-5 w-5 shrink-0 text-emerald-600" />
      <div class="space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-sm font-bold">{{ t('history.diffNoChangesTitle') }}</h3>
          <span
            v-if="report.summary.same_schema_hash"
            class="rounded border border-emerald-300 bg-white px-2 py-0.5 text-[10px] font-bold text-emerald-800"
          >
            {{ t('history.diffSameHashBadge') }}
          </span>
        </div>
        <p>
          {{
            t('history.diffNoChangesBody', {
              objects: report.summary.objects_unchanged,
              routines: report.summary.routines_unchanged,
            })
          }}
        </p>
      </div>
    </div>

    <template v-else>
      <!-- KPI cards (clickable severity filter) -->
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <button
          type="button"
          data-testid="kpi-total"
          class="rounded-xl border p-3 text-left transition"
          :class="severityFilter === '' ? 'border-tejon-navy bg-slate-50 ring-1 ring-tejon-navy' : 'border-slate-200 bg-white hover:bg-slate-50'"
          @click="toggleSeverityKpi('')"
        >
          <p class="text-[11px] font-semibold text-slate-500">{{ t('history.kpiTotal') }}</p>
          <p class="mt-0.5 text-xl font-bold text-tejon-navy">{{ report.summary.total_changes }}</p>
        </button>

        <button
          type="button"
          data-testid="kpi-breaking"
          class="rounded-xl border p-3 text-left transition"
          :class="severityFilter === 'breaking' ? 'border-red-500 bg-red-50 ring-1 ring-red-500' : 'border-red-200 bg-white hover:bg-red-50/50'"
          @click="toggleSeverityKpi('breaking')"
        >
          <p class="flex items-center gap-1 text-[11px] font-semibold text-red-700">
            <AlertOctagon class="h-3.5 w-3.5" />
            {{ t('history.kpiBreaking') }}
          </p>
          <p class="mt-0.5 text-xl font-bold text-red-700">{{ report.summary.breaking_count }}</p>
        </button>

        <button
          type="button"
          data-testid="kpi-warning"
          class="rounded-xl border p-3 text-left transition"
          :class="severityFilter === 'warning' ? 'border-amber-500 bg-amber-50 ring-1 ring-amber-500' : 'border-amber-200 bg-white hover:bg-amber-50/50'"
          @click="toggleSeverityKpi('warning')"
        >
          <p class="flex items-center gap-1 text-[11px] font-semibold text-amber-800">
            <AlertTriangle class="h-3.5 w-3.5" />
            {{ t('history.kpiWarning') }}
          </p>
          <p class="mt-0.5 text-xl font-bold text-amber-800">{{ report.summary.warning_count }}</p>
        </button>

        <button
          type="button"
          data-testid="kpi-info"
          class="rounded-xl border p-3 text-left transition"
          :class="severityFilter === 'info' ? 'border-sky-500 bg-sky-50 ring-1 ring-sky-500' : 'border-sky-200 bg-white hover:bg-sky-50/50'"
          @click="toggleSeverityKpi('info')"
        >
          <p class="flex items-center gap-1 text-[11px] font-semibold text-sky-800">
            <Info class="h-3.5 w-3.5" />
            {{ t('history.kpiInfo') }}
          </p>
          <p class="mt-0.5 text-xl font-bold text-sky-800">{{ report.summary.info_count }}</p>
        </button>
      </div>

      <!-- Impacted Applications -->
      <div
        v-if="report.impacted_apps && report.impacted_apps.length > 0"
        data-testid="diff-impacted-apps"
        class="rounded-xl border border-indigo-200 bg-indigo-50/45 p-3.5 text-xs shadow-xs"
      >
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="flex items-center gap-1.5 text-xs font-bold text-tejon-navy">
              <AppWindow class="h-4 w-4 text-indigo-600" />
              {{ t('history.impactedAppsTitle', { count: report.impacted_apps.length }) }}
            </h3>
            <p class="mt-0.5 text-[11px] text-slate-600">{{ t('history.impactedAppsSubtitle') }}</p>
          </div>
        </div>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <button
            v-for="app in report.impacted_apps"
            :key="app.id"
            type="button"
            :data-testid="`diff-impacted-app-${app.id}`"
            :title="t('history.openApplicationHint')"
            class="flex flex-col gap-1 rounded-lg border border-slate-200 bg-white px-3 py-2 text-left transition hover:border-indigo-400 hover:bg-indigo-50/30"
            @click="appStore.openApplication(app.id)"
          >
            <div class="flex flex-wrap items-center justify-between gap-1.5">
              <span class="font-bold text-tejon-navy">{{ app.name }}</span>
              <span
                class="rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase"
                :class="appCritClass(app.criticality)"
              >
                {{
                  ['critical', 'high', 'medium', 'low'].includes((app.criticality || '').toLowerCase())
                    ? t(`apps.criticality.${app.criticality.toLowerCase()}` as never)
                    : app.criticality
                }}
              </span>
            </div>
            <div class="flex flex-wrap items-center gap-1.5 text-[10px] font-semibold">
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-700">
                {{ impactedScopeLabel(app.match_scope) }}
              </span>
              <span
                v-if="app.breaking_hits > 0"
                class="rounded bg-red-100 px-1.5 py-0.5 text-red-800"
              >
                {{ t('history.impactedBreakingBadge', { count: app.breaking_hits }) }}
              </span>
              <span
                v-if="app.warning_hits > 0"
                class="rounded bg-amber-100 px-1.5 py-0.5 text-amber-900"
              >
                {{ t('history.impactedWarningBadge', { count: app.warning_hits }) }}
              </span>
              <span
                v-if="app.info_hits > 0"
                class="rounded bg-sky-100 px-1.5 py-0.5 text-sky-900"
              >
                {{ t('history.impactedInfoBadge', { count: app.info_hits }) }}
              </span>
            </div>
            <p v-if="app.matched_assets.length > 0" class="truncate font-mono text-[10px] text-slate-500">
              {{ app.matched_assets.join(' · ') }}
            </p>
          </button>
        </div>
      </div>

      <!-- Tabs & Filters -->
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-2.5 shadow-xs">
        <div role="tablist" class="flex flex-wrap gap-1 text-xs">
          <button
            type="button"
            role="tab"
            data-testid="diff-tab-objects"
            :aria-selected="activeTab === 'objects'"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 font-semibold"
            :class="activeTab === 'objects' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'objects'"
          >
            <Table2 class="h-3.5 w-3.5" />
            {{ t('history.diffTabObjects', { count: filteredObjects.length }) }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="diff-tab-fks"
            :aria-selected="activeTab === 'fks'"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 font-semibold"
            :class="activeTab === 'fks' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'fks'"
          >
            <GitFork class="h-3.5 w-3.5" />
            {{ t('history.diffTabFKs', { count: filteredFKs.length }) }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="diff-tab-routines"
            :aria-selected="activeTab === 'routines'"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 font-semibold"
            :class="activeTab === 'routines' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'routines'"
          >
            <Code2 class="h-3.5 w-3.5" />
            {{ t('history.diffTabRoutines', { count: filteredRoutines.length }) }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="diff-tab-permissions"
            :aria-selected="activeTab === 'permissions'"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 font-semibold"
            :class="activeTab === 'permissions' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'permissions'"
          >
            <ShieldCheck class="h-3.5 w-3.5" />
            {{ t('history.diffTabPermissions', { count: filteredPermissions.length + filteredMemberships.length }) }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-1.5">
          <select
            v-model="changeFilter"
            class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700"
          >
            <option value="">{{ t('history.filterChangeAll') }}</option>
            <option value="removed">{{ t('history.change_removed') }}</option>
            <option value="modified">{{ t('history.change_modified') }}</option>
            <option value="added">{{ t('history.change_added') }}</option>
          </select>
          <div class="relative w-48">
            <Search class="pointer-events-none absolute top-2 left-2 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="searchQuery"
              type="text"
              data-testid="diff-search-input"
              :placeholder="t('history.diffSearchPlaceholder')"
              class="w-full rounded-lg border border-slate-300 py-1 pr-2.5 pl-7 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>
        </div>
      </div>

      <!-- Tab: Objects -->
      <div v-if="activeTab === 'objects'" class="space-y-2.5">
        <p v-if="filteredObjects.length === 0" class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500">
          {{ t('history.diffEmptyCategory') }}
        </p>
        <article
          v-for="obj in filteredObjects.slice(0, visibleLimit)"
          :key="`${obj.key}-${obj.change}`"
          class="space-y-2 rounded-xl border border-slate-200 bg-white p-3.5 text-xs shadow-xs"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(obj.change)">
                {{ t(`history.change_${obj.change}` as never) }}
              </span>
              <span class="rounded border px-1.5 py-0.5 text-[10px] font-bold" :class="severityBadgeClass(obj.severity)">
                {{ t(`history.sev_${obj.severity}` as never) }}
              </span>
              <span class="font-mono font-bold text-tejon-navy">{{ obj.key }}</span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] uppercase text-slate-600">{{ obj.object_type }}</span>
            </div>
            <span v-if="obj.column_diffs.length > 0" class="text-[11px] font-semibold text-slate-500">
              {{ t('history.diffColumnsChanged', { count: obj.column_diffs.length }) }}
            </span>
          </div>

          <div v-if="obj.column_diffs.length > 0" class="overflow-x-auto border-t border-slate-100 pt-2">
            <table class="w-full border-collapse text-left text-xs">
              <tbody class="divide-y divide-slate-100">
                <tr v-for="col in obj.column_diffs" :key="`${col.column_name}-${col.change}`">
                  <td class="w-24 py-1 pr-2">
                    <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(col.change)">
                      {{ t(`history.change_${col.change}` as never) }}
                    </span>
                  </td>
                  <td class="py-1 pr-3 font-mono font-semibold text-slate-800">{{ col.column_name }}</td>
                  <td class="py-1 pr-3 font-mono text-[11px] text-slate-600">
                    <template v-if="col.before && col.after">
                      {{ col.before.data_type }} → {{ col.after.data_type }}
                    </template>
                    <template v-else-if="col.before">{{ col.before.data_type }}</template>
                    <template v-else-if="col.after">{{ col.after.data_type }}</template>
                  </td>
                  <td class="py-1">
                    <div class="flex flex-wrap gap-1">
                      <span
                        v-for="r in col.reasons"
                        :key="r"
                        class="rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                        :class="severityBadgeClass(col.severity)"
                      >
                        {{ translateReason(r) }}
                      </span>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </article>
        <button
          v-if="filteredObjects.length > visibleLimit"
          type="button"
          class="w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredObjects.length }) }}
        </button>
      </div>

      <!-- Tab: Foreign Keys -->
      <div v-else-if="activeTab === 'fks'" class="space-y-2">
        <p v-if="filteredFKs.length === 0" class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500">
          {{ t('history.diffEmptyCategory') }}
        </p>
        <div v-else class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-xs">
          <ul class="divide-y divide-slate-100 text-xs">
            <li
              v-for="fk in filteredFKs.slice(0, visibleLimit)"
              :key="`${fk.key}-${fk.change}`"
              class="flex flex-wrap items-center justify-between gap-2 py-2"
            >
              <div class="flex flex-wrap items-center gap-2">
                <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(fk.change)">
                  {{ t(`history.change_${fk.change}` as never) }}
                </span>
                <span class="rounded border px-1.5 py-0.5 text-[10px] font-bold" :class="severityBadgeClass(fk.severity)">
                  {{ t(`history.sev_${fk.severity}` as never) }}
                </span>
                <span class="font-mono text-slate-800">{{ fk.key }}</span>
              </div>
              <span v-if="fk.constraint_name" class="font-mono text-[11px] text-slate-500">{{ fk.constraint_name }}</span>
            </li>
          </ul>
          <button
            v-if="filteredFKs.length > visibleLimit"
            type="button"
            data-testid="diff-more-fks"
            class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="visibleLimit += PAGE_SIZE"
          >
            {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredFKs.length }) }}
          </button>
        </div>
      </div>

      <!-- Tab: Routines (with colored line-by-line SQL diff) -->
      <div v-else-if="activeTab === 'routines'" class="space-y-3">
        <p v-if="filteredRoutines.length === 0" class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500">
          {{ t('history.diffEmptyCategory') }}
        </p>
        <article
          v-for="rt in filteredRoutines.slice(0, visibleLimit)"
          :key="`${rt.key}-${rt.routine_type}-${rt.change}`"
          class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-xs"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(rt.change)">
                {{ t(`history.change_${rt.change}` as never) }}
              </span>
              <span class="rounded border px-1.5 py-0.5 text-[10px] font-bold" :class="severityBadgeClass(rt.severity)">
                {{ t(`history.sev_${rt.severity}` as never) }}
              </span>
              <span class="font-mono font-bold text-tejon-navy">{{ rt.key }}</span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] uppercase text-slate-600">{{ rt.routine_type }}</span>
              <span class="font-mono text-[11px] text-slate-500">
                {{ t('history.diffLinesDelta', { added: rt.added_lines, removed: rt.removed_lines }) }}
              </span>
            </div>

            <button
              v-if="rt.hunks.length > 0"
              type="button"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
              @click="copyHunk(rt)"
            >
              <Check v-if="copiedRoutineKey === rt.key" class="h-3 w-3 text-tejon-emerald-dark" />
              <Copy v-else class="h-3 w-3" />
              {{ copiedRoutineKey === rt.key ? t('common.copied') : t('history.diffCopyHunkBtn') }}
            </button>
          </div>

          <div v-if="rt.reasons.includes('signature_changed')" class="rounded-lg border border-red-200 bg-red-50 px-3 py-1.5 font-mono text-[11px] text-red-900">
            <span class="font-sans font-bold">{{ t('history.diffSignatureChanged') }}:</span>
            {{ rt.signature_before || '()' }} → {{ rt.signature_after || '()' }}
          </div>

          <p v-if="rt.diff_truncated" class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] text-amber-900">
            {{ t('history.diffTruncatedNotice') }}
          </p>

          <div
            v-if="rt.hunks.length > 0"
            data-testid="routine-sql-diff"
            class="max-h-[360px] overflow-auto rounded-lg border border-slate-800 bg-slate-950 font-mono text-[11px] leading-relaxed"
          >
            <div
              v-for="(line, idx) in rt.hunks"
              :key="idx"
              class="flex whitespace-pre px-2 py-0.5"
              :class="
                line.kind === 'add'
                  ? 'bg-emerald-950/80 text-emerald-200'
                  : line.kind === 'remove'
                    ? 'bg-red-950/80 text-red-200'
                    : 'text-slate-300'
              "
            >
              <span class="w-10 shrink-0 select-none pr-2 text-right text-slate-500">{{ line.old_line || '' }}</span>
              <span class="w-10 shrink-0 select-none pr-2 text-right text-slate-500">{{ line.new_line || '' }}</span>
              <span class="w-4 shrink-0 select-none font-bold">{{ line.kind === 'add' ? '+' : line.kind === 'remove' ? '-' : ' ' }}</span>
              <span class="min-w-0 flex-1">{{ line.text }}</span>
            </div>
          </div>
        </article>
        <button
          v-if="filteredRoutines.length > visibleLimit"
          type="button"
          data-testid="diff-more-routines"
          class="w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredRoutines.length }) }}
        </button>
      </div>

      <!-- Tab: Permissions & Role Memberships -->
      <div v-else class="space-y-4">
        <p
          v-if="filteredPermissions.length === 0 && filteredMemberships.length === 0"
          class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500"
        >
          {{ t('history.diffEmptyCategory') }}
        </p>

        <div v-if="filteredPermissions.length > 0" class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          <h4 class="mb-2 text-xs font-bold uppercase tracking-wide text-slate-600">
            {{ t('history.permissionsTableTitle', { count: filteredPermissions.length }) }}
          </h4>
          <div class="overflow-x-auto">
            <table class="w-full border-collapse text-left text-xs">
              <thead>
                <tr class="border-b border-slate-200 text-[11px] text-slate-500">
                  <th class="py-1.5 pr-2"></th>
                  <th class="py-1.5 pr-3">{{ t('history.permPrincipal') }}</th>
                  <th class="py-1.5 pr-3">{{ t('history.permScope') }}</th>
                  <th class="py-1.5 pr-3">{{ t('history.permObject') }}</th>
                  <th class="py-1.5 pr-3">{{ t('history.permPermission') }}</th>
                  <th class="py-1.5">{{ t('history.permState') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-for="(p, idx) in filteredPermissions.slice(0, visibleLimit)" :key="idx">
                  <td class="py-1.5 pr-2">
                    <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(p.change)">
                      {{ t(`history.change_${p.change}` as never) }}
                    </span>
                  </td>
                  <td class="py-1.5 pr-3 font-semibold text-tejon-navy">{{ p.principal_name }}</td>
                  <td class="py-1.5 pr-3 text-slate-600">{{ p.scope_type }}</td>
                  <td class="py-1.5 pr-3 font-mono text-[11px] text-slate-700">{{ p.object_name || '—' }}</td>
                  <td class="py-1.5 pr-3 font-mono text-slate-800">{{ p.permission_name }}</td>
                  <td class="py-1.5 font-mono text-[11px]">
                    <template v-if="p.state_before && p.state_after">{{ p.state_before }} → {{ p.state_after }}</template>
                    <template v-else>{{ p.state_after || p.state_before }}</template>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <button
            v-if="filteredPermissions.length > visibleLimit"
            type="button"
            data-testid="diff-more-permissions"
            class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="visibleLimit += PAGE_SIZE"
          >
            {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredPermissions.length }) }}
          </button>
        </div>

        <div v-if="filteredMemberships.length > 0" class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
          <h4 class="mb-2 text-xs font-bold uppercase tracking-wide text-slate-600">
            {{ t('history.membershipsTableTitle', { count: filteredMemberships.length }) }}
          </h4>
          <ul class="divide-y divide-slate-100 text-xs">
            <li v-for="(m, idx) in filteredMemberships.slice(0, visibleLimit)" :key="idx" class="flex items-center gap-2 py-1.5">
              <span class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase" :class="changeBadgeClass(m.change)">
                {{ t(`history.change_${m.change}` as never) }}
              </span>
              <span class="font-semibold text-tejon-navy">{{ m.member_name }}</span>
              <span class="text-slate-400">→</span>
              <span class="font-mono text-slate-800">{{ m.role_name }}</span>
              <span class="text-[11px] text-slate-500">({{ m.scope }})</span>
            </li>
          </ul>
          <button
            v-if="filteredMemberships.length > visibleLimit"
            type="button"
            data-testid="diff-more-memberships"
            class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="visibleLimit += PAGE_SIZE"
          >
            {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredMemberships.length }) }}
          </button>
        </div>
      </div>
    </template>
  </section>
</template>
