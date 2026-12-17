package analyzer

import (
	"testing"

	"tejonmap/internal/storage"
)

func TestExtractJoinLookupPartners(t *testing.T) {
	sql := `
	-- JOIN dbo.IgnoredComment ic ON ic.Id = r.IdAplicacion
	SELECT r.Id, a.Nombre, t.Descripcion
	FROM dbo.Registros r
	INNER JOIN [dbo].[Aplicaciones] a ON a.Id = r.IdAplicacion
	LEFT JOIN dbo.TiposEstado AS t ON r.IdAplicacion = t.AppCodigo
	WHERE r.Activo = 1
	`
	matches := ExtractJoinLookupPartners(sql, "IdAplicacion")
	if len(matches) != 2 {
		t.Fatalf("expected 2 join lookup matches, got %+v", matches)
	}
	if matches[0].SchemaName != "dbo" || matches[0].TableName != "Aplicaciones" || matches[0].JoinedColumn != "Id" {
		t.Fatalf("unexpected first match: %+v", matches[0])
	}
	if matches[1].TableName != "TiposEstado" || matches[1].JoinedColumn != "AppCodigo" {
		t.Fatalf("unexpected second match: %+v", matches[1])
	}
}

func TestFindRoutinesReferencingColumn(t *testing.T) {
	routines := []storage.RoutineRecord{
		{ID: "rt-direct", SchemaName: "dbo", Name: "sp_Direct", RoutineType: "procedure", Definition: "SELECT IdAplicacion FROM dbo.Registros"},
		{ID: "rt-colonly", SchemaName: "dbo", Name: "sp_ByCol", RoutineType: "procedure", Definition: "SELECT CASE WHEN IdAplicacion = 1 THEN 'ERP' END FROM dbo.Vista"},
		{ID: "rt-partial", SchemaName: "dbo", Name: "sp_Partial", RoutineType: "procedure", Definition: "SELECT SubIdAplicacion FROM dbo.Otra"},
	}
	hits := FindRoutinesReferencingColumn("IdAplicacion", routines, map[string]bool{"rt-direct": true})
	if len(hits) != 1 || hits[0].RoutineID != "rt-colonly" || !hits[0].HasConditionalLogic {
		t.Fatalf("expected only rt-colonly with conditional logic, got %+v", hits)
	}
}
