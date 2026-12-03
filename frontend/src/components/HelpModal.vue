<script setup lang="ts">
import { computed, ref } from 'vue'
import { HelpCircle } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: true,
  onClose: () => emit('close'),
})

const guideSections = computed(() => [
  {
    id: 'preflight',
    title: t('help.sectionPreflightTitle'),
    body: t('help.sectionPreflightBody'),
    bullets: [
      t('help.sectionPreflightGreen'),
      t('help.sectionPreflightAmber'),
      t('help.sectionPreflightRed'),
    ],
    defaultOpen: true,
  },
  {
    id: 'ro-script',
    title: t('help.sectionRoScriptTitle'),
    body: t('help.sectionRoScriptBody'),
    bullets: [
      t('help.sectionRoScriptBullet1'),
      t('help.sectionRoScriptBullet2'),
    ],
    defaultOpen: false,
  },
  {
    id: 'shield',
    title: t('help.sectionShieldTitle'),
    body: t('help.sectionShieldBody'),
    bullets: [],
    defaultOpen: false,
  },
  {
    id: 'map',
    title: t('help.sectionMapTitle'),
    body: t('help.sectionMapBody'),
    bullets: [
      t('help.sectionMapBullet1'),
      t('help.sectionMapBullet2'),
      t('help.sectionMapBullet3'),
    ],
    defaultOpen: false,
  },
  {
    id: 'explorer',
    title: t('help.sectionExplorerTitle'),
    body: t('help.sectionExplorerBody'),
    bullets: [],
    defaultOpen: false,
  },
  {
    id: 'context',
    title: t('help.sectionContextTitle'),
    body: t('help.sectionContextBody'),
    bullets: [],
    defaultOpen: false,
  },
  {
    id: 'logbook',
    title: t('help.sectionLogbookTitle'),
    body: t('help.sectionLogbookBody'),
    bullets: [],
    defaultOpen: false,
  },
  {
    id: 'queries',
    title: t('help.sectionQueriesTitle'),
    body: t('help.sectionQueriesBody'),
    bullets: [],
    defaultOpen: false,
  },
])
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="help-modal-title"
    data-testid="help-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
    @click.self="emit('close')"
  >
    <div class="flex max-h-[88vh] w-full max-w-2xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between gap-3 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-3">
          <HelpCircle class="h-6 w-6 text-tejon-emerald" />
          <div>
            <h2 id="help-modal-title" class="text-base font-bold">
              {{ t('help.title') }}
            </h2>
            <p class="text-xs text-slate-300">{{ t('help.subtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-md px-2.5 py-1 text-xs font-semibold text-slate-200 hover:bg-white/10"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="flex-1 space-y-3 overflow-y-auto px-6 py-5 text-xs text-slate-700">
        <details
          v-for="sec in guideSections"
          :key="sec.id"
          :open="sec.defaultOpen"
          class="rounded-xl border border-slate-200 bg-slate-50/60 p-3.5"
        >
          <summary class="cursor-pointer list-none font-bold text-tejon-navy">
            <span class="flex items-center justify-between gap-2">
              <span>{{ sec.title }}</span>
              <span class="text-[11px] font-medium text-tejon-emerald-dark">▾</span>
            </span>
          </summary>
          <div class="mt-2.5 space-y-2 border-t border-slate-200/80 pt-2.5 leading-relaxed text-slate-600">
            <p>{{ sec.body }}</p>
            <ul v-if="sec.bullets.length > 0" class="list-disc space-y-1 pl-4 text-slate-700">
              <li v-for="(bullet, idx) in sec.bullets" :key="`${sec.id}-b-${idx}`">
                {{ bullet }}
              </li>
            </ul>
          </div>
        </details>
      </div>

      <div class="flex justify-end border-t border-slate-200 bg-slate-50 px-6 py-3">
        <button
          type="button"
          data-testid="help-close-btn"
          class="rounded-lg bg-tejon-navy px-4 py-1.5 text-xs font-semibold text-white hover:bg-slate-800"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>
    </div>
  </div>
</template>
