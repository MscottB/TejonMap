<script setup lang="ts">
import { Play, Save, Star, X } from 'lucide-vue-next'
import { computed, reactive, ref, watch } from 'vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { dbOptionText, groupMarkedFirst, type DbAppNames, type DbBookmarks } from '../utils/dbPickerMarks'
import {
  api,
  type DatabaseRecord,
  type SavedQueryRecord,
  type ServerView,
} from '../types/api'

const props = defineProps<{
  open: boolean
  editing: SavedQueryRecord | null
  draft: Partial<SavedQueryRecord> | null
  servers: ServerView[]
  existingGroups: string[]
  existingTags: string[]
  dbBookmarks?: DbBookmarks
  dbAppNames?: DbAppNames
  saving: boolean
  error: string | null
  adHocDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', rec: SavedQueryRecord, runAfter: boolean): void
}>()

const { t } = useI18n()
const serversStore = useServersStore()
const enterprisePolicy = useEnterprisePolicy()
const effectiveAdHocDisabled = computed(
  () => Boolean(props.adHocDisabled) || enterprisePolicy.value.disable_adhoc_queries
)
const modalRef = ref<HTMLElement | null>(null)
const databases = ref<DatabaseRecord[]>([])
const dbLoading = ref(false)
const dbError = ref<string | null>(null)
let dbSeq = 0

function dbBookmark(db: DatabaseRecord) {
  return props.dbBookmarks?.get(db.id.toLowerCase())
}
const databaseGroups = computed(() => groupMarkedFirst(databases.value, dbBookmark))

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !props.saving,
  onClose: () => emit('close'),
})

const form = reactive({
  id: '',
  server_id: '',
  database_id: '',
  database_name: '',
  title: '',
  description: '',
  sql_text: '',
  group_name: '',
  tagsText: '',
  is_favorite: false,
  related_routine_id: '',
  recommended_account: '',
})

async function loadDatabases(serverId: string): Promise<void> {
  const seq = ++dbSeq
  dbError.value = null
  if (!serverId) {
    databases.value = []
    dbLoading.value = false
    return
  }
  dbLoading.value = true
  try {
    const list = (await api.listServerDatabases(serverId)) ?? []
    if (seq !== dbSeq) return
    databases.value = list
    if (!form.database_id && form.database_name) {
      const byName = list.find((d) => d.name.toLowerCase() === form.database_name.toLowerCase())
      if (byName) form.database_id = byName.id
    }
  } catch (err) {
    if (seq === dbSeq) {
      databases.value = []
      dbError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === dbSeq) dbLoading.value = false
  }
}

watch(
  () => [props.open, props.editing, props.draft] as const,
  ([isOpen, rec, draft]) => {
    if (!isOpen) return
    const src = rec ?? draft ?? null
    form.id = rec?.id ?? ''
    form.server_id = src?.server_id || props.servers[0]?.id || ''
    form.database_id = src?.database_id ?? ''
    form.database_name = src?.database_name ?? ''
    form.title = src?.title ?? ''
    form.description = src?.description ?? ''
    form.sql_text = src?.sql_text ?? ''
    form.group_name = src?.group_name ?? ''
    form.tagsText = (src?.tags ?? []).join(', ')
    form.is_favorite = Boolean(src?.is_favorite)
    form.related_routine_id = src?.related_routine_id ?? ''
    form.recommended_account = src?.recommended_account ?? ''
    void loadDatabases(form.server_id)
  },
  { immediate: true }
)

watch(
  () => form.server_id,
  (srvId) => {
    if (!props.open) return
    void loadDatabases(srvId)
  }
)

