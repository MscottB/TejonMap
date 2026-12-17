<p align="center">
  <img src="docs/assets/tejonmap-logo.png" alt="TejonMap" width="680" />
</p>

<h1 align="center">TejonMap</h1>

<p align="center">
  <strong>Descubrimiento, mapeo topológico y documentación de solo lectura para SQL Server, PostgreSQL, MySQL y MariaDB en Windows 10/11.</strong>
</p>

<p align="center">
  <a href="https://mscottb.github.io/TejonMap/"><strong>Sitio web oficial</strong></a> ·
  <a href="https://mscottb.github.io/TejonMap/ayuda.html"><strong>Centro de Ayuda y Guías</strong></a> ·
  <a href="https://github.com/MscottB/TejonMap/releases/latest"><strong>Descargar (Windows 10/11)</strong></a> ·
  <a href="./CHANGELOG.md"><strong>Novedades</strong></a> ·
  <a href="./SECURITY.md"><strong>Seguridad</strong></a>
</p>

---

**TejonMap** es una aplicación de escritorio nativa para **Windows 10 y 11 (64 bits)** diseñada para inventariar entornos mixtos de **SQL Server (2008 R2–2022)**, **PostgreSQL (9.5–17)**, **MySQL (5.7–8.4)** y **MariaDB (10.6–11)** en modo **estrictamente de solo lectura**, visualizar dependencias entre servidores y tablas en 3 niveles, documentar reglas de negocio offline y generar contexto anonimizado listo para asistentes de IA — **100% local, cifrado en reposo y con cero telemetría**.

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
3. **Verificación de autenticidad e integridad (`SHA256SUMS.txt` + `SHA256SUMS.txt.sig`):**
   - Cada release publica `SHA256SUMS.txt` junto a su firma digital **Ed25519** (`SHA256SUMS.txt.sig`). El actualizador integrado en TejonMap verifica primero la firma Ed25519 contra la clave pública incrustada y luego el digest **SHA-256** del instalador antes de lanzarlo, limpiando automáticamente los archivos temporales.

## Módulos y capacidades principales

