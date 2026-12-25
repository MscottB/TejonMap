package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"tejonmap/internal/diff"
	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

// CompareBaselinesRequest selects any two database states (baseline or live catalog DB) to compare.
type CompareBaselinesRequest struct {
	LeftKind  string           `json:"left_kind"`
	LeftID    string           `json:"left_id"`
	RightKind string           `json:"right_kind"`
	RightID   string           `json:"right_id"`
	Options   diff.DiffOptions `json:"options"`
}

func normalizeDiffSideKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case diff.SideKindBaseline:
		return diff.SideKindBaseline, nil
	case diff.SideKindCurrentDB:
		return diff.SideKindCurrentDB, nil
	default:
		return "", fmt.Errorf("invalid diff side kind %q (expected baseline or current_db)", raw)
	}
}

func (s *Service) resolveDiffSide(
	ctx context.Context,
	st *storage.Store,
	kind string,
	id string,
) (diff.DiffSideRef, storage.BaselinePayload, string, error) {
	normKind, err := normalizeDiffSideKind(kind)
	if err != nil {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", fmt.Errorf("%s id is required", normKind)
	}

	if normKind == diff.SideKindBaseline {
		detail, err := st.GetBaseline(ctx, id)
		if err != nil {
			return diff.DiffSideRef{}, storage.BaselinePayload{}, "", fmt.Errorf("load baseline %s: %w", id, err)
		}
		ref := diff.DiffSideRef{
			Kind:         diff.SideKindBaseline,
			ID:           detail.Baseline.ID,
			Label:        detail.Baseline.Label,
			ServerName:   detail.Baseline.ServerName,
			Engine:       detail.Baseline.Engine,
			DatabaseName: detail.Baseline.DatabaseName,
			CapturedAt:   detail.Baseline.CreatedAt,
			SchemaHash:   detail.Baseline.SchemaHash,
			Category:     detail.Baseline.Category,
		}
		srvID := strings.TrimSpace(detail.Baseline.ServerID)
		if srvID == "" && strings.TrimSpace(detail.Baseline.ServerName) != "" {
			if srvs, listErr := st.ListServers(ctx); listErr == nil {
				for _, srv := range srvs {
					if strings.EqualFold(strings.TrimSpace(srv.Name), strings.TrimSpace(detail.Baseline.ServerName)) {
						srvID = srv.ID
						break
					}
				}
			}
		}
		return ref, detail.Payload, srvID, nil
	}

	dbRec, err := st.GetDatabase(ctx, id)
	if err != nil {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", fmt.Errorf("load database %s: %w", id, err)
	}
	srv, err := st.GetServer(ctx, dbRec.ServerID)
	if err != nil {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", fmt.Errorf("load server %s: %w", dbRec.ServerID, err)
	}
	capturedAt := dbRec.LastSeenAt
	if capturedAt == "" {
		capturedAt = s.currentTime().UTC().Format(time.RFC3339Nano)
	}
	payload, err := buildBaselinePayloadFromStore(ctx, st, srv, dbRec, false, capturedAt)
	if err != nil {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", err
	}
	schemaHash, err := storage.ComputeBaselineSchemaHash(payload)
	if err != nil {
		return diff.DiffSideRef{}, storage.BaselinePayload{}, "", err
	}
	ref := diff.DiffSideRef{
		Kind:         diff.SideKindCurrentDB,
		ID:           dbRec.ID,
		Label:        "",
		ServerName:   srv.Name,
		Engine:       srv.Engine,
		DatabaseName: dbRec.Name,
		CapturedAt:   capturedAt,
		SchemaHash:   schemaHash,
	}
	return ref, payload, srv.ID, nil
}

// CompareDatabaseStates performs a 100% local, read-only comparison between any combination of
// saved baselines and currently cataloged databases (including cross-DB DESA vs. PROD comparisons).
func (s *Service) CompareDatabaseStates(req CompareBaselinesRequest) (diff.DiffReport, error) {
	rep, _, _, err := s.compareDatabaseStatesWithPayloads(req)
	return rep, err
}

func (s *Service) compareDatabaseStatesWithPayloads(req CompareBaselinesRequest) (diff.DiffReport, storage.BaselinePayload, storage.BaselinePayload, error) {
	if err := s.requireUnlocked(); err != nil {
		return diff.DiffReport{}, storage.BaselinePayload{}, storage.BaselinePayload{}, err
	}
	if strings.TrimSpace(req.LeftID) == "" || strings.TrimSpace(req.RightID) == "" {
		return diff.DiffReport{}, storage.BaselinePayload{}, storage.BaselinePayload{}, errors.New("left_id and right_id are required")
	}

	ctx := s.baseContext()
	st := s.activeStore()

	leftRef, leftPayload, leftServerID, err := s.resolveDiffSide(ctx, st, req.LeftKind, req.LeftID)
	if err != nil {
		return diff.DiffReport{}, storage.BaselinePayload{}, storage.BaselinePayload{}, fmt.Errorf("resolve left side: %w", err)
	}
	rightRef, rightPayload, rightServerID, err := s.resolveDiffSide(ctx, st, req.RightKind, req.RightID)
	if err != nil {
		return diff.DiffReport{}, storage.BaselinePayload{}, storage.BaselinePayload{}, fmt.Errorf("resolve right side: %w", err)
	}

	rep := diff.Compare(leftRef, leftPayload, rightRef, rightPayload, req.Options)
	if rep.Summary.TotalChanges > 0 {
		rep.ImpactedApps = resolveDiffImpactedApps(ctx, st, rep, leftServerID, rightServerID)
	}
	return rep, leftPayload, rightPayload, nil
}

