# Generate a D&D 5e campaign or one-shot from the user's idea.

**Version:** 5.0.0 — Chapter-Sequential Pipeline

## EXECUTION MODE: Main Thread Orchestration

**You are the orchestrator.** Execute this workflow directly in the main thread using the `grimorio-architect` agent and MCP tools. Sub-agents are launched via `delegate` by the architect — you do NOT launch them from this thread.

---

## 0. Language Intake (Mandatory, First Question)

Before any other question:

> **¿En qué idioma prefieres jugar? / What language do you prefer to play in? [es/en]**

Default to `en` if the user skips. Store as `session_language`.

---

## 1. Gather Requirements (Interactive, compact batch)

Ask the intake fields in **one compact batch message** (accept partial answers
and offer "use defaults"):

1. **Campaign name** (kebab-case, e.g. "sunken-city")
2. **Format** — pick ONE of the five options:
   - `oneshot` — 1 self-contained compact chapter, no continuation (recommended 1)
   - `oneshot-continuable` — 1 compact self-contained chapter plus a required continuation hook; can later be continued into a campaign (recommended 1)
   - `short` — short campaign, 2-5 chapters, complete arc (recommended 3; default campaign format)
   - `short-cliffhanger` — short campaign, 2-5 chapters, ends on an explicit cliffhanger/continuation hook that can continue into a long campaign (recommended 3)
   - `long` — long campaign, 6-12 chapters, multi-arc (recommended 8)
3. **Brief idea** — 2-3 sentence story description
4. **Player level** — 1-3, 4-6, 7-10, 11-15, 16-20
5. **Tone** — heroic, dark, humorous, political intrigue, horror, mystery
6. **Optional chapter count** — inside the format's range; defaults to the recommended target (1/1/3/3/8)

**Optional**: Offer 5 campaign templates that pre-fill defaults:
- Urban Fantasy · Gothic Horror · Maritime Adventure · Dungeon Crawl · Political Intrigue

---

## 1.1 One-Shot Fast Path (Format = oneshot or oneshot-continuable)

For `oneshot` or `oneshot-continuable`, do NOT run the 5-macro-phase campaign
pipeline. Ask only language + idea, level and tone, then:

```
- create_campaign(name, setting, title, format="oneshot"|"oneshot-continuable")
  # 5-8 areas, 100-300 words/area, 1200-3500 words/chapter, chapter 1 only;
  # mode="oneshot" stays accepted for compatibility
- generate_adventure_bible(...)                            # short brief; no name pools/foundation prose
- save_chapter_outline(chapter_number=1, areas=[5-8], ...)
- one grimorio-chapters subagent: opener + areas-1 + closing LAST after the
  areas (inline NPCs, creatures, encounters, clues, treasure; closing has
  resolution, consequences, rewards/XP and epilogue, >=100 words)
- for oneshot-continuable: same closing part also has a continuation hook
  section (## Continuation Hook / ## Gancho de continuación, level 2 or 3,
  >=50 words; errors continuation_hook_missing / continuation_hook_too_short)
- finalize_chapter(chapter_number=1, auto_fix=true)
- check_oneshot(campaign)                                  # BLOCKING: ready=true
- export_campaign(format="pdf"|"markdown"|"epub")
```

`check_campaign_format(campaign)` is the universal gate and delegates to
`check_oneshot` for one-shot formats.

Skip for one-shots: introduction, setting guide, lore, prologue, chapters 2+,
separate NPC/bestiary/encounter/quest/appendices/background files, art batch,
maps/dividers, random tables, handouts, treasure tables, consolidation, health
dashboard, session prep and flowchart.

---

## 2. Workflow (5 Macro-Phases, chapter-sequential — campaign formats)

Campaign formats (`short`, `short-cliffhanger`, `long`) use this workflow. The
chapter loop is driven by the format's chapter range from
`architect_config_get` (`chapter_count_min`/`chapter_count_max`), never fixed
at 3: `short` 2-5 complete arc; `short-cliffhanger` 2-5 ending on an explicit
continuation hook; `long` 6-12 in multi-arc milestones (roughly every 2-3
chapters). Prologue chapter 0 is allowed for campaign formats and excluded
from chapter counts.

The campaign is built in 5 macro-phases. Each macro-phase has BLOCKING gates.
Report progress to the user after each macro-phase.

### Macro-Phase 1: Foundation (parallel where possible)

```
- create_campaign(name, setting, title, format="{format}", template="{template}")
- generate_adventure_bible(...) → canon.json
- generate_names (all 7 categories)
- save_introduction
- save_setting_guide
- save_lore
- GATE: validate_canon → approved (BLOCKING)
```

### Macro-Phase 2: Chapters (sequential, 1 at a time)

For each chapter in the format range (default target: short 3, short-cliffhanger
3, long 8):
```
- save_chapter_outline + save_chapter_part (opener, general-features, npcs,
  encounters, areas-1, areas-2, closing) + finalize_chapter
- generate_map + generate_divider for this chapter
- GATE: narrative-custodian validation (BLOCKING)
- GATE: SRD format validation (check_consistency scope=format, BLOCKING)
```

