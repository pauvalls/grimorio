package handlers

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

type playHandlerFixture struct {
	play       *PlayHandlers
	charLore   *CharacterLoreHandlers
	session    *SessionToolsHandlers
	state      *StateHandlers
	expr       *ExpressionHandlers
	dmg        *OptionalRulesHandlers
	homebrew   *HomebrewHandlers
	spell      *SpellHandlers
	content    *ContentHandlers
	knowledge  *services.KnowledgeService
	continuity *services.ContinuityService
	campaign   string
	dir        string
}

func setupPlayHandlerFixture(t *testing.T) *playHandlerFixture {
	t.Helper()
	dir := t.TempDir()
	charRepo := repository.NewMemoryCharacterRepository()
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	store := play.NewStore(dir)
	stateSvc := services.NewNarrativeStateService(stateRepo, canonRepo)
	stateSvc.SetCharacterRepository(charRepo)
	roller := dice.NewSeeded(99)
	sheets := services.NewSheetService(charRepo, store, roller)
	combat := services.NewCombatService(store, sheets, roller)
	lore := services.NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	profile := services.NewProfileService(dir)
	playH := NewPlayHandlers(sheets, combat, lore, profile, store, roller)
	playH.SetMonsterLibrary(services.NewMonsterLibrary(dir))
	charLore := NewCharacterLoreHandlers(services.NewCharacterLoreService(charRepo, canonRepo, stateSvc, store))
	checkpoints := repository.NewMemoryCheckpointRepository()
	audit := repository.NewMemoryAuditLogRepository()
	canonSvc := services.NewCanonService(canonRepo, stateRepo, checkpoints)
	session := NewSessionToolsHandlers(checkpoints, audit, canonSvc)
	stateService := services.NewStateService(dir, charRepo, canonRepo, stateSvc, store, sheets)
	stateHandlers := NewStateHandlers(stateService)
	expressionService := services.NewExpressionService(lore, profile, store, charRepo)
	expressionHandlers := NewExpressionHandlers(expressionService)
	knowledgeService := services.NewKnowledgeService(dir, lore, expressionService)
	continuityService := services.NewContinuityService(dir, lore, knowledgeService)
	lore.SetKnowledgeService(knowledgeService)
	stateService.SetKnowledgeService(knowledgeService)
	stateService.SetContinuityService(continuityService)
	playH.SetKnowledgeService(knowledgeService)
	playH.SetContinuityService(continuityService)
	rulesSvc := services.NewRulesService()
	optionalService := services.NewOptionalRulesService(roller, store, sheets)
	optionalService.SetKnowledgeService(knowledgeService)
	optionalHandlers := NewOptionalRulesHandlers(optionalService, rulesSvc)
	homebrewService := services.NewHomebrewService(dir, roller)
	homebrewService.LoadAll()
	homebrewHandlers := NewHomebrewHandlers(homebrewService, rulesSvc)
	spellService := services.NewSpellService(sheets, combat, store, roller)
	spellHandlers := NewSpellHandlers(spellService, homebrewService)
	contentHandlers := NewContentHandlers(services.NewEquipmentService(sheets, store))

	campaign := "play-campaign"
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaign,
		Entities: []domain.CanonEntity{{
			ID: "npc-vane", Name: "Julian Vane", Type: domain.EntityTypeNPC,
			Role: "councilor", CanonState: domain.EntityStateAlive, Connections: []string{},
			Motivation: "Protect the harbor", Secret: "He owes the smugglers a debt",
		}},
	}
	if err := canonRepo.Save(campaign, doc); err != nil {
		t.Fatal(err)
	}
	return &playHandlerFixture{play: playH, charLore: charLore, session: session, state: stateHandlers, expr: expressionHandlers, dmg: optionalHandlers, homebrew: homebrewHandlers, spell: spellHandlers, content: contentHandlers, knowledge: knowledgeService, continuity: continuityService, campaign: campaign, dir: dir}
}

func invokePlay(t *testing.T, h server.ToolHandlerFunc, name string, args map[string]any) string {
	t.Helper()
	res, err := h(context.Background(), newToolRequest(name, args))
	if err != nil {
		t.Fatalf("%s returned error: %v", name, err)
	}
	if res == nil {
		t.Fatalf("%s returned nil result", name)
	}
	if res.IsError {
		t.Fatalf("%s returned tool error: %v", name, res.Content)
	}
	if len(res.Content) == 0 {
		return ""
	}
	if tc, ok := res.Content[0].(mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

func TestPlayToolsCharacterCreationAndSheet(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign

	created := invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(2),
		"background": "sabio", "alignment": "NG", "concept": "Aspiring rune-smith",
		"backstory": "Raised in the floating library", "secret": "Lost heir of House Vane",
		"goal": "Restore the Arkanum core",
		"relationships": []any{
			map[string]any{"npc": "Julian Vane", "type": "romance", "strength": float64(3), "notes": "childhood promise"},
		},
	})
	for _, want := range []string{"fact-pc-lyra", "evt-pc-lyra-joined", "romance", "Lost heir of House Vane", "Restore the Arkanum core"} {
		if !strings.Contains(created, want) {
			t.Fatalf("create_character_lore output missing %q:\n%s", want, created)
		}
	}

	leveled := invokePlay(t, f.play.HandleSheetLevelUp(), "sheet_level_up", map[string]any{
		"campaign": c, "name": "Lyra", "target_level": float64(3),
	})
	if !strings.Contains(leveled, "spells_gained") && !strings.Contains(leveled, "SpellsGained") {
		t.Fatalf("sheet_level_up did not report granted spells:\n%s", leveled)
	}
	if !strings.Contains(leveled, "features_gained") && !strings.Contains(leveled, "FeaturesGained") {
		t.Fatalf("sheet_level_up did not report granted features:\n%s", leveled)
	}

	sheet := invokePlay(t, f.play.HandleSheetGet(), "sheet_get", map[string]any{"campaign": c, "name": "Lyra"})
	for _, want := range []string{"spell_slots", "spells", "hit_dice", "saving_throws"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("sheet_get missing %q:\n%s", want, sheet)
		}
	}

	inv := invokePlay(t, f.play.HandleInventory("add"), "inventory_add", map[string]any{
		"campaign": c, "name": "Lyra", "item": "Potion of Healing", "quantity": float64(2), "type": "consumable",
	})
	if !strings.Contains(inv, "Potion of Healing") {
		t.Fatalf("inventory_add output unexpected:\n%s", inv)
	}
	invokePlay(t, f.play.HandleInventory("remove"), "inventory_remove", map[string]any{"campaign": c, "name": "Lyra", "item": "Potion of Healing", "quantity": float64(1)})
	cur := invokePlay(t, f.play.HandleCurrencyApply(), "currency_apply", map[string]any{"campaign": c, "name": "Lyra", "gp": float64(15)})
	if !strings.Contains(cur, "\"gp\": 15") {
		t.Fatalf("currency_apply output unexpected:\n%s", cur)
	}
	invokePlay(t, f.play.HandleSpellSlot(false), "spell_slot_use", map[string]any{"campaign": c, "name": "Lyra", "spell_level": float64(1)})
	rested := invokePlay(t, f.play.HandleSheetRest(), "sheet_rest", map[string]any{"campaign": c, "name": "Lyra", "kind": "long"})
	if !strings.Contains(rested, "long rest") {
		t.Fatalf("sheet_rest output unexpected:\n%s", rested)
	}
	valid := invokePlay(t, f.play.HandleSheetValidate(), "sheet_validate", map[string]any{"campaign": c, "name": "Lyra"})
	if !strings.Contains(valid, "\"valid\": true") {
		t.Fatalf("sheet_validate expected valid=true:\n%s", valid)
	}
}

