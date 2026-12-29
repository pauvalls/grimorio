---
title: Getting Started / Empezando
lang: en/es
---

<div class="lang-selector">
<a href="#english">English</a> | <a href="#espanol">Español</a>
</div>

---

<a name="english"></a>

# Getting Started with Grimorio

## Quick Install

```bash
curl -sSL https://raw.githubusercontent.com/pauvalls/grimorio/main/install.sh | sh
```

This installs:
- The Grimorio binary in `~/.grimorio/grimorio`, symlinked to `~/.local/bin/grimorio`
- The OpenCode integration: `mcp.servers.grimorio`, skills, agents and the `/grimorio` command
- Nothing else. It checks for a PDF engine but never installs one.

## Requirements

| Dependency | Needed for | Notes |
|------------|-----------|-------|
| Python 3 | Install and update | Merges `opencode.json` without corrupting it |
| Chrome / Chromium | PDF compilation | Preferred engine |
| wkhtmltopdf | PDF compilation | Fallback only, if Chrome is not available |
| Go 1.24+ | Building from source | Not needed for a normal install |

## Your First Campaign

Once installed, type in your AI assistant chat:

```
/grimorio A sunken city where the nobles are aquatic vampires
```

The `grimorio-architect` agent will first ask you to pick your language (English or Spanish), then ask a compact intake batch:
0. **Language** (English or Spanish, default English)
1. Campaign name (kebab-case, e.g., "sunken-city")
2. **Format** — one of:
   - `oneshot` — 1 self-contained compact chapter (recommended 1)
   - `oneshot-continuable` — 1 compact chapter + continuation hook; can be continued later (recommended 1)
   - `short` — 2-5 chapters, complete arc (recommended 3; default campaign format)
   - `short-cliffhanger` — 2-5 chapters ending on a continuation hook (recommended 3)
   - `long` — 6-12 chapters, multi-arc (recommended 8)
3. **Story definition** — choose **Guided by AI** or **Paste a paragraph**:
   - **Guided by AI** — the architect interviews you in compact rounds of
     focused questions until the premise passes the Story Solidity Checklist
     (premise, setting, conflict, stakes, hook, player hooks, tone, scope,
     level and legality) with no gaps or contradictions.
   - **Paste a paragraph** — paste an existing paragraph or summary; the
     architect extracts the same Story Brief and asks only for missing or
     contradictory essentials.
4. Player level range?
5. Desired tone?
6. Optional chapter count inside the format range (defaults to the recommended target)

