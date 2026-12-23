import shotServers from '../assets/help/01-servers-audit.png'
import shotMap from '../assets/help/02-map-topology.png'
import shotExplorer from '../assets/help/03-explorer-permissions.png'
import shotLogbook from '../assets/help/04-logbook-hub.png'
import shotQueries from '../assets/help/05-queries-ro.png'
import shotContext from '../assets/help/06-context-ai.png'
import shotBundles from '../assets/help/07-bundle-workspaces.png'
import shotUpdates from '../assets/help/08-updates-governance.png'
import shotAccess from '../assets/help/09-access-governance.png'
import shotHistory from '../assets/help/10-history-drift.png'
import shotApplications from '../assets/help/11-applications-services.png'
import shotReports from '../assets/help/12-reports.png'
import type { MessageKey } from '../i18n/locales/es'
import type { NavTab } from '../stores/app'

export interface HelpModuleGuide {
  id: string
  titleKey: MessageKey
  badgeKey: MessageKey
  summaryKey: MessageKey
  bulletKeys: MessageKey[]
  captionKey: MessageKey
  screenshot?: string
  targetTab?: Exclude<NavTab, 'help'>
  targetModal?: 'bundle' | 'updates'
}

export interface HelpProcessGuide {
  id: string
  titleKey: MessageKey
  goalKey: MessageKey
  stepKeys: MessageKey[]
}

export interface HelpGlossaryEntry {
  id: string
  letter: string
  termKey: MessageKey
  defKey: MessageKey
}

export interface HelpShortcutEntry {
  id: string
  keyKey: MessageKey
  descKey: MessageKey
}

export interface HelpTroubleEntry {
  id: string
  questionKey: MessageKey
  answerKey: MessageKey
}

export interface HelpTask {
  id: string
  group: 'start' | 'find'
  labelKey: MessageKey
  /** Section id without the `help-section-` prefix. */
  target: string
}

export interface HelpCapability {
  id: string
  nameKey: MessageKey
  whatKey: MessageKey
  sqlKey: MessageKey
  pgKey: MessageKey
  mysqlKey: MessageKey
  limitsKey: MessageKey
}

export const HELP_TASKS: HelpTask[] = [
  { id: 't1', group: 'start', labelKey: 'helpCenter.tasks.t1', target: 'proc-1' },
  { id: 't2', group: 'start', labelKey: 'helpCenter.tasks.t2', target: 'capabilities' },
  { id: 't3', group: 'start', labelKey: 'helpCenter.tasks.t3', target: 'proc-2' },
  { id: 't4', group: 'start', labelKey: 'helpCenter.tasks.t4', target: 'proc-3' },
  { id: 't5', group: 'start', labelKey: 'helpCenter.tasks.t5', target: 'proc-4' },
  { id: 't6', group: 'start', labelKey: 'helpCenter.tasks.t6', target: 'proc-5' },
  { id: 't7', group: 'find', labelKey: 'helpCenter.tasks.t7', target: 'proc-6' },
  { id: 't8', group: 'find', labelKey: 'helpCenter.tasks.t8', target: 'proc-7' },
  { id: 't9', group: 'find', labelKey: 'helpCenter.tasks.t9', target: 'proc-8' },
  { id: 't10', group: 'find', labelKey: 'helpCenter.tasks.t10', target: 'proc-9' },
  { id: 't11', group: 'find', labelKey: 'helpCenter.tasks.t11', target: 'proc-10' },
  { id: 't14', group: 'find', labelKey: 'helpCenter.tasks.t14', target: 'proc-11' },
  { id: 't15', group: 'find', labelKey: 'helpCenter.tasks.t15', target: 'proc-12' },
  { id: 't16', group: 'find', labelKey: 'helpCenter.tasks.t16', target: 'proc-13' },
  { id: 't17', group: 'find', labelKey: 'helpCenter.tasks.t17', target: 'proc-14' },
  { id: 't18', group: 'find', labelKey: 'helpCenter.tasks.t18', target: 'proc-15' },
  { id: 't12', group: 'find', labelKey: 'helpCenter.tasks.t12', target: 'glossary' },
  { id: 't13', group: 'find', labelKey: 'helpCenter.tasks.t13', target: 'troubleshooting' },
]

