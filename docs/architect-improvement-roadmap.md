# Grimorio Architect — Defined Improvement Roadmap

Status: Implemented (M0-M4)  
Scope: `grimorio-architect` campaign generation pipeline (intake, foundation, chapters, gates, finalize, artifacts/PDF)  
Last updated: 2026-12-23

## 1. Executive summary

The architect pipeline works, but a real campaign run (`faro-del-fin-del-mundo`)
spent most of its wall-clock time on avoidable loops:

- Foundation prose was generated, then contradicted across files, then rewritten
  three times because GATE 1 did not actually inspect campaign content.
- Chapter 0 was generated, rejected, rewritten and micro-fixed because mechanical
  checks (dates, links, sub-traits, faction tracker rows) are not deterministic.
- Chapter fixes require resending whole parts; the chapter sub-agent fell back to
  `/tmp` shell/Python surgery because there is no patch tool.
- Intake is six sequential questions and there is no timing/token/retry telemetry.

The roadmap fixes the root causes in dependency order: instrument first, make canon
validation real and cheap, make chapter writes incremental and patchable, enforce
bounded retries, consolidate contradictory prompts/skills, then reduce generation
volume and parallelize where safe.

## 2. Goals and non-goals

### Goals

1. Cut wall-clock time per chapter and gate loop by removing rework and redundant work.
2. Detect canon contradictions at foundation time, before prose exists.
3. Make chapter fixes section/line-scoped (patch) instead of full-part rewrites.
4. Return machine-actionable validation issues everywhere (`code`, `severity`,
   `file`, `line`, `message`, `suggested_fix`, `auto_fixable`).
5. Enforce a hard retry budget with explicit escalation.
6. Keep one authoritative source of truth for prompts/skills and tool contracts.
7. Provide baseline metrics and CI regression guards.

### Non-goals

- Reducing narrative quality or skipping semantic/WotC content gates.
- Replacing the MCP/Go stack or introducing a new orchestration framework.
- Rewriting PDF/image generation internals (only parallelization integration points).
- Changing campaign file layout in a breaking way; new files are additive and
  backward-compatible.

## 3. Validated current-state findings

