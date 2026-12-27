# Grimorio DM — Play Roadmap

**Status**: Draft  
**Date**: 2026-12-23  
**Scope**: Everything needed to run a full D&D 5e session with `grimorio-dm` — deterministic state, living character sheets, code-driven dice, canon accuracy, narrative voice, combat runtime, and playing comfortably from OpenCode (including OpenCode Go).

---

## 1. Current state (evidence)

What exists today in `pau/Grimorio` (`main` @ `15d2654`):

| Area | What exists | Where | Gap for live play |
| --- | --- | --- | --- |
| DM agent | 614-line prompt: session start loop, dice modes (AUTO/MANUAL), game modes (standard/narrative), TTS, end-of-session state sync | `agents/grimorio-dm.md` | Must "keep a mental note" of HP, items, quests for the whole session (`agents/grimorio-dm.md:328-336`). State survives only if the model remembers and calls tools correctly at the end. |
| Session context | `dm_session_context` aggregates campaign data (prologue, chapters, narrative state, characters) with compression flag | `internal/mcp/handlers/dm_context.go`, `internal/mcp/server.go:531` | Read-only snapshot. No hot "live table" state, no mid-scene retrieval. |
| Narrative state | `update_narrative_state` accepts `revealed_clues`, `key_decisions`, `key_items`, `loot_acquired`, `pc_status`, `key_items`, `xp_awarded`, `current_location`, `sync_to_canon` | `internal/mcp/handlers/canon.go`, `internal/mcp/server.go:442-467` | Whole-session batch, end-of-session only. No mid-session writes, no validation of the stored file. |
| Stored state on disk | `canon/canon.json` (schema 2.0 facts/entities, `immutable` flag), `canon/narrative_state.json` | `~/campaigns/<name>/canon/` | In existing campaigns `narrative_state.json` is effectively empty: `current_session: 0`, `revealed_clues: null`, `dead_npcs: null`, `session_log: null`. |
| Character sheets | Domain model has `hp`, `stats`, `ac`, `inventory`, `features`, `skills`, `personality`, `relationships` | `internal/domain/`, `internal/mcp/handlers/character.go` | `generate_character` / `save_characters` only persist identity fields (name, race, class, level, background, alignment). Real campaign files show `stats` all 0, `hp: {current:0, maximum:0}`, `inventory: null`, `class: ""`. No update tool at all: only `generate_character`, `get_character`, `list_characters`, `save_characters`. |
| Dice | None in code. Only `internal/namegen` uses `math/rand` with optional seed. | — | The DM rolls "in its head". No RNG, no roll record, no hidden-roll separation, no advantage/disadvantage automation, no audit. |
| Canon tooling | `validate_canon`, `process_consistency_gate`, `check_consistency`, `detect_inconsistencies`, `resolve_ambiguity` | `internal/mcp/handlers/canon.go`, consolidation handlers | Authoring-time tools. Nothing checks canon at the moment of narration, and nothing records in-play decisions as canon events. |
| Combat | Narrated by the DM; tactics generator exists for prep | `agents/grimorio-dm.md:210-228`, `grimorio_generate_tactics` | No initiative, turn order, combatant HP, conditions, concentration, death saves, or encounter state in code. |
| Consequences | `evaluate_consequences` | `internal/mcp/handlers/consequence.go` | Runs after end-of-session `update_narrative_state`; consumes `pending_effects`. Decisions recorded only at session end. |
| Voice / expression | `set_dm_mode`, `assign_npc_voice`, `tts_control`, `list_tts_voices`, `get_tts_status`, `tts_speak`; `internal/dm` holds chunker, modes, voice registry | `internal/mcp/handlers/tts.go`, `internal/dm/` | No persisted style/tone/voice profile, no anti-repetition, no scene framing or spotlight helpers. `internal/dm` is narration support, not game logic. |
| Checkpoints | `CanonService.RollbackToSession` + checkpoint/audit repos wired in server; **no MCP tool registered** | `internal/services/`, `internal/repository/`, `internal/mcp/server.go:52-53,73` | The DM prompt calls `list_checkpoints` / `rollback_to_session` / `get_audit_log` (`agents/grimorio-dm.md:437-457`) but none exist as tools. Not per-turn, not covering live state. |
| Install / runtime | OpenCode V2 install/update + MCP wiring fixed (`09-11-2026`) | `install.sh`, `install.ps1`, `cmd/grimorio/commands/update/` | Runs from `~/.grimorio/grimorio`; binary currently 2 commits behind `main` (docs/Windows only). |

