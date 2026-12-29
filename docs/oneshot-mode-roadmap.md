# Grimorio One-Shot Mode — Simplification Roadmap

Status: Implemented  
Scope: `grimorio-architect` one-shot generation pipeline, MCP tools, validation profile and docs  
Last updated: 2026-12-26

> **Extended by campaign formats:** one-shot mode is now part of the five
> campaign formats (`oneshot`, `oneshot-continuable`, `short`,
> `short-cliffhanger`, `long`). `oneshot-continuable` adds a required
> continuation hook and can grow into a campaign with `continue_campaign`, and
> campaign lengths use the same format range/gate machinery. See the
> [Campaign Formats Roadmap](campaign-formats-roadmap.md). The history below is
> kept unchanged.

## 1. Problem

Grimorio treats "one-shot" only as an intake answer. Nothing in the engine or the
architect workflow changes when the user picks it: the architect runs the full
campaign pipeline for a single-session adventure.

Evidence in the current code and prompts:

| ID | Finding | Evidence |
|---|---|---|
| F1 | "Type" and "Duration" are collected at intake but never used to change the workflow | `agents/grimorio-architect.md` §1; `skills/grimorio-architect/SKILL.md` Phase 1 |
| F2 | `create_campaign` has no campaign mode; `domain.Campaign` has no mode field | `internal/mcp/server.go` `create_campaign`; `internal/domain/campaign.go` |
| F3 | Architect budgets always use the campaign defaults (7-15 areas, 150-600 words/area, 3000-16000 words/chapter) | `internal/services/architect_config.go` `DefaultArchitectConfig` |
| F4 | A one-shot run still generates: introduction, setting guide, lore, prologue, 3 chapters, NPCs, bestiary, encounters, quests, pre-gens, appendices, backgrounds, AI art batch, random tables, handouts, treasure, consolidation, health dashboard, session prep and flowchart | `agents/grimorio-architect.md` §2-§4; `skills/grimorio-architect/SKILL.md` macro-phases 1-5 |
| F5 | No deterministic rule prevents extra chapters or a prologue in a one-shot | `internal/services/chapter_parts.go` accepts chapter 0..N for every campaign |
| F6 | `check_consistency` full scope always runs campaign-wide consolidation checks, even for a single-file adventure | `internal/services/validation_engine.go` `CheckConsistency` |
| F7 | The installed `grimorio` command docs still describe only the 5-macro-phase campaign flow | `.claude-plugin/commands/grimorio.md` |

Impact: a one-shot costs almost the same wall-clock time, tokens and files as a
full campaign, and most of the output (world bible, multi-chapter arcs, quests,
appendices, art) is never used at a single table.

## 2. Goals and non-goals

### Goals

1. One-shot runs produce a compact, directly playable single-session adventure:
   one chapter, one canon file, optional pre-gens, optional export.
2. Engine-level mode, not prompt-only: `create_campaign(mode="oneshot")` stores
   the mode and one-shot budgets; chapter tools and validation enforce them.
3. Fewer generation steps: at most one outline, one chapter writer subagent,
   one blocking `check_oneshot` gate, then export. No foundation prose, name
   pools, prologue, extra chapters, campaign appendices, art batch, living-world
   tables, consolidation, health dashboard, session prep or flowchart.
4. One-shot content stays self-contained: NPCs, creatures, encounters, clues,
   treasure and the closing live inline inside `chapters/chapter_01.md`.
5. One-shots always end with a real closing: a level-2 section after the last
   area (resolution, consequences, rewards & advancement, epilogue) enforced
   by `finalize_chapter`, `lint_chapter` and `check_oneshot`.
6. Campaign mode behavior remains unchanged (backward compatible).

### Non-goals

- Changing campaign-mode budgets, phases or gates.
- Building a new export format or PDF engine.
- Adding a separate CLI binary or new dependencies.
- Generating art or maps automatically for one-shots (kept optional/manual).

## 3. Target design

### 3.1 Mode and config

```text
Campaign.Mode           = "campaign" (default) | "oneshot"   (campaign.json)
ArchitectConfig.Mode    = "campaign" (default) | "oneshot"   (state/architect_config.json)
```

One-shot defaults (`DefaultOneShotArchitectConfig`):

| Field | Campaign default | One-shot default |
|---|---:|---:|
| `chapter_min_areas` | 7 | 5 |
| `chapter_max_areas` | 15 | 8 |
| `area_min_words` | 150 | 100 |
| `area_max_words` | 600 | 300 |
| `chapter_min_words` | 3000 | 1200 |
| `chapter_max_words` | 16000 | 3500 |
| `min_subtraits` | 1 | 1 |
| `outline_required` | true | true |

`create_campaign(name, title, setting, template?, mode?)` normalizes
`oneshot`/`one-shot`/`one_shot` and writes both the campaign manifest and
`state/architect_config.json`. One-shots skip `session-zero.md` scaffolding.

`architect_config_get` returns the persisted mode and effective budgets.
`architect_config_set(mode="oneshot", ...)` can switch an existing campaign and
resets unspecified budgets to the new mode defaults.

