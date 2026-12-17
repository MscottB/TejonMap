package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// CreateBaselineRequest configures creating an immutable metadata baseline for one cataloged database.
type CreateBaselineRequest struct {
	ServerID           string `json:"server_id"`
	DatabaseID         string `json:"database_id"`
	Label              string `json:"label"`
	Category           string `json:"category"`
	Notes              string `json:"notes"`
	IncludeAnnotations bool   `json:"include_annotations"`
}

// UpdateBaselineMetaRequest updates only the editable metadata (label, category, notes) of a baseline.
type UpdateBaselineMetaRequest struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Notes    string `json:"notes"`
}

// buildBaselinePayloadFromStore constructs a canonicalized, natural-key BaselinePayload from the
// current local catalog state of a database. Reused both when freezing baselines and when comparing
// a baseline against the live catalog state.
func buildBaselinePayloadFromStore(
	ctx context.Context,
	st *storage.Store,
	srv storage.ServerRecord,
	db storage.DatabaseRecord,
	includeAnnotations bool,
	capturedAt string,
) (storage.BaselinePayload, error) {
	objs, err := st.ListDBObjects(ctx, db.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list database objects: %w", err)
	}

	objByID := make(map[string]storage.DBObjectRecord, len(objs))
	objIDs := make([]string, 0, len(objs))
	for _, o := range objs {
		objByID[o.ID] = o
		objIDs = append(objIDs, o.ID)
	}

	cols, err := st.ListColumnsByObjectIDs(ctx, objIDs)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list object columns: %w", err)
	}
	colsByObj := make(map[string][]storage.BaselineColumn, len(objs))
	for _, c := range cols {
		colsByObj[c.ObjectID] = append(colsByObj[c.ObjectID], storage.BaselineColumn{
			OrdinalPos:        c.OrdinalPos,
			Name:              c.Name,
			DataType:          c.DataType,
			IsNullable:        c.IsNullable,
			IsPK:              c.IsPK,
			DefaultExpr:       c.DefaultExpr,
			Description:       c.Description,
			CheckOrEnumValues: c.CheckOrEnumValues,
		})
	}

	bObjs := make([]storage.BaselineObject, 0, len(objs))
	for _, o := range objs {
		var parentSchema, parentName string
		if o.ParentObjectID != "" {
			if parent, ok := objByID[o.ParentObjectID]; ok {
				parentSchema = parent.SchemaName
				parentName = parent.Name
			}
		}
		bObjs = append(bObjs, storage.BaselineObject{
			SchemaName:         o.SchemaName,
			Name:               o.Name,
			ObjectType:         o.ObjectType,
			ParentSchema:       parentSchema,
			ParentName:         parentName,
			RowEstimate:        o.RowEstimate,
			Description:        o.Description,
			IsEncrypted:        o.IsEncrypted,
			ContentHash:        o.ContentHash,
			ViewDefinitionHash: storage.ExtractViewDefinitionHash(o.MetadataJSON),
			Columns:            colsByObj[o.ID],
		})
	}

	fks, err := st.ListForeignKeys(ctx, db.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list foreign keys: %w", err)
	}
	bFKs := make([]storage.BaselineForeignKey, 0, len(fks))
	for _, fk := range fks {
		src, okSrc := objByID[fk.SrcObjectID]
		dst, okDst := objByID[fk.DstObjectID]
		if !okSrc || !okDst {
			continue
		}
		bFKs = append(bFKs, storage.BaselineForeignKey{
			ConstraintName: fk.ConstraintName,
			SrcSchema:      src.SchemaName,
			SrcTable:       src.Name,
			SrcColumn:      fk.SrcColumn,
			DstSchema:      dst.SchemaName,
			DstTable:       dst.Name,
			DstColumn:      fk.DstColumn,
		})
	}

	routines, err := st.ListRoutines(ctx, db.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list routines: %w", err)
	}
	bRoutines := make([]storage.BaselineRoutine, 0, len(routines))
	for _, rt := range routines {
		bRoutines = append(bRoutines, storage.BaselineRoutine{
			SchemaName:  rt.SchemaName,
			Name:        rt.Name,
			RoutineType: rt.RoutineType,
			Signature:   rt.Signature,
			Description: rt.Description,
			Definition:  rt.Definition,
			IsEncrypted: rt.IsEncrypted,
			ContentHash: rt.ContentHash,
		})
	}

	principals, err := st.ListPrincipals(ctx, srv.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list principals: %w", err)
	}
	principalByID := make(map[string]storage.PrincipalRecord, len(principals))
	for _, pr := range principals {
		principalByID[pr.ID] = pr
	}

	perms, err := st.ListPermissions(ctx, srv.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list permissions: %w", err)
	}
	bPerms := make([]storage.BaselinePermission, 0)
	for _, perm := range perms {
		isTargetDB := perm.DatabaseID == db.ID
		isServerScope := perm.DatabaseID == "" && strings.EqualFold(strings.TrimSpace(perm.ScopeType), "SERVER")
		if !isTargetDB && !isServerScope {
			continue
		}
		pr, ok := principalByID[perm.PrincipalID]
		if !ok {
			continue
		}
		bPerms = append(bPerms, storage.BaselinePermission{
			PrincipalName:         pr.Name,
			PrincipalType:         pr.PrincipalType,
			IsSuperuserOrSysadmin: pr.IsSuperuserOrSysadmin,
			IsDisabled:            pr.IsDisabled,
			ScopeType:             perm.ScopeType,
			ObjectName:            perm.ObjectName,
			PermissionName:        perm.PermissionName,
			State:                 perm.State,
		})
	}

	memberships, err := st.ListMemberships(ctx, srv.ID)
	if err != nil {
		return storage.BaselinePayload{}, fmt.Errorf("list memberships: %w", err)
	}
	bMemberships := make([]storage.BaselineRoleMembership, 0)
	for _, m := range memberships {
		var scope string
		if m.DatabaseID == db.ID {
			scope = "database"
		} else if m.DatabaseID == "" {
			scope = "server"
		} else {
			continue
		}
		member, okM := principalByID[m.MemberPrincipalID]
		role, okR := principalByID[m.RolePrincipalID]
		if !okM || !okR {
			continue
		}
		bMemberships = append(bMemberships, storage.BaselineRoleMembership{
			MemberName: member.Name,
			RoleName:   role.Name,
			Scope:      scope,
		})
	}

	bAnns := make([]storage.BaselineAnnotation, 0)
	if includeAnnotations {
		anns, err := st.ListAnnotations(ctx, "", "")
		if err != nil {
			return storage.BaselinePayload{}, fmt.Errorf("list annotations: %w", err)
		}
		dbKey := storage.AnnotationKeyDatabase(srv.ID, db.Name)
		dbKeyLower := strings.ToLower(dbKey)
		dbPrefixLower := dbKeyLower + "/"
		srvPrefixLower := strings.ToLower(strings.TrimSpace(srv.ID)) + "/"
		for _, ann := range anns {
			keyLower := strings.ToLower(strings.TrimSpace(ann.TargetKey))
			if keyLower != dbKeyLower && !strings.HasPrefix(keyLower, dbPrefixLower) {
				continue
			}
			relKey := ann.TargetKey
			if strings.HasPrefix(keyLower, srvPrefixLower) && len(ann.TargetKey) > len(srvPrefixLower) {
				relKey = ann.TargetKey[len(srvPrefixLower):]
			}
			bAnns = append(bAnns, storage.BaselineAnnotation{
				TargetKind:  ann.TargetKind,
				TargetKey:   ann.TargetKey,
				RelativeKey: relKey,
				Notes:       ann.Notes,
				Source:      ann.Source,
				UpdatedAt:   ann.UpdatedAt,
			})
		}
	}

	payload := storage.BaselinePayload{
		SchemaVersion:   storage.BaselineSchemaVersion,
		CapturedAt:      capturedAt,
		ServerName:      srv.Name,
		Engine:          srv.Engine,
		EngineVersion:   srv.EngineVersion,
		DatabaseName:    db.Name,
		Owner:           db.Owner,
		Collation:       db.Collation,
		SizeMB:          db.SizeMB,
		Objects:         bObjs,
		ForeignKeys:     bFKs,
		Routines:        bRoutines,
		Permissions:     bPerms,
		RoleMemberships: bMemberships,
		Annotations:     bAnns,
	}
	storage.CanonicalizeBaselinePayload(&payload)
	return payload, nil
}

