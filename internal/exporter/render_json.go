package exporter

import (
	"encoding/json"
	"fmt"
)

type jsonAnnotation struct {
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Source     string `json:"source"`
	Tag        string `json:"tag,omitempty"`
	Notes      string `json:"notes"`
	Display    string `json:"display"`
}

type jsonColumn struct {
	TargetKey         string           `json:"target_key,omitempty"`
	Name              string           `json:"name"`
	DataType          string           `json:"data_type"`
	IsPK              bool             `json:"is_pk"`
	IsNullable        bool             `json:"is_nullable"`
	DefaultExpr       string           `json:"default_expr,omitempty"`
	Description       string           `json:"description,omitempty"`
	CheckOrEnumValues string           `json:"check_or_enum_values,omitempty"`
	Annotations       []jsonAnnotation `json:"annotations"`
	Dependencies      []jsonDependency `json:"dependencies,omitempty"`
}

type jsonForeignKey struct {
	ConstraintName string `json:"constraint_name"`
	SrcColumn      string `json:"src_column"`
	DstTable       string `json:"dst_table"`
	DstColumn      string `json:"dst_column"`
}

type jsonIncomingForeignKey struct {
	ConstraintName string `json:"constraint_name"`
	SrcTable       string `json:"src_table"`
	SrcColumn      string `json:"src_column"`
	DstColumn      string `json:"dst_column"`
}

type jsonInferredRelation struct {
	SrcTable   string `json:"src_table"`
	SrcColumn  string `json:"src_column,omitempty"`
	DstTable   string `json:"dst_table"`
	DstColumn  string `json:"dst_column,omitempty"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
	Evidence   string `json:"evidence,omitempty"`
}

type jsonObject struct {
	TargetKey           string                   `json:"target_key,omitempty"`
	Database            string                   `json:"database"`
	SchemaName          string                   `json:"schema_name"`
	Name                string                   `json:"name"`
	ObjectType          string                   `json:"object_type"`
	RowEstimate         int64                    `json:"row_estimate"`
	Description         string                   `json:"description,omitempty"`
	Annotations         []jsonAnnotation         `json:"annotations"`
	Dependencies        []jsonDependency         `json:"dependencies,omitempty"`
	Columns             []jsonColumn             `json:"columns"`
	ForeignKeys         []jsonForeignKey         `json:"foreign_keys"`
	IncomingForeignKeys []jsonIncomingForeignKey `json:"incoming_foreign_keys,omitempty"`
}

type jsonRoutine struct {
	TargetKey    string           `json:"target_key,omitempty"`
	Database     string           `json:"database"`
	SchemaName   string           `json:"schema_name"`
	Name         string           `json:"name"`
	RoutineType  string           `json:"routine_type"`
	Signature    string           `json:"signature,omitempty"`
	Description  string           `json:"description,omitempty"`
	Definition   string           `json:"definition,omitempty"`
	Summary      *RoutineSummary  `json:"summary,omitempty"`
	Annotations  []jsonAnnotation `json:"annotations"`
	Dependencies []jsonDependency `json:"dependencies,omitempty"`
}

type jsonServer struct {
	ID            string           `json:"id"`
	TargetKey     string           `json:"target_key,omitempty"`
	Name          string           `json:"name"`
	Engine        string           `json:"engine"`
	EngineVersion string           `json:"engine_version,omitempty"`
	EngineEdition string           `json:"engine_edition,omitempty"`
	Host          string           `json:"host"`
	Annotations   []jsonAnnotation `json:"annotations"`
}

type jsonDatabase struct {
	ID           string           `json:"id"`
	TargetKey    string           `json:"target_key,omitempty"`
	ServerName   string           `json:"server_name"`
	Name         string           `json:"name"`
	State        string           `json:"state"`
	Collation    string           `json:"collation,omitempty"`
	Annotations  []jsonAnnotation `json:"annotations"`
	Dependencies []jsonDependency `json:"dependencies,omitempty"`
}

type jsonLink struct {
	Name       string `json:"name"`
	LinkType   string `json:"link_type"`
	Provider   string `json:"provider"`
	TargetHost string `json:"target_host"`
	TargetDB   string `json:"target_db"`
	TargetRaw  string `json:"target_raw"`
}

type jsonPermission struct {
	Principal      string `json:"principal"`
	ScopeType      string `json:"scope_type"`
	ObjectName     string `json:"object_name"`
	PermissionName string `json:"permission_name"`
	State          string `json:"state"`
}

type jsonSavedQuery struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Database     string   `json:"database,omitempty"`
	GroupName    string   `json:"group_name,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Description  string   `json:"description,omitempty"`
	SQLText      string   `json:"sql_text"`
}

