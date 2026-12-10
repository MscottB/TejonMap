<script setup lang="ts">
import { Check } from 'lucide-vue-next'
import { reactive } from 'vue'
import { useI18n } from '../i18n'
import type { ColumnRecord } from '../types/api'

const props = defineProps<{
  columns: ColumnRecord[]
  /** Saved human note per column, keyed by lowercase column name. */
  notes: Record<string, string>
}>()

const emit = defineEmits<{
  (e: 'save', columnName: string, notes: string): void
}>()

const { t } = useI18n()

// Only rows the user touched live here; the rest render the saved note.
const drafts = reactive<Record<string, string>>({})
const sent = reactive<Record<string, boolean>>({})

function savedNote(col: ColumnRecord): string {
  return props.notes[col.name.trim().toLowerCase()] ?? ''
}

function shownNote(col: ColumnRecord): string {
  return drafts[col.name] ?? savedNote(col)
}

function revert(col: ColumnRecord): void {
  delete drafts[col.name]
}

function commit(col: ColumnRecord): void {
  const draft = drafts[col.name]
  if (draft === undefined) return
  const next = draft.trim()
  if (next === savedNote(col)) {
    revert(col)
    return
  }
  drafts[col.name] = next
  sent[col.name] = true
  emit('save', col.name, next)
}

// Enter only moves focus: leaving the field is what saves, so each edit is sent once.
function focusNext(evt: KeyboardEvent): void {
  const input = evt.target as HTMLInputElement
  const next = input.closest('li')?.nextElementSibling?.querySelector('input')
  if (next) next.focus()
  else input.blur()
}
</script>

<template>
  <div
    data-testid="logbook-column-notes-editor"
    class="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 text-xs"
  >
    <p class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
      {{ t('logbook.columnNotesTitle', { count: columns.length }) }}
    </p>
    <p class="text-[11px] text-slate-500">{{ t('logbook.columnNotesHint') }}</p>
    <ul class="max-h-72 space-y-1 overflow-y-auto pr-0.5">
      <li
        v-for="col in columns"
        :key="col.id || col.name"
        class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_0.875rem] items-center gap-2"
      >
        <label class="contents">
          <span class="flex min-w-0 items-center gap-1" :title="col.data_type">
            <span v-if="col.is_pk" class="shrink-0 rounded bg-amber-100 px-1 text-[10px] font-bold text-amber-800">PK</span>
            <span class="truncate font-mono text-[11px] font-semibold text-tejon-navy">{{ col.name }}</span>
          </span>
          <input
            type="text"
            :value="shownNote(col)"
            :data-testid="`logbook-colnote-input-${col.name}`"
            :placeholder="col.description || t('logbook.columnNotePlaceholder')"
            class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
            @input="drafts[col.name] = ($event.target as HTMLInputElement).value"
            @keydown.enter.prevent="focusNext"
            @keydown.esc="revert(col)"
            @blur="commit(col)"
          />
        </label>
        <Check
          v-if="sent[col.name] && shownNote(col) === savedNote(col)"
          :data-testid="`logbook-colnote-saved-${col.name}`"
          class="h-3.5 w-3.5 text-tejon-emerald-dark"
          role="img"
          :aria-label="t('logbook.descSavedInline')"
        />
      </li>
    </ul>
  </div>
</template>
