package services

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

const testCampaign = "test-campaign"

type playFixture struct {
	dir    string
	sheets *SheetService
	combat *CombatService
	lore   *LoreService
	chars  *repository.MemoryCharacterRepository
	canon  *repository.MemoryCanonRepository
	state  *NarrativeStateService
	store  *play.Store
}

func newPlayFixture(t *testing.T) *playFixture {
	t.Helper()
	charRepo := repository.NewMemoryCharacterRepository()
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	dir := t.TempDir()
	store := play.NewStore(dir)
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	stateSvc.SetCharacterRepository(charRepo)
	sheets := NewSheetService(charRepo, store, dice.NewSeeded(7))
	combat := NewCombatService(store, sheets, dice.NewSeeded(11))
	lore := NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	return &playFixture{dir: dir, sheets: sheets, combat: combat, lore: lore, chars: charRepo, canon: canonRepo, state: stateSvc, store: store}
}

func (f *playFixture) newCharacter(t *testing.T, charSvc *CharacterService, name, race, class string, level int) *domain.Character {
	t.Helper()
	ch, err := charSvc.CreateCharacter(testCampaign, name, race, class, level, "sabio", "NG")
	if err != nil {
		t.Fatalf("CreateCharacter: %v", err)
	}
	return ch
}

func TestCreateCharacterFullSheetAndLevelUp(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	ch := f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 1)

	if ch.Class != "mago" {
		t.Fatalf("class normalized = %q", ch.Class)
	}
	if ch.SpellSlots["1"].Max != 2 {
		t.Fatalf("level 1 wizard slots = %+v", ch.SpellSlots)
	}
	if len(ch.Spells) == 0 {
		t.Fatal("level 1 wizard should have spells")
	}
	if len(ch.SavingThrows) == 0 || ch.SpellcastingAbility != "int" {
		t.Fatalf("saving throws/spellcasting ability missing: %+v %q", ch.SavingThrows, ch.SpellcastingAbility)
	}
	if ch.HitDice.Maximum != 1 || ch.HitDice.Current != 1 {
		t.Fatalf("hit dice = %+v", ch.HitDice)
	}
	if !hasFeature(ch, "Spellcasting") {
		t.Fatal("level 1 wizard missing Spellcasting feature")
	}

	// Level up to 3: must gain HP, features, slots, cantrips/spells.
	updated, res, err := f.sheets.LevelUp(testCampaign, "Aria", LevelUpOptions{TargetLevel: 3})
	if err != nil {
		t.Fatalf("LevelUp: %v", err)
	}
	if updated.Level != 3 || res.FromLevel != 1 || res.ToLevel != 3 {
		t.Fatalf("level-up result = %+v", res)
	}
	if res.HPGained <= 0 {
		t.Fatalf("no HP gained: %+v", res)
	}
	if updated.SpellSlots["2"].Max != 2 {
		t.Fatalf("level 3 wizard should have 2 level-2 slots: %+v", updated.SpellSlots)
	}
	if updated.SpellSlots["1"].Max != 4 {
		t.Fatalf("level 3 wizard should have 4 level-1 slots: %+v", updated.SpellSlots)
	}
	if len(res.FeaturesGained) == 0 {
		t.Fatal("level-up should grant class features (Arcane Tradition etc.)")
	}
	if len(res.SpellsGained) == 0 {
		t.Fatal("level-up should grant spells")
	}
	hasLevel2 := false
	for _, sp := range updated.Spells {
		if sp.Level == 2 {
			hasLevel2 = true
		}
	}
	if !hasLevel2 {
		t.Fatalf("level 3 wizard should have level-2 spells: %+v", updated.Spells)
	}
	if updated.Proficiency != 2 || updated.HitDice.Maximum != 3 {
		t.Fatalf("derived fields wrong: pb=%d hitdice=%+v", updated.Proficiency, updated.HitDice)
	}
}

func TestLevelUpGrantsASIAndScalingFeatures(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Borin", "enano", "guerrero", 1)

	// Reach level 4 without providing ASI -> ASI pending.
	ch, res, err := f.sheets.LevelUp(testCampaign, "Borin", LevelUpOptions{TargetLevel: 4})
	if err != nil {
		t.Fatal(err)
	}
	if !res.ASIPending {
		t.Fatalf("expected ASI pending at level 4: %+v", res)
	}
	if !hasFeature(ch, "Second Wind") || !hasFeature(ch, "Action Surge") || !hasFeature(ch, "Martial Archetype") {
		t.Fatalf("fighter features missing: %+v", ch.Features)
	}
	if ch.HP.Maximum <= 10 {
		t.Fatalf("HP did not grow: %+v", ch.HP)
	}

	// Level 5 with explicit ASI.
	ch, res, err = f.sheets.LevelUp(testCampaign, "Borin", LevelUpOptions{TargetLevel: 5, AbilityImprovements: map[string]int{"str": 2}})
	if err != nil {
		t.Fatal(err)
	}
	if res.ASIApplied["str"] != 2 || ch.Stats.STR != 18 || ch.ASIPending {
		t.Fatalf("ASI not applied: stats=%+v applied=%+v pending=%v", ch.Stats, res.ASIApplied, ch.ASIPending)
	}
	if !hasFeature(ch, "Extra Attack") {
		t.Fatalf("fighter level 5 should gain Extra Attack: %+v", ch.Features)
	}

	// Warlock short rest restores pact slots; level-up grants Pact Magic.
	f.newCharacter(t, charSvc, "Mira", "humano", "brujo", 1)
	w, res, err := f.sheets.LevelUp(testCampaign, "Mira", LevelUpOptions{TargetLevel: 3})
	if err != nil {
		t.Fatal(err)
	}
	if w.PactMagic["2"].Max != 2 {
		t.Fatalf("warlock level 3 pact magic = %+v", w.PactMagic)
	}
	if _, err := f.sheets.UseSpellSlot(testCampaign, "Mira", 2, true); err != nil {
		t.Fatalf("use pact slot: %v", err)
	}
	if _, _, err := f.sheets.Rest(testCampaign, "Mira", "short", 0); err != nil {
		t.Fatalf("short rest: %v", err)
	}
	w, _ = f.sheets.Get(testCampaign, "Mira")
	if w.PactMagic["2"].Used != 0 {
		t.Fatalf("short rest should restore pact slots: %+v", w.PactMagic)
	}
	_ = res
}