export const HELP_CAPABILITIES: HelpCapability[] = [
  { id: 'scan', nameKey: 'helpCenter.caps.scan.name', whatKey: 'helpCenter.caps.scan.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.scan.limits' },
  { id: 'map', nameKey: 'helpCenter.caps.map.name', whatKey: 'helpCenter.caps.map.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.map.limits' },
  { id: 'explorer', nameKey: 'helpCenter.caps.explorer.name', whatKey: 'helpCenter.caps.explorer.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.explorer.limits' },
  { id: 'lineage', nameKey: 'helpCenter.caps.lineage.name', whatKey: 'helpCenter.caps.lineage.what', sqlKey: 'helpCenter.caps.lineage.sql', pgKey: 'helpCenter.caps.lineage.pg', mysqlKey: 'helpCenter.caps.lineage.mysql', limitsKey: 'helpCenter.caps.lineage.limits' },
  { id: 'activity', nameKey: 'helpCenter.caps.activity.name', whatKey: 'helpCenter.caps.activity.what', sqlKey: 'helpCenter.caps.activity.sql', pgKey: 'helpCenter.caps.activity.pg', mysqlKey: 'helpCenter.caps.activity.mysql', limitsKey: 'helpCenter.caps.activity.limits' },
  { id: 'sizing', nameKey: 'helpCenter.caps.sizing.name', whatKey: 'helpCenter.caps.sizing.what', sqlKey: 'helpCenter.caps.sizing.sql', pgKey: 'helpCenter.caps.sizing.pg', mysqlKey: 'helpCenter.caps.sizing.mysql', limitsKey: 'helpCenter.caps.sizing.limits' },
  { id: 'access', nameKey: 'helpCenter.caps.access.name', whatKey: 'helpCenter.caps.access.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.access.pg', mysqlKey: 'helpCenter.caps.access.mysql', limitsKey: 'helpCenter.caps.access.limits' },
  { id: 'logbook', nameKey: 'helpCenter.caps.logbook.name', whatKey: 'helpCenter.caps.logbook.what', sqlKey: 'helpCenter.caps.logbook.sql', pgKey: 'helpCenter.caps.logbook.pg', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.logbook.limits' },
  { id: 'history', nameKey: 'helpCenter.caps.history.name', whatKey: 'helpCenter.caps.history.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.history.limits' },
  { id: 'applications', nameKey: 'helpCenter.caps.applications.name', whatKey: 'helpCenter.caps.applications.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.applications.limits' },
  { id: 'reports', nameKey: 'helpCenter.caps.reports.name', whatKey: 'helpCenter.caps.reports.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.reports.limits' },
  { id: 'queries', nameKey: 'helpCenter.caps.queries.name', whatKey: 'helpCenter.caps.queries.what', sqlKey: 'helpCenter.caps.queries.sql', pgKey: 'helpCenter.caps.queries.pg', mysqlKey: 'helpCenter.caps.queries.mysql', limitsKey: 'helpCenter.caps.queries.limits' },
  { id: 'context', nameKey: 'helpCenter.caps.context.name', whatKey: 'helpCenter.caps.context.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.context.limits' },
  { id: 'bundles', nameKey: 'helpCenter.caps.bundles.name', whatKey: 'helpCenter.caps.bundles.what', sqlKey: 'helpCenter.caps.yes', pgKey: 'helpCenter.caps.yes', mysqlKey: 'helpCenter.caps.yes', limitsKey: 'helpCenter.caps.bundles.limits' },
  { id: 'updates', nameKey: 'helpCenter.caps.updates.name', whatKey: 'helpCenter.caps.updates.what', sqlKey: 'helpCenter.caps.na', pgKey: 'helpCenter.caps.na', mysqlKey: 'helpCenter.caps.na', limitsKey: 'helpCenter.caps.updates.limits' },
]

export const HELP_START_CARDS: { id: string; titleKey: MessageKey; bodyKey: MessageKey }[] = [
  { id: 'install', titleKey: 'helpCenter.start.card1Title', bodyKey: 'helpCenter.start.card1Body' },
  { id: 'vault', titleKey: 'helpCenter.start.card2Title', bodyKey: 'helpCenter.start.card2Body' },
  { id: 'ro-account', titleKey: 'helpCenter.start.card3Title', bodyKey: 'helpCenter.start.card3Body' },
  { id: 'updates', titleKey: 'helpCenter.start.card4Title', bodyKey: 'helpCenter.start.card4Body' },
]

export const HELP_MODULES: HelpModuleGuide[] = [
  {
    id: 'servers',
    titleKey: 'helpCenter.mod.servers.title',
    badgeKey: 'helpCenter.mod.servers.badge',
    summaryKey: 'helpCenter.mod.servers.summary',
    bulletKeys: [
      'helpCenter.mod.servers.b1',
      'helpCenter.mod.servers.b2',
      'helpCenter.mod.servers.b3',
      'helpCenter.mod.servers.b4',
      'helpCenter.mod.servers.b5',
    ],
    captionKey: 'helpCenter.mod.servers.caption',
    screenshot: shotServers,
    targetTab: 'servers',
  },
  {
    id: 'map',
    titleKey: 'helpCenter.mod.map.title',
    badgeKey: 'helpCenter.mod.map.badge',
    summaryKey: 'helpCenter.mod.map.summary',
    bulletKeys: [
      'helpCenter.mod.map.b1',
      'helpCenter.mod.map.b2',
      'helpCenter.mod.map.b3',
      'helpCenter.mod.map.b4',
      'helpCenter.mod.map.b5',
      'helpCenter.mod.map.b6',
      'helpCenter.mod.map.b7',
    ],
    captionKey: 'helpCenter.mod.map.caption',
    screenshot: shotMap,
    targetTab: 'map',
  },
  {
    id: 'explorer',
    titleKey: 'helpCenter.mod.explorer.title',
    badgeKey: 'helpCenter.mod.explorer.badge',
    summaryKey: 'helpCenter.mod.explorer.summary',
    bulletKeys: [
      'helpCenter.mod.explorer.b1',
      'helpCenter.mod.explorer.b2',
      'helpCenter.mod.explorer.b3',
      'helpCenter.mod.explorer.b4',
      'helpCenter.mod.explorer.b5',
      'helpCenter.mod.explorer.b6',
      'helpCenter.mod.explorer.b7',
    ],
    captionKey: 'helpCenter.mod.explorer.caption',
    screenshot: shotExplorer,
    targetTab: 'explorer',
  },
  {
    id: 'logbook',
    titleKey: 'helpCenter.mod.logbook.title',
    badgeKey: 'helpCenter.mod.logbook.badge',
    summaryKey: 'helpCenter.mod.logbook.summary',
    bulletKeys: [
      'helpCenter.mod.logbook.b1',
      'helpCenter.mod.logbook.b2',
      'helpCenter.mod.logbook.b3',
      'helpCenter.mod.logbook.b4',
      'helpCenter.mod.logbook.b5',
      'helpCenter.mod.logbook.b6',
      'helpCenter.mod.logbook.b7',
      'helpCenter.mod.logbook.b8',
      'helpCenter.mod.logbook.b9',
    ],
    captionKey: 'helpCenter.mod.logbook.caption',
    screenshot: shotLogbook,
    targetTab: 'logbook',
  },
  {
    id: 'queries',
    titleKey: 'helpCenter.mod.queries.title',
    badgeKey: 'helpCenter.mod.queries.badge',
    summaryKey: 'helpCenter.mod.queries.summary',
    bulletKeys: [
      'helpCenter.mod.queries.b1',
      'helpCenter.mod.queries.b2',
      'helpCenter.mod.queries.b3',
      'helpCenter.mod.queries.b4',
      'helpCenter.mod.queries.b5',
    ],
    captionKey: 'helpCenter.mod.queries.caption',
    screenshot: shotQueries,
    targetTab: 'queries',
  },
  {
    id: 'context',
    titleKey: 'helpCenter.mod.context.title',
    badgeKey: 'helpCenter.mod.context.badge',
    summaryKey: 'helpCenter.mod.context.summary',
    bulletKeys: [
      'helpCenter.mod.context.b1',
      'helpCenter.mod.context.b2',
      'helpCenter.mod.context.b3',
      'helpCenter.mod.context.b4',
      'helpCenter.mod.context.b5',
      'helpCenter.mod.context.b6',
    ],
    captionKey: 'helpCenter.mod.context.caption',
    screenshot: shotContext,
    targetTab: 'context',
  },
  {
    id: 'bundles',
    titleKey: 'helpCenter.mod.bundles.title',
    badgeKey: 'helpCenter.mod.bundles.badge',
    summaryKey: 'helpCenter.mod.bundles.summary',
    bulletKeys: ['helpCenter.mod.bundles.b1', 'helpCenter.mod.bundles.b2', 'helpCenter.mod.bundles.b3'],
    captionKey: 'helpCenter.mod.bundles.caption',
    screenshot: shotBundles,
    targetModal: 'bundle',
  },
  {
    id: 'updates',
    titleKey: 'helpCenter.mod.updates.title',
    badgeKey: 'helpCenter.mod.updates.badge',
    summaryKey: 'helpCenter.mod.updates.summary',
    bulletKeys: ['helpCenter.mod.updates.b1', 'helpCenter.mod.updates.b2', 'helpCenter.mod.updates.b3'],
    captionKey: 'helpCenter.mod.updates.caption',
    screenshot: shotUpdates,
    targetModal: 'updates',
  },
  {
    id: 'access',
    titleKey: 'helpCenter.mod.access.title',
    badgeKey: 'helpCenter.mod.access.badge',
    summaryKey: 'helpCenter.mod.access.summary',
    bulletKeys: [
      'helpCenter.mod.access.b1',
      'helpCenter.mod.access.b2',
      'helpCenter.mod.access.b3',
      'helpCenter.mod.access.b4',
      'helpCenter.mod.access.b5',
    ],
    captionKey: 'helpCenter.mod.access.caption',
    screenshot: shotAccess,
    targetTab: 'access',
  },
  {
    id: 'history',
    titleKey: 'helpCenter.mod.history.title',
    badgeKey: 'helpCenter.mod.history.badge',
    summaryKey: 'helpCenter.mod.history.summary',
    bulletKeys: [
      'helpCenter.mod.history.b1',
      'helpCenter.mod.history.b2',
      'helpCenter.mod.history.b3',
      'helpCenter.mod.history.b4',
    ],
    captionKey: 'helpCenter.mod.history.caption',
    screenshot: shotHistory,
    targetTab: 'history',
  },
  {
    id: 'applications',
    titleKey: 'helpCenter.mod.applications.title',
    badgeKey: 'helpCenter.mod.applications.badge',
    summaryKey: 'helpCenter.mod.applications.summary',
    bulletKeys: [
      'helpCenter.mod.applications.b1',
      'helpCenter.mod.applications.b2',
      'helpCenter.mod.applications.b3',
      'helpCenter.mod.applications.b4',
    ],
    captionKey: 'helpCenter.mod.applications.caption',
    screenshot: shotApplications,
    targetTab: 'applications',
  },
  {
    id: 'reports',
    titleKey: 'helpCenter.mod.reports.title',
    badgeKey: 'helpCenter.mod.reports.badge',
    summaryKey: 'helpCenter.mod.reports.summary',
    bulletKeys: [
      'helpCenter.mod.reports.b1',
      'helpCenter.mod.reports.b2',
      'helpCenter.mod.reports.b3',
      'helpCenter.mod.reports.b4',
      'helpCenter.mod.reports.b5',
    ],
    captionKey: 'helpCenter.mod.reports.caption',
    screenshot: shotReports,
    targetTab: 'reports',
  },
]

export const HELP_PROCESSES: HelpProcessGuide[] = [
  {
    id: 'proc-1',
    titleKey: 'helpCenter.proc.1.title',
    goalKey: 'helpCenter.proc.1.goal',
    stepKeys: ['helpCenter.proc.1.s1', 'helpCenter.proc.1.s2', 'helpCenter.proc.1.s3', 'helpCenter.proc.1.s4'],
  },
  {
    id: 'proc-2',
    titleKey: 'helpCenter.proc.2.title',
    goalKey: 'helpCenter.proc.2.goal',
    stepKeys: ['helpCenter.proc.2.s1', 'helpCenter.proc.2.s2', 'helpCenter.proc.2.s3', 'helpCenter.proc.2.s4'],
  },
  {
    id: 'proc-3',
    titleKey: 'helpCenter.proc.3.title',
    goalKey: 'helpCenter.proc.3.goal',
    stepKeys: ['helpCenter.proc.3.s1', 'helpCenter.proc.3.s2', 'helpCenter.proc.3.s3', 'helpCenter.proc.3.s4'],
  },
  {
    id: 'proc-4',
    titleKey: 'helpCenter.proc.4.title',
    goalKey: 'helpCenter.proc.4.goal',
    stepKeys: ['helpCenter.proc.4.s1', 'helpCenter.proc.4.s2', 'helpCenter.proc.4.s3', 'helpCenter.proc.4.s4'],
  },
  {
    id: 'proc-5',
    titleKey: 'helpCenter.proc.5.title',
    goalKey: 'helpCenter.proc.5.goal',
    stepKeys: ['helpCenter.proc.5.s1', 'helpCenter.proc.5.s2', 'helpCenter.proc.5.s3', 'helpCenter.proc.5.s4'],
  },
  {
    id: 'proc-6',
    titleKey: 'helpCenter.proc.6.title',
    goalKey: 'helpCenter.proc.6.goal',
    stepKeys: [
      'helpCenter.proc.6.s1',
      'helpCenter.proc.6.s2',
      'helpCenter.proc.6.s3',
      'helpCenter.proc.6.s4',
      'helpCenter.proc.6.s5',
    ],
  },
  {
    id: 'proc-7',
    titleKey: 'helpCenter.proc.7.title',
    goalKey: 'helpCenter.proc.7.goal',
    stepKeys: [
      'helpCenter.proc.7.s1',
      'helpCenter.proc.7.s2',
      'helpCenter.proc.7.s3',
      'helpCenter.proc.7.s4',
      'helpCenter.proc.7.s5',
    ],
  },
  {
    id: 'proc-8',
    titleKey: 'helpCenter.proc.8.title',
    goalKey: 'helpCenter.proc.8.goal',
    stepKeys: [
      'helpCenter.proc.8.s1',
      'helpCenter.proc.8.s2',
      'helpCenter.proc.8.s3',
      'helpCenter.proc.8.s4',
      'helpCenter.proc.8.s5',
      'helpCenter.proc.8.s6',
      'helpCenter.proc.8.s7',
      'helpCenter.proc.8.s8',
    ],
  },
  {
    id: 'proc-9',
    titleKey: 'helpCenter.proc.9.title',
    goalKey: 'helpCenter.proc.9.goal',
    stepKeys: [
      'helpCenter.proc.9.s1',
      'helpCenter.proc.9.s2',
      'helpCenter.proc.9.s3',
      'helpCenter.proc.9.s4',
      'helpCenter.proc.9.s5',
      'helpCenter.proc.9.s6',
      'helpCenter.proc.9.s7',
    ],
  },
  {
    id: 'proc-10',
    titleKey: 'helpCenter.proc.10.title',
    goalKey: 'helpCenter.proc.10.goal',
    stepKeys: [
      'helpCenter.proc.10.s1',
      'helpCenter.proc.10.s2',
      'helpCenter.proc.10.s3',
      'helpCenter.proc.10.s4',
      'helpCenter.proc.10.s5',
      'helpCenter.proc.10.s6',
      'helpCenter.proc.10.s7',
      'helpCenter.proc.10.s8',
    ],
  },
  {
    id: 'proc-11',
    titleKey: 'helpCenter.proc.11.title',
    goalKey: 'helpCenter.proc.11.goal',
    stepKeys: [
      'helpCenter.proc.11.s1',
      'helpCenter.proc.11.s2',
      'helpCenter.proc.11.s3',
      'helpCenter.proc.11.s4',
      'helpCenter.proc.11.s5',
    ],
  },
  {
    id: 'proc-12',
    titleKey: 'helpCenter.proc.12.title',
    goalKey: 'helpCenter.proc.12.goal',
    stepKeys: [
      'helpCenter.proc.12.s1',
      'helpCenter.proc.12.s2',
      'helpCenter.proc.12.s3',
      'helpCenter.proc.12.s4',
      'helpCenter.proc.12.s5',
    ],
  },
  {
    id: 'proc-13',
    titleKey: 'helpCenter.proc.13.title',
    goalKey: 'helpCenter.proc.13.goal',
    stepKeys: [
      'helpCenter.proc.13.s1',
      'helpCenter.proc.13.s2',
      'helpCenter.proc.13.s3',
      'helpCenter.proc.13.s4',
      'helpCenter.proc.13.s5',
    ],
  },
  {
    id: 'proc-14',
    titleKey: 'helpCenter.proc.14.title',
    goalKey: 'helpCenter.proc.14.goal',
    stepKeys: [
      'helpCenter.proc.14.s1',
      'helpCenter.proc.14.s2',
      'helpCenter.proc.14.s3',
      'helpCenter.proc.14.s4',
      'helpCenter.proc.14.s5',
    ],
  },
  {
    id: 'proc-15',
    titleKey: 'helpCenter.proc.15.title',
    goalKey: 'helpCenter.proc.15.goal',
    stepKeys: [
      'helpCenter.proc.15.s1',
      'helpCenter.proc.15.s2',
      'helpCenter.proc.15.s3',
      'helpCenter.proc.15.s4',
      'helpCenter.proc.15.s5',
    ],
  },
]

export const HELP_GLOSSARY: HelpGlossaryEntry[] = [
  { id: 'dml-ddl', letter: 'A', termKey: 'helpCenter.gloss.dmlDdl.term', defKey: 'helpCenter.gloss.dmlDdl.def' },
  { id: 'amber', letter: 'A', termKey: 'helpCenter.gloss.amber.term', defKey: 'helpCenter.gloss.amber.def' },
  { id: 'argon2id', letter: 'A', termKey: 'helpCenter.gloss.argon2id.term', defKey: 'helpCenter.gloss.argon2id.def' },
  { id: 'ast-guard', letter: 'A', termKey: 'helpCenter.gloss.astGuard.term', defKey: 'helpCenter.gloss.astGuard.def' },
  { id: 'bitacora', letter: 'B', termKey: 'helpCenter.gloss.bitacora.term', defKey: 'helpCenter.gloss.bitacora.def' },
  { id: 'breaking-change', letter: 'B', termKey: 'helpCenter.gloss.breakingChange.term', defKey: 'helpCenter.gloss.breakingChange.def' },
  { id: 'bundle', letter: 'B', termKey: 'helpCenter.gloss.bundle.term', defKey: 'helpCenter.gloss.bundle.def' },
  { id: 'byok', letter: 'B', termKey: 'helpCenter.gloss.byok.term', defKey: 'helpCenter.gloss.byok.def' },
  { id: 'cascade', letter: 'C', termKey: 'helpCenter.gloss.cascade.term', defKey: 'helpCenter.gloss.cascade.def' },
  { id: 'deny', letter: 'D', termKey: 'helpCenter.gloss.deny.term', defKey: 'helpCenter.gloss.deny.def' },
  { id: 'dpapi', letter: 'D', termKey: 'helpCenter.gloss.dpapi.term', defKey: 'helpCenter.gloss.dpapi.def' },
  { id: 'domino', letter: 'E', termKey: 'helpCenter.gloss.domino.term', defKey: 'helpCenter.gloss.domino.def' },
  { id: 'ed25519', letter: 'E', termKey: 'helpCenter.gloss.ed25519.term', defKey: 'helpCenter.gloss.ed25519.def' },
  { id: 'fdw', letter: 'F', termKey: 'helpCenter.gloss.fdw.term', defKey: 'helpCenter.gloss.fdw.def' },
  { id: 'firewall', letter: 'F', termKey: 'helpCenter.gloss.firewall.term', defKey: 'helpCenter.gloss.firewall.def' },
  { id: 'graph-rag', letter: 'G', termKey: 'helpCenter.gloss.graphRag.term', defKey: 'helpCenter.gloss.graphRag.def' },
  { id: 'app-footprint', letter: 'H', termKey: 'helpCenter.gloss.appFootprint.term', defKey: 'helpCenter.gloss.appFootprint.def' },
  { id: 'inactivity', letter: 'I', termKey: 'helpCenter.gloss.inactivity.term', defKey: 'helpCenter.gloss.inactivity.def' },
  { id: 'lineage', letter: 'L', termKey: 'helpCenter.gloss.lineage.term', defKey: 'helpCenter.gloss.lineage.def' },
  { id: 'baseline', letter: 'L', termKey: 'helpCenter.gloss.baseline.term', defKey: 'helpCenter.gloss.baseline.def' },
  { id: 'linked-server', letter: 'L', termKey: 'helpCenter.gloss.linkedServer.term', defKey: 'helpCenter.gloss.linkedServer.def' },
  { id: 'mschema', letter: 'M', termKey: 'helpCenter.gloss.mschema.term', defKey: 'helpCenter.gloss.mschema.def' },
  { id: 'override', letter: 'O', termKey: 'helpCenter.gloss.override.term', defKey: 'helpCenter.gloss.override.def' },
  { id: 'pg-cron', letter: 'P', termKey: 'helpCenter.gloss.pgCron.term', defKey: 'helpCenter.gloss.pgCron.def' },
  { id: 'policy', letter: 'P', termKey: 'helpCenter.gloss.policy.term', defKey: 'helpCenter.gloss.policy.def' },
  { id: 'preset', letter: 'P', termKey: 'helpCenter.gloss.preset.term', defKey: 'helpCenter.gloss.preset.def' },
  { id: 'principal', letter: 'P', termKey: 'helpCenter.gloss.principal.term', defKey: 'helpCenter.gloss.principal.def' },
  { id: 'virtual-fk', letter: 'R', termKey: 'helpCenter.gloss.virtualFk.term', defKey: 'helpCenter.gloss.virtualFk.def' },
  { id: 'reports', letter: 'R', termKey: 'helpCenter.gloss.reports.term', defKey: 'helpCenter.gloss.reports.def' },
  { id: 'rojo', letter: 'R', termKey: 'helpCenter.gloss.rojo.term', defKey: 'helpCenter.gloss.rojo.def' },
  { id: 'sha256', letter: 'S', termKey: 'helpCenter.gloss.sha256.term', defKey: 'helpCenter.gloss.sha256.def' },
  { id: 'tejonmap-ro', letter: 'T', termKey: 'helpCenter.gloss.tejonmapRo.term', defKey: 'helpCenter.gloss.tejonmapRo.def' },
  { id: 'track-functions', letter: 'T', termKey: 'helpCenter.gloss.trackFunctions.term', defKey: 'helpCenter.gloss.trackFunctions.def' },
  { id: 'vault', letter: 'V', termKey: 'helpCenter.gloss.vault.term', defKey: 'helpCenter.gloss.vault.def' },
  { id: 'mat-view', letter: 'V', termKey: 'helpCenter.gloss.matView.term', defKey: 'helpCenter.gloss.matView.def' },
  { id: 'workspace', letter: 'W', termKey: 'helpCenter.gloss.workspace.term', defKey: 'helpCenter.gloss.workspace.def' },
]

export const HELP_SHORTCUTS: HelpShortcutEntry[] = [
  { id: 'sc-1', keyKey: 'helpCenter.shortcuts.s1Key', descKey: 'helpCenter.shortcuts.s1Desc' },
  { id: 'sc-2', keyKey: 'helpCenter.shortcuts.s2Key', descKey: 'helpCenter.shortcuts.s2Desc' },
  { id: 'sc-3', keyKey: 'helpCenter.shortcuts.s3Key', descKey: 'helpCenter.shortcuts.s3Desc' },
  { id: 'sc-4', keyKey: 'helpCenter.shortcuts.s4Key', descKey: 'helpCenter.shortcuts.s4Desc' },
]

export const HELP_TROUBLESHOOTING: HelpTroubleEntry[] = [
  { id: 'tr-1', questionKey: 'helpCenter.trouble.q1', answerKey: 'helpCenter.trouble.a1' },
  { id: 'tr-2', questionKey: 'helpCenter.trouble.q2', answerKey: 'helpCenter.trouble.a2' },
  { id: 'tr-3', questionKey: 'helpCenter.trouble.q3', answerKey: 'helpCenter.trouble.a3' },
  { id: 'tr-4', questionKey: 'helpCenter.trouble.q4', answerKey: 'helpCenter.trouble.a4' },
  { id: 'tr-5', questionKey: 'helpCenter.trouble.q5', answerKey: 'helpCenter.trouble.a5' },
  { id: 'tr-6', questionKey: 'helpCenter.trouble.q6', answerKey: 'helpCenter.trouble.a6' },
]
