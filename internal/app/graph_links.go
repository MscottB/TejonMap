package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/graph"
	"tejonmap/internal/storage"
)

// GetGraph builds the Vue Flow payload for Level 1 (topology), Level 2 (database), or Level 3 (focused ER).
func (s *Service) GetGraph(level int, focusID string, objectIDs []string, filter graph.GraphFilter) (graph.GraphPayload, error) {
	if err := s.requireUnlocked(); err != nil {
		return graph.GraphPayload{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	switch level {
	case 1:
		servers, dbs, links, refs, manuals, sessions, err := s.loadTopologyInputs(ctx)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		resolvedLinks, resolvedRefs, _ := analyzer.ResolveLinks(servers, dbs, links, refs)
		bridges := analyzer.CorrelateSessionBridges(servers, sessions)
		return graph.BuildLevel1(servers, dbs, resolvedLinks, resolvedRefs, manuals, bridges, filter), nil

	case 2:
		if focusID == "" {
			return graph.GraphPayload{}, errors.New("focusID (database ID) is required for level 2 graph")
		}
		servers, dbs, links, refs, _, _, err := s.loadTopologyInputs(ctx)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		var targetDB storage.DatabaseRecord
		found := false
		for _, db := range dbs {
			if db.ID == focusID {
				targetDB = db
				found = true
				break
			}
		}
		if !found {
			return graph.GraphPayload{}, fmt.Errorf("database %q not found", focusID)
		}
		_, resolvedRefs, _ := analyzer.ResolveLinks(servers, dbs, links, refs)
		objects, err := st.ListDBObjects(ctx, focusID)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		routines, err := st.ListRoutinesMetadata(ctx, focusID)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		principals, err := st.ListPrincipals(ctx, targetDB.ServerID)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		permissions, err := st.ListPermissions(ctx, targetDB.ServerID)
		if err != nil {
			return graph.GraphPayload{}, err
		}
		return graph.BuildLevel2(targetDB, objects, routines, resolvedRefs, principals, permissions), nil

	case 3:
		if len(objectIDs) == 0 {
			return graph.BuildLevel3ER(nil, nil, nil, nil), nil
		}
		var (
			objects []storage.DBObjectRecord
			columns []storage.ColumnRecord
			fks     []storage.ForeignKeyRecord
		)
		var dbIDs []string
		if focusID != "" {
			dbIDs = []string{focusID}
		} else {
			dbs, err := st.ListAllDatabases(ctx)
			if err != nil {
				return graph.GraphPayload{}, err
			}
			for _, db := range dbs {
				dbIDs = append(dbIDs, db.ID)
			}
		}
		for _, dbID := range dbIDs {
			objs, err := st.ListDBObjects(ctx, dbID)
			if err != nil {
				return graph.GraphPayload{}, err
			}
			objects = append(objects, objs...)
			dbFKs, err := st.ListForeignKeys(ctx, dbID)
			if err != nil {
				return graph.GraphPayload{}, err
			}
			fks = append(fks, dbFKs...)
		}
		objByID := make(map[string]storage.DBObjectRecord, len(objects))
		for _, obj := range objects {
			objByID[obj.ID] = obj
		}
		resolveRoot := func(id string) string {
			curr := id
			seen := make(map[string]struct{}, 4)
			for curr != "" {
				if _, loop := seen[curr]; loop {
					break
				}
				seen[curr] = struct{}{}
				obj, ok := objByID[curr]
				if !ok || obj.ParentObjectID == "" {
					return curr
				}
				curr = obj.ParentObjectID
			}
			return curr
		}
		selectedSet := make(map[string]bool, len(objectIDs))
		neededSet := make(map[string]bool, len(objectIDs))
		for _, id := range objectIDs {
			rootID := resolveRoot(id)
			if rootID == "" {
				continue
			}
			selectedSet[rootID] = true
			neededSet[rootID] = true
		}
		for _, fk := range fks {
			src := resolveRoot(fk.SrcObjectID)
			dst := resolveRoot(fk.DstObjectID)
			if selectedSet[src] && dst != "" {
				neededSet[dst] = true
			}
			if selectedSet[dst] && src != "" {
				neededSet[src] = true
			}
		}
		for _, o := range objects {
			if o.ParentObjectID != "" || !neededSet[o.ID] {
				continue
			}
			cols, err := st.ListColumns(ctx, o.ID)
			if err != nil {
				return graph.GraphPayload{}, err
			}
			columns = append(columns, cols...)
		}
		return graph.BuildLevel3ER(objectIDs, objects, columns, fks), nil

	default:
		return graph.GraphPayload{}, fmt.Errorf("unsupported graph level %d", level)
	}
}

// BindManualLink saves a manual server-to-server/database edge binding.
func (s *Service) BindManualLink(req BindManualLinkRequest) (storage.ManualLinkRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.ManualLinkRecord{}, err
	}
	if strings.TrimSpace(req.SourceServerID) == "" || strings.TrimSpace(req.TargetServerID) == "" {
		return storage.ManualLinkRecord{}, errors.New("source_server_id and target_server_id are required")
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = uuid.NewString()
	}
	rec := storage.ManualLinkRecord{
		ID:               id,
		ExternalLinkID:   strings.TrimSpace(req.ExternalLinkID),
		SourceServerID:   strings.TrimSpace(req.SourceServerID),
		TargetServerID:   strings.TrimSpace(req.TargetServerID),
		TargetDatabaseID: strings.TrimSpace(req.TargetDatabaseID),
		Label:            strings.TrimSpace(req.Label),
		Notes:            strings.TrimSpace(req.Notes),
	}
	if err := s.activeStore().SaveManualLink(s.baseContext(), rec); err != nil {
		return storage.ManualLinkRecord{}, err
	}
	return rec, nil
}

// DeleteManualLink removes a manual topology binding by ID.
func (s *Service) DeleteManualLink(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.activeStore().DeleteManualLink(s.baseContext(), id)
}

func (s *Service) loadTopologyInputs(ctx context.Context) (
	[]storage.ServerRecord,
	[]storage.DatabaseRecord,
	[]storage.ExternalLinkRecord,
	[]storage.CodeReferenceRecord,
	[]storage.ManualLinkRecord,
	[]storage.SessionSnapshotRecord,
	error,
) {
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}
	manuals, err := st.ListManualLinks(ctx)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}

	var links []storage.ExternalLinkRecord
	var sessions []storage.SessionSnapshotRecord
	for _, srv := range servers {
		srvLinks, err := st.ListExternalLinks(ctx, srv.ID)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		links = append(links, srvLinks...)

		srvSessions, err := st.ListSessionSnapshots(ctx, srv.ID)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		sessions = append(sessions, srvSessions...)
	}

	var refs []storage.CodeReferenceRecord
	for _, db := range dbs {
		dbRefs, err := st.ListCodeReferences(ctx, db.ID)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, err
		}
		refs = append(refs, dbRefs...)
	}

	return servers, dbs, links, refs, manuals, sessions, nil
}