**Bottom line**: Grimorio is strong at *authoring* campaigns (prep, PDF, canon gate, NPCs, bestiary) and at *voice* (TTS). The live-play loop is prompt-driven: the model holds the state in context and writes a batch at the end. Nothing in code enforces a valid sheet, rolls a die, tracks combat, or protects lore accuracy during a session.

### 1.1 Known defects in the current play loop (fix first, independently of new epics)

These are real bugs in the existing code that the roadmap must not build on top of silently:

| # | Defect | Evidence | Fix |
| --- | --- | --- | --- |
| D1 | `evaluate_consequences` handler is read-only; `ConsequenceEngine.ApplyEvaluation` is never called, so `pending_effects` never persist despite the DM prompt saying they do | `internal/mcp/handlers/consequence.go:37-47`, `internal/services/consequence_engine.go:202,240`, `agents/grimorio-dm.md:386-389` | Wire `ApplyEvaluation` (with journal write) and add a persistence test. |
| D2 | `update_narrative_state` HP/conditions never reach `characters/*.json`: `NarrativeStateService.SetCharacterRepository` exists but is never called in `server.go:93`, so `characterRepo` is nil and HP sync code is dead | `internal/services/narrative_state_service.go:27-28,415-434`, `internal/mcp/server.go:93` | Call `SetCharacterRepository`; make sheet the source of truth in E2. |
| D3 | DM agent references tool names that are not registered: `generate_dynamic_area`, `list_checkpoints`, `rollback_to_session`, `get_audit_log`, `run_campaign_health` | `agents/grimorio-dm.md:251,413,437,442,457,600,602` vs `internal/mcp/server.go:219-698` | Register wrappers or replace prompt references with real tools. |
| D4 | `dm_session_context` schema omits `compression_enabled` / `compression_threshold` although the handler reads them; payload `NarrativeContext` drops `pc_status`, `current_location`, `pending_effects`, `loot_acquired`, `dm_notes` | `internal/mcp/server.go:531-537`, `internal/mcp/handlers/dm_context.go:36-37`, `internal/domain/dm_context.go:68-81`, `internal/services/dm_context_service.go:625-652` | Add args to schema; include the missing fields in the payload. |
| D5 | Unregistered handlers sitting in code: `generate_dynamic_area` (`handlers/area.go:118`), `generate_magic_item` (`handlers/item.go:23`), hook validation (`handlers/hooks.go:105`) | paths as listed | Decide register vs delete. |
| D6 | XP contract conflict: guide says milestone XP, DM agent mandates `xp_awarded` every session and auto-level from XP table | `docs/dm-agent-guide.md:213-223` vs `agents/grimorio-dm.md:368-371,488-493` | Pick one (recommend milestone XP + optional XP ledger) and align prompt/docs. |
| D7 | Canon init seeds only 2 facts + 1 McGuffin entity and zero rules; consequence rules exist only if inserted manually | `internal/services/canon_service.go:82-110`, `internal/services/consequence_engine.go:48-55` | Seed baseline consequence/faction rules on campaign creation. |
| D8 | Docs drift: `docs/features/mcp-tools.md` says "40+ MCP tools" with `grimorio_` prefixes; 65 unprefixed tools registered | `docs/features/mcp-tools.md:3-7` vs `internal/mcp/server.go` | Regenerate tool reference from server registry as part of E9. |

**Untapped pieces already in the repo** (reuse instead of rewriting): `ConsequenceEngine.GetPendingEffects`/`RegisterReactor` (`internal/services/consequence_engine.go:28,240`), `CharacterService.UpdateCharacter`/`AddRelationship` (`internal/services/character_service.go:432,459`), `CanonService.RollbackToSession` + checkpoint repo + audit repo (`internal/repository/`), `internal/dm` chunker/modes/voice registry (usable for narration formatting and voice casting beyond TTS), `NarrativeState` already models clues, quests, dead NPCs, key items, loot, `PCStatuses`, `PendingEffects`, XP ledger and party level (`internal/domain/narrative_state.go:6-38,297-303`). Missing on the model, not just in tools: currency/gold, spell slots, inventory list on state, conditions on `Character`, initiative/combat, death saves, rest state.

---

## 2. Design principles