| ID | Finding | Evidence | Impact |
|---|---|---|---|
| F1 | `validate_canon` validates only caller-supplied `content`, `EntityReferences` and keyword rules; it does not scan campaign files or run consolidation analyzers | `internal/mcp/handlers/canon.go:145-181`; `internal/services/canon_service.go:274-352,457-469` | GATE 1 can approve contradictory documents; contradictions surface later as rewrites |
| F2 | Deep analyzers only run in `CheckConsistency(scope=full)`; `LoreCoherence`, `EntityResolver`, `EventCanonizer`, etc. are invoked one at a time | `internal/services/validation_engine.go:160-232,1066-1080`; `internal/services/consolidation_adapter.go:64-110` | Early gates are weak; full checks are slower than needed |
| F3 | Each `validateX` helper calls `RunAnalyzer`, which re-loads every campaign markdown file | `internal/services/consolidation_adapter.go:64-77`; `internal/services/validation_engine.go:1113-1125` and sibling helpers | O(analyzers × files) I/O per `check_consistency full` call |
| F4 | `scope=wotc` is advertised in prompt/skill/server schema but `ConsistencyScope` only defines `full` and `lore_only`; `CheckConsistency` silently skips the WotC branch for unknown scopes | `agents/grimorio-architect.md:152`; `skills/grimorio-architect/SKILL.md:332`; `internal/domain/canon.go:239-244`; `internal/services/validation_engine.go:160`; `internal/mcp/server.go:502-505` | Check reports are misleading; WotC checks can be skipped |
| F5 | `SaveChapterPart` rewrites a part, then re-reads all parts to compute stats and context; `FinalizeChapter` re-assembles everything | `internal/services/chapter_parts.go:69-100,198-264` | O(parts²) work per chapter; every micro-fix pays full draft cost |
| F6 | `FinalizeChapter` only runs `ValidateAreaMarkdown`; no deterministic checks for H1s, links, spoilers, dates, sub-traits or Faction Tracker consistency | `internal/services/chapter_parts.go:104-140`; `internal/validators/area.go:46-167` | Mechanical errors reach the LLM gate and cause extra rounds |
| F7 | No patch/replace-section tool; fixing one line resends the whole part; all `save_*` tools accept full `content` inline | `internal/mcp/handlers/chapter_parts.go:24-56`; `internal/mcp/server.go:260-280`; `internal/mcp/handlers/campaign.go:111-292` | Slow model output and tool payloads; invites shell surgery |
| F8 | `is_prologue` is documented for `finalize_chapter` but ignored by handler/service | `agents/grimorio-architect.md:88`; `internal/mcp/handlers/chapter_parts.go:67-81`; `internal/services/chapter_parts.go:103` | Prologue-specific validation/closing rules are not applied |
| F9 | "Maximum 2 retries" exists only in prompt; `ProcessBatch` appends text after `proposal.Attempt >= maxRetries` but returns no terminal status | `agents/grimorio-architect.md:156`; `internal/services/consistency_gate.go:40-46,95-100` | Unbounded manual loops; no machine-readable stop signal |
| F10 | Prompt/skill drift: skill body still describes monolithic `save_chapter`, 10-15 areas and boxed 100-600, while the v5.1 addendum says 7-15 areas / 50-400; agent files and skills duplicate rules | `skills/grimorio-architect/SKILL.md:64,261-305,881-900`; `agents/grimorio-chapters.md:55`; `skills/grimorio-chapters/SKILL.md:106` | Contradictory instructions cause rework and inflate context |
| F11 | Large skills with embedded Python pseudo-code; chapter sub-agent permissions allow shell/edit; real run used `grep`, `python` heredocs and `cat` in `/tmp/opencode/ch1` | `skills/grimorio-narrative-custodian/SKILL.md:184-244`; `agents/grimorio-chapters.md:4-16`; observed run | Extra tool latency, brittle string fixes, context bloat |
| F12 | Intake requires six sequential questions plus language; only shortcut is 5 templates | `agents/grimorio-architect.md:44-59`; `skills/grimorio-architect/SKILL.md:93` | Seven fixed round-trips before generation |
| F13 | No phase timing/token/retry observability around gates, finalize, consolidation or chapter writes | only isolated timers in `internal/services/campaign_health.go:124`, `internal/mcp/handlers/area.go:168` | No baseline; cannot detect regressions |

## 4. Target architecture

```text
intake (language + 1 batch form/defaults)
  -> canon brief (cached, compact, authoritative)
  -> outline/plan (cheap, deterministic preflight)
  -> parallel prose generation (canon brief injected in every prompt)
  -> save_chapter_part (incremental manifest + per-part validation)
       -> findings -> deterministic auto-fix or small patch_chapter_part
  -> finalize_chapter (deterministic + cross-file checks, structured issues)
  -> LLM semantic gate only for issues code cannot judge (bounded attempts)
  -> maps/appendices/PDF parallel where independent
  -> run metrics recorded per phase
```

Core rules:

1. **Canon is data, not prose.** Every writing sub-agent receives a compact
   `CanonBrief` derived from `canon/canon.json` + narrative state, not raw full docs.
2. **Deterministic before generative.** Any check that can be expressed as a rule runs
   in code and returns a structured issue with a file/line and fix hint.
3. **Patch over regenerate.** LLM output should be limited to affected lines/areas.
4. **Single file load per check.** Load campaign files once, pass the snapshot to all
   analyzers.
5. **Bounded loops.** Retry limits are enforced by the server, not only by prompt text.
6. **Everything measured.** Each phase emits duration, token/usage estimate where
   available, tool calls, gate attempts and outcome.

## 5. Workstreams and specifications

### WS1 — Observability and baseline

**Files:** new `internal/services/metrics_service.go` (or
`internal/play`-style metrics store), tool handlers, `internal/mcp/server.go`,
state path `<campaign>/state/run_metrics.jsonl`, docs.

**Spec:**

- Record append-only JSONL events:
  ```json
  {
    "ts": "2026-12-23T19:30:00Z",
    "campaign": "faro-del-fin-del-mundo",
    "phase": "gate1_validate_canon",
    "tool": "validate_canon",
    "duration_ms": 42,
    "bytes_in": 0,
    "bytes_out": 1820,
    "files_scanned": 3,
    "issues": 0,
    "attempt": 1,
    "outcome": "approved",
    "model": "unknown"
  }
  ```
