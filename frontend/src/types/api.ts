import type {
  AIConfigView,
  AIConnectionTestResult,
  AIProviderConfig,
  AnnotationRecord,
  AppStatus,
  AuditReport,
  BindManualLinkRequest,
  CatalogBookmarkRecord,
  ConflictPolicy,
  ContextPresetRecord,
  DatabaseCatalogView,
  DatabaseRecord,
  ExecuteReadOnlyQueryRequest,
  ExportBundleRequest,
  ExportReadOnlyQueryRequest,
  ExportReadOnlyQueryResult,
  ExportRequest,
  ExportResult,
  GraphFilter,
  GraphPayload,
  ImportPreview,
  ManualLinkRecord,
  ObjectDetail,
  PrincipalAccessView,
  PrincipalRecord,
  ReadOnlyQueryResult,
  RoutineHit,
  RoutineRecord,
  SaveServerRequest,
  SavedQueryRecord,
  SearchResults,
  ServerView,
  SmartContextRequest,
  SmartContextResult,
  TargetAccessView,
  UnsubscribeFn,
  UpsertAnnotationRequest,
} from './models'

export * from './models'

export interface TejonApi {
  getAppStatus(): Promise<AppStatus>
  setLocale?(locale: string): Promise<string>
  acceptDisclaimer(): Promise<void>
  unlockVault(pass: string): Promise<void>
  setMasterPassphrase(pass: string): Promise<void>

  listServers(): Promise<ServerView[]>
  saveServer(req: SaveServerRequest): Promise<ServerView>
  deleteServer(id: string): Promise<void>
  testConnectionDraft?(req: SaveServerRequest): Promise<AuditReport>
  testAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  getReadOnlyScript(id: string): Promise<string>
  startScan(id: string, ephemeralPassword: string): Promise<string>
  cancelScan(id: string): Promise<void>

  getAIConfig(): Promise<AIConfigView>
  saveAIConfig(cfg: AIProviderConfig, apiKey: string): Promise<void>
  deleteAIAPIKey?(providerID: string): Promise<void>
  testAIConnection?(cfg: AIProviderConfig, apiKey: string): Promise<AIConnectionTestResult>
  listAIModels?(cfg: AIProviderConfig, apiKey: string): Promise<string[]>

  selectBundleFile?(): Promise<string>
  exportTeamBundle(req: ExportBundleRequest, targetPath: string): Promise<string>
  previewTeamBundle(filePath: string, passphrase: string): Promise<ImportPreview>
  importTeamBundle(filePath: string, passphrase: string, policy: ConflictPolicy): Promise<ImportPreview>

