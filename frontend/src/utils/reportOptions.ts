import type { MessageKey } from '../i18n'
import type { ReportCleanupCriteria, ReportCSVTarget, ReportSections } from '../types/models'

export const ALL_EXECUTIVE_KPIS = [
  'servers',
  'databases',
  'total_size',
  'identified',
  'cleanup',
  'reclaimable',
] as const

export const ALL_TOP_TABLE_COLUMNS = [
  'server',
  'database',
  'object',
  'rows',
  'total',
  'data',
  'indexes',
  'lob',
  'unused',
  'heavy_cols',
] as const

export const REPORT_SECTION_KEYS = [
  'executive_kpis',
  'database_inventory',
  'top_tables',
  'migration_blockers',
  'cross_dependencies',
  'access_accounts',
  'access_risks',
  'failing_jobs',
  'cleanup_candidates',
] as const

export type ReportSectionKey = (typeof REPORT_SECTION_KEYS)[number]

export function sectionToCSVTarget(key: ReportSectionKey): ReportCSVTarget | null {
  switch (key) {
    case 'database_inventory': return 'inventory'
    case 'top_tables': return 'top_tables'
    case 'migration_blockers': return 'blockers'
    case 'cross_dependencies': return 'dependencies'
    case 'access_accounts': return 'accounts'
    case 'access_risks': return 'access_risks'
    case 'failing_jobs': return 'failing_jobs'
    case 'cleanup_candidates': return 'cleanup'
    default: return null
  }
}

export function getActiveSectionKeys(sections: ReportSections): ReportSectionKey[] {
  return REPORT_SECTION_KEYS.filter((k) => Boolean(sections[k]))
}

export function sectionLabelKey(key: ReportSectionKey): MessageKey {
  switch (key) {
    case 'executive_kpis': return 'reports.secKPIs'
    case 'database_inventory': return 'reports.secInventory'
    case 'top_tables': return 'reports.secTopTables'
    case 'migration_blockers': return 'reports.secBlockers'
    case 'cross_dependencies': return 'reports.secDependencies'
    case 'access_accounts': return 'reports.secAccounts'
    case 'access_risks': return 'reports.secAccessRisks'
    case 'failing_jobs': return 'reports.secFailingJobs'
    case 'cleanup_candidates': return 'reports.secCleanup'
  }
}

export function statusDisplayLabel(status: string, t: (k: MessageKey) => string): string {
  switch (status) {
    case 'active': return t('logbook.dbStatus_active')
    case 'testing': return t('logbook.dbStatus_testing')
    case 'backup': return t('logbook.dbStatus_backup')
    case 'unused': return t('logbook.dbStatus_unused')
    case 'deprecated': return t('logbook.dbStatus_deprecated')
    case 'decommissioned': return t('logbook.dbStatus_decommissioned')
    default: return t('reports.statusUnclassified')
  }
}

export function formatCleanupCriteriaText(
  criteria: ReportCleanupCriteria | undefined,
  t: (k: MessageKey, params?: Record<string, string | number>) => string,
): string {
  const c: ReportCleanupCriteria = {
    include_low_status: criteria?.include_low_status ?? true,
    include_idle: criteria?.include_idle ?? true,
    idle_days: criteria?.idle_days ?? 30,
    include_unmapped: criteria?.include_unmapped ?? false,
    include_not_visible: criteria?.include_not_visible ?? true,
    include_high_space: criteria?.include_high_space ?? true,
    min_reclaim_mb: criteria?.min_reclaim_mb ?? 50,
  }
  const rules: string[] = []
  if (c.include_low_status) rules.push(t('reports.cleanupRuleLowStatus'))
  if (c.include_idle) rules.push(t('reports.cleanupRuleIdle', { days: c.idle_days }))
  if (c.include_unmapped) rules.push(t('reports.cleanupRuleUnmapped'))
  if (c.include_not_visible) rules.push(t('reports.cleanupRuleNotVisible'))
  if (c.include_high_space) rules.push(t('reports.cleanupRuleHighSpace', { mb: c.min_reclaim_mb }))
  if (rules.length === 0) return t('reports.cleanupCriteriaNoneActive')
  return `${t('reports.cleanupCriteriaSummaryPrefix')} ${rules.join('; ')}. ${t('reports.cleanupReclaimableFormula')}`
}
