# TejonMap Project Instructions

## Mandatory Semantic Versioning Policy

Every user-requested change that modifies behavior, UI/UX, backend services, build tooling, or the website **must** update the project version before committing and building:

1. **Single source of truth:** Update [`VERSION`](./VERSION) (`MAJOR.MINOR.PATCH`) and keep `DefaultBaseVersion` in [`internal/buildinfo/buildinfo.go`](./internal/buildinfo/buildinfo.go) synchronized to the exact same value.
2. **Choose the bump level from the change type:**
   - **MAJOR (`X.0.0`)**: Breaking changes (incompatible storage schemas, `.tejonbundle.json` / Wails API contract changes, or removed features).
   - **MINOR (`X.Y.0`)**: New user-facing features, UI/UX module redesigns, new exports, or non-breaking capabilities (`feat`).
   - **PATCH (`X.Y.Z`)**: Bug fixes, copy/i18n tweaks, layout polish, performance improvements, or refactors (`fix`, `perf`, `refactor`).
3. **Display format:** Builds automatically format `<MAJOR.MINOR.PATCH>-<git>` (e.g., `1.1.0-<sha>` or `1.1.0-<sha>-dirty`) via `scripts/build.ps1` and CI/CD workflows unless `HEAD` carries an exact `vX.Y.Z` Git tag.
4. **Verify:** Run `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/buildinfo` to confirm `VERSION` and `DefaultBaseVersion` match.

## Política de Git, Ramas y Commits

1. **Commits en español con descripción:** Todo commit debe redactarse en **español** siguiendo Conventional Commits (`<tipo>(<alcance>): <resumen en español>`) e incluir siempre un **cuerpo descriptivo** detallando qué cambios se realizaron.
2. **Rama dedicada y Pull Request obligatorio por tema:** Cada tema debe desarrollarse en una rama dedicada creada desde `main` (`feat/...`, `fix/...`, `docs/...`, `chore/...`), nunca directamente sobre `main`. Al completar el tema se debe abrir su Pull Request en GitHub, verificar que todos los checks de CI pasen en verde y fusionar el PR **antes de iniciar el siguiente tema**.
3. **Limpieza total al cerrar cada tema:** Tras fusionar el PR hacia `main` (con `delete_branch_on_merge` activo en GitHub), actualizar `main` local (`git pull --ff-only`), eliminar la rama integrada en local (`git branch -d <rama>`) y en el remoto si permaneciera (`git push origin --delete <rama>`), y ejecutar `git fetch --prune` para mantener ambos repositorios limpios con solo `main` antes de abrir el siguiente tema.
4. **Release automático al fusionar PRs con nueva versión:** Al integrarse en `main` un PR que incrementa [`VERSION`](./VERSION) (sin etiqueta `vX.Y.Z` existente), `.github/workflows/release.yml` crea automáticamente la etiqueta `vX.Y.Z`, compila y atestigua el instalador NSIS y ejecutable portable de Windows, y publica el GitHub Release con las notas bilingües de [`CHANGELOG.md`](./CHANGELOG.md). Los merges sin cambio de `VERSION` omiten el release automáticamente.

## Política de Notas de Release (`CHANGELOG.md`)

Cada versión publicada en [`VERSION`](./VERSION) **debe** tener una sección `## vX.Y.Z` en [`CHANGELOG.md`](./CHANGELOG.md) con subsecciones `### Español` y `### English`:

1. **Solo orientado al usuario final:** Viñetas breves, precisas y claras sobre cambios visibles para el usuario.
2. **Sin detalles internos:** Prohibido incluir commits técnicos, números de PR, nombres de archivos internos, refactors o decisiones internas del equipo.
3. **Verificación obligatoria:** Ejecutar `node scripts/extract-release-notes.mjs --validate-current` antes de commitear y etiquetar un release.

## Política de Sitio Web y Centro de Ayuda

Cada PR que agregue o cambie funcionalidades visibles para el usuario **debe** actualizar en paralelo el sitio web público y el Centro de Ayuda interno (en español e inglés):

1. **Sitio público:** [`site/index.html`](./site/index.html), [`site/ayuda.html`](./site/ayuda.html), [`site/i18n/es.json`](./site/i18n/es.json) y [`site/i18n/en.json`](./site/i18n/en.json), manteniendo paridad exacta de claves ES/EN.
2. **Centro de Ayuda in-app:** [`frontend/src/data/helpContent.ts`](./frontend/src/data/helpContent.ts), [`frontend/src/i18n/locales/help_es.ts`](./frontend/src/i18n/locales/help_es.ts) y [`frontend/src/i18n/locales/help_en.ts`](./frontend/src/i18n/locales/help_en.ts).
3. **Verificación obligatoria:** Ejecutar `node scripts/validate-site.mjs` antes de commitear.
