<p align="center">
  <img src="docs/assets/tejonmap-logo.png" alt="TejonMap" width="460" />
</p>

# TejonMap

**TejonMap** es una aplicación de escritorio nativa para **Windows 10/11** (construida con **Wails v2 + Go + Vue 3 + SQLite puro en Go**) diseñada para descubrir e inventariar de forma **estrictamente de solo lectura** entornos mixtos de **SQL Server** y **PostgreSQL**, visualizar su topología, dependencias cruzadas y permisos en diagramas interactivos, y exportar contexto seguro para asistencia con IA.

## ¿Por qué TejonMap?

Al igual que el tejón excava y construye extensas redes de túneles subterráneos con total precisión, TejonMap se sumerge en las profundidades de tus bases de datos para descubrir, conectar y trazar un mapa visual claro de toda tu arquitectura de información.

## Características principales (v1)

- **Descubrimiento estrictamente en solo lectura:** Sin superficie para ejecutar SQL arbitrario; únicamente plantillas `SELECT` fijas validables mediante el cortafuegos por dialecto (`ReadOnlyGuard`), sin métodos `Exec` y con parámetros read-only de sesión.
- **Auditoría Previa (*Pre-Flight Audit*):** Verifica roles y permisos efectivos (incluido `CONTROL SERVER` y escritura a nivel de esquema en SQL Server) antes de escanear y genera scripts SQL mínimos para crear la cuenta dedicada `tejonmap_ro` sin tocar la cuenta conectada.
- **Protección de carga y sesión:** Límites estrictos de concurrencia (`MaxOpenConns=2`), `READ UNCOMMITTED` / `READ ONLY`, `LOCK_TIMEOUT` / `statement_timeout`, TLS seguro por defecto (con opción explícita `legacy_tls10`), cancelación inmediata y compatibilidad desde **SQL Server 2008 R2+** y **PostgreSQL 9.5+**.
- **Caché local offline cifrada en reposo:** Persistencia en `%APPDATA%\TejonMap\tejonmap.db` (SQLite puro Go con `modernc.org/sqlite` en modo WAL) con cifrado **AES-256-GCM**, sello mediante **Windows DPAPI**, **Windows Credential Manager** y bloqueo opcional con frase maestra **Argon2id** (que elimina el respaldo automático en Windows al activarse).
- **Cero telemetría:** Sin salidas automáticas a internet ni envío de datos de negocio (el proveedor IA opcional exige HTTPS para hosts remotos y admite `http://` solo en loopback para Ollama).
- **Mapa interactivo, Explorador y Constructor de Contexto IA:** Visualización en 3 niveles con `@vue-flow/core`, análisis de reglas condicionales en SPs/triggers, anotaciones por servidor/base protegidas frente a sobrescritura por borradores IA, paquetes versionados `.tejonbundle.json` atómicos y exportación sanitizada.

## Compilación y desarrollo local (Windows)

### Requisitos

- **Go** `1.25+` (`CGO_ENABLED=0`)
- **Node.js** `20+` y `npm`
- **Wails CLI** `v2` (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`) y WebView2 Runtime en Windows 10/11

### Comandos habituales

```powershell
# Compilar frontend (requerido antes de go build / wails build por el embed de frontend/dist)
npm.cmd --prefix frontend install
npm.cmd --prefix frontend run build

# Ejecutar pruebas unitarias del backend Go
$env:CGO_ENABLED="0"; go vet -buildvcs=false ./...
$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./...

# Ejecutar ESLint y pruebas Vitest del frontend
npm.cmd --prefix frontend run lint
npm.cmd --prefix frontend test

# Compilar el ejecutable nativo Windows (build/bin/TejonMap.exe)
wails build

# Modo desarrollo con recarga en vivo
wails dev
```

### Pruebas de integración en vivo con Docker (secuenciales)

Las pruebas reales contra motores en contenedor son opcionales (se omiten automáticamente si no se definen sus variables de entorno) y están pensadas para ejecutarse **de a un contenedor por vez**:

```powershell
# Fase A: PostgreSQL mínimo (256 MB RAM)
docker run -d --name tejonmap-test-pg --memory=256m --cpus=0.5 -e POSTGRES_PASSWORD=TejonTestPg123! -p 127.0.0.1:15432:5432 postgres:16-alpine postgres -c shared_buffers=32MB -c max_connections=20
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_PG_PORT="15432"; go test -buildvcs=false -count=1 -v ./internal/scanner/postgres -run TestLivePostgresDocker
docker rm -f tejonmap-test-pg

# Fase B: SQL Server Express mínimo (ejecutar solo después de eliminar PostgreSQL)
docker run -d --name tejonmap-test-mssql --memory=2g --cpus=1 -e ACCEPT_EULA=Y -e MSSQL_PID=Express -e MSSQL_MEMORY_LIMIT_MB=1024 -e MSSQL_SA_PASSWORD=TejonTestSql123! -p 127.0.0.1:11433:1433 mcr.microsoft.com/mssql/server:2022-latest
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_MSSQL_PORT="11433"; go test -buildvcs=false -count=1 -v ./internal/scanner/mssql -run TestLiveMSSQLDocker
docker rm -f tejonmap-test-mssql
```

## Licencia

Este proyecto se distribuye bajo la licencia **FSL-1.1-MIT** (*Functional Source License, Version 1.1, MIT Future License*). Consulta el archivo [LICENSE](LICENSE) para ver los términos completos.

## Exención de Responsabilidad y Uso Bajo Propio Riesgo (*AS-IS*)

**TEJONMAP SE ENTREGA "TAL CUAL" (*AS-IS*), SIN GARANTÍAS DE NINGÚN TIPO, EXPRESAS O IMPLÍCITAS.**

El usuario es el único responsable de:

1. Contar con autorización explícita y cumplir las políticas internas de seguridad, cambio y acceso antes de conectar TejonMap a cualquier servidor o base de datos.
2. Operar preferentemente con credenciales dedicadas de **solo lectura** validadas mediante la Auditoría Previa.
3. Revisar cualquier salida exportada (incluidos resúmenes de contexto para IA o paquetes `.tejonbundle.json`) conforme a las políticas de confidencialidad de su organización.

En ningún caso los autores o colaboradores serán responsables por daños directos, indirectos, incidentales, especiales o consecuentes derivados del uso o imposibilidad de uso de este software.
