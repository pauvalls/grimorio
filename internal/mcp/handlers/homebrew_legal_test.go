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

	listed := toJSONMap(t, invokePlay(t, f.homebrew.HandleHomebrewList(), "homebrew_list", map[string]any{
		"campaign": c,
	}))
	for _, key := range []string{"creatures", "weapons", "backgrounds"} {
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
