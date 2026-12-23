# ODD Task — Architect roadmap implementation + update/installer reliability

## Objective
Implement the highest-leverage workstreams from `docs/architect-improvement-roadmap.md`
(observability, contract cleanup, real early canon gate, incremental chapter draft engine
with patch API and deterministic validation) and harden `grimorio update` plus both
installers so updates are safe, non-blocking, version-verified and clearly report the
installed version.

## Scope
- `cmd/grimorio/commands/update`: `--check`/`--force`, timeouts/retries, per-dir backup,
  post-install version verification, sorted version report, metadata refresh.
- `install.sh` / `install.ps1`: timeouts/retries, fallback URL fix, atomic replace,
  post-install version verification + rollback, clear version metadata/output.
- Architect pipeline: metrics, scope/is_prologue/retry contracts, canon brief,
  `validate_canon` file scanning + structured issues + single-load consistency checks,
  chapter draft manifest/patch/per-part validation, prompt/skill cleanup, tests.

## Tasks
- [x] T1 — Update command reliability + `--check` + version verification + tests.
- [x] T2 — Installer audit/fixes (sh + ps1) + tests.
- [x] T3 — Metrics service + tools + tests.
- [x] T4 — Scope/is_prologue/retry contract fixes + tests.
- [x] T5 — Canon brief + real file-scanning validate_canon + single-load consolidation.
- [x] T6 — Chapter manifest, per-part validation, patch_chapter_part, deterministic checks.
- [x] T7 — Prompt/skill consolidation + docs + full test/lint/CI verification.

## Verification
- `go test ./... -count=1 -timeout 540s` → all packages pass
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run --timeout=5m ./...` → 0 issues
- `sh -n install.sh` → OK; `go test ./scripts` → installer/update contracts pass
- `grimorio update --check` → prints installed versions per path + latest release without hanging or downloading
