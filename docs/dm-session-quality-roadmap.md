# DM Session Quality Roadmap — Combate completo, voz de compañeros, equilibrio y ritmo táctico

**Estado**: Implementado y verificado · **Fecha**: 2026-12-26 · **Versión**: v5.10.0
**Alcance**: `agents/grimorio-dm.md`, motor de juego (`internal/play`, `internal/services`, `internal/mcp`) y documentación.
**Sesión revisada**: `ses_d51994e1affeOO8Pu1UApegl6k` — campaña `aventuras-desde-abajo`, Sesión 1 (prologue), modo táctico, 4 PJ nivel 1 (Arthiom + Raika, Nilda, Capitán Castellano).

---

## 1. Revisión de la sesión (evidencia)

Fuentes: `~/campaigns/aventuras-desde-abajo/state/events.jsonl` (seq 47–57), `state/live.json`, `characters/*.json`, `monsters/lobo-flaco.json`, `bestiary/bestiary.md` (`## Lobo flaco`), `chapters/chapter_00.md` (Encuentro 4), `~/.engram/engram.db` (prompts 5667–5747), `agents/grimorio-dm.md`.

| # | Hallazgo | Evidencia |
|---|-----------|-----------|
| F1 | **Falta información completa en combate.** El jugador pidió expresamente «vida y el orden de los personajes, habilidades, armas etc, para poder saber que hacer» (prompt 5715). `combat_start`/`combat_turn_next` devuelven el estado crudo: sin acciones/ataques del monstruo, sin armas/habilidades/espacios del PJ, sin resumen de orden/ronda. | prompt 5715; `events.jsonl` seq 47–56; `internal/mcp/handlers/play.go` devuelve `play.CombatState` directo |
| F2 | **Combate desequilibrado y trivial.** 4 PJ nivel 1 contra 1 Lobo flaco CR 1/4 (50 XP). Umbrales optional rules para 4×nivel 1: fácil 100 / medio 200 / duro 300 / mortal 400 → **trivial**; acabó en 1 ronda. `encounter_check` existía pero `combat_start` no lo ejecutaba ni el prompt lo exigía. El capítulo lo listaba como combate opcional. | `events.jsonl` seq 47 y 57 (`rounds:1`); `chapter_00.md:373`; `combat_service.go:Start` |
| F3 | **Los monstruos no se cargan del bestiario / SRD bestiary.** `monsters/lobo-flaco.json` está vacío (`hp:0, ac:0, cr:""`); el DM metió CA 12 y PG a mano desde la prosa. El bestiario de campaña ya está en formato SRD 5.2.1 y existe `parser.ParseStatBlock`, pero `combat_start` no lo usa. El export local `SRD bestiary (2025).md` es HTML embebido de 5etools (no contiene bloques de stat block parseables). | `monsters/lobo-flaco.json`; `bestiary/bestiary.md:178-241`; `internal/monster/rules/parser/statblock.go`; `combat_service.go:Start` |
| F4 | **Compañeros y NPCs apenas hablan ni proponen.** Raika, Nilda y Castellano son PJ controlados por el DM; en la sesión el peso de las propuestas recae en el jugador. El prompt (§5) define voces NPC, pero no obliga a que los compañeros hablen en primera persona ni a que propongan planes; no hay herramienta que les dé ficha de voz y semillas de propuesta. | prompts 5689–5747 (planes propuestos por el jugador); `agents/grimorio-dm.md` §5 |
| F5 | **Modo táctico sin cuota de combates.** Se eligió modo táctico (objetivo 3–5 combates), pero solo hubo **1 combate** (y además trivial). `game_mode` no se persiste en ningún sitio; no hay contador de combates por sesión ni aviso de ritmo en `session_briefing`. | prompt 5676 (`mixto, tactico...`); `events.jsonl` solo un `combat_start`; `agents/grimorio-dm.md:214-219`; `live.json` sin `game_mode` |
| F6 | **Bug de sellado de sesión en el journal.** Los eventos de combate se grabaron con `session_num: 0` mientras `live.json` estaba en `session_num: 1`; `Store.AppendEvent` no hereda el `session_num` del estado vivo. Rompe auditoría por sesión y el futuro contador de ritmo. | `events.jsonl` seq 47–57 vs `live.json` (`session_num: 1`) |

---

## 2. Opciones evaluadas

### O1 — Información completa de combate
- **A. Solo prompt (recordatorio de mostrar todo).** Barato, pero depende de la memoria del modelo; ya falló en la sesión. Rechazada.
- **B. Briefing servidor-side (elegida).** `combat_start`/`combat_turn_next`/`combat_status` enriquecidos + nueva herramienta `combat_brief`: orden de iniciativa, ronda/turno, HP/CA/estado/condiciones de todos (vista DM; vista jugador cualitativa), armas y ataques derivados de la hoja con bono/daño, espacios y concentración, acciones del monstruo (ataque a golpear/daño/rasgos) cargadas del bestiario, y eventos recientes del combate. Persistente entre reinicios.
- **C. HUD/TUI de jugador.** Fuera de alcance de esta iteración (anotado como futuro).