function parseTags(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function toggleSuggestedTag(tag: string): void {
  const current = parseTags(form.tagsText)
  const exists = current.some((tg) => tg.toLowerCase() === tag.toLowerCase())
  const next = exists
    ? current.filter((tg) => tg.toLowerCase() !== tag.toLowerCase())
    : [...current, tag]
  form.tagsText = next.join(', ')
}

function onDbChange(dbId: string): void {
  form.database_id = dbId
  const found = databases.value.find((d) => d.id === dbId)
  form.database_name = found ? found.name : ''
}

function buildRecord(): SavedQueryRecord {
  return {
    id: form.id,
    server_id: form.server_id,
    database_id: form.database_id,
    database_name: form.database_name,
    title: form.title,
    description: form.description,
    sql_text: form.sql_text,
    group_name: form.group_name,
    tags: parseTags(form.tagsText),
    is_favorite: form.is_favorite,
    related_routine_id: form.related_routine_id,
    recommended_account: form.recommended_account,
    created_at: props.editing?.created_at ?? '',
    updated_at: '',
  }
}

function handleSubmit(runAfter: boolean): void {
  if (!form.title.trim() || !form.server_id || !form.sql_text.trim()) return
  if (runAfter && effectiveAdHocDisabled.value) return
  emit('save', buildRecord(), runAfter)
}
</script>

<template>
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    aria-labelledby="query-form-modal-title"
    data-testid="query-form-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
    @click.self="!saving && emit('close')"
  >
    <div
      ref="modalRef"
      tabindex="-1"
      class="flex max-h-[90vh] w-full max-w-3xl flex-col rounded-2xl border border-slate-200 bg-white shadow-2xl"
    >
      <div class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
        <h3 id="query-form-modal-title" class="text-sm font-bold text-tejon-navy">
          {{ editing ? t('queries.editTitle') : t('queries.createTitle') }}
        </h3>
        <button
          type="button"
          :disabled="saving"
          :aria-label="t('common.close')"
          class="rounded p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-45"
          @click="emit('close')"
        >
          <X class="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      <form class="flex-1 space-y-3 overflow-y-auto p-5 text-xs" @submit.prevent="handleSubmit(false)">
        <div class="flex items-center gap-2">
          <button
            type="button"
            data-testid="query-form-favorite-btn"
            :aria-pressed="form.is_favorite"
            :aria-label="t('queries.favoriteBtnAria')"
            class="rounded-lg border border-slate-200 p-2 hover:bg-slate-50"
            @click="form.is_favorite = !form.is_favorite"
          >
            <Star class="h-4 w-4" :class="form.is_favorite ? 'fill-amber-400 text-amber-500' : 'text-slate-400'" />
          </button>
          <div class="flex-1">
            <label for="query-title-input" class="block font-semibold text-slate-700">{{ t('queries.titleLabel') }}</label>
            <input
              id="query-title-input"
              v-model="form.title"
              type="text"
              required
              data-testid="query-title-input"
              :placeholder="t('queries.titlePlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold text-tejon-navy focus:border-tejon-emerald focus:outline-none"
            />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <label for="query-server-select" class="block font-semibold text-slate-700">{{ t('queries.serverLabel') }}</label>
            <select
              id="query-server-select"
              v-model="form.server_id"
              required
              data-testid="query-server-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5"
              @change="onDbChange('')"
            >
              <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }} ({{ srv.engine }})</option>
            </select>
            <div
              v-if="dbError"
              role="alert"
              data-testid="query-db-load-error"
              class="mt-1 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-800"
            >
              <span>{{ t('queries.loadDatabasesError', { error: dbError }) }}</span>
              <button
                type="button"
                data-testid="query-db-load-retry"
                :disabled="dbLoading"
                class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100 disabled:opacity-50"
                @click="loadDatabases(form.server_id)"
              >
                {{ t('common.retry') }}
              </button>
            </div>
          </div>
          <div>
            <label for="query-db-select" class="block font-semibold text-slate-700">{{ t('queries.databaseLabel') }}</label>
            <select
              id="query-db-select"
              :value="form.database_id"
              data-testid="query-db-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5"
              @change="onDbChange(($event.target as HTMLSelectElement).value)"
            >
              <option value="">{{ t('queries.databasePlaceholder') }}</option>
              <optgroup v-for="grp in databaseGroups" :key="grp.label" :label="grp.label">
                <option
                  v-for="db in grp.items"
                  :key="db.id"
                  :value="db.id"
                  :title="serversStore.databaseNotes[annotationKeyDatabase(form.server_id, db.name)] || undefined"
                >
                  {{ dbOptionText(db.name, dbBookmark(db), props.dbAppNames?.get(db.id.toLowerCase())) }}
                </option>
              </optgroup>
              <template v-if="databaseGroups.length === 0">
                <option
                  v-for="db in databases"
                  :key="db.id"
                  :value="db.id"
                  :title="serversStore.databaseNotes[annotationKeyDatabase(form.server_id, db.name)] || undefined"
                >
                  {{ dbOptionText(db.name, dbBookmark(db), props.dbAppNames?.get(db.id.toLowerCase())) }}
                </option>
              </template>
            </select>
            <div
              v-if="dbError"
              role="alert"
              data-testid="query-db-load-error"
              class="mt-1 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-800"
            >
              <span>{{ t('queries.loadDatabasesError', { error: dbError }) }}</span>
              <button
                type="button"
                data-testid="query-db-load-retry"
                :disabled="dbLoading"
                class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100 disabled:opacity-50"
                @click="loadDatabases(form.server_id)"
              >
                {{ t('common.retry') }}
              </button>
            </div>
          </div>
          <div>
            <label for="query-group-input" class="block font-semibold text-slate-700">{{ t('queries.groupLabel') }}</label>
            <input
              id="query-group-input"
              v-model="form.group_name"
              type="text"
              list="query-group-suggestions"
              data-testid="query-group-input"
              :placeholder="t('queries.groupPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5"
            />
            <datalist id="query-group-suggestions">
              <option v-for="grp in existingGroups" :key="grp" :value="grp" />
            </datalist>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label for="query-tags-input" class="block font-semibold text-slate-700">{{ t('queries.tagsLabel') }}</label>
            <input
              id="query-tags-input"
              v-model="form.tagsText"
              type="text"
              data-testid="query-tags-input"
              :placeholder="t('queries.tagsPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5"
            />
            <div v-if="existingTags.length > 0" class="mt-1.5 flex flex-wrap gap-1">
              <button
                v-for="tg in existingTags.slice(0, 8)"
                :key="tg"
                type="button"
                class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-700 hover:bg-emerald-50 hover:text-tejon-emerald-dark"
                @click="toggleSuggestedTag(tg)"
              >
                #{{ tg }}
              </button>
            </div>
          </div>
          <div>
            <label for="query-account-input" class="block font-semibold text-slate-700">{{ t('queries.accountLabel') }}</label>
            <input
              id="query-account-input"
              v-model="form.recommended_account"
              type="text"
              data-testid="query-account-input"
              :placeholder="t('queries.accountPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 font-mono"
            />
          </div>
        </div>

        <div>
          <label for="query-desc-input" class="block font-semibold text-slate-700">{{ t('queries.descLabel') }}</label>
          <input
            id="query-desc-input"
            v-model="form.description"
            type="text"
            data-testid="query-desc-input"
            :placeholder="t('queries.descPlaceholder')"
            class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5"
          />
        </div>

        <div>
          <div class="flex items-center justify-between gap-2">
            <label for="query-sql-input" class="shrink-0 font-semibold text-slate-700">{{ t('queries.sqlLabel') }}</label>
            <span class="text-right text-[11px] text-slate-500">{{ t('queries.sqlEditorHint') }}</span>
          </div>
          <textarea
            id="query-sql-input"
            v-model="form.sql_text"
            rows="8"
            required
            data-testid="query-sql-input"
            :placeholder="t('queries.sqlPlaceholder')"
            class="mt-1 w-full rounded-lg border border-slate-300 bg-slate-950 p-3 font-mono text-xs text-slate-100 focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <!-- Next to the SQL and the Save buttons: at the top it scrolled out of view on short windows. -->
        <p v-if="error" role="alert" data-testid="query-form-error" class="whitespace-pre-wrap break-words rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-red-800">{{ error }}</p>

        <div class="flex flex-wrap items-center justify-end gap-2 border-t border-slate-200 pt-3">
          <button
            type="button"
            :disabled="saving"
            class="rounded-lg border border-slate-300 px-3 py-1.5 font-medium text-slate-700 hover:bg-slate-50"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="query-save-run-btn"
            :disabled="effectiveAdHocDisabled || saving || !form.title.trim() || !form.server_id || !form.sql_text.trim()"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
            @click="handleSubmit(true)"
          >
            <Play class="h-3.5 w-3.5" />
            {{ t('queries.saveAndRunBtn') }}
          </button>
          <button
            type="submit"
            data-testid="query-save-btn"
            :disabled="saving || !form.title.trim() || !form.server_id || !form.sql_text.trim()"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-4 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
          >
            <Save class="h-3.5 w-3.5" />
            {{ saving ? t('queries.savingBtn') : t('queries.saveBtn') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