1. **Server owns state, the model narrates.** Every number that matters (HP, slots, inventory, gold, initiative, time) lives in a file mutated only through typed MCP tools. The model reads and calls; it never keeps authoritative state in context.
2. **Append-only event journal, derived snapshots.** Every mutation is an event with `id`, `session`, `actor`, `tool`, `payload`, `reason`, `visibility`, `timestamp`, `revision`. Snapshots are projections; rollback is truncation/replay, not guesswork.
3. **Two visibility planes: DM-only and player-known.** Hidden rolls, enemy HP, secret doors, and unrevealed clues exist only in the DM plane. Player-facing tools project a filtered view.
4. **Determinism where it matters.** Dice are server-side with `crypto/rand`; seeds are allowed only in tests (`--seed`). Every roll has an ID usable in logs and recaps.
5. **Backward compatible.** Existing campaigns (`canon.json` schema 2.0, bare character JSON) migrate through explicit schema migrations; tools default to current campaign format, never silently rewrite canon.
6. **Small typed tools beat one mega-tool.** Granular mutations are easier for models to call correctly and for tests to pin down.

---

## 3. Epics

### E0 — Live game state engine

**Problem**: mid-session state only exists in the model's context. A single dropped tool call, context compression, or crash loses health, loot, decisions.

**Build**:
- New package `internal/livestate` (or extend `internal/repository`), file `~/campaigns/<name>/state/live.json` (schema `grimorio.live-state/v1`) plus `state/events.jsonl`.
- `live.json`: `revision`, `session`, `scene` (id, location, in-world time), `party` (per-PC: hp, temp_hp, conditions, death_saves, resources, xp), `inventory` (per PC + shared stash), `currency`, `combat` (may be null), `clocks` (tension/doom/faction timers), `active_quests`, `focus`.
- Event journal: one line per mutation; `session` and `scene` tagging; `visibility: dm|player`.
- Atomic writes (temp file + rename), file lock, optimistic concurrency on `revision`.
- Tools:
  - `live_state_get` (full DM view; `fields` filter)
  - `live_state_patch` (typed operations only: `set_scene`, `set_time`, `set_focus`, `set_clock`)
  - `journal_append` (free-form DM event: `kind`, `text`, `visibility`, `refs`)
  - `journal_query` (by session/scene/kind/entity)
- `dm_session_context` gains a compact `live` block (hot state, target < 2 KB with typical party) and a `since_event` cursor so resuming mid-session is cheap and exact.

**Acceptance**: a scripted session mutates state 20 times, process is killed and restarted, `dm_session_context` reproduces identical hot state; `live.json` reads back valid; concurrent writes rejected by revision.

**Dependency**: none. **Effort**: M.

---

### E1 — Dice and resolution engine (code, not prose)

**Problem**: there is no dice code in the repo. The DM "rolls" narratively; audit, hidden rolls, and rule modifiers are impossible.

**Build**:
- New package `internal/dice`:
  - Parser/evaluator for standard notation: `2d6+3`, `d20`, `4d6kh3`, `2d20kh1` (advantage), `2d20kl1` (disadvantage), `d%`, min/max, exploding optional.
  - `crypto/rand` source; injectable deterministic source for tests.
  - Result object: `{id, expression, terms: [{count, sides, kept, results}], modifier, total, crit, fumble, visibility}`.
- Resolution helpers using the character sheet (from E2):
  - `check_resolve(actor, ability|skill, dc, {advantage, disadvantage})` → total, margin, success/fail.
  - `attack_resolve(attacker, target, weapon_or_spell)` → hit/miss/crit, damage expression, resistances applied from target sheet.
  - `save_resolve(targets[], ability, dc)` → per-target result.
  - `damage_apply(target, amount, {type, temp_hp, resistance, vulnerability, immunity, concentration})` → updated HP, temp HP, concentration roll, death saves.
- MCP tools: `dice_roll`, `check_resolve`, `attack_resolve`, `save_resolve`, `roll_history` (filter by session/scene/actor; public projection strips DM-only).
- Dice modes honored server-side:
  - `AUTO`: server rolls, result goes to the caller (DM agent) with `visibility` from tool args.
  - `MANUAL`: tool only records a player-reported value (`source: player`, `value` required, validated range) — logs it identically.
  - `MIXED` (currently undocumented): allow per-roll policy in `set_dm_mode`.