- Instrument: `validate_canon`, `check_consistency`, `save_chapter_part`,
  `patch_chapter_part`, `finalize_chapter`, `save_lore/npcs/...`, subagent dispatch
  boundaries where the orchestrator can call a `metrics_record` tool, `compile_pdf`.
- Add `metrics_summary` (or `run_metrics`) tool returning per-phase totals and slowest
  phases; optional `metrics_record` for orchestrator/subagent phase boundaries.
- Include a one-line metrics summary in gate/finalize results so the model sees cost.

**Acceptance:**

- A full run produces metrics JSONL with at least one event per phase and a summary
  callable via MCP.
- CI test asserts event shape and append behavior.
- Baseline numbers are recorded in the roadmap/issue before optimization.

### WS2 — Contract cleanup and bounded retries

**Files:** `internal/domain/canon.go`, `internal/services/validation_engine.go`,
`internal/mcp/server.go`, `internal/mcp/handlers/chapter_parts.go`,
`internal/services/chapter_parts.go`, `internal/domain/gate.go`,
`internal/services/consistency_gate.go`, prompts/skills, tests.

**Tasks:**

1. **Scopes:** add `ConsistencyScopeWotc` and implement `wotc` branch, or remove the
   scope from prompt/skill/schema and map WotC checks under `full`. Prefer adding the
   enum and validating unknown scopes with a clear error; `wotc` runs chapter/WotC
   format checks only, `full` runs everything.
2. **Prologue flag:** thread `is_prologue` (or infer `chapter_number == 0` as the
   existing code does) through handler -> service -> validation; document one
   canonical rule. Ensure prologue checks do not require chapter-only structures.
3. **Retry enforcement:** add `GateStatusRetryExhausted` (or return a rejected result
   with `retry_exhausted: true` and `terminal: true`); `ProcessBatch` must refuse further
   attempts for the same `campaign+batch` once `Attempt >= MaxRetries + 1`, and include
   `instructions: "stop and report to user"`; tests cover attempt 1/2/3.
4. **Schema truth:** tool schemas must match handlers (e.g. `finalize_chapter` accepts
   `is_prologue` only if supported; `save_chapter_part` description says 7 parts not 6).
5. **Prompt tests:** extend `architect_i18n_test.go` / add prompt contract tests to
   assert no stale `save_chapter` monolithic flow, no `scope=wotc` if unimplemented,
   and required new tool names.

**Acceptance:** no stale references; unknown scope returns a validation error; retries
stop at the configured limit; `go test` and prompt tests pass.

### WS3 — Canon brief and real early gate

**Files:** `internal/domain/canon.go` (add `CampaignCanonBrief` type or extend),
new `internal/services/canon_brief_service.go`, `internal/mcp/handlers/canon.go`,
`internal/services/canon_service.go`, `internal/services/validation_engine.go`,
`internal/services/consolidation_adapter.go`, `internal/services/consolidation/*`,
`internal/domain/validation.go`.

**Spec — Canon brief:**

- `campaign_brief(campaign, audience: "writer"|"dm", level_max?: int, max_tokens?: int)`
  returns compact text plus JSON:
  - campaign title, language, tone, level range, structure
  - locked entity names: id, name, type, role, state, faction, location
  - factions and alignments
  - timeline dates and absolute references
  - rules/truths and level-gated spoilers (`reveal_from_level`)
  - banned terms / naming conventions / name pool summary
  - `canon_revision` hash so subagents can prove which canon they used
- Defaults: `max_tokens` ~1200; deterministic ordering; cache under
  `<campaign>/state/cache/canon_brief_<revision>.md` and invalidate when canon or
  state revision changes.
- Inject into every architect subagent prompt (`LANG:` + canon brief + task) and add a
  test asserting subagent templates include the brief placeholder.

**Spec — validated `validate_canon`:**

- Input: `campaign_id`, optional `content`, optional `proposal_type`, optional
  `files: []` (relative paths; default scans canonical content files if `mode="files"`
  or no content is supplied), optional `severity_min`, `include_analyzers` (default
  true), `auto_fix` (default false).
- Load markdown files once; run deterministic checks and reuse
  `ConsolidationAdapter.RunAllAnalyzers` (or a new `RunAllAnalyzersWithFiles` taking
  the preloaded snapshot) instead of repeated `RunAnalyzer` loads.
