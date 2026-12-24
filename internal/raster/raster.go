// Package raster renders programmatic map/divider/flowchart assets as richly
// detailed PNG images using pure Go drawing primitives (no browser/external
// rasterizer required).
package raster

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"

	"github.com/pauvalls/grimorio/internal/svg"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const mapScale = 2

type rgb = color.RGBA

func c(r, g, b, a uint8) rgb { return rgb{R: r, G: g, B: b, A: a} }

func rgba(r, g, b uint8, a float64) rgb {
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	return rgb{R: r, G: g, B: b, A: uint8(a * 255)}
}

func mix(a, b rgb, t float64) rgb {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return rgb{
		R: uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: uint8(float64(a.A)*(1-t) + float64(b.A)*t),
	}
}

func withAlpha(c rgb, a float64) rgb {
	c.A = uint8(math.Max(0, math.Min(255, float64(c.A)*a)))
	return c
}

// --- font/text ---

var (
	fontOnce    sync.Once
	regularFont *sfnt.Font
	boldFont    *sfnt.Font
	fontMu      sync.Mutex
	faceCache   = map[string]font.Face{}
)

func loadFonts() {
	fontOnce.Do(func() {
		regularFont, _ = opentype.Parse(goregular.TTF)
		boldFont, _ = opentype.Parse(gobold.TTF)
	})
}

func getFace(size float64, bold bool) font.Face {
	loadFonts()
	key := string(rune(int(size*10))) + map[bool]string{true: "b", false: "r"}[bold]
	fontMu.Lock()
	defer fontMu.Unlock()
	if f, ok := faceCache[key]; ok {
		return f
	}
	fnt := regularFont
	if bold {
		fnt = boldFont
	}
	if fnt == nil {
		return nil
	}
	face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
		Size: size, DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	faceCache[key] = face
	return face
}

func drawText(img *image.RGBA, text string, x, y float64, size float64, bold bool, col rgb, anchor string, shadow bool) {
	if text == "" {
		return
	}
	face := getFace(size, bold)
	if face == nil {
		return
	}
	w := font.MeasureString(face, text).Ceil()
	dx := int(x)
	switch anchor {
	case "center":
		dx -= w / 2
	case "right":
		dx -= w
	}
	dy := int(y + size*0.35)
	if shadow {
		sh := rgb{R: 0, G: 0, B: 0, A: 150}
		d := font.Drawer{Dst: img, Src: image.NewUniform(sh), Face: face, Dot: fixedPoint(dx+1, dy+1)}
		d.DrawString(text)
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face, Dot: fixedPoint(dx, dy)}
	d.DrawString(text)
}

func fixedPoint(x, y int) fixed.Point26_6 {
	return fixed.P(x, y)
}

// --- drawing primitives ---

func clampRect(img *image.RGBA, x, y, w, h int) image.Rectangle {
	b := img.Bounds()
	r := image.Rect(x, y, x+w, y+h).Intersect(b)
	return r
}

func fillRect(img *image.RGBA, x, y, w, h float64, col rgb) {
	if w <= 0 || h <= 0 {
		return
	}
	r := clampRect(img, int(math.Round(x)), int(math.Round(y)), int(math.Round(w)), int(math.Round(h)))
	if r.Empty() {
		return
	}
	if col.A == 255 {
		draw.Draw(img, r, image.NewUniform(col), image.Point{}, draw.Src)
		return
	}
	for py := r.Min.Y; py < r.Max.Y; py++ {
		for px := r.Min.X; px < r.Max.X; px++ {
			blendPixel(img, px, py, col)
		}
	}
}

func blendPixel(img *image.RGBA, x, y int, c rgb) {
	if !image.Pt(x, y).In(img.Bounds()) || c.A == 0 {
		return
	}
	i := img.PixOffset(x, y)
	if c.A == 255 {
		img.Pix[i] = c.R
		img.Pix[i+1] = c.G
		img.Pix[i+2] = c.B
		img.Pix[i+3] = 255
		return
	}
	sa := float64(c.A) / 255
	da := float64(img.Pix[i+3]) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	blend := func(s, d uint8) uint8 {
		return uint8(math.Round((float64(s)*sa + float64(d)*da*(1-sa)) / outA))
	}
	img.Pix[i] = blend(c.R, img.Pix[i])
	img.Pix[i+1] = blend(c.G, img.Pix[i+1])
	img.Pix[i+2] = blend(c.B, img.Pix[i+2])
	img.Pix[i+3] = uint8(math.Round(outA * 255))
}

func fillCircle(img *image.RGBA, cx, cy, radius float64, col rgb) {
	if radius <= 0 {
		return
	}
	minX := int(math.Floor(cx - radius))
	maxX := int(math.Ceil(cx + radius))
	minY := int(math.Floor(cy - radius))
	maxY := int(math.Ceil(cy + radius))
	r2 := radius * radius
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			if dx*dx+dy*dy <= r2 {
				blendPixel(img, x, y, col)
			}
		}
	}
}

func strokeCircle(img *image.RGBA, cx, cy, radius, width float64, col rgb) {
	if radius <= 0 || width <= 0 {
		return
	}
	steps := int(math.Max(24, radius*math.Pi))
	for i := 0; i < steps; i++ {
		ang := 2 * math.Pi * float64(i) / float64(steps)
		x := cx + math.Cos(ang)*radius
		y := cy + math.Sin(ang)*radius
		fillCircle(img, x, y, width/2, col)
	}
}

func fillRoundedRect(img *image.RGBA, x, y, w, h, radius float64, col rgb) {
	if radius <= 0 {
		fillRect(img, x, y, w, h, col)
		return
	}
	if radius > w/2 {
		radius = w / 2
	}
	if radius > h/2 {
		radius = h / 2
	}
	fillRect(img, x+radius, y, w-2*radius, h, col)
	fillRect(img, x, y+radius, w, h-2*radius, col)
	fillCircle(img, x+radius, y+radius, radius, col)
	fillCircle(img, x+w-radius, y+radius, radius, col)
	fillCircle(img, x+radius, y+h-radius, radius, col)
	fillCircle(img, x+w-radius, y+h-radius, radius, col)
}

func strokeRoundedRect(img *image.RGBA, x, y, w, h, radius, width float64, col rgb) {
	drawThickLine(img, x+radius, y, x+w-radius, y, width, col)
	drawThickLine(img, x+radius, y+h, x+w-radius, y+h, width, col)
	drawThickLine(img, x, y+radius, x, y+h-radius, width, col)
	drawThickLine(img, x+w, y+radius, x+w, y+h-radius, width, col)
	strokeCircle(img, x+radius, y+radius, radius, width, col)
	strokeCircle(img, x+w-radius, y+radius, radius, width, col)
	strokeCircle(img, x+radius, y+h-radius, radius, width, col)
	strokeCircle(img, x+w-radius, y+h-radius, radius, width, col)
}

