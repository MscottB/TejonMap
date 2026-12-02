<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { AlertOctagon, CheckCircle2, FileArchive, ShieldAlert } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { api, type ConflictPolicy, type ImportPreview } from '../types/api'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported'): void
}>()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: true,
  onClose: () => emit('close'),
})

const tab = ref<'export' | 'import'>('export')

const exportForm = reactive({
  exported_by: '',
  passphrase: '',
  anonymize_hosts: true,
})
const exporting = ref(false)
const exportResultPath = ref<string | null>(null)
const exportError = ref<string | null>(null)

const importForm = reactive({
  file_path: '',
  passphrase: '',
  policy: 'reject_downgrade' as ConflictPolicy,
})
const selectingFile = ref(false)
const previewing = ref(false)
const importing = ref(false)
const preview = ref<ImportPreview | null>(null)
const importError = ref<string | null>(null)
const importSuccess = ref(false)

const selectedFileName = computed(() => {
  const raw = importForm.file_path.trim()
  if (!raw) return ''
  const parts = raw.split(/[\\/]/)
  return parts[parts.length - 1] || raw
})

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return
    exportResultPath.value = null
    exportError.value = null
    importForm.file_path = ''
    preview.value = null
    importError.value = null
    importSuccess.value = false
  }
)

const isApplyBlocked = computed(() => {
  if (!preview.value) return true
  if (preview.value.status === 'no_changes') return true
  if (preview.value.status === 'downgrade_blocked' && importForm.policy === 'reject_downgrade') {
    return true
  }
  return false
})

async function handleExport(): Promise<void> {
  exporting.value = true
  exportError.value = null
  exportResultPath.value = null
  try {
    const outPath = await api.exportTeamBundle(
      {
        exported_by: exportForm.exported_by,
        passphrase: exportForm.passphrase,
        anonymize_hosts: exportForm.anonymize_hosts,
      },
      ''
    )
    if (outPath) {
      exportResultPath.value = outPath
    }
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  } finally {
    exporting.value = false
  }
}

async function handleSelectBundleFile(): Promise<void> {
  selectingFile.value = true
  importError.value = null
  try {
    const chosen = await api.selectBundleFile()
    if (chosen) {
      importForm.file_path = chosen
      preview.value = null
      importSuccess.value = false
    }
  } catch (err) {
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    selectingFile.value = false
  }
}

async function handlePreview(): Promise<void> {
  previewing.value = true
  importError.value = null
  importSuccess.value = false
  try {
    preview.value = await api.previewTeamBundle(importForm.file_path.trim(), importForm.passphrase)
  } catch (err) {
    preview.value = null
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    previewing.value = false
  }
}

