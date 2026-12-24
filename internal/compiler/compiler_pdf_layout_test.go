package compiler_test

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compiler"
)

// writeTinyPNG writes a deterministic valid PNG fixture for PDF layout tests.
func writeTinyPNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

// pdfPageTexts returns the extracted text for each PDF page via pdftotext.
func pdfPageTexts(t *testing.T, pdftotext, pdfPath string) []string {
	t.Helper()
	out, err := exec.Command(pdftotext, "-layout", pdfPath, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext failed: %v", err)
	}
	pages := strings.Split(string(out), "\f")
	// pdftotext usually appends a trailing form feed after the last page.
	if len(pages) > 0 && strings.TrimSpace(pages[len(pages)-1]) == "" {
		pages = pages[:len(pages)-1]
	}
	return pages
}

func pageContaining(pages []string, marker string) int {
	for i, page := range pages {
		if strings.Contains(page, marker) {
			return i
		}
	}
	return -1
}

// TestCompilePDFLayoutStructure exercises the real compiler + Chromium PDF path
// with a self-contained fixture covering the layout regressions observed in
// generated campaign PDFs: forced table page breaks/orphan headings, image
// handling inside table cells, cross-file image dedup, and blank pages.
func TestCompilePDFLayoutStructure(t *testing.T) {
	if !compiler.IsPDFEngineAvailable() {
		t.Skip("No PDF engine available, skipping PDF layout structure test")
	}

	tmpDir := t.TempDir()
	assetsDir := filepath.Join(tmpDir, "assets")
	writeTinyPNG(t, filepath.Join(assetsDir, "map.png"), color.RGBA{R: 180, G: 60, B: 40, A: 255})
	writeTinyPNG(t, filepath.Join(assetsDir, "other.png"), color.RGBA{R: 40, G: 120, B: 180, A: 255})
	writeTinyPNG(t, filepath.Join(assetsDir, "gallery.png"), color.RGBA{R: 50, G: 160, B: 80, A: 255})

	introduction := `# Fixture Campaign

## SMALLHEADINGMARK

Prose before the small table sentinel BEFORETBL. This paragraph intentionally
precedes the table so an orphaned heading or forced page break is observable.

| HEADERMARK | Value |
| --- | --- |
| ROWMARK | small value |

Prose after the small table sentinel AFTERMARK.

## Image Table

| Asset | Note |
| --- | --- |
| ![Map](assets/map.png) | explicit table image |
| ` + "`assets/other.png`" + ` | literal code reference |

## Read-Aloud Area

>> **Texto para Leer:** *La puerta de la taberna se abre y sale un golpe de calor, vino agrio y cuerda mojada. Sobre la barra preside una sirena tallada a la que le falta la boca; al fondo, un hombre de delantal grasiento seca una jarra y espera.*

## Fixture Monster
*Medium undead, neutral evil*

> **Read-Aloud:** *En medio del vado se yergue una mujer muy alta, cubierta de limo y carrizos, que abre las manos.*

**Armor Class** 14
**Hit Points** 120 (16d8 + 48)
**Speed** 20 ft., swim 40 ft.
`
	if err := os.WriteFile(filepath.Join(tmpDir, "introduction.md"), []byte(introduction), 0644); err != nil {
		t.Fatalf("write introduction.md: %v", err)
	}

	mapsDir := filepath.Join(tmpDir, "maps")
	if err := os.MkdirAll(mapsDir, 0755); err != nil {
		t.Fatalf("mkdir maps: %v", err)
	}
	maps := `# Maps

## Atlas

![Atlas Map](assets/map.png)

![Gallery Map](assets/gallery.png)
`
	if err := os.WriteFile(filepath.Join(mapsDir, "maps.md"), []byte(maps), 0644); err != nil {
		t.Fatalf("write maps/maps.md: %v", err)
	}

	var appendices strings.Builder
	appendices.WriteString("# Appendices\n\n## Appendix Gallery\n\n![Appendix Map](assets/map.png)\n\n")
	for i := 0; i < 90; i++ {
		fmt.Fprintf(&appendices, "Paragraph %02d contains enough deterministic prose to flow across several PDF pages without relying on any external campaign source. The quick brown fox jumps over the lazy dog while the campaign chronicle continues with measured detail and steady pacing.\n\n", i)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "appendices.md"), []byte(appendices.String()), 0644); err != nil {
		t.Fatalf("write appendices.md: %v", err)
	}

	c := compiler.New(tmpDir, "")
	pdfPath, err := c.Compile(context.Background(), "PDF Layout Fixture")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if info, err := os.Stat(pdfPath); err != nil || info.Size() == 0 {
		t.Fatalf("compiled PDF is missing or empty: %v", err)
	}

	htmlData, err := os.ReadFile(filepath.Join(tmpDir, "campaign.html"))
	if err != nil {
		t.Fatalf("read campaign.html: %v", err)
	}
	htmlText := string(htmlData)

	// 1. Tables use the plain fragmentable wrapper with no forced page markers.
	if !strings.Contains(htmlText, `<div class="table-wrap"><table>`) {
		t.Errorf("HTML is missing plain .table-wrap wrappers: %s", htmlText[:min(len(htmlText), 500)])
	}
	for _, forbidden := range []string{"table-wrap table-page", "table-page-boundary"} {
		if strings.Contains(htmlText, forbidden) {
			t.Errorf("HTML unexpectedly contains forced table page marker %q", forbidden)
		}
	}
	if got := strings.Count(htmlText, `class="table-wrap"`); got < 2 {
		t.Errorf("expected at least 2 table-wrap wrappers, got %d", got)
	}

	// 2. Explicit Markdown image in a table cell renders as an embedded image;
	// the code-formatted asset reference remains literal text.
	if !strings.Contains(htmlText, `<img src="data:image/png;base64,`) {
		t.Errorf("explicit table image did not render as an embedded <img> inside a cell")
	}
	if !strings.Contains(htmlText, `alt="Map"`) {
		t.Errorf("explicit table image is missing alt=\"Map\"")
	}
	if !strings.Contains(htmlText, `class="campaign-image"`) {
		t.Errorf("explicit table image is missing campaign-image class")
	}
	if !strings.Contains(htmlText, "<code>assets/other.png</code>") {
		t.Errorf("code asset reference in table cell did not remain literal inline code")
	}
	if strings.Contains(htmlText, `alt="other.png"`) {
		t.Errorf("code asset reference was incorrectly turned into an image thumbnail")
	}

	// 3. Repeated asset path across separate source files renders in each file.
	// introduction.md, maps/maps.md, and appendices.md each reference map.png.
	for _, alt := range []string{`alt="Map"`, `alt="Atlas Map"`, `alt="Appendix Map"`, `alt="Gallery Map"`} {
		if !strings.Contains(htmlText, alt) {
			t.Errorf("expected cross-file image occurrence %s in HTML", alt)
		}
	}
	if strings.Contains(htmlText, `<span class="image-missing">`) {
		t.Errorf("generated HTML contains image-missing placeholder")
	}
	if got := strings.Count(htmlText, "<img "); got != 4 {
		t.Errorf("expected exactly 4 embedded <img> elements (code ref must not embed), got %d", got)
	}

	// 4. Read-aloud blockquotes must be single callouts with inline labels
	// stripped, including double-`>>` chapter boxes and stat-block notes.
	if got := strings.Count(htmlText, `class="read-aloud"`); got != 2 {
		t.Errorf("expected exactly 2 read-aloud callouts, got %d", got)
	}
	for _, leaked := range []string{"Texto para Leer:", "Read-Aloud:"} {
		if strings.Contains(htmlText, leaked) {
			t.Errorf("inline read-aloud label leaked into HTML: %q", leaked)
		}
	}
	if regexp.MustCompile(`class="read-aloud"[^>]*>\s*<div class="read-aloud"`).MatchString(htmlText) {
		t.Error("nested read-aloud callout rendered duplicate labels")
	}

	pdftotext, textErr := exec.LookPath("pdftotext")
	if textErr != nil {
		t.Log("pdftotext unavailable; skipped PDF text/page assertions")
	} else {
		pages := pdfPageTexts(t, pdftotext, pdfPath)
		if len(pages) < 2 {
			t.Fatalf("expected multi-page PDF, got %d page(s)", len(pages))
		}
		// Cover page separation: page 1 must render the cover only (no body
		// content hidden behind it), followed by the TOC on its own page.
		if !strings.Contains(pages[0], "PDF Layout Fixture") {
			t.Errorf("cover page should contain the campaign title, got: %q", pages[0])
		}
		if strings.Contains(pages[0], "BEFORETBL") {
			t.Errorf("body content must not render behind the cover on page 1")
		}
		tocPage := pageContaining(pages, "Table of Contents")
		if tocPage < 0 {
			t.Errorf("could not locate Table of Contents page in PDF text")
		} else if tocPage == 0 {
			t.Errorf("TOC must not share the cover page")
		}

		// Document order around the small table, anchored on the unique prose
		// marker (the heading also appears in the generated table of contents).
		contentPage := pageContaining(pages, "BEFORETBL")
		if contentPage < 0 {
			t.Fatalf("could not locate small-table content page in PDF text")
		}
		if contentPage <= tocPage {
			t.Errorf("content page (%d) should come after the TOC page (%d)", contentPage, tocPage)
		}
		if !strings.Contains(pages[contentPage], "SMALLHEADINGMARK") {
			t.Errorf("small-table heading is not on the same page as its preceding prose (orphan heading)")
		}
		if !strings.Contains(pages[contentPage], "ROWMARK") {
			t.Errorf("small-table first row is not on the same page as its heading")
		}
		contentText := strings.Join(pages[contentPage:], "\n")
		if !strings.Contains(contentText, "assets/other.png") {
			t.Errorf("PDF text lost literal code asset reference assets/other.png")
		}
		markers := []string{"SMALLHEADINGMARK", "BEFORETBL", "HEADERMARK", "ROWMARK", "AFTERMARK"}
		lastIndex := -1
		for _, marker := range markers {
			idx := strings.Index(contentText, marker)
			if idx < 0 {
				t.Errorf("PDF text missing marker %q", marker)
				continue
			}
			if idx < lastIndex {
				t.Errorf("PDF marker %q appears out of document order", marker)
			}
			lastIndex = idx
		}

		// No completely blank pages in the generated PDF.
		for i, page := range pages {
			if strings.TrimSpace(page) == "" {
				t.Errorf("PDF contains a completely blank page at index %d", i)
			}
		}
	}

	pdfimages, imgErr := exec.LookPath("pdfimages")
	if imgErr != nil {
		t.Log("pdfimages unavailable; skipped PDF image assertion")
	} else {
		out, err := exec.Command(pdfimages, "-list", pdfPath).Output()
		if err != nil {
			t.Fatalf("pdfimages -list failed: %v", err)
		}
		imageCount := 0
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			if _, parseErr := strconv.Atoi(fields[0]); parseErr == nil {
				imageCount++
			}
		}
		if imageCount < 3 {
			t.Errorf("expected PDF to contain the embedded image assets (at least 3 placements), found %d:\n%s", imageCount, out)
		}
	}
}