func drawThickLine(img *image.RGBA, x1, y1, x2, y2, width float64, col rgb) {
	dx := x2 - x1
	dy := y2 - y1
	length := math.Hypot(dx, dy)
	if length < 0.001 {
		fillCircle(img, x1, y1, width/2, col)
		return
	}
	steps := int(math.Ceil(length * 1.5))
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		fillCircle(img, x1+dx*t, y1+dy*t, width/2, col)
	}
}

type pt struct{ X, Y float64 }

func fillPolygon(img *image.RGBA, points []pt, col rgb) {
	if len(points) < 3 {
		return
	}
	minY, maxY := points[0].Y, points[0].Y
	for _, p := range points {
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	for y := int(math.Floor(minY)); y <= int(math.Ceil(maxY)); y++ {
		sy := float64(y) + 0.5
		xs := []float64{}
		for i := 0; i < len(points); i++ {
			a := points[i]
			b := points[(i+1)%len(points)]
			if (a.Y <= sy && b.Y > sy) || (b.Y <= sy && a.Y > sy) {
				t := (sy - a.Y) / (b.Y - a.Y)
				xs = append(xs, a.X+t*(b.X-a.X))
			}
		}
		sort.Float64s(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			for x := int(math.Ceil(xs[i] - 0.5)); x <= int(math.Floor(xs[i+1]-0.5)); x++ {
				blendPixel(img, x, y, col)
			}
		}
	}
}

func drawDiamond(img *image.RGBA, cx, cy, r float64, col rgb) {
	fillPolygon(img, []pt{{cx, cy - r}, {cx + r, cy}, {cx, cy + r}, {cx - r, cy}}, col)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// finishPainterly applies a deterministic grain and soft vignette so the
// generated map reads as a painted illustration instead of flat vector art.
func finishPainterly(img *image.RGBA, rng *rand.Rand) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return
	}
	cx, cy := float64(w)/2, float64(h)/2
	seed := uint64(rng.Int63())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := img.PixOffset(x, y)
			dx := (float64(x) - cx) / cx
			dy := (float64(y) - cy) / cy
			dist2 := dx*dx + dy*dy
			vig := 1.0
			if dist2 > 0.18 {
				vig = 1.0 - 0.2*math.Min(1, dist2)
			}
			// Warm/cool low-frequency paint variation. Grain uses coarse
			// blocks so the PNG stays compact instead of becoming per-pixel
			// entropy that bloats the PDF.
			tint := math.Sin(float64(x)*0.0065+float64(y)*0.009)*1.8 + math.Sin(float64(x)*0.021-float64(y)*0.017)*0.8
			gx, gy := x/3, y/3
			hv := uint64(gx)*374761393 + uint64(gy)*668265263 + seed
			hv = (hv ^ (hv >> 13)) * 1274126177
			grain := float64(int(hv>>16&7) - 3)
			for ch := 0; ch < 3; ch++ {
				v := float64(img.Pix[i+ch]) * vig
				switch ch {
				case 0:
					v += tint + grain
				case 1:
					v += tint*0.45 + grain
				default:
					v += grain - tint*0.35
				}
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				// Keep the palette compact for PNG/PDF size.
				v = math.Round(v/8) * 8
				if v > 255 {
					v = 255
				}
				img.Pix[i+ch] = uint8(v)
			}
		}
	}
}

// --- style palettes and detail ---

type mapPalette struct {
	BG, BG2, Grid   rgb
	Wall, WallLight rgb
	Floor, FloorAlt rgb
	Accent, Gold    rgb
	Ink, Cream      rgb
	Path, PathEdge  rgb
	RoofA, RoofB    rgb
	Foliage, Trunk  rgb
	Water           rgb
	Shadow          rgb
}

func paletteFor(style svg.MapStyle) mapPalette {
	switch style {
	case svg.MapStyleLandscape:
		return mapPalette{
			BG: c(0x2b, 0x3d, 0x28, 255), BG2: c(0x35, 0x48, 0x2f, 255), Grid: rgba(200, 220, 160, 0.16),
			Wall: c(0x2e, 0x3d, 0x25, 255), WallLight: c(0x6b, 0x8a, 0x4f, 255),
			Floor: c(0x4b, 0x62, 0x42, 255), FloorAlt: c(0x57, 0x70, 0x4b, 255),
			Accent: c(0x8f, 0xd0, 0x6a, 255), Gold: c(0xd7, 0xbe, 0x78, 255),
			Ink: c(0x1b, 0x21, 0x16, 255), Cream: c(0xf4, 0xf0, 0xdf, 255),
			Path: c(0x9c, 0x7a, 0x4f, 255), PathEdge: c(0x5f, 0x49, 0x2f, 255),
			RoofA: c(0x6b, 0x55, 0x3b, 255), RoofB: c(0x8a, 0x6f, 0x4e, 255),
			Foliage: c(0x2f, 0x5a, 0x2d, 255), Trunk: c(0x4a, 0x33, 0x21, 255),
			Water: c(0x2b, 0x6f, 0x7d, 255), Shadow: c(0, 0, 0, 150),
		}
	case svg.MapStyleCity:
		return mapPalette{
			BG: c(0x2a, 0x25, 0x21, 255), BG2: c(0x3a, 0x33, 0x2c, 255), Grid: rgba(240, 220, 180, 0.18),
			Wall: c(0x3a, 0x31, 0x28, 255), WallLight: c(0xb8, 0x9b, 0x6d, 255),
			Floor: c(0xd4, 0xc5, 0xa9, 255), FloorAlt: c(0xc7, 0xb4, 0x94, 255),
			Accent: c(0xe0, 0xa6, 0x4f, 255), Gold: c(0xe4, 0xc1, 0x72, 255),
			Ink: c(0x2c, 0x1e, 0x14, 255), Cream: c(0xfa, 0xf5, 0xe8, 255),
			Path: c(0xb8, 0xa6, 0x8c, 255), PathEdge: c(0x6d, 0x5d, 0x4c, 255),
			RoofA: c(0x88, 0x4a, 0x3a, 255), RoofB: c(0x4f, 0x5e, 0x6d, 255),
			Foliage: c(0x4d, 0x6b, 0x3d, 255), Trunk: c(0x54, 0x3a, 0x26, 255),
			Water: c(0x4c, 0x7f, 0x93, 255), Shadow: c(0, 0, 0, 140),
		}
	default:
		return mapPalette{
			BG: c(0x1a, 0x15, 0x12, 255), BG2: c(0x2c, 0x22, 0x1a, 255), Grid: rgba(214, 187, 124, 0.18),
			Wall: c(0x1b, 0x14, 0x10, 255), WallLight: c(0xc9, 0xad, 0x6a, 255),
			Floor: c(0x3d, 0x2e, 0x1f, 255), FloorAlt: c(0x4a, 0x3a, 0x2a, 255),
			Accent: c(0xe2, 0x9e, 0x55, 255), Gold: c(0xd9, 0xbc, 0x76, 255),
			Ink: c(0x14, 0x10, 0x0c, 255), Cream: c(0xf5, 0xf0, 0xe6, 255),
			Path: c(0x5a, 0x3d, 0x2b, 255), PathEdge: c(0x2a, 0x1d, 0x14, 255),
			RoofA: c(0x5d, 0x43, 0x2f, 255), RoofB: c(0x4a, 0x3a, 0x2a, 255),
			Foliage: c(0x3c, 0x5a, 0x36, 255), Trunk: c(0x3b, 0x28, 0x1a, 255),
			Water: c(0x2f, 0x5d, 0x73, 255), Shadow: c(0, 0, 0, 160),
		}
	}
}

