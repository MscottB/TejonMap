import type { MessageKey } from '../i18n'
import type { AuditIssue, AuditReport, AuditStatus } from '../types/api'

export type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

export type AuditGroupCategory =
  | 'excessive_server'
  | 'excessive_db'
  | 'missing_metadata'
  | 'missing_connect'
  | 'other'

export interface AuditFindingGroup {
  category: AuditGroupCategory
  title: string
  explanation: string
  count: number
  examples: string[]
}

export interface PlainAuditSummary {
  headline: string
  actionHint: string
  groups: AuditFindingGroup[]
  rawIssues: AuditIssue[]
  rawCount: number
}

const EXCESSIVE_SERVER_CODES = new Set([
  'EXCESSIVE_SERVER_ROLE',
  'EXCESSIVE_SERVER_PERMISSION',
])

const EXCESSIVE_DB_CODES = new Set([
  'EXCESSIVE_DB_ROLE',
  'EXCESSIVE_DB_PRIVILEGE',
  'EXCESSIVE_DB_PERMISSION',
  'EXCESSIVE_SCHEMA_PRIVILEGE',
  'EXCESSIVE_TABLE_PRIVILEGE',
])

const MISSING_METADATA_CODES = new Set([
  'MISSING_VIEW_SERVER_STATE',
  'MISSING_VIEW_ANY_DEFINITION',
  'MISSING_VIEW_DEFINITION',
  'MISSING_PG_MONITOR',
])

function categorizeIssue(code: string): AuditGroupCategory {
  const normalized = (code || '').trim().toUpperCase()
  if (EXCESSIVE_SERVER_CODES.has(normalized) || normalized.startsWith('EXCESSIVE_SERVER')) {
    return 'excessive_server'
  }
  if (EXCESSIVE_DB_CODES.has(normalized) || normalized.startsWith('EXCESSIVE_')) {
    return 'excessive_db'
  }
  if (normalized === 'MISSING_DB_CONNECT') return 'missing_connect'
  if (MISSING_METADATA_CODES.has(normalized) || normalized.startsWith('MISSING_')) {
    return 'missing_metadata'
  }
  return 'other'
}

function extractExampleToken(issue: AuditIssue): string {
  const msg = (issue.message || '').trim()
  if (!msg) return issue.code
  // Backend phrasing "... holds|Missing <grant> permission|privilege [on|in <target>]": keep grant and target, drop the noun.
  const grant = /\b(?:holds|missing)\s+(.+)$/i.exec(msg)
  if (grant?.[1]) {
    return grant[1].replace(/\s+(?:server\s+)?(?:permission|privilege|role membership)\b/i, '')
  }
  // Extract common highlighted attributes/privileges like SUPERUSER, CREATEROLE, CREATE on postgres, public
  const attrMatch =
    /\b(?:privileged attribute|predefined role|server role|database role|db role|attribute|privilege|permission)\s+([A-Za-z0-9_.\-"]+(?:\s+on\s+(?:database|schema|object)\s+[^\s,;]+(?:\s+in\s+[^\s,;]+)?)?)/i.exec(
      msg
    )
  if (attrMatch?.[1]) {
    return attrMatch[1].replace(/\s+/g, ' ').trim()
  }
  const quoted = /"([^"]+)"/.exec(msg)
  if (quoted?.[1]) return quoted[1]
  return msg.length > 56 ? `${msg.slice(0, 53)}...` : msg
}

export function summarizeAuditReport(
  status: AuditStatus | string,
  report: AuditReport | null | undefined,
  t: TranslateFn
): PlainAuditSummary {
  const rawIssues = report?.issues ?? []
  const buckets = new Map<AuditGroupCategory, { count: number; examples: string[]; seen: Set<string> }>()

  for (const iss of rawIssues) {
    const category = categorizeIssue(iss.code)
    let bucket = buckets.get(category)
    if (!bucket) {
      bucket = { count: 0, examples: [], seen: new Set<string>() }
      buckets.set(category, bucket)
    }
    bucket.count += 1
    const token = extractExampleToken(iss)
    if (token && !bucket.seen.has(token) && bucket.examples.length < 4) {
      bucket.seen.add(token)
      bucket.examples.push(token)
    }
  }

  const orderedCategories: AuditGroupCategory[] = [
    'excessive_server',
    'excessive_db',
    'missing_metadata',
    'missing_connect',
    'other',
  ]

  const groups: AuditFindingGroup[] = []
  for (const category of orderedCategories) {
    const bucket = buckets.get(category)
    if (!bucket) continue
    groups.push({
      category,
      title: t(`auditSummary.group.${category}.title` as MessageKey, { count: bucket.count }),
      explanation: t(`auditSummary.group.${category}.desc` as MessageKey, { count: bucket.count }),
      count: bucket.count,
      examples: bucket.examples,
    })
  }

  let headline = t('auditSummary.headlineNone')
  let actionHint = ''
  if (status === 'green') {
    headline = t('auditSummary.headlineGreen')
    actionHint = t('auditSummary.actionGreen')
  } else if (status === 'amber') {
    headline = t('auditSummary.headlineAmber')
    actionHint = t('auditSummary.actionAmber')
  } else if (status === 'red') {
    headline = t('auditSummary.headlineRed')
    actionHint = t('auditSummary.actionRed')
  }

  return {
    headline,
    actionHint,
    groups,
    rawIssues,
    rawCount: rawIssues.length,
  }
}
