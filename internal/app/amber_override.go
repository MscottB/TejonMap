package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	// AmberDurationSingleScan authorizes a single subsequent catalog scan (capped at 24h).
	AmberDurationSingleScan = "single_scan"
	// AmberDuration24h authorizes catalog-only scans for 24 hours.
	AmberDuration24h = "24h"
	// AmberDuration7d authorizes catalog-only scans for 7 days.
	AmberDuration7d = "7d"

	amberReasonMinRunes = 8
	amberReasonMaxRunes = 500
	amberTicketMaxRunes = 64
)

func isValidAmberDurationMode(mode string) bool {
	switch mode {
	case AmberDurationSingleScan, AmberDuration24h, AmberDuration7d:
		return true
	default:
		return false
	}
}

func amberDurationWindow(mode string) (time.Duration, bool) {
	switch mode {
	case AmberDurationSingleScan, AmberDuration24h:
		return 24 * time.Hour, true
	case AmberDuration7d:
		return 7 * 24 * time.Hour, true
	default:
		return 0, false
	}
}

func clearServerROOverrideFields(srv *storage.ServerRecord) {
	if srv == nil {
		return
	}
	srv.ROOverrideAllowed = false
	srv.ROOverrideMode = ""
	srv.ROOverrideExpiresAt = ""
	srv.ROOverrideReason = ""
	srv.ROOverrideTicket = ""
	srv.ROOverrideActor = ""
	srv.ROOverrideAcceptedAt = ""
	srv.ROOverrideAuditCodes = ""
}

func copyServerROOverrideFields(dst *storage.ServerRecord, src storage.ServerRecord) {
	if dst == nil {
		return
	}
	dst.ROOverrideAllowed = src.ROOverrideAllowed
	dst.ROOverrideMode = src.ROOverrideMode
	dst.ROOverrideExpiresAt = src.ROOverrideExpiresAt
	dst.ROOverrideReason = src.ROOverrideReason
	dst.ROOverrideTicket = src.ROOverrideTicket
	dst.ROOverrideActor = src.ROOverrideActor
	dst.ROOverrideAcceptedAt = src.ROOverrideAcceptedAt
	dst.ROOverrideAuditCodes = src.ROOverrideAuditCodes
}

func hasAnyROOverrideState(srv storage.ServerRecord) bool {
	return srv.ROOverrideAllowed ||
		srv.ROOverrideMode != "" ||
		srv.ROOverrideExpiresAt != "" ||
		srv.ROOverrideReason != "" ||
		srv.ROOverrideTicket != "" ||
		srv.ROOverrideActor != "" ||
		srv.ROOverrideAcceptedAt != "" ||
		srv.ROOverrideAuditCodes != ""
}

// isROOverrideExpired fails closed whenever an override flag is set without a valid mode,
// non-empty approved audit fingerprints, valid RFC3339 expiration timestamp, or when now is
// at or past the expiration instant.
func isROOverrideExpired(srv storage.ServerRecord, now time.Time) bool {
	if !srv.ROOverrideAllowed {
		return false
	}
	if !isValidAmberDurationMode(strings.TrimSpace(srv.ROOverrideMode)) {
		return true
	}
	if !hasValidROOverrideAuditCodes(srv.ROOverrideAuditCodes) {
		return true
	}
	expiresRaw := strings.TrimSpace(srv.ROOverrideExpiresAt)
	if expiresRaw == "" {
		return true
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, expiresRaw)
	if err != nil {
		return true
	}
	return !now.Before(expiresAt)
}

// effectiveROOverrideActive reports whether srv has a currently valid, policy-permitted AMBER override at now.
func effectiveROOverrideActive(srv storage.ServerRecord, pol policy.EnterprisePolicy, now time.Time) bool {
	if pol.BlockAmberOverride || !srv.ROOverrideAllowed {
		return false
	}
	return !isROOverrideExpired(srv, now)
}

// extractAmberFingerprints returns sorted, deduplicated canonical "<Code>|<Message>" fingerprints
// for every AMBER-severity finding in report.
func extractAmberFingerprints(report scanner.AuditReport) []string {
	if len(report.Issues) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(report.Issues))
	out := make([]string, 0, len(report.Issues))
	for _, iss := range report.Issues {
		if !strings.EqualFold(strings.TrimSpace(iss.Severity), string(storage.AuditAmber)) {
			continue
		}
		code := strings.TrimSpace(iss.Code)
		message := strings.TrimSpace(iss.Message)
		if code == "" && message == "" {
			continue
		}
		fp := code + "|" + message
		if _, exists := seen[fp]; exists {
			continue
		}
		seen[fp] = struct{}{}
		out = append(out, fp)
	}
	sort.Strings(out)
	return out
}

func parseROOverrideAuditCodes(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}
	}
	var parsed []string
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil || len(parsed) == 0 {
		return []string{}
	}
	return parsed
}

