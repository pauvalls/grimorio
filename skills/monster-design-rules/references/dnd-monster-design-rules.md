# Grimorio — SRD-Compatible Monster Design Guide

> **Purpose**: original design guidance for the `grimorio` engine to build
> balanced monsters with SRD 5.2.1-compatible stat blocks.
>
> **Audience**: developers, agents and prompts. Not a player-facing manual.

## 0. Sources and legal policy

| Source | License | Used for |
|---|---|---|
| **SRD 5.2.1** — <https://dndbeyond.com/srd> | CC-BY-4.0 | Stat-block structure, combat rules, conditions, actions and creature types |
| **Grimorio design math** | Original | CR/HP/AC/DPR/DC balance tables and feature modifiers implemented in `internal/monster/rules` |

This document is original prose written for Grimorio. It does not reproduce
text from commercial rulebooks and references no local book copies. All
creatures generated with these rules must be original homebrew or SRD 5.2.1
content.

Attribution — SRD 5.2.1:

This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.

Attribution — SRD 5.1 dataset:

This work includes material taken from the System Reference Document 5.1 ("SRD 5.1") by Wizards of the Coast LLC and available at https://dnd.wizards.com/resources/systems-reference-document. The SRD 5.1 is licensed under the Creative Commons Attribution 4.0 International License available at https://creativecommons.org/licenses/by/4.0/legalcode.

---

## 1. Stat Block Structure (SRD-compatible)

Use these sections in order; omit any section that has no content.

| # | Section | Content |
|---|---|---|
| 1 | Name and details | Name, size, creature type, alignment |
| 2 | Combat highlights | AC, HP, Speed, Initiative |
| 3 | Ability scores | STR/DEX/CON/INT/WIS/CHA with modifiers and saves |
| 4 | Other details | Senses, Languages, CR (plus optional skills/defenses/gear) |
| 5 | Traits | Passive or conditional features |
| 6 | Actions | Attacks and active abilities (include Multiattack when CR ≥ 1) |
| 7 | Bonus Actions | Only when the creature has them |
| 8 | Reactions | Only when the creature has them |
| 9 | Legendary Actions | Only for creatures that use them (typically CR ≥ 5) |

Notation conventions (original style):

- Type line: `*Size type, alignment*` directly under the name.
- Core stats: `**Armor Class** 15 (natural armor)`, `**Hit Points** 45 (6d10 + 12)`, `**Speed** 30 ft.`
- Challenge line: `**Challenge** 2 (450 XP; PB +2)`.
- Attack line: `**Claw.** *Melee Attack Roll:* +5, reach 5 ft. Hit: 8 (1d8 + 4) slashing damage.`
- Save/Special line: `**Save DC 13**` or `**DC 13 Constitution Saving Throw:** ...`.
- Use either a flat average or dice for damage, not both in the same entry.
- Never write "None"; omit empty sections entirely.

---

## 2. Challenge Rating Tables (Grimorio balance math)

### 2.1 CR to XP and Proficiency Bonus

| CR | XP | PB |
|:---:|:---:|:--:|
| 0 | 10 | +2 |
| 1/8 | 25 | +2 |
| 1/4 | 50 | +2 |
| 1/2 | 100 | +2 |
| 1 | 200 | +2 |
| 2 | 450 | +2 |
| 3 | 700 | +2 |
| 4 | 1,100 | +2 |
| 5 | 1,800 | +3 |
| 6 | 2,300 | +3 |
| 7 | 2,900 | +3 |
| 8 | 3,900 | +3 |
| 9 | 5,000 | +4 |
| 10 | 5,900 | +4 |
| 11 | 7,200 | +4 |
| 12 | 8,400 | +4 |
| 13 | 10,000 | +5 |
| 14 | 11,500 | +5 |
| 15 | 13,000 | +5 |
| 16 | 15,000 | +5 |
| 17 | 18,000 | +6 |
| 18 | 20,000 | +6 |
| 19 | 22,000 | +6 |
| 20 | 25,000 | +6 |
| 21 | 33,000 | +7 |
| 22 | 41,000 | +7 |
| 23 | 50,000 | +7 |
| 24 | 62,000 | +7 |
| 25 | 75,000 | +8 |
| 26 | 90,000 | +8 |
| 27 | 105,000 | +8 |
| 28 | 120,000 | +8 |
| 29 | 135,000 | +9 |
| 30 | 155,000 | +9 |

