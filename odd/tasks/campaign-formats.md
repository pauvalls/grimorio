# Feature: Campaign Formats (flexible campaign length)

## Objective

Replace the fixed "oneshot vs campaign (typically 3 chapters)" model with five
selectable campaign formats, all using the existing narrative-consistency
machinery (canon, `campaign_brief`, `validate_canon`, `check_consistency`,
narrative-custodian, consolidation):

1. `oneshot` — 1 self-contained compact chapter (existing behavior).
2. `oneshot-continuable` — 1 compact self-contained chapter plus a required
   continuation hook; can later be continued into a campaign.
3. `short` — short campaign, 2–5 chapters, complete arc.
4. `short-cliffhanger` — short campaign, 2–5 chapters, ends on a cliffhanger
   with a required continuation hook that can continue into a long campaign.
5. `long` — long campaign, 6–12 chapters, multi-arc.

No private/third-party project names in repository artifacts.

## Problem

- `Campaign.Mode` only has `campaign` and `oneshot`; campaign chapter count is
  undocumented/fixed in prompts ("typically 3 main chapters"), only one-shot
  has deterministic chapter guards and a readiness gate.
- There is no way to declare a one-shot continuable, a 2–5 chapter campaign,
  a short campaign ending in a cliffhanger, or a 6–12 chapter campaign, and no
  deterministic way to continue a campaign into a longer format while keeping
  canon/chapters consistent.

## Design

### Domain (`internal/domain/campaign_format.go`, `campaign.go`)

Constants:

- `FormatOneShot = "oneshot"`
- `FormatOneShotContinuable = "oneshot-continuable"`
- `FormatShort = "short"`
- `FormatShortCliffhanger = "short-cliffhanger"`
- `FormatLong = "long"`

`CampaignFormatSpec` per format:

| Format | Mode | Chapters | Continuable | Ending hook | Prologue |
|---|---|---:|---|---|---|
| oneshot | oneshot | 1–1 | no | no | no |
| oneshot-continuable | oneshot | 1–1 | yes | yes | no |
| short | campaign | 2–5 | no | no | yes |
| short-cliffhanger | campaign | 2–5 | yes | yes | yes |
| long | campaign | 6–12 | no | no | yes |

Recommended chapter targets: oneshot 1, oneshot-continuable 1, short 3,
short-cliffhanger 3, long 8.

Functions:

- `NormalizeFormat(raw string) (string, error)` — trim/lower, accept aliases
  (`one-shot`, `one_shot`, `oneshot_continuable`, `oneshot-continuation`,
  `short-campaign`, `short_cliffhanger`, `long-campaign`, Spanish `corta`,
  `larga`, `corta-cliffhanger`, etc.); empty returns `""`, nil; unknown returns
  a validation error listing the five formats.
- `ResolveFormat(mode, format string) (canonicalFormat, canonicalMode string, err error)`:
  - explicit format wins; mode (if non-empty) must be compatible with it
    (oneshot formats require `oneshot`, campaign formats require `campaign`);
  - empty format derives from mode: `oneshot` → `oneshot`, `campaign`/empty →
    `short` (default campaign format, closest to the old ~3-chapter flow);
  - invalid mode/format or incompatible combination returns a validation error.
- `FormatForMode(mode string) string`, `ModeForFormat(format string) string`,
  `FormatSpecFor(format string) CampaignFormatSpec`,
  `ContinuationTargets(format string) []string`:
  - `oneshot-continuable` → `short`, `short-cliffhanger`, `long`
  - `short-cliffhanger` → `long`
  - others → none.

`Campaign` gets `Format string json:"format,omitempty"`. `Validate()` resolves
mode+format and keeps both canonical. `IsOneShot()` stays `Mode == oneshot`
(true for `oneshot` and `oneshot-continuable`).

### Architect config (`internal/services/architect_config.go`)

Add fields:

- `Format string json:"format,omitempty"`
- `ChapterCountMin int json:"chapter_count_min,omitempty"`
- `ChapterCountMax int json:"chapter_count_max,omitempty"`

Defaults:

- `DefaultArchitectConfig()` → format `short`, chapter counts 2–5, existing
  campaign budgets (7–15 areas, 150–600 words/area, 3000–16000 words/chapter).
- `DefaultOneShotArchitectConfig()` → format `oneshot`, chapter counts 1–1,
  existing compact budgets (5–8 areas, 100–300 words/area, 1200–3500 words).
- New `DefaultArchitectConfigForFormat(format)` → oneshot/oneshot-continuable
  use compact budgets with 1–1 chapters; short/short-cliffhanger use campaign
  budgets with 2–5; long uses campaign budgets with 6–12.
- `DefaultArchitectConfigForMode(mode)` delegates through `ResolveFormat`.