// GenerateBattleMapPNG renders a detailed procedural battle map as PNG bytes.
func GenerateBattleMapPNG(cfg svg.BattleMapConfig) ([]byte, error) {
	def := svg.DefaultBattleMapConfig()
	if cfg.Width <= 0 {
		cfg.Width = def.Width
	}
	if cfg.Height <= 0 {
		cfg.Height = def.Height
	}
	if cfg.GridSize <= 0 {
		cfg.GridSize = def.GridSize
	}
	if cfg.NumRooms <= 0 {
		cfg.NumRooms = def.NumRooms
	}
	if cfg.MinRoomSize <= 0 {
		cfg.MinRoomSize = def.MinRoomSize
	}
	if cfg.MaxRoomSize < cfg.MinRoomSize {
		cfg.MaxRoomSize = def.MaxRoomSize
	}
	if cfg.Style == "" {
		cfg.Style = def.Style
	}

	scale := mapScale
	W, H := cfg.Width*scale, cfg.Height*scale
	gs := cfg.GridSize * scale
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	pal := paletteFor(cfg.Style)
	seed := cfg.Seed
	if seed == 0 {
		seed = rand.Int63()
	}
	rng := rand.New(rand.NewSource(seed))
	rooms, corridors := svg.GenerateLayout(cfg)

	drawBackground(img, W, H, pal, rng)
	drawGroundTexture(img, W, H, cfg.Style, pal, rng)

	// City buildings are separated by streets and walls, not linked by
	// interior corridor tubes. Dungeon/landscape layouts keep only the MST
	// connections so extra loop corridors cannot overlap into pipe-like bundles.
	if cfg.Style != svg.MapStyleCity {
		if len(rooms) > 1 && len(corridors) > len(rooms)-1 {
			corridors = corridors[:len(rooms)-1]
		}
		for _, corr := range corridors {
			drawCorridor(img, corr, cfg, gs, pal, rng)
		}
	}
	for _, room := range rooms {
		drawRoom(img, room, cfg, gs, pal, rng, scale)
	}
	// VTT-ready maps omit titles, labels, legends, compass and decorative
	// frames; only the optional square grid overlays the terrain.
	drawGrid(img, W, H, gs, pal)
	finishPainterly(img, rng)
	return encodePNG(img)
}

func drawBackground(img *image.RGBA, W, H int, pal mapPalette, rng *rand.Rand) {
	// Vertical gradient
	for y := 0; y < H; y++ {
		t := float64(y) / float64(H)
		c := mix(pal.BG, pal.BG2, t)
		fillRect(img, 0, float64(y), float64(W), 1, c)
	}
	// Broad mottling gives the ground a painted, non-vector surface.
	for i := 0; i < 90; i++ {
		x := float64(rng.Intn(W))
		y := float64(rng.Intn(H))
		radius := float64(rng.Intn(90) + 35)
		col := pal.BG2
		if rng.Intn(2) == 0 {
			col = pal.BG
		}
		fillCircle(img, x, y, radius, withAlpha(col, 0.08+float64(rng.Intn(5))*0.01))
	}
	// Subtle procedural texture speckles
	for i := 0; i < (W*H)/420; i++ {
		x := float64(rng.Intn(W))
		y := float64(rng.Intn(H))
		col := pal.BG2
		if rng.Intn(2) == 0 {
			col = pal.BG
		}
		fillCircle(img, x, y, float64(rng.Intn(3)+1), withAlpha(col, 0.3))
	}
}

// drawGroundTexture adds style-specific terrain marks outside rooms so the
// canvas reads as an environment rather than an empty vector backdrop.
func drawGroundTexture(img *image.RGBA, W, H int, style svg.MapStyle, pal mapPalette, rng *rand.Rand) {
	switch style {
	case svg.MapStyleCity:
		// Broad paved avenues that separate the building blocks.
		for y := 150; y < H-80; y += 170 {
			fillRect(img, 0, float64(y), float64(W), 44, withAlpha(pal.Path, 0.09))
			fillRect(img, 0, float64(y)-2, float64(W), 2, withAlpha(pal.PathEdge, 0.25))
			fillRect(img, 0, float64(y)+44, float64(W), 2, withAlpha(pal.PathEdge, 0.25))
		}
		for x := 190; x < W-120; x += 210 {
			fillRect(img, float64(x), 0, 38, float64(H), withAlpha(pal.Path, 0.07))
			fillRect(img, float64(x)-2, 0, 2, float64(H), withAlpha(pal.PathEdge, 0.2))
			fillRect(img, float64(x)+38, 0, 2, float64(H), withAlpha(pal.PathEdge, 0.2))
		}
		// Cobbled streets and scattered paving/weather marks.
		step := 46
		for y := 0; y < H; y += step {
			for x := 0; x < W; x += step {
				ox := x + rng.Intn(18) - 9
				oy := y + rng.Intn(18) - 9
				fillRoundedRect(img, float64(ox), float64(oy), 26, 18, 5, withAlpha(pal.BG2, 0.16))
				if rng.Intn(3) == 0 {
					fillCircle(img, float64(ox+rng.Intn(24)), float64(oy+rng.Intn(16)), 2, withAlpha(pal.PathEdge, 0.25))
				}
			}
		}
		// Broad wet/dry patches like cobblestone reflections.
		for i := 0; i < 34; i++ {
			x := float64(rng.Intn(W))
			y := float64(rng.Intn(H))
			fillCircle(img, x, y, float64(rng.Intn(58)+20), withAlpha(pal.Water, 0.07))
		}
	case svg.MapStyleLandscape:
		for i := 0; i < 420; i++ {
			x := float64(rng.Intn(W))
			y := float64(rng.Intn(H))
			lenY := float64(rng.Intn(7) + 3)
			col := pal.Foliage
			if rng.Intn(3) == 0 {
				col = pal.FloorAlt
			}
			drawThickLine(img, x, y, x+float64(rng.Intn(5)-2), y-lenY, 1.2, withAlpha(col, 0.3))
		}
		for i := 0; i < 42; i++ {
			x := float64(rng.Intn(W))
			y := float64(rng.Intn(H))
			fillCircle(img, x, y, float64(rng.Intn(20)+8), withAlpha(pal.Path, 0.08))
		}
	default:
		// Rough-hewn cavern stone: cracks, damp stains and moss.
		for i := 0; i < 120; i++ {
			sx := float64(rng.Intn(W))
			sy := float64(rng.Intn(H))
			ex := sx + float64(rng.Intn(80)-40)
			ey := sy + float64(rng.Intn(52)-26)
			drawThickLine(img, sx, sy, ex, ey, 1, withAlpha(pal.WallLight, 0.07))
		}
		for i := 0; i < 40; i++ {
			x := float64(rng.Intn(W))
			y := float64(rng.Intn(H))
			fillCircle(img, x, y, float64(rng.Intn(52)+18), withAlpha(pal.Path, 0.08))
		}
	}
}

