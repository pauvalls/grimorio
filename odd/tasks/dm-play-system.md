# ODD Task — DM Play System (live state, sheets, dice, combat, lore, level-up)

## Objective
Implement the playable DM layer described in `docs/dm-play-roadmap.md`: code-driven dice, living
character sheets with maintenance (HP, conditions, inventory, currency, slots, XP, level-up with
features and spells), live campaign state + journal, combat runtime, canon/decision accuracy,
NPC lifecycle & relationships, character creation with lore, DM profile, and the supporting MCP
tools wired into the server.

## Scope
- New packages: `internal/dice`, `internal/rules5e`, `internal/play`
- Domain extensions: `Character` sheet fields, `NarrativeContext` extra fields
- Services: sheet, combat, lore, profile, character-lore; fixes D1–D4
- Handlers: play tools + MCP registration in `internal/mcp/server.go`
- Prompt + docs updates (`agents/grimorio-dm.md`, `docs/opencode-go-dm.md`)

## Tasks
- [x] T1 — `internal/dice`: notation parser/evaluator, seeded + crypto RNG, advantage/disadvantage, crit/fumble (tests in `dice_test.go`)
- [x] T2 — `internal/rules5e`: class tables (hit die, saves, slots, pact magic, cantrips, spells known/prepared, features per level, ASI levels, XP thresholds, curated spell lists) (tests in `rules_test.go`)
- [x] T3 — Domain: extend `Character` (conditions, exhaustion, hit dice, death saves, slots, pact magic, currency, XP, ASI pending, item/feature fields); extend `NarrativeContext` (pc_status, current_location, pending_effects, loot, dm_notes)
- [x] T4 — `internal/play`: live state store (`state/live.json`) + append-only journal (`state/events.jsonl`), atomic writes, revision checks (tests in `store_test.go`)
- [x] T5 — `SheetService`: damage/heal/conditions/rest/inventory/currency/XP/level-up (grants features, spells, slots, ASI), slot/feature use, validation
- [x] T6 — `CombatService`: start (initiative), turn cycle, damage/heal/conditions, status (DM/player view), end with XP/loot; PC sheet sync
- [x] T7 — `LoreService` + `ProfileService` + `CharacterLoreService`: lore lookup, reveal clue, record decision/entity change, canon check, recap, NPC state with permanent death, PC↔NPC relationships (friend/romance/rival...), lore-aware PC creation integrated into canon + journal, DM profile
- [x] T8 — MCP handlers + registration for all new tools; fixes D1 (consequence persist + save), D2 (character repo wiring), D3 (list_checkpoints/get_audit_log/rollback_to_session registered), D4 (dm_session_context compression args + payload fields)
- [x] T9 — Prompt/docs updates (`agents/grimorio-dm.md` live play section + dead tool fixes) and OpenCode Go cookbook (`docs/opencode-go-dm.md`)
- [x] T10 — Tests + build verification
- [x] T11 — Expression layer: `scene_frame`, `npc_brief` (player view hides secrets), `repetition_check` (shingles + banned phrases), `spotlight_next` (journal rotation), `session_beat_plan`
- [x] T12 — Combat extras: `sheet_death_save`/`combat_death_save` (nat 20/1, 3 successes/failures), `combat_stabilize`, automatic concentration checks on PC damage in combat, `encounter_check` (Grimorio encounter XP budgets + multipliers)
- [x] T13 — E6/E8: `state_health`, `journal_export` (md/json), live-state checkpoints (`live_checkpoint_save/list/restore`, journal truncation by cursor), player-facing views (`player_sheet_get`, `player_party_status`), `live_handout`, `session_artifacts`
- [x] T14 — Spells levels 4–9 curated for full casters and 4–5 for half/pact casters
- [x] T15 — Grimorio optional table rules + SRD quick reference (original wording): `inspiration_award` + `inspiration` on check/attack/save, `combat_morale_check`, `madness_roll`, `weather_roll`, `chase_complication`, `rule_lookup` (15 SRD 5e conditions + combat actions + core concepts), party-size encounter multipliers + adventuring-day budget, prompt test proving the DM agent documents every play tool
- [x] T17 — `cast_spell` end-to-end: parses spell prose (`AnalyzeSpell`), spends slot/pact, sets/replaces concentration, resolves attack vs AC or save vs DC, rolls/applies damage or healing to combatants/sheets, upcast & cantrip scaling, journals `spell_cast`
- [x] T18 — Automatic SRD 5e condition effects in `check_resolve`, `attack_resolve` (`melee` auto-crit), `save_resolve` (auto-fail saves) with `condition_effects` output; exhaustion 1/3/5; combatant conditions supported
- [x] T19 — `subclass_select` (SRD archetype or homebrew, options listing, feature at level 3, auto-grant at level-up, `subclass` in create_character_lore) and `prepare_spells` (prepared flag, limit + known-spell validation)
- [x] T20 — `session_briefing`: compact hot-context digest (session/scene/clocks/combat/party/quests/pending effects/last recap/recent events, no secrets, size checked)
- [x] T21 — Golden session E2E test (`internal/mcp/golden_session_test.go`) driving the real compiled MCP binary over stdio JSON-RPC: campaign → lore character → subclass → spell lookup/add → live state → conditions → checks → combat → cast_spell → combat_end XP/auto-level → decision/clue → briefing → state_health → checkpoint → artifacts/journal
- [x] T16 — Complete SRD classes & spells (embedded open5e 5e-srd dataset: 319 spells levels 0-9 with full descriptions/upcast/class lists, 12 complete classes with description/table/proficiencies/subclass) → `class_info`, `spell_lookup`, full spell lists for level-up; homebrew generators `generate_spell` (optional rules spell damage balance, persisted in homebrew/spells.json), `generate_class` (complete level 1-20 class with subclass and feature table, persisted + registered in rules5e so `create_character_lore`/`sheet_level_up` work), `homebrew_list`, `spell_add`
- [x] T22 — Spell resolution upgrades: non-numeric conditions/statuses (`SpellCondition` overrides for Hold Person, Web, Sleep, Bless, Bane, Shield, Fly, Invisibility...), auto-hit and attack projectiles (Magic Missile, Scorching Ray, Eldritch Blast), Prepared validation, material/focus validation (`has_material` override), ritual casting (+10 min, no slot), target/self condition application (`applyCondition`), upcast/cantrip scaling; tests in `spell_service`/`play_system_test.go`
- [x] T23 — Tactical combat: resistances/vulnerabilities/immunities, multiattack (`combat_multiattack`, `PerformAttacks`), opportunity attacks/reactions (`combat_opportunity_attack`, `ReactionsUsed` reset on turn), surprise (skip round 1), timed condition durations expiring on round rollover, cover (+2/+5/total) and flanking in `attack_resolve`, condition effects in spell attacks/saves
- [x] T24 — SRD item economy: embedded `srd_items.json` (237 magic items, 37 weapons, 18 armor) + `feats.json` (29 feats), `item_lookup`, `shop_buy`, `shop_sell`, `loot_distribute`, coin conversion, weight parsing, catalog price parsing; `feat_lookup`/`feat_select`; handlers in `content.go`
- [x] T25 — Progression: feats consume pending ASI, `multiclass_add` (class levels, HP, features, spells, combined multiclass slots, pact magic separate), `milestone_level_up` (character or party), `homebrew_validate` (optional rules balance + completeness checks)
- [x] T26 — World/time: `time_advance` (in-world clock in live state), `travel_day` (weather, pace/terrain, navigation, extreme-temperature exhaustion), `renown_update`, `downtime`, full chase state machine (`chase_start`/`chase_round`/`chase_end`), `random_encounter` linked to `encounter_check`
- [x] T27 — Campaign memory: indexed markdown lore (`lore_reindex`, `lore_lookup` document hits), richer `canon_check` (dead/missing/transformed + key-item holder contradictions), `session_summarize` auto summary stored in session log
- [x] T28 — Docs/prompt: accurate tool count in `docs/features/mcp-tools.md` (170+), new mechanics in `docs/rules-reference.md` and `agents/grimorio-dm.md`; agent prompt test covers all new tools; CI already runs `-race` on all internal/root packages including new packages (verified locally)

