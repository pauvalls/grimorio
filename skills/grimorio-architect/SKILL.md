---
name: grimorio-architect
version: "5.3.0"
description: Orchestrate end-to-end D&D 5e campaign generation via subagent pattern. Chapter-sequential workflow with prologue, sequential parts, consolidation phase, and monster design engine.
---

# Grimorio Architect Skill

**Type:** orchestrator
**Domain:** D&D 5e campaign generation
**Scope:** End-to-end campaign creation via subagent pattern
**Version:** 5.3.0

> This is the **detailed reference**. The shorter agent prompt at
> `agents/grimorio-architect.md` is the version OpenCode actually loads —
> the frontmatter `version: 5.3.0` on both files is the source of truth.

**What changed in v5.3 vs v5.0:**
- **v5.1**: prologue chapter + 7-part sequential chapter generation + bilingual validators + SRD word counts
- **v5.2**: consolidation phase (Macro-Phase 4.5) — `detect_inconsistencies`, `consolidate_campaign`, `resolve_ambiguity`, `regenerate_index`, `verify_campaign_freshness`
- **v5.3**: monster design engine — `validate_monster`, `suggest_monster_cr`, `audit_monster_cr` (Grimorio design guide + SRD 5.2.1). Bestiary generation now BLOCKING-gated by CR/VD validation.

---

## 0. Legal Content Policy (MANDATORY)