// CreateDatabaseBaseline freezes an immutable, encrypted metadata snapshot of a cataloged database.
func (s *Service) CreateDatabaseBaseline(req CreateBaselineRequest) (storage.BaselineRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.BaselineRecord{}, err
	}
	dbID := strings.TrimSpace(req.DatabaseID)
	if dbID == "" {
		return storage.BaselineRecord{}, errors.New("database_id is required")
	}

	ctx := s.baseContext()
	st := s.activeStore()
	dbRec, err := st.GetDatabase(ctx, dbID)
	if err != nil {
		return storage.BaselineRecord{}, fmt.Errorf("load database: %w", err)
	}
	if reqSrvID := strings.TrimSpace(req.ServerID); reqSrvID != "" && reqSrvID != dbRec.ServerID {
		return storage.BaselineRecord{}, errors.New("database does not belong to specified server_id")
	}
	srv, err := st.GetServer(ctx, dbRec.ServerID)
	if err != nil {
		return storage.BaselineRecord{}, fmt.Errorf("load server: %w", err)
	}

	now := s.currentTime().UTC()
	capturedAt := now.Format(time.RFC3339Nano)
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = fmt.Sprintf("%s — %s", dbRec.Name, now.Format("2006-01-02 15:04"))
	}

	payload, err := buildBaselinePayloadFromStore(ctx, st, srv, dbRec, req.IncludeAnnotations, capturedAt)
	if err != nil {
		return storage.BaselineRecord{}, err
	}

	created, err := st.CreateBaseline(ctx, storage.BaselineRecord{
		ServerID:     srv.ID,
		DatabaseID:   dbRec.ID,
		ServerName:   srv.Name,
		Engine:       srv.Engine,
		DatabaseName: dbRec.Name,
		Label:        label,
		Category:     storage.NormalizeBaselineCategory(req.Category),
		Notes:        strings.TrimSpace(req.Notes),
		CreatedAt:    capturedAt,
	}, payload)
	if err != nil {
		return storage.BaselineRecord{}, err
	}

	if auditErr := s.recordAuditEvent(
		ctx,
		"baseline_created",
		"info",
		srv.ID,
		srv.Name,
		dbRec.Name,
		fmt.Sprintf("Created database baseline %q (%s)", created.Label, created.Category),
		map[string]any{
			"baseline_id":   created.ID,
			"category":      created.Category,
			"schema_hash":   created.SchemaHash,
			"payload_bytes": created.PayloadBytes,
			"tables":        created.Summary.Tables,
			"views":         created.Summary.Views,
			"routines":      created.Summary.Routines,
			"permissions":   created.Summary.Permissions,
		},
	); auditErr != nil {
		log.Printf("app: record baseline_created audit event: %s", scanner.SanitizeSecrets(auditErr.Error()))
	}
	return created, nil
}

