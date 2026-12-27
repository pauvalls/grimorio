# ODD Task — SRD 5.2.1 Compliance, Legal Homebrew & PC Game Roadmap

## Objective
Make Grimorio generate only legal, SRD 5.2.1-compatible content (CC-BY-4.0,
https://dndbeyond.com/srd) or clearly original homebrew, add deterministic
compliance checking, extend homebrew generation to creatures/weapons/backgrounds,
and publish a roadmap covering the PC-game generation track.

## Scope
- New package `internal/compliance` (policy constants, attribution, protected-term
  scanner, directory scanner, tests)
- New `ComplianceService` + CLI `grimorio compliance` + `validate --scope=srd`
  + MCP `compliance_check` + `CheckConsistency` `srd_*` rules
- Extend `HomebrewService` with `GenerateCreature`, `GenerateWeapon`,
  `GenerateBackground`, persistence under `homebrew/*.json`, validation and
  compliance provenance (`source: original-homebrew`, `license: CC-BY-4.0-compatible`)
- MCP tools `generate_creature`, `generate_weapon`, `generate_background`
- Sanitize shipped data/prompts/docs: SRD 5.2.1 feat catalog, rename protected
  item names (`Mysterious Deck`, `Dragon Orb`), remove protected adventure/monster
  references and local copyrighted-source citations, rebrand prompt prose from
  "WotC" to "SRD 5e"
- Attribution in exported campaigns (markdown/PDF/EPUB)
- CI compliance gate (Go test + CLI scan) and docs roadmap
  `docs/srd-compliance-roadmap.md` including the PC-game generation track
- PR + merge once all checks are green

## Tasks
- [ ] T1 — `internal/compliance`: policy/attribution constants, protected-term
      scanner, directory/repo scanner, tests
- [ ] T2 — `ComplianceService` + CLI `grimorio compliance` + `validate --scope=srd`
      + `compliance_check` MCP tool + `CheckConsistency` integration
- [ ] T3 — Homebrew generators: creature, weapon, background (docs balanced,
      original, persisted); extend `homebrew_list` / `homebrew_validate`;
      compliance provenance + protected-name rejection; tests
- [ ] T4 — MCP handlers + server registration for `generate_creature`,
      `generate_weapon`, `generate_background`
- [ ] T5 — Sanitize shipped skills/agents/docs + SRD 5.2.1 feats dataset + item
      renames + paladin example; keep monster reference doc and skill copy in sync
- [ ] T6 — Export attribution (markdown/PDF/EPUB) + LICENSE/NOTICE updates
- [ ] T7 — Roadmap `docs/srd-compliance-roadmap.md` (policy, compliance, homebrew,
      PC game generation track) + README/docs/agent prompt updates + CHANGELOG
- [ ] T8 — CI compliance gate + repository compliance test
- [ ] T9 — Full `go test`, `golangci-lint`, build; open PR; merge when green

## Route
- Feature doc + roadmap: inline (single docs)
- Compliance package: delegated writer (2+ non-trivial files)
- Homebrew service/generators: delegated writer (single file + tests)
- Sanitization: delegated writer (multi-file mechanical edits)
- Integration/CLI/MCP/CI/docs: inline after workers return

## Verification
- `go test ./internal/compliance ./internal/services ./internal/mcp/handlers ./internal/mcp ./cmd/... -count=1`
- Root compliance test (repo scan)
- `golangci-lint run --timeout=5m ./...`
- `go build ./...`
- CLI `grimorio compliance --repo .` exits 0
