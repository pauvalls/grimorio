package services

import (
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

func setupQualityFixture(t *testing.T, bestiary string) (*playFixture, *MonsterLibrary) {
	t.Helper()
	f := newPlayFixture(t)
	writeBestiaryFile(t, f.dir, testCampaign, bestiary)
	lib := NewMonsterLibrary(f.dir)
	f.combat.SetMonsterLibrary(lib)
	return f, lib
}

func createQualityParty(t *testing.T, f *playFixture) {
	t.Helper()
	charSvc := NewCharacterService(f.chars)
	for _, name := range []string{"Aria", "Borin", "Celia", "Dax"} {
		if _, err := charSvc.CreateCharacter(testCampaign, name, "humano", "guerrero", 1, "sabio", "NG"); err != nil {
			t.Fatalf("CreateCharacter %s: %v", name, err)
		}
	}
	if _, err := f.sheets.UpdateSheet(testCampaign, "Aria", SheetPatch{
		Stats: &domain.Stats{STR: 16, DEX: 12, CON: 14, INT: 10, WIS: 10, CHA: 10},
	}); err != nil {
		t.Fatalf("UpdateSheet Aria: %v", err)
	}
	if _, err := f.sheets.InventoryAdd(testCampaign, "Aria", "Longsword", 1, "weapon", "", 3); err != nil {
		t.Fatalf("InventoryAdd: %v", err)
	}
	if _, err := f.sheets.InventoryEquip(testCampaign, "Aria", "Longsword", true); err != nil {
		t.Fatalf("InventoryEquip: %v", err)
	}
}

func findCombatantByName(list []play.Combatant, name string) *play.Combatant {
	for i := range list {
		if strings.EqualFold(list[i].Name, name) {
			return &list[i]
		}
	}
	return nil
}

func findRowByName(rows []map[string]any, name string) map[string]any {
	for _, row := range rows {
		if strings.EqualFold(row["name"].(string), name) {
			return row
		}
	}
	return nil
}

func TestCombatStartAutofillsBestiaryAndWarnsTrivial(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f)
	specs := []CombatantSpec{
		{Name: "Aria", Kind: "pc"},
		{Name: "Borin", Kind: "pc"},
		{Name: "Celia", Kind: "pc"},
		{Name: "Dax", Kind: "pc"},
		{Name: "Lobo flaco", Kind: "monster"},
	}
	combat, err := f.combat.Start(testCampaign, specs, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	lobo := findCombatantByName(combat.Combatants, "Lobo flaco")
	if lobo == nil {
		t.Fatal("Lobo flaco missing from combat")
	}
	if lobo.AC != 12 || lobo.HPMax != 36 || lobo.HPCurrent != 36 {
		t.Fatalf("autofill AC/HP wrong: ac=%d hp=%d/%d", lobo.AC, lobo.HPCurrent, lobo.HPMax)
	}
	if lobo.CR != 0.25 || lobo.XP != 50 {
		t.Fatalf("autofill CR/XP wrong: cr=%v xp=%d", lobo.CR, lobo.XP)
	}
	if lobo.Speed != "40 ft." || lobo.Source != "bestiary" {
		t.Fatalf("autofill speed/source wrong: %q %q", lobo.Speed, lobo.Source)
	}
	if len(lobo.Actions) == 0 {
		t.Fatal("autofill actions missing")
	}
	mordisco := lobo.Actions[0]
	if mordisco.Name != "Mordisco" || mordisco.AttackBonus != 4 || mordisco.Damage != "1d6+2" || mordisco.DamageType != "piercing" {
		t.Fatalf("autofill action wrong: %+v", mordisco)
	}
	if len(lobo.Traits) == 0 {
		t.Fatal("autofill traits missing")
	}
	if combat.Difficulty != "trivial" {
		t.Fatalf("difficulty = %q, want trivial", combat.Difficulty)
	}
	advice, _ := combat.Balance["advice"].(string)
	if strings.TrimSpace(advice) == "" {
		t.Fatalf("trivial combat should include advice: %+v", combat.Balance)
	}
	suggestions, ok := combat.Balance["suggestions"]
	if !ok || suggestions == nil {
		t.Fatalf("trivial combat should include encounter suggestions: %+v", combat.Balance)
	}
	if opts, ok := suggestions.([]map[string]any); ok && len(opts) == 0 {
		t.Fatal("suggestions slice should not be empty")
	}
}

func TestCombatStartDoesNotOverrideExplicitStats(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f)
	combat, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"},
		{Name: "Lobo flaco", Kind: "monster", HP: 10, HPMax: 12, AC: 15},
	}, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	lobo := findCombatantByName(combat.Combatants, "Lobo flaco")
	if lobo == nil {
		t.Fatal("Lobo missing")
	}
	if lobo.AC != 15 || lobo.HPMax != 12 || lobo.HPCurrent != 10 {
		t.Fatalf("explicit stats overridden: ac=%d hp=%d/%d", lobo.AC, lobo.HPCurrent, lobo.HPMax)
	}
	if len(lobo.Actions) == 0 || lobo.CR != 0.25 {
		t.Fatalf("library metadata should still fill: %+v", lobo)
	}
}