- Deterministic checks with stable codes:
  `locked_entity_name`, `entity_role`, `faction_membership`, `timeline_date`,
  `banned_term`, `level_spoiler`, `broken_link`, `duplicate_heading`, `missing_h1`,
  `faction_tracker_mismatch`.
- Structured report:
  ```json
  {
    "artifact_id": "lore.md",
    "overall_status": "rejected",
    "canon_revision": "sha256:...",
    "issues": [
      {
        "code": "timeline_date",
        "rule": "canon_locked_fact",
        "severity": "critical",
        "file": "lore.md",
        "line": 42,
        "entity": "La Dama de la Bruma",
        "message": "Says 'hija del Farero'; canon says 'hermana de Néboa'",
        "suggested_fix": "Replace with authoritative role from campaign_brief",
        "auto_fixable": false
      }
    ]
  }
  ```
- Extend `domain.CheckResult` with optional `Code`, `File`, `Line`, `SuggestedFix`,
  `AutoFixable`, `Part`, `AreaID` (JSON additive, no breaking removal).
- `auto_fix=true` applies only whitelisted mechanical fixes (trimmed date strings,
  surrounding backticks, missing H1, broken link target if unambiguous); returns
  `applied_fixes` and never rewrites prose.

**Acceptance:**

- A test campaign with conflicting lore/setting roles/dates is rejected by
  `validate_canon` on the first call with file/line issues.
- A healthy campaign passes; `validate_canon` without `content` scans files instead of
  trivially passing.
- `check_consistency full` loads each campaign file once per call (instrumented by
  reader call count test).

### WS4 — Incremental chapter engine and patch API

**Files:** `internal/services/chapter_parts.go`,
`internal/mcp/handlers/chapter_parts.go`, `internal/mcp/server.go`,
`internal/validators/area.go` (extend), tests.

**Draft manifest:** `<campaign>/chapters/.draft/chapter_NN/draft.json`:
```json
{
  "chapter": 1,
  "updated_at": "...",
  "parts": {
    "opener": {"order": 1, "file": "01-opener.md", "words": 1234, "hash": "sha256:..."},
    "areas-1": {"order": 5, "file": "05-areas-1.md", "words": 8100, "hash": "sha256:..."}
  },
  "totals": {"words": 22000, "area_ids": ["A1","A2"], "npc_ids": [], "encounter_ids": []}
}
```

- `SaveChapterPart` reads existing manifest (or builds it once), validates the part,
  updates only that part's entry and recomputes aggregate stats from cached per-part
  values (O(parts), not O(parts²) file reads; only changed file parsed).
- New `patch_chapter_part`:
  - args: `campaign`, `chapter_number`, `part_name`, plus one of:
    - `edits: [{find: string, replace: string, all?: bool}]` (exact literal match;
      errors if not found unless `allow_missing=true`)
    - `section: {heading: string, content: string}` (replace section body by heading)
  - returns: changed line/byte ranges, new hash, validation result, remaining issues.
- `save_chapter_part` gains optional `validate: bool` (default true) and returns
  `validation: {valid, issues...}` on every write. `finalize_chapter` returns
  structured `{status, chapter, issues, warnings, word_count, areas}` instead of only
  stringified errors; keep human message summary for backward compatibility.
- Support optional `content_path` on chapter part save (read markdown from a file inside
  campaign/tmp workspace) to avoid huge JSON args; path must be validated under allowed
  temp/campaign directories. Keep `content` working.

**Acceptance:**

- Unit test proves saving one part performs O(1) part reads and updates manifest stats.
- Fixing a single line with `patch_chapter_part` modifies only that line, preserves file
  hash semantics, and returns remaining issues.
- `finalize_chapter` failure on a mechanical issue reports `{file, line, issue}` and
  leaves the draft intact; a follow-up patch + finalize passes.

### WS5 — Deterministic chapter validators and auto-fixes

**Files:** `internal/validators/area.go`, new
`internal/validators/chapter_content.go`, `internal/services/chapter_parts.go`.

**Rules (stable codes) evaluated per part and at finalize:**

- Structure: 7-15 areas for chapters (`is_prologue` uses prologue-appropriate rules),
  area word budget per current spec (50-400 if retained, 150-600 aligned/removed),
  bidirectional `connections`, ordered/duplicate IDs.