### 3.2 One-shot workflow (architect)

```text
Intake (language + idea/level/tone; defaults for the rest)
  -> create_campaign(mode="oneshot")
  -> generate_adventure_bible (minimal brief)
  -> save_chapter_outline(1, 5-8 areas)
  -> one chapter writer (grimorio-chapters):
       save_chapter_part(1, opener | areas-1 | closing LAST after the areas)
       finalize_chapter(1, auto_fix=true)
  -> check_oneshot (BLOCKING)  -> optional pre-gens only if requested
  -> export_campaign (pdf | markdown | epub)
```

One chapter (`chapters/chapter_01.md`) is mandatory. No prologue
(`chapter_00`), no second chapter, no sibling content directories. The chapter
writer follows the one-shot profile: 5-8 areas, 100-300 words per area,
1200-3500 words total, with compact inline NPC/creature stat blocks, numeric
DCs and XP lines when creatures appear.

The adventure closes with a dedicated level-2 section **after the last area**
(e.g. `## Closing` / `## Cierre` / `## Consecuencias y transición`, >=100
words) covering resolution (success/partial/failure), consequences, rewards &
advancement and epilogue/loose ends. Area parsing stops at the next `##`
heading, so the closing is not counted in any area's word budget.

### 3.3 Deterministic enforcement

- `ValidateChapterOutline` rejects chapter numbers other than 1 in one-shot
  mode (`oneshot_chapter_number`).
- `SaveChapterPart` and `FinalizeChapter` reject chapter != 1 in one-shot mode.
- `ValidateChapterContentWithConfig` applies one-shot budgets automatically
  through the stored config (no new validator).
- `CheckConsistency` skips campaign-only consolidation analyzers for one-shot
  campaigns; SRD/area checks and core canon checks still run.
- New `check_oneshot` MCP tool (and `CampaignService.CheckOneShot`) is the
  single final gate: reports mode, finalized chapter, areas, word count,
  budget, blocking `issues` and non-blocking `warnings`, plus consistency
  errors/criticals. `ready=true` means no blocking issues.
- **Closing enforcement (review follow-up):** one-shot chapters must end with
  a level-2 closing section after the last area (`## Closing` / `## Cierre` /
  `## Consecuencias y transición`, >=100 words). Missing or short closings
  block `finalize_chapter`, `lint_chapter` and `check_oneshot` with
  `oneshot_closing_missing` / `oneshot_closing_too_short`. Area content parsing
  stops at the next `##` heading, so the closing is not counted against the
  last area's word budget.
- `export_campaign` already skips missing optional sections; a golden test
  locks in markdown export for a minimal one-shot.

## 4. Tasks

- [x] **T1 — Roadmap and ODD task** (`docs/oneshot-mode-roadmap.md`, `odd/tasks/oneshot-mode.md`).
- [x] **T2 — Mode plumbing and one-shot config**: `domain.Campaign.Mode`,
  `ArchitectConfig.Mode`, `DefaultOneShotArchitectConfig`,
  mode-aware `Normalize()`, `CreateCampaignWithMode` (no session-zero for
  one-shot), `create_campaign(mode)` schema/handler, `architect_config_get|set`
  mode fields and defaults reset. Unit + handler tests.
- [x] **T3 — One-shot guards and gate**: chapter-number enforcement in outline,
  part save and finalize; mode-aware consistency profile; `CheckOneShot`
  service and `check_oneshot` MCP tool registered in server. Tests.
- [x] **T4 — Pipeline and export tests**: end-to-end service test
  (create -> canon -> outline -> parts -> finalize -> check_oneshot -> markdown
  export) and handler test for `check_oneshot`.
- [x] **T5 — Prompts and docs**: `agents/grimorio-architect.md`,
  `skills/grimorio-architect/SKILL.md`, `agents/grimorio-chapters.md`,
  `skills/grimorio-chapters/SKILL.md`, `.claude-plugin/commands/grimorio.md`,
  `docs/features/mcp-tools.md`, `docs/getting-started.md`, `README.md`,
  `README.es.md`.
- [x] **T6 — Verification, merge and changelog**: full Go test suite, race run
  on touched packages, build, merge branch into `main`, update CHANGELOG and
  install the rebuilt binary/agents for local use.
- [x] **T7 — Review of first real one-shot run and closing fix**: stop area
  parsing at the next `##` heading; require a closing section after the last
  area (`oneshot_closing_missing` / `oneshot_closing_too_short`); update
  one-shot prompts and docs so `closing` is saved last with resolution,
  consequences, rewards & advancement and epilogue. Tests.
- [x] **T8 — Follow-up verification and merge**: full tests, race, build,
  merge into `main` and changelog.

## 5. Acceptance criteria

1. `create_campaign(mode="oneshot")` creates a campaign whose manifest and
   architect config both report `mode: "oneshot"` with one-shot budgets and no
   `session-zero.md`.
