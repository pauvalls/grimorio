package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compiler"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

func TestCharacterSheetExportService_MarkdownIncludesBackground(t *testing.T) {
	dir := t.TempDir()
	campaign := "port-campaign"
	canonRepo := repository.NewMemoryCanonRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	backgrounds := NewBackgroundService(dir, canonRepo)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaign,
		Entities: []domain.CanonEntity{
			{ID: "npc-mira", Name: "Captain Mira", Type: domain.EntityTypeNPC, Role: "ally", CanonState: domain.EntityStateAlive},
			{ID: "loc-port", Name: "Silverport", Type: domain.EntityTypeLocation, Role: "setting", CanonState: domain.EntityStateAlive},
			{ID: "npc-ash", Name: "The Ash King", Type: domain.EntityTypeNPC, Role: "villain", CanonState: domain.EntityStateAlive},
		},
	}
	if err := canonRepo.Save(campaign, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := backgrounds.Generate(campaign, "en", 0); err != nil {
		t.Fatal(err)
	}
	charLore := NewCharacterLoreService(charRepo, canonRepo, stateSvc, nil)
	charLore.SetBackgroundService(backgrounds)
	if _, _, err := charLore.Create(campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", BackgroundID: "broken-oath",
		Alignment: "NG", PlayerName: "Ana",
	}); err != nil {
		t.Fatal(err)
	}
	exporter := NewCharacterSheetExportService(dir, charRepo, backgrounds, "")
	res, err := exporter.Export(context.Background(), campaign, "Lyra", "md")
	if err != nil {
		t.Fatalf("Export error: %v", err)
	}
	rel, _ := res["markdown_path"].(string)
	if rel == "" {
		t.Fatalf("missing markdown_path: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatalf("read exported sheet: %v", err)
	}
	md := string(data)
	for _, want := range []string{
		"# Character Sheet: Lyra",
		"## Campaign Background: The Broken Oath",
		"Old Watchman's Eye",
		"Rusted badge of office",
		"Backpack",
		"Total carried weight",
		"Silverport",
		"Trait",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("exported markdown missing %q:\n%s", want, md)
		}
	}
	if _, err := exporter.Export(context.Background(), campaign, "Lyra", "xx"); err == nil {
		t.Fatal("unsupported format should fail")
	}
	if _, err := exporter.Export(context.Background(), campaign, "Nobody", "md"); err == nil {
		t.Fatal("unknown character should fail")
	}
}

func TestCharacterSheetExportService_PDFWhenEngineAvailable(t *testing.T) {
	if !compiler.IsPDFEngineAvailable() {
		t.Skip("no PDF engine available")
	}
	dir := t.TempDir()
	campaign := "pdf-campaign"
	canonRepo := repository.NewMemoryCanonRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	backgrounds := NewBackgroundService(dir, canonRepo)
	if _, err := backgrounds.Generate(campaign, "en", 1); err != nil {
		t.Fatal(err)
	}
	charLore := NewCharacterLoreService(charRepo, canonRepo, stateSvc, nil)
	charLore.SetBackgroundService(backgrounds)
	if _, _, err := charLore.Create(campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", BackgroundID: "broken-oath",
	}); err != nil {
		t.Fatal(err)
	}
	exporter := NewCharacterSheetExportService(dir, charRepo, backgrounds, "")
	res, err := exporter.Export(context.Background(), campaign, "Lyra", "pdf")
	if err != nil {
		t.Fatalf("Export pdf error: %v", err)
	}
	rel, _ := res["pdf_path"].(string)
	if rel == "" {
		t.Fatalf("missing pdf_path: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	if len(data) < 4 || string(data[:4]) != "%PDF" {
		t.Fatalf("not a PDF file (%d bytes)", len(data))
	}
}
