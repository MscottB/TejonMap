import { t } from '../i18n'
import type {
  AccessGovernanceReport,
  DatabaseActivitySummary,
  LineageRoutine,
  ObjectLineage,
  ServerActivity,
  AIConfigView,
  AIConnectionTestResult,
  AIProviderConfig,
  AnnotationRecord,
  ApplicationAssetRecord,
  ApplicationAssetSuggestion,
  ApplicationCoverageReport,
  ApplicationDetailView,
  ApplicationFilter,
  ApplicationRecord,
  AssetApplicationLink,
  MigrateAppLabelsResult,
  AppStatus,
  AskAIRequest,
  AskAIResult,
  AuditReport,
  BaselineDetail,
  BaselineFilter,
  BaselineRecord,
  BindManualLinkRequest,
  CascadeRequest,
  CascadeResult,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  ColumnUsageReport,
  CompareBaselinesRequest,
  ContextPresetRecord,
  ContextRelationDiscoveryRequest,
  ContextRelationDiscoveryResult,
  CreateBaselineRequest,
  ResolveLabelsRequest,
  VirtualRelationRequest,
  DatabaseCatalogView,
  DatabaseRecord,
  DiffReport,
  ExecuteReadOnlyQueryRequest,
  ExportBundleRequest,
  ExportReadOnlyQueryRequest,
  ExportReadOnlyQueryResult,
  ExportRequest,
  ExportResult,
  FormatDiffReportRequest,
  GrantAmberOverrideRequest,
  GraphFilter,
  GraphPayload,
  ImportBundleResult,
  ImportPreview,
  ImportTeamBundleRequest,
  LogbookOverview,
  LogbookSearchRequest,
  LogbookSearchResult,
  ManualLinkRecord,
  MatchDatabasesRequest,
  MatchDatabasesResult,
  ObjectDetail,
  PreviewBundleRequest,
  PrincipalAccessDetail,
  PrincipalAccessView,
  GeneratedReport,
  ReportCatalogMeta,
  ReportPresetRecord,
  ReportPreview,
  ReportRequest,
  SaveReportPresetRequest,
  PrincipalCustody,
  PrincipalRecord,
  ReadOnlyQueryResult,
  RoutineHit,
  RoutineRecord,
  SaveApplicationAssetsRequest,
  SaveApplicationRequest,
  SavePrincipalCustodyRequest,
  SaveServerRequest,
  SavedQueryRecord,
  SearchCatalogRequest,
  SearchResults,
  SecurityAuditFilter,
  SecurityAuditPage,
  SecurityAuditVerification,
  ServerView,
  SmartContextRequest,
  SmartContextResult,
  StartScanRequest,
  TargetAccessView,
  UnsubscribeFn,
  UpdateActionResult,
  UpdateBaselineMetaRequest,
  UpdateCheckResult,
  UpdateSettings,
  UpsertAnnotationRequest,
  UpsertCatalogDependencyRequest,
  WorkspaceInfo,
} from './models'

export * from './models'

export interface TejonApi {
  getAppStatus(): Promise<AppStatus>
  setLocale?(locale: string): Promise<string>
  setUnsavedChanges?(dirty: boolean): Promise<void>
  acceptDisclaimer(): Promise<void>
  unlockVault(pass: string): Promise<void>
  setMasterPassphrase(pass: string): Promise<void>
  lockVault?(): Promise<void>
  changeMasterPassphrase?(currentPass: string, newPass: string): Promise<void>
  disableMasterPassphrase?(currentPass: string): Promise<void>

  listServers(): Promise<ServerView[]>
  saveServer(req: SaveServerRequest): Promise<ServerView>
  deleteServer(id: string): Promise<void>
  deleteDatabase?(databaseId: string): Promise<void>
  testConnectionDraft?(req: SaveServerRequest): Promise<AuditReport>
  testAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  getReadOnlyScript(id: string): Promise<string>
  grantAmberOverride?(req: GrantAmberOverrideRequest): Promise<ServerView>
  revokeAmberOverride?(serverID: string): Promise<ServerView>
  listSecurityAuditLog?(filter: SecurityAuditFilter): Promise<SecurityAuditPage>
  verifySecurityAuditLog?(): Promise<SecurityAuditVerification>
  exportSecurityAuditLog?(format: 'csv' | 'json' | string, filter: SecurityAuditFilter): Promise<string>
  startScan(id: string, ephemeralPassword: string): Promise<string>
  startScanWithOptions?(req: StartScanRequest): Promise<string>
  pauseScan?(id: string): Promise<void>
  resumeScan?(id: string): Promise<void>
  cancelScan(id: string): Promise<void>

  getAIConfig(): Promise<AIConfigView>
  saveAIConfig(cfg: AIProviderConfig, apiKey: string): Promise<void>
  deleteAIAPIKey?(providerID: string): Promise<void>
  testAIConnection?(cfg: AIProviderConfig, apiKey: string): Promise<AIConnectionTestResult>
  listAIModels?(cfg: AIProviderConfig, apiKey: string): Promise<string[]>

  selectBundleFile?(): Promise<string>
  exportTeamBundle(req: ExportBundleRequest): Promise<string>
  previewTeamBundle(req: PreviewBundleRequest): Promise<ImportPreview>
  importTeamBundle(req: ImportTeamBundleRequest): Promise<ImportBundleResult>
  listWorkspaces?(): Promise<WorkspaceInfo[]>
  switchWorkspace?(workspaceID: string): Promise<WorkspaceInfo>
  renameWorkspace?(workspaceID: string, newName: string): Promise<WorkspaceInfo>
  deleteWorkspace?(workspaceID: string): Promise<void>