- Narrative mechanics observed in the real run: missing `***Sub-trait.***` count,
  Faction Tracker rows matching decisions table, broken relative links, H1 count/duplicate,
  stray backticks/JSON-like artifacts, wrong year strings, level-gated spoilers.
- Output structured issues with `part`, `area_id`, `file`, `line`, approximate excerpt;
  auto-fix whitelist for H1, backticks, link path normalization, tracker row insertion
  from the decisions table, date normalization from canon brief.

**Acceptance:** a fixture reproducing the prologue gate findings fails deterministically
on save/finalize and passes after fixes; existing area validator tests remain green.

### WS6 — Orchestration, intake, outline and parallelization

**Files:** `agents/grimorio-architect.md`, `skills/grimorio-architect/SKILL.md`,
chapter/lore/setting/cartographer prompts, possibly new skill reference files.

**Tasks:**

1. **Batch intake:** after language, ask one consolidated message with six fields,
   defaults and templates; allow "defaults" or partial answers, re-ask only missing
   fields. Target <=2 user turns from start to generation.
2. **Outline gate:** add a cheap outline/plan artifact per chapter (area IDs, NPCs,
   encounters, links, word budget) validated deterministically before prose; chapter
   sub-agent expands from the approved outline.
3. **Parallelization:** keep dependent prose sequential where links/state require it,
   but start cartographer/divider/appendices from the approved outline where possible;
   run foundation docs in parallel with canon brief and shared name pool (already done).
4. **Generation budgets:** make chapter/prologue word targets configurable; default to
   concise machine-friendly ranges unless user asks long-form; include budgets in prompts
   so models stop overshooting.
5. **Model/profile policy:** support optional per-phase model profile configuration
   (e.g. fast model for mechanical fixes, stronger model for prose) outside hardcoded
   prompts; document defaults.
6. **Context compression:** pass compact canon brief + outline + relevant excerpt only;
   avoid re-sending full foundation docs into every subagent prompt.

**Acceptance:** intake <=2 turns; outline validation catches missing links/areas before
prose; parallel tasks respect dependencies; prompt tests updated.

### WS7 — Prompt/skill consolidation and subagent tooling

**Files:** `skills/grimorio-architect/SKILL.md`,
`skills/grimorio-chapters/SKILL.md`, `skills/grimorio-narrative-custodian/SKILL.md`,
`agents/grimorio-*.md`, docs, install path sync.

**Tasks:**

- Designate one normative source per rule (agent prompt = routing/constraints; skill =
  detailed reference) and remove duplicated/stale monolithic sections; move long
  examples/tables to `skills/<name>/references/*.md` loaded only when needed.
- Remove embedded Python pseudo-code from custodian skill; replace with CLI/MCP calls.
- Prefer `patch_chapter_part`, `save_chapter_part(content_path)`, `validate_canon`,
  `finalize_chapter` over shell/python edits; document shell as last resort and remove
  raw temp-dir recipes.
- Add a small CLI wrapper (`grimorio validate --campaign X --scope full --json`,
  `grimorio lint-chapter --campaign X --chapter N --json`) delegating to the same Go
  services so subagents stop hand-rolling grep/python.
- Update installed prompt copies and prompt contract tests (`architect_i18n_test.go`,
  new `agents` tool-list tests).

**Acceptance:** no contradictory area-count/word-budget/scope instructions; skill sizes
reduced materially; a normal chapter fix needs only MCP patch/validate calls.

### WS8 — Testing, CI and rollout guards

- Unit tests per new service: canon brief cache/invalidations, check_consistency file
  load count, structured issues, patch API, manifest stats, retry exhaustion,
  deterministic validators/fixers.
- Golden fixture test: miniature campaign -> validate -> parts -> failing issue -> patch
  -> finalize -> pass, with call/read-count bounds.
- Performance smoke: assert `check_consistency full` reader load count and
  `save_chapter_part` file read count; optional benchmark command in CI similar to
  existing benchmark workflow.
- Update docs and `odd/tasks` log; verify `go test ./...`, `go test -race` on new
  packages, lint.

## 6. Milestones and sequencing