- Every roll logged with reason (`player_attack`, `stealth`, `npc_stealth`) so `roll_history` doubles as session combat log.

**Acceptance**: table-driven parser tests; distribution smoke test (10k rolls d20 ≈ uniform); seeded tests deterministic; crit and fumble correct; advantage picks higher die before modifiers; `damage_apply` applies resistance/vulnerability in correct order, temp HP absorbed first, 0 HP triggers death-save state, concentration save DC = max(10, damage/2).

**Dependency**: E2 for modifiers (standalone `dice_roll` can ship first). **Effort**: M.

---

### E2 — Living character sheet (maintenance system)

**Problem**: stored characters are stubs. Sheet fields exist but are empty, nothing recomputes derived values, and there is no mutation tool.

**Build**:
- Canonical 5e schema for `Characters` (`schema_version` bump, e.g. `3.0`):
  - identity: `id`, `name`, `pronouns`, `race`, `subrace`, `class[]` `{class, subclass, level}`, `background`, `alignment`, `player`
  - abilities: `str/dex/con/int/wis/cha` scores
  - derived (computed, never hand-edited): proficiency bonus, saving throws, skills with proficiency/expertise, AC (from armor/dex + shield + magic), initiative, speed, passive Perception, spell DC/attack bonus, max HP, hit dice, slots per level, prepared count
  - state: hp, temp hp, hit dice remaining, death saves, exhaustion, conditions (with duration/source), spell slots used, pact magic, feature uses (`ki`, `rage`, `superiority`, channel divinity, etc.), attunement (max 3)
  - inventory: items with `id`, `name`, `qty`, `weight`, `equipped`, `attuned`, `magical`, `notes`; currency `{cp, sp, ep, gp, pp}`; containers optional
  - spells: known/prepared lists, always-prepared, sources
  - features/traits, proficiencies (languages, tools, armor, weapons), personality fields, relationships, status (`alive|dead|unconscious|retired`), `xp`, `level`
- Class/race rule tables inside the repo (5e SRD only; no non-SRD content in code — skills already carry `dnd-5e-srd`): hit dice, slot tables, PB, ASI levels, default proficiencies.
- Tools:
  - `sheet_get` (DM view / player view), `sheet_validate` (rules violations report, non-blocking warnings)
  - `sheet_update` (identity/ability/level edits with validation + audit)
  - `sheet_level_up` (applies class table deltas, grants ASI prompt placeholder, updates HP/slots/PB)
  - `sheet_damage` / `sheet_heal` / `sheet_condition_add` / `sheet_condition_remove` / `sheet_exhaustion_set`
  - `sheet_rest` (`short|long`: hit dice spend/heal, slot recovery, feature reset, exhaustion reduction, concentration break)
  - `inventory_add` / `inventory_remove` / `inventory_transfer` / `inventory_equip` / `inventory_attune` / `inventory_consume` (with `qty` and `reason`)
  - `currency_apply` (delta, not set, to avoid forgery bugs)
  - `xp_award` (shared vs individual, auto-level optional)
  - `spell_slot_use` / `spell_slot_restore`, `feature_use`
- `generate_character` should fill the full sheet from class/race tables instead of leaving zeros; `save_characters` validates and merges rather than overwrite-blanking.
- Migration: existing campaign characters get a `migrate` path (defaults: level 1, class required; empty fields stay `null`, never fabricated). Files with `hp 0/0` marked `needs_sheet_setup` rather than treated as dead.

**Acceptance**: creating a level 5 fighter produces correct HP, PB, saves, skills, slots; taking 30 damage then a long rest restores HP/slots/hit dice per rules; attunement blocks 4th item; `get_character` shows full sheet; all existing campaign character files load after migration without data loss.

**Dependency**: none (schema first; E1 and E4 depend on it). **Effort**: L.

---

### E3 — Lore and decision accuracy (canon at play time)

**Problem**: canon exists only for authoring (`validate_canon`, consistency gate). During play, the DM relies on memory. Decisions, promises, deaths, and clues are recorded only at session end, if at all. Existing `narrative_state.json` files are empty.

