package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/dice"
)

func TestGenerateHomebrewPackDefaultsAndIdempotency(t *testing.T) {
	dir := t.TempDir()
	campaign := "pack-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(101))

	res, err := hb.GeneratePack(campaign, HomebrewPackOptions{Level: 1, Tone: "dark horror"})
	if err != nil {
		t.Fatalf("GeneratePack: %v", err)
	}
	if res.Theme != "shadow" {
		t.Fatalf("Theme = %q, want shadow from dark horror tone", res.Theme)
	}
	wantGenerated := map[string]int{
		"backgrounds": 4, "items": 3, "armor": 2, "weapons": 2,
		"feats": 3, "spells": 3, "creatures": 2,
	}
	for key, want := range wantGenerated {
		if res.Generated[key] != want {
			t.Errorf("Generated[%s] = %d, want %d", key, res.Generated[key], want)
		}
		if res.Counts[key] != want {
			t.Errorf("Counts[%s] = %d, want %d", key, res.Counts[key], want)
		}
	}
	if res.Validation["valid"] != true {
		t.Fatalf("pack validation failed: %+v", res.Validation)
	}

	listed, err := hb.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	for key, want := range map[string]int{
		"background_count": 4, "item_count": 3, "armor_count": 2, "weapon_count": 2,
		"feat_count": 3, "spell_count": 3, "creature_count": 2,
	} {
		if listed[key] != want {
			t.Errorf("%s = %v, want %d", key, listed[key], want)
		}
	}
	// Every generated entry is original-homebrew and compliance-clean.
	homebrewDir := filepath.Join(dir, campaign, "homebrew")
	for _, file := range []string{"backgrounds.json", "items.json", "armor.json", "weapons.json", "feats.json", "spells.json", "creatures.json"} {
		data, err := os.ReadFile(filepath.Join(homebrewDir, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		text := string(data)
		if !strings.Contains(text, compliance.HomebrewSource) {
			t.Errorf("%s missing original-homebrew provenance", file)
		}
		if violations := compliance.ScanText(text); len(violations) != 0 {
			t.Errorf("%s compliance violations: %+v", file, violations)
		}
	}

	// Second call is idempotent: no new entries generated.
	again, err := hb.GeneratePack(campaign, HomebrewPackOptions{Level: 1, Tone: "dark horror"})
	if err != nil {
		t.Fatalf("second GeneratePack: %v", err)
	}
	for key, n := range again.Generated {
		if n != 0 {
			t.Errorf("second run Generated[%s] = %d, want 0", key, n)
		}
	}
	for key, want := range wantGenerated {
		if again.Counts[key] != want {
			t.Errorf("second run Counts[%s] = %d, want %d", key, again.Counts[key], want)
		}
	}
}

func TestGenerateHomebrewPackLevelAndToneScaling(t *testing.T) {
	dir := t.TempDir()
	hb := NewHomebrewService(dir, dice.NewSeeded(202))
	campaign := "high-level-pack"
	res, err := hb.GeneratePack(campaign, HomebrewPackOptions{
		Level: 20, Tone: "heroic storm", Theme: "fire",
		Counts: map[string]int{"items": 4, "feats": 4, "spells": 3, "creatures": 2, "backgrounds": 1, "armor": 0, "weapons": 0},
	})
	if err != nil {
		t.Fatalf("GeneratePack high level: %v", err)
	}
	if res.Theme != "fire" || res.Level != 20 {
		t.Fatalf("theme/level = %q/%d, want fire/20", res.Theme, res.Level)
	}
	if res.Generated["armor"] != 0 || res.Generated["weapons"] != 0 {
		t.Fatalf("disabled counts still generated: %+v", res.Generated)
	}
	listed, err := hb.ListHomebrew(campaign)
	if err != nil {
		t.Fatal(err)
	}
	items := listed["items"].([]HomebrewMagicItem)
	hasLegendary := false
	for _, it := range items {
		if it.Rarity == "legendary" {
			hasLegendary = true
		}
		if it.Rarity == "common" {
			t.Errorf("level 20 pack generated a common item: %+v", it)
		}
	}
	if !hasLegendary {
		t.Errorf("level 20 pack should include a legendary item: %+v", items)
	}
	feats := listed["feats"].([]HomebrewFeat)
	hasEpic := false
	for _, f := range feats {
		if f.Category == "epic_boon" {
			hasEpic = true
		}
	}
	if !hasEpic {
		t.Errorf("level 20 pack should include an epic boon feat: %+v", feats)
	}
	spells := listed["spells"].([]HomebrewSpell)
	for _, sp := range spells {
		if sp.Level > 5 {
			t.Errorf("pack spell level %d exceeds level 5 cap", sp.Level)
		}
	}
	creatures := listed["creatures"].([]HomebrewCreature)
	hasHighCR := false
	for _, c := range creatures {
		if c.CR >= 10 {
			hasHighCR = true
		}
	}
	if !hasHighCR {
		t.Errorf("level 20 pack should include high-CR creatures: %+v", creatures)
	}
	if res.Validation["valid"] != true {
		t.Fatalf("pack validation failed: %+v", res.Validation)
	}

	// Level clamping above 20.
	clamped, err := hb.GeneratePack("clamped-pack", HomebrewPackOptions{Level: 99, Counts: map[string]int{"backgrounds": 0, "items": 0, "armor": 0, "weapons": 0, "feats": 0, "spells": 0, "creatures": 0}})
	if err != nil {
		t.Fatalf("clamped pack: %v", err)
	}
	if clamped.Level != 20 {
		t.Errorf("Level = %d, want 20", clamped.Level)
	}
}

func TestGenerateHomebrewPackErrors(t *testing.T) {
	dir := t.TempDir()
	hb := NewHomebrewService(dir, dice.NewSeeded(303))
	if _, err := hb.GeneratePack("", HomebrewPackOptions{}); err == nil {
		t.Fatal("expected campaign required error")
	}
	if _, err := hb.GeneratePack("bad-count", HomebrewPackOptions{Counts: map[string]int{"items": 51}}); err == nil {
		t.Fatal("expected count range error")
	}
	if _, err := hb.GeneratePack("bad-count", HomebrewPackOptions{Counts: map[string]int{"items": -1}}); err == nil {
		t.Fatal("expected negative count error")
	}

	// Existing invalid provenance must fail pack validation.
	homebrewDir := filepath.Join(dir, "broken-pack", "homebrew")
	if err := os.MkdirAll(homebrewDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(homebrewDir, "feats.json"), []byte(`[{"id":"feat-copy","name":"Copied Feat","category":"general","description":"x","source":"copied-book"}]`), 0644); err != nil {
		t.Fatal(err)
	}
	zeroCounts := map[string]int{"backgrounds": 0, "items": 0, "armor": 0, "weapons": 0, "feats": 0, "spells": 0, "creatures": 0}
	_, err := hb.GeneratePack("broken-pack", HomebrewPackOptions{Counts: zeroCounts})
	if err == nil || !strings.Contains(err.Error(), "validation failed") {
		t.Fatalf("expected validation failure for pre-existing bad provenance, got %v", err)
	}
}
