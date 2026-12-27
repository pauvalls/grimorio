---
name: monster-design-rules
description: Grimorio SRD-compatible monster design guide — CR calculation, stat block format, modifiers. Use when generating, validating or auditing monsters, or designing CR-balanced encounters.
metadata:
  source: docs/dnd-monster-design-rules.md
  primary_source: Grimorio design guide (SRD 5.2.1-compatible)
---

# Monster Design Rules (SRD-Compatible)

> **Source of truth**: `docs/dnd-monster-design-rules.md`. This skill is the
> actionable index; the document has the full reference.

## When to use

- Generating a new original monster with correct CR / VD
- Validating an existing stat block
- Auditing a campaign bestiary
- Designing CR-balanced encounters
- Writing stat blocks in the SRD 5.2.1 format

## Legal policy

Use only SRD 5.2.1 content or original homebrew. Never copy protected creature
names, settings, adventure names or text from commercial rulebooks. Generated
creatures are original content marked `source: original-homebrew` and must pass
`compliance_check`.

## Available MCP tools (use these — do not write your own)

- `validate_monster` — validate a single monster (by name or markdown)
- `suggest_monster_cr` — given a target CR, return a stat block skeleton
- `audit_monster_cr` — audit an entire campaign's bestiary
- `generate_creature` — generate and persist an original CR-balanced creature
- `compliance_check` — final SRD legal compliance gate

## Core algorithm (Defensive / Offensive / Final CR)

1. **Defensive CR** = CR by effective HP, adjusted ±1 when AC differs by ≥2 from the band expectation.
2. **Offensive CR** = CR by DPR, adjusted ±1 when attack bonus or save DC differs by ≥2.
3. **Final CR** = average of Defensive and Offensive CR, rounded to a valid CR.

See `docs/dnd-monster-design-rules.md` §3 for the algorithm.

## Canonical tables (do not hardcode — call the helpers)

| What you need | Helper |
|---|---|
| CR → {PB, AC, HP, Atk, DPR, DC} | `internal/monster/rules.GetStatsForCR(cr)` |
| CR → XP | `internal/monster/rules.XPForCR(cr)` |
| CR → PB | `internal/monster/rules.PBForCR(cr)` |
| Size → Hit Die | `internal/monster/rules.HitDieForSize(size)` |
| Defensive CR | `internal/monster/rules.DefensiveCR(hp, ac)` |
| Offensive CR | `internal/monster/rules.OffensiveCR(dpr, attack)` |
| Final CR | `internal/monster/rules.FinalCR(defensive, offensive)` |
| Feature effect (e.g. Pack Tactics) | `internal/monster/rules.FeatureFor(name)` |

## Hard rules (NEVER violate)

- **HP, AC, attack bonus, save DC and DPR must stay inside the creature's CR band** (±1 band tolerance).
- **Ability scores must be in [1, 30]**.
- **Damage notation: average OR dice, never both** in the same stat block entry.
- **Initiative**: `+X (+Y)` (modifier + absolute score).
- **Omit empty sections**; never print "None".
- **Effective HP multipliers** apply for resistance or immunity to common damage types.
- **Flying ranged creature at CR ≤ 10** = +2 effective AC.
- **3+ saving-throw proficiencies** = +2 effective AC.

## Workflow for generating a new monster

1. Pick a target CR from party level.
2. Call `suggest_monster_cr(target_cr, concept)` or `generate_creature`.
3. Customize original narrative, traits and actions; avoid all protected names.
4. Call `validate_monster(markdown=<your monster>)`.
5. Save only if `severity=ok` or `severity=minor`; regenerate if `major`.
6. Run `compliance_check` and `homebrew_validate` as the final gate.

## Workflow for designing an encounter

1. Pick the target encounter difficulty.
2. Pick original or SRD creatures.
3. Validate each creature with `validate_monster`.
4. All creatures must have `severity ≤ minor`.
5. Sum XP and apply Grimorio's group-size multiplier from `internal/services/encounter_builder.go`.

## See also

- `dnd-5e-srd` — SRD 5.2.1 rules and content policy
- `grimorio-srd-compliance` — final legal compliance gate
- `grimorio-bestiary` — using these rules in bestiary generation
- `grimorio-encounters` — using these rules in encounter design
