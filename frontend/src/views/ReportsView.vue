<script setup lang="ts">
import { onActivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { FileBarChart2, PanelLeftClose, PanelLeftOpen, RefreshCw } from 'lucide-vue-next'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ReportConfigPanel from '../components/ReportConfigPanel.vue'
import ReportPreviewPanel from '../components/ReportPreviewPanel.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { api } from '../types/api'
import type {
  ReportCatalogMeta,
  ReportCleanupCriteria,
  ReportCSVTarget,
  ReportFormat,
  ReportPresetRecord,
  ReportPreview,
  ReportRequest,
  ReportTemplate,
} from '../types/models'
import {
  ALL_EXECUTIVE_KPIS,
  ALL_TOP_TABLE_COLUMNS,
  getActiveSectionKeys,
  REPORT_SECTION_KEYS,
  sectionToCSVTarget,
  type ReportSectionKey,
} from '../utils/reportOptions'

function defaultCleanupCriteria(): ReportCleanupCriteria {
  return {
    include_low_status: true,
    include_idle: true,
    idle_days: 30,
    include_unmapped: false,
    include_not_visible: true,
    include_high_space: true,
    min_reclaim_mb: 50,
  }
}

const { locale, t } = useI18n()
const appStore = useAppStore()
const serversStore = useServersStore()

function buildTemplateRequest(tpl: ReportTemplate, base?: ReportRequest): ReportRequest {
  const scope = base?.scope ?? {
    mode: 'all',
    server_ids: [],
    database_ids: [],
    application_id: '',
    bookmark_group: '',
    operational_statuses: [],
    only_unmapped: false,
    only_favorites: false,
    include_system_dbs: false,
    include_not_visible: false,
    min_inactive_days: 0,
  }
  const branding = {
    include_logo: base?.branding.include_logo ?? true,
    title: base?.branding.title ?? '',
    subtitle: base?.branding.subtitle ?? '',
    locale: locale.value,
    format: base?.branding.format ?? 'html',
    csv_target: tpl === 'cleanup' ? 'cleanup' : tpl === 'migration' ? 'top_tables' : 'inventory',
    redact_hosts: base?.branding.redact_hosts ?? false,
  }
  if (tpl === 'migration') {
    return {
      template: 'migration',
      scope: { ...scope },
      sections: {
        executive_kpis: true,
        kpi_items: [...ALL_EXECUTIVE_KPIS],
        database_inventory: true,
        inventory_columns: ['server', 'engine', 'database', 'operational_status', 'applications', 'size_total', 'size_breakdown', 'objects_count', 'routines_count', 'activity', 'last_use'],
        top_tables: true,
        top_tables_columns: [...ALL_TOP_TABLE_COLUMNS],
        top_tables_limit: 25,
        min_table_size_mb: 0,
        migration_blockers: true,
        cross_dependencies: true,
        access_accounts: true,
        access_risks: true,
        failing_jobs: false,
        cleanup_candidates: false,
        cleanup_criteria: defaultCleanupCriteria(),
      },
      branding,
    }
  }
  if (tpl === 'cleanup') {
    return {
      template: 'cleanup',
      scope: { ...scope },
      sections: {
        executive_kpis: true,
        kpi_items: [...ALL_EXECUTIVE_KPIS],
        database_inventory: true,
        inventory_columns: ['server', 'database', 'operational_status', 'applications', 'size_total', 'size_breakdown', 'activity', 'last_use', 'days_inactive', 'sessions', 'last_scanned'],
        top_tables: true,
        top_tables_columns: [...ALL_TOP_TABLE_COLUMNS],
        top_tables_limit: 25,
        min_table_size_mb: 0,
        migration_blockers: false,
        cross_dependencies: false,
        access_accounts: false,
        access_risks: false,
        failing_jobs: false,
        cleanup_candidates: true,
        cleanup_criteria: defaultCleanupCriteria(),
      },
      branding,
    }
  }
  return {
    template: 'inventory',
    scope: { ...scope },
    sections: {
      executive_kpis: true,
      kpi_items: [...ALL_EXECUTIVE_KPIS],
      database_inventory: true,
      inventory_columns: ['server', 'engine', 'database', 'operational_status', 'applications', 'owner', 'description', 'size_total', 'size_breakdown', 'objects_count', 'routines_count', 'activity', 'last_use', 'sessions'],
      top_tables: false,
      top_tables_columns: [...ALL_TOP_TABLE_COLUMNS],
      top_tables_limit: 25,
      min_table_size_mb: 0,
      migration_blockers: false,
      cross_dependencies: false,
      access_accounts: false,
      access_risks: false,
      failing_jobs: false,
      cleanup_candidates: false,
      cleanup_criteria: defaultCleanupCriteria(),
    },
    branding,
  }
}

const request = ref<ReportRequest>(buildTemplateRequest('inventory'))
const meta = ref<ReportCatalogMeta | null>(null)
const presets = ref<ReportPresetRecord[]>([])
const savingPreset = ref(false)
const deletePresetTarget = ref<ReportPresetRecord | null>(null)
const deletingPreset = ref(false)
const deletePresetError = ref<string | null>(null)
const preview = ref<ReportPreview | null>(null)
const htmlDoc = ref('')
const loadingMeta = ref(false)
const loadingPreview = ref(false)
const loadingDoc = ref(false)
const exporting = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)
const docTabOpen = ref(false)
const showConfigPanel = ref(true)
const exportSectionKeys = ref<ReportSectionKey[] | null>(null)