### O2 — Equilibrio de combates
- **A. Dejar solo `encounter_check` manual.** Es lo actual y falló (no se llamó). Rechazada.
- **B. Aviso automático + constructor de encuentros (elegida).** `combat_start` calcula dificultad real (reutilizando `CheckEncounter`), avisa si es `trivial`/`easy` para el tamaño del grupo y devuelve opciones equilibradas. Nueva herramienta `encounter_build` que propone 2–3 composiciones del bestiario para la dificultad objetivo (`easy|medium|hard|deadly`) usando presupuestos y multiplicadores optional rules (incluye tamaño de grupo).
- **C. Escalado automático de HP/daño en secreto.** Rechazada: falsea el stat block y el SRD bestiary; el DM debe elegir composición honesta.

### O3 — Uso del SRD bestiary / bestiario
- **A. Que el DM invente números.** Rechazada.
- **B. Cargar stat blocks del bestiario de campaña (formato SRD 5.2.1) + biblioteca externa opcional + `monster_lookup` (elegida).** `combat_start` autocompleta CA/PG/iniciativa/ataques/rasgos/CR/XP/Resistencias si faltan. `monster_lookup` busca por nombre en bestiario y, si se configura `GRIMORIO_MONSTER_LIBRARY` (archivo/directorio(s) markdown con bloques `## Nombre`), también en la biblioteca externa tipo MM/SRD. Si un monstruo no tiene stat block, el briefing lo marca (`statblock_missing: true`) para que el DM use `monster_lookup` o lo registre. Nota: el export local `SRD bestiary (2025).md` es HTML de 5etools y no es parseable; el bestiario de campaña es la fuente canónica en formato SRD 5.2.1.
- **C. Pipeline completo de importación del SRD 5.2.1.** Demasiado grande; línea futura.

### O4 — Voz y propuestas de los personajes
- **A. Solo prompt.** Débil; rechazada.
- **B. Herramienta `party_voice` + regla obligatoria en el prompt (elegida).** Devuelve por compañero (todos los PJ menos el foco del jugador): ficha de voz (rasgos, ideales, vínculos, defectos, metas, ganchos, clase/raza, HP/condiciones) y 3 semillas de propuesta deterministas ligadas a meta personal, gancho y objetivo de escena; incluye NPCs aliados opcionales vía `npc_brief`. El prompt obliga: cada escena al menos un compañero habla en primera persona con su voz y propone algo concreto; en combate dan opciones tácticas; nunca deciden por el PJ del jugador.
- **C. Diálogo generado en servidor.** Fuera de alcance.

### O5 — Cuota del modo táctico (3–5 combates)
- **A. Solo recordatorio en prompt.** Rechazada (ya existía y no se cumplió).
- **B. Persistir `game_mode` + herramienta `session_pacing` (elegida).** `live.json` gana `game_mode`; `session_pacing` cuenta combates de la sesión desde el journal, muestra objetivo (`tactical` 3–5 / `narrative` 1–2), estado (`on_track`/`below_quota`/`over_quota`), combates restantes y sugiere `encounter_build` + `session_beat_plan`. `combat_start` incluye un bloque `pacing`; `session_briefing` muestra modo y ritmo; el prompt obliga a planificar y cerrar sesión con el contador.
- **C. Forzar combates automáticamente.** Rechazada: la agencia de la mesa manda.

### O6 — Sello de sesión en eventos
- **A. Dejarlo así.** Rompe auditoría. Rechazada.
- **B. `Store.AppendEvent` hereda `SessionNum` de `live.json` si el emisor no lo puso (elegida).**

---

## 3. Tareas de implementación

- [x] **T1 — Modelo y journal**: `play.LiveState.GameMode`, `Combatant` con `actions/traits/cr/xp/speed/source`, `CombatState` con dificultad de encuentro; `Store.AppendEvent` sella `SessionNum` desde el estado vivo; `live_state_patch` acepta `game_mode`.
- [x] **T2 — Biblioteca de monstruos**: `MonsterLibrary` (bestiario de campaña `## Nombre` vía `parser.ParseStatBlock`, JSON de `monsters/`, biblioteca externa opcional `GRIMORIO_MONSTER_LIBRARY`); búsqueda normalizada; extracción de ataques (bono, daño, tipo) y rasgos; herramienta `monster_lookup`.
- [x] **T3 — Combate enriquecido**: `combat_start` autocompleta stat blocks del bestiario; calcula y devuelve `balance` (dificultad + aviso + sugerencias si trivial/easy) y `pacing`; `combat_brief` y `combat_status`/`combat_turn_next` devuelven briefing completo (orden, HP/CA/condiciones, armas/ataques del PJ con bono y daño, espacios/concentración, acciones del monstruo, eventos recientes); vista jugador sin filtrar HP/CA enemigos.
- [x] **T4 — Constructor de encuentros**: `encounter_build` con presupuesto optional rules, tamaño de grupo y biblioteca; devuelve 2–3 opciones equilibradas para la dificultad objetivo.
- [x] **T5 — Ritmo táctico**: `session_pacing` (modo, combates corridos, objetivo, estado, siguientes pasos); integrado en `combat_start` y `session_briefing`.
- [x] **T6 — Voz de compañeros**: `party_voice` (ficha de voz + propuestas + NPC aliados opcionales); servicio y handler.
- [x] **T7 — Prompt y docs**: `agents/grimorio-dm.md` (protocolo de combate con briefing/balance/MM, sección de compañeros que hablan y proponen, ritmo táctico, herramientas nuevas); `docs/features/mcp-tools.md`; tests del prompt actualizados.
- [x] **T8 — Verificación, merge y versión**: tests unitarios/handlers/prompt, suite completa, merge a `main`, bump `v5.10.0`, CHANGELOG, binario/agente instalados.

