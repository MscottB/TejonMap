<script setup lang="ts">
import { ChevronDown, ChevronRight, FolderOpen, Star } from 'lucide-vue-next'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from '../i18n'
import type { SavedQueryRecord, ServerView } from '../types/api'
import QueryActionMenu from './QueryActionMenu.vue'

interface QueryGroupSection {
  key: string
  label: string
  items: SavedQueryRecord[]
}

const props = defineProps<{
  queries: SavedQueryRecord[]
  servers: ServerView[]
  viewMode: 'table' | 'cards'
  groupByFolder: boolean
  expandedGroups: Record<string, boolean>
  page: number
  pageSize: number
  totalFiltered: number
  adHocDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'run', rec: SavedQueryRecord): void
  (e: 'inspect', rec: SavedQueryRecord): void
  (e: 'edit', rec: SavedQueryRecord): void
  (e: 'duplicate', rec: SavedQueryRecord): void
  (e: 'toggle-favorite', rec: SavedQueryRecord): void
  (e: 'add-basket', rec: SavedQueryRecord): void
  (e: 'copy-sql', rec: SavedQueryRecord): void
  (e: 'export-one', rec: SavedQueryRecord): void
  (e: 'request-delete', rec: SavedQueryRecord): void
  (e: 'toggle-group', key: string): void
  (e: 'update:page', page: number): void
  (e: 'update:pageSize', size: number): void
}>()

const { t } = useI18n()
const openMenuId = ref<string | null>(null)

const totalPages = computed(() => Math.max(1, Math.ceil(props.totalFiltered / props.pageSize)))

const pagedQueries = computed(() => {
  const start = (props.page - 1) * props.pageSize
  return props.queries.slice(start, start + props.pageSize)
})

const sections = computed<QueryGroupSection[]>(() => {
  if (!props.groupByFolder) {
    return [{ key: '__all__', label: '', items: pagedQueries.value }]
  }
  const map = new Map<string, SavedQueryRecord[]>()
  for (const q of pagedQueries.value) {
    const key = q.group_name.trim() || ''
    const list = map.get(key)
    if (list) list.push(q)
    else map.set(key, [q])
  }
  return Array.from(map.entries())
    .sort(([a], [b]) => {
      if (a === '' && b !== '') return 1
      if (a !== '' && b === '') return -1
      return a.localeCompare(b)
    })
    .map(([key, items]) => ({
      key: key || '__ungrouped__',
      label: key || t('queries.ungrouped'),
      items,
    }))
})

// Sections only hold the current page; the header needs the folder's size across all pages.
const groupTotals = computed(() => {
  const totals = new Map<string, number>()
  for (const q of props.queries) {
    const key = q.group_name.trim() || '__ungrouped__'
    totals.set(key, (totals.get(key) ?? 0) + 1)
  }
  return totals
})

function groupCountLabel(section: QueryGroupSection): string {
  const total = groupTotals.value.get(section.key) ?? section.items.length
  return section.items.length < total ? `${section.items.length} / ${total}` : String(total)
}

function serverNameFor(serverId: string): string {
  return props.servers.find((s) => s.id === serverId)?.name || serverId
}

function isGroupExpanded(key: string): boolean {
  return props.expandedGroups[key] !== false
}

function toggleMenu(id: string): void {
  openMenuId.value = openMenuId.value === id ? null : id
}

function closeMenu(): void {
  openMenuId.value = null
}

type RowAction =
  | 'run'
  | 'inspect'
  | 'edit'
  | 'duplicate'
  | 'add-basket'
  | 'copy-sql'
  | 'export-one'
  | 'request-delete'

function onRowAction(rec: SavedQueryRecord, action: RowAction): void {
  closeMenu()
  switch (action) {
    case 'run': emit('run', rec); break
    case 'inspect': emit('inspect', rec); break
    case 'edit': emit('edit', rec); break
    case 'duplicate': emit('duplicate', rec); break
    case 'add-basket': emit('add-basket', rec); break
    case 'copy-sql': emit('copy-sql', rec); break
    case 'export-one': emit('export-one', rec); break
    case 'request-delete': emit('request-delete', rec); break
  }
}

function onDocumentClick(event: MouseEvent): void {
  if (!openMenuId.value) return
  const target = event.target as HTMLElement | null
  if (target?.closest('[data-query-menu-popup="true"], [data-query-menu-trigger="true"]')) return
  closeMenu()
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && openMenuId.value) {
    closeMenu()
  }
}

// The popup is position:fixed at the spot where its trigger was: once anything scrolls or the window resizes it would float away.
function onViewportChange(event: Event): void {
  if (!openMenuId.value) return
  const target = event.target
  if (target instanceof Element && target.closest('[data-query-menu-popup="true"]')) return
  closeMenu()
}

onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  document.addEventListener('keydown', onDocumentKeydown)
  window.addEventListener('scroll', onViewportChange, true)
  window.addEventListener('resize', onViewportChange)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocumentClick)
  document.removeEventListener('keydown', onDocumentKeydown)
  window.removeEventListener('scroll', onViewportChange, true)
  window.removeEventListener('resize', onViewportChange)
})
</script>

<template>
  <div class="space-y-3">
    <div
      v-if="queries.length === 0"
      data-testid="queries-empty-state"
      class="rounded-xl border border-dashed border-slate-300 bg-white py-12 text-center text-xs text-slate-500"
    >
      {{ t('queries.emptyList') }}
    </div>

    <div v-for="section in sections" v-else :key="section.key" class="overflow-visible rounded-xl border border-slate-200 bg-white shadow-sm">
      <button
        v-if="groupByFolder"
        type="button"
        :data-testid="`query-group-header-${section.key}`"
        class="flex w-full items-center justify-between border-b border-slate-200 bg-slate-50 px-4 py-2 text-left text-xs font-bold text-tejon-navy hover:bg-slate-100"
        @click="emit('toggle-group', section.key)"
      >
        <span class="inline-flex items-center gap-2">
          <ChevronDown v-if="isGroupExpanded(section.key)" class="h-3.5 w-3.5 text-slate-500" />
          <ChevronRight v-else class="h-3.5 w-3.5 text-slate-500" />
          <FolderOpen class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          <span>{{ section.label }}</span>
        </span>
        <span class="rounded-full bg-slate-200 px-2 py-0.5 text-[10px] text-slate-700">
          {{ groupCountLabel(section) }}
        </span>
      </button>

      <template v-if="!groupByFolder || isGroupExpanded(section.key)">
        <div v-if="viewMode === 'table'" class="overflow-x-auto">
          <table class="min-w-full border-collapse text-left text-xs">
            <thead class="bg-slate-50 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              <tr class="border-b border-slate-200">
                <th class="w-9 px-3 py-2.5 text-center">★</th>
                <th class="px-3 py-2.5">{{ t('queries.colQuery') }}</th>
                <th class="px-3 py-2.5">{{ t('queries.colTarget') }}</th>
                <th class="px-3 py-2.5">{{ t('queries.colGroup') }}</th>
                <th class="px-3 py-2.5 text-right">{{ t('queries.colActions') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr
                v-for="item in section.items"
                :key="item.id"
                :data-testid="`saved-query-item-${item.id}`"
                class="align-middle hover:bg-slate-50/80"
              >
                <td class="px-3 py-2.5 text-center">
                  <button
                    type="button"
                    :data-testid="`query-star-btn-${item.id}`"
                    :aria-label="t('queries.favoriteBtnAria')"
                    :aria-pressed="item.is_favorite"
                    class="rounded p-1 hover:bg-slate-100"
                    @click="emit('toggle-favorite', item)"
                  >
                    <Star class="h-3.5 w-3.5" :class="item.is_favorite ? 'fill-amber-400 text-amber-500' : 'text-slate-300'" />
                  </button>
                </td>
                <td class="max-w-md px-3 py-2.5">
                  <button
                    type="button"
                    class="text-left font-semibold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                    @click="emit('inspect', item)"
                  >
                    {{ item.title }}
                  </button>
                  <p class="mt-0.5 truncate text-[11px] text-slate-500">
                    {{ item.description || t('queries.noDescription') }}
                  </p>
                  <div v-if="item.tags?.length" class="mt-1 flex flex-wrap gap-1">
                    <span
                      v-for="tg in item.tags.slice(0, 3)"
                      :key="tg"
                      class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600"
                    >
                      #{{ tg }}
                    </span>
                    <span v-if="item.tags.length > 3" class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-500">
                      +{{ item.tags.length - 3 }}
                    </span>
                  </div>
                </td>
                <td class="px-3 py-2.5">
                  <p class="font-medium text-slate-800">{{ serverNameFor(item.server_id) }}</p>
                  <p v-if="item.database_name" class="text-[11px] text-slate-500">{{ item.database_name }}</p>
                  <span v-if="item.recommended_account" class="mt-0.5 inline-block rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] text-emerald-800">
                    {{ item.recommended_account }}
                  </span>
                </td>
                <td class="px-3 py-2.5 text-slate-700">
                  <span class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px]">
                    {{ item.group_name || t('queries.ungrouped') }}
                  </span>
                </td>
                <td class="px-3 py-2.5 text-right">
                  <QueryActionMenu
                    :query="item"
                    :is-open="openMenuId === item.id"
                    :ad-hoc-disabled="adHocDisabled"
                    @toggle-menu="toggleMenu"
                    @run="onRowAction($event, 'run')"
                    @inspect="onRowAction($event, 'inspect')"
                    @edit="onRowAction($event, 'edit')"
                    @duplicate="onRowAction($event, 'duplicate')"
                    @add-basket="onRowAction($event, 'add-basket')"
                    @copy-sql="onRowAction($event, 'copy-sql')"
                    @export-one="onRowAction($event, 'export-one')"
                    @request-delete="onRowAction($event, 'request-delete')"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-else class="grid grid-cols-1 gap-3 p-3 md:grid-cols-2 xl:grid-cols-3">
          <div
            v-for="item in section.items"
            :key="item.id"
            :data-testid="`saved-query-item-${item.id}`"
            class="flex flex-col justify-between gap-2.5 rounded-xl border border-slate-200 bg-white p-3.5 text-xs shadow-sm hover:border-slate-300"
          >
            <div class="space-y-1.5">
              <div class="flex items-start justify-between gap-2">
                <button
                  type="button"
                  class="text-left text-sm font-bold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                  @click="emit('inspect', item)"
                >
                  {{ item.title }}
                </button>
                <button
                  type="button"
                  :data-testid="`query-star-btn-${item.id}`"
                  :aria-label="t('queries.favoriteBtnAria')"
                  :aria-pressed="item.is_favorite"
                  class="shrink-0 rounded p-1 hover:bg-slate-100"
                  @click="emit('toggle-favorite', item)"
                >
                  <Star class="h-3.5 w-3.5" :class="item.is_favorite ? 'fill-amber-400 text-amber-500' : 'text-slate-300'" />
                </button>
              </div>
              <p class="line-clamp-2 text-[11px] text-slate-600">{{ item.description || t('queries.noDescription') }}</p>
              <p class="text-[11px] text-slate-500">
                {{ serverNameFor(item.server_id) }}<span v-if="item.database_name"> · {{ item.database_name }}</span>
                <span v-if="item.group_name"> · {{ item.group_name }}</span>
              </p>
              <div v-if="item.tags?.length" class="flex flex-wrap gap-1">
                <span v-for="tg in item.tags.slice(0, 3)" :key="tg" class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                  #{{ tg }}
                </span>
                <span v-if="item.tags.length > 3" class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-500">
                  +{{ item.tags.length - 3 }}
                </span>
              </div>
            </div>
            <div class="flex items-center justify-between border-t border-slate-100 pt-2">
              <span v-if="item.recommended_account" class="truncate rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] text-emerald-800">
                {{ item.recommended_account }}
              </span>
              <span v-else />
              <QueryActionMenu
                :query="item"
                :is-open="openMenuId === item.id"
                :ad-hoc-disabled="adHocDisabled"
                @toggle-menu="toggleMenu"
                @run="onRowAction($event, 'run')"
                @inspect="onRowAction($event, 'inspect')"
                @edit="onRowAction($event, 'edit')"
                @duplicate="onRowAction($event, 'duplicate')"
                @add-basket="onRowAction($event, 'add-basket')"
                @copy-sql="onRowAction($event, 'copy-sql')"
                @export-one="onRowAction($event, 'export-one')"
                @request-delete="onRowAction($event, 'request-delete')"
              />
            </div>
          </div>
        </div>
      </template>
    </div>

    <div
      v-if="totalFiltered > 0"
      class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs text-slate-600 shadow-sm"
    >
      <div class="flex items-center gap-2">
        <span>{{ t('queries.perPage') }}:</span>
        <select
          :value="pageSize"
          data-testid="queries-pagesize-select"
          class="rounded border border-slate-300 bg-white px-2 py-1 text-xs"
          @change="emit('update:pageSize', Number(($event.target as HTMLSelectElement).value))"
        >
          <option :value="25">25</option>
          <option :value="50">50</option>
          <option :value="100">100</option>
        </select>
      </div>

      <div class="flex items-center gap-2">
        <button
          type="button"
          data-testid="queries-prev-page"
          :disabled="page <= 1"
          class="rounded border border-slate-300 px-2.5 py-1 font-medium hover:bg-slate-50 disabled:opacity-45"
          @click="emit('update:page', Math.max(1, page - 1))"
        >
          {{ t('queries.prevPage') }}
        </button>
        <span>{{ t('queries.pageStatus', { page, pages: totalPages }) }}</span>
        <button
          type="button"
          data-testid="queries-next-page"
          :disabled="page >= totalPages"
          class="rounded border border-slate-300 px-2.5 py-1 font-medium hover:bg-slate-50 disabled:opacity-45"
          @click="emit('update:page', Math.min(totalPages, page + 1))"
        >
          {{ t('queries.nextPage') }}
        </button>
      </div>
    </div>
  </div>
</template>