let previewSeq = 0
let docSeq = 0
let debounceTimer: ReturnType<typeof setTimeout> | null = null
let lastMetaKey = ''
let lastPreviewKey = ''

function currentMetaKey(): string {
  return `${appStore.activeWorkspaceId}|${serversStore.catalogVersion}|${appStore.applicationsVersion}`
}

function previewAffectingKey(): string {
  const { branding, ...rest } = request.value
  const { csv_target: _csvTarget, format: _format, ...brandingRest } = branding
  void _csvTarget
  void _format
  return JSON.stringify({
    ...rest,
    branding: {
      ...brandingRest,
      locale: locale.value,
      redact_hosts: meta.value?.enforce_host_redaction ? true : branding.redact_hosts,
    },
  })
}

function normalizedPayload(formatOverride?: ReportFormat): ReportRequest {
  return {
    ...request.value,
    branding: {
      ...request.value.branding,
      locale: locale.value,
      format: formatOverride ?? request.value.branding.format,
      redact_hosts: meta.value?.enforce_host_redaction ? true : request.value.branding.redact_hosts,
    },
  }
}

function applyExportSectionFilter(payload: ReportRequest, overrideKeys?: ReportSectionKey[]): ReportRequest {
  const effective = overrideKeys ?? exportSectionKeys.value
  if (!effective) return payload
  const allowed = new Set<ReportSectionKey>(effective)
  const nextSections = { ...payload.sections }
  for (const key of REPORT_SECTION_KEYS) {
    nextSections[key] = Boolean(payload.sections[key] && allowed.has(key))
  }
  if (overrideKeys) {
    for (const key of overrideKeys) {
      nextSections[key] = true
    }
  }
  return { ...payload, sections: nextSections }
}

async function loadMeta(): Promise<void> {
  if (!api.getReportCatalogMeta) return
  loadingMeta.value = true
  error.value = null
  try {
    const res = await api.getReportCatalogMeta()
    meta.value = res
    lastMetaKey = currentMetaKey()
    if (res.enforce_host_redaction) {
      request.value = {
        ...request.value,
        branding: { ...request.value.branding, redact_hosts: true },
      }
    }
    if (api.listReportPresets) {
      try {
        presets.value = (await api.listReportPresets()) ?? []
      } catch {
        presets.value = []
      }
    }
    await runPreview()
  } catch (err) {
    error.value = t('reports.errorLoadMeta', { error: err instanceof Error ? err.message : String(err) })
  } finally {
    loadingMeta.value = false
  }
}

async function runPreview(): Promise<void> {
  if (!api.previewCustomReport) return
  lastPreviewKey = previewAffectingKey()
  const seq = ++previewSeq
  loadingPreview.value = true
  error.value = null
  try {
    const res = await api.previewCustomReport(normalizedPayload())
    if (seq !== previewSeq) return
    preview.value = res
  } catch (err) {
    if (seq !== previewSeq) return
    error.value = t('reports.errorPreview', { error: err instanceof Error ? err.message : String(err) })
  } finally {
    if (seq === previewSeq) loadingPreview.value = false
  }
}