func drawGrid(img *image.RGBA, W, H, gs int, pal mapPalette) {
	for x := 0; x <= W; x += gs {
		alpha := 0.13
		if (x/gs)%5 == 0 {
			alpha = 0.27
		}
		fillRect(img, float64(x), 0, 1, float64(H), withAlpha(pal.Grid, alpha))
	}
	for y := 0; y <= H; y += gs {
		alpha := 0.13
		if (y/gs)%5 == 0 {
			alpha = 0.27
		}
		fillRect(img, 0, float64(y), float64(W), 1, withAlpha(pal.Grid, alpha))
	}
}

func drawMapBorder(img *image.RGBA, W, H int, pal mapPalette) {
	inset := 8.0
	strokeRoundedRect(img, inset, inset, float64(W)-inset*2, float64(H)-inset*2, 10, 3, pal.Gold)
	strokeRoundedRect(img, inset+8, inset+8, float64(W)-inset*2-16, float64(H)-inset*2-16, 6, 1, withAlpha(pal.Gold, 0.55))
	for _, corner := range []pt{{inset + 20, inset + 20}, {float64(W) - inset - 20, inset + 20}, {inset + 20, float64(H) - inset - 20}, {float64(W) - inset - 20, float64(H) - inset - 20}} {
		drawDiamond(img, corner.X, corner.Y, 10, pal.Gold)
		drawDiamond(img, corner.X, corner.Y, 5, pal.Wall)
		fillCircle(img, corner.X, corner.Y, 2, pal.Gold)
	}
}

func roomRect(room svg.Room, gs int) (x, y, w, h float64) {
	return float64(room.X * gs), float64(room.Y * gs), float64(room.W * gs), float64(room.H * gs)
}

// organicBlobPoints builds a closed, irregular polygon around a center. Used
// instead of rounded rectangles so caverns, clearings and buildings read as
// natural shapes rather than modular diagram tiles.
func organicBlobPoints(cx, cy, rx, ry, seed, wobble float64) []pt {
	const n = 36
	points := make([]pt, 0, n)
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / n
		r := 1 + wobble*(0.55*math.Sin(3*a+seed)+0.3*math.Sin(5*a+seed*1.7)+0.15*math.Sin(7*a+seed*0.31))
		if r < 0.72 {
			r = 0.72
		}
		points = append(points, pt{
			X: cx + math.Cos(a)*rx*r,
			Y: cy + math.Sin(a)*ry*r,
		})
	}
	return points
}

func pointInPolygon(x, y float64, poly []pt) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func randomPointInPoly(poly []pt, x, y, w, h float64, rng *rand.Rand) (float64, float64, bool) {
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	for i := 0; i < 24; i++ {
		px := x + rng.Float64()*w
		py := y + rng.Float64()*h
		if pointInPolygon(px, py, poly) {
			return px, py, true
		}
	}
	return 0, 0, false
}

func strokePolygon(img *image.RGBA, poly []pt, width float64, col rgb) {
	if len(poly) < 2 {
		return
	}
	for i := 0; i < len(poly); i++ {
		a := poly[i]
		b := poly[(i+1)%len(poly)]
		drawThickLine(img, a.X, a.Y, b.X, b.Y, width, col)
	}
}

func offsetPoly(poly []pt, dx, dy float64) []pt {
	out := make([]pt, len(poly))
	for i, p := range poly {
		out[i] = pt{X: p.X + dx, Y: p.Y + dy}
	}
	return out
}

func corridorWaypoints(corr svg.Corridor, style svg.MapStyle, gs int) []pt {
	x1, y1 := float64(corr.X1*gs), float64(corr.Y1*gs)
	x2, y2 := float64(corr.X2*gs), float64(corr.Y2*gs)
	if style == svg.MapStyleLandscape {
		dx, dy := x2-x1, y2-y1
		length := math.Hypot(dx, dy)
		if length < 1 {
			return []pt{{x1, y1}, {x2, y2}}
		}
		// Gentle bend for a natural trail instead of a ruler-straight tube.
		off := math.Min(18, length*0.08)
		px, py := -dy/length*off, dx/length*off
		return []pt{
			{x1, y1},
			{x1 + dx*0.35 + px, y1 + dy*0.35 + py},
			{x1 + dx*0.7 - px*0.6, y1 + dy*0.7 - py*0.6},
			{x2, y2},
		}
	}
	// Orthogonal hallway: clear right-angle turns, no diagonal pipe crossings.
	if math.Abs(x2-x1) >= math.Abs(y2-y1) {
		return []pt{{x1, y1}, {x2, y1}, {x2, y2}}
	}
	return []pt{{x1, y1}, {x1, y2}, {x2, y2}}
}

func drawPolylineThick(img *image.RGBA, pts []pt, width float64, col rgb) {
	for i := 0; i+1 < len(pts); i++ {
		drawThickLine(img, pts[i].X, pts[i].Y, pts[i+1].X, pts[i+1].Y, width, col)
	}
}

