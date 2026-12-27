# Grimorio SRD Compliance, Homebrew & PC Game — Roadmap

Status: Phase 0 implemented (legal baseline + compliance gate)  
Scope: content policy, compliance checker, homebrew generators, shipped data/prompts, PC-game generation track  
Last updated: 2026-12-27

## 1. Problem

Grimorio generates adventures, characters, monsters and exports from D&D 5e
material. Several parts of the repo and its prompts still mix SRD rules with
material Wizards of the Coast keeps outside the SRD (product identity, named
adventures, protected monsters, PHB/DMG-only prose) and some prompts point at
local copyrighted copies of the DMG/MM/PHB. There is no deterministic gate that
stops generated content from using protected names or non-SRD text, and there
is no single legal source of truth for attribution.

Evidence before this work:

| ID | Finding | Evidence |
|---|---|---|
| F1 | `skills/dnd-5e-srd/SKILL.md` lists official WotC adventures (Waterdeep, Strahd, Tiamat...) as copy targets | `skills/dnd-5e-srd/SKILL.md` §1, §12 |
| F2 | Monster design reference cites local DMG 2014 / MM 2025 files and lists protected monsters (Beholder, Mind Flayer, Tiamat) | `docs/dnd-monster-design-rules.md` §0, §5.3, §7, §10 |
| F3 | Chapter skill references a published adventure location (LMoP Cragmaw Hideout) | `skills/grimorio-chapters/SKILL.md` Regla 22 |
| F4 | Embedded feat catalog (`feats.json`, 29 feats) is 2014 PHB content, not SRD (SRD 5.1 has only Grappler; SRD 5.2.1 has 17 feats) | `internal/rules5e/data/feats.json` |
| F5 | Embedded SRD 5.1 items use pre-5.2.1 protected item names (`Deck of Many Things`, `Orb of Dragonkind`) and mention Tiamat/Beholder | `internal/rules5e/data/srd_items.json` |
| F6 | Paladin class description includes a named Strahd example | `internal/rules5e/data/srd_classes.json` |
| F7 | Homebrew generators cover spells and classes only; creatures, weapons and backgrounds must be authored by prompts | `internal/services/homebrew_service.go` |
| F8 | No compliance rule in `grimorio validate`, no MCP `compliance_check`, no CLI compliance command, no CI gate | `internal/services/validation_engine.go`, `cmd/grimorio`, `.github/workflows/ci.yml` |
| F9 | Exports do not include the SRD 5.2.1 attribution statement | `internal/compiler/markdown_exporter.go`, `internal/compiler/compiler.go` |

## 2. Legal basis

Grimorio targets **SRD 5.2.1** published by Wizards of the Coast LLC at
<https://dndbeyond.com/srd> under **CC-BY-4.0** (SRD 5.1 is also available under
CC-BY-4.0 and is used by the older embedded spell/class/item dataset).

Required attribution statement (verbatim, included in exports):

> This work includes material from the System Reference Document 5.2.1
> ("SRD 5.2.1") by Wizards of the Coast LLC, available at
> https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative
> Commons Attribution 4.0 International License, available at
> https://creativecommons.org/licenses/by/4.0/legalcode.

Rules of the policy:

1. **Allowed**: everything inside SRD 5.2.1 / SRD 5.1, plus original homebrew
   created by the user/engine. Mechanics may be described as "compatible with
   fifth edition" or "5E compatible".
2. **Forbidden**: WotC product identity and excluded content — official
   adventure names, campaign settings, named villains/characters, protected
   monsters (e.g. beholder, mind flayer, Vecna, Strahd), named spells/trademarks
   removed from SRD 5.2.1, and any text copied from PHB/DMG/MM or local copies
   of those books.
3. **Homebrew**: generated content is original, carries `source:
   original-homebrew` and a `license` marker, must not reuse protected names,
   must not duplicate an SRD entry name, and stays balanced via the existing DMG
   math adapted to SRD 5.2.1 rules.
4. **Attribution**: every export includes the SRD 5.2.1 statement. No other
   attribution to Wizards is added.
5. **Compliance gate**: a deterministic check runs in tests, CI, `grimorio
   validate --scope=srd`, `grimorio compliance`, MCP `compliance_check` and
   `homebrew_validate`. A violation blocks the candidate.

## 3. Goals and non-goals

### Goals

1. Single source of truth for legal policy, protected terms and attribution in
   `internal/compliance`.
2. Deterministic compliance checker usable on campaigns, homebrew, shipped
   prompts/data and the repository itself.