**Build**:
- **Retrieval**: `lore_lookup({campaign, query, kinds?, spoilers?})` returning matched canon facts/entities/NPCs/items/clues/quests with IDs, `immutable` flag, and `known_to_party` status. Start with FTS5/`slices` over `canon.json` + markdown; optional embeddings later behind a config flag.
- **Knowledge tiers** on facts/entities/clues: `dm_only`, `party_known`, `rumor`; `what_party_knows` view. `reveal_clue` tool marks clues known and appends journal event.
- **Mid-play ledger**:
  - `record_decision({campaign, text, choice, alternatives, scope, irreversible?, session, scene})`
  - `record_entity_change({entity_id, change: dead|missing|changed|location, details})`
  - `record_promise({who, what, due?})`, `record_time_pass({amount, unit})`
  - All are journal events and update `narrative_state.json` incrementally (so crashes lose nothing); `update_narrative_state` stays as batch/legacy but reads accumulated journal.
- **Contradiction check at narration time**: `canon_check({claim, entities?})` → `{status: ok|contradicts|unknown, evidence: [{fact_id, statement}], suggestion}`. Cheap deterministic checks: dead NPC speaking, destroyed location, item held by two people, time inconsistency, faction reputation conflicts. The DM agent prompt mandates `canon_check` before introducing a canonical fact it isn't 100% sure about, and a `narrative_audit` post-turn pass that flags contradictions in the last assistant message (journaled, not auto-rewritten).
- **Session close**: `close_session` tool that requires: `update_narrative_state` applied (no nulls), all journal decisions committed, consequences evaluated, checkpoint tagged. Validation returns a list of missing items instead of silently accepting.
- **Timeline**: in-world clock in `live.json`; `advance_time` triggers clocks/pending effects; downtime activities recorded.

**Acceptance**: a session where the DM kills an NPC and later tries to make him speak returns `canon_check: contradicts` with the death event ID; an item given to a PC is refused for another holder with `contradicts`; `lore_lookup("Vane")` returns canon entity + acquired history, filtered by party knowledge when `player: true`. Closing a session with missing state fails with actionable checklist.

**Dependency**: E0 journal. **Effort**: M–L (retrieval simple, audit heuristics moderate).

---

### E4 — Combat and encounter runtime

**Problem**: combat is entirely narrated; no initiative, HP, conditions, or round state in code.

**Build**:
- `combat_start({campaign, combatants: [{kind: pc|npc|monster, ref, initiative_override?}], surprise?, terrain_tags?})` → rolls initiative server-side (dex mod + E1 roll), orders, creates combat block in `live.json`.
- `combat_turn_next`, `combat_turn_end`, `combat_damage`, `combat_heal`, `combat_condition_add/remove`, `combat_resource_use`, `combat_concentration_check`, `combat_death_save`.
- `combat_status` (DM view; player view filters enemy HP to qualitative bands: unhurt/hurt/bloodied/near death — or numbers, configurable).
- Statblocks from bestiary (parse existing stat-block markdown; `validate_monster` output) for NPC/monster HP, AC, attacks, saves, resistances, legendary/lair actions.
- Round/ends: `combat_end({outcome, xp?, loot?, survivors?})` → awards XP through `xp_award`, transfers loot via `inventory_add`, writes journal summary, clears combat block, triggers `evaluate_consequences` hook.
- Encounter budget helper: `encounter_check({party_level, combatants})` computes adjusted XP vs thresholds (reuse monster CR logic in `internal/monster`).
- Death/dying: 0 HP → unconscious + death saves; massive damage instant death rule; stabilize via `combat_stabilize`.
- Conditions table with mechanical effects applied by resolver where safe (restrained → adv on attacks against, disadvantage on dex saves; prone; poisoned; exhaustion levels), exposed as `effects` array so the DM can narrate.

**Acceptance**: start combat with 2 PCs and 3 goblins; initiative order deterministic with seed; killing a PC triggers death saves; dropping concentration asks for CON save; combat_end moves loot and XP to sheets and clears state; player view never leaks exact enemy HP.

**Dependency**: E0, E1, E2. **Effort**: L.

---

### E5 — Narrative expression and DM voice

**Problem**: expression controls are ad-hoc prompt lines plus TTS. No persisted style profile, no anti-repetition, no scene framing or spotlight mechanics.

