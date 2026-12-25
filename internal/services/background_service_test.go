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

func TestBackgroundService_GeneratePackArtHandout(t *testing.T) {
	dir := t.TempDir()
	canonRepo := repository.NewMemoryCanonRepository()
	campaign := "port-campaign"
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaign,
		Entities: []domain.CanonEntity{
			{ID: "npc-mira", Name: "Captain Mira", Type: domain.EntityTypeNPC, Role: "ally", CanonState: domain.EntityStateAlive},
			{ID: "loc-port", Name: "Silverport", Type: domain.EntityTypeLocation, Role: "setting", CanonState: domain.EntityStateAlive},
		},
	}
	if err := canonRepo.Save(campaign, doc); err != nil {
		t.Fatal(err)
	}
	svc := NewBackgroundService(dir, canonRepo)
	col, err := svc.Generate(campaign, "en", 1)
	if err != nil {
		t.Fatal(err)
	}
	bg := col.Backgrounds[0]
	if bg.ArtPrompt == "" || strings.Contains(bg.ArtPrompt, "{") {
		t.Fatalf("art prompt missing or unreplaced: %q", bg.ArtPrompt)
	}
	if bg.Handout.Title == "" || bg.Handout.Content == "" || strings.Contains(bg.Handout.Content, "{") {
		t.Fatalf("handout missing or unreplaced: %+v", bg.Handout)
	}
	if !strings.Contains(bg.Handout.Content, "Silverport") || !strings.Contains(bg.Handout.Title, "Captain Mira") {
		t.Fatalf("handout should be bound to canon: %+v", bg.Handout)
	}
	foundContainer, foundWeightedItem := false, false
	for _, item := range bg.EquipmentPack {
		if item.Name == "Backpack" {
			foundContainer = item.Type == "container" && item.Weight == 2
		}
		if item.Name == "Rusted badge of office" && item.Weight > 0 && item.Container == "Backpack" {
			foundWeightedItem = true
		}
	}
	if !foundContainer || !foundWeightedItem {
		t.Fatalf("equipment pack missing container/weight metadata: %+v", bg.EquipmentPack)
	}

	// Handout preview and write.
	bg2, md, err := svc.HandoutMarkdown(campaign, bg.ID)
	if err != nil {
		t.Fatalf("HandoutMarkdown error: %v", err)
	}
	if !strings.Contains(md, bg2.Handout.Title) || !strings.Contains(md, "background handout") {
		t.Fatalf("unexpected handout markdown: %s", md)
	}
	res, err := svc.WriteHandout(campaign, bg.ID)
	if err != nil {
		t.Fatalf("WriteHandout error: %v", err)
	}
	rel, _ := res["path"].(string)
	abs := filepath.Join(dir, rel)
	data, err := os.ReadFile(abs)
	if err != nil {
		t.Fatalf("handout file not written: %v", err)
	}
	if !strings.Contains(string(data), bg.Handout.Title) {
		t.Fatalf("written handout missing title: %s", string(data))
	}
	if res["art_prompt"] == "" {
		t.Fatal("handout response should include art_prompt")
	}
}

func TestBackgroundService_PreviewDoesNotPersist(t *testing.T) {
	dir := t.TempDir()
	svc := NewBackgroundService(dir, nil)
	campaign := "preview-campaign"
	item := domain.CampaignBackground{ID: "dock-rat", Name: "The Dock Rat", Pitch: "You know every gutter.", Description: "Raised on the piers."}
	col, err := svc.Preview(campaign, []domain.CampaignBackground{item}, true)
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	if len(col.Backgrounds) != 1 {
		t.Fatalf("unexpected preview: %+v", col)
	}
	if _, err := os.Stat(filepath.Join(dir, campaign, "backgrounds.json")); err == nil {
		t.Fatal("Preview must not write backgrounds.json")
	}
	if _, err := svc.Preview(campaign, []domain.CampaignBackground{{ID: "bad", Name: "x", Pitch: "p"}}, true); err == nil {
		t.Fatal("Preview should reject invalid backgrounds")
	}

	// Saved background without handout errors on HandoutMarkdown.
	if _, err := svc.Save(campaign, []domain.CampaignBackground{item}, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.HandoutMarkdown(campaign, "dock-rat"); err == nil {
		t.Fatal("expected missing handout error")
	}
}
