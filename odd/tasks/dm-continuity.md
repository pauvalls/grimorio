# ODD Task — DM Scene Continuity & Anti-Drift

## Objective
Keep the DM anchored to campaign state: compact scene brief per scene, deterministic
narration validation (scene_check/narration_check), explicit campaign threads/fronts,
journal save integration, narrative drift health metrics and prompt/docs.

## Tasks
- [x] Domain CampaignThread + persistent state/campaign_threads.json + CRUD/tick/list.
- [x] ContinuityService scene_brief (chapter/scene/threads/quests/clues/key NPCs/forbidden spoilers/canon revision/recent events).
- [x] ContinuityService scene_check/narration_check (ungrounded_entity, dead_npc_alive, resolved_quest_reopened, canon_conflict, location_mismatch, off_thread, unmarked_invention).
- [x] journal_append(kind=scene|narration|scene_narration) runs scene_check, blocks errors and attaches check; dialogue check retained.
- [x] StateService session_briefing active_threads + health narrative_drift; metrics scene_brief/scene_check.
- [x] MCP tools scene_brief, scene_check, narration_check, thread_create/list/update/tick; DM prompt/docs/tests.

## Verification
- `go test ./... -count=1 -timeout 540s` → all pass
- `golangci-lint run ./...` → 0 issues
- Tests: `internal/services/continuity_test.go`, `internal/mcp/handlers/continuity_handlers_test.go`, `agents/grimorio-dm_test.go`.