type jsonExportPayload struct {
	PrivacySummary        PrivacySummary         `json:"privacy_summary"`
	DialectRules          []string               `json:"dialect_rules,omitempty"`
	DomainRules           string                 `json:"domain_rules,omitempty"`
	UserGoal              string                 `json:"user_goal,omitempty"`
	Servers               []jsonServer           `json:"servers"`
	Databases             []jsonDatabase         `json:"databases"`
	Objects               []jsonObject           `json:"objects"`
	InferredRelationships []jsonInferredRelation `json:"inferred_relationships,omitempty"`
	CommonJoinPatterns    []string               `json:"common_join_patterns,omitempty"`
	Routines              []jsonRoutine          `json:"routines"`
	Links                 []jsonLink             `json:"links"`
	SavedQueries          []jsonSavedQuery       `json:"saved_queries,omitempty"`
	Permissions           []jsonPermission       `json:"permissions"`
}

func renderJSON(re *resolvedExport) (string, error) {
	payload := jsonExportPayload{
		PrivacySummary: PrivacySummary{
			RowDataIncluded:       false,
			SecretsRedacted:       true,
			SecretsRedactionScope: "known_patterns",
			HostsAnonymized:       re.redactHosts,
		},
		DialectRules: collectDialectRules(re.servers),
		DomainRules:  re.scrubText(re.domainRules),
		UserGoal:     re.scrubText(re.userGoal),
		Servers:      make([]jsonServer, 0, len(re.servers)),
		Databases:    make([]jsonDatabase, 0, len(re.databases)),
		Objects:      make([]jsonObject, 0, len(re.objects)),
		Routines:     make([]jsonRoutine, 0, len(re.routines)),
		Links:        make([]jsonLink, 0, len(re.links)),
		SavedQueries: make([]jsonSavedQuery, 0, len(re.savedQueries)),
		Permissions:  make([]jsonPermission, 0, len(re.permissions)),
	}

	optKey := func(k string) string {
		if re.omitTargetKeys {
			return ""
		}
		return re.scrubText(k)
	}

	for _, srv := range re.servers {
		payload.Servers = append(payload.Servers, jsonServer{
			ID:            srv.ID,
			TargetKey:     optKey(serverTargetKey(srv)),
			Name:          re.scrubHost(srv.Name),
			Engine:        string(srv.Engine),
			EngineVersion: re.scrubText(srv.EngineVersion),
			EngineEdition: re.scrubText(srv.EngineEdition),
			Host:          re.scrubHost(srv.Host),
			Annotations:   toJSONAnnotations(re.anns.forServer(srv), re.scrubText),
		})
	}

	for _, db := range re.databases {
		srv := re.serverByID[db.ServerID]
		payload.Databases = append(payload.Databases, jsonDatabase{
			ID:           db.ID,
			TargetKey:    optKey(databaseTargetKey(db, srv)),
			ServerName:   re.scrubHost(srv.Name),
			Name:         db.Name,
			State:        db.State,
			Collation:    db.Collation,
			Annotations:  toJSONAnnotations(re.anns.forDatabase(db, srv), re.scrubText),
			Dependencies: re.deps.toJSONDependencies(re.deps.forDatabase(db, srv), re),
		})
	}

	for _, obj := range re.objects {
		db := re.dbByID[obj.DatabaseID]
		srv := re.serverByID[db.ServerID]
		jCols := make([]jsonColumn, 0, len(re.colsByObj[obj.ID]))
		for _, col := range re.colsByObj[obj.ID] {
			jCols = append(jCols, jsonColumn{
				TargetKey:         optKey(columnTargetKey(col, obj, db, srv)),
				Name:              col.Name,
				DataType:          col.DataType,
				IsPK:              col.IsPK,
				IsNullable:        col.IsNullable,
				DefaultExpr:       re.scrubText(col.DefaultExpr),
				Description:       re.scrubText(col.Description),
				CheckOrEnumValues: re.scrubText(col.CheckOrEnumValues),
				Annotations:       toJSONAnnotations(re.anns.forColumn(col, obj, db, srv), re.scrubText),
				Dependencies:      re.deps.toJSONDependencies(re.deps.forColumn(col, obj, db, srv), re),
			})
		}
		jFKs := make([]jsonForeignKey, 0, len(re.fksBySrc[obj.ID]))
		for _, fk := range re.fksBySrc[obj.ID] {
			dstName := fk.DstObjectID
			if dstObj, ok := re.objByID[fk.DstObjectID]; ok {
				dstName = qualifiedName(dstObj.SchemaName, dstObj.Name)
			}
			jFKs = append(jFKs, jsonForeignKey{
				ConstraintName: fk.ConstraintName,
				SrcColumn:      fk.SrcColumn,
				DstTable:       dstName,
				DstColumn:      fk.DstColumn,
			})
		}
		var jInFKs []jsonIncomingForeignKey
		for _, fk := range re.fksByDst[obj.ID] {
			srcName := fk.SrcObjectID
			if srcObj, ok := re.objByID[fk.SrcObjectID]; ok {
				srcName = qualifiedName(srcObj.SchemaName, srcObj.Name)
			}
			jInFKs = append(jInFKs, jsonIncomingForeignKey{
				ConstraintName: fk.ConstraintName,
				SrcTable:       srcName,
				SrcColumn:      fk.SrcColumn,
				DstColumn:      fk.DstColumn,
			})
		}
		payload.Objects = append(payload.Objects, jsonObject{
			TargetKey:           optKey(objectTargetKey(obj, db, srv)),
			Database:            db.Name,
			SchemaName:          obj.SchemaName,
			Name:                obj.Name,
			ObjectType:          obj.ObjectType,
			RowEstimate:         obj.RowEstimate,
			Description:         re.scrubText(obj.Description),
			Annotations:         toJSONAnnotations(re.anns.forObject(obj, db, srv), re.scrubText),
			Dependencies:        re.deps.toJSONDependencies(re.deps.forObject(obj, db, srv), re),
			Columns:             jCols,
			ForeignKeys:         jFKs,
			IncomingForeignKeys: jInFKs,
		})
	}

	if len(re.inferredRelations) > 0 {
		payload.InferredRelationships = make([]jsonInferredRelation, 0, len(re.inferredRelations))
		for _, r := range re.inferredRelations {
			payload.InferredRelationships = append(payload.InferredRelationships, jsonInferredRelation{
				SrcTable:   re.scrubText(r.SrcObjectName),
				SrcColumn:  re.scrubText(r.SrcColumn),
				DstTable:   re.scrubText(r.DstObjectName),
				DstColumn:  re.scrubText(r.DstColumn),
				Source:     r.Source,
				Confidence: r.Confidence,
				Evidence:   re.scrubText(r.Evidence),
			})
		}
	}
	if len(re.commonJoinPatterns) > 0 {
		payload.CommonJoinPatterns = make([]string, 0, len(re.commonJoinPatterns))
		for _, snip := range re.commonJoinPatterns {
			payload.CommonJoinPatterns = append(payload.CommonJoinPatterns, re.scrubText(snip))
		}
	}

	for _, rt := range re.routines {
		db := re.dbByID[rt.DatabaseID]
		srv := re.serverByID[db.ServerID]
		jRt := jsonRoutine{
			TargetKey:    optKey(routineTargetKey(rt, db, srv)),
			Database:     db.Name,
			SchemaName:   rt.SchemaName,
			Name:         rt.Name,
			RoutineType:  rt.RoutineType,
			Signature:    re.scrubText(rt.Signature),
			Description:  re.scrubText(rt.Description),
			Annotations:  toJSONAnnotations(re.anns.forRoutine(rt, db, srv), re.scrubText),
			Dependencies: re.deps.toJSONDependencies(re.deps.forRoutine(rt, db, srv), re),
		}
		if re.routineMode == RoutineModeSummary {
			sum := summarizeRoutine(srv.Engine, rt, re.scrubText)
			jRt.Summary = &sum
		} else {
			jRt.Definition = re.scrubText(rt.Definition)
		}
		payload.Routines = append(payload.Routines, jRt)
	}

	for _, lnk := range re.links {
		payload.Links = append(payload.Links, jsonLink{
			Name:       re.scrubText(lnk.Name),
			LinkType:   lnk.LinkType,
			Provider:   re.scrubText(lnk.Provider),
			TargetHost: re.scrubHost(lnk.TargetHost),
			TargetDB:   re.scrubText(lnk.TargetDB),
			TargetRaw:  re.scrubText(lnk.TargetRaw),
		})
	}

	for _, sq := range re.savedQueries {
		scrubbedTags := make([]string, len(sq.Tags))
		for i, tg := range sq.Tags {
			scrubbedTags[i] = re.scrubText(tg)
		}
		payload.SavedQueries = append(payload.SavedQueries, jsonSavedQuery{
			ID:          sq.ID,
			Title:       re.scrubText(sq.Title),
			Database:    sq.DatabaseName,
			GroupName:   re.scrubText(sq.GroupName),
			Tags:        scrubbedTags,
			Description: re.scrubText(sq.Description),
			SQLText:     re.scrubText(sq.SQLText),
		})
	}

	for _, p := range re.permissions {
		payload.Permissions = append(payload.Permissions, jsonPermission{
			Principal:      re.scrubLogin(p.PrincipalID),
			ScopeType:      p.ScopeType,
			ObjectName:     re.scrubText(p.ObjectName),
			PermissionName: p.PermissionName,
			State:          p.State,
		})
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal export json: %w", err)
	}
	return string(raw), nil
}
