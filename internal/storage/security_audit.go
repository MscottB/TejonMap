package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"tejonmap/internal/secrets"
)

const (
	defaultAuditPageLimit = 50
	maxAuditPageLimit     = 200
)

var genesisAuditPrevHash = strings.Repeat("0", 64)

// SecurityAuditRecord represents an encrypted, SHA-256 hash-chained row in security_audit_log.
// ActorOS, ServerName, DatabaseName, Summary, and DetailsJSON are encrypted at rest in SQLite.
type SecurityAuditRecord struct {
	Seq          int64  `json:"seq"`
	ID           string `json:"id"`
	OccurredAt   string `json:"occurred_at"`
	EventType    string `json:"event_type"`
	Severity     string `json:"severity"`
	WorkspaceID  string `json:"workspace_id"`
	ActorOS      string `json:"actor_os"`
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseName string `json:"database_name"`
	Summary      string `json:"summary"`
	DetailsJSON  string `json:"details_json"`
	PrevHash     string `json:"prev_hash"`
	EntryHash    string `json:"entry_hash"`
}

// SecurityAuditFilter constrains security_audit_log queries and pagination.
type SecurityAuditFilter struct {
	ServerID  string `json:"server_id"`
	EventType string `json:"event_type"`
	Severity  string `json:"severity"`
	Search    string `json:"search"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

// SecurityAuditPage contains a paginated slice of decrypted audit events plus the total match count.
type SecurityAuditPage struct {
	Entries []SecurityAuditRecord `json:"entries"`
	Total   int                   `json:"total"`
}

// SecurityAuditVerification reports the result of verifying the entire SHA-256 audit hash chain.
type SecurityAuditVerification struct {
	Valid          bool   `json:"valid"`
	TotalEntries   int    `json:"total_entries"`
	FirstBrokenSeq int64  `json:"first_broken_seq"`
	Detail         string `json:"detail"`
}

// AppendSecurityAuditEvent appends a single immutable entry to security_audit_log inside a
// transaction, computing the sequential seq, prev_hash, and canonical SHA-256 entry_hash before
// encrypting sensitive columns with AES-256-GCM.
func (s *Store) AppendSecurityAuditEvent(ctx context.Context, rec SecurityAuditRecord) (SecurityAuditRecord, error) {
	rec.EventType = strings.TrimSpace(rec.EventType)
	if rec.EventType == "" {
		return SecurityAuditRecord{}, errors.New("event_type must not be empty")
	}
	rec.ID = strings.TrimSpace(rec.ID)
	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	rec.OccurredAt = strings.TrimSpace(rec.OccurredAt)
	if rec.OccurredAt == "" {
		rec.OccurredAt = nowUTC()
	}
	rec.Severity = strings.ToLower(strings.TrimSpace(rec.Severity))
	if rec.Severity == "" {
		rec.Severity = "info"
	}
	rec.WorkspaceID = strings.TrimSpace(rec.WorkspaceID)
	if rec.WorkspaceID == "" {
		rec.WorkspaceID = "default"
	}

	err := s.withTx(ctx, "AppendSecurityAuditEvent", func(tx sqlExecutor) error {
		var lastSeq int64
		var lastEntryHash string
		qErr := tx.QueryRowContext(ctx, `SELECT seq, entry_hash FROM security_audit_log ORDER BY seq DESC LIMIT 1`).Scan(&lastSeq, &lastEntryHash)
		nextSeq := int64(1)
		prevHash := genesisAuditPrevHash
		switch {
		case qErr == nil:
			nextSeq = lastSeq + 1
			prevHash = lastEntryHash
		case errors.Is(qErr, sql.ErrNoRows):
			// Genesis entry starts at seq 1 with 64 zero hex characters.
		default:
			return fmt.Errorf("read latest security audit entry: %w", qErr)
		}

		rec.Seq = nextSeq
		rec.PrevHash = prevHash
		entryHash, err := computeSecurityAuditHash(rec)
		if err != nil {
			return err
		}
		rec.EntryHash = entryHash

		encActorOS := rec.ActorOS
		encServerName := rec.ServerName
		encDatabaseName := rec.DatabaseName
		encSummary := rec.Summary
		encDetailsJSON := rec.DetailsJSON
		if err := encryptStrings(s.vault, &encActorOS, &encServerName, &encDatabaseName, &encSummary, &encDetailsJSON); err != nil {
			return fmt.Errorf("encrypt security audit event: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO security_audit_log (
				seq, id, occurred_at, event_type, severity, workspace_id,
				actor_os, server_id, server_name, database_name, summary, details_json,
				prev_hash, entry_hash
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.Seq, rec.ID, rec.OccurredAt, rec.EventType, rec.Severity, rec.WorkspaceID,
			encActorOS, rec.ServerID, encServerName, encDatabaseName, encSummary, encDetailsJSON,
			rec.PrevHash, rec.EntryHash,
		); err != nil {
			return fmt.Errorf("insert security audit event: %w", err)
		}
		return nil
	})
	if err != nil {
		return SecurityAuditRecord{}, err
	}
	return rec, nil
}

// ListSecurityAuditEvents returns decrypted security audit entries ordered newest-first,
// applying SQL filters (ServerID, EventType, Severity), in-memory Search over decrypted text,
// and clamped pagination (default Limit 50, max 200).
func (s *Store) ListSecurityAuditEvents(ctx context.Context, filter SecurityAuditFilter) (SecurityAuditPage, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultAuditPageLimit
	} else if limit > maxAuditPageLimit {
		limit = maxAuditPageLimit
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	whereSQL, args := buildSecurityAuditWhereClause(filter)
	searchNeedle := strings.ToLower(strings.TrimSpace(filter.Search))

	if searchNeedle == "" {
		var total int
		if err := s.exec().QueryRowContext(ctx, `SELECT COUNT(*) FROM security_audit_log`+whereSQL, args...).Scan(&total); err != nil {
			return SecurityAuditPage{}, fmt.Errorf("count security audit events: %w", err)
		}
		if total == 0 || offset >= total {
			return SecurityAuditPage{Entries: []SecurityAuditRecord{}, Total: total}, nil
		}
		queryArgs := append(append([]any(nil), args...), limit, offset)
		rows, err := s.exec().QueryContext(ctx, `
			SELECT seq, id, occurred_at, event_type, severity, workspace_id,
			       actor_os, server_id, server_name, database_name, summary, details_json,
			       prev_hash, entry_hash
			FROM security_audit_log`+whereSQL+`
			ORDER BY occurred_at DESC, seq DESC
			LIMIT ? OFFSET ?`, queryArgs...)
		if err != nil {
			return SecurityAuditPage{}, fmt.Errorf("list security audit events: %w", err)
		}
		defer rows.Close()

		entries := make([]SecurityAuditRecord, 0, limit)
		for rows.Next() {
			rec, err := s.scanSecurityAuditRow(rows, true)
			if err != nil {
				return SecurityAuditPage{}, err
			}
			entries = append(entries, rec)
		}
		if err := rows.Err(); err != nil {
			return SecurityAuditPage{}, err
		}
		return SecurityAuditPage{Entries: entries, Total: total}, nil
	}

	rows, err := s.exec().QueryContext(ctx, `
		SELECT seq, id, occurred_at, event_type, severity, workspace_id,
		       actor_os, server_id, server_name, database_name, summary, details_json,
		       prev_hash, entry_hash
		FROM security_audit_log`+whereSQL+`
		ORDER BY occurred_at DESC, seq DESC`, args...)
	if err != nil {
		return SecurityAuditPage{}, fmt.Errorf("search security audit events: %w", err)
	}
	defer rows.Close()

	matched := make([]SecurityAuditRecord, 0)
	for rows.Next() {
		rec, err := s.scanSecurityAuditRow(rows, true)
		if err != nil {
			return SecurityAuditPage{}, err
		}
		if matchesSecurityAuditSearch(rec, searchNeedle) {
			matched = append(matched, rec)
		}
	}
	if err := rows.Err(); err != nil {
		return SecurityAuditPage{}, err
	}

	total := len(matched)
	if offset >= total {
		return SecurityAuditPage{Entries: []SecurityAuditRecord{}, Total: total}, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return SecurityAuditPage{
		Entries: matched[offset:end],
		Total:   total,
	}, nil
}

// VerifySecurityAuditChain walks security_audit_log in ascending seq order, verifying
// gap-free 1..N sequence numbers, prev_hash linkage, decryption integrity, and canonical
// SHA-256 entry_hash equality.
func (s *Store) VerifySecurityAuditChain(ctx context.Context) (SecurityAuditVerification, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT seq, id, occurred_at, event_type, severity, workspace_id,
		       actor_os, server_id, server_name, database_name, summary, details_json,
		       prev_hash, entry_hash
		FROM security_audit_log
		ORDER BY seq ASC`)
	if err != nil {
		return SecurityAuditVerification{}, fmt.Errorf("query security audit chain: %w", err)
	}
	defer rows.Close()

	total := 0
	expectedSeq := int64(1)
	expectedPrevHash := genesisAuditPrevHash
	var firstFailure *SecurityAuditVerification

	for rows.Next() {
		total++
		rec, err := s.scanSecurityAuditRow(rows, false)
		if err != nil {
			return SecurityAuditVerification{}, err
		}
		if firstFailure != nil {
			continue
		}
		if rec.Seq != expectedSeq {
			firstFailure = &SecurityAuditVerification{
				Valid:          false,
				FirstBrokenSeq: expectedSeq,
				Detail:         fmt.Sprintf("sequence gap detected: expected seq %d, got %d", expectedSeq, rec.Seq),
			}
			continue
		}
		if rec.PrevHash != expectedPrevHash {
			firstFailure = &SecurityAuditVerification{
				Valid:          false,
				FirstBrokenSeq: rec.Seq,
				Detail:         fmt.Sprintf("prev_hash mismatch at seq %d", rec.Seq),
			}
			continue
		}
		if err := decryptStrings(
			s.vault,
			&rec.ActorOS,
			&rec.ServerName,
			&rec.DatabaseName,
			&rec.Summary,
			&rec.DetailsJSON,
		); err != nil {
			if errors.Is(err, secrets.ErrVaultLocked) {
				return SecurityAuditVerification{}, fmt.Errorf("verify security audit seq %d: %w", rec.Seq, err)
			}
			firstFailure = &SecurityAuditVerification{
				Valid:          false,
				FirstBrokenSeq: rec.Seq,
				Detail:         fmt.Sprintf("decrypt failed at seq %d: %v", rec.Seq, err),
			}
			continue
		}
		expectedEntryHash, err := computeSecurityAuditHash(rec)
		if err != nil {
			return SecurityAuditVerification{}, err
		}
		if rec.EntryHash != expectedEntryHash {
			firstFailure = &SecurityAuditVerification{
				Valid:          false,
				FirstBrokenSeq: rec.Seq,
				Detail:         fmt.Sprintf("entry_hash mismatch at seq %d", rec.Seq),
			}
			continue
		}

		expectedSeq++
		expectedPrevHash = rec.EntryHash
	}
	if err := rows.Err(); err != nil {
		return SecurityAuditVerification{}, fmt.Errorf("iterate security audit chain: %w", err)
	}

	if firstFailure != nil {
		firstFailure.TotalEntries = total
		return *firstFailure, nil
	}
	return SecurityAuditVerification{
		Valid:          true,
		TotalEntries:   total,
		FirstBrokenSeq: 0,
		Detail:         fmt.Sprintf("verified %d entries", total),
	}, nil
}