func TestCombatBriefCurrentTurnPCAndMonster(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f)

	combat, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc", Initiative: 30},
		{Name: "Borin", Kind: "pc", Initiative: 9},
		{Name: "Celia", Kind: "pc", Initiative: 8},
		{Name: "Dax", Kind: "pc", Initiative: 7},
		{Name: "Lobo flaco", Kind: "monster", Initiative: 10},
	}, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	brief, err := f.combat.Brief(testCampaign, false)
	if err != nil {
		t.Fatalf("Brief: %v", err)
	}
	if brief["active"] != true {
		t.Fatalf("brief should be active: %+v", brief)
	}
	order, ok := brief["initiative_order"].([]map[string]any)
	if !ok || len(order) != len(combat.Combatants) {
		t.Fatalf("initiative_order wrong: %+v", brief["initiative_order"])
	}
	current, _ := brief["current_turn"].(map[string]any)
	if current == nil || current["kind"] != "pc" || current["name"] != "Aria" {
		t.Fatalf("current_turn should be Aria: %+v", current)
	}
	weapons, _ := current["weapon_attacks"].([]map[string]any)
	if len(weapons) == 0 {
		t.Fatalf("Aria weapon_attacks missing: %+v", current)
	}
	var longsword map[string]any
	for _, w := range weapons {
		if strings.EqualFold(w["name"].(string), "Longsword") {
			longsword = w
			break
		}
	}
	if longsword == nil {
		t.Fatalf("Longsword not listed in weapon_attacks: %+v", weapons)
	}
	if longsword["attack_bonus"] != 5 || longsword["damage_expr"] != "1d8+3" || longsword["damage_type"] != "slashing" {
		t.Fatalf("Longsword derived stats wrong: %+v", longsword)
	}
	reminder, _ := current["actions_reminder"].([]string)
	if len(reminder) == 0 {
		t.Fatalf("actions_reminder missing: %+v", current)
	}
	reminders, _ := brief["reminders"].([]string)
	if len(reminders) == 0 {
		t.Fatalf("brief reminders missing")
	}

	if _, err := f.combat.End(testCampaign, "victory", 0, false, nil); err != nil {
		t.Fatalf("End: %v", err)
	}
	combat, err = f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc", Initiative: 29},
		{Name: "Borin", Kind: "pc", Initiative: 9},
		{Name: "Celia", Kind: "pc", Initiative: 8},
		{Name: "Dax", Kind: "pc", Initiative: 7},
		{Name: "Lobo flaco", Kind: "monster", Initiative: 30},
	}, false)
	if err != nil {
		t.Fatalf("Start 2: %v", err)
	}
	brief, err = f.combat.Brief(testCampaign, false)
	if err != nil {
		t.Fatalf("Brief 2: %v", err)
	}
	current, _ = brief["current_turn"].(map[string]any)
	if current == nil || current["kind"] != "monster" || current["name"] != "Lobo flaco" {
		t.Fatalf("current_turn should be Lobo flaco: %+v", current)
	}
	actions, _ := current["actions"].([]map[string]any)
	foundMordisco := false
	for _, a := range actions {
		if a["name"] == "Mordisco" && a["attack_bonus"] == 4 && a["damage"] == "1d6+2" && a["damage_type"] == "piercing" {
			foundMordisco = true
		}
	}
	if !foundMordisco {
		t.Fatalf("monster current_turn missing Mordisco: %+v", current)
	}
	_ = combat
}

