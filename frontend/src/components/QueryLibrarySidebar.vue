<script setup lang="ts">
import { computed } from 'vue'
import { Download, FolderOpen, Plus, Search, Star, Upload } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { SavedQueryRecord, ServerView } from '../types/api'

const props = defineProps<{
  queries: SavedQueryRecord[]
  servers: ServerView[]
  selectedId: string
  searchQuery: string
  selectedGroup: string
  selectedServerId: string
  selectedTag: string
  onlyFavorites: boolean
}>()

const emit = defineEmits<{
  (e: 'update:searchQuery', val: string): void
  (e: 'update:selectedGroup', val: string): void
  (e: 'update:selectedServerId', val: string): void
  (e: 'update:selectedTag', val: string): void
  (e: 'update:onlyFavorites', val: boolean): void
  (e: 'select-query', rec: SavedQueryRecord): void
  (e: 'toggle-favorite', rec: SavedQueryRecord): void
  (e: 'new-query'): void
  (e: 'export-library'): void
  (e: 'open-import'): void
}>()

const { t } = useI18n()

const availableGroups = computed(() => {
  const set = new Set<string>()
  for (const q of props.queries) {
    if (q.group_name.trim()) set.add(q.group_name.trim())
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const availableTags = computed(() => {
  const set = new Set<string>()
  for (const q of props.queries) {
    for (const tag of q.tags ?? []) {
      if (tag.trim()) set.add(tag.trim())
    }
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const filteredQueries = computed(() => {
  const needle = props.searchQuery.trim().toLowerCase()
  return props.queries.filter((q) => {
    if (props.onlyFavorites && !q.is_favorite) return false
    if (props.selectedServerId && q.server_id !== props.selectedServerId) return false
    if (props.selectedGroup && q.group_name.trim() !== props.selectedGroup) return false
    if (props.selectedTag && !(q.tags ?? []).some((tg) => tg.toLowerCase() === props.selectedTag.toLowerCase())) {
      return false
    }
    if (!needle) return true
    return (
      q.title.toLowerCase().includes(needle) ||
      q.description.toLowerCase().includes(needle) ||
      q.sql_text.toLowerCase().includes(needle) ||
      q.database_name.toLowerCase().includes(needle) ||
      q.group_name.toLowerCase().includes(needle) ||
      (q.tags ?? []).some((tg) => tg.toLowerCase().includes(needle))
    )
  })
})

const groupedSections = computed(() => {
  const map = new Map<string, SavedQueryRecord[]>()
  for (const q of filteredQueries.value) {
    const key = q.group_name.trim() || ''
    const list = map.get(key)
    if (list) list.push(q)
    else map.set(key, [q])
  }
  const entries = Array.from(map.entries()).sort(([a], [b]) => {
    if (a === '' && b !== '') return 1
    if (a !== '' && b === '') return -1
    return a.localeCompare(b)
  })
  return entries.map(([groupKey, items]) => ({
    key: groupKey || '__ungrouped__',
    label: groupKey || t('queries.ungrouped'),
    items,
  }))
})

function serverNameFor(serverId: string): string {
  return props.servers.find((s) => s.id === serverId)?.name || serverId
}
</script>

<template>
  <aside class="flex flex-col gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <button
        type="button"
        data-testid="query-new-btn"
        class="inline-flex flex-1 items-center justify-center gap-1 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
        @click="emit('new-query')"
      >
        <Plus class="h-3.5 w-3.5" />
        {{ t('queries.newBtn') }}
      </button>
      <button
        type="button"
        data-testid="query-export-lib-btn"
        :title="t('queries.exportLibBtn')"
        class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
        @click="emit('export-library')"
      >
        <Download class="h-3.5 w-3.5" />
      </button>
      <button
        type="button"
        data-testid="query-import-lib-btn"
        :title="t('queries.importBtn')"
        class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
        @click="emit('open-import')"
      >
        <Upload class="h-3.5 w-3.5" />
      </button>
    </div>

    <div class="relative">
      <Search class="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-slate-400" />
      <input
        :value="searchQuery"
        type="text"
        data-testid="query-search-input"
        :placeholder="t('queries.searchPlaceholder')"
        class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
        @input="emit('update:searchQuery', ($event.target as HTMLInputElement).value)"
      />
    </div>

    <div class="grid grid-cols-2 gap-1.5 text-xs">
      <select
        :value="selectedGroup"
        data-testid="query-group-filter"
        class="rounded border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
        @change="emit('update:selectedGroup', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">{{ t('queries.allGroups') }}</option>
        <option v-for="grp in availableGroups" :key="grp" :value="grp">{{ grp }}</option>
      </select>

      <select
        :value="selectedServerId"
        data-testid="query-server-filter"
        class="rounded border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
        @change="emit('update:selectedServerId', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">{{ t('queries.allServers') }}</option>
        <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }}</option>
      </select>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
      <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
        <input
          :checked="onlyFavorites"
          type="checkbox"
          data-testid="query-favorites-filter"
          class="rounded border-slate-300 text-amber-500 focus:ring-amber-500"
          @change="emit('update:onlyFavorites', ($event.target as HTMLInputElement).checked)"
        />
        <Star class="h-3.5 w-3.5 fill-amber-400 text-amber-500" />
        {{ t('queries.favoritesOnly') }}
      </label>

      <select
        v-if="availableTags.length > 0"
        :value="selectedTag"
        data-testid="query-tag-filter"
        class="max-w-[130px] rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:outline-none"
        @change="emit('update:selectedTag', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">{{ t('queries.allTags') }}</option>
        <option v-for="tg in availableTags" :key="tg" :value="tg">#{{ tg }}</option>
      </select>
    </div>

    <div v-if="groupedSections.length === 0" class="py-6 text-center text-xs text-slate-400">
      {{ t('queries.emptyList') }}
    </div>

    <div v-else class="max-h-[540px] space-y-2 overflow-y-auto pr-1">
      <details
        v-for="section in groupedSections"
        :key="section.key"
        open
        class="rounded-lg border border-slate-200 bg-slate-50/60"
      >
        <summary class="flex cursor-pointer items-center justify-between px-2.5 py-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-600">
          <span class="inline-flex items-center gap-1.5">
            <FolderOpen class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            {{ section.label }}
          </span>
          <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px]">{{ section.items.length }}</span>
        </summary>
        <div class="space-y-1 p-1.5">
          <div
            v-for="item in section.items"
            :key="item.id"
            :data-testid="`saved-query-item-${item.id}`"
            class="flex items-start justify-between gap-1 rounded-md border p-2 text-xs transition"
            :class="
              selectedId === item.id
                ? 'border-tejon-emerald bg-emerald-50/70'
                : 'border-slate-200 bg-white hover:border-slate-300'
            "
          >
            <button
              type="button"
              class="min-w-0 flex-1 text-left"
              @click="emit('select-query', item)"
            >
              <p class="truncate font-semibold text-tejon-navy">{{ item.title }}</p>
              <p class="truncate text-[11px] text-slate-500">
                {{ serverNameFor(item.server_id) }}<span v-if="item.database_name"> · {{ item.database_name }}</span>
              </p>
              <div v-if="item.tags?.length" class="mt-1 flex flex-wrap gap-1">
                <span
                  v-for="tg in item.tags.slice(0, 4)"
                  :key="tg"
                  class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600"
                >
                  #{{ tg }}
                </span>
              </div>
            </button>
            <button
              type="button"
              :data-testid="`query-star-btn-${item.id}`"
              :aria-label="t('queries.favoriteBtnAria')"
              :aria-pressed="item.is_favorite"
              class="shrink-0 rounded p-1 text-slate-400 hover:bg-slate-100"
              @click.stop="emit('toggle-favorite', item)"
            >
              <Star
                class="h-3.5 w-3.5"
                :class="item.is_favorite ? 'fill-amber-400 text-amber-500' : 'text-slate-300'"
              />
            </button>
          </div>
        </div>
      </details>
    </div>
  </aside>
</template>
