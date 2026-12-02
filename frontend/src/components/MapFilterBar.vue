<script setup lang="ts">
import { Search, Sparkles } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { EngineKind, GraphFilter, SearchObjectHit } from '../types/api'

defineProps<{
  level: 1 | 2 | 3
  filter: GraphFilter
  focusId: string
  allDatabases: Array<{ id: string; name: string; serverLabel: string }>
  showPrincipals: boolean
  hideSystemPrincipals: boolean
  hideIsolatedNodes: boolean
  hiddenPrincipalCount: number
  hasPayloadNodes: boolean
  erSearchQuery: string
  erSearchHits: SearchObjectHit[]
  selectedObjectIds: string[]
}>()

const emit = defineEmits<{
  (e: 'toggle-engine', engine: EngineKind): void
  (e: 'toggle-provenance', prov: string): void
  (e: 'update:showUnmapped', val: boolean): void
  (e: 'update:showSession', val: boolean): void
  (e: 'update:showPrincipals', val: boolean): void
  (e: 'update:hideSystemPrincipals', val: boolean): void
  (e: 'update:hideIsolatedNodes', val: boolean): void
  (e: 'update:erSearchQuery', val: string): void
  (e: 'drill-db', dbId: string, dbName: string): void
  (e: 'search-er'): void
  (e: 'add-er-hit', hit: SearchObjectHit): void
  (e: 'remove-er-object', id: string): void
  (e: 'add-er-basket'): void
}>()

const { t } = useI18n()

const engineChoices: Array<{ value: EngineKind; label: string }> = [
  { value: 'mssql', label: 'SQL Server' },
  { value: 'postgres', label: 'PostgreSQL' },
  { value: 'mysql', label: 'MySQL' },
  { value: 'mariadb', label: 'MariaDB' },
  { value: 'oracle', label: 'Oracle' },
]

const provenanceChoices = ['catalog', 'code', 'session', 'manual']
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs shadow-sm">
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-semibold text-slate-700">{{ t('map.enginesLabel') }}</span>
        <label
          v-for="eng in engineChoices"
          :key="eng.value"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.engines.includes(eng.value)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('toggle-engine', eng.value)"
          />
          {{ eng.label }}
        </label>

        <span class="ml-2 font-semibold text-slate-700">{{ t('map.provenanceLabel') }}</span>
        <label
          v-for="prov in provenanceChoices"
          :key="prov"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.provenances.includes(prov)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('toggle-provenance', prov)"
          />
          {{ prov }}
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-4">
        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="filter.show_unmapped_nodes"
            type="checkbox"
            data-testid="filter-unmapped-nodes"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showUnmapped', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.unmappedToggle') }}
        </label>

        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="filter.show_session_bridges"
            type="checkbox"
            data-testid="filter-session-bridges"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showSession', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.sessionToggle') }}
        </label>

        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="hideIsolatedNodes"
            type="checkbox"
            data-testid="toggle-hide-isolated"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:hideIsolatedNodes', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.hideIsolatedNodes') }}
        </label>
      </div>
    </div>

    <div
      v-if="level === 2"
      class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-100/70 px-3 py-2 text-xs"
    >
      <div v-if="allDatabases.length > 0" class="flex flex-wrap items-center gap-2">
        <span class="font-semibold text-slate-700">{{ t('map.activeDbLabel') }}</span>
        <select
          :value="focusId"
          data-testid="level2-db-select"
          class="rounded border border-slate-300 bg-white px-2.5 py-1 text-xs"
          @change="emit('drill-db', ($event.target as HTMLSelectElement).value, ($event.target as HTMLSelectElement).selectedOptions[0]?.text || '')"
        >
          <option v-for="db in allDatabases" :key="db.id" :value="db.id">
            {{ db.serverLabel }} / {{ db.name }}
          </option>
        </select>
      </div>

      <div class="flex flex-wrap items-center gap-3">
        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="showPrincipals"
            type="checkbox"
            data-testid="toggle-show-principals"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showPrincipals', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.showPrincipals', { count: hiddenPrincipalCount }) }}
        </label>

        <label
          v-if="showPrincipals"
          class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-600"
        >
          <input
            :checked="hideSystemPrincipals"
            type="checkbox"
            data-testid="toggle-hide-system-principals"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:hideSystemPrincipals', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.hideSystemPrincipals') }}
        </label>
      </div>
    </div>

    <div
      v-if="level === 3"
      class="space-y-2 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs shadow-sm"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-slate-600">
          <span class="font-semibold text-tejon-navy">{{ t('map.erFocusedPrefix') }}</span>
          {{ t('map.erFocusedDesc') }}
        </p>
        <button
          v-if="hasPayloadNodes"
          type="button"
          data-testid="add-er-to-basket-btn"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-er-basket')"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('map.addErBasketBtn') }}
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <input
          :value="erSearchQuery"
          type="text"
          data-testid="er-search-input"
          :placeholder="t('map.erSearchPlaceholder')"
          class="w-64 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
          @input="emit('update:erSearchQuery', ($event.target as HTMLInputElement).value)"
          @keyup.enter="emit('search-er')"
        />
        <button
          type="button"
          data-testid="er-search-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('search-er')"
        >
          <Search class="h-3.5 w-3.5" />
          {{ t('map.erSearchBtn') }}
        </button>

        <span
          v-for="oid in selectedObjectIds"
          :key="oid"
          class="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-0.5 font-medium text-indigo-800 border border-indigo-200"
        >
          {{ oid }}
          <button type="button" class="text-indigo-500 hover:text-indigo-900" @click="emit('remove-er-object', oid)">
            ×
          </button>
        </span>
      </div>

      <div v-if="erSearchHits.length > 0" class="flex flex-wrap gap-1.5 pt-1">
        <button
          v-for="hit in erSearchHits"
          :key="hit.id"
          type="button"
          class="rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] hover:border-tejon-emerald hover:bg-emerald-50"
          @click="emit('add-er-hit', hit)"
        >
          + {{ hit.database_name }}.{{ hit.schema_name ? `${hit.schema_name}.` : '' }}{{ hit.name }}
        </button>
      </div>
    </div>
  </div>
</template>
