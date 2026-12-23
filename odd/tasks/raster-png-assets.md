# ODD Task — Programmatic PNG assets (replace procedural SVGs)

## Objective
Replace procedurally generated SVG output for maps, dividers and flowcharts with rich,
programmatic PNG images rendered in-process in Go, keeping MCP tools/compiler integration
working and preserving legacy SVG support only for old campaigns.

## Needs reviewed
- Existing `internal/svg` only produced simple vector strings; no font/raster deps.
- Added `golang.org/x/image` v0.24.0 (compatible with Go 1.25) for `gofont` text rendering;
  no browser/external ImageMagick/rsvg dependency required.
- Shared layout generator (`svg.GenerateLayout`) reused; removed global RNG race.
- PNG embedding already supported by compiler via base64; flowchart embed now prefers PNG.

## Tasks
- [x] `internal/raster`: detailed 2x-resolution map renderer (dungeon/landscape/city textures,
      walls/shadows, corridors/doors, props/trees/rocks/buildings, wardrobes/lights, title banner,
      compass, scale/legend, seeded determinism), PNG dividers (ornate/simple/double, transparent),
      detailed PNG flowcharts (wrapped labels, typed nodes, orthogonal arrows, title/border).
- [x] `AssetService.GenerateMap/GenerateDivider` now write `.png` (legacy `.svg` filenames
      normalize to `.png`; `InsertImageReference` matches `.png`).
- [x] `FlowchartService.GeneratePNG/WriteFlowchartPNG`; MCP `generate_flowchart` returns
      `mime_type=image/png` + `png_path` (writes campaign root and `assets/flowchart.png`) or
      `png_base64`; removed old SVG generator path.
- [x] Compiler flowchart embed prefers `flowchart.png` data URI, falls back to legacy
      `flowchart.svg` for old campaigns; `map.md.tmpl` emits `.png`.
- [x] Prompts/skills/docs updated SVG→PNG; tests updated/added for PNG decoding, determinism,
      styles, divider transparency, flowchart, compiler PNG priority.

## Verification
- `go test ./... -count=1 -timeout 540s` → all packages pass
- `golangci-lint run ./...` → 0 issues
- `internal/raster` tests decode generated PNGs and verify dimensions/color richness/determinism.
