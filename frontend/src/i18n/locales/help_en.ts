import type { helpEs } from './help_es'

export const helpEn: Record<keyof typeof helpEs, string> = {
  'helpCenter.eyebrow': 'OFFLINE DOCUMENTATION · HELP CENTER',
  'helpCenter.title': 'TejonMap Help Center',
  'helpCenter.subtitle':
    'Complete guide to installing, auditing, mapping, documenting, and sharing database architecture in strict read-only mode.',
  'helpCenter.searchPlaceholder':
    'Search modules, processes, terms (e.g. tejonmap_ro, AMBER, Graph-RAG, DPAPI, bundle)…',
  'helpCenter.searchClear': 'Clear search',
  'helpCenter.searchResults': '{count} matching items',
  'helpCenter.searchEmpty': 'No help sections matched "{query}".',
  'helpCenter.tocTitle': 'Quick index',
  'helpCenter.tocStart': 'Getting started',
  'helpCenter.tocCapabilities': 'What it can do and what to consider',
  'helpCenter.tocModules': 'Modules (12 guides)',
  'helpCenter.tocProcesses': 'Step-by-step processes',
  'helpCenter.tocGlossary': 'A–Z Glossary',
  'helpCenter.tocShortcuts': 'Keyboard shortcuts',
  'helpCenter.tocTroubleshooting': 'Troubleshooting',
  'helpCenter.openModuleBtn': 'Open module',
  'helpCenter.zoomHint': 'Click to enlarge screenshot',
  'helpCenter.lightboxClose': 'Close enlarged view',
  'helpCenter.lightboxAria': 'Enlarged screenshot preview',
  'helpCenter.glossaryAll': 'All',
  'helpCenter.glossaryFilterLabel': 'Filter glossary by letter',

  // Task index
  'helpCenter.tasks.title': 'What do you want to do?',
  'helpCenter.tasks.lead': 'Pick a task and jump straight to the steps.',
  'helpCenter.tasks.groupStart': 'Get started and document',
  'helpCenter.tasks.groupFind': 'Find out and review',
  'helpCenter.tasks.t1': 'Connect and scan my first server',
  'helpCenter.tasks.t2': 'Learn what the app can do and what it needs',
  'helpCenter.tasks.t3': 'Document a table or a procedure',
  'helpCenter.tasks.t4': 'Run a query with no risk of changing data',
  'helpCenter.tasks.t5': 'Prepare context for my AI assistant',
  'helpCenter.tasks.t6': 'Share my catalog with a colleague',
  'helpCenter.tasks.t7': 'See what builds a table and what it feeds',
  'helpCenter.tasks.t8': 'See which jobs fail and how often procedures run',
  'helpCenter.tasks.t9': 'See who has access to a table, view, or procedure',
  'helpCenter.tasks.t10': 'See a whole database on the map',
  'helpCenter.tasks.t11': 'Find one account among thousands',
  'helpCenter.tasks.t14': 'Freeze a baseline and compare changes (or cross-check DEV vs. PROD)',
  'helpCenter.tasks.t15': 'Trace a multi-hop SQL cascade and domino effect (triggers, SPs, and tables)',
  'helpCenter.tasks.t16': 'Rule out unused DBs and identify a database from source code',
  'helpCenter.tasks.t17': 'Categorize which DBs, tables, SPs, and accounts each application or service uses',
  'helpCenter.tasks.t18': 'Build and save an executive or technical report (HTML, CSV, and Markdown)',
  'helpCenter.tasks.t12': 'Understand a technical term',
  'helpCenter.tasks.t13': 'Fix a common problem',

  // Getting started
  'helpCenter.start.title': 'Getting started',
  'helpCenter.start.lead':
    'TejonMap runs 100% locally on Windows 10/11 (x64) with no mandatory cloud. Your entire catalog is stored encrypted locally and the app never executes write statements against your servers.',
  'helpCenter.start.card1Title': '1. Installation & local data',
  'helpCenter.start.card1Body':
    'The official installer places the binary per-user in %LOCALAPPDATA%\\Programs\\TejonMap with no admin rights required. Your encrypted SQLite catalog and logbook live in %APPDATA%\\TejonMap and stay intact across updates.',
  'helpCenter.start.card2Title': '2. AS-IS notice & encrypted vault',
  'helpCenter.start.card2Body':
    'On first launch you accept the AS-IS usage notice and may enable an optional Master Passphrase (Argon2id + AES-256-GCM). Without a passphrase credentials use Windows DPAPI; when enabled, saved server passwords and AI API keys are encrypted inside the local vault and removed from Windows Credential Manager.',
  'helpCenter.start.card3Title': '3. Dedicated tejonmap_ro account',
  'helpCenter.start.card3Body':
    'We recommend creating a dedicated read-only login (such as tejonmap_ro) with VIEW ANY DEFINITION on SQL Server, pg_read_all_stats on PostgreSQL, or SELECT, SHOW VIEW, and PROCESS on MySQL/MariaDB. Generate the ready-to-run SQL script directly from Servers.',
  'helpCenter.start.card4Title': '4. Verified updates',
  'helpCenter.start.card4Body':
    'TejonMap checks GitHub Releases for new versions and verifies both the Ed25519 digital signature (against the embedded official public key) and the SHA-256 checksum before launching the installer, cleaning up temporary files automatically.',

  // Capabilities and considerations
  'helpCenter.caps.title': 'What it can do and what to consider',
  'helpCenter.caps.lead': 'One row per capability: what it does, whether it works on SQL Server, PostgreSQL, and MySQL / MariaDB, and what it needs or where its limits are.',
  'helpCenter.caps.colCap': 'Capability and what it does',
  'helpCenter.caps.colSql': 'SQL Server',
  'helpCenter.caps.colPg': 'PostgreSQL',
  'helpCenter.caps.colMysql': 'MySQL / MariaDB',
  'helpCenter.caps.colLimits': 'What it needs / limits',
  'helpCenter.caps.yes': 'Yes',
  'helpCenter.caps.na': 'Not engine-specific',
  'helpCenter.caps.scan.name': 'Scan and security audit',
  'helpCenter.caps.scan.what': 'Reads the structure of your servers and stores it on your computer. It never writes to them.',
  'helpCenter.caps.scan.limits': 'A dedicated read-only account is recommended. Before scanning, the app audits the account and marks it green, amber, or red. Everything is read-only on the scanned servers. The catalog is stored encrypted on your computer.',
  'helpCenter.caps.map.name': 'Architecture Map & SQL Cascade',
  'helpCenter.caps.map.what': 'Draws how servers, databases, and tables connect in 3 levels, plus the SQL Cascade mode to visualize multi-hop trigger, SP, and table chains.',
  'helpCenter.caps.map.limits': 'Level 3 (Focused ER) has the tabs "Diagram", "FK Relations", and "Impact". The "SQL Cascade" mode draws trigger firings, SP calls, and table writes/reads with a side inspector and direct export to the AI Context Builder. Limit: on very large databases the ER diagram draws only the most connected tables and says so; the FK relations table lists them all.',
  'helpCenter.caps.explorer.name': 'Explorer, permissions & DB Matcher',
  'helpCenter.caps.explorer.what': 'Searches objects, columns (showing server, DB, and data type), and routines; includes the "Dual Permission Lens" and "Identify DB from code".',
  'helpCenter.caps.explorer.limits': 'Runs 100% offline over the encrypted local catalog. "Identify DB from code" lets you paste multiple table/column/SP identifiers and ranks candidate databases by coverage, exact column types, and last-use dates.',
  'helpCenter.caps.lineage.name': 'Lineage & Multi-Hop SQL Cascade',
  'helpCenter.caps.lineage.what': 'Shows which procedures, functions, and triggers write or read a table and traces the full domino-effect chain (up to 6 hops).',
  'helpCenter.caps.lineage.sql': 'Yes. Follows triggers, SP-to-SP calls, and references to other databases on the same server.',
  'helpCenter.caps.lineage.pg': 'Yes, within the same database (triggers, PL/pgSQL $function$ blocks, procedures, and exact case sensitivity for double-quoted identifiers).',
  'helpCenter.caps.lineage.mysql': 'Yes. Follows triggers, routines, cross-database references on the same server (other_db.table), and scheduled events.',
  'helpCenter.caps.lineage.limits': 'Statically deduced from scanned routine bodies (including updatable CTEs, MERGE, SELECT/OUTPUT INTO, SET NOCOUNT ON, accented identifiers, escaped quotes, and multi-table MySQL UPDATE ... JOIN). Flags cycles and warns about dynamic SQL (EXEC/EXECUTE) or encrypted routines; does not trace external app/ETL loads.',
  'helpCenter.caps.activity.name': 'Server activity, last use & inactivity',
  'helpCenter.caps.activity.what': 'Shows routine frequency, scheduled jobs, and restart-resilient last-use/inactivity verdicts (DML/DDL) by DB and table.',
  'helpCenter.caps.activity.sql': 'Yes. Frequency and DML dates (sys.dm_db_index_usage_stats) need VIEW SERVER STATE; DDL dates come from sys.objects; SQL Agent jobs need SELECT on msdb. Preserves latest timestamps across restarts.',
  'helpCenter.caps.activity.pg': 'Yes. DML counters from pg_stat_database / pg_stat_user_tables (last scan timestamps on PostgreSQL 16+ and scan-to-scan counter deltas on older versions); PostgreSQL does not store DDL timestamps in catalogs. Frequency uses track_functions and jobs use pg_cron.',
  'helpCenter.caps.activity.mysql': 'Yes. CREATE_TIME/UPDATE_TIME/LAST_ALTERED from information_schema and table read/write counters from performance_schema (when enabled), detecting activity via scan-to-scan deltas. Events from information_schema.EVENTS.',
  'helpCenter.caps.activity.limits': '100% read-only (0 business rows read). Classifies each DB as Active, Idle · Nd, Activity seen, Short window, or No data while flagging restarts and inbound references before decommissioning.',
  'helpCenter.caps.sizing.name': 'Estimated storage (databases, tables & columns)',
  'helpCenter.caps.sizing.what': 'Estimates storage in KB, MB, GB, or TB for migration and port planning strictly from metadata (0 rows read).',
  'helpCenter.caps.sizing.sql': 'Yes. Uses true used and unused space (sys.master_files and sys.allocation_units), avoiding index double-counting and including indexed views.',
  'helpCenter.caps.sizing.pg': 'Yes. Uses pg_database_size, pg_total_relation_size (TOAST separated from page maps), multi-level partitions, and non-null weighted pg_stats.avg_width.',
  'helpCenter.caps.sizing.mysql': 'Yes. Uses information_schema.TABLES including system-versioned tables and avoids multiplying shared free space when innodb_file_per_table is off.',
  'helpCenter.caps.sizing.limits': 'Retains 4 decimals (~0.1 KB), refreshes on normal scans without false diffs, preserves prior sizes on low-impact scans, and excludes non-visible DBs from totals. Exports UTF-8 BOM CSV honoring host redaction.',
  'helpCenter.caps.access.name': 'Access & Accounts',
  'helpCenter.caps.access.what': 'Lists accounts, roles, access level, and custody (who is responsible for each account). The "By object" mode shows who can access a given table, view, or procedure.',
  'helpCenter.caps.access.pg': 'Yes. Includes object owners (acldefault), schema USAGE (object/routine grants without USAGE do not count), schema CREATE as write, and warnings for powerful roles assumable via SET ROLE (NOINHERIT or set=true).',
  'helpCenter.caps.access.mysql': 'Yes. Lists user@host accounts, roles (including MySQL 8 mandatory_roles), partial revokes (partial_revokes), and "By object" mode. Viewing other accounts requires SELECT on mysql.* (without it, only the connected account is shown).',
  'helpCenter.caps.access.limits': 'Filters for large lists: search, type, role, only with active sessions, sort, and "Clear filters". Filtering or exporting by a database displays that database\'s effective access level. "By object" separates direct grants, via role, schema/DB grants, SQL Server guest (when CONNECT is enabled), owners, and DENY (excluding grants overridden by DENY or DENY CONNECT SQL).',
  'helpCenter.caps.logbook.name': 'Logbook',
  'helpCenter.caps.logbook.what': 'Keeps descriptions, markers, application label, and dependencies for each object.',
  'helpCenter.caps.logbook.sql': 'Yes. Indexed views are shown as plain views.',
  'helpCenter.caps.logbook.pg': 'Yes. Materialized views carry the "MAT" badge.',
  'helpCenter.caps.logbook.limits': 'The catalog tree lists "Tables" and "Views" separately. Every object and routine has a "Who has access" section.',
  'helpCenter.caps.history.name': 'History & Drift (Baselines & Diff)',
  'helpCenter.caps.history.what': 'Freezes immutable metadata snapshots (0 rows), flags breaking changes, and compares environments like DEV vs. PROD.',
  'helpCenter.caps.history.limits': '100% local and encrypted (gzip + AES-256-GCM). Survives catalog rescans or server deletions. Views are compared by SQL definition hash (not line-by-line) and legacy baselines without a stored hash display a notice. Exports to Markdown, standalone HTML, JSON, or AI Context Builder, and optionally travels in .tejonmap bundles (SHA-256 deduplicated).',
  'helpCenter.caps.applications.name': 'Applications & Services',
  'helpCenter.caps.applications.what': 'Maps which databases, tables, views, routines, accounts, and external services belong to each application or platform, suggests assets offline from notes/custody/sessions, and highlights shared assets and unmapped databases.',
  'helpCenter.caps.applications.limits': '100% offline and encrypted at rest. Asset references use stable canonical keys that survive rescans and automatically remap when importing .tejonmap team bundles.',
  'helpCenter.caps.reports.name': 'Executive & technical reports',
  'helpCenter.caps.reports.what': 'Generates 100% offline HTML (with optional logo), per-table CSV, and Markdown reports from quick templates or saved presets.',
  'helpCenter.caps.reports.limits': 'Combined scope (servers, exact databases, application, or bookmark group), separate connection and activity columns, configurable cleanup criteria, access risks, and failing scheduled tasks. Redacts known secret patterns and anonymizes hosts, IPs, and accounts on demand or under IT policy.',
  'helpCenter.caps.queries.name': 'SQL Queries',
  'helpCenter.caps.queries.what': 'Runs strictly read-only queries.',
  'helpCenter.caps.queries.sql': 'Yes. Accepts local variables (DECLARE @x / SET @x) before the SELECT.',
  'helpCenter.caps.queries.pg': 'Yes. No DECLARE / SET variables.',
  'helpCenter.caps.queries.mysql': 'Yes. No DECLARE / SET variables.',
  'helpCenter.caps.queries.limits': 'Row limit up to 10,000. A rejected query says whether the Read-Only Shield blocked it or the server returned an error.',
  'helpCenter.caps.context.name': 'AI Context Builder',
  'helpCenter.caps.context.what': 'Packages schemas, FKs, inferred/virtual relationships, routines (full or compact summary), business rules, and notes into Compact M-Schema, Markdown, JSON, or Mermaid.',
  'helpCenter.caps.context.limits': 'With 0 data rows and 0 passwords; hosts are anonymized and secrets redacted even inside custom goals/rules. Includes 1-click recipes, Health Strip, ~tok weights, and 1/N split copy.',
  'helpCenter.caps.bundles.name': 'Team Bundles (.tejonmap) and workspaces',
  'helpCenter.caps.bundles.what': 'Shares catalogs, maps, notes, and queries in encrypted .tejonmap files and keeps teams or clients apart in workspaces.',
  'helpCenter.caps.bundles.limits': 'No passwords or API keys. On import you choose a separate workspace or merge into the current one.',
  'helpCenter.caps.updates.name': 'Updates and IT governance',
  'helpCenter.caps.updates.what': 'Checks for new versions (always displaying published GitHub release notes, even when the API is temporarily rate-limited) and verifies the Ed25519 digital signature and SHA-256 checksum before installing. Supports corporate IT policies.',
  'helpCenter.caps.updates.limits': 'An IT policy can enforce strict TLS, block AMBER overrides, or pause AI and updates.',

  // Modules section header
  'helpCenter.modules.title': 'Visual module guide',
  'helpCenter.modules.lead':
    'Each view in TejonMap covers a specific stage of discovery, documentation, and team collaboration. Click any screenshot to inspect it full screen.',

  // 8 Module Guides
  'helpCenter.mod.servers.title': '1. Servers & Security',
  'helpCenter.mod.servers.badge': 'RO Firewall · Traffic Light',
  'helpCenter.mod.servers.summary':
    'Register SQL Server (2008 R2–2022), PostgreSQL (9.5–17), MySQL (5.7–8.4), and MariaDB (10.6–11) instances, run the read-only privilege audit before scanning, and inspect the tamper-evident audit log.',
  'helpCenter.mod.servers.b1':
    'Compliance traffic light: GREEN (strict RO account, ready to scan), AMBER (elevated privileges: requires timed/session override with reason and optional ticket), or RED (sysadmin/superuser: blocked by design).',
  'helpCenter.mod.servers.b2':
    'tejonmap_ro script generator: copy the minimal DDL needed for SQL Server or PostgreSQL straight from each server card.',
  'helpCenter.mod.servers.b3':
    'Safe catalog scanning with live progress, instant cancellation, SHA-256 hash-chained audit log, a visible "Select DBs" button, one-click retry for databases with errors or warnings from the last scan, and lock-free SQL Server permission reads.',
  'helpCenter.mod.servers.b4': 'Paging, filters, and sorting in Servers, Explorer, Access & Accounts, and the AI Context Builder so hundreds of servers, databases, and tables stay manageable.',
  'helpCenter.mod.servers.b5': 'When to run a full scan (or selective retry): "Skip unchanged databases (incremental)" speeds up routine re-scans; uncheck it under "Select DBs" after granting new privileges (such as VIEW SERVER STATE or msdb), or use "Retry failed DBs" / "Failed only" to re-scan only pending databases while preserving the rest of the catalog.',
  'helpCenter.mod.servers.caption':
    'Servers & Security view showing GREEN audited instances, traffic-light filters, and tejonmap_ro script access.',

  'helpCenter.mod.map.title': '2. Architecture Map',
  'helpCenter.mod.map.badge': 'Topology · 3 levels · SQL Cascade',
  'helpCenter.mod.map.summary':
    'Visualize how servers, databases, and tables connect through Linked Servers, FDW, foreign keys, manual links, and the interactive SQL Cascade mode for multi-hop domino effects.',
  'helpCenter.mod.map.b1':
    'Multi-level zoom: Level 1 (Servers & external links), Level 2 (Databases), and Level 3 (Tables, views, and foreign keys).',
  'helpCenter.mod.map.b2':
    'Clearly distinguishes engine-discovered connections (solid lines) from manually documented links (dashed lines).',
  'helpCenter.mod.map.b3':
    'Export diagrams or send key nodes straight to the AI Context Builder.',
  'helpCenter.mod.map.b4': 'On Level 3 (Focused ER) you can see a whole database with "Show whole database" or only the tables you check, and switch between the "Diagram", "FK Relations", and "Impact" tabs. A status line says whether you see the whole database or a part.',
  'helpCenter.mod.map.b5': 'Quick peek (pop-up): right-click any table, view, or routine in the Architecture Map or SQL Cascade to inspect columns, relationships, access, and SQL source without losing your zoom or viewport.',
  'helpCenter.mod.map.b6': 'Export PNG & SVG: save the full diagram (Levels 1–3 and SQL Cascade) without clipping from the canvas toolbar; SVG is recommended for very large diagrams to keep text razor-sharp.',
  'helpCenter.mod.map.b7': 'Enriched database lists & clean default filters: both "Open database" and the Graph Inspector show operational status, colored marker dots, linked applications, and description indicators (marked first). Unmapped external nodes, active session bridges, and hide-isolated-nodes start unchecked with colored availability count badges whenever data exists.',
  'helpCenter.mod.map.caption':
    'Interactive topology map displaying SQL Server, PostgreSQL, and cross-engine relationships.',

  'helpCenter.mod.explorer.title': '3. Explorer & Permissions',
  'helpCenter.mod.explorer.badge': 'Schema · Access matrix',
  'helpCenter.mod.explorer.summary':
    'Inspect tables, columns, data types, primary/foreign keys, stored procedures, and the effective permission matrix by principal or by target object.',
  'helpCenter.mod.explorer.b1':
    'Instant offline search in "Contains" or "Exact word" mode across object names, columns, SQL routine definitions, and notes, plus a quick database list showing operational status, linked applications, and description indicators.',
  'helpCenter.mod.explorer.b2':
    'Impact analysis and column tracing: find every routine that reads or writes a table, or click "Trace" on any column (such as a numeric ID) to locate its likely lookup/origin table (declared FK, matching PK, similar table name, or JOIN in SPs), sibling tables sharing the column, and referencing routines.',
  'helpCenter.mod.explorer.b3':
    'Privilege auditing: answer "What can this login access?" or "Who can access this table?" including inherited roles.',
  'helpCenter.mod.explorer.b4': 'Lineage & Multi-Hop Cascade: trace chained triggers, stored procedures, and table writes/reads (domino effect), open the graph in the Map, or send it to the AI Context Builder.',
  'helpCenter.mod.explorer.b5': 'Activity, inactivity, sizing & DB Matcher: review restart-resilient last use (sortable by "Longest unused"), estimate DB, table, and heavy-column weight (4 decimals, no double counting, TOAST/partitions, UTF-8 BOM CSV; 0 rows read), or paste source identifiers to find the exact database.',
  'helpCenter.mod.explorer.b6': 'Bookmark groups: organize favorites into named groups, filter by group, move items between folders, or rename entire groups straight from the bookmarks panel.',
  'helpCenter.mod.explorer.b7': 'Grouped permissions: in the Permission Lens, switch between grouped categories (DENY blocks always visible, Admin, Write, Execute, Read-only, Basic) and the detailed table view.',
  'helpCenter.mod.explorer.caption':
    'Catalog Explorer showing column inspection, relationships, and effective permissions tab.',

  'helpCenter.mod.logbook.title': '4. Knowledge Logbook',
  'helpCenter.mod.logbook.badge': 'Notes · Bookmarks · RAG',
  'helpCenter.mod.logbook.summary':
    'Centralize institutional knowledge: document business purpose, tag critical objects, declare logical dependencies, and ask AI-assisted questions.',
  'helpCenter.mod.logbook.b1':
    'Documentation coverage per database with clear separation between human-verified notes and AI-generated drafts.',
  'helpCenter.mod.logbook.b2':
    'Importance markers (Critical, Important, Review, Deprecated), favorites, groups, and tags.',
  'helpCenter.mod.logbook.b3':
    'Manual cross-system dependencies (e.g. "Orders feeds Invoices") automatically included in AI Context exports.',
  'helpCenter.mod.logbook.b4': 'Catalog ordered with favorites and marked items first (or alphabetically), plus a free-text application label shown in parentheses next to a server, database, or table name, e.g. ContabilidadDB (Facturación ERP).',
  'helpCenter.mod.logbook.b5': 'Faster descriptions: Ctrl+Enter saves, and one mode lets you describe all the columns of a table in one pass.',
  'helpCenter.mod.logbook.b6': 'The catalog tree lists "Tables" and "Views" separately (on PostgreSQL, materialized views carry the "MAT" badge) and every object or routine has a "Who has access" section.',
  'helpCenter.mod.logbook.b7': 'Applications linked from Logbook: link existing applications or create new ones directly in the inspector panel as a single source of truth synced with Applications & Services.',
  'helpCenter.mod.logbook.b8': 'Label conversion: promote a legacy short label into a formal application in one click, or use the "Unify now" banner to migrate older labels without losing roles or notes.',
  'helpCenter.mod.logbook.b9': 'Sizing & inactivity in Logbook: tree and inspector show estimated storage (heaviest-tables ranking with proportional bars), restart-resilient last use, and "Size ↓" or "Longest unused" sorting.',
  'helpCenter.mod.logbook.caption':
    'Catalog Logbook showing database documentation coverage, note editor, and importance markers.',

  'helpCenter.mod.queries.title': '5. SQL Queries',
  'helpCenter.mod.queries.badge': 'AST Guard · Streaming Export',
  'helpCenter.mod.queries.summary':
    'Reusable SQL query library with a 4-layer protected runner: only SELECT/WITH statements (plus, on SQL Server, local variables with DECLARE/SET before the SELECT) run inside READ ONLY transactions with strict row limits and timeouts.',
  'helpCenter.mod.queries.b1':
    'Preventive AST Guard: rejects INSERT, UPDATE, DELETE, DROP, ALTER, EXEC, or multi-statement batches before anything reaches the server.',
  'helpCenter.mod.queries.b2':
    'Organize queries by group, tags, favorites, and recommended account, or import/export them as JSON.',
  'helpCenter.mod.queries.b3':
    'Stream results to CSV, TSV, JSON, or Markdown while selecting the exact columns you need.',
  'helpCenter.mod.queries.b4': 'When a query is rejected, the message says whether TejonMap\'s Read-Only Shield blocked it (and why) or the database server returned an error (credential permissions, syntax, or timeout).',
  'helpCenter.mod.queries.b5': 'Row limit selectable up to 10,000 and a database picker that shows each database\'s application label, status, and markers, with marked databases first.',
  'helpCenter.mod.queries.caption':
    'SQL Queries (read-only) view with saved library, protected SQL editor, and result grid.',

  'helpCenter.mod.context.title': '6. AI Context Builder',
  'helpCenter.mod.context.badge': 'Graph-RAG · M-Schema · Privacy',
  'helpCenter.mod.context.summary':
    'Package exact schemas, FKs, inferred/virtual relationships, routines, and notes into Compact M-Schema, Markdown, JSON, or Mermaid ready for any AI assistant with 0 data rows and 0 passwords.',
  'helpCenter.mod.context.b1':
    'AI Suggest (SQLite Graph-RAG): search by description or in "Paste SQL or code" mode, pick individual hits with selective checkboxes, share a unified token budget (4k–128k), and filter databases by name, status, or marker.',
  'helpCenter.mod.context.b2':
    'Detected relations (ideal for DBs with few or zero FKs): discovers real links from JOINs in SPs/views/queries, shared PKs, and key-name matches; filter by FK Parents, FK Children, Inferred/JOIN, or From SPs, add missing SP tables in 1 click, confirm persistent virtual relations, or dismiss false positives.',
  'helpCenter.mod.context.b3':
    'Token savings & dialect fidelity: Compact M-Schema format, automatic SQL dialect rules + engine version + collation, SP compression ("Compact summary" vs "Full SQL body"), and a Context Health Strip with per-item ~tok weights and quick removal.',
  'helpCenter.mod.context.b4':
    '1-click Recipes, Goal/Rules & Apps: apply quick recipes (Safe SQL, Debug SP, Understand model, Review permissions), add your AI question and business rules (or import an application’s assets and domain notes from the Catalog Apps tab), and use automatic multi-part copy (Part 1/N) when exceeding the budget.',
  'helpCenter.mod.context.b5':
    'Verifiable privacy: host anonymization enabled by default (<SERVER_01>), automatic scrubbing of secrets/hosts even inside custom goals and business rules, 0 rows and 0 passwords guaranteed, plus optional BYOK AI inference.',
  'helpCenter.mod.context.b6':
    'Reusable presets preserving output format, SP mode, inferred relations, token budget, goal, and domain business rules.',
  'helpCenter.mod.context.caption':
    'AI Context Builder with Graph-RAG search, object basket, and anonymized Markdown preview.',

  'helpCenter.mod.bundles.title': '7. Team Bundles & Workspaces',
  'helpCenter.mod.bundles.badge': '.tejonmap · Multi-workspace',
  'helpCenter.mod.bundles.summary':
    'Share catalogs, maps, notes, and queries across your team using encrypted .tejonmap files (AES-256-GCM + Argon2id) that never contain passwords or API keys.',
  'helpCenter.mod.bundles.b1':
    'Safe import with diff preview, SHA-256 verification, and anti-downgrade protection.',
  'helpCenter.mod.bundles.b2':
    'Two import modes: create a Separate Workspace (leaving local servers untouched and warning if Logbook notes are unsaved) or merge into your current workspace while preserving local linked servers, job steps, metadata keys, and dependency notes when omitted or empty in the bundle.',
  'helpCenter.mod.bundles.b3':
    'Switch workspaces from the top sidebar selector to review catalogs from different clients or teams.',
  'helpCenter.mod.bundles.caption':
    'Team Bundle modal for exporting and importing encrypted .tejonmap packages.',

  'helpCenter.mod.updates.title': '8. Updates & IT Governance',
  'helpCenter.mod.updates.badge': 'Ed25519 · SHA-256 · IT Policies',
  'helpCenter.mod.updates.summary':
    'Keep TejonMap up to date with Ed25519 + SHA-256 cryptographic installer verification and optional corporate IT security policies on Windows.',
  'helpCenter.mod.updates.b1':
    'Automatic or manual checks against GitHub Releases displaying curated bilingual release notes.',
  'helpCenter.mod.updates.b2':
    'Official download with mandatory Ed25519 digital signature verification (SHA256SUMS.txt.sig against the embedded official public key) and SHA-256 checksum validation before launching the updater, with automatic temp cleanup.',
  'helpCenter.mod.updates.b3':
    'Corporate IT policy support (GPO/JSON): enforce strict TLS, block AMBER overrides, disable remote AI, or pause update checks.',
  'helpCenter.mod.updates.caption':
    'Updates modal showing an available release, curated release notes, and verified update action.',

  'helpCenter.mod.access.title': '9. Access & Accounts',
  'helpCenter.mod.access.badge': 'Governance · Custody · By object',
  'helpCenter.mod.access.summary':
    'Audit who can access every server, database, table, view, or procedure across SQL Server, PostgreSQL, MySQL, and MariaDB, and record encrypted custody ownership for each account.',
  'helpCenter.mod.access.b1':
    'Automatic access-level classification (Admin, Write, SP Execute, Read-only) with filters for inherited roles, active sessions, account type, and search across thousands of principals.',
  'helpCenter.mod.access.b2':
    '"By object" ("Who has access") mode showing exactly which accounts can reach any table, view, or routine (direct, via role, schema/DB grant, or DENY).',
  'helpCenter.mod.access.b3':
    'Encrypted custody and handover log (owner/team, area, ticket, grant date, purpose, and notes), shareable in .tejonmap team bundles with zero passwords.',
  'helpCenter.mod.access.b4':
    'Explicit visibility diagnostics with recommended least-privilege SQL whenever catalog permissions are missing, plus CSV and Markdown exports.',
  'helpCenter.mod.access.b5':
    'Dedicated "Accounts", "Roles", and "By object" tabs with total/filtered counters and a toggle to unify duplicate credentials while preserving the per-database breakdown.',
  'helpCenter.mod.access.caption':
    'Access & Accounts module showing account inventory, access levels, custody records, and permission details.',

  'helpCenter.mod.history.title': '10. History & Drift',
  'helpCenter.mod.history.badge': 'Baselines · Diff · DEV vs. PROD',
  'helpCenter.mod.history.summary':
    'Freeze immutable baselines of any database (tables, columns, FKs, routines, permissions, and notes; 0 data rows), compare them against live state, or cross-check two distinct databases.',
  'helpCenter.mod.history.b1':
    'Instant capture from the local catalog or focused read-only single-database re-scan right before freezing.',
  'helpCenter.mod.history.b2':
    'Automatic Breaking Changes classification (Breaking / Warning / Info), line-by-line routine SQL diff, and view SQL change detection via definition hash (with a notice when comparing legacy baselines without hashes), plus options to ignore whitespace, comments, schema names, or normalize each database name.',
  'helpCenter.mod.history.b3':
    'Export change reports to Markdown, standalone HTML, or JSON, or send an anonymized change brief straight to the AI Context Builder.',
  'helpCenter.mod.history.b4':
    'Baselines survive rescans and server deletions and can optionally be shared in .tejonmap bundles deduplicated by SHA-256.',
  'helpCenter.mod.history.caption':
    'History & Drift module with immutable baselines, read-only historical inspector, and change comparator.',
  'helpCenter.mod.applications.title': '11. Applications & Services',
  'helpCenter.mod.applications.badge': 'Portfolio · Multi-DB',
  'helpCenter.mod.applications.summary':
    'Group in one place every server, database, table, view, routine, account, and external system used by each application, platform, or service.',
  'helpCenter.mod.applications.b1':
    'Classify applications by type, environment, criticality, lifecycle, owner, repository, and tags, with sensitive metadata encrypted locally.',
  'helpCenter.mod.applications.b2':
    'Link multi-server assets with usage roles (owner, read/write, executes, authentication) using canonical keys that survive rescans.',
  'helpCenter.mod.applications.b3':
    '100% offline "Discover suggestions" tab proposes candidate DBs, tables, SPs, and accounts from catalog names, Logbook notes, account custody, and captured sessions.',
  'helpCenter.mod.applications.b4':
    '"Shared Assets & Coverage" view highlights shared blast radius (2+ apps), deduplicated estimated storage for migration planning, unmapped databases, sending the footprint to AI Context Builder, or exporting a Markdown sheet.',
  'helpCenter.mod.applications.caption':
    'Applications & Services module with multi-DB portfolio, offline suggestions, and shared-assets coverage matrix.',

  'helpCenter.mod.reports.title': '12. Reports',
  'helpCenter.mod.reports.badge': 'HTML · CSV · Markdown · Presets',
  'helpCenter.mod.reports.summary':
    'Build 100% offline executive and technical reports with quick templates, saved presets, granular scope, configurable cleanup criteria, and strict privacy controls.',
  'helpCenter.mod.reports.b1':
    'Three built-in templates (Master Inventory, Migration / Port Sheet, and Coverage & Cleanup) plus saved report presets to regenerate recurring reports in one click.',
  'helpCenter.mod.reports.b2':
    'Combined scope: entire workspace, one or several servers (with endpoint and DB count), exact cross-server databases, an application, or a bookmark group, plus status, unmapped, and idle-day filters (30, 60, 90, or 180).',
  'helpCenter.mod.reports.b3':
    'Configurable KPIs, columns, and cleanup rules: pick executive summary cards and columns in both inventory (Host / IP, Port, Instance, Last use, Reads / Writes, Routines, Sessions) and heaviest tables ("Unused (internal)" = Total − Data − Indexes − LOB/TOAST), with visible cleanup criteria, reclaimable formulas, and excess-log rule (Log − (Data + Indexes)).',
  'helpCenter.mod.reports.b4':
    'Optional multi-server access risks and failing scheduled tasks sections, exporting self-contained HTML (optional TejonMap logo, print-ready to PDF), per-table UTF-8 BOM CSV, and Markdown.',
  'helpCenter.mod.reports.b5':
    'Selective export and hardened privacy: export all active sections, a subset, or a single section (HTML/CSV/MD), open the inline quick guide or append the glossary in HTML/Markdown; anonymization also masks the workspace name, server ports, and hosts/accounts inside job errors, escapes HTML (< and >) in Markdown, and quotes ";" values in CSV.',
  'helpCenter.mod.reports.caption':
    'Offline Reports module with templates, granular scope, and HTML/CSV/Markdown preview.',

  // Step-by-step processes
  'helpCenter.processes.title': 'Step-by-step processes',
  'helpCenter.processes.lead':
    'Practical playbooks for the most common workflows across data, engineering, and architecture teams.',

  'helpCenter.proc.1.title': 'Process 1: Register, audit, and scan your first server',
  'helpCenter.proc.1.goal': 'Goal: build a complete catalog without risking production.',
  'helpCenter.proc.1.s1': 'Open Servers & Security and click "+ Add server".',
  'helpCenter.proc.1.s2': 'Enter engine (SQL Server, PostgreSQL, MySQL, or MariaDB), host, port, TLS settings, and your tejonmap_ro account.',
  'helpCenter.proc.1.s3': 'Click "Audit (RO)": confirm GREEN status (if AMBER, review the recommended RO script or log a justified override).',
  'helpCenter.proc.1.s4': 'Click "Scan" and wait for databases, tables, columns, FKs, and routines to finish indexing locally.',

  'helpCenter.proc.2.title': 'Process 2: Document a critical domain in the Logbook',
  'helpCenter.proc.2.goal': 'Goal: turn raw technical schemas into shared team knowledge.',
  'helpCenter.proc.2.s1': 'Navigate to Logbook and select the database you want to document.',
  'helpCenter.proc.2.s2': 'Open the catalog tree or jump to a key table/SP with / or Ctrl+K.',
  'helpCenter.proc.2.s3': 'Write its business purpose, assign an importance marker (Critical/Important), and save the note.',
  'helpCenter.proc.2.s4': 'Declare manual dependencies to other tables or external systems so they flow into future AI Context exports.',

  'helpCenter.proc.3.title': 'Process 3: Run and export a safe read-only query',
  'helpCenter.proc.3.goal': 'Goal: extract operational evidence with zero risk of mutating data.',
  'helpCenter.proc.3.s1': 'Go to SQL Queries and choose the target server and database.',
  'helpCenter.proc.3.s2': 'Write your SELECT or WITH query; on SQL Server (not on PostgreSQL, MySQL, or MariaDB) you may declare local variables first (DECLARE @x …; SET @x = …). AST Guard validates read-only compliance automatically.',
  'helpCenter.proc.3.s3': 'Run with the row limit you choose (up to 10,000), inspect the grid, and save the query with tags for reuse.',
  'helpCenter.proc.3.s4': 'Click Export to stream CSV, TSV, JSON, or Markdown with the exact columns you select.',

  'helpCenter.proc.4.title': 'Process 4: Build clean context for your AI assistant',
  'helpCenter.proc.4.goal': 'Goal: speed up SQL and architecture work with AI while keeping 0 rows and 0 secrets.',
  'helpCenter.proc.4.s1': 'Open AI Context Builder and search with AI Suggest (by description or by pasting SQL/code), or pick tables, routines, and whole applications from the Catalog.',
  'helpCenter.proc.4.s2': 'Check only the suggested items you want and open "Detected relations" in the basket to add FK Parents/Children, inferred/JOIN neighbors, or missing SP tables in 1 click.',
  'helpCenter.proc.4.s3': 'Pick a 1-click recipe (or Compact M-Schema + SP Compact summary), add your goal and business rules if needed, and check the Health Strip and green privacy badge.',
  'helpCenter.proc.4.s4': 'Copy to clipboard (or use multi-part Part 1/N copy if over budget), save as .md / .txt / .json / .mmd, and store a reusable Preset.',

  'helpCenter.proc.5.title': 'Process 5: Share knowledge with Team Bundles (.tejonmap)',
  'helpCenter.proc.5.goal': 'Goal: hand off catalogs and documentation to a teammate without exposing credentials.',
  'helpCenter.proc.5.s1': 'Click "Team Bundle" in the sidebar and choose Export.',
  'helpCenter.proc.5.s2': 'Set a strong temporary passphrase (share it via a separate channel) and enable "Anonymize hosts" for external recipients.',
  'helpCenter.proc.5.s3': 'The recipient opens the .tejonmap file under Import, reviews the diff preview, and selects "Separate workspace" or "Merge".',
  'helpCenter.proc.5.s4': 'Switch between workspaces using the top sidebar dropdown whenever you need to consult that catalog.',

  'helpCenter.proc.6.title': 'Process 6: See what builds a table and what it feeds (lineage)',
  'helpCenter.proc.6.goal': 'Goal: tell which databases and procedures really matter around a master table that many things depend on.',
  'helpCenter.proc.6.s1': 'Scan the server (SQL Server, PostgreSQL, MySQL, or MariaDB), open Explorer, and select the table.',
  'helpCenter.proc.6.s2': 'In the "Lineage" card, "Built by" lists the stored procedures, functions, and triggers that write to the table and where each one takes its data from.',
  'helpCenter.proc.6.s3': '"Feeds" lists the routines that read the table and where they write. On SQL Server, MySQL, and MariaDB, references to other databases on the same server are followed too.',
  'helpCenter.proc.6.s4': 'If the scan could read the scheduled jobs, each routine shows which job triggers it and how often.',
  'helpCenter.proc.6.s5': 'Keep the scope in mind: lineage is deduced from the code of the scanned routines, so it does not follow dynamic SQL, synonyms, views, or loads done by applications or external ETL.',

  'helpCenter.proc.7.title': 'Process 7: See failing jobs and how often procedures run',
  'helpCenter.proc.7.goal': 'Goal: spot scheduled jobs that fail and learn which routines are really in use.',
  'helpCenter.proc.7.s1': 'On SQL Server, the scan account needs VIEW SERVER STATE for procedure frequency, and SELECT on msdb.dbo.sysjobs, sysjobsteps, and sysjobhistory for SQL Server Agent jobs and their history.',
  'helpCenter.proc.7.s2': 'On PostgreSQL, function frequency needs track_functions set to pl or all and jobs come from pg_cron (last-run time for functions is not stored). On MySQL and MariaDB, frequency uses performance_schema (performance_schema=ON) and scheduled events come from information_schema.EVENTS.',
  'helpCenter.proc.7.s3': 'Scan the server, open Explorer, and switch to the "Activity & Last Use" tab. Choose the server.',
  'helpCenter.proc.7.s4': 'Review run counts, failure counts, last run, and last error text for each job, and how often each procedure or function runs.',
  'helpCenter.proc.7.s5': 'If a permission is missing, track_functions is off, or pg_cron is not installed, TejonMap does not show an empty list: it says exactly what is missing and shows the command to turn it on. The scan still completes.',

  'helpCenter.proc.8.title': 'Process 8: See who has access to a table, view, or procedure',
  'helpCenter.proc.8.goal': 'Goal: know which accounts can reach an object and by which path.',
  'helpCenter.proc.8.s1': 'Open Access & Accounts and choose the server.',
  'helpCenter.proc.8.s2': 'Switch to "By object" mode.',
  'helpCenter.proc.8.s3': 'Choose the database.',
  'helpCenter.proc.8.s4': 'Filter the list: choose tables, views, or procedures, or type part of the name.',
  'helpCenter.proc.8.s5': 'Click the object to see the accounts that have access.',
  'helpCenter.proc.8.s6': 'Read how each account gets its access: directly on the object, through a role, through a grant on the whole schema or the whole database, or DENY (an explicit prohibition).',
  'helpCenter.proc.8.s7': 'Another way: open Logbook, select the object or routine, and look at the "Who has access" section.',
  'helpCenter.proc.8.s8': 'Keep the scope in mind: it only includes explicit grants captured by the last scan plus built-in admin roles. Object owners are not listed and, on PostgreSQL, schema USAGE is not captured.',

  'helpCenter.proc.9.title': 'Process 9: See a whole database on the map and its relationships',
  'helpCenter.proc.9.goal': 'Goal: see every table of a database and its FK relationships (foreign keys: the links between tables).',
  'helpCenter.proc.9.s1': 'Open Architecture Map and switch to "Level 3: Focused ER".',
  'helpCenter.proc.9.s2': 'Choose the database under "Database:".',
  'helpCenter.proc.9.s3': 'Click "Show whole database".',
  'helpCenter.proc.9.s4': 'If you only want a part, use "Select all" / "Clear all" and leave checked the tables you care about.',
  'helpCenter.proc.9.s5': 'Switch tabs as needed: "Diagram" draws the tables, "FK Relations" lists every relationship, and "Impact" shows which tables point to the chosen ones and which ones they point to.',
  'helpCenter.proc.9.s6': 'Read the status line: it says whether you see the whole database or only a part, and whether the database has no FK relationships at all.',
  'helpCenter.proc.9.s7': 'On very large databases the diagram draws only the most connected tables and says so. To see every relationship, use the "FK Relations" tab.',

  'helpCenter.proc.10.title': 'Process 10: Find one account among thousands',
  'helpCenter.proc.10.goal': 'Goal: get quickly to the account you are looking for on a server with many accounts.',
  'helpCenter.proc.10.s1': 'Open Access & Accounts and choose the server.',
  'helpCenter.proc.10.s2': 'Type in the search box part of the account, person, area, ticket, role, database, or application.',
  'helpCenter.proc.10.s3': 'Choose the account type in the "All types" selector: logins, database users, or roles.',
  'helpCenter.proc.10.s4': 'Type a role in "Inherited role…" to see only the accounts that inherit it.',
  'helpCenter.proc.10.s5': 'Tick "With active sessions" to see only the accounts with sessions seen in the last scan.',
  'helpCenter.proc.10.s6': 'Change the order in the "Sort: access level" selector: by name, most permissions, or most active sessions.',
  'helpCenter.proc.10.s7': 'Click "Clear filters" to return to the full list.',
  'helpCenter.proc.10.s8': 'Export the report with "Export CSV" or "Export Markdown".',

  'helpCenter.proc.11.title': 'Process 11: Freeze a baseline and compare changes (or cross-check DEV vs. PROD)',
  'helpCenter.proc.11.goal': 'Goal: catch breaking changes before or after a release without touching production databases.',
  'helpCenter.proc.11.s1': 'From "History & Drift" (or "Save baseline" in Explorer/Logbook), pick a server and DB, enter a label and category (e.g., Pre-deploy), and freeze the baseline.',
  'helpCenter.proc.11.s2': 'After a release or rescan, click "Compare with current" on the baseline (or use "Cross-DB (DEV vs. PROD)" to compare two separate databases).',
  'helpCenter.proc.11.s3': 'Toggle comparison options as needed: ignore whitespace, SQL comments, schema name, or normalize each DB name.',
  'helpCenter.proc.11.s4': 'Inspect clickable KPIs (Breaking, Warning, Info), per-column deltas, and colored line-by-line SQL diffs in Routines.',
  'helpCenter.proc.11.s5': 'Export the report to Markdown, standalone HTML, or JSON, or click "Send changes to AI Context Builder" to review impact with your AI assistant.',
  'helpCenter.proc.12.title': 'Process 12: Trace a multi-hop SQL cascade and domino effect',
  'helpCenter.proc.12.goal': 'Goal: see every downstream trigger, SP, and table modified in a chain before touching a table or routine.',
  'helpCenter.proc.12.s1': 'In Explorer, open any table, view, stored procedure, or trigger and switch to the "Multi-hop cascade" tab inside the Lineage card.',
  'helpCenter.proc.12.s2': 'Choose direction ("Impact ↓", "Origin ↑", or "Both ⇅"), depth (1–6 hops), and toggle "Domino effect only (writes)" to focus on actual data mutations.',
  'helpCenter.proc.12.s3': 'Review hops grouped by depth along with warnings for dynamic SQL, encrypted routines, or detected cycles.',
  'helpCenter.proc.12.s4': 'Click "View graph in Map" to open the chain on the interactive SQL Cascade canvas, re-center on any node, or inspect incoming/outgoing hops.',
  'helpCenter.proc.12.s5': 'Click "Send chain to AI Builder" to package the entire cascade (with 0 data rows) for impact analysis or test generation with your AI assistant.',
  'helpCenter.proc.13.title': 'Process 13: Rule out unused DBs and identify a database from source code',
  'helpCenter.proc.13.goal': 'Goal: pinpoint which database a legacy codebase targets and cross off inactive databases on servers with dozens of DBs.',
  'helpCenter.proc.13.s1': 'Scan the server (0 business rows read) to capture DML/DDL last-use timestamps and the window since the last engine restart.',
  'helpCenter.proc.13.s2': 'In Explorer, open the "Activity & Last Use" tab → "DB usage", sort by "Unused / oldest first", or check "Only unused".',
  'helpCenter.proc.13.s3': 'Check "Cross off" on databases you rule out (or click any DB name to inspect table-level last-use timestamps).',
  'helpCenter.proc.13.s4': 'Switch to the "Identify DB from code" tab in Explorer and paste table, column (or table.column), and SP names from your source repository.',
  'helpCenter.proc.13.s5': 'Review ranked candidate databases by coverage (%), last-use dates, and exact column data types (PK, NULL, DEFAULT, CHECK/ENUM), hiding crossed-off DBs.',
  'helpCenter.proc.14.title': 'Process 14: Map multi-DB applications & services and detect shared assets',
  'helpCenter.proc.14.goal': 'Goal: know exactly which databases, tables, SPs, and accounts belong to each application and which assets are shared across apps.',
  'helpCenter.proc.14.s1': 'Open "Applications & Services" and click "+ New application" to enter name, type, environment, criticality, owner, and tags.',
  'helpCenter.proc.14.s2': 'Click "+ Link assets" to pick servers, databases, tables/views, routines, accounts, or external systems with their usage role.',
  'helpCenter.proc.14.s3': 'Switch to "Discover suggestions" and click "Analyze catalog" to import matches from your Logbook notes, account custody, and captured sessions.',
  'helpCenter.proc.14.s4': 'Switch to "Shared Assets & Coverage" to review tables/DBs shared by 2+ applications and databases still missing an owner.',
  'helpCenter.proc.14.s5': 'Click "+ AI Context" to load the full application footprint into AI Context Builder or "Export MD" to save its technical sheet.',
  'helpCenter.proc.15.title': 'Process 15: Build and save an executive or technical report',
  'helpCenter.proc.15.goal': 'Goal: produce clear inventory, migration, cleanup, or risk reports in a few clicks and 100% offline.',
  'helpCenter.proc.15.s1': 'Open "Reports" in the sidebar and choose a quick template (Master Inventory, Migration / Port Sheet, or Coverage & Cleanup) or load a saved preset.',
  'helpCenter.proc.15.s2': 'Under "Scope", pick the entire workspace, one or more servers, exact databases across servers, an application, or a bookmark group; add status, unmapped, or minimum idle-day filters.',
  'helpCenter.proc.15.s3': 'Under "Sections & columns", toggle desired blocks (including access risks or failing scheduled tasks), choose columns like Host / IP, Port, Instance, or Last use, and tune cleanup candidate criteria as needed.',
  'helpCenter.proc.15.s4': 'Under "Branding & privacy", edit title or project metadata, toggle the TejonMap logo, and enable host, IP, and account anonymization (enforced when IT policy requires it).',
  'helpCenter.proc.15.s5': 'Hide the config panel for full-width preview, save the preset for future runs, and export to HTML (print-ready to PDF), CSV (select target table), or Markdown.',

  // Glossary A-Z
  'helpCenter.glossary.title': 'A–Z Glossary',
  'helpCenter.glossary.lead':
    'Clear definitions of the technical, security, and architecture concepts used across TejonMap.',
  'helpCenter.gloss.dmlDdl.term': 'DML vs. DDL Activity',
  'helpCenter.gloss.dmlDdl.def':
    'DML (Data Manipulation Language) tracks row reads and writes (SELECT/INSERT/UPDATE/DELETE) from engine metadata counters without reading user data. DDL (Data Definition Language) tracks when a table, view, or routine structure was created or altered (CREATE/ALTER).',
  'helpCenter.gloss.amber.term': 'AMBER (Audit traffic light)',
  'helpCenter.gloss.amber.def':
    'Intermediate audit state when the account has broader privileges than strict read-only (below sysadmin/superuser). Tighten permissions or authorize an auditable override.',
  'helpCenter.gloss.argon2id.term': 'Argon2id',
  'helpCenter.gloss.argon2id.def':
    'Modern GPU/ASIC-resistant key derivation function used by TejonMap to protect the Master Passphrase and encrypted .tejonmap bundles.',
  'helpCenter.gloss.astGuard.term': 'AST Guard (SQL Firewall)',
  'helpCenter.gloss.astGuard.def':
    'Local SQL parser that inspects every query before it reaches the engine and blocks write statements, DDL, EXEC, or chained multi-statement batches.',
  'helpCenter.gloss.bitacora.term': 'Knowledge Logbook',
  'helpCenter.gloss.bitacora.def':
    'Central module where teams record business purpose, rules, criticality markers, and manual dependencies for servers, databases, tables, columns, and routines.',
  'helpCenter.gloss.breakingChange.term': 'Breaking Change',
  'helpCenter.gloss.breakingChange.def':
    'A schema, routine signature, or permission change that can break existing applications (e.g., dropping a table/column, changing a data type, tightening to NOT NULL, or revoking a grant).',
  'helpCenter.gloss.bundle.term': 'Bundle (.tejonmap)',
  'helpCenter.gloss.bundle.def':
    'Encrypted archive (AES-256-GCM + Argon2id) with SHA-256 verification that packages catalogs, maps, notes, and queries for teammates. Never includes passwords or API keys.',
  'helpCenter.gloss.byok.term': 'BYOK (Bring Your Own Key)',
  'helpCenter.gloss.byok.def':
    'Optional mode where you connect your own OpenAI-compatible AI provider (OpenAI, Azure OpenAI, local Ollama, etc.) with your key stored via Windows DPAPI.',
  'helpCenter.gloss.cascade.term': 'SQL Cascade (Multi-Hop)',
  'helpCenter.gloss.cascade.def':
    'Directed graph up to 6 hops deep connecting tables, triggers, stored procedures, and functions to show how an operation propagates step by step across one or more databases.',
  'helpCenter.gloss.deny.term': 'DENY',
  'helpCenter.gloss.deny.def': 'On SQL Server, an explicit prohibition of a permission: the account is barred from it even if it gets it another way, for example through a role. PostgreSQL, MySQL, and MariaDB have no DENY.',
  'helpCenter.gloss.dpapi.term': 'DPAPI (Windows Data Protection API)',
  'helpCenter.gloss.dpapi.def':
    'Native Windows encryption tied to the current OS user profile so credentials are never stored in plain text.',
  'helpCenter.gloss.domino.term': 'Domino Effect (Writes only)',
  'helpCenter.gloss.domino.def':
    'SQL Cascade mode that filters strictly to hops that mutate data or trigger chained logic (triggers, SP calls, and INSERT/UPDATE/DELETE/MERGE writes), omitting passive reads.',
  'helpCenter.gloss.ed25519.term': 'Ed25519 digital signature',
  'helpCenter.gloss.ed25519.def':
    'Asymmetric cryptographic signature shipped with every official release (SHA256SUMS.txt.sig). TejonMap verifies it against the embedded official public key before downloading or launching any update.',
  'helpCenter.gloss.fdw.term': 'FDW (Foreign Data Wrapper)',
  'helpCenter.gloss.fdw.def':
    'PostgreSQL extension (such as postgres_fdw) that connects to external databases. TejonMap detects and graphs FDW links automatically.',
  'helpCenter.gloss.firewall.term': 'Read-Only Firewall (4 layers)',
  'helpCenter.gloss.firewall.def':
    'Defense in depth: (1) pre-scan RO privilege audit, (2) SQL AST Guard, (3) engine-level READ ONLY session/transaction, and (4) strict timeouts and row caps.',
  'helpCenter.gloss.graphRag.term': 'Graph-RAG (Smart Context)',
  'helpCenter.gloss.graphRag.def':
    'Local search over the SQLite catalog (by description or pasted SQL/code) combining text matching with FK neighbors, virtual/JOIN relationships, shared keys, and referencing routines within your token budget.',
  'helpCenter.gloss.appFootprint.term': 'Application footprint',
  'helpCenter.gloss.appFootprint.def':
    'The set of servers, databases, tables, views, routines, accounts, and external systems mapped to an application or service in TejonMap, including visibility into assets shared with other apps.',
  'helpCenter.gloss.inactivity.term': 'Inactivity / Last use',
  'helpCenter.gloss.inactivity.def':
    'Reliable database usage assessment with 0 rows read: counts idle days up to the scan date (starting at creation for new DBs), excludes PostgreSQL self-scan reads, marks AUTO_CLOSE DBs or servers without read counters (performance_schema off) as No data, handles restarts, and classifies as Active, Idle · Nd, Activity seen, Short window, or No data before recommending decommissioning.',
  'helpCenter.gloss.lineage.term': 'Lineage',
  'helpCenter.gloss.lineage.def': 'Explorer view showing which routines build a table (write to it), where they take their data from, and what the table feeds. Deduced from the code of the scanned routines.',
  'helpCenter.gloss.baseline.term': 'Baseline',
  'helpCenter.gloss.baseline.def':
    'An immutable, compressed, encrypted snapshot of a database’s metadata (0 data rows), strictly isolated from the live catalog for auditing or tracking changes over time.',
  'helpCenter.gloss.linkedServer.term': 'Linked Server',
  'helpCenter.gloss.linkedServer.def':
    'SQL Server object linking one instance to another database or external engine. TejonMap catalogs these links to expose hidden cross-server dependencies.',
  'helpCenter.gloss.mschema.term': 'Compact M-Schema',
  'helpCenter.gloss.mschema.def':
    'Token-efficient structured schema format for AI assistants that preserves columns, types, PKs, notes, FKs, inferred relationships, and SQL dialect rules using far fewer tokens than Markdown.',
  'helpCenter.gloss.override.term': 'AMBER Override',
  'helpCenter.gloss.override.def':
    'Controlled exception (session-only or timed for hours) allowing a scan on an AMBER server while logging mandatory reason, actor, ticket, and SHA-256 audit entry.',
  'helpCenter.gloss.pgCron.term': 'pg_cron',
  'helpCenter.gloss.pgCron.def': 'PostgreSQL extension that schedules jobs (tasks that run on their own at a set time) inside the database. TejonMap reads scheduled jobs and their failures from it.',
  'helpCenter.gloss.policy.term': 'Corporate IT Policy',
  'helpCenter.gloss.policy.def':
    'Admin-managed policy (GPO/JSON) that enforces non-overridable security controls (e.g. strict TLS, blocking remote AI, or disabling AMBER overrides).',
  'helpCenter.gloss.preset.term': 'Context Preset',
  'helpCenter.gloss.preset.def':
    'Saved selection of tables, routines, output format (M-Schema/Markdown/JSON/Mermaid), SP mode, token budget, goal, and business rules you can regenerate in one click.',
  'helpCenter.gloss.principal.term': 'Principal (Login / User / Role)',
  'helpCenter.gloss.principal.def':
    'Security identity in SQL Server, PostgreSQL, MySQL, or MariaDB (server login, user@host account, database user, or role) whose direct and inherited permissions are audited in Access & Accounts and Explorer.',
  'helpCenter.gloss.virtualFk.term': 'Virtual / inferred relationship',
  'helpCenter.gloss.virtualFk.def':
    'Offline-discovered table relationship inferred by TejonMap from JOINs in SPs, views, or saved queries, shared PKs, or key-name matches on databases without declared FKs. Can be confirmed to persist in the catalog and travel in .tejonmap team bundles.',
  'helpCenter.gloss.reports.term': 'Offline Reports (Presets)',
  'helpCenter.gloss.reports.def':
    '100% local HTML, CSV, and Markdown reports with granular scope, optional logo, configurable cleanup criteria, access risks, failing scheduled tasks, and one-click saved presets.',
  'helpCenter.gloss.rojo.term': 'RED (Strict block)',
  'helpCenter.gloss.rojo.def':
    'Audit status assigned to top-privilege accounts (sysadmin, superuser, global db_owner). TejonMap blocks scanning with zero exceptions to protect production.',
  'helpCenter.gloss.sha256.term': 'SHA-256 Chain (Audit & Installer)',
  'helpCenter.gloss.sha256.def':
    'Cryptographic digest used both to detect tampering in the local security audit log and, alongside the Ed25519 signature, to verify installer integrity before updating.',
  'helpCenter.gloss.tejonmapRo.term': 'tejonmap_ro',
  'helpCenter.gloss.tejonmapRo.def':
    'Conventional name for the recommended least-privilege read-only metadata account (VIEW ANY DEFINITION on SQL Server, pg_read_all_stats on PostgreSQL, or SELECT, SHOW VIEW, and PROCESS on MySQL/MariaDB) generated by TejonMap.',
  'helpCenter.gloss.trackFunctions.term': 'track_functions',
  'helpCenter.gloss.trackFunctions.def': 'PostgreSQL server setting that counts how many times each function runs. It must be set to pl or all for TejonMap to show frequency; with none nothing is counted.',
  'helpCenter.gloss.vault.term': 'Local Vault (Master Passphrase)',
  'helpCenter.gloss.vault.def':
    'Optional cryptographic lock on the local SQLite catalog. When enabled, it also encrypts saved server passwords and AI API keys inside the vault (removing them from Windows Credential Manager) so no other program can read them while locked.',
  'helpCenter.gloss.matView.term': 'Materialized view',
  'helpCenter.gloss.matView.def': 'A PostgreSQL view that stores its result like a table instead of computing it every time. In the Logbook it carries the "MAT" badge. On SQL Server, indexed views are shown as plain views.',
  'helpCenter.gloss.workspace.term': 'Workspace',
  'helpCenter.gloss.workspace.def':
    'Isolated container for servers, maps, and logbooks inside TejonMap, keeping your local environment separate from imported .tejonmap team bundles.',

  // Shortcuts
  'helpCenter.shortcuts.title': 'Keyboard shortcuts',
  'helpCenter.shortcuts.lead': 'Navigate faster without taking your hands off the keyboard.',
  'helpCenter.shortcuts.s1Key': '/  or  Ctrl + K',
  'helpCenter.shortcuts.s1Desc': 'Instantly focus search in Logbook or Explorer.',
  'helpCenter.shortcuts.s2Key': 'Esc',
  'helpCenter.shortcuts.s2Desc': 'Close the active modal, enlarged screenshot lightbox, or clear filters.',
  'helpCenter.shortcuts.s3Key': 'Ctrl + Enter',
  'helpCenter.shortcuts.s3Desc': 'Execute the active query in SQL Queries; in the Logbook, save the description.',
  'helpCenter.shortcuts.s4Key': 'Wheel + Drag',
  'helpCenter.shortcuts.s4Desc': 'Zoom and pan freely across the Architecture Map canvas.',

  // Troubleshooting
  'helpCenter.trouble.title': 'Troubleshooting common issues',
  'helpCenter.trouble.lead': 'Frequent causes and how to fix them in minutes.',
  'helpCenter.trouble.q1': 'The server shows RED status and blocks scanning',
  'helpCenter.trouble.a1':
    'The configured account is sysadmin (SQL Server) or superuser (PostgreSQL). By design TejonMap never scans with admin accounts. Generate the tejonmap_ro script from the server card, create the read-only login, and update credentials.',
  'helpCenter.trouble.q2': 'The server shows AMBER status',
  'helpCenter.trouble.a2':
    'The account inherits write privileges or broad roles. Ideally restrict it using the tejonmap_ro script; in legacy environments where creating logins is restricted, use "Grant AMBER override" with a reason and ticket (if allowed by IT policy).',
  'helpCenter.trouble.q3': 'TLS certificate error when connecting to an internal server',
  'helpCenter.trouble.a3':
    'If the server uses an internal self-signed certificate, enable "Trust server certificate" in server settings (unless IT policy enforces strict TLS, in which case install the corporate CA in Windows).',
  'helpCenter.trouble.q4': 'I forgot my local vault Master Passphrase',
  'helpCenter.trouble.a4':
    'For security, the Master Passphrase is never stored and cannot be recovered. Without it or a .tejonmap backup, you will need to back up or remove the catalog file in %APPDATA%\\TejonMap to initialize a fresh vault.',
  'helpCenter.trouble.q5': 'Unable to check for updates or the button is disabled',
  'helpCenter.trouble.a5':
    'If a corporate VPN hits GitHub API rate limits (HTTP 403), TejonMap automatically switches to an official fallback check while preserving SHA-256 verification. If it remains blocked, check for an IT Policy or proxy blocking github.com and download the official installer from GitHub Releases.',
  'helpCenter.trouble.q6': 'Access & Accounts only shows my own account or reports partial visibility',
  'helpCenter.trouble.a6':
    'This happens when the read-only account lacks server metadata permissions: SQL Server requires VIEW ANY DEFINITION (and VIEW SERVER STATE for sessions), while MySQL/MariaDB requires SELECT on mysql.*. TejonMap displays the exact least-privilege SQL inside the visibility banner.',
}
