<script setup lang="ts">
import { ref, watch } from 'vue'
import { Lock } from 'lucide-vue-next'
import {
  api,
  type PrincipalAccessView,
  type TargetAccessView,
} from '../types/api'

const props = defineProps<{
  defaultServerId?: string
  defaultDbName?: string
  defaultObjectName?: string
}>()

const lensMode = ref<'principal' | 'target'>('principal')
const principalInput = ref('')
const targetServerId = ref('')
const targetDbName = ref('')
const targetObjectName = ref('')
const principalAccess = ref<PrincipalAccessView | null>(null)
const targetAccess = ref<TargetAccessView | null>(null)
const lensLoading = ref(false)
const lensError = ref<string | null>(null)

watch(
  () => [props.defaultServerId, props.defaultDbName, props.defaultObjectName] as const,
  ([srvId, dbName, objName]) => {
    if (srvId !== undefined) targetServerId.value = srvId
    if (dbName !== undefined) targetDbName.value = dbName
    if (objName !== undefined) targetObjectName.value = objName
  },
  { immediate: true }
)

async function runPrincipalQuery(): Promise<void> {
  if (!principalInput.value.trim()) return
  lensLoading.value = true
  lensError.value = null
  try {
    principalAccess.value = await api.queryPrincipalAccess(principalInput.value.trim())
  } catch (err) {
    lensError.value = err instanceof Error ? err.message : String(err)
  } finally {
    lensLoading.value = false
  }
}

async function runTargetQuery(): Promise<void> {
  lensLoading.value = true
  lensError.value = null
  try {
    targetAccess.value = await api.queryTargetAccess(
      targetServerId.value.trim(),
      targetDbName.value.trim(),
      targetObjectName.value.trim()
    )
  } catch (err) {
    lensError.value = err instanceof Error ? err.message : String(err)
  } finally {
    lensLoading.value = false
  }
}
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex items-center gap-2 border-b border-slate-200 pb-2">
      <Lock class="h-4 w-4 text-tejon-emerald" />
      <h3 class="text-sm font-bold text-tejon-navy">Lente Dual de Permisos</h3>
    </div>

    <div class="mt-3 flex gap-1.5">
      <button
        type="button"
        data-testid="lens-tab-principal"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold"
        :class="lensMode === 'principal' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700'"
        @click="lensMode = 'principal'"
      >
        ¿A qué accede X?
      </button>
      <button
        type="button"
        data-testid="lens-tab-target"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold"
        :class="lensMode === 'target' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700'"
        @click="lensMode = 'target'"
      >
        ¿Quién accede a Y?
      </button>
    </div>

    <div v-if="lensMode === 'principal'" class="mt-3 space-y-2 text-xs">
      <div class="flex gap-2">
        <input
          v-model="principalInput"
          data-testid="principal-id-input"
          placeholder="ID de usuario/login/rol..."
          class="flex-1 rounded border border-slate-300 px-2.5 py-1.5 text-xs"
        />
        <button
          type="button"
          data-testid="query-principal-access-btn"
          :disabled="lensLoading"
          class="rounded bg-tejon-emerald px-3 py-1.5 font-semibold text-white hover:bg-emerald-600"
          @click="runPrincipalQuery"
        >
          Consultar
        </button>
      </div>
      <div v-if="principalAccess" class="space-y-1.5 rounded bg-slate-50 p-2.5">
        <p class="font-bold text-tejon-navy">
          {{ principalAccess.principal.name }} ({{ principalAccess.principal.principal_type }})
        </p>
        <p v-if="principalAccess.inherited_roles.length" class="text-[11px] text-slate-600">
          Roles heredados: {{ principalAccess.inherited_roles.map((r) => r.name).join(', ') }}
        </p>
        <ul class="space-y-1">
          <li v-for="perm in principalAccess.permissions" :key="perm.id" class="font-mono text-[11px]">
            {{ perm.state }} {{ perm.permission_name }} → {{ perm.object_name || perm.scope_type }}
          </li>
        </ul>
      </div>
    </div>

    <div v-else class="mt-3 space-y-2 text-xs">
      <input
        v-model="targetServerId"
        placeholder="Server ID"
        class="w-full rounded border border-slate-300 px-2.5 py-1 text-xs"
      />
      <input
        v-model="targetDbName"
        placeholder="Nombre BD"
        class="w-full rounded border border-slate-300 px-2.5 py-1 text-xs"
      />
      <input
        v-model="targetObjectName"
        placeholder="Objeto (ej. dbo.Orders)"
        class="w-full rounded border border-slate-300 px-2.5 py-1 text-xs"
      />
      <button
        type="button"
        data-testid="query-target-access-btn"
        :disabled="lensLoading"
        class="w-full rounded bg-tejon-emerald px-3 py-1.5 font-semibold text-white hover:bg-emerald-600"
        @click="runTargetQuery"
      >
        Consultar quién accede
      </button>
      <div v-if="targetAccess" class="space-y-1 rounded bg-slate-50 p-2.5">
        <p v-if="targetAccess.entries.length === 0" class="text-slate-500">Sin permisos registrados.</p>
        <div
          v-for="(entry, idx) in targetAccess.entries"
          :key="idx"
          class="flex items-center justify-between border-b border-slate-200 py-1 last:border-0"
        >
          <span class="font-semibold text-tejon-navy">{{ entry.principal.name }}</span>
          <span class="text-[11px] text-slate-600">
            {{ entry.permission.state }} {{ entry.permission.permission_name }}
            <em v-if="entry.via_role" class="text-indigo-700"> (vía {{ entry.via_role }})</em>
          </span>
        </div>
      </div>
    </div>

    <p v-if="lensError" class="mt-2 text-xs text-red-700">{{ lensError }}</p>
  </div>
</template>
