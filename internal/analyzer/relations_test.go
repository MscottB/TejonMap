package analyzer

import (
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestExtractAllTableJoinPairs(t *testing.T) {
	sqlText := `
	-- comment JOIN dbo.Ignored i ON i.id = m.id
	SELECT m.id_marca, p.nombre, c.descripcion
	FROM [dbo].[Marcas] AS m
	INNER JOIN [dbo].[Personas] p ON m.id_persona = p.id_persona
	LEFT JOIN dbo.Casinos c ON c.cod_casino = m.cod_casino AND c.activo = 1
	WHERE m.fecha >= '2026-01-01';
	`
	pairs := ExtractAllTableJoinPairs(sqlText)
	if len(pairs) != 2 {
		t.Fatalf("expected 2 join pairs, got %d: %+v", len(pairs), pairs)
	}
	if !strings.EqualFold(pairs[0].LeftTable, "Marcas") || !strings.EqualFold(pairs[0].RightTable, "Personas") {
		t.Fatalf("unexpected first join pair: %+v", pairs[0])
	}
	if !strings.Contains(pairs[0].Snippet, "JOIN") || !strings.Contains(pairs[0].Snippet, "id_persona") {
		t.Fatalf("unexpected join snippet: %q", pairs[0].Snippet)
	}

	legacySQL := `SELECT * FROM dbo.Pedidos p, dbo.Clientes c WHERE p.cliente_id = c.cliente_id AND p.activo = 1`
	legacyPairs := ExtractAllTableJoinPairs(legacySQL)
	if len(legacyPairs) != 1 {
		t.Fatalf("expected 1 legacy comma-join pair, got %d: %+v", len(legacyPairs), legacyPairs)
	}
	if !strings.EqualFold(legacyPairs[0].LeftColumn, "cliente_id") || !strings.EqualFold(legacyPairs[0].RightColumn, "cliente_id") {
		t.Fatalf("unexpected legacy pair: %+v", legacyPairs[0])
	}
}

func TestInferDatabaseRelationsPriorityDismissalAndZeroFK(t *testing.T) {
	db := storage.DatabaseRecord{ID: "db-1", ServerID: "srv-1", Name: "PACS"}
	objs := []storage.DBObjectRecord{
		{ID: "o-marcas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Marcas", ObjectType: "table"},
		{ID: "o-personas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Personas", ObjectType: "table"},
		{ID: "o-casinos", DatabaseID: "db-1", SchemaName: "dbo", Name: "Casinos", ObjectType: "table"},
		{ID: "o-apps", DatabaseID: "db-1", SchemaName: "dbo", Name: "Aplicaciones", ObjectType: "table"},
		{ID: "o-turnos", DatabaseID: "db-1", SchemaName: "dbo", Name: "Turnos", ObjectType: "table"},
		{ID: "o-estados", DatabaseID: "db-1", SchemaName: "dbo", Name: "Estados", ObjectType: "table"},
	}
	cols := []storage.ColumnRecord{
		{ID: "c1", ObjectID: "o-marcas", Name: "id_marca", DataType: "int", IsPK: true},
		{ID: "c2", ObjectID: "o-marcas", Name: "id_persona", DataType: "int"},
		{ID: "c3", ObjectID: "o-marcas", Name: "cod_casino", DataType: "varchar(10)"},
		{ID: "c4", ObjectID: "o-marcas", Name: "id_aplicacion", DataType: "int"},
		{ID: "c5", ObjectID: "o-marcas", Name: "id_turno", DataType: "int"},
		{ID: "c6", ObjectID: "o-marcas", Name: "estado", DataType: "int"},
		{ID: "c7", ObjectID: "o-personas", Name: "id_persona", DataType: "int", IsPK: true},
		{ID: "c8", ObjectID: "o-casinos", Name: "cod_casino", DataType: "varchar(10)", IsPK: true},
		{ID: "c9", ObjectID: "o-apps", Name: "id", DataType: "int", IsPK: true},
		{ID: "c10", ObjectID: "o-turnos", Name: "id_turno", DataType: "int", IsPK: true},
		{ID: "c11", ObjectID: "o-estados", Name: "estado", DataType: "int", IsPK: true},
	}
	routines := []storage.RoutineRecord{
		{
			ID: "rt-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Genera_Marcas", RoutineType: "procedure",
			Definition: "CREATE PROC dbo.sp_Genera_Marcas AS SELECT * FROM dbo.Marcas m JOIN dbo.Personas p ON p.id_persona = m.id_persona",
		},
	}
	queries := []storage.SavedQueryRecord{
		{
			ID: "sq-1", DatabaseID: "db-1", Title: "Marcas por Casino",
			SQLText: "SELECT * FROM dbo.Marcas m LEFT JOIN dbo.Casinos c ON m.cod_casino = c.cod_casino",
		},
	}
	deps := []storage.CatalogDependencyRecord{
		{
			ID:         "dep-1",
			SourceKind: "column",
			SourceKey:  "srv-1/PACS/dbo.Marcas.id_aplicacion",
			TargetKind: "column",
			TargetKey:  "srv-1/PACS/dbo.Aplicaciones.id",
			Notes:      "Confirmada por negocio",
			Source:     "virtual_fk",
		},
	}

	rels := InferDatabaseRelations(InferRelationsInput{
		ServerID:     "srv-1",
		Database:     db,
		Objects:      objs,
		Columns:      cols,
		Routines:     routines,
		SavedQueries: queries,
		Dependencies: deps,
	})

	byTarget := make(map[string]InferredRelation)
	for _, r := range rels {
		byTarget[r.DstObjectID] = r
	}

	// Virtual beats name_match for Aplicaciones
	if r, ok := byTarget["o-apps"]; !ok || r.Source != "virtual" || r.DependencyID != "dep-1" {
		t.Fatalf("expected virtual relation to o-apps, got %+v", r)
	}
	// routine_join beats pk_match for Personas, oriented child(Marcas) -> parent(Personas PK)
	if r, ok := byTarget["o-personas"]; !ok || r.Source != "routine_join" || r.SrcObjectID != "o-marcas" {
		t.Fatalf("expected routine_join Marcas->Personas, got %+v", r)
	}
	// query_join for Casinos
	if r, ok := byTarget["o-casinos"]; !ok || r.Source != "query_join" {
		t.Fatalf("expected query_join Marcas->Casinos, got %+v", r)
	}
	// pk_match for Turnos (id_turno -> id_turno PK), while generic "estado" is ignored
	if r, ok := byTarget["o-turnos"]; !ok || r.Source != "pk_match" || r.SrcColumn != "id_turno" {
		t.Fatalf("expected pk_match on id_turno to o-turnos, got %+v", r)
	}

	// Dismissal hides inferred pk_match but NEVER hides confirmed virtual relation
	turnosKey := byTarget["o-turnos"].Key
	appsKey := byTarget["o-apps"].Key
	relsAfterDismiss := InferDatabaseRelations(InferRelationsInput{
		ServerID:      "srv-1",
		Database:      db,
		Objects:       objs,
		Columns:       cols,
		Routines:      routines,
		SavedQueries:  queries,
		Dependencies:  deps,
		DismissedKeys: map[string]bool{turnosKey: true, appsKey: true},
	})
	for _, r := range relsAfterDismiss {
		if r.DstObjectID == "o-turnos" {
			t.Fatalf("dismissed pk_match should be excluded: %+v", r)
		}
	}
	foundApps := false
	for _, r := range relsAfterDismiss {
		if r.DstObjectID == "o-apps" && r.Source == "virtual" {
			foundApps = true
		}
	}
	if !foundApps {
		t.Fatalf("confirmed virtual relation must not be hidden by DismissedKeys")
	}
}

func TestExtractSQLCodeIdentifiers(t *testing.T) {
	raw := `
	-- SELECT * FROM dbo.IgnoredTable
	SELECT m.id_persona, p.rut FROM dbo.Marcas m
	INNER JOIN dbo.Personas p ON m.id_persona = p.id_persona
	WHERE p.estado = 'ACTIVO';
	EXEC dbo.sp_Genera_Marcas @fecha = '2026-12-01';
	`
	ids := ExtractSQLCodeIdentifiers(raw)
	joined := strings.ToLower(strings.Join(ids, " "))
	for _, want := range []string{"dbo.marcas", "marcas", "dbo.personas", "id_persona", "sp_genera_marcas"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected identifier %q in %v", want, ids)
		}
	}
	for _, forbidden := range []string{"ignoredtable", "activo", "select", "inner", "where"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("unexpected noise/comment token %q in %v", forbidden, ids)
		}
	}
}

