# MCP Tools Reference

Grimorio exposes 180+ MCP tools over the `mcp` stdio server. Each tool is
documented in its corresponding agent prompt under `agents/grimorio-*.md`
and in its handler file under `internal/mcp/handlers/`.

## Tool Categories

### Campaign Generation (`grimorio-architect`)
- `grimorio_create_campaign` — initialize a new campaign directory; `format` ∈ {oneshot, oneshot-continuable, short (default), short-cliffhanger, long} persists format/mode, chapter range and format budgets; `mode` (`campaign` | `oneshot`) stays accepted for compatibility and must match the explicit format; one-shot formats skip `session-zero.md`
- `check_campaign_format` — blocking format gate for every format: finalized chapter count within the format range (`format_chapter_count_low` / `format_chapter_count_high`), `short-cliffhanger` continuation hook on the highest-numbered chapter, and consistency errors/criticals; delegates to `check_oneshot` for one-shot formats; returns `{ready, format, chapter_count, chapter_count_min, chapter_count_max, chapters, continuation_required, budget, issues, warnings}`
- `continue_campaign` — continue a continuable campaign into a longer format while preserving canon, chapters and generation budgets; allowed transitions: `oneshot-continuable` → `short`, `short-cliffhanger` or `long`, and `short-cliffhanger` → `long`; requires at least one finalized chapter with a valid continuation hook and returns `next_chapter`
- `check_oneshot` — blocking one-shot readiness gate: one-shot mode (`oneshot` or `oneshot-continuable`), single finalized `chapters/chapter_01.md`, one-shot budget lint, required closing section after the last area (`## Closing` / `## Cierre`, >=100 words), continuation hook for `oneshot-continuable` (`## Continuation Hook` / `## Gancho de continuación`, level 2 or 3, >=50 words; `continuation_hook_missing` / `continuation_hook_too_short`), and consistency errors/criticals; returns `{ready, issues, warnings, areas, word_count, budget}`
- `grimorio_generate_adventure_bible` — canon + bible in one batch
- `grimorio_save_lore`, `grimorio_save_npcs`, `grimorio_save_bestiary`,
  `grimorio_save_encounters`, `grimorio_save_introduction`,
  `grimorio_save_setting_guide`, `grimorio_save_appendices`,
  `grimorio_save_chapter`, `grimorio_save_areas`, `grimorio_save_maps`,
  `grimorio_save_characters`, `grimorio_save_quests`
- `grimorio_save_chapter_part` — append a part to a draft chapter (sequential generation: opener, general-features, npcs, encounters, areas-1, areas-2, closing)
- `grimorio_finalize_chapter` — validate all parts, move draft to final `chapters/chapter_NN.md`, sync canon
- `grimorio_create_personal_quest` — character-driven quest hooks
- `grimorio_generate_character` / `list_characters` / `get_character`

### Visual & Layout
- `grimorio_generate_image` — AI cover art / illustrations
- `grimorio_generate_map` / `grimorio_generate_divider` / `grimorio_generate_flowchart`
- `grimorio_generate_player_map` — secrets redacted
- `grimorio_generate_handouts` / `grimorio_export_handout`