func TestPlayToolsDiceAndCombat(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(2),
		"background": "sabio", "alignment": "NG",
	})

	roll := invokePlay(t, f.play.HandleDiceRoll(), "dice_roll", map[string]any{
		"expression": "2d6+3", "campaign": c, "reason": "test roll", "seed": float64(3),
	})
	if !strings.Contains(roll, "\"total\"") {
		t.Fatalf("dice_roll output unexpected:\n%s", roll)
	}
	hist := invokePlay(t, f.play.HandleRollHistory(), "roll_history", map[string]any{"campaign": c})
	if !strings.Contains(hist, "2d6+3") {
		t.Fatalf("roll_history missing journaled roll:\n%s", hist)
	}

	check := invokePlay(t, f.play.HandleCheckResolve(), "check_resolve", map[string]any{
		"campaign": c, "actor": "Lyra", "skill": "arcana", "dc": float64(10), "seed": float64(5),
	})
	if !strings.Contains(check, "arcana") || !strings.Contains(check, "success") {
		t.Fatalf("check_resolve output unexpected:\n%s", check)
	}

	combat := invokePlay(t, f.play.HandleCombatStart(), "combat_start", map[string]any{
		"campaign": c,
		"combatants": []any{
			map[string]any{"name": "Lyra", "kind": "pc"},
			map[string]any{"name": "Goblin", "kind": "monster", "hp": float64(7), "hp_max": float64(7), "ac": float64(13), "initiative": float64(1)},
		},
	})
	if !strings.Contains(combat, "Goblin") || !strings.Contains(combat, "order") && !strings.Contains(combat, "combatants") {
		t.Fatalf("combat_start output unexpected:\n%s", combat)
	}
	next := invokePlay(t, f.play.HandleCombatTurnNext(), "combat_turn_next", map[string]any{"campaign": c})
	if !strings.Contains(next, "turn_index") {
		t.Fatalf("combat_turn_next output unexpected:\n%s", next)
	}
	attack := invokePlay(t, f.play.HandleAttackResolve(), "attack_resolve", map[string]any{
		"campaign": c, "attacker": "Lyra", "target": "Goblin", "apply": true,
		"damage_expr": "1d8+3", "damage_type": "fire", "seed": float64(5), "ac": float64(13),
	})
	if !strings.Contains(attack, "\"hit\"") {
		t.Fatalf("attack_resolve output unexpected:\n%s", attack)
	}
	status := invokePlay(t, f.play.HandleCombatStatus(), "combat_status", map[string]any{"campaign": c, "player": true})
	if !strings.Contains(status, "Goblin") {
		t.Fatalf("combat_status missing goblin:\n%s", status)
	}
	dmg := invokePlay(t, f.play.HandleCombatDamage(), "combat_damage", map[string]any{"campaign": c, "target": "Lyra", "amount": float64(3), "damage_type": "piercing"})
	if !strings.Contains(dmg, "notes") {
		t.Fatalf("combat_damage output unexpected:\n%s", dmg)
	}
	end := invokePlay(t, f.play.HandleCombatEnd(), "combat_end", map[string]any{
		"campaign": c, "outcome": "victory", "xp": float64(100), "loot": []any{"short sword"},
	})
	if !strings.Contains(end, "xp_results") {
		t.Fatalf("combat_end output unexpected:\n%s", end)
	}
}

