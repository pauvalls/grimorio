# Running Grimorio DM on OpenCode (and OpenCode Go)

This cookbook explains how to play a session with the `grimorio-dm` agent on OpenCode 2.x using
OpenCode Go (including the Go provider) without burning context or hitting per-model limits.

## 1. Model routing

OpenCode Go is a subscription with per-model monthly dollar caps and 5-hour (20%) / weekly (50%)
usage windows (Go $10/mo and Go Plus $40/mo). Exact caps change; check the OpenCode Console.
Because caps are per model, split the roles:

| Role | Suggested model | Why |
| --- | --- | --- |
| DM narration, NPC dialogue, scene description | your strongest available model (e.g. `opencode-go/deepseek-v4-pro` or better) | quality of prose and improvisation |
| Bookkeeping (`update_narrative_state`, `record_decision`, `recap`, summaries) | a cheaper/faster model (e.g. `opencode-go/deepseek-v4.1-flash`) | high volume, low ambiguity |
| Auditing (`canon_check`, `roll_history` review, `narrative_audit`) | cheap model or deterministic tools | checks are mostly deterministic now |

If a weekly campaign exhausts the Go cap on the narration model, Go Plus ($40) gives roughly 4×
the allowance. Prefer switching the bookkeeping role to a cheaper model before upgrading.

## 2. Example `opencode.json` agent entry

```jsonc
{
  "agent": {
    "grimorio-dm": {
      "description": "D&D 5e Dungeon Master using the Grimorio MCP play engine",
      "mode": "primary",
      "model": "opencode-go/deepseek-v4-pro",
      "prompt": "{file://~/.config/opencode/agents/grimorio-dm.md}"
    }
  }
}
```

The agent prompt is installed at `~/.config/opencode/agents/grimorio-dm.md` by `grimorio install`.
For a bookkeeping sub-session, create a second agent that runs the summary tools with
`opencode-go/deepseek-v4.1-flash`.

## 3. Context discipline

- Session start: `dm_session_context(campaign_id, session_num, include_prologue=false)`
  (or `with compression_enabled=true` after session 10) + `live_state_get` + `sheet_list`.
- Mid-scene: `lore_lookup` / `npc_get` for targeted facts instead of re-reading `campaign.md`.
- Never dump the whole campaign PDF or chapter markdown into the prompt.
- `journal_query(since_seq=...)` recovers what happened after a restart/compaction.

## 4. Tool loop (state is server-owned)

1. `create_character_lore` for each PC (grants full sheet, lore, canon fact + timeline).
2. Each turn: narrate → call `dice_roll` / `check_resolve` / `attack_resolve` for every roll.
3. Every number goes through a tool: `sheet_damage`, `inventory_add`, `currency_apply`,
   `spell_slot_use`, `feature_use`, `xp_award`.
4. Combat: `combat_start` → `combat_turn_next` → damage/heal → `combat_end(xp, auto_level=true)`.
5. Lore/NPCs: `reveal_clue`, `record_decision`, `npc_set_state(dead)` (permanent),
   `relationship_update` (friend, romance, rival...), `canon_check` before doubtful claims.
6. Expression & pacing: `scene_frame`, `npc_brief`, `repetition_check`, `spotlight_next`,
   `session_beat_plan`.
7. Session end: read state (`live_state_get`, `sheet_list`, `journal_query`), then
   `update_narrative_state(sync_to_canon=true)`, `evaluate_consequences`, `session_artifacts`,
   then `recap` for the next session. Use `state_health` and `live_checkpoint_save` around
   risky scenes; `journal_export` for a shareable log.

## 5. Resume after restart/compaction

Call in order: `dm_session_context` → `live_state_get` → `sheet_list` →
`journal_query(session_num=current, limit=20)` → `roll_history(limit=10)`. If a combat is
active, `combat_status` restores the exact initiative order and turn.

## 6. Cost tips

- Keep `dice_roll` breakdowns out of long-term memory: they are journaled server-side; don't
  paste them twice in chat.
- Use `visibility="dm"` for hidden rolls so player-facing output stays lean.
- Batch XP/loot at `combat_end` or `xp_award`, not per enemy.
