<script setup lang="ts">
import { GitFork, Plus, Search, Trash2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import {
  api,
  type CatalogDependencyRecord,
  type DatabaseRecord,
  type ServerView,
} from '../types/api'
import {
  annotationKeyColumn,
  annotationKeyDatabase,
  annotationKeyObject,
  annotationKeyRoutine,
  annotationKeyServer,
} from '../utils/annotations'
import { formatDependencyTargetLabel, type LogbookNodeSelection } from '../utils/logbook'

interface TargetOption {
  kind: 'server' | 'database' | 'object' | 'routine' | 'column'
  key: string
  label: string
}

const props = defineProps<{
  selected: LogbookNodeSelection
  servers: ServerView[]
  databasesByServer: Record<string, DatabaseRecord[]>
  dependencies: CatalogDependencyRecord[]
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'add', payload: { target_kind: string; target_key: string; notes: string }): void
  (e: 'request-delete', dep: CatalogDependencyRecord): void
}>()

const { t } = useI18n()

const targetMode = ref<'catalog' | 'external'>('catalog')
const searchTerm = ref('')
const searching = ref(false)
const searchHits = ref<TargetOption[]>([])
const selectedTargetComposite = ref('')
const externalTarget = ref('')
const depNotes = ref('')

let searchSeq = 0

watch(
  () => props.selected.canonicalKey,
  () => {
    searchSeq++
    searching.value = false
    selectedTargetComposite.value = ''
    externalTarget.value = ''
    depNotes.value = ''
  }
)

const nodeDependencies = computed(() =>
  props.dependencies.filter(
    (d) =>
      d.source_kind.toLowerCase() === props.selected.kind.toLowerCase() &&
      d.source_key.toLowerCase() === props.selected.canonicalKey.toLowerCase()
  )
)

const baseCatalogOptions = computed<TargetOption[]>(() => {
  const opts: TargetOption[] = []
  for (const srv of props.servers) {
    const sKey = annotationKeyServer(srv.id)
    if (sKey && !(props.selected.kind === 'server' && sKey === props.selected.canonicalKey)) {
      opts.push({ kind: 'server', key: sKey, label: `[SRV] ${srv.name}` })
    }
    for (const db of props.databasesByServer[srv.id] ?? []) {
      const dKey = annotationKeyDatabase(srv.id, db.name)
      if (dKey && !(props.selected.kind === 'database' && dKey === props.selected.canonicalKey)) {
        opts.push({ kind: 'database', key: dKey, label: `[BD] ${srv.name} / ${db.name}` })
      }
    }
  }
  return opts
})

const mergedOptions = computed<TargetOption[]>(() => {
  const seen = new Set<string>()
  const out: TargetOption[] = []
  for (const opt of [...searchHits.value, ...baseCatalogOptions.value]) {
    const comp = `${opt.kind}|${opt.key}`
    if (seen.has(comp)) continue
    seen.add(comp)
    out.push(opt)
  }
  return out
})

async function runCatalogSearch(): Promise<void> {
  const q = searchTerm.value.trim()
  if (!q) {
    searchHits.value = []
    return
  }
  const seq = ++searchSeq
  searching.value = true
  try {
    const res = await api.searchCatalog(q)
    if (seq !== searchSeq) return
    const next: TargetOption[] = []
    for (const obj of res.objects ?? []) {
      const key = annotationKeyObject(obj.server_id, obj.database_name, obj.schema_name, obj.name)
      if (key) {
        const qName = obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name
        next.push({
          kind: 'object',
          key,
          label: `[OBJ] ${obj.server_name} / ${obj.database_name} / ${qName}`,
        })
      }
    }
    for (const rt of res.routines ?? []) {
      const key = annotationKeyRoutine(rt.server_id, rt.database_name, rt.schema_name, rt.name)
      if (key) {
        const qName = rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name
        next.push({
          kind: 'routine',
          key,
          label: `[SP] ${rt.server_name} / ${rt.database_name} / ${qName}`,
        })
      }
    }
    for (const col of res.columns ?? []) {
      const srv = props.servers.find((s) =>
        (props.databasesByServer[s.id] ?? []).some((d) => d.id === col.database_id)
      )
      if (srv) {
        const key = annotationKeyColumn(srv.id, col.database_name, col.schema_name, col.object_name, col.name)
        if (key) {
          const qObj = col.schema_name ? `${col.schema_name}.${col.object_name}` : col.object_name
          next.push({
            kind: 'column',
            key,
            label: `[COL] ${srv.name} / ${col.database_name} / ${qObj}.${col.name}`,
          })
        }
      }
    }
    searchHits.value = next
    if (next[0] && !selectedTargetComposite.value) {
      selectedTargetComposite.value = `${next[0].kind}|${next[0].key}`
    }
  } catch {
    if (seq === searchSeq) searchHits.value = []
  } finally {
    if (seq === searchSeq) searching.value = false
  }
}