- **Servidores & Seguridad (Firewall RO en 4 capas):** Auditoría previa (*Pre-Flight Audit*) con semáforo **VERDE / ÁMBAR / ROJO**, bloqueo automático de cuentas `sysadmin`/`superuser`, compuerta auditable con vencimiento para excepciones ÁMBAR, generador de script mínimo `tejonmap_ro` y registro local de auditoría encadenado con **SHA-256**.
- **Mapa de Arquitectura (3 niveles + Cascada SQL visual):** Topología interactiva de servidores (Linked Servers, FDW, enlaces externos y manuales), bases de datos, diagramas ER focalizados y un modo **Cascada SQL** que dibuja cadenas multi-salto de triggers, procedimientos, funciones y tablas con efecto dominó.
- **Explorador, Permisos & Identificador de BD desde código:** Búsqueda offline de tablas, columnas (mostrando servidor, BD y tipo de dato), llaves foráneas y rutinas SQL, matriz de permisos efectivos por principal o por objeto, y el panel **«Identificar BD desde código»** para pegar nombres de tablas/columnas/SPs de un repositorio y rankear qué bases coinciden con tipos de dato exactos y tachado de descartes.
- **Linaje & Cascada SQL multi-salto (en el Explorador):** Para cada tabla o rutina, qué procedimientos, funciones y triggers la forman, de dónde toman los datos, a qué alimenta y qué **efecto dominó** provoca en cadena (hasta 6 saltos, incluyendo cruces entre bases del mismo servidor, detección de ciclos y avisos de SQL dinámico o rutinas cifradas) en SQL Server, PostgreSQL, MySQL y MariaDB.
- **Actividad del servidor y último uso (DML / DDL):** Frecuencia de procedimientos/funciones, jobs/eventos programados y **último uso real (lectura/escritura DML) + cambios de estructura (DDL)** por base de datos y tabla en los 4 motores (**0 filas de negocio leídas**), con ventana desde el último reinicio del motor y tachado rápido de BDs sin actividad para descartar entornos en desuso. Si falta un permiso (`VIEW SERVER STATE`, `msdb`, `track_functions`, `pg_cron` o `performance_schema`), TejonMap indica qué falta y cómo activarlo sin detener el escaneo.
- **Bitácora (Knowledge Hub offline):** Documentación funcional por base y entidad, marcadores de criticidad, dependencias declaradas y buscador instantáneo **SQLite FTS5/BM25** en memoria (limpiado automáticamente al bloquear la bóveda o cambiar de espacio). Catálogo con favoritos y marcados primero (o alfabético), etiqueta de aplicación junto al nombre, p. ej. `ContabilidadDB (Facturación ERP)`, y descripciones más rápidas (`Ctrl+Enter` guarda; un modo describe todas las columnas de una tabla de una pasada).
- **Historial & Cambios (Líneas base inmutables y cruces DESA vs. PROD):** Congela líneas base comprimidas y cifradas (`gzip + AES-256-GCM`) de cualquier base de datos (tablas, columnas, FK, rutinas, permisos y notas; **0 filas de datos**), completamente aisladas del catálogo actual y resistentes a re-escaneos o eliminaciones. Compara una línea base contra el estado actual, dos líneas base o dos bases distintas (**DESA vs. PROD**) con clasificación automática de **Breaking Changes**, diff SQL línea a línea, exportación a **Markdown, HTML autocontenido o JSON** y envío directo al **Constructor de Contexto IA**.
- **Consultas SQL (opcionales, solo lectura):** Biblioteca reutilizable con filtro léxico `ReadOnlyGuard`, bloqueo en servidores sin auditar o ÁMBAR, ejecución en transacción `READ ONLY` (PostgreSQL, MySQL y MariaDB) o `ROLLBACK` forzado (SQL Server) y exportación por streaming a CSV, TSV, JSON o Markdown. En SQL Server acepta variables locales (`DECLARE @x ...` y `SET @x = ...`) antes del `SELECT`; al rechazar una consulta indica si la bloqueó el Escudo de Solo Lectura (y por qué) o si fue un error del servidor; el límite de filas se elige hasta 10.000 y el selector de bases muestra etiqueta de aplicación, estado y marcadores. Las filas nunca se persisten en SQLite, paquetes ni IA.
- **Constructor de Contexto IA (Graph-RAG):** Sugiere tablas relevantes + 1 salto de llaves foráneas + rutinas referenciadas dentro de tu presupuesto de tokens, exporta en Markdown, JSON o Mermaid con anonimización de hosts activa por defecto (`<SERVER_01>`), 0 filas de datos y proveedor IA opcional **BYOK** (HTTPS remoto u Ollama/LM Studio en loopback).
- **Paquetes de Equipo (`.tejonmap`) y Espacios aislados:** Comparte catálogos, mapas, notas, consultas y opcionalmente **líneas base** (deduplicadas por SHA-256 al importar sin sobrescribir las locales) mediante archivos binarios cifrados (**Argon2id + AES-256-GCM + gzip** con cabecera AAD y verificación SHA-256, sin contraseñas ni API keys). Al importar puedes fusionar o abrir en un espacio independiente (`%APPDATA%\TejonMap\workspaces\*.db`).
- **Entornos grandes:** Paginación, filtros y orden en Servidores, Explorador, Accesos & Cuentas y Constructor de Contexto IA para que cientos de servidores, bases y tablas sigan siendo manejables.
- **Centro de Ayuda integrado offline:** Guías de los 10 módulos con capturas ampliables, 13 procesos paso a paso, glosario A–Z, atajos de teclado y solución de problemas disponibles sin conexión dentro de la aplicación.
- **Cifrado local y gobernanza TI:** Catálogo SQLite cifrado con **AES-256-GCM**, protección **Windows DPAPI** + **Credential Manager**, frase maestra opcional **Argon2id**, soporte para políticas corporativas de máquina ([`docs/enterprise-policy.example.json`](./docs/enterprise-policy.example.json) y [`docs/enterprise-policy.example.reg`](./docs/enterprise-policy.example.reg)) e interfaz bilingüe **Español (`es`) / Inglés (`en`)**.

## Documentación y Centro de Ayuda

- **Guía web interactiva (Español / Inglés, tema oscuro y claro):** [mscottb.github.io/TejonMap/ayuda.html](https://mscottb.github.io/TejonMap/ayuda.html)
- **Ayuda offline integrada:** Disponible directamente desde el botón **Ayuda** en la barra lateral de TejonMap.
- **Historial de versiones:** [`CHANGELOG.md`](./CHANGELOG.md)

## Seguridad y reporte de vulnerabilidades

Si detectas una vulnerabilidad de seguridad (aislamiento de solo lectura, cifrado en reposo, anonimización o validación de actualizaciones), **no abras un issue público**. Consulta [`SECURITY.md`](./SECURITY.md) y utiliza **GitHub Private Vulnerability Reporting**.

## Licencia

Copyright © 2026 **Inkun Software**. Todos los derechos reservados.

Consulta [`LICENSE`](./LICENSE) para los términos completos de licencia.

## Exención de Responsabilidad (*AS-IS*)

**TEJONMAP SE ENTREGA "TAL CUAL" (*AS-IS*), SIN GARANTÍAS DE NINGÚN TIPO, EXPRESAS O IMPLÍCITAS.**

El usuario es responsable de contar con autorización explícita antes de inspeccionar cualquier servidor o base de datos, operar preferentemente con credenciales dedicadas de solo lectura (`tejonmap_ro`) y custodiar cualquier exportación o paquete `.tejonmap` conforme a las políticas de su organización.

---

<p align="center">
  <img src="docs/assets/inkun-software-logo.png" alt="Inkun Software — Código preciso. Criterio humano." width="260" />
</p>
