<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FolderGit2, Pencil, Plus, Trash2 } from 'lucide-vue-next'
import ConfirmDialog from './ConfirmDialog.vue'
import { useI18n } from '../i18n'
import type { WorkspaceInfo } from '../types/api'

const props = defineProps<{
  workspaces: WorkspaceInfo[]
  activeWorkspaceId: string
  busy?: boolean
  scanning?: boolean
}>()

const emit = defineEmits<{
  (e: 'switch', workspaceId: string): void
  (e: 'rename', workspaceId: string, newName: string): void
  (e: 'delete', workspaceId: string): void
  (e: 'open-import'): void
}>()

const { t } = useI18n()

const editing = ref(false)
const editName = ref('')
const showDeleteConfirm = ref(false)

const currentWorkspace = computed(
  () => props.workspaces.find((w) => w.id === props.activeWorkspaceId) ?? props.workspaces[0] ?? null
)
const isNonDefault = computed(() => Boolean(currentWorkspace.value && !currentWorkspace.value.is_default))
const controlsDisabled = computed(() => Boolean(props.busy || props.scanning))

watch(
  () => props.activeWorkspaceId,
  () => {
    editing.value = false
    editName.value = ''
    showDeleteConfirm.value = false
  }
)

function startRename(): void {
  if (!currentWorkspace.value || currentWorkspace.value.is_default || controlsDisabled.value) return
  editName.value = currentWorkspace.value.name
  editing.value = true
}

function submitRename(): void {
  const next = editName.value.trim()
  if (!currentWorkspace.value || !next) return
  emit('rename', currentWorkspace.value.id, next)
  editing.value = false
}

function confirmDelete(): void {
  if (!currentWorkspace.value || currentWorkspace.value.is_default) return
  showDeleteConfirm.value = false
  emit('delete', currentWorkspace.value.id)
}
</script>

<template>
  <div
    data-testid="workspace-switcher"
    class="rounded-lg border border-white/10 bg-slate-900/50 p-2 text-xs text-slate-200"
  >
    <div class="mb-1 flex items-center justify-between gap-1.5">
      <label
        for="workspace-select"
        class="flex min-w-0 items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400"
      >
        <FolderGit2 class="h-3 w-3 shrink-0 text-tejon-emerald" />
        <span class="truncate">{{ t('workspace.sectionLabel') }}</span>
      </label>
      <div class="flex shrink-0 items-center gap-1">
        <span v-if="currentWorkspace" class="text-[10px] text-slate-400">
          {{ currentWorkspace.server_count }}s·{{ currentWorkspace.annotation_count }}n
        </span>
        <template v-if="isNonDefault && !editing">
          <button
            type="button"
            data-testid="workspace-rename-btn"
            :disabled="controlsDisabled"
            :title="t('workspace.renameBtn')"
            class="inline-flex h-5 w-5 items-center justify-center rounded text-slate-300 hover:bg-white/10 hover:text-white disabled:opacity-50"
            @click="startRename"
          >
            <Pencil class="h-3 w-3" />
          </button>
          <button
            type="button"
            data-testid="workspace-delete-btn"
            :disabled="controlsDisabled"
            :title="t('workspace.deleteBtn')"
            class="inline-flex h-5 w-5 items-center justify-center rounded text-rose-300 hover:bg-rose-500/20 hover:text-rose-200 disabled:opacity-50"
            @click="showDeleteConfirm = true"
          >
            <Trash2 class="h-3 w-3" />
          </button>
        </template>
        <button
          type="button"
          data-testid="workspace-import-shortcut"
          :title="t('workspace.importNewTitle')"
          class="inline-flex h-5 w-5 items-center justify-center rounded border border-white/15 bg-white/5 text-slate-300 transition hover:bg-white/15 hover:text-white"
          @click="emit('open-import')"
        >
          <Plus class="h-3 w-3" />
        </button>
      </div>
    </div>

    <select
      id="workspace-select"
      data-testid="workspace-select"
      :value="activeWorkspaceId"
      :disabled="controlsDisabled || workspaces.length <= 1"
      :title="scanning ? t('workspace.busyTooltip') : undefined"
      class="w-full rounded-md border border-white/15 bg-slate-900 px-2 py-1 text-xs font-medium text-white focus:border-tejon-emerald focus:outline-none disabled:cursor-not-allowed disabled:opacity-65"
      @change="emit('switch', ($event.target as HTMLSelectElement).value)"
    >
      <option
        v-for="ws in workspaces"
        :key="ws.id"
        :value="ws.id"
        class="bg-tejon-navy text-white"
      >
        {{ ws.is_default ? t('workspace.defaultName') : `${ws.name} (${t('workspace.importedBadge')})` }}
      </option>
    </select>

    <form v-if="editing" class="mt-1.5 space-y-1.5" @submit.prevent="submitRename">
      <input
        v-model="editName"
        data-testid="workspace-rename-input"
        type="text"
        maxlength="80"
        class="w-full rounded border border-white/20 bg-slate-950 px-2 py-1 text-xs text-white focus:border-tejon-emerald focus:outline-none"
      />
      <div class="flex justify-end gap-1.5">
        <button
          type="button"
          class="rounded border border-white/15 px-2 py-0.5 text-[10px] text-slate-300 hover:bg-white/10"
          @click="editing = false"
        >
          {{ t('workspace.cancelBtn') }}
        </button>
        <button
          type="submit"
          data-testid="workspace-rename-save-btn"
          :disabled="!editName.trim() || controlsDisabled"
          class="rounded bg-tejon-emerald-dark px-2 py-0.5 text-[10px] font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        >
          {{ t('workspace.saveNameBtn') }}
        </button>
      </div>
    </form>

    <ConfirmDialog
      :open="showDeleteConfirm"
      :title="t('workspace.deleteTitle')"
      :message="t('workspace.deleteBody', { name: currentWorkspace?.name || '' })"
      :confirm-label="t('workspace.deleteConfirmBtn')"
      :loading="busy"
      variant="danger"
      test-id="workspace-delete-confirm-modal"
      confirm-test-id="workspace-delete-confirm-btn"
      cancel-test-id="workspace-delete-cancel-btn"
      @confirm="confirmDelete"
      @cancel="showDeleteConfirm = false"
    />
  </div>
</template>
