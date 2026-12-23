# DM Continuity & Anti-Drift

Grimorio keeps campaign state server-side and gives the DM compact scene anchors plus
deterministic narration validation so improvisation stays labeled and does not rewrite
canon.

## Tools

| Tool | Purpose |
|---|---|
| `scene_brief` | Compact scene anchor: chapter, location/time/lighting/goal, active threads, active quests, known clues, key NPCs here, forbidden spoilers, canon revision, recent events |
| `scene_check` / `narration_check` | Validate proposed narration: flags `ungrounded_entity`, `dead_npc_alive`, `resolved_quest_reopened`, `canon_conflict`, `location_mismatch`, `off_thread`, `unmarked_invention` with `suggested_fix` |
| `thread_create` / `thread_list` / `thread_update` / `thread_tick` | Explicit campaign threads/fronts (`main`, `side`, `faction_front`, `mystery`) with status, stakes, next pressure, topics, related quests/NPCs/faction |
| `state_health` | Includes `narrative_drift` counts (`scenes_without_scene_check`, `dialogues_without_dialogue_check`, `stale_threads`) |
| `session_briefing` | Includes `active_threads` and NPC knowledge coverage |

## Scene lifecycle

1. `session_briefing` at session start.
2. Before narrating or changing scene: `scene_brief(campaign)`.
3. Write narration; run `scene_check` or save with `journal_append(kind="scene", text=...)` — scene-check validation runs automatically, blocks on errors and attaches `scene_check` to the saved event.
4. New scene: `live_state_patch` + `scene_frame`; `thread_tick` for pressure/clocks.
5. If infiltrating a new plot, declare it with `thread_create` (or keep it as rumor/color).

## Improvisation rule

- Canon/state changes only through explicit tools (`live_state_patch`, `record_decision`, `record_entity_change`, `thread_create`, ...).
- Scene color and rumors are allowed but labeled as such; unknown proper names and secret reveals are flagged.
- `scene_check` errors block `journal_append` saves; warnings (`off_thread`, `location_mismatch`, `unmarked_invention`) are surfaced in issues without blocking by default.

## Thread model

Threads persist in `<campaign>/state/campaign_threads.json`:
- `kind`: `main`, `side`, `faction_front`, `mystery`
- `status`: `open`, `ticking`, `resolved`, `abandoned`
- `stakes`, `next_pressure`, `topics`, `related_quests`, `related_npcs`, `faction`, `active`, `tick_count`

`scene_brief` lists active threads; `scene_check` returns `off_thread` when the narration
does not reference any active thread (suggesting reconnection or `thread_create`).
`NarrativeDrift` in `state_health` reports scenes/dialogues saved without checks and
active threads not mentioned in recent journal entries.