async function loadHtmlDocument(): Promise<void> {
  docTabOpen.value = true
  if (!api.generateCustomReport) return
  const seq = ++docSeq
  loadingDoc.value = true
  error.value = null
  try {
    const res = await api.generateCustomReport(applyExportSectionFilter(normalizedPayload('html')))
    if (seq !== docSeq) return
    htmlDoc.value = res.content
  } catch (err) {
    if (seq !== docSeq) return
    error.value = t('reports.errorExport', { error: err instanceof Error ? err.message : String(err) })
  } finally {
    if (seq === docSeq) loadingDoc.value = false
  }
}

function scheduleRefresh(): void {
  const nextKey = previewAffectingKey()
  if (nextKey === lastPreviewKey) return
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    void runPreview()
    if (docTabOpen.value) void loadHtmlDocument()
  }, 180)
}

function selectTemplate(tpl: ReportTemplate): void {
  request.value = buildTemplateRequest(tpl, request.value)
}

async function handleSavePreset(payload: { name: string; description: string }): Promise<void> {
  if (!api.saveReportPreset) return
  savingPreset.value = true
  error.value = null
  notice.value = null
  try {
    const saved = await api.saveReportPreset({
      name: payload.name,
      description: payload.description,
      config: normalizedPayload(),
    })
    const idx = presets.value.findIndex((p) => p.id === saved.id)
    if (idx >= 0) {
      presets.value = presets.value.map((p, i) => (i === idx ? saved : p))
    } else {
      presets.value = [...presets.value, saved].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()))
    }
    notice.value = t('reports.presetSavedNotice', { name: saved.name })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingPreset.value = false
  }
}

