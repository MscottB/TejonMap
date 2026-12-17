<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { FileText } from 'lucide-vue-next'
import { useI18n } from '../i18n'

export interface ContextMenuAction {
  id: string
  label: string
  sublabel?: string
  appSuffix?: string
  badgeLabel?: string
  badgeClass?: string
  markerDotClass?: string
  markerTitle?: string
  hasNote?: boolean
  noteTitle?: string
  searchText?: string
  title?: string
  tone?: 'default' | 'primary' | 'danger'
  disabled?: boolean
  onSelect: () => void
}

export interface ContextMenuSection {
  title?: string
  scrollable?: boolean
  items: ContextMenuAction[]
}

const props = defineProps<{
  open: boolean
  x: number
  y: number
  title: string
  subtitle?: string
  sections: ContextMenuSection[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()
const menuRef = ref<HTMLElement | null>(null)
const menuSize = ref<{ width: number; height: number }>({ width: 320, height: 300 })
const sectionQuery = ref('')
let triggerElement: HTMLElement | null = null

function normalizeText(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
}

function sectionHasSearch(section: ContextMenuSection): boolean {
  return Boolean(section.scrollable && section.items.length > 8)
}

function visibleItemsForSection(section: ContextMenuSection): ContextMenuAction[] {
  if (!sectionHasSearch(section)) return section.items
  const q = normalizeText(sectionQuery.value.trim())
  if (!q) return section.items
  return section.items.filter((item) => normalizeText(item.searchText || item.label).includes(q))
}

const clampedPosition = computed(() => {
  const margin = 8
  const vw = typeof window !== 'undefined' && window.innerWidth > 0 ? window.innerWidth : 1280
  const vh = typeof window !== 'undefined' && window.innerHeight > 0 ? window.innerHeight : 800
  const maxX = Math.max(margin, vw - menuSize.value.width - margin)
  const maxY = Math.max(margin, vh - menuSize.value.height - margin)
  return {
    left: `${Math.min(Math.max(margin, props.x), maxX)}px`,
    top: `${Math.min(Math.max(margin, props.y), maxY)}px`,
  }
})

function enabledButtons(): HTMLButtonElement[] {
  if (!menuRef.value) return []
  return Array.from(menuRef.value.querySelectorAll<HTMLButtonElement>('button[role="menuitem"]:not(:disabled)'))
}

function measureAndFocusFirst(): void {
  if (!menuRef.value) return
  const rect = menuRef.value.getBoundingClientRect()
  if (rect.width > 0 && rect.height > 0) {
    menuSize.value = { width: rect.width, height: rect.height }
  }
  const items = enabledButtons()
  items[0]?.focus()
}

function restoreTriggerFocus(): void {
  const target = triggerElement
  triggerElement = null
  if (!target || !target.isConnected || typeof target.focus !== 'function') return
  const active = document.activeElement as HTMLElement | null
  if (!active || active === document.body || menuRef.value?.contains(active)) {
    target.focus()
  }
}

watch(
  () => [props.open, props.x, props.y] as const,
  ([isOpen], prev) => {
    const wasOpen = prev?.[0] ?? false
    if (isOpen && !wasOpen && typeof document !== 'undefined') {
      const active = document.activeElement as HTMLElement | null
      triggerElement = active && active !== document.body ? active : null
    }
    if (isOpen) {
      sectionQuery.value = ''
      void nextTick(() => {
        measureAndFocusFirst()
      })
    } else if (wasOpen) {
      sectionQuery.value = ''
      void nextTick(() => {
        restoreTriggerFocus()
      })
    }
  }
)

function handleKeydown(event: KeyboardEvent): void {
  if (!props.open) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    emit('close')
    return
  }

  const targetTag = (event.target as HTMLElement | null)?.tagName
  if (targetTag === 'INPUT') {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      enabledButtons()[0]?.focus()
    }
    return
  }

  const items = enabledButtons()
  if (items.length === 0) return
  const currentIdx = items.indexOf(document.activeElement as HTMLButtonElement)

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    const nextIdx = currentIdx >= 0 ? (currentIdx + 1) % items.length : 0
    items[nextIdx]?.focus()
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    const prevIdx = currentIdx >= 0 ? (currentIdx - 1 + items.length) % items.length : items.length - 1
    items[prevIdx]?.focus()
  } else if (event.key === 'Home') {
    event.preventDefault()
    items[0]?.focus()
  } else if (event.key === 'End') {
    event.preventDefault()
    items[items.length - 1]?.focus()
  }
}

function handleOutsidePointer(event: Event): void {
  if (!props.open || !menuRef.value) return
  const target = event.target as globalThis.Node | null
  if (target && menuRef.value.contains(target)) return
  emit('close')
}

function handleViewportChange(): void {
  if (props.open) emit('close')
}

onMounted(() => {
  window.addEventListener('pointerdown', handleOutsidePointer, true)
  window.addEventListener('resize', handleViewportChange)
  window.addEventListener('blur', handleViewportChange)
})