---

## 4. Verificación

### Suite y build (ejecutado 2026-12-26)

- `go test ./... -count=1 -timeout 540s` → **todas las paquetes `ok`** (root, agents, cmd/*, internal/compiler, internal/play, internal/services, internal/mcp, internal/mcp/handlers, internal/services/e2e, scripts...).
- `go test -race ./internal/play ./internal/services ./internal/mcp/... -count=1 -timeout 540s` → **`ok`** en `internal/play`, `internal/services`, `internal/mcp`, `internal/mcp/handlers`.
- `go build ./...` → OK. `golangci-lint` no está instalado en la máquina (no ejecutado; CI lo correrá).
- Tests nuevos: `internal/services/monster_library_test.go`, `internal/services/combat_quality_test.go`, `internal/services/expression_party_voice_test.go`, y casos de handlers en `internal/mcp/handlers/play_test.go` (`monster_lookup`, `combat_brief`, `encounter_build`, `session_pacing`, `party_voice`).

### Verificación end-to-end contra la campaña real (solo lectura, binario nuevo vía MCP stdio)

`monster_lookup(campaign="aventuras-desde-abajo", name="Lobo flaco")` →
`count: 1`, `Lobo flaco CR 0.25 AC 12 HP 36`, acción `Mordisco` con `attack_bonus: 4`, `damage: "1d6+2"`, `damage_type: "piercing"` (mejorada respecto al JSON vacío de la sesión).

`encounter_build(campaign="aventuras-desde-abajo", party_levels=[1,1,1,1], target="medium")` →
`library_size: 14`; 3 opciones **medium balanced** de 225 XP ajustado:
`Lobo flaco ×1 + Peajero de la Hermandad ×1`, `Matón de la Hermandad ×1 + Peajero ×1`, `Perro de garita ×1 + Peajero ×1`
(frente al «4 PJ vs 1 lobo = 50 XP, trivial» de la sesión revisada).

`party_voice(campaign="aventuras-desde-abajo")` →
`focus: Arthiom`, compañeros activos `[Capitán Castellano, Nilda, Raika]` (excluye el PJ del jugador y los pregens inactivos con 0 XP; `names=[...]` los incluye explícitamente). Cada uno con `voice` y 4 `proposal_seeds` ligadas a meta/gancho/objetivo de escena.

`session_pacing(campaign="aventuras-desde-abajo")` (sin mutar) →
`session_num: 1`, `game_mode: ""`, `status: "mode_unset"`; al fijar `game_mode="tactical"` en sesión nueva cuenta combates y marca `below_quota` hasta llegar a 3 (objetivo 3–5). `combat_brief` sin combate activo → `active: false`.

### Cobertura de los hallazgos

| Hallazgo | Resuelto por |
|----------|--------------|
| F1 Información incompleta en combate | T3 `combat_brief` + `brief` en `combat_start`/`combat_turn_next` + `combat_status` enriquecido |
| F2 Combate trivial 4 vs 1 | T3 `balance` con `advice`/`suggestions` + T4 `encounter_build` (3 opciones medium 225 XP) |
| F3 Sin bestiario/MM | T2 `MonsterLibrary`/`monster_lookup` + T3 autocompletado en `combat_start` (`Lobo flaco AC 12 HP 36`, `Mordisco +4 1d6+2`) |
| F4 Compañeros mudos | T6 `party_voice` + sección obligatoria en `agents/grimorio-dm.md` §5 |
| F5 Solo 1 combate en táctico | T1 `GameMode` + T5 `session_pacing` + `pacing` en `combat_start`/`session_briefing` + prompt/anti-patrones |
| F6 `session_num: 0` en eventos | T1 `Store.AppendEvent` hereda `SessionNum` de `live.json` |

### Entrega

- Merge a `main` + tag anotado `v5.10.0` + CHANGELOG actualizado.
- Binario recompilado e instalado en `~/.grimorio/grimorio`; prompt actualizado en `~/.config/opencode/agents/grimorio-dm.md`.

---

## 5. Fuera de alcance / siguientes ideas

- HUD/TUI de mesa con vista jugador en tiempo real.
- Importador del `SRD bestiary (2025).md` de 5etools (requiere pipeline aparte; la biblioteca externa acepta markdown plano con bloques `## Nombre`).
- Escalado automático de monstruos (rechazado por diseño: mejor composición honesta con `encounter_build`).
