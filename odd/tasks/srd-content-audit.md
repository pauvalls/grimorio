# ODD Task — Second SRD Legal Audit (full purge)

## Objective
Second exhaustive review of objects, spells, NPCs, creatures, classes, tables,
fixtures, examples, docs, prompts and code-embedded content. Remove every trace
of non-SRD/copyrighted expression and protected names; everything must be SRD
5.1/5.2.1 (CC-BY-4.0) with required attribution or original homebrew.

## Scope
- Rewrite optional rules-derived tables in `optional_rules_service.go` (madness, chase, weather) as
  original Grimorio content; remove optional rules/source references.
- Rewrite SRD 5e/optional rules-derived `rules_service.go` entries as original summaries with
  SRD 5.1/5.2.1 labels; remove SRD 5e/optional rules citations.
- Rewrite treasure tables in `treasure_service.go` (art objects, gems, hoard
  tables) as original/SRD-catalog driven; remove non-SRD copied lists.
- Remove every non-SRD built-in class from `rules5e`, character service,
  validators, homebrew options, docs/prompts/tests.
- Remove non-SRD curated spell names from Go lists; rely on the embedded SRD
  catalog and verify all spell/item/class names against SRD 5.1/5.2.1.
- Add exact SRD 5.1 attribution to NOTICE/compliance policy/exports alongside
  SRD 5.2.1; verify all 319 spells in SRD 5.1 and all 17 feats in SRD 5.2.1.
- Sanitize fixtures/examples/testdata: protected creature fixtures, protected
  setting names, SRD comments/CSS snapshots and example campaign annotations.
- Purge SRD/optional rules/SRD/SRD bestiary/Grimorio optional rules/SRD 5e
  strings, comments, prompt/docs/references; rebrand format checks to SRD format
  (rename `format_*`/`--scope=format` compatibility leftovers if feasible with tests).
- Rewrite `docs/dnd-monster-design-rules.md` (+ shipped copy) to remove copied
  optional rules/MM text; rename/replace `docs/rules-reference.md`.
- Expand compliance scanner + repo test to scan the whole tree (all content,
  Go strings/comments, examples, scripts, fixtures) with only the compliance
  blocklist/attribution/legal policy allowlisted.
- Run full tests, lint, build; open PR and merge when green.

## Verification
- `go test ./... -count=1` → all packages pass
- CI-equivalent `go test -race -coverprofile=coverage.out ...` → pass
- `golangci-lint v2.16.0 run --timeout=5m` → 0 issues; `go vet ./...` clean
- `go run ./cmd/grimorio compliance --json --repo --path .` → passed=true, 0 violations, 702 files scanned
- `TestRepositoryCompliance` → PASS (only `internal/compliance` blocklist excluded)
- SRD catalog checks: 319 spells in SRD 5.1, 12 classes, 17 feats in SRD 5.2.1, 237/37/15 items
- New generators: armor, magic items, feats + MCP tools + tests; final gate skill `skills/grimorio-srd-compliance/SKILL.md`
- grep audit: no protected terms/book titles/legacy names outside `internal/compliance` blocklist and required attribution statements
