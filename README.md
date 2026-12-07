<p align="center">
  <img src="docs/assets/tejonmap-logo.png" alt="TejonMap" width="680" />
</p>

<h1 align="center">TejonMap</h1>

<p align="center">
  <strong>Descubrimiento, mapeo topológico y documentación de solo lectura para SQL Server y PostgreSQL en Windows 10/11.</strong>
</p>

<p align="center">
  <a href="https://mscottb.github.io/TejonMap/"><strong>Sitio web oficial</strong></a> ·
  <a href="https://mscottb.github.io/TejonMap/ayuda.html"><strong>Centro de Ayuda y Guías</strong></a> ·
  <a href="https://github.com/MscottB/TejonMap/releases/latest"><strong>Descargar (Windows 10/11)</strong></a> ·
  <a href="./CHANGELOG.md"><strong>Novedades</strong></a> ·
  <a href="./SECURITY.md"><strong>Seguridad</strong></a>
</p>

---

**TejonMap** es una aplicación de escritorio nativa para **Windows 10 y 11 (64 bits)** construida con **Wails v2 + Go + Vue 3 + SQLite puro en Go**. Permite inventariar entornos mixtos de **SQL Server (2008 R2–2022)** y **PostgreSQL (9.5–17)** en modo **estrictamente de solo lectura**, visualizar dependencias entre servidores y tablas en 3 niveles, documentar reglas de negocio offline y generar contexto anonimizado listo para asistentes de IA — **100% local, cifrado en reposo y con cero telemetría**.

> Al igual que el tejón excava y conecta extensas redes de túneles subterráneos con precisión, TejonMap recorre tus bases de datos para trazar un mapa claro, seguro y compartible de toda tu arquitectura de información.

## Vista previa

<table>
  <tr>
    <td><img src="site/assets/screenshots/01-servers-audit.png" alt="Servidores y Auditoría RO" /></td>
    <td><img src="site/assets/screenshots/02-map-topology.png" alt="Mapa de Arquitectura en 3 niveles" /></td>
    <td><img src="site/assets/screenshots/06-context-ai.png" alt="Constructor de Contexto IA con Graph-RAG" /></td>
  </tr>
  <tr>
    <td align="center"><sub><strong>Servidores & Auditoría RO</strong> · Semáforo y script <code>tejonmap_ro</code></sub></td>
    <td align="center"><sub><strong>Mapa de Arquitectura</strong> · Topología multi-motor</sub></td>
    <td align="center"><sub><strong>Constructor Contexto IA</strong> · 0 filas · Hosts anonimizados</sub></td>
  </tr>
</table>

## Descarga e instalación (Windows 10/11 x64)

