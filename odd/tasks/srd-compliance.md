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
- [x] T1 — `internal/compliance`: policy/attribution constants, protected-term
      scanner, directory/repo scanner, tests
- [x] T2 — `ComplianceService` + CLI `grimorio compliance` + `validate --scope=srd`
      + `compliance_check` MCP tool + `CheckConsistency` integration
- [x] T3 — Homebrew generators: creature, weapon, background (docs balanced,
      original, persisted); extend `homebrew_list` / `homebrew_validate`;
      compliance provenance + protected-name rejection; tests
- [x] T4 — MCP handlers + server registration for `generate_creature`,
      `generate_weapon`, `generate_background`
- [x] T5 — Sanitize shipped skills/agents/docs + SRD 5.2.1 feats dataset + item
      renames + paladin example; keep monster reference doc and skill copy in sync
- [x] T6 — Export attribution (markdown/PDF/EPUB) + LICENSE/NOTICE updates
- [x] T7 — Roadmap `docs/srd-compliance-roadmap.md` (policy, compliance, homebrew,
      PC game generation track) + README/docs/agent prompt updates + CHANGELOG
- [x] T8 — CI compliance gate + repository compliance test
- [x] T9 — Full `go test`, `golangci-lint`, build; open PR; merge when green

## Route
- Feature doc + roadmap: inline (single docs)
- Compliance package: delegated writer (2+ non-trivial files)
- Homebrew service/generators: delegated writer (single file + tests)
- Sanitization: delegated writer (multi-file mechanical edits)
- Integration/CLI/MCP/CI/docs: inline after workers return

## Verification
- `go build ./...` → OK
- `go vet ./...` → OK
- `go test ./... -count=1` → all packages pass
- CI-equivalent: `go test -race -coverprofile=coverage.out $(go list ./... | grep -vE '^github.com/pauvalls/grimorio/(cmd|scripts|internal/repository/mocks)') -count=1` → all pass, total coverage 72.9% (gate 60%)
- Root `TestRepositoryCompliance` + `TestEmbeddedSRDDataIsClean` + `TestSRAttributionConstantIsComplete` → PASS (72 files scanned)
- `go run ./cmd/grimorio compliance --repo .` → PASS (exit 0, 72 files scanned)
- `internal/compliance` tests → PASS; `internal/services` homebrew/compliance tests → PASS; handlers/compliance tests → PASS; CLI compliance tests → PASS
- `golangci-lint` not installed locally; `go vet` clean and `gofmt -l` clean on changed Go files (CI runs golangci-lint latest)

## Commits
- 1ca825a docs(srd): add SRD compliance, homebrew and PC game roadmap
- 91b7ea7 fix(srd): align embedded data and shipped prompts with SRD 5.2.1
- fedd079 feat(compliance): add legal homebrew generators and SRD 5.2.1 compliance gate
- final docs commit: record verification/checklist
