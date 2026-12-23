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
			BG: c(0x1c, 0x2a, 0x1b, 255), BG2: c(0x24, 0x37, 0x24, 255), Grid: rgba(200, 220, 160, 0.16),
			Wall: c(0x23, 0x32, 0x1e, 255), WallLight: c(0x6b, 0x8a, 0x4f, 255),
			Floor: c(0x4a, 0x67, 0x3f, 255), FloorAlt: c(0x5b, 0x7a, 0x49, 255),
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
			RoofA: c(0x9c, 0x4f, 0x3d, 255), RoofB: c(0x5a, 0x6f, 0x80, 255),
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
	drawGrid(img, W, H, gs, pal)
	drawMapBorder(img, W, H, pal)

	for _, corr := range corridors {
		drawCorridor(img, corr, cfg, gs, pal, rng)
	}
	for _, room := range rooms {
		drawRoom(img, room, cfg, gs, pal, rng, scale)
	}
	for _, room := range rooms {
		drawRoomLabel(img, room, gs, pal, scale)
	}
	drawMapDecorations(img, W, H, cfg, gs, pal, len(rooms), seed)
	return encodePNG(img)
}

func drawBackground(img *image.RGBA, W, H int, pal mapPalette, rng *rand.Rand) {
	// Vertical gradient
	for y := 0; y < H; y++ {
		t := float64(y) / float64(H)
		c := mix(pal.BG, pal.BG2, t)
		fillRect(img, 0, float64(y), float64(W), 1, c)
	}
	// Subtle procedural texture speckles
	for i := 0; i < (W*H)/700; i++ {
		x := float64(rng.Intn(W))
		y := float64(rng.Intn(H))
		col := pal.BG2
		if rng.Intn(2) == 0 {
			col = pal.BG
		}
		fillCircle(img, x, y, float64(rng.Intn(3)+1), withAlpha(col, 0.35))
	}
	// Vignette: only darken edge strips (cheap) instead of full-canvas overlays.
	for i := 0; i < 32; i++ {
		c := rgba(0, 0, 0, 0.035)
		t := float64(i)
		fillRect(img, 0, t, float64(W), 1, c)
		fillRect(img, 0, float64(H)-1-t, float64(W), 1, c)
		fillRect(img, t, 0, 1, float64(H), c)
		fillRect(img, float64(W)-1-t, 0, 1, float64(H), c)
	}
}

