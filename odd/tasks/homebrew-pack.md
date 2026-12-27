# ODD Task — Automatic Original Homebrew Pack in Campaign Generation

## Objective
Make every campaign generation automatically produce an original SRD-legal
homebrew pack (backgrounds, magic items, armor, weapons, feats/abilities, spells
and creatures) tuned to starting level and tone, persisted under
`homebrew/*.json`, validated by `homebrew_validate` + compliance, and wired into
the architect workflow before characters/appendices/export.

## Scope
- `HomebrewService.GeneratePack(campaign, HomebrewPackOptions)` in a new
  `internal/services/homebrew_pack.go` using existing generators with level/tone
  scaling, idempotent counts and post-generation validation.
- MCP tool `generate_homebrew_pack` + handler + server registration.
- Architect prompts/skills: automatic Step 3.3c (full campaign) and compact
  one-shot call; DM docs/tool table; compliance skill/docs.
- Tests: service pack tests (counts, level scaling, tone, idempotency,
  validation, provenance/compliance), handler test, agent prompt test update.
- Docs/roadmap/CHANGELOG/task verification; PR + merge green.

## Verification
- `go test ./... -count=1`
- `go run ./cmd/grimorio compliance --json --repo --path .` → 0 violations
- `golangci-lint v2.16.0 run --timeout=5m` → 0 issues
- PR green and merged
- Verified locally: `go test ./... -count=1` all pass; `go run ./cmd/grimorio compliance --json --repo --path .` → passed=true, 0 violations, 705 files; `golangci-lint v2.16.0` → 0 issues; `go vet ./...` clean
- Service tests: defaults/idempotency, level/tone scaling, invalid count/provenance failure; handler test; DM prompt test updated