func drawCorridor(img *image.RGBA, corr svg.Corridor, cfg svg.BattleMapConfig, gs int, pal mapPalette, rng *rand.Rand) {
	pts := corridorWaypoints(corr, cfg.Style, gs)
	cw := float64(gs) / 2
	if cw < 18 {
		cw = 18
	}
	switch cfg.Style {
	case svg.MapStyleLandscape:
		drawPolylineThick(img, offsetPoints(pts, 3, 4), cw+10, withAlpha(pal.Shadow, 0.45))
		drawPolylineThick(img, pts, cw+10, pal.PathEdge)
		drawPolylineThick(img, pts, cw, pal.Path)
		drawPolylineThick(img, pts, cw-10, withAlpha(pal.FloorAlt, 0.5))
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			length := math.Hypot(b.X-a.X, b.Y-a.Y)
			steps := int(length / 24)
			for s := 1; s < steps; s++ {
				t := float64(s) / float64(steps)
				cx := a.X + (b.X-a.X)*t + float64(rng.Intn(10)-5)
				cy := a.Y + (b.Y-a.Y)*t + float64(rng.Intn(10)-5)
				fillRoundedRect(img, cx-7, cy-4, 14, 8, 4, withAlpha(pal.FloorAlt, 0.75))
				if rng.Intn(3) == 0 {
					fillCircle(img, cx+float64(rng.Intn(20)-10), cy+float64(rng.Intn(20)-10), float64(rng.Intn(4)+2), withAlpha(pal.Foliage, 0.8))
				}
			}
		}
	default:
		// Dungeon hallway: dark wall thickness + flagstone floor, with seams.
		drawPolylineThick(img, offsetPoints(pts, 2, 3), cw+14, withAlpha(pal.Shadow, 0.4))
		drawPolylineThick(img, pts, cw+14, pal.Wall)
		drawPolylineThick(img, pts, cw, pal.Floor)
		drawPolylineThick(img, pts, cw-8, mix(pal.Floor, pal.FloorAlt, 0.45))
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			dx, dy := b.X-a.X, b.Y-a.Y
			length := math.Hypot(dx, dy)
			if length < 8 {
				continue
			}
			nx, ny := -dy/length, dx/length
			steps := int(length / 26)
			for s := 1; s < steps; s++ {
				t := float64(s) / float64(steps)
				cx, cy := a.X+dx*t, a.Y+dy*t
				fillRect(img, cx-nx*cw*0.45, cy-ny*cw*0.45, 1.2, cw*0.9, withAlpha(pal.Wall, 0.3))
				if rng.Intn(4) == 0 {
					fillCircle(img, cx+nx*float64(rng.Intn(10)-5), cy+ny*float64(rng.Intn(10)-5), 1.5, withAlpha(pal.WallLight, 0.3))
				}
			}
		}
	}
}

func offsetPoints(pts []pt, dx, dy float64) []pt {
	out := make([]pt, len(pts))
	for i, p := range pts {
		out[i] = pt{X: p.X + dx, Y: p.Y + dy}
	}
	return out
}

func drawGlowLamp(img *image.RGBA, x, y float64, pal mapPalette) {
	fillCircle(img, x, y, 34, withAlpha(pal.Accent, 0.05))
	fillCircle(img, x, y, 22, withAlpha(pal.Accent, 0.09))
	fillCircle(img, x, y, 12, withAlpha(pal.Accent, 0.18))
	fillCircle(img, x, y, 6, withAlpha(pal.Accent, 0.45))
	fillCircle(img, x, y, 3, pal.Gold)
}

func drawRoom(img *image.RGBA, room svg.Room, cfg svg.BattleMapConfig, gs int, pal mapPalette, rng *rand.Rand, scale int) {
	x, y, w, h := roomRect(room, gs)
	// Shadow layers
	for i := 10; i >= 1; i-- {
		fillRoundedRect(img, x+float64(i)*0.8, y+float64(i)*0.8, w, h, 8, withAlpha(pal.Shadow, 0.05))
	}
	switch cfg.Style {
	case svg.MapStyleLandscape:
		drawLandscapeRoom(img, x, y, w, h, pal, rng, scale, gs)
	case svg.MapStyleCity:
		drawCityRoom(img, x, y, w, h, pal, rng, scale, gs)
	default:
		drawDungeonRoom(img, x, y, w, h, pal, rng, scale, gs)
	}
}

func drawDungeonRoom(img *image.RGBA, x, y, w, h float64, pal mapPalette, rng *rand.Rand, scale, gs int) {
	cx, cy := x+w/2, y+h/2
	wall := float64(6 * scale)
	seed := rng.Float64() * 40
	wallPoly := organicBlobPoints(cx, cy, w/2+wall*1.7, h/2+wall*1.7, seed, 0.10)
	floorPoly := organicBlobPoints(cx, cy, w/2, h/2, seed+3.1, 0.13)
	fillPolygon(img, offsetPoly(wallPoly, 4, 5), withAlpha(pal.Shadow, 0.6))
	fillPolygon(img, wallPoly, pal.Wall)
	strokePolygon(img, wallPoly, 2.6, mix(pal.WallLight, pal.Wall, 0.55))
	fillPolygon(img, floorPoly, pal.Floor)
	strokePolygon(img, floorPoly, 8, withAlpha(pal.Shadow, 0.2))
	// Irregular flagstone patches scattered inside the cave chamber.
	for i := 0; i < 9+int(w*h/22000); i++ {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		size := float64(rng.Intn(24) + 14)
		shade := mix(pal.Floor, pal.FloorAlt, 0.25+rng.Float64()*0.55)
		fillRoundedRect(img, px-size/2, py-size*0.35, size, size*0.65, 2.5, shade)
		strokeRoundedRect(img, px-size/2, py-size*0.35, size, size*0.65, 2.5, 1.1, withAlpha(pal.Wall, 0.32))
	}
	// Cracks, damp patches and moss stay inside the chamber outline.
	for i := 0; i < 10+int(w*h/16000); i++ {
		sx, sy, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		ex := sx + float64(rng.Intn(28)-14)
		ey := sy + float64(rng.Intn(28)-14)
		drawThickLine(img, sx, sy, ex, ey, 1.2, withAlpha(pal.Wall, 0.5))
		if rng.Intn(3) == 0 {
			mx, my, mok := randomPointInPoly(floorPoly, x, y, w, h, rng)
			if mok {
				fillCircle(img, mx, my, float64(rng.Intn(15)+8), withAlpha(c(0x3f, 0x66, 0x35, 255), 0.15))
			}
		}
	}
	// Central rug / dais as a natural focal area.
	if w > 140 && h > 110 && rng.Intn(2) == 0 {
		rx, ry, ok := randomPointInPoly(floorPoly, x+w*0.15, y+h*0.15, w*0.7, h*0.7, rng)
		if ok {
			rw, rh := math.Min(w*0.34, 130), math.Min(h*0.24, 82)
			fillRoundedRect(img, rx-rw/2+2, ry-rh/2+3, rw, rh, 4, withAlpha(pal.Shadow, 0.45))
			fillRoundedRect(img, rx-rw/2, ry-rh/2, rw, rh, 4, withAlpha(c(0x6d, 0x24, 0x22, 255), 0.72))
			strokeRoundedRect(img, rx-rw/2, ry-rh/2, rw, rh, 4, 2.2, withAlpha(pal.Gold, 0.45))
		}
	}
	props := 2 + rng.Intn(3)
	for i := 0; i < props; i++ {
		px, py, ok := randomPointInPoly(floorPoly, x+18, y+18, math.Max(1, w-36), math.Max(1, h-36), rng)
		if !ok {
			continue
		}
		switch rng.Intn(6) {
		case 0: // crate
			fillRoundedRect(img, px-7, py-7, 18, 18, 2, withAlpha(pal.Shadow, 0.4))
			fillRoundedRect(img, px-9, py-9, 18, 18, 2, c(0x6b, 0x4a, 0x2e, 255))
			strokeRoundedRect(img, px-9, py-9, 18, 18, 2, 1.4, pal.Wall)
			drawThickLine(img, px-7, py-7, px+7, py+7, 1, withAlpha(pal.Gold, 0.45))
		case 1: // barrel
			fillCircle(img, px+2, py+3, 10, withAlpha(pal.Shadow, 0.4))
			fillCircle(img, px, py, 9, c(0x5a, 0x3d, 0x28, 255))
			strokeCircle(img, px, py, 9, 1.4, withAlpha(pal.Gold, 0.65))
			drawThickLine(img, px-8, py, px+8, py, 1.4, withAlpha(pal.Wall, 0.8))
		case 2: // chest
			fillRoundedRect(img, px-11, py-6, 22, 14, 3, c(0x7a, 0x53, 0x2c, 255))
			strokeRoundedRect(img, px-11, py-7, 22, 14, 3, 1.4, pal.Gold)
			fillCircle(img, px, py, 2, pal.Gold)
		case 3: // boulder / cover
			fillCircle(img, px+2, py+4, 15, withAlpha(pal.Shadow, 0.45))
			fillPolygon(img, []pt{{px - 14, py + 8}, {px - 9, py - 8}, {px + 4, py - 13}, {px + 15, py - 2}, {px + 10, py + 11}, {px - 4, py + 13}}, c(0x6f, 0x6a, 0x61, 255))
			fillPolygon(img, []pt{{px - 9, py - 8}, {px + 4, py - 13}, {px + 8, py - 3}, {px - 3, py + 1}}, c(0x95, 0x8f, 0x82, 255))
		case 4: // shallow pool / difficult terrain
			fillCircle(img, px, py, 17, withAlpha(pal.Water, 0.65))
			fillCircle(img, px-4, py-3, 8, withAlpha(c(0x5c, 0x9f, 0xad, 255), 0.35))
			strokeCircle(img, px, py, 17, 1.4, withAlpha(pal.Wall, 0.5))
		default: // torch / light source
			fillCircle(img, px, py, 5, pal.Wall)
			fillCircle(img, px, py, 3, pal.Accent)
			drawGlowLamp(img, px, py, pal)
		}
	}
}