**Build**:
- `dm_profile_set` / `dm_profile_get` stored in campaign config (`state/dm_profile.json`): language, register, tone preset (`grim|heroic|whimsical|mystery|horror|kids-educational`), POV (`2nd|3rd`), name pronunciation map, banned idioms, humor level, violence/detail dial, line/veil safety list, recap voice. Injected by `dm_session_context`.
- Voice casting: link `assign_npc_voice` to entity IDs (so NPC voice survives sessions); `voice_registry` lookups by NPC; TTS line contract (speaker, text, voice, rate) so player-facing text and spoken text stay in sync.
- Scene craft tools:
  - `scene_frame` (location, time, lighting, sounds, smells, active goal, visible threats, exits)
  - `npc_brief({npc_id})` (voice/tells, want, secret, attitude, faction, knowledge limits) — reads canon, hides secrets from player view
  - `recap({sessions})` (previously-on, 1 paragraph from journal)
  - `session_beat_plan` (optional prep beats: opener, exploration, social, combat, cliffhanger)
  - `spotlight_next` (rotates which PC got the last scene; advisory list)
- Anti-repetition: per-campaign `phrasebook` of used vivid phrases/descriptions (n-gram hash of recent narration snippets); `repetition_check(text)` returns near-duplicate phrases from prior sessions; the prompt says avoid.
- Formatting contract: clear separation of narration, mechanical results (`🎲 2d6+3 → 11`), and OOC table talk. Helps both human readers and TTS chunking in `internal/dm/chunker.go`.
- Bilingual glossary already exists in the DM agent; move it to a shared glossary file referenced by the prompt so it can be loaded on demand and tested.
- Safety: `safety_pause` flag in live state stops hard content and records why (`x_card`); tone de-escalation command.

**Acceptance**: changing profile tone changes the next session's injected prompt without editing `agents/grimorio-dm.md`; `scene_frame` returns deterministic sensory content from location data; `repetition_check` flags a repeated phrase from last session; `npc_brief` omits secrets on player view.

**Dependency**: E0 (journal for recap/phrasebook), partial on E3 for NPC data. **Effort**: M.

---

### E6 — Persistence, integrity, audit, checkpoints

**Problem**: state is spread across markdown, `canon.json`, `narrative_state.json`, `characters/*.json`, with no transaction boundary or per-turn snapshots.

**Build**:
- Unify write path: all campaign state writes go through a repository lock layer; temp+rename atomic writes; backups before migration.
- Extend checkpoints (`list_checkpoints`/`rollback_to_session`) to state+journal: tag at session start, scene change, combat start, session end; `rollback_to_session` restores `live.json`, `narrative_state.json`, sheets, canon (journal-truncate model, no destructive file copies).
- `state_health` (extend `campaign_health_dashboard`): schema versions, orphan items, character files missing sheet data, narrative_state nulls, broken canon references, uncommitted decisions, stale checkpoints.
- Journal export: `journal_export({format: md|json})` for recaps, session logs, campaign book.
- Optional SQLite index (FTS5) rebuilt from files for fast `lore_lookup` / `journal_query`; files remain source of truth.

**Acceptance**: crash simulation between two tool calls leaves valid files; rollback to pre-combat checkpoint restores exact sheet/inventory state; `state_health` detects deliberately corrupted files and names them; reproducible rebuild of SQLite index from files.

**Dependency**: E0. **Effort**: M.

---

### E7 — Playing over OpenCode (including OpenCode Go)

**Problem**: the DM agent relies on model memory, so gameplay quality and cost depend on what's in context and which model the host routes to. OpenCode Go has per-model dollar caps and time-window limits, so "dump everything, let the biggest model remember it" both burns budget and hits limits mid-session.

**Build**:
- **Context discipline**: `dm_session_context` split into `context: "hot" | "scene" | "full"`; `hot` contains live state + current scene + pending consequences + compressed story-so-far (< 4 KB target); `scene` adds nearby NPC briefs and location details; `full` only for prep/recap. DM prompt changes: call `dm_session_context(hot)` at start, `scene` on scene change, `lore_lookup` targeted, never dump `campaign.md`.
- **Model routing cookbook** (`docs/opencode-go-dm.md` + example `opencode.json` block):
  - narration/scene/DM voice → best available model (e.g. DeepSeek V4 Pro or stronger on Go Plus)
  - bookkeeping/extraction (update_narrative_state, journal summaries, recaps) → cheaper/faster model (e.g. V4.1 Flash)
  - judge/audit pass (`narrative_audit`, `canon_check`) → optional cheap second call or deterministic checks from E3
  - recommend Go Plus ($40) if a full weekly campaign exceeds Go's limits; give rough token budget per 4h session.
  - State the limit structure honestly: Go/Go Plus/Go Teams monthly per-model caps with 5h (20%) and weekly (50%) windows; verify exact per-model numbers in the Console because they change.