3. Extend homebrew generators to creatures, weapons and backgrounds (spells and
   classes already exist), with persistence, listing, validation and MCP tools.
4. Sanitize shipped prompts, docs and embedded data so the repo itself passes
   the compliance gate.
5. Attribution embedded in markdown/PDF/EPUB exports.
6. Roadmap for generating a standalone PC game from SRD rules + original
   content, without depending on any local project/assets.

### Non-goals

- Reproducing SRD 5.2.1 classes/species/spells not yet embedded (future data
  refresh; existing 5.1 dataset is CC-BY-compatible).
- Building the PC game runtime in this phase (see §7 track).
- Legal advice; the checker enforces a conservative internal policy, not a
  lawyer's opinion.
- Replacing internal rule names (`wotc_*`, `--scope=wotc`) that are part of the
  existing CLI/API; they remain backward-compatible aliases.

## 4. Architecture

### 4.1 `internal/compliance`

- `Policy`: SRD version, license, URL, attribution statements, allowed
  compatibility phrase.
- `ProtectedTerms`: categorized list (product identity, excluded IP, protected
  monsters/characters, official adventures/settings, trademarks).
- `ScanText` / `ScanFile` / `ScanDir` / `ScanRepo`: line-aware scanner that
  strips the allowed attribution statement first, then reports violations with
  term, category, severity, file and line.
- `ValidateHomebrewName`: rejects protected terms and SRD catalog collisions.
- Repository scan targets: `skills/`, `agents/`, `docs/`, `README*.md`,
  `internal/rules5e/data/*.json` (legal docs explicitly excluded only for
  their attribution text).

### 4.2 Compliance service + surfaces

| Surface | Behavior |
|---|---|
| `internal/services.ComplianceService` | scan campaign tree, homebrew files, arbitrary path; return `passed`, `issues`, `attribution_required`, `attribution_present`, policy metadata |
| CLI `grimorio compliance [campaign] [--path <dir>] [--repo] [--json]` | exit 0 clean / 1 violations / 2 usage |
| CLI `grimorio validate --scope=srd <campaign>` | filters to `srd_*` rules; `--scope=all` includes them |
| `CheckConsistency` | adds `srd_protected_term` (error) and `srd_attribution_missing` (warning) rules |
| MCP `compliance_check(campaign?, path?)` | JSON report with violations + attribution statement |
| `homebrew_validate` | also checks homebrew names/descriptions/license provenance |
| CI | root `TestRepositoryCompliance` + `grimorio compliance --repo .` step |

### 4.3 Homebrew generators

All persisted under `~/campaigns/<campaign>/homebrew/`:

| File | Struct | Generator | Balance source |
|---|---|---|---|
| `spells.json` | `HomebrewSpell` | `GenerateSpell` (existing) | DMG-style spell damage table (adapted) |
| `classes.json` | `HomebrewClass` | `GenerateClass` (existing) | class/role templates |
| `creatures.json` | `HomebrewCreature` | `GenerateCreature` | `internal/monster/rules` CR table (HP/AC/attack/DC/XP/PB by CR) |
| `weapons.json` | `HomebrewWeapon` | `GenerateWeapon` | SRD weapon categories/properties/mastery table |
| `backgrounds.json` | `HomebrewBackground` | `GenerateBackground` | SRD skills/tools/equipment structure |

Every generated item includes `source: "original-homebrew"`, a `license` field
(`"CC-BY-4.0-compatible (original)"`) and is checked against protected terms and
SRD name collisions before persisting. `homebrew_list` returns all five
catalogs; `homebrew_validate` validates all five + compliance.

### 4.4 Export attribution

- Markdown export appends a `## License & Attribution` section.
- PDF/EPUB HTML output appends an attribution footer block.
- Character sheet/handouts inherit campaign attribution when exported from a
  campaign.

## 5. Phase 0 — implemented in this PR

- [x] Create `internal/compliance` (policy, protected-term scanner, repo
      scanner, attribution constants) + unit tests.
- [x] Add `ComplianceService`, CLI `grimorio compliance`, `validate --scope=srd`,
      `CheckConsistency` `srd_*` rules, MCP `compliance_check`.
- [x] Add homebrew generators for creatures, weapons and backgrounds with
      persistence, list, validation, protected-name rejection and tests.
- [x] Add MCP tools `generate_creature`, `generate_weapon`,
      `generate_background`; document them in the DM/architect prompts and docs.
