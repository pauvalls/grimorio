package handlers

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPlayToolsEconomyProgressionWorldAndMemoryHandlers(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign

	// Character with starting gold so shop transactions can run.
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Aria", "race": "humano", "class": "guerrero", "level": float64(1),
	})

	// item_lookup + shop_buy + shop_sell.
	lookup := toJSONMap(t, invokePlay(t, f.content.HandleItemLookup(), "item_lookup", map[string]any{"query": "Longsword", "kind": "weapon"}))
	count, _ := lookup["count"].(float64)
	if count < 1 {
		t.Fatalf("item_lookup returned no results: %+v", lookup)
	}
	invokePlay(t, f.play.HandleCurrencyApply(), "currency_apply", map[string]any{
		"campaign": c, "name": "Aria", "gp": float64(100),
	})
	buy := toJSONMap(t, invokePlay(t, f.content.HandleShopBuy(), "shop_buy", map[string]any{
		"campaign": c, "name": "Aria", "item": "Longsword", "quantity": float64(1),
	}))
	if buy["total_gp"].(float64) <= 0 {
		t.Fatalf("shop_buy price wrong: %+v", buy)
	}
	sell := toJSONMap(t, invokePlay(t, f.content.HandleShopSell(), "shop_sell", map[string]any{
		"campaign": c, "name": "Aria", "item": "Longsword", "quantity": float64(1),
	}))
	if sell["total_gp"].(float64) != 7.5 {
		t.Fatalf("shop_sell price wrong: %+v", sell)
	}
	loot := toJSONMap(t, invokePlay(t, f.content.HandleLootDistribute(), "loot_distribute", map[string]any{
		"campaign": c, "gp": float64(4), "items": []any{"Grappling Hook"},
	}))
	if loot["recipients"] == nil {
		t.Fatalf("loot_distribute missing recipients: %+v", loot)
	}

	// feat_lookup + feat_select after reaching level 4 (pending ASI).
	feats := toJSONMap(t, invokePlay(t, f.content.HandleFeatLookup(), "feat_lookup", map[string]any{"query": "Sentinel"}))
	if feats["count"].(float64) < 1 {
		t.Fatalf("feat_lookup empty: %+v", feats)
	}
	invokePlay(t, f.play.HandleSheetLevelUp(), "sheet_level_up", map[string]any{
		"campaign": c, "name": "Aria", "target_level": float64(4),
	})
	feat := toJSONMap(t, invokePlay(t, f.play.HandleFeatSelect(), "feat_select", map[string]any{
		"campaign": c, "name": "Aria", "feat": "Sentinel",
	}))
	if feat["feat"] == nil {
		t.Fatalf("feat_select missing feat: %+v", feat)
	}

	// multiclass_add + milestone_level_up.
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Borin", "race": "humano", "class": "guerrero", "level": float64(1),
	})
	mc := toJSONMap(t, invokePlay(t, f.play.HandleMulticlassAdd(), "multiclass_add", map[string]any{
		"campaign": c, "name": "Borin", "class": "mago", "levels": float64(1),
	}))
	if mc["multiclass"] != true {
		t.Fatalf("multiclass_add failed: %+v", mc)
	}
	ms := toJSONMap(t, invokePlay(t, f.play.HandleMilestoneLevelUp(), "milestone_level_up", map[string]any{
		"campaign": c, "name": "Borin", "reason": "story",
	}))
	if ms["results"] == nil {
		t.Fatalf("milestone_level_up missing results: %+v", ms)
	}

	// renown_update.
	renown := toJSONMap(t, invokePlay(t, f.play.HandleRenownUpdate(), "renown_update", map[string]any{
		"campaign": c, "name": "Aria", "faction": "Harbor Guild", "delta": float64(3),
	}))
	if renown["renown"].(float64) != 3 {
		t.Fatalf("renown_update wrong: %+v", renown)
	}

	// time_advance, travel_day, downtime.
	adv := toJSONMap(t, invokePlay(t, f.dmg.HandleTimeAdvance(), "time_advance", map[string]any{
		"campaign": c, "hours": float64(3),
	}))
	if adv["to"] == "" {
		t.Fatalf("time_advance missing to: %+v", adv)
	}
	tr := toJSONMap(t, invokePlay(t, f.dmg.HandleTravelDay(), "travel_day", map[string]any{
		"campaign": c, "terrain": "forest", "pace": "normal", "days": float64(1), "navigator_modifier": float64(10),
	}))
	if tr["miles_per_day"].(float64) != 12 {
		t.Fatalf("travel_day miles wrong: %+v", tr)
	}
	dt := toJSONMap(t, invokePlay(t, f.dmg.HandleDowntime(), "downtime", map[string]any{
		"campaign": c, "name": "Aria", "activity": "working", "days": float64(1),
	}))
	if dt["outcome"] == "" {
		t.Fatalf("downtime missing outcome: %+v", dt)
	}

	// Chase: start, one round, end.
	invokePlay(t, f.dmg.HandleChaseStart(), "chase_start", map[string]any{
		"campaign": c, "quarry": []any{"Aria"}, "pursuers": []any{"Goblin"}, "distance_feet": float64(90), "environment": "wilderness",
	})
	round := toJSONMap(t, invokePlay(t, f.dmg.HandleChaseRound(), "chase_round", map[string]any{
		"campaign": c, "quarry_modifier": float64(0), "pursuer_passive": float64(40),
	}))
	if round["round"] == nil || round["complication"] == nil {
		t.Fatalf("chase_round wrong: %+v", round)
	}
	if round["active"] == true {
		invokePlay(t, f.dmg.HandleChaseEnd(), "chase_end", map[string]any{"campaign": c, "reason": "done"})
	}

	// random_encounter and homebrew_validate.
	enc := toJSONMap(t, invokePlay(t, f.play.HandleRandomEncounter(), "random_encounter", map[string]any{
		"campaign": c, "environment": "forest", "party_levels": []any{float64(1), float64(1)},
	}))
	if enc["difficulty"] == nil {
		t.Fatalf("random_encounter missing difficulty: %+v", enc)
	}
	hb := toJSONMap(t, invokePlay(t, f.homebrew.HandleHomebrewValidate(), "homebrew_validate", map[string]any{"campaign": c}))
	if hb["valid"] != true {
		t.Fatalf("homebrew_validate should be valid for empty homebrew: %+v", hb)
	}

	// lore_reindex and session_summarize.
	invokePlay(t, f.play.HandleLoreReindex(), "lore_reindex", map[string]any{"campaign": c})
	sum := toJSONMap(t, invokePlay(t, f.state.HandleSessionSummarize(), "session_summarize", map[string]any{
		"campaign": c, "apply": false,
	}))
	if sum["summary"] == "" {
		t.Fatalf("session_summarize missing summary: %+v", sum)
	}
}

// Ensure the raw JSON output of new tool handlers decodes cleanly.
func TestNewToolHandlersReturnValidJSON(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	out := invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": f.campaign, "name": "Nia", "race": "elfo", "class": "mago", "level": float64(1),
	})
	if !json.Valid([]byte(out)) {
		t.Fatalf("invalid JSON: %s", out)
	}
	if !strings.Contains(out, "Nia") {
		t.Fatalf("unexpected output: %s", out)
	}
}