func TestSheetDamageHealConditionsRest(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	ch := f.newCharacter(t, charSvc, "Kael", "humano", "guerrero", 4)
	maxHP := ch.HP.Maximum

	// Temp HP absorbs damage first.
	hpPatch := ch.HP
	hpPatch.Temporary = 5
	stats := ch.Stats
	_, err := f.sheets.UpdateSheet(testCampaign, "Kael", SheetPatch{HP: &hpPatch, Stats: &stats})
	if err != nil {
		t.Fatal(err)
	}
	ch, notes, err := f.sheets.Damage(testCampaign, "Kael", 8, DamageOptions{DamageType: "slashing"})
	if err != nil {
		t.Fatal(err)
	}
	if ch.HP.Temporary != 0 || ch.HP.Current != maxHP-3 {
		t.Fatalf("damage/temp HP wrong: hp=%+v notes=%v", ch.HP, notes)
	}

	// Drop exactly to 0 -> unconscious (not instant death).
	ch, _, err = f.sheets.Damage(testCampaign, "Kael", ch.HP.Current, DamageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ch.HP.Current != 0 || !hasCondition(ch, "unconscious") {
		t.Fatalf("expected 0 HP unconscious: hp=%+v conditions=%+v", ch.HP, ch.Conditions)
	}
	if ch.Status == "dead" {
		t.Fatalf("exact-to-zero damage should not be instant death: status=%s", ch.Status)
	}

	// Healing wakes the character and resets death saves.
	ch, _, err = f.sheets.Heal(testCampaign, "Kael", 5)
	if err != nil {
		t.Fatal(err)
	}
	if ch.HP.Current != 5 || hasCondition(ch, "unconscious") {
		t.Fatalf("heal wrong: hp=%+v conditions=%+v", ch.HP, ch.Conditions)
	}

	// Conditions and exhaustion.
	if _, err := f.sheets.AddCondition(testCampaign, "Kael", "poisoned", "goblin"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sheets.SetExhaustion(testCampaign, "Kael", 2); err != nil {
		t.Fatal(err)
	}
	ch, _ = f.sheets.Get(testCampaign, "Kael")
	if !hasCondition(ch, "poisoned") || ch.Exhaustion != 2 {
		t.Fatalf("condition/exhaustion not saved: %+v %d", ch.Conditions, ch.Exhaustion)
	}

	// Long rest restores HP, clears conditions, reduces exhaustion, restores slots.
	if _, err := f.sheets.UseSpellSlot(testCampaign, "Kael", 1, false); err == nil {
		t.Fatal("fighter should have no spell slots")
	}
	ch, notes, err = f.sheets.Rest(testCampaign, "Kael", "long", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ch.HP.Current != ch.HP.Maximum || hasCondition(ch, "poisoned") || ch.Exhaustion != 1 {
		t.Fatalf("long rest wrong: hp=%+v conds=%+v exh=%d notes=%v", ch.HP, ch.Conditions, ch.Exhaustion, notes)
	}

	// Short rest spends hit dice and heals.
	ch, _, _ = f.sheets.Damage(testCampaign, "Kael", 10, DamageOptions{})
	beforeHD := ch.HitDice.Current
	hpBefore := ch.HP.Current
	ch, notes, err = f.sheets.Rest(testCampaign, "Kael", "short", 1)
	if err != nil {
		t.Fatal(err)
	}
	if ch.HitDice.Current != beforeHD-1 || ch.HP.Current < hpBefore {
		t.Fatalf("short rest wrong: hd=%+v hp=%d notes=%v", ch.HitDice, ch.HP.Current, notes)
	}
}

func TestSheetInventoryCurrencyXP(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Sera", "humano", "picaro", 1)

	if _, err := f.sheets.InventoryAdd(testCampaign, "Sera", "Potion of Healing", 2, "consumable", "", 0.5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sheets.InventoryAdd(testCampaign, "Sera", "Potion of Healing", 1, "consumable", "", 0.5); err != nil {
		t.Fatal(err)
	}
	ch, _ := f.sheets.Get(testCampaign, "Sera")
	potionQty := 0
	potionEntries := 0
	for _, it := range ch.Inventory {
		if it.Name == "Potion of Healing" {
			potionQty = it.Quantity
			potionEntries++
		}
	}
	if potionEntries != 1 || potionQty != 3 {
		t.Fatalf("same item should merge into one entry with qty 3: entries=%d qty=%d inv=%+v", potionEntries, potionQty, ch.Inventory)
	}
	if _, err := f.sheets.InventoryRemove(testCampaign, "Sera", "Potion of Healing", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sheets.InventoryRemove(testCampaign, "Sera", "Potion of Healing", 99); err == nil {
		t.Fatal("expected error removing more than available")
	}
	ch, _ = f.sheets.Get(testCampaign, "Sera")
	for i := 0; i < 4; i++ {
		if _, err := f.sheets.InventoryAdd(testCampaign, "Sera", "Ring "+string(rune('A'+i)), 1, "misc", "", 0); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := f.sheets.InventoryAttune(testCampaign, "Sera", "Ring "+string(rune('A'+i)), true); err != nil {
			t.Fatalf("attune %d: %v", i, err)
		}
	}
	if _, err := f.sheets.InventoryAttune(testCampaign, "Sera", "Ring D", true); err == nil {
		t.Fatal("4th attunement should fail")
	}
	if _, err := f.sheets.CurrencyApply(testCampaign, "Sera", domain.Currency{GP: 25}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sheets.CurrencyApply(testCampaign, "Sera", domain.Currency{GP: -100}); err == nil {
		t.Fatal("negative currency should fail")
	}
	ch, _ = f.sheets.Get(testCampaign, "Sera")
	if ch.Currency.GP != 25 {
		t.Fatalf("gp = %d", ch.Currency.GP)
	}

	// XP auto-level: 300 XP takes a level-1 character to level 2.
	ch, res, err := f.sheets.AwardXP(testCampaign, "Sera", 300, true)
	if err != nil {
		t.Fatal(err)
	}
	if ch.XP != 300 || ch.Level != 2 || res == nil || res.ToLevel != 2 {
		t.Fatalf("auto level failed: xp=%d level=%d res=%+v", ch.XP, ch.Level, res)
	}
	if !hasFeature(ch, "Cunning Action") {
		t.Fatalf("rogue level 2 should gain Cunning Action: %+v", ch.Features)
	}
}

func TestCombatFlow(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 1)
	f.newCharacter(t, charSvc, "Borin", "enano", "guerrero", 1)

	combat, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"},
		{Name: "Borin", Kind: "pc"},
		{Name: "Goblin", Kind: "monster", HP: 7, AC: 13, Initiative: 1},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if combat.Round != 1 || len(combat.Combatants) != 3 {
		t.Fatalf("combat start wrong: %+v", combat)
	}
	if combat.Combatants[len(combat.Combatants)-1].Name != "Goblin" {
		t.Fatalf("initiative order wrong: %+v", combat.Combatants)
	}
	if combat.Combatants[0].Name == "Goblin" {
		t.Fatalf("goblin with initiative 1 should not be first")
	}

	// Turn cycle.
	first := combat.Current().Name
	combat, err = f.combat.Next(testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if combat.Current().Name == first {
		t.Fatal("turn did not advance")
	}
	for i := 0; i < 2; i++ {
		combat, _ = f.combat.Next(testCampaign)
	}
	if combat.Round != 2 || combat.TurnIndex != 0 {
		t.Fatalf("round rollover wrong: round=%d idx=%d", combat.Round, combat.TurnIndex)
	}

	// Damage to PC syncs the sheet.
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	ariaMax := aria.HP.Maximum
	if _, notes, err := f.combat.Damage(testCampaign, "Aria", 4, CombatDamageOptions{DamageType: "piercing"}); err != nil {
		t.Fatalf("combat damage pc: %v notes=%v", err, notes)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.HP.Current != ariaMax-4 {
		t.Fatalf("PC sheet not synced: %+v", aria.HP)
	}
	// Damage kills golbin.
	if _, _, err := f.combat.Damage(testCampaign, "Goblin", 7, CombatDamageOptions{}); err != nil {
		t.Fatal(err)
	}
	playerView, err := f.combat.Status(testCampaign, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range playerView["combatants"].([]map[string]any) {
		if row["name"] == "Goblin" {
			if _, hasNum := row["hp_current"]; hasNum {
				t.Fatalf("player view leaks exact enemy HP: %+v", row)
			}
			if row["hp"] != "down" {
				t.Fatalf("goblin band = %v", row["hp"])
			}
		}
	}
	summary, err := f.combat.End(testCampaign, "victory", 150, true, []string{"short sword"})
	if err != nil {
		t.Fatal(err)
	}
	if summary["xp_awarded"] != 150 {
		t.Fatalf("summary = %+v", summary)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.XP != 150 {
		t.Fatalf("XP not awarded to PC: %d", aria.XP)
	}
	st, _ := f.store.LoadState(testCampaign)
	if st.Combat != nil {
		t.Fatalf("combat not cleared: %+v", st.Combat)
	}
	status, _ := f.combat.Status(testCampaign, false)
	if status["active"] != false {
		t.Fatalf("expected inactive status: %+v", status)
	}
}

func TestLoreDecisionsNPCDeathRelationships(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 3)

	// Canon with one NPC.
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    testCampaign,
		Entities: []domain.CanonEntity{{
			ID: "npc-vane", Name: "Julian Vane", Type: domain.EntityTypeNPC,
			Role: "councilor", CanonState: domain.EntityStateAlive, Connections: []string{},
		}},
	}
	if err := f.canon.Save(testCampaign, doc); err != nil {
		t.Fatalf("save canon: %v", err)
	}

	// Clue + decision persisted immediately.
	if _, err := f.lore.RevealClue(testCampaign, "clue-1", "The sigil opens the west door", "act-1", true); err != nil {
		t.Fatal(err)
	}
	st, err := f.lore.RecordDecision(testCampaign, "dec-1", "Spare the prisoner", "Spared", "chapter", "player")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.RevealedClues) != 1 || len(st.SessionLog) != 1 || len(st.SessionLog[0].KeyDecisions) != 1 {
		t.Fatalf("state not persisted: %+v", st)
	}
	// Reload through narrative state service to prove persistence.
	reloaded, err := f.state.Load(t.Context(), testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.RevealedClues) != 1 || len(reloaded.SessionLog[0].KeyDecisions) != 1 {
		t.Fatalf("reloaded state missing data: %+v", reloaded)
	}

	// Romance / friendship relationships.
	_, rel, err := f.lore.RelationshipUpdate(testCampaign, "Aria", "Julian Vane", "romance", 3, "she trusts him")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Type != "romance" || rel.Strength != 3 || rel.EntityID != "npc-vane" {
		t.Fatalf("relationship wrong: %+v", rel)
	}
	_, rel, err = f.lore.RelationshipUpdate(testCampaign, "Aria", "npc-vane", "romance", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Strength != 4 {
		t.Fatalf("relationship strength delta wrong: %+v", rel)
	}
	if _, _, err := f.lore.RelationshipUpdate(testCampaign, "Aria", "npc-vane", "invalid-type", 0, ""); err == nil {
		t.Fatal("expected invalid relationship type error")
	}
	rels, err := f.lore.RelationshipsList(testCampaign, "Aria", "npc-vane")
	if err != nil || len(rels) != 1 {
		t.Fatalf("relationships list = %+v err=%v", rels, err)
	}

	// Permanent NPC death recorded in canon and narrative state.
	res, err := f.lore.SetNPCState(testCampaign, "Julian Vane", "dead", "fell from the tower", false)
	if err != nil {
		t.Fatal(err)
	}
	if res["previous_state"] != "alive" || res["state"] != "dead" || res["permanent_death"] != true {
		t.Fatalf("npc death result = %+v", res)
	}
	doc, _ = f.canon.Load(testCampaign)
	if doc.Entities[0].CanonState != domain.EntityStateDead {
		t.Fatalf("canon entity state = %s", doc.Entities[0].CanonState)
	}
	if doc.Entities[0].Properties["death_permanent"] != true {
		t.Fatalf("death_permanent property missing: %+v", doc.Entities[0].Properties)
	}
	if _, err := f.lore.SetNPCState(testCampaign, "Julian Vane", "alive", "resurrected", false); err == nil {
		t.Fatal("reviving permanent-dead NPC without force must fail")
	}
	// Canon check detects contradictions.
	check, err := f.lore.CanonCheck(testCampaign, "Julian Vane greets you at the docks")
	if err != nil {
		t.Fatal(err)
	}
	if check["status"] != "contradicts" {
		t.Fatalf("canon_check should contradict: %+v", check)
	}
	// Forced revive works and clears the contradiction.
	if _, err := f.lore.SetNPCState(testCampaign, "Julian Vane", "alive", "divine intervention", true); err != nil {
		t.Fatal(err)
	}
	check, _ = f.lore.CanonCheck(testCampaign, "Julian Vane greets you at the docks")
	if check["status"] != "ok" {
		t.Fatalf("canon_check after revive = %+v", check)
	}

	// NPC profile returns relationships + state, lookup finds canon + journal.
	npc, err := f.lore.NpcGet(testCampaign, "npc-vane")
	if err != nil {
		t.Fatal(err)
	}
	if npc["found"] != true || npc["name"] != "Julian Vane" {
		t.Fatalf("npc_get = %+v", npc)
	}
	lookup, err := f.lore.Lookup(testCampaign, "Vane", 5)
	if err != nil {
		t.Fatal(err)
	}
	if lookup["count"].(int) == 0 {
		t.Fatalf("lore_lookup found nothing: %+v", lookup)
	}
}

func hasCondition(c *domain.Character, name string) bool {
	for _, cond := range c.Conditions {
		if cond.Name == name {
			return true
		}
	}
	return false
}

func TestCharacterLoreCreationIntegratesCampaign(t *testing.T) {
	f := newPlayFixture(t)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    testCampaign,
		Entities: []domain.CanonEntity{{
			ID: "npc-vane", Name: "Julian Vane", Type: domain.EntityTypeNPC,
			Role: "councilor", CanonState: domain.EntityStateAlive, Connections: []string{},
		}},
	}
	if err := f.canon.Save(testCampaign, doc); err != nil {
		t.Fatal(err)
	}
	svc := NewCharacterLoreService(f.chars, f.canon, f.state, f.store)
	ch, res, err := svc.Create(testCampaign, CharacterCreationOptions{
		Name: "Lyra", PlayerName: "Pau", Race: "humano", Class: "Wizard", Level: 2,
		Background: "sabio", Alignment: "NG", Concept: "Aspiring rune-smith",
		Backstory: "Raised in the floating library of Arkanum", Secret: "She is the lost heir of House Vane",
		Goal: "Restore the broken Arkanum core", Hook: "A letter from her dead mentor",
		Relationships: []RelationshipInput{{NPC: "Julian Vane", Type: "romance", Strength: 4, Notes: "childhood promise"}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if ch.Class != "mago" || ch.Level != 2 {
		t.Fatalf("sheet not built: class=%q level=%d", ch.Class, ch.Level)
	}
	if len(ch.Spells) == 0 || ch.SpellSlots["1"].Max != 3 {
		t.Fatalf("level 2 wizard sheet missing spells/slots: spells=%d slots=%+v", len(ch.Spells), ch.SpellSlots)
	}
	if len(ch.BackstoryHooks) == 0 || ch.Goals[0] != "Restore the broken Arkanum core" || ch.Secrets[0] != "She is the lost heir of House Vane" {
		t.Fatalf("lore fields wrong: hooks=%v goals=%v secrets=%v", ch.BackstoryHooks, ch.Goals, ch.Secrets)
	}
	if len(ch.Relationships) != 1 || ch.Relationships[0].Type != "romance" || ch.Relationships[0].EntityID != "npc-vane" || ch.Relationships[0].Strength != 4 {
		t.Fatalf("relationship wrong: %+v", ch.Relationships)
	}
	if res["canon_fact_id"] != "fact-pc-lyra" || res["timeline_event_id"] != "evt-pc-lyra-joined" {
		t.Fatalf("integration ids wrong: %+v", res)
	}
	updated, err := f.canon.Load(testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	foundFact, foundEvent := false, false
	for _, fact := range updated.Facts {
		if fact.ID == "fact-pc-lyra" && fact.Category == "character" && strings.Contains(fact.Statement, "Aspiring rune-smith") {
			foundFact = true
		}
	}
	for _, ev := range updated.Timeline {
		if ev.ID == "evt-pc-lyra-joined" && strings.Contains(ev.Description, "Lyra") {
			foundEvent = true
		}
	}
	if !foundFact || !foundEvent {
		t.Fatalf("canon integration missing: fact=%v event=%v", foundFact, foundEvent)
	}
	if updated.PartyState == nil || updated.PartyState.CurrentLevel != 2 {
		t.Fatalf("party state missing: %+v", updated.PartyState)
	}
	events, err := f.store.QueryEvents(testCampaign, play.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, ev := range events {
		kinds[ev.Kind] = true
	}
	if !kinds["character_created"] || !kinds["character_lore"] {
		t.Fatalf("journal events missing: %+v", kinds)
	}
	// Idempotent re-creation updates the same fact/event instead of duplicating.
	if _, _, err := svc.Create(testCampaign, CharacterCreationOptions{Name: "Lyra", Race: "humano", Class: "mago", Level: 2, Concept: "Updated concept"}); err != nil {
		t.Fatal(err)
	}
	updated, _ = f.canon.Load(testCampaign)
	factCount := 0
	for _, fact := range updated.Facts {
		if fact.ID == "fact-pc-lyra" {
			factCount++
			if !strings.Contains(fact.Statement, "Updated concept") {
				t.Fatalf("fact not updated: %s", fact.Statement)
			}
		}
	}
	if factCount != 1 {
		t.Fatalf("duplicate character facts: %d", factCount)
	}
}

func TestCombatDeathSavesStabilizeAndEncounterCheck(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 3)
	f.newCharacter(t, charSvc, "Borin", "enano", "guerrero", 2)

	// Seed combat: Aria at 0 HP via combat damage.
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"}, {Name: "Borin", Kind: "pc"},
		{Name: "Ogre", Kind: "monster", HP: 30, AC: 11, Initiative: 1},
	}, false); err != nil {
		t.Fatal(err)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if _, _, err := f.combat.Damage(testCampaign, "Aria", aria.HP.Current, CombatDamageOptions{}); err != nil {
		t.Fatal(err)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.HP.Current != 0 || !hasCondition(aria, "unconscious") {
		t.Fatalf("Aria not at 0 HP: %+v", aria.HP)
	}
	// Death saves loop until dead or stabilized (max 12 rolls).
	var outcome *DeathSaveOutcome
	finished := false
	for i := 0; i < 12; i++ {
		_, o, err := f.combat.DeathSave(testCampaign, "Aria")
		if err != nil {
			t.Fatalf("DeathSave: %v", err)
		}
		outcome = o
		if outcome.Dead || outcome.Stabilized {
			finished = true
			break
		}
	}
	if !finished {
		t.Fatalf("death saves never resolved: %+v", outcome)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if outcome.Dead && aria.Status != "dead" {
		t.Fatalf("dead outcome but status=%s", aria.Status)
	}
	if outcome.Stabilized && !hasCondition(aria, "stable") {
		t.Fatalf("stabilized outcome but conditions=%+v", aria.Conditions)
	}
	// Non-PC death save must fail cleanly.
	if _, _, err := f.combat.DeathSave(testCampaign, "Ogre"); err == nil {
		t.Fatal("expected error for non-PC death save")
	}

	// Stabilize a fresh 0 HP character.
	b, _ := f.sheets.Get(testCampaign, "Borin")
	if _, _, err := f.sheets.Damage(testCampaign, "Borin", b.HP.Current, DamageOptions{}); err != nil {
		t.Fatal(err)
	}
	_, notes, err := f.combat.Stabilize(testCampaign, "Borin")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = f.sheets.Get(testCampaign, "Borin")
	if !hasCondition(b, "stable") || b.DeathSaves.Successes != 0 || b.DeathSaves.Failures != 0 {
		t.Fatalf("stabilize wrong: conds=%+v saves=%+v notes=%v", b.Conditions, b.DeathSaves, notes)
	}

	// Encounter budget: 1 level-1 PC vs one CR 1/4 goblin. DMG p. 82: a party
	// of fewer than three uses the next higher multiplier (1 -> 1.5), so
	// 50 * 1.5 = 75 -> hard threshold (75) for level 1.
	res, err := f.combat.CheckEncounter(testCampaign, []int{1}, []EncounterMonster{{Name: "Goblin", CR: 0.25}})
	if err != nil {
		t.Fatal(err)
	}
	if res["adjusted_xp"] != 75 || res["difficulty"] != "hard" || res["multiplier"] != 1.5 || res["base_multiplier"] != 1.0 {
		t.Fatalf("encounter check wrong: %+v", res)
	}
	// 4 goblins: 200 base * 2, then small party steps up to 2.5 => 500 -> deadly.
	res, err = f.combat.CheckEncounter(testCampaign, []int{1}, []EncounterMonster{
		{Name: "Goblin", CR: 0.25}, {Name: "Goblin", CR: 0.25}, {Name: "Goblin", CR: 0.25}, {Name: "Goblin", CR: 0.25},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res["adjusted_xp"] != 500 || res["difficulty"] != "deadly" || res["multiplier"] != 2.5 {
		t.Fatalf("4 goblins encounter wrong: %+v", res)
	}
	// Large party (6 members) steps multiplier down: 1 goblin -> 0.5 * 50 = 25.
	res, err = f.combat.CheckEncounter(testCampaign, []int{2, 2, 2, 2, 2, 2}, []EncounterMonster{{Name: "Goblin", CR: 0.25}})
	if err != nil {
		t.Fatal(err)
	}
	if res["multiplier"] != 0.5 || res["adjusted_xp"] != 25 || res["adventuring_day_budget"] != 3600 {
		t.Fatalf("large party encounter wrong: %+v", res)
	}
	// Default party levels (Aria 3 + Borin 2) when not provided.
	res, err = f.combat.CheckEncounter(testCampaign, nil, []EncounterMonster{{Name: "Ogre", CR: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if res["party_size"] != 2 {
		t.Fatalf("expected party_size 2 from characters: %+v", res)
	}
}

func TestCombatAutoConcentration(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	aria := f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 3)
	conc := "Detect Magic"
	stats := aria.Stats
	hpPatch := aria.HP
	if _, err := f.sheets.UpdateSheet(testCampaign, "Aria", SheetPatch{Concentration: &conc, Stats: &stats, HP: &hpPatch}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"}, {Name: "Bandit", Kind: "monster", HP: 11, AC: 12, Initiative: 1},
	}, false); err != nil {
		t.Fatal(err)
	}
	_, notes, err := f.combat.Damage(testCampaign, "Aria", 12, CombatDamageOptions{DamageType: "slashing"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(notes, " | ")
	if !strings.Contains(joined, "concentration save DC") {
		t.Fatalf("combat damage should auto-roll concentration check: %v", notes)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.Concentration == "" {
		// Broken concentration is reflected both on the sheet and in notes.
		if !strings.Contains(joined, "broken") {
			t.Fatalf("concentration cleared without broken note: %v", notes)
		}
	}
}

func TestExpressionService(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 2)
	f.newCharacter(t, charSvc, "Borin", "enano", "guerrero", 2)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2, CampaignID: testCampaign,
		Entities: []domain.CanonEntity{{ID: "npc-vane", Name: "Julian Vane", Type: domain.EntityTypeNPC, Role: "councilor", CanonState: domain.EntityStateAlive, Motivation: "Protect the harbor", Secret: "He owes the smugglers a debt", Connections: []string{}}},
	}
	if err := f.canon.Save(testCampaign, doc); err != nil {
		t.Fatal(err)
	}
	profile := NewProfileService(f.dir)
	if _, err := profile.Set(testCampaign, &DMProfile{CampaignID: testCampaign, Tone: "grim", BannedPhrases: []string{"suddenly"}}); err != nil {
		t.Fatal(err)
	}
	expr := NewExpressionService(f.lore, profile, f.store, f.chars)

	// Scene frame deterministic + uses live scene.
	if _, err := f.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.Scene = play.SceneState{Location: "The Sunken Gate", Time: "midnight"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	frame1, err := expr.SceneFrame(testCampaign, SceneFrameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	frame2, _ := expr.SceneFrame(testCampaign, SceneFrameOptions{})
	if frame1["frame"] != frame2["frame"] || !strings.Contains(fmt.Sprint(frame1["frame"]), "The Sunken Gate") {
		t.Fatalf("scene frame not deterministic/not using live scene: %v", frame1["frame"])
	}
	if len(frame1["sounds"].([]string)) == 0 || len(frame1["exits"].([]string)) == 0 {
		t.Fatalf("scene frame incomplete: %+v", frame1)
	}

	// NPC brief hides secrets on player view.
	brief, err := expr.NpcBrief(testCampaign, "Julian Vane", false)
	if err != nil {
		t.Fatal(err)
	}
	if brief["secret"] != "He owes the smugglers a debt" || brief["voice"] == nil || brief["attitude"] == nil {
		t.Fatalf("dm npc brief incomplete: %+v", brief)
	}
	pbrief, err := expr.NpcBrief(testCampaign, "npc-vane", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, hasSecret := pbrief["secret"]; hasSecret {
		t.Fatalf("player npc brief leaks secret: %+v", pbrief)
	}

	// Repetition check: record narration, then flag a near-duplicate + banned phrase.
	text := "The door groans open and cold wind carries the smell of wet stone through the dark hall"
	first, err := expr.CheckRepetition(testCampaign, text, true)
	if err != nil {
		t.Fatal(err)
	}
	if first["repeated"] != false {
		t.Fatalf("first narration should not repeat: %+v", first)
	}
	second, err := expr.CheckRepetition(testCampaign, text+" once more, suddenly", false)
	if err != nil {
		t.Fatal(err)
	}
	if second["repeated"] != true || len(second["banned_phrase_hits"].([]string)) == 0 {
		t.Fatalf("repetition not detected: %+v", second)
	}

	// Spotlight rotates least-recently used.
	firstSpot, err := expr.SpotlightNext(testCampaign, []string{"Aria", "Borin"}, true)
	if err != nil {
		t.Fatal(err)
	}
	secondSpot, _ := expr.SpotlightNext(testCampaign, []string{"Aria", "Borin"}, true)
	if firstSpot["suggestion"] == secondSpot["suggestion"] {
		t.Fatalf("spotlight should rotate: %v then %v", firstSpot["suggestion"], secondSpot["suggestion"])
	}
	thirdSpot, _ := expr.SpotlightNext(testCampaign, []string{"Aria", "Borin"}, true)
	if thirdSpot["suggestion"] != firstSpot["suggestion"] {
		t.Fatalf("spotlight should alternate: first=%v third=%v", firstSpot["suggestion"], thirdSpot["suggestion"])
	}

	// Beat plan skeleton and custom
	plan, err := expr.SessionBeatPlan(testCampaign, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan["beats"].([]string)) < 4 {
		t.Fatalf("beat plan too short: %+v", plan)
	}
	custom, _ := expr.SessionBeatPlan(testCampaign, []string{"open at the harbor", "meet Vane"}, false)
	if len(custom["beats"].([]string)) != 2 {
		t.Fatalf("custom beats wrong: %+v", custom)
	}
}

func TestStateServiceHealthExportCheckpointsAndViews(t *testing.T) {
	f := newPlayFixture(t)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2, CampaignID: testCampaign,
		Entities: []domain.CanonEntity{{ID: "npc-vane", Name: "Julian Vane", Type: domain.EntityTypeNPC, Role: "councilor", CanonState: domain.EntityStateAlive, Connections: []string{}}},
	}
	if err := f.canon.Save(testCampaign, doc); err != nil {
		t.Fatal(err)
	}
	charLore := NewCharacterLoreService(f.chars, f.canon, f.state, f.store)
	if _, _, err := charLore.Create(testCampaign, CharacterCreationOptions{
		Name: "Lyra", Race: "humano", Class: "mago", Level: 2, Background: "sabio", Alignment: "NG",
		Concept: "Aspiring rune-smith", Secret: "Secret heir of House Vane", Goal: "Restore the core",
		Relationships: []RelationshipInput{{NPC: "Julian Vane", Type: "romance", Strength: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lore.RecordDecision(testCampaign, "dec-1", "Spare the prisoner", "Spared", "chapter", "player"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.SessionNum = 1
		st.Focus = "find the key"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Narrative state current session must match live for health to be clean.
	if st, err := f.state.Load(t.Context(), testCampaign); err == nil {
		st.CurrentSession = 1
		if err := f.state.Save(t.Context(), st); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewStateService(f.dir, f.chars, f.canon, f.state, f.store, f.sheets)
	health, err := svc.Health(testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if health["healthy"] != true || health["critical_count"] != 0 {
		t.Fatalf("expected healthy campaign: %+v", health)
	}

	md, err := svc.ExportJournal(testCampaign, "md", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "# Session journal") || !strings.Contains(md, "Spare the prisoner") {
		t.Fatalf("journal markdown wrong: %s", md)
	}
	js, err := svc.ExportJournal(testCampaign, "json", "player", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js, "character_created") {
		t.Fatalf("journal json wrong: %s", js)
	}

	// Live checkpoints: save, mutate, list, restore.
	snap, err := svc.SaveLiveCheckpoint(testCampaign, "pre-scene")
	if err != nil {
		t.Fatal(err)
	}
	if snap.JournalSeq == 0 {
		t.Fatalf("snapshot journal seq not set: %+v", snap)
	}
	before, _ := f.store.LoadState(testCampaign)
	if _, err := f.store.UpdateState(testCampaign, func(st *play.LiveState) error {
		st.Focus = "mutated"
		st.Clocks = append(st.Clocks, play.Clock{Name: "Doom", Value: 5, Max: 6})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListLiveCheckpoints(testCampaign)
	if err != nil || len(list) != 1 {
		t.Fatalf("checkpoint list = %+v err=%v", list, err)
	}
	restored, err := svc.RestoreLiveCheckpoint(testCampaign, snap.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Focus != before.Focus || len(restored.Clocks) != 0 {
		t.Fatalf("state not restored: %+v", restored)
	}
	if restored.Revision <= before.Revision {
		t.Fatalf("restore revision should advance monotonically: before=%d after=%d", before.Revision, restored.Revision)
	}
	events, _ := f.store.QueryEvents(testCampaign, play.EventFilter{Kind: "checkpoint_restored"})
	if len(events) != 1 {
		t.Fatalf("restore event missing: %+v", events)
	}

	// Player-facing views strip secrets.
	pubRaw, err := svc.PlayerSheet(testCampaign, "Lyra")
	if err != nil {
		t.Fatal(err)
	}
	pub := pubRaw["character"].(domain.Character)
	if len(pub.Secrets) != 0 || len(pub.BackstoryHooks) != 0 {
		t.Fatalf("player sheet leaks DM fields: secrets=%v hooks=%v", pub.Secrets, pub.BackstoryHooks)
	}
	party, err := svc.PlayerParty(testCampaign)
	if err != nil || len(party) != 1 || party[0]["name"] != "Lyra" {
		t.Fatalf("player party wrong: %+v err=%v", party, err)
	}
	if _, leaked := party[0]["secret"]; leaked {
		t.Fatalf("player party leaks secret: %+v", party[0])
	}

	// Live handout and session artifact files.
	handout, err := svc.LiveHandout(testCampaign, "Vane's Letter", "Meet me at the docks at midnight.", "letter")
	if err != nil {
		t.Fatal(err)
	}
	handoutPath := filepath.Join(f.dir, fmt.Sprint(handout["path"]))
	if data, rerr := os.ReadFile(handoutPath); rerr != nil || !strings.Contains(string(data), "Meet me at the docks") {
		t.Fatalf("handout file missing: %v %s", rerr, handoutPath)
	}
	artifact, err := svc.SessionArtifacts(testCampaign, 1)
	if err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(f.dir, fmt.Sprint(artifact["path"]))
	data, rerr := os.ReadFile(artifactPath)
	if rerr != nil {
		t.Fatal(rerr)
	}
	content := string(data)
	for _, want := range []string{"# Session 1", "Spare the prisoner", "Lyra"} {
		if !strings.Contains(content, want) {
			t.Fatalf("session artifact missing %q: %s", want, content)
		}
	}
}

func TestInspirationAndMorale(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 2)

	ch, notes, err := f.sheets.AwardInspiration(testCampaign, "Aria", "great roleplay")
	if err != nil || !ch.Inspiration {
		t.Fatalf("award inspiration: %+v notes=%v err=%v", ch, notes, err)
	}
	// Max one inspiration at a time.
	ch, notes, err = f.sheets.AwardInspiration(testCampaign, "Aria", "again")
	if err != nil || !ch.Inspiration || len(notes) == 0 {
		t.Fatalf("second award should be a no-op with note: %+v %v %v", ch, notes, err)
	}
	ch, err = f.sheets.ConsumeInspiration(testCampaign, "Aria")
	if err != nil || ch.Inspiration {
		t.Fatalf("consume inspiration: %+v err=%v", ch, err)
	}
	if _, err := f.sheets.ConsumeInspiration(testCampaign, "Aria"); err == nil {
		t.Fatal("expected error consuming inspiration when none left")
	}

	// Morale rule: impossible DC forces failure and applies the condition.
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"}, {Name: "Goblin", Kind: "monster", HP: 7, AC: 13, Initiative: 1},
	}, false); err != nil {
		t.Fatal(err)
	}
	pass, err := f.combat.MoraleCheck(testCampaign, "Goblin", 1, 0, false, false, "fleeing", true)
	if err != nil || pass["passed"] != true || pass["outcome"] != "holds" {
		t.Fatalf("morale auto-pass wrong: %+v err=%v", pass, err)
	}
	fail, err := f.combat.MoraleCheck(testCampaign, "Goblin", 100, 0, false, false, "fleeing", true)
	if err != nil || fail["passed"] != false || fail["outcome"] != "fleeing" || fail["applied"] != true {
		t.Fatalf("morale fail wrong: %+v err=%v", fail, err)
	}
	st, _ := f.store.LoadState(testCampaign)
	found := false
	for _, cb := range st.Combat.Combatants {
		if cb.Name == "Goblin" {
			for _, cond := range cb.Conditions {
				if cond == "fleeing" {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatalf("fleeing condition not applied: %+v", st.Combat.Combatants)
	}
	if _, err := f.combat.MoraleCheck(testCampaign, "Goblin", 10, 0, false, false, "dance", false); err == nil {
		t.Fatal("expected invalid on_fail error")
	}
}

func TestDMGMechanicsAndRulesReference(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 2)
	dmg := NewDMGService(dice.NewSeeded(42), f.store, f.sheets)

	// Madness: short-term applied to target; long/indefinite without target.
	mad, err := dmg.RollMadness(testCampaign, "short", "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if mad["kind"] != "short" || mad["applied"] != true || mad["effect"] == "" || mad["duration"] != "1d10 minutes" {
		t.Fatalf("madness short wrong: %+v", mad)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if !hasCondition(aria, "madness-short") {
		t.Fatalf("madness condition not applied: %+v", aria.Conditions)
	}
	longMad, err := dmg.RollMadness(testCampaign, "long", "")
	if err != nil || longMad["kind"] != "long" || longMad["duration"] != "1d10 x 10 hours" {
		t.Fatalf("madness long wrong: %+v err=%v", longMad, err)
	}
	ind, err := dmg.RollMadness(testCampaign, "indefinite", "")
	if err != nil || ind["duration"] != "until cured" || ind["effect"] == "" {
		t.Fatalf("madness indefinite wrong: %+v err=%v", ind, err)
	}
	if _, err := dmg.RollMadness(testCampaign, "nonsense", ""); err == nil {
		t.Fatal("expected invalid madness kind error")
	}

	// Weather.
	w, err := dmg.RollWeather(testCampaign, "winter")
	if err != nil {
		t.Fatal(err)
	}
	if w["summary"] == "" || w["temperature"] == "" || w["wind"] == "" || w["precipitation"] == "" {
		t.Fatalf("weather incomplete: %+v", w)
	}
	if !strings.Contains(fmt.Sprint(w["summary"]), "Winter") {
		t.Fatalf("weather season missing: %+v", w)
	}

	// Chase complications.
	urban, err := dmg.ChaseComplication(testCampaign, "urban")
	if err != nil {
		t.Fatal(err)
	}
	if urban["environment"] != "urban" || urban["complication"] == "" {
		t.Fatalf("urban chase wrong: %+v", urban)
	}
	wild, err := dmg.ChaseComplication(testCampaign, "wilderness")
	if err != nil || wild["environment"] != "wilderness" {
		t.Fatalf("wilderness chase wrong: %+v err=%v", wild, err)
	}
	if _, err := dmg.ChaseComplication(testCampaign, "space"); err == nil {
		t.Fatal("expected invalid chase environment error")
	}

	// PHB rules quick reference.
	rules := NewRulesService()
	idx := rules.Lookup("", 0)
	if idx["count"].(int) < 40 {
		t.Fatalf("rules index too small: %v", idx["count"])
	}
	prone := rules.Lookup("prone", 5)
	results := prone["results"].([]RuleEntry)
	if len(results) == 0 || results[0].Name != "Prone" || len(results[0].Effects) == 0 {
		t.Fatalf("rule_lookup prone wrong: %+v", prone)
	}
	conc := rules.Lookup("concentration", 3)
	if conc["count"].(int) == 0 {
		t.Fatalf("rule_lookup concentration found nothing: %+v", conc)
	}
	if _, err := rules.Get("Nonexistent Rule"); err == nil {
		t.Fatal("expected missing rule error")
	}
}

func TestHomebrewSpellAndClassGeneration(t *testing.T) {
	f := newPlayFixture(t)
	hb := NewHomebrewService(f.dir, dice.NewSeeded(42))

	// --- Homebrew spell ---
	sp, err := hb.GenerateSpell(testCampaign, SpellGenOptions{
		Name: "Cinder Lance", Level: 3, School: "Evocation", Theme: "fire", DamageType: "fire", Classes: []string{"mago", "hechicero"},
	})
	if err != nil {
		t.Fatalf("GenerateSpell: %v", err)
	}
	if sp.Name != "Cinder Lance" || sp.Level != 3 || sp.School != "Evocation" || !strings.Contains(sp.Description, "5d10") || !strings.Contains(sp.Description, "fire") {
		t.Fatalf("generated spell wrong: %+v", sp)
	}
	if !strings.Contains(sp.HigherLevel, "1d10") || !strings.Contains(sp.HigherLevel, "4 level") {
		t.Fatalf("higher level text wrong: %q", sp.HigherLevel)
	}
	if len(sp.Classes) != 2 || sp.Classes[0] != "mago" {
		t.Fatalf("spell classes wrong: %+v", sp.Classes)
	}
	if _, err := hb.GenerateSpell(testCampaign, SpellGenOptions{Name: "Cinder Lance", Level: 1}); err == nil {
		t.Fatal("expected duplicate homebrew spell error")
	}
	// Auto-generated name, cantrip with scaling.
	cantrip, err := hb.GenerateSpell(testCampaign, SpellGenOptions{Level: 0, Theme: "shadow"})
	if err != nil {
		t.Fatalf("GenerateSpell cantrip: %v", err)
	}
	if cantrip.Name == "" || cantrip.School != "Necromancy" || !strings.Contains(cantrip.Description, "5th level") || cantrip.HigherLevel != "" {
		t.Fatalf("cantrip generation wrong: %+v", cantrip)
	}
	listed, err := hb.ListHomebrew(testCampaign)
	if err != nil || listed["spell_count"] != 2 {
		t.Fatalf("homebrew_list spells wrong: %+v err=%v", listed, err)
	}
	found, err := hb.SearchHomebrewSpells(testCampaign, "cinder", "", -1, 10)
	if err != nil || len(found) != 1 || found[0].Name != "Cinder Lance" {
		t.Fatalf("homebrew spell search wrong: %+v err=%v", found, err)
	}

	// --- Homebrew class ---
	hc, err := hb.GenerateClass(testCampaign, ClassGenOptions{
		Name: "Ashen Blade", Concept: "shadow assassin", SubclassName: "Order of Ash",
	})
	if err != nil {
		t.Fatalf("GenerateClass: %v", err)
	}
	if hc.Name != "ashen-blade" || hc.Role != "skirmisher" || hc.Theme != "shadow" || hc.Magic != "half" || hc.HitDie != 8 {
		t.Fatalf("generated class metadata wrong: %+v", hc)
	}
	if hc.CastingType != string(rules5e.CasterHalf) || hc.TemplateClass != "ranger" || hc.SpellAbility != "wis" {
		t.Fatalf("generated class casting wrong: %+v", hc)
	}
	if hc.SubclassName != "Order of Ash" || !strings.Contains(hc.Table, "| 1 | +2 |") || !strings.Contains(hc.Table, "| 20 | +6 |") {
		t.Fatalf("generated class table/subclass wrong: %s / %q", hc.SubclassName, hc.Table)
	}
	levels := map[int]bool{}
	for _, f := range hc.Features {
		levels[f.Level] = true
	}
	for lvl := 1; lvl <= 20; lvl++ {
		if !levels[lvl] {
			t.Fatalf("generated class has no feature at level %d", lvl)
		}
	}
	if rules5e.NormalizeClass("Ashen Blade") != "ashen-blade" || !rules5e.IsCustomClass("ashen-blade") {
		t.Fatalf("generated class not registered in rules5e")
	}
	if _, err := hb.GetClass(testCampaign, "Ashen Blade"); err != nil {
		t.Fatalf("GetClass: %v", err)
	}

	// The generated class works end-to-end with character creation and level-up.
	charSvc := NewCharacterService(f.chars)
	ch, err := charSvc.CreateCharacter(testCampaign, "Vex", "humano", "Ashen Blade", 1, "criminal", "CN")
	if err != nil {
		t.Fatalf("CreateCharacter homebrew class: %v", err)
	}
	if ch.Class != "ashen-blade" || ch.HP.Maximum <= 0 || ch.AC <= 0 {
		t.Fatalf("homebrew character stats wrong: class=%q hp=%+v ac=%d", ch.Class, ch.HP, ch.AC)
	}
	if !hasFeature(ch, "Precision Strike") {
		t.Fatalf("homebrew class level 1 features missing: %+v", ch.Features)
	}
	up, res, err := f.sheets.LevelUp(testCampaign, "Vex", LevelUpOptions{TargetLevel: 3})
	if err != nil {
		t.Fatalf("LevelUp homebrew class: %v", err)
	}
	if up.Level != 3 || !hasFeature(up, "Order of Ash") || len(up.Spells) == 0 {
		t.Fatalf("homebrew level-up wrong: level=%d features=%+v spells=%+v", up.Level, up.Features, up.Spells)
	}
	if up.SpellSlots["1"].Max != 3 {
		t.Fatalf("homebrew half-caster slots at 3 = %+v", up.SpellSlots)
	}
	if res == nil || len(res.FeaturesGained) == 0 {
		t.Fatalf("homebrew level-up result wrong: %+v", res)
	}

	// Persisted class is reloaded and registered by a fresh service instance.
	rules5e.UnregisterCustomClass("ashen-blade")
	if rules5e.IsCustomClass("ashen-blade") {
		t.Fatal("unregister failed")
	}
	fresh := NewHomebrewService(f.dir, dice.NewSeeded(1))
	fresh.LoadAll()
	if !rules5e.IsCustomClass("ashen-blade") {
		t.Fatal("LoadAll did not re-register persisted homebrew class")
	}
}

func TestConditionEffectsRules(t *testing.T) {
	poisoned := EffectsFromNames([]string{"poisoned"}, 0)
	if len(poisoned.AttackDis) == 0 || len(poisoned.CheckDis) == 0 || len(poisoned.IncomingAttackAdv) != 0 {
		t.Fatalf("poisoned effects wrong: %+v", poisoned)
	}
	blinded := EffectsFromNames([]string{"blinded"}, 0)
	if len(blinded.AttackDis) == 0 || len(blinded.IncomingAttackAdv) == 0 {
		t.Fatalf("blinded effects wrong: %+v", blinded)
	}
	paralyzed := EffectsFromNames([]string{"paralyzed"}, 0)
	if len(paralyzed.IncomingAttackAdv) == 0 || len(paralyzed.AutoCritMelee) == 0 || !paralyzed.SaveAutoFail("str") || !paralyzed.SaveAutoFail("dex") || !paralyzed.SaveAutoFail("STR") {
		t.Fatalf("paralyzed effects wrong: %+v", paralyzed)
	}
	restrained := EffectsFromNames([]string{"restrained"}, 0)
	if !restrained.SaveHasDisadvantage("dex") || len(restrained.IncomingAttackAdv) == 0 || len(restrained.AttackDis) == 0 {
		t.Fatalf("restrained effects wrong: %+v", restrained)
	}
	exh1 := EffectsFromNames(nil, 1)
	if len(exh1.CheckDis) == 0 || len(exh1.AttackDis) != 0 {
		t.Fatalf("exhaustion 1 effects wrong: %+v", exh1)
	}
	exh3 := EffectsFromNames(nil, 3)
	if len(exh3.AttackDis) == 0 || len(exh3.SaveDis) == 0 || !exh3.SaveHasDisadvantage("wis") {
		t.Fatalf("exhaustion 3 effects wrong: %+v", exh3)
	}
	if !EffectsFromNames([]string{"exhaustion-4"}, 0).SaveHasDisadvantage("con") {
		t.Fatal("exhaustion-4 condition name should count as exhaustion 4")
	}
	unknown := EffectsFromNames([]string{"madness-short", "stable", "fleeing"}, 0)
	if unknown.HasAny() {
		t.Fatalf("non-PHB conditions should not add effects: %+v", unknown)
	}
}

func TestCastSpellEndToEnd(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 5)
	// Give Aria Fireball, Cure Wounds and Fire Bolt.
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Fireball", 3, "Evocation", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Cure Wounds", 1, "Evocation", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Fire Bolt", 0, "Evocation", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Detect Magic", 1, "Divination", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sheets.InventoryAdd(testCampaign, "Aria", "Component Pouch", 1, "misc", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Web", 2, "Conjuration", true); err != nil {
		t.Fatal(err)
	}
	fireball, _ := rules5e.SpellByName("Fireball")
	cure, _ := rules5e.SpellByName("Cure Wounds")
	bolt, _ := rules5e.SpellByName("Fire Bolt")
	detect, _ := rules5e.SpellByName("Detect Magic")
	web, _ := rules5e.SpellByName("Web")
	spellSvc := NewSpellService(f.sheets, f.combat, f.store, dice.NewSeeded(123))

	// Unknown spell must fail.
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Wish", Spell: mustSpell(t, "Wish")}); err == nil {
		t.Fatal("expected error casting an unknown spell")
	}

	// Fireball vs goblin in active combat: slot spent, save DC applied, damage applied.
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc"},
		{Name: "Goblin", Kind: "monster", HP: 7, AC: 13, Initiative: 1},
		{Name: "Goblin Boss", Kind: "monster", HP: 40, AC: 15, Initiative: 2},
	}, false); err != nil {
		t.Fatal(err)
	}
	res, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Fireball", Spell: &fireball, SlotLevel: 3,
		Targets: []string{"Goblin", "Goblin Boss"}, SaveModifier: -100, Apply: true,
	})
	if err != nil {
		t.Fatalf("cast Fireball: %v", err)
	}
	if res["slot_used"] != true || res["save_dc"] == nil {
		t.Fatalf("Fireball result wrong: %+v", res)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if aria.SpellSlots["3"].Used != 1 {
		t.Fatalf("level 3 slot not spent: %+v", aria.SpellSlots)
	}
	rows := res["targets"].([]map[string]any)
	if len(rows) != 2 || rows[0]["success"] != false || rows[0]["applied"] != true {
		t.Fatalf("Fireball targets wrong: %+v", rows)
	}
	st, _ := f.store.LoadState(testCampaign)
	for _, cb := range st.Combat.Combatants {
		if cb.Name == "Goblin" && cb.HPCurrent != 0 {
			t.Fatalf("goblin should have taken fireball damage: %+v", cb)
		}
	}

	// Healing spell applies to sheet.
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if _, _, err := f.sheets.Damage(testCampaign, "Aria", 10, DamageOptions{}); err != nil {
		t.Fatal(err)
	}
	beforeHeal, _ := f.sheets.Get(testCampaign, "Aria")
	beforeHP := beforeHeal.HP.Current
	healRes, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Cure Wounds", Spell: &cure, SlotLevel: 1,
		Targets: []string{"Aria"}, Apply: true,
	})
	if err != nil {
		t.Fatalf("cast Cure Wounds: %v", err)
	}
	rows = healRes["targets"].([]map[string]any)
	if len(rows) != 1 || rows[0]["applied"] != true {
		t.Fatalf("Cure Wounds targets wrong: %+v", rows)
	}
	afterHeal, _ := f.sheets.Get(testCampaign, "Aria")
	if afterHeal.HP.Current <= beforeHP {
		t.Fatalf("Cure Wounds did not heal: before=%d/%d after=%d/%d healRes=%+v", beforeHP, beforeHeal.HP.Maximum, afterHeal.HP.Current, afterHeal.HP.Maximum, healRes)
	}

	// Cantrip uses no slot and resolves a spell attack.
	slotsBefore, _ := f.sheets.Get(testCampaign, "Aria")
	boltRes, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Fire Bolt", Spell: &bolt, SlotLevel: 0,
		Targets: []string{"Goblin Boss"}, AC: 5, Apply: true,
	})
	if err != nil {
		t.Fatalf("cast Fire Bolt: %v", err)
	}
	if boltRes["slot_used"] != false || len(boltRes["targets"].([]map[string]any)) != 1 {
		t.Fatalf("Fire Bolt result wrong: %+v", boltRes)
	}
	slotsAfter, _ := f.sheets.Get(testCampaign, "Aria")
	if slotsAfter.SpellSlots["1"].Used != slotsBefore.SpellSlots["1"].Used || slotsAfter.SpellSlots["3"].Used != slotsBefore.SpellSlots["3"].Used {
		t.Fatalf("cantrip should not spend slots")
	}

	// Concentration: casting a concentration spell sets it; another replaces it.
	if _, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Detect Magic", Spell: &detect, SlotLevel: 1, Apply: true,
	}); err != nil {
		t.Fatalf("cast Detect Magic: %v", err)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.Concentration != "Detect Magic" {
		t.Fatalf("concentration not set: %q", aria.Concentration)
	}
	if _, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Web", Spell: &web, SlotLevel: 2,
		Targets: []string{"Goblin Boss"}, SaveModifier: 0, Apply: false,
	}); err != nil {
		t.Fatalf("cast Web: %v", err)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if aria.Concentration != "Web" {
		t.Fatalf("concentration should be replaced by Web: %q", aria.Concentration)
	}
	// Casting without enough slot level fails.
	web2, _ := rules5e.SpellByName("Web")
	if _, err := spellSvc.Cast(CastSpellOptions{
		Campaign: testCampaign, Caster: "Aria", SpellName: "Web", Spell: &web2, SlotLevel: 1,
	}); err == nil {
		t.Fatal("expected error casting Web with a level 1 slot")
	}
}

func mustSpell(t *testing.T, name string) *rules5e.SRDSpell {
	t.Helper()
	sp, ok := rules5e.SpellByName(name)
	if !ok {
		t.Fatalf("spell %s not found", name)
	}
	return &sp
}

func TestSubclassSelectAndPrepareSpells(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 3)
	f.newCharacter(t, charSvc, "Milo", "humano", "guerrero", 1)
	f.newCharacter(t, charSvc, "Wren", "humano", "mago", 1)

	// Available options when subclass omitted.
	opts, err := f.sheets.SelectSubclass(testCampaign, "Aria", "")
	if err != nil || len(opts.Available) == 0 || opts.Available[0] != "School of Evocation" {
		t.Fatalf("subclass options wrong: %+v err=%v", opts, err)
	}
	if _, err := f.sheets.SelectSubclass(testCampaign, "Aria", "School of Necromancy"); err == nil {
		t.Fatal("expected unknown subclass error")
	}
	res, err := f.sheets.SelectSubclass(testCampaign, "Aria", "school of evocation")
	if err != nil {
		t.Fatal(err)
	}
	if res.Subclass != "School of Evocation" || res.FeaturesAt != 3 || !hasFeature(res.Character, "School of Evocation") {
		t.Fatalf("subclass select wrong: %+v", res)
	}
	// Selecting at level 1 records it and grants the feature at level 3.
	res, err = f.sheets.SelectSubclass(testCampaign, "Wren", "School of Evocation")
	if err != nil {
		t.Fatal(err)
	}
	if res.Subclass != "School of Evocation" || hasFeature(res.Character, "School of Evocation") {
		t.Fatalf("level 1 subclass should not grant feature yet: %+v", res)
	}
	up, _, err := f.sheets.LevelUp(testCampaign, "Wren", LevelUpOptions{TargetLevel: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !hasFeature(up, "School of Evocation") {
		t.Fatalf("subclass feature not granted at level 3: %+v", up.Features)
	}

	// Prepare spells validates presence and limit.
	// Wizard level 3: prepared limit = level 3 + INT mod (16 -> +3) = 6.
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Fireball", 3, "Evocation", false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", "Cure Wounds", 1, "Evocation", false); err != nil {
		t.Fatal(err)
	}
	prep, err := f.sheets.PrepareSpells(testCampaign, "Aria", []string{"Fireball", "cure wounds"})
	if err != nil {
		t.Fatalf("PrepareSpells: %v", err)
	}
	if prep["prepared_count"] != 2 || prep["prepared_limit"] != 6 {
		t.Fatalf("prepare result wrong: %+v", prep)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	for _, sp := range aria.Spells {
		want := sp.Name == "Fireball" || sp.Name == "Cure Wounds"
		if sp.Prepared != want {
			t.Fatalf("spell %s prepared=%v want %v", sp.Name, sp.Prepared, want)
		}
	}
	if _, err := f.sheets.PrepareSpells(testCampaign, "Aria", []string{"Wish"}); err == nil {
		t.Fatal("expected error preparing a spell not on the sheet")
	}
	// Limit check: Wren is now level 3, limit = 3 + INT mod (3) = 6; add 7
	// prepared spells and try to prepare all 7 -> error.
	for i := 1; i <= 7; i++ {
		name := fmt.Sprintf("Test Spell %d", i)
		if _, _, err := f.sheets.AddSpell(testCampaign, "Wren", name, 1, "Evocation", false); err != nil {
			t.Fatal(err)
		}
	}
	if prepRes, err := f.sheets.PrepareSpells(testCampaign, "Wren", []string{"Test Spell 1", "Test Spell 2", "Test Spell 3", "Test Spell 4", "Test Spell 5", "Test Spell 6", "Test Spell 7"}); err == nil {
		t.Fatalf("expected prepared limit error, prep=%+v count=%v limit=%v", prepRes, prepRes["prepared_count"], prepRes["prepared_limit"])
	}
}

func TestSpellConditionsProjectilesPreparedRitualMaterial(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 5)
	if _, err := f.sheets.InventoryAdd(testCampaign, "Aria", "Component Pouch", 1, "misc", "", 1); err != nil {
		t.Fatal(err)
	}
	for _, sp := range []struct {
		name     string
		level    int
		school   string
		prepared bool
	}{
		{"Magic Missile", 1, "Evocation", true},
		{"Hold Person", 2, "Enchantment", true},
		{"Scorching Ray", 2, "Evocation", true},
		{"Shield", 1, "Abjuration", true},
		{"Detect Magic", 1, "Divination", true},
		{"Fireball", 3, "Evocation", false},
	} {
		if _, _, err := f.sheets.AddSpell(testCampaign, "Aria", sp.name, sp.level, sp.school, sp.prepared); err != nil {
			t.Fatal(err)
		}
	}
	spellSvc := NewSpellService(f.sheets, f.combat, f.store, dice.NewSeeded(77))
	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc", Initiative: 20},
		{Name: "Goblin", Kind: "monster", HP: 20, HPMax: 20, AC: 10, Initiative: 10},
		{Name: "Bandit", Kind: "monster", HP: 30, HPMax: 30, AC: 10, Initiative: 5},
	}, false); err != nil {
		t.Fatal(err)
	}

	// Magic Missile: 3 auto-hit projectiles, each 1d4+1.
	mm, _ := rules5e.SpellByName("Magic Missile")
	res, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Magic Missile", Spell: &mm, SlotLevel: 1, Targets: []string{"Goblin"}, Apply: true})
	if err != nil {
		t.Fatalf("cast Magic Missile: %v", err)
	}
	proj, _ := res["projectiles"].([]map[string]any)
	if len(proj) != 3 {
		t.Fatalf("Magic Missile should create 3 projectiles: %+v", res)
	}
	for _, row := range proj {
		if row["auto_hit"] != true || row["applied"] != true {
			t.Fatalf("Magic Missile projectile not applied: %+v", row)
		}
	}
	// Upcast: 4 projectiles at level 2.
	mmUp, _ := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Magic Missile", Spell: &mm, SlotLevel: 2, Targets: []string{"Goblin"}, Apply: false})
	if rows, _ := mmUp["projectiles"].([]map[string]any); len(rows) != 4 {
		t.Fatalf("Magic Missile upcast should create 4 projectiles: %+v", mmUp)
	}

	// Hold Person: failed save applies paralyzed.
	hpSpell, _ := rules5e.SpellByName("Hold Person")
	hold, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Hold Person", Spell: &hpSpell, SlotLevel: 2, Targets: []string{"Bandit"}, SaveModifier: -100, Apply: true})
	if err != nil {
		t.Fatalf("cast Hold Person: %v", err)
	}
	rows := hold["targets"].([]map[string]any)
	if len(rows) != 1 || rows[0]["success"] != false || rows[0]["conditions_applied"] == nil {
		t.Fatalf("Hold Person should fail save and apply paralyzed: %+v", rows)
	}
	st, _ := f.store.LoadState(testCampaign)
	banditParalyzed := false
	for _, cb := range st.Combat.Combatants {
		if cb.Name == "Bandit" {
			banditParalyzed = combatContains(cb.Conditions, "paralyzed")
		}
	}
	if !banditParalyzed {
		t.Fatalf("Bandit should be paralyzed: %+v", st.Combat.Combatants)
	}

	// Scorching Ray: 3 spell attacks.
	sr, _ := rules5e.SpellByName("Scorching Ray")
	rayRes, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Scorching Ray", Spell: &sr, SlotLevel: 2, Targets: []string{"Goblin"}, AC: 5, Apply: false})
	if err != nil {
		t.Fatalf("cast Scorching Ray: %v", err)
	}
	if rows, _ := rayRes["projectiles"].([]map[string]any); len(rows) != 3 {
		t.Fatalf("Scorching Ray should make 3 attacks: %+v", rayRes)
	}

	// Shield: self condition applied.
	shield, _ := rules5e.SpellByName("Shield")
	shRes, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Shield", Spell: &shield, SlotLevel: 1})
	if err != nil {
		t.Fatalf("cast Shield: %v", err)
	}
	if list, _ := shRes["self_conditions_applied"].([]string); len(list) == 0 {
		t.Fatalf("Shield should apply shielded condition: %+v", shRes)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if !hasCondition(aria, "shielded") {
		t.Fatalf("Aria missing shielded condition: %+v", aria.Conditions)
	}

	// Prepared validation: Fireball was added unprepared.
	fb, _ := rules5e.SpellByName("Fireball")
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Fireball", Spell: &fb, SlotLevel: 3, Apply: false}); err == nil || !strings.Contains(err.Error(), "not prepared") {
		t.Fatalf("expected unprepared spell error, got %v", err)
	}

	// Ritual casting: no slot spent; non-ritual spell rejected.
	detect, _ := rules5e.SpellByName("Detect Magic")
	beforeSlots, _ := f.sheets.Get(testCampaign, "Aria")
	rit, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Detect Magic", Spell: &detect, Ritual: true, Apply: false})
	if err != nil {
		t.Fatalf("ritual cast: %v", err)
	}
	if rit["slot_used"] != false || rit["ritual"] != true {
		t.Fatalf("ritual cast should not spend a slot: %+v", rit)
	}
	afterRit, _ := f.sheets.Get(testCampaign, "Aria")
	if afterRit.SpellSlots["1"].Used != beforeSlots.SpellSlots["1"].Used {
		t.Fatalf("ritual cast spent a slot")
	}
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Fireball", Spell: &fb, Ritual: true}); err == nil {
		t.Fatal("expected error casting non-ritual spell as ritual")
	}

	// Prepare Fireball and cast it (material focus present).
	if _, err := f.sheets.PrepareSpells(testCampaign, "Aria", []string{"Fireball"}); err != nil {
		t.Fatalf("prepare Fireball: %v", err)
	}
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Aria", SpellName: "Fireball", Spell: &fb, SlotLevel: 3, Targets: []string{"Goblin"}, Apply: false}); err != nil {
		t.Fatalf("prepared Fireball cast: %v", err)
	}

	// Material validation: wizard without focus fails unless has_material.
	f.newCharacter(t, charSvc, "Bram", "humano", "mago", 5)
	if _, _, err := f.sheets.AddSpell(testCampaign, "Bram", "Fireball", 3, "Evocation", true); err != nil {
		t.Fatal(err)
	}
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Bram", SpellName: "Fireball", Spell: &fb, SlotLevel: 3}); err == nil || !strings.Contains(err.Error(), "material") {
		t.Fatalf("expected material component error, got %v", err)
	}
	if _, err := spellSvc.Cast(CastSpellOptions{Campaign: testCampaign, Caster: "Bram", SpellName: "Fireball", Spell: &fb, SlotLevel: 3, HasMaterial: true}); err != nil {
		t.Fatalf("cast with has_material override: %v", err)
	}
}

func TestCombatTacticalResistancesSurpriseReactionsDurationsMultiattack(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "elfo", "mago", 5)

	if _, err := f.combat.Start(testCampaign, []CombatantSpec{
		{Name: "Aria", Kind: "pc", Initiative: 20},
		{Name: "Imp", Kind: "monster", HP: 20, HPMax: 20, AC: 10, Initiative: 10, Resistances: []string{"cold"}, Vulnerabilities: []string{"radiant"}, Immunities: []string{"fire"}},
		{Name: "Goblin", Kind: "monster", HP: 10, HPMax: 10, AC: 10, Initiative: 1, Surprised: true},
	}, false); err != nil {
		t.Fatal(err)
	}
	// Resistance / immunity / vulnerability.
	_, notes, err := f.combat.Damage(testCampaign, "Imp", 10, CombatDamageOptions{DamageType: "cold"})
	if err != nil || !strings.Contains(strings.Join(notes, " "), "resistant") {
		t.Fatalf("cold resistance missing: %v %v", notes, err)
	}
	_, notes, err = f.combat.Damage(testCampaign, "Imp", 10, CombatDamageOptions{DamageType: "fire"})
	if err != nil || !strings.Contains(strings.Join(notes, " "), "immune") {
		t.Fatalf("fire immunity missing: %v %v", notes, err)
	}
	_, notes, err = f.combat.Damage(testCampaign, "Imp", 5, CombatDamageOptions{DamageType: "radiant"})
	if err != nil || !strings.Contains(strings.Join(notes, " "), "vulnerable") {
		t.Fatalf("radiant vulnerability missing: %v %v", notes, err)
	}
	st, _ := f.store.LoadState(testCampaign)
	for _, cb := range st.Combat.Combatants {
		if cb.Name == "Imp" && cb.HPCurrent != 5 {
			t.Fatalf("Imp HP should be 5 (20-5-0-10): %+v", cb)
		}
	}

	// Opportunity attack consumes reaction; second attempt fails.
	oa, err := f.combat.OpportunityAttack(testCampaign, "Aria", "Imp", 5, "1d8+3", "slashing", false, true)
	if err != nil {
		t.Fatalf("opportunity attack: %v", err)
	}
	if oa["reaction_used"] != true {
		t.Fatalf("reaction not marked: %+v", oa)
	}
	if _, err := f.combat.OpportunityAttack(testCampaign, "Aria", "Imp", 5, "1d8+3", "slashing", false, true); err == nil {
		t.Fatal("expected reaction already used error")
	}

	// Next skips surprised Goblin in round 1 and rolls to round 2 (Aria turn),
	// resetting Aria's reaction.
	combat, err := f.combat.Next(testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if combat.Round != 1 || combat.Current().Name != "Imp" {
		t.Fatalf("expected Imp turn in round 1: %+v", combat)
	}
	combat, err = f.combat.Next(testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if combat.Round != 2 || combat.Current().Name != "Aria" {
		t.Fatalf("surprised Goblin should be skipped into round 2 Aria turn: round=%d current=%s", combat.Round, combat.Current().Name)
	}
	goblinSurprised := false
	for _, cb := range combat.Combatants {
		if cb.Name == "Goblin" {
			goblinSurprised = cb.Surprised
		}
	}
	if goblinSurprised {
		t.Fatal("Goblin should no longer be surprised")
	}
	if _, err := f.combat.OpportunityAttack(testCampaign, "Aria", "Imp", 5, "1d8+3", "slashing", false, true); err != nil {
		t.Fatalf("reaction should reset on Aria's turn: %v", err)
	}

	// Timed condition expires when the round rolls over (Aria round 2 ->
	// Imp -> Goblin -> Aria round 3).
	if _, err := f.combat.AddConditionRounds(testCampaign, "Aria", "poisoned", 1); err != nil {
		t.Fatal(err)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if !hasCondition(aria, "poisoned") {
		t.Fatal("poisoned condition not applied")
	}
	// Advance to Aria's next turn (3 calls: Imp, Goblin, Aria round 3).
	for i := 0; i < 3; i++ {
		if _, err := f.combat.Next(testCampaign); err != nil {
			t.Fatal(err)
		}
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if hasCondition(aria, "poisoned") {
		t.Fatalf("timed condition should expire on round rollover: %+v", aria.Conditions)
	}

	// Multiattack for a monster attacker without a character sheet.
	multi, err := f.combat.Multiattack(testCampaign, "Imp", "Goblin", 2, 5, "1d4+3", "bludgeoning", false, false, false, 1, true)
	if err != nil {
		t.Fatalf("multiattack: %v", err)
	}
	if rows, _ := multi["attacks"].([]map[string]any); len(rows) != 2 {
		t.Fatalf("multiattack should roll 2 attacks: %+v", multi)
	}
}

func TestEquipmentFeatsMulticlassMilestone(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "humano", "guerrero", 1)
	f.newCharacter(t, charSvc, "Borin", "humano", "guerrero", 1)
	equip := NewEquipmentService(f.sheets, f.store)

	if hits := equip.ItemLookup("Longsword", "weapon", "", 5); len(hits) == 0 {
		t.Fatal("item_lookup Longsword empty")
	}
	if _, err := f.sheets.CurrencyApply(testCampaign, "Aria", domain.Currency{GP: 100}); err != nil {
		t.Fatal(err)
	}
	buy, err := equip.Buy(testCampaign, "Aria", "Longsword", 1)
	if err != nil {
		t.Fatalf("shop_buy Longsword: %v", err)
	}
	if buy["total_gp"].(float64) <= 0 {
		t.Fatalf("longsword price wrong: %+v", buy)
	}
	aria, _ := f.sheets.Get(testCampaign, "Aria")
	if math.Abs(aria.Currency.TotalGP()-85) > 0.01 {
		t.Fatalf("currency after buying longsword = %.2f gp, want 85", aria.Currency.TotalGP())
	}
	hasSword := false
	for _, it := range aria.Inventory {
		if it.Name == "Longsword" {
			hasSword = true
		}
	}
	if !hasSword {
		t.Fatalf("Longsword missing from inventory: %+v", aria.Inventory)
	}
	if _, err := equip.Buy(testCampaign, "Aria", "Plate Armor", 1); err == nil {
		t.Fatal("expected insufficient funds for plate armor")
	}
	sell, err := equip.Sell(testCampaign, "Aria", "Longsword", 1, 0)
	if err != nil {
		t.Fatalf("shop_sell Longsword: %v", err)
	}
	if sell["total_gp"].(float64) != 7.5 {
		t.Fatalf("longsword sell price = %v, want 7.5", sell["total_gp"])
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if math.Abs(aria.Currency.TotalGP()-92.5) > 0.01 {
		t.Fatalf("currency after selling = %.2f, want 92.5", aria.Currency.TotalGP())
	}

	// Loot distribution: split coins and round-robin items.
	if _, err := equip.DistributeLoot(testCampaign, domain.Currency{GP: 10, SP: 5}, []LootItem{{Name: "Grappling Hook", Qty: 1}}, []string{"Aria", "Borin"}); err != nil {
		t.Fatalf("loot_distribute: %v", err)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	borin, _ := f.sheets.Get(testCampaign, "Borin")
	if math.Abs(aria.Currency.TotalGP()-97.8) > 0.01 { // 92.5 + 5gp + 3sp
		t.Fatalf("Aria currency after loot = %.2f, want 97.80", aria.Currency.TotalGP())
	}
	if math.Abs(borin.Currency.TotalGP()-5.2) > 0.01 {
		t.Fatalf("Borin currency after loot = %.2f, want 5.20", borin.Currency.TotalGP())
	}
	hasRope := func(c *domain.Character) bool {
		for _, it := range c.Inventory {
			if it.Name == "Grappling Hook" {
				return true
			}
		}
		return false
	}
	if !hasRope(aria) || hasRope(borin) {
		t.Fatalf("Grappling Hook should go to Aria only")
	}

	// Feat: pending ASI consumed by feat_select.
	if _, _, err := f.sheets.LevelUp(testCampaign, "Aria", LevelUpOptions{TargetLevel: 4}); err != nil {
		t.Fatal(err)
	}
	aria, _ = f.sheets.Get(testCampaign, "Aria")
	if !aria.ASIPending {
		t.Fatal("level 4 fighter should have ASI pending")
	}
	ch, _, err := f.sheets.SelectFeat(testCampaign, "Aria", "Sentinel")
	if err != nil {
		t.Fatalf("SelectFeat: %v", err)
	}
	if ch.ASIPending || !hasFeature(ch, "Sentinel") || len(ch.Feats) != 1 {
		t.Fatalf("feat not applied correctly: feats=%v pending=%v", ch.Feats, ch.ASIPending)
	}
	if _, _, err := f.sheets.SelectFeat(testCampaign, "Aria", "Lucky"); err == nil {
		t.Fatal("expected error selecting feat without pending ASI")
	}

	// Multiclass: fighter 1 + wizard 1 -> combined slots and features.
	borin, res, err := f.sheets.MulticlassAdd(testCampaign, "Borin", "mago", 1)
	if err != nil {
		t.Fatalf("MulticlassAdd: %v", err)
	}
	if borin.Level != 2 || borin.ClassLevels["guerrero"] != 1 || borin.ClassLevels["mago"] != 1 {
		t.Fatalf("multiclass levels wrong: level=%d classes=%+v", borin.Level, borin.ClassLevels)
	}
	if borin.SpellSlots["1"].Max != 2 || len(borin.Spells) == 0 || !hasFeature(borin, "Spellcasting") || !hasFeature(borin, "Second Wind") {
		t.Fatalf("multiclass features/slots wrong: slots=%+v spells=%d features=%+v", borin.SpellSlots, len(borin.Spells), borin.Features)
	}
	_ = res
	borin, _, err = f.sheets.MulticlassAdd(testCampaign, "Borin", "mago", 1)
	if err != nil {
		t.Fatalf("MulticlassAdd wizard 2: %v", err)
	}
	if borin.Level != 3 || borin.SpellSlots["1"].Max != 3 || !hasFeature(borin, "Arcane Tradition") {
		t.Fatalf("multiclass wizard 2 wrong: level=%d slots=%+v features=%+v", borin.Level, borin.SpellSlots, borin.Features)
	}
	if _, _, err := f.sheets.LevelUp(testCampaign, "Borin", LevelUpOptions{TargetLevel: 4}); err == nil {
		t.Fatal("expected LevelUp to refuse multiclassed character")
	}
	ms, err := f.sheets.MilestoneLevelUp(testCampaign, "Borin", "story milestone")
	if err != nil {
		t.Fatalf("MilestoneLevelUp: %v", err)
	}
	borin, _ = f.sheets.Get(testCampaign, "Borin")
	if borin.Level != 4 {
		t.Fatalf("milestone should reach level 4, got %d", borin.Level)
	}
	if _, ok := ms["results"].(map[string]any)["Borin"]; !ok {
		t.Fatalf("milestone results missing Borin: %+v", ms)
	}
}

func TestWorldTimeTravelDowntimeChaseRandomEncounter(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "humano", "mago", 1)
	dmg := NewDMGService(dice.NewSeeded(5), f.store, f.sheets)

	adv, err := dmg.AdvanceTime(testCampaign, 1, 2, 30, "test")
	if err != nil {
		t.Fatal(err)
	}
	if adv["to"] != "Day 2, 10:30" {
		t.Fatalf("time advance wrong: %+v", adv)
	}
	tr, err := dmg.TravelDay(testCampaign, "grassland", "normal", 1, 20, false)
	if err != nil {
		t.Fatalf("travel_day: %v", err)
	}
	if tr["miles_per_day"] != 24 || tr["navigation_dc"] != 5 || tr["lost_days"] != 0 {
		t.Fatalf("travel result wrong: %+v", tr)
	}
	st, _ := f.store.LoadState(testCampaign)
	if st.WorldDay != 3 {
		t.Fatalf("expected world day 3 after travel, got %d", st.WorldDay)
	}
	dt, err := dmg.Downtime(testCampaign, "Aria", "working", 2)
	if err != nil || dt["gold_earned"] != 4 {
		t.Fatalf("downtime working wrong: %+v err=%v", dt, err)
	}
	if _, err := dmg.Downtime(testCampaign, "Aria", "nonsense", 1); err == nil {
		t.Fatal("expected invalid downtime activity error")
	}

	// Chase: escape path.
	if _, err := dmg.StartChase(testCampaign, []string{"Aria"}, []string{"Goblin"}, 60, "wilderness"); err != nil {
		t.Fatal(err)
	}
	round, err := dmg.ChaseRound(testCampaign, 20, 5)
	if err != nil || round["escaped"] != true || round["active"] != false {
		t.Fatalf("chase escape wrong: %+v err=%v", round, err)
	}
	// Chase: catch path.
	if _, err := dmg.StartChase(testCampaign, []string{"Aria"}, []string{"Goblin"}, 20, "urban"); err != nil {
		t.Fatal(err)
	}
	round, err = dmg.ChaseRound(testCampaign, -100, 10)
	if err != nil || round["caught"] != true || round["active"] != false {
		t.Fatalf("chase catch wrong: %+v err=%v", round, err)
	}
	// Chase: manual end.
	if _, err := dmg.StartChase(testCampaign, []string{"Aria"}, []string{"Goblin"}, 90, "urban"); err != nil {
		t.Fatal(err)
	}
	if ended, err := dmg.EndChase(testCampaign, "gave up"); err != nil || ended["ended"] != true {
		t.Fatalf("chase_end wrong: %+v err=%v", ended, err)
	}
	if _, err := dmg.EndChase(testCampaign, "again"); err == nil {
		t.Fatal("expected no active chase error")
	}

	// Random encounter linked to encounter_check.
	enc, err := f.combat.RandomEncounter(testCampaign, "forest", []int{1, 1, 1, 1})
	if err != nil {
		t.Fatalf("random encounter: %v", err)
	}
	if enc["environment"] != "forest" || enc["difficulty"] == "" || enc["count"].(int) < 1 {
		t.Fatalf("random encounter wrong: %+v", enc)
	}
	if _, err := f.combat.RandomEncounter(testCampaign, "space", nil); err == nil {
		t.Fatal("expected invalid environment error")
	}
}

func TestLoreIndexCanonCheckSummarize(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Aria", "humano", "mago", 1)
	f.newCharacter(t, charSvc, "Borin", "humano", "guerrero", 1)

	// Lore markdown index.
	chDir := filepath.Join(f.dir, testCampaign, "chapters")
	if err := os.MkdirAll(chDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chDir, "chapter_01.md"), []byte("# The Sunken Gate\n\nThe Sunken Gate hides the Arkanum key behind a rune-locked door.\n\n## The Keeper\n\nThe Keeper guards the gate with old magic.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	idx, err := f.lore.BuildIndex(testCampaign)
	if err != nil {
		t.Fatalf("BuildIndex: %v", err)
	}
	if idx["documents"].(int) == 0 {
		t.Fatalf("index has no documents: %+v", idx)
	}
	hits, err := f.lore.SearchIndex(testCampaign, "Sunken Gate", 5)
	if err != nil || len(hits) == 0 || hits[0].Path != "chapters/chapter_01.md" {
		t.Fatalf("SearchIndex wrong: %+v err=%v", hits, err)
	}
	lookup, err := f.lore.Lookup(testCampaign, "Sunken Gate", 10)
	if err != nil {
		t.Fatal(err)
	}
	foundDoc := false
	for _, r := range lookup["results"].([]LookupResult) {
		if r.Kind == "document" {
			foundDoc = true
		}
	}
	if !foundDoc {
		t.Fatalf("lore_lookup should include indexed documents: %+v", lookup)
	}

	// Canon check: missing/transformed entities and key item holder conflict.
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2, CampaignID: testCampaign,
		Entities: []domain.CanonEntity{
			{ID: "loc-tower", Name: "Tower of Ash", Type: domain.EntityTypeLocation, CanonState: domain.EntityStateMissing, Connections: []string{}},
			{ID: "loc-mill", Name: "Old Mill", Type: domain.EntityTypeLocation, CanonState: domain.EntityStateTransformed, Connections: []string{}},
		},
	}
	if err := f.canon.Save(testCampaign, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lore.RevealClue(testCampaign, "clue-seed", "Seed clue", "act-1", false); err != nil {
		t.Fatal(err)
	}
	state, err := f.state.Load(t.Context(), testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	state.KeyItems = append(state.KeyItems, domain.KeyItem{ID: "item-key", Name: "Rusty Key", Holder: "Borin", SessionFound: 1})
	if err := f.state.Save(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	check1, _ := f.lore.CanonCheck(testCampaign, "We scout the Tower of Ash")
	if check1["status"] != "contradicts" {
		t.Fatalf("missing entity should contradict: %+v", check1)
	}
	check2, _ := f.lore.CanonCheck(testCampaign, "We return to the Old Mill")
	if check2["status"] != "contradicts" {
		t.Fatalf("transformed entity should contradict: %+v", check2)
	}
	check3, _ := f.lore.CanonCheck(testCampaign, "Aria holds the Rusty Key")
	if check3["status"] != "contradicts" {
		t.Fatalf("key item holder conflict should contradict: %+v", check3)
	}
	check4, _ := f.lore.CanonCheck(testCampaign, "Borin holds the Rusty Key")
	if check4["status"] != "ok" {
		t.Fatalf("correct holder should be ok: %+v", check4)
	}

	// Session summary from decisions + clues.
	if _, err := f.lore.RecordDecision(testCampaign, "dec-1", "Spare the prisoner", "Spared", "chapter", "player"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lore.RevealClue(testCampaign, "clue-2", "The rune opens the west gate", "act-1", true); err != nil {
		t.Fatal(err)
	}
	stateSvc := NewStateService(f.dir, f.chars, f.canon, f.state, f.store, f.sheets)
	sum, err := stateSvc.SummarizeSession(testCampaign, 1, true)
	if err != nil {
		t.Fatalf("SummarizeSession: %v", err)
	}
	if sum["applied"] != true || !strings.Contains(sum["summary"].(string), "Spare the prisoner") || !strings.Contains(sum["summary"].(string), "The rune opens the west gate") {
		t.Fatalf("session summary wrong: %+v", sum)
	}
	reloaded, err := f.state.Load(t.Context(), testCampaign)
	if err != nil {
		t.Fatal(err)
	}
	stored := ""
	for _, rec := range reloaded.SessionLog {
		if rec.SessionNum == 1 {
			stored = rec.Summary
		}
	}
	if !strings.Contains(stored, "Spare the prisoner") {
		t.Fatalf("summary not stored in session log: %q", stored)
	}
}
