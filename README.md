<p align="center">
  <img src="docs/assets/tejonmap-logo.png" alt="TejonMap" width="720" />
</p>

# TejonMap

**TejonMap** es una aplicación de escritorio nativa para **Windows 10/11** (construida con **Wails v2 + Go + Vue 3 + SQLite puro en Go**) diseñada para descubrir e inventariar de forma **estrictamente de solo lectura** entornos mixtos de **SQL Server** y **PostgreSQL**, visualizar su topología, dependencias cruzadas y permisos en diagramas interactivos, y exportar contexto seguro para asistencia con IA.

## ¿Por qué TejonMap?

Al igual que el tejón excava y construye extensas redes de túneles subterráneos con total precisión, TejonMap se sumerge en las profundidades de tus bases de datos para descubrir, conectar y trazar un mapa visual claro de toda tu arquitectura de información.

## Características principales

- **Descubrimiento de catálogo:** Plantillas `SELECT` fijas y validables mediante el guardián por dialecto (`ReadOnlyGuard`), sin métodos `Exec` y con parámetros read-only de sesión.
- **Consultas ad-hoc de solo lectura (opcionales):** Se validan mediante `ReadOnlyGuard` (filtro léxico de sentencias y funciones por dialecto, de mejor esfuerzo), requieren auditoría previa sin permisos de escritura (**VERDE** o **ROJO**; quedan bloqueadas en servidores sin auditar y en servidores **ÁMBAR** incluso con la excepción de catálogo activa) y corren dentro de una transacción `READ ONLY` (PostgreSQL) o una transacción con `ROLLBACK` forzado (SQL Server). La defensa real ante el motor proviene de operar con una cuenta dedicada de privilegios mínimos sin permisos de escritura y transacciones read-only/rollback; los resultados reales se muestran o exportan únicamente por acción explícita del usuario y nunca se guardan en SQLite, paquetes ni contexto de IA.
- **Auditoría Previa (*Pre-Flight Audit*) y compuerta ÁMBAR:** Verifica roles y permisos efectivos (incluido `CONTROL SERVER`, `ALTER ANY LOGIN/DATABASE`, `IMPERSONATE ANY LOGIN` y escritura a nivel de objeto en SQL Server) antes de escanear, bloquea cuentas **ÁMBAR** por defecto hasta completar la compuerta de responsabilidad explícita con vencimiento y revocación, y genera scripts SQL mínimos para crear la cuenta dedicada `tejonmap_ro` sin tocar la cuenta conectada.
- **Gobernanza empresarial y auditoría de seguridad (SHA-256):** Soporta políticas a nivel de máquina (`EnterprisePolicy`, configurables vía JSON corporativo o Registro de Windows; ver [`docs/enterprise-policy.example.json`](./docs/enterprise-policy.example.json) y [`docs/enterprise-policy.example.reg`](./docs/enterprise-policy.example.reg)) para desactivar consultas ad-hoc (`disable_adhoc_queries`), desactivar IA remota (`disable_remote_ai`), forzar enmascaramiento de hosts (`enforce_host_redaction`) y desactivar comprobaciones de actualización (`disable_update_checks`), junto con aceptación versionada del EULA de Pergamio y un log local de auditoría encadenado con **SHA-256** verificable para trazabilidad de eventos sensibles.
- **Protección de carga y sesión:** Límites estrictos de concurrencia (`MaxOpenConns=2`), `READ UNCOMMITTED` + `DEADLOCK_PRIORITY LOW` (SQL Server) / `READ ONLY` (PostgreSQL), `LOCK_TIMEOUT` / `statement_timeout`, TLS seguro por defecto (`tls_mode=true` y verificación de certificado; opción explícita `legacy_tls10`), cancelación inmediata y compatibilidad desde **SQL Server 2008 R2+** y **PostgreSQL 9.5+**.
- **Caché local offline cifrada en reposo:** Persistencia en `%APPDATA%\TejonMap\tejonmap.db` (SQLite puro Go con `modernc.org/sqlite` en modo WAL) con cifrado **AES-256-GCM**, sello mediante **Windows DPAPI**, **Windows Credential Manager** y bloqueo opcional con frase maestra **Argon2id** (que elimina el respaldo automático en Windows al activarse).
- **Multi-idioma extensible (i18n):** Interfaz de escritorio y mensajes de escaneo disponibles en **Español (`es`)** e **Inglés (`en`)**, con arquitectura basada en registro de diccionarios para sumar nuevos idiomas fácilmente.
- **Cero telemetría y actualizaciones verificadas (Windows 10/11):** Sin envío de telemetría ni datos de negocio. Incluye instalador personalizado para Windows 10/11 (64 bits, por usuario y sin permisos de administrador) con modos diferenciados de instalación/actualización y limpieza automática de temporales. La comprobación opcional de nuevas versiones contra GitHub Releases puede desactivarse desde la aplicación o bloquearse mediante `disable_update_checks`, y toda descarga verifica obligatoriamente el hash **SHA-256** contra `SHA256SUMS.txt` antes de ejecutarse (el proveedor IA opcional exige HTTPS para hosts remotos, admite `http://` solo en loopback para Ollama/LM Studio, deshabilita redirecciones HTTP y vincula cada API key a la URL normalizada del proveedor).
- **Mapa interactivo, Explorador y Constructor de Contexto IA:** Visualización en 3 niveles con `@vue-flow/core`, análisis de reglas condicionales en SPs/triggers, anotaciones por servidor/base protegidas frente a sobrescritura por borradores IA, paquetes binarios cifrados `.tejonmap` (Argon2id + AES-256-GCM + gzip con cabecera AAD y frase obligatoria >= 8 caracteres), fusión inteligente con emparejamiento de servidores y espacios de trabajo aislados en `%APPDATA%\TejonMap\workspaces\*.db`.

