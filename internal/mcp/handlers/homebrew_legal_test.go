package handlers

import (
	"testing"
)

func TestHomebrewLegalGeneratorsHandlers(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign

	creature := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateCreature(), "generate_creature", map[string]any{
		"campaign": c,
		"name":     "Ember Stalker",
		"cr":       1,
		"type":     "beast",
		"theme":    "fire",
	}))
	if creature["name"] != "Ember Stalker" {
		t.Fatalf("unexpected creature: %+v", creature)
	}
	if creature["source"] != "original-homebrew" {
		t.Fatalf("creature source = %v, want original-homebrew", creature["source"])
	}

	weapon := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateWeapon(), "generate_weapon", map[string]any{
		"campaign":    c,
		"name":        "Cinder Fang",
		"category":    "martial",
		"kind":        "melee",
		"damage_dice": "1d8",
		"damage_type": "slashing",
		"mastery":     "vex",
	}))
	if weapon["name"] != "Cinder Fang" {
		t.Fatalf("unexpected weapon: %+v", weapon)
	}

	bg := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateBackground(), "generate_background", map[string]any{
		"campaign": c,
		"name":     "Lighthouse Keeper",
		"concept":  "a keeper who reads storms",
		"skills":   []any{"insight", "survival"},
	}))
	if bg["name"] != "Lighthouse Keeper" {
		t.Fatalf("unexpected background: %+v", bg)
	}

	armor := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateArmor(), "generate_armor", map[string]any{
		"campaign": c, "category": "medium", "base_ac": float64(14), "theme": "storm",
	}))
	if armor["category"] != "medium" || armor["source"] != "original-homebrew" {
		t.Fatalf("unexpected armor: %+v", armor)
	}
	item := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateMagicItem(), "generate_item", map[string]any{
		"campaign": c, "kind": "ring", "rarity": "rare", "theme": "frost",
	}))
	if item["kind"] != "ring" || item["rarity"] != "rare" {
		t.Fatalf("unexpected item: %+v", item)
	}
	feat := toJSONMap(t, invokePlay(t, f.homebrew.HandleGenerateFeat(), "generate_feat", map[string]any{
		"campaign": c, "category": "general", "theme": "shadow",
	}))
	if feat["category"] != "general" || feat["source"] != "original-homebrew" {
		t.Fatalf("unexpected feat: %+v", feat)
	}

	listed := toJSONMap(t, invokePlay(t, f.homebrew.HandleHomebrewList(), "homebrew_list", map[string]any{
		"campaign": c,
	}))
	for _, key := range []string{"creatures", "weapons", "backgrounds", "armor", "items", "feats"} {
		if _, ok := listed[key]; !ok {
			t.Fatalf("homebrew_list missing %q: %+v", key, listed)
		}
	}
	validate := toJSONMap(t, invokePlay(t, f.homebrew.HandleHomebrewValidate(), "homebrew_validate", map[string]any{
		"campaign": c,
	}))
	if validate["valid"] != true {
		t.Fatalf("generated homebrew should validate cleanly: %+v", validate)
	}
}

func TestHomebrewPackHandler(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign

	out := invokePlay(t, f.homebrew.HandleGenerateHomebrewPack(), "generate_homebrew_pack", map[string]any{
		"campaign": c, "level": float64(5), "tone": "dark horror",
	})
	res := toJSONMap(t, out)
	if res["theme"] != "shadow" {
		t.Fatalf("theme = %v, want shadow", res["theme"])
	}
	if res["validation"].(map[string]any)["valid"] != true {
		t.Fatalf("pack validation not valid: %+v", res["validation"])
	}
	gen, ok := res["generated"].(map[string]any)
	if !ok || gen["backgrounds"] != float64(4) || gen["items"] != float64(3) || gen["creatures"] != float64(2) {
		t.Fatalf("unexpected generated counts: %+v", res["generated"])
	}

	// Second call is idempotent.
	out = invokePlay(t, f.homebrew.HandleGenerateHomebrewPack(), "generate_homebrew_pack", map[string]any{
		"campaign": c, "level": float64(5), "tone": "dark horror",
	})
	res = toJSONMap(t, out)
	for key, value := range res["generated"].(map[string]any) {
		if value != float64(0) {
			t.Fatalf("second pack generated[%s] = %v, want 0", key, value)
		}
	}
}