  getGraph?(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  bindManualLink?(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  deleteManualLink?(id: string): Promise<void>
  searchCatalog?(query: string): Promise<SearchResults>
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
  importAnnotationDraftsJSON?(rawJSON: string): Promise<AnnotationRecord[]>
  expandOneHopFK?(objectIDs: string[]): Promise<string[]>
  expandReferencingRoutines?(objectIDs: string[]): Promise<string[]>
  buildManualInferencePrompt?(req: ExportRequest): Promise<string>
  previewAIContext?(req: ExportRequest): Promise<ExportResult>
  saveAIContextFile?(req: ExportRequest, targetPath: string): Promise<string>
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

  eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn
}

interface WailsServiceProxy {
  GetAppStatus(): Promise<AppStatus>
  SetLocale(locale: string): Promise<string>
  AcceptDisclaimer(): Promise<void>
  UnlockVault(pass: string): Promise<void>
  SetMasterPassphrase(pass: string): Promise<void>
  ListServers(): Promise<ServerView[]>
  SaveServer(req: SaveServerRequest): Promise<ServerView>
  DeleteServer(id: string): Promise<void>
  TestConnectionDraft(req: SaveServerRequest): Promise<AuditReport>
  TestAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  GetReadOnlyScript(id: string): Promise<string>
  StartScan(id: string, ephemeralPassword: string): Promise<string>
  CancelScan(id: string): Promise<void>
  GetGraph(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  BindManualLink(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  DeleteManualLink(id: string): Promise<void>
  SearchCatalog(query: string): Promise<SearchResults>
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
  SaveAIContextFile(req: ExportRequest, targetPath: string): Promise<string>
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
  ExportTeamBundle(req: ExportBundleRequest, targetPath: string): Promise<string>
  PreviewTeamBundle(filePath: string, passphrase: string): Promise<ImportPreview>
  ImportTeamBundle(filePath: string, passphrase: string, policy: ConflictPolicy): Promise<ImportPreview>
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
    acceptDisclaimer: () => svc.AcceptDisclaimer(),
    unlockVault: (pass) => svc.UnlockVault(pass),
    setMasterPassphrase: (pass) => svc.SetMasterPassphrase(pass),
    listServers: () => svc.ListServers(),
    saveServer: (req) => svc.SaveServer(req),
    deleteServer: (id) => svc.DeleteServer(id),
    testConnectionDraft: (req) => svc.TestConnectionDraft(req),
    testAndAuditServer: (id, ephemeralPassword) => svc.TestAndAuditServer(id, ephemeralPassword),
    getReadOnlyScript: (id) => svc.GetReadOnlyScript(id),
    startScan: (id, ephemeralPassword) => svc.StartScan(id, ephemeralPassword),
    cancelScan: (id) => svc.CancelScan(id),
    getAIConfig: () => svc.GetAIConfig(),
    saveAIConfig: (cfg, apiKey) => svc.SaveAIConfig(cfg, apiKey),
    deleteAIAPIKey: (providerID) => svc.DeleteAIAPIKey(providerID),
    testAIConnection: (cfg, apiKey) => svc.TestAIConnection(cfg, apiKey),
    listAIModels: (cfg, apiKey) => svc.ListAIModels(cfg, apiKey),
    selectBundleFile: () => svc.SelectBundleFile(),
    exportTeamBundle: (req, targetPath) => svc.ExportTeamBundle(req, targetPath),
    previewTeamBundle: (filePath, passphrase) => svc.PreviewTeamBundle(filePath, passphrase),
    importTeamBundle: (filePath, passphrase, policy) => svc.ImportTeamBundle(filePath, passphrase, policy),
    getGraph: (level, focusID, objectIDs, filter) => svc.GetGraph(level, focusID, objectIDs, filter),
    bindManualLink: (req) => svc.BindManualLink(req),
    deleteManualLink: (id) => svc.DeleteManualLink(id),
    searchCatalog: (query) => svc.SearchCatalog(query),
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
    importAnnotationDraftsJSON: (rawJSON) => svc.ImportAnnotationDraftsJSON(rawJSON),
    expandOneHopFK: (objectIDs) => svc.ExpandOneHopFK(objectIDs),
    expandReferencingRoutines: (objectIDs) => svc.ExpandReferencingRoutines(objectIDs),
    buildManualInferencePrompt: (req) => svc.BuildManualInferencePrompt(req),
    previewAIContext: (req) => svc.PreviewAIContext(req),
    saveAIContextFile: (req, targetPath) => svc.SaveAIContextFile(req, targetPath),
    listPresets: () => svc.ListPresets(),
    savePreset: (preset) => svc.SavePreset(preset),
    deletePreset: (id) => svc.DeletePreset(id),
    inferDescriptionsWithAI: (req) => svc.InferDescriptionsWithAI(req),
    listSavedQueries: (serverID, databaseID, groupName, tag, onlyFavorites, search) =>
      svc.ListSavedQueries(serverID, databaseID, groupName, tag, onlyFavorites, search),
    saveSavedQuery: (rec) => svc.SaveSavedQuery(rec),
    deleteSavedQuery: (id) => svc.DeleteSavedQuery(id),
    executeReadOnlyQuery: (req) => svc.ExecuteReadOnlyQuery(req),
    exportReadOnlyQueryToFile: (req) => svc.ExportReadOnlyQueryToFile(req),
    cancelQueryExport: (exportID) => svc.CancelQueryExport(exportID),
    exportSavedQueriesJSON: (ids) => svc.ExportSavedQueriesJSON(ids),
    importSavedQueriesJSON: (rawJSON, defaultServerID) => svc.ImportSavedQueriesJSON(rawJSON, defaultServerID),
    saveTextExportFile: (defaultFilename, filterName, filterPattern, content) =>
      svc.SaveTextExportFile(defaultFilename, filterName, filterPattern, content),
    listCatalogBookmarks: (targetKind, groupName, tag, onlyFavorites, search) =>
      svc.ListCatalogBookmarks(targetKind, groupName, tag, onlyFavorites, search),
    upsertCatalogBookmark: (rec) => svc.UpsertCatalogBookmark(rec),
    deleteCatalogBookmark: (targetKind, targetID) => svc.DeleteCatalogBookmark(targetKind, targetID),
    suggestSmartContext: (req) => svc.SuggestSmartContext(req),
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
  throw new Error('El puente nativo de Wails no está disponible. Ejecuta TejonMap desde la aplicación de escritorio.')
}

function requireMethod<K extends keyof TejonApi>(name: K): NonNullable<TejonApi[K]> {
  const client = getApi()
  const fn = client[name]
  if (typeof fn !== 'function') {
    throw new Error(`Método ${String(name)} no disponible en el puente API.`)
  }
  return fn as NonNullable<TejonApi[K]>
}

export const api: Required<TejonApi> = {
  getAppStatus: () => getApi().getAppStatus(),
  setLocale: (locale) => requireMethod('setLocale')(locale),
  acceptDisclaimer: () => getApi().acceptDisclaimer(),
  unlockVault: (pass) => getApi().unlockVault(pass),
  setMasterPassphrase: (pass) => getApi().setMasterPassphrase(pass),
  listServers: () => getApi().listServers(),
  saveServer: (req) => getApi().saveServer(req),
  deleteServer: (id) => getApi().deleteServer(id),
  testConnectionDraft: (req) => requireMethod('testConnectionDraft')(req),
  testAndAuditServer: (id, ephemeralPassword) => getApi().testAndAuditServer(id, ephemeralPassword),
  getReadOnlyScript: (id) => getApi().getReadOnlyScript(id),
  startScan: (id, ephemeralPassword) => getApi().startScan(id, ephemeralPassword),
  cancelScan: (id) => getApi().cancelScan(id),
  getAIConfig: () => getApi().getAIConfig(),
  saveAIConfig: (cfg, apiKey) => getApi().saveAIConfig(cfg, apiKey),
  deleteAIAPIKey: (providerID) => requireMethod('deleteAIAPIKey')(providerID),
  testAIConnection: (cfg, apiKey) => requireMethod('testAIConnection')(cfg, apiKey),
  listAIModels: (cfg, apiKey) => requireMethod('listAIModels')(cfg, apiKey),
  selectBundleFile: () => requireMethod('selectBundleFile')(),
  exportTeamBundle: (req, targetPath) => getApi().exportTeamBundle(req, targetPath),
  previewTeamBundle: (filePath, passphrase) => getApi().previewTeamBundle(filePath, passphrase),
  importTeamBundle: (filePath, passphrase, policy) => getApi().importTeamBundle(filePath, passphrase, policy),
  getGraph: (level, focusID, objectIDs, filter) =>
    requireMethod('getGraph')(level, focusID, objectIDs, filter),
  bindManualLink: (req) => requireMethod('bindManualLink')(req),
  deleteManualLink: (id) => requireMethod('deleteManualLink')(id),
  searchCatalog: (query) => requireMethod('searchCatalog')(query),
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
  importAnnotationDraftsJSON: (rawJSON) => requireMethod('importAnnotationDraftsJSON')(rawJSON),
  expandOneHopFK: (objectIDs) => requireMethod('expandOneHopFK')(objectIDs),
  expandReferencingRoutines: (objectIDs) => requireMethod('expandReferencingRoutines')(objectIDs),
  buildManualInferencePrompt: (req) => requireMethod('buildManualInferencePrompt')(req),
  previewAIContext: (req) => requireMethod('previewAIContext')(req),
  saveAIContextFile: (req, targetPath) => requireMethod('saveAIContextFile')(req, targetPath),
  listPresets: () => requireMethod('listPresets')(),
  savePreset: (preset) => requireMethod('savePreset')(preset),
  deletePreset: (id) => requireMethod('deletePreset')(id),
  inferDescriptionsWithAI: (req) => requireMethod('inferDescriptionsWithAI')(req),
  listSavedQueries: (serverID, databaseID, groupName, tag, onlyFavorites, search) =>
    requireMethod('listSavedQueries')(serverID, databaseID, groupName, tag, onlyFavorites, search),
  saveSavedQuery: (rec) => requireMethod('saveSavedQuery')(rec),
  deleteSavedQuery: (id) => requireMethod('deleteSavedQuery')(id),
  executeReadOnlyQuery: (req) => requireMethod('executeReadOnlyQuery')(req),
  exportReadOnlyQueryToFile: (req) => requireMethod('exportReadOnlyQueryToFile')(req),
  cancelQueryExport: (exportID) => requireMethod('cancelQueryExport')(exportID),
  exportSavedQueriesJSON: (ids) => requireMethod('exportSavedQueriesJSON')(ids),
  importSavedQueriesJSON: (rawJSON, defaultServerID) =>
    requireMethod('importSavedQueriesJSON')(rawJSON, defaultServerID),
  saveTextExportFile: (defaultFilename, filterName, filterPattern, content) =>
    requireMethod('saveTextExportFile')(defaultFilename, filterName, filterPattern, content),
  listCatalogBookmarks: (targetKind, groupName, tag, onlyFavorites, search) =>
    requireMethod('listCatalogBookmarks')(targetKind, groupName, tag, onlyFavorites, search),
  upsertCatalogBookmark: (rec) => requireMethod('upsertCatalogBookmark')(rec),
  deleteCatalogBookmark: (targetKind, targetID) => requireMethod('deleteCatalogBookmark')(targetKind, targetID),
  suggestSmartContext: (req) => requireMethod('suggestSmartContext')(req),
  eventsOn: (eventName, callback) => getApi().eventsOn(eventName, callback),
}
