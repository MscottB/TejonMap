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
  'helpCenter.tocModules': 'Modules (8 guides)',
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

  // Getting started
  'helpCenter.start.title': 'Getting started',
  'helpCenter.start.lead':
    'TejonMap runs 100% locally on Windows 10/11 (x64) with no mandatory cloud. Your entire catalog is stored encrypted locally and the app never executes write statements against your servers.',
  'helpCenter.start.card1Title': '1. Installation & local data',
  'helpCenter.start.card1Body':
    'The official installer places the binary per-user in %LOCALAPPDATA%\\Programs\\TejonMap with no admin rights required. Your encrypted SQLite catalog and logbook live in %APPDATA%\\TejonMap and stay intact across updates.',
  'helpCenter.start.card2Title': '2. AS-IS notice & encrypted vault',
  'helpCenter.start.card2Body':
    'On first launch you accept the AS-IS usage notice and may enable an optional Master Passphrase (Argon2id + AES-256-GCM). Server passwords and API keys are protected with Windows DPAPI.',
  'helpCenter.start.card3Title': '3. Dedicated tejonmap_ro account',
  'helpCenter.start.card3Body':
    'We recommend creating a dedicated read-only login (such as tejonmap_ro) with VIEW ANY DEFINITION on SQL Server or pg_read_all_stats on PostgreSQL. Generate the ready-to-run SQL script directly from Servers.',
  'helpCenter.start.card4Title': '4. Verified updates',
  'helpCenter.start.card4Body':
    'TejonMap checks GitHub Releases for new versions and verifies the SHA-256 checksum before launching the installer. Updating automatically cleans up temporary installer files.',

  // Modules section header
  'helpCenter.modules.title': 'Visual module guide',
  'helpCenter.modules.lead':
    'Each view in TejonMap covers a specific stage of discovery, documentation, and team collaboration. Click any screenshot to inspect it full screen.',

  // 8 Module Guides
  'helpCenter.mod.servers.title': '1. Servers & Security',
  'helpCenter.mod.servers.badge': 'RO Firewall · Traffic Light',
  'helpCenter.mod.servers.summary':
    'Register SQL Server (2008 R2–2022) and PostgreSQL (11–17) instances, run the read-only privilege audit before scanning, and inspect the tamper-evident audit log.',
  'helpCenter.mod.servers.b1':
    'Compliance traffic light: GREEN (strict RO account, ready to scan), AMBER (elevated privileges: requires timed/session override with reason and optional ticket), or RED (sysadmin/superuser: blocked by design).',
  'helpCenter.mod.servers.b2':
    'tejonmap_ro script generator: copy the minimal DDL needed for SQL Server or PostgreSQL straight from each server card.',
  'helpCenter.mod.servers.b3':
    'Safe catalog scanning with live progress, instant cancellation, and a SHA-256 hash-chained security audit log.',
  'helpCenter.mod.servers.caption':
    'Servers & Security view showing GREEN audited instances, traffic-light filters, and tejonmap_ro script access.',

  'helpCenter.mod.map.title': '2. Architecture Map',
  'helpCenter.mod.map.badge': 'Topology · 3 levels',
  'helpCenter.mod.map.summary':
    'Visualize how servers, databases, and tables connect through Linked Servers, Foreign Data Wrappers (FDW), foreign keys, and manual links.',
  'helpCenter.mod.map.b1':
    'Multi-level zoom: Level 1 (Servers & external links), Level 2 (Databases), and Level 3 (Tables, views, and foreign keys).',
  'helpCenter.mod.map.b2':
    'Clearly distinguishes engine-discovered connections (solid lines) from manually documented links (dashed lines).',
  'helpCenter.mod.map.b3':
    'Export diagrams or send key nodes straight to the AI Context Builder.',
  'helpCenter.mod.map.caption':
    'Interactive topology map displaying SQL Server, PostgreSQL, and cross-engine relationships.',

  'helpCenter.mod.explorer.title': '3. Explorer & Permissions',
  'helpCenter.mod.explorer.badge': 'Schema · Access matrix',
  'helpCenter.mod.explorer.summary':
    'Inspect tables, columns, data types, primary/foreign keys, stored procedures, and the effective permission matrix by principal or by target object.',
  'helpCenter.mod.explorer.b1':
    'Instant offline search across object names, columns, and SQL routine definitions.',
  'helpCenter.mod.explorer.b2':
    'Impact analysis: find every stored procedure or function that reads or writes a specific table or column.',
  'helpCenter.mod.explorer.b3':
    'Privilege auditing: answer "What can this login access?" or "Who can access this table?" including inherited roles.',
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
  'helpCenter.mod.queries.caption':
    'SQL Queries (read-only) view with saved library, protected SQL editor, and result grid.',

  'helpCenter.mod.context.title': '6. AI Context Builder',
  'helpCenter.mod.context.badge': 'Graph-RAG · Privacy',
  'helpCenter.mod.context.summary':
    'Package exact schemas, FK relationships, routines, and Logbook notes into Markdown, JSON, or Mermaid ready for any AI assistant without exposing row data or credentials.',
  'helpCenter.mod.context.b1':
    'Smart Context (SQLite Graph-RAG): type a business question and TejonMap suggests relevant tables + 1-hop FK neighbors + referencing SPs within your token budget.',
  'helpCenter.mod.context.b2':
    'Host anonymization enabled by default (<SERVER_01>), with 0 row data and 0 passwords guaranteed in every preview.',
  'helpCenter.mod.context.b3':
    'Save reusable presets (e.g. "Monthly Close") or connect your own AI provider (BYOK) to infer documentation drafts.',
  'helpCenter.mod.context.caption':
    'AI Context Builder with Graph-RAG search, object basket, and anonymized Markdown preview.',

  'helpCenter.mod.bundles.title': '7. Team Bundles & Workspaces',
  'helpCenter.mod.bundles.badge': '.tejonmap · Multi-workspace',
  'helpCenter.mod.bundles.summary':
    'Share catalogs, maps, notes, and queries across your team using encrypted .tejonmap files (AES-256-GCM + Argon2id) that never contain passwords or API keys.',
  'helpCenter.mod.bundles.b1':
    'Safe import with diff preview, SHA-256 verification, and anti-downgrade protection.',
  'helpCenter.mod.bundles.b2':
    'Two import modes: create a Separate Workspace (leaving your local servers untouched) or merge into your current workspace with a conflict policy.',
  'helpCenter.mod.bundles.b3':
    'Switch workspaces from the top sidebar selector to review catalogs from different clients or teams.',
  'helpCenter.mod.bundles.caption':
    'Team Bundle modal for exporting and importing encrypted .tejonmap packages.',

  'helpCenter.mod.updates.title': '8. Updates & IT Governance',
  'helpCenter.mod.updates.badge': 'SHA-256 · IT Policies',
  'helpCenter.mod.updates.summary':
    'Keep TejonMap up to date with cryptographic installer verification and optional corporate IT security policies on Windows.',
  'helpCenter.mod.updates.b1':
    'Automatic or manual checks against GitHub Releases displaying curated bilingual release notes.',
  'helpCenter.mod.updates.b2':
    'Official download with mandatory SHA-256 verification before launching the update wizard and automatic temp cleanup.',
  'helpCenter.mod.updates.b3':
    'Corporate IT policy support (GPO/JSON): enforce strict TLS, block AMBER overrides, disable remote AI, or pause update checks.',
  'helpCenter.mod.updates.caption':
    'Updates modal showing an available release, curated release notes, and verified update action.',

  // 5 Step-by-step processes
  'helpCenter.processes.title': 'Step-by-step processes',
  'helpCenter.processes.lead':
    'Practical playbooks for the most common workflows across data, engineering, and architecture teams.',

  'helpCenter.proc.1.title': 'Process 1: Register, audit, and scan your first server',
  'helpCenter.proc.1.goal': 'Goal: build a complete catalog without risking production.',
  'helpCenter.proc.1.s1': 'Open Servers & Security and click "+ Add server".',
  'helpCenter.proc.1.s2': 'Enter engine (SQL Server or PostgreSQL), host, port, TLS settings, and your tejonmap_ro account.',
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
  'helpCenter.proc.3.s2': 'Write your SELECT or WITH query; on SQL Server you may declare local variables first (DECLARE @x …; SET @x = …). AST Guard validates read-only compliance automatically.',
  'helpCenter.proc.3.s3': 'Run with your preferred row limit, inspect the grid, and save the query with tags for reuse.',
  'helpCenter.proc.3.s4': 'Click Export to stream CSV, TSV, JSON, or Markdown with the exact columns you select.',

  'helpCenter.proc.4.title': 'Process 4: Build clean context for your AI assistant',
  'helpCenter.proc.4.goal': 'Goal: speed up SQL and architecture work with AI while keeping 0 rows and 0 secrets.',
  'helpCenter.proc.4.s1': 'Open AI Context Builder and type your question in Smart Context (Graph-RAG) or add tables from the browser panel.',
  'helpCenter.proc.4.s2': 'Enable "Include 1-hop FK neighbors" and "Include referencing SPs/functions" to capture key relationships.',
  'helpCenter.proc.4.s3': 'Confirm the green badge "0 data rows · 0 passwords · Anonymization: ACTIVE" and check the token budget.',
  'helpCenter.proc.4.s4': 'Copy to clipboard or save as .md / .json / .mmd, and save a Preset if you reuse it monthly.',

  'helpCenter.proc.5.title': 'Process 5: Share knowledge with Team Bundles (.tejonmap)',
  'helpCenter.proc.5.goal': 'Goal: hand off catalogs and documentation to a teammate without exposing credentials.',
  'helpCenter.proc.5.s1': 'Click "Team Bundle" in the sidebar and choose Export.',
  'helpCenter.proc.5.s2': 'Set a strong temporary passphrase (share it via a separate channel) and enable "Anonymize hosts" for external recipients.',
  'helpCenter.proc.5.s3': 'The recipient opens the .tejonmap file under Import, reviews the diff preview, and selects "Separate workspace" or "Merge".',
  'helpCenter.proc.5.s4': 'Switch between workspaces using the top sidebar dropdown whenever you need to consult that catalog.',

  // Glossary A-Z
  'helpCenter.glossary.title': 'A–Z Glossary',
  'helpCenter.glossary.lead':
    'Clear definitions of the technical, security, and architecture concepts used across TejonMap.',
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
  'helpCenter.gloss.bundle.term': 'Bundle (.tejonmap)',
  'helpCenter.gloss.bundle.def':
    'Encrypted archive (AES-256-GCM + Argon2id) with SHA-256 verification that packages catalogs, maps, notes, and queries for teammates. Never includes passwords or API keys.',
  'helpCenter.gloss.byok.term': 'BYOK (Bring Your Own Key)',
  'helpCenter.gloss.byok.def':
    'Optional mode where you connect your own OpenAI-compatible AI provider (OpenAI, Azure OpenAI, local Ollama, etc.) with your key stored via Windows DPAPI.',
  'helpCenter.gloss.dpapi.term': 'DPAPI (Windows Data Protection API)',
  'helpCenter.gloss.dpapi.def':
    'Native Windows encryption tied to the current OS user profile so credentials are never stored in plain text.',
  'helpCenter.gloss.fdw.term': 'FDW (Foreign Data Wrapper)',
  'helpCenter.gloss.fdw.def':
    'PostgreSQL extension (such as postgres_fdw) that connects to external databases. TejonMap detects and graphs FDW links automatically.',
  'helpCenter.gloss.firewall.term': 'Read-Only Firewall (4 layers)',
  'helpCenter.gloss.firewall.def':
    'Defense in depth: (1) pre-scan RO privilege audit, (2) SQL AST Guard, (3) engine-level READ ONLY session/transaction, and (4) strict timeouts and row caps.',
  'helpCenter.gloss.graphRag.term': 'Graph-RAG (Smart Context)',
  'helpCenter.gloss.graphRag.def':
    'Local search over the SQLite catalog combining text matching with 1-hop foreign-key neighbors and referencing routines to assemble optimal AI context.',
  'helpCenter.gloss.linkedServer.term': 'Linked Server',
  'helpCenter.gloss.linkedServer.def':
    'SQL Server object linking one instance to another database or external engine. TejonMap catalogs these links to expose hidden cross-server dependencies.',
  'helpCenter.gloss.override.term': 'AMBER Override',
  'helpCenter.gloss.override.def':
    'Controlled exception (session-only or timed for hours) allowing a scan on an AMBER server while logging mandatory reason, actor, ticket, and SHA-256 audit entry.',
  'helpCenter.gloss.policy.term': 'Corporate IT Policy',
  'helpCenter.gloss.policy.def':
    'Admin-managed policy (GPO/JSON) that enforces non-overridable security controls (e.g. strict TLS, blocking remote AI, or disabling AMBER overrides).',
  'helpCenter.gloss.preset.term': 'Context Preset',
  'helpCenter.gloss.preset.def':
    'Saved selection of tables, routines, output format (Markdown/JSON/Mermaid), and anonymization flags you can regenerate in one click after schema changes.',
  'helpCenter.gloss.principal.term': 'Principal (Login / User / Role)',
  'helpCenter.gloss.principal.def':
    'Security identity in SQL Server or PostgreSQL (server login, database user, or role) whose direct and inherited permissions are audited in the Explorer.',
  'helpCenter.gloss.rojo.term': 'RED (Strict block)',
  'helpCenter.gloss.rojo.def':
    'Audit status assigned to top-privilege accounts (sysadmin, superuser, global db_owner). TejonMap blocks scanning with zero exceptions to protect production.',
  'helpCenter.gloss.sha256.term': 'SHA-256 Chain (Audit & Installer)',
  'helpCenter.gloss.sha256.def':
    'Cryptographic digest used both to detect tampering in the local security audit log and to verify installer integrity before updating.',
  'helpCenter.gloss.tejonmapRo.term': 'tejonmap_ro',
  'helpCenter.gloss.tejonmapRo.def':
    'Conventional name for the recommended least-privilege read-only metadata account (VIEW ANY DEFINITION / pg_read_all_stats) generated by TejonMap.',
  'helpCenter.gloss.vault.term': 'Local Vault (Master Passphrase)',
  'helpCenter.gloss.vault.def':
    'Optional cryptographic lock on the local SQLite catalog. When locked, no one can view servers or notes without entering the Master Passphrase.',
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
  'helpCenter.shortcuts.s3Desc': 'Execute the active SQL query inside SQL Queries.',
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
    'Check whether an IT enterprise policy disables update checks or if a corporate proxy/firewall blocks api.github.com. You can always download the official installer manually from GitHub Releases.',
}
