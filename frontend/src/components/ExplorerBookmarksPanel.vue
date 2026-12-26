<script setup lang="ts">
import {
  Check,
  ChevronDown,
  ChevronRight,
  Code2,
  Database,
  Folder,
  FolderInput,
  Pencil,
  Play,
  Server,
  Star,
  Table2,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import CatalogMarkerFilter from './CatalogMarkerFilter.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import {
  dbStatusBadgeClass,
  extractDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import {
  countMarkerFilters,
  extractMarkerType,
  markerBadgeClass,
  matchesMarkerFilter,
  stripSystemBookmarkTags,
  type MarkerFilter,
  type MarkerType,
} from '../utils/markers'
import { groupBookmarksByFolder } from '../utils/permissionGroups'
import { formatSizeMB, sumDeduplicatedBookmarkSizeMB } from '../utils/storageSizing'
import { getApi, type CatalogBookmarkRecord } from '../types/api'

const props = defineProps<{
  bookmarks: CatalogBookmarkRecord[]
}>()

const emit = defineEmits<{
  (e: 'select', rec: CatalogBookmarkRecord): void
  (e: 'create-query', rec: CatalogBookmarkRecord): void
  (e: 'bookmark-updated', rec: CatalogBookmarkRecord): void
}>()

const { t } = useI18n()
const PAGE_SIZE = 50
const filterText = ref('')
const markerFilter = ref<MarkerFilter>('')
const groupFilter = ref<string>('') // '' = all, '__ungrouped__' = ungrouped, else lowercase group key
const sortMode = ref<'default' | 'size_desc'>('default')
const limit = ref(PAGE_SIZE)
const collapsedGroups = ref<Set<string>>(new Set())

// Inline group rename state
const renamingGroupKey = ref<string | null>(null)
const renameDraft = ref('')
const savingGroupOp = ref(false)
const groupNotice = ref<string | null>(null)
const groupError = ref<string | null>(null)

// Inline per-item move-to-group state
const movingItemKey = ref<string | null>(null)
const moveDraft = ref('')

// "any" is zeroed: every row here is already a bookmark, so that chip would filter nothing.
const markerCounts = computed(() => ({ ...countMarkerFilters(props.bookmarks), any: 0 }))

const allGrouping = computed(() => groupBookmarksByFolder(props.bookmarks))
const existingGroupNames = computed(() => allGrouping.value.groupNames)
const hasNamedGroups = computed(() => existingGroupNames.value.length > 0)
const hasAnySize = computed(() => props.bookmarks.some((b) => (b.size_mb ?? 0) > 0))

function bookmarkSizeTooltip(item: CatalogBookmarkRecord): string {
  const parts: string[] = []
  if ((item.storage_data_mb ?? 0) > 0) parts.push(`${t('storage.data')}: ${formatSizeMB(item.storage_data_mb)}`)
  if ((item.storage_index_mb ?? 0) > 0) parts.push(`${t('storage.indexes')}: ${formatSizeMB(item.storage_index_mb)}`)
  if ((item.storage_log_mb ?? 0) > 0) parts.push(`${t('storage.log')}: ${formatSizeMB(item.storage_log_mb)}`)
  if ((item.storage_lob_mb ?? 0) > 0) parts.push(`${t('storage.lob')}: ${formatSizeMB(item.storage_lob_mb)}`)
  if ((item.storage_free_mb ?? 0) > 0) parts.push(`${t('storage.free')}: ${formatSizeMB(item.storage_free_mb)}`)
  return parts.length > 0 ? parts.join(' · ') : t('storage.readOnlyMetaHint')
}

function markerLabel(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return t('bookmarks.marker_critical')
    case 'important':
      return t('bookmarks.marker_important')
    case 'review':
      return t('bookmarks.marker_review')
    case 'deprecated':
      return t('bookmarks.marker_deprecated')
  }
}

const filtered = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  const gf = groupFilter.value
  return props.bookmarks.filter((item) => {
    if (!matchesMarkerFilter(item, markerFilter.value)) return false
    if (gf === '__ungrouped__') {
      if ((item.group_name || '').trim() !== '') return false
    } else if (gf) {
      if ((item.group_name || '').trim().toLowerCase() !== gf) return false
    }
    if (!needle) return true
    return (
      item.label.toLowerCase().includes(needle) ||
      item.group_name.toLowerCase().includes(needle) ||
      item.recommended_account.toLowerCase().includes(needle) ||
      item.tags.some((tag) => tag.toLowerCase().includes(needle))
    )
  })
})