func TestPlayToolsLoreNPCAndProfile(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(2),
		"background": "sabio", "alignment": "NG",
	})

	rel := invokePlay(t, f.play.HandleRelationshipUpdate(), "relationship_update", map[string]any{
		"campaign": c, "character": "Lyra", "npc": "Julian Vane", "type": "romance", "delta": float64(2), "notes": "trusts him",
	})
	if !strings.Contains(rel, "romance") {
		t.Fatalf("relationship_update output unexpected:\n%s", rel)
	}
	rels := invokePlay(t, f.play.HandleRelationshipList(), "relationship_list", map[string]any{"campaign": c, "npc": "npc-vane"})
	if !strings.Contains(rels, "romance") {
		t.Fatalf("relationship_list output unexpected:\n%s", rels)
	}

	dead := invokePlay(t, f.play.HandleNpcSetState(), "npc_set_state", map[string]any{
		"campaign": c, "npc": "Julian Vane", "status": "dead", "reason": "fell from the tower",
	})
	if !strings.Contains(dead, "permanent_death") {
		t.Fatalf("npc_set_state output unexpected:\n%s", dead)
	}
	// Revive without force must fail.
	res, err := f.play.HandleNpcSetState()(context.Background(), newToolRequest("npc_set_state", map[string]any{
		"campaign": c, "npc": "Julian Vane", "status": "alive",
	}))
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected tool error reviving permanent-dead NPC, got res=%+v err=%v", res, err)
	}
	npc := invokePlay(t, f.play.HandleNpcGet(), "npc_get", map[string]any{"campaign": c, "npc": "Julian Vane"})
	if !strings.Contains(npc, "\"permanent_death\": true") || !strings.Contains(npc, "romance") {
		t.Fatalf("npc_get output unexpected:\n%s", npc)
	}
	check := invokePlay(t, f.play.HandleCanonCheck(), "canon_check", map[string]any{
		"campaign": c, "claim": "Julian Vane greets you at the docks",
	})
	if !strings.Contains(check, "contradicts") {
		t.Fatalf("canon_check should contradict:\n%s", check)
	}
	forceRevive := invokePlay(t, f.play.HandleNpcSetState(), "npc_set_state", map[string]any{
		"campaign": c, "npc": "Julian Vane", "status": "alive", "reason": "divine intervention", "force": true,
	})
	if !strings.Contains(forceRevive, "\"state\": \"alive\"") {
		t.Fatalf("forced revive output unexpected:\n%s", forceRevive)
	}

	decision := invokePlay(t, f.play.HandleRecordDecision(), "record_decision", map[string]any{
		"campaign": c, "description": "Spare the prisoner", "choice": "Spared", "scope": "chapter",
	})
	if !strings.Contains(decision, "Spare the prisoner") {
		t.Fatalf("record_decision output unexpected:\n%s", decision)
	}
	clue := invokePlay(t, f.play.HandleRevealClue(), "reveal_clue", map[string]any{
		"campaign": c, "clue_id": "clue-1", "description": "The sigil opens the west door", "source_act": "act-1", "critical": true,
	})
	if !strings.Contains(clue, "clue-1") {
		t.Fatalf("reveal_clue output unexpected:\n%s", clue)
	}
	lookup := invokePlay(t, f.play.HandleLoreLookup(), "lore_lookup", map[string]any{"campaign": c, "query": "Vane"})
	if !strings.Contains(lookup, "Julian Vane") {
		t.Fatalf("lore_lookup output unexpected:\n%s", lookup)
	}
	recap := invokePlay(t, f.play.HandleRecap(), "recap", map[string]any{"campaign": c, "sessions": float64(1)})
	if !strings.Contains(recap, "Spare the prisoner") {
		t.Fatalf("recap should include decision:\n%s", recap)
	}

	invokePlay(t, f.play.HandleLiveStatePatch(), "live_state_patch", map[string]any{
		"campaign": c, "location": "The Sunken Gate", "focus": "Find the key", "clock_name": "Doom", "clock_value": float64(2), "clock_max": float64(6),
	})
	live := invokePlay(t, f.play.HandleLiveStateGet(), "live_state_get", map[string]any{"campaign": c})
	if !strings.Contains(live, "The Sunken Gate") || !strings.Contains(live, "Doom") {
		t.Fatalf("live_state_get output unexpected:\n%s", live)
	}
	journal := invokePlay(t, f.play.HandleJournalQuery(), "journal_query", map[string]any{"campaign": c, "kind": "decision"})
	if !strings.Contains(journal, "decision") {
		t.Fatalf("journal_query output unexpected:\n%s", journal)
	}

	profile := invokePlay(t, f.play.HandleProfileSet(), "dm_profile_set", map[string]any{
		"campaign": c, "tone": "grim", "paused": true, "pause_reason": "x-card", "safety_lines": []any{"graphic torture"},
	})
	if !strings.Contains(profile, "grim") || !strings.Contains(profile, "\"safety_paused\": true") {
		t.Fatalf("dm_profile_set output unexpected:\n%s", profile)
	}
	got := invokePlay(t, f.play.HandleProfileGet(), "dm_profile_get", map[string]any{"campaign": c})
	if !strings.Contains(got, "x-card") {
		t.Fatalf("dm_profile_get output unexpected:\n%s", got)
	}

	invokePlay(t, f.session.HandleListCheckpoints(), "list_checkpoints", map[string]any{"campaign": c})
	invokePlay(t, f.session.HandleGetAuditLog(), "get_audit_log", map[string]any{"campaign": c})
}

func TestPlayToolsPartyVoice(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(1),
		"background": "sabio", "alignment": "NG", "goal": "Open the Arkanum vault",
	})
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Raika", "race": "humano", "class": "druida", "level": float64(1),
		"background": "acolito", "alignment": "N", "goal": "Cure her poisoned valley",
		"hook": "Her village water is cursed",
	})
	invokePlay(t, f.play.HandleLiveStatePatch(), "live_state_patch", map[string]any{
		"campaign": c, "focus": "Lyra", "goal": "Cross the ford before dark", "game_mode": "tactical",
	})
	out := invokePlay(t, f.expr.HandlePartyVoice(), "party_voice", map[string]any{"campaign": c})
	m := toJSONMap(t, out)
	if m["companion_count"].(float64) != 1 {
		t.Fatalf("party_voice should return 1 companion (Raika, excluding focus Lyra): %s", out)
	}
	if !strings.Contains(out, "Raika") || !strings.Contains(out, "proposal_seeds") ||
		!strings.Contains(out, "Cure her poisoned valley") || !strings.Contains(out, "Cross the ford before dark") {
		t.Fatalf("party_voice missing voice/proposal cues:\n%s", out)
	}
	// Player view with an allied NPC brief hides DM secrets.
	pout := invokePlay(t, f.expr.HandlePartyVoice(), "party_voice", map[string]any{
		"campaign": c, "npcs": []any{"Julian Vane"}, "player": true,
	})
	if strings.Contains(pout, "He owes the smugglers a debt") {
		t.Fatalf("party_voice player view leaks NPC secret:\n%s", pout)
	}
}

func toJSONMap(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, text)
	}
	return out
}

