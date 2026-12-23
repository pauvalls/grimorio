package raster

import (
	"fmt"
	"image"
	"math/rand"
	"strings"
)

// PlayerMapFeature is one player-visible feature rendered on an exported map.
type PlayerMapFeature struct {
	ID        string
	Type      string
	Label     string
	X, Y      float64
	HasCoords bool
}

// PlayerMapConfig configures a player-facing PNG map export.
type PlayerMapConfig struct {
	Title       string
	Description string
	Scale       string
	GridVisible bool
	Features    []PlayerMapFeature
	Width       int
	Height      int
	Seed        int64
}

// GeneratePlayerMapPNG renders a player-safe map from its visible features.
func GeneratePlayerMapPNG(cfg PlayerMapConfig) ([]byte, error) {
	if cfg.Width <= 0 {
		cfg.Width = 900
	}
	if cfg.Height <= 0 {
		cfg.Height = 650
	}
	scale := mapScale
	W, H := cfg.Width*scale, cfg.Height*scale
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	parchment := c(0xe8, 0xdc, 0xc0, 255)
	parchmentDark := c(0xd2, 0xc2, 0x9e, 255)
	ink := c(0x3a, 0x2b, 0x1c, 255)
	gold := c(0xb7, 0x91, 0x45, 255)
	grid := c(0x8f, 0x7b, 0x5c, 255)
	seed := cfg.Seed
	if seed == 0 {
		seed = 77
	}
	rng := rand.New(rand.NewSource(seed))

	// Parchment gradient and fibre texture.
	for y := 0; y < H; y++ {
		t := float64(y) / float64(H)
		fillRect(img, 0, float64(y), float64(W), 1, mix(parchment, parchmentDark, t*0.65))
	}
	for i := 0; i < 300; i++ {
		x := float64(rng.Intn(W))
		y := float64(rng.Intn(H))
		fillCircle(img, x, y, float64(rng.Intn(3)+1), withAlpha(ink, 0.06))
	}
	// Frame
	strokeRoundedRect(img, 14, 14, float64(W)-28, float64(H)-28, 14, 5, ink)
	strokeRoundedRect(img, 26, 26, float64(W)-52, float64(H)-52, 9, 2, gold)
	for _, p := range []pt{{40, 40}, {float64(W) - 40, 40}, {40, float64(H) - 40}, {float64(W) - 40, float64(H) - 40}} {
		drawDiamond(img, p.X, p.Y, 12, ink)
		drawDiamond(img, p.X, p.Y, 7, gold)
	}

	// Map area
	mx, my := 70.0, 130.0
	mw, mh := float64(W)-140, float64(H)-230
	fillRoundedRect(img, mx, my, mw, mh, 8, withAlpha(c(0xf3, 0xe9, 0xd2, 250), 1))
	strokeRoundedRect(img, mx, my, mw, mh, 8, 2, withAlpha(ink, 0.7))
	if cfg.GridVisible {
		gs := float64(40 * scale)
		for x := mx + gs; x < mx+mw; x += gs {
			fillRect(img, x, my+2, 1, mh-4, withAlpha(grid, 0.35))
		}
		for y := my + gs; y < my+mh; y += gs {
			fillRect(img, mx+2, y, mw-4, 1, withAlpha(grid, 0.35))
		}
	}

	// Title
	if cfg.Title != "" {
		drawText(img, cfg.Title, float64(W)/2, 64, 26, true, ink, "center", false)
		drawThickLine(img, float64(W)/2-160, 86, float64(W)/2+160, 86, 2, gold)
		drawDiamond(img, float64(W)/2, 86, 7, gold)
	}
	if cfg.Description != "" {
		desc := wrapLabel(cfg.Description, 80)
		lines := strings.Split(desc, "\n")
		if len(lines) > 2 {
			lines = lines[:2]
		}
		for i, l := range lines {
			drawText(img, l, float64(W)/2, 100+float64(i)*17, 13, false, withAlpha(ink, 0.9), "center", false)
		}
	}

	features := cfg.Features
	hasCoords := false
	for _, f := range features {
		if f.HasCoords {
			hasCoords = true
			break
		}
	}
	if len(features) > 0 {
		if hasCoords {
			maxX, maxY := 1.0, 1.0
			normalized := true
			for _, f := range features {
				if f.HasCoords {
					if f.X > 1.01 || f.Y > 1.01 || f.X < 0 || f.Y < 0 {
						normalized = false
					}
					if f.X > maxX {
						maxX = f.X
					}
					if f.Y > maxY {
						maxY = f.Y
					}
				}
			}
			for idx, f := range features {
				if !f.HasCoords {
					continue
				}
				var px, py float64
				if normalized {
					px = mx + 30 + f.X*(mw-60)
					py = my + 30 + f.Y*(mh-60)
				} else {
					px = mx + 30 + (f.X/maxX)*(mw-60)
					py = my + 30 + (f.Y/maxY)*(mh-60)
				}
				drawPlayerFeature(img, f, px, py, ink, gold, parchment, idx)
			}
		} else {
			// No coordinates yet: lay out feature cards in a readable grid.
			cols := 3
			if len(features) < cols {
				cols = len(features)
			}
			rows := (len(features) + cols - 1) / cols
			cellW := (mw - 40) / float64(cols)
			cellH := (mh - 40) / float64(maxInt(1, rows))
			for i, f := range features {
				col := i % cols
				row := i / cols
				px := mx + 20 + cellW*float64(col) + cellW/2
				py := my + 20 + cellH*float64(row) + cellH/2
				drawPlayerFeature(img, f, px, py, ink, gold, parchment, i)
			}
		}
	} else {
		drawText(img, "No visible features", mx+mw/2, my+mh/2, 18, false, withAlpha(ink, 0.6), "center", false)
	}

	// Compass + scale strip
	cx, cy := float64(W)-72, float64(H)-76
	fillCircle(img, cx, cy, 28, withAlpha(parchment, 0.8))
	strokeCircle(img, cx, cy, 28, 2, ink)
	fillPolygon(img, []pt{{cx, cy - 24}, {cx + 5, cy - 3}, {cx - 5, cy - 3}}, ink)
	fillPolygon(img, []pt{{cx, cy + 24}, {cx + 4, cy + 3}, {cx - 4, cy + 3}}, withAlpha(ink, 0.5))
	fillPolygon(img, []pt{{cx - 24, cy}, {cx - 3, cy - 4}, {cx - 3, cy + 4}}, withAlpha(ink, 0.5))
	fillPolygon(img, []pt{{cx + 24, cy}, {cx + 3, cy - 4}, {cx + 3, cy + 4}}, withAlpha(ink, 0.5))
	drawText(img, "N", cx, cy-38, 12, true, ink, "center", false)

	scaleLabel := cfg.Scale
	if scaleLabel == "" {
		scaleLabel = "1 square = 5 feet"
	}
	fillRoundedRect(img, 46, float64(H)-92, 300, 28, 5, withAlpha(parchment, 0.9))
	strokeRoundedRect(img, 46, float64(H)-92, 300, 28, 5, 1.5, withAlpha(ink, 0.7))
	drawText(img, scaleLabel, 60, float64(H)-78, 12, false, ink, "left", false)
	// small scale bar
	barX, barY := 250.0, float64(H)-72
	for i := 0; i < 4; i++ {
		col := ink
		if i%2 == 1 {
			col = gold
		}
		fillRect(img, barX+float64(i)*14, barY, 14, 6, col)
	}
	return encodePNG(img)
}

