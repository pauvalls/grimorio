---
name: grimorio-srd-compliance
description: Final SRD legal compliance gate. Mandatory at the end of every campaign, adventure, homebrew, export or repository change to confirm that all content is SRD 5.2.1/SRD 5.1 (CC-BY-4.0) or original homebrew. Blocks delivery when any protected term, non-SRD source or attribution gap remains.
---

# Grimorio SRD Compliance — Final Gate

Use this skill **at the very end of every workflow**, before exporting,
delivering, saving a final artifact or declaring work complete. It is a
blocking verification gate, not a suggestion.

## Policy

- Allowed content: **SRD 5.2.1** and **SRD 5.1** (both CC-BY-4.0, source
  <https://dndbeyond.com/srd>) plus original homebrew authored for the user.
- Forbidden: publisher product identity, official adventure or campaign-setting
  names, protected monsters or named characters, named items/spells removed
  from the SRD, commercial rulebook titles or text, local book copies, and any
  text copied from non-SRD books.
- Homebrew must be original, carry `source: original-homebrew`, its license
  marker, and must not collide with an existing SRD catalog entry.
- Works may be described as "compatible with fifth edition" or "5E compatible".
- Both official attribution statements must appear in exports:
  - SRD 5.2.1 statement (see `compliance.PolicyInfo().Attribution`)
  - SRD 5.1 statement (see `compliance.PolicyInfo().SRD51Attribution`)
  Use `compliance.FullAttribution()`.

## Mandatory final checklist

Run these checks on the final artifact. Every item must PASS:

1. **Campaign content scan**
   - MCP: `compliance_check(campaign="<campaign>")`
   - CLI: `grimorio compliance <campaign>` (add `--json` for machine output)
   - CLI format gate: `grimorio validate --scope=srd <campaign>`
   - Result: `passed=true`, zero error violations, attribution detected.
2. **Arbitrary path / repository scan**
   - `grimorio compliance --json --repo --path .` for repository changes
   - `go test . -run TestRepositoryCompliance -count=1`
   - Result: `passed=true`, zero violations, 0 failed tests.
3. **Homebrew gate**
   - MCP: `homebrew_validate(campaign="<campaign>")`
   - Verify `valid=true`, zero issues, every entry has
     `source=original-homebrew` and the license marker, and names do not match
     protected terms or SRD catalog entries.
4. **Export attribution check**
   - Markdown/PDF/EPUB exports must contain both attribution statements from
     `compliance.FullAttribution()`.
   - For PDFs: extract text (`pdftotext output.pdf -`) and confirm both
     statements are present and no protected term appears.
5. **Data catalog audit**
   - Spells, items, creatures, classes, feats, weapons, armor and backgrounds
     must come from SRD 5.1/5.2.1 or original homebrew only.
   - New spells/items/creatures/backgrounds must be created through the
     generators (`generate_spell`, `generate_class`, `generate_creature`,
     `generate_weapon`, `generate_armor`, `generate_item`, `generate_feat`,
     `generate_background`, `generate_homebrew_pack`), not copied from external
     books. Automatic campaign packs use `generate_homebrew_pack` and must
     return `validation.valid: true`.
6. **Repository health (if code changed)**
   - `go test ./... -count=1`
   - `go build ./...`
   - `go vet ./...`
   - CI-equivalent race/coverage run and linter as configured in CI.

## Failure protocol

If any check fails:

1. Stop; do not export or deliver.
2. Identify the offending file, line and term from the compliance report.
3. Remove or rewrite the content as original homebrew or SRD-legal material.
4. Re-run every check above until all pass.
5. Report the final PASS result with the commands and outputs observed.

## Required final report

```text
SRD COMPLIANCE — FINAL GATE: PASS | FAIL
- Campaign scan: <command> -> <passed / violations count>
- Format gate: <command> -> <result>
- Homebrew validation: <valid / issues>
- Export attribution: <5.2.1 present / 5.1 present>
- Repository deep scan: <files scanned / violations>
- Tests/build: <observed results>
```

Never claim compliance without observed command output. Any skipped,
unavailable or partial check must be reported explicitly.