| Milestone | Workstreams | Duration | Deliverable | Exit criteria |
|---|---|---|---|---|
| M0 Baseline + contract | WS1, WS2 | 2 days | Metrics scaffold; scope/is_prologue/retry/prompt fixes; batch intake spec | Baseline metrics from a test run; no stale contract refs; tests green |
| M1 Real canon gate | WS3 | 4 days | `campaign_brief`; file-scanning structured `validate_canon`; single-load `check_consistency` | Conflicting fixture caught in one call; loader count test passes |
| M2 Incremental chapters | WS4, WS5 | 4-5 days | Draft manifest, per-part validation, `patch_chapter_part`, deterministic fixers | Patch + finalize fixture passes; no full-part resend needed |
| M3 Pipeline speed | WS6, WS7 | 1-2 weeks | Batch intake, outline gate, parallel asset start, word budgets, prompt/skill consolidation, CLI validation | Target KPI improvements vs M0 baseline; no new contradictions |
| M4 Guardrails | WS8 | 2-3 days + ongoing | Golden pipeline/performance tests, docs, rollout verification | CI green with new guards; metrics dashboard/summary reproducible |

Dependencies: M1 depends on M0 instrumentation; M2 depends on M1 structured issue shape
and canon brief for date/name fixes; M3 depends on M2 patch/validation; M4 wraps all.

## 7. Work breakdown by file (implementation checklist)

### M0

- [ ] Add metrics storage + recording points + `metrics_summary`/`metrics_record` tools (`internal/services/metrics_service.go`, `internal/mcp/handlers/*`, `internal/mcp/server.go`).
- [ ] Add `ConsistencyScopeWotc` (or remove `wotc` everywhere) and validate scopes (`internal/domain/canon.go`, `internal/services/validation_engine.go`, `internal/mcp/server.go`, prompts/skills).
- [ ] Wire `is_prologue` through finalize handler/service and align docs (`internal/mcp/handlers/chapter_parts.go`, `internal/services/chapter_parts.go`, `agents/grimorio-architect.md`).
- [ ] Enforce retry exhaustion in `ConsistencyGateService.ProcessBatch` with terminal status and tests (`internal/domain/gate.go`, `internal/services/consistency_gate.go`).
- [ ] Add batch intake to architect prompt/skill and update `architect_i18n_test.go`.
- [ ] Fix `save_chapter_part` schema description (7 parts) and remove stale `save_chapter`/area-budget contradictions from skill bodies.

### M1

- [ ] Add `CampaignCanonBrief` generator/cache and `campaign_brief` MCP tool.
- [ ] Inject canon brief into every architect subagent prompt template + tests.
- [ ] Extend `validate_canon` handler/service with file scan mode, analyzer reuse, structured issue fields, auto-fix whitelist.
- [ ] Extend `domain.CheckResult` optional fields and `ValidationReport` structured issues; keep JSON backward compatible.
- [ ] Refactor `CheckConsistency`/`ConsolidationAdapter` to load files once per call and pass snapshot to analyzers; add read-count test.

### M2

- [ ] Add draft manifest load/update (`draft.json`) and incremental stats in `chapter_parts.go`.
- [ ] Add per-part deterministic validation on `save_chapter_part` and structured `FinalizeChapter` result/errors.
- [ ] Add `patch_chapter_part` handler/service/schema with `edits` and `section` modes + tests.
- [ ] Add optional `content_path` to chapter save tools with path sandboxing.
- [ ] Implement deterministic chapter validators/fixers in `internal/validators/` and wire to save/finalize.

### M3

- [ ] Rewrite architect/chapter custodian skills: one normative spec, trim duplication, remove Python pseudo-code, add reference files if needed.
- [ ] Add outline artifact + deterministic outline validation; update chapter flow to expand from outline.
- [ ] Start independent assets from outline; define parallel-safe boundaries in architect prompt.
- [ ] Make word-budget defaults configurable and update prompts/tests.
- [ ] Add optional per-phase model profile config and docs.
- [ ] Add `grimorio validate` / `grimorio lint-chapter` JSON CLI wrappers if not already present; document as preferred over shell snippets.

### M4

- [ ] Golden pipeline fixture + read-count/latency assertions.
- [ ] Update docs (`docs/features/mcp-tools.md`, `docs/dmg-phb-mechanics-reference.md` if affected, prompt docs) and `odd/tasks` log.
- [ ] Run full tests, race on new packages, lint, CI verification.