func TestPlayToolsExpressionStateCombatExtras(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(3),
		"background": "sabio", "alignment": "NG", "concept": "Aspiring rune-smith",
		"secret": "Secret heir of House Vane", "goal": "Restore the Arkanum core",
	})

	// Expression tools.
	frame := invokePlay(t, f.expr.HandleSceneFrame(), "scene_frame", map[string]any{
		"campaign": c, "location": "The Sunken Gate", "time": "midnight",
	})
	if !strings.Contains(frame, "The Sunken Gate") || !strings.Contains(frame, "\"sounds\"") {
		t.Fatalf("scene_frame output unexpected:\n%s", frame)
	}
	brief := invokePlay(t, f.expr.HandleNpcBrief(), "npc_brief", map[string]any{
		"campaign": c, "npc": "Julian Vane",
	})
	if !strings.Contains(brief, "He owes the smugglers a debt") || !strings.Contains(brief, "\"voice\"") {
		t.Fatalf("npc_brief DM view unexpected:\n%s", brief)
	}
	pbrief := invokePlay(t, f.expr.HandleNpcBrief(), "npc_brief", map[string]any{
		"campaign": c, "npc": "Julian Vane", "player": true,
	})
	if strings.Contains(pbrief, "He owes the smugglers a debt") {
		t.Fatalf("npc_brief player view leaks secret:\n%s", pbrief)
	}
	narration := "The door groans open and cold wind carries the smell of wet stone through the dark hall"
	invokePlay(t, f.expr.HandleRepetitionCheck(), "repetition_check", map[string]any{
		"campaign": c, "text": narration, "record": true,
	})
	repeat := invokePlay(t, f.expr.HandleRepetitionCheck(), "repetition_check", map[string]any{
		"campaign": c, "text": narration + " again",
	})
	if !strings.Contains(repeat, "\"repeated\": true") {
		t.Fatalf("repetition_check should flag duplicate:\n%s", repeat)
	}
	spot1 := invokePlay(t, f.expr.HandleSpotlightNext(), "spotlight_next", map[string]any{
		"campaign": c, "names": []any{"Lyra", "Borin"},
	})
	spot2 := invokePlay(t, f.expr.HandleSpotlightNext(), "spotlight_next", map[string]any{
		"campaign": c, "names": []any{"Lyra", "Borin"},
	})
	s1 := toJSONMap(t, spot1)["suggestion"]
	s2 := toJSONMap(t, spot2)["suggestion"]
	if s1 == s2 {
		t.Fatalf("spotlight_next did not rotate: %v vs %v", s1, s2)
	}
	beats := invokePlay(t, f.expr.HandleSessionBeatPlan(), "session_beat_plan", map[string]any{"campaign": c})
	if !strings.Contains(beats, "opener") {
		t.Fatalf("session_beat_plan output unexpected:\n%s", beats)
	}

	// Combat extras: death save + stabilize + encounter check.
	invokePlay(t, f.play.HandleCombatStart(), "combat_start", map[string]any{
		"campaign": c,
		"combatants": []any{
			map[string]any{"name": "Lyra", "kind": "pc"},
			map[string]any{"name": "Goblin", "kind": "monster", "hp": float64(7), "hp_max": float64(7), "ac": float64(13), "initiative": float64(1)},
		},
	})
	statusDM := toJSONMap(t, invokePlay(t, f.play.HandleCombatStatus(), "combat_status", map[string]any{"campaign": c}))
	lyraHP := 0
	for _, raw := range statusDM["combatants"].([]any) {
		row := raw.(map[string]any)
		if row["name"] == "Lyra" {
			lyraHP = int(row["hp_current"].(float64))
		}
	}
	if lyraHP <= 0 {
		t.Fatalf("Lyra hp not found in combat status: %v", statusDM)
	}
	invokePlay(t, f.play.HandleCombatDamage(), "combat_damage", map[string]any{
		"campaign": c, "target": "Lyra", "amount": float64(lyraHP), "damage_type": "piercing",
	})
	deathSave := invokePlay(t, f.play.HandleCombatDeathSave(), "combat_death_save", map[string]any{
		"campaign": c, "target": "Lyra",
	})
	if !strings.Contains(deathSave, "\"roll\"") || !strings.Contains(deathSave, "\"outcome\"") {
		t.Fatalf("combat_death_save output unexpected:\n%s", deathSave)
	}
	// After one death save the PC may be at 0 HP but not dead (unless an extreme
	// streak); stabilize if still alive.
	sheetNow := toJSONMap(t, invokePlay(t, f.play.HandleSheetGet(), "sheet_get", map[string]any{"campaign": c, "name": "Lyra"}))
	ch := sheetNow["character"].(map[string]any)
	if ch["status"] != "dead" {
		stab := invokePlay(t, f.play.HandleCombatStabilize(), "combat_stabilize", map[string]any{"campaign": c, "target": "Lyra"})
		if !strings.Contains(stab, "stable") && !strings.Contains(stab, "notes") {
			t.Fatalf("combat_stabilize output unexpected:\n%s", stab)
		}
	}
	enc := invokePlay(t, f.play.HandleEncounterCheck(), "encounter_check", map[string]any{
		"campaign": c, "party_levels": []any{float64(3)},
		"monsters": []any{map[string]any{"name": "Goblin", "cr": 0.25, "count": float64(2)}},
	})
	encMap := toJSONMap(t, enc)
	// 2 goblins = 100 base x1.5, small party (1 PC) steps up to x2 => 200.
	if encMap["adjusted_xp"] != float64(200) || encMap["multiplier"] != float64(2) {
		t.Fatalf("encounter_check adjusted xp wrong:\n%s", enc)
	}

	// State health, journal export, live checkpoints, player views, artifacts.
	invokePlay(t, f.play.HandleRecordDecision(), "record_decision", map[string]any{
		"campaign": c, "description": "Spare the prisoner", "choice": "Spared", "scope": "chapter",
	})
	health := invokePlay(t, f.state.HandleStateHealth(), "state_health", map[string]any{"campaign": c})
	if !strings.Contains(health, "\"healthy\": true") {
		t.Fatalf("state_health not healthy:\n%s", health)
	}
	md := invokePlay(t, f.state.HandleJournalExport(), "journal_export", map[string]any{"campaign": c, "format": "md"})
	if !strings.Contains(md, "# Session journal") || !strings.Contains(md, "Spare the prisoner") {
		t.Fatalf("journal_export md unexpected:\n%s", md)
	}
	js := invokePlay(t, f.state.HandleJournalExport(), "journal_export", map[string]any{"campaign": c, "format": "json"})
	if !strings.Contains(js, "character_created") {
		t.Fatalf("journal_export json unexpected:\n%s", js)
	}
	snapOut := toJSONMap(t, invokePlay(t, f.state.HandleLiveCheckpointSave(), "live_checkpoint_save", map[string]any{"campaign": c, "label": "pre-scene"}))
	snapID := snapOut["id"].(string)
	invokePlay(t, f.play.HandleLiveStatePatch(), "live_state_patch", map[string]any{"campaign": c, "focus": "mutated"})
	cpList := invokePlay(t, f.state.HandleLiveCheckpointList(), "live_checkpoint_list", map[string]any{"campaign": c})
	if !strings.Contains(cpList, snapID) {
		t.Fatalf("live_checkpoint_list missing %s:\n%s", snapID, cpList)
	}
	restored := invokePlay(t, f.state.HandleLiveCheckpointRestore(), "live_checkpoint_restore", map[string]any{"campaign": c, "id": snapID})
	if !strings.Contains(restored, "\"restored\": true") {
		t.Fatalf("live_checkpoint_restore unexpected:\n%s", restored)
	}

	pub := invokePlay(t, f.state.HandlePlayerSheetGet(), "player_sheet_get", map[string]any{"campaign": c, "name": "Lyra"})
	if strings.Contains(pub, "Secret heir of House Vane") {
		t.Fatalf("player_sheet_get leaks secret:\n%s", pub)
	}
	pparty := invokePlay(t, f.state.HandlePlayerPartyStatus(), "player_party_status", map[string]any{"campaign": c})
	if !strings.Contains(pparty, "Lyra") || strings.Contains(pparty, "Secret heir") {
		t.Fatalf("player_party_status unexpected:\n%s", pparty)
	}
	handout := invokePlay(t, f.state.HandleLiveHandout(), "live_handout", map[string]any{
		"campaign": c, "title": "Vane's Letter", "content": "Meet me at the docks.", "type": "letter",
	})
	if !strings.Contains(handout, "handouts/live-vane-s-letter.md") && !strings.Contains(handout, "handouts") {
		t.Fatalf("live_handout unexpected:\n%s", handout)
	}
	art := invokePlay(t, f.state.HandleSessionArtifacts(), "session_artifacts", map[string]any{"campaign": c, "session_num": float64(1)})
	if !strings.Contains(art, "# Session 1") || !strings.Contains(art, "Spare the prisoner") {
		t.Fatalf("session_artifacts unexpected:\n%s", art)
	}
}