The Story definition choice comes right after language (the old plain "Brief
idea" field is gone). Both modes end at a **Story Brief** approval step: review
the compact structured brief (name, logline, setting, tone, level, format,
conflict, stakes, hook, player hooks, unique angle, seeds/arcs plan and legal
note) and confirm or edit it before anything is generated. The one-shot fast
path uses the same choice and approval gate.

Then it generates everything automatically:
- Lore, NPCs, bestiary, encounters, maps
- Acts with numbered areas (SRD format)
- AI-generated cover art and illustrations (cached automatically)
- Procedural battle maps (detailed PNG rendered in Go)
- Professional PDF (D&D-styled layout)

### Campaign Templates

You can also pre-fill the answers with a template: Urban Fantasy, Gothic Horror, Maritime Adventure, Dungeon Crawl, or Political Intrigue. The template sets sensible defaults for tone, level range, and game mode.

### One-Shot Mode

Pick format `oneshot` or `oneshot-continuable` at intake and Grimorio switches
to the compact one-shot mode (`create_campaign(..., format="oneshot"|"oneshot-continuable")`):

- **One self-contained chapter** (`chapters/chapter_01.md`): 5-8 areas, 100-300
  words per area, 1200-3500 words total.
- **Inline cast**: NPCs, compact creature stat blocks, encounters, clues and
  treasure live in that chapter — no separate bestiary, NPC, encounter, quest
  or appendix files.
- **Proper closure**: the chapter ends after the areas with a level-2 closing
  section (`## Closing` / `## Cierre`, >=100 words) covering resolution
  (success/partial/failure), consequences, rewards & advancement and an
  epilogue. `finalize_chapter` and `check_oneshot` reject a missing or too-short
  closing.
- **Continuation hook**: `oneshot-continuable` additionally requires a
  continuation hook section in the closing part saved last (`## Continuation
  Hook` / `## Gancho de continuación`, level 2 or 3, >=50 words) so
  `continue_campaign` can extend it into `short`, `short-cliffhanger` or
  `long` later.
- **Optional pre-gens**: only generated if you ask for them.
- **One blocking gate**: `check_oneshot` must report `ready: true`
  (`check_campaign_format` delegates to it for one-shot formats); then export
  to PDF, Markdown or EPUB as usual.

No world bible (introduction, setting guide, lore), name pools, prologue, extra
chapters, backgrounds, art batch, maps, random tables, handouts, consolidation
or health dashboard are generated in one-shot mode. Full details in the
[One-Shot Mode Roadmap](oneshot-mode-roadmap.md) and the
[Campaign Formats Roadmap](campaign-formats-roadmap.md).

### Campaign Formats

Campaign formats use the full chapter-sequential pipeline, with the chapter
loop driven by the format's range instead of a fixed count:

- `short` (2-5 chapters, recommended 3, default): complete arc.
- `short-cliffhanger` (2-5 chapters, recommended 3): ends on an explicit
  continuation hook and can be continued into `long` with `continue_campaign`.
- `long` (6-12 chapters, recommended 8): multi-arc campaign with milestones
  every 2-3 chapters.

`oneshot-continuable` can also be continued with `continue_campaign` into
`short`, `short-cliffhanger` or `long`. Before export, campaign formats pass
the blocking `check_campaign_format` gate (chapter count in range, cliffhanger
hook when required, consistency). See the
[Campaign Formats Roadmap](campaign-formats-roadmap.md).

## Story Brief Template

```
**Campaign Name:** (kebab-case)
**Setting:** (one-sentence premise)
**Tone:** (heroic, dark, humorous, political, horror, mystery)
**Level Range:** (1-3, 4-6, 7-10, 11-15, 16-20)
**Format:** (oneshot, oneshot-continuable, short, short-cliffhanger, long)
**Themes:** (comma-separated)
**Villain Type:** (optional)
**McGuffin:** (optional)
```

## Next Steps

- **[Session Tutorial](tutorials/session-tutorial.md)** — Run your first session
- **[Character Creation](tutorials/character-creation.md)** — Generate PCs
- **[Session Generator](tutorials/session-generator.md)** — Adapt sessions to your party
- **[PDF Compiler](features/pdf-compiler.md)** — Customize PDF output
- **[MCP Tools](features/mcp-tools.md)** — Full tool reference
- **[Architecture](features/architecture.md)** — How Grimorio works

## Validate your campaign

Before you compile to PDF, run the consistency gate:

```bash
grimorio validate --scope=all my-campaign
```

The CLI runs 17 rules (lore integrity, narrative-state parity, faction
reputation, SRD format) and prints a PASS/WARN/FAIL summary. Exit
code is 0 when clean, 1 when there are errors, 2 on usage problems.

```bash
# Just the SRD format rules (legacy alias)
grimorio validate --scope=format my-campaign

# SRD 5.2.1 legal compliance only
grimorio validate --scope=srd my-campaign
grimorio compliance my-campaign      # full compliance report (protected terms + attribution)

# Machine-readable output for CI / scripts
grimorio validate --scope=all --json my-campaign > report.json
```

For a real-world example of a full campaign going through the gate,
read the **[La Hoja de Vlad walkthrough](walkthroughs/la-hoja-de-vlad.md)**.

## Export to Other Formats

In addition to PDF, the `export_campaign` MCP tool can export your campaign as:

- **Markdown** — concatenated in canonical file order, good for git or Obsidian
- **EPUB 3** — a valid e-reader format (OPF, NCX, XHTML)

There is no `grimorio export_campaign` CLI command: ask the agent instead, for example
"export my-campaign as markdown". PDF remains the default and most-styled output.

## Check Campaign Health

Get a 0-100 score across six axes of campaign quality:

```
Use the campaign_health_dashboard MCP tool from any agent
```

The dashboard measures:

| Axis | What it measures |
|------|------------------|
| **Overall Health** | Weighted average of all axes |
| **Canon Completeness** | Are all referenced entities defined? |
| **Narrative Coherence** | Are timeline + decisions consistent? |
| **Faction Balance** | Are factions distributed sensibly? |
| **SRD Compliance** | Do areas/hooks/box text meet SRD format? |
| **Hook Coverage** | Are there enough character hooks per area? |

## Image Generation Cache

Generated images are cached automatically at `~/.cache/grimorio/images/` using a SHA-256 key derived from prompt + model + dimensions + provider. Re-running the same prompt returns instantly from the cache. The MCP `force_regenerate` parameter bypasses the cache when you need a fresh result.

## Campaign Storage

Campaigns are stored in `~/campaigns/` by default:

```
~/campaigns/
└── sunken-city/
    ├── campaign.pdf          # Final PDF
    ├── campaign.html         # HTML version
    ├── lore.md               # World backstory
    ├── areas/                 # Chapters with areas
    ├── npcs/                 # NPCs and factions
    ├── bestiary/             # Monster stat blocks
    ├── characters/           # Character sheets
    └── assets/               # Maps and AI art
```

To change the default location:

```bash
export CAMPAIGN_ROOT="/path/to/your/campaigns"
```

---

<a name="espanol"></a>

# Empezando con Grimorio

## Instalación Rápida

```bash
curl -sSL https://raw.githubusercontent.com/pauvalls/grimorio/main/install.sh | sh
```

Esto instala:
- El binario de Grimorio en `~/.grimorio/grimorio`, enlazado en `~/.local/bin/grimorio`
- La integración con OpenCode: `mcp.servers.grimorio`, skills, agents y el comando `/grimorio`
- Nada más. Verifica si hay un motor de PDF, pero no lo instala.

## Requisitos

| Dependencia | Para qué | Notas |
|-------------|----------|-------|
| Python 3 | Instalar y actualizar | Fusiona `opencode.json` sin corromperlo |
| Chrome / Chromium | Compilar el PDF | Motor preferido |
| wkhtmltopdf | Compilar el PDF | Solo como respaldo si no hay Chrome |
| Go 1.24+ | Compilar desde el código fuente | No hace falta para una instalación normal |

## Tu Primera Campaña

Una vez instalado, escribe en el chat de tu asistente IA:

```
/grimorio Una ciudad hundida donde los nobles son vampiros acuáticos
```

El agente `grimorio-architect` primero te preguntará el idioma (inglés o español), luego te hará un intake compacto:
0. **Idioma** (inglés o español, default inglés)
1. Nombre de campaña (kebab-case, ej. "ciudad-hundida")
2. **Formato** — uno de:
   - `oneshot` — 1 capítulo compacto autocontenido (recomendado 1)
   - `oneshot-continuable` — 1 capítulo compacto + gancho de continuación; se puede continuar luego (recomendado 1)
   - `short` — 2-5 capítulos, arco completo (recomendado 3; formato de campaña por defecto)
   - `short-cliffhanger` — 2-5 capítulos que terminan en un gancho de continuación (recomendado 3)
   - `long` — 6-12 capítulos, multi-arco (recomendado 8)
3. **Definición de la historia** — elegí **Guiada por IA** o **Pegar un párrafo**:
   - **Guiada por IA** — el arquitecto te entrevista en rondas compactas de
     preguntas enfocadas hasta que la premisa cumpla el Story Solidity Checklist
     (premisa, ambientación, conflicto, apuestas, gancho, ganchos de
     personajes, tono, alcance, nivel y legalidad) sin huecos ni
     contradicciones.
   - **Pegar un párrafo** — pegá un párrafo o resumen existente; el arquitecto
     extrae el mismo Story Brief y solo pregunta lo faltante o contradictorio.
4. ¿Rango de nivel de jugadores?
5. ¿Tono deseado?
6. Capítulos opcionales dentro del rango (por defecto el objetivo recomendado)

La elección de definición de la historia va justo después del idioma (ya no
existe el viejo campo "Idea breve"). Ambos modos terminan en un paso de
aprobación del **Story Brief**: revisá el brief estructurado compacto (nombre,
logline, ambientación, tono, nivel, formato, conflicto, apuestas, gancho,
ganchos de personajes, ángulo único, plan de semillas/arcos y nota legal) y
confirmalo o editalo antes de que se genere cualquier cosa. El camino rápido de
one-shot usa la misma elección y el mismo gate de aprobación.

Luego genera todo automáticamente:
- Trasfondo, NPCs, bestiario, encuentros, mapas
- Actos con áreas numeradas (formato SRD)
- Portada e ilustraciones generadas por IA (cacheadas automáticamente)
- Mapas de batalla procedimentales (PNG detallados renderizados en Go)
- PDF profesional (estilo D&D)

### Templates de Campaña

También podés pre-rellenar las respuestas con un template: Urban Fantasy, Gothic Horror, Maritime Adventure, Dungeon Crawl o Political Intrigue. El template setea defaults razonables para tono, rango de nivel y modo de juego.

### Modo One-Shot

Si elegís el formato `oneshot` o `oneshot-continuable` en el intake, Grimorio
cambia al modo one-shot compacto (`create_campaign(..., format="oneshot"|"oneshot-continuable")`):

- **Un solo capítulo autocontenido** (`chapters/chapter_01.md`): 5-8 áreas,
  100-300 palabras por área, 1200-3500 palabras en total.
- **Elenco inline**: NPCs, stat blocks compactos de criaturas, encuentros,
  pistas y tesoro viven en ese capítulo — sin archivos separados de bestiario,
  NPCs, encuentros, quests ni apéndices.
- **Cierre real**: el capítulo termina después de las áreas con una sección de
  cierre de nivel 2 (`## Cierre` / `## Closing`, >=100 palabras) que cubre
  resolución (éxito/parcial/fracaso), consecuencias, recompensas y avance, y
  epílogo. `finalize_chapter` y `check_oneshot` rechazan un cierre ausente o
  demasiado corto.
- **Gancho de continuación**: `oneshot-continuable` además requiere una sección
  de continuación en la parte `closing` guardada al final (`## Gancho de
  continuación` / `## Continuation Hook`, nivel 2 o 3, >=50 palabras) para
  poder continuar la campaña con `continue_campaign` a `short`,
  `short-cliffhanger` o `long`.
- **PJs pre-generados opcionales**: solo si los pedís.
- **Un gate bloqueante**: `check_oneshot` debe devolver `ready: true`
  (`check_campaign_format` delega en él para formatos one-shot); después
  exportás a PDF, Markdown o EPUB como siempre.

En modo one-shot no se generan biblia del mundo (introducción, guía de
ambientación, lore), pools de nombres, prólogo, capítulos extra, trasfondos,
batch de arte, mapas, tablas aleatorias, handouts, consolidación ni health
dashboard. Detalles completos en el [Roadmap de Modo One-Shot](oneshot-mode-roadmap.md)
y el [Roadmap de Formatos de Campaña](campaign-formats-roadmap.md).

### Formatos de Campaña

Los formatos de campaña usan el pipeline secuencial de capítulos completo, con
el loop de capítulos determinado por el rango del formato en vez de una
cantidad fija:

- `short` (2-5 capítulos, recomendado 3, por defecto): arco completo.
- `short-cliffhanger` (2-5 capítulos, recomendado 3): termina en un gancho de
  continuación y se puede continuar a `long` con `continue_campaign`.
- `long` (6-12 capítulos, recomendado 8): campaña multi-arco con hitos cada
  2-3 capítulos.

`oneshot-continuable` también se puede continuar con `continue_campaign` a
`short`, `short-cliffhanger` o `long`. Antes de exportar, los formatos de
campaña pasan el gate bloqueante `check_campaign_format` (cantidad de capítulos
en rango, gancho de cliffhanger cuando corresponde, consistencia). Ver el
[Roadmap de Formatos de Campaña](campaign-formats-roadmap.md).

## Plantilla de Brief de Historia

```
**Nombre de Campaña:** (kebab-case)
**Ambientación:** (premisa de una oración)
**Tono:** (heroico, oscuro, humorístico, político, terror, misterio)
**Rango de Nivel:** (1-3, 4-6, 7-10, 11-15, 16-20)
**Formato:** (oneshot, oneshot-continuable, short, short-cliffhanger, long)
**Temas:** (separados por comas)
**Tipo de Villano:** (opcional)
**McGuffin:** (opcional)
```

## Próximos Pasos

- **[Tutorial de Sesión](tutorials/session-tutorial.md)** — Ejecuta tu primera sesión
- **[Creación de Personajes](tutorials/character-creation.md)** — Genera PJs
- **[Generador de Sesiones](tutorials/session-generator.md)** — Adapta sesiones a tu grupo
- **[Compilador PDF](features/pdf-compiler.md)** — Personaliza el PDF
- **[Herramientas MCP](features/mcp-tools.md)** — Referencia completa de herramientas
- **[Arquitectura](features/architecture.md)** — Cómo funciona Grimorio

## Validá tu Campaña

Antes de compilar a PDF, corré el consistency gate:

```bash
grimorio validate --scope=all mi-campana
```

El CLI corre 17 reglas (lore integrity, narrative-state parity, faction
reputation, formato SRD) e imprime un resumen PASS/WARN/FAIL. El exit
code es 0 cuando está limpio, 1 cuando hay errores, 2 en problemas de
uso.

```bash
# Solo reglas de formato SRD (alias legado)
grimorio validate --scope=format mi-campana

# Solo cumplimiento legal SRD 5.2.1
grimorio validate --scope=srd mi-campana
grimorio compliance mi-campana       # reporte completo (términos protegidos + atribución)

# Output machine-readable para CI / scripts
grimorio validate --scope=all --json mi-campana > report.json
```

Para un ejemplo real de una campaña completa pasando por el gate, leé
el **[walkthrough de La Hoja de Vlad](walkthroughs/la-hoja-de-vlad.md)**.

## Exportá a Otros Formatos

Además de PDF, la tool MCP `export_campaign` puede exportar tu campaña como:

- **Markdown** — concatenado en orden canónico de archivos, ideal para git u Obsidian
- **EPUB 3** — formato válido de e-reader (OPF, NCX, XHTML)

No existe un comando CLI `grimorio export_campaign`: hay que pedírselo al agente, por ejemplo
"exportá mi-campana como markdown". PDF sigue siendo el default y el más estilizado.

## Chequeá la Salud de Campaña

Obtené un puntaje 0-100 en seis ejes de calidad de campaña:

```
Usá la tool MCP campaign_health_dashboard desde cualquier agente
```

El dashboard mide:

| Eje | Qué mide |
|-----|----------|
| **Overall Health** | Promedio ponderado de todos los ejes |
| **Canon Completeness** | ¿Están definidas todas las entidades referenciadas? |
| **Narrative Coherence** | ¿Son consistentes timeline + decisiones? |
| **Faction Balance** | ¿Están las facciones distribuidas razonablemente? |
| **SRD Compliance** | ¿Cumplen las áreas/hooks/box text el formato SRD? |
| **Hook Coverage** | ¿Hay suficientes hooks de personaje por área? |

## Caché de Generación de Imágenes

Las imágenes generadas se cachean automáticamente en `~/.cache/grimorio/images/` usando una clave SHA-256 derivada de prompt + modelo + dimensiones + provider. Re-ejecutar el mismo prompt devuelve instantáneamente desde la caché. El parámetro MCP `force_regenerate` bypasea la caché cuando necesitás un resultado fresco.

## Almacenamiento de Campañas

Las campañas se guardan en `~/campaigns/` por defecto:

```
~/campaigns/
└── ciudad-hundida/
    ├── campaign.pdf          # PDF final
    ├── campaign.html         # Versión HTML
    ├── lore.md               # Trasfondo del mundo
    ├── areas/                 # Capítulos con áreas
    ├── npcs/                 # NPCs y facciones
    ├── bestiary/             # Estadísticas de monstruos
    ├── characters/           # Hojas de personaje
    └── assets/               # Mapas y arte de IA
```

Para cambiar la ubicación por defecto:

```bash
export CAMPAIGN_ROOT="/path/to/your/campaigns"
```
