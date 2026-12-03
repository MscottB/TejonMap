<script setup lang="ts">
import { ArrowLeft, ChevronRight, Database, Layers, Server } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import type { ServerOption } from './ManualLinkModal.vue'

const props = defineProps<{
  level: 1 | 2 | 3
  servers: ServerOption[]
  focusId: string
  activeServerLabel: string
  activeDbName: string
  selectedObjectCount: number
}>()

const emit = defineEmits<{
  (e: 'go-level1'): void
  (e: 'select-db', dbId: string, dbName: string): void
  (e: 'clear-db'): void
}>()

const { t } = useI18n()
const serversStore = useServersStore()

function onDbChange(event: Event): void {
  const select = event.target as HTMLSelectElement
  const dbId = select.value
  if (!dbId) {
    if (props.level === 3) {
      emit('clear-db')
    }
    return
  }
  const dbName = select.selectedOptions[0]?.dataset.dbname || select.selectedOptions[0]?.text || dbId
  emit('select-db', dbId, dbName)
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-2 text-xs shadow-sm">
    <nav aria-label="Breadcrumb" data-testid="map-breadcrumb" class="flex flex-wrap items-center gap-1.5">
      <button
        type="button"
        data-testid="breadcrumb-level1"
        class="inline-flex items-center gap-1 rounded-md px-2 py-1 font-semibold transition"
        :class="
          level === 1
            ? 'bg-slate-100 text-tejon-navy'
            : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'
        "
        @click="emit('go-level1')"
      >
        <Server class="h-3.5 w-3.5" />
        {{ t('map.breadcrumbTopology') }}
      </button>

      <template v-if="level >= 2 && activeDbName">
        <ChevronRight class="h-3.5 w-3.5 text-slate-400" />
        <span v-if="activeServerLabel" class="hidden text-slate-400 sm:inline">
          {{ activeServerLabel }} /
        </span>
        <button
          type="button"
          data-testid="breadcrumb-level2-db"
          class="inline-flex items-center gap-1 rounded-md px-2 py-1 font-semibold transition"
          :class="
            level === 2
              ? 'bg-emerald-50 text-tejon-emerald-dark'
              : 'text-slate-700 hover:bg-emerald-50 hover:text-tejon-emerald-dark'
          "
          @click="emit('select-db', focusId, activeDbName)"
        >
          <Database class="h-3.5 w-3.5" />
          {{ activeDbName }}
        </button>
      </template>

      <template v-if="level === 3">
        <ChevronRight class="h-3.5 w-3.5 text-slate-400" />
        <span
          data-testid="breadcrumb-level3"
          class="inline-flex items-center gap-1 rounded-md bg-indigo-50 px-2 py-1 font-semibold text-indigo-800"
        >
          <Layers class="h-3.5 w-3.5" />
          {{ t('map.level3Btn') }}
          <span v-if="selectedObjectCount > 0" class="rounded bg-indigo-200/70 px-1 text-[10px]">
            {{ selectedObjectCount }}
          </span>
        </span>
      </template>
    </nav>

    <div class="flex flex-wrap items-center gap-2">
      <button
        v-if="level > 1"
        type="button"
        data-testid="nav-up-level1-btn"
        class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-1 font-medium text-slate-700 hover:bg-slate-100"
        @click="emit('go-level1')"
      >
        <ArrowLeft class="h-3 w-3" />
        {{ t('map.upToLevel1') }}
      </button>

      <label class="flex items-center gap-1.5">
        <span class="font-semibold text-slate-700">{{ t('map.quickDbLabel') }}</span>
        <select
          :value="level === 1 ? '' : focusId"
          data-testid="level2-db-select"
          :disabled="servers.every((s) => s.databases.length === 0)"
          class="max-w-[260px] rounded-md border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-tejon-navy focus:border-tejon-emerald focus:outline-none disabled:bg-slate-100 disabled:text-slate-400"
          @change="onDbChange"
        >
          <option v-if="level === 1" value="" disabled>
            {{ t('map.quickDbPlaceholder') }}
          </option>
          <option v-if="level === 3" value="">
            {{ t('map.allDatabasesOption') }}
          </option>
          <optgroup
            v-for="srv in servers.filter((s) => s.databases.length > 0)"
            :key="srv.id"
            :label="srv.label"
          >
            <option
              v-for="db in srv.databases"
              :key="db.id"
              :value="db.id"
              :data-dbname="db.name"
              :title="serversStore.databaseNotes[annotationKeyDatabase(srv.id, db.name)] || undefined"
            >
              {{ srv.label }} / {{ db.name }}
            </option>
          </optgroup>
        </select>
      </label>
    </div>
  </div>
</template>