func TestPlayToolsInspirationMoraleAndOptionalRulesReference(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(2),
		"background": "sabio", "alignment": "NG",
	})

	// Inspiration: award then spend through check_resolve.
	insp := invokePlay(t, f.play.HandleInspirationAward(), "inspiration_award", map[string]any{
		"campaign": c, "name": "Lyra", "reason": "great roleplay",
	})
	if !strings.Contains(insp, "\"inspiration\": true") {
		t.Fatalf("inspiration_award unexpected:\n%s", insp)
	}
	check := invokePlay(t, f.play.HandleCheckResolve(), "check_resolve", map[string]any{
		"campaign": c, "actor": "Lyra", "skill": "arcana", "dc": float64(10), "seed": float64(3), "inspiration": true,
	})
	if !strings.Contains(check, "\"inspiration_used\": true") {
		t.Fatalf("check_resolve should report inspiration_used:\n%s", check)
	}
	res, err := f.play.HandleCheckResolve()(context.Background(), newToolRequest("check_resolve", map[string]any{
		"campaign": c, "actor": "Lyra", "skill": "arcana", "dc": float64(10), "inspiration": true,
	}))
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected error spending inspiration twice, res=%+v err=%v", res, err)
	}

	// Morale + madness + weather + chase + rules lookup.
	invokePlay(t, f.play.HandleCombatStart(), "combat_start", map[string]any{
		"campaign": c,
		"combatants": []any{
			map[string]any{"name": "Lyra", "kind": "pc"},
			map[string]any{"name": "Goblin", "kind": "monster", "hp": float64(7), "hp_max": float64(7), "ac": float64(13), "initiative": float64(1)},
		},
	})
	morale := invokePlay(t, f.play.HandleCombatMoraleCheck(), "combat_morale_check", map[string]any{
		"campaign": c, "target": "Goblin", "dc": float64(100), "on_fail": "fleeing", "apply": true,
	})
	if !strings.Contains(morale, "\"outcome\": \"fleeing\"") || !strings.Contains(morale, "\"applied\": true") {
		t.Fatalf("combat_morale_check unexpected:\n%s", morale)
	}

	mad := invokePlay(t, f.dmg.HandleMadnessRoll(), "madness_roll", map[string]any{
		"campaign": c, "kind": "short", "target": "Lyra",
	})
	if !strings.Contains(mad, "\"applied\": true") || !strings.Contains(mad, "Grimorio optional rules") {
		t.Fatalf("madness_roll unexpected:\n%s", mad)
	}
	sheet := invokePlay(t, f.play.HandleSheetGet(), "sheet_get", map[string]any{"campaign": c, "name": "Lyra"})
	if !strings.Contains(sheet, "madness-short") {
		t.Fatalf("madness condition missing on sheet:\n%s", sheet)
	}
	weather := invokePlay(t, f.dmg.HandleWeatherRoll(), "weather_roll", map[string]any{"campaign": c, "season": "winter"})
	if !strings.Contains(weather, "\"summary\"") || !strings.Contains(weather, "Winter") {
		t.Fatalf("weather_roll unexpected:\n%s", weather)
	}
	chase := invokePlay(t, f.dmg.HandleChaseComplication(), "chase_complication", map[string]any{"campaign": c, "environment": "urban"})
	if !strings.Contains(chase, "\"complication\"") || !strings.Contains(chase, "urban") {
		t.Fatalf("chase_complication unexpected:\n%s", chase)
	}
	rule := invokePlay(t, f.dmg.HandleRuleLookup(), "rule_lookup", map[string]any{"query": "prone"})
	if !strings.Contains(rule, "Prone") || !strings.Contains(rule, "\"effects\"") {
		t.Fatalf("rule_lookup unexpected:\n%s", rule)
	}
	idx := invokePlay(t, f.dmg.HandleRuleLookup(), "rule_lookup", map[string]any{})
	if !strings.Contains(idx, "Conditions") && !strings.Contains(idx, "condition") {
		t.Fatalf("rule_lookup index unexpected:\n%s", idx)
	}
}

