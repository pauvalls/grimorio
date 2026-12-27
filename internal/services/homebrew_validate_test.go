package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/dice"
)

func TestHomebrewValidateDetectsImbalancesAndGaps(t *testing.T) {
	dir := t.TempDir()
	campaign := "validate-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(3))
	homebrewDir := filepath.Join(dir, campaign, "homebrew")
	if err := os.MkdirAll(homebrewDir, 0755); err != nil {
		t.Fatal(err)
	}
	spells := []HomebrewSpell{
		{ID: "hb-ok", Name: "Balanced Bolt", Level: 1, School: "Evocation", Description: "Hurl a bolt dealing 2d10 fire damage on a hit.", Source: "homebrew"},
		{ID: "hb-bad", Name: "Overloaded Spark", Level: 1, School: "Evocation", Description: "Deals 9d10 fire damage in a burst.", Source: "homebrew"},
		{ID: "hb-empty", Name: "", Level: 12, School: "Evocation", Description: "", Source: "homebrew"},
	}
	spellData, _ := json.Marshal(spells)
	if err := os.WriteFile(filepath.Join(homebrewDir, "spells.json"), spellData, 0644); err != nil {
		t.Fatal(err)
	}
	classes := []HomebrewClass{
		{Name: "Broken Blade", HitDie: 4, SubclassName: "", Magic: "none"},
	}
	classData, _ := json.Marshal(classes)
	if err := os.WriteFile(filepath.Join(homebrewDir, "classes.json"), classData, 0644); err != nil {
		t.Fatal(err)
	}
	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res["valid"] != false {
		t.Fatalf("expected invalid homebrew: %+v", res)
	}
	issues, _ := res["issues"].([]string)
	if len(issues) < 4 {
		t.Fatalf("expected multiple issues, got %v", issues)
	}
	joined := ""
	for _, i := range issues {
		joined += i + "\n"
	}
	for _, want := range []string{"invalid level", "empty description", "deviates from design level 1 baseline", "invalid hit die", "no subclass", "no feature at level 1"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("issues missing %q: %s", want, joined)
		}
	}
}