### Validation & Consistency
- `grimorio_check_consistency` — full / lore_only / format scope; loads campaign files once per call for all analyzers
- `grimorio_validate_canon` — content mode or `mode="files"` campaign markdown scan with cross-file analyzers; returns structured issues (`code`, `severity`, `file`, `line`, `entity`, `suggested_fix`, `auto_fixable`) and `auto_fix`
- `campaign_brief` — compact locked-canon brief (entities, factions, timeline, rules, forbidden terms, `canon_revision`) for subagent prompts
- `patch_chapter_part` — exact literal edits or section replacement on chapter draft parts
- `metrics_record` / `metrics_summary` — per-phase timing/issues/outcome telemetry in `state/run_metrics.jsonl`
- `save_chapter_outline` / `get_chapter_outline` / `lint_chapter` — outline plan gate, outline readback and read-only chapter lint
- `architect_config_get` / `architect_config_set` — per-campaign mode (`campaign` | `oneshot`), `format` (one of the five formats), `chapter_count_min`/`chapter_count_max`, word/area/subtrait budgets and phase model profiles; changing format or mode resets unspecified budgets/chapter counts to the target format's defaults
- `check_oneshot` — one-shot readiness gate (see Campaign Generation); one-shots also skip campaign-wide consolidation analyzers in `check_consistency`
- `check_campaign_format` / `continue_campaign` — universal format gate and continuable-format transition path (see Campaign Generation)
- `patch_chapter_part` — literal edits or section replacement on chapter draft parts; `finalize_chapter(auto_fix=true)` mechanical fixes
- `grimorio_process_consistency_gate` — proposal-level gate
- `grimorio_validate_canon` — `domain.ValidationReport`
- `grimorio_visualize_relationship_graph` — D3 entity graph

### Monster CR Validation (v5.2)
- `grimorio_validate_monster` — validate a monster (by name or markdown) against Grimorio design guide, returns `{ official_cr, calculated_cr, delta, severity, suggestions }`
- `grimorio_suggest_monster_cr` — given a target CR (and optional concept), return a 2025-MM stat-block skeleton within the canonical range
- `grimorio_audit_monster_cr` — audit a full campaign's bestiary and return a per-monster CR drift report; integrated with `MonsterCRDriftAnalyzer` (advisory)

### Live Session (`grimorio-dm`)
- `grimorio_dm_session_context` — aggregate campaign payload
- `grimorio_update_narrative_state` — append session log
- `grimorio_generate_session_prep` — pre-session checklist
- `grimorio_generate_tactics` / `grimorio_get_tactics`
- `grimorio_update_faction_reputation` / `grimorio_faction_reputation_dashboard`
- `grimorio_session_timeline` / `grimorio_list_quests` / `grimorio_update_quest_status`
- `grimorio_evaluate_consequences` — deferred-effect resolution

### Live Play Engine (`grimorio-dm`)
The server-side play engine owns state and numbers; the DM narrates. Every roll,
damage application and state change is journaled.

**State, journal & resolution**
- `live_state_get`, `live_state_patch` (includes `game_mode`), `journal_append`, `journal_query`, `session_pacing` (tactical 3–5 / narrative 1–2 combat quota)
- `dice_roll`, `roll_history`, `check_resolve`, `attack_resolve` (cover, flanking, melee auto-crit, inspiration), `save_resolve`
- `live_checkpoint_save`, `live_checkpoint_list`, `live_checkpoint_restore`
- `state_health`, `journal_export`, `session_briefing`, `session_summarize`

**Living character sheets**
- `sheet_get`, `sheet_list`, `sheet_validate`, `sheet_update`, `sheet_damage`, `sheet_heal`
- `sheet_condition_add` (optional `rounds`), `sheet_condition_remove`, `sheet_exhaustion_set`, `sheet_rest`
- `sheet_level_up`, `xp_award`, `inspiration_award`
- `inventory_add`, `inventory_remove`, `inventory_transfer`, `inventory_equip`, `inventory_attune`, `currency_apply`
- `spell_slot_use`, `spell_slot_restore`, `feature_use`
- `player_sheet_get`, `player_party_status`, `live_handout`

**Character creation, spells & homebrew**
- `create_character_lore` (accepts `background_id` for campaign backgrounds), `class_info`, `spell_lookup`, `spell_add`, `prepare_spells`, `subclass_select`, `cast_spell`
- `generate_spell`, `generate_class`, `generate_creature`, `generate_weapon`, `generate_armor`, `generate_item`, `generate_feat`, `generate_background`, `generate_homebrew_pack`, `homebrew_list`, `homebrew_validate`
- `compliance_check` — deterministic SRD 5.2.1 policy check (protected terms, original-homebrew provenance, attribution)
- `feat_lookup`, `feat_select`, `multiclass_add`, `milestone_level_up`