func computeSecurityAuditHash(rec SecurityAuditRecord) (string, error) {
	canonical := []any{
		"v1",
		rec.Seq,
		rec.ID,
		rec.OccurredAt,
		rec.EventType,
		rec.Severity,
		rec.WorkspaceID,
		rec.ActorOS,
		rec.ServerID,
		rec.ServerName,
		rec.DatabaseName,
		rec.Summary,
		rec.DetailsJSON,
		rec.PrevHash,
	}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return "", fmt.Errorf("marshal canonical security audit payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func buildSecurityAuditWhereClause(filter SecurityAuditFilter) (string, []any) {
	var clauses []string
	var args []any
	if v := strings.TrimSpace(filter.ServerID); v != "" {
		clauses = append(clauses, "server_id = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.EventType); v != "" {
		clauses = append(clauses, "event_type = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.Severity); v != "" {
		clauses = append(clauses, "LOWER(severity) = LOWER(?)")
		args = append(args, v)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (s *Store) scanSecurityAuditRow(row rowScanner, decrypt bool) (SecurityAuditRecord, error) {
	var rec SecurityAuditRecord
	if err := row.Scan(
		&rec.Seq, &rec.ID, &rec.OccurredAt, &rec.EventType, &rec.Severity, &rec.WorkspaceID,
		&rec.ActorOS, &rec.ServerID, &rec.ServerName, &rec.DatabaseName, &rec.Summary, &rec.DetailsJSON,
		&rec.PrevHash, &rec.EntryHash,
	); err != nil {
		return SecurityAuditRecord{}, fmt.Errorf("scan security audit row: %w", err)
	}
	if decrypt {
		if err := decryptStrings(
			s.vault,
			&rec.ActorOS,
			&rec.ServerName,
			&rec.DatabaseName,
			&rec.Summary,
			&rec.DetailsJSON,
		); err != nil {
			return SecurityAuditRecord{}, fmt.Errorf("decrypt security audit seq %d: %w", rec.Seq, err)
		}
	}
	return rec, nil
}

func matchesSecurityAuditSearch(rec SecurityAuditRecord, needle string) bool {
	for _, field := range []string{
		rec.EventType,
		rec.Severity,
		rec.WorkspaceID,
		rec.ActorOS,
		rec.ServerID,
		rec.ServerName,
		rec.DatabaseName,
		rec.Summary,
		rec.DetailsJSON,
		rec.OccurredAt,
		rec.ID,
	} {
		if field != "" && strings.Contains(strings.ToLower(field), needle) {
			return true
		}
	}
	return false
}