## Bitácora (Knowledge Hub), colaboración y preguntas a la IA

La vista **Bitácora** funciona como un **Knowledge Hub offline** con tres modos integrados bajo una barra global de búsqueda y filtros:

- **Resumen por BD:** Ficha consolidada de lectura corrida por base de datos con barras de cobertura, nota y marcador de BD, tablas documentadas con columnas anotadas en línea, procedimientos/rutinas, dependencias salientes y entrantes, consultas RO asociadas y salto directo `"Ver N sin documentar"`.
- **Búsqueda / Índice offline (SQLite FTS5/BM25 en `:memory:`):** Índice en memoria con normalización sin tildes (`unicode61 remove_diacritics 2`) sobre descripciones humanas, borradores IA, dependencias, marcadores, descripciones nativas del motor, metadatos de columnas y definiciones SQL, con facetas multi-criterio, respaldo automático `AND`→`OR` (`relaxed_match`), resaltado seguro sin `v-html` y limpieza inmediata de RAM al bloquear la bóveda (`LockVault`), cambiar/eliminar workspace o cerrar la aplicación.
- **Árbol del catálogo unificado:** Conserva la navegación y edición jerárquica de cuatro niveles (`Servidor -> Base -> Tabla/Vista/SP -> Columna`) y cinco tipos de entidad (`server`, `database`, `object`, `column` y `routine` en `annotations`, protegiendo las notas humanas frente a `ai_draft`), compartiendo la barra de filtros superior.
- **Inspector lateral fijo:** Incluye pestañas `[Ficha y Edición]` y `[Preguntar a la IA]` preservando estado, sección `"Usado por (dependencias entrantes)"`, atajos `/` y `Ctrl+K`, preservación de borradores sin guardar y ficha de solo lectura para `saved_query` con salto `"Abrir en Consultas RO"` (habilitado para inspección de solo lectura incluso bajo `disable_adhoc_queries: true`, manteniendo bloqueadas las consultas ad-hoc nuevas y exportaciones).

