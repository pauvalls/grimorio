package raster

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/pauvalls/grimorio/internal/svg"
)

func decodePNG(t *testing.T, data []byte) (int, int, func(x, y int) [4]uint8) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("invalid PNG: %v", err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy(), func(x, y int) [4]uint8 {
		r, g, bl, a := img.At(x, y).RGBA()
		return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), uint8(a >> 8)}
	}
}

func TestGenerateBattleMapPNGStylesAndSeed(t *testing.T) {
	for _, style := range []svg.MapStyle{svg.MapStyleDungeon, svg.MapStyleLandscape, svg.MapStyleCity} {
		cfg := svg.DefaultBattleMapConfig()
		cfg.Style = style
		cfg.Seed = 42
		cfg.Title = "The Sunken Keep"
		cfg.Labels = []string{"Entrance", "Hall", "Vault", "Shrine"}
		data, err := GenerateBattleMapPNG(cfg)
		if err != nil {
			t.Fatalf("style %s: %v", style, err)
		}
		w, h, at := decodePNG(t, data)
		if w != cfg.Width*mapScale || h != cfg.Height*mapScale {
			t.Fatalf("style %s bounds = %dx%d, want %dx%d", style, w, h, cfg.Width*mapScale, cfg.Height*mapScale)
		}
		// Not a blank image: sample a grid of pixels and require multiple colors.
		colors := map[[4]uint8]bool{}
		for y := 0; y < h; y += h / 12 {
			for x := 0; x < w; x += w / 12 {
				colors[at(x, y)] = true
			}
		}
		if len(colors) < 4 {
			t.Fatalf("style %s image too flat (%d sampled colors)", style, len(colors))
		}
		// Deterministic for the same seed.
		again, err := GenerateBattleMapPNG(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, again) {
			t.Fatalf("style %s is not deterministic for a fixed seed", style)
		}
	}
}

func TestGenerateBattleMapPNG_HasPainterlyTexture(t *testing.T) {
	cfg := svg.DefaultBattleMapConfig()
	cfg.Style = svg.MapStyleCity
	cfg.Seed = 99
	cfg.Title = "Textured District"
	cfg.Labels = []string{"Market", "Docks"}
	data, err := GenerateBattleMapPNG(cfg)
	if err != nil {
		t.Fatalf("GenerateBattleMapPNG() error: %v", err)
	}
	w, h, at := decodePNG(t, data)
	colors := map[[4]uint8]bool{}
	neighborDiffs := 0
	for y := 0; y < h-3; y += 3 {
		for x := 0; x < w-3; x += 3 {
			a := at(x, y)
			b := at(x+3, y+3)
			colors[a] = true
			if a != b {
				neighborDiffs++
			}
		}
	}
	if len(colors) < 120 {
		t.Errorf("expected painted texture with many tonal variations, got %d sampled colors", len(colors))
	}
	if neighborDiffs < 500 {
		t.Errorf("expected visible grain/texture across the map, got only %d changed neighboring samples", neighborDiffs)
	}
}

func TestGenerateDividerPNG(t *testing.T) {
	for _, style := range []string{"ornate", "simple", "double", "unknown"} {
		data, err := GenerateDividerPNG(600, style)
		if err != nil {
			t.Fatalf("divider %s: %v", style, err)
		}
		w, h, at := decodePNG(t, data)
		if w != 1200 {
			t.Fatalf("divider width = %d, want 1200", w)
		}
		if h < 20 {
			t.Fatalf("divider height too small: %d", h)
		}
		// Transparent corner, visible center ornament/gold pixels.
		if at(0, 0)[3] != 0 {
			t.Fatalf("divider corner should be transparent, got %v", at(0, 0))
		}
		visible := 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if at(x, y)[3] > 0 {
					visible++
				}
			}
		}
		if visible < 100 {
			t.Fatalf("divider %s has too few visible pixels: %d", style, visible)
		}
	}
}

func TestGenerateFlowchartPNG(t *testing.T) {
	nodes := []FlowchartNode{
		{ID: "act-1", Label: "The Beginning", Type: "act"},
		{ID: "act-2", Label: "The Twist", Type: "act", Dependencies: []string{"act-1"}},
		{ID: "dec-1", Label: "Which faction do the heroes trust?", Type: "decision", Dependencies: []string{"act-2"}},
	}
	data, err := GenerateFlowchartPNG(nodes)
	if err != nil {
		t.Fatal(err)
	}
	w, h, at := decodePNG(t, data)
	if w < 600 || h < 300 {
		t.Fatalf("flowchart bounds too small: %dx%d", w, h)
	}
	colors := map[[4]uint8]bool{}
	for y := 0; y < h; y += 15 {
		for x := 0; x < w; x += 15 {
			colors[at(x, y)] = true
		}
	}
	if len(colors) < 5 {
		t.Fatalf("flowchart too flat: %d colors", len(colors))
	}
	if _, err := GenerateFlowchartPNG(nil); err == nil {
		t.Fatal("expected error for empty nodes")
	}
}