const filteredTotalSizeMB = computed(() => sumDeduplicatedBookmarkSizeMB(filtered.value))

const allFilteredFolders = computed(() => {
  const folders = groupBookmarksByFolder(filtered.value).folders.map((folder) => {
    const allItems =
      sortMode.value === 'size_desc'
        ? [...folder.items].sort((a, b) => (b.size_mb ?? 0) - (a.size_mb ?? 0))
        : folder.items
    return {
      ...folder,
      allItems,
      totalCount: allItems.length,
      totalSizeMB: sumDeduplicatedBookmarkSizeMB(allItems),
    }
  })
  if (sortMode.value !== 'size_desc') return folders
  return folders.sort((a, b) => {
    if (a.isUngrouped !== b.isUngrouped) return a.isUngrouped ? 1 : -1
    if (b.totalSizeMB !== a.totalSizeMB) return b.totalSizeMB - a.totalSizeMB
    return a.name.localeCompare(b.name)
  })
})

const visibleFolders = computed(() => {
  let remaining = limit.value
  return allFilteredFolders.value.map((folder) => {
    if (collapsedGroups.value.has(folder.key)) {
      return { ...folder, items: [] as CatalogBookmarkRecord[], hiddenCount: folder.totalCount }
    }
    const items = remaining > 0 ? folder.allItems.slice(0, remaining) : []
    remaining -= items.length
    return {
      ...folder,
      items,
      hiddenCount: folder.totalCount - items.length,
    }
  })
})

const allCollapsed = computed(
  () =>
    visibleFolders.value.length > 0 &&
    visibleFolders.value.every((f) => collapsedGroups.value.has(f.key))
)

