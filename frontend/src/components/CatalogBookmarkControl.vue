<script setup lang="ts">
import { Bookmark, Star, Trash2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { getApi, type CatalogBookmarkRecord } from '../types/api'
import { applyDatabaseStatusTag, extractDatabaseStatus } from '../utils/dbStatus'
import {
  applyAppLabel,
  applyMarkerTag,
  extractAppLabel,
  extractMarkerType,
  MARKER_TYPES,
  markerDotClass,
  markerPillClass,
  stripSystemBookmarkTags,
  type MarkerType,
} from '../utils/markers'

const props = defineProps<{
  targetKind: 'server' | 'database' | 'object' | 'routine' | 'column' | string
  targetId: string
  serverId?: string
  databaseId?: string
  label: string
  bookmark?: CatalogBookmarkRecord | null
  existingGroups?: string[]
}>()

const emit = defineEmits<{
  (e: 'saved', rec: CatalogBookmarkRecord): void
  (e: 'deleted', targetKind: string, targetId: string): void
}>()

const { t } = useI18n()

const expanded = ref(false)
const isFavorite = ref(false)
const markerTier = ref<MarkerType | ''>('')
const groupName = ref('')
const tagsText = ref('')
const recommendedAccount = ref('')
const notes = ref('')
const saving = ref(false)
const notice = ref<string | null>(null)
const error = ref<string | null>(null)

function syncFromProp(b: CatalogBookmarkRecord | null | undefined): void {
  isFavorite.value = Boolean(b?.is_favorite)
  markerTier.value = extractMarkerType(b?.tags)
  groupName.value = b?.group_name ?? ''
  tagsText.value = stripSystemBookmarkTags(b?.tags).join(', ')
  recommendedAccount.value = b?.recommended_account ?? ''
  notes.value = b?.notes ?? ''
  notice.value = null
  error.value = null
}

watch(
  () => [props.targetKind, props.targetId, props.bookmark],
  () => {
    syncFromProp(props.bookmark)
    expanded.value = false
  },
  { immediate: true }
)

const hasBookmark = computed(() => Boolean(props.bookmark?.id))
const visibleTags = computed(() => stripSystemBookmarkTags(props.bookmark?.tags))

function parseTags(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

async function saveRecord(overrideFav?: boolean, overrideMarker?: MarkerType | ''): Promise<void> {
  const client = getApi()
  if (typeof client.upsertCatalogBookmark !== 'function') return
  saving.value = true
  error.value = null
  notice.value = null
  try {
    const nextMarker = overrideMarker !== undefined ? overrideMarker : markerTier.value
    const nextFav =
      overrideFav !== undefined
        ? overrideFav
        : nextMarker === 'critical' || nextMarker === 'important'
          ? true
          : isFavorite.value
    const saved = await client.upsertCatalogBookmark({
      id: props.bookmark?.id ?? '',
      target_kind: props.targetKind,
      target_id: props.targetId,
      server_id: props.serverId ?? props.bookmark?.server_id ?? '',
      database_id: props.databaseId ?? props.bookmark?.database_id ?? '',
      label: props.bookmark?.label?.trim() || props.label,
      group_name: groupName.value.trim(),
      // tagsText hides system tags, so db status and the app label are re-attached from the stored bookmark.
      tags: applyAppLabel(
        applyDatabaseStatusTag(
          applyMarkerTag(parseTags(tagsText.value), nextMarker),
          extractDatabaseStatus(props.bookmark?.tags)
        ),
        extractAppLabel(props.bookmark?.tags)
      ),
      is_favorite: nextFav,
      recommended_account: recommendedAccount.value.trim(),
      notes: notes.value.trim(),
      created_at: props.bookmark?.created_at ?? '',
      updated_at: '',
    })
    isFavorite.value = saved.is_favorite
    markerTier.value = extractMarkerType(saved.tags)
    notice.value = t('bookmarks.savedNotice')
    emit('saved', saved)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

function toggleMarker(tier: MarkerType): void {
  const next: MarkerType | '' = markerTier.value === tier ? '' : tier
  void saveRecord(undefined, next)
}

async function removeBookmark(): Promise<void> {
  const client = getApi()
  if (typeof client.deleteCatalogBookmark !== 'function') return
  saving.value = true
  error.value = null
  try {
    await client.deleteCatalogBookmark(props.targetKind, props.targetId)
    expanded.value = false
    notice.value = t('bookmarks.removedNotice')
    emit('deleted', props.targetKind, props.targetId)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

const idPrefix = `bm-${Math.random().toString(36).slice(2, 8)}`
</script>

<template>
  <div class="rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 text-xs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          :data-testid="`bookmark-fav-${targetKind}`"
          :disabled="saving"
          class="inline-flex items-center gap-1 rounded border px-2 py-1 font-semibold transition-colors"
          :class="
            isFavorite
              ? 'border-amber-300 bg-amber-50 text-amber-800'
              : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'
          "
          @click="saveRecord(!isFavorite)"
        >
          <Star class="h-3.5 w-3.5" :class="isFavorite ? 'fill-amber-400 text-amber-500' : ''" />
          {{ t('bookmarks.favoriteToggle') }}
        </button>

        <button
          type="button"
          :data-testid="`bookmark-toggle-${targetKind}`"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 font-medium text-slate-700 hover:bg-slate-100"
          @click="expanded = !expanded"
        >
          <Bookmark class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('bookmarks.title') }}
        </button>

        <span v-if="bookmark?.group_name" class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800">
          {{ bookmark.group_name }}
        </span>
        <span
          v-for="tag in visibleTags"
          :key="tag"
          class="rounded bg-slate-200/80 px-1.5 py-0.5 text-[10px] text-slate-700"
        >
          #{{ tag }}
        </span>
        <span v-if="bookmark?.recommended_account" class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] text-emerald-800">
          {{ bookmark.recommended_account }}
        </span>
      </div>

      <span v-if="notice" class="font-semibold text-tejon-emerald-dark">{{ notice }}</span>
    </div>

    <div class="mt-2 flex flex-wrap items-center gap-1.5">
      <span class="text-[11px] font-semibold text-slate-600">{{ t('bookmarks.markerTierLabel') }}:</span>
      <button
        v-for="tier in MARKER_TYPES"
        :key="tier"
        type="button"
        :data-testid="`marker-tier-${tier}`"
        :aria-pressed="markerTier === tier"
        :disabled="saving"
        class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold transition-colors disabled:opacity-50"
        :class="markerPillClass(tier, markerTier === tier)"
        @click="toggleMarker(tier)"
      >
        <span class="h-1.5 w-1.5 rounded-full" :class="markerDotClass(tier)" aria-hidden="true" />
        {{ t(`bookmarks.marker_${tier}`) }}
      </button>
    </div>

    <p v-if="error" class="mt-2 rounded bg-red-50 px-2 py-1 text-[11px] text-red-700">
      {{ error }}
    </p>

    <div v-if="expanded" class="mt-2.5 grid grid-cols-1 gap-2 border-t border-slate-200 pt-2.5 sm:grid-cols-2">
      <div>
        <label :for="`${idPrefix}-group`" class="block text-[11px] font-semibold text-slate-600">{{ t('bookmarks.groupLabel') }}</label>
        <input
          :id="`${idPrefix}-group`"
          v-model="groupName"
          type="text"
          :list="existingGroups && existingGroups.length > 0 ? `${idPrefix}-group-list` : undefined"
          :placeholder="t('bookmarks.groupPlaceholder')"
          class="mt-0.5 w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs"
        />
        <datalist v-if="existingGroups && existingGroups.length > 0" :id="`${idPrefix}-group-list`">
          <option v-for="g in existingGroups" :key="g" :value="g" />
        </datalist>
      </div>
      <div>
        <label :for="`${idPrefix}-tags`" class="block text-[11px] font-semibold text-slate-600">{{ t('bookmarks.tagsLabel') }}</label>
        <input
          :id="`${idPrefix}-tags`"
          v-model="tagsText"
          type="text"
          :placeholder="t('bookmarks.tagsPlaceholder')"
          class="mt-0.5 w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs"
        />
      </div>
      <div class="sm:col-span-2">
        <label :for="`${idPrefix}-account`" class="block text-[11px] font-semibold text-slate-600">{{ t('bookmarks.accountLabel') }}</label>
        <input
          :id="`${idPrefix}-account`"
          v-model="recommendedAccount"
          type="text"
          :placeholder="t('bookmarks.accountPlaceholder')"
          class="mt-0.5 w-full rounded border border-slate-300 bg-white px-2 py-1 font-mono text-xs"
        />
      </div>
      <div class="sm:col-span-2">
        <label :for="`${idPrefix}-notes`" class="block text-[11px] font-semibold text-slate-600">{{ t('bookmarks.notesLabel') }}</label>
        <textarea
          :id="`${idPrefix}-notes`"
          v-model="notes"
          rows="2"
          :placeholder="t('bookmarks.notesPlaceholder')"
          class="mt-0.5 w-full rounded border border-slate-300 bg-white p-1.5 text-xs"
        />
      </div>
      <div class="flex flex-wrap items-center justify-between gap-2 sm:col-span-2">
        <button
          type="button"
          :data-testid="`bookmark-save-${targetKind}`"
          :disabled="saving"
          class="rounded bg-tejon-navy px-3 py-1 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          @click="saveRecord()"
        >
          {{ t('bookmarks.saveBtn') }}
        </button>
        <button
          v-if="hasBookmark"
          type="button"
          :disabled="saving"
          class="inline-flex items-center gap-1 rounded border border-red-200 bg-white px-2.5 py-1 text-red-700 hover:bg-red-50"
          @click="removeBookmark"
        >
          <Trash2 class="h-3 w-3" />
          {{ t('bookmarks.removeBtn') }}
        </button>
      </div>
    </div>
  </div>
</template>