// FormatDiffReportRequest selects two database states and an output format (markdown, json, html, ai_markdown).
type FormatDiffReportRequest struct {
	LeftKind    string           `json:"left_kind"`
	LeftID      string           `json:"left_id"`
	RightKind   string           `json:"right_kind"`
	RightID     string           `json:"right_id"`
	Options     diff.DiffOptions `json:"options"`
	Format      string           `json:"format"`
	RedactHosts bool             `json:"redact_hosts"`
}

// FormatDiffReport computes a diff report and formats it as Markdown, JSON, standalone HTML,
// or an anonymized AI context brief, enforcing enterprise host-redaction policy when active.
func (s *Service) FormatDiffReport(req FormatDiffReportRequest) (string, error) {
	rep, leftPayload, rightPayload, err := s.compareDatabaseStatesWithPayloads(CompareBaselinesRequest{
		LeftKind:  req.LeftKind,
		LeftID:    req.LeftID,
		RightKind: req.RightKind,
		RightID:   req.RightID,
		Options:   req.Options,
	})
	if err != nil {
		return "", err
	}

	redactHosts := req.RedactHosts || s.currentPolicy().EnforceHostRedaction
	renderOpts := diff.RenderOptions{
		Locale:      s.currentLocale(),
		RedactHosts: redactHosts,
	}
	if redactHosts {
		red, rErr := s.buildCatalogRedactor(s.baseContext())
		if rErr != nil {
			return "", fmt.Errorf("cannot build anonymization redactor: %w", rErr)
		}
		// Pre-register linked servers / remote hosts from all baseline routines (covers deleted servers).
		for _, rt := range leftPayload.Routines {
			red.PreRegisterFromSQL(rt.Signature)
			red.PreRegisterFromSQL(rt.Definition)
		}
		for _, rt := range rightPayload.Routines {
			red.PreRegisterFromSQL(rt.Signature)
			red.PreRegisterFromSQL(rt.Definition)
		}
		renderOpts.Redactor = red
	}

	switch strings.ToLower(strings.TrimSpace(req.Format)) {
	case "", "markdown", "md":
		return diff.RenderMarkdown(rep, renderOpts), nil
	case "json":
		return diff.RenderJSON(rep, renderOpts)
	case "html":
		return diff.RenderHTML(rep, renderOpts), nil
	case "ai_markdown", "ai":
		return diff.BuildAIContextSnippet(rep, renderOpts), nil
	default:
		return "", fmt.Errorf("unsupported diff export format %q", req.Format)
	}
}

func (s *Service) buildCatalogRedactor(ctx context.Context) (*exporter.Redactor, error) {
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list servers for redactor: %w", err)
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return nil, fmt.Errorf("list databases for redactor: %w", err)
	}

	var (
		snaps      []storage.SessionSnapshotRecord
		links      []storage.ExternalLinkRecord
		refs       []storage.CodeReferenceRecord
		principals []storage.PrincipalRecord
	)
	for _, srv := range servers {
		l, err := st.ListExternalLinks(ctx, srv.ID)
		if err != nil {
			return nil, fmt.Errorf("list external links for redactor (%s): %w", srv.ID, err)
		}
		links = append(links, l...)
		sn, err := st.ListSessionSnapshots(ctx, srv.ID)
		if err != nil {
			return nil, fmt.Errorf("list sessions for redactor (%s): %w", srv.ID, err)
		}
		snaps = append(snaps, sn...)
		pr, err := st.ListPrincipals(ctx, srv.ID)
		if err != nil {
			return nil, fmt.Errorf("list principals for redactor (%s): %w", srv.ID, err)
		}
		principals = append(principals, pr...)
	}
	for _, db := range dbs {
		r, err := st.ListCodeReferences(ctx, db.ID)
		if err != nil {
			return nil, fmt.Errorf("list code references for redactor (%s): %w", db.ID, err)
		}
		refs = append(refs, r...)
	}
	redactor := exporter.NewRedactorWithTargets(servers, snaps, links, refs)
	redactor.RegisterPrincipals(principals)
	return redactor, nil
}
