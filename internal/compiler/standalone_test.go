package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderStandaloneHTML(t *testing.T) {
	c := NewWithVersion(t.TempDir(), "", 2)
	md := "# Character Sheet: Lyra\n\n**Background:** The Broken Oath\n\n## Campaign Background: The Broken Oath\n\nA dismissed watchman.\n"
	doc := c.RenderStandaloneHTML(md, "Character Sheet: Lyra")
	for _, want := range []string{"<style>", "Character Sheet: Lyra", "The Broken Oath", "campaign-body"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("standalone HTML missing %q:\n%s", want, doc)
		}
	}
	if !strings.HasPrefix(doc, "<!DOCTYPE html>") {
		t.Fatal("standalone HTML should start with doctype")
	}
}

func TestRenderStandalonePDF(t *testing.T) {
	if !IsPDFEngineAvailable() {
		t.Skip("no PDF engine available")
	}
	dir := t.TempDir()
	c := NewWithVersion(dir, "", 2)
	out := filepath.Join(dir, "sheet.pdf")
	md := "# Character Sheet: Lyra\n\n**Background:** The Broken Oath\n\n## Campaign Background: The Broken Oath\n\nA dismissed watchman.\n"
	if _, err := c.RenderStandalonePDF(context.Background(), md, "Character Sheet: Lyra", out); err != nil {
		t.Fatalf("RenderStandalonePDF error: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read PDF: %v", err)
	}
	if len(data) < 4 || string(data[:4]) != "%PDF" {
		t.Fatalf("not a PDF file (%d bytes)", len(data))
	}
	if _, err := c.RenderStandalonePDF(context.Background(), "  ", "x", out); err == nil {
		t.Fatal("empty markdown should fail")
	}
}
