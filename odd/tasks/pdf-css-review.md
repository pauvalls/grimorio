# PDF & CSS review — cover flow, TOC, page furniture and callouts

## Objective

Review the compiled campaign PDF stylesheet, fix the layout defects that
degrade readable output, and ship a roadmap-backed CSS/HTML pass that can be
verified on `la-fosa-de-mithral` without breaking existing compiler contracts.

## Problem (observations on `la-fosa-de-mithral/campaign.pdf`, v5.8.1)

1. **Cover hides page 1 content.** `.cover-wrapper` is `position: absolute`
   with `height: 100%; min-height: 297mm`, taking the cover out of normal flow.
   `.campaign-body` starts at the top of page 1 behind the dark cover; the
   first page of Session Zero is invisible in the rendered PDF (page 1 text
   extraction shows Session Zero under a dark cover; page 2 resumes mid-way).
2. **TOC is broken.** `generateTOC` emits hard-coded section keys
   (`#sec-introduction`, `#sec-chapters`, …) that do not match the rendered
   H1 IDs (`#sec-introduction-introducci-n-la-fosa-de-mithral`, …), so every
   TOC link is dead. Labels are internal section names instead of real
   headings, and `.page-ref` relies on Chromium's unsupported
   `target-counter()`, leaving empty spans. The TOC also lacks a page break
   before it and currently starts at the bottom of page 2 after Session Zero.
3. **No controlled page furniture.** `@page` disables all five Chromium
   margin boxes, which is right for suppressing default header/footer leaks,
   but leaves the PDF with no page numbers or navigation aid.
4. **Callout ambiguity.** `.read-aloud:has(strong)` restyles any read-aloud
   containing bold text as a sidebar while keeping the “📖 Para Leer en Voz
   Alta” label. DM-only blockquotes (`**Nota para el DM**`, `**Clave del
   DM**`, …) are still emitted as `.read-aloud`, so DM notes are labelled as
   player read-aloud text. The emoji label adds a NotoColorEmoji Type 3 font
   and looks out of place in print.
5. **Fragmentation gaps.** `ul, ol { break-inside: avoid }` keeps entire long
   lists together, while `h2`–`h5` only use legacy `page-break-after: avoid`
   (no modern `break-after`/`column-break-after`), allowing orphan headings
   at column bottoms in the two-column body.
6. **Print colour hardening.** Only table cells set
   `print-color-adjust: exact`; callouts, cover and body backgrounds rely on
   engine defaults.

## Scope

- `internal/compiler/templates/dnd-style.css`
- `internal/compiler/compiler.go` (TOC generation, DM-note blockquote
  classification, HTML order around the cover/TOC)
- Compiler CSS/PDF regression tests and snapshots
- Local verification on `la-fosa-de-mithral/campaign.pdf`

Out of scope (noted for a future pass): markdown formatting leaking inside
raw HTML blocks (`**Herramientas...**` in Session Zero shock points), true
TOC page numbers (Chromium print does not implement `target-counter()`;
would require a second PDF layout pass or external PDF tooling), and remote
Google Fonts localisation.

## Roadmap

- [x] **T1 — Cover page returns to normal flow.** Make `.cover-wrapper` a
  relative, exact A4 block (210×297 mm) with `break-after: page`, keeping its
  children absolutely positioned inside it. Page 1 must render the cover only;
  page 2 must start with the first front-matter content.
- [x] **T2 — Typography, fragmentation and print-colour hardening.** Add
  `print-color-adjust: exact` globally; add modern
  `break-after`/`column-break-after: avoid` to `h2`–`h5`; allow `ul, ol` to
  fragment across columns/pages while keeping each `li` intact; keep existing
  callout/table fragmentation contracts.
- [x] **T3 — Real TOC entries and placement.** Build TOC from the actual
  rendered `<h1 id>` headings (correct anchors and labels), place it at the
  front of `.campaign-body` on its own page (`break-before: page`), and remove
  the dead empty `.page-ref` span/styles.
- [x] **T4 — Controlled page numbers.** Enable a styled
  `@bottom-center` page counter on content pages and suppress it on the cover
  via `@page :first`; keep all other default margin boxes disabled.
- [x] **T5 — Read-aloud / DM-note cleanup.** Remove the emoji from the
  `.read-aloud::before` label; stop using `:has(strong)` to turn read-alouds
  into sidebars; classify DM-prefixed blockquotes as `.dm-sidebar` in the
  compiler so they render with the DM Only label instead of the read-aloud
  label.
- [x] **T6 — Regression tests, docs and verification.** Update CSS contract
  tests + snapshots, add TOC anchor/label tests, DM-note classification tests
  and PDF layout assertions; recompile `la-fosa-de-mithral` and verify cover
  separation, visible Session Zero, working TOC anchors, page numbers and no
  regressions.

## Acceptance criteria

- `go test ./...` and `go vet ./...` pass; CSS snapshots updated.
- In the regenerated `la-fosa-de-mithral` PDF:
  - page 1 is the cover only and page 2 starts Session Zero (no hidden page);
  - TOC has real H1 labels and every `href` resolves to an existing id;
  - TOC starts on its own page;
  - content pages show a controlled page number footer, cover does not;
  - DM notes render as `.dm-sidebar` (DM Only), not as read-aloud boxes;
  - read-aloud label has no emoji and bold read-alouds keep read-aloud style.
- Existing table/stat-block/cover-single-page/read-aloud contracts remain
  green.

## Route

Direct inline/one bounded writer on branch `feat/pdf-css-polish`; verification
with focused compiler tests, full `go test ./...`, and a real PDF compile of
`la-fosa-de-mithral`.

## Verification evidence

- `go test ./...` — passed (all packages).
- `go test -count=1 ./internal/compiler ./internal/mcp/...` — passed
  (includes `TestCompilePDFLayoutStructure`, CSS contract/snapshot tests, TOC
  anchor/label test, DM-note classification tests).
- `go vet ./...` — passed.
- `la-fosa-de-mithral` recompiled with the updated compiler:
  - pages: `231` (was `237`); page 1 is cover-only (dark image, no page
    footer); page 2 is the TOC on its own page; page 3 starts
    `Session Zero — Guía para el DM` (previously hidden behind the cover).
  - TOC: `21` entries, `0` broken `href`s, `0` `page-ref` spans; labels are
    real H1 titles (e.g. `Capítulo 1: La Corona`).
  - Footer page numbers present on content pages (`2`, `3`, `4`, … `231`);
    cover has none.
  - `0` nested read-aloud callouts; `8` `.dm-sidebar` blocks (including the
    Session Zero `Nota para el DM`); `76` read-aloud callouts; no `📖` emoji
    in generated HTML.
- Files: `internal/compiler/templates/dnd-style.css`,
  `internal/compiler/compiler.go`, compiler tests.