function submitDependency(): void {
  if (props.saving) return
  if (targetMode.value === 'external') {
    const target = externalTarget.value.trim()
    if (!target) return
    emit('add', { target_kind: 'external', target_key: target, notes: depNotes.value.trim() })
    externalTarget.value = ''
    depNotes.value = ''
    return
  }
  const sepIdx = selectedTargetComposite.value.indexOf('|')
  if (sepIdx <= 0) return
  const kind = selectedTargetComposite.value.slice(0, sepIdx)
  const key = selectedTargetComposite.value.slice(sepIdx + 1)
  emit('add', { target_kind: kind, target_key: key, notes: depNotes.value.trim() })
  selectedTargetComposite.value = ''
  depNotes.value = ''
}

const canAdd = computed(() => {
  if (props.saving) return false
  if (targetMode.value === 'external') return externalTarget.value.trim().length > 0
  return selectedTargetComposite.value.includes('|')
})
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
    <div class="flex items-center gap-2">
      <GitFork class="h-4 w-4 text-tejon-emerald-dark" />
      <h4 class="text-sm font-bold text-tejon-navy">{{ t('logbook.depsTitle') }}</h4>
    </div>

    <p v-if="selected.kind === 'server'" class="text-slate-500">
      {{ t('logbook.depsNotApplicable') }}
    </p>

    <div v-else class="space-y-3">
      <p v-if="nodeDependencies.length === 0" class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-2 text-slate-500">
        {{ t('logbook.depsEmpty') }}
      </p>

      <div v-else class="space-y-2">
        <div
          v-for="dep in nodeDependencies"
          :key="dep.id"
          :data-testid="`dep-item-${dep.id}`"
          class="flex items-start justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 p-2.5"
        >
          <div class="min-w-0 space-y-0.5">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="rounded bg-indigo-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-indigo-900">
                {{ dep.target_kind }}
              </span>
              <span class="font-semibold text-tejon-navy">
                {{ formatDependencyTargetLabel(dep, servers) }}
              </span>
            </div>
            <p v-if="dep.notes" class="text-slate-700">{{ dep.notes }}</p>
          </div>
          <button
            type="button"
            :data-testid="`dep-delete-btn-${dep.id}`"
            :aria-label="t('logbook.deleteDepAria', { target: formatDependencyTargetLabel(dep, servers) })"
            class="shrink-0 rounded p-1 text-red-700 hover:bg-red-100"
            @click="emit('request-delete', dep)"
          >
            <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      <form
        data-testid="logbook-dep-form"
        class="space-y-2.5 border-t border-slate-200 pt-3"
        @submit.prevent="submitDependency"
      >
        <div class="flex flex-wrap items-center gap-3">
          <span class="font-semibold text-slate-700">{{ t('logbook.depTargetTypeLabel') }}:</span>
          <label class="inline-flex cursor-pointer items-center gap-1">
            <input v-model="targetMode" type="radio" value="catalog" data-testid="dep-mode-catalog" />
            <span>{{ t('logbook.depTargetCatalog') }}</span>
          </label>
          <label class="inline-flex cursor-pointer items-center gap-1">
            <input v-model="targetMode" type="radio" value="external" data-testid="dep-mode-external" />
            <span>{{ t('logbook.depTargetExternal') }}</span>
          </label>
        </div>

        <div v-if="targetMode === 'catalog'" class="space-y-2">
          <div class="flex gap-2">
            <input
              v-model="searchTerm"
              type="text"
              data-testid="dep-catalog-search-input"
              :placeholder="t('logbook.depSearchPlaceholder')"
              class="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @keydown.enter.prevent="runCatalogSearch"
            />
            <button
              type="button"
              data-testid="dep-catalog-search-btn"
              :disabled="searching"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
              @click="runCatalogSearch"
            >
              <Search class="h-3.5 w-3.5" />
              {{ t('logbook.depSearchBtn') }}
            </button>
          </div>
          <select
            v-model="selectedTargetComposite"
            data-testid="dep-target-select"
            :aria-label="t('logbook.depSelectTargetPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
          >
            <option value="">{{ t('logbook.depSelectTargetPlaceholder') }}</option>
            <option v-for="opt in mergedOptions" :key="`${opt.kind}|${opt.key}`" :value="`${opt.kind}|${opt.key}`">
              {{ opt.label }}
            </option>
          </select>
        </div>

        <input
          v-else
          v-model="externalTarget"
          type="text"
          data-testid="dep-external-input"
          :placeholder="t('logbook.depExternalPlaceholder')"
          class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
        />

        <textarea
          v-model="depNotes"
          rows="2"
          data-testid="dep-notes-input"
          :placeholder="t('logbook.depNotesPlaceholder')"
          class="w-full rounded-lg border border-slate-300 p-2 text-xs focus:border-tejon-emerald focus:outline-none"
        />

        <button
          type="submit"
          data-testid="dep-add-btn"
          :disabled="!canAdd"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
        >
          <Plus class="h-3.5 w-3.5" />
          {{ saving ? t('logbook.addingDepBtn') : t('logbook.addDepBtn') }}
        </button>
      </form>
    </div>
  </div>
</template>