func hasValidROOverrideAuditCodes(raw string) bool {
	for _, fp := range parseROOverrideAuditCodes(raw) {
		if strings.TrimSpace(fp) != "" {
			return true
		}
	}
	return false
}

// detectAmberEscalation compares currentReport's AMBER fingerprints against the originally approved
// JSON array. Invalid or empty approved baselines fail closed as an escalation.
func detectAmberEscalation(approvedRaw string, currentReport scanner.AuditReport) (bool, []string) {
	current := extractAmberFingerprints(currentReport)
	approved := parseROOverrideAuditCodes(approvedRaw)
	if len(approved) == 0 {
		return true, current
	}
	approvedSet := make(map[string]struct{}, len(approved))
	for _, fp := range approved {
		if trimmed := strings.TrimSpace(fp); trimmed != "" {
			approvedSet[trimmed] = struct{}{}
		}
	}
	if len(approvedSet) == 0 {
		return true, current
	}

	var added []string
	for _, fp := range current {
		if _, ok := approvedSet[fp]; !ok {
			added = append(added, fp)
		}
	}
	return len(added) > 0, added
}

// approvedCoversAllDatabases reports whether the approved AMBER override already covers
// server-wide superuser privileges (so individual database findings derived from it are expected).
func approvedCoversAllDatabases(approvedRaw string) bool {
	for _, fp := range parseROOverrideAuditCodes(approvedRaw) {
		up := strings.ToUpper(strings.TrimSpace(fp))
		switch {
		case strings.HasPrefix(up, "EXCESSIVE_SERVER_ROLE|") && (strings.Contains(up, `"SYSADMIN"`) || strings.Contains(up, "SUPERUSER")):
			return true
		case strings.HasPrefix(up, "EXCESSIVE_SERVER_PERMISSION|") && (strings.Contains(up, "CONTROL SERVER") || strings.Contains(up, "SUPERUSER")):
			return true
		}
	}
	return false
}

// detectPerDBAmberEscalation checks whether dbAudit introduces AMBER findings outside approvedRaw.
func detectPerDBAmberEscalation(approvedRaw string, dbAudit scanner.AuditReport) (bool, []string) {
	if approvedCoversAllDatabases(approvedRaw) {
		var serverScoped []scanner.AuditIssue
		for _, iss := range dbAudit.Issues {
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(iss.Code)), "EXCESSIVE_SERVER_") {
				serverScoped = append(serverScoped, iss)
			}
		}
		if len(serverScoped) == 0 {
			return false, nil
		}
		return detectAmberEscalation(approvedRaw, scanner.AuditReport{
			Status: dbAudit.Status,
			Issues: serverScoped,
		})
	}
	return detectAmberEscalation(approvedRaw, dbAudit)
}

