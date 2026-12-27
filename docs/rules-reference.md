# Rules & Optional Rules Reference (Grimorio)

This document maps the mechanics implemented by Grimorio's play engine on top
of the **SRD 5.2.1 / SRD 5.1** rules (<https://dndbeyond.com/srd>, CC-BY-4.0)
and Grimorio's original optional table rules. All wording in this reference is
original project text.

Attribution — SRD 5.2.1:

This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.

Attribution — SRD 5.1 dataset:

This work includes material taken from the System Reference Document 5.1 ("SRD 5.1") by Wizards of the Coast LLC and available at https://dnd.wizards.com/resources/systems-reference-document. The SRD 5.1 is licensed under the Creative Commons Attribution 4.0 International License available at https://creativecommons.org/licenses/by/4.0/legalcode.

## Implemented with server-side tools

| Mechanic | Baseline | Tool | Notes |
| --- | --- | --- | --- |
| Ability/skill checks and contests | SRD 5.1/5.2.1 + Grimorio optional rules | `check_resolve` | Sheet modifiers, proficiency, advantage/disadvantage, optional inspiration |
| Attack rolls, damage and critical hits | SRD 5.1/5.2.1 | `attack_resolve` | Crit doubles dice; `apply=true` damages the target |
| Saving throws | SRD 5.1/5.2.1 | `save_resolve` | Per-target modifiers; inspiration per target |
| Advantage / disadvantage | SRD 5.1/5.2.1 | all resolution tools | Sources cancel out; never stack |
| Inspiration | SRD 5.1/5.2.1 | `inspiration_award`, `inspiration: true` | Hold one at a time; grants advantage |
| Conditions and exhaustion | SRD 5.1/5.2.1 | `rule_lookup`, `sheet_condition_add/remove`, `sheet_exhaustion_set` | Original mechanical summaries |
| Combat actions | SRD 5.1/5.2.1 | `rule_lookup` | Attack, Dash, Dodge, Help, Ready, Grapple, Shove and more |
| Death saving throws and stabilization | SRD 5.1/5.2.1 | `combat_death_save`, `sheet_death_save`, `combat_stabilize` | Nat 20 restores 1 HP; nat 1 adds two failures; 3/3 resolves |
| Concentration checks | SRD 5.1/5.2.1 | automatic in `sheet_damage` / `combat_damage` | DC max(10, half damage); optional auto-roll |
| Rests, hit dice, slots and features | SRD 5.1/5.2.1 | `sheet_rest`, `spell_slot_use`, `feature_use` | Short-rest pact magic and short-recharge features; long rest reset |
| Cover, surprise and flanking | SRD 5.1/5.2.1 + Grimorio optional rule | `attack_resolve`, `combat_start` | Cover +2/+5 AC; flanking advantage; surprise skips round 1 |
| Resistances, vulnerabilities, immunities | SRD 5.1/5.2.1 | `combat_start`, `combat_damage` | Halve, double or negate typed damage |
| Multiattack / Extra Attack | SRD 5.1/5.2.1 | `combat_multiattack` | Repeated attacks with per-attack results |
| Opportunity attacks / reactions | SRD 5.1/5.2.1 | `combat_opportunity_attack` | Uses the reaction; resets at the start of the turn |
| Condition durations | SRD 5.1/5.2.1 | `combat_condition_add(rounds)`, `sheet_condition_add(rounds)` | Expire on round rollover |
| Encounter difficulty and XP budgets | Grimorio encounter table | `encounter_check` | XP thresholds by level, group-size multipliers, party adjustment, adventuring-day budget |
| Morale | Grimorio optional rule | `combat_morale_check` | DC 10 Wisdom save; flee or surrender |
| Afflictions (short/long/indefinite) | Grimorio optional tables | `madness_roll` | Original d100 tables; optional condition on target |
| Weather | Grimorio optional table | `weather_roll`, `travel_day` | Temperature, wind, precipitation; integrates with travel |
| Time, travel and downtime | Grimorio optional rules + SRD 5.1/5.2.1 | `time_advance`, `travel_day`, `downtime` | In-world clock, pace/terrain miles, navigation checks, exposure saves, downtime outcomes |
| Renown | Grimorio optional rule | `renown_update` | Per-character renown by faction |
| Random encounters | Grimorio optional tables | `random_encounter` | Environment tables evaluated with `encounter_check` |
| Chases | Grimorio optional rules | `chase_start`, `chase_round`, `chase_end`, `chase_complication` | Original complication tables; distance, escape and catch state machine |
| XP and level advancement | SRD 5.1/5.2.1 | `xp_award`, `sheet_level_up`, `milestone_level_up`, `subclass_select`, `prepare_spells` | Auto-level, milestone advancement, features, slots, spells, ASI, subclass at level 3 |
| Feats | SRD 5.2.1 | `feat_lookup`, `feat_select` | 17 SRD 5.2.1 feats; consumes a pending ASI |
| Multiclassing | SRD 5.1/5.2.1 | `multiclass_add` | Class levels, HP, features, spells, combined slots; pact magic separate |
| Spell conditions, projectiles, ritual, components | SRD 5.1/5.2.1 | `cast_spell` | Auto-hit projectiles, spell attacks, condition application, self conditions, prepared validation, material check, ritual casting |
| Equipment, magic items and economy | SRD 5.1/5.2.1 catalog + Grimorio economy | `item_lookup`, `shop_buy`, `shop_sell`, `loot_distribute` | 237 magic items, weapons and armor; coin conversion; half-price sale; party loot split |
| Spell casting end-to-end | SRD 5.1/5.2.1 | `cast_spell`, `spell_add` | Slot/pact use, concentration, attack/save resolution, damage/healing, upcast scaling |
| Condition side effects | SRD 5.1/5.2.1 | automatic in `check_resolve`, `attack_resolve`, `save_resolve` | Advantage/disadvantage, auto-fail saves, melee crits, exhaustion |
| Classes, spells, homebrew validation | SRD 5.1/5.2.1 + Grimorio balance rules | `create_character_lore`, `sheet_level_up`, `homebrew_validate` | Complete SRD spell lists; balance, provenance and compliance checks |

## Original optional rules (manual / DM discretion)

- Lingering injuries and massive damage: resolve manually with `dice_roll` and
  apply conditions/exhaustion with `sheet_*` tools.
- Hero points and plot points: optional narrative pacing tools.
- Rest variants (epic heroism, gritty realism), healing surges, slow natural healing.
- Piety ranks and faction-level reputation: use `update_faction_reputation`,
  `relationship_update` and `renown_update`.
- Strongholds and detailed crafting/shopping expansions beyond the embedded catalog.
- Firearms, explosives and siege equipment.
- Random dungeon generation, traps and tricks tables: use `generate_random_tables`
  or the adventure tools.

## Embedded SRD dataset

`internal/rules5e/data/` embeds content adapted from the SRD 5.1 dataset via the
Open5e SRD export (SRD 5.1, CC-BY-4.0) and the SRD 5.2.1 feat catalog:

- **319 spells** (levels 0–9) with school, class lists, casting time, range,
  components, material, duration, concentration/ritual flags, description and upcast text.
- **12 classes** with description, hit die, HP progression, proficiencies,
  saving throws, skill choices, starting equipment, level table and subclass.
- **237 magic items, 37 weapons and 15 armor** in `srd_items.json`.
- **17 feats** from SRD 5.2.1 in `feats.json`.

Local modifications: renamed protected item names to `Mysterious Deck` and
`Dragon Orb`, removed named lore examples, and stripped unlicensed class/spell
entries. Both SRD 5.2.1 and SRD 5.1 attribution statements are required in exports.

Tools: `cast_spell`, `prepare_spells`, `subclass_select`, `spell_add`,
`session_briefing`, `spell_lookup`, `class_info`, `generate_spell`,
`generate_class`, `generate_creature`, `generate_weapon`, `generate_armor`,
`generate_item`, `generate_feat`, `generate_background`, `generate_homebrew_pack`,
`homebrew_list`, `homebrew_validate` and `compliance_check`.

Persisted homebrew lives in `~/campaigns/<campaign>/homebrew/` (`spells.json`,
`classes.json`, `creatures.json`, `weapons.json`, `armor.json`, `items.json`,
`feats.json`, `backgrounds.json`);
generated classes are re-registered at server start (`LoadAll`).

## How the DM agent knows about them

`agents/grimorio-dm.md` documents every tool above in its "Live Play State
System" and "Rules & optional rules reference" sections. A test in
`agents/grimorio-dm_test.go` asserts that all critical live-play and optional
rules/SRD tool names appear in the installed prompt, so a prompt regression
cannot silently hide a tool from the DM.

## Lore index, canon checks and session summaries

- `lore_reindex` builds a local index over campaign markdown (chapters, NPCs,
  quests, bestiary, lore) and `lore_lookup` searches it alongside canon entities.
- `canon_check` flags dead, missing and transformed entities plus key-item
  holder contradictions.
- `session_summarize` builds a deterministic session summary from decisions,
  clues and journal events and stores it in the session log.