  getGraph?(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  bindManualLink?(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  deleteManualLink?(id: string): Promise<void>
  searchCatalog?(query: string): Promise<SearchResults>
  searchCatalogWithOptions?(req: SearchCatalogRequest): Promise<SearchResults>
  traceColumnUsage?(objectID: string, columnName: string): Promise<ColumnUsageReport>
  getObjectDetail?(objectID: string): Promise<ObjectDetail>
  getRoutineDetail?(routineID: string): Promise<RoutineRecord>
  findReferencingRoutines?(databaseID: string, tableName: string, columnName: string): Promise<RoutineHit[]>
  listPrincipals?(serverID: string, query: string): Promise<PrincipalRecord[]>
  listServerDatabases?(serverID: string): Promise<DatabaseRecord[]>
  listDatabaseCatalog?(databaseID: string): Promise<DatabaseCatalogView>
  queryPrincipalAccess?(principalID: string): Promise<PrincipalAccessView>
  queryTargetAccess?(serverID: string, dbName: string, objectName: string): Promise<TargetAccessView>
  upsertAnnotation?(req: UpsertAnnotationRequest): Promise<AnnotationRecord>
  listAnnotations?(targetKind: string, targetKeyPrefix: string): Promise<AnnotationRecord[]>
  deleteAnnotation?(id: string): Promise<void>
  importAnnotationDraftsJSON?(rawJSON: string): Promise<AnnotationRecord[]>
  upsertCatalogDependency?(req: UpsertCatalogDependencyRequest): Promise<CatalogDependencyRecord>
  listCatalogDependencies?(keyPrefix: string): Promise<CatalogDependencyRecord[]>
  deleteCatalogDependency?(id: string): Promise<void>
  askAIAboutCatalog?(req: AskAIRequest): Promise<AskAIResult>
  expandOneHopFK?(objectIDs: string[]): Promise<string[]>
  expandReferencingRoutines?(objectIDs: string[]): Promise<string[]>
  buildManualInferencePrompt?(req: ExportRequest): Promise<string>
  previewAIContext?(req: ExportRequest): Promise<ExportResult>
  saveAIContextFile?(req: ExportRequest): Promise<string>
  listPresets?(): Promise<ContextPresetRecord[]>
  savePreset?(preset: ContextPresetRecord): Promise<ContextPresetRecord>
  deletePreset?(id: string): Promise<void>
  inferDescriptionsWithAI?(req: ExportRequest): Promise<AnnotationRecord[]>
  listSavedQueries?(
    serverID: string,
    databaseID: string,
    groupName: string,
    tag: string,
    onlyFavorites: boolean,
    search: string
  ): Promise<SavedQueryRecord[]>
  saveSavedQuery?(rec: SavedQueryRecord): Promise<SavedQueryRecord>
  deleteSavedQuery?(id: string): Promise<void>
  executeReadOnlyQuery?(req: ExecuteReadOnlyQueryRequest): Promise<ReadOnlyQueryResult>
  cancelReadOnlyQuery?(runID: string): Promise<void>
  exportReadOnlyQueryToFile?(req: ExportReadOnlyQueryRequest): Promise<ExportReadOnlyQueryResult>
  cancelQueryExport?(exportID: string): Promise<void>
  exportSavedQueriesJSON?(ids: string[]): Promise<string>
  importSavedQueriesJSON?(rawJSON: string, defaultServerID: string): Promise<SavedQueryRecord[]>
  saveTextExportFile?(
    defaultFilename: string,
    filterName: string,
    filterPattern: string,
    content: string
  ): Promise<string>
  saveBinaryExportFile?(
    defaultFilename: string,
    filterName: string,
    filterPattern: string,
    base64Data: string
  ): Promise<string>
  listCatalogBookmarks?(
    targetKind: string,
    groupName: string,
    tag: string,
    onlyFavorites: boolean,
    search: string
  ): Promise<CatalogBookmarkRecord[]>
  upsertCatalogBookmark?(rec: CatalogBookmarkRecord): Promise<CatalogBookmarkRecord>
  deleteCatalogBookmark?(targetKind: string, targetID: string): Promise<void>
  suggestSmartContext?(req: SmartContextRequest): Promise<SmartContextResult>
  discoverContextRelations?(req: ContextRelationDiscoveryRequest): Promise<ContextRelationDiscoveryResult>
  confirmVirtualRelation?(req: VirtualRelationRequest): Promise<CatalogDependencyRecord>
  dismissInferredRelation?(relationKey: string): Promise<void>
  resetDismissedRelations?(): Promise<void>
  resolveCatalogLabels?(req: ResolveLabelsRequest): Promise<Record<string, string>>
  searchLogbook?(req: LogbookSearchRequest): Promise<LogbookSearchResult>
  getLogbookOverview?(serverID: string, databaseID: string): Promise<LogbookOverview>
  getUpdateSettings?(): Promise<UpdateSettings>
  setAutoCheckUpdates?(enabled: boolean): Promise<UpdateSettings>
  checkForUpdates?(): Promise<UpdateCheckResult>
  downloadAndInstallUpdate?(): Promise<UpdateActionResult>
  cancelUpdateDownload?(): Promise<void>
  openReleasePage?(rawURL: string): Promise<void>
  getServerAccessGovernance?(serverID: string): Promise<AccessGovernanceReport>
  getServerActivity?(serverID: string): Promise<ServerActivity>
  listServerDatabaseActivity?(serverID: string): Promise<Record<string, DatabaseActivitySummary>>
  getObjectLineage?(objectID: string): Promise<ObjectLineage>
  getRoutineLineage?(routineID: string): Promise<LineageRoutine>
  getExecutionCascade?(req: CascadeRequest): Promise<CascadeResult>
  getPrincipalAccessDetail?(serverID: string, principalID: string): Promise<PrincipalAccessDetail>
  getConsolidatedPrincipalAccessDetail?(serverID: string, principalIDs: string[]): Promise<PrincipalAccessDetail>
  savePrincipalCustody?(req: SavePrincipalCustodyRequest): Promise<PrincipalCustody>
  createDatabaseBaseline?(req: CreateBaselineRequest): Promise<BaselineRecord>
  listDatabaseBaselines?(filter: BaselineFilter): Promise<BaselineRecord[]>
  getDatabaseBaseline?(id: string): Promise<BaselineDetail>
  updateDatabaseBaselineMeta?(req: UpdateBaselineMetaRequest): Promise<BaselineRecord>
  deleteDatabaseBaseline?(id: string): Promise<void>
  compareDatabaseStates?(req: CompareBaselinesRequest): Promise<DiffReport>
  formatDiffReport?(req: FormatDiffReportRequest): Promise<string>
  matchDatabasesByIdentifiers?(req: MatchDatabasesRequest): Promise<MatchDatabasesResult>
  listApplications?(filter: ApplicationFilter): Promise<ApplicationRecord[]>
  saveApplication?(req: SaveApplicationRequest): Promise<ApplicationRecord>
  deleteApplication?(id: string): Promise<void>
  getApplicationDetail?(id: string): Promise<ApplicationDetailView>
  saveApplicationAssets?(req: SaveApplicationAssetsRequest): Promise<ApplicationAssetRecord[]>
  deleteApplicationAsset?(id: string): Promise<void>
  unlinkApplicationAsset?(applicationID: string, assetKind: string, assetKey: string): Promise<void>
  listApplicationsForAsset?(assetKind: string, assetKey: string): Promise<ApplicationRecord[]>
  listAllApplicationAssetLinks?(): Promise<AssetApplicationLink[]>
  migrateBookmarkAppLabelsToApplications?(): Promise<MigrateAppLabelsResult>
  suggestApplicationAssets?(appID: string): Promise<ApplicationAssetSuggestion[]>
  getApplicationCoverageMatrix?(): Promise<ApplicationCoverageReport>
  formatApplicationReport?(appID: string, format: string): Promise<string>
  getReportCatalogMeta?(): Promise<ReportCatalogMeta>
  previewCustomReport?(req: ReportRequest): Promise<ReportPreview>
  generateCustomReport?(req: ReportRequest): Promise<GeneratedReport>
  listReportPresets?(): Promise<ReportPresetRecord[]>
  saveReportPreset?(req: SaveReportPresetRequest): Promise<ReportPresetRecord>
  deleteReportPreset?(id: string): Promise<void>

  eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn
}

interface WailsServiceProxy {
  GetAppStatus(): Promise<AppStatus>
  SetLocale(locale: string): Promise<string>
  SetUnsavedChanges(dirty: boolean): Promise<void>
  AcceptDisclaimer(): Promise<void>
  UnlockVault(pass: string): Promise<void>
  SetMasterPassphrase(pass: string): Promise<void>
  LockVault(): Promise<void>
  ChangeMasterPassphrase(currentPass: string, newPass: string): Promise<void>
  DisableMasterPassphrase(currentPass: string): Promise<void>
  ListServers(): Promise<ServerView[]>
  SaveServer(req: SaveServerRequest): Promise<ServerView>
  DeleteServer(id: string): Promise<void>
  DeleteDatabase?(databaseId: string): Promise<void>
  TestConnectionDraft(req: SaveServerRequest): Promise<AuditReport>
  TestAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  GetReadOnlyScript(id: string): Promise<string>
  GrantAmberOverride(req: GrantAmberOverrideRequest): Promise<ServerView>
  RevokeAmberOverride(serverID: string): Promise<ServerView>
  ListSecurityAuditLog(filter: SecurityAuditFilter): Promise<SecurityAuditPage>
  VerifySecurityAuditLog(): Promise<SecurityAuditVerification>
  ExportSecurityAuditLog(format: string, filter: SecurityAuditFilter): Promise<string>
  StartScan(id: string, ephemeralPassword: string): Promise<string>
  StartScanWithOptions(req: StartScanRequest): Promise<string>
  PauseScan(id: string): Promise<void>
  ResumeScan(id: string): Promise<void>
  CancelScan(id: string): Promise<void>
  GetGraph(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  BindManualLink(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  DeleteManualLink(id: string): Promise<void>
  SearchCatalog(query: string): Promise<SearchResults>
  SearchCatalogWithOptions?(req: SearchCatalogRequest): Promise<SearchResults>
  TraceColumnUsage?(objectID: string, columnName: string): Promise<ColumnUsageReport>
  GetObjectDetail(objectID: string): Promise<ObjectDetail>
  GetRoutineDetail(routineID: string): Promise<RoutineRecord>
  FindReferencingRoutines(databaseID: string, tableName: string, columnName: string): Promise<RoutineHit[]>
  ListPrincipals(serverID: string, query: string): Promise<PrincipalRecord[]>
  ListServerDatabases(serverID: string): Promise<DatabaseRecord[]>
  ListDatabaseCatalog(databaseID: string): Promise<DatabaseCatalogView>
  QueryPrincipalAccess(principalID: string): Promise<PrincipalAccessView>
  QueryTargetAccess(serverID: string, dbName: string, objectName: string): Promise<TargetAccessView>
  UpsertAnnotation(req: UpsertAnnotationRequest): Promise<AnnotationRecord>
  ListAnnotations(targetKind: string, targetKeyPrefix: string): Promise<AnnotationRecord[]>
  ImportAnnotationDraftsJSON(rawJSON: string): Promise<AnnotationRecord[]>
  ExpandOneHopFK(objectIDs: string[]): Promise<string[]>
  ExpandReferencingRoutines(objectIDs: string[]): Promise<string[]>
  BuildManualInferencePrompt(req: ExportRequest): Promise<string>
  PreviewAIContext(req: ExportRequest): Promise<ExportResult>
  SaveAIContextFile(req: ExportRequest): Promise<string>
  ListPresets(): Promise<ContextPresetRecord[]>
  SavePreset(preset: ContextPresetRecord): Promise<ContextPresetRecord>
  DeletePreset(id: string): Promise<void>
  GetAIConfig(): Promise<AIConfigView>
  SaveAIConfig(cfg: AIProviderConfig, apiKey: string): Promise<void>
  DeleteAIAPIKey(providerID: string): Promise<void>
  TestAIConnection(cfg: AIProviderConfig, apiKey: string): Promise<AIConnectionTestResult>
  ListAIModels(cfg: AIProviderConfig, apiKey: string): Promise<string[]>
  InferDescriptionsWithAI(req: ExportRequest): Promise<AnnotationRecord[]>
  ListSavedQueries(
    serverID: string,
    databaseID: string,
    groupName: string,
    tag: string,
    onlyFavorites: boolean,
    search: string
  ): Promise<SavedQueryRecord[]>
  SaveSavedQuery(rec: SavedQueryRecord): Promise<SavedQueryRecord>
  DeleteSavedQuery(id: string): Promise<void>
  ExecuteReadOnlyQuery(req: ExecuteReadOnlyQueryRequest): Promise<ReadOnlyQueryResult>
  CancelReadOnlyQuery(runID: string): Promise<void>
  ExportReadOnlyQueryToFile(req: ExportReadOnlyQueryRequest): Promise<ExportReadOnlyQueryResult>
  CancelQueryExport(exportID: string): Promise<void>
  ExportSavedQueriesJSON(ids: string[]): Promise<string>
  ImportSavedQueriesJSON(rawJSON: string, defaultServerID: string): Promise<SavedQueryRecord[]>
  SaveTextExportFile(
    defaultFilename: string,
    filterName: string,
    filterPattern: string,
    content: string
  ): Promise<string>
  SaveBinaryExportFile?(
    defaultFilename: string,
    filterName: string,
    filterPattern: string,
    base64Data: string
  ): Promise<string>
  ListCatalogBookmarks(
    targetKind: string,
    groupName: string,
    tag: string,
    onlyFavorites: boolean,
    search: string
  ): Promise<CatalogBookmarkRecord[]>
  UpsertCatalogBookmark(rec: CatalogBookmarkRecord): Promise<CatalogBookmarkRecord>
  DeleteCatalogBookmark(targetKind: string, targetID: string): Promise<void>
  SuggestSmartContext(req: SmartContextRequest): Promise<SmartContextResult>
  SelectBundleFile(): Promise<string>
  ExportTeamBundle(req: ExportBundleRequest): Promise<string>
  PreviewTeamBundle(req: PreviewBundleRequest): Promise<ImportPreview>
  ImportTeamBundle(req: ImportTeamBundleRequest): Promise<ImportBundleResult>
  ListWorkspaces(): Promise<WorkspaceInfo[]>
  SwitchWorkspace(workspaceID: string): Promise<WorkspaceInfo>
  RenameWorkspace(workspaceID: string, newName: string): Promise<WorkspaceInfo>
  DeleteWorkspace(workspaceID: string): Promise<void>
  DeleteAnnotation(id: string): Promise<void>
  UpsertCatalogDependency(req: UpsertCatalogDependencyRequest): Promise<CatalogDependencyRecord>
  ListCatalogDependencies(keyPrefix: string): Promise<CatalogDependencyRecord[]>
  DeleteCatalogDependency(id: string): Promise<void>
  AskAIAboutCatalog(req: AskAIRequest): Promise<AskAIResult>
  SearchLogbook(req: LogbookSearchRequest): Promise<LogbookSearchResult>
  GetLogbookOverview(serverID: string, databaseID: string): Promise<LogbookOverview>
  GetUpdateSettings(): Promise<UpdateSettings>
  SetAutoCheckUpdates(enabled: boolean): Promise<UpdateSettings>
  CheckForUpdates(): Promise<UpdateCheckResult>
  DownloadAndInstallUpdate(): Promise<UpdateActionResult>
  CancelUpdateDownload(): Promise<void>
  OpenReleasePage(rawURL: string): Promise<void>
  GetServerAccessGovernance(serverID: string): Promise<AccessGovernanceReport>
  GetServerActivity(serverID: string): Promise<ServerActivity>
  ListServerDatabaseActivity(serverID: string): Promise<Record<string, DatabaseActivitySummary>>
  GetObjectLineage(objectID: string): Promise<ObjectLineage>
  GetRoutineLineage(routineID: string): Promise<LineageRoutine>
  GetExecutionCascade(req: CascadeRequest): Promise<CascadeResult>
  GetPrincipalAccessDetail(serverID: string, principalID: string): Promise<PrincipalAccessDetail>
  GetConsolidatedPrincipalAccessDetail?(serverID: string, principalIDs: string[]): Promise<PrincipalAccessDetail>
  SavePrincipalCustody(req: SavePrincipalCustodyRequest): Promise<PrincipalCustody>
  CreateDatabaseBaseline(req: CreateBaselineRequest): Promise<BaselineRecord>
  ListDatabaseBaselines(filter: BaselineFilter): Promise<BaselineRecord[]>
  GetDatabaseBaseline(id: string): Promise<BaselineDetail>
  UpdateDatabaseBaselineMeta(req: UpdateBaselineMetaRequest): Promise<BaselineRecord>
  DeleteDatabaseBaseline(id: string): Promise<void>
  CompareDatabaseStates(req: CompareBaselinesRequest): Promise<DiffReport>
  FormatDiffReport(req: FormatDiffReportRequest): Promise<string>
  MatchDatabasesByIdentifiers(req: MatchDatabasesRequest): Promise<MatchDatabasesResult>
  ListApplications(filter: ApplicationFilter): Promise<ApplicationRecord[]>
  SaveApplication(req: SaveApplicationRequest): Promise<ApplicationRecord>
  DeleteApplication(id: string): Promise<void>
  GetApplicationDetail(id: string): Promise<ApplicationDetailView>
  SaveApplicationAssets(req: SaveApplicationAssetsRequest): Promise<ApplicationAssetRecord[]>
  DeleteApplicationAsset(id: string): Promise<void>
  UnlinkApplicationAsset?(applicationID: string, assetKind: string, assetKey: string): Promise<void>
  ListApplicationsForAsset(assetKind: string, assetKey: string): Promise<ApplicationRecord[]>
  ListAllApplicationAssetLinks?(): Promise<AssetApplicationLink[]>
  MigrateBookmarkAppLabelsToApplications?(): Promise<MigrateAppLabelsResult>
  SuggestApplicationAssets(appID: string): Promise<ApplicationAssetSuggestion[]>
  GetApplicationCoverageMatrix(): Promise<ApplicationCoverageReport>
  FormatApplicationReport(appID: string, format: string): Promise<string>
  GetReportCatalogMeta(): Promise<ReportCatalogMeta>
  PreviewCustomReport(req: ReportRequest): Promise<ReportPreview>
  GenerateCustomReport(req: ReportRequest): Promise<GeneratedReport>
  ListReportPresets(): Promise<ReportPresetRecord[]>
  SaveReportPreset(req: SaveReportPresetRequest): Promise<ReportPresetRecord>
  DeleteReportPreset(id: string): Promise<void>
  DiscoverContextRelations?(req: ContextRelationDiscoveryRequest): Promise<ContextRelationDiscoveryResult>
  ConfirmVirtualRelation?(req: VirtualRelationRequest): Promise<CatalogDependencyRecord>
  DismissInferredRelation?(relationKey: string): Promise<void>
  ResetDismissedRelations?(): Promise<void>
  ResolveCatalogLabels?(req: ResolveLabelsRequest): Promise<Record<string, string>>
}

interface WailsWindow extends Window {
  go?: {
    app?: {
      Service?: WailsServiceProxy
    }
  }
  runtime?: {
    EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => UnsubscribeFn
  }
}

function getWailsService(): WailsServiceProxy | undefined {
  if (typeof window === 'undefined') return undefined
  return (window as WailsWindow).go?.app?.Service
}

let apiOverride: TejonApi | null = null

export function setApiOverride(customApi: TejonApi): void {
  apiOverride = customApi
}

export function resetApiOverride(): void {
  apiOverride = null
}

function wailsApi(): TejonApi | null {
  const svc = getWailsService()
  if (!svc) return null
  return {
    getAppStatus: () => svc.GetAppStatus(),
    setLocale: (locale) => svc.SetLocale(locale),
    setUnsavedChanges: (dirty) => svc.SetUnsavedChanges(dirty),
    acceptDisclaimer: () => svc.AcceptDisclaimer(),
    unlockVault: (pass) => svc.UnlockVault(pass),
    setMasterPassphrase: (pass) => svc.SetMasterPassphrase(pass),
    lockVault: () => svc.LockVault(),
    changeMasterPassphrase: (cur, next) => svc.ChangeMasterPassphrase(cur, next),
    disableMasterPassphrase: (cur) => svc.DisableMasterPassphrase(cur),
    listServers: () => svc.ListServers(),
    saveServer: (req) => svc.SaveServer(req),
    deleteServer: (id) => svc.DeleteServer(id),
    deleteDatabase: (databaseId) =>
      typeof svc.DeleteDatabase === 'function' ? svc.DeleteDatabase(databaseId) : Promise.resolve(),
    testConnectionDraft: (req) => svc.TestConnectionDraft(req),
    testAndAuditServer: (id, ephemeralPassword) => svc.TestAndAuditServer(id, ephemeralPassword),
    getReadOnlyScript: (id) => svc.GetReadOnlyScript(id),
    grantAmberOverride: (req) => svc.GrantAmberOverride(req),
    revokeAmberOverride: (serverID) => svc.RevokeAmberOverride(serverID),
    listSecurityAuditLog: (filter) => svc.ListSecurityAuditLog(filter),
    verifySecurityAuditLog: () => svc.VerifySecurityAuditLog(),
    exportSecurityAuditLog: (format, filter) => svc.ExportSecurityAuditLog(format, filter),
    startScan: (id, ephemeralPassword) => svc.StartScan(id, ephemeralPassword),
    startScanWithOptions: (req) => svc.StartScanWithOptions(req),
    pauseScan: (id) => svc.PauseScan(id),
    resumeScan: (id) => svc.ResumeScan(id),
    cancelScan: (id) => svc.CancelScan(id),
    getAIConfig: () => svc.GetAIConfig(),
    saveAIConfig: (cfg, apiKey) => svc.SaveAIConfig(cfg, apiKey),
    deleteAIAPIKey: (providerID) => svc.DeleteAIAPIKey(providerID),
    testAIConnection: (cfg, apiKey) => svc.TestAIConnection(cfg, apiKey),
    listAIModels: (cfg, apiKey) => svc.ListAIModels(cfg, apiKey),
    selectBundleFile: () => svc.SelectBundleFile(),
    exportTeamBundle: (req) => svc.ExportTeamBundle(req),
    previewTeamBundle: (req) => svc.PreviewTeamBundle(req),
    importTeamBundle: (req) => svc.ImportTeamBundle(req),
    listWorkspaces: () => svc.ListWorkspaces(),
    switchWorkspace: (workspaceID) => svc.SwitchWorkspace(workspaceID),
    renameWorkspace: (workspaceID, newName) => svc.RenameWorkspace(workspaceID, newName),
    deleteWorkspace: (workspaceID) => svc.DeleteWorkspace(workspaceID),
    getGraph: (level, focusID, objectIDs, filter) => svc.GetGraph(level, focusID, objectIDs, filter),
    bindManualLink: (req) => svc.BindManualLink(req),
    deleteManualLink: (id) => svc.DeleteManualLink(id),
    searchCatalog: (query) => svc.SearchCatalog(query),
    searchCatalogWithOptions: (req) =>
      typeof svc.SearchCatalogWithOptions === 'function'
        ? svc.SearchCatalogWithOptions(req)
        : svc.SearchCatalog(req.query),
    traceColumnUsage: (objectID, columnName) =>
      typeof svc.TraceColumnUsage === 'function'
        ? svc.TraceColumnUsage(objectID, columnName)
        : Promise.reject(new Error('TraceColumnUsage is unavailable')),
    getObjectDetail: (objectID) => svc.GetObjectDetail(objectID),
    getRoutineDetail: (routineID) => svc.GetRoutineDetail(routineID),
    findReferencingRoutines: (databaseID, tableName, columnName) =>
      svc.FindReferencingRoutines(databaseID, tableName, columnName),
    listPrincipals: (serverID, query) => svc.ListPrincipals(serverID, query),
    listServerDatabases: (serverID) => svc.ListServerDatabases(serverID),
    listDatabaseCatalog: (databaseID) => svc.ListDatabaseCatalog(databaseID),
    queryPrincipalAccess: (principalID) => svc.QueryPrincipalAccess(principalID),
    queryTargetAccess: (serverID, dbName, objectName) => svc.QueryTargetAccess(serverID, dbName, objectName),
    upsertAnnotation: (req) => svc.UpsertAnnotation(req),
    listAnnotations: (targetKind, targetKeyPrefix) => svc.ListAnnotations(targetKind, targetKeyPrefix),
    deleteAnnotation: (id) => svc.DeleteAnnotation(id),
    importAnnotationDraftsJSON: (rawJSON) => svc.ImportAnnotationDraftsJSON(rawJSON),
    upsertCatalogDependency: (req) => svc.UpsertCatalogDependency(req),
    listCatalogDependencies: (keyPrefix) => svc.ListCatalogDependencies(keyPrefix),
    deleteCatalogDependency: (id) => svc.DeleteCatalogDependency(id),
    askAIAboutCatalog: (req) => svc.AskAIAboutCatalog(req),
    expandOneHopFK: (objectIDs) => svc.ExpandOneHopFK(objectIDs),
    expandReferencingRoutines: (objectIDs) => svc.ExpandReferencingRoutines(objectIDs),
    buildManualInferencePrompt: (req) => svc.BuildManualInferencePrompt(req),
    previewAIContext: (req) => svc.PreviewAIContext(req),
    saveAIContextFile: (req) => svc.SaveAIContextFile(req),
    listPresets: () => svc.ListPresets(),
    savePreset: (preset) => svc.SavePreset(preset),
    deletePreset: (id) => svc.DeletePreset(id),
    inferDescriptionsWithAI: (req) => svc.InferDescriptionsWithAI(req),
    listSavedQueries: (serverID, databaseID, groupName, tag, onlyFavorites, search) =>
      svc.ListSavedQueries(serverID, databaseID, groupName, tag, onlyFavorites, search),
    saveSavedQuery: (rec) => svc.SaveSavedQuery(rec),
    deleteSavedQuery: (id) => svc.DeleteSavedQuery(id),
    executeReadOnlyQuery: (req) => svc.ExecuteReadOnlyQuery(req),
    cancelReadOnlyQuery: (runID) => svc.CancelReadOnlyQuery(runID),
    exportReadOnlyQueryToFile: (req) => svc.ExportReadOnlyQueryToFile(req),
    cancelQueryExport: (exportID) => svc.CancelQueryExport(exportID),
    exportSavedQueriesJSON: (ids) => svc.ExportSavedQueriesJSON(ids),
    importSavedQueriesJSON: (rawJSON, defaultServerID) => svc.ImportSavedQueriesJSON(rawJSON, defaultServerID),
    saveTextExportFile: (defaultFilename, filterName, filterPattern, content) =>
      svc.SaveTextExportFile(defaultFilename, filterName, filterPattern, content),
    saveBinaryExportFile: (defaultFilename, filterName, filterPattern, base64Data) =>
      typeof svc.SaveBinaryExportFile === 'function'
        ? svc.SaveBinaryExportFile(defaultFilename, filterName, filterPattern, base64Data)
        : Promise.resolve(''),
    listCatalogBookmarks: (targetKind, groupName, tag, onlyFavorites, search) =>
      svc.ListCatalogBookmarks(targetKind, groupName, tag, onlyFavorites, search),
    upsertCatalogBookmark: (rec) => svc.UpsertCatalogBookmark(rec),
    deleteCatalogBookmark: (targetKind, targetID) => svc.DeleteCatalogBookmark(targetKind, targetID),
    suggestSmartContext: (req) => svc.SuggestSmartContext(req),
    searchLogbook: (req) => svc.SearchLogbook(req),
    getLogbookOverview: (serverID, databaseID) => svc.GetLogbookOverview(serverID, databaseID),
    getUpdateSettings: () => svc.GetUpdateSettings(),
    setAutoCheckUpdates: (enabled) => svc.SetAutoCheckUpdates(enabled),
    checkForUpdates: () => svc.CheckForUpdates(),
    downloadAndInstallUpdate: () => svc.DownloadAndInstallUpdate(),
    cancelUpdateDownload: () => svc.CancelUpdateDownload(),
    openReleasePage: (rawURL) => svc.OpenReleasePage(rawURL),
    getServerAccessGovernance: (serverID) => svc.GetServerAccessGovernance(serverID),
    getServerActivity: (serverID) => svc.GetServerActivity(serverID),
    listServerDatabaseActivity: (serverID) => svc.ListServerDatabaseActivity(serverID),
    getObjectLineage: (objectID) => svc.GetObjectLineage(objectID),
    getRoutineLineage: (routineID) => svc.GetRoutineLineage(routineID),
    getExecutionCascade: (req) => svc.GetExecutionCascade(req),
    getPrincipalAccessDetail: (serverID, principalID) => svc.GetPrincipalAccessDetail(serverID, principalID),
    getConsolidatedPrincipalAccessDetail: (serverID, principalIDs) =>
      typeof svc.GetConsolidatedPrincipalAccessDetail === 'function'
        ? svc.GetConsolidatedPrincipalAccessDetail(serverID, principalIDs)
        : svc.GetPrincipalAccessDetail(serverID, principalIDs[0] ?? ''),
    savePrincipalCustody: (req) => svc.SavePrincipalCustody(req),
    createDatabaseBaseline: (req) => svc.CreateDatabaseBaseline(req),
    listDatabaseBaselines: (filter) => svc.ListDatabaseBaselines(filter),
    getDatabaseBaseline: (id) => svc.GetDatabaseBaseline(id),
    updateDatabaseBaselineMeta: (req) => svc.UpdateDatabaseBaselineMeta(req),
    deleteDatabaseBaseline: (id) => svc.DeleteDatabaseBaseline(id),
    compareDatabaseStates: (req) => svc.CompareDatabaseStates(req),
    formatDiffReport: (req) => svc.FormatDiffReport(req),
    matchDatabasesByIdentifiers: (req) => svc.MatchDatabasesByIdentifiers(req),
    listApplications: (filter) => svc.ListApplications(filter),
    saveApplication: (req) => svc.SaveApplication(req),
    deleteApplication: (id) => svc.DeleteApplication(id),
    getApplicationDetail: (id) => svc.GetApplicationDetail(id),
    saveApplicationAssets: (req) => svc.SaveApplicationAssets(req),
    deleteApplicationAsset: (id) => svc.DeleteApplicationAsset(id),
    unlinkApplicationAsset: (applicationID, assetKind, assetKey) =>
      typeof svc.UnlinkApplicationAsset === 'function'
        ? svc.UnlinkApplicationAsset(applicationID, assetKind, assetKey)
        : Promise.resolve(),
    listApplicationsForAsset: (assetKind, assetKey) => svc.ListApplicationsForAsset(assetKind, assetKey),
    listAllApplicationAssetLinks: () =>
      typeof svc.ListAllApplicationAssetLinks === 'function'
        ? svc.ListAllApplicationAssetLinks()
        : Promise.resolve([]),
    migrateBookmarkAppLabelsToApplications: () =>
      typeof svc.MigrateBookmarkAppLabelsToApplications === 'function'
        ? svc.MigrateBookmarkAppLabelsToApplications()
        : Promise.resolve({
            found_bookmarks: 0,
            created_apps: 0,
            linked_assets: 0,
            cleaned_bookmarks: 0,
            skipped_bookmarks: 0,
          }),
    suggestApplicationAssets: (appID) => svc.SuggestApplicationAssets(appID),
    getApplicationCoverageMatrix: () => svc.GetApplicationCoverageMatrix(),
    formatApplicationReport: (appID, format) => svc.FormatApplicationReport(appID, format),
    getReportCatalogMeta: () => svc.GetReportCatalogMeta(),
    previewCustomReport: (req) => svc.PreviewCustomReport(req),
    generateCustomReport: (req) => svc.GenerateCustomReport(req),
    listReportPresets: () => svc.ListReportPresets(),
    saveReportPreset: (req) => svc.SaveReportPreset(req),
    deleteReportPreset: (id) => svc.DeleteReportPreset(id),
    discoverContextRelations: (req) =>
      typeof svc.DiscoverContextRelations === 'function'
        ? svc.DiscoverContextRelations(req)
        : Promise.resolve({
            related_tables: [],
            missing_routine_tables: [],
            related_routines: [],
            related_queries: [],
            relations: [],
            dismissed_count: 0,
          }),
    confirmVirtualRelation: (req) =>
      typeof svc.ConfirmVirtualRelation === 'function'
        ? svc.ConfirmVirtualRelation(req)
        : Promise.reject(new Error('ConfirmVirtualRelation unavailable')),
    dismissInferredRelation: (relationKey) =>
      typeof svc.DismissInferredRelation === 'function'
        ? svc.DismissInferredRelation(relationKey)
        : Promise.resolve(),
    resetDismissedRelations: () =>
      typeof svc.ResetDismissedRelations === 'function'
        ? svc.ResetDismissedRelations()
        : Promise.resolve(),
    resolveCatalogLabels: (req) =>
      typeof svc.ResolveCatalogLabels === 'function'
        ? svc.ResolveCatalogLabels(req)
        : Promise.resolve({}),
    eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn {
      const rt = (window as WailsWindow).runtime
      if (rt?.EventsOn) {
        return rt.EventsOn(eventName, (payload: unknown) => {
          callback(payload as T)
        })
      }
      return () => {}
    },
  }
}

export function getApi(): TejonApi {
  if (apiOverride) return apiOverride
  const native = wailsApi()
  if (native) return native
  throw new Error(t('api.wailsUnavailable'))
}

function requireMethod<K extends keyof TejonApi>(name: K): NonNullable<TejonApi[K]> {
  const client = getApi()
  const fn = client[name]
  if (typeof fn !== 'function') {
    throw new Error(t('api.methodUnavailable', { method: String(name) }))
  }
  return fn as NonNullable<TejonApi[K]>
}

export const api: Required<TejonApi> = {
  getAppStatus: () => getApi().getAppStatus(),
  setLocale: (locale) => requireMethod('setLocale')(locale),
  setUnsavedChanges: (dirty) => {
    const fn = getApi().setUnsavedChanges
    return typeof fn === 'function' ? fn(dirty) : Promise.resolve()
  },
  acceptDisclaimer: () => getApi().acceptDisclaimer(),
  unlockVault: (pass) => getApi().unlockVault(pass),
  setMasterPassphrase: (pass) => getApi().setMasterPassphrase(pass),
  lockVault: () => requireMethod('lockVault')(),
  changeMasterPassphrase: (cur, next) => requireMethod('changeMasterPassphrase')(cur, next),
  disableMasterPassphrase: (cur) => requireMethod('disableMasterPassphrase')(cur),
  listServers: () => getApi().listServers(),
  saveServer: (req) => getApi().saveServer(req),
  deleteServer: (id) => getApi().deleteServer(id),
  deleteDatabase: (databaseId) => {
    const fn = getApi().deleteDatabase
    return typeof fn === 'function' ? fn(databaseId) : Promise.resolve()
  },
  testConnectionDraft: (req) => requireMethod('testConnectionDraft')(req),
  testAndAuditServer: (id, ephemeralPassword) => getApi().testAndAuditServer(id, ephemeralPassword),
  getReadOnlyScript: (id) => getApi().getReadOnlyScript(id),
  grantAmberOverride: (req) => requireMethod('grantAmberOverride')(req),
  revokeAmberOverride: (serverID) => requireMethod('revokeAmberOverride')(serverID),
  listSecurityAuditLog: (filter) => requireMethod('listSecurityAuditLog')(filter),
  verifySecurityAuditLog: () => requireMethod('verifySecurityAuditLog')(),
  exportSecurityAuditLog: (format, filter) => requireMethod('exportSecurityAuditLog')(format, filter),
  startScan: (id, ephemeralPassword) => getApi().startScan(id, ephemeralPassword),
  startScanWithOptions: (req) => requireMethod('startScanWithOptions')(req),
  pauseScan: (id) => requireMethod('pauseScan')(id),
  resumeScan: (id) => requireMethod('resumeScan')(id),
  cancelScan: (id) => getApi().cancelScan(id),
  getAIConfig: () => getApi().getAIConfig(),
  saveAIConfig: (cfg, apiKey) => getApi().saveAIConfig(cfg, apiKey),
  deleteAIAPIKey: (providerID) => requireMethod('deleteAIAPIKey')(providerID),
  testAIConnection: (cfg, apiKey) => requireMethod('testAIConnection')(cfg, apiKey),
  listAIModels: (cfg, apiKey) => requireMethod('listAIModels')(cfg, apiKey),
  selectBundleFile: () => requireMethod('selectBundleFile')(),
  exportTeamBundle: (req) => getApi().exportTeamBundle(req),
  previewTeamBundle: (req) => getApi().previewTeamBundle(req),
  importTeamBundle: (req) => getApi().importTeamBundle(req),
  listWorkspaces: () => requireMethod('listWorkspaces')(),
  switchWorkspace: (workspaceID) => requireMethod('switchWorkspace')(workspaceID),
  renameWorkspace: (workspaceID, newName) => requireMethod('renameWorkspace')(workspaceID, newName),
  deleteWorkspace: (workspaceID) => requireMethod('deleteWorkspace')(workspaceID),
  getGraph: (level, focusID, objectIDs, filter) =>
    requireMethod('getGraph')(level, focusID, objectIDs, filter),
  bindManualLink: (req) => requireMethod('bindManualLink')(req),
  deleteManualLink: (id) => requireMethod('deleteManualLink')(id),
  searchCatalog: (query) => requireMethod('searchCatalog')(query),
  searchCatalogWithOptions: (req) => {
    const fn = getApi().searchCatalogWithOptions
    return typeof fn === 'function' ? fn(req) : requireMethod('searchCatalog')(req.query)
  },
  traceColumnUsage: (objectID, columnName) => requireMethod('traceColumnUsage')(objectID, columnName),
  getObjectDetail: (objectID) => requireMethod('getObjectDetail')(objectID),
  getRoutineDetail: (routineID) => requireMethod('getRoutineDetail')(routineID),
  findReferencingRoutines: (databaseID, tableName, columnName) =>
    requireMethod('findReferencingRoutines')(databaseID, tableName, columnName),
  listPrincipals: (serverID, query) => requireMethod('listPrincipals')(serverID, query),
  listServerDatabases: (serverID) => requireMethod('listServerDatabases')(serverID),
  listDatabaseCatalog: (databaseID) => requireMethod('listDatabaseCatalog')(databaseID),
  queryPrincipalAccess: (principalID) => requireMethod('queryPrincipalAccess')(principalID),
  queryTargetAccess: (serverID, dbName, objectName) =>
    requireMethod('queryTargetAccess')(serverID, dbName, objectName),
  upsertAnnotation: (req) => requireMethod('upsertAnnotation')(req),
  listAnnotations: (targetKind, targetKeyPrefix) =>
    requireMethod('listAnnotations')(targetKind, targetKeyPrefix),
  deleteAnnotation: (id) => requireMethod('deleteAnnotation')(id),
  importAnnotationDraftsJSON: (rawJSON) => requireMethod('importAnnotationDraftsJSON')(rawJSON),
  upsertCatalogDependency: (req) => requireMethod('upsertCatalogDependency')(req),
  listCatalogDependencies: (keyPrefix) => requireMethod('listCatalogDependencies')(keyPrefix),
  deleteCatalogDependency: (id) => requireMethod('deleteCatalogDependency')(id),
  askAIAboutCatalog: (req) => requireMethod('askAIAboutCatalog')(req),
  expandOneHopFK: (objectIDs) => requireMethod('expandOneHopFK')(objectIDs),
  expandReferencingRoutines: (objectIDs) => requireMethod('expandReferencingRoutines')(objectIDs),
  buildManualInferencePrompt: (req) => requireMethod('buildManualInferencePrompt')(req),
  previewAIContext: (req) => requireMethod('previewAIContext')(req),
  saveAIContextFile: (req) => requireMethod('saveAIContextFile')(req),
  listPresets: () => requireMethod('listPresets')(),
  savePreset: (preset) => requireMethod('savePreset')(preset),
  deletePreset: (id) => requireMethod('deletePreset')(id),
  inferDescriptionsWithAI: (req) => requireMethod('inferDescriptionsWithAI')(req),
  listSavedQueries: (serverID, databaseID, groupName, tag, onlyFavorites, search) =>
    requireMethod('listSavedQueries')(serverID, databaseID, groupName, tag, onlyFavorites, search),
  saveSavedQuery: (rec) => requireMethod('saveSavedQuery')(rec),
  deleteSavedQuery: (id) => requireMethod('deleteSavedQuery')(id),
  executeReadOnlyQuery: (req) => requireMethod('executeReadOnlyQuery')(req),
  cancelReadOnlyQuery: (runID) => requireMethod('cancelReadOnlyQuery')(runID),
  exportReadOnlyQueryToFile: (req) => requireMethod('exportReadOnlyQueryToFile')(req),
  cancelQueryExport: (exportID) => requireMethod('cancelQueryExport')(exportID),
  exportSavedQueriesJSON: (ids) => requireMethod('exportSavedQueriesJSON')(ids),
  importSavedQueriesJSON: (rawJSON, defaultServerID) =>
    requireMethod('importSavedQueriesJSON')(rawJSON, defaultServerID),
  saveTextExportFile: (defaultFilename, filterName, filterPattern, content) =>
    requireMethod('saveTextExportFile')(defaultFilename, filterName, filterPattern, content),
  saveBinaryExportFile: (defaultFilename, filterName, filterPattern, base64Data) => {
    const fn = getApi().saveBinaryExportFile
    if (typeof fn === 'function') return fn(defaultFilename, filterName, filterPattern, base64Data)
    return Promise.resolve('')
  },
  listCatalogBookmarks: (targetKind, groupName, tag, onlyFavorites, search) =>
    requireMethod('listCatalogBookmarks')(targetKind, groupName, tag, onlyFavorites, search),
  upsertCatalogBookmark: (rec) => requireMethod('upsertCatalogBookmark')(rec),
  deleteCatalogBookmark: (targetKind, targetID) => requireMethod('deleteCatalogBookmark')(targetKind, targetID),
  suggestSmartContext: (req) => requireMethod('suggestSmartContext')(req),
  discoverContextRelations: (req) => {
    const fn = getApi().discoverContextRelations
    return typeof fn === 'function'
      ? fn(req)
      : Promise.resolve({
          related_tables: [],
          missing_routine_tables: [],
          related_routines: [],
          related_queries: [],
          relations: [],
          dismissed_count: 0,
        })
  },
  confirmVirtualRelation: (req) => requireMethod('confirmVirtualRelation')(req),
  dismissInferredRelation: (relationKey) => {
    const fn = getApi().dismissInferredRelation
    return typeof fn === 'function' ? fn(relationKey) : Promise.resolve()
  },
  resetDismissedRelations: () => {
    const fn = getApi().resetDismissedRelations
    return typeof fn === 'function' ? fn() : Promise.resolve()
  },
  resolveCatalogLabels: (req) => {
    const fn = getApi().resolveCatalogLabels
    return typeof fn === 'function' ? fn(req) : Promise.resolve({})
  },
  searchLogbook: (req) => requireMethod('searchLogbook')(req),
  getLogbookOverview: (serverID, databaseID) => requireMethod('getLogbookOverview')(serverID, databaseID),
  getUpdateSettings: () => requireMethod('getUpdateSettings')(),
  setAutoCheckUpdates: (enabled) => requireMethod('setAutoCheckUpdates')(enabled),
  checkForUpdates: () => requireMethod('checkForUpdates')(),
  downloadAndInstallUpdate: () => requireMethod('downloadAndInstallUpdate')(),
  cancelUpdateDownload: () => requireMethod('cancelUpdateDownload')(),
  openReleasePage: (rawURL) => requireMethod('openReleasePage')(rawURL),
  getServerAccessGovernance: (serverID) => requireMethod('getServerAccessGovernance')(serverID),
  getServerActivity: (serverID) => requireMethod('getServerActivity')(serverID),
  listServerDatabaseActivity: (serverID) => {
    const fn = getApi().listServerDatabaseActivity
    return typeof fn === 'function' ? fn(serverID) : Promise.resolve({})
  },
  getObjectLineage: (objectID) => requireMethod('getObjectLineage')(objectID),
  getRoutineLineage: (routineID) => requireMethod('getRoutineLineage')(routineID),
  getExecutionCascade: (req) => requireMethod('getExecutionCascade')(req),
  getPrincipalAccessDetail: (serverID, principalID) =>
    requireMethod('getPrincipalAccessDetail')(serverID, principalID),
  getConsolidatedPrincipalAccessDetail: (serverID, principalIDs) => {
    const fn = getApi().getConsolidatedPrincipalAccessDetail
    if (typeof fn === 'function') return fn(serverID, principalIDs)
    return requireMethod('getPrincipalAccessDetail')(serverID, principalIDs[0] ?? '')
  },
  savePrincipalCustody: (req) => requireMethod('savePrincipalCustody')(req),
  createDatabaseBaseline: (req) => requireMethod('createDatabaseBaseline')(req),
  listDatabaseBaselines: (filter) => requireMethod('listDatabaseBaselines')(filter),
  getDatabaseBaseline: (id) => requireMethod('getDatabaseBaseline')(id),
  updateDatabaseBaselineMeta: (req) => requireMethod('updateDatabaseBaselineMeta')(req),
  deleteDatabaseBaseline: (id) => requireMethod('deleteDatabaseBaseline')(id),
  compareDatabaseStates: (req) => requireMethod('compareDatabaseStates')(req),
  formatDiffReport: (req) => requireMethod('formatDiffReport')(req),
  matchDatabasesByIdentifiers: (req) => requireMethod('matchDatabasesByIdentifiers')(req),
  listApplications: (filter) => requireMethod('listApplications')(filter),
  saveApplication: (req) => requireMethod('saveApplication')(req),
  deleteApplication: (id) => requireMethod('deleteApplication')(id),
  getApplicationDetail: (id) => requireMethod('getApplicationDetail')(id),
  saveApplicationAssets: (req) => requireMethod('saveApplicationAssets')(req),
  deleteApplicationAsset: (id) => requireMethod('deleteApplicationAsset')(id),
  unlinkApplicationAsset: (applicationID, assetKind, assetKey) => {
    const fn = getApi().unlinkApplicationAsset
    return typeof fn === 'function' ? fn(applicationID, assetKind, assetKey) : Promise.resolve()
  },
  listApplicationsForAsset: (assetKind, assetKey) =>
    requireMethod('listApplicationsForAsset')(assetKind, assetKey),
  listAllApplicationAssetLinks: () => {
    const fn = getApi().listAllApplicationAssetLinks
    return typeof fn === 'function' ? fn() : Promise.resolve([])
  },
  migrateBookmarkAppLabelsToApplications: () => {
    const fn = getApi().migrateBookmarkAppLabelsToApplications
    return typeof fn === 'function'
      ? fn()
      : Promise.resolve({
          found_bookmarks: 0,
          created_apps: 0,
          linked_assets: 0,
          cleaned_bookmarks: 0,
          skipped_bookmarks: 0,
        })
  },
  suggestApplicationAssets: (appID) => requireMethod('suggestApplicationAssets')(appID),
  getApplicationCoverageMatrix: () => requireMethod('getApplicationCoverageMatrix')(),
  formatApplicationReport: (appID, format) => requireMethod('formatApplicationReport')(appID, format),
  getReportCatalogMeta: () => requireMethod('getReportCatalogMeta')(),
  previewCustomReport: (req) => requireMethod('previewCustomReport')(req),
  generateCustomReport: (req) => requireMethod('generateCustomReport')(req),
  listReportPresets: () => {
    const fn = getApi().listReportPresets
    return typeof fn === 'function' ? fn() : Promise.resolve([])
  },
  saveReportPreset: (req) => requireMethod('saveReportPreset')(req),
  deleteReportPreset: (id) => requireMethod('deleteReportPreset')(id),
  eventsOn: (eventName, callback) => getApi().eventsOn(eventName, callback),
}
