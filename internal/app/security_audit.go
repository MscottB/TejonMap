package app

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const auditExportBatchSize = 200

type securityAuditExportEnvelope struct {
	ExportedAt        string                            `json:"exported_at"`
	ChainVerification storage.SecurityAuditVerification `json:"chain_verification"`
	Filter            storage.SecurityAuditFilter       `json:"filter"`
	TotalExported     int                               `json:"total_exported"`
	Entries           []storage.SecurityAuditRecord     `json:"entries"`
}

func resolveOSActor() string {
	if u, err := user.Current(); err == nil && u != nil {
		if name := strings.TrimSpace(u.Username); name != "" {
			return name
		}
		if name := strings.TrimSpace(u.Name); name != "" {
			return name
		}
	}
	if domain := strings.TrimSpace(os.Getenv("USERDOMAIN")); domain != "" {
		if name := strings.TrimSpace(os.Getenv("USERNAME")); name != "" {
			return domain + `\` + name
		}
	}
	for _, envKey := range []string{"USERNAME", "USER"} {
		if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
			return v
		}
	}
	return "unknown"
}

func isSensitiveAuditKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "pass" || strings.HasSuffix(lower, "_pass") {
		return true
	}
	for _, needle := range []string{"password", "passwd", "pwd", "secret", "token", "apikey", "api_key", "access_key"} {
		if lower == needle || strings.HasSuffix(lower, "_"+needle) || strings.HasSuffix(lower, needle) {
			return true
		}
	}
	return false
}

func sanitizeAuditValue(v any) any {
	switch val := v.(type) {
	case string:
		return scanner.SanitizeSecrets(val)
	case []string:
		out := make([]string, len(val))
		for i, item := range val {
			out[i] = scanner.SanitizeSecrets(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = sanitizeAuditValue(item)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(val))
		for k, item := range val {
			if isSensitiveAuditKey(k) {
				out[k] = "***REDACTED***"
			} else {
				out[k] = scanner.SanitizeSecrets(item)
			}
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if isSensitiveAuditKey(k) {
				out[k] = "***REDACTED***"
			} else {
				out[k] = sanitizeAuditValue(item)
			}
		}
		return out
	default:
		return v
	}
}

func marshalAuditDetails(details map[string]any) (string, error) {
	if len(details) == 0 {
		return "{}", nil
	}
	cleaned := sanitizeAuditValue(details)
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return "", fmt.Errorf("marshal security audit details: %w", err)
	}
	return string(raw), nil
}

func (s *Service) recordAuditEvent(
	ctx context.Context,
	eventType string,
	severity string,
	serverID string,
	serverName string,
	dbName string,
	summary string,
	details map[string]any,
) error {
	if s.rootStore == nil {
		return errors.New("root store is not initialized")
	}
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = s.baseContext()
	}

	detailsJSON, err := marshalAuditDetails(details)
	if err != nil {
		return err
	}

	rec := storage.SecurityAuditRecord{
		EventType:    strings.TrimSpace(eventType),
		Severity:     strings.TrimSpace(severity),
		WorkspaceID:  s.activeWorkspaceID(),
		ActorOS:      scanner.SanitizeSecrets(resolveOSActor()),
		ServerID:     strings.TrimSpace(serverID),
		ServerName:   scanner.SanitizeSecrets(strings.TrimSpace(serverName)),
		DatabaseName: scanner.SanitizeSecrets(strings.TrimSpace(dbName)),
		Summary:      scanner.SanitizeSecrets(strings.TrimSpace(summary)),
		DetailsJSON:  detailsJSON,
	}
	_, err = s.rootStore.AppendSecurityAuditEvent(ctx, rec)
	return err
}

func (s *Service) recordPolicyBlockedAction(
	ctx context.Context,
	action string,
	serverID string,
	serverName string,
	dbName string,
	policyFlag string,
	reason string,
	extra map[string]any,
) {
	details := make(map[string]any, len(extra)+3)
	for k, v := range extra {
		details[k] = v
	}
	details["action"] = action
	details["policy_flag"] = policyFlag
	if strings.TrimSpace(reason) != "" {
		details["reason"] = reason
	}
	summary := fmt.Sprintf("Blocked %s by enterprise policy (%s)", action, policyFlag)
	if err := s.recordAuditEvent(ctx, "policy_blocked_action", "warning", serverID, serverName, dbName, summary, details); err != nil {
		log.Printf("app: record policy_blocked_action (%s/%s): %s", action, policyFlag, scanner.SanitizeSecrets(err.Error()))
	}
}

// ListSecurityAuditLog returns paginated, decrypted security audit events stored in rootStore.
func (s *Service) ListSecurityAuditLog(filter storage.SecurityAuditFilter) (storage.SecurityAuditPage, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.SecurityAuditPage{}, err
	}
	if s.rootStore == nil {
		return storage.SecurityAuditPage{Entries: []storage.SecurityAuditRecord{}}, nil
	}
	return s.rootStore.ListSecurityAuditEvents(s.baseContext(), filter)
}

// VerifySecurityAuditLog verifies the gap-free SHA-256 hash chain across all entries in security_audit_log.
func (s *Service) VerifySecurityAuditLog() (storage.SecurityAuditVerification, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.SecurityAuditVerification{}, err
	}
	if s.rootStore == nil {
		return storage.SecurityAuditVerification{Valid: true, Detail: "verified 0 entries"}, nil
	}
	return s.rootStore.VerifySecurityAuditChain(s.baseContext())
}

// ExportSecurityAuditLog exports filtered security_audit_log records to CSV (with UTF-8 BOM and formula
// neutralization) or JSON (with a leading chain_verification block) via the native save dialog.
func (s *Service) ExportSecurityAuditLog(format string, filter storage.SecurityAuditFilter) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	normFmt := strings.ToLower(strings.TrimSpace(format))
	var filterName, filterPat string
	switch normFmt {
	case "csv":
		filterName = "CSV Files (*.csv)"
		filterPat = "*.csv"
	case "json":
		filterName = "JSON Files (*.json)"
		filterPat = "*.json"
	default:
		return "", errors.New(msg(s.currentLocale(), "audit.invalid_export_format", format))
	}

	ctx := s.baseContext()
	entries, err := s.loadAllFilteredAuditEvents(ctx, filter)
	if err != nil {
		return "", err
	}

	var verification storage.SecurityAuditVerification
	if normFmt == "json" {
		verification, err = s.VerifySecurityAuditLog()
		if err != nil {
			return "", err
		}
	}

	chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
		Title:           msg(s.currentLocale(), "dialog.export_audit_title"),
		DefaultFilename: "tejonmap-security-audit." + normFmt,
		Filters: []runtime.FileFilter{
			{DisplayName: filterName, Pattern: filterPat},
		},
		CanCreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	targetPath := strings.TrimSpace(chosen)
	if targetPath == "" {
		return "", nil
	}
	targetPath = filepath.Clean(targetPath)
	if filepath.Ext(targetPath) == "" {
		targetPath += "." + normFmt
	}
	if dir := filepath.Dir(targetPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create audit export directory: %w", err)
		}
	}

	if err := writeAtomicAuditExport(targetPath, normFmt, filter, entries, verification); err != nil {
		return "", err
	}
	return targetPath, nil
}

func (s *Service) loadAllFilteredAuditEvents(ctx context.Context, filter storage.SecurityAuditFilter) ([]storage.SecurityAuditRecord, error) {
	if s.rootStore == nil {
		return []storage.SecurityAuditRecord{}, nil
	}
	batch := filter
	batch.Limit = auditExportBatchSize
	batch.Offset = 0

	var all []storage.SecurityAuditRecord
	for {
		page, err := s.rootStore.ListSecurityAuditEvents(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(page.Entries) == 0 {
			break
		}
		all = append(all, page.Entries...)
		batch.Offset += len(page.Entries)
		if batch.Offset >= page.Total {
			break
		}
	}
	if all == nil {
		all = []storage.SecurityAuditRecord{}
	}
	return all, nil
}

func writeAtomicAuditExport(
	targetPath string,
	normFmt string,
	filter storage.SecurityAuditFilter,
	entries []storage.SecurityAuditRecord,
	verification storage.SecurityAuditVerification,
) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(targetPath), ".tejonmap-audit-*")
	if err != nil {
		return fmt.Errorf("create temp audit export file: %w", err)
	}
	tmpPath := tmpFile.Name()
	keepTemp := false
	defer func() {
		if tmpFile != nil {
			_ = tmpFile.Close()
		}
		if !keepTemp {
			_ = os.Remove(tmpPath)
		}
	}()

	switch normFmt {
	case "csv":
		if err := writeAuditCSV(tmpFile, entries); err != nil {
			return err
		}
	case "json":
		env := securityAuditExportEnvelope{
			ExportedAt:        time.Now().UTC().Format(time.RFC3339),
			ChainVerification: verification,
			Filter:            filter,
			TotalExported:     len(entries),
			Entries:           entries,
		}
		encoded, err := json.MarshalIndent(env, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal security audit JSON: %w", err)
		}
		encoded = append(encoded, '\n')
		if _, err := tmpFile.Write(encoded); err != nil {
			return fmt.Errorf("write security audit JSON: %w", err)
		}
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close audit export file: %w", err)
	}
	tmpFile = nil
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("finalize audit export file: %w", err)
	}
	keepTemp = true
	return nil
}

func writeAuditCSV(f *os.File, entries []storage.SecurityAuditRecord) error {
	bw := bufio.NewWriterSize(f, 32*1024)
	if _, err := bw.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	csvW := csv.NewWriter(bw)
	csvW.UseCRLF = true

	headers := []string{
		"seq",
		"id",
		"occurred_at",
		"event_type",
		"severity",
		"workspace_id",
		"actor_os",
		"server_id",
		"server_name",
		"database_name",
		"summary",
		"details_json",
		"prev_hash",
		"entry_hash",
	}
	if err := csvW.Write(headers); err != nil {
		return err
	}
	for _, rec := range entries {
		row := []string{
			strconv.FormatInt(rec.Seq, 10),
			sanitizeCSVFormulaValue(rec.ID),
			sanitizeCSVFormulaValue(rec.OccurredAt),
			sanitizeCSVFormulaValue(rec.EventType),
			sanitizeCSVFormulaValue(rec.Severity),
			sanitizeCSVFormulaValue(rec.WorkspaceID),
			sanitizeCSVFormulaValue(rec.ActorOS),
			sanitizeCSVFormulaValue(rec.ServerID),
			sanitizeCSVFormulaValue(rec.ServerName),
			sanitizeCSVFormulaValue(rec.DatabaseName),
			sanitizeCSVFormulaValue(rec.Summary),
			sanitizeCSVFormulaValue(rec.DetailsJSON),
			sanitizeCSVFormulaValue(rec.PrevHash),
			sanitizeCSVFormulaValue(rec.EntryHash),
		}
		if err := csvW.Write(row); err != nil {
			return err
		}
	}
	csvW.Flush()
	if err := csvW.Error(); err != nil {
		return err
	}
	return bw.Flush()
}
