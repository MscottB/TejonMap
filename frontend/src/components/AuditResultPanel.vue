<script setup lang="ts">
import { ref } from 'vue'
import { Check, Copy, ShieldAlert, ShieldCheck, TriangleAlert } from 'lucide-vue-next'
import type { AuditReport, AuditStatus } from '../types/api'

const props = defineProps<{
  serverId: string
  status: AuditStatus
  report: AuditReport | null
  scriptText: string
  roOverrideAllowed: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-override', allowed: boolean): void
  (e: 'refresh-script'): void
}>()

const copied = ref(false)

async function copyScript(): Promise<void> {
  if (!props.scriptText) return
  try {
    await navigator.clipboard.writeText(props.scriptText)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    copied.value = false
  }
}
</script>

<template>
  <div
    v-if="status || report || scriptText"
    :data-testid="`audit-panel-${serverId}`"
    class="mt-4 space-y-3 rounded-lg border p-3.5 text-xs"
    :class="{
      'border-emerald-200 bg-emerald-50/60': status === 'green',
      'border-amber-300 bg-amber-50/70': status === 'amber',
      'border-red-300 bg-red-50/70': status === 'red',
      'border-slate-200 bg-slate-50': !status,
    }"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 font-semibold">
        <ShieldCheck v-if="status === 'green'" class="h-4 w-4 text-tejon-emerald" />
        <TriangleAlert v-else-if="status === 'amber'" class="h-4 w-4 text-amber-600" />
        <ShieldAlert v-else-if="status === 'red'" class="h-4 w-4 text-red-600" />
        <span>
          {{
            status === 'green'
              ? 'Auditoría Pre-Flight: VERDE (Permisos mínimos de solo lectura confirmados)'
              : status === 'amber'
                ? 'Auditoría Pre-Flight: ÁMBAR (Privilegios elevados detectados — escaneo bloqueado por defecto)'
                : status === 'red'
                  ? 'Auditoría Pre-Flight: ROJO (Faltan permisos mínimos de catálogo — escaneo parcial disponible — algunos bloques quedarán incompletos)'
                  : 'Script de cuenta mínima de solo lectura'
          }}
        </span>
      </div>
      <button
        type="button"
        class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
        @click="emit('refresh-script')"
      >
        Regenerar script RO
      </button>
    </div>

    <ul v-if="report?.issues?.length" class="space-y-1.5">
      <li
        v-for="(issue, idx) in report.issues"
        :key="`${issue.code}-${idx}`"
        class="rounded border border-black/10 bg-white/80 px-2.5 py-1.5"
      >
        <div class="font-semibold text-slate-800">
          [{{ issue.code }}] {{ issue.message }}
        </div>
        <div v-if="issue.detail" class="mt-0.5 text-slate-600">
          {{ issue.detail }}
        </div>
      </li>
    </ul>

    <ul
      v-if="report?.warnings?.length"
      data-testid="audit-warnings-list"
      class="space-y-1 rounded border border-amber-200 bg-white/75 px-3 py-2 text-amber-900"
    >
      <li v-for="(warn, idx) in report.warnings" :key="`warn-${idx}`">
        ⚠ {{ warn }}
      </li>
    </ul>

    <div v-if="status === 'amber'" class="rounded-md border border-amber-300 bg-white/90 p-2.5">
      <label class="flex cursor-pointer items-start gap-2">
        <input
          type="checkbox"
          :checked="roOverrideAllowed"
          :data-testid="`ro-override-${serverId}`"
          class="mt-0.5 h-4 w-4 rounded border-amber-400 text-amber-600 focus:ring-amber-500"
          @change="emit('toggle-override', ($event.target as HTMLInputElement).checked)"
        />
        <span class="font-medium text-amber-950">
          Autorizo explícitamente escanear metadatos de catálogo con esta cuenta privilegiada (TejonMap mantiene el bloqueo de solo lectura en ejecución).
        </span>
      </label>
    </div>

    <div v-if="scriptText" class="space-y-1.5">
      <div class="flex items-center justify-between">
        <span class="font-semibold text-slate-700">Script SQL mínimo recomendado (Solo Lectura):</span>
        <button
          type="button"
          :data-testid="`copy-script-${serverId}`"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="copyScript"
        >
          <Check v-if="copied" class="h-3.5 w-3.5 text-tejon-emerald" />
          <Copy v-else class="h-3.5 w-3.5" />
          {{ copied ? 'Copiado' : 'Copiar script SQL' }}
        </button>
      </div>
      <pre class="max-h-40 overflow-auto rounded-md bg-slate-900 p-3 font-mono text-[11px] leading-relaxed text-emerald-200"><code>{{ scriptText }}</code></pre>
    </div>
  </div>
</template>
