<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { Copy, Play, Save, ShieldCheck, Sparkles, Star, Trash2 } from 'lucide-vue-next'
import QueryLibrarySidebar from '../components/QueryLibrarySidebar.vue'
import QueryResultsPanel from '../components/QueryResultsPanel.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  api,
  type DatabaseRecord,
  type ReadOnlyQueryResult,
  type SavedQueryRecord,
  type ServerView,
} from '../types/api'

const appStore = useAppStore()
const basket = useContextBasketStore()
const { t } = useI18n()

const servers = ref<ServerView[]>([])
const databases = ref<DatabaseRecord[]>([])
const queries = ref<SavedQueryRecord[]>([])

const searchQuery = ref('')
const selectedGroup = ref('')
const selectedServerFilter = ref('')
const selectedTag = ref('')
const onlyFavorites = ref(false)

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

const ephemeralPassword = ref('')
const executing = ref(false)
const saving = ref(false)
const loading = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)
const result = ref<ReadOnlyQueryResult | null>(null)

const showImportModal = ref(false)
const importRawJSON = ref('')
const importing = ref(false)

const selectedServer = computed(() => servers.value.find((s) => s.id === form.server_id) ?? null)
const needsEphemeralPassword = computed(
  () => Boolean(selectedServer.value && !selectedServer.value.save_password && selectedServer.value.auth_mode !== 'windows_sspi')
)

async function loadDatabasesForServer(srvId: string): Promise<void> {
  if (!srvId) {
    databases.value = []
    return
  }
  try {
    databases.value = (await api.listServerDatabases(srvId)) ?? []
  } catch {
    databases.value = []
  }
}

watch(
  () => form.server_id,
  (srvId) => {
    void loadDatabasesForServer(srvId)
  }
)

