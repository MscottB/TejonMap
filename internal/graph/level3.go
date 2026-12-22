package graph

import (
	"fmt"
	"sort"

	"tejonmap/internal/storage"
)

// BuildLevel3ER builds a focused ER diagram containing ONLY selected tables
// and their direct 1-hop FK neighbors, collapsing child partitions into their parent tables.
func BuildLevel3ER(
	selectedObjectIDs []string,
	objects []storage.DBObjectRecord,
	columns []storage.ColumnRecord,
	fks []storage.ForeignKeyRecord,
) GraphPayload {
	acc := newGraphAccumulator(3)
	if len(selectedObjectIDs) == 0 {
		return acc.payload()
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

	partitionCount := make(map[string]int)
	for _, obj := range objects {
		if obj.ParentObjectID != "" {
			rootID := resolveRoot(obj.ParentObjectID)
			if rootID != "" && rootID != obj.ID {
				partitionCount[rootID]++
			}
		}
	}

	selectedSet := make(map[string]bool, len(selectedObjectIDs))
	includedSet := make(map[string]bool, len(selectedObjectIDs))
	for _, id := range selectedObjectIDs {
		rootID := resolveRoot(id)
		if rootID == "" {
			continue
		}
		selectedSet[rootID] = true
		includedSet[rootID] = true
	}

	sortedFKs := append([]storage.ForeignKeyRecord(nil), fks...)
	sort.Slice(sortedFKs, func(i, j int) bool {
		if sortedFKs[i].ConstraintName != sortedFKs[j].ConstraintName {
			return sortedFKs[i].ConstraintName < sortedFKs[j].ConstraintName
		}
		return sortedFKs[i].ID < sortedFKs[j].ID
	})

	for _, fk := range sortedFKs {
		src := resolveRoot(fk.SrcObjectID)
		dst := resolveRoot(fk.DstObjectID)
		if selectedSet[src] && dst != "" {
			includedSet[dst] = true
		}
		if selectedSet[dst] && src != "" {
			includedSet[src] = true
		}
	}

	colsByObj := make(map[string][]storage.ColumnRecord)
	for _, col := range columns {
		colsByObj[col.ObjectID] = append(colsByObj[col.ObjectID], col)
	}
	for objID := range colsByObj {
		cols := colsByObj[objID]
		sort.Slice(cols, func(i, j int) bool {
			if cols[i].OrdinalPos != cols[j].OrdinalPos {
				return cols[i].OrdinalPos < cols[j].OrdinalPos
			}
			if cols[i].Name != cols[j].Name {
				return cols[i].Name < cols[j].Name
			}
			return cols[i].ID < cols[j].ID
		})
	}

	sortedObjs := append([]storage.DBObjectRecord(nil), objects...)
	sort.Slice(sortedObjs, func(i, j int) bool {
		if sortedObjs[i].SchemaName != sortedObjs[j].SchemaName {
			return sortedObjs[i].SchemaName < sortedObjs[j].SchemaName
		}
		if sortedObjs[i].Name != sortedObjs[j].Name {
			return sortedObjs[i].Name < sortedObjs[j].Name
		}
		return sortedObjs[i].ID < sortedObjs[j].ID
	})

	emittedNodes := make(map[string]struct{})
	for _, obj := range sortedObjs {
		if obj.ParentObjectID != "" {
			continue
		}
		if !includedSet[obj.ID] {
			continue
		}
		emittedNodes[obj.ID] = struct{}{}
		cols := colsByObj[obj.ID]
		if cols == nil {
			cols = make([]storage.ColumnRecord, 0)
		}
		acc.addNode(GraphNode{
			ID:         obj.ID,
			Type:       fallbackString(obj.ObjectType, "table"),
			Label:      qualifiedName(obj.SchemaName, obj.Name),
			Provenance: "catalog",
			Data: map[string]any{
				"object_id":       obj.ID,
				"database_id":     obj.DatabaseID,
				"schema_name":     obj.SchemaName,
				"name":            obj.Name,
				"object_type":     obj.ObjectType,
				"row_estimate":    obj.RowEstimate,
				"size_mb":         storage.ObjectTotalSizeMB(obj.MetadataJSON),
				"description":     obj.Description,
				"columns":         cols,
				"partition_count": partitionCount[obj.ID],
				"selected":        selectedSet[obj.ID],
			},
		})
	}

	for _, fk := range sortedFKs {
		src := resolveRoot(fk.SrcObjectID)
		dst := resolveRoot(fk.DstObjectID)
		if _, ok := emittedNodes[src]; !ok {
			continue
		}
		if _, ok := emittedNodes[dst]; !ok {
			continue
		}
		colLabel := fmt.Sprintf("%s -> %s", fk.SrcColumn, fk.DstColumn)
		label := colLabel
		if fk.ConstraintName != "" {
			label = fmt.Sprintf("%s (%s)", fk.ConstraintName, colLabel)
		}
		acc.addEdge(GraphEdge{
			ID:         fallbackString(fk.ID, fmt.Sprintf("fk:%s:%s:%s", src, dst, fk.SrcColumn)),
			Source:     src,
			Target:     dst,
			Label:      label,
			Provenance: "catalog",
			Dashed:     false,
			Data: map[string]any{
				"fk_id":           fk.ID,
				"constraint_name": fk.ConstraintName,
				"src_column":      fk.SrcColumn,
				"dst_column":      fk.DstColumn,
			},
		})
	}

	return acc.payload()
}
