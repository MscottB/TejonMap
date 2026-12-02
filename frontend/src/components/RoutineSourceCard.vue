<script setup lang="ts">
import { computed } from 'vue'
import { Sparkles } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { RoutineRecord } from '../types/api'

interface SqlToken {
  text: string
  highlight: boolean
}

const props = defineProps<{
  routine: RoutineRecord
}>()

const emit = defineEmits<{
  (e: 'add-to-basket', id: string, label: string): void
}>()

const { t } = useI18n()

const isEncryptedWithoutSource = computed(
  () => props.routine.is_encrypted && !(props.routine.definition ?? '').trim()
)

const highlightedSqlTokens = computed<SqlToken[]>(() => {
  const src = props.routine.definition ?? ''
  if (!src) return []
  const ident = '(?:\\[[^\\]]+\\]|"[^"]+"|[A-Za-z_@#][A-Za-z0-9_@#$]*)'
  const extPattern = new RegExp(
    `(?:\\b(?:OPENQUERY|OPENROWSET|DBLINK(?:_EXEC|_CONNECT|_SEND_QUERY)?)\\s*\\([^)]*\\)|${ident}\\s*\\.\\s*(?:${ident})?\\s*\\.\\s*(?:${ident})?\\s*\\.\\s*${ident})`,
    'gi'
  )
  const tokens: SqlToken[] = []
  let lastIdx = 0
  let match: RegExpExecArray | null
  while ((match = extPattern.exec(src)) !== null) {
    if (match.index > lastIdx) {
      tokens.push({ text: src.slice(lastIdx, match.index), highlight: false })
    }
    tokens.push({ text: match[0], highlight: true })
    lastIdx = match.index + match[0].length
  }
  if (lastIdx < src.length) {
    tokens.push({ text: src.slice(lastIdx), highlight: false })
  }
  return tokens
})
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-3">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="text-sm font-bold text-tejon-navy">
            {{ t('routine.sqlViewerTitle', { name: `${routine.schema_name ? `${routine.schema_name}.` : ''}${routine.name}` }) }}
          </h4>
          <span
            v-if="isEncryptedWithoutSource"
            data-testid="routine-encrypted-badge"
            class="rounded-full border border-amber-300 bg-amber-50 px-2 py-0.5 text-[11px] font-semibold text-amber-800"
          >
            {{ t('routine.encryptedBadge') }}
          </span>
        </div>
        <p class="text-xs text-slate-500">
          {{ routine.signature || routine.routine_type }}
          <span v-if="routine.description"> · {{ routine.description }}</span>
        </p>
      </div>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
        @click="emit('add-to-basket', routine.id, routine.name)"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {{ t('routine.addToBasketBtn') }}
      </button>
    </div>

    <div
      v-if="isEncryptedWithoutSource"
      data-testid="routine-encrypted-notice"
      class="mt-3 rounded-lg border border-amber-200 bg-amber-50/70 p-4 text-xs text-amber-900"
    >
      <p class="font-semibold">{{ t('routine.encryptedBadge') }}</p>
      <p class="mt-1 text-amber-800">
        {{ t('routine.encryptedNoticeDetail') }}
      </p>
    </div>

    <pre v-else class="mt-3 max-h-80 overflow-auto rounded-lg bg-slate-950 p-4 text-xs leading-relaxed text-slate-100"><code><span
      v-for="(tok, idx) in highlightedSqlTokens"
      :key="idx"
      :data-testid="tok.highlight ? 'sp-ext-ref-highlight' : undefined"
      :class="tok.highlight ? 'rounded bg-amber-400/25 px-1 font-semibold text-amber-200 underline decoration-amber-400' : ''"
    >{{ tok.text }}</span></code></pre>
  </div>
</template>
