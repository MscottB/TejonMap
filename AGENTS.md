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