`Normalize()` derives `Format` from `Mode` when empty, sets `Mode` from
`Format`, fills zero budgets/chapter counts from format defaults, keeps
`max >= min`. `IsOneShot()` considers `Format` first. `SetArchitectConfig`
supports `Format` and `ChapterCountMin/Max`; a format/mode change resets
unspecified budgets to the target format's defaults while preserving
`SessionLanguage` and `PhaseModels` (same behavior as the existing mode
switch). Conflicting `mode` + `format` returns an error.

`CreateCampaignWithFormat(name, title, setting, template, mode, format)`:
resolves mode+format, persists `campaign.Format`/`campaign.Mode`, skips
`session-zero.md` only for oneshot modes, saves format defaults. Existing
`CreateCampaignWithMode` calls it with empty format (campaign → `short`).

### Deterministic guards

- Shared guard helper: oneshot modes keep the exact existing message
  `one-shot campaigns only support chapter 1 (got chapter %d)`; campaign
  formats allow chapter 0 (prologue) and 1..`ChapterCountMax`; reject negatives
  and chapters above max with a clear message naming the format and range.
- Apply the guard in: `SaveChapterPart`, `SaveChapterPartFromFile`,
  `FinalizeChapterWithOptions`, `LintChapter`, `SaveChapter`,
  `ValidateChapterOutline` (outline uses structured issue code
  `chapter_number_out_of_range`; oneshot keeps `oneshot_chapter_number`).

### Endings and continuation hook (`internal/validators/continuation.go`)

- `ValidateContinuationHook(md string) ValidationResult`: requires a level-2 or
  level-3 heading matching a bilingual continuation/cliffhanger pattern
  (`## Continuation Hook`, `## Gancho de continuación`, `## Cliffhanger`,
  `## Cómo continuar`, `## To Be Continued`, `## Next Campaign`, etc.) with at
  least `MinContinuationHookWords = 50` words before the next same-or-higher
  heading. Errors: `continuation_hook_missing`, `continuation_hook_too_short`.
- `ValidateChapterContentWithConfig`: for `oneshot-continuable` also run
  `ValidateContinuationHook` and add blocking `continuation_hook` issues;
  `oneshot` keeps the existing closing check.
- `short-cliffhanger` hook is enforced on the last chapter by the format gate
  (it cannot be enforced per chapter because the last chapter is chosen within
  2–5).

### Format gate and continuation

`internal/services/campaign_format.go`:

- `CheckCampaignFormat(campaignID) (*FormatCheckResult, error)`:
  - result fields: `campaign`, `mode`, `format`, `ready`, `chapter_count`,
    `chapter_count_min`, `chapter_count_max`, `chapters`, `continuation_required`,
    `budget`, `issues`, `warnings`.
  - oneshot formats delegate to `CheckOneShot` (single finalized chapter,
    compact lint including closing/continuation hook).
  - campaign formats: count finalized `chapters/chapter_NN.md` (prologue
    chapter 0 excluded); error `format_chapter_count_low` /
    `format_chapter_count_high` outside range; for `short-cliffhanger` run
    `ValidateContinuationHook` on the highest-numbered chapter.
- `ContinueCampaign(campaignID, targetFormat) (*ContinueCampaignResult, error)`:
  - allowed only from continuable formats with targets from
    `ContinuationTargets`; non-continuable sources return a clear error
    (suggest `oneshot-continuable` / `short-cliffhanger`);
  - requires at least one finalized chapter and the last chapter to pass
    `ValidateContinuationHook`; error if missing;
  - target max must exceed existing chapter count;
  - preserves canon, chapters and generation budgets; updates campaign
    manifest `mode`/`format`, config `format`/`mode`, chapter count range to
    target defaults, preserves `session_language`/`phase_models`;
  - returns `previous_format`, `format`, `mode`, `chapter_count`,
    `next_chapter`, chapter range and budget so the architect can continue
    from `next_chapter`.
- MCP:
  - `create_campaign` accepts `format` (and keeps `mode`); description lists
    the five formats and defaults.
  - `architect_config_get` exposes format/chapter counts; `architect_config_set`
    accepts `format`, `chapter_count_min`, `chapter_count_max`.
  - new tool `check_campaign_format(campaign)` — format gate + consistency
    errors/criticals (like `check_oneshot`, works for every format).
  - new tool `continue_campaign(campaign, format)` — continuation path.
  - update `check_oneshot` description/result to note oneshot-continuable.

### Prompts, skills, docs