func drawGrid(img *image.RGBA, W, H, gs int, pal mapPalette) {
	for x := 0; x <= W; x += gs {
		alpha := 0.22
		if (x/gs)%5 == 0 {
			alpha = 0.4
		}
		fillRect(img, float64(x), 0, 1, float64(H), withAlpha(pal.Grid, alpha))
	}
	for y := 0; y <= H; y += gs {
		alpha := 0.22
		if (y/gs)%5 == 0 {
			alpha = 0.4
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

func drawCorridor(img *image.RGBA, corr svg.Corridor, cfg svg.BattleMapConfig, gs int, pal mapPalette, rng *rand.Rand) {
	x1, y1 := float64(corr.X1*gs), float64(corr.Y1*gs)
	x2, y2 := float64(corr.X2*gs), float64(corr.Y2*gs)
	cw := float64(gs) / 2
	if cw < 18 {
		cw = 18
	}
	// shadow
	drawThickLine(img, x1+3, y1+4, x2+3, y2+4, cw+14, withAlpha(pal.Shadow, 0.55))
	switch cfg.Style {
	case svg.MapStyleLandscape:
		drawThickLine(img, x1, y1, x2, y2, cw+10, pal.PathEdge)
		drawThickLine(img, x1, y1, x2, y2, cw, pal.Path)
		length := math.Hypot(x2-x1, y2-y1)
		steps := int(length / 26)
		for i := 1; i < steps; i++ {
			t := float64(i) / float64(steps)
			cx := x1 + (x2-x1)*t + float64(rng.Intn(10)-5)
			cy := y1 + (y2-y1)*t + float64(rng.Intn(10)-5)
			fillRoundedRect(img, cx-7, cy-4, 14, 8, 4, withAlpha(pal.FloorAlt, 0.7))
		}
		// foliage edges
		for i := 0; i <= 8; i++ {
			t := float64(i) / 8
			cx, cy := x1+(x2-x1)*t, y1+(y2-y1)*t
			fillCircle(img, cx+float64(rng.Intn(14)-7), cy+float64(rng.Intn(14)-7), float64(rng.Intn(4)+2), withAlpha(pal.Foliage, 0.8))
		}
	case svg.MapStyleCity:
		drawThickLine(img, x1, y1, x2, y2, cw+12, pal.PathEdge)
		drawThickLine(img, x1, y1, x2, y2, cw+4, pal.Path)
		drawThickLine(img, x1, y1, x2, y2, 2, withAlpha(pal.Cream, 0.35))
		length := math.Hypot(x2-x1, y2-y1)
		steps := int(length / 24)
		for i := 0; i < steps; i++ {
			t := float64(i) / float64(maxInt(1, steps))
			cx, cy := x1+(x2-x1)*t, y1+(y2-y1)*t
			fillCircle(img, cx+float64(rng.Intn(12)-6), cy+float64(rng.Intn(12)-6), 2, withAlpha(pal.Wall, 0.35))
		}
		drawGlowLamp(img, x1, y1, pal)
		drawGlowLamp(img, x2, y2, pal)
	default:
		drawThickLine(img, x1, y1, x2, y2, cw+14, pal.Wall)
		drawThickLine(img, x1, y1, x2, y2, cw, pal.Path)
		drawThickLine(img, x1, y1, x2, y2, cw-8, withAlpha(pal.PathEdge, 0.8))
		drawThickLine(img, x1, y1, x2, y2, cw-14, withAlpha(pal.Path, 0.75))
		length := math.Hypot(x2-x1, y2-y1)
		steps := int(length / 30)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(maxInt(1, steps))
			cx, cy := x1+(x2-x1)*t, y1+(y2-y1)*t
			fillCircle(img, cx, cy, 2, withAlpha(pal.WallLight, 0.35))
		}
		// Doors at connections
		drawDoorGlyph(img, x1, y1, pal, rng)
		drawDoorGlyph(img, x2, y2, pal, rng)
	}
}

func drawGlowLamp(img *image.RGBA, x, y float64, pal mapPalette) {
	fillCircle(img, x, y, 10, withAlpha(pal.Accent, 0.18))
	fillCircle(img, x, y, 5, withAlpha(pal.Accent, 0.45))
	fillCircle(img, x, y, 3, pal.Gold)
}

func drawDoorGlyph(img *image.RGBA, x, y float64, pal mapPalette, rng *rand.Rand) {
	fillRoundedRect(img, x-10, y-10, 20, 20, 4, pal.Wall)
	strokeRoundedRect(img, x-9, y-9, 18, 18, 3, 2, pal.Gold)
	fillCircle(img, x+float64(rng.Intn(5)-2), y+float64(rng.Intn(5)-2), 2, pal.Accent)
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
	wall := float64(6 * scale)
	fillRoundedRect(img, x-wall, y-wall, w+wall*2, h+wall*2, 10, pal.Wall)
	fillRoundedRect(img, x-wall+2, y-wall+2, w+wall*2-4, h+wall*2-4, 8, pal.WallLight)
	fillRoundedRect(img, x, y, w, h, 6, pal.Floor)
	// Flagstones
	tile := float64(gs) / 2
	for ty := y + tile; ty < y+h; ty += tile {
		fillRect(img, x+2, ty, w-4, 1, withAlpha(pal.Wall, 0.35))
	}
	for tx := x + tile; tx < x+w; tx += tile {
		fillRect(img, tx, y+2, 1, h-4, withAlpha(pal.Wall, 0.35))
	}
	// Cracks and moss
	for i := 0; i < 4+int(w*h/18000); i++ {
		sx := x + 12 + float64(rng.Intn(maxInt(1, int(w-24))))
		sy := y + 12 + float64(rng.Intn(maxInt(1, int(h-24))))
		ex := sx + float64(rng.Intn(24)-12)
		ey := sy + float64(rng.Intn(24)-12)
		drawThickLine(img, sx, sy, ex, ey, 1.2, withAlpha(pal.Wall, 0.55))
		if rng.Intn(3) == 0 {
			fillCircle(img, sx+6, sy+4, float64(rng.Intn(4)+2), withAlpha(c(0x3f, 0x66, 0x35, 255), 0.35))
		}
	}
	// Pillars in corners
	for _, c := range []pt{{x + 16, y + 16}, {x + w - 16, y + 16}, {x + 16, y + h - 16}, {x + w - 16, y + h - 16}} {
		if w > 70 && h > 70 {
			fillCircle(img, c.X, c.Y, 7, pal.Wall)
			fillCircle(img, c.X-2, c.Y-2, 4, pal.WallLight)
			fillCircle(img, c.X, c.Y, 2, pal.FloorAlt)
		}
	}
	// Props (chest / barrels / crates / torches)
	props := 1 + rng.Intn(3)
	for i := 0; i < props; i++ {
		px := x + 24 + float64(rng.Intn(maxInt(1, int(w-48))))
		py := y + 24 + float64(rng.Intn(maxInt(1, int(h-48))))
		switch rng.Intn(4) {
		case 0: // crate
			fillRoundedRect(img, px-9, py-9, 18, 18, 2, c(0x6b, 0x4a, 0x2e, 255))
			strokeRoundedRect(img, px-9, py-9, 18, 18, 2, 1.5, pal.Wall)
			drawThickLine(img, px-7, py-7, px+7, py+7, 1, withAlpha(pal.Gold, 0.5))
		case 1: // barrel
			fillCircle(img, px, py, 9, c(0x5a, 0x3d, 0x28, 255))
			strokeCircle(img, px, py, 9, 1.5, pal.Gold)
			drawThickLine(img, px-8, py, px+8, py, 1.5, withAlpha(pal.Wall, 0.8))
		case 2: // chest
			fillRoundedRect(img, px-11, py-7, 22, 14, 3, c(0x7a, 0x53, 0x2c, 255))
			strokeRoundedRect(img, px-11, py-7, 22, 14, 3, 1.5, pal.Gold)
			fillCircle(img, px, py, 2, pal.Gold)
		default: // torch glow
			drawGlowLamp(img, px, py, pal)
		}
	}
}

func drawLandscapeRoom(img *image.RGBA, x, y, w, h float64, pal mapPalette, rng *rand.Rand, scale, gs int) {
	wall := float64(5 * scale)
	fillRoundedRect(img, x-wall, y-wall, w+wall*2, h+wall*2, 22, pal.Wall)
	fillRoundedRect(img, x-wall+2, y-wall+2, w+wall*2-4, h+wall*2-4, 20, pal.WallLight)
	fillRoundedRect(img, x, y, w, h, 18, pal.Floor)
	// Grass texture
	for i := 0; i < int(w*h/1200); i++ {
		gx := x + 8 + float64(rng.Intn(maxInt(1, int(w-16))))
		gy := y + 8 + float64(rng.Intn(maxInt(1, int(h-16))))
		c := pal.FloorAlt
		if rng.Intn(2) == 0 {
			c = pal.Foliage
		}
		drawThickLine(img, gx, gy, gx+float64(rng.Intn(5)-2), gy-float64(rng.Intn(6)+2), 1.2, withAlpha(c, 0.55))
	}
	// Dirt patches
	for i := 0; i < 2+rng.Intn(2); i++ {
		px := x + 20 + float64(rng.Intn(maxInt(1, int(w-40))))
		py := y + 20 + float64(rng.Intn(maxInt(1, int(h-40))))
		fillCircle(img, px, py, float64(rng.Intn(12)+8), withAlpha(pal.Path, 0.35))
	}
	// Pond sometimes
	if rng.Intn(4) == 0 && w > 100 && h > 90 {
		px := x + w*0.65
		py := y + h*0.65
		fillCircle(img, px, py, 24, withAlpha(pal.PathEdge, 0.7))
		fillCircle(img, px, py, 21, pal.Water)
		strokeCircle(img, px-4, py-4, 10, 2, withAlpha(pal.Cream, 0.35))
	}
	// Trees
	trees := 2 + rng.Intn(3)
	for i := 0; i < trees; i++ {
		tx := x + 22 + float64(rng.Intn(maxInt(1, int(w-44))))
		ty := y + 22 + float64(rng.Intn(maxInt(1, int(h-44))))
		drawTree(img, tx, ty, float64(rng.Intn(8)+12), pal)
	}
	// Rocks
	for i := 0; i < 1+rng.Intn(2); i++ {
		rx := x + 18 + float64(rng.Intn(maxInt(1, int(w-36))))
		ry := y + 18 + float64(rng.Intn(maxInt(1, int(h-36))))
		fillPolygon(img, []pt{{rx - 9, ry + 5}, {rx - 4, ry - 6}, {rx + 5, ry - 5}, {rx + 10, ry + 4}, {rx + 2, ry + 8}}, c(0x77, 0x75, 0x70, 255))
		fillPolygon(img, []pt{{rx - 4, ry - 6}, {rx + 5, ry - 5}, {rx + 1, ry + 1}}, c(0x9a, 0x96, 0x8c, 255))
	}
	// Flowers
	for i := 0; i < 6; i++ {
		fx := x + 10 + float64(rng.Intn(maxInt(1, int(w-20))))
		fy := y + 10 + float64(rng.Intn(maxInt(1, int(h-20))))
		fillCircle(img, fx, fy, 2, c(0xe7, 0xcf, 0x7a, 255))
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
	wall := float64(6 * scale)
	roof := pal.RoofA
	if rng.Intn(2) == 0 {
		roof = pal.RoofB
	}
	// Street outline / shadow
	fillRoundedRect(img, x-wall-2, y-wall-2, w+wall*2+4, h+wall*2+4, 8, pal.Wall)
	fillRoundedRect(img, x, y, w, h, 4, pal.Floor)
	// Roof band at top
	fillRect(img, x, y, w, 12, roof)
	fillRect(img, x, y+10, w, 2, withAlpha(pal.Wall, 0.5))
	// Brick/wood texture lines
	for tx := x + float64(gs)/3; tx < x+w; tx += float64(gs) / 3 {
		fillRect(img, tx, y+12, 1, h-12, withAlpha(pal.Wall, 0.18))
	}
	for ty := y + 20; ty < y+h; ty += float64(gs) / 3 {
		fillRect(img, x+2, ty, w-4, 1, withAlpha(pal.Wall, 0.18))
	}
	// Door
	dx := x + w/2
	fillRoundedRect(img, dx-8, y+h-22, 16, 22, 3, c(0x5a, 0x3d, 0x2b, 255))
	strokeRoundedRect(img, dx-8, y+h-22, 16, 22, 3, 1.5, pal.Gold)
	fillCircle(img, dx+4, y+h-11, 1.5, pal.Gold)
	// Windows grid
	cols := int(math.Max(1, float64(int((w-28)/30))))
	rows := int(math.Max(1, float64(int((h-50)/34))))
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			wx := x + 18 + float64(col)*30
			wy := y + 38 + float64(row)*34
			lit := rng.Intn(3) != 0
			fillRect(img, wx, wy, 12, 15, c(0x3b, 0x2a, 0x1b, 255))
			if lit {
				fillRect(img, wx+2, wy+2, 8, 11, withAlpha(pal.Accent, 0.85))
			}
			strokeRoundedRect(img, wx, wy, 12, 15, 2, 1, withAlpha(pal.Wall, 0.8))
			drawThickLine(img, wx+6, wy, wx+6, wy+15, 1, withAlpha(pal.Wall, 0.7))
			drawThickLine(img, wx, wy+7, wx+12, wy+7, 1, withAlpha(pal.Wall, 0.7))
		}
	}
	// Awning stripes
	if w > 90 {
		aw := math.Min(w-30, 70)
		ax := x + (w-aw)/2
		ay := y + h - 34
		for i := 0; i < 5; i++ {
			c := map[bool]rgb{true: roof, false: pal.Cream}[i%2 == 0]
			fillRect(img, ax+aw*float64(i)/5, ay, aw/5, 8, withAlpha(c, 0.9))
		}
	}
	// Small tree near building
	if w > 120 {
		drawTree(img, x+w-18, y+h-18, 14, pal)
	}
}

func drawRoomLabel(img *image.RGBA, room svg.Room, gs int, pal mapPalette, scale int) {
	if room.Label == "" {
		return
	}
	x, y, w, h := roomRect(room, gs)
	cx, cy := x+w/2, y+h/2
	size := float64(11 * scale)
	face := getFace(size, true)
	tw := 70.0
	if face != nil {
		tw = float64(font.MeasureString(face, room.Label).Ceil())
	}
	panelW := tw + 34
	panelH := size + 16
	// shadow
	fillRoundedRect(img, cx-panelW/2+2, cy-panelH/2+3, panelW, panelH, 7, withAlpha(pal.Shadow, 0.6))
	fillRoundedRect(img, cx-panelW/2, cy-panelH/2, panelW, panelH, 6, rgba(20, 16, 12, 0.86))
	strokeRoundedRect(img, cx-panelW/2, cy-panelH/2, panelW, panelH, 6, 1.5, pal.Gold)
	drawText(img, room.Label, cx, cy, size, true, pal.Cream, "center", true)
	// room number badge top-left
	if room.W >= 2 || room.H >= 2 {
		badge := fmtInt(room.ID + 1)
		fillCircle(img, x+16, y+16, 11, pal.Wall)
		strokeCircle(img, x+16, y+16, 11, 1.5, pal.Gold)
		drawText(img, badge, x+16, y+16, float64(8*scale), true, pal.Gold, "center", false)
	}
}

func drawMapDecorations(img *image.RGBA, W, H int, cfg svg.BattleMapConfig, gs int, pal mapPalette, roomCount int, seed int64) {
	// Title banner
	if cfg.Title != "" {
		size := float64(20 * mapScale)
		face := getFace(size, true)
		tw := 240.0
		if face != nil {
			tw = float64(font.MeasureString(face, cfg.Title).Ceil())
		}
		bw := tw + 70
		bx := float64(W)/2 - bw/2
		fillRoundedRect(img, bx+3, 18, bw, 46, 10, withAlpha(pal.Shadow, 0.55))
		fillRoundedRect(img, bx, 14, bw, 46, 9, rgba(17, 13, 10, 0.84))
		strokeRoundedRect(img, bx, 14, bw, 46, 9, 2, pal.Gold)
		drawDiamond(img, bx+22, 37, 7, pal.Gold)
		drawDiamond(img, bx+bw-22, 37, 7, pal.Gold)
		drawText(img, cfg.Title, float64(W)/2, 37, size, true, pal.Cream, "center", true)
	}
	// Compass rose (top right)
	cx, cy := float64(W)-70, 74.0
	fillCircle(img, cx, cy, 34, rgba(17, 13, 10, 0.7))
	strokeCircle(img, cx, cy, 34, 2, pal.Gold)
	strokeCircle(img, cx, cy, 26, 1, withAlpha(pal.Gold, 0.5))
	// cardinal points
	fillPolygon(img, []pt{{cx, cy - 30}, {cx + 6, cy - 4}, {cx - 6, cy - 4}}, pal.Gold)
	fillPolygon(img, []pt{{cx, cy + 30}, {cx + 5, cy + 4}, {cx - 5, cy + 4}}, withAlpha(pal.Gold, 0.6))
	fillPolygon(img, []pt{{cx - 30, cy}, {cx - 4, cy - 5}, {cx - 4, cy + 5}}, withAlpha(pal.Gold, 0.6))
	fillPolygon(img, []pt{{cx + 30, cy}, {cx + 4, cy - 5}, {cx + 4, cy + 5}}, withAlpha(pal.Gold, 0.6))
	fillCircle(img, cx, cy, 5, pal.Wall)
	strokeCircle(img, cx, cy, 5, 1.5, pal.Gold)
	drawText(img, "N", cx, cy-43, 12, true, pal.Gold, "center", true)

	// Bottom info strip
	info := "1 casilla = 5 pies"
	if cfg.Title != "" {
		info = "1 casilla = 5 pies  |  " + fmtInt(roomCount) + " zonas"
	}
	fillRoundedRect(img, 20, float64(H)-52, 250, 30, 6, rgba(17, 13, 10, 0.75))
	strokeRoundedRect(img, 20, float64(H)-52, 250, 30, 6, 1, withAlpha(pal.Gold, 0.7))
	drawText(img, info, 34, float64(H)-38, 12, false, pal.Cream, "left", false)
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
