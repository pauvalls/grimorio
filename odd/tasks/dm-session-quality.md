# ODD Task — DM Session Quality (combate completo, voz de compañeros, equilibrio, ritmo táctico)

## Objective
Mejorar al DM de Grimorio a partir de la revisión de la sesión `ses_d51994e1affeOO8Pu1UApegl6k`
(`aventuras-desde-abajo`, Sesión 1 en modo táctico):

1. Combate con toda la información en tramos largos (briefing completo de estado, orden, HP/CA,
   condiciones, armas/ataques del PJ, espacios/concentración y acciones del monstruo).
2. Personajes (compañeros/NPCs) que hablen y propongan planes por iniciativa propia.
3. Combates equilibrados (aviso automático + constructor `encounter_build`); los bichos usan el
   bestiario en formato SRD bestiary 2025 (`monster_lookup`, autocompletado en `combat_start`).
4. Ritmo del modo táctico: 3–5 combates por sesión (la sesión revisada solo tuvo 1, trivial);
   `game_mode` persistido + `session_pacing`.
5. Roadmap `.md` con opciones y tareas completas, merge a `main` y nueva versión (`v5.10.0`).

## Scope
- `docs/dm-session-quality-roadmap.md` (roadmap con opciones y evidencia)
- `internal/play/store.go` (GameMode, Combatant actions/traits/cr/xp/speed/source, SessionNum stamp)
- `internal/services/monster_library.go` (+ tests)
- `internal/services/combat_service.go` / `combat_brief.go` / `encounter_builder.go` / `pacing` (+ tests)
- `internal/services/expression_service.go` (`PartyVoice`) (+ tests)
- `internal/mcp/handlers/play.go`, `expression.go`, `internal/mcp/server.go` (tools `monster_lookup`,
  `encounter_build`, `combat_brief`, `session_pacing`, `party_voice`; `live_state_patch.game_mode`)
- `agents/grimorio-dm.md`, `docs/features/mcp-tools.md`, `agents/grimorio-dm_test.go`
- `CHANGELOG.md`, merge a `main`, tag `v5.10.0`

## Routes
- T1–T5: delegated writer (batched) + parent review/tests.
- T6–T7: delegated writer (prompt/docs/voice) + parent review/tests.
- T8: parent (verification, merge, tag, installed assets).

## Tasks
- [x] T1 — Modelo y journal: `GameMode`, `Combatant` enriquecido, stamp de `SessionNum`, `live_state_patch.game_mode`
- [x] T2 — `MonsterLibrary` + `monster_lookup` (bestiario SRD 5.2.1, JSON, biblioteca externa)
- [x] T3 — Combate enriquecido: autocompletado MM, `balance`, `combat_brief`, `combat_status`/`combat_turn_next` con briefing, vista jugador
- [x] T4 — `encounter_build` equilibrado por presupuesto optional rules y tamaño de grupo
- [x] T5 — `session_pacing` + integración en `combat_start`/`session_briefing`
- [x] T6 — `party_voice` (ficha de voz + propuestas + NPC aliados)
- [x] T7 — Prompt `agents/grimorio-dm.md` + docs + tests de prompt
- [x] T8 — Tests completos, build, merge a main, tag `v5.10.0`, CHANGELOG, assets instalados

## Verification
- `go test ./... -count=1 -timeout 540s` → all packages ok
- `go test -race ./internal/play ./internal/services ./internal/mcp/... -count=1 -timeout 540s` → all ok
- `go build ./...` → OK
- End-to-end MCP stdio against real campaign (read-only): `monster_lookup` returns Lobo flaco AC 12 HP 36 CR 0.25 action Mordisco +4 1d6+2 piercing; `encounter_build` for 4×L1 medium returns 3 balanced 225 XP options; `party_voice` returns active companions Castellano/Nilda/Raika with proposal seeds; `session_pacing` reports mode/session/status.
- Roadmap: `docs/dm-session-quality-roadmap.md` (all tasks checked, options + evidence + verification).