**Campaign backgrounds & playable prologue** (see [Backgrounds & Prologue Roadmap](../backgrounds-prologue-roadmap.md))
- `generate_backgrounds` — deterministic light campaign backgrounds bound to canon (NPC, location, threat) + prologue kit, `equipment_pack` (weight/container), `art_prompt`, `handout`
- `save_backgrounds` (supports `dry_run`), `list_backgrounds`, `get_background`, `background_handout` — author/validate, compact pick list, full detail and player prop
- `prologue_start` (single or `characters=[...]` shared timeline), `prologue_get`, `prologue_respond` (optional `character` actor), `prologue_advance`, `prologue_finish` (returns chapter-1 `handoff` + `beat_plan`) — resumable, journaled and TTS-friendly (`scene_chunks`)
- `export_character_sheet` — character sheet markdown/PDF including the selected campaign background, inventory weight/containers and prologue traits

**Combat runtime**
- `combat_start` (auto-loads campaign bestiary stat blocks, returns `brief`, `balance` and `pacing`; resistances, vulnerabilities, immunities, surprised), `combat_brief` (full table block per turn: order, HP/AC/conditions, PC attacks/features/spells, monster actions, recent events), `combat_turn_next` (returns brief), `combat_status`, `combat_end`
- `monster_lookup` (campaign bestiary in SRD 5.2.1 format + optional `GRIMORIO_MONSTER_LIBRARY` markdown library), `encounter_build` (balanced compositions for target difficulty and party size)
- `combat_damage`, `combat_heal`, `combat_condition_add` (optional `rounds`), `combat_condition_remove`
- `combat_multiattack`, `combat_opportunity_attack`, `combat_death_save`, `combat_stabilize`
- `encounter_check`, `random_encounter`, `combat_morale_check`

**Equipment catalog, shop & loot**
- `item_lookup` (237 magic items, weapons, armor with prices), `shop_buy`, `shop_sell`, `loot_distribute`

**World, time, travel & chases**
- `time_advance`, `travel_day`, `downtime`, `renown_update`
- `chase_start`, `chase_round`, `chase_end`, `chase_complication`
- `weather_roll`, `madness_roll`, `rule_lookup`

**Lore, canon, NPCs & relationships**
- `lore_lookup` (canon + indexed markdown), `lore_reindex`, `canon_check` (dead/missing/transformed + key-item holder), `reveal_clue`, `record_decision`, `record_entity_change`
- `npc_get`, `npc_list`, `npc_set_state`, `relationship_update`, `relationship_list`
- `npc_knowledge_get|add|update|remove`, `npc_knowledge_seed`, `npc_dialogue_brief`, `npc_dialogue_check`, `npc_knowledge_share`, `npc_rumor_generate`, `npc_knowledge_health`, `npc_knowledge_export|import` (see [NPC Knowledge](npc-knowledge.md))
- `scene_brief`, `scene_check` / `narration_check`, `thread_create|list|update|tick` (see [DM Continuity](dm-continuity.md))
- `recap`, `dm_profile_get`, `dm_profile_set`, `scene_frame`, `npc_brief`, `party_voice` (companion voice cards + in-character proposals), `repetition_check`, `spotlight_next`, `session_beat_plan`, `session_artifacts`

**Reference data**
- Complete SRD dataset embedded: 12 classes (one SRD archetype each), 319 spells, 237 magic items, 37 weapons, 15 armor, 17 SRD 5.2.1 feats. Tables and data live under `internal/rules5e/data/` and `docs/rules-reference.md`.

### TTS / Narration (optional)
- `grimorio_tts_speak`, `grimorio_tts_control`, `grimorio_set_dm_mode`,
  `grimorio_list_tts_voices`, `grimorio_assign_npc_voice`,
  `grimorio_get_tts_status`

### Quality & Health (v5.0)
- `grimorio_campaign_health_dashboard` — 0-100 score across 6 axes
- `grimorio_export_campaign` — export to `pdf` (default), `markdown`, or `epub`
- `grimorio_generate_treasure` — SRD-compliant individual or hoard treasure