## Verification
- `go test ./... -count=1 -timeout 540s` → ALL packages pass (root, agents, cmd/*, internal/compiler, internal/dice, internal/play, internal/rules5e, internal/services, internal/mcp, internal/mcp/handlers, internal/services/e2e, scripts, ...)
- `go test -race ./internal/dice ./internal/rules5e ./internal/play ./internal/services ./internal/mcp/... -count=1 -timeout 540s` → all pass (CI `test` job runs `-race` over all non-cmd packages)
- `go build ./...` → OK
- `go test ./internal/dice ./internal/rules5e ./internal/play ./internal/mcp ./internal/mcp/handlers ./internal/services -count=1` → all packages pass
  (services includes `internal/services/play_system_test.go`; handlers includes `internal/mcp/handlers/play_test.go`)
- Targeted feature tests: level-up grants features/spells/slots + ASI pending/applied, damage/temp HP/unconscious/rest, inventory/attunement/currency/XP auto-level, combat full cycle + player view + XP, lore decisions/clues, NPC permanent death + canon_check + forced revive, romance relationship, lore-aware character creation canon integration.
- Fixed a deadlock found in testing: combat sheet sync used to call journal while holding the live-state lock; sheet mutations now run outside `Store.UpdateState`.

- Embedded SRD data in `internal/rules5e/data/srd_spells.json` (319 spells) and `srd_classes.json` (12 classes, 1 SRD subclass each), sourced from Open5e `5e-srd` (SRD 5.1 OGL).
- Full suite includes `internal/mcp` golden session (real binary over stdio) and targeted tests for spell analysis, cast_spell, condition effects, subclass/prepare, session briefing.
- Added `agents/grimorio-dm_test.go::TestDMAgentDocumentsLivePlayAndoptional rulesTools` (asserts every play/optional rules/SRD tool name appears in the DM prompt) and docs/rules-reference.md.

## Known follow-ups
- `generate_dynamic_area` and `run_campaign_health` references were replaced in the prompt with `journal_append`/`campaign_health_dashboard`; the unregistered handlers still exist in code.
- Dice mode MIXED/DM-rolled-hidden policy still relies on `visibility` args.
- Existing legacy campaign character files with empty class cannot level up until `sheet_update` sets class.
