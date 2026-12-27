# DMG & PHB Mechanics Reference (Grimorio)

This document maps the mechanics that Grimorio's play engine implements on top
of the SRD 5.2.1 rules (<https://dndbeyond.com/srd>, CC-BY-4.0), including
original optional rules compatible with fifth edition, and notes which ones
remain manual table rulings.

Attribution: This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.

## Implemented with server-side tools

| Mechanic | Source | Tool | Notes |
| --- | --- | --- | --- |
| Ability/skill checks, contests via DC | PHB Ch. 7 / DMG Ch. 8 | `check_resolve` | Uses sheet modifiers, proficiency, advantage/disadvantage, optional inspiration |
| Attack rolls + damage + crits | PHB Ch. 9 | `attack_resolve` | Crit doubles dice; `apply=true` damages combat target |
| Saving throws (single/multi target) | PHB Ch. 9 | `save_resolve` | Per-target sheet modifiers; inspiration per target |
| Advantage / disadvantage | PHB Ch. 7 | all resolution tools | Cancel out; never stack |
| Inspiration | PHB Ch. 4 / DMG p. 239 | `inspiration_award`, `inspiration: true` params | Max one at a time; grants advantage (or cancels disadvantage) |
| Conditions (15 PHB conditions + exhaustion) | PHB Appendix A | `rule_lookup`, `sheet_condition_add/remove`, `sheet_exhaustion_set` | `rule_lookup` returns the full mechanical effects |
| Combat actions (Attack, Dash, Dodge, Help, Ready, Grapple, Shove...) | PHB Ch. 9 | `rule_lookup` | Quick reference for the DM; resolution via `check_resolve` / `attack_resolve` |
| Death saving throws | PHB Ch. 9 | `combat_death_save` / `sheet_death_save` | Nat 20 regains 1 HP; nat 1 = two failures; 3/3 resolves |
| Stabilizing | PHB Ch. 9 | `combat_stabilize` | Stable but unconscious |
| Concentration checks | PHB Ch. 10 | automatic in `sheet_damage` / `combat_damage` | DC max(10, half damage); optional auto-roll |
| Short/long rest, hit dice, slots, features | PHB Ch. 8 | `sheet_rest`, `spell_slot_use`, `feature_use` | Short rest pact magic + short-recharge features; long rest full reset |
| Cover / surprise / flanking | PHB Ch. 7–9 | `attack_resolve` (`cover`, `flanking`), `combat_start` (`surprised`) | Cover adds +2/+5 AC or blocks hits; flanking grants advantage; surprised combatants skip round 1 |
| Resistances / vulnerabilities / immunities | PHB Ch. 9 | `combat_start` fields, `combat_damage` | Halve, double, or negate typed damage |
| Multiattack / Extra Attack | PHB Ch. 9 / MM | `combat_multiattack` | Repeated attacks with per-attack crit/hit/damage and condition effects |
| Opportunity attacks / reactions | PHB Ch. 9 | `combat_opportunity_attack` | Uses the attacker's reaction until its next turn; resets on turn start |
| Condition durations | PHB Appendix A | `combat_condition_add(rounds)`, `sheet_condition_add(rounds)` | Expire automatically on round rollover |
| Encounter difficulty & XP budgets | DMG Ch. 3 (p. 82–84) | `encounter_check` | XP thresholds by level, monster count multipliers, small/large party adjustment, adventuring day XP |
| Morale | DMG p. 273 | `combat_morale_check` | DC 10 Wisdom save; flee/surrender condition |
| Madness (short/long/indefinite) | DMG p. 258–260 | `madness_roll` | d100 tables; optional condition on target |
| Weather | DMG p. 109–110 | `weather_roll`, `travel_day` | Temperature, wind, precipitation; overland travel integrates weather/navigation/exhaustion |
| Time, travel & downtime | DMG Ch. 5–6 / PHB Ch. 8 | `time_advance`, `travel_day`, `downtime` | In-world clock, pace/terrain miles, navigation checks, extreme-temperature CON saves, downtime activities |
| Renown | DMG p. 22–23 | `renown_update` | Per-character renown by faction |
| Random encounters | DMG Ch. 3 / Appendix A | `random_encounter` | Environment tables (forest, dungeon, urban, wilderness, swamp, mountain) evaluated with `encounter_check` |
| Chases | DMG p. 252–254 | `chase_start`, `chase_round`, `chase_end`, `chase_complication` | Full chase state machine with distance, complications, escape/catch |
| XP / level advancement | PHB Ch. 1 / DMG p. 260 | `xp_award`, `sheet_level_up`, `milestone_level_up`, `subclass_select`, `prepare_spells` | Auto-level option; milestone advancement; grants HP, features, slots, spells, ASI; subclass feature at level 3; prepared limit validation |
| Feats | PHB Ch. 6 | `feat_lookup`, `feat_select` | 29 SRD feats; consumes a pending ASI |
| Multiclassing | PHB Ch. 6 | `multiclass_add` | Class levels, HP, features, spells, combined slots; pact magic separate |
| Spell conditions, projectiles, ritual, material/focus | PHB Ch. 10–11 | `cast_spell` | Auto-hit projectiles (Magic Missile), spell attacks (Scorching Ray), condition application (Hold Person, Web...), self conditions (Shield), Prepared validation, material/focus check (`has_material` override), ritual casts (+10 min, no slot) |
| Equipment, magic items & economy | PHB Ch. 5–8 / DMG Ch. 7 | `item_lookup`, `shop_buy`, `shop_sell`, `loot_distribute` | 237 magic items + weapons/armor with prices; coin conversion; half-price sale; party loot split |
| Spell casting end-to-end | PHB Ch. 10–11 | `cast_spell`, `spell_add` | Slot/pact use, concentration, attack vs AC, save vs DC, damage/healing, upcast & cantrip scaling from parsed spell text |
| Condition side effects | PHB Appendix A | automatic in `check_resolve`, `attack_resolve`, `save_resolve` | Advantage/disadvantage, auto-fail saves, auto-crit melee (paralyzed/unconscious), exhaustion |
| Classes, spells, feats, homebrew validation | PHB Ch. 3–11 | `create_character_lore`, `sheet_level_up`, `homebrew_validate` | Curated SRD spell lists up to spell level 9; DMG balance/completeness checks for homebrew |

## Optional / manual rules (DM discretion, not automated)

- Lingering injuries (DMG p. 272) and massive damage (DMG p. 273): roll manually
  with `dice_roll` and apply conditions/exhaustion with `sheet_*` tools.
- Hero points (DMG p. 269) and plot points (DMG p. 267).
- Rest variants (epic heroism, gritty realism), healing surges, slow natural healing.
- Piety ranks (DMG p. 22–23) and faction-level reputation: use `update_faction_reputation`
  plus `relationship_update`; per-character standing uses `renown_update`.
- Strongholds and detailed crafting/shopping catalogs beyond the SRD catalog (DMG Ch. 6).
- Firearms/explosives (DMG p. 268) and siege equipment.
- Random dungeon generation / traps / tricks tables (DMG Appendix A) — use
  `generate_random_tables` or the adventure tools.

## Complete SRD classes & spells (embedded, open-source adapted)

The `internal/rules5e/data/` package embeds the complete 5e SRD dataset adapted from the
SRD 5.1/5.2.1 dataset adapted via the Open5e API (`wotc-srd` document; SRD 5.1, CC-BY-4.0):

- **319 spells** (levels 0–9) with school, class lists, casting time, range, components,
  material, duration, concentration/ritual flags, full description and upcast text.
- **12 classes** with full SRD description, hit die, HP progression, armor/weapon/tool
  proficiencies, saving throws, skill choices, starting equipment, full level table and the
  SRD subclass (`class_info` returns all of it).

Tools: `cast_spell`, `prepare_spells`, `subclass_select`, `spell_add`, `session_briefing`, `spell_lookup` (search/filter all SRD spells + campaign homebrew), `class_info`
(complete class or index), `generate_spell` (DMG Spell Damage table balanced homebrew spell),
`generate_class` (complete level 1–20 class generated from role/theme/magic with subclass and
feature table, registered in `rules5e` for `create_character_lore`/`sheet_level_up`),
`homebrew_list`, `spell_add`.

Persisted homebrew lives in `~/campaigns/<campaign>/homebrew/spells.json` and
`classes.json`; generated classes are re-registered at server start (`LoadAll`).

## How the DM agent knows about them

`agents/grimorio-dm.md` documents every tool above in its "Live Play State
System" and "DMG optional rules & PHB quick reference" sections. A test in
`agents/grimorio-dm_test.go` asserts that all critical live-play and DMG/PHB
tool names appear in the installed prompt, so a prompt regression cannot
silently hide a tool from the DM.

## Lore index, canon checks & session summaries

- `lore_reindex` builds a local index over campaign markdown (chapters, NPCs, quests,
  bestiary, lore) and `lore_lookup` searches it alongside canon entities (lazy-built
  on first use).
- `canon_check` flags dead, missing and transformed entities plus key-item holder
  contradictions.
- `session_summarize` builds a deterministic session summary from decisions, clues and
  journal events and stores it in the session log (`apply=true`).