## 8. API and data contracts

### `validate_canon` (extended, backward compatible)

Input:
```json
{
  "campaign_id": "faro-del-fin-del-mundo",
  "content": "",
  "proposal_id": "lore",
  "proposal_type": "lore",
  "mode": "files",
  "files": ["lore.md", "setting-guide.md"],
  "severity_min": "warning",
  "include_analyzers": true,
  "auto_fix": false
}
```

Output:
```json
{
  "artifact_id": "lore.md",
  "overall_status": "rejected",
  "canon_revision": "sha256:...",
  "checks": [],
  "issues": [
    {
      "code": "entity_role",
      "rule": "canon_locked_fact",
      "severity": "critical",
      "file": "lore.md",
      "line": 12,
      "entity": "La Dama de la Bruma",
      "message": "...",
      "suggested_fix": "...",
      "auto_fixable": false
    }
  ],
  "suggestions": [],
  "applied_fixes": []
}
```

### `patch_chapter_part`

```json
{
  "campaign": "faro-del-fin-del-mundo",
  "chapter_number": 1,
  "part_name": "areas-1",
  "edits": [
    {"find": "Año 620", "replace": "Año 312", "all": true}
  ]
}
```

Alternative section mode:
```json
{
  "campaign": "...", "chapter_number": 1, "part_name": "closing",
  "section": {"heading": "## Cierre", "content": "..."}
}
```

Output includes `changed`, `bytes`, `hash`, `validation`, `issues`.

### `check_consistency` scope matrix

| Scope | Behavior |
|---|---|
| `lore_only` | Lore/timeline/entity text checks on loaded files |
| `wotc` | Chapter/WotC format checks on loaded chapter files |
| `full` | All checks above + integration + consolidation analyzers, each loading the campaign files once |

## 9. Metrics, baseline and targets

Measure before and after (M0 records baseline):

| Metric | Definition | Provisional target |
|---|---|---|
| Chapter wall-clock | intake done -> chapter finalized | -40% to -60% |
| Gate rounds per chapter | gate invocations until approved | <=1.5 mean (observed 2-3+) |
| First-pass gate rate | approved on attempt 1 / total | >=80% |
| Full-part rewrites | `save_chapter_part` calls rewriting unchanged part after issue | 0 for mechanical issues |
| `save_chapter_part` reads | file reads per save | O(1) part files, no whole-draft reread |
| `check_consistency full` reads | campaign file loads per call | 1x per call |
| Intake turns | user turns before generation starts | <=2 |
| Shell workarounds | `/tmp` grep/python/cat commands by subagents | 0 normal path |
| Prompt contract conflicts | tests/audit findings | 0 |

## 10. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Deterministic auto-fix corrupts prose | Whitelist only mechanical patterns; return diff/`applied_fixes`; never auto-edit semantic text |
| Canon brief token bloat | Budgeted deterministic renderer, sorted fixed fields, cache; test size bound |
| Stale cache after canon/state changes | Key cache on `canon_revision` + state revision hash; invalidate atomically |
| Backward compatibility for tools/tests | Keep existing args/results; add optional fields/modes; update prompt tests deliberately |
| Removing old skill content breaks users | Move long examples to reference files; keep agent routing explicit; run all prompt/i18n tests |
| Parallel generation causes cross-part links drift | Generate from approved outline; serialize parts sharing NPC/area references; validate links at finalize |
| Retry exhaustion blocks recovery | Terminal result gives user escalation instructions; user can start a new batch/attempt explicitly |

## 11. Open decisions (defaults proposed)

1. **WotC scope:** default proposal is add `ConsistencyScopeWotc`; fallback is map WotC
   checks under `full` and remove the scope from prompts. Pick one before M0 coding.
2. **Area word budget:** current docs conflict (50-400 vs 150-600). Default proposal:
   choose 50-400 for chapter parts and keep prologue rules separate; update all prompts/tests.
3. **`content_path`:** allow only under `<campaign>/tmp/` or `/tmp/opencode/`? Default
   proposal: allow `<campaign>/.tmp/` sandbox and reject traversal; prompt subagents to
   write there via `write`/`save` tools, not arbitrary `/tmp`.
4. **Model profile config:** default to existing runtime model; add optional config keys
   only, no forced provider changes.