### PDF Compilation (v5.1.2)
- `grimorio_compile_pdf` — Markdown → styled PDF (Chromium or wkhtmltopdf)
- **Advisory image verification** — warnings instead of blocking on image count mismatch
- **Unique image dedup** — `countImagesInMarkdownSources()` counts unique resolved paths, aligned with `embedImage()` deduplication
- **Error message preservation** — original error messages shown to users instead of generic fallback
- **No retry loop** — single-pass compilation with advisory warnings

### Image Generation (v5.0)
- `grimorio_generate_image` — now accepts `force_regenerate` boolean to
  bypass the LRU + on-disk image cache

## Where to Find Per-Tool Schemas

The tool schemas (input/output JSON shape) live alongside the handlers:

```
internal/mcp/handlers/
  campaign.go      →  save_lore / save_npcs / save_areas / …
  campaign_format.go → check_campaign_format / continue_campaign / create_campaign(format) / architect_config_*
  canon.go         →  check_consistency / validate_canon
  chapter_parts.go →  save_chapter_part / finalize_chapter  (v5.1)
  dm_context.go    →  dm_session_context
  export.go        →  export_campaign (pdf|markdown|epub)  (v5.0)
  faction.go       →  update_faction_reputation
  handout.go       →  generate_handouts / export_handout
  health.go        →  campaign_health_dashboard           (v5.0)
  image.go         →  generate_image / generate_map / generate_divider
  monster_validation.go → validate_monster / suggest_monster_cr / audit_monster_cr  (v5.2)
  narrative_state.go → update_narrative_state / session_timeline
  prologue.go      →  generate_prologue
  quest.go         →  save_quests / list_quests / update_quest_status
  random_table.go  →  generate_random_tables
  session_prep.go  →  generate_session_prep
  tactics.go       →  generate_tactics / get_tactics
  treasure.go      →  generate_treasure                    (v5.0)
  tts.go           →  tts_speak / tts_control / set_dm_mode
  play.go          →  dice/sheet/combat/condition/feat/multiclass/milestone/renown/encounter tools
  background.go    →  generate_backgrounds / save_backgrounds / list_backgrounds / get_background / background_handout
  playable_prologue.go → prologue_start / prologue_get / prologue_respond / prologue_advance / prologue_finish
  character_sheet.go → export_character_sheet
  chapter_parts.go →  save_chapter_part / patch_chapter_part / finalize_chapter
  canon.go         →  validate_canon / campaign_brief / check_consistency / validate_canon files mode
  metrics.go       →  metrics_record / metrics_summary
  spell.go         →  cast_spell / prepare_spells / subclass_select
  content.go       →  item_lookup / shop_buy / shop_sell / loot_distribute / feat_lookup
  dmg.go           →  weather_roll / chase_complication / time_advance / travel_day / downtime / chase_start|round|end
  homebrew.go      →  generate_spell / generate_class / generate_creature / generate_weapon / generate_armor / generate_item / generate_feat / generate_background / generate_homebrew_pack / homebrew_list / homebrew_validate
  compliance.go    →  compliance_check
  state_tools.go   →  state_health / session_briefing / session_summarize / journal_export
  character_lore.go → create_character_lore / npc_* / relationship_* / canon_check / lore_*
```

## How Tools Are Wired

`internal/mcp/server.go` registers every tool. Each handler returns
`mcp.NewToolResultText(string)` or `mcp.NewToolResultError(string)` and
must remain JSON-serialisable. New tools should be added:

1. Handler in `internal/mcp/handlers/<name>.go`.
2. Registration in `internal/mcp/server.go` (or the appropriate
   sub-server file for `grimorio-dm`).
3. Reference in the relevant agent prompt under `agents/`.

See also: [Developer Guide](developer-guide.md) for the handler test
pattern and [Campaign Consistency](campaign-consistency.md) for the
gate pipeline.
