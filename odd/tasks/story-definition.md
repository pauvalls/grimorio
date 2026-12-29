# Feature: AI-guided story definition or existing-paragraph intake

## Objective

Extend the `grimorio-architect` story-generation intake with two ways to define
the story idea:

1. **Guided by AI** — the architect interviews the user with focused question
   rounds until the story premise is complete, solid, valid and high quality
   (a Story Solidity Checklist with no gaps or contradictions), then presents a
   structured **Story Brief** for explicit approval.
2. **Paste a paragraph** — the user provides an existing paragraph/summary; the
   architect extracts the same Story Brief, asks only for missing or
   contradictory essentials, and presents it for approval.

Both modes converge on the same Story Brief approval gate before
`create_campaign` / `generate_adventure_bible`, preserving the existing
narrative-consistency machinery and SRD/original-content policy.

## Problem

- The current intake asks for a 2-3 sentence "Brief idea" and immediately
  generates; vague or incomplete premises pass straight into canon.
- There is no guided interview loop with a quality bar, and no explicit path for
  users who already have a written paragraph.

## Design

### Story definition choice (first, after language)

Ask how the story is defined:

- **Guided by AI (interview)** — asks focused questions round by round until
  the checklist passes; rejects vague answers, offers concrete options/defaults
  when helpful; re-checks after each answer; never repeats answered questions;
  resolves contradictions with the user.
- **Paste a paragraph** — parse the user's paragraph into the Story Brief fields
  and ask only for missing/contradictory essentials; never re-ask what the
  paragraph already states; flag protected names/generic premises and propose
  an original SRD-safe alternative.

### Story Solidity Checklist (both modes)

All items must be concrete, defined and non-contradictory:

1. Premise & logline (who the PCs are, what they must achieve, why now)
2. Setting & time (place, era, mood, one distinctive world detail)
3. Central conflict & opposing force (goal, resources, leverage)
4. Stakes & urgency (failure consequence + deadline/pressure)
5. Inciting incident & opening hook (first scene/quest)
6. Player role & hooks (why characters care; 2-3 personal/background hooks)
7. Tone, themes & content boundaries
8. Scope & ending (format among oneshot / oneshot-continuable / short /
   short-cliffhanger / long, chapter count inside range, ending type)
9. Player level & mechanics (level range, magic level, homebrew needs)
10. Quality & legality (original or SRD 5.2.1-safe, no protected names,
    distinct twist/angle instead of generic cliché)

### Guided loop rules

- Start from any seed (even "I don't know" or a single image).
- Ask compact rounds of at most 3-4 focused questions only for gaps, vague or
  contradictory checklist items; offer 2-3 concrete options or a sensible
  default when helpful and mark proposed defaults clearly.
- Re-check the whole checklist after each answer; stop only when every item
  passes and no contradiction remains.
- If the user says "use defaults" / wants speed, fill remaining gaps with
  coherent proposed defaults marked in the brief for approval.
- Do not create the campaign or call `generate_adventure_bible` before the
  Story Brief is explicitly approved.

### Story Brief (approval gate)

Compact structured brief shown before generation: campaign name/title, logline,
setting & time, tone/themes/content boundaries, level & mechanics, format +
chapter count + ending type, central conflict/opposing force/stakes/urgency,
inciting incident/opening hook, 2-3 player hooks, unique angle, seeds/arcs plan
(for continuable/cliffhanger/long), legal note (original or SRD 5.2.1-safe).
User confirms or edits; approved brief is authoritative for
`generate_adventure_bible`, `campaign_brief`, chapter outlines and subagent
prompts. Edits re-check affected checklist items.

### One-shot fast path

The story-definition choice still applies for `oneshot` /
`oneshot-continuable`: guided mode asks only the minimum story questions needed
for a solid one-shot (defaulting the rest); paragraph mode extracts and asks
only gaps. Same Story Brief approval gate before generation.

## Tasks

- [x] T1 — Write task doc and design.
- [x] T2 — Update `agents/grimorio-architect.md`,
  `skills/grimorio-architect/SKILL.md`, `.claude-plugin/commands/grimorio.md`.
- [x] T3 — Update docs (`docs/story-definition-roadmap.md`,
  `docs/getting-started.md`, README.md, README.es.md) and add root prompt test.
- [x] T4 — Verification: root prompt/compliance tests, full Go suite, vet/build.
- [x] T5 — Release: merge branch to main, update CHANGELOG to v5.13.0, create
  and push tag v5.13.0, install locally.

## Acceptance criteria

1. Architect agent, skill and `/grimorio` command present the two story
   definition options clearly (Guided by AI interview vs Paste a paragraph).
2. A Story Solidity Checklist (10 criteria) and guided loop rules are explicit;
   the loop continues until the idea is solid/valid with no contradictions.
3. Paragraph mode extracts the same Story Brief and asks only missing essentials.
4. A Story Brief approval gate blocks `create_campaign` /
   `generate_adventure_bible` until explicit user approval.
5. One-shot fast path references the same story-definition choice and approval.
6. Docs/READMEs explain both modes; root test asserts the architect materials
   include both modes, checklist, loop and approval gate.
7. Existing Go tests and prompt/compliance tests stay green.
8. New release tag v5.13.0 includes campaign formats + story definition.

## Verification

Executed 2026-12-29 on `feat/story-definition`:

- `go test . -count=1 -timeout 300s` → `ok` (14.579s on full run; includes `TestStoryDefinitionContract`).
- `go test ./... -count=1 -timeout 540s` → all packages `ok`.
- `go vet ./...` → clean; `go build -o /tmp/opencode/grimorio-build-v5.13.0 ./cmd/grimorio` → `BUILD_OK`.
- `gofmt -l story_definition_test.go` → empty.
- `grep -rnw -i gnp` over agents/skills/docs/README/.claude-plugin/test → no matches.
- New root test `story_definition_test.go` asserts both modes, 10-item Story Solidity Checklist, guided loop rules and Story Brief Approval Gate across agent, skill and `/grimorio` command.

## Release

- Merged `feat/story-definition` (includes `feat/campaign-formats`) into `main` at `36106eb`.
- Changelog updated to `v5.13.0`; annotated tag `v5.13.0` created at `d6a4f77` and pushed to origin; `main` pushed to origin.
- Installed locally: `~/.local/bin/grimorio` reports `version v5.13.0 (commit: d6a4f77)`; updated `~/.config/opencode/agents/grimorio-architect.md`, `grimorio-chapters.md`, skills and `commands/grimorio.md` (verified `Story Solidity Checklist` present).
