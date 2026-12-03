<script setup lang="ts">
import { GitBranch, Plus, Search, Sparkles } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import type { SearchResults } from '../types/api'

defineProps<{
  quickQuery: string
  quickResults: SearchResults | null
}>()

const emit = defineEmits<{
  (e: 'update:quickQuery', value: string): void
  (e: 'quick-search'): void
  (e: 'expand-db', dbId: string): void
  (e: 'expand-fk'): void
  (e: 'expand-routines'): void
}>()

const basket = useContextBasketStore()
const { t } = useI18n()
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex items-center justify-between">
      <h3 class="text-sm font-bold text-tejon-navy">
        {{ t('context.basketTitle', { count: basket.totalCount }) }}
      </h3>
      <button
        v-if="basket.totalCount > 0"
        type="button"
        class="text-xs text-slate-600 hover:text-red-700"
        @click="basket.clearBasket()"
      >
        {{ t('context.clearBasket') }}
      </button>
    </div>

    <div class="flex gap-2">
      <input
        :value="quickQuery"
        type="text"
        data-testid="basket-quick-search"
        :aria-label="t('context.quickSearchPlaceholder')"
        :placeholder="t('context.quickSearchPlaceholder')"
        class="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
        @input="emit('update:quickQuery', ($event.target as HTMLInputElement).value)"
        @keyup.enter="emit('quick-search')"
      />
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium hover:bg-slate-50"
        @click="emit('quick-search')"
      >
        <Search class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('common.search') }}
      </button>
    </div>

    <div v-if="quickResults" class="space-y-1 rounded-lg border border-slate-100 bg-slate-50 p-2 text-xs">
      <button
        v-for="obj in quickResults.objects"
        :key="obj.id"
        type="button"
        class="flex w-full items-center justify-between rounded px-2 py-1 text-left hover:bg-emerald-50"
        @click="basket.addObject(obj.id, obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name)"
      >
        <span>{{ t('context.quickTablePrefix') }} {{ obj.schema_name ? `${obj.schema_name}.` : '' }}{{ obj.name }}</span>
        <Plus class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
      </button>
      <button
        v-for="rt in quickResults.routines"
        :key="rt.id"
        type="button"
        class="flex w-full items-center justify-between rounded px-2 py-1 text-left hover:bg-emerald-50"
        @click="basket.addRoutine(rt.id, rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name)"
      >
        <span>{{ t('context.quickRoutinePrefix') }} {{ rt.schema_name ? `${rt.schema_name}.` : '' }}{{ rt.name }}</span>
        <Plus class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
      </button>
    </div>

    <div class="space-y-2 text-xs">
      <div v-if="basket.serverIds.length > 0" data-testid="basket-chips-servers" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.chipsServers', { count: basket.serverIds.length }) }}</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.serverIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-slate-200 px-2.5 py-0.5 font-medium text-tejon-navy"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`remove-server-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-slate-600 hover:text-red-700"
              @click="basket.removeServer(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>

      <div v-if="basket.databaseIds.length > 0" data-testid="basket-chips-databases" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.chipsDatabases', { count: basket.databaseIds.length }) }}</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.databaseIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 font-medium text-emerald-900"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`expand-db-${id}`"
              :title="t('context.expandDbTooltip')"
              :aria-label="t('context.expandDbAria', { label: basket.labelFor(id) })"
              class="ml-0.5 rounded px-1 font-bold text-emerald-800 hover:bg-emerald-200"
              @click="emit('expand-db', id)"
            >
              +
            </button>
            <button
              type="button"
              :data-testid="`remove-database-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-emerald-800 hover:text-red-700"
              @click="basket.removeDatabase(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>

      <div v-if="basket.objectIds.length > 0" data-testid="basket-chips-objects" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.chipsObjects', { count: basket.objectIds.length }) }}</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.objectIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2.5 py-0.5 font-medium text-tejon-navy"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`remove-object-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-slate-600 hover:text-red-700"
              @click="basket.removeObject(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>

      <div v-if="basket.routineIds.length > 0" data-testid="basket-chips-routines" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.chipsRoutines', { count: basket.routineIds.length }) }}</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.routineIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-0.5 font-medium text-indigo-800"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`remove-routine-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-indigo-700 hover:text-red-700"
              @click="basket.removeRoutine(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>

      <div v-if="basket.linkIds.length > 0" data-testid="basket-chips-links" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.chipsLinks', { count: basket.linkIds.length }) }}</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.linkIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 font-medium text-amber-900"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`remove-link-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-amber-800 hover:text-red-700"
              @click="basket.removeLink(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>

      <div v-if="basket.savedQueryIds.length > 0" data-testid="basket-chips-queries" class="space-y-1">
        <p class="font-semibold text-slate-600">{{ t('context.savedQueriesGroup') }} ({{ basket.savedQueryIds.length }})</p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in basket.savedQueryIds"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full bg-teal-50 px-2.5 py-0.5 font-medium text-teal-900"
          >
            {{ basket.labelFor(id) }}
            <button
              type="button"
              :data-testid="`remove-saved-query-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="text-teal-800 hover:text-red-700"
              @click="basket.removeSavedQuery(id)"
            >
              ×
            </button>
          </span>
        </div>
      </div>
    </div>

    <div class="flex flex-col gap-2 border-t border-slate-200 pt-3 text-xs">
      <button
        type="button"
        data-testid="expand-fk-btn"
        :disabled="basket.objectIds.length === 0"
        class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
        @click="emit('expand-fk')"
      >
        <GitBranch class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('context.expandFkBtn') }}
      </button>
      <button
        type="button"
        data-testid="expand-routines-btn"
        :disabled="basket.objectIds.length === 0"
        class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
        @click="emit('expand-routines')"
      >
        <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('context.expandRoutinesBtn') }}
      </button>
    </div>
  </div>
</template>