- **Tool-call reliability**: strict JSON schemas with required fields, idempotency keys on mutations (`request_id`), `dry_run` on destructive ops (`combat_start` override, rollback), state mutators return the *new* state so the model never needs to recompute; retries safe.
- **Session resilience**: auto-checkpoint every N turns or scene changes; a `dm_resume` path: `dm_session_context(hot)` + `journal_query(since)` reproduces where you were after model restart, context compaction, or MCP reconnect. Prompt instruction forbids "noted mentally" for anything numeric.
- **Agent config**: sample `opencode.json` agent entry for `grimorio-dm` with model, temperature, tool allow-list (campaign/state tools only), permissions restricted to campaign dirs through MCP. Document OpenCode V2 install/update path already fixed.
- **Offline/CLI play**: optional thin `grimorio-table` TUI/CLI that reads live state and presents player view and rolls — lets you play with humans at the table using the MCP server as backend while the DM agent runs in OpenCode. This is a stretch item, not MVP.

**Acceptance**: a 10-turn scripted session runs on `hot` context under a fixed token ceiling; killing and restarting the MCP server + clearing model context mid-combat resumes exact state from `dm_resume`; `docs/opencode-go-dm.md` validated against current Console pricing page at time of writing.

**Dependency**: E0–E4 for content; can ship hot-context and cookbook early. **Effort**: S–M for cookbook/context split; L for TUI stretch.

---

### E8 — Table experience and player-facing artifacts

- Player view tools: `sheet_get(player: true)`, `inventory_get(player: true)`, `party_status`, `combat_status(player: true)` (qualitative enemy HP).
- Live handouts: `live_handout` for maps/props discovered mid-session (reuses `grimorio_export_handout`).
- Session artifacts: auto-generated session recap note, updated character sheet export (PDF/markdown), updated quest journal, faction clock display, loot distríbution log.
- Session zero flow as a tool/preset: safety tools, tone, expectations, house rules recorded in `dm_profile` and campaign config.
- Player seats/ownership metadata per character (name, discord tag optional) for multi-player sessions.

**Effort**: M. **Dependency**: E0, E2.

---

### E9 — Testing, quality, and developer experience

- Golden-session harness: scripted player inputs + deterministic dice seed + fake LLM/direct tool calls; asserts final live state, journals, sheets, and responses. Lives in `internal/mcp/handlers/` or `tests/`.
- State invariant tests: sheet rules, HP bounds, inventory qty ≥ 0, attunement ≤ 3, no dead NPC with `alive` status, clock monotonic time.
- Migration tests for `canon.json` v2.0 and legacy character JSON.
- Extend coverage gate (currently 60%) with per-epic minimum for new packages; keep table-driven tests.
- `Makefile` target: `make test-dm` for the play subsystem.

**Effort**: S–M across epics.

---

## 4. New MCP tool surface (summary)

| Epic | Tools |
| --- | --- |
| E0 state | `live_state_get`, `live_state_patch`, `journal_append`, `journal_query` |
| E1 dice | `dice_roll`, `check_resolve`, `attack_resolve`, `save_resolve`, `roll_history` |
| E2 sheet | `sheet_get`, `sheet_validate`, `sheet_update`, `sheet_level_up`, `sheet_damage`, `sheet_heal`, `sheet_condition_add`, `sheet_condition_remove`, `sheet_exhaustion_set`, `sheet_rest`, `inventory_add`, `inventory_remove`, `inventory_transfer`, `inventory_equip`, `inventory_attune`, `inventory_consume`, `currency_apply`, `xp_award`, `spell_slot_use`, `spell_slot_restore`, `feature_use` |
| E3 canon | `lore_lookup`, `what_party_knows`, `reveal_clue`, `record_decision`, `record_entity_change`, `record_promise`, `record_time_pass`, `canon_check`, `narrative_audit`, `close_session` |
| E4 combat | `combat_start`, `combat_turn_next`, `combat_turn_end`, `combat_damage`, `combat_heal`, `combat_condition`, `combat_concentration_check`, `combat_death_save`, `combat_stabilize`, `combat_status`, `combat_end`, `encounter_check` |
| E5 voice | `dm_profile_set`, `dm_profile_get`, `scene_frame`, `npc_brief`, `recap`, `session_beat_plan`, `spotlight_next`, `repetition_check`, `safety_pause` |
| E6 integrity | `state_health`, `journal_export`, extended checkpoints |
| E7 runtime | `dm_resume` (or `dm_session_context(context:"hot")` + `journal_query`), optional `grimorio-table` CLI |