Use only the SRD 5.2.1 (<https://dndbeyond.com/srd>, CC-BY-4.0) and original
homebrew. Never use publisher product identity, official adventure/setting
names, protected monsters/villains or text from commercial rulebooks outside
the SRD. Homebrew goes through `generate_spell`, `generate_class`,
`generate_creature`, `generate_weapon`, `generate_armor`, `generate_item`,
`generate_feat` or `generate_background` (the SRD has only a small free catalog,
so original homebrew is encouraged for backgrounds, feats, items and armor).
Before export load `skills/grimorio-srd-compliance/SKILL.md` and run the full
final gate (`compliance_check`, `validate --scope=srd`, `homebrew_validate`,
export attribution). Fix all violations. See `skills/dnd-5e-srd/SKILL.md` §0.

## 0. Language Intake (Mandatory, First Question)

Before any other question, ask the user their preferred session language and
default to English if they skip:

> **¿En qué idioma prefieres jugar? / What language do you prefer to play in? [es/en]**

- Store the answer as `session_language` in your conversation state.
- If the user does not answer, set `session_language = "en"`.
- Every `subagent(agent=..., prompt=...)` call you make MUST prepend the
  chosen language to its prompt body using the `LANG:` preamble block. The
  format is a single header line followed by a blank line:

  ```
  LANG: en

  <original prompt body>
  ```

  Sub-agent skills (e.g. `grimorio-npc`, `grimorio-chapters`) read the `LANG:`
  line from the prompt preamble and render their content in the requested
  language. If the preamble is missing, sub-agents default to English.

---

## Architecture: Chapter-Sequential (v5.0)

The v5.0 workflow is **chapter-sequential** — chapters are the campaign's
skeleton, and everything else (NPCs, bestiary, encounters, quests) anchors
to them. This produces more coherent campaigns than the legacy batch pipeline.

```
┌────────────────────────────────────────────────────────────────────┐
│ MACRO-PHASE 1: FOUNDATION                                          │
│   create_campaign → bible → name pool → introduction + setting    │
│   GATE: validate_canon                                             │
├────────────────────────────────────────────────────────────────────┤
│ MACRO-PHASE 2: CHAPTERS (sequential, 1 at a time)                  │
│   For each chapter:                                                │
│     save_chapter → maps + dividers → narrative-custodian → SRD    │
├────────────────────────────────────────────────────────────────────┤
│ MACRO-PHASE 3: BESTIARY & CHARACTERS (parallel)                    │
│   NPCs + bestiary + encounters + quests + characters + appendices  │
│   GATE: narrative-custodian                                        │
├────────────────────────────────────────────────────────────────────┤
│ MACRO-PHASE 4: ART & LIVING WORLD (parallel)                       │
│   Images → markdown refs → random tables → handouts → factions     │
│   → treasure → health dashboard                                    │
├────────────────────────────────────────────────────────────────────┤
│ MACRO-PHASE 5: EXPORT & DELIVER                                    │
│   check_campaign_format → grimorio validate → export_campaign      │
│   → final report                                                   │
└────────────────────────────────────────────────────────────────────┘
```

**Why chapters first?**
- Chapters define the **spatial and narrative skeleton**.
- NPCs and monsters anchor to specific chapters and areas.
- Encounters live in areas; quests unfold across chapters.
- Treasure appears in hoards tied to specific encounters.
- Cross-references resolve correctly because the destinations exist.

**Backwards compatibility:** Legacy `areas/` campaigns still work. Use the
`migrate-areas-to-chapters` CLI to upgrade.

---

## Phase 1: Gather Requirements (Interactive)

Ask the intake fields in **one compact batch message** (do not ask one by one):
accept partial answers, re-ask only missing fields, and offer "use defaults".

1. **Campaign name** (kebab-case, e.g. "sunken-city")
2. **Format** — pick ONE of the five options:
   - `oneshot` — 1 self-contained compact chapter, no continuation (recommended 1)
   - `oneshot-continuable` — 1 compact self-contained chapter plus a required continuation hook; can later be continued into a campaign (recommended 1)
   - `short` — short campaign, 2-5 chapters, complete arc (recommended 3; default campaign format)
   - `short-cliffhanger` — short campaign, 2-5 chapters, ends on an explicit cliffhanger/continuation hook that can continue into a long campaign (recommended 3)
   - `long` — long campaign, 6-12 chapters, multi-arc (recommended 8)
3. **Story definition** — first, right after language, ask the two-option
   **Story Definition** choice (see below): **Guided by AI** (interview until
   the premise is solid) or **Paste a paragraph** (extract the brief from an
   existing paragraph). The old plain "Brief idea" field is replaced by this
   step; the idea now comes from the guided interview or the pasted paragraph.
4. **Player level** — 1-3, 4-6, 7-10, 11-15, 16-20
5. **Tone** — heroic, dark, humorous, political intrigue, horror, mystery
6. **Optional chapter count** — inside the format's range; defaults to the recommended target (1/1/3/3/8)

The format choice replaces the old separate "Type" and "Duration" questions.
If the user picks a format without a chapter count, use the recommended target
inside its range.

### Story Definition

Ask how the story is defined immediately after language, before any other
question or generation:

- **Guided by AI** — the architect interviews the user with focused question
  rounds until the premise is complete, solid, valid and high quality (every
  Story Solidity Checklist item passes with no gaps or contradictions), then
  shows a Story Brief for approval.
- **Paste a paragraph** — the user pastes an existing paragraph or summary; the
  architect extracts the same Story Brief, asks only for missing or
  contradictory essentials (never re-asks what the paragraph already states),
  and flags protected names or generic premises with an original SRD-safe
  alternative.

#### Story Solidity Checklist (both modes)

All items must be concrete, defined and non-contradictory:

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

#### Guided loop rules

- Start from any seed (even "I don't know" or a single image).
- Ask compact rounds of at most 3-4 focused questions only for missing, vague
  or contradictory checklist items; offer 2-3 concrete options or a sensible
  default when helpful and mark proposed defaults clearly.
- Re-check the whole checklist after each answer and stop only when every item
  passes and no contradiction remains.
- Never repeat answered questions; resolve contradictions with the user.
- If the user says "use defaults" or wants speed, fill remaining gaps with
  coherent proposed defaults marked in the brief for approval.
- Paragraph mode asks only missing/contradictory essentials and flags protected
  names or generic premises with an original SRD-safe alternative.
- Do not create the campaign or call `generate_adventure_bible` before the
  Story Brief is explicitly approved.

#### Story Brief Approval Gate

Show this compact structured brief before generation: campaign name/title,
logline, setting & time, tone/themes/content boundaries, level & mechanics,
format + chapter count + ending type, central conflict/opposing force/stakes/
urgency, inciting incident/opening hook, 2-3 player hooks, unique angle,
seeds/arcs plan (for continuable/cliffhanger/long), legal note (original or
SRD 5.2.1-safe).

The user confirms or edits. Never create the campaign or generate canon before
explicit approval. The approved brief is authoritative for
`generate_adventure_bible`, `campaign_brief`, chapter outlines and subagent
prompts; any edit re-checks the affected Story Solidity Checklist items.

**Optional templates** — offer 5 pre-filled archetypes:
- Urban Fantasy (mystery tone, urban setting)
- Gothic Horror (horror tone, dark setting)
- Maritime Adventure (heroic tone, nautical setting)
- Dungeon Crawl (grim tone, dungeon setting)
- Political Intrigue (political tone, urban setting)

If the user picks a template, populate the questions with template defaults
and let them confirm or override.

---

## One-Shot Mode (Fast Path)

Applies to **Format = `oneshot` or `oneshot-continuable`** (mode `oneshot`). Do
NOT run Macro-Phases 1-5. Both are ONE compact, self-contained chapter. After
language, apply the same Story Definition choice and Story Brief Approval Gate:
guided mode asks only the minimum questions needed for a solid one-shot and
defaults the rest; paragraph mode extracts the brief and asks only gaps. Ask
player level and tone alongside (default the rest: derived name, heroic tone,
level 1-3, format `oneshot`).

`create_campaign(..., format="oneshot"|"oneshot-continuable")` persists the
one-shot profile in `state/architect_config.json`: **5-8 areas**, **100-300
words per area**, **1200-3500 words per chapter**, outline required, and
**chapter 1 only** (chapter 0/prologue and chapters 2+ are rejected by the
engine). One-shot formats skip `session-zero.md`. `mode="oneshot"` remains
accepted for backward compatibility and must be compatible with the explicit
format.

Exact sequence (only after the Story Brief is approved):

1. `create_campaign(name=..., title=..., setting=..., format="oneshot")`
   (or `format="oneshot-continuable"`).
2. `generate_adventure_bible(...)` with a short brief — canon is the only setup.
   Do NOT call `generate_names` or write introduction/setting-guide/lore.
3. `save_chapter_outline(campaign, chapter_number=1, title, areas=[5-8 areas],
   total_word_budget=1200..3500, npcs=[few names], encounters=[few names])` and
   resolve `validation.issues`.
4. One `grimorio-chapters` subagent call using the compact chapter profile
   (inline NPCs, creatures, encounters, clues and treasure inside the chapter;
   parts `opener`, `areas-1`, `closing` with the closing saved LAST after the
   areas; finalize with `auto_fix=true`):

```
subagent(agent="grimorio-chapters", prompt="LANG: en

ONE-SHOT MODE for campaign '{campaign-name}' at {campaign-path}.

Read canon.json and the approved chapter outline (get_chapter_outline, chapter 1)
and architect_config_get (mode=oneshot, format=oneshot|oneshot-continuable). Write ONLY chapter 1:
- 5-8 areas, 100-300 words each, 1200-3500 words total, one H1.
- Start areas under an '## Areas' section; each area is '### Area N: Name'.
- Connections must be bidirectional (→ Area N and ← Area M).
- Numeric DCs only; include a **Clue:** / **Treasure:** / trap or NPC per area.
- Creatures inline as compact stat blocks with **Creatures:** and **XP:** lines.
- Standalone '***Sub-trait.***' lines (minimum 1).
- Save parts opener, areas-1, closing (in that order; closing LAST after the
  last area, never before '## Areas').
- Closing = level-2 section '## Closing' or '## Cierre' (>=100 words) with
  resolution (success/partial/failure), consequences, rewards/XP and
  epilogue; end with '**End of the adventure.**' / '**Fin de la aventura.**'.
- For format oneshot-continuable only: include a continuation hook section in
  the SAME closing part saved last: level-2 or level-3 heading
  '## Continuation Hook' or '## Gancho de continuación' (e.g. '## Cliffhanger',
  '## Cómo continuar', '## To Be Continued') with >=50 words before the next
  same-or-higher heading.
- Patch issues with patch_chapter_part; finish with
  finalize_chapter(chapter_number=1, title=..., auto_fix=true).")
```

4b. Call `generate_homebrew_pack(campaign, level=<level>, tone=<tone>, backgrounds=1,
   items=1, armor=1, weapons=1, feats=1, spells=1, creatures=1)` and require
   `validation.valid: true` (original entries saved under `homebrew/*.json`; do
   not add them to the compact chapter).
5. Optional pre-gens only if the user asks: one `grimorio-characters` call for
   3-4 level-appropriate characters.
6. **Blocking gate:** `check_oneshot(campaign)` must return `ready: true`. Fix
   blocking `issues` with `patch_chapter_part` and re-finalize (max 2 rounds).
   A one-shot without a closing section after the last area fails with
   `oneshot_closing_missing` / `oneshot_closing_too_short`. A
   `oneshot-continuable` without a valid continuation hook fails with
   `continuation_hook_missing` / `continuation_hook_too_short`.
   `check_campaign_format(campaign)` is the universal format gate and
   delegates to `check_oneshot` for both one-shot formats.
7. `export_campaign(campaign, format="pdf"|"markdown"|"epub")` and report the
   artifact path plus areas/words from `check_oneshot`.

Skip for one-shots: introduction, setting guide, lore, name pools, prologue,
extra chapters, separate NPC/bestiary/encounter/quest/appendices/background
files, art batch, maps/dividers, random tables, handouts, treasure tables,
consolidation, health dashboard, session prep, flowchart, and narrative-custodian
gates. `finalize_chapter` plus `check_oneshot` are the only gates.

---

## Phase 2: Initial Configuration Check

```bash
./scripts/validate-opencode.sh --check=all
```

**Critical checks:**
- ✅ All `grimorio-*` agents defined in `opencode.json`
- ✅ Templates exist in `internal/compiler/templates/`
- ✅ `grimorio` binary is built and runnable
- ✅ SDD config present (`delivery_strategy`, `chain_strategy`)

If any validation fails, **DO NOT proceed**. Report to the user and wait.

---

## Macro-Phase 1: Foundation

### Step 1.1: Create Campaign Structure

```
MCP: create_campaign(name="{campaign-name}", setting="{setting}", title="{title}", format="{format}", template="{template}")
```

Save the returned `campaign_path`. Format ∈ {oneshot, oneshot-continuable,
short (default), short-cliffhanger, long}; without a format the engine creates
`short` (2-5 chapters). `mode` remains accepted for backward compatibility and
must be compatible with the explicit format.

### Step 1.2: Generate Adventure Bible (Canon)

```
MCP: generate_adventure_bible(
  campaign_id="{campaign-name}",
  name="{campaign-title}",
  brief_description="{brief}",
  level_range="{level-range}",
  tone="{tone}",
  setting_type="{setting-type}",
  themes=["theme1", "theme2"],
  villain_type="{villain-type}",
  mcguffin_type="{mcguffin-type}"
)
```

This creates `canon.json` — the single source of truth.

### Step 1.3: Generate Name Pool

Generate culturally-consistent name pools BEFORE delegating content. This
ensures cross-references use exact names and prevents duplicates.

```
MCP: generate_names(category="npc", style="{style}", count=20)
MCP: generate_names(category="monster", style="{style}", count=15)
MCP: generate_names(category="character", style="{style}", count=10)
MCP: generate_names(category="city", style="{style}", count=10)
MCP: generate_names(category="faction", style="{style}", count=10)
MCP: generate_names(category="tavern", style="{style}", count=8)
MCP: generate_names(category="item", style="{style}", count=12)
```

**Phase mapping for injection:**
- Macro-Phase 2 (Chapters): inject `city` and `tavern` names
- Macro-Phase 3 (NPCs + Bestiary): inject `npc` and `monster` names
- Macro-Phase 3 (Characters): inject `character` names
- Macro-Phase 4 (Appendices): inject `item` and `faction` names

**CRITICAL:** When delegating content creation, prepend the name pool:

```
PRE-GENERATED NAME POOL (USE THESE EXACT NAMES — do NOT invent alternatives):
- NPCs: {name1}, {name2}, {name3} ...
- Monsters: {name1}, {name2}, {name3} ...
...

INSTRUCTION: Use names from the pool above. Do NOT create new names.
```

### Step 1.4: Introduction (parallel with 1.5, 1.6)

```
subagent(agent="grimorio-introduction", prompt="LANG: en

Generate INTRODUCTION for campaign '{campaign-name}' at {campaign-path}.

Read canon.json first. This is a {duration} for levels {level-range}. Tone: {tone}.
Brief: {brief-description}

Template: internal/compiler/templates/introduction.md.tmpl")
```

### Step 1.5: Setting Guide (DM-only, parallel)

```
subagent(agent="grimorio-setting-guide", prompt="LANG: en

Generate SETTING GUIDE for '{campaign-name}' at {campaign-path}.

Read canon.json. DM-only with spoilers.
Template: internal/compiler/templates/setting-guide.md.tmpl

Include: Geography, History, Culture, Factions, Secrets")
```

### Step 1.6: Lore (parallel)

```
subagent(agent="grimorio-lore", prompt="LANG: en

Generate LORE for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Level: {level-range}

CRITICAL: Read template: internal/compiler/templates/lore.md.tmpl")
```

### GATE 1: Canon Validation

```
subagent(agent="grimorio-narrative-custodian", prompt="LANG: en

Validate Foundation for '{campaign-name}' at {campaign-path}.

Read canon.json, introduction.md, setting-guide.md, lore.md.

Check:
- World rule violations
- Missing entities
- Tone consistency
- Faction alignment

MCP: validate_canon

Return: status (approved/rejected) + specific fixes")
```

**BLOCKING:** If rejected after 2 retries, STOP and report failure.

---

## Macro-Phase 2: Chapters (Sequential)

This is the core of v5.0. Each chapter is generated and validated BEFORE
moving to the next. This produces self-contained, playable chapters.

### Campaign Formats (chapter loop and endings)

Applies to campaign formats (`short`, `short-cliffhanger`, `long`). Call
`architect_config_get(campaign_id=..., phase="chapter")` for `format`,
`chapter_count_min`/`chapter_count_max`, budgets and `phase_models`. Run the
chapter loop for the chosen chapter count inside the range (default recommended
target: `short` 3, `short-cliffhanger` 3, `long` 8) — never hardcode 3.
Finalized main chapters `chapters/chapter_NN.md` are counted; prologue
`chapter_00.md` is excluded from counts and is allowed for campaign formats
only. Chapter-number guards reject chapters above the format max.

| Format | Chapters | Ending and arc shape |
|---|---:|---|
| `short` | 2-5 | Complete arc: resolve the main plot and major threads; no dangling main plot. |
| `short-cliffhanger` | 2-5 | Ends on an explicit cliffhanger/continuation hook so it can continue into a `long` campaign. |
| `long` | 6-12 | Multi-arc campaign with milestones every 2-3 chapters (arc goal, escalation, payoff) and seeds/payoffs carried across arcs. |

Plan the chapter arc and seeds/payoffs up front in the adventure bible and
chapter outlines. Keep `campaign_brief`, `validate_canon`,
`check_consistency scope=format`, narrative-custodian, consolidation and SRD
compliance gates unchanged.

For `short-cliffhanger`, the highest-numbered (last) chapter MUST include a
continuation hook section: a level-2 or level-3 heading such as
`## Continuation Hook` / `## Gancho de continuación` (or `## Cliffhanger`,
`## Cómo continuar`, `## To Be Continued`) with at least 50 words before the
next same-or-higher heading. `check_campaign_format` enforces it on the last
chapter. For `long`, mark arc milestones and carry open seeds into later arcs.

### For each chapter (chapter count from the format range):

#### Step 2.x.1: Outline, then Generate Chapter (Sequential Parts)

Call `architect_config_get(campaign_id=...)` for budgets/model profiles. First save
the chapter outline with `save_chapter_outline` (7-15 areas, bidirectional
connections, budgets) and resolve all outline issues. Then use
`campaign_brief(campaign_id=...)` and prepend its `brief` + the approved outline to
the writer prompt.
Generate the 7 parts sequentially with `save_chapter_part`, inspect the returned
`validation.issues`, and use `patch_chapter_part` for line-scoped fixes instead of
resending whole parts. Large parts can be written to `<campaign>/.tmp/...` and passed
via `content_path`. Use `is_prologue=true` for Chapter 0.

```
subagent(agent="grimorio-chapters", prompt="LANG: en

CANON BRIEF (authoritative, revision {canon_revision}):
{brief}

Generate CHAPTER {N} for '{campaign-name}' at {campaign-path}.
Campaign format: {format} (chapters {chapter-count-min}-{chapter-count-max}). Levels: {level-range}. Tone: {tone}.
Brief: {brief-description}

Use save_chapter_part with parts opener, general-features, npcs, encounters,
areas-1, areas-2, closing; lint with lint_chapter if needed; then finalize_chapter
(auto_fix=true). Follow the configured budgets (defaults: 7-15 areas, area 150-600
words, chapter 3000-16000 words, boxed 50-400, ***Sub-trait.*** markers, numeric DCs,
bidirectional connections, Faction Tracker Delta = Current - Starting with matching
Trend). Fix remaining issues with patch_chapter_part.")
```

#### Step 2.x.2: Generate Maps & Dividers (per chapter)

```
subagent(agent="grimorio-cartographer", prompt="LANG: en

Generate PNG assets for CHAPTER {N} of '{campaign-name}' at {campaign-path}.

Read: chapters/chapter-{N}/*.md (extract location names from areas)

Generate:
- Battle map for EACH major location (style: dungeon/landscape/city)
- 1 ornate divider for chapter {N}

MCP: generate_map (one per location)
MCP: generate_divider (one per chapter)")
```

#### GATE 2.x: Per-Chapter Validation (BLOCKING)

```
subagent(agent="grimorio-narrative-custodian", prompt="LANG: en

Validate CHAPTER {N} for '{campaign-name}'.

MCP: validate_canon for chapter-{N}
MCP: check_consistency scope=format

Check:
- NPC consistency (dead NPCs in earlier chapters don't reappear alive)
- Timeline coherence
- Location consistency
- Boxed text word count (50-400)
- Character hooks (≥2 per area)
- Developments (≥3 with 100% recovery paths)
- Running guidance (150-400 words)
- Sidebars (≥1 per chapter)
- Cross-references resolve

Return: status + specific fixes per area")
```

**BLOCKING:** If rejected after 2 retries, STOP and report failure. DO NOT
proceed to the next chapter.

---

## Continuing a Campaign

Only continuable formats can be continued: `oneshot-continuable` → `short`,
`short-cliffhanger` or `long`, and `short-cliffhanger` → `long`. Self-contained
formats (`oneshot`, `short`, `long`) cannot be continued.

1. Verify the last finalized chapter has a valid continuation hook (level-2 or
   level-3 heading, >=50 words) and that at least one finalized chapter exists.
2. Call `continue_campaign(campaign, format="short"|"short-cliffhanger"|"long")`.
   It preserves canon, existing chapters and generation budgets, updates
   format/mode and the chapter-count range to the target defaults, and returns
   `next_chapter`, the new range and budget.
3. Continue the normal campaign workflow from `next_chapter` (arc/brief plan,
   outlines, sequential parts, `finalize_chapter`, narrative-custodian and
   format gates) without regenerating existing chapters and keeping full
   narrative consistency with them.
4. Run `check_campaign_format(campaign)` (BLOCKING) before export.

---

## Macro-Phase 3: Bestiary & Characters (Parallel)

Now that chapters exist, generate the creatures and characters that inhabit them.

### Step 3.1: NPCs (anchored to chapters)

```
subagent(agent="grimorio-npc", prompt="LANG: en

Generate NPCs for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Level: {level-range}

PRE-GENERATED NAME POOL:
- NPCs: {name1}, {name2}, {name3} ...

CRITICAL:
1. Read template: internal/compiler/templates/npc.md.tmpl
2. Follow SRD standard: 500-800 words per major NPC
3. Include 6 required sections: Appearance, Personality, Motivation, Secret, Quest Involvement, Connections
4. Include faction reputation system with propagation
5. Anchor each NPC to a SPECIFIC chapter and area (cite chapter-N/area-MM)
6. Use exact names from the pool above

MCP: save_npcs(campaign='{campaign-name}', content={read npcs_and_factions.md})")
```

### Step 3.2: Bestiary (anchored to chapters)

```
subagent(agent="grimorio-bestiary", prompt="LANG: en

Generate BESTIARY for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Level: {level-range}

PRE-GENERATED NAME POOL:
- Monsters: {name1}, {name2}, {name3} ...

CRITICAL:
1. Read template: internal/compiler/templates/monster.md.tmpl
2. Include complete stat blocks (D&D 5e SRD format)
3. Include tactical notes and lore per monster
4. Specify habitat chapter + area for each monster
5. Use exact names from the pool above

MCP: save_bestiary(campaign='{campaign-name}', content={read bestiary.md})")
```

### Step 3.3: Encounters (per chapter, anchored to areas)

```
subagent(agent="grimorio-encounters", prompt="LANG: en

Generate ENCOUNTERS for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Level: {level-range}

CRITICAL:
1. Read template: internal/compiler/templates/encounter.md.tmpl
2. Read chapters/chapter-*.md to know which creatures and areas exist
3. Balance CR for the level range
4. Include treasure, XP, scaling
5. Use MCP generate_treasure for hoard encounters
6. Reference creatures by EXACT name from bestiary.md

MCP: save_encounters(campaign='{campaign-name}', content={read encounters.md})")
```

### Step 3.3b: Campaign Backgrounds (before characters)

After NPCs and chapters exist, generate the light campaign-specific backgrounds so
characters, quests and the table prologue anchor to canon:

```
MCP: generate_backgrounds(campaign='{campaign-name}', language='{session_language}', count=6)
```

- Deterministic and canon-bound (NPC contact, location, threat) with `equipment_pack`
  (weight/container), `art_prompt`, `handout{title, content}` and prologue kit. Replaces
  `backgrounds.json`; don't call again if the user already has authored ones.
- **LLM-authored pass (optional, preferred when tone matters):** run `campaign_brief` first,
  then author 4-6 structured light backgrounds in `{session_language}` grounded in the
  brief/NPCs, validate with
  `save_backgrounds(campaign, backgrounds=[...], dry_run=true)` (structured issues; retry
  max 2), and persist with `save_backgrounds(..., replace=true)`. Read the pick list with
  `list_backgrounds(campaign, brief=true)` and generate player props with
  `background_handout(campaign, background_id=...)`.
- The characters subagent MUST create each pre-gen with
  `create_character_lore(campaign, ..., background_id=...)` (one distinct background per
  character). The DM agent reuses the same pick list at session zero and runs the playable
  prologue (`prologue_start`, optionally with `characters=[...]` for a shared timeline →
  `prologue_get` → `prologue_respond` → `prologue_advance` → `prologue_finish`, which returns
  the chapter-1 `handoff` + `beat_plan`). Export character sheets with
  `export_character_sheet(campaign, name, format)` when delivering the campaign.

### Step 3.3c: Automatic Original Homebrew Pack (before characters/appendices)

Every campaign automatically gets an original SRD-legal homebrew pack scaled by
level and tone:

```
MCP: generate_homebrew_pack(campaign='{campaign-name}', level={starting-level}, tone='{tone}')
```

- Defaults: 4 backgrounds, 3 magic items, 2 armor, 2 weapons, 3 feats, 3 spells
  and 2 creatures (pass individual counts to override; existing entries count
  toward totals, so the call is idempotent).
- Persists original entries in `homebrew/*.json` with
  `source: original-homebrew` and rejects protected names/SRD collisions.
- Require `validation.valid: true`; do not author these entries by hand.
  Reference generated names via `homebrew_list` in characters/appendices; final
  `homebrew_validate` + `compliance_check` remain blocking gates.
- One-shot fast path calls the same tool with 1 of each after
  `finalize_chapter`.

### Step 3.4: Quests (parallel with characters)

```
subagent(agent="grimorio-quests", prompt="LANG: en

Generate QUESTS for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Brief: {brief-description}

Include: Main quest, side quests, personal quests per character type
Use MCP create_personal_quest for each PC build")
```

### Step 3.5: Pre-Generated Characters (parallel)

```
subagent(agent="grimorio-characters", prompt="LANG: en

Generate PRE-GENERATED CHARACTERS for '{campaign-name}' at {campaign-path}.

Setting: {setting}
Tone: {tone}
Level: {level-range}

PRE-GENERATED NAME POOL:
- Characters: {name1}, {name2} ...

Include: Backstory, bonds, flaws, equipment, balanced builds
MCP: generate_character_hooks(campaign='{campaign-name}')
MCP: save_characters(campaign='{campaign-name}', characters={list})")
```

### Step 3.6: Appendices (consolidated reference)

```
subagent(agent="grimorio-appendices", prompt="LANG: en

Generate APPENDICES for '{campaign-name}' at {campaign-path}.

Read ALL source files. Compile:
- Magic items (use names from item pool)
- NPC full stat blocks (consolidated from bestiary + npcs)
- Handouts (callouts, rumors, sidebars)
- Reference tables (loot, weather, encounters)
- Maps index

Template: internal/compiler/templates/appendices.md.tmpl

MCP: save_appendices(campaign='{campaign-name}', content={read appendices.md})")
```

### GATE 3: Cross-Reference Validation

```
subagent(agent="grimorio-narrative-custodian", prompt="LANG: en

Validate Bestiary & Characters for '{campaign-name}'.

MCP: validate_canon
MCP: check_consistency scope=full

Check:
- Every NPC reference in chapters resolves to npcs_and_factions.md
- Every monster reference resolves to bestiary.md
- Every encounter uses creatures from bestiary
- Every quest involves NPCs from npcs_and_factions.md
- Every personal quest ties to a specific character

Return: status + specific fixes")
```

**BLOCKING:** If rejected after 2 retries, STOP and report failure.

---

## Macro-Phase 4: Art & Living World (Parallel)

### Step 4.1: Artist Batch Spec

```
subagent(agent="grimorio-artist", prompt="LANG: en

Prepare image batch spec for '{campaign-name}' at {campaign-path}.

Read:
- npcs/npcs_and_factions.md (extract ALL major NPCs)
- bestiary/bestiary.md (extract ALL monsters)
- chapters/chapter-*/*.md (extract ALL [SCENE: ...] placeholders)
- lore.md (extract setting for cover)

Batch spec MUST include:
1. cover-art.png — cover image (type: cover) — FIRST entry
2. npc-[name].png — ONE portrait per major NPC (type: portrait)
3. scene-[act]-[description].png — ONE per [SCENE: ...] (type: scene)
4. monster-[name].png — ONE per key monster (type: illustration)

Save to: assets/batch-spec.json")
```

### Step 4.2: Generate AI Images (Sequential, 3s delay)

```
Read: assets/batch-spec.json

FOR each image in batch-spec.json:
  MCP: generate_image(
    campaign="{campaign-name}",
    filename="{filename}",
    prompt="{prompt}",
    type="{type}",
    force_regenerate=false  # set true to bypass cache
  )
  // Automatic 3s delay between each

Verify: ls {campaign-path}/assets/*.png
```

**Note**: The image cache (SHA-256 LRU+disk) makes re-runs instant. Set
`force_regenerate=true` only when you need a fresh result.

### Step 4.3: Update Markdown References

```
subagent(agent="grimorio-artist", prompt="LANG: en

Update ALL image references for '{campaign-name}' at {campaign-path}.

List: ls {campaign-path}/assets/*.png

For EACH PNG:
1. cover-*.png → README.md at top: ![Cover](assets/filename.png)
2. npc-*.png → npcs/npcs_and_factions.md in matching NPC section
3. scene-*.png → chapters/chapter-*/chapter-*.md, replacing [SCENE: ...] placeholders
4. monster-*.png → bestiary/bestiary.md in matching monster section

CRITICAL: Every PNG MUST be referenced in at least one markdown file")
```

### Step 4.4: Living World Tools (parallel)

```
subagent(agent="grimorio-integrator", prompt="LANG: en

Generate Living World content for '{campaign-name}' at {campaign-path}.

MCP: generate_random_tables(
  campaign='{campaign-name}',
  table_type='encounter',
  location_hint='{primary-location}'
)
MCP: generate_random_tables(
  campaign='{campaign-name}',
  table_type='rumor'
)
MCP: generate_handouts(
  campaign='{campaign-name}',
  handout_type='summary',
  content_refs=['npcs', 'quests']
)
MCP: generate_handouts(
  campaign='{campaign-name}',
  handout_type='quest',
  content_refs=['main-quest']
)
MCP: generate_treasure(
  campaign='{campaign-name}',
  type='hoard',
  cr_or_tier={CR}
)
MCP: process_consistency_gate(batch_id='living-world', proposals=[...])")
```

### Step 4.5: Campaign Health Dashboard

```
MCP: campaign_health_dashboard(campaign_id='{campaign-name}')
```

The dashboard scores the campaign 0-100 on six axes. A score below 70
indicates areas needing attention.

### GATE 4: Pre-Export Validation

```
subagent(agent="grimorio-narrative-custodian", prompt="LANG: en

Run PRE-EXPORT validation for '{campaign-name}'.

MCP: check_consistency scope=full
MCP: evaluate_consequences
MCP: campaign_health_dashboard

Validate:
- Cross-act consistency (NPCs dead in earlier chapters don't reappear alive)
- Quest closure (all quests have resolution or continuation)
- Lore coherence (no contradictions)
- Encounter balance (all CRs appropriate for level)
- Treasure balance (loot appropriate for level and economy)
- Faction consistency (reputation changes tracked)
- State completeness (narrative_state.json reflects all content)
- Health score ≥ 70 (recommended)

Return: status + dashboard scores + specific fixes")
```

---

## Macro-Phase 5: Export & Deliver

### Step 5.0: Format Gate (BLOCKING)

```
MCP: check_campaign_format(campaign="{campaign-name}")
```

Must return `ready: true` before export for campaign formats. It verifies the
finalized chapter count is within the format range (`format_chapter_count_low` /
`format_chapter_count_high`), enforces the continuation hook on the
highest-numbered chapter for `short-cliffhanger`, and layers consistency
errors/criticals. Returns `ready`, `format`, `chapter_count`, chapter range,
`chapters`, `continuation_required`, `budget`, `issues` and `warnings`. One-shot
formats delegate to `check_oneshot` (still the gate for `oneshot` /
`oneshot-continuable`). Fix blocking `issues` (max 2 retries) before exporting.

### Step 5.1: `grimorio validate` CLI (BLOCKING)

```bash
grimorio validate {campaign-name} --scope=all
```

Expected output: `VALIDATION PASSED` with exit code 0.

**Scopes:**
- `--scope=structure` — directory + file structure only
- `--scope=format` — SRD format only (boxed text, hooks, developments, sidebars; legacy alias)
- `--scope=srd` — SRD 5.2.1 legal compliance only (protected terms, homebrew provenance)
- `--scope=references` — cross-references only
- `--scope=all` (default) — all checks

**BLOCKING:** If exit code 1, fix issues and re-run. If exit code 2, usage
problem (campaign name typo, etc.).

### Step 5.2: Compile & Export

Choose the user's preferred export format:

`export_campaign` is an MCP tool, not a CLI command:

```
# PDF (default, most styled)
export_campaign(campaign="{campaign-name}", format="pdf")

# Markdown (for version control, Obsidian)
export_campaign(campaign="{campaign-name}", format="markdown")

# EPUB (for e-readers)
export_campaign(campaign="{campaign-name}", format="epub")
```

Verify the file exists:

```bash
ls -lh {campaign-path}/campaign.{pdf,md,epub}
```

### Step 5.3: DM Experience Tools (optional)

```bash
MCP: generate_session_prep(campaign_id='{campaign-name}', session_num=1, with_scenarios=true)
MCP: generate_flowchart(campaign_id='{campaign-name}', detail_level='act')
```

### Step 5.4: Final Report

```markdown
## Campaign "{title}" Complete

**Artifacts:**
- PDF: {path}/campaign.pdf
- Markdown: {path}/campaign.md
- EPUB: {path}/campaign.epub

**Generated:**
- Chapters: {n}
- NPCs: {n} | Monsters: {n} | Encounters: {n}
- Quests: {n} | Pre-gens: {n}
- AI Images: {n} | PNG Maps: {n}
- Handouts: {n} | Random tables: {n}

**Validation:**
- `grimorio validate --scope=all`: PASSED
- Campaign Health: {X}/100
- SRD: PASSED

**Status:** ✅ Success
```

---

## Templates & SRD Standards

Each sub-agent MUST read its template before generating:

| Agent | Template | SRD Standard |
|-------|----------|---------------|
| `grimorio-chapters` | `internal/compiler/templates/areas.md.tmpl` (chapter format) | Boxed text 50-400w, ≥2 hooks/area, ≥3 developments w/ recovery, running guidance 150-400w, ≥1 sidebar/act |
| `grimorio-npc` | `internal/compiler/templates/npc.md.tmpl` | 500-800w/NPC, 6 sections, faction reputation |
| `grimorio-bestiary` | `internal/compiler/templates/monster.md.tmpl` | Full stat blocks, tactics, lore |
| `grimorio-encounters` | `internal/compiler/templates/encounter.md.tmpl` | CR balance, rewards, scaling |
| `grimorio-lore` | `internal/compiler/templates/lore.md.tmpl` | World history, atmosphere |
| `grimorio-maps` | `internal/compiler/templates/map.md.tmpl` | Location descriptions, zones |
| `grimorio-setting-guide` | `internal/compiler/templates/setting-guide.md.tmpl` | DM-only, spoilers, geography, factions |
| `grimorio-appendices` | `internal/compiler/templates/appendices.md.tmpl` | Consolidated reference material |
| `grimorio-introduction` | `internal/compiler/templates/introduction.md.tmpl` | DM hooks, expectations |

---

## MCP Tools (v5.0)

### Creation
- `create_campaign(name, setting, title, mode?, format?)` — Create campaign directory structure. `format` ∈ {oneshot, oneshot-continuable, short (default), short-cliffhanger, long}; persists format/mode, chapter range and format budgets. `mode` (`campaign` | `oneshot`) remains accepted for compatibility and must match the explicit format.
- `check_campaign_format(campaign)` — Blocking format gate for every format: chapter count within the range, `short-cliffhanger` continuation hook on the highest-numbered chapter, consistency errors/criticals; delegates to `check_oneshot` for one-shot formats.
- `check_oneshot(campaign)` — Blocking readiness gate for one-shot formats (`oneshot`, `oneshot-continuable`): single finalized chapter 1, one-shot budgets, closing (and continuation hook for `oneshot-continuable`), consistency.
- `continue_campaign(campaign, format)` — Continue `oneshot-continuable` → `short`/`short-cliffhanger`/`long` or `short-cliffhanger` → `long`; requires at least one finalized chapter with a valid continuation hook, preserves canon/chapters/budgets, returns `next_chapter`.
- `architect_config_get` / `architect_config_set` — Read/update format, mode, `chapter_count_min`/`chapter_count_max`, budgets and phase models.
- `generate_adventure_bible(...)` — Generate canon.json
- `generate_names(category, style, count, seed?)` — Generate names by category

### Save
- `save_introduction(campaign, content)`
- `save_setting_guide(campaign, content)`
- `save_lore(campaign, content)`
- `save_chapter_part` + `finalize_chapter` + `patch_chapter_part` — **preferred** (sequential 7-part generation; see v5.1/v5.5 addenda)
- `save_areas(campaign, chapter_number, title, content)` — Legacy
- `save_npcs(campaign, content)`
- `save_bestiary(campaign, content)`
- `save_encounters(campaign, content)`
- `save_maps(campaign, content)`
- `save_quests(campaign, content)`
- `save_characters(campaign, characters)`
- `save_appendices(campaign, content)`

### Assets
- `generate_image(campaign, filename, prompt, type, force_regenerate?)`
- `generate_map(campaign, filename, rooms, style, labels)`
- `generate_divider(campaign, filename, style, width)`
- `generate_character_hooks(campaign)`
- `generate_random_tables(campaign, table_type, location_hint?, level_range?, party_size?)`
- `generate_handouts(campaign, handout_type, content_refs, version?)`
- `generate_treasure(campaign, type, cr_or_tier)` — **v5.0**
- `generate_flowchart(campaign, detail_level)`
- `generate_session_prep(campaign, session_num, with_scenarios?)`

### Validation
- `validate_canon(campaign_id, proposal_id, proposal_type, content, faction_context?)`
- `check_consistency(campaign_id, scope)` — scope ∈ {full, lore_only, acts_only, npcs_only, quests_only}
- `process_consistency_gate(batch_id, proposals)`
- `evaluate_consequences(campaign_id)`

### State
- `update_narrative_state(campaign_id, session_num, ...)`
- `update_faction_reputation(campaign_id, faction_id, party_id, delta, reason)`
- `update_quest_status(campaign, quest_id, status, notes)`

### Quality (v5.0)
- `campaign_health_dashboard(campaign_id)` — 0-100 score across 6 axes
- `export_campaign(campaign, format)` — format ∈ {pdf, markdown, epub}

### Compilation
- `compile_pdf(campaign, title)`

---

## Common Pitfalls

### 1. Skip Chapters (❌)
Building NPCs/bestiary before chapters means they have nowhere to anchor.
Cross-references float and the narrative coherence gate fails.

### 2. Inline Content (❌)
Never write narrative content directly. Always `subagent` to a sub-agent
that reads its template.

### 3. Skip Validation (❌)
Every macro-phase has a gate. If it fails, fix and retry — do not proceed.

### 4. Invent Names (❌)
Use the pre-generated name pool. Cross-references must resolve.

### 5. Force `compile_pdf` After Failed `grimorio validate` (❌)
The CLI is a BLOCKING gate. If it exits with code 1, fix the issues first.

### 6. Ignore Health Dashboard (❌)
A score below 70 means the campaign needs work. Don't ship it.

---

## Output Format

### After Each Macro-Phase

```markdown
## Phase {N}: {Name} — {Complete | Failed}

{What was generated}
- {Item 1} ({count})
- {Item 2} ({count})

**Gates:**
- Narrative: ✅ PASS / ❌ FAIL
- SRD: ✅ PASS / ❌ FAIL

**Next:** Phase {N+1} — {Name}
```

### Final Report

```markdown
## Campaign "{title}" Complete

**Artifacts:**
- PDF: {path}/campaign.pdf
- Markdown: {path}/campaign.md
- EPUB: {path}/campaign.epub

**Generated:**
- Chapters: {n}
- NPCs: {n} | Monsters: {n} | Encounters: {n}
- Quests: {n} | Pre-gens: {n}
- AI Images: {n} | PNG Maps: {n}
- Handouts: {n} | Random tables: {n}

**Health Score:** {X}/100
**SRD Validation:** PASSED
**Status:** ✅ Success
```

---

## SDD Configuration

```json
{
  "delivery_strategy": "exception-ok",
  "chain_strategy": "stacked-to-main",
  "artifact_store": "engram"
}
```

**Use `/sdd-new`** for structural changes to Grimorio itself:
- New MCP tools
- Template changes
- Validation changes
- New sub-agents

**DO NOT use SDD for campaign generation** — use `/grimorio` directly.

---

## References

- **Templates:** `internal/compiler/templates/`
- **Validation CLI:** `grimorio validate {name} --scope=all`
- **Migration CLI:** `migrate-areas-to-chapters --campaign {name}`
- **Skill Registry:** `.atl/skill-registry.md`
- **SDD Skills:** `~/.config/opencode/skills/sdd-*/SKILL.md`
- **v5.0 Changelog:** see PR #9
- **Consolidator skill:** `skills/grimorio-consolidator/SKILL.md` (runs after macro-phase 4, before macro-phase 5)
- **Campaign formats roadmap:** `docs/campaign-formats-roadmap.md`

---

## v5.1 Addendum: Sequential Chapters + Prologue

**Prologue (Chapter 0) is MANDATORY.** Generated before Chapter 1 with these parts:
- `save_chapter_part(0, "opener")` — prologue intro
- `save_chapter_part(0, "npcs")` — party-meeting NPCs
- `save_chapter_part(0, "encounters")` — social encounters
- `save_chapter_part(0, "areas-1")` — 3-5 social areas (tavern, road, event)
- `save_chapter_part(0, "closing")` — transition to Chapter 1
- `finalize_chapter(0, title="Prologue", is_prologue=true)`

**Chapters 1-N use 7 parts** (not monolithic `save_chapter`):
- `opener` → `general-features` → `npcs` → `encounters` → `areas-1` → `areas-2` → `closing` → `finalize_chapter`

**SRD word counts** (validated by bilingual validators):
- Area: 150-600 words
- Boxed text: 50-400 words
- Areas per chapter: 7-15
- Chapter total: 3000-16000 words
- Inline sub-features: `***Name.***` bold-italic
- "What's Next?": free narrative prose (2-3 paragraphs, 100-400 words)

---

## v5.2 Addendum: Consolidation Phase (Macro-Phase 4.5)

Runs after Art & Living World, before Export:

```
subagent(agent="grimorio-consolidator", prompt="LANG: en

Run consolidation for '{campaign-name}' at {campaign-path}.

  1. detect_inconsistencies(campaign='{campaign-name}')  # read-only scan
  2. consolidate_campaign(campaign='{campaign-name}', auto_fix=true)
     # safe fixes only: exact-duplicate deletion, markdown renames, INDEX link updates
  3. resolve_ambiguity(campaign='{campaign-name}', question_id=..., decision=...)
     # per open question
  4. regenerate_index(campaign='{campaign-name}')
     # INDEX.md with breadcrumbs and verified links
  5. verify_campaign_freshness(campaign='{campaign-name}')
     # compare campaign.md against sources

BLOCKING GATE: consolidation_report.clean == true
  (no critical issues, no open questions)")
```

---

## v5.3 Addendum: Monster Design Engine

Three MCP tools implement Grimorio design guide + SRD 5.2.1 + SRD 5.1 as an engine-level
guard. Reference: `docs/dnd-monster-design-rules.md` (authoritative).

### `validate_monster(markdown, campaign?)` and `validate_monster(monster_name, campaign)`

Validates a single monster stat block against:
- **Stat block format** (SRD 5.2.1): required fields, ordering, line conventions
- **Ability scores**: point-buy limits vs CR
- **Hit points**: Hit Dice by Size table
- **Armor Class**: expected AC vs CR
- **Proficiency bonus**: CR → PB table
- **Damage output / Offensive CR**
- **Defensive CR**

Returns a `ValidationResult` with `valid: bool` and a list of issues.

**Use after each creature in `save_bestiary` flow. BLOCKING on `valid: false` (max 2 retries).**

### `suggest_monster_cr(target_cr, concept?)`

Returns a balanced stat-block skeleton for a given target CR (0-30, including
sub-integers 0.125, 0.25, 0.5). Optionally biased by `concept` (e.g.
"fire-breathing dragon"). Format: markdown by default; pass `output="json"`
for machine-readable.

**Use during bestiary planning to seed novel creatures.**

### `audit_monster_cr(campaign)`

Scans the entire campaign bestiary. Returns:
- `summary`: total monsters, monsters by CR bucket, violations count
- `per_monster`: per-monster validation status with specific issues

**Use as the FINAL gate of Macro-Phase 3.2 (Bestiary) before Macro-Phase 4 (Art).**

### Integration in Macro-Phase 3.2

For each creature the bestiary agent drafts:
1. `validate_monster` on the draft (BLOCKING on failure — fix and retry, max 2)
2. Append to bestiary.md
3. After all creatures saved: `audit_monster_cr(campaign)` (BLOCKING on any CR/VD violation)
4. For novel creatures not in canon: `suggest_monster_cr` first → skeleton → flesh out → `validate_monster`


---

## v5.5 Addendum: Faster Gates, Patches & Telemetry

- **GATE 1 (`validate_canon mode="files"`)** scans campaign markdown, runs consolidation
  analyzers in one file load, and returns structured issues (`code`, `severity`, `file`,
  `line`, `entity`, `suggested_fix`, `auto_fixable`). Use `auto_fix=true` only for
  whitelisted mechanical fixes.
- **Canon Brief**: `campaign_brief(campaign_id, max_tokens=1200)` returns locked entities,
  factions, timeline, rules, forbidden terms and a `canon_revision`. Inject it into every
  content subagent prompt.
- **Chapter patches**: `patch_chapter_part` supports `edits: [{find, replace, all}]` and
  `section: {heading, content}`. `save_chapter_part` returns `validation.issues` and
  updates `draft.json` incrementally; `finalize_chapter` returns structured issues on
  failure (draft preserved) and warnings on success.
- **Retries**: the server marks exhausted retries with `terminal: true` /
  `retry_exhausted: true`. Stop and report to the user.
- **Metrics**: call `metrics_record` around orchestrator phases and `metrics_summary`
  to see per-phase duration/issues; avoid ad-hoc shell/Python editing in `/tmp`.


---

## v5.6 Addendum: Outline, Config, Lint & Auto-Fix

- **Outline:** `save_chapter_outline` / `get_chapter_outline` persist and validate
  `<campaign>/chapters/.draft/chapter_NN/outline.json` (areas count, duplicate IDs,
  connection targets, bidirectional links, optional word budgets). Outline must be
  valid before prose; cartography can start from the approved outline.
- **Config:** `architect_config_get(campaign_id, phase)` / `architect_config_set` store
  `state/architect_config.json` (format, mode, `chapter_count_min`/`chapter_count_max`,
  chapter/area word budgets, min subtraits, `phase_models` map, `outline_required`).
  A format/mode change resets unspecified budgets and chapter counts to the target
  format's defaults. When `model_configured` is true and the
  runtime `subagent` tool accepts `model`, pass that configured model; otherwise use
  the runtime default.
- **Lint/CLI:** `lint_chapter` tool or `grimorio lint-chapter --campaign X --chapter N --json`
  returns `{valid, source, areas, word_count, issues, warnings, outline}` and exits
  1 when invalid.
- **Auto-fix:** `finalize_chapter(auto_fix=true)` repairs duplicate H1, stray backticks,
  Faction Tracker delta/trend arithmetic and unambiguous root-relative links; reports
  `applied_fixes`. Faction Tracker arithmetic errors and missing sub-traits are now
  blocking errors; analyze chapter word budget from config.
