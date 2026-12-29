# Story Definition — Guided Interview or Pasted Paragraph

Status: Implemented
Scope: `grimorio-architect` story-definition intake, guided loop, Story Brief approval gate, one-shot fast path, docs and root prompt test
Last updated: 2026-12-29

The architect no longer turns a two-sentence "Brief idea" straight into canon.
It first asks how the story is defined — **Guided by AI** or **Paste a
paragraph** — converges both modes on the same **Story Brief**, and waits for
explicit user approval before `create_campaign` or `generate_adventure_bible`.

## Quick path

1. The user picks a language (mandatory first question).
2. The architect asks the **Story Definition** choice:
   - **Guided by AI** — focused interview rounds until the premise is solid.
   - **Paste a paragraph** — extract the brief from an existing paragraph.
3. Both modes complete the **Story Solidity Checklist**.
4. The architect shows the compact **Story Brief** and asks for explicit
   approval or edits.
5. Only after approval: `create_campaign` → `generate_adventure_bible` →
   normal campaign or one-shot workflow.

## Problem

- The old intake asked for a 2-3 sentence "Brief idea" and generated
  immediately; vague, incomplete or contradictory premises passed into canon.
- There was no guided interview loop with a quality bar and no explicit path
  for users who already have a written paragraph.

## Two modes

| Mode | What it does |
|---|---|
| **Guided by AI** | Interviews the user round by round until every checklist item passes, rejecting vague answers, offering concrete options/defaults, re-checking after each answer, never repeating answered questions, and resolving contradictions with the user. |
| **Paste a paragraph** | Parses the user's paragraph into the Story Brief fields, asks only for missing or contradictory essentials, never re-asks what the paragraph already states, and flags protected names or generic premises with an original SRD-safe alternative. |

## Story Solidity Checklist (both modes)

All ten items must be concrete, defined and non-contradictory:

1. **Premise & logline** — who the PCs are, what they must achieve, why now
2. **Setting & time** — place, era, mood, one distinctive world detail
3. **Central conflict & opposing force** — goal, resources, leverage
4. **Stakes & urgency** — failure consequence plus deadline/pressure
5. **Inciting incident & opening hook** — first scene/quest
6. **Player role & hooks** — why characters care; 2-3 personal/background hooks
7. **Tone, themes & content boundaries**
8. **Scope & ending** — one of the five formats (`oneshot`,
   `oneshot-continuable`, `short`, `short-cliffhanger`, `long`), chapter count
   inside range, ending type
9. **Player level & mechanics** — level range, magic level, homebrew needs
10. **Quality & legality** — original or SRD 5.2.1-safe, no protected names,
    distinct twist/angle instead of generic cliché

## Guided loop rules

- Start from any seed (even "I don't know" or a single image).
- Ask compact rounds of at most 3-4 focused questions only for missing, vague
  or contradictory checklist items; offer 2-3 concrete options or a sensible
  default when helpful and mark proposed defaults clearly.
- Re-check the whole checklist after each answer; stop only when every item
  passes and no contradiction remains.
- Never repeat answered questions; resolve contradictions with the user.
- If the user says "use defaults" or wants speed, fill remaining gaps with
  coherent proposed defaults marked in the brief for approval.
- Paragraph mode asks only missing/contradictory essentials and flags protected
  names or generic premises with an original SRD-safe alternative.
- Never create the campaign or call `generate_adventure_bible` before the
  Story Brief is explicitly approved.

## Story Brief approval gate

The compact structured brief contains: campaign name/title, logline, setting &
time, tone/themes/content boundaries, level & mechanics, format + chapter count
+ ending type, central conflict/opposing force/stakes/urgency, inciting
incident/opening hook, 2-3 player hooks, unique angle, seeds/arcs plan (for
continuable/cliffhanger/long), and legal note (original or SRD 5.2.1-safe).

The user confirms or edits it. The approved brief is authoritative for
`generate_adventure_bible`, `campaign_brief`, chapter outlines and subagent
prompts. Any edit re-checks the affected Story Solidity Checklist items.

## One-shot behavior

The same Story Definition choice and Story Brief approval gate apply to
`oneshot` and `oneshot-continuable`:

- **Guided by AI** asks only the minimum story questions needed for a solid
  one-shot and defaults the rest.
- **Paste a paragraph** extracts the brief and asks only gaps.
- Generation starts only after the Story Brief is approved.

## Prompts and docs touched

- `agents/grimorio-architect.md` — Story Definition section, checklist, guided
  loop, approval gate and one-shot reference.
- `skills/grimorio-architect/SKILL.md` — same contract in the detailed
  reference.
- `.claude-plugin/commands/grimorio.md` — same intake and approval gate in the
  `/grimorio` command.
- `docs/getting-started.md` — English and Spanish intake explanations.
- `README.md`, `README.es.md` — feature summary mentions both modes.
- `story_definition_test.go` — root prompt test asserting the contract.

## Acceptance criteria

1. Architect agent, skill and `/grimorio` command present both story-definition
   options clearly (**Guided by AI** vs **Paste a paragraph**).
2. A ten-item Story Solidity Checklist and guided loop rules are explicit; the
   loop continues until the idea is solid/valid with no contradictions.
3. Paragraph mode extracts the same Story Brief and asks only missing
   essentials.
4. The Story Brief approval gate blocks `create_campaign` /
   `generate_adventure_bible` until explicit user approval.
5. The one-shot fast path references the same story-definition choice and
   approval gate.
6. Docs and READMEs explain both modes; the root test asserts the architect
   materials include both modes, checklist, loop and approval gate.
7. Existing Go tests and prompt/compliance tests stay green.

## Verification

Executed 2026-12-29 on `feat/story-definition`:

- `go test . -count=1 -timeout 300s` → `ok` (includes new
  `TestStoryDefinitionContract` and `TestSkillsNoSpanishProse`).
- `go test ./... -count=1 -timeout 540s` → all packages `ok`.
- `go vet ./...` → clean; `go build ./cmd/grimorio` → OK.
- `gofmt -l story_definition_test.go` → empty.
- `grep -rnw -i gnp` over prompts/docs/test → no matches.
- New root test: `story_definition_test.go` asserts both modes, the Story
  Solidity Checklist (all 10 criteria), guided loop rules and the Story Brief
  approval gate in the architect agent, architect skill and `/grimorio` command.

## Next step

Use `/grimorio` with either mode: answer the guided interview until the Story
Brief is solid, or paste an existing paragraph and confirm the extracted brief
before generation. See [Getting Started](getting-started.md).