func TestPlayToolsCompleteSRDAndHomebrewGeneration(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Lyra", "race": "humano", "class": "mago", "level": float64(2),
		"background": "sabio", "alignment": "NG",
	})

	// Complete class info from SRD.
	cls := invokePlay(t, f.homebrew.HandleClassInfo(), "class_info", map[string]any{"campaign": c, "class": "mago"})
	if !strings.Contains(cls, "School of Evocation") || !strings.Contains(cls, "hit_die") || !strings.Contains(cls, "features_by_level") {
		t.Fatalf("class_info mago unexpected:\n%s", cls[:minInt(len(cls), 500)])
	}
	idx := invokePlay(t, f.homebrew.HandleClassInfo(), "class_info", map[string]any{"campaign": c})
	if !strings.Contains(idx, "barbaro") || !strings.Contains(idx, "srd_classes") {
		t.Fatalf("class_info index unexpected:\n%s", idx[:minInt(len(idx), 400)])
	}

	// Complete SRD spell lookup.
	fl := invokePlay(t, f.homebrew.HandleSpellLookup(), "spell_lookup", map[string]any{"campaign": c, "query": "Fireball"})
	if !strings.Contains(fl, "Fireball") || !strings.Contains(fl, "5d6") && !strings.Contains(fl, "8d6") {
		t.Fatalf("spell_lookup Fireball unexpected:\n%s", fl[:minInt(len(fl), 600)])
	}
	lvlFiltered := invokePlay(t, f.homebrew.HandleSpellLookup(), "spell_lookup", map[string]any{"campaign": c, "class": "mago", "level": float64(9), "limit": float64(30)})
	if !strings.Contains(lvlFiltered, "Wish") {
		t.Fatalf("spell_lookup wizard level 9 should include Wish:\n%s", lvlFiltered[:minInt(len(lvlFiltered), 600)])
	}

	// Generate a homebrew spell and learn it.
	genSpell := invokePlay(t, f.homebrew.HandleGenerateSpell(), "generate_spell", map[string]any{
		"campaign": c, "name": "Glimmer Lance", "level": float64(2), "school": "Evocation", "theme": "fire", "classes": []any{"mago"},
	})
	if !strings.Contains(genSpell, "Glimmer Lance") || !strings.Contains(genSpell, "3d10") {
		t.Fatalf("generate_spell unexpected:\n%s", genSpell)
	}
	lookupHB := invokePlay(t, f.homebrew.HandleSpellLookup(), "spell_lookup", map[string]any{"campaign": c, "query": "Glimmer"})
	if !strings.Contains(lookupHB, "Glimmer Lance") || !strings.Contains(lookupHB, "homebrew") {
		t.Fatalf("spell_lookup should include homebrew spell:\n%s", lookupHB)
	}
	learn := invokePlay(t, f.play.HandleSpellAdd(), "spell_add", map[string]any{
		"campaign": c, "name": "Lyra", "spell": "Glimmer Lance", "level": float64(2), "school": "Evocation",
	})
	if !strings.Contains(learn, "Glimmer Lance") {
		t.Fatalf("spell_add unexpected:\n%s", learn)
	}

	// Generate a complete homebrew class, then create/level a character with it.
	genClass := invokePlay(t, f.homebrew.HandleGenerateClass(), "generate_class", map[string]any{
		"campaign": c, "name": "Ashen Blade", "concept": "shadow assassin", "subclass": "Order of Ash",
	})
	if !strings.Contains(genClass, "ashen-blade") || !strings.Contains(genClass, "Order of Ash") || !strings.Contains(genClass, "| 20 | +6 |") {
		t.Fatalf("generate_class unexpected:\n%s", genClass[:minInt(len(genClass), 600)])
	}
	genChar := invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Vex", "race": "humano", "class": "Ashen Blade", "level": float64(1),
		"background": "criminal", "alignment": "CN", "concept": "Shadow assassin",
	})
	if !strings.Contains(genChar, "ashen-blade") {
		t.Fatalf("create_character_lore should accept generated class:\n%s", genChar[:minInt(len(genChar), 400)])
	}
	lvl := invokePlay(t, f.play.HandleSheetLevelUp(), "sheet_level_up", map[string]any{
		"campaign": c, "name": "Vex", "target_level": float64(3),
	})
	if !strings.Contains(lvl, "Order of Ash") {
		t.Fatalf("homebrew class level-up should grant subclass feature:\n%s", lvl[:minInt(len(lvl), 500)])
	}
	hbList := invokePlay(t, f.homebrew.HandleHomebrewList(), "homebrew_list", map[string]any{"campaign": c})
	if !strings.Contains(hbList, "Glimmer Lance") || !strings.Contains(hbList, "ashen-blade") {
		t.Fatalf("homebrew_list unexpected:\n%s", hbList[:minInt(len(hbList), 500)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestPlayToolsCastSpellSubclassPrepareAndBriefing(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": c, "name": "Aria", "race": "humano", "class": "mago", "level": float64(5),
		"background": "sabio", "alignment": "NG", "concept": "Aspiring rune-smith",
		"secret": "Hidden heir of House Vane", "goal": "Restore the Arkanum core",
	})

	// Subclass selection (empty lists options) and prepare_spells.
	opts := invokePlay(t, f.play.HandleSubclassSelect(), "subclass_select", map[string]any{"campaign": c, "name": "Aria"})
	if !strings.Contains(opts, "School of Evocation") {
		t.Fatalf("subclass_select options missing Evocation:\n%s", opts[:minInt(len(opts), 400)])
	}
	sel := invokePlay(t, f.play.HandleSubclassSelect(), "subclass_select", map[string]any{
		"campaign": c, "name": "Aria", "subclass": "School of Evocation",
	})
	if !strings.Contains(sel, "School of Evocation") {
		t.Fatalf("subclass_select failed:\n%s", sel[:minInt(len(sel), 400)])
	}
	invokePlay(t, f.play.HandleSpellAdd(), "spell_add", map[string]any{"campaign": c, "name": "Aria", "spell": "Fireball", "level": float64(3), "school": "Evocation"})
	invokePlay(t, f.play.HandleSpellAdd(), "spell_add", map[string]any{"campaign": c, "name": "Aria", "spell": "Cure Wounds", "level": float64(1), "school": "Evocation"})
	prep := invokePlay(t, f.play.HandlePrepareSpells(), "prepare_spells", map[string]any{
		"campaign": c, "name": "Aria", "spells": []any{"Fireball", "Cure Wounds"},
	})
	if !strings.Contains(prep, "\"prepared_count\": 2") {
		t.Fatalf("prepare_spells unexpected:\n%s", prep[:minInt(len(prep), 400)])
	}

	// Combat + cast_spell (Fireball save damage, Cure Wounds heal).
	invokePlay(t, f.play.HandleCombatStart(), "combat_start", map[string]any{
		"campaign": c,
		"combatants": []any{
			map[string]any{"name": "Aria", "kind": "pc"},
			map[string]any{"name": "Goblin", "kind": "monster", "hp": float64(7), "hp_max": float64(7), "ac": float64(13), "initiative": float64(1)},
		},
	})
	invokePlay(t, f.play.HandleInventory("add"), "inventory_add", map[string]any{
		"campaign": c, "name": "Aria", "item": "Component Pouch", "quantity": float64(1), "type": "misc",
	})
	fireball := invokePlay(t, f.spell.HandleCastSpell(), "cast_spell", map[string]any{
		"campaign": c, "caster": "Aria", "spell": "Fireball", "slot_level": float64(3),
		"targets": []any{"Goblin"}, "save_modifier": float64(-100), "apply": true,
	})
	if !strings.Contains(fireball, "\"slot_used\": true") || !strings.Contains(fireball, "\"save_dc\"") || !strings.Contains(fireball, "Goblin") {
		t.Fatalf("cast_spell Fireball unexpected:\n%s", fireball[:minInt(len(fireball), 600)])
	}
	invokePlay(t, f.play.HandleCombatDamage(), "combat_damage", map[string]any{"campaign": c, "target": "Aria", "amount": float64(5), "damage_type": "piercing"})
	cure := invokePlay(t, f.spell.HandleCastSpell(), "cast_spell", map[string]any{
		"campaign": c, "caster": "Aria", "spell": "Cure Wounds", "slot_level": float64(1), "target": "Aria", "apply": true,
	})
	if !strings.Contains(cure, "\"applied\": true") || !strings.Contains(cure, "\"heal_roll\"") {
		t.Fatalf("cast_spell Cure Wounds unexpected:\n%s", cure[:minInt(len(cure), 600)])
	}
	// Unknown spell must be an error.
	res, err := f.spell.HandleCastSpell()(context.Background(), newToolRequest("cast_spell", map[string]any{
		"campaign": c, "caster": "Aria", "spell": "Wish",
	}))
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected error casting unknown spell, res=%+v err=%v", res, err)
	}

	// Condition effects on attack/save.
	invokePlay(t, f.play.HandleSheetCondition(false), "sheet_condition_add", map[string]any{"campaign": c, "name": "Aria", "condition": "blinded"})
	atk := invokePlay(t, f.play.HandleAttackResolve(), "attack_resolve", map[string]any{
		"campaign": c, "attacker": "Aria", "target": "Goblin", "ac": float64(5), "seed": float64(4), "apply": false,
	})
	if !strings.Contains(atk, "\"disadvantage\": true") || !strings.Contains(atk, "blinded") {
		t.Fatalf("attack_resolve should apply blinded disadvantage:\n%s", atk[:minInt(len(atk), 500)])
	}
	invokePlay(t, f.play.HandleSheetCondition(true), "sheet_condition_remove", map[string]any{"campaign": c, "name": "Aria", "condition": "blinded"})
	invokePlay(t, f.play.HandleSheetCondition(false), "sheet_condition_add", map[string]any{"campaign": c, "name": "Aria", "condition": "stunned"})
	save := invokePlay(t, f.play.HandleSaveResolve(), "save_resolve", map[string]any{
		"campaign": c, "ability": "dex", "dc": float64(10), "targets": []any{"Aria"},
	})
	if !strings.Contains(save, "\"auto_fail\": true") {
		t.Fatalf("save_resolve should auto-fail stunned target Dex save:\n%s", save)
	}

	// session_briefing.
	brief := invokePlay(t, f.state.HandleSessionBriefing(), "session_briefing", map[string]any{"campaign": c})
	if !strings.Contains(brief, "\"briefing\"") || !strings.Contains(brief, "Aria") {
		t.Fatalf("session_briefing unexpected:\n%s", brief[:minInt(len(brief), 500)])
	}
	if strings.Contains(brief, "Hidden heir of House Vane") {
		t.Fatalf("session_briefing leaked character secret")
	}
}