func drawLandscapeRoom(img *image.RGBA, x, y, w, h float64, pal mapPalette, rng *rand.Rand, scale, gs int) {
	cx, cy := x+w/2, y+h/2
	wall := float64(5 * scale)
	seed := rng.Float64() * 50
	rimPoly := organicBlobPoints(cx, cy, w/2+wall*1.5, h/2+wall*1.5, seed, 0.16)
	floorPoly := organicBlobPoints(cx, cy, w/2, h/2, seed+2.7, 0.19)
	fillPolygon(img, offsetPoly(rimPoly, 4, 5), withAlpha(pal.Shadow, 0.5))
	fillPolygon(img, rimPoly, mix(pal.WallLight, pal.Wall, 0.45))
	strokePolygon(img, rimPoly, 3, withAlpha(pal.Foliage, 0.55))
	fillPolygon(img, floorPoly, pal.Floor)
	// Sunlit/shaded patches.
	for i := 0; i < 8; i++ {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		col := pal.FloorAlt
		if rng.Intn(2) == 0 {
			col = pal.Foliage
		}
		fillCircle(img, px, py, float64(rng.Intn(34)+16), withAlpha(col, 0.14))
	}
	// Grass texture inside the clearing.
	for i := 0; i < int(w*h/700); i++ {
		gx, gy, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		col := pal.FloorAlt
		if rng.Intn(2) == 0 {
			col = pal.Foliage
		}
		drawThickLine(img, gx, gy, gx+float64(rng.Intn(5)-2), gy-float64(rng.Intn(7)+2), 1.2, withAlpha(col, 0.55))
	}
	// Soft organic boundary foliage.
	for i := 0; i < len(rimPoly); i += 2 {
		p := rimPoly[i]
		fillCircle(img, p.X+float64(rng.Intn(12)-6), p.Y+float64(rng.Intn(12)-6), float64(rng.Intn(7)+4), withAlpha(pal.Foliage, 0.5))
	}
	// Dirt patches inside the clearing.
	for i := 0; i < 2+rng.Intn(3); i++ {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		fillCircle(img, px+2, py+3, float64(rng.Intn(14)+10), withAlpha(pal.PathEdge, 0.18))
		fillCircle(img, px, py, float64(rng.Intn(11)+8), withAlpha(pal.Path, 0.34))
	}
	// Pond hazard.
	if rng.Intn(4) == 0 && w > 100 && h > 90 {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if ok {
			fillCircle(img, px, py, 26, withAlpha(pal.PathEdge, 0.7))
			fillCircle(img, px, py, 22, pal.Water)
			fillCircle(img, px-4, py-4, 11, withAlpha(c(0x5c, 0x9f, 0xad, 255), 0.45))
			strokeCircle(img, px-4, py-4, 9, 2, withAlpha(pal.Cream, 0.35))
		}
	}
	// Trees, bushes, rocks and cover.
	for i := 0; i < 2+rng.Intn(4); i++ {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		drawTree(img, px, py, float64(rng.Intn(10)+11), pal)
	}
	for i := 0; i < 3+rng.Intn(3); i++ {
		px, py, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		fillCircle(img, px+2, py+3, 8, withAlpha(pal.Shadow, 0.35))
		fillCircle(img, px, py, 7, withAlpha(pal.Foliage, 0.9))
		fillCircle(img, px-4, py-3, 4, withAlpha(c(0x5a, 0x8a, 0x4d, 255), 0.7))
	}
	for i := 0; i < 1+rng.Intn(3); i++ {
		rx, ry, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if !ok {
			continue
		}
		fillPolygon(img, []pt{{rx - 9, ry + 5}, {rx - 4, ry - 6}, {rx + 5, ry - 5}, {rx + 10, ry + 4}, {rx + 2, ry + 8}}, c(0x77, 0x75, 0x70, 255))
		fillPolygon(img, []pt{{rx - 4, ry - 6}, {rx + 5, ry - 5}, {rx + 1, ry + 1}}, c(0x9a, 0x96, 0x8c, 255))
	}
	for i := 0; i < 9; i++ {
		fx, fy, ok := randomPointInPoly(floorPoly, x, y, w, h, rng)
		if ok {
			fillCircle(img, fx, fy, 2, c(0xe7, 0xcf, 0x7a, 255))
		}
	}
}