- [x] Replace embedded feats catalog with SRD 5.2.1's 17 feats; rename
      `Deck of Many Things` → `Mysterious Deck`, `Orb of Dragonkind` → `Dragon
      Orb`; remove the Strahd example from the paladin description.
- [x] Sanitize `skills/dnd-5e-srd`, `skills/grimorio-chapters`,
      `docs/dnd-monster-design-rules.md` (+ shipped copy) and other shipped
      prompts/docs: no official adventure names, protected monsters or local
      copyrighted-source citations; add mandatory SRD/homebrew policy.
- [x] Add attribution to markdown/PDF/EPUB exports; add `NOTICE`.
- [x] Repository compliance test + CI step; README/CHANGELOG updates.

## 6. Phase 1 — Content & data (next)

- [ ] Refresh embedded dataset to SRD 5.2.1 (339 spells, 12 classes, 9 species,
      4 backgrounds, 336 creatures, 258 magic items, 17 feats) with generated
      provenance file (`data/srd_manifest.json`: version, license, count,
      attribution).
- [ ] Species/backgrounds catalogs + level-1 character creation from SRD 5.2.1.
- [ ] Homebrew generators for magic items and feats (original, balanced).
- [ ] Homebrew import/export (`homebrew_export` / `homebrew_import`) with
      compliance report attached.
- [ ] Attribution policy applied to generated handouts and character sheets.

## 7. Phase 2 — PC game generation track

Goal: **generate a standalone PC game** (not the local Godot project and not
reusing local campaigns/assets) whose rules and content come from SRD 5.2.1 +
original homebrew only.

- [ ] **G1 — Game content pack export (`export_game_pack`)**: emit a
      self-contained JSON/JSONL pack with rules catalog (classes, species,
      backgrounds, spells, creatures, weapons, armor, magic items, feats,
      conditions, actions), original adventure content, maps metadata, dialogue
      trees, and a `MANIFEST.json` containing SRD version, license, attribution
      and content hashes.
- [ ] **G2 — Deterministic rules engine**: extract/duplicate the pure Go rules
      core (`internal/dice`, `internal/rules5e`, `internal/play`) into a headless
      package that runs combat, checks, spells, progression and inventory from
      the game pack. Golden headless playthrough tests.
- [ ] **G3 — Game designer pipeline**: prompt → structured `game.json`
      (world, 3-5 scenes/encounters, branching dialogue, quests, win/lose
      states), generated by agents but validated by the same compliance gate,
      schema validation and content budget.
- [ ] **G4 — PC runtime packaging**: choose a portable runtime (Godot 4 export
      or HTML5/desktop wrapper) and generate a standalone project skeleton
      that reads only the game pack. No dependency on `~/projects/project_game`,
      local campaigns, or local SRD PDFs. Ship license/attribution screen.
- [ ] **G5 — Asset pipeline**: original AI or procedural art/audio only;
      content provenance recorded in the manifest; no copied WotC artwork.
- [ ] **G6 — Verification**: automated playtest bot (rules correctness, no soft
      locks), schema validation, compliance scan of the generated game pack and
      runtime, deterministic build archive.
- [ ] **G7 — Distribution**: build scripts for Linux/Windows desktop output and
      a ready-to-run web build; attribution + "compatible with fifth edition"
      notice included.

Exit criteria for the PC game track: one prompt produces a playable standalone
game archive whose content passes the compliance gate, whose rules are driven by
the SRD 5.2.1 catalog, and whose license/attribution screen is present.

## 8. Phase 3 — Ongoing governance

- [ ] Run `grimorio compliance --repo .` in CI on every PR.
- [ ] Re-run compliance on generated campaigns before export (`export_campaign`
      warns/blocks on violations).
- [ ] Review SRD errata/version updates (5.2.x) and bump `internal/compliance`
      policy + manifest.
- [ ] Keep a short changelog of policy updates in `docs/srd-compliance-roadmap.md`.

## 9. Verification (Phase 0)

- [x] `go test ./... -count=1` — all packages pass
- [x] CI-equivalent `go test -race -coverprofile=coverage.out ...` — all pass, total coverage 72.9%
- [x] Root `TestRepositoryCompliance` passes (72 files scanned, shipped prompts/docs/data clean)
- [x] `grimorio compliance --repo .` exits 0 (`Result: PASS`)
- [x] `go build ./...` and `go vet ./...` clean; `gofmt -l` clean on changed Go files
- [x] `golangci-lint` not available locally; CI lint job runs `latest` (documented, not invented)
- Verification record: `odd/tasks/srd-compliance.md`
