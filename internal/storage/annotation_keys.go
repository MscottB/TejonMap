package storage

import "strings"

// QualifiedObjectName returns "schema.object" when schema is non-empty, or "object".
func QualifiedObjectName(schema, name string) string {
	s := strings.TrimSpace(schema)
	n := strings.TrimSpace(name)
	if s == "" {
		return n
	}
	if n == "" {
		return s
	}
	return s + "." + n
}

func joinNonEmptySlash(parts ...string) string {
	trimmed := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v == "" {
			return ""
		}
		trimmed = append(trimmed, v)
	}
	return strings.Join(trimmed, "/")
}

// AnnotationKeyServer returns the canonical annotation key for a server node.
func AnnotationKeyServer(serverID string) string {
	return strings.TrimSpace(serverID)
}

// AnnotationKeyDatabase returns the canonical annotation key for a database node: server_id/db_name.
func AnnotationKeyDatabase(serverID, dbName string) string {
	return joinNonEmptySlash(serverID, dbName)
}

// AnnotationKeyObject returns the canonical annotation key for an object node: server_id/db_name/schema.obj.
func AnnotationKeyObject(serverID, dbName, schema, objName string) string {
	qObj := QualifiedObjectName(schema, objName)
	return joinNonEmptySlash(serverID, dbName, qObj)
}

// AnnotationKeyColumn returns the canonical annotation key for a column node: server_id/db_name/schema.obj.col.
func AnnotationKeyColumn(serverID, dbName, schema, objName, colName string) string {
	c := strings.TrimSpace(colName)
	objKey := AnnotationKeyObject(serverID, dbName, schema, objName)
	if objKey == "" || c == "" {
		return ""
	}
	return objKey + "." + c
}

// AnnotationKeyRoutine returns the canonical annotation key for a routine node: server_id/db_name/schema.routine.
func AnnotationKeyRoutine(serverID, dbName, schema, routineName string) string {
	qRt := QualifiedObjectName(schema, routineName)
	return joinNonEmptySlash(serverID, dbName, qRt)
}

// AnnotationKeyPrincipal returns the canonical annotation key for a server or database principal:
// server_id/_server/principal_name (when dbName is empty) or server_id/db_name/principal_name.
func AnnotationKeyPrincipal(serverID, dbName, principalName string) string {
	srv := strings.TrimSpace(serverID)
	prin := strings.TrimSpace(principalName)
	if srv == "" || prin == "" {
		return ""
	}
	scope := strings.TrimSpace(dbName)
	if scope == "" {
		scope = "_server"
	}
	return srv + "/" + scope + "/" + prin
}

// ParsedAnnotationKey holds the structured components extracted from a canonical annotation or dependency key.
type ParsedAnnotationKey struct {
	ServerID        string
	DatabaseName    string
	SchemaName      string
	ObjectOrRoutine string
	ColumnName      string
}

// ParseAnnotationKey decomposes a canonical annotation/dependency key for the given target kind.
func ParseAnnotationKey(kind, key string) (ParsedAnnotationKey, bool) {
	k := strings.ToLower(strings.TrimSpace(kind))
	raw := strings.TrimSpace(key)
	if raw == "" {
		return ParsedAnnotationKey{}, false
	}

	switch k {
	case "server":
		if strings.Contains(raw, "/") {
			return ParsedAnnotationKey{}, false
		}
		return ParsedAnnotationKey{ServerID: raw}, true
	case "database":
		parts := strings.Split(raw, "/")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return ParsedAnnotationKey{}, false
		}
		return ParsedAnnotationKey{
			ServerID:     strings.TrimSpace(parts[0]),
			DatabaseName: strings.TrimSpace(parts[1]),
		}, true
	case "object", "routine", "column":
		parts := strings.Split(raw, "/")
		if len(parts) < 3 {
			return ParsedAnnotationKey{}, false
		}
		srvID := strings.TrimSpace(parts[0])
		dbName := strings.TrimSpace(parts[1])
		if srvID == "" || dbName == "" {
			return ParsedAnnotationKey{}, false
		}
		rest := strings.TrimSpace(strings.Join(parts[2:], "."))
		segs := splitNonEmptyDots(rest)
		if k == "column" {
			if len(segs) < 2 {
				return ParsedAnnotationKey{}, false
			}
			col := segs[len(segs)-1]
			objSegs := segs[:len(segs)-1]
			schema, obj := splitSchemaObject(objSegs)
			if obj == "" {
				return ParsedAnnotationKey{}, false
			}
			return ParsedAnnotationKey{
				ServerID:        srvID,
				DatabaseName:    dbName,
				SchemaName:      schema,
				ObjectOrRoutine: obj,
				ColumnName:      col,
			}, true
		}
		schema, obj := splitSchemaObject(segs)
		if obj == "" {
			return ParsedAnnotationKey{}, false
		}
		return ParsedAnnotationKey{
			ServerID:        srvID,
			DatabaseName:    dbName,
			SchemaName:      schema,
			ObjectOrRoutine: obj,
		}, true
	case "principal":
		parts := strings.SplitN(raw, "/", 3)
		if len(parts) != 3 {
			return ParsedAnnotationKey{}, false
		}
		srvID := strings.TrimSpace(parts[0])
		scope := strings.TrimSpace(parts[1])
		prin := strings.TrimSpace(parts[2])
		if srvID == "" || scope == "" || prin == "" {
			return ParsedAnnotationKey{}, false
		}
		dbName := scope
		if scope == "_server" {
			dbName = ""
		}
		return ParsedAnnotationKey{
			ServerID:        srvID,
			DatabaseName:    dbName,
			ObjectOrRoutine: prin,
		}, true
	default:
		return ParsedAnnotationKey{}, false
	}
}

func splitNonEmptyDots(s string) []string {
	raw := strings.Split(s, ".")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func splitSchemaObject(segs []string) (schema, obj string) {
	switch len(segs) {
	case 0:
		return "", ""
	case 1:
		return "", segs[0]
	default:
		return segs[len(segs)-2], segs[len(segs)-1]
	}
}