onUnmounted(() => {
  window.removeEventListener('pointerdown', handleOutsidePointer, true)
  window.removeEventListener('resize', handleViewportChange)
  window.removeEventListener('blur', handleViewportChange)
})

function triggerAction(item: ContextMenuAction): void {
  if (item.disabled) return
  emit('close')
  item.onSelect()
}
</script>

<template>
  <div
    v-if="open"
    ref="menuRef"
    role="menu"
    data-testid="map-context-menu"
    :aria-label="t('mapMenu.ariaLabel')"
    :style="clampedPosition"
    class="fixed isolate z-[100] max-h-[calc(100vh-2rem)] w-80 overflow-y-auto rounded-xl border border-slate-200 bg-white py-1.5 text-xs shadow-xl ring-1 ring-slate-900/5 focus:outline-none"
    @keydown="handleKeydown"
    @contextmenu.prevent
  >
    <div class="border-b border-slate-100 bg-white px-3 py-1.5">
      <p class="truncate font-bold text-tejon-navy" :title="title">{{ title }}</p>
      <p v-if="subtitle" class="truncate text-[10px] font-medium uppercase tracking-wide text-slate-400">
        {{ subtitle }}
      </p>
    </div>

    <template v-for="(section, sIdx) in sections" :key="`sec-${sIdx}`">
      <div
        v-if="section.items.length > 0"
        :class="sIdx > 0 ? 'mt-1 border-t border-slate-100 pt-1' : 'pt-1'"
      >
        <div v-if="section.title" class="flex items-center justify-between gap-2 px-3 py-1">
          <p class="text-[10px] font-semibold uppercase tracking-wide text-slate-400">
            {{ section.title }}
          </p>
          <span v-if="sectionHasSearch(section)" class="text-[10px] font-medium text-slate-400">
            {{ visibleItemsForSection(section).length }}/{{ section.items.length }}
          </span>
        </div>
        <div v-if="sectionHasSearch(section)" class="px-2.5 pb-1.5">
          <input
            v-model="sectionQuery"
            type="search"
            data-testid="ctx-menu-search"
            :placeholder="t('mapMenu.filterPlaceholder')"
            class="w-full rounded-md border border-slate-300 bg-slate-50 px-2 py-1 text-[11px] text-slate-800 placeholder:text-slate-400 focus:border-tejon-emerald focus:bg-white focus:outline-none"
            @pointerdown.stop
          />
        </div>
        <div :class="section.scrollable ? 'max-h-60 overflow-y-auto' : ''">
          <p
            v-if="sectionHasSearch(section) && visibleItemsForSection(section).length === 0"
            class="px-3 py-2 text-[11px] text-slate-400"
          >
            {{ t('mapMenu.filterEmpty') }}
          </p>
          <button
            v-for="item in visibleItemsForSection(section)"
            :key="item.id"
            type="button"
            role="menuitem"
            tabindex="-1"
            :data-testid="`ctx-action-${item.id}`"
            :title="item.title || item.label"
            :disabled="item.disabled"
            class="flex w-full items-center justify-between gap-2 px-3 py-1.5 text-left transition focus:bg-slate-100 focus:outline-none disabled:cursor-not-allowed disabled:opacity-45"
            :class="
              item.tone === 'danger'
                ? 'text-red-700 hover:bg-red-50 focus:bg-red-50'
                : item.tone === 'primary'
                  ? 'font-semibold text-tejon-emerald-dark hover:bg-emerald-50 focus:bg-emerald-50'
                  : 'text-slate-700 hover:bg-slate-100'
            "
            @click="triggerAction(item)"
          >
            <span class="min-w-0 flex-1 truncate">
              <span>{{ item.label }}</span>
              <span
                v-if="item.appSuffix"
                :data-testid="`ctx-app-${item.id}`"
                class="ml-1 font-normal text-slate-500"
              >({{ item.appSuffix }})</span>
            </span>
            <span class="flex shrink-0 items-center gap-1">
              <span
                v-if="item.badgeLabel"
                :data-testid="`ctx-status-${item.id}`"
                class="rounded border px-1 py-0 text-[9px] font-semibold leading-4"
                :class="item.badgeClass"
              >{{ item.badgeLabel }}</span>
              <span
                v-if="item.markerDotClass"
                :data-testid="`ctx-marker-${item.id}`"
                class="inline-block h-2 w-2 rounded-full"
                :class="item.markerDotClass"
                :title="item.markerTitle"
              />
              <FileText
                v-if="item.hasNote"
                :data-testid="`ctx-note-${item.id}`"
                class="h-3 w-3 text-tejon-emerald-dark"
                :aria-label="item.noteTitle"
                :title="item.noteTitle"
              />
              <span v-if="item.sublabel" class="text-[10px] font-normal text-slate-400">{{ item.sublabel }}</span>
            </span>
          </button>
        </div>
      </div>
    </template>
  </div>
</template>
