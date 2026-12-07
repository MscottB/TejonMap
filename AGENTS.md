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
2. **Trabajo en ramas dedicadas:** Todos los cambios futuros deben desarrollarse en una rama dedicada creada desde `main` (`feat/...`, `fix/...`, `docs/...`), nunca directamente sobre `main`.
3. **Limpieza después de integrar:** Tras hacer `merge` hacia `main`, verificar pruebas y subir (`push`) al remoto, eliminar la rama integrada tanto en local (`git branch -d <rama>`) como en el remoto (`git push origin --delete <rama>` si se llegó a subir) y ejecutar `git fetch --prune` para mantener ambos repositorios limpios sin ramas sin usar.

## Política de Notas de Release (`CHANGELOG.md`)

Cada versión publicada en [`VERSION`](./VERSION) **debe** tener una sección `## vX.Y.Z` en [`CHANGELOG.md`](./CHANGELOG.md) con subsecciones `### Español` y `### English`:

1. **Solo orientado al usuario final:** Viñetas breves, precisas y claras sobre cambios visibles para el usuario.
2. **Sin detalles internos:** Prohibido incluir commits técnicos, números de PR, nombres de archivos internos, refactors o decisiones internas del equipo.
3. **Verificación obligatoria:** Ejecutar `node scripts/extract-release-notes.mjs --validate-current` antes de commitear y etiquetar un release.
