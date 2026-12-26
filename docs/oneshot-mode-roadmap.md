# Grimorio One-Shot Mode — Simplification Roadmap

Status: Implemented  
Scope: `grimorio-architect` one-shot generation pipeline, MCP tools, validation profile and docs  
Last updated: 2026-12-26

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
   treasure and ending live inline inside `chapters/chapter_01.md`.
5. Campaign mode behavior remains unchanged (backward compatible).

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
       save_chapter_part(1, opener|areas-1|closing)   (inline NPCs, creatures, encounters)
       finalize_chapter(1, auto_fix=true)
  -> check_oneshot (BLOCKING)  -> optional pre-gens only if requested
  -> export_campaign (pdf | markdown | epub)
```

One chapter (`chapters/chapter_01.md`) is mandatory. No prologue
(`chapter_00`), no second chapter, no sibling content directories. The chapter
writer follows the one-shot profile: 5-8 areas, 100-300 words per area,
1200-3500 words total, with compact inline NPC/creature stat blocks, numeric
DCs and XP lines when creatures appear.

### 3.3 Deterministic enforcement

- `ValidateChapterOutline` rejects chapter numbers other than 1 in one-shot
  mode (`oneshot_chapter_number`).
- `SaveChapterPart` and `FinalizeChapter` reject chapter != 1 in one-shot mode.
- `ValidateChapterContentWithConfig` applies one-shot budgets automatically
  through the stored config (no new validator).
- `CheckConsistency` skips campaign-only consolidation analyzers for one-shot
  campaigns; WotC/area checks and core canon checks still run.
- New `check_oneshot` MCP tool (and `CampaignService.CheckOneShot`) is the
  single final gate: reports mode, finalized chapter, areas, word count,
  budget, blocking `issues` and non-blocking `warnings`, plus consistency
  errors/criticals. `ready=true` means no blocking issues.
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
