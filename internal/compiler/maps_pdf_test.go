package compiler_test

import (
	"context"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compiler"
)

// TestCompilePDFIncludesMapsSection guards that map images referenced from
// maps/maps.md end up embedded in the compiled PDF (not only in campaign.html).
func TestCompilePDFIncludesMapsSection(t *testing.T) {
	if !compiler.IsPDFEngineAvailable() {
		t.Skip("No PDF engine available, skipping maps PDF test")
	}
	tmpDir := t.TempDir()
	writeTinyPNG(t, filepath.Join(tmpDir, "assets", "atlas.png"), color.RGBA{R: 190, G: 50, B: 40, A: 255})
	writeTinyPNG(t, filepath.Join(tmpDir, "assets", "gallery.png"), color.RGBA{R: 30, G: 110, B: 190, A: 255})
	if err := os.WriteFile(filepath.Join(tmpDir, "introduction.md"), []byte("# Maps Fixture\n\nIntro prose.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmpDir, "maps"), 0755); err != nil {
		t.Fatal(err)
	}
	mapsMD := "# Maps\n\n## Atlas\n\n![Atlas Map](assets/atlas.png)\n\n## Gallery\n\n![Gallery Map](assets/gallery.png)\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "maps", "maps.md"), []byte(mapsMD), 0644); err != nil {
		t.Fatal(err)
	}

	pdfPath, err := compiler.New(tmpDir, "").Compile(context.Background(), "Maps Fixture")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	htmlData, err := os.ReadFile(filepath.Join(tmpDir, "campaign.html"))
	if err != nil {
		t.Fatal(err)
	}
	htmlText := string(htmlData)
	for _, want := range []string{`alt="Atlas Map"`, `alt="Gallery Map"`} {
		if !strings.Contains(htmlText, want) {
			t.Errorf("campaign.html missing map image %s", want)
		}
	}
	if strings.Contains(htmlText, `class="image-missing"`) {
		t.Errorf("campaign.html rendered an image-missing placeholder for maps")
	}

	pdftotext, err := exec.LookPath("pdftotext")
	if err == nil {
		pages := pdfPageTexts(t, pdftotext, pdfPath)
		joined := strings.Join(pages, "\n")
		for _, want := range []string{"Atlas", "Gallery"} {
			if !strings.Contains(joined, want) {
				t.Errorf("PDF text missing maps heading %q", want)
			}
		}
	}

	pdfimages, err := exec.LookPath("pdfimages")
	if err != nil {
		t.Log("pdfimages unavailable; skipped PDF map image assertion")
		return
	}
	out, err := exec.Command(pdfimages, "-list", pdfPath).Output()
	if err != nil {
		t.Fatalf("pdfimages -list failed: %v", err)
	}
	mapImages := 0
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		if _, perr := strconv.Atoi(fields[0]); perr != nil {
			continue
		}
		if fields[2] != "image" {
			continue
		}
		w, _ := strconv.Atoi(fields[3])
		h, _ := strconv.Atoi(fields[4])
		if w == 24 && h == 24 {
			mapImages++
		}
	}
	if mapImages < 2 {
		t.Errorf("expected the 2 map images embedded in the PDF, found %d:\n%s", mapImages, out)
	}
}
