<script setup lang="ts">
import { ref } from 'vue'
import { AlertTriangle, ShieldCheck } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'

const props = defineProps<{
  open: boolean
  loading?: boolean
  error?: string | null
}>()

const emit = defineEmits<{
  (e: 'accept'): void
}>()

const acknowledged = ref(false)
const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: false,
})
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="disclaimer-title"
    data-testid="disclaimer-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
  >
    <div class="w-full max-w-xl rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center gap-3 border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white rounded-t-xl">
        <AlertTriangle class="h-6 w-6 shrink-0 text-amber-400" />
        <div>
          <h2 id="disclaimer-title" class="text-base font-semibold">
            Aviso de Uso y Garantía AS-IS — TejonMap
          </h2>
          <p class="text-xs text-slate-300">
            Requerido antes del primer uso
          </p>
        </div>
      </div>

      <div class="space-y-4 p-6 text-sm text-slate-700">
        <div class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
          <div class="flex items-center gap-2 font-semibold">
            <ShieldCheck class="h-4 w-4 text-tejon-emerald" />
            <span>Garantía Técnica de Solo Lectura</span>
          </div>
          <p class="mt-1 text-xs leading-relaxed">
            TejonMap ejecuta exclusivamente consultas de catálogo de solo lectura y aplica guardas en tiempo de ejecución contra sentencias de escritura o DDL, además de auditar permisos previos al escaneo.
          </p>
        </div>

        <p class="leading-relaxed">
          Esta herramienta se proporciona <strong>TAL CUAL ("AS-IS")</strong>, sin garantías de ningún tipo. Usted es responsable de contar con autorización explícita antes de inspeccionar servidores de bases de datos, verificar el impacto en entornos productivos y resguardar las exportaciones de esquemas o paquetes de equipo generados localmente.
        </p>

        <label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-slate-200 bg-slate-50 p-3">
          <input
            v-model="acknowledged"
            type="checkbox"
            data-testid="disclaimer-checkbox"
            class="mt-0.5 h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span class="text-xs font-medium text-slate-800">
            Entiendo y acepto los términos AS-IS y confirmo que cuento con autorización para descubrir los metadatos de los servidores que registre.
          </span>
        </label>

        <p v-if="error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ error }}
        </p>
      </div>

      <div class="flex justify-end border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          data-testid="disclaimer-accept-btn"
          :disabled="!acknowledged || loading"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white transition hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-50"
          @click="emit('accept')"
        >
          {{ loading ? 'Guardando...' : 'Aceptar y continuar' }}
        </button>
      </div>
    </div>
  </div>
</template>