## 12. Definition of Done

- [ ] M0-M2 implemented with tests, lint and race checks green.
- [ ] A fixture campaign reproduces the real failure modes and passes after the new
      deterministic gate/patch flow with no full-part rewrites.
- [ ] Metrics summary demonstrates target improvements against recorded baseline.
- [ ] Architect/chapter/custodian prompts and skills are consistent, trimmed and covered
      by prompt contract tests.
- [ ] CI remains green on Go 1.24/1.25 and Ubuntu/Windows builds; golden/performance
      guards added in M4.


---

## 13. Implementation status (branch `feat/architect-roadmap-updates`)

Implemented:

- **WS1 Metrics:** `internal/services/metrics_service.go`, `metrics_record`/`metrics_summary`, JSONL at
  `<campaign>/state/run_metrics.jsonl`, instrumentation on validate_canon/check_consistency/chapter
  save/patch/finalize.
- **WS2 Contracts:** `ConsistencyScopeWotc` + scope validation, `is_prologue` wired through
  `finalize_chapter`, terminal `retry_exhausted` handling in `ConsistencyGateService`, batch intake
  and prompt/schema updates.
- **WS3 Real gate:** `campaign_brief` + cached `CanonBrief`; `validate_canon` files mode with
  structured issues, auto-fix whitelist, forbidden terms, timeline drift, broken links, H1 checks,
  level-gated spoilers; `CheckConsistency` reuses one loaded file snapshot across analyzers;
  WotC checks scan `chapters/` as well as legacy `areas/`.
- **WS4/WS5 Chapter engine:** `draft.json` incremental manifest, per-part validation, `content_path`,
  `patch_chapter_part` edits/section replacement, structured `ChapterValidationError`, deterministic
  area/link/backtick/sub-trait checks, finalize warnings without failing on non-blocking findings.
- **WS7 Prompt/skill cleanup (partial):** batch intake, canon-brief injection, sequential/patch
  contracts, stale area/word-count references corrected, embedded custodian Python pseudo-code
  replaced with MCP/tool instructions.
- **Tests:** `internal/services/architect_roadmap_test.go`,
  `internal/mcp/handlers/architect_handlers_test.go`, chapter part/patch/validation tests,
  installer/update tests.

M3/M4 follow-up implemented in the same branch:

- **Outline stage:** `save_chapter_outline` / `get_chapter_outline` persist and validate
  `<campaign>/chapters/.draft/chapter_NN/outline.json` (area count/IDs, connections,
  word budgets); prompt flow validates outline before prose and lets cartography start
  from the approved outline.
- **Configurable budgets & phase model profiles:** `architect_config_get` /
  `architect_config_set` persist `state/architect_config.json` (area/chapter budgets,
  min subtraits, `phase_models`, `outline_required`); chapter validation consumes it.
- **CLI:** `grimorio lint-chapter --campaign X --chapter N --json` (plus `lint_chapter`
  MCP tool) returns structured issues/warnings/outline and exit code 1 when invalid.
- **Metrics completion:** `WithMetrics` wraps campaign `save_*` and `compile_pdf`;
  `metrics_summary` is embedded in `validate_canon`, `check_consistency` and
  `finalize_chapter` results.
- **Canon brief cache:** revision+budget keyed cache file is read on subsequent calls
  (`cached: true`) and invalidated by canon revision.
- **WS5 completion:** Faction Tracker arithmetic/trend/duplicate-row checks, blocking
  sub-trait minimum, chapter word budget, and `finalize_chapter(auto_fix=true)` for
  duplicate H1, stray backticks, tracker Delta/Trend and unambiguous root-relative links.
- **M4 guardrails:** golden pipeline test (`TestGoldenArchitectPipeline`), CLI/outline/
  config auto-fix tests and `BenchmarkArchitectChapterLint`; CI already runs `-race`
  over all non-cmd packages and the benchmark workflow.
- **Follow-up hardening:** `outline_required` now blocks `finalize_chapter` and flags
  `lint_chapter` when enabled; `architect_config_get(phase=...)` resolves
  `model`/`model_configured` for orchestrator dispatch; `PlayerMapService` exports
  detailed PNG (`ExportMapPNG`/`ExportMapWithCampaign`, legacy `ExportMap` forwards).

