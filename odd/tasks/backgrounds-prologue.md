# ODD Task — Campaign Backgrounds & Playable Prologue

## Objective
Implement the roadmap in `docs/backgrounds-prologue-roadmap.md`: campaign-specific light
backgrounds for player and DM character creation, and a roleplayable resumable prologue run.

## Scope
- `internal/domain`: `CampaignBackground`, `BackgroundCollection`, `PrologueRun` (+ validation)
- `internal/domain/character.go`: `BackgroundID`, validation relaxation
- `internal/services`: `BackgroundService`, `PlayablePrologueService`, `CharacterLoreService` integration
- `internal/mcp/handlers`: `background.go`, `playable_prologue.go`, `character_lore.go` extension
- `internal/mcp/server.go`: tool registration
- `agents/grimorio-dm.md`, `agents/grimorio-characters.md`, `agents/grimorio-architect.md`
- `skills/grimorio-characters/SKILL.md`, `skills/grimorio-architect/SKILL.md`
- `docs/features/mcp-tools.md`, `CHANGELOG.md`
- Tests for services, handlers, prompt guards

## Tasks
- [x] T1 — Domain types + validation for backgrounds and prologue run
- [x] T2 — `BackgroundService`: atomic storage, list/get/save, deterministic generation bound to canon + en/es
- [x] T3 — Background-aware `create_character_lore(background_id)` + `Character.BackgroundID` validation
- [x] T4 — `PlayablePrologueService`: start/get/respond/advance/finish, journal + live state + narrative decisions
- [x] T5 — MCP handlers + server registration (`generate_backgrounds`, `save_backgrounds`, `list_backgrounds`, `get_background`, `prologue_start/get/respond/advance/finish`)
- [x] T6 — DM agent session-zero flow, character/architect skills, docs and changelog
- [x] T7 — Tests + build verification

## Verification
- `go build ./...` → OK
- `go test ./internal/domain ./internal/services ./internal/mcp/handlers ./agents -count=1` → all pass
- `go test ./... -count=1 -timeout 540s` → pass (or list known pre-existing failures)
