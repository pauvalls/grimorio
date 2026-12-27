package services

import (
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

func TestGenerateArmorCatalog(t *testing.T) {
	dir := t.TempDir()
	campaign := "armor-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(17))

	cases := []struct {
		category string
		baseAC   int
	}{
		{"light", 12},
		{"medium", 14},
		{"heavy", 16},
		{"shield", 2},
	}
	for _, tc := range cases {
		armor, err := hb.GenerateArmor(campaign, ArmorGenOptions{Category: tc.category, BaseAC: tc.baseAC, Theme: "storm", Concept: "guardian plate"})
		if err != nil {
			t.Fatalf("GenerateArmor(%s): %v", tc.category, err)
		}
		if armor.Category != tc.category || armor.BaseAC != tc.baseAC {
			t.Fatalf("unexpected armor: %+v", armor)
		}
		if armor.Source != compliance.HomebrewSource || armor.License != compliance.HomebrewLicense {
			t.Fatalf("provenance missing: %+v", armor)
		}
		if armor.ACString == "" || armor.Description == "" {
			t.Fatalf("missing text: %+v", armor)
		}
		if hasComplianceViolation(armor.Name) || hasComplianceViolation(armor.Description) {
			t.Fatalf("generated armor violates compliance: %+v", armor)
		}
	}
	if _, err := hb.GenerateArmor(campaign, ArmorGenOptions{Category: "light", BaseAC: 18}); err == nil {
		t.Fatal("expected base AC out of range error")
	}
	if _, err := hb.GenerateArmor(campaign, ArmorGenOptions{Category: "exotic"}); err == nil {
		t.Fatal("expected invalid category error")
	}
	if _, err := hb.GenerateArmor(campaign, ArmorGenOptions{Name: testProtectedTerms[0].Term}); err == nil {
		t.Fatal("expected compliance name rejection")
	}
	if _, err := hb.GenerateArmor(campaign, ArmorGenOptions{Name: rules5e.Armors()[0].Name}); err == nil {
		t.Fatal("expected SRD armor name collision rejection")
	}
	listed, err := hb.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["armor_count"] != 4 {
		t.Fatalf("armor_count = %v, want 4", listed["armor_count"])
	}
	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res["valid"] != true {
		t.Fatalf("clean armor set failed validation: %+v", res)
	}
}

func TestGenerateMagicItemCatalog(t *testing.T) {
	dir := t.TempDir()
	campaign := "item-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(23))

	for _, rarity := range []string{"common", "uncommon", "rare", "very rare", "legendary"} {
		item, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Kind: "wand", Rarity: rarity, Theme: "frost", Effect: "It glows softly near cold springs."})
		if err != nil {
			t.Fatalf("GenerateMagicItem(%s): %v", rarity, err)
		}
		if item.Rarity != rarity || item.Kind != "wand" {
			t.Fatalf("unexpected item: %+v", item)
		}
		if item.Source != compliance.HomebrewSource {
			t.Fatalf("provenance missing: %+v", item)
		}
		if hasComplianceViolation(item.Name) || hasComplianceViolation(item.Description) {
			t.Fatalf("generated item violates compliance: %+v", item)
		}
	}
	potion, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Kind: "potion", Rarity: "common", Theme: "divine"})
	if err != nil {
		t.Fatalf("GenerateMagicItem potion: %v", err)
	}
	if potion.RequiresAttunement {
		t.Fatalf("potion should not require attunement: %+v", potion)
	}
	if _, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Rarity: "mythic"}); err == nil {
		t.Fatal("expected invalid rarity error")
	}
	if _, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Kind: "artifact"}); err == nil {
		t.Fatal("expected invalid kind error")
	}
	if _, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Name: testProtectedTerms[1].Term}); err == nil {
		t.Fatal("expected compliance name rejection")
	}
	if _, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Name: rules5e.MagicItems()[0].Name}); err == nil {
		t.Fatal("expected SRD item collision rejection")
	}
	listed, err := hb.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["item_count"] != 6 {
		t.Fatalf("item_count = %v, want 6", listed["item_count"])
	}
	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res["valid"] != true {
		t.Fatalf("clean magic item set failed validation: %+v", res)
	}
}