const handlerTestBestiary = `## Lobo flaco

*Mediano bestia, sin alineamiento*

**Armor Class** 12 (armadura natural)
**Hit Points** 36 (8d8)
**Speed** 40 ft.

**Initiative** +2 (+12)

**Challenge** 1/4 (50 XP) · **Proficiency Bonus** +2

### Traits

**Manada.** El lobo tiene ventaja si un aliado está a 5 ft.

### Actions

**Mordisco.** *Melee Weapon Attack:* +4 to hit, reach 5 ft., one target. *Hit:* 5 (1d6 + 2) piercing damage.

## Peajero de la Hermandad

*Mediano humanoide, neutral malvado*

**Armor Class** 13
**Hit Points** 55 (10d8 + 10)
**Speed** 30 ft.

**Initiative** +1 (+11)

**Challenge** 1/2 (100 XP)

### Actions

**Lanza.** *Melee Weapon Attack:* +4 to hit, reach 5 ft., one target. *Hit:* 6 (1d8 + 2) piercing damage.

## Perro de garita

*Mediano bestia, sin alineamiento*

**Armor Class** 13
**Hit Points** 36 (8d8)
**Speed** 40 ft.

**Initiative** +2 (+12)

**Challenge** 1/4 (50 XP)

### Actions

**Mordisco.** *Melee Weapon Attack:* +3 to hit, reach 5 ft., one target. *Hit:* 4 (1d6 + 1) piercing damage.
`

