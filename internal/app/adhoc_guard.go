package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	adHocAuditCacheTTL      = 60 * time.Second
	maxAuditSQLPreviewRunes = 500
	maxAdHocCacheEntries    = 1024
)

type adHocAuditCacheKey struct {
	workspaceID     string
	serverID        string
	engine          storage.EngineKind
	targetDB        string
	host            string
	port            int
	instanceName    string
	username        string
	authMode        storage.AuthMode
	tlsMode         storage.TLSMode
	trustServerCert bool
}

type adHocAuditCacheEntry struct {
	report    scanner.AuditReport
	expiresAt time.Time
}

func resolveAdHocTargetDB(engine storage.EngineKind, fallbackDB, requestedDB string) string {
	target := strings.TrimSpace(requestedDB)
	if target == "" {
		target = strings.TrimSpace(fallbackDB)
	}
	if target == "" {
		switch engine {
		case storage.EngineMSSQL:
			return "master"
		case storage.EnginePostgres:
			return "postgres"
		case storage.EngineMySQL, storage.EngineMariaDB:
			return "information_schema"
		}
	}
	return target
}

func buildAdHocCacheKey(
	workspaceID string,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	effectiveDB string,
) adHocAuditCacheKey {
	engine := cfg.Engine
	if engine == "" {
		engine = srv.Engine
	}
	serverID := strings.TrimSpace(srv.ID)
	if serverID == "" {
		serverID = strings.TrimSpace(cfg.ID)
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = strings.TrimSpace(srv.Host)
	}
	port := cfg.Port
	if port == 0 {
		port = srv.Port
	}
	instanceName := strings.TrimSpace(cfg.InstanceName)
	if instanceName == "" {
		instanceName = strings.TrimSpace(srv.InstanceName)
	}
	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		username = strings.TrimSpace(srv.Username)
	}
	authMode := cfg.AuthMode
	if authMode == "" {
		authMode = srv.AuthMode
	}
	tlsMode := cfg.TLSMode
	if tlsMode == "" {
		tlsMode = srv.TLSMode
	}
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}
	return adHocAuditCacheKey{
		workspaceID:     workspaceID,
		serverID:        serverID,
		engine:          engine,
		targetDB:        dbNameLookupKey(engine, effectiveDB),
		host:            strings.ToLower(host),
		port:            port,
		instanceName:    strings.ToLower(instanceName),
		username:        username,
		authMode:        authMode,
		tlsMode:         tlsMode,
		trustServerCert: cfg.TrustServerCert || srv.TrustServerCert,
	}
}

func (s *Service) invalidateAdHocAuditCache(serverID string) {
	trimmed := strings.TrimSpace(serverID)
	s.adHocCacheMu.Lock()
	defer s.adHocCacheMu.Unlock()
	if len(s.adHocCache) == 0 {
		return
	}
	if trimmed == "" {
		clear(s.adHocCache)
		return
	}
	for k := range s.adHocCache {
		if k.serverID == trimmed {
			delete(s.adHocCache, k)
		}
	}
}

func (s *Service) lookupAdHocAuditCache(key adHocAuditCacheKey, now time.Time) (scanner.AuditReport, bool) {
	s.adHocCacheMu.Lock()
	defer s.adHocCacheMu.Unlock()
	if len(s.adHocCache) == 0 {
		return scanner.AuditReport{}, false
	}
	entry, ok := s.adHocCache[key]
	if !ok {
		return scanner.AuditReport{}, false
	}
	if !now.Before(entry.expiresAt) || (entry.report.Status != storage.AuditGreen && entry.report.Status != storage.AuditRed) {
		delete(s.adHocCache, key)
		return scanner.AuditReport{}, false
	}
	return entry.report, true
}

func (s *Service) storeAdHocAuditCache(key adHocAuditCacheKey, report scanner.AuditReport, now time.Time) {
	if report.Status != storage.AuditGreen && report.Status != storage.AuditRed {
		return
	}
	s.adHocCacheMu.Lock()
	defer s.adHocCacheMu.Unlock()
	if s.adHocCache == nil {
		s.adHocCache = make(map[adHocAuditCacheKey]adHocAuditCacheEntry)
	}
	if len(s.adHocCache) >= maxAdHocCacheEntries {
		for k, entry := range s.adHocCache {
			if !now.Before(entry.expiresAt) {
				delete(s.adHocCache, k)
			}
		}
		if len(s.adHocCache) >= maxAdHocCacheEntries {
			clear(s.adHocCache)
		}
	}
	s.adHocCache[key] = adHocAuditCacheEntry{
		report:    report,
		expiresAt: now.Add(adHocAuditCacheTTL),
	}
}

func (s *Service) deleteAdHocCacheKey(key adHocAuditCacheKey) {
	s.adHocCacheMu.Lock()
	delete(s.adHocCache, key)
	s.adHocCacheMu.Unlock()
}