- `agents/grimorio-architect.md`, `skills/grimorio-architect/SKILL.md`,
  `.claude-plugin/commands/grimorio.md`:
  - replace intake "Type / Duration" with a **Format** choice listing the five
    formats with chapter ranges and outcomes, plus optional chapter count
    inside the range (recommended 1/1/3/3/8);
  - oneshot fast path covers `oneshot` and `oneshot-continuable` (compact
    chapter + closing; `oneshot-continuable` adds `## Continuation Hook` /
    `## Gancho de continuación` >=50 words);
  - campaign workflow chapter loop uses the format's chapter range (never
    fixed at 3); short = complete 2–5 chapter arc; short-cliffhanger = 2–5
    chapters ending on explicit cliffhanger/continuation hook; long = 6–12
    multi-arc (milestones every 2–3 chapters); plan the chapter arc up front
    and keep seeds/payoffs + canon/gates;
  - new "Continuing a campaign" section using `continue_campaign` from
    `oneshot-continuable` (to short/short-cliffhanger/long) or
    `short-cliffhanger` (to long), then generating chapters from
    `next_chapter` with the same canon/brief/gates;
  - `check_campaign_format` blocking gate before export for campaign formats;
  - tools table updated with `continue_campaign` and `check_campaign_format`.
- `agents/grimorio-chapters.md`, `skills/grimorio-chapters/SKILL.md`:
  - one-shot profile for `oneshot` and `oneshot-continuable`;
  - campaign format endings (short complete, short-cliffhanger hook, long
    multi-arc) and `architect_config_get` format/chapter range;
  - narrative consistency reminders stay intact.
- Docs: new `docs/campaign-formats-roadmap.md`; update
  `docs/getting-started.md`, `docs/features/mcp-tools.md`, `README.md`,
  `README.es.md`.

### Tests

- `internal/domain/campaign_format_test.go`: normalization aliases, resolve
  compatibility, specs, continuation targets.
- `internal/services/campaign_format_test.go`: format defaults/creation,
  chapter guards (outline/parts/finalize/lint/save), one-shot-continuable
  closing+hook lint, format gate counts/cliffhanger hook, continuation paths
  and rejections, budget/canon preservation.
- `internal/mcp/handlers/`: create_campaign(format), config get/set format,
  check_campaign_format, continue_campaign.

## Tasks

- [x] T1 — Explore codebase, design formats and write task doc.
- [x] T2 — Implement Go engine (domain, config, validators, services, MCP
  handlers/server) and tests.
- [x] T3 — Update prompts, skills, command docs and documentation.
- [x] T4 — Verification: `go test ./...`, race on touched packages, vet/build,
  lint; fix failures.
- [x] T5 — Record evidence, update changelog and close.

## Acceptance criteria

1. Five formats exist with the exact canonical names/ranges above; aliases
   normalize; invalid or incompatible mode/format rejected.
2. `create_campaign(format=...)` persists format/mode/config defaults; oneshot
   formats skip session-zero, campaign formats keep it.
3. Chapter guards enforce the format range deterministically for outline,
   parts, finalize, lint and monolithic save.
4. `oneshot-continuable` requires closing + continuation hook; `short-cliffhanger`
   requires a continuation hook on the final chapter via `check_campaign_format`.
5. `continue_campaign` only allows the documented continuable transitions,
   requires the hook, preserves canon/chapters/budgets, updates chapter range,
   and returns `next_chapter`.
6. `check_campaign_format` is a deterministic gate for every format and layers
   consistency errors/criticals in the MCP handler.
7. Prompts/skills/docs describe the five options, format-aware workflow and
   continuation with narrative consistency; no private project names appear.
8. `go test ./... -count=1` and `go vet ./...` pass; build succeeds.

## Verification

Executed 2026-12-29 on `feat/campaign-formats`:

- `gofmt -l` on touched Go files → empty.
- `go test ./... -count=1 -timeout 540s` → all packages `ok`.
- `go test -race ./internal/domain ./internal/validators ./internal/services ./internal/mcp ./internal/mcp/handlers -count=1` → all `ok` (domain 1.108s, validators 1.803s, services 45.002s, mcp 1.774s, handlers 10.021s).
- `go vet ./...` → clean; `go build -o /tmp/opencode/grimorio-build ./cmd/grimorio` → `BUILD_OK`.
- `golangci-lint` not available (`which golangci-lint` missing).
- New tests: `internal/domain/campaign_format_test.go`, `internal/validators/continuation_test.go`, `internal/services/campaign_format_test.go` (7 tests), `internal/mcp/handlers/campaign_format_test.go` (3 tests).
- Root prompt/compliance tests (`go test .`) → `ok` (14.415s).
- Stale prompt grep (`typically 3|3-5 sessions|Type — one-shot|Duration — one-shot|three acts|3 main chapters`) over edited prompts/docs → no matches.
- Private-term check `grep -rnw -i gnp` over repo prompts/docs/internal → no matches.

## Evidence artifacts

- Go engine: `internal/domain/campaign_format.go`, `internal/services/campaign_format.go`, `internal/validators/continuation.go`, MCP tools in `internal/mcp/server.go`.
- Prompts/docs: `agents/grimorio-architect.md`, `skills/grimorio-architect/SKILL.md`, `.claude-plugin/commands/grimorio.md`, `agents/grimorio-chapters.md`, `skills/grimorio-chapters/SKILL.md`, `docs/campaign-formats-roadmap.md`, `README*.md`, `docs/getting-started.md`, `docs/features/mcp-tools.md`.
