# Política de Seguridad / Security Policy

## Reporte Privado de Vulnerabilidades

Si encuentras una vulnerabilidad de seguridad en **TejonMap** (especialmente relacionada con aislamiento de solo lectura, cifrado de credenciales en reposo, anonimización/redacción o bypass de auditoría previa), **por favor NO abras un issue público**.

1. Utiliza **GitHub Private Vulnerability Reporting** (*Security -> Advisories -> Report a vulnerability*) en este repositorio.
2. Si necesitas un canal alternativo o coordinación adicional, abre una solicitud mínima sin detalles explotables pidiendo contacto directo con los mantenedores.

Incluye en el reporte privado:
- Versión exacta o commit SHA afectado (`VERSION` / menú *Acerca de*).
- Motor objetivo (`SQL Server` o `PostgreSQL`) y pasos mínimos reproducibles sin credenciales ni datos productivos.
- Impacto observado y escenario de mitigación sugerido.

## Alcance de Garantías y Defensa en Profundidad

- El **escaneo de catálogo** usa exclusivamente plantillas SQL fijas de solo lectura a través de `WrapReadOnlyDB` (sin métodos `Exec`/`ExecContext`).
- Las **consultas ad-hoc de solo lectura** se validan con `ReadOnlyGuard` (`ValidateReadOnlyQuery`: filtro léxico por dialecto de sentencias y funciones peligrosas de mejor esfuerzo), requieren auditoría previa sin permisos de escritura (**VERDE** o **ROJO**; quedan bloqueadas en servidores sin auditar o en estado **ÁMBAR** incluso con la excepción de catálogo activa) y se ejecutan dentro de una transacción `READ ONLY` (PostgreSQL `BeginTx`) o una transacción con `ROLLBACK` forzado (SQL Server `BeginTx` + `ROLLBACK` en defer). Sus filas nunca se guardan en SQLite, paquetes ni contexto de IA.
- Las peticiones al **proveedor de IA (BYOK)** exigen HTTPS para hosts remotos (HTTP permitido únicamente en loopback), deshabilitan redirecciones HTTP (`http.ErrUseLastResponse`) y vinculan cada API key en la bóveda a la URL base normalizada del proveedor.
- **Paquetes de equipo cifrados (`.tejonmap`):** Tanto la exportación como la importación usan únicamente el formato binario propietario `.tejonmap` (`SealTejonMapPackage` / `OpenTejonMapPackage` en `internal/secrets/tejonmap_format.go`): comprime el sobre completo con gzip y lo cifra con **Argon2id + AES-256-GCM** vinculando la cabecera binaria de 35 bytes como AAD, exigiendo frase de paso obligatoria (mínimo 8 caracteres), verificando límites seguros de parámetros Argon2id y descompresión acotada (`128 MiB`), validando SHA-256 y bloqueando JSON planos o legados. Las consultas guardadas incluidas en el paquete pasan validación estricta `ValidateReadOnlyQueryForEngine` antes de escribirse.
- **Espacios aislados y credenciales protegidas por frase maestra:** Cada espacio importado aparte vive en `%APPDATA%\TejonMap\workspaces\ws-<uuid>.db` cifrado con la misma bóveda y nunca puede leer contraseñas guardadas del espacio principal (usa claves separadas `<workspace_id>:<server_id>`). Cuando el usuario activa la **frase maestra**, las contraseñas de servidores guardadas y las API keys de IA se migran automáticamente al archivo local cifrado `credentials.vault.enc` (AES-256-GCM con AAD bajo la DEK protegida con Argon2id) y se eliminan sus copias en claro del Administrador de Credenciales de Windows; al bloquear la bóveda, la clave en memoria se borra a cero y ningún otro proceso del mismo usuario puede leerlas. La defensa principal ante el motor remoto sigue siendo operar con una **cuenta dedicada de privilegios mínimos de solo lectura** (`tejonmap_ro`) junto a transacciones de solo lectura o con rollback.
- **Actualizador integrado (Windows 10/11):** Las consultas de actualización se realizan únicamente por HTTPS hacia hosts oficiales de GitHub (`api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`, `github-releases.githubusercontent.com`, con tope de redirecciones y tamaño), sin enviar telemetría ni identificadores de usuario. Antes de ejecutar cualquier instalador descargado, `internal/updater` valida obligatoriamente su digest **SHA-256** en tiempo constante contra `SHA256SUMS.txt` del mismo release y elimina de inmediato los archivos temporales ante error, cancelación o al finalizar la actualización. La comprobación puede desactivarse en la UI o bloquearse por política corporativa (`disable_update_checks`, activada también en modo fail-safe si `policy.json` es inválido).

## Límites conocidos / Known Limits

- **Freno de intentos de frase maestra en memoria:** El límite por intentos fallidos al desbloquear la bóveda vive en memoria (`verifyPassphraseLocked` / `unlockBackoffDuration` en `internal/secrets/vault.go`) y se reinicia si se cierra y vuelve a abrir la aplicación.
- **Límite derecho de anonimización en nombres cortos:** En textos SQL, `hasRedactBoundary` no distingue léxicamente un subdominio externo `srv.otra.local` de una referencia SQL de cuatro partes `srv.bd.dbo.tabla`, por lo que anonimiza nombres cortos registrados seguidos de `.` para evitar fugas de identificadores de servidor; los FQDNs sí extienden su coincidencia hacia la izquierda cuando van precedidos de subdominios (`mail.srv.corp.local`).
- **Filtro léxico de mejor esfuerzo:** Las listas negras de palabras clave y funciones en `ReadOnlyGuard` son una barrera defensiva previa al driver, no un analizador AST completo de T-SQL o PL/pgSQL; la garantía efectiva de solo lectura depende de usar una cuenta con permisos mínimos de solo lectura y transacciones `READ ONLY` / `ROLLBACK`.
