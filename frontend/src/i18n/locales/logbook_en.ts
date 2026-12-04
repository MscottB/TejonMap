import type { logbookEs } from './logbook_es'

type LogbookKey = keyof typeof logbookEs

export const logbookEn: Record<LogbookKey, string> = {
  // Reorganized sidebar sections & new Logbook tab
  'nav.sectionCatalog': 'Catalog',
  'nav.sectionKnowledge': 'Knowledge & AI',
  'nav.sectionSettings': 'Settings & Security',
  'nav.logbook': 'Logbook',

  // Help modal additions
  'help.sectionLogbookTitle': '7. Catalog Logbook & Ask AI',
  'help.sectionLogbookBody':
    'Document what each server, database, table, and column is for, declare manual cross-system dependencies, and ask your configured AI provider using the selected scope or FTS5 Smart Context. Suggested SQL blocks open only as a read-only query draft and never auto-run.',
  'help.sectionQueriesTitle': '8. Read-Only (RO) Query Library',
  'help.sectionQueriesBody':
    'Store reusable SELECT / WITH / SHOW queries organized by folder and server. Live runs require a write-free pre-flight audit (blocked on AMBER and unaudited servers), pass the best-effort ReadOnlyGuard lexical filter, and run inside READ ONLY (PostgreSQL) or forced-ROLLBACK (SQL Server) transactions.',

  // Cross-view links
  'explorer.openInLogbookBtn': 'Open in logbook',
  'servers.openInLogbookBtn': 'Logbook',
  'servers.descriptionLabel': 'Note:',

  // Bitácora workspace
  'logbook.title': 'Catalog Logbook & Ask AI',
  'logbook.subtitle':
    'Describe servers, databases, tables, and columns to recognize them at a glance, declare manual dependencies, and ask AI with that knowledge.',
  'logbook.treeTitle': 'Catalog structure',
  'logbook.treeSearchPlaceholder': 'Filter server, database, table, SP, or column...',
  'logbook.filterWithoutDesc': 'Without description',
  'logbook.filterWithDeps': 'With dependencies',
  'logbook.filterMarkerLabel': 'Marker',
  'logbook.filterMarkerAll': 'All',
  'logbook.filterMarkerAny': 'With any marker',
  'logbook.emptyTree': 'No servers or catalog entries match the active filters.',
  'logbook.loadingTree': 'Loading catalog...',
  'logbook.loadingDbCatalog': 'Loading tables and SPs...',
  'logbook.emptyDbCatalog': 'No cataloged tables or routines in this database (verify it has been scanned).',
  'logbook.loadingColumns': 'Loading columns...',
  'logbook.emptyColumns': 'No columns loaded for this object.',
  'logbook.objectsSection': 'Tables & views ({count})',
  'logbook.routinesSection': 'SPs, functions & triggers ({count})',
  'logbook.selectNodePrompt': 'Select a server, database, table, SP, or column on the left to view or edit its logbook entry.',
  'logbook.nodeKind_server': 'Server',
  'logbook.nodeKind_database': 'Database',
  'logbook.nodeKind_object': 'Object',
  'logbook.nodeKind_routine': 'SP / Routine',
  'logbook.nodeKind_column': 'Column',
  'logbook.routineDefinitionTitle': 'Routine / SP definition (read-only)',
  'logbook.routineEncryptedNotice': 'Definition is encrypted on source server (WITH ENCRYPTION).',
  'logbook.hasDescBadge': 'Described',
  'logbook.depsCountBadge': '{count} dep.',
  'logbook.canonicalKeyLabel': 'Canonical key:',
  'logbook.columnMetaTitle': 'Column technical metadata',
  'logbook.tableColumnsTitle': 'Columns & types ({count})',
  'logbook.typeLabel': 'Type',
  'logbook.nullableLabel': 'Nullability',
  'logbook.defaultLabel': 'Default',
  'logbook.rulesLabel': 'Rules / CHECK / ENUM',
  'logbook.nativeDescLabel': 'Native description',

  // Description editor & AI drafts
  'logbook.descTitle': 'Description / Purpose',
  'logbook.descHint':
    'Stored encrypted in local SQLite and included in AI Context exports, Smart Context FTS5, and Team Bundles.',
  'logbook.descPlaceholder': 'Explain what this entity stores, how to recognize it, or which business rules apply...',
  'logbook.saveDescBtn': 'Save description',
  'logbook.savingDescBtn': 'Saving...',
  'logbook.descSavedNotice': 'Description saved to logbook.',
  'logbook.draftsTitle': 'AI-suggested drafts',
  'logbook.acceptDraftBtn': 'Accept as human note',
  'logbook.discardDraftBtn': 'Discard',
  'logbook.draftAcceptedNotice': 'AI draft promoted to human annotation.',
  'logbook.draftDiscardedNotice': 'AI draft discarded.',

  // Declared dependencies
  'logbook.depsTitle': 'Depends on (declared dependencies)',
  'logbook.depsNotApplicable': 'Dependencies can be declared at database, object, or column level.',
  'logbook.depsEmpty': 'No declared dependencies recorded for this entity yet.',
  'logbook.depTargetTypeLabel': 'Target type',
  'logbook.depTargetCatalog': 'Search catalog',
  'logbook.depTargetExternal': 'External system (free text)',
  'logbook.depSearchPlaceholder': 'Search table, column, or database in catalog...',
  'logbook.depSearchBtn': 'Search target',
  'logbook.depSelectTargetPlaceholder': 'Select a catalog target...',
  'logbook.depExternalPlaceholder': 'E.g., SAP ERP, Nightly FTP feed, Billing API...',
  'logbook.depNotesPlaceholder': 'Describe why it depends on this target or how data flows...',
  'logbook.addDepBtn': 'Add dependency',
  'logbook.addingDepBtn': 'Saving...',
  'logbook.depSavedNotice': 'Declared dependency saved.',
  'logbook.depDeletedNotice': 'Declared dependency removed.',
  'logbook.deleteDepAria': 'Delete dependency on {target}',
  'logbook.deleteDepTitle': 'Delete declared dependency',
  'logbook.deleteDepBody': 'Remove declared dependency on "{target}"?',
  'logbook.deleteDepConfirmBtn': 'Delete dependency',
  'logbook.detectedFksTitle': 'Detected foreign keys (read-only)',
  'logbook.detectedFksEmpty': 'No outgoing foreign keys detected for this table.',

  // Ask AI panel
  'logbook.askTitle': 'Ask AI about this context',
  'logbook.askSubtitle':
    'Uses your logbook descriptions, declared dependencies, and schema without persisting questions or answers to disk.',
  'logbook.askScopeNode': 'Current scope: {scope}',
  'logbook.askScopeGlobal': 'Current scope: Full catalog (automatic FTS5 search)',
  'logbook.askRedactHostsLabel': 'Anonymize hosts and server names before sending to AI',
  'logbook.askPlaceholder': 'E.g., Which tables and dependencies cover daily billing, and what read-only SELECT query would retrieve it?',
  'logbook.askBtn': 'Ask AI',
  'logbook.askingBtn': 'Asking...',
  'logbook.askDisabledHint': 'Direct AI inference (BYOK) is currently disabled in AI Settings.',
  'logbook.askOpenSettingsBtn': 'Open AI Settings',
  'logbook.askAnswerTitle': 'AI Answer',
  'logbook.askOpenAsQueryBtn': 'Open as RO query',
  'logbook.askTruncatedNotice': 'Context payload was truncated to fit the configured maximum size limit.',
  'logbook.askUsedTitle': 'Entities included in context ({count}):',
  'logbook.askPrivacyBar': 'Destination: {host} · 0 data rows · Hosts anonymized: {anon}',
  'logbook.askAdHocPolicyBanner':
    'IT policy active: live ad-hoc SQL query execution is disabled; "Open as RO query" is locked.',
  'logbook.askRemotePolicyBanner':
    'IT policy active: configured AI provider ({host}) is remote and blocked. Configure a local loopback endpoint.',
  'logbook.askRedactionPolicyBanner':
    'IT policy active: anonymization of hosts and server names is mandatory.',
}
