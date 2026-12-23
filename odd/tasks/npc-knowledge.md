# ODD Task — NPC Knowledge & Dialogue Context

## Objective
Give every NPC a structured knowledge/belief model (claims, truth, certainty, source, secrecy,
reveal conditions) so the DM can generate in-character dialogue without metagaming, with
anti-leak validation, rumor propagation, campaign auto-seeding and player-safe views.

## Tasks
- [x] T1 — Domain model + JSON filesystem persistence (`state/npc_knowledge.json`) + CRUD.
- [x] T2 — `npc_knowledge_seed` from canon facts/entities (secret-gated) and NPC markdown.
- [x] T3 — `npc_dialogue_brief` combining npc_brief + knowledge slices + withheld/hard_unknowns.
- [x] T4 — `npc_dialogue_check` anti-metagaming/secret-leak/rumor-hedging validator.
- [x] T5 — `npc_knowledge_share` propagation + `npc_rumor_generate` + health audit.
- [x] T6 — MCP tools, DM prompt/skills/docs, authoring hook (`save_npcs`/prompt), tests.

## Verification
- `go test ./... -count=1 -timeout 540s` → all packages pass
- `golangci-lint run ./...` → 0 issues
- New tests: `internal/services/npc_knowledge_test.go` (CRUD/persistence/secret filter, guard/lighthouse/Néboa seed+brief+dialogue_check, share/rumor/health, markdown+auto seed), `internal/mcp/handlers/knowledge_test.go` (full MCP handler flow), `agents/grimorio-dm_test.go` (prompt documents every knowledge tool).

## Follow-up phases 2–4 wiring
- [x] `npc_knowledge_export` / `npc_knowledge_import` MCP tools + service merge/replace.
- [x] `npc_get` knowledge summary and `session_briefing` `npc_knowledge` coverage section.
- [x] `journal_append(kind=dialogue|npc_dialogue|roleplay, npc=...)` runs `npc_dialogue_check` before saving and attaches check; rumor/public_event events diffuse to matching NPCs.
- [x] `reveal_clue` hook diffuses clue as rumor; `time_advance`/travel/downtime day+ spreads public rumors one hop.
- [x] Metrics events for `npc_dialogue_brief` and `npc_dialogue_check`.
- [x] Tests: `TestKnowledgePropagationHooksAndBriefingSummary`, `TestKnowledgeExportImportService`, `TestJournalAppendDialogueCheckAndRumorHookAndNpcGetSummary`, `TestKnowledgeExportImportHandlers`.