2. One-shot outline/parts/finalize accept 5-8 areas and one chapter 1; chapter
   0 or chapter 2 is rejected with a structured/clear error.
3. A minimal one-shot (canon + outline + chapter 1) passes `check_oneshot`
   with `ready: true`, and `export_campaign(format="markdown")` writes
   `campaign.md` containing the chapter.
4. Campaign-mode default config, budgets and workflow tests remain green.
5. `go test ./... -count=1` passes.

## 6. Verification

Executed 2026-12-26 on the merged tree:

- `go test ./... -count=1 -timeout 540s` → all packages `ok`.
- `go test -race ./internal/services ./internal/mcp ./internal/mcp/handlers ./internal/domain -count=1` → all `ok`.
- `go vet ./...` → clean; `go build ./...` → OK; `sh -n install.sh` → OK.
- New tests: `internal/services/oneshot_test.go` (mode/config, mode switch,
  chapter guards, one-shot gate, consistency profile, markdown export) and
  `internal/mcp/handlers/oneshot_test.go` (`create_campaign(mode)`,
  `architect_config_get|set`, `check_oneshot`, `export_campaign`).
- Merge commit on `main`: `feat(oneshot): compact one-shot mode with budgets,
  chapter guards and readiness gate`.

## 7. Review of the first real one-shot run (Vesper Hollow) — closing fix

Session reviewed: `ses_d4a036e0dffe3e5lXrT71LFUyx` (OpenCode, `/grimorio` →
`grimorio-architect`, one-shot `vesper-hollow`).

### Observed evidence

- The outline, chapter and gate completed: `check_oneshot` returned
  `ready: true`, 7 areas, 3005 words; PDF exported (9 pages). The compact
  pipeline worked as designed.
- **The ending was displaced.** The `closing` content (`## Consecuencias y
  transición` + `## ¿Qué pasa después?`, Faction Tracker) was saved **before**
  `## Áreas` inside the `encounters` part, and `chapters/chapter_01.md` had
  `### Área 7` followed only by `**Fin de la aventura.**`, with no closing
  section after the last area.
- The run documented the workaround: "no se guardó la parte `closing` tras
  las áreas. El validador cuenta todo lo que va detrás del último `### Área N`
  como contenido de esa área, y en one-shot el máximo es 300 palabras". The
  same bug affected campaign chapters (e.g. `la-fosa-de-mithral`, where the
  closing pushed Area 12 to 600 words including 211 closing words).
- **Root cause:** `internal/validators/area.go` `parseAreas` appended every
  line until EOF into the last area, so a level-2 closing section after the
  areas counted toward that area's word budget and triggered the one-shot
  300-word limit. `check_oneshot`/`finalize_chapter` did not require any
  closing section, so the displaced ending passed the gate.
- Secondary effect: the one-shot had no enforced resolution/rewards/epilogue
  block; the ending was split and read before the areas in the PDF.

### Fix

- `parseAreas` and `parseAreasIntegration` end the current area at the next
  level-1/2 (`# ` / `## `) heading. `###`/`####` headings stay inside an area.
  A closing section after the last area is excluded from every area's word
  budget and still counted in the chapter's total words.
- New `validators.ValidateOneShotClosing` (bilingual ES/EN) requires a level-2
  closing heading after the last area (`Closing`, `Cierre`, `Consecuencias`,
  `Consequences`, `Desenlace`, `Ending`, `Epílogo`, `Epilogue`, `Resolución`,
  `Resolution`, `Final`, `Aftermath`, `¿Qué pasa después?`, `What's Next?`)
  with at least 100 words. Missing/short are blocking issues
  (`oneshot_closing_missing` / `oneshot_closing_too_short`) surfaced by
  `ValidateChapterContentWithConfig`, so `finalize_chapter`, `lint_chapter`
  and `check_oneshot` all fail closed.
- Prompts now state the required part order (`opener` → `areas-1` → `closing`
  LAST) and the one-shot closing contents: resolution (success/partial/
  failure), consequences (NPCs/location/factions, optional Faction Tracker),
  rewards & advancement (XP total, treasure, level-up/milestone) and
  epilogue/loose ends, ending with `**End of the adventure.**` /
  `**Fin de la aventura.**`. Closing before `## Areas` does not satisfy the
  gate.

### Follow-up verification (2026-12-27)

- `go test ./internal/validators -run 'OneShot|ParseAreas' -count=1` → PASS
  (`TestParseAreasStopsAtClosingSection`,
  `TestValidateOneShotClosingRequiresClosingAfterLastArea`).
- `go test ./internal/services -run 'OneShotClosing' -count=1` → PASS
  (`TestOneShotClosingEnforcedAfterAreas`, `TestOneShotClosingTooShortFailsLint`)
  — finalize fails without closing, fails when closing is before areas, passes
  when closing is saved last and `check_oneshot` is ready; exported closing
  follows the last area.
- `go test ./internal/mcp/handlers -run 'OneShot' -count=1` → PASS.
- Full suite/race/build and merge recorded in `odd/tasks/oneshot-mode.md`.