func (s *Service) checkAdHocPreFlightGates(
	ctx context.Context,
	operation string,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	effectiveDB string,
) error {
	pol := s.currentPolicy()
	if pol.DisableAdHocQueries {
		_ = s.recordAuditEvent(
			ctx,
			"adhoc_blocked_policy",
			"warning",
			srv.ID,
			srv.Name,
			effectiveDB,
			fmt.Sprintf("Blocked %s by enterprise policy (disable_adhoc_queries)", operation),
			map[string]any{
				"operation":   operation,
				"policy_flag": "disable_adhoc_queries",
				"target_db":   effectiveDB,
				"engine":      string(srv.Engine),
			},
		)
		return errors.New(msg(s.currentLocale(), "policy.adhoc_disabled"))
	}

	tlsMode := cfg.TLSMode
	if tlsMode == "" {
		tlsMode = srv.TLSMode
	}
	trustCert := cfg.TrustServerCert || srv.TrustServerCert
	if err := s.enforceStrictTLSPolicy(ctx, operation, srv.ID, srv.Name, effectiveDB, tlsMode, trustCert); err != nil {
		return err
	}

	return s.requireAdHocQueryAllowed(srv)
}

func (s *Service) verifyAdHocTargetReadOnly(
	ctx context.Context,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	eng scanner.EngineScanner,
	targetDB string,
) (scanner.AuditReport, error) {
	return s.verifyAdHocTargetReadOnlyWithOp(ctx, "verifyAdHocTargetReadOnly", srv, cfg, eng, targetDB)
}

func (s *Service) verifyAdHocTargetReadOnlyWithOp(
	ctx context.Context,
	operation string,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	eng scanner.EngineScanner,
	targetDB string,
) (scanner.AuditReport, error) {
	if ctx == nil {
		ctx = s.baseContext()
	}
	fallbackDB := strings.TrimSpace(srv.DefaultDB)
	if fallbackDB == "" {
		fallbackDB = strings.TrimSpace(cfg.DefaultDB)
	}
	effectiveDB := resolveAdHocTargetDB(srv.Engine, fallbackDB, targetDB)

	if err := s.checkAdHocPreFlightGates(ctx, operation, srv, cfg, effectiveDB); err != nil {
		return scanner.AuditReport{}, err
	}

	key := buildAdHocCacheKey(s.activeWorkspaceID(), srv, cfg, effectiveDB)
	if cached, ok := s.lookupAdHocAuditCache(key, s.currentTime()); ok {
		return cached, nil
	}

	if eng == nil {
		return scanner.AuditReport{}, errors.New(msg(s.currentLocale(), "query.unsupported_engine", string(srv.Engine)))
	}

	targetCfg := cfg
	targetCfg.DefaultDB = effectiveDB
	targetCfg.Timeout = defaultAuditTimeout

	auditCtx, cancel := context.WithTimeout(ctx, defaultAuditTimeout)
	defer cancel()

	report, err := eng.TestAndAudit(auditCtx, targetCfg)
	if err != nil {
		s.deleteAdHocCacheKey(key)
		return scanner.AuditReport{}, fmt.Errorf("%s: %s", msg(s.currentLocale(), "query.target_audit_failed", effectiveDB), scanner.SanitizeSecrets(err.Error()))
	}

	switch report.Status {
	case storage.AuditAmber:
		s.deleteAdHocCacheKey(key)
		issueCodes := make([]string, 0, len(report.Issues))
		for _, iss := range report.Issues {
			if code := strings.TrimSpace(iss.Code); code != "" {
				issueCodes = append(issueCodes, code)
			}
		}
		_ = s.recordAuditEvent(
			ctx,
			"adhoc_blocked_amber",
			"warning",
			srv.ID,
			srv.Name,
			effectiveDB,
			fmt.Sprintf("Blocked ad-hoc query on %s.%s due to AMBER target permissions", srv.Name, effectiveDB),
			map[string]any{
				"target_db":   effectiveDB,
				"engine":      string(srv.Engine),
				"issue_count": len(report.Issues),
				"issue_codes": issueCodes,
			},
		)
		return scanner.AuditReport{}, errors.New(msg(s.currentLocale(), "query.blocked_target_amber", effectiveDB))
	case storage.AuditGreen, storage.AuditRed:
		s.storeAdHocAuditCache(key, report, s.currentTime())
		return report, nil
	default:
		s.deleteAdHocCacheKey(key)
		return scanner.AuditReport{}, errors.New(msg(s.currentLocale(), "query.blocked_unaudited"))
	}
}

func (s *Service) recordAdHocGuardBlocked(ctx context.Context, srv storage.ServerRecord, targetDB, sqlText string, guardErr error) {
	reason := ""
	if guardErr != nil {
		reason = scanner.SanitizeSecrets(guardErr.Error())
	}
	_ = s.recordAuditEvent(
		ctx,
		"adhoc_blocked_guard",
		"warning",
		srv.ID,
		srv.Name,
		targetDB,
		fmt.Sprintf("Blocked non-read-only SQL by Read-Only Shield on %s.%s", srv.Name, targetDB),
		buildSQLAuditDetails(sqlText, map[string]any{
			"reason": reason,
		}),
	)
}

func buildSQLAuditDetails(sqlText string, extra map[string]any) map[string]any {
	details := make(map[string]any, len(extra)+2)
	for k, v := range extra {
		details[k] = v
	}
	sum := sha256.Sum256([]byte(sqlText))
	sanitized := scanner.SanitizeSecrets(strings.TrimSpace(sqlText))
	details["sql_sha256"] = hex.EncodeToString(sum[:])
	details["sql_preview"] = truncateRunes(sanitized, maxAuditSQLPreviewRunes)
	return details
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	count := 0
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}
