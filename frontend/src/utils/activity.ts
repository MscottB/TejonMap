import type { MessageKey } from '../i18n'
import type { ActivityStat } from '../types/api'

export type EveryUnit = 'seconds' | 'minutes' | 'hours' | 'days'

// Average gap between runs over the window the server kept statistics for; null when nothing ran.
export function averageInterval(runCount: number, windowSeconds: number): { n: number; unit: EveryUnit } | null {
  if (runCount <= 0 || windowSeconds <= 0) return null
  const s = windowSeconds / runCount
  if (s < 60) return { n: Math.max(1, Math.round(s)), unit: 'seconds' }
  if (s < 3600) return { n: Math.round(s / 60), unit: 'minutes' }
  if (s < 86400) return { n: Math.round(s / 3600), unit: 'hours' }
  return { n: Math.round(s / 86400), unit: 'days' }
}

type Translate = (key: MessageKey, params?: Record<string, string | number>) => string

// "≈ cada 1 h · 24 ejecuciones en 2 días": the counters only cover the server's own window.
export function describeFrequency(stat: ActivityStat, t: Translate): string {
  const every = averageInterval(stat.run_count, stat.window_seconds)
  // PostgreSQL may not say since when it has been counting.
  if (!every && stat.run_count > 0) return t('activity.runsUnknownSpan', { runs: stat.run_count })
  if (!every) return t('activity.neverRan')
  const span = averageInterval(1, stat.window_seconds)!
  return t('activity.frequency', {
    every: t(`activity.every.${every.unit}`, { n: every.n }),
    runs: stat.run_count,
    span: t(`activity.span.${span.unit}`, { n: span.n }),
  })
}

export interface ActivityNote {
  code: string
  param: string
  sql: string
}

// What an administrator runs to turn on what a note says is missing ({db} = pg_cron's database,
// {role} = the scan account). Everything granted here is read access.
const NOTE_FIX: Record<string, string> = {
  pg_track_functions_off: "ALTER SYSTEM SET track_functions = 'pl';\nSELECT pg_reload_conf();",
  pg_cron_missing: "shared_preload_libraries = 'pg_cron'\nCREATE EXTENSION pg_cron;",
  pg_cron_setting_hidden: 'GRANT pg_monitor TO {role};',
  pg_cron_not_created: 'CREATE EXTENSION pg_cron;',
  pg_cron_no_connect: 'GRANT CONNECT ON DATABASE {db} TO {role};',
  pg_cron_denied: 'GRANT USAGE ON SCHEMA cron TO {role};\nGRANT SELECT ON cron.job, cron.job_run_details TO {role};',
  pg_cron_no_history: 'GRANT SELECT ON cron.job_run_details TO {role};',
  pg_cron_own_jobs_only:
    'CREATE POLICY tejonmap_read_jobs ON cron.job FOR SELECT TO {role} USING (true);\nCREATE POLICY tejonmap_read_runs ON cron.job_run_details FOR SELECT TO {role} USING (true);',
  mysql_perf_schema_off: '# En my.cnf / my.ini ([mysqld]):\nperformance_schema = ON',
  mysql_perf_schema_denied: "GRANT SELECT ON performance_schema.events_statements_summary_by_program TO '{mysql_role}'@'%';",
  mysql_event_scheduler_off: 'SET GLOBAL event_scheduler = ON;',
  mysql_events_denied: '',
  mysql_events_no_error_history: '',
  mssql_usage_needs_view_server_state: 'GRANT VIEW SERVER STATE TO [{role}];',
  mssql_usage_unavailable: '',
  mssql_usage_table_unavailable: '',
  mssql_usage_table_cap_reached: '',
  pg_usage_no_ddl_dates: '',
  pg_usage_pre16_no_scan_dates: '',
  pg_usage_unavailable: '',
  mysql_usage_update_time_caveat: '',
  mysql_usage_perf_schema_off: '# En my.cnf / my.ini ([mysqld]):\nperformance_schema = ON',
  mysql_usage_table_io_unavailable: "GRANT SELECT ON performance_schema.table_io_waits_summary_by_table TO '{mysql_role}'@'%';",
  mysql_usage_table_cap_reached: '',
  mysql_usage_unavailable: '',
}

const quoteIdent = (s: string) => (/^[a-z_][a-z0-9_]*$/.test(s) ? s : `"${s.replace(/"/g, '""')}"`)
const escapeMySQLString = (s: string) => s.replaceAll("'", "''")

export function parseActivityNotes(notes: string[] | null | undefined, role: string): ActivityNote[] {
  const safeRole = role || 'tejonmap_ro'
  return (notes ?? []).map((raw) => {
    const [code = '', param = ''] = raw.split('|')
    const sql = (NOTE_FIX[code] ?? '')
      .replaceAll('{db}', quoteIdent(param || 'postgres'))
      .replaceAll('{role}', quoteIdent(role || 'scan_account'))
      .replaceAll('{mysql_role}', escapeMySQLString(safeRole))
    return { code, param, sql }
  })
}

// The backend sends failed | succeeded | retry | canceled | running.
export function statusLabel(status: string, t: Translate): string {
  return t(`activity.status.${status}` as MessageKey)
}