func TestPlayToolsMonsterLookupBriefEncounterAndPacing(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	bestiaryPath := filepath.Join(f.dir, c, "bestiary", "bestiary.md")
	if err := os.MkdirAll(filepath.Dir(bestiaryPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bestiaryPath, []byte(handlerTestBestiary), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Aria", "Borin", "Celia", "Dax"} {
		invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
			"campaign": c, "name": name, "race": "humano", "class": "guerrero",
			"level": float64(1), "background": "sabio", "alignment": "NG",
		})
	}
	invokePlay(t, f.play.HandleInventory("add"), "inventory_add", map[string]any{
		"campaign": c, "name": "Aria", "item": "Longsword", "quantity": float64(1), "type": "weapon",
	})
	invokePlay(t, f.play.HandleInventory("equip"), "inventory_equip", map[string]any{
		"campaign": c, "name": "Aria", "item": "Longsword", "equipped": true,
	})

	lookup := invokePlay(t, f.play.HandleMonsterLookup(), "monster_lookup", map[string]any{
		"campaign": c, "query": "lobo flaco",
	})
	lm := toJSONMap(t, lookup)
	if lm["count"].(float64) != 1 || lm["library_size"].(float64) < 3 {
		t.Fatalf("monster_lookup count/library_size wrong:\n%s", lookup)
	}
	matches := lm["matches"].([]any)
	match := matches[0].(map[string]any)
	if match["ac"] != float64(12) || match["hp"] != float64(36) || match["source"] != "bestiary" {
		t.Fatalf("monster_lookup match stats wrong: %v", match)
	}
	actions, _ := match["actions"].([]any)
	if len(actions) == 0 {
		t.Fatalf("monster_lookup exact match missing actions: %v", match)
	}
	action := actions[0].(map[string]any)
	if action["name"] != "Mordisco" || action["attack_bonus"] != float64(4) || action["damage"] != "1d6+2" || action["damage_type"] != "piercing" {
		t.Fatalf("monster_lookup action parse wrong: %v", action)
	}
	slugLookup := invokePlay(t, f.play.HandleMonsterLookup(), "monster_lookup", map[string]any{
		"campaign": c, "query": "lobo-flaco",
	})
	if !strings.Contains(slugLookup, "Mordisco") {
		t.Fatalf("monster_lookup slug match failed:\n%s", slugLookup)
	}

	patch := invokePlay(t, f.play.HandleLiveStatePatch(), "live_state_patch", map[string]any{
		"campaign": c, "session_num": float64(1), "game_mode": "tactical",
	})
	if !strings.Contains(patch, "\"game_mode\": \"tactical\"") {
		t.Fatalf("live_state_patch did not set game_mode:\n%s", patch)
	}

	startText := invokePlay(t, f.play.HandleCombatStart(), "combat_start", map[string]any{
		"campaign": c,
		"combatants": []any{
			map[string]any{"name": "Aria", "kind": "pc"},
			map[string]any{"name": "Borin", "kind": "pc"},
			map[string]any{"name": "Celia", "kind": "pc"},
			map[string]any{"name": "Dax", "kind": "pc"},
			map[string]any{"name": "Lobo flaco", "kind": "monster"},
		},
	})
	startMap := toJSONMap(t, startText)
	for _, key := range []string{"combat", "brief", "balance", "pacing"} {
		if _, ok := startMap[key]; !ok {
			t.Fatalf("combat_start missing %q:\n%s", key, startText)
		}
	}
	combatMap := startMap["combat"].(map[string]any)
	if combatMap["difficulty"] != "trivial" {
		t.Fatalf("combat_start difficulty = %v, want trivial", combatMap["difficulty"])
	}
	balance := startMap["balance"].(map[string]any)
	if advice, _ := balance["advice"].(string); strings.TrimSpace(advice) == "" {
		t.Fatalf("combat_start balance missing advice: %v", balance)
	}
	if _, ok := balance["suggestions"]; !ok {
		t.Fatalf("combat_start balance missing suggestions: %v", balance)
	}
	if !strings.Contains(startText, "Mordisco") {
		t.Fatalf("combat_start should carry autofilled monster actions:\n%s", startText)
	}
	pacingMap := startMap["pacing"].(map[string]any)
	if pacingMap["game_mode"] != "tactical" || pacingMap["status"] != "below_quota" {
		t.Fatalf("combat_start pacing wrong: %v", pacingMap)
	}

	briefText := invokePlay(t, f.play.HandleCombatBrief(), "combat_brief", map[string]any{"campaign": c})
	briefMap := toJSONMap(t, briefText)
	if briefMap["active"] != true || briefMap["current_turn"] == nil || briefMap["initiative_order"] == nil {
		t.Fatalf("combat_brief incomplete:\n%s", briefText)
	}
	if rows, _ := briefMap["combatants"].([]any); len(rows) != 5 {
		t.Fatalf("combat_brief should list 5 combatants: %v", briefMap["combatants"])
	}
	playerBrief := invokePlay(t, f.play.HandleCombatBrief(), "combat_brief", map[string]any{"campaign": c, "player": true})
	if !strings.Contains(playerBrief, "\"player_view\": true") {
		t.Fatalf("combat_brief player view flag missing:\n%s", playerBrief)
	}

	encText := invokePlay(t, f.play.HandleEncounterBuild(), "encounter_build", map[string]any{
		"campaign": c, "party_levels": []any{float64(1), float64(1), float64(1), float64(1)}, "target": "medium",
	})
	encMap := toJSONMap(t, encText)
	options, _ := encMap["options"].([]any)
	mediumOptions := 0
	for _, raw := range options {
		opt, _ := raw.(map[string]any)
		if opt["difficulty"] == "medium" {
			mediumOptions++
		}
	}
	if mediumOptions < 2 {
		t.Fatalf("encounter_build expected >=2 medium options, got %d:\n%s", mediumOptions, encText)
	}

	invokePlay(t, f.play.HandleCombatEnd(), "combat_end", map[string]any{
		"campaign": c, "outcome": "victory", "xp": float64(50), "auto_level": false,
	})
	pacingText := invokePlay(t, f.play.HandleSessionPacing(), "session_pacing", map[string]any{"campaign": c})
	pacingJSON := toJSONMap(t, pacingText)
	if pacingJSON["game_mode"] != "tactical" || pacingJSON["status"] != "below_quota" ||
		pacingJSON["combat_count"] != float64(1) || pacingJSON["remaining_min"] != float64(2) {
		t.Fatalf("session_pacing tactical wrong:\n%s", pacingText)
	}
	narrativeText := invokePlay(t, f.play.HandleSessionPacing(), "session_pacing", map[string]any{
		"campaign": c, "game_mode": "narrative",
	})
	narrativeJSON := toJSONMap(t, narrativeText)
	if narrativeJSON["game_mode"] != "narrative" || narrativeJSON["status"] != "on_track" ||
		narrativeJSON["target_min"] != float64(1) || narrativeJSON["target_max"] != float64(2) {
		t.Fatalf("session_pacing narrative wrong:\n%s", narrativeText)
	}
}
