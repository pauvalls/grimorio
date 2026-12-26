# ODD Task — One-Shot Mode

## Objective
Add a real one-shot mode to Grimorio so a single-session adventure generates a
compact, playable package (one chapter, inline cast/creatures, minimal canon,
optional pre-gens) instead of running the full multi-chapter campaign pipeline.
See `docs/oneshot-mode-roadmap.md`.

## Scope
- Domain/config: `Campaign.Mode`, `ArchitectConfig.Mode`, one-shot defaults,
  mode-aware normalization, one-shot create path.
- MCP: `create_campaign(mode)`, `architect_config_get|set(mode)`, new
  `check_oneshot` gate.
- Chapter validation: one-shot chapter-1-only enforcement in outline, parts,
  finalize and lint; one-shot content budgets via existing config path.
- Validation profile: skip campaign-only consolidation checks in one-shot mode.
- Prompts/docs: architect + chapters agents and skills, command doc, MCP tools
  reference, getting started, README(s).
- Export: verify minimal one-shot markdown export.

## Tasks
- [x] T1 — Roadmap + ODD task documents.
- [x] T2 — Mode plumbing and one-shot config + handlers + tests.
- [x] T3 — One-shot chapter guards, consistency profile, `CheckOneShot` service + `check_oneshot` tool + tests.
- [x] T4 — End-to-end one-shot pipeline and export tests.
- [x] T5 — Agent/skill prompts and user docs.
- [x] T6 — Full verification, merge to main, CHANGELOG, rebuild/install local assets.

## Verification
- `go test ./... -count=1 -timeout 540s` → all packages pass.
- `go test -race ./internal/services ./internal/mcp ./internal/mcp/handlers ./internal/domain -count=1` → passes.
- `go build ./...` → OK; `go vet ./...` → clean; `sh -n install.sh` → OK.
- One-shot golden test: create (mode=oneshot) → canon → outline (5-8 areas) →
  parts → finalize chapter 1 → `check_oneshot` ready → markdown export contains chapter.
  Covered by `TestOneShotChapterGuardsGateAndExport` and
  `TestCheckOneShotHandlerGateAndExport`.
- One-shot rejects chapter 0 / chapter 2 and extra chapter files.
- Campaign default behavior tests unchanged and passing.
- Merged to `main` via `7c99578`; CHANGELOG updated to v5.11.0.
