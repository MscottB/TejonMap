<script setup lang="ts">
import {
  Copy,
  Download,
  Eye,
  Files,
  MoreVertical,
  Pencil,
  Play,
  Sparkles,
  Trash2,
} from 'lucide-vue-next'
import { nextTick, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import type { SavedQueryRecord } from '../types/api'

const props = defineProps<{
  query: SavedQueryRecord
  isOpen: boolean
  adHocDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-menu', id: string): void
  (e: 'run', rec: SavedQueryRecord): void
  (e: 'inspect', rec: SavedQueryRecord): void
  (e: 'edit', rec: SavedQueryRecord): void
  (e: 'duplicate', rec: SavedQueryRecord): void
  (e: 'add-basket', rec: SavedQueryRecord): void
  (e: 'copy-sql', rec: SavedQueryRecord): void
  (e: 'export-one', rec: SavedQueryRecord): void
  (e: 'request-delete', rec: SavedQueryRecord): void
}>()

const { t } = useI18n()
const triggerRef = ref<HTMLButtonElement | null>(null)
const popupRef = ref<HTMLElement | null>(null)
const popupPos = ref({ top: 0, left: 0 })

const VIEWPORT_MARGIN = 8
const TRIGGER_GAP = 4

function menuItems(): HTMLElement[] {
  return Array.from(popupRef.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])
}

// The popup is position:fixed so the table's horizontal scroll box cannot clip it: place it against the
// trigger, flip it above when it does not fit below (last rows) and keep it inside a narrow window.
function placePopup(): void {
  const trigger = triggerRef.value
  const popup = popupRef.value
  if (!trigger || !popup) return
  const rect = trigger.getBoundingClientRect()
  const below = rect.bottom + TRIGGER_GAP
  const above = rect.top - TRIGGER_GAP - popup.offsetHeight
  const fitsBelow = below + popup.offsetHeight <= window.innerHeight - VIEWPORT_MARGIN
  const maxLeft = window.innerWidth - VIEWPORT_MARGIN - popup.offsetWidth
  popupPos.value = {
    top: fitsBelow || above < VIEWPORT_MARGIN ? below : above,
    left: Math.max(VIEWPORT_MARGIN, Math.min(rect.right - popup.offsetWidth, maxLeft)),
  }
}

watch(
  () => props.isOpen,
  async (open) => {
    if (open) {
      await nextTick()
      placePopup()
      menuItems()[0]?.focus({ preventScroll: true })
    } else if (popupRef.value?.contains(document.activeElement)) {
      // Closed from the keyboard (Escape): the popup is about to unmount, hand focus back.
      triggerRef.value?.focus()
    }
  }
)

function onMenuKeydown(event: KeyboardEvent): void {
  const items = menuItems()
  const current = items.indexOf(document.activeElement as HTMLElement)
  let next: number
  if (event.key === 'ArrowDown') next = (current + 1) % items.length
  else if (event.key === 'ArrowUp') next = (current - 1 + items.length) % items.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = items.length - 1
  else {
    // Tab leaves the menu: close it and let focus continue from the trigger.
    if (event.key === 'Tab') emit('toggle-menu', props.query.id)
    return
  }
  event.preventDefault()
  items[next]?.focus()
}
</script>

<template>
  <div class="relative inline-flex items-center justify-end gap-1">
    <button
      type="button"
      :data-testid="`query-run-btn-${query.id}`"
      :disabled="Boolean(adHocDisabled)"
      :title="adHocDisabled ? t('queries.adHocPolicyBanner') : t('queries.runBtn')"
      class="inline-flex items-center gap-1 rounded-md bg-tejon-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
      @click="emit('run', query)"
    >
      <Play class="h-3 w-3" />
      <span>{{ t('queries.runBtn') }}</span>
    </button>

    <button
      type="button"
      :data-testid="`query-edit-btn-${query.id}`"
      :title="t('queries.editBtn')"
      :aria-label="t('queries.editBtn')"
      class="inline-flex items-center rounded-md border border-slate-300 bg-white p-1.5 text-slate-700 hover:bg-slate-50"
      @click="emit('edit', query)"
    >
      <Pencil class="h-3.5 w-3.5" />
    </button>

    <button
      ref="triggerRef"
      type="button"
      data-query-menu-trigger="true"
      :data-testid="`query-menu-btn-${query.id}`"
      :aria-label="t('queries.moreActionsAria')"
      aria-haspopup="menu"
      :aria-expanded="isOpen"
      class="inline-flex items-center rounded-md border border-slate-300 bg-white p-1.5 text-slate-700 hover:bg-slate-50"
      @click.stop="emit('toggle-menu', query.id)"
      @keydown.down.prevent="!isOpen && emit('toggle-menu', query.id)"
    >
      <MoreVertical class="h-3.5 w-3.5" />
    </button>

    <!-- click.capture: focus goes back to the trigger before the action runs, so a modal it opens returns focus there on close. -->
    <div
      v-if="isOpen"
      ref="popupRef"
      role="menu"
      :aria-label="t('queries.moreActionsAria')"
      data-query-menu-popup="true"
      :data-testid="`query-menu-popup-${query.id}`"
      class="fixed z-40 max-h-[calc(100vh-1rem)] min-w-[13rem] max-w-[calc(100vw-1rem)] overflow-y-auto whitespace-nowrap rounded-lg border border-slate-200 bg-white py-1 text-left text-xs shadow-lg"
      :style="{ top: `${popupPos.top}px`, left: `${popupPos.left}px` }"
      @click.stop
      @click.capture="triggerRef?.focus()"
      @keydown="onMenuKeydown"
    >
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-menu-view-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100 focus:bg-slate-100 focus:outline-none"
        @click="emit('inspect', query)"
      >
        <Eye class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        {{ t('queries.viewSqlBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-menu-copy-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100 focus:bg-slate-100 focus:outline-none"
        @click="emit('copy-sql', query)"
      >
        <Copy class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        {{ t('queries.copySqlBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-menu-dup-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100 focus:bg-slate-100 focus:outline-none"
        @click="emit('duplicate', query)"
      >
        <Files class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        {{ t('queries.duplicateBtn') }}
      </button>
      <div role="separator" class="my-1 border-t border-slate-100" />
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-add-basket-btn-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-tejon-emerald-dark hover:bg-emerald-50 focus:bg-emerald-50 focus:outline-none"
        @click="emit('add-basket', query)"
      >
        <Sparkles class="h-3.5 w-3.5 shrink-0" />
        {{ t('queries.addBasketBtn') }}
      </button>
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-menu-export-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 text-slate-700 hover:bg-slate-100 focus:bg-slate-100 focus:outline-none"
        @click="emit('export-one', query)"
      >
        <Download class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        {{ t('queries.exportOneBtn') }}
      </button>
      <div role="separator" class="my-1 border-t border-slate-100" />
      <button
        type="button"
        role="menuitem"
        tabindex="-1"
        :data-testid="`query-delete-btn-${query.id}`"
        class="flex w-full items-center gap-2 px-3 py-1.5 font-medium text-red-700 hover:bg-red-50 focus:bg-red-50 focus:outline-none"
        @click="emit('request-delete', query)"
      >
        <Trash2 class="h-3.5 w-3.5 shrink-0" />
        {{ t('queries.deleteBtn') }}
      </button>
    </div>
  </div>
</template>
