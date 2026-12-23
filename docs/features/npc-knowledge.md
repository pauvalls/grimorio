# NPC Knowledge & Dialogue Context

Grimorio's DM engine can model **what each NPC knows or believes**, separately from
world truth. This prevents metagaming (an NPC mentioning a deity they have never heard
of) and produces dialogue with appropriate hedging for rumors, uncertainty and secrets.

## Concepts

- **World truth**: canon facts, entities, secrets and timeline.
- **NPC belief**: a `NPCKnowledgeItem` stored under
  `<campaign>/state/npc_knowledge.json`:
  - `claim`: natural-language proposition
  - `subject_id`: optional canonical entity/fact/rumor id
  - `truth_status`: `true`, `false`, `uncertain`, `partial`
  - `certainty`: `confirmed`, `believed`, `rumor`, `suspicion`, `hearsay`
  - `source`: `witnessed`, `told_by:<npc>`, `read`, `faction`, `legend`, `rumor_from:<npc>`...
  - `secret_level`: `public`, `private`, `secret`, `dm_only`
  - `reveal_condition`: optional `{min_trust, faction, session, flag}`
  - `topics`, `learned_session`, `learned_day`, `notes`
- **Hard unknowns**: canon entities with a `Secret` or `reveal_from_level` property that
  are absent from the NPC's knowledge entries. Dialogue briefs list them so the DM does
  not assert them.

A NPC may have a **false** belief (`truth_status=false`); this is intentional and does
not contradict canon.

## Tools

| Tool | Purpose |
|---|---|
| `npc_knowledge_get` | Read an NPC's items (`topic`, `include_secret=false` for safe view) |
| `npc_knowledge_add` / `npc_knowledge_update` / `npc_knowledge_remove` | Author/manage items |
| `npc_knowledge_seed` | Deterministically seed baseline knowledge from canon facts/non-secret entities and/or `npcs/*.md` "what knows" sections (`canon`, `markdown`, `auto`) |
| `npc_dialogue_brief` | Build roleplay context: known facts, rumors, withheld items, hard unknowns, voice/attitude, constraints and hedging phrases |
| `npc_dialogue_check` | Validate proposed dialogue: flags `npc_does_not_know`, `secret_leak`, `rumor_asserted_as_fact` |
| `npc_knowledge_share` | Share a belief between NPCs (`direct` keeps certainty; `rumor` degrades certainty and records `rumor_from:<npc>`) |
| `npc_rumor_generate` | Generate rumor variants for a topic/subject (optionally saved to an NPC) |
| `npc_knowledge_health` | Report coverage (NPCs without knowledge), rumors and secrets |
| `npc_knowledge_export` / `npc_knowledge_import` | JSON backup/restore of the campaign knowledge state (merge or replace) |

### Integration points

- `npc_get` includes a `knowledge` summary (`count`, `known`, `rumors`, `secrets`, `topics`, `hard_unknowns`).
- `session_briefing` includes `npc_knowledge` coverage (`total_items`, NPCs without knowledge, rumors/secrets) and a text section.
- `journal_append(kind="dialogue"|"npc_dialogue"|"roleplay", npc=...)` runs `npc_dialogue_check` before saving; blocking issues return `saved:false` with structured issues instead of appending. Passing dialogues attach `dialogue_check` to event data.
- `reveal_clue` diffuses the revealed clue as a rumor to NPCs with matching topics (source `revealed_clue:<id>`).
- `journal_append` with kind `rumor`/`public_event`/`clue_revealed` diffuses to matching existing-knowledge NPCs.
- `time_advance` (and travel/downtime that advance a day+) spreads existing public rumors one hop to NPCs sharing topics (source `rumor_from:<npc>`), capped at 30 additions.
- Metrics: `npc_dialogue_brief` and `npc_dialogue_check` emit events into `state/run_metrics.jsonl` (`metrics_summary`).

## Example: guard, lighthouse and Néboa

Canon has a secret entity **Néboa** (`secret`: "Es la diosa que mantiene el pacto") and a
public fact "El faro emite una luz verde desde hace tres años". The guard is seeded from
public facts/locations/factions, not from secret entities.

1. `npc_knowledge_seed(campaign, npc="Guardia Tome", mode="canon")`
2. `npc_dialogue_brief(campaign, npc="Guardia Tome", topic="faro")` returns:
   - `known`: lighthouse has been lit 3 years
   - `rumors`: ships returning with intact crew (hedged)
   - `hard_unknowns`: `Néboa`
   - `constraints`: never assert hard unknowns; hedge rumors; never reveal withheld items
3. DM writes dialogue: *"Solo sé que la luz se encendió hace tres años. Dicen que algunos
   barcos han vuelto..."*
4. `npc_dialogue_check(campaign, npc="Guardia Tome", text="...")` passes.
   If the DM writes "Néboa mantiene el pacto", it returns `npc_does_not_know` with a
   suggested fix to express ignorance or a rumor instead.

## DM workflow

- Before roleplaying an NPC: call `npc_dialogue_brief`. If `empty: true`, call
  `npc_knowledge_seed` first or keep the NPC explicitly ignorant.
- Before revealing an important secret or naming a hidden entity:
  call `npc_dialogue_check`.
- When a PC tells an NPC something: call `npc_knowledge_share`.
- When a rumor should spread off-screen: use `npc_knowledge_share(mode="rumor")` or
  `npc_rumor_generate`.
- Use `player_safe=true` on `npc_dialogue_brief` when the output is player-facing.

## Campaign authoring

- `grimorio-npc` writes a `### What this NPC knows` (or `Lo que sabe`) section with bullet
  lines; lines prefixed "Rumor:" or containing "dicen/he oído" become `rumor` certainty.
- After saving NPCs/chapters, the architect runs `npc_knowledge_seed(campaign, mode="auto")`
  to seed public canon facts/entities and markdown notes into each NPC.
- Secret entities are skipped by seeding; they appear as `hard_unknowns` until a DM adds a
  specific knowledge item (optionally with a reveal condition).

## Storage

- File: `<campaign>/state/npc_knowledge.json`
- Atomic writes, revision counter; survives restarts.
- Existing campaigns start empty; seeding is additive and idempotent (duplicate claims are
  skipped).
