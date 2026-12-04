<script setup lang="ts">
import {
  Copy,
  Download,
  Eye,
  Files,
  MoreVertical,
  Pencil,
  Play,
  Sparkles,
  Trash2,
} from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { SavedQueryRecord } from '../types/api'

defineProps<{
  query: SavedQueryRecord
  isOpen: boolean
  adHocDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-menu', id: string): void
  (e: 'run', rec: SavedQueryRecord): void
  (e: 'inspect', rec: SavedQueryRecord): void
  (e: 'edit', rec: SavedQueryRecord): void
  (e: 'duplicate', rec: SavedQueryRecord): void
  (e: 'add-basket', rec: SavedQueryRecord): void
  (e: 'copy-sql', rec: SavedQueryRecord): void
  (e: 'export-one', rec: SavedQueryRecord): void
  (e: 'request-delete', rec: SavedQueryRecord): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="relative inline-flex items-center justify-end gap-1">
    <button
      type="button"
      :data-testid="`query-run-btn-${query.id}`"
      :disabled="Boolean(adHocDisabled)"
      :title="adHocDisabled ? t('queries.adHocPolicyBanner') : t('queries.runBtn')"
      class="inline-flex items-center gap-1 rounded-md bg-tejon-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
      @click="emit('run', query)"
    >
      <Play class="h-3 w-3" />
      <span>{{ t('queries.runBtn') }}</span>
    </button>

    <button
      type="button"
      :data-testid="`query-edit-btn-${query.id}`"
      :title="t('queries.editBtn')"
      class="inline-flex items-center rounded-md border border-slate-300 bg-white p-1.5 text-slate-700 hover:bg-slate-50"
      @click="emit('edit', query)"
    >
      <Pencil class="h-3.5 w-3.5" />
    </button>

    <button
      type="button"
      data-query-menu-trigger="true"
      :data-testid="`query-menu-btn-${query.id}`"
      :aria-label="t('queries.moreActionsAria')"
      aria-haspopup="menu"
      :aria-expanded="isOpen"
      class="inline-flex items-center rounded-md border border-slate-300 bg-white p-1.5 text-slate-700 hover:bg-slate-50"
      @click.stop="emit('toggle-menu', query.id)"
    >
      <MoreVertical class="h-3.5 w-3.5" />
    </button>

    <div
      v-if="isOpen"
      role="menu"
      data-query-menu-popup="true"
      :data-testid="`query-menu-popup-${query.id}`"
      class="absolute right-0 top-full z-40 mt-1 w-52 rounded-lg border border-slate-200 bg-white py-1 text-left text-xs shadow-lg"
      @click.stop
    >
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-menu-view-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100"
        @click="emit('inspect', query)"
      >
        <Eye class="h-3.5 w-3.5 text-slate-500" />
        {{ t('queries.viewSqlBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-menu-copy-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100"
        @click="emit('copy-sql', query)"
      >
        <Copy class="h-3.5 w-3.5 text-slate-500" />
        {{ t('queries.copySqlBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-menu-dup-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100"
        @click="emit('duplicate', query)"
      >
        <Files class="h-3.5 w-3.5 text-slate-500" />
        {{ t('queries.duplicateBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-add-basket-btn-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-tejon-emerald-dark hover:bg-emerald-50"
        @click="emit('add-basket', query)"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {{ t('queries.addBasketBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-menu-export-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100"
        @click="emit('export-one', query)"
      >
        <Download class="h-3.5 w-3.5 text-slate-500" />
        {{ t('queries.exportOneBtn') }}
      </button>
      <div class="my-1 border-t border-slate-100" />
      <button
        type="button"
        role="menuitem"
        :data-testid="`query-delete-btn-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 font-medium text-red-700 hover:bg-red-50"
        @click="emit('request-delete', query)"
      >
        <Trash2 class="h-3.5 w-3.5" />
        {{ t('queries.deleteBtn') }}
      </button>
    </div>
  </div>
</template>
