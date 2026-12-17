<script setup lang="ts">
import {
  ArrowLeft,
  BookOpen,
  Check,
  Code2,
  Copy,
  Database,
  History,
  KeyRound,
  Lock,
  Search,
  ShieldCheck,
  Table2,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import type { BaselineDetail, BaselineObject, BaselineRoutine } from '../types/api'
import {
  baselineCategoryBadgeClass,
  baselineCategoryKey,
  formatBaselineBytes,
  formatBaselineDate,
  shortHash,
} from '../utils/baselines'

const PAGE_SIZE = 100

const props = defineProps<{
  detail: BaselineDetail
}>()

const emit = defineEmits<{
  (e: 'back'): void
}>()

const { t } = useI18n()

type InspectorTab = 'objects' | 'routines' | 'permissions' | 'notes'
const activeTab = ref<InspectorTab>('objects')
const search = ref('')
const visibleLimit = ref(PAGE_SIZE)
const selectedObjectKey = ref('')
const selectedRoutineKey = ref('')
const copiedSql = ref(false)

function objKey(o: BaselineObject): string {
  return `${o.schema_name}.${o.name}.${o.object_type}`
}

function rtKey(r: BaselineRoutine): string {
  return `${r.schema_name}.${r.name}.${r.routine_type}`
}

function qName(schema: string, name: string): string {
  return schema ? `${schema}.${name}` : name
}

function routineBadge(rawType: string): string {
  const norm = (rawType || '').toLowerCase()
  if (norm.includes('trigger')) return 'TRG'
  if (norm.includes('func')) return 'FN'
  return 'SP'
}

watch(
  () => props.detail.baseline.id,
  () => {
    activeTab.value = 'objects'
    search.value = ''
    visibleLimit.value = PAGE_SIZE
    selectedObjectKey.value = props.detail.payload.objects[0] ? objKey(props.detail.payload.objects[0]) : ''
    selectedRoutineKey.value = props.detail.payload.routines[0] ? rtKey(props.detail.payload.routines[0]) : ''
  },
  { immediate: true }
)

watch([activeTab, search], () => {
  visibleLimit.value = PAGE_SIZE
})

const filteredObjects = computed(() => {
  const q = search.value.trim().toLowerCase()
  const list = props.detail.payload.objects ?? []
  if (!q) return list
  return list.filter((o) =>
    `${o.schema_name}.${o.name} ${o.object_type} ${o.description || ''}`.toLowerCase().includes(q)
  )
})

const selectedObject = computed<BaselineObject | null>(() => {
  const list = filteredObjects.value
  return list.find((o) => objKey(o) === selectedObjectKey.value) ?? list[0] ?? null
})

const selectedObjectFKs = computed(() => {
  const obj = selectedObject.value
  if (!obj) return []
  return (props.detail.payload.foreign_keys ?? []).filter(
    (fk) =>
      (fk.src_schema.toLowerCase() === obj.schema_name.toLowerCase() &&
        fk.src_table.toLowerCase() === obj.name.toLowerCase()) ||
      (fk.dst_schema.toLowerCase() === obj.schema_name.toLowerCase() &&
        fk.dst_table.toLowerCase() === obj.name.toLowerCase())
  )
})

const filteredRoutines = computed(() => {
  const q = search.value.trim().toLowerCase()
  const list = props.detail.payload.routines ?? []
  if (!q) return list
  return list.filter((r) =>
    `${r.schema_name}.${r.name} ${r.routine_type} ${r.signature || ''}`.toLowerCase().includes(q)
  )
})

const selectedRoutine = computed<BaselineRoutine | null>(() => {
  const list = filteredRoutines.value
  return list.find((r) => rtKey(r) === selectedRoutineKey.value) ?? list[0] ?? null
})

const filteredPermissions = computed(() => {
  const q = search.value.trim().toLowerCase()
  const list = props.detail.payload.permissions ?? []
  if (!q) return list
  return list.filter((p) =>
    `${p.principal_name} ${p.scope_type} ${p.object_name || ''} ${p.permission_name} ${p.state}`
      .toLowerCase()
      .includes(q)
  )
})

const filteredMemberships = computed(() => {
  const q = search.value.trim().toLowerCase()
  const list = props.detail.payload.role_memberships ?? []
  if (!q) return list
  return list.filter((m) => `${m.member_name} ${m.role_name} ${m.scope}`.toLowerCase().includes(q))
})

const filteredAnnotations = computed(() => {
  const q = search.value.trim().toLowerCase()
  const list = props.detail.payload.annotations ?? []
  if (!q) return list
  return list.filter((a) =>
    `${a.target_kind} ${a.relative_key} ${a.notes}`.toLowerCase().includes(q)
  )
})

const notesTotalCount = computed(
  () => (props.detail.baseline.notes?.trim() ? 1 : 0) + (props.detail.payload.annotations?.length ?? 0)
)

async function copyRoutineSql(): Promise<void> {
  const sql = selectedRoutine.value?.definition
  if (!sql) return
  try {
    await navigator.clipboard.writeText(sql)
    copiedSql.value = true
    setTimeout(() => {
      copiedSql.value = false
    }, 1500)
  } catch {
    // Clipboard may be unavailable in headless tests
  }
}
</script>

<template>
  <section data-testid="baseline-inspector" class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <button
        type="button"
        data-testid="baseline-inspector-back"
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
        @click="emit('back')"
      >
        <ArrowLeft class="h-3.5 w-3.5" />
        {{ t('history.backToList') }}
      </button>

      <div class="flex flex-wrap items-center gap-2 text-xs">
        <span
          class="rounded border px-2 py-0.5 text-[11px] font-bold"
          :class="baselineCategoryBadgeClass(detail.baseline.category)"
        >
          {{ t(baselineCategoryKey(detail.baseline.category) as never) }}
        </span>
        <span class="rounded border border-slate-200 bg-slate-100 px-2 py-0.5 font-mono text-[11px] text-slate-700">
          #{{ shortHash(detail.baseline.schema_hash) }}
        </span>
        <span class="text-[11px] text-slate-500">
          {{ t('history.sizeLabel', { size: formatBaselineBytes(detail.baseline.payload_bytes) }) }}
        </span>
      </div>
    </div>

    <div
      data-testid="baseline-historical-banner"
      class="flex items-start gap-3 rounded-xl border border-amber-300 bg-amber-50/90 px-4 py-3 text-xs text-amber-950 shadow-xs"
    >
      <History class="mt-0.5 h-4 w-4 shrink-0 text-amber-700" />
      <div class="min-w-0 space-y-0.5">
        <p class="font-bold">
          {{ t('history.inspectorBannerTitle', { date: formatBaselineDate(detail.baseline.created_at) }) }}
        </p>
        <p class="text-[11px] text-amber-900">
          <span class="font-semibold">{{ detail.baseline.label }}</span>
          · {{ detail.baseline.server_name }} / {{ detail.baseline.database_name }}
          <span class="uppercase">({{ detail.baseline.engine }})</span>
          — {{ t('history.inspectorBannerDesc') }}
        </p>
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-2 shadow-xs">
      <div role="tablist" class="flex flex-wrap gap-1 text-xs">
        <button
          type="button"
          role="tab"
          data-testid="inspector-tab-objects"
          :aria-selected="activeTab === 'objects'"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="activeTab === 'objects' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
          @click="activeTab = 'objects'"
        >
          <Table2 class="h-3.5 w-3.5" />
          {{ t('history.tabObjects', { count: detail.payload.objects.length }) }}
        </button>
        <button
          type="button"
          role="tab"
          data-testid="inspector-tab-routines"
          :aria-selected="activeTab === 'routines'"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="activeTab === 'routines' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
          @click="activeTab = 'routines'"
        >
          <Code2 class="h-3.5 w-3.5" />
          {{ t('history.tabRoutines', { count: detail.payload.routines.length }) }}
        </button>
        <button
          type="button"
          role="tab"
          data-testid="inspector-tab-permissions"
          :aria-selected="activeTab === 'permissions'"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="activeTab === 'permissions' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
          @click="activeTab = 'permissions'"
        >
          <ShieldCheck class="h-3.5 w-3.5" />
          {{ t('history.tabPermissions', { count: detail.payload.permissions.length + detail.payload.role_memberships.length }) }}
        </button>
        <button
          type="button"
          role="tab"
          data-testid="inspector-tab-notes"
          :aria-selected="activeTab === 'notes'"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="activeTab === 'notes' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
          @click="activeTab = 'notes'"
        >
          <BookOpen class="h-3.5 w-3.5" />
          {{ t('history.tabNotes', { count: notesTotalCount }) }}
        </button>
      </div>

      <div class="relative w-full sm:w-64">
        <Search class="pointer-events-none absolute top-2 left-2.5 h-3.5 w-3.5 text-slate-400" />
        <input
          v-model="search"
          type="text"
          data-testid="inspector-search-input"
          :placeholder="t('history.inspectorSearchPlaceholder')"
          class="w-full rounded-lg border border-slate-300 py-1.5 pr-3 pl-8 text-xs focus:border-tejon-emerald focus:outline-none"
        />
      </div>
    </div>

    <!-- Tab 1: Objects & Columns + FKs -->
    <div v-if="activeTab === 'objects'" class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <div class="rounded-xl border border-slate-200 bg-white p-3 shadow-xs lg:col-span-4">
        <p v-if="filteredObjects.length === 0" class="p-4 text-center text-xs text-slate-500">
          {{ t('history.noObjects') }}
        </p>
        <div v-else class="max-h-[480px] space-y-1 overflow-y-auto pr-1">
          <button
            v-for="obj in filteredObjects.slice(0, visibleLimit)"
            :key="objKey(obj)"
            type="button"
            class="flex w-full items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition"
            :class="
              selectedObject && objKey(selectedObject) === objKey(obj)
                ? 'border-tejon-navy bg-slate-50 font-semibold text-tejon-navy'
                : 'border-transparent hover:bg-slate-50 text-slate-700'
            "
            @click="selectedObjectKey = objKey(obj)"
          >
            <span class="truncate">{{ qName(obj.schema_name, obj.name) }}</span>
            <span class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-slate-600">
              {{ obj.object_type }}
            </span>
          </button>
          <button
            v-if="filteredObjects.length > visibleLimit"
            type="button"
            class="mt-2 w-full rounded-lg border border-slate-200 bg-slate-50 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
            @click="visibleLimit += PAGE_SIZE"
          >
            {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredObjects.length }) }}
          </button>
        </div>
      </div>

      <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs lg:col-span-8">
        <div v-if="selectedObject" class="space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-2">
            <div>
              <h4 class="text-sm font-bold text-tejon-navy">
                {{ qName(selectedObject.schema_name, selectedObject.name) }}
              </h4>
              <p v-if="selectedObject.description" class="mt-0.5 text-xs text-slate-600">
                {{ selectedObject.description }}
              </p>
            </div>
            <span class="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-600">
              {{ t('history.columnsCount', { count: selectedObject.columns.length }) }}
            </span>
          </div>

          <div class="overflow-x-auto">
            <table class="w-full border-collapse text-left text-xs">
              <thead>
                <tr class="border-b border-slate-200 text-[11px] text-slate-500">
                  <th class="py-1.5 pr-3">{{ t('history.colHeaderName') }}</th>
                  <th class="py-1.5 pr-3">{{ t('history.colHeaderType') }}</th>
                  <th class="py-1.5 pr-3">{{ t('history.colHeaderNull') }}</th>
                  <th class="py-1.5">{{ t('history.colHeaderDefault') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-for="col in selectedObject.columns" :key="col.name">
                  <td class="py-1.5 pr-3 font-mono font-semibold text-slate-800">
                    <span class="inline-flex items-center gap-1">
                      <KeyRound v-if="col.is_pk" class="h-3 w-3 text-amber-600" />
                      {{ col.name }}
                    </span>
                  </td>
                  <td class="py-1.5 pr-3 font-mono text-slate-700">{{ col.data_type }}</td>
                  <td class="py-1.5 pr-3 text-slate-600">
                    {{ col.is_nullable ? t('history.colNullableYes') : t('history.colNullableNo') }}
                  </td>
                  <td class="py-1.5 font-mono text-[11px] text-slate-500">
                    {{ col.default_expr || col.check_or_enum_values || '—' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <div v-if="selectedObjectFKs.length > 0" class="space-y-1.5 border-t border-slate-100 pt-3">
            <h5 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
              {{ t('history.fkSectionTitle', { count: selectedObjectFKs.length }) }}
            </h5>
            <ul class="space-y-1 text-xs">
              <li
                v-for="fk in selectedObjectFKs"
                :key="`${fk.constraint_name}-${fk.src_table}-${fk.src_column}`"
                class="rounded-lg border border-slate-100 bg-slate-50 px-2.5 py-1.5 font-mono text-[11px] text-slate-700"
              >
                {{ qName(fk.src_schema, fk.src_table) }}.{{ fk.src_column }} →
                {{ qName(fk.dst_schema, fk.dst_table) }}.{{ fk.dst_column }}
                <span v-if="fk.constraint_name" class="ml-1 text-slate-400">({{ fk.constraint_name }})</span>
              </li>
            </ul>
          </div>
        </div>
        <p v-else class="p-6 text-center text-xs text-slate-500">{{ t('history.noObjects') }}</p>
      </div>
    </div>

    <!-- Tab 2: Routines & Triggers -->
    <div v-else-if="activeTab === 'routines'" class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <div class="rounded-xl border border-slate-200 bg-white p-3 shadow-xs lg:col-span-4">
        <p v-if="filteredRoutines.length === 0" class="p-4 text-center text-xs text-slate-500">
          {{ t('history.noRoutines') }}
        </p>
        <div v-else class="max-h-[480px] space-y-1 overflow-y-auto pr-1">
          <button
            v-for="rt in filteredRoutines.slice(0, visibleLimit)"
            :key="rtKey(rt)"
            type="button"
            class="flex w-full items-center justify-between gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition"
            :class="
              selectedRoutine && rtKey(selectedRoutine) === rtKey(rt)
                ? 'border-tejon-navy bg-slate-50 font-semibold text-tejon-navy'
                : 'border-transparent hover:bg-slate-50 text-slate-700'
            "
            @click="selectedRoutineKey = rtKey(rt)"
          >
            <span class="truncate">{{ qName(rt.schema_name, rt.name) }}</span>
            <span class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-600">
              {{ routineBadge(rt.routine_type) }}
            </span>
          </button>
          <button
            v-if="filteredRoutines.length > visibleLimit"
            type="button"
            class="mt-2 w-full rounded-lg border border-slate-200 bg-slate-50 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
            @click="visibleLimit += PAGE_SIZE"
          >
            {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredRoutines.length }) }}
          </button>
        </div>
      </div>

      <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs lg:col-span-8">
        <div v-if="selectedRoutine" class="space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-2">
            <div>
              <h4 class="text-sm font-bold text-tejon-navy">
                {{ qName(selectedRoutine.schema_name, selectedRoutine.name) }}
              </h4>
              <p v-if="selectedRoutine.signature" class="font-mono text-[11px] text-slate-500">
                {{ selectedRoutine.signature }}
              </p>
            </div>
            <button
              v-if="selectedRoutine.definition"
              type="button"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              @click="copyRoutineSql"
            >
              <Check v-if="copiedSql" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              <Copy v-else class="h-3.5 w-3.5" />
              {{ copiedSql ? t('common.copied') : t('history.copySqlBtn') }}
            </button>
          </div>

          <p
            v-if="selectedRoutine.is_encrypted"
            class="flex items-center gap-1.5 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900"
          >
            <Lock class="h-3.5 w-3.5 shrink-0" />
            {{ t('history.routineEncryptedNotice') }}
          </p>
          <pre
            v-else-if="selectedRoutine.definition"
            class="max-h-[420px] overflow-auto rounded-lg bg-slate-950 p-3 font-mono text-[11px] leading-relaxed text-slate-100"
          >{{ selectedRoutine.definition }}</pre>
          <p v-else class="rounded-lg bg-slate-50 p-4 text-center text-xs text-slate-500">
            {{ t('history.routineNoSource') }}
          </p>
        </div>
        <p v-else class="p-6 text-center text-xs text-slate-500">{{ t('history.noRoutines') }}</p>
      </div>
    </div>

    <!-- Tab 3: Permissions & Role Memberships -->
    <div v-else-if="activeTab === 'permissions'" class="space-y-4">
      <p
        v-if="filteredPermissions.length === 0 && filteredMemberships.length === 0"
        class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500"
      >
        {{ t('history.noPermissions') }}
      </p>

      <div
        v-if="filteredPermissions.length > 0"
        class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
      >
        <h4 class="mb-2 text-xs font-bold uppercase tracking-wide text-slate-600">
          {{ t('history.permissionsTableTitle', { count: filteredPermissions.length }) }}
        </h4>
        <div class="max-h-[320px] overflow-auto">
          <table class="w-full border-collapse text-left text-xs">
            <thead>
              <tr class="border-b border-slate-200 text-[11px] text-slate-500">
                <th class="py-1.5 pr-3">{{ t('history.permPrincipal') }}</th>
                <th class="py-1.5 pr-3">{{ t('history.permScope') }}</th>
                <th class="py-1.5 pr-3">{{ t('history.permObject') }}</th>
                <th class="py-1.5 pr-3">{{ t('history.permPermission') }}</th>
                <th class="py-1.5">{{ t('history.permState') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr
                v-for="(p, idx) in filteredPermissions.slice(0, visibleLimit)"
                :key="`${p.principal_name}-${p.permission_name}-${idx}`"
              >
                <td class="py-1.5 pr-3 font-semibold text-tejon-navy">{{ p.principal_name }}</td>
                <td class="py-1.5 pr-3 text-slate-600">{{ p.scope_type }}</td>
                <td class="py-1.5 pr-3 font-mono text-[11px] text-slate-700">{{ p.object_name || '—' }}</td>
                <td class="py-1.5 pr-3 font-mono text-slate-800">{{ p.permission_name }}</td>
                <td class="py-1.5">
                  <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold text-slate-700">
                    {{ p.state }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <button
          v-if="filteredPermissions.length > visibleLimit"
          type="button"
          data-testid="inspector-more-permissions"
          class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredPermissions.length }) }}
        </button>
      </div>

      <div
        v-if="filteredMemberships.length > 0"
        class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
      >
        <h4 class="mb-2 text-xs font-bold uppercase tracking-wide text-slate-600">
          {{ t('history.membershipsTableTitle', { count: filteredMemberships.length }) }}
        </h4>
        <div class="max-h-[240px] overflow-auto">
          <table class="w-full border-collapse text-left text-xs">
            <thead>
              <tr class="border-b border-slate-200 text-[11px] text-slate-500">
                <th class="py-1.5 pr-3">{{ t('history.memberCol') }}</th>
                <th class="py-1.5 pr-3">{{ t('history.roleCol') }}</th>
                <th class="py-1.5">{{ t('history.permScope') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr
                v-for="(m, idx) in filteredMemberships.slice(0, visibleLimit)"
                :key="`${m.member_name}-${m.role_name}-${idx}`"
              >
                <td class="py-1.5 pr-3 font-semibold text-tejon-navy">{{ m.member_name }}</td>
                <td class="py-1.5 pr-3 font-mono text-slate-800">{{ m.role_name }}</td>
                <td class="py-1.5 text-slate-600">{{ m.scope }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <button
          v-if="filteredMemberships.length > visibleLimit"
          type="button"
          data-testid="inspector-more-memberships"
          class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredMemberships.length }) }}
        </button>
      </div>
    </div>

    <!-- Tab 4: Frozen Notes -->
    <div v-else class="space-y-4">
      <div
        v-if="detail.baseline.notes?.trim()"
        class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
      >
        <h4 class="mb-1.5 text-xs font-bold uppercase tracking-wide text-slate-600">
          {{ t('history.baselineOwnNotesTitle') }}
        </h4>
        <p class="whitespace-pre-wrap text-xs leading-relaxed text-slate-800">{{ detail.baseline.notes }}</p>
      </div>

      <div
        v-if="filteredAnnotations.length > 0"
        class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
      >
        <h4 class="mb-2.5 text-xs font-bold uppercase tracking-wide text-slate-600">
          {{ t('history.frozenAnnotationsTitle', { count: filteredAnnotations.length }) }}
        </h4>
        <div class="space-y-2">
          <article
            v-for="ann in filteredAnnotations.slice(0, visibleLimit)"
            :key="`${ann.target_kind}:${ann.target_key}`"
            class="rounded-lg border border-slate-100 bg-slate-50 p-3 text-xs"
          >
            <div class="mb-1 flex flex-wrap items-center gap-2">
              <span class="rounded bg-tejon-navy/10 px-1.5 py-0.5 text-[10px] font-bold uppercase text-tejon-navy">
                {{ ann.target_kind }}
              </span>
              <span class="font-mono text-[11px] font-semibold text-slate-700">
                <Database class="mr-1 inline h-3 w-3 text-sky-600" />
                {{ ann.relative_key || ann.target_key }}
              </span>
            </div>
            <p class="whitespace-pre-wrap leading-relaxed text-slate-800">{{ ann.notes }}</p>
          </article>
        </div>
        <button
          v-if="filteredAnnotations.length > visibleLimit"
          type="button"
          data-testid="inspector-more-annotations"
          class="mt-2 w-full rounded-lg border border-slate-200 bg-white py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('history.showMoreBtn', { shown: visibleLimit, total: filteredAnnotations.length }) }}
        </button>
      </div>

      <p
        v-if="!detail.baseline.notes?.trim() && filteredAnnotations.length === 0"
        class="rounded-xl border border-slate-200 bg-white p-6 text-center text-xs text-slate-500"
      >
        {{ t('history.noNotes') }}
      </p>
    </div>
  </section>
</template>