function toggleGroupCollapsed(key: string): void {
  const next = new Set(collapsedGroups.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedGroups.value = next
}

function toggleAllGroups(): void {
  if (allCollapsed.value) {
    collapsedGroups.value = new Set()
  } else {
    collapsedGroups.value = new Set(visibleFolders.value.map((f) => f.key))
  }
}

function startRenameGroup(key: string, currentName: string): void {
  movingItemKey.value = null
  renamingGroupKey.value = key
  renameDraft.value = currentName
  groupNotice.value = null
  groupError.value = null
}

function cancelRenameGroup(): void {
  renamingGroupKey.value = null
  renameDraft.value = ''
}

const pendingRenameConfirm = ref<{
  groupKey: string
  nextName: string
  mode: 'merge' | 'ungroup'
  count: number
} | null>(null)

async function executeRenameGroup(groupKey: string, nextName: string): Promise<void> {
  const client = getApi()
  if (typeof client.upsertCatalogBookmark !== 'function' || savingGroupOp.value) return
  const targets = props.bookmarks.filter((b) => (b.group_name || '').trim().toLowerCase() === groupKey)
  if (targets.length === 0) {
    cancelRenameGroup()
    return
  }
  savingGroupOp.value = true
  groupError.value = null
  groupNotice.value = null
  try {
    const results = await Promise.allSettled(
      targets.map((item) =>
        client.upsertCatalogBookmark!({
          ...item,
          group_name: nextName,
          tags: [...item.tags],
          updated_at: '',
        })
      )
    )
    let succeeded = 0
    let firstError: string | null = null
    for (const r of results) {
      if (r.status === 'fulfilled') {
        succeeded++
        emit('bookmark-updated', r.value)
      } else if (!firstError) {
        firstError = r.reason instanceof Error ? r.reason.message : String(r.reason)
      }
    }
    const failed = targets.length - succeeded
    if (failed === 0) {
      if (groupFilter.value === groupKey) {
        groupFilter.value = nextName ? nextName.toLowerCase() : '__ungrouped__'
      }
      groupNotice.value = t('bookmarks.groupUpdatedNotice', { count: succeeded })
      cancelRenameGroup()
    } else {
      groupNotice.value = t('bookmarks.groupPartialNotice', {
        succeeded,
        total: targets.length,
        failed,
      })
      groupError.value = firstError
    }
  } finally {
    savingGroupOp.value = false
  }
}

async function applyRenameGroup(groupKey: string): Promise<void> {
  const client = getApi()
  if (typeof client.upsertCatalogBookmark !== 'function' || savingGroupOp.value) return
  const nextName = renameDraft.value.trim()
  const targets = props.bookmarks.filter((b) => (b.group_name || '').trim().toLowerCase() === groupKey)
  if (targets.length === 0) {
    cancelRenameGroup()
    return
  }
  const nextKey = nextName.toLowerCase()
  if (!nextName) {
    pendingRenameConfirm.value = { groupKey, nextName: '', mode: 'ungroup', count: targets.length }
    return
  }
  if (
    nextKey !== groupKey &&
    props.bookmarks.some((b) => (b.group_name || '').trim().toLowerCase() === nextKey)
  ) {
    pendingRenameConfirm.value = { groupKey, nextName, mode: 'merge', count: targets.length }
    return
  }
  await executeRenameGroup(groupKey, nextName)
}

async function confirmPendingRename(): Promise<void> {
  const pending = pendingRenameConfirm.value
  if (!pending) return
  pendingRenameConfirm.value = null
  await executeRenameGroup(pending.groupKey, pending.nextName)
}

function itemKeyOf(item: CatalogBookmarkRecord): string {
  return item.id || `${item.target_kind}:${item.target_id}`
}

function startMoveItem(item: CatalogBookmarkRecord): void {
  renamingGroupKey.value = null
  const key = itemKeyOf(item)
  if (movingItemKey.value === key) {
    movingItemKey.value = null
    return
  }
  movingItemKey.value = key
  moveDraft.value = item.group_name || ''
  groupNotice.value = null
  groupError.value = null
}

async function applyMoveItem(item: CatalogBookmarkRecord): Promise<void> {
  const client = getApi()
  if (typeof client.upsertCatalogBookmark !== 'function' || savingGroupOp.value) return
  savingGroupOp.value = true
  groupError.value = null
  groupNotice.value = null
  try {
    const saved = await client.upsertCatalogBookmark({
      ...item,
      group_name: moveDraft.value.trim(),
      tags: [...item.tags],
      updated_at: '',
    })
    emit('bookmark-updated', saved)
    groupNotice.value = t('bookmarks.groupUpdatedNotice', { count: 1 })
    movingItemKey.value = null
    moveDraft.value = ''
  } catch (err) {
    groupError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingGroupOp.value = false
  }
}

watch([filterText, markerFilter, groupFilter, sortMode], () => {
  limit.value = PAGE_SIZE
})

watch(
  () => props.bookmarks,
  () => {
    if (
      groupFilter.value &&
      groupFilter.value !== '__ungrouped__' &&
      !allGrouping.value.folders.some((f) => f.key === groupFilter.value)
    ) {
      groupFilter.value = ''
    }
  }
)
</script>

<template>
  <div data-testid="explorer-bookmarks-panel" class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-sm font-bold text-tejon-navy">
          {{ t('bookmarks.panelTitle', { count: bookmarks.length }) }}
        </h3>
        <span
          v-if="hasNamedGroups"
          class="rounded-full bg-indigo-50 px-2 py-0.5 text-[10px] font-semibold text-indigo-800"
        >
          {{ t('bookmarks.groupCountBadge', { count: existingGroupNames.length }) }}
        </span>
        <span
          v-if="formatSizeMB(filteredTotalSizeMB)"
          data-testid="bookmarks-total-size"
          :title="t('bookmarks.totalSizeTooltip')"
          class="rounded-full bg-emerald-50 px-2 py-0.5 font-mono text-[10px] font-bold text-tejon-emerald-dark ring-1 ring-emerald-200"
        >
          {{ formatSizeMB(filteredTotalSizeMB) }}
        </span>
      </div>
      <div class="flex items-center gap-2">
        <select
          v-if="hasAnySize"
          v-model="sortMode"
          data-testid="bookmarks-sort-select"
          :aria-label="t('bookmarks.sortDefault')"
          class="rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="default">{{ t('bookmarks.sortDefault') }}</option>
          <option value="size_desc">{{ t('bookmarks.sortSize') }}</option>
        </select>
        <button
          v-if="visibleFolders.length > 1"
          type="button"
          data-testid="bookmarks-toggle-all-groups"
          :aria-expanded="!allCollapsed"
          class="text-[11px] font-semibold text-slate-500 hover:text-tejon-navy"
          @click="toggleAllGroups"
        >
          {{ allCollapsed ? t('bookmarks.expandAll') : t('bookmarks.collapseAll') }}
        </button>
      </div>
    </div>

    <CatalogMarkerFilter v-model="markerFilter" :counts="markerCounts" test-id-prefix="bookmarks" />

    <!-- Group filter chips -->
    <div v-if="hasNamedGroups" class="flex flex-wrap items-center gap-1" role="group" :aria-label="t('bookmarks.allGroups', { count: bookmarks.length })">
      <button
        type="button"
        data-testid="bookmarks-group-chip-all"
        :aria-pressed="groupFilter === ''"
        class="rounded-full border px-2 py-0.5 text-[10px] font-semibold transition-colors"
        :class="
          groupFilter === ''
            ? 'border-tejon-navy bg-tejon-navy text-white'
            : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-100'
        "
        @click="groupFilter = ''"
      >
        {{ t('bookmarks.allGroups', { count: bookmarks.length }) }}
      </button>
      <button
        v-for="folder in allGrouping.folders"
        :key="folder.key"
        type="button"
        :data-testid="folder.isUngrouped ? 'bookmarks-group-chip-ungrouped' : `bookmarks-group-chip-${folder.name}`"
        :aria-pressed="groupFilter === folder.key"
        class="rounded-full border px-2 py-0.5 text-[10px] font-semibold transition-colors"
        :class="
          groupFilter === folder.key
            ? 'border-indigo-700 bg-indigo-700 text-white'
            : 'border-indigo-200 bg-indigo-50/60 text-indigo-900 hover:bg-indigo-100'
        "
        @click="groupFilter = groupFilter === folder.key ? '' : folder.key"
      >
        {{ folder.isUngrouped ? t('bookmarks.ungrouped') : folder.name }} ({{ folder.items.length }})
      </button>
    </div>

    <input
      v-if="bookmarks.length > 0"
      v-model="filterText"
      type="text"
      data-testid="bookmarks-filter-input"
      :placeholder="t('bookmarks.filterPlaceholder')"
      :aria-label="t('bookmarks.filterPlaceholder')"
      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
    />

    <p v-if="groupError" class="rounded bg-rose-50 px-2 py-1 text-[11px] text-rose-700">
      {{ groupError }}
    </p>
    <p v-if="groupNotice" class="rounded bg-emerald-50 px-2 py-1 text-[11px] font-medium text-emerald-800">
      {{ groupNotice }}
    </p>

    <p v-if="filtered.length === 0" class="text-xs text-slate-500">
      {{ bookmarks.length === 0 ? t('bookmarks.emptyPanel') : t('explorer.bookmarksNoFilterHits') }}
    </p>

    <div v-else class="max-h-80 space-y-2 overflow-y-auto pr-0.5 text-xs">
      <div
        v-for="folder in visibleFolders"
        :key="folder.key"
        :data-testid="`bookmark-group-${folder.key}`"
        class="overflow-hidden rounded-lg border border-slate-200 bg-slate-50/40"
      >
        <!-- Group header (shown when there are named groups or multiple folders) -->
        <div
          v-if="hasNamedGroups || visibleFolders.length > 1"
          class="flex items-center justify-between gap-1.5 border-b border-slate-200/80 bg-slate-50 px-2.5 py-1.5"
        >
          <button
            type="button"
            :data-testid="`bookmark-group-toggle-${folder.key}`"
            :aria-expanded="!collapsedGroups.has(folder.key)"
            class="flex min-w-0 flex-1 items-center gap-1.5 text-left text-[11px] font-bold text-tejon-navy hover:text-tejon-emerald-dark"
            @click="toggleGroupCollapsed(folder.key)"
          >
            <ChevronRight v-if="collapsedGroups.has(folder.key)" class="h-3.5 w-3.5 shrink-0 text-slate-400" />
            <ChevronDown v-else class="h-3.5 w-3.5 shrink-0 text-slate-400" />
            <Folder class="h-3.5 w-3.5 shrink-0" :class="folder.isUngrouped ? 'text-slate-400' : 'text-indigo-600'" />
            <span class="truncate">{{ folder.isUngrouped ? t('bookmarks.ungrouped') : folder.name }}</span>
            <span class="rounded-full bg-white px-1.5 py-0.2 text-[10px] font-semibold text-slate-600 ring-1 ring-slate-200">
              {{ folder.totalCount }}
            </span>
            <span
              v-if="formatSizeMB(folder.totalSizeMB)"
              :data-testid="`bookmark-group-size-${folder.key}`"
              :title="t('bookmarks.groupSizeTooltip')"
              class="shrink-0 rounded-full bg-emerald-50 px-1.5 py-0.2 font-mono text-[10px] font-bold text-tejon-emerald-dark ring-1 ring-emerald-200"
            >
              {{ formatSizeMB(folder.totalSizeMB) }}
            </span>
          </button>

          <button
            v-if="!folder.isUngrouped && renamingGroupKey !== folder.key"
            type="button"
            :data-testid="`bookmark-group-rename-${folder.name}`"
            :title="t('bookmarks.renameGroupBtn')"
            :aria-label="t('bookmarks.renameGroupBtn')"
            class="shrink-0 rounded p-1 text-slate-400 hover:bg-white hover:text-tejon-navy"
            @click="startRenameGroup(folder.key, folder.name)"
          >
            <Pencil class="h-3 w-3" />
          </button>
        </div>

        <!-- Inline group rename form -->
        <form
          v-if="renamingGroupKey === folder.key"
          class="flex items-center gap-1.5 border-b border-indigo-100 bg-indigo-50/60 px-2.5 py-1.5"
          @submit.prevent="applyRenameGroup(folder.key)"
        >
          <input
            v-model="renameDraft"
            data-testid="bookmark-group-rename-input"
            type="text"
            :placeholder="t('bookmarks.renameGroupPlaceholder')"
            :aria-label="t('bookmarks.renameGroupPlaceholder')"
            class="min-w-0 flex-1 rounded border border-indigo-300 bg-white px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:outline-none"
          />
          <button
            type="submit"
            data-testid="bookmark-group-rename-save"
            :disabled="savingGroupOp"
            class="inline-flex items-center gap-0.5 rounded bg-tejon-navy px-2 py-0.5 text-[10px] font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <Check class="h-3 w-3" />
            {{ t('bookmarks.groupSaveShort') }}
          </button>
          <button
            type="button"
            :aria-label="t('common.cancel')"
            :title="t('common.cancel')"
            class="rounded border border-slate-300 bg-white p-0.5 text-slate-600 hover:bg-slate-100"
            @click="cancelRenameGroup"
          >
            <X class="h-3 w-3" aria-hidden="true" />
          </button>
        </form>

        <!-- Group items -->
        <div v-if="!collapsedGroups.has(folder.key)" class="space-y-1.5 p-1.5">
          <div
            v-for="item in folder.items"
            :key="itemKeyOf(item)"
            class="rounded-lg border border-slate-200 bg-white p-2 hover:border-tejon-emerald hover:bg-emerald-50/30"
          >
            <div class="flex items-start justify-between gap-2">
              <button
                type="button"
                :data-testid="`bookmark-hit-${item.target_id}`"
                class="min-w-0 flex-1 text-left"
                @click="emit('select', item)"
              >
                <div class="flex items-center gap-1.5">
                  <Server v-if="item.target_kind === 'server'" class="h-3.5 w-3.5 shrink-0 text-slate-600" />
                  <Database v-else-if="item.target_kind === 'database'" class="h-3.5 w-3.5 shrink-0 text-sky-600" />
                  <Code2 v-else-if="item.target_kind === 'routine'" class="h-3.5 w-3.5 shrink-0 text-indigo-600" />
                  <Table2 v-else class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
                  <span class="truncate font-semibold text-tejon-navy" :title="item.label || item.target_id">
                    {{ item.label || item.target_id }}
                  </span>
                  <Star v-if="item.is_favorite" class="h-3 w-3 shrink-0 fill-amber-400 text-amber-500" />
                  <span
                    v-if="formatSizeMB(item.size_mb)"
                    :data-testid="`bookmark-size-${item.target_id}`"
                    :title="bookmarkSizeTooltip(item)"
                    class="ml-auto shrink-0 rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-bold text-tejon-emerald-dark ring-1 ring-emerald-200"
                  >
                    {{ formatSizeMB(item.size_mb) }}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap gap-1">
                  <span
                    v-if="extractMarkerType(item.tags)"
                    data-testid="bookmark-marker-badge"
                    class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                    :class="markerBadgeClass(extractMarkerType(item.tags) as MarkerType)"
                  >
                    {{ markerLabel(extractMarkerType(item.tags) as MarkerType) }}
                  </span>
                  <span
                    v-if="extractDatabaseStatus(item.tags)"
                    class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                    :class="dbStatusBadgeClass(extractDatabaseStatus(item.tags) as DatabaseStatus)"
                  >
                    {{ t(`logbook.dbStatus_${extractDatabaseStatus(item.tags) as DatabaseStatus}`) }}
                  </span>
                  <span
                    v-for="tag in stripSystemBookmarkTags(item.tags)"
                    :key="tag"
                    class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600"
                  >
                    #{{ tag }}
                  </span>
                  <span v-if="item.recommended_account" class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] text-emerald-800">
                    {{ item.recommended_account }}
                  </span>
                </div>
              </button>

              <div class="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  :data-testid="`bookmark-move-group-${item.target_id}`"
                  :title="t('bookmarks.moveGroupBtn')"
                  :aria-label="t('bookmarks.moveGroupBtn')"
                  class="rounded border border-slate-200 bg-white p-1 text-slate-500 hover:border-indigo-400 hover:text-indigo-700"
                  @click="startMoveItem(item)"
                >
                  <FolderInput class="h-3 w-3" />
                </button>
                <button
                  type="button"
                  :title="t('bookmarks.createQueryBtn')"
                  :aria-label="t('bookmarks.createQueryBtn')"
                  class="rounded border border-slate-200 bg-white p-1 text-slate-600 hover:border-tejon-emerald hover:text-tejon-emerald"
                  @click="emit('create-query', item)"
                >
                  <Play class="h-3 w-3" aria-hidden="true" />
                </button>
              </div>
            </div>

            <!-- Inline move-to-group editor -->
            <form
              v-if="movingItemKey === itemKeyOf(item)"
              class="mt-2 flex items-center gap-1.5 border-t border-slate-100 pt-1.5"
              @submit.prevent="applyMoveItem(item)"
            >
              <input
                v-model="moveDraft"
                data-testid="bookmark-move-group-input"
                type="text"
                list="explorer-bookmark-groups-datalist"
                :placeholder="t('bookmarks.moveGroupPlaceholder')"
                :aria-label="t('bookmarks.moveGroupPlaceholder')"
                class="min-w-0 flex-1 rounded border border-slate-300 bg-slate-50 px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:bg-white focus:outline-none"
              />
              <button
                type="submit"
                data-testid="bookmark-move-group-save"
                :disabled="savingGroupOp"
                class="rounded bg-tejon-navy px-2 py-0.5 text-[10px] font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
              >
                {{ t('bookmarks.groupSaveShort') }}
              </button>
              <button
                type="button"
                :aria-label="t('common.cancel')"
                :title="t('common.cancel')"
                class="rounded border border-slate-300 bg-white p-0.5 text-slate-600 hover:bg-slate-100"
                @click="movingItemKey = null"
              >
                <X class="h-3 w-3" aria-hidden="true" />
              </button>
            </form>
          </div>
          <button
            v-if="folder.hiddenCount > 0"
            type="button"
            :data-testid="`bookmark-group-more-${folder.key}`"
            class="w-full rounded border border-dashed border-slate-300 bg-white px-2 py-1 text-center text-[11px] font-semibold text-slate-600 hover:border-tejon-emerald hover:text-tejon-navy"
            @click="limit += PAGE_SIZE"
          >
            {{ t('bookmarks.folderShowMore', { count: folder.hiddenCount }) }}
          </button>
        </div>
      </div>

      <datalist id="explorer-bookmark-groups-datalist">
        <option v-for="g in existingGroupNames" :key="g" :value="g" />
      </datalist>

      <ExplorerShowMoreButton
        :shown="limit"
        :total="filtered.length"
        test-id="bookmarks-more"
        @more="limit += PAGE_SIZE"
      />
    </div>

    <ConfirmDialog
      :open="Boolean(pendingRenameConfirm)"
      :title="
        pendingRenameConfirm?.mode === 'merge'
          ? t('bookmarks.groupMergeConfirmTitle')
          : t('bookmarks.groupUngroupConfirmTitle')
      "
      :message="
        pendingRenameConfirm
          ? pendingRenameConfirm.mode === 'merge'
            ? t('bookmarks.groupMergeConfirmMessage', {
                target: pendingRenameConfirm.nextName,
                count: pendingRenameConfirm.count,
              })
            : t('bookmarks.groupUngroupConfirmMessage', { count: pendingRenameConfirm.count })
          : ''
      "
      :confirm-label="t('bookmarks.groupConfirmBtn')"
      :loading="savingGroupOp"
      test-id="bookmark-group-rename-confirm-modal"
      confirm-test-id="bookmark-group-rename-confirm-btn"
      cancel-test-id="bookmark-group-rename-cancel-btn"
      @confirm="confirmPendingRename"
      @cancel="pendingRenameConfirm = null"
    />
  </div>
</template>