Todo el conocimiento (`annotations`, `catalog_bookmarks`, `saved_queries` y `catalog_dependencies`) se almacena cifrado en SQLite y se comparte en paquetes binarios cifrados `.tejonmap`: al importar, el usuario puede **fusionar en el espacio actual** (emparejando servidores repetidos y combinando notas humanas por autor/fecha sin pisarlas) o **abrirlo como un espacio/bitácora aparte** aislado con su propia base SQLite y claves separadas en el llavero del sistema.

El panel opcional **Preguntar a la IA** (`Service.AskAIAboutCatalog`) solo se ejecuta cuando el usuario lo solicita explícitamente: arma contexto con la selección actual o el buscador local, permite activar o desactivar el enmascaramiento de nombres de servidor/host (`redact_hosts`, o forzarlo mediante `enforce_host_redaction`) antes de enviarlo al proveedor configurado por HTTPS (o loopback HTTP local), muestra la respuesta siempre como texto plano sin ejecutar código ni HTML y ofrece abrir bloques `SELECT` sugeridos en el corredor ad-hoc de solo lectura (nunca los ejecuta de forma automática ni los guarda en SQLite).

## Compilación y versionado Git (Windows)

### Requisitos

- **Go** `1.27+` (`CGO_ENABLED=0`)
- **Node.js** `20+` y `npm`
- **Wails CLI** `v2` (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`) y WebView2 Runtime en Windows 10/11

### Compilación con versión automática desde Git

El script `scripts/build.ps1` toma la versión base de [`VERSION`](./VERSION) junto con el estado de Git (`git rev-parse --short HEAD`, `git status --porcelain --untracked-files=no` y `git tag --points-at HEAD`): en una etiqueta limpia `vX.Y.Z` usa `X.Y.Z` sin sufijo, y en commits no etiquetados formatea `<VERSION>-<sha>` (o `<VERSION>-<sha>-dirty`), inyectándolo en `tejonmap/internal/buildinfo` mediante `-trimpath -ldflags` y sincronizando temporalmente `wails.json` sin dejar cambios pendientes (la generación de bindings `-tags bindings` omite `%APPDATA%`, bóveda y SQLite):

```powershell
# Compilar frontend + ejecutable Windows (+ instalador NSIS con -Installer si tienes makensis)
npm.cmd --prefix frontend install
npm.cmd --prefix frontend run build
./scripts/build.ps1
./scripts/build.ps1 -SkipFrontend -Installer

# Solo previsualizar la versión calculada sin compilar
./scripts/build.ps1 -DryRun
```

Para publicar un release automático en GitHub (`.github/workflows/release.yml`, usando las notas curadas de `CHANGELOG.md`):

```powershell
git tag v2.4.0
git push --tags
```

### Comandos habituales de prueba

```powershell
# Validar backend Go (omitiendo herramientas JS en frontend/node_modules)
$env:CGO_ENABLED="0"; go vet -buildvcs=false . ./internal/...
$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 . ./internal/...

# Validar frontend, paridad de bindings Wails y sitio web estático
npm.cmd --prefix frontend run lint
npm.cmd --prefix frontend test
node frontend/scripts/check-wails-bindings.mjs --from-go
node scripts/validate-site.mjs
```

### Sitio web y GitHub Pages

El directorio `site/` contiene el sitio web estático multi-idioma de TejonMap. Para publicarlo automáticamente en GitHub:

1. En el repositorio de GitHub ve a **Settings -> Pages -> Build and deployment -> Source** y selecciona **GitHub Actions**.
2. Cada push a `main` que modifique `site/` ejecutará [`.github/workflows/pages.yml`](.github/workflows/pages.yml), validará los diccionarios i18n, inyectará la última etiqueta Git en `site/version.json` y desplegará el sitio.

### Cómo agregar un nuevo idioma

- **Aplicación de escritorio:**
  1. Crea `frontend/src/i18n/locales/<codigo>.ts` tomando `es.ts` como referencia y regístralo en `frontend/src/i18n/registry.ts` (mediante `registerLocale` / diccionario interno).
  2. Añade las claves de estado de escaneo en `internal/app/messages.go` bajo `backendMessages["<codigo>"]` (cualquier clave faltante hace respaldo automático a `"es"`).
- **Sitio web (`site/`):**
  1. Crea `site/i18n/<codigo>.json` copiando las claves de `site/i18n/es.json`.
  2. Agrega una entrada `{ "code": "<codigo>", "nativeName": "...", "file": "i18n/<codigo>.json" }` en `site/i18n/locales.json`.
  3. Verifica paridad de claves con `node scripts/validate-site.mjs`.

### Pruebas de integración en vivo con Docker (secuenciales)

Las pruebas reales contra motores en contenedor son opcionales (se omiten automáticamente si no se definen sus variables de entorno), usan puertos dedicados (`15433` y `11433`) para **no colisionar** con el playground de `docker/playground/` (`15432` y `14333`) y están pensadas para ejecutarse **de a un contenedor por vez**:

```powershell
# Fase A: PostgreSQL mínimo (256 MB RAM) + seed de pruebas
docker run -d --name tejonmap-test-pg --memory=256m --cpus=0.5 -e POSTGRES_PASSWORD=TejonTestPg123! -p 127.0.0.1:15433:5432 postgres:16.8-alpine postgres -c shared_buffers=32MB -c max_connections=20
Get-Content docker/playground/integration-seed/seed-postgres-integration.sql -Raw | docker exec -i tejonmap-test-pg psql -U postgres -d postgres -v ON_ERROR_STOP=1
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_PG_PORT="15433"; go test -buildvcs=false -count=1 -v ./internal/scanner/postgres -run TestLivePostgresDocker
docker rm -f tejonmap-test-pg

# Fase B: SQL Server 2022 Express mínimo (ejecutar solo después de eliminar PostgreSQL) + seed de pruebas
docker run -d --name tejonmap-test-mssql --memory=2g --cpus=1 -e ACCEPT_EULA=Y -e MSSQL_PID=Express -e MSSQL_MEMORY_LIMIT_MB=1024 -e MSSQL_SA_PASSWORD=TejonTestSql123! -p 127.0.0.1:11433:1433 mcr.microsoft.com/mssql/server:2022-CU18-ubuntu-22.04
docker cp docker/playground/integration-seed/seed-mssql-integration.sql tejonmap-test-mssql:/tmp/seed-mssql-integration.sql
docker exec tejonmap-test-mssql /opt/mssql-tools18/bin/sqlcmd -C -S localhost -U sa -P TejonTestSql123! -b -i /tmp/seed-mssql-integration.sql
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_MSSQL_PORT="11433"; go test -buildvcs=false -count=1 -v ./internal/scanner/mssql -run TestLiveMSSQLDocker
docker rm -f tejonmap-test-mssql
```

## Licencia

Copyright © 2026 **Pergamio**. Todos los derechos reservados.

Este software es propietario y confidencial. Su uso, copia, modificación o distribución requiere una licencia comercial escrita emitida por **Pergamio**. Consulta el archivo [LICENSE](LICENSE) para ver los términos completos.

## Exención de Responsabilidad y Uso Bajo Propio Riesgo (*AS-IS*)

**TEJONMAP SE ENTREGA "TAL CUAL" (*AS-IS*), SIN GARANTÍAS DE NINGÚN TIPO, EXPRESAS O IMPLÍCITAS.**

El usuario es el único responsable de:

1. Contar con autorización explícita y cumplir las políticas internas de seguridad, cambio y acceso antes de conectar TejonMap a cualquier servidor o base de datos.
2. Operar preferentemente con credenciales dedicadas de **solo lectura** validadas mediante la Auditoría Previa.
3. Revisar cualquier salida exportada (incluidos resúmenes de contexto para IA o paquetes `.tejonmap`) conforme a las políticas de confidencialidad de su organización.

En ningún caso los autores o colaboradores serán responsables por daños directos, indirectos, incidentales, especiales o consecuentes derivados del uso o imposibilidad de uso de este software.
