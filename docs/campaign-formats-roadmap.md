# Campaign Formats — Flexible Campaign Length

Status: Implemented
Scope: `grimorio-architect` format intake and workflows, MCP tools, deterministic guards, validation gates and docs
Last updated: 2026-12-29

Campaigns are no longer limited to "one-shot vs a campaign fixed around three
chapters". Grimorio now offers five explicit formats, each with its own chapter
range, ending expectations and deterministic gate, all sharing the existing
canon, brief, consistency, consolidation and SRD compliance machinery.

## Quick path

1. The architect asks for a language first, then a compact intake that includes
   **Format** (one of the five below) and an optional chapter count inside the
   range.
2. `create_campaign(..., format="<format>")` stores the format/mode, chapter
   range and budgets in the campaign manifest and
   `state/architect_config.json`. Without `format` or `mode`, it defaults to
   `short` (2-5 chapters). `mode` stays accepted for compatibility and must be
   compatible with the format.
3. One-shot formats use the compact single-chapter fast path; campaign formats
   use the chapter-sequential pipeline with the loop driven by the format's
   chapter range.
4. Before export, `check_campaign_format(campaign)` must return `ready: true`
   (it delegates to `check_oneshot` for one-shot formats).
5. Continuable formats can grow with `continue_campaign(campaign, format=...)`
   without regenerating existing chapters.

## The five formats

| Format | Mode | Chapters | Recommended | Ending / meaning | Continuable |
|---|---|---|---:|---|---|
| `oneshot` | `oneshot` | 1 | 1 | One self-contained compact chapter, no continuation hook. | no |
| `oneshot-continuable` | `oneshot` | 1 | 1 | One compact self-contained chapter plus a required continuation hook; can later be continued into a campaign. | yes → `short`, `short-cliffhanger`, `long` |
| `short` | `campaign` | 2-5 | 3 | Short campaign with a complete arc; no dangling main plot. Default campaign format. | no |
| `short-cliffhanger` | `campaign` | 2-5 | 3 | Short campaign that ends on an explicit cliffhanger/continuation hook for a future long campaign. | yes → `long` |
| `long` | `campaign` | 6-12 | 8 | Long multi-arc campaign (milestones roughly every 2-3 chapters). | no |

Chapter ranges count finalized main chapters `chapters/chapter_NN.md`.
Prologue `chapter_00.md` is excluded from counts; it is allowed for campaign
formats and rejected for one-shot formats.

Budgets follow the mode:

| Mode | Formats | Areas | Words/area | Words/chapter | Prologue |
|---|---|---|---:|---:|---:|---|
| `oneshot` | `oneshot`, `oneshot-continuable` | 5-8 | 100-300 | 1200-3500 | no (`session-zero.md` skipped) |
| `campaign` | `short`, `short-cliffhanger`, `long` | 7-15 | 150-600 | 3000-16000 | yes |

Aliases such as `one-shot`, `oneshot_continuable`, `short-campaign`,
`short_cliffhanger`, `long-campaign` and Spanish `corta`/`larga` normalize to
the canonical values; unknown formats or incompatible `mode` + `format`
combinations are rejected with a validation error.

## Deterministic guards

- Chapter-number guards enforce the format range in `save_chapter_part`,
  `save_chapter_part(content_path)`, `finalize_chapter`, `lint_chapter`,
  `save_chapter` and `save_chapter_outline` (`chapter_number_out_of_range`;
  one-shot modes keep `oneshot_chapter_number` and the existing chapter-1-only
  message).
- Campaign formats accept chapter 0 (prologue) and chapters up to the format
  maximum; one-shot formats accept chapter 1 only.
- `architect_config_get` exposes `format`, `mode`, `chapter_count_min` and
  `chapter_count_max`; `architect_config_set` accepts them and, when format or
  mode changes, resets unspecified budgets/chapter counts to the target
  format's defaults while preserving language and phase models.

## Endings and continuation hook

- `oneshot` requires a level-2 closing section after the last area
  (`## Closing` / `## Cierre`, >=100 words); missing/short endings block with
  `oneshot_closing_missing` / `oneshot_closing_too_short`.
- `oneshot-continuable` requires the same closing **and** a continuation hook
  in the closing part saved last: a level-2 or level-3 heading matching a
  bilingual continuation/cliffhanger pattern (e.g. `## Continuation Hook`,
  `## Gancho de continuación`, `## Cliffhanger`, `## Cómo continuar`,
  `## To Be Continued`) with at least 50 words before the next same-or-higher
  heading. Missing/short hooks block with `continuation_hook_missing` /
  `continuation_hook_too_short`.
- `short-cliffhanger` enforces the same continuation hook on the
  highest-numbered chapter through `check_campaign_format` (the final chapter
  is chosen within 2-5, so the hook cannot be enforced per chapter).
- `short` ends with a complete arc; `long` uses multi-arc milestones and
  carries seeds/payoffs across arcs.

## Gates and continuing a campaign