Descarga la última versión estable desde **[GitHub Releases](https://github.com/MscottB/TejonMap/releases/latest)** o desde el **[sitio web oficial](https://mscottb.github.io/TejonMap/)**:

1. **Instalador oficial (`TejonMap-<versión>-windows-amd64-setup.exe`):**
   - Instala por usuario en `%LOCALAPPDATA%\Programs\TejonMap` **sin requerir permisos de administrador**.
   - Detecta automáticamente si es instalación nueva, actualización o reinstalación y conserva intactos tus datos locales en `%APPDATA%\TejonMap`.
2. **Ejecutable portable (`TejonMap-<versión>-windows-amd64.exe`):**
   - Binario único listo para ejecutar directamente.
3. **Verificación de integridad (`SHA256SUMS.txt`):**
   - Cada release publica `SHA256SUMS.txt`. El actualizador integrado en TejonMap valida el digest **SHA-256** antes de lanzar el asistente de actualización y limpia automáticamente los archivos temporales.

## Módulos y capacidades principales

- **Servidores & Seguridad (Firewall RO en 4 capas):** Auditoría previa (*Pre-Flight Audit*) con semáforo **VERDE / ÁMBAR / ROJO**, bloqueo automático de cuentas `sysadmin`/`superuser`, compuerta auditable con vencimiento para excepciones ÁMBAR, generador de script mínimo `tejonmap_ro` y registro local de auditoría encadenado con **SHA-256**.
- **Mapa de Arquitectura (3 niveles):** Topología interactiva de servidores (Linked Servers, FDW, enlaces externos y manuales), bases de datos y diagramas ER focalizados.
- **Explorador & Permisos:** Búsqueda offline de tablas, columnas, llaves foráneas y rutinas SQL, análisis de impacto y matriz de permisos efectivos por principal o por objeto.
- **Bitácora (Knowledge Hub offline):** Documentación funcional por base y entidad, marcadores de criticidad, dependencias declaradas y buscador instantáneo **SQLite FTS5/BM25** en memoria (limpiado automáticamente al bloquear la bóveda o cambiar de espacio).
- **Consultas Solo Lectura (opcionales):** Biblioteca reutilizable con filtro léxico `ReadOnlyGuard`, bloqueo en servidores sin auditar o ÁMBAR, ejecución en transacción `READ ONLY` (PostgreSQL) o `ROLLBACK` forzado (SQL Server) y exportación por streaming a CSV, TSV, JSON o Markdown. Las filas nunca se persisten en SQLite, paquetes ni IA.
- **Constructor de Contexto IA (Graph-RAG):** Sugiere tablas relevantes + 1 salto de llaves foráneas + rutinas referenciadas dentro de tu presupuesto de tokens, exporta en Markdown, JSON o Mermaid con anonimización de hosts activa por defecto (`<SERVER_01>`), 0 filas de datos y proveedor IA opcional **BYOK** (HTTPS remoto u Ollama/LM Studio en loopback).
- **Paquetes de Equipo (`.tejonmap`) y Espacios aislados:** Comparte catálogos, mapas, notas y consultas mediante archivos binarios cifrados (**Argon2id + AES-256-GCM + gzip** con cabecera AAD y verificación SHA-256, sin contraseñas ni API keys). Al importar puedes fusionar o abrir en un espacio independiente (`%APPDATA%\TejonMap\workspaces\*.db`).
- **Centro de Ayuda integrado offline:** Guías visuales de los 8 módulos con capturas ampliables, 5 procesos paso a paso, glosario A–Z, atajos de teclado y solución de problemas disponibles sin conexión dentro de la aplicación.
- **Cifrado local y gobernanza TI:** Catálogo SQLite cifrado con **AES-256-GCM**, protección **Windows DPAPI** + **Credential Manager**, frase maestra opcional **Argon2id**, soporte para políticas corporativas de máquina ([`docs/enterprise-policy.example.json`](./docs/enterprise-policy.example.json) y [`docs/enterprise-policy.example.reg`](./docs/enterprise-policy.example.reg)) e interfaz bilingüe **Español (`es`) / Inglés (`en`)**.

## Documentación y Centro de Ayuda

- **Guía web interactiva (Español / Inglés, tema oscuro y claro):** [mscottb.github.io/TejonMap/ayuda.html](https://mscottb.github.io/TejonMap/ayuda.html)
- **Ayuda offline integrada:** Disponible directamente desde el botón **Ayuda** en la barra lateral de TejonMap.
- **Historial de versiones:** [`CHANGELOG.md`](./CHANGELOG.md)

## Compilación desde código fuente (Windows)

### Requisitos

- **Go** `1.27+` (`CGO_ENABLED=0`)
- **Node.js** `20+` y `npm`
- **Wails CLI** `v2` (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`) y WebView2 Runtime en Windows 10/11
- **NSIS (`makensis`)** opcional si deseas generar el instalador `.exe` localmente

### Compilación con versionado automático desde Git

`scripts/build.ps1` toma la versión base de [`VERSION`](./VERSION) junto al estado de Git (`vX.Y.Z` en etiquetas limpias o `<VERSION>-<sha>` en commits intermedios) e inyecta los metadatos en `internal/buildinfo`:

```powershell
# Compilar frontend + ejecutable Windows (+ instalador NSIS con -Installer)
npm.cmd --prefix frontend install
npm.cmd --prefix frontend run build
./scripts/build.ps1
./scripts/build.ps1 -SkipFrontend -Installer

# Previsualizar versión calculada sin compilar
./scripts/build.ps1 -DryRun
```

### Verificación y pruebas

```powershell
# Backend Go
$env:CGO_ENABLED="0"; go vet -buildvcs=false . ./internal/...
$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 . ./internal/...

# Frontend, paridad de bindings Wails, sitio web y notas de release
npm.cmd --prefix frontend run lint
npm.cmd --prefix frontend test
node frontend/scripts/check-wails-bindings.mjs --from-go
node scripts/validate-site.mjs
node scripts/extract-release-notes.mjs --validate-current
```

### Sitio web y GitHub Pages

El directorio `site/` contiene la landing page y el Centro de Ayuda público (`site/index.html` y `site/ayuda.html`):

1. En GitHub configura **Settings -> Pages -> Build and deployment -> Source -> GitHub Actions**.
2. Cada push a `main` que modifique `site/` o cada nuevo release ejecuta [`.github/workflows/pages.yml`](./.github/workflows/pages.yml), valida los diccionarios i18n/assets y despliega en GitHub Pages.

### Cómo agregar un nuevo idioma

- **Aplicación de escritorio:** Crea `frontend/src/i18n/locales/<codigo>.ts` (y módulos auxiliares si corresponde) tomando `es.ts` como base, regístralo en `frontend/src/i18n/registry.ts` y agrega los mensajes de escaneo en `internal/app/messages.go`.
- **Sitio web (`site/`):** Crea `site/i18n/<codigo>.json`, regístralo en `site/i18n/locales.json` y valida con `node scripts/validate-site.mjs`.

### Pruebas de integración en vivo con Docker (opcionales)

Las pruebas contra contenedores reales se omiten automáticamente si sus variables de entorno no están definidas y usan puertos dedicados (`15433` y `11433`):

```powershell
# PostgreSQL (256 MB RAM)
docker run -d --name tejonmap-test-pg --memory=256m --cpus=0.5 -e POSTGRES_PASSWORD=TejonTestPg123! -p 127.0.0.1:15433:5432 postgres:16.8-alpine postgres -c shared_buffers=32MB -c max_connections=20
Get-Content docker/playground/integration-seed/seed-postgres-integration.sql -Raw | docker exec -i tejonmap-test-pg psql -U postgres -d postgres -v ON_ERROR_STOP=1
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_PG_PORT="15433"; go test -buildvcs=false -count=1 -v ./internal/scanner/postgres -run TestLivePostgresDocker
docker rm -f tejonmap-test-pg

# SQL Server 2022 Express (ejecutar después de detener PostgreSQL)
docker run -d --name tejonmap-test-mssql --memory=2g --cpus=1 -e ACCEPT_EULA=Y -e MSSQL_PID=Express -e MSSQL_MEMORY_LIMIT_MB=1024 -e MSSQL_SA_PASSWORD=TejonTestSql123! -p 127.0.0.1:11433:1433 mcr.microsoft.com/mssql/server:2022-CU18-ubuntu-22.04
docker cp docker/playground/integration-seed/seed-mssql-integration.sql tejonmap-test-mssql:/tmp/seed-mssql-integration.sql
docker exec tejonmap-test-mssql /opt/mssql-tools18/bin/sqlcmd -C -S localhost -U sa -P TejonTestSql123! -b -i /tmp/seed-mssql-integration.sql
$env:CGO_ENABLED="0"; $env:TEJONMAP_TEST_MSSQL_PORT="11433"; go test -buildvcs=false -count=1 -v ./internal/scanner/mssql -run TestLiveMSSQLDocker
docker rm -f tejonmap-test-mssql
```

## Seguridad y reporte de vulnerabilidades

Si detectas una vulnerabilidad de seguridad (aislamiento de solo lectura, cifrado en reposo, anonimización o validación de actualizaciones), **no abras un issue público**. Consulta [`SECURITY.md`](./SECURITY.md) y utiliza **GitHub Private Vulnerability Reporting**.

## Licencia

Copyright © 2026 **Pergamio**. Todos los derechos reservados.

Consulta [`LICENSE`](./LICENSE) para los términos completos de licencia.

## Exención de Responsabilidad (*AS-IS*)

**TEJONMAP SE ENTREGA "TAL CUAL" (*AS-IS*), SIN GARANTÍAS DE NINGÚN TIPO, EXPRESAS O IMPLÍCITAS.**

El usuario es responsable de contar con autorización explícita antes de inspeccionar cualquier servidor o base de datos, operar preferentemente con credenciales dedicadas de solo lectura (`tejonmap_ro`) y custodiar cualquier exportación o paquete `.tejonmap` conforme a las políticas de su organización.
