package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

func TestBackgroundService_GenerateBindsCanon(t *testing.T) {
	dir := t.TempDir()
	canonRepo := repository.NewMemoryCanonRepository()
	campaign := "port-campaign"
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
	svc := NewBackgroundService(dir, canonRepo)
	col, err := svc.Generate(campaign, "en", 0)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if len(col.Backgrounds) != len(backgroundArchetypes) {
		t.Fatalf("expected %d backgrounds, got %d", len(backgroundArchetypes), len(col.Backgrounds))
	}
	if col.Source != "generated" || col.Language != "en" {
		t.Fatalf("unexpected collection metadata: %+v", col)
	}
	if err := col.Validate(); err != nil {
		t.Fatalf("generated collection invalid: %v", err)
	}
	foundContact, foundPlace, foundThreat := false, false, false
	for _, bg := range col.Backgrounds {
		if bg.Prologue.Prompt == "" || bg.Prologue.Scene == "" || bg.Pitch == "" {
			t.Fatalf("background %s missing light fields: %+v", bg.ID, bg)
		}
		if bg.NPC == "Captain Mira" {
			foundContact = true
		}
		if bg.Location == "Silverport" {
			foundPlace = true
		}
		blob := bg.Description + bg.Hook + bg.Secret + bg.Prologue.Scene + bg.Prologue.Situation + bg.Prologue.Stakes
		if strings.Contains(blob, "{") {
			t.Fatalf("background %s has unreplaced template token: %s", bg.ID, blob)
		}
		if strings.Contains(blob, "The Ash King") {
			foundThreat = true
		}
	}
	if !foundContact || !foundPlace || !foundThreat {
		t.Fatalf("expected canon binding (contact=%v place=%v threat=%v)", foundContact, foundPlace, foundThreat)
	}
	// File persisted.
	if _, err := os.Stat(filepath.Join(dir, campaign, "backgrounds.json")); err != nil {
		t.Fatalf("backgrounds.json not written: %v", err)
	}
	last := col.Backgrounds[5]
	if last.NPC != "Captain Mira" || last.Location != "Silverport" {
		t.Fatalf("modulo cycle binding wrong: %+v", last)
	}
}

func TestBackgroundService_GenerateSpanishAndFallback(t *testing.T) {
	dir := t.TempDir()
	svc := NewBackgroundService(dir, nil)
	col, err := svc.Generate("no-canon", "es", 1)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if len(col.Backgrounds) != 1 {
		t.Fatalf("expected 1 background, got %d", len(col.Backgrounds))
	}
	bg := col.Backgrounds[0]
	if bg.Name != "El Juramento Roto" {
		t.Fatalf("expected Spanish name, got %q", bg.Name)
	}
	if !strings.Contains(bg.Pitch, "asentamiento fronterizo") && !strings.Contains(bg.Description, "asentamiento fronterizo") {
		t.Fatalf("expected Spanish fallback place in text: %+v", bg)
	}
}

func TestBackgroundService_SaveMergeReplaceAndGet(t *testing.T) {
	dir := t.TempDir()
	svc := NewBackgroundService(dir, nil)
	campaign := "save-campaign"

	custom := domain.CampaignBackground{
		ID:          "Custom Guide",
		Name:        "The Custom Guide",
		Pitch:       "A guide from the docks.",
		Description: "Knows every alley.",
		Skills:      []string{"perception", "survival"},
		Feature:     domain.BackgroundFeature{Name: "Local Guide", Description: "Find shortcuts."},
		Hook:        "Knows where the shipment went.",
		Prologue:    domain.BackgroundPrologue{Title: "The Alley", Scene: "A dark alley.", Prompt: "What do you do?"},
	}
	col, err := svc.Save(campaign, []domain.CampaignBackground{custom}, false)
	if err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	if len(col.Backgrounds) != 1 || col.Backgrounds[0].ID != "custom-guide" {
		t.Fatalf("expected normalized id custom-guide: %+v", col.Backgrounds)
	}
	if col.Source != "saved" {
		t.Fatalf("expected source saved, got %q", col.Source)
	}
	got, err := svc.Get(campaign, "custom-guide")
	if err != nil || got.Name != "The Custom Guide" {
		t.Fatalf("Get by id failed: %v %+v", err, got)
	}
	got, err = svc.Get(campaign, "The Custom Guide")
	if err != nil || got.ID != "custom-guide" {
		t.Fatalf("Get by name failed: %v %+v", err, got)
	}

	second := domain.CampaignBackground{
		ID: "second", Name: "Second", Pitch: "Second pitch", Description: "Second description",
	}
	col, err = svc.Save(campaign, []domain.CampaignBackground{second}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Backgrounds) != 2 {
		t.Fatalf("merge should keep 2 backgrounds, got %d", len(col.Backgrounds))
	}
	// Merge updates existing by ID.
	second.Pitch = "Updated pitch"
	col, err = svc.Save(campaign, []domain.CampaignBackground{second}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Backgrounds) != 2 || col.Backgrounds[1].Pitch != "Updated pitch" {
		t.Fatalf("merge update failed: %+v", col.Backgrounds)
	}
	// Replace drops the rest.
	col, err = svc.Save(campaign, []domain.CampaignBackground{second}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Backgrounds) != 1 {
		t.Fatalf("replace should keep 1, got %d", len(col.Backgrounds))
	}
	// Invalid entry.
	if _, err := svc.Save(campaign, []domain.CampaignBackground{{ID: "Bad ID", Name: "x"}}, true); err == nil {
		t.Fatal("expected invalid background to fail")
	}
	if _, err := svc.Get(campaign, "missing"); err == nil {
		t.Fatal("expected missing background error")
	}
}

func TestBackgroundService_ListEmpty(t *testing.T) {
	svc := NewBackgroundService(t.TempDir(), nil)
	col, err := svc.List("fresh")
	if err != nil {
		t.Fatal(err)
	}
	if len(col.Backgrounds) != 0 {
		t.Fatalf("expected empty list, got %d", len(col.Backgrounds))
	}
	if _, err := svc.List(""); err == nil {
		t.Fatal("expected campaign required error")
	}
}