func TestExtractAllTableJoinPairsNeutralizesLiteralsF10(t *testing.T) {
	sqlText := `
	SELECT e.emp_id, s.amount
	FROM dbo.Employees e
	INNER JOIN dbo.Salaries s ON e.emp_id = s.emp_id
		AND e.login = 'ceo-ana-garcia'
		AND s.note = N'salary 250000'
		AND s.tag = $$internal-tag$$
		AND s.amount >= 250000
		AND s.rate = 12.5
		AND s.flags = 0x1A2B
		AND s.dept = "exec-board"
	INNER JOIN "public"."Departments" d ON "d"."dept_id" = "e"."dept_id" AND d.code1 = e.code1
	`
	pairs := ExtractAllTableJoinPairs(sqlText)
	if len(pairs) < 2 {
		t.Fatalf("expected at least 2 join pairs, got %d: %+v", len(pairs), pairs)
	}
	for _, p := range pairs {
		for _, leaked := range []string{"ceo-ana-garcia", "salary 250000", "250000", "internal-tag", "12.5", "0x1A2B", "exec-board"} {
			if strings.Contains(p.Snippet, leaked) {
				t.Fatalf("F10 literal %q leaked in JoinSnippet: %q", leaked, p.Snippet)
			}
		}
	}
	var salSnip, deptSnip string
	for _, p := range pairs {
		if strings.EqualFold(p.RightTable, "Salaries") || strings.EqualFold(p.LeftTable, "Salaries") {
			salSnip = p.Snippet
		}
		if strings.EqualFold(p.RightTable, "Departments") || strings.EqualFold(p.LeftTable, "Departments") {
			deptSnip = p.Snippet
		}
	}
	if !strings.Contains(salSnip, "= ?") {
		t.Fatalf("expected neutralized '?' placeholder in Salaries join snippet, got %q", salSnip)
	}
	if !strings.Contains(deptSnip, `"d"."dept_id"`) || !strings.Contains(deptSnip, `d.code1 = e.code1`) {
		t.Fatalf("expected quoted identifiers and identifier digits preserved in Departments snippet, got %q", deptSnip)
	}
}
