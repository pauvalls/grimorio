# Session review fixes — false positives, canon cache, PDF layout

## Objective

Fix the concrete failures and false positives observed in OpenCode session
`ses_d5b10e0c0ffeqYpiTEigPVEztQ`, verify the session campaign
(`misterios-del-mar`) regenerates cleanly with a passing health score, and ship
a new tagged release.

## Problem

The session's validation and PDF output reported several misleading failures:

1. `format_boxed_text` flagged almost every boxed text. `extractBoxedText`
   consumed all following prose until the next heading, and
   `containsMechanics` matched `AC`/`CR`/`XP` inside Spanish words.
2. `format_multiple_solutions` only recognized `CD N Skill` order and missed the
   common Spanish `Skill CD N` order.
3. `consolidation_entity_uniqueness` treated headings and bold labels from
   chapters, generated tables, handouts, maps and cache files as entity names,
   producing dozens of false collisions.
4. The monster CR analyzer marked its result as failed even when all findings
   were informational `OK` entries.
5. Canon writes through `CampaignService.syncCanonEntities` bypassed the
   `CanonService` cache, leaving `canon_revision` and briefs stale.
6. `computeConsistencyStats` only stores failures, so `CanonCompleteness`
   always became 0 when any warning existed; the health score could not recover.
7. PDF tables were forced onto a new page individually and followed by another
   forced page boundary, producing half-empty pages and orphan headings. Code
   asset references in tables became tiny thumbnails or empty cells because
   cross-file image deduplication removed repeated occurrences.
8. State cache markdown files were treated as campaign sources, creating
   false duplicate-file and freshness findings.

## Scope

- `internal/validators/developments.go`: boxed-text extraction, mechanics
  detection, multiple-solution DC patterns, and tests.
- `internal/services/consolidation`: entity resolver extraction/filtering,
  filesystem reader ignores generated state/cache, tests.
- `internal/services/monster/cr_drift_analyzer.go`: info-only findings keep
  the analyzer passed; tests.
- `internal/services/campaign_service.go`,
  `internal/services/canon_service.go`, `internal/mcp/server.go`: canon cache
  invalidation hook and regression test.
- `internal/services/validation_engine.go`: roll up entity isolation warnings,
  stats/score support; `internal/services/campaign_health_score.go`: derive a
  canon completeness fallback when only failures are recorded; tests.
- `internal/compiler/compiler.go`, `internal/compiler/templates/dnd-style.css`:
  remove forced per-table page breaks, fix image styling/dedup behavior for
  repeated assets across files, keep code asset refs inside table cells as
  text, and update compiler/CSS tests.
- Campaign `misterios-del-mar`: regenerate INDEX, rewrite maps index to
  explicit image blocks, remove residual unused images, recompile PDF/HTML, and
  verify health score.

## Tasks

- [x] T1 — Fix boxed-text extraction and mechanics regex; add regression tests.
- [x] T2 — Fix multiple-solution DC order patterns; add regression tests.
- [x] T3 — Fix entity resolver extraction/filtering and skip generated files;
  add regression tests.
- [x] T4 — Fix CR drift analyzer info-only pass semantics; add test.
- [x] T5 — Wire canon cache invalidation for campaign canon sync; add test.
- [x] T6 — Fix entity-isolation rollup and canon completeness fallback; add
  score tests.
- [x] T7 — Fix PDF table pagination, repeated image embedding and image CSS;
  update compiler/CSS tests.
- [x] T8 — Verify unit tests, lint, campaign validation/health score and PDF
  regeneration; remove residual campaign images; commit, PR, merge, tag and
  release.
- [x] T9 — Fix read-aloud callouts/stat-block layout and upgrade procedural
  raster maps with painterly ground textures, roof detail, lighting, smaller
  map labels and deterministic grain; regenerate campaign map assets.

## Acceptance criteria

- `go test ./...` passes.
- `golangci-lint run` passes (if available).
- `grimorio validate misterios-del-mar --scope=all` reports 0 errors and
  0 criticals; boxed-text, multiple-solution, entity-collision and CR-drift
  false positives are gone.
- `campaign_health_dashboard` on `misterios-del-mar` returns OverallHealth
  >= 70 after regeneration.
- Regenerated PDF has no empty map/asset table cells and no forced blank pages
  caused by `table-page-boundary`/`break-before: page`.
- Residual unused campaign images are removed.

## Route

Substantial multi-file implementation -> one bounded writer on branch
`fix/session-review-false-positives-pdf`, then focused verification and
campaign regeneration.

## Verification evidence

- `go test ./...` — passed.
- `go test -race ./internal/compiler ./internal/validators ./internal/services/... ./internal/mcp/...` — passed.
- `go vet ./...` — passed.
- `go test -count=1 ./internal/compiler -run TestCompilePDFLayoutStructure -v` — passed.
- Session campaign regenerated: PDF 294 pages / ~18 MB; no blank pages; 0 `table-page` markers; 0 backticks in extracted PDF text; 92 embedded images.
- `grimorio validate misterios-del-mar --scope=all --json` — 0 errors, 0 criticals, 16 warnings (13 NPC word-count advisories, entity-isolation rollup, 2 prologue SRD advisory warnings).
- `campaign_health_dashboard` equivalent: OverallHealth 72, CanonCompleteness 68, NarrativeCoherence 100, FactionBalance 100, FormatCompliance 25, HookCoverage 100, status good.
- Campaign maps index rewritten to explicit full-size image blocks; residual diagnostic PDF page images removed from /tmp/opencode.

- Map regeneration (56 files) verified at 1600x1200 PNG, 0 blank pages, PDF 289 pages / ~30 MB; raster painterly texture test added.
