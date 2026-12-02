<script setup lang="ts">
import { ref } from 'vue'
import { ShieldCheck } from 'lucide-vue-next'
import logoUrl from '../assets/tejonmap-logo.png'
import { useModalA11y } from '../composables/useModalA11y'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: true,
  onClose: () => emit('close'),
})

const firewallLayers = [
  {
    title: '1. Guarda SQL en tiempo de ejecución',
    detail: 'Bloquea incondicionalmente escrituras, DML, DELETE y DDL sin importar los permisos de la cuenta.',
  },
  {
    title: '2. Auditoría Pre-Flight de privilegios',
    detail: 'Clasifica la cuenta en semáforo verde/ámbar/rojo antes de escanear y genera el script mínimo de solo lectura.',
  },
  {
    title: '3. Bloqueo ámbar por defecto',
    detail: 'Detiene escaneos con cuentas privilegiadas salvo autorización explícita por servidor.',
  },
  {
    title: '4. Cero extracción de filas ni credenciales',
    detail: 'Solo descubre metadatos de catálogo; secretos cifrados en llavero del SO y SQLite cifrado localmente.',
  },
]
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="about-modal-title"
    data-testid="about-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <div class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-3">
          <img
            :src="logoUrl"
            alt="TejonMap logo"
            class="h-10 w-10 rounded-lg border border-tejon-emerald/40 bg-white/5 object-contain p-0.5"
          />
          <div>
            <h2 id="about-modal-title" class="text-base font-semibold">Acerca de TejonMap</h2>
            <p class="text-xs text-slate-300">Versión 1.0.0 · Licencia FSL-1.1-MIT</p>
          </div>
        </div>
        <button
          type="button"
          data-testid="about-close-x-btn"
          class="text-xs text-slate-300 hover:text-white"
          @click="emit('close')"
        >
          Cerrar
        </button>
      </div>

      <div class="space-y-4 p-6 text-xs text-slate-700">
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5">
          <div>
            <span class="font-semibold text-tejon-navy">TejonMap</span>
            <span class="ml-1.5 text-slate-600">v1.0.0</span>
          </div>
          <span class="rounded-full bg-slate-200 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-slate-800">
            FSL-1.1-MIT
          </span>
        </div>

        <div class="rounded-lg border border-emerald-200 bg-emerald-50/70 p-3.5">
          <div class="flex items-center gap-2 font-semibold text-emerald-950">
            <ShieldCheck class="h-4 w-4 text-tejon-emerald" />
            <span>Firewall de Solo Lectura en 4 Capas</span>
          </div>
          <ul class="mt-2 space-y-1.5 text-emerald-950">
            <li v-for="layer in firewallLayers" :key="layer.title">
              <strong>{{ layer.title }}:</strong> {{ layer.detail }}
            </li>
          </ul>
        </div>

        <div class="rounded-lg border border-slate-200 bg-white p-3.5 leading-relaxed text-slate-600">
          <p class="font-semibold text-tejon-navy">Aviso AS-IS</p>
          <p class="mt-1">
            Este software se entrega "TAL CUAL" ("AS-IS"), sin garantías expresas ni implícitas de comerciabilidad o idoneidad. El usuario es responsable de contar con autorización para inspeccionar los servidores registrados.
          </p>
        </div>
      </div>

      <div class="flex justify-end border-t border-slate-200 px-6 py-3">
        <button
          type="button"
          data-testid="about-close-btn"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E]"
          @click="emit('close')"
        >
          Entendido
        </button>
      </div>
    </div>
  </div>
</template>