func drawPlayerFeature(img *image.RGBA, f PlayerMapFeature, x, y float64, ink, gold, parchment rgb, idx int) {
	typ := strings.ToLower(strings.TrimSpace(f.Type))
	label := f.Label
	switch typ {
	case "room":
		w, h := 138.0, 78.0
		fillRoundedRect(img, x-w/2+3, y-h/2+4, w, h, 8, withAlpha(c(0, 0, 0, 255), 0.18))
		fillRoundedRect(img, x-w/2, y-h/2, w, h, 7, c(0x4a, 0x3a, 0x2a, 255))
		strokeRoundedRect(img, x-w/2, y-h/2, w, h, 7, 3, ink)
		fillRoundedRect(img, x-w/2+7, y-h/2+7, w-14, h-14, 4, withAlpha(c(0x5e, 0x4a, 0x34, 255), 0.8))
		drawText(img, labelOr(label, "Room"), x, y, 12, true, c(0xf5, 0xf0, 0xe6, 255), "center", true)
	case "door":
		fillRoundedRect(img, x-18, y-9, 36, 18, 4, c(0x6b, 0x4a, 0x2e, 255))
		strokeRoundedRect(img, x-18, y-9, 36, 18, 4, 2, gold)
		drawText(img, labelOr(label, "Door"), x, y+22, 11, false, ink, "center", false)
	case "passage":
		drawThickLine(img, x-24, y, x+24, y, 6, withAlpha(ink, 0.7))
		drawThickLine(img, x-24, y, x+24, y, 2, parchment)
		drawText(img, labelOr(label, "Passage"), x, y+22, 11, false, ink, "center", false)
	case "stairs":
		for i := 0; i < 4; i++ {
			fillRect(img, x-18+float64(i)*2, y-14+float64(i)*8, 36-float64(i)*4, 5, withAlpha(ink, 0.85))
		}
		drawText(img, labelOr(label, "Stairs"), x, y+30, 11, false, ink, "center", false)
	case "hazard":
		fillPolygon(img, []pt{{x, y - 20}, {x + 20, y + 16}, {x - 20, y + 16}}, c(0x9c, 0x3b, 0x2f, 255))
		strokeCircle(img, x, y+4, 14, 2, ink)
		drawText(img, "!", x, y+4, 14, true, c(0xff, 0xf3, 0xd6, 255), "center", false)
		drawText(img, labelOr(label, "Hazard"), x, y+34, 11, false, ink, "center", false)
	case "furniture":
		fillRoundedRect(img, x-16, y-12, 32, 24, 3, c(0x6b, 0x4a, 0x2e, 255))
		strokeRoundedRect(img, x-16, y-12, 32, 24, 3, 2, ink)
		drawThickLine(img, x-12, y-8, x+12, y+8, 1.5, withAlpha(gold, 0.8))
		drawText(img, labelOr(label, "Furniture"), x, y+28, 11, false, ink, "center", false)
	case "decoration":
		fillCircle(img, x, y-6, 14, c(0x4d, 0x6b, 0x3d, 255))
		fillCircle(img, x-8, y, 10, c(0x3d, 0x5a, 0x31, 255))
		fillCircle(img, x+8, y, 10, c(0x5a, 0x7a, 0x45, 255))
		drawText(img, labelOr(label, "Decoration"), x, y+28, 11, false, ink, "center", false)
	default:
		fillCircle(img, x, y, 13, withAlpha(gold, 0.9))
		strokeCircle(img, x, y, 13, 2, ink)
		drawText(img, fmt.Sprintf("%d", idx+1), x, y, 10, true, ink, "center", false)
		if label != "" {
			drawText(img, label, x, y+26, 11, false, ink, "center", false)
		}
	}
}

func labelOr(label, fallback string) string {
	if strings.TrimSpace(label) == "" {
		return fallback
	}
	return label
}
