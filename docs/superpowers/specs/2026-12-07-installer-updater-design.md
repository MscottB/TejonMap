# Diseño: Instalador Personalizado de Windows, Actualizador Integrado y Notas de Release Curadas

**Fecha:** 2026-12-07  
**Versión objetivo:** `2.4.0`  
**Rama:** `feat/installer-updater`

---

## 1. Objetivo

Entregar un instalador Windows con identidad propia de **TejonMap** publicado automáticamente en cada GitHub Release junto con el ejecutable suelto (`TejonMap-<ver>-windows-amd64.exe`) y un `SHA256SUMS.txt` unificado, incorporar detección y descarga verificada de actualizaciones dentro de la aplicación (mostrando siempre la versión actual), evitar cualquier rastro de versiones anteriores o archivos descargados, y publicar notas de release concisas orientadas únicamente al usuario final.

## 2. Metas, No-Metas y Anti-Metas

### Metas
- Instalador NSIS personalizado con paleta oficial (`#1E2B3C` navy, `#0FA968` / `#097D4C` emerald), ícono y bitmaps propios generados desde `build/appicon.png`.
- Alcance por usuario (`%LOCALAPPDATA%\Programs\TejonMap`, `RequestExecutionLevel user`, sin UAC) con clave única en `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\TejonMap`.
- Flujo dinámico bilingüe (`es`/`en`): **Instalar** (primera vez), **Actualizar** (`Nueva > Actual` o `/UPDATE`, mostrando `vActual → vNueva` y omitiendo selección de carpeta), **Reinstalar** (`Nueva == Actual`) y **bloqueo seguro de downgrade** (`Nueva < Actual`) para proteger migraciones forward-only de SQLite.
- Chequeo offline de WebView2 Runtime en Windows 10 (aviso localizado con enlace oficial si falta, sin empaquetar binarios de terceros).
- Limpieza garantizada en doble capa: borrado diferido oculto en `.onGUIEnd` validado bajo `$TEMP\TejonMap-update-*` y barrido automático en `main.go` al arrancar.
- Actualizador integrado en Go (`internal/updater` + `internal/app/updater.go`) con chequeo silencioso al iniciar (desactivable en UI y bloqueable por `EnterprisePolicy.DisableUpdateChecks`), botón manual, allowlist HTTPS estricta, verificación SHA-256 obligatoria contra `SHA256SUMS.txt` y UI personalizada (`UpdateModal.vue`) siempre mostrando la versión actual.
- `CHANGELOG.md` bilingüe (`es`/`en`) curado para usuario final, extraído y validado en CI/CD (`scripts/extract-release-notes.mjs`) con `generate_release_notes: false`.

### No-Metas
- Instaladores nativos para macOS/Linux (`.dmg`, `.AppImage`, `.deb`) en este ciclo.
- Firma Authenticode activa sin certificado provisto (el bloque queda preparado para ambos `.exe`).
- Instalación silenciosa sin consentimiento del usuario.
- Eliminación automática de `%APPDATA%\TejonMap` al desinstalar.

### Anti-Metas
- Asistente genérico diciendo "Instalar" durante una actualización.
- Dejar `TejonMap-*-setup.exe` en `%TEMP%` o duplicar entradas en Aplicaciones Instaladas de Windows.
- Ejecutar un instalador descargado sin verificar SHA-256 o siguiendo redirecciones fuera de hosts oficiales de GitHub.
- Filtrar commits internos, PRs o decisiones de equipo en las notas de GitHub Releases.

## 3. Enfoques Evaluados