func TestCombatStatusPlayerViewHidesEnemyNumbers(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f)
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"},
		{Name: "Borin", Kind: "pc"},
		{Name: "Celia", Kind: "pc"},
		{Name: "Dax", Kind: "pc"},
		{Name: "Lobo flaco", Kind: "monster"},
	}, false); err != nil {
		t.Fatalf("Start: %v", err)
	}
	dm, err := f.combat.Status(testCampaign, false)
	if err != nil {
		t.Fatalf("Status DM: %v", err)
	}
	dmRows := dm["combatants"].([]map[string]any)
	loboDM := findRowByName(dmRows, "Lobo flaco")
	if loboDM == nil || loboDM["hp_current"] != 36 || loboDM["ac"] != 12 {
		t.Fatalf("DM row should expose exact values: %+v", loboDM)
	}
	if _, ok := dm["order"]; !ok {
		t.Fatalf("DM status missing order: %+v", dm)
	}
	if dm["difficulty"] != "trivial" {
		t.Fatalf("DM status difficulty = %v", dm["difficulty"])
	}

	player, err := f.combat.Status(testCampaign, true)
	if err != nil {
		t.Fatalf("Status player: %v", err)
	}
	playerRows := player["combatants"].([]map[string]any)
	loboPlayer := findRowByName(playerRows, "Lobo flaco")
	if loboPlayer == nil {
		t.Fatal("player row for Lobo missing")
	}
	if _, exists := loboPlayer["hp_current"]; exists {
		t.Fatalf("player view leaked exact hp_current: %+v", loboPlayer)
	}
	if _, exists := loboPlayer["ac"]; exists {
		t.Fatalf("player view leaked exact ac: %+v", loboPlayer)
	}
	if loboPlayer["hp"] != "unhurt" {
		t.Fatalf("player view hp band = %v, want unhurt", loboPlayer["hp"])
	}
}

func TestBuildEncounterMediumOptionsAndFallback(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock+"\n"+testPeajeroBlock+"\n"+testPerroBlock)
	res, err := f.combat.BuildEncounter(testCampaign, EncounterBuildOptions{
		PartyLevels: []int{1, 1, 1, 1}, Target: "medium",
	})
	if err != nil {
		t.Fatalf("BuildEncounter: %v", err)
	}
	options, ok := res["options"].([]map[string]any)
	if !ok {
		t.Fatalf("options wrong type: %+v", res)
	}
	mediumCount := 0
	for _, opt := range options {
		if opt["difficulty"] == "medium" && opt["verdict"] == "balanced" {
			mediumCount++
		}
	}
	if mediumCount < 2 {
		t.Fatalf("expected >=2 medium options, got %d: %+v", mediumCount, options)
	}
	if res["target_difficulty"] != "medium" || res["party_size"] != 4 {
		t.Fatalf("metadata wrong: %+v", res)
	}

	// Fallback: only Lobo flaco available, no exact medium composition.
	f2, _ := setupQualityFixture(t, testLoboBlock)
	res2, err := f2.combat.BuildEncounter(testCampaign, EncounterBuildOptions{
		PartyLevels: []int{1, 1, 1, 1}, Target: "medium", Options: 2,
	})
	if err != nil {
		t.Fatalf("BuildEncounter fallback: %v", err)
	}
	options2 := res2["options"].([]map[string]any)
	if len(options2) == 0 {
		t.Fatal("fallback returned no options")
	}
	first := options2[0]
	if first["verdict"] != "closest" || first["difficulty"] != "hard" || first["monster_count"] != 3 {
		t.Fatalf("fallback best option wrong: %+v", first)
	}
	if res2["exact_match"] != false {
		t.Fatalf("fallback exact_match should be false: %+v", res2)
	}
}