// ListDatabaseBaselines lists lightweight metadata for baselines stored in the active workspace.
func (s *Service) ListDatabaseBaselines(filter storage.BaselineFilter) ([]storage.BaselineRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListBaselines(s.baseContext(), filter)
}

// GetDatabaseBaseline returns a baseline's metadata and decrypted immutable historical payload.
func (s *Service) GetDatabaseBaseline(id string) (storage.BaselineDetail, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.BaselineDetail{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return storage.BaselineDetail{}, errors.New("baseline id is required")
	}
	return s.activeStore().GetBaseline(s.baseContext(), id)
}

// UpdateDatabaseBaselineMeta updates only the label, category, and notes of an existing baseline.
func (s *Service) UpdateDatabaseBaselineMeta(req UpdateBaselineMetaRequest) (storage.BaselineRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.BaselineRecord{}, err
	}
	return s.activeStore().UpdateBaselineMeta(s.baseContext(), req.ID, req.Label, req.Category, strings.TrimSpace(req.Notes))
}

// DeleteDatabaseBaseline permanently deletes a saved baseline from the active workspace.
func (s *Service) DeleteDatabaseBaseline(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("baseline id is required")
	}

	ctx := s.baseContext()
	st := s.activeStore()

	var prev *storage.BaselineRecord
	if detail, err := st.GetBaseline(ctx, id); err == nil {
		rec := detail.Baseline
		prev = &rec
	}

	if err := st.DeleteBaseline(ctx, id); err != nil {
		return err
	}

	if prev != nil {
		if auditErr := s.recordAuditEvent(
			ctx,
			"baseline_deleted",
			"info",
			prev.ServerID,
			prev.ServerName,
			prev.DatabaseName,
			fmt.Sprintf("Deleted database baseline %q", prev.Label),
			map[string]any{
				"baseline_id": prev.ID,
				"category":    prev.Category,
				"schema_hash": prev.SchemaHash,
			},
		); auditErr != nil {
			log.Printf("app: record baseline_deleted audit event: %s", scanner.SanitizeSecrets(auditErr.Error()))
		}
	}
	return nil
}