func drawTree(img *image.RGBA, cx, cy, size float64, pal mapPalette) {
	// shadow
	fillCircle(img, cx+4, cy+size*0.35, size*0.8, withAlpha(pal.Shadow, 0.45))
	// trunk
	drawThickLine(img, cx, cy+size*0.5, cx, cy+size*0.1, size*0.18, pal.Trunk)
	// layered canopy
	fillCircle(img, cx, cy-size*0.25, size*0.72, pal.Foliage)
	fillCircle(img, cx-size*0.42, cy-size*0.05, size*0.48, pal.Foliage)
	fillCircle(img, cx+size*0.42, cy-size*0.05, size*0.48, pal.Foliage)
	fillCircle(img, cx-size*0.2, cy-size*0.48, size*0.36, c(0x4a, 0x7a, 0x42, 255))
	fillCircle(img, cx+size*0.22, cy-size*0.42, size*0.28, c(0x5a, 0x8a, 0x4d, 255))
	fillCircle(img, cx, cy-size*0.15, size*0.22, withAlpha(pal.Accent, 0.35))
}

func drawCityRoom(img *image.RGBA, x, y, w, h float64, pal mapPalette, rng *rand.Rand, scale, gs int) {
	wall := float64(5 * scale)
	roof := pal.RoofA
	if rng.Intn(2) == 0 {
		roof = pal.RoofB
	}
	roofLight := mix(roof, pal.Cream, 0.16)
	roofDark := mix(roof, c(0x1a, 0x10, 0x0c, 255), 0.32)
	// Irregular building footprint (not a modular rectangle).
	jit := math.Min(w, h) * 0.09
	j := func(v float64) float64 { return v + (rng.Float64()-0.5)*jit }
	pts := []pt{
		{j(x), j(y)},
		{x + w*0.48 + (rng.Float64()-0.5)*jit, j(y)},
		{j(x + w), j(y)},
		{j(x + w), y + h*0.52 + (rng.Float64()-0.5)*jit},
		{j(x + w), j(y + h)},
		{x + w*0.52 + (rng.Float64()-0.5)*jit, j(y + h)},
		{j(x), j(y + h)},
		{j(x), y + h*0.48 + (rng.Float64()-0.5)*jit},
	}
	// Ground shadow and wall/eaves rim.
	fillPolygon(img, offsetPoly(pts, wall*0.8+4, wall*0.8+6), withAlpha(pal.Shadow, 0.55))
	outer := pts
	fillPolygon(img, outer, pal.Wall)
	inner := []pt{}
	cx, cy := x+w/2, y+h/2
	for _, p := range pts {
		inner = append(inner, pt{X: p.X + (cx-p.X)*0.055, Y: p.Y + (cy-p.Y)*0.055})
	}
	fillPolygon(img, inner, roof)
	strokePolygon(img, pts, 2.2, withAlpha(roofDark, 0.85))
	// Ridge and roof-tile highlights.
	if w >= h {
		midY := y + h/2
		drawThickLine(img, x+3, midY, x+w-3, midY, 4, withAlpha(roofLight, 0.45))
		drawThickLine(img, x+3, midY+3, x+w-3, midY+3, 1.4, withAlpha(roofDark, 0.65))
	} else {
		midX := x + w/2
		drawThickLine(img, midX, y+3, midX, y+h-3, 4, withAlpha(roofLight, 0.45))
		drawThickLine(img, midX+3, y+3, midX+3, y+h-3, 1.4, withAlpha(roofDark, 0.65))
	}
	// Sparse roof tiles clipped to the footprint.
	rowStep := math.Max(8*float64(scale), 12)
	colStep := math.Max(10*float64(scale), 16)
	for ty := y + 5; ty < y+h-4; ty += rowStep {
		for tx := x + 5; tx < x+w-4; tx += colStep {
			if !pointInPolygon(tx, ty, inner) || rng.Intn(3) != 0 {
				continue
			}
			fillRect(img, tx, ty, colStep*0.42, 1.4, withAlpha(roofDark, 0.42))
			fillRect(img, tx, ty+2, colStep*0.32, 1, withAlpha(roofLight, 0.3))
		}
	}
	// Weathering, moss and roof structures.
	for i := 0; i < 3+rng.Intn(3); i++ {
		mx, my, ok := randomPointInPoly(inner, x, y, w, h, rng)
		if ok {
			fillCircle(img, mx, my, float64(rng.Intn(12)+6), withAlpha(c(0x4d, 0x6b, 0x3d, 255), 0.16))
		}
	}
	chimneys := 1 + rng.Intn(2)
	for i := 0; i < chimneys; i++ {
		chx, chy, ok := randomPointInPoly(inner, x+8, y+8, math.Max(1, w-34), math.Max(1, h-34), rng)
		if !ok {
			continue
		}
		fillRect(img, chx+2, chy+3, 16, 16, withAlpha(pal.Shadow, 0.45))
		fillRect(img, chx, chy, 16, 16, c(0x5c, 0x52, 0x48, 255))
		strokeRoundedRect(img, chx, chy, 16, 16, 2, 1.3, withAlpha(pal.Wall, 0.85))
		fillRect(img, chx+4, chy+4, 8, 8, c(0x2b, 0x23, 0x1d, 255))
	}
	// Outside details: a tree or market cart in the narrow street space.
	if w > 100 && h > 80 && rng.Intn(2) == 0 {
		drawTree(img, x+w-10, y+h-10, 12, pal)
	} else if w > 100 && h > 80 {
		cx, cy := x+w-16, y+h-14
		fillRoundedRect(img, cx-12, cy-6, 24, 12, 2, withAlpha(pal.Shadow, 0.4))
		fillRoundedRect(img, cx-11, cy-7, 22, 10, 2, c(0x6b, 0x4a, 0x2e, 255))
		fillCircle(img, cx-7, cy+5, 3, c(0x2f, 0x23, 0x1a, 255))
		fillCircle(img, cx+7, cy+5, 3, c(0x2f, 0x23, 0x1a, 255))
	}
}

// --- dividers ---