func TestPacingTracksCombatsAndGameMode(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock+"\n"+testPeajeroBlock+"\n"+testPerroBlock)
	createQualityParty(t, f)
	if _, err := f.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.SessionNum = 1
		return nil
	}); err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	partySpecs := func() []CombatantSpec {
		return []CombatantSpec{
			{Name: "Aria", Kind: "pc"}, {Name: "Borin", Kind: "pc"},
			{Name: "Celia", Kind: "pc"}, {Name: "Dax", Kind: "pc"},
			{Name: "Lobo flaco", Kind: "monster"},
		}
	}
	if _, err := f.combat.Start(testCampaign, partySpecs(), false); err != nil {
		t.Fatalf("Start: %v", err)
	}
	events, err := f.store.QueryEvents(testCampaign, play.EventFilter{Kind: "combat_start"})
	if err != nil {
		t.Fatalf("QueryEvents: %v", err)
	}
	if len(events) == 0 || events[len(events)-1].SessionNum != 1 {
		t.Fatalf("combat_start should inherit SessionNum 1: %+v", events)
	}
	if _, err := f.combat.End(testCampaign, "victory", 50, false, nil); err != nil {
		t.Fatalf("End: %v", err)
	}
	pacing, err := f.combat.Pacing(testCampaign, "tactical")
	if err != nil {
		t.Fatalf("Pacing: %v", err)
	}
	if pacing["game_mode"] != "tactical" || pacing["status"] != "below_quota" || pacing["combat_count"] != 1 {
		t.Fatalf("pacing after 1 combat wrong: %+v", pacing)
	}
	if pacing["remaining_min"] != 2 {
		t.Fatalf("remaining_min = %v, want 2", pacing["remaining_min"])
	}
	if target, ok := pacing["target"].(map[string]int); !ok || target["min"] != 3 || target["max"] != 5 {
		t.Fatalf("tactical target wrong: %+v", pacing["target"])
	}
	if qw, _ := pacing["quality_warning"].(string); qw == "" {
		t.Fatalf("trivial combat should trigger quality_warning: %+v", pacing)
	}

	for i := 0; i < 2; i++ {
		if _, err := f.combat.Start(testCampaign, partySpecs(), false); err != nil {
			t.Fatalf("Start extra %d: %v", i, err)
		}
		if _, err := f.combat.End(testCampaign, "victory", 50, false, nil); err != nil {
			t.Fatalf("End extra %d: %v", i, err)
		}
	}
	pacing, err = f.combat.Pacing(testCampaign, "")
	if err != nil {
		t.Fatalf("Pacing 3: %v", err)
	}
	if pacing["status"] != "on_track" || pacing["combat_count"] != 3 || pacing["remaining_min"] != 0 || pacing["remaining_max"] != 2 {
		t.Fatalf("pacing after 3 combats wrong: %+v", pacing)
	}

	pacing, err = f.combat.Pacing(testCampaign, "narrative")
	if err != nil {
		t.Fatalf("Pacing narrative: %v", err)
	}
	if pacing["game_mode"] != "narrative" || pacing["target_min"] != 1 || pacing["target_max"] != 2 || pacing["status"] != "over_quota" {
		t.Fatalf("narrative pacing wrong: %+v", pacing)
	}

	// Fresh session with one combat is on track for narrative (target 1-2).
	f2, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f2)
	if _, err := f2.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.SessionNum = 1
		return nil
	}); err != nil {
		t.Fatalf("UpdateState 2: %v", err)
	}
	if _, err := f2.combat.Start(testCampaign, partySpecs(), false); err != nil {
		t.Fatalf("Start 2: %v", err)
	}
	if _, err := f2.combat.End(testCampaign, "victory", 50, false, nil); err != nil {
		t.Fatalf("End 2: %v", err)
	}
	pacing2, err := f2.combat.Pacing(testCampaign, "narrative")
	if err != nil {
		t.Fatalf("Pacing 2: %v", err)
	}
	if pacing2["status"] != "on_track" || pacing2["combat_count"] != 1 || pacing2["target_min"] != 1 || pacing2["target_max"] != 2 {
		t.Fatalf("narrative one-combat pacing wrong: %+v", pacing2)
	}
}

func TestSessionBriefingIncludesGameModeAndPacing(t *testing.T) {
	f, _ := setupQualityFixture(t, testLoboBlock)
	createQualityParty(t, f)
	if _, err := f.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.SessionNum = 1
		st.GameMode = "tactical"
		return nil
	}); err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	stateSvc := NewStateService(f.dir, f.chars, f.canon, f.state, f.store, f.sheets)
	brief, err := stateSvc.SessionBriefing(testCampaign)
	if err != nil {
		t.Fatalf("SessionBriefing: %v", err)
	}
	if brief["game_mode"] != "tactical" {
		t.Fatalf("briefing game_mode = %v", brief["game_mode"])
	}
	pacing, ok := brief["pacing"].(map[string]any)
	if !ok || pacing["game_mode"] != "tactical" || pacing["status"] != "below_quota" || pacing["target_min"] != 3 || pacing["target_max"] != 5 {
		t.Fatalf("briefing pacing wrong: %+v", brief["pacing"])
	}
	text, _ := brief["briefing"].(string)
	if !strings.Contains(text, "Game mode: tactical") || !strings.Contains(text, "target 3-5") {
		t.Fatalf("briefing text missing game mode line:\n%s", text)
	}
}