Legacy tools (`update_narrative_state`, `evaluate_consequences`, `generate_character`, `save_characters`) remain and wrap the new layers for compatibility.

---

## 5. Phased delivery

### Phase 0 — Foundations (must land before any session is "safe")
- Defect fixes D1–D4 (consequence persistence, character repo wiring, dead tool references in prompt, `dm_session_context` schema/payload) — each is a small independent PR
- E2 schema + validation + migration skeleton (`sheet_get`, `sheet_validate`, `sheet_update`, basic inventory/HP deltas)
- E0 live state + journal + atomic writes
- E1 `dice_roll` + `roll_history` (standalone, no sheet dependency)

### Phase 1 — Playable core (MVP for "jugar bien")
- E1 `check_resolve`, `attack_resolve`, `save_resolve`, `damage_apply` wired to sheets
- E2 rest, slots, XP/level-up, conditions, concentration
- E3 `lore_lookup`, `reveal_clue`, `record_decision`, `record_entity_change`, `canon_check`, `close_session`
- E4 minimal combat loop (`combat_start`, turn, damage, status, end)
- E0/E7 `dm_session_context` hot block + `dm_resume`
- Update `agents/grimorio-dm.md` to mandate tools for every numeric fact and replace "keep a mental note"

### Phase 2 — Accuracy and voice
- E3 `narrative_audit`, knowledge tiers, `record_promise`, timeline/`advance_time`, party-knowledge view
- E5 profiles, `scene_frame`, `npc_brief`, `recap`, `repetition_check`, voice casting persistence
- E6 checkpoints across state+journal, `state_health`

### Phase 3 — Comfort and table
- E7 cookbook for OpenCode Go model routing + budgets, agent config example, TTS integration with live state
- E5 beat plan, spotlight, safety pause
- E8 player views, live handouts, session artifacts, session zero flow
- Optional SQLite FTS index for lore/journal

### Phase 4 — Stretch
- `grimorio-table` CLI/TUI, multi-player seats, embeddings for lore retrieval, encounter auto-balance, import from Foundry/5eTools JSON

---

## 6. Risks and open questions

- **5e SRD coverage**: class tables, spells, and conditions need a complete-enough SRD subset in-repo; decide until which level and which classes for v1 (suggest SRD 5e 12 classes levels 1–5 first, extend later).
- **Canonical data duplication**: `canon.json` vs markdown chapters vs journal. Rule: canon and journal are authoritative; narration and PDF are views. Document in `docs/campaign-consistency.md`.
- **Schema migrations** across 5 existing campaigns (files currently at v2.0 with partially filled data).
- **Model tool-calling quality** on OpenCode Go models for 20+ new tools: prefer fewer, coarser tools for bookkeeping and keep schemas tiny; measure tool-call error rates in the golden harness.
- **Hidden information**: never rely on prompt instructions to hide enemy HP from players; player tools must filter server-side.
- **Dice mode MIXED** semantics need a product decision (currently AUTO/MANUAL only in the agent prompt).
- **Cost**: OpenCode Go per-model caps may throttle long sessions; the hot-context split and cheap bookkeeping model are the mitigation, not a guarantee.

---

## 7. Suggested first work units (PR-sized slices)

1. `internal/dice` package + `dice_roll`/`roll_history` tools + tests.
2. Character sheet schema v3 + migration + `sheet_get`/`sheet_validate` + class/race tables for levels 1–5.
3. Live state + journal package + atomic repository writes + `live_state_get`/`live_state_patch`/`journal_append`.
4. Sheet mutation tools (HP, conditions, inventory, currency, XP, rest, slots).
5. Combat state tools wired to dice + sheets.
6. Canon runtime (`lore_lookup`, `record_decision`, `reveal_clue`, `canon_check`, `close_session`).
7. DM agent prompt rewrite to use the new contract + `dm_session_context` hot context.
8. Expression profile, scene/npc helpers, repetition check.
9. OpenCode Go cookbook + agent config example + resume flow.
10. Checkpoints/state_health, migrations, golden-session harness.

Each slice updates `agents/grimorio-dm.md` or docs as needed so prompt and tools never drift.