// GrantAmberOverride validates an explicit responsibility acceptance, typed server name confirmation,
// reason, optional/policy-required ticket, and bounded duration before activating an AMBER catalog override.
func (s *Service) GrantAmberOverride(req GrantAmberOverrideRequest) (ServerView, error) {
	if err := s.requireUnlocked(); err != nil {
		return ServerView{}, err
	}
	ctx := s.baseContext()
	loc := s.currentLocale()
	serverID := strings.TrimSpace(req.ServerID)
	if serverID == "" {
		return ServerView{}, errors.New(msg(loc, "amber.server_id_required"))
	}

	st := s.activeStore()
	srv, err := st.GetServer(ctx, serverID)
	if err != nil {
		return ServerView{}, err
	}
	pol := s.currentPolicy()
	if pol.BlockAmberOverride {
		_ = s.recordAuditEvent(
			ctx,
			"amber_override_denied_policy",
			"warning",
			srv.ID,
			srv.Name,
			srv.DefaultDB,
			fmt.Sprintf("Denied AMBER override for %s by enterprise policy", srv.Name),
			map[string]any{
				"operation":   "GrantAmberOverride",
				"policy_flag": "block_amber_override",
			},
		)
		return ServerView{}, errors.New(msg(loc, "amber.denied_policy"))
	}

	if srv.LastAuditStatus != storage.AuditAmber {
		return ServerView{}, errors.New(msg(loc, "amber.requires_amber_status"))
	}
	var report scanner.AuditReport
	if strings.TrimSpace(srv.LastAuditJSON) == "" || json.Unmarshal([]byte(srv.LastAuditJSON), &report) != nil {
		return ServerView{}, errors.New(msg(loc, "amber.missing_amber_issues"))
	}
	fingerprints := extractAmberFingerprints(report)
	if len(fingerprints) == 0 {
		return ServerView{}, errors.New(msg(loc, "amber.missing_amber_issues"))
	}
	if !req.ResponsibilityAccepted {
		return ServerView{}, errors.New(msg(loc, "amber.responsibility_required"))
	}

	confirmName := strings.TrimSpace(req.ConfirmServerName)
	expectedName := strings.TrimSpace(srv.Name)
	if confirmName != expectedName {
		return ServerView{}, errors.New(msg(loc, "amber.confirm_name_mismatch", confirmName, expectedName))
	}

	mode := strings.TrimSpace(req.DurationMode)
	window, ok := amberDurationWindow(mode)
	if !ok {
		return ServerView{}, errors.New(msg(loc, "amber.invalid_duration_mode", req.DurationMode))
	}

	reason := strings.TrimSpace(req.Reason)
	reasonRunes := utf8.RuneCountInString(reason)
	if reasonRunes < amberReasonMinRunes {
		return ServerView{}, errors.New(msg(loc, "amber.reason_too_short", amberReasonMinRunes))
	}
	if reasonRunes > amberReasonMaxRunes {
		return ServerView{}, errors.New(msg(loc, "amber.reason_too_long", amberReasonMaxRunes))
	}

	ticket := strings.TrimSpace(req.TicketID)
	if utf8.RuneCountInString(ticket) > amberTicketMaxRunes {
		return ServerView{}, errors.New(msg(loc, "amber.ticket_too_long", amberTicketMaxRunes))
	}
	if pol.RequireTicketForAmber && ticket == "" {
		return ServerView{}, errors.New(msg(loc, "amber.ticket_required_by_policy"))
	}

	codesBytes, err := json.Marshal(fingerprints)
	if err != nil {
		return ServerView{}, fmt.Errorf("marshal amber fingerprints: %w", err)
	}

	now := s.currentTime()
	prevSrv := srv
	srv.ROOverrideAllowed = true
	srv.ROOverrideMode = mode
	srv.ROOverrideExpiresAt = now.Add(window).Format(time.RFC3339)
	srv.ROOverrideReason = scanner.SanitizeSecrets(reason)
	srv.ROOverrideTicket = scanner.SanitizeSecrets(ticket)
	srv.ROOverrideActor = scanner.SanitizeSecrets(resolveOSActor())
	srv.ROOverrideAcceptedAt = now.Format(time.RFC3339)
	srv.ROOverrideAuditCodes = string(codesBytes)

	if err := st.UpsertServer(ctx, srv); err != nil {
		return ServerView{}, err
	}
	if err := s.recordAuditEvent(
		ctx,
		"amber_override_granted",
		"warning",
		srv.ID,
		srv.Name,
		srv.DefaultDB,
		fmt.Sprintf("Granted AMBER catalog-only override (%s) for %s", mode, srv.Name),
		map[string]any{
			"mode":        mode,
			"expires_at":  srv.ROOverrideExpiresAt,
			"accepted_at": srv.ROOverrideAcceptedAt,
			"reason":      srv.ROOverrideReason,
			"ticket_id":   srv.ROOverrideTicket,
			"audit_codes": fingerprints,
		},
	); err != nil {
		_ = st.UpsertServer(ctx, prevSrv)
		return ServerView{}, err
	}

	return s.serverViewForRecord(ctx, st, srv)
}

// RevokeAmberOverride manually revokes any active or stored AMBER catalog override on serverID
// and records an amber_override_revoked_manual event in security_audit_log.
func (s *Service) RevokeAmberOverride(serverID string) (ServerView, error) {
	if err := s.requireUnlocked(); err != nil {
		return ServerView{}, err
	}
	ctx := s.baseContext()
	id := strings.TrimSpace(serverID)
	if id == "" {
		return ServerView{}, errors.New(msg(s.currentLocale(), "amber.server_id_required"))
	}

	st := s.activeStore()
	srv, err := st.GetServer(ctx, id)
	if err != nil {
		return ServerView{}, err
	}

	hadState := hasAnyROOverrideState(srv)
	prevMode := srv.ROOverrideMode
	prevTicket := srv.ROOverrideTicket
	prevAccepted := srv.ROOverrideAcceptedAt
	prevExpires := srv.ROOverrideExpiresAt

	clearServerROOverrideFields(&srv)
	if err := st.UpsertServer(ctx, srv); err != nil {
		return ServerView{}, err
	}
	if hadState {
		if err := s.recordAuditEvent(
			ctx,
			"amber_override_revoked_manual",
			"info",
			srv.ID,
			srv.Name,
			srv.DefaultDB,
			fmt.Sprintf("Manually revoked AMBER override for %s", srv.Name),
			map[string]any{
				"source":               "manual_revoke",
				"previous_mode":        prevMode,
				"previous_ticket_id":   prevTicket,
				"previous_accepted_at": prevAccepted,
				"previous_expires_at":  prevExpires,
			},
		); err != nil {
			return ServerView{}, err
		}
	}

	return s.serverViewForRecord(ctx, st, srv)
}

func (s *Service) serverViewForRecord(ctx context.Context, st *storage.Store, srv storage.ServerRecord) (ServerView, error) {
	dbs, err := st.ListDatabases(ctx, srv.ID)
	if err != nil {
		return ServerView{}, err
	}
	return s.toServerView(srv, len(dbs)), nil
}