- **`check_campaign_format(campaign)`** — blocking gate before export for
  campaign formats. Returns `ready`, `format`, `chapter_count`,
  `chapter_count_min`/`chapter_count_max`, `chapters`,
  `continuation_required`, `budget`, `issues` and `warnings`. Verifies the
  finalized chapter count is within range (`format_chapter_count_low` /
  `format_chapter_count_high`), enforces the `short-cliffhanger` hook on the
  highest-numbered chapter, and layers consistency errors/criticals. For
  one-shot formats it delegates to `check_oneshot` (which remains the gate for
  `oneshot` and `oneshot-continuable`).
- **`continue_campaign(campaign, format=...)`** — allowed transitions:
  `oneshot-continuable` → `short`, `short-cliffhanger` or `long`;
  `short-cliffhanger` → `long`. Self-contained formats (`oneshot`, `short`,
  `long`) cannot be continued. Requires at least one finalized chapter and a
  valid continuation hook in the last finalized chapter, preserves canon,
  chapters and generation budgets, updates format/mode and the chapter-count
  range to target defaults, and returns `previous_format`, `format`, `mode`,
  `chapter_count`, `next_chapter`, the new range and budget. The architect then
  continues the normal campaign workflow from `next_chapter` without
  regenerating existing chapters.

## Prompts and docs

- `agents/grimorio-architect.md`, `skills/grimorio-architect/SKILL.md` and
  `.claude-plugin/commands/grimorio.md` share the same intake: a single
  Format question listing all five options with ranges and one-line
  distinctions, plus optional chapter count (recommended 1/1/3/3/8).
- One-shot fast path covers `oneshot` and `oneshot-continuable`; campaign
  formats use a format-driven chapter loop, up-front arc/seeds planning, the
  new `check_campaign_format` gate and the Continuing a campaign section.
- `agents/grimorio-chapters.md` and `skills/grimorio-chapters/SKILL.md` describe
  the one-shot profile for both one-shot formats (closing vs continuation hook)
  and campaign-format endings, chapter max and multi-arc guidance.
- `docs/getting-started.md`, `docs/features/mcp-tools.md`, `README.md` and
  `README.es.md` list the five formats, ranges and new tools.

## Consistency with existing machinery

All formats keep `campaign_brief`, `validate_canon`, `check_consistency`
scope=format, narrative-custodian gates, consolidation and SRD compliance
gates. Continuing a campaign preserves the existing canon and chapters so
seeds, payoffs, NPC states and faction changes remain continuous.

## Tasks

- [x] T1 — Explore codebase, design formats and write task doc.
- [x] T2 — Implement Go engine (domain, config, validators, services, MCP
  handlers/server) and tests.
- [x] T3 — Update prompts, skills, command docs and documentation.
- [x] T4 — Verification: `go test ./...`, race on touched packages, vet/build,
  lint; fix failures.
- [x] T5 — Record evidence, update changelog and close.

## Acceptance criteria

1. Five formats exist with the exact canonical names/ranges: `oneshot` (1),
   `oneshot-continuable` (1), `short` (2-5, default), `short-cliffhanger`
   (2-5), `long` (6-12); aliases normalize and invalid or incompatible
   mode/format combinations are rejected.
2. `create_campaign(format=...)` persists format/mode/config defaults; one-shot
   formats skip `session-zero.md`, campaign formats keep it.
3. Chapter guards enforce the format range deterministically for outline,
   parts, finalize, lint and monolithic save.
4. `oneshot-continuable` requires closing + continuation hook;
   `short-cliffhanger` requires a continuation hook on the final chapter via
   `check_campaign_format`.
5. `continue_campaign` allows only the documented transitions, requires the
   hook, preserves canon/chapters/budgets, updates the chapter range and returns
   `next_chapter`.
6. `check_campaign_format` is a deterministic gate for every format and layers
   consistency errors/criticals in the MCP handler.
7. Prompts/skills/docs describe the five options, format-aware workflow and
   continuation with narrative consistency; no private project names appear.
8. `go test ./... -count=1` and `go vet ./...` pass; build succeeds.

## Verification

Executed 2026-12-29 on `feat/campaign-formats`:

- `gofmt -l` on touched Go files → empty.
- `go test ./... -count=1 -timeout 540s` → all packages `ok`.
- `go test -race ./internal/domain ./internal/validators ./internal/services ./internal/mcp ./internal/mcp/handlers -count=1` → all `ok`.
- `go vet ./...` → clean; `go build ./cmd/grimorio` → OK.
- `golangci-lint` not installed in this environment.
- New tests:
  - `internal/domain/campaign_format_test.go` (aliases, resolve/compatibility, specs, continuation targets, campaign validation).
  - `internal/validators/continuation_test.go` (bilingual hook headings, missing/short/scope errors).
  - `internal/services/campaign_format_test.go` (format creation/defaults/guards, oneshot-continuable closing+hook, `CheckCampaignFormat`, `ContinueCampaign` happy paths/rejections and preservation).
  - `internal/mcp/handlers/campaign_format_test.go` (`create_campaign(format)`, config get/set, `check_campaign_format`, `continue_campaign`).
- Root prompt/compliance tests (`go test .`) remain green; stale fixed-3-chapter/Type-Duration grep clean; no private project names present.

## Next step

Pick a format in the `/grimorio` intake — `short` is the default campaign
format, and use `oneshot-continuable` or `short-cliffhanger` when you may want
to continue the story later. See [Getting Started](getting-started.md) and the
[MCP Tools Reference](features/mcp-tools.md).
