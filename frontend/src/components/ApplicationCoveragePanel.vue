<script setup lang="ts">
import { ref } from 'vue'
import { AlertTriangle, Database, Layers, Plus, RefreshCw, Share2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type {
  ApplicationCoverageReport,
  ApplicationRecord,
  UnmappedDatabaseEntry,
} from '../types/api'
import { formatSizeMB } from '../utils/storageSizing'

defineProps<{
  report: ApplicationCoverageReport | null
  applications: ApplicationRecord[]
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'open-app', appId: string): void
  (e: 'assign-db', payload: { appId: string; db: UnmappedDatabaseEntry }): void
  (e: 'create-app'): void
}>()

const { t } = useI18n()

const selectedAppForDb = ref<Record<string, string>>({})

function handleAssign(db: UnmappedDatabaseEntry): void {
  const appId = selectedAppForDb.value[db.database_id]
  if (!appId) return
  emit('assign-db', { appId, db })
  const next = { ...selectedAppForDb.value }
  delete next[db.database_id]
  selectedAppForDb.value = next
}
</script>

<template>
  <div data-testid="app-coverage-panel" class="flex min-h-0 flex-1 flex-col gap-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div v-if="report" class="grid flex-1 grid-cols-2 gap-2 sm:grid-cols-4">
        <div class="rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 shadow-sm">
          <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.coverage.totalApps') }}</p>
          <p class="mt-0.5 text-lg font-bold text-slate-900">{{ report.total_applications }}</p>
        </div>
        <div class="rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 shadow-sm">
          <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.coverage.mappedAssets') }}</p>
          <p class="mt-0.5 text-lg font-bold text-slate-900">{{ report.total_mapped_assets }}</p>
        </div>
        <div class="rounded-xl border border-amber-200 bg-amber-50/70 px-3.5 py-2.5 shadow-sm">
          <p class="text-[11px] font-semibold text-amber-800">{{ t('apps.coverage.sharedAssets') }}</p>
          <p class="mt-0.5 text-lg font-bold text-amber-900">{{ report.shared_assets_count }}</p>
        </div>
        <div class="rounded-xl border border-emerald-200 bg-emerald-50/70 px-3.5 py-2.5 shadow-sm">
          <p class="text-[11px] font-semibold text-emerald-800">{{ t('apps.coverage.dbCoverage') }}</p>
          <p class="mt-0.5 text-lg font-bold text-emerald-900">
            {{ report.covered_user_databases }} / {{ report.total_user_databases }}
          </p>
        </div>
      </div>

      <button
        type="button"
        data-testid="coverage-refresh-btn"
        :disabled="loading"
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
        @click="emit('refresh')"
      >
        <RefreshCw class="h-3.5 w-3.5" :class="loading ? 'animate-spin' : ''" />
        {{ t('apps.coverage.refreshBtn') }}
      </button>
    </div>

    <div
      v-if="report"
      class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-2 lg:grid-rows-[minmax(0,1fr)]"
    >
      <!-- Shared assets (2+ apps) -->
      <section class="flex min-h-0 flex-col rounded-xl border border-slate-200 bg-white shadow-sm">
        <div class="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <div class="flex items-center gap-2">
            <Share2 class="h-4 w-4 text-amber-600" />
            <h3 class="text-xs font-bold text-slate-900">
              {{ t('apps.coverage.sharedTitle') }} ({{ report.shared_assets.length }})
            </h3>
          </div>
          <span class="text-[11px] text-slate-500">{{ t('apps.coverage.sharedHint') }}</span>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
          <div
            v-for="item in report.shared_assets"
            :key="`${item.asset_kind}-${item.asset_key}`"
            data-testid="coverage-shared-item"
            class="rounded-lg border border-amber-200/80 bg-amber-50/40 p-3 text-xs"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="min-w-0">
                <span class="mr-1.5 rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
                  {{ t(`apps.assetKind.${item.asset_kind}` as any) }}
                </span>
                <span class="font-mono font-semibold text-slate-900">{{ item.display_name }}</span>
                <p v-if="item.server_name || item.database_name" class="mt-0.5 text-[11px] text-slate-500">
                  {{ [item.server_name, item.database_name].filter(Boolean).join(' · ') }}
                </p>
              </div>
              <span class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900">
                {{ item.applications.length }} apps
              </span>
            </div>

            <div class="mt-2 flex flex-wrap gap-1.5">
              <button
                v-for="refApp in item.applications"
                :key="refApp.id"
                type="button"
                class="inline-flex items-center gap-1 rounded-full border border-slate-300 bg-white px-2.5 py-0.5 text-[11px] font-semibold text-tejon-navy hover:border-tejon-emerald hover:bg-emerald-50"
                @click="emit('open-app', refApp.id)"
              >
                <Layers class="h-3 w-3 text-tejon-emerald" />
                {{ refApp.name }}
                <span v-if="refApp.usage_role" class="text-[10px] font-normal text-slate-500">
                  ({{
                    ['uses', 'owner', 'read_write', 'read', 'write', 'execute', 'auth'].includes((refApp.usage_role || '').toLowerCase())
                      ? t(`apps.role.${refApp.usage_role.toLowerCase()}` as never)
                      : refApp.usage_role
                  }})
                </span>
              </button>
            </div>
          </div>

          <p
            v-if="report.shared_assets.length === 0"
            class="py-8 text-center text-xs text-slate-500"
          >
            {{ t('apps.coverage.noSharedAssets') }}
          </p>
        </div>
      </section>

      <!-- Unmapped user databases -->
      <section class="flex min-h-0 flex-col rounded-xl border border-slate-200 bg-white shadow-sm">
        <div class="flex items-center justify-between border-b border-slate-200 px-4 py-3">
          <div class="flex items-center gap-2">
            <AlertTriangle class="h-4 w-4 text-slate-500" />
            <h3 class="text-xs font-bold text-slate-900">
              {{ t('apps.coverage.unmappedTitle') }} ({{ report.unmapped_databases.length }})
            </h3>
          </div>
          <button
            v-if="applications.length === 0"
            type="button"
            class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-emerald-600"
            @click="emit('create-app')"
          >
            <Plus class="h-3 w-3" />
            {{ t('apps.newAppBtn') }}
          </button>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-3">
          <div
            v-for="db in report.unmapped_databases"
            :key="db.database_id"
            data-testid="coverage-unmapped-db"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2 text-xs"
          >
            <div class="min-w-0">
              <p class="flex items-center gap-1.5 font-mono font-semibold text-slate-900">
                <Database class="h-3.5 w-3.5 text-slate-500" />
                {{ db.database_name }}
                <span
                  v-if="formatSizeMB(db.size_mb)"
                  class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark ring-1 ring-emerald-200"
                >
                  {{ formatSizeMB(db.size_mb) }}
                </span>
              </p>
              <p class="text-[11px] text-slate-500">
                {{ db.server_name }} · {{ db.engine.toUpperCase() }}
              </p>
            </div>

            <div v-if="applications.length > 0" class="flex items-center gap-1.5">
              <select
                v-model="selectedAppForDb[db.database_id]"
                class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px]"
              >
                <option value="">{{ t('apps.coverage.selectAppPlaceholder') }}</option>
                <option v-for="appItem in applications" :key="appItem.id" :value="appItem.id">
                  {{ appItem.name }}
                </option>
              </select>
              <button
                type="button"
                :disabled="!selectedAppForDb[db.database_id]"
                class="rounded-lg bg-tejon-navy px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:opacity-40"
                @click="handleAssign(db)"
              >
                {{ t('apps.coverage.assignBtn') }}
              </button>
            </div>
          </div>

          <p
            v-if="report.unmapped_databases.length === 0"
            class="py-8 text-center text-xs text-emerald-700"
          >
            {{ t('apps.coverage.allDatabasesCovered') }}
          </p>
        </div>
      </section>
    </div>
  </div>
</template>