### 2.2 Target stats by CR (compact bands)

The authoritative ranges live in `internal/monster/rules.GetStatsForCR`.
Summary for design:

- A CR X creature's effective HP, AC, attack bonus, save DC and damage per
  round should sit inside the band returned for that CR.
- Tolerance for validation is ±2 AC and ±10% HP; DPR/attack/DC should stay in
  the same CR band.
- Adjust effective HP for resistances/immunities to common damage types and
  adjust effective AC for flying ranged creatures at low CR and for creatures
  with multiple saving-throw proficiencies, using the helpers in
  `internal/monster/rules` rather than hand-waving.

### 2.3 Hit Dice by Size

| Size | Hit Die |
|:---:|:---:|
| Tiny | d4 |
| Small | d6 |
| Medium | d8 |
| Large | d10 |
| Huge | d12 |
| Gargantuan | d20 |

---

## 3. CR Calculation

1. **Defensive CR** from effective HP (band lookup); adjust by ±1 when AC is at
   least 2 above/below the band's expected AC.
2. **Offensive CR** from effective damage per round; adjust by ±1 when attack
   bonus or save DC is at least 2 above/below the band expectation.
3. **Final CR** = average of defensive and offensive CR, snapped to a valid CR
   value.
4. Re-check after adding traits/actions; every creature must land in its band.

The public helpers are `DefensiveCR`, `OffensiveCR`, `FinalCR`,
`EffectiveHP`, `FlyingBonusAC`, `STBonusACAdj` and `GetStatsForCR`.

### 3.1 Feature modifiers

Feature effects (for example Pack Tactics, Magic Resistance, Legendary
Resistance, Undead Fortitude) are represented in
`internal/monster/rules.FeatureFor` as signed adjustments to effective AC, HP,
attack bonus, damage or save DC. These values are Grimorio's original balance
model; use the helper instead of editing a stat block by feel.

---

## 4. Creature Types and Damage Types

- Creature types (14): aberration, beast, celestial, construct, dragon,
  elemental, fey, fiend, giant, humanoid, monstrosity, ooze, plant, undead.
- Damage types (13): acid, bludgeoning, cold, fire, force, lightning,
  necrotic, piercing, poison, psychic, radiant, slashing, thunder.
- Alignment: lawful/neutral/chaotic combined with good/neutral/evil, plus
  unaligned for creatures without a moral compass.

---

## 5. Tactics and Encounter Design

- Give each creature at least one tactical choice beyond "attack" (movement,
  control, defensive reaction, alternate target).
- Pair glass cannons with a front line; give controllers lower direct damage.
- Build encounters from the XP budget table in
  `internal/services/encounter_builder.go`; multiply total XP for group size
  with Grimorio's original multiplier table.
- Provide at least two non-combat resolutions (stealth, negotiation,
  environment) for every planned encounter.

---

## 6. Validation Fixtures

For every CR band (0, 1/4, 1, 5, 10, 17, 24, 30) the engine should regenerate a
monster from a spec and confirm HP/AC/DPR/DC/attack fall inside the band with
±10% tolerance on HP and ±2 on AC. Tests live under `internal/monster/rules`.

---

## 7. Change Control

- Keep this file and `skills/monster-design-rules/references/dnd-monster-design-rules.md`
  byte-identical (guarded by a test).
- Any new embedded SRD data requires its attribution in `NOTICE` and
  `internal/compliance`.
- Every generated creature must pass `compliance_check` before export.
