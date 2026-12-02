<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { Bot } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { api } from '../types/api'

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

const form = reactive({
  enabled: false,
  provider_id: 'openai',
  base_url: 'https://api.openai.com/v1',
  model: 'gpt-4o-mini',
  api_key: '',
})
const hasApiKey = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref<string | null>(null)
const savedNotice = ref(false)

const presets: Record<string, { base_url: string; model: string }> = {
  openai: { base_url: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  gemini: { base_url: 'https://generativelanguage.googleapis.com/v1beta/openai', model: 'gemini-2.5-flash' },
  ollama: { base_url: 'http://localhost:11434/v1', model: 'llama3.1' },
  custom: { base_url: '', model: '' },
}

watch(
  () => props.open,
  async (isOpen) => {
    if (!isOpen) return
    loading.value = true
    error.value = null
    savedNotice.value = false
    try {
      const cfg = await api.getAIConfig()
      form.enabled = cfg.enabled
      const rawProvider = (cfg.provider_id || '').trim()
      form.provider_id =
        !rawProvider || rawProvider === 'default'
          ? 'openai'
          : rawProvider in presets
            ? rawProvider
            : 'custom'
      form.base_url = cfg.base_url || presets.openai.base_url
      form.model = cfg.model || presets.openai.model
      form.api_key = ''
      hasApiKey.value = cfg.has_api_key
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  },
  { immediate: true }
)

function applyPreset(providerId: string): void {
  form.provider_id = providerId
  const p = presets[providerId]
  if (p && p.base_url) {
    form.base_url = p.base_url
    form.model = p.model
  }
}

async function handleSave(): Promise<void> {
  saving.value = true
  error.value = null
  savedNotice.value = false
  try {
    await api.saveAIConfig(
      {
        enabled: form.enabled,
        provider_id: form.provider_id,
        base_url: form.base_url,
        model: form.model,
      },
      form.api_key
    )
    if (form.api_key.trim()) {
      hasApiKey.value = true
      form.api_key = ''
    }
    savedNotice.value = true
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="ai-settings-modal-title"
    data-testid="ai-settings-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <form
      class="w-full max-w-lg rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="handleSave"
    >
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white rounded-t-xl">
        <div class="flex items-center gap-2.5">
          <Bot class="h-5 w-5 text-tejon-emerald" />
          <div>
            <h2 id="ai-settings-modal-title" class="text-base font-semibold">Proveedor IA Opcional (BYOK)</h2>
            <p class="text-xs text-slate-300">Compatible con OpenAI, Gemini, Azure u Ollama local</p>
          </div>
        </div>
        <button type="button" class="text-xs text-slate-300 hover:text-white" @click="emit('close')">
          Cerrar
        </button>
      </div>

      <div class="space-y-4 p-6 text-sm">
        <label class="flex cursor-pointer items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-3">
          <div>
            <span class="font-semibold text-slate-800">Habilitar inferencia directa desde TejonMap</span>
            <p class="text-xs text-slate-500">
              Si está desactivado, TejonMap funciona 100% offline usando prompts manuales.
            </p>
          </div>
          <input
            v-model="form.enabled"
            type="checkbox"
            data-testid="ai-enabled-checkbox"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
        </label>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Proveedor</label>
          <select
            :value="form.provider_id"
            data-testid="ai-provider-select"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            @change="applyPreset(($event.target as HTMLSelectElement).value)"
          >
            <option value="openai">OpenAI</option>
            <option value="gemini">Google Gemini (OpenAI-compatible)</option>
            <option value="ollama">Ollama Local</option>
            <option value="custom">Endpoint personalizado</option>
          </select>
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Base URL</label>
          <input
            v-model="form.base_url"
            data-testid="ai-base-url-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="https://api.openai.com/v1"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Modelo</label>
          <input
            v-model="form.model"
            data-testid="ai-model-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="gpt-4o-mini"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">
            API Key (almacenada en el llavero del SO)
          </label>
          <input
            v-model="form.api_key"
            type="password"
            data-testid="ai-apikey-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="hasApiKey ? 'Clave guardada (dejar vacío para mantener)' : 'sk-...'"
          />
          <p v-if="hasApiKey" class="mt-1 text-[11px] text-tejon-emerald">
            Ya existe una clave API almacenada de forma segura en el llavero local.
          </p>
        </div>

        <p v-if="error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ error }}</p>
        <p v-if="savedNotice" class="rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          Configuración de proveedor IA guardada correctamente.
        </p>
      </div>

      <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          Cerrar
        </button>
        <button
          type="submit"
          data-testid="ai-save-btn"
          :disabled="loading || saving"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        >
          {{ saving ? 'Guardando...' : 'Guardar configuración' }}
        </button>
      </div>
    </form>
  </div>
</template>