function handleApplyPreset(preset: ReportPresetRecord): void {
  try {
    const parsed = JSON.parse(preset.config_json) as Partial<ReportRequest>
    const base = buildTemplateRequest((parsed.template as ReportTemplate) || 'custom')
    request.value = {
      template: parsed.template || 'custom',
      scope: { ...base.scope, ...(parsed.scope ?? {}) },
      sections: {
        ...base.sections,
        ...(parsed.sections ?? {}),
        kpi_items: parsed.sections?.kpi_items?.length ? parsed.sections.kpi_items : [...ALL_EXECUTIVE_KPIS],
        top_tables_columns: parsed.sections?.top_tables_columns?.length ? parsed.sections.top_tables_columns : [...ALL_TOP_TABLE_COLUMNS],
        cleanup_criteria: { ...defaultCleanupCriteria(), ...(parsed.sections?.cleanup_criteria ?? {}) },
      },
      branding: {
        ...base.branding,
        ...(parsed.branding ?? {}),
        redact_hosts: meta.value?.enforce_host_redaction ? true : Boolean(parsed.branding?.redact_hosts),
      },
    }
    notice.value = t('reports.presetLoadedNotice', { name: preset.name })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

function requestDeletePreset(preset: ReportPresetRecord): void {
  deletePresetError.value = null
  deletePresetTarget.value = preset
}

async function confirmDeletePreset(): Promise<void> {
  const target = deletePresetTarget.value
  if (!target || !api.deleteReportPreset) return
  deletingPreset.value = true
  deletePresetError.value = null
  try {
    await api.deleteReportPreset(target.id)
    presets.value = presets.value.filter((p) => p.id !== target.id)
    deletePresetTarget.value = null
    notice.value = t('reports.presetDeletedNotice')
  } catch (err) {
    deletePresetError.value = err instanceof Error ? err.message : String(err)
  } finally {
    deletingPreset.value = false
  }
}

function updateCSVTarget(target: ReportCSVTarget): void {
  request.value = {
    ...request.value,
    branding: { ...request.value.branding, csv_target: target },
  }
}

async function exportFormat(format: ReportFormat): Promise<void> {
  if (!api.generateCustomReport) return
  exporting.value = true
  error.value = null
  notice.value = null
  try {
    let payload: ReportRequest
    if (format === 'csv') {
      // G15: never strip the active csv_target section when exporting CSV.
      payload = normalizedPayload('csv')
      const target = payload.branding.csv_target
      const secKey = (
        target === 'top_tables' ? 'top_tables'
          : target === 'cleanup' ? 'cleanup_candidates'
            : target === 'blockers' ? 'migration_blockers'
              : target === 'dependencies' ? 'cross_dependencies'
                : target === 'accounts' ? 'access_accounts'
                  : target === 'access_risks' ? 'access_risks'
                    : target === 'failing_jobs' ? 'failing_jobs'
                      : 'database_inventory'
      ) as ReportSectionKey
      payload = { ...payload, sections: { ...payload.sections, [secKey]: true } }
    } else {
      payload = applyExportSectionFilter(normalizedPayload(format))
    }
    const rep = await api.generateCustomReport(payload)
    const filterName = format === 'html' ? 'HTML' : format === 'csv' ? 'CSV' : 'Markdown'
    const filterPattern = format === 'html' ? '*.html' : format === 'csv' ? '*.csv' : '*.md'
    if (api.saveTextExportFile) {
      const savedPath = await api.saveTextExportFile(rep.suggested_filename, filterName, filterPattern, rep.content)
      if (savedPath) {
        notice.value = t('reports.savedFile', { path: savedPath })
      }
    }
  } catch (err) {
    error.value = t('reports.errorExport', { error: err instanceof Error ? err.message : String(err) })
  } finally {
    exporting.value = false
  }
}

async function exportSingleSection(sectionKey: ReportSectionKey, format: ReportFormat): Promise<void> {
  if (!api.generateCustomReport) return
  exporting.value = true
  error.value = null
  notice.value = null
  try {
    let payload: ReportRequest
    if (format === 'csv') {
      const csvTarget = sectionToCSVTarget(sectionKey)
      if (!csvTarget) return
      payload = normalizedPayload('csv')
      payload = { ...payload, branding: { ...payload.branding, csv_target: csvTarget } }
    } else {
      payload = applyExportSectionFilter(normalizedPayload(format), [sectionKey])
    }
    const rep = await api.generateCustomReport(payload)
    const filterName = format === 'html' ? 'HTML' : format === 'csv' ? 'CSV' : 'Markdown'
    const filterPattern = format === 'html' ? '*.html' : format === 'csv' ? '*.csv' : '*.md'
    if (api.saveTextExportFile) {
      const savedPath = await api.saveTextExportFile(rep.suggested_filename, filterName, filterPattern, rep.content)
      if (savedPath) {
        notice.value = t('reports.savedFile', { path: savedPath })
      }
    }
  } catch (err) {
    error.value = t('reports.errorExport', { error: err instanceof Error ? err.message : String(err) })
  } finally {
    exporting.value = false
  }
}

async function copyMarkdown(): Promise<void> {
  if (!api.generateCustomReport) return
  exporting.value = true
  error.value = null
  notice.value = null
  try {
    const rep = await api.generateCustomReport(applyExportSectionFilter(normalizedPayload('markdown')))
    if (!navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(rep.content)
    notice.value = t('reports.copiedMarkdown')
  } catch (err) {
    error.value = t('common.clipboardCopyFailed') + (err instanceof Error && err.message && err.message !== t('common.clipboardCopyFailed') ? ` (${err.message})` : '')
  } finally {
    exporting.value = false
  }
}

watch(
  () => getActiveSectionKeys(request.value.sections),
  (active) => {
    if (exportSectionKeys.value === null) return
    const activeSet = new Set(active)
    const pruned = exportSectionKeys.value.filter((k) => activeSet.has(k))
    if (pruned.length === 0 || pruned.length === active.length) {
      exportSectionKeys.value = null
    } else if (pruned.length !== exportSectionKeys.value.length) {
      exportSectionKeys.value = pruned
    }
  },
)
watch(request, scheduleRefresh, { deep: true })
watch(exportSectionKeys, () => {
  if (docTabOpen.value) void loadHtmlDocument()
}, { deep: true })
watch(locale, scheduleRefresh)
watch(() => serversStore.catalogVersion, () => {
  void loadMeta()
})
watch(() => appStore.applicationsVersion, () => {
  void loadMeta()
})

onMounted(() => {
  void loadMeta()
})
onActivated(() => {
  if (!loadingMeta.value && (!meta.value || currentMetaKey() !== lastMetaKey)) {
    void loadMeta()
  }
})
onUnmounted(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
})
</script>

<template>
  <section data-testid="reports-view" class="flex min-w-0 flex-col gap-3 xl:h-[calc(100vh-4rem)] xl:min-h-[620px] xl:overflow-hidden">
    <header class="flex shrink-0 flex-wrap items-start justify-between gap-3">
      <div class="min-w-0">
        <h1 class="flex items-center gap-2 text-xl font-bold text-slate-900">
          <FileBarChart2 class="h-5 w-5 shrink-0 text-teal-700" />
          {{ t('reports.title') }}
        </h1>
        <p class="mt-0.5 text-xs text-slate-600">{{ t('reports.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="reports-toggle-config"
          :aria-expanded="showConfigPanel"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="showConfigPanel = !showConfigPanel"
        >
          <PanelLeftClose v-if="showConfigPanel" class="h-3.5 w-3.5" aria-hidden="true" />
          <PanelLeftOpen v-else class="h-3.5 w-3.5" aria-hidden="true" />
          {{ showConfigPanel ? t('reports.hideConfigBtn') : t('reports.showConfigBtn') }}
        </button>
        <button
          type="button"
          data-testid="reports-reload"
          :disabled="loadingMeta"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="loadMeta"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="loadingMeta ? 'animate-spin' : ''" />
          {{ t('reports.reload') }}
        </button>
      </div>
    </header>

    <div v-if="loadingMeta && !meta" class="rounded-xl border border-slate-200 bg-white p-10 text-center text-xs text-slate-500">
      {{ t('reports.loadingMeta') }}
    </div>

    <div
      v-else
      data-testid="reports-layout-grid"
      class="grid min-h-0 min-w-0 flex-1 grid-cols-1 gap-4 xl:grid-rows-[minmax(0,1fr)]"
      :class="showConfigPanel ? 'xl:grid-cols-[360px_minmax(0,1fr)]' : 'xl:grid-cols-1'"
    >
      <div v-show="showConfigPanel" class="min-w-0 xl:h-full xl:min-h-0 xl:overflow-y-auto xl:pr-1">
        <ReportConfigPanel
          v-model="request"
          :meta="meta"
          :presets="presets"
          :saving-preset="savingPreset"
          @select-template="selectTemplate"
          @save-preset="handleSavePreset"
          @apply-preset="handleApplyPreset"
          @delete-preset="requestDeletePreset"
        />
      </div>
      <div class="min-w-0 xl:h-full xl:min-h-0 xl:overflow-y-auto xl:pr-1">
        <ReportPreviewPanel
          :request="request"
          :preview="preview"
          :html-doc="htmlDoc"
          :loading-preview="loadingPreview"
          :loading-doc="loadingDoc"
          :exporting="exporting"
          :error="error"
          :notice="notice"
          :export-section-keys="exportSectionKeys"
          @update:csv-target="updateCSVTarget"
          @update:export-section-keys="exportSectionKeys = $event"
          @save-html="exportFormat('html')"
          @save-csv="exportFormat('csv')"
          @save-md="exportFormat('markdown')"
          @copy-md="copyMarkdown"
          @export-section="exportSingleSection"
          @load-doc="loadHtmlDocument"
          @retry="loadMeta"
        />
      </div>
    </div>

    <ConfirmDialog
      :open="Boolean(deletePresetTarget)"
      :title="t('reports.presetDeleteConfirmTitle')"
      :message="t('reports.presetDeleteConfirmMessage', { name: deletePresetTarget?.name ?? '' })"
      :confirm-label="t('reports.presetDeleteConfirmBtn')"
      :loading="deletingPreset"
      :error="deletePresetError"
      test-id="report-preset-delete-dialog"
      confirm-test-id="report-preset-delete-confirm"
      @confirm="confirmDeletePreset"
      @cancel="deletePresetTarget = null; deletePresetError = null"
    />
  </section>
</template>