- **Enfoque A (Seleccionado):** Script NSIS propio (`build/windows/installer/tejonmap.nsi`) + paquete Go `internal/updater` + `CHANGELOG.md` curado. Unifica instalación y actualización en un solo binario verificado por SHA-256, mantiene el registro de Windows sincronizado y se alinea con el ecosistema NSIS de Wails.
- **Enfoque B (Descartado):** Inno Setup (`ISCC`). Introduce otra cadena de compilación fuera del ecosistema de Wails y requiere scripting Pascal equivalente para alternar Instalar/Actualizar y limpieza temporal.
- **Enfoque C (Descartado):** Auto-reemplazo del `.exe` en Go separado del instalador. Duplica caminos de actualización y desincroniza `DisplayVersion` en el Registro de Windows.

## 4. Diseño por Componentes

### 4.1 Instalador NSIS (`build/windows/installer/`)
- Generador stdlib `scripts/gen-installer-assets.go` produce `assets/welcome.bmp` (164×314, 24-bit BI_RGB) y `assets/header.bmp` (150×57, 24-bit BI_RGB) a partir de `build/appicon.png`.
- `tejonmap.nsi` usa MUI2, `Unicode True`, `SetCompressor /SOLID lzma`, `RequestExecutionLevel user`, `ManifestDPIAware true`.
- Parámetros soportados: `/UPDATE`, `/LANG=es|en`, `/CLEANUP="<tempDir>"`, `/WAITPID=<pid>`.
- Bucle de espera de desbloqueo de `$INSTDIR\TejonMap.exe` (~15 s, con diálogo Reintentar/Cancelar localizado si sigue abierto).
- Validación estricta de `/CLEANUP`: solo acepta rutas dentro de `$TEMP\TejonMap-update-*` sin `..`.

### 4.2 Política Empresarial (`internal/policy`)
- Campo `disable_update_checks` (`DisableUpdateChecks` DWORD en Registro Windows), incluido en `docs/enterprise-policy.example.json`/`.reg` y activado en modo fail-safe si `policy.json` está corrupto.

### 4.3 Motor `internal/updater` y Servicio `internal/app/updater.go`
- Comparación SemVer estricta (`latest > current` en `MAJOR.MINOR.PATCH`).
- Allowlist HTTPS: `api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`, `github-releases.githubusercontent.com` (máx. 5 redirecciones).
- Límites: 2 MiB API, 1 MiB `SHA256SUMS.txt`, 150 MiB instalador.
- Métodos Wails en `*Service`: `GetUpdateSettings`, `SetAutoCheckUpdates`, `CheckForUpdates`, `DownloadAndInstallUpdate`, `CancelUpdateDownload`, `OpenReleasePage`.
- Bloqueo si hay escaneos/consultas/exportaciones en curso; evento `update:progress`; auditoría `update_started` en `security_audit_log`.
- Detección de modo `installed` vs `portable` en Windows (`unsupported` en otros SO).

### 4.4 Interfaz (`frontend/src/`)
- `UpdateModal.vue`: versión actual siempre visible, transición `actual → nueva`, notas en texto/viñetas seguras (sin `v-html`), barra de progreso y cancelación, aviso de modo portable, switch de chequeo automático y banner de política TI.
- `SidebarNav.vue`: botón "Actualizaciones" con badge esmeralda `vX.Y.Z` cuando hay nueva versión.
- `AboutModal.vue`: acceso rápido a "Buscar actualizaciones" y visualización de `disable_update_checks`.
- `App.vue` + `stores/app.ts`: chequeo silencioso una vez tras `workspaceReady` respetando configuración y política TI.

### 4.5 Notas Curadas y CI/CD
- `CHANGELOG.md` con secciones `## vX.Y.Z` (`### Español` / `### English`).
- `scripts/extract-release-notes.mjs` (`--version`, `--out`, `--validate-current`).
- `scripts/build.ps1 -Installer`, `.github/workflows/ci.yml` (validación de changelog + smoke-build del instalador), `.github/workflows/release.yml` (fail-fast de notas, ambos `.exe`, `SHA256SUMS.txt` unificado, provenance attestation, `generate_release_notes: false`), `.github/workflows/pages.yml` (trigger en `release: published`).
