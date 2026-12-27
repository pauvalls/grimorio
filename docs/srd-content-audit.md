# Grimorio — Second SRD Legal Audit Report

Date: 2026-12-28  
Branch: `fix/srd-content-audit`  
Scope: exhaustive second review of objects, spells, classes, NPCs, creatures,
tables, fixtures, examples, docs, prompts and code-embedded content.

## Result

**PASS** — no protected terms, non-SRD book text, non-SRD classes/spells or
local book citations remain in shipped or generated content. Only the
compliance blocklist in `internal/compliance` and the required legal
attribution statements in `NOTICE` / policy documents name protected terms, as
required to detect or attribute them.

## Method

1. Downloaded the official SRD 5.2.1 and SRD 5.1 CC-BY-4.0 texts from
   <https://dndbeyond.com/srd> to verify catalog membership.
2. Audited embedded catalogs, code-embedded tables/strings, prompts, skills,
   docs, examples, scripts and test fixtures.
3. Replaced every non-SRD/derived expression with original Grimorio content or
   SRD-licensed data plus attribution.
4. Expanded the deterministic compliance gate to deep-scan the whole repository
   (code, comments, docs, prompts, examples, fixtures and JSON) and made the
   repository test fail on any violation.
5. Added original generators for armor (`generate_armor`), magic items
   (`generate_item`) and feats/abilities (`generate_feat`) because the free SRD
   catalog contains very few backgrounds (4) and feats (17).
6. Added the mandatory final gate skill `skills/grimorio-srd-compliance/SKILL.md`.
7. Added automatic `generate_homebrew_pack` (level/tone scaled, validated) to the
   campaign workflow so original backgrounds, objects, armor, weapons, feats,
   spells and creatures are generated and saved without manual requests.

## Findings and fixes

| Area | Finding | Fix |
|---|---|---|
| Spells | 319 embedded spells; 21 curated Go spell names and 5 custom blood-magic names were not in the SRD 5.1 catalog; one spell description cited named lore figures | Removed non-SRD curated spell blocks; kept the 319 SRD 5.1 spells; added the SRD paladin list from catalog entries; replaced named lore examples with generic planar text; fixed spell-name override key |
| Classes | Two built-in classes and features were outside the SRD; warlock lore listed named archdevils and demon lords | Removed both non-SRD classes from rules, character service, validators, hooks, homebrew options, tests and prompts; replaced the lore sentence with generic wording |
| Feats | Previously 29 non-SRD feats; SRD 5.2.1 has only 17 feats | Embedded catalog now contains exactly the 17 SRD 5.2.1 feats; added `generate_feat` for original feats/abilities |
| Objects | Three non-item "Unarmored" rows were stored as armor; two protected item names and named lore references existed in descriptions; treasure generator used non-SRD art/gem/item lists | Removed the three bogus armor rows; kept the renamed `Mysterious Deck` / `Dragon Orb`; rewrote affected descriptions in original wording; rewrote art/gem lists and now draw magic items from the embedded SRD catalog; added `generate_armor` and `generate_item` for original armor and magic items |
| Creatures | Monster design doc and test fixtures used protected creature names/text; CR/feature tables copied book wording including page citations | Rewrote the monster design doc and skill from scratch as original design guidance (SRD 5.2.1 format + Grimorio math); replaced protected fixtures with an original "Hollow Watcher"; rewrote comments/notes without page citations |
| Rules reference | Conditions/actions and optional tables used non-SRD book wording/citations | Rewrote all condition/action/concept summaries as original text; replaced affliction, weather and chase tables with original Grimorio tables; renamed the reference doc to `docs/rules-reference.md` |
| Backgrounds/races | Character service, validators, hooks, examples and tutorial included non-SRD playable races/backgrounds; SRD only offers four backgrounds | Restricted built-in options to SRD-compatible races and the four SRD 5.2.1 backgrounds (Acolyte, Criminal, Sage, Soldier); cleaned tutorial/examples; `generate_background` creates unlimited original backgrounds |
| Prompts/skills/docs | Legacy style/tool naming, book references and protected name examples remained | Purged legacy naming from prompts, skills, docs, scripts, examples and tests; renamed format scope/rule identifiers; added mandatory SRD-only policy and final gate skill |
| Attribution | Only SRD 5.2.1 attribution was included; embedded dataset uses SRD 5.1 too | Added exact SRD 5.1 attribution to `NOTICE`, compliance policy, docs and Markdown/PDF/EPUB exports; compliance requires both statements |
| Example campaign | Intro referenced non-SRD abbreviations and PDF was checked for leaks | Sanitized intro/HTML annotations; `pdftotext campaign.pdf` confirmed no protected terms or book citations |

## Verification evidence

- `go run ./cmd/grimorio compliance --json --repo --path .` → `passed=true`,
  **0 violations** across **705 files** in the full repository tree (only
  `internal/compliance`, the blocklist itself, is excluded).
- `go test . -run TestRepositoryCompliance` → PASS.
- `go test ./... -count=1` → all packages pass.
- CI-equivalent `go test -race -coverprofile=coverage.out ...` → all pass.
- `go build ./...`, `go vet ./...`, `golangci-lint v2.16.0 run` → clean.
- SRD membership check: all 319 spells exist in the SRD 5.1 text; all 17 feats
  match SRD 5.2.1; 12 classes/archetypes match SRD 5.1; item names and variants
  verified against the SRD 5.1 catalog.
- New final gate skill: `skills/grimorio-srd-compliance/SKILL.md`; registered in
  `.atl/skill-registry.md` and referenced by architect/DM workflows.

## Allowlisted files (contain terms only to detect them)

- `internal/compliance/` — protected-term blocklist and its negative tests.
- Everything else (including `NOTICE`, `CHANGELOG.md`, all docs, examples,
  scripts, Go source/comments and test fixtures) is deep-scanned; required
  attribution statements are stripped before matching and the scan reports
  zero violations.