For `short-cliffhanger`, the last/highest-numbered chapter must include a
level-2 or level-3 continuation hook section (`## Continuation Hook` /
`## Gancho de continuación`, >=50 words). Keep `campaign_brief`, `validate_canon`,
`check_consistency scope=format`, narrative-custodian, consolidation and SRD
compliance gates as-is.

**Why chapters first?** Chapters define the spatial and narrative skeleton.
NPCs, bestiary, encounters, quests, and treasure all anchor to specific
chapters and areas. Building them after chapters ensures cross-references
resolve.

### Macro-Phase 3: Bestiary & Characters (parallel, anchored to chapters)

```
- save_npcs (anchored to specific chapter/area)
- save_bestiary (creatures tied to chapter habitats)
- save_encounters (per-chapter, with generate_treasure for hoards)
- save_quests (main + side + personal)
- save_characters (pre-generated PCs with generate_character_hooks)
- save_appendices (consolidated reference)
- GATE: cross-reference validation (BLOCKING)
```

### Macro-Phase 4: Art & Living World (parallel)

```
- grimorio-artist → batch spec (cover + NPCs + scenes + monsters)
- generate_image (sequential, 3s delay, force_regenerate=false to use cache)
- Update markdown references with generated images
- generate_random_tables (encounters, rumors, weather, treasure)
- generate_handouts (summary, quest, lore, faction)
- generate_treasure (per hoard, SRD-compliant)
- update_faction_reputation (initial setup)
- process_consistency_gate (living world batch)
- GATE: campaign_health_dashboard (score ≥ 70 recommended)
```

### Macro-Phase 5: Export & Deliver

```
- check_campaign_format(campaign) (BLOCKING format gate: ready=true)
- grimorio validate {name} --scope=all (BLOCKING CLI gate)
- Load skills/grimorio-srd-compliance/SKILL.md
- compliance_check + validate --scope=srd + homebrew_validate (BLOCKING final SRD gate)
- export_campaign --format=pdf (default) | --format=markdown | --format=epub
- generate_session_prep + generate_flowchart (optional)
- Final report to user
```

### Continuing a Campaign

Use `continue_campaign(campaign, format=...)` only for allowed transitions:
`oneshot-continuable` → `short`, `short-cliffhanger` or `long`, and
`short-cliffhanger` → `long`. Self-contained formats (`oneshot`, `short`,
`long`) cannot be continued. The tool requires at least one finalized chapter
and a valid continuation hook in the last finalized chapter, preserves canon,
chapters and generation budgets, updates format/mode and chapter-count range,
and returns `next_chapter`. Resume the normal campaign workflow from
`next_chapter` (brief, outlines, parts, finalize, gates) without regenerating
existing chapters and keeping full narrative consistency.

---

## 3. Available MCP Tools (v5.0)

| Category | Tools |
|----------|-------|
| **Creation** | `create_campaign` (`format`: oneshot \| oneshot-continuable \| short \| short-cliffhanger \| long; `mode` accepted for compatibility), `generate_adventure_bible`, `generate_names` |
| **Format gate & continuation** | `check_campaign_format`, `check_oneshot`, `continue_campaign`, `architect_config_get`/`architect_config_set` (format, mode, chapter counts) |
| **Save** | `save_introduction`, `save_setting_guide`, `save_lore`, `save_chapter`, `save_npcs`, `save_bestiary`, `save_encounters`, `save_maps`, `save_quests`, `save_characters`, `save_appendices` |
| **Assets** | `generate_image`, `generate_map`, `generate_divider`, `generate_flowchart`, `generate_random_tables`, `generate_handouts`, `generate_treasure`, `generate_session_prep` |
| **Validation** | `validate_canon`, `check_consistency`, `compliance_check`, `homebrew_validate`, `process_consistency_gate`, `evaluate_consequences` |
| **State** | `update_narrative_state`, `update_faction_reputation`, `update_quest_status` |
| **Quality (v5.0)** | `campaign_health_dashboard`, `export_campaign` |
| **Homebrew (legal)** | `generate_spell`, `generate_class`, `generate_creature`, `generate_weapon`, `generate_background`, `homebrew_list` |
| **Compilation** | `compile_pdf` |

---

## 4. Final Report

After all gates pass and export completes, report:

```markdown
## Campaign "{title}" Complete

**Artifacts:**
- PDF: {path}/campaign.pdf
- Markdown: {path}/campaign.md (if exported)
- EPUB: {path}/campaign.epub (if exported)

**Generated:**
- Chapters: {n}
- NPCs: {n} | Monsters: {n} | Encounters: {n}
- Quests: {n} | Pre-gens: {n}
- AI Images: {n} | PNG Maps: {n}
- Handouts: {n} | Random tables: {n}

**Validation:**
- `grimorio validate --scope=all`: PASSED
- Campaign Health: {X}/100
- SRD compliance: PASSED

**Status:** ✅ Success
```

**DO NOT launch subagents from the command thread — the architect manages all delegation internally.**