func TestGenerateFeatCatalog(t *testing.T) {
	dir := t.TempDir()
	campaign := "feat-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(31))

	cases := []struct {
		category string
		prereq   string
	}{
		{"origin", ""},
		{"general", "Level 4+"},
		{"fighting_style", "Fighting Style feature"},
		{"epic_boon", "Level 19+"},
	}
	for _, tc := range cases {
		feat, err := hb.GenerateFeat(campaign, FeatGenOptions{Category: tc.category, Theme: "shadow", Concept: "silent hunter"})
		if err != nil {
			t.Fatalf("GenerateFeat(%s): %v", tc.category, err)
		}
		if feat.Category != tc.category || feat.Prerequisite != tc.prereq {
			t.Fatalf("unexpected feat: %+v", feat)
		}
		if feat.Source != compliance.HomebrewSource || feat.Description == "" {
			t.Fatalf("incomplete feat: %+v", feat)
		}
		if hasComplianceViolation(feat.Name) || hasComplianceViolation(feat.Description) {
			t.Fatalf("generated feat violates compliance: %+v", feat)
		}
	}
	if _, err := hb.GenerateFeat(campaign, FeatGenOptions{Category: "mythic"}); err == nil {
		t.Fatal("expected invalid category error")
	}
	if _, err := hb.GenerateFeat(campaign, FeatGenOptions{Name: testProtectedTerms[0].Term}); err == nil {
		t.Fatal("expected compliance name rejection")
	}
	if _, err := hb.GenerateFeat(campaign, FeatGenOptions{Name: rules5e.Feats()[0].Name}); err == nil {
		t.Fatal("expected SRD feat collision rejection")
	}
	listed, err := hb.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["feat_count"] != 4 {
		t.Fatalf("feat_count = %v, want 4", listed["feat_count"])
	}
	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res["valid"] != true {
		t.Fatalf("clean feat set failed validation: %+v", res)
	}
}

func TestHomebrewCatalogValidationCatchesTampering(t *testing.T) {
	dir := t.TempDir()
	campaign := "tamper-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(41))
	if _, err := hb.GenerateArmor(campaign, ArmorGenOptions{Category: "heavy", BaseAC: 16, Theme: "fire"}); err != nil {
		t.Fatal(err)
	}
	if _, err := hb.GenerateMagicItem(campaign, MagicItemGenOptions{Kind: "ring", Rarity: "rare", Theme: "arcane"}); err != nil {
		t.Fatal(err)
	}
	if _, err := hb.GenerateFeat(campaign, FeatGenOptions{Category: "general", Theme: "nature"}); err != nil {
		t.Fatal(err)
	}

	armor, _ := hb.loadArmor(campaign)
	armor[0].BaseAC = 25
	armor[0].Description += " " + testProtectedTerms[0].Term
	if err := hb.saveArmor(campaign, armor); err != nil {
		t.Fatal(err)
	}
	items, _ := hb.loadMagicItems(campaign)
	items[0].Bonus = 5
	items[0].Source = "copied-book"
	if err := hb.saveMagicItems(campaign, items); err != nil {
		t.Fatal(err)
	}
	feats, _ := hb.loadFeats(campaign)
	feats[0].Description = ""
	feats[0].Source = "copied-book"
	if err := hb.saveFeats(campaign, feats); err != nil {
		t.Fatal(err)
	}

	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatal(err)
	}
	if res["valid"] != false {
		t.Fatalf("expected invalid result: %+v", res)
	}
	issues, _ := res["issues"].([]string)
	joined := stringsJoin(issues)
	for _, want := range []string{"base AC", "compliance", "bonus", "non-original source", "empty description", "armor_checked", "items_checked", "feats_checked"} {
		if want == "armor_checked" || want == "items_checked" || want == "feats_checked" {
			if res[want] != 1 {
				t.Fatalf("%s = %v, want 1", want, res[want])
			}
			continue
		}
		if !stringsContains(joined, want) {
			t.Fatalf("issues missing %q: %s", want, joined)
		}
	}
}

func stringsJoin(list []string) string {
	out := ""
	for _, s := range list {
		out += s + "\n"
	}
	return out
}

func stringsContains(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) && stringsIndex(haystack, needle) >= 0
}

func stringsIndex(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