function parseTags(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function loadFormFromRecord(rec: SavedQueryRecord): void {
  form.id = rec.id
  form.server_id = rec.server_id
  form.database_id = rec.database_id
  form.database_name = rec.database_name
  form.title = rec.title
  form.description = rec.description
  form.sql_text = rec.sql_text
  form.group_name = rec.group_name
  form.tagsText = (rec.tags ?? []).join(', ')
  form.is_favorite = rec.is_favorite
  form.related_routine_id = rec.related_routine_id
  form.recommended_account = rec.recommended_account
  error.value = null
  notice.value = null
}

function resetNewQuery(): void {
  form.id = ''
  form.server_id = form.server_id || servers.value[0]?.id || ''
  form.database_id = ''
  form.database_name = ''
  form.title = ''
  form.description = ''
  form.sql_text = ''
  form.group_name = ''
  form.tagsText = ''
  form.is_favorite = false
  form.related_routine_id = ''
  form.recommended_account = ''
  result.value = null
  error.value = null
  notice.value = null
}

function applyPendingDraftIfPresent(): void {
  const draft = appStore.consumePendingQueryDraft()
  if (!draft) return
  resetNewQuery()
  form.server_id = draft.serverId || form.server_id
  form.database_id = draft.databaseId
  form.database_name = draft.databaseName
  form.title = draft.title
  form.related_routine_id = draft.relatedRoutineId || ''
  form.recommended_account = draft.recommendedAccount || ''
  form.sql_text = draft.sqlText || ''
}

async function fetchInitial(): Promise<void> {
  loading.value = true
  error.value = null
  try {
    const [srvList, qList] = await Promise.all([
      api.listServers(),
      api.listSavedQueries('', '', '', '', false, ''),
    ])
    servers.value = srvList ?? []
    queries.value = qList ?? []
    if (!form.server_id && servers.value.length > 0) {
      form.server_id = servers.value[0].id
    }
    if (appStore.pendingQueryDraft) {
      applyPendingDraftIfPresent()
    } else if (!form.id && queries.value.length > 0) {
      loadFormFromRecord(queries.value[0])
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void fetchInitial()
})

watch(
  () => appStore.pendingQueryDraft,
  (draft) => {
    if (draft) applyPendingDraftIfPresent()
  }
)

function onDatabaseSelectChange(dbId: string): void {
  form.database_id = dbId
  const found = databases.value.find((d) => d.id === dbId)
  form.database_name = found ? found.name : ''
}

async function handleSaveQuery(): Promise<void> {
  saving.value = true
  error.value = null
  notice.value = null
  try {
    const saved = await api.saveSavedQuery({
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
      created_at: '',
      updated_at: '',
    })
    const idx = queries.value.findIndex((q) => q.id === saved.id)
    if (idx >= 0) {
      queries.value = queries.value.map((q) => (q.id === saved.id ? saved : q))
    } else {
      queries.value = [saved, ...queries.value]
    }
    loadFormFromRecord(saved)
    notice.value = t('queries.savedNotice', { title: saved.title })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

async function handleToggleFavorite(rec: SavedQueryRecord): Promise<void> {
  error.value = null
  try {
    const updated = await api.saveSavedQuery({
      ...rec,
      is_favorite: !rec.is_favorite,
    })
    queries.value = queries.value.map((q) => (q.id === updated.id ? updated : q))
    if (form.id === updated.id) {
      form.is_favorite = updated.is_favorite
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleExecute(): Promise<void> {
  executing.value = true
  error.value = null
  notice.value = null
  try {
    const res = await api.executeReadOnlyQuery({
      server_id: form.server_id,
      database_name: form.database_name,
      sql_text: form.sql_text,
      ephemeral_password: ephemeralPassword.value,
      max_rows: 500,
    })
    result.value = res
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    executing.value = false
  }
}

async function handleDelete(): Promise<void> {
  if (!form.id) return
  error.value = null
  notice.value = null
  try {
    await api.deleteSavedQuery(form.id)
    queries.value = queries.value.filter((q) => q.id !== form.id)
    resetNewQuery()
    notice.value = t('queries.deletedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

function handleDuplicate(): void {
  form.id = ''
  form.title = form.title ? `${form.title} (copia)` : ''
}

function handleAddToBasket(): void {
  if (!form.id) return
  basket.addSavedQuery(form.id, form.title || form.id)
  notice.value = t('map.basketAddedNotice', { label: form.title || form.id, count: basket.totalCount })
}

async function handleExportLibrary(): Promise<void> {
  error.value = null
  try {
    const raw = await api.exportSavedQueriesJSON([])
    const path = await api.saveTextExportFile('tejonmap-consultas.json', 'JSON Files (*.json)', '*.json', raw)
    if (path) {
      notice.value = t('queries.exportedLibNotice', { path })
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleImportLibrary(): Promise<void> {
  if (!importRawJSON.value.trim()) return
  importing.value = true
  error.value = null
  try {
    const imported = await api.importSavedQueriesJSON(importRawJSON.value, form.server_id || servers.value[0]?.id || '')
    queries.value = await api.listSavedQueries('', '', '', '', false, '')
    showImportModal.value = false
    importRawJSON.value = ''
    notice.value = t('queries.importedNotice', { count: imported.length })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    importing.value = false
  }
}
</script>

<template>
  <section class="space-y-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('queries.title') }}</h2>
        <p class="text-xs text-slate-600">{{ t('queries.subtitle') }}</p>
      </div>
      <span class="inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-semibold text-emerald-900">
        <ShieldCheck class="h-4 w-4 text-tejon-emerald-dark" />
        {{ t('queries.privacyBanner') }}
      </span>
    </header>

    <div v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800">
      {{ error }}
    </div>
    <div v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs text-emerald-900">
      {{ notice }}
    </div>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div class="lg:col-span-4">
        <QueryLibrarySidebar
          :queries="queries"
          :servers="servers"
          :selected-id="form.id"
          :search-query="searchQuery"
          :selected-group="selectedGroup"
          :selected-server-id="selectedServerFilter"
          :selected-tag="selectedTag"
          :only-favorites="onlyFavorites"
          @update:search-query="searchQuery = $event"
          @update:selected-group="selectedGroup = $event"
          @update:selected-server-id="selectedServerFilter = $event"
          @update:selected-tag="selectedTag = $event"
          @update:only-favorites="onlyFavorites = $event"
          @select-query="loadFormFromRecord"
          @toggle-favorite="handleToggleFavorite"
          @new-query="resetNewQuery"
          @export-library="handleExportLibrary"
          @open-import="showImportModal = true"
        />
      </div>

      <div class="space-y-4 lg:col-span-8">
        <form
          class="space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-sm"
          @submit.prevent="handleSaveQuery"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-1 items-center gap-2">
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
              <input
                v-model="form.title"
                type="text"
                required
                data-testid="query-title-input"
                :placeholder="t('queries.titlePlaceholder')"
                class="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold text-tejon-navy focus:border-tejon-emerald focus:outline-none"
              />
            </div>

            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-if="form.id"
                type="button"
                data-testid="query-add-basket-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark bg-white px-2.5 py-1.5 text-xs font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
                @click="handleAddToBasket"
              >
                <Sparkles class="h-3.5 w-3.5" />
                {{ t('queries.addBasketBtn') }}
              </button>
              <button
                v-if="form.id"
                type="button"
                data-testid="query-duplicate-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
                @click="handleDuplicate"
              >
                <Copy class="h-3.5 w-3.5" />
                {{ t('queries.duplicateBtn') }}
              </button>
              <button
                v-if="form.id"
                type="button"
                data-testid="query-delete-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-red-200 bg-red-50 px-2.5 py-1.5 text-xs font-semibold text-red-700 hover:bg-red-100"
                @click="handleDelete"
              >
                <Trash2 class="h-3.5 w-3.5" />
                {{ t('queries.deleteBtn') }}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 text-xs sm:grid-cols-3">
            <div>
              <label for="query-server-select" class="block font-semibold text-slate-700">{{ t('queries.serverLabel') }}</label>
              <select
                id="query-server-select"
                v-model="form.server_id"
                required
                data-testid="query-server-select"
                class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
              >
                <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }} ({{ srv.engine }})</option>
              </select>
            </div>

            <div>
              <label for="query-db-select" class="block font-semibold text-slate-700">{{ t('queries.databaseLabel') }}</label>
              <select
                id="query-db-select"
                :value="form.database_id"
                data-testid="query-db-select"
                class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
                @change="onDatabaseSelectChange(($event.target as HTMLSelectElement).value)"
              >
                <option value="">{{ t('queries.databasePlaceholder') }}</option>
                <option v-for="db in databases" :key="db.id" :value="db.id">{{ db.name }}</option>
              </select>
            </div>

            <div>
              <label for="query-group-input" class="block font-semibold text-slate-700">{{ t('queries.groupLabel') }}</label>
              <input
                id="query-group-input"
                v-model="form.group_name"
                type="text"
                data-testid="query-group-input"
                :placeholder="t('queries.groupPlaceholder')"
                class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 gap-3 text-xs sm:grid-cols-2">
            <div>
              <label for="query-tags-input" class="block font-semibold text-slate-700">{{ t('queries.tagsLabel') }}</label>
              <input
                id="query-tags-input"
                v-model="form.tagsText"
                type="text"
                data-testid="query-tags-input"
                :placeholder="t('queries.tagsPlaceholder')"
                class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
              />
            </div>
            <div>
              <label for="query-account-input" class="block font-semibold text-slate-700">{{ t('queries.accountLabel') }}</label>
              <input
                id="query-account-input"
                v-model="form.recommended_account"
                type="text"
                data-testid="query-account-input"
                :placeholder="t('queries.accountPlaceholder')"
                class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
              />
            </div>
          </div>

          <div class="text-xs">
            <label for="query-desc-input" class="block font-semibold text-slate-700">{{ t('queries.descLabel') }}</label>
            <input
              id="query-desc-input"
              v-model="form.description"
              type="text"
              data-testid="query-desc-input"
              :placeholder="t('queries.descPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div class="text-xs">
            <label for="query-sql-input" class="block font-semibold text-slate-700">{{ t('queries.sqlLabel') }}</label>
            <textarea
              id="query-sql-input"
              v-model="form.sql_text"
              rows="7"
              required
              data-testid="query-sql-input"
              :placeholder="t('queries.sqlPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-slate-950 p-3 font-mono text-xs text-slate-100 focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div v-if="needsEphemeralPassword" class="text-xs">
            <label for="query-ephemeral-pass" class="block font-semibold text-slate-700">{{ t('queries.ephemeralPassLabel') }}</label>
            <input
              id="query-ephemeral-pass"
              v-model="ephemeralPassword"
              type="password"
              data-testid="query-ephemeral-pass"
              :placeholder="t('queries.ephemeralPassPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-2.5 py-1.5 focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div class="flex flex-wrap items-center justify-end gap-2 pt-1">
            <button
              type="button"
              data-testid="query-execute-btn"
              :disabled="executing || !form.server_id || !form.sql_text.trim()"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
              @click="handleExecute"
            >
              <Play class="h-3.5 w-3.5" />
              {{ executing ? t('queries.executingBtn') : t('queries.executeBtn') }}
            </button>
            <button
              type="submit"
              data-testid="query-save-btn"
              :disabled="saving || loading"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
            >
              <Save class="h-3.5 w-3.5" />
              {{ saving ? t('queries.savingBtn') : t('queries.saveBtn') }}
            </button>
          </div>
        </form>

        <QueryResultsPanel :result="result" :title="form.title" />
      </div>
    </div>

    <div
      v-if="showImportModal"
      role="dialog"
      aria-modal="true"
      data-testid="query-import-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
    >
      <div class="w-full max-w-lg space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-2xl">
        <div class="flex items-center justify-between">
          <h3 class="text-sm font-bold text-tejon-navy">{{ t('queries.importTitle') }}</h3>
          <button type="button" class="text-xs text-slate-500 hover:text-slate-800" @click="showImportModal = false">
            {{ t('common.close') }}
          </button>
        </div>
        <textarea
          v-model="importRawJSON"
          rows="8"
          data-testid="query-import-textarea"
          :placeholder="t('queries.importPlaceholder')"
          class="w-full rounded-lg border border-slate-300 p-2.5 font-mono text-xs focus:border-tejon-emerald focus:outline-none"
        />
        <div class="flex justify-end gap-2">
          <button
            type="button"
            class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
            @click="showImportModal = false"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="query-import-apply-btn"
            :disabled="importing || !importRawJSON.trim()"
            class="rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
            @click="handleImportLibrary"
          >
            {{ t('queries.importApplyBtn') }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