async function handleImport(): Promise<void> {
  if (!preview.value || isApplyBlocked.value) return
  importing.value = true
  importError.value = null
  try {
    preview.value = await api.importTeamBundle(
      importForm.file_path.trim(),
      importForm.passphrase,
      importForm.policy
    )
    importSuccess.value = true
    emit('imported')
  } catch (err) {
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    importing.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="bundle-modal-title"
    data-testid="bundle-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <FileArchive class="h-5 w-5 text-tejon-emerald" />
          <div>
            <h2 id="bundle-modal-title" class="text-base font-semibold">Paquete de Conocimiento de Equipo (.tejonbundle.json)</h2>
            <p class="text-xs text-slate-300">Sincronización versionada sin credenciales y con protección anti-downgrade</p>
          </div>
        </div>
        <button type="button" class="text-xs text-slate-300 hover:text-white" @click="emit('close')">
          Cerrar
        </button>
      </div>

      <div class="flex border-b border-slate-200 bg-slate-50 px-6">
        <button
          type="button"
          data-testid="bundle-tab-export"
          class="border-b-2 px-4 py-2.5 text-xs font-semibold transition"
          :class="
            tab === 'export'
              ? 'border-tejon-emerald text-tejon-navy'
              : 'border-transparent text-slate-500 hover:text-slate-800'
          "
          @click="tab = 'export'"
        >
          Exportar paquete
        </button>
        <button
          type="button"
          data-testid="bundle-tab-import"
          class="border-b-2 px-4 py-2.5 text-xs font-semibold transition"
          :class="
            tab === 'import'
              ? 'border-tejon-emerald text-tejon-navy'
              : 'border-transparent text-slate-500 hover:text-slate-800'
          "
          @click="tab = 'import'"
        >
          Importar y previsualizar
        </button>
      </div>

      <form v-if="tab === 'export'" class="space-y-4 p-6 text-sm" @submit.prevent="handleExport">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label class="block text-xs font-semibold text-slate-700">Exportado por</label>
            <input
              v-model="exportForm.exported_by"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="tu.nombre o equipo-datos"
            />
          </div>
          <div>
            <label class="block text-xs font-semibold text-slate-700">Frase de cifrado (opcional)</label>
            <input
              v-model="exportForm.passphrase"
              type="password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="Cifrar con Argon2id + AES-GCM"
            />
          </div>
        </div>

        <label class="flex cursor-pointer items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-800">
          <input
            v-model="exportForm.anonymize_hosts"
            type="checkbox"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>Anonimizar nombres de hosts e inicios de sesión reales antes de exportar</span>
        </label>

        <p class="text-xs text-slate-500">
          Al exportar se abrirá el diálogo nativo del sistema para elegir el archivo <span class="font-mono">.tejonbundle.json</span> de destino.
        </p>

        <p v-if="exportError" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ exportError }}</p>
        <p v-if="exportResultPath" class="rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          Paquete exportado en: <span class="font-mono">{{ exportResultPath }}</span>
        </p>

        <div class="flex justify-end">
          <button
            type="submit"
            data-testid="bundle-export-btn"
            :disabled="exporting"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          >
            {{ exporting ? 'Exportando...' : 'Exportar paquete (.tejonbundle.json)' }}
          </button>
        </div>
      </form>

      <div v-else class="space-y-4 p-6 text-sm">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label class="block text-xs font-semibold text-slate-700">Archivo .tejonbundle.json</label>
            <div class="mt-1 flex flex-col gap-1.5">
              <button
                type="button"
                data-testid="select-bundle-file-btn"
                :disabled="selectingFile"
                class="w-full rounded-lg border border-slate-300 bg-slate-50 px-3 py-2 text-left text-xs font-semibold text-tejon-navy transition hover:bg-slate-100 disabled:opacity-50"
                @click="handleSelectBundleFile"
              >
                {{ selectingFile ? 'Abriendo selector...' : 'Seleccionar archivo (.tejonbundle.json)' }}
              </button>
              <p
                data-testid="bundle-selected-file"
                class="truncate text-xs"
                :class="selectedFileName ? 'font-mono text-slate-700' : 'text-slate-400'"
                :title="importForm.file_path || undefined"
              >
                {{ selectedFileName || 'Ningún archivo seleccionado' }}
              </p>
            </div>
          </div>
          <div>
            <label class="block text-xs font-semibold text-slate-700">Frase de descifrado (si aplica)</label>
            <input
              v-model="importForm.passphrase"
              type="password"
              data-testid="bundle-import-passphrase"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="••••••••"
            />
          </div>
        </div>

        <div class="flex justify-end">
          <button
            type="button"
            data-testid="bundle-preview-btn"
            :disabled="previewing || !importForm.file_path.trim()"
            class="rounded-lg border border-tejon-navy bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            @click="handlePreview"
          >
            {{ previewing ? 'Analizando...' : 'Previsualizar paquete' }}
          </button>
        </div>

        <div v-if="preview" class="space-y-3 rounded-lg border border-slate-200 bg-slate-50 p-4 text-xs">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-semibold text-slate-800">
              Autor: {{ preview.exported_by || 'N/D' }} · SHA-256: <code class="font-mono">{{ preview.content_sha256.slice(0, 12) }}</code>
            </span>
            <span
              class="rounded-full px-2.5 py-0.5 font-semibold"
              :class="{
                'bg-emerald-100 text-emerald-800': preview.status === 'ready_to_merge',
                'bg-red-100 text-red-800': preview.status === 'downgrade_blocked',
                'bg-amber-100 text-amber-800': preview.status === 'no_changes',
              }"
            >
              {{ preview.status }}
            </span>
          </div>

          <div
            v-if="preview.status === 'downgrade_blocked' || preview.status === 'no_changes'"
            role="alert"
            data-testid="bundle-blocking-alert"
            class="flex items-start gap-2.5 rounded-lg border p-3"
            :class="
              preview.status === 'downgrade_blocked'
                ? 'border-red-300 bg-red-50 text-red-900'
                : 'border-amber-300 bg-amber-50 text-amber-900'
            "
          >
            <component
              :is="preview.status === 'downgrade_blocked' ? AlertOctagon : ShieldAlert"
              class="mt-0.5 h-4 w-4 shrink-0"
            />
            <div class="space-y-1">
              <p class="font-semibold">
                {{
                  preview.status === 'downgrade_blocked'
                    ? `Importación bloqueada (downgrade_blocked): ${preview.blocked_reason || 'El paquete contiene datos más antiguos que el catálogo local.'}`
                    : 'Sin cambios nuevos (no_changes): Este paquete ya fue importado anteriormente con idéntico SHA-256.'
                }}
              </p>
              <ul v-if="preview.conflicts?.length" class="list-disc space-y-1 pl-4">
                <li v-for="(c, i) in preview.conflicts" :key="`${c.target_key}-${i}`">
                  <strong>{{ c.entity_kind }}</strong> ({{ c.target_key }}): local {{ c.local_timestamp }} vs paquete {{ c.bundle_timestamp }} — {{ c.reason }}
                </li>
              </ul>
            </div>
          </div>

          <div v-if="preview.status !== 'no_changes'" class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            <div class="rounded bg-white p-2 border border-slate-200">
              Servidores: +{{ preview.diff_summary.servers_added }} / ~{{ preview.diff_summary.servers_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              Objetos: +{{ preview.diff_summary.objects_added }} / ~{{ preview.diff_summary.objects_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              Rutinas: +{{ preview.diff_summary.routines_added }} / ~{{ preview.diff_summary.routines_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              Anotaciones: +{{ preview.diff_summary.annotations_added }} / ~{{ preview.diff_summary.annotations_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              Vínculos manuales: +{{ preview.diff_summary.manual_links_added }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              Presets IA: +{{ preview.diff_summary.presets_added }}
            </div>
          </div>

          <div v-if="preview.status !== 'no_changes'">
            <label class="block font-semibold text-slate-700">Política de conflictos</label>
            <select
              v-model="importForm.policy"
              data-testid="bundle-policy-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="reject_downgrade">reject_downgrade (Bloquear si hay datos más antiguos — recomendado)</option>
              <option value="keep_newer">keep_newer (Conservar siempre la versión más reciente)</option>
              <option value="force_overwrite">force_overwrite (Sobrescribir estado local)</option>
            </select>
          </div>
        </div>

        <p v-if="importError" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ importError }}</p>
        <p v-if="importSuccess" class="flex items-center gap-1.5 rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          <CheckCircle2 class="h-4 w-4 text-tejon-emerald" />
          Paquete importado y combinado en el catálogo local.
        </p>

        <div class="flex justify-end gap-2 border-t border-slate-200 pt-4">
          <button
            type="button"
            class="rounded-lg border border-slate-300 px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
            @click="emit('close')"
          >
            Cerrar
          </button>
          <button
            type="button"
            data-testid="bundle-apply-btn"
            :disabled="isApplyBlocked || importing"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-50"
            @click="handleImport"
          >
            {{ importing ? 'Importando...' : 'Aplicar importación' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