// GenerateDividerPNG renders a decorative horizontal divider as transparent PNG.
func GenerateDividerPNG(width int, style string) ([]byte, error) {
	if width <= 0 {
		width = 600
	}
	scale := mapScale
	W := width * scale
	heightLogical := 30
	switch style {
	case "simple":
		heightLogical = 14
	case "double":
		heightLogical = 22
	}
	H := heightLogical * scale
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	gold := c(0xd9, 0xbc, 0x76, 255)
	goldDim := c(0x9a, 0x7e, 0x45, 255)
	ink := c(0x5a, 0x3d, 0x2b, 255)
	cy := float64(H) / 2
	switch style {
	case "simple":
		drawThickLine(img, 16, cy, float64(W)-16, cy, 2.5, gold)
		drawDiamond(img, float64(W)/2, cy, 6, gold)
	case "double":
		drawThickLine(img, 16, cy-6, float64(W)-16, cy-6, 2, gold)
		drawThickLine(img, 16, cy+6, float64(W)-16, cy+6, 2, gold)
		drawDiamond(img, float64(W)/2, cy, 8, gold)
		drawDiamond(img, float64(W)/2, cy, 4, ink)
	default: // ornate
		drawThickLine(img, 30, cy, float64(W)-30, cy, 2.5, gold)
		drawThickLine(img, 70, cy-6, float64(W)-70, cy-6, 1.2, goldDim)
		drawThickLine(img, 70, cy+6, float64(W)-70, cy+6, 1.2, goldDim)
		cx := float64(W) / 2
		drawDiamond(img, cx, cy, 22, ink)
		drawDiamond(img, cx, cy, 18, gold)
		drawDiamond(img, cx, cy, 10, ink)
		drawDiamond(img, cx, cy, 5, gold)
		for _, off := range []float64{40, 82, 124} {
			if cx-off > 30 {
				drawDiamond(img, cx-off, cy, 6, gold)
				drawDiamond(img, cx+off, cy, 6, gold)
				strokeCircle(img, cx-off-14, cy, 4, 1.5, goldDim)
				strokeCircle(img, cx+off+14, cy, 4, 1.5, goldDim)
			}
		}
	}
	return encodePNG(img)
}

// --- flowcharts ---

// FlowchartNode is the renderer input for campaign flowcharts.
type FlowchartNode struct {
	ID           string
	Label        string
	Type         string
	Dependencies []string
}

// GenerateFlowchartPNG renders a detailed campaign flowchart as PNG bytes.
func GenerateFlowchartPNG(nodes []FlowchartNode) ([]byte, error) {
	if len(nodes) == 0 {
		return nil, errNoNodes
	}
	const scale = 2
	nodeW, nodeH := 190.0, 66.0
	hSpacing, vSpacing := 70.0, 100.0
	margin := 60.0
	cols := 3
	if len(nodes) < cols {
		cols = len(nodes)
	}
	rows := (len(nodes) + cols - 1) / cols
	titleH := 70.0
	W := int((margin*2 + float64(cols)*nodeW + float64(cols-1)*hSpacing) * scale)
	H := int((margin*2 + titleH + float64(rows)*nodeH + float64(rows-1)*vSpacing + 30) * scale)
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	pal := paletteFor(svg.MapStyleDungeon)
	drawBackground(img, W, H, pal, rand.New(rand.NewSource(42)))
	drawMapBorder(img, W, H, pal)
	drawText(img, "Campaign Flowchart", float64(W)/2, 46, 26, true, pal.Cream, "center", true)
	drawDiamond(img, 46, 46, 10, pal.Gold)
	drawDiamond(img, float64(W)-46, 46, 10, pal.Gold)

	x0, y0 := margin*scale, (margin+titleH)*scale
	nw, nh := nodeW*scale, nodeH*scale
	hs, vs := hSpacing*scale, vSpacing*scale
	positions := map[string]pt{}
	for i, n := range nodes {
		col := i % cols
		row := i / cols
		positions[n.ID] = pt{X: x0 + float64(col)*(nw+hs), Y: y0 + float64(row)*(nh+vs)}
	}
	// edges
	for _, n := range nodes {
		pos, ok := positions[n.ID]
		if !ok {
			continue
		}
		for _, dep := range n.Dependencies {
			dp, ok := positions[dep]
			if !ok {
				continue
			}
			drawFlowEdge(img, dp.X+nw/2, dp.Y+nh, pos.X+nw/2, pos.Y, pal)
		}
	}
	// nodes
	for _, n := range nodes {
		pos, ok := positions[n.ID]
		if !ok {
			continue
		}
		fill := c(0xf5, 0xf0, 0xe6, 255)
		stroke := pal.WallLight
		badge := c(0x8b, 0x73, 0x55, 255)
		switch n.Type {
		case "act":
			fill = c(0xc9, 0xad, 0x6a, 255)
			stroke = c(0x5a, 0x3d, 0x2b, 255)
			badge = c(0x5a, 0x3d, 0x2b, 255)
		case "decision":
			fill = c(0xe8, 0xd5, 0xb5, 255)
			stroke = c(0x8b, 0x69, 0x14, 255)
			badge = c(0x8b, 0x69, 0x14, 255)
		}
		// shadow
		fillRoundedRect(img, pos.X+4, pos.Y+5, nw, nh, 10, withAlpha(pal.Shadow, 0.5))
		fillRoundedRect(img, pos.X, pos.Y, nw, nh, 9, fill)
		strokeRoundedRect(img, pos.X, pos.Y, nw, nh, 9, 3, stroke)
		// type badge
		badgeW := 54.0
		fillRoundedRect(img, pos.X+8, pos.Y+8, badgeW, 19, 5, withAlpha(badge, 0.9))
		drawText(img, strings.ToUpper(n.Type), pos.X+8+badgeW/2, pos.Y+17, 9.5, true, pal.Cream, "center", false)
		// wrapped label (max 2 lines)
		label := wrapLabel(n.Label, 24)
		lines := strings.Split(label, "\n")
		if len(lines) > 2 {
			lines = lines[:2]
		}
		for i, line := range lines {
			drawText(img, line, pos.X+nw/2, pos.Y+38+float64(i)*17, 12.5, true, c(0x2c, 0x1e, 0x14, 255), "center", false)
		}
	}
	return encodePNG(img)
}

type noNodesError struct{}

func (noNodesError) Error() string { return "campaign has no acts to chart" }

var errNoNodes = noNodesError{}

func wrapLabel(label string, width int) string {
	words := strings.Fields(label)
	if len(words) == 0 {
		return label
	}
	var lines []string
	cur := ""
	for _, w := range words {
		if cur == "" {
			cur = w
		} else if len(cur)+1+len(w) <= width {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	out := strings.Join(lines[:minInt(3, len(lines))], "\n")
	if len(lines) > 3 || (len(out) > width*2) {
		out = out[:minInt(len(out), width*2)] + "..."
	}
	return out
}

func drawFlowEdge(img *image.RGBA, x1, y1, x2, y2 float64, pal mapPalette) {
	stroke := c(0x8b, 0x73, 0x55, 255)
	midY := (y1 + y2) / 2
	// orthogonal-ish path
	drawThickLine(img, x1, y1, x1, midY, 3, stroke)
	drawThickLine(img, x1, midY, x2, midY, 3, stroke)
	drawThickLine(img, x2, midY, x2, y2-10, 3, stroke)
	fillPolygon(img, []pt{{x2, y2}, {x2 - 7, y2 - 12}, {x2 + 7, y2 - 12}}, stroke)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func fmtInt(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
