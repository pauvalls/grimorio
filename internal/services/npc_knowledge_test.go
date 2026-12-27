package services

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
)

const knowledgeCampaign = "faro-test"

type knowledgeFixture struct {
	dir   string
	lore  *LoreService
	svc   *KnowledgeService
	canon *repository.MemoryCanonRepository
}

func newKnowledgeFixture(t *testing.T) *knowledgeFixture {
	t.Helper()
	dir := t.TempDir()
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	store := play.NewStore(dir)
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	stateSvc.SetCharacterRepository(charRepo)
	lore := NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	profile := NewProfileService(dir)
	expr := NewExpressionService(lore, profile, store, charRepo)
	svc := NewKnowledgeService(dir, lore, expr)
	lore.SetKnowledgeService(svc)

	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    knowledgeCampaign,
		Entities: []domain.CanonEntity{
			{ID: "npc-tome", Name: "Guardia Tome", Type: domain.EntityTypeNPC, Role: "guardia del puerto", CanonState: domain.EntityStateAlive, Connections: []string{}, Motivation: "Cumplir su ronda"},
			{ID: "npc-sailor", Name: "Marinero Xoán", Type: domain.EntityTypeNPC, Role: "marinero", CanonState: domain.EntityStateAlive, Connections: []string{}},
			{ID: "ent-neboa", Name: "Néboa", Type: domain.EntityTypeNPC, Role: "dama de la bruma", CanonState: domain.EntityStateAlive, Secret: "Es la diosa que mantiene el pacto de la luz", Connections: []string{}},
			{ID: "loc-faro", Name: "Punta Meiga", Type: domain.EntityTypeLocation, Role: "faro", CanonState: domain.EntityStateAlive, Connections: []string{}},
			{ID: "fac-cofradia", Name: "Cofradía", Type: domain.EntityTypeFaction, Role: "gremio de mareantes", CanonState: domain.EntityStateAlive, Connections: []string{}},
		},
		Facts: []domain.CanonFact{
			{ID: "fact-luz", Category: "faro", Statement: "El faro emite una luz verde desde hace tres años."},
			{ID: "fact-barcos", Category: "rumores", Statement: "Algunos barcos regresan con la tripulación intacta (dicen en el puerto)."},
		},
		Timeline: []domain.CanonTimelineEvent{}, Rules: []domain.CanonRule{}, Relationships: []domain.CanonRelationship{},
	}
	if err := canonRepo.Save(knowledgeCampaign, doc); err != nil {
		t.Fatal(err)
	}
	return &knowledgeFixture{dir: dir, lore: lore, svc: svc, canon: canonRepo}
}

func TestKnowledgeCRUDPersistenceAndSecretFilter(t *testing.T) {
	f := newKnowledgeFixture(t)
	it, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "Guardia Tome", Claim: "El faro lleva 3 años encendido", SubjectID: "fact-luz",
		Topics: []string{"faro", "luz"}, TruthStatus: "true", Certainty: "confirmed",
		Source: "witnessed", SecretLevel: "public",
	})
	if err != nil {
		t.Fatalf("KnowledgeAdd: %v", err)
	}
	if it.ID == "" || it.NPCID != "npc-tome" {
		t.Fatalf("unexpected item identity: %+v", it)
	}
	secret, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-tome", Claim: "Néboa mantiene el pacto", SubjectID: "ent-neboa",
		Topics: []string{"neboa"}, TruthStatus: "true", Certainty: "confirmed", SecretLevel: "secret",
		RevealCondition: &domain.KnowledgeRevealCondition{MinTrust: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	all, err := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "faro", true)
	if err != nil || all["count"].(int) != 1 {
		t.Fatalf("topic get: %v %+v", err, all)
	}
	full, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "", true)
	if full["count"].(int) != 2 {
		t.Fatalf("expected 2 items, got %+v", full)
	}
	public, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "", false)
	if public["count"].(int) != 1 {
		t.Fatalf("include_secret=false leaked secret: %+v", public)
	}
	// Reopen from disk with a fresh service to verify persistence.
	fresh := NewKnowledgeService(f.dir, f.lore)
	reloaded, err := fresh.KnowledgeGet(knowledgeCampaign, "npc-tome", "", true)
	if err != nil || reloaded["count"].(int) != 2 {
		t.Fatalf("reload persistence failed: %v %+v", err, reloaded)
	}
	// Update and remove.
	upd, err := f.svc.KnowledgeUpdateItem(knowledgeCampaign, it.ID, KnowledgeUpdate{Certainty: "rumor", Notes: "lo vio de noche"})
	if err != nil || upd.Certainty != "rumor" || upd.Notes != "lo vio de noche" {
		t.Fatalf("update failed: %v %+v", err, upd)
	}
	if err := f.svc.KnowledgeRemove(knowledgeCampaign, secret.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "", true)
	if after["count"].(int) != 1 {
		t.Fatalf("remove failed: %+v", after)
	}
	if _, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{NPCID: "npc-tome", Claim: "   "}); err == nil {
		t.Fatal("expected blank claim error")
	}
}

func TestKnowledgeSeedBriefAndDialogueCheckGuardExample(t *testing.T) {
	f := newKnowledgeFixture(t)
	res, err := f.svc.KnowledgeSeed(knowledgeCampaign, "npc-tome", "canon", false)
	if err != nil {
		t.Fatalf("KnowledgeSeed: %v", err)
	}
	if res["added"].(int) < 3 {
		t.Fatalf("expected seeded facts/entities, got %+v", res)
	}
	// Seeding again is idempotent.
	again, err := f.svc.KnowledgeSeed(knowledgeCampaign, "npc-tome", "canon", false)
	if err != nil || again["added"].(int) != 0 {
		t.Fatalf("seed should be idempotent: %v %+v", err, again)
	}
	// Guard's seeded knowledge must not contain Néboa (secret entity).
	items, _ := f.svc.KnowledgeGet(knowledgeCampaign, "Guardia Tome", "", true)
	for _, raw := range items["items"].([]map[string]any) {
		if raw["subject_id"] == "ent-neboa" {
			t.Fatalf("seed leaked secret entity: %+v", raw)
		}
	}
	brief, err := f.svc.DialogueBrief(knowledgeCampaign, "Guardia Tome", "", 0, "", false, 8)
	if err != nil {
		t.Fatalf("DialogueBrief: %v", err)
	}
	if brief["empty"] == true {
		t.Fatalf("brief unexpectedly empty: %+v", brief)
	}
	hardUnknowns := brief["hard_unknowns"].([]map[string]any)
	foundNeboa := false
	for _, u := range hardUnknowns {
		if u["name"] == "Néboa" {
			foundNeboa = true
		}
	}
	if !foundNeboa {
		t.Fatalf("expected Néboa in hard_unknowns: %+v", hardUnknowns)
	}
	if len(brief["rumors"].([]map[string]any)) == 0 {
		t.Fatalf("expected seeded ship rumor: %+v", brief["rumors"])
	}
	if _, ok := brief["npc_brief"]; !ok {
		t.Fatalf("expected npc_brief voice block: %+v", brief)
	}
	// Player-safe brief hides hard unknowns and secrets.
	safe, err := f.svc.DialogueBrief(knowledgeCampaign, "Guardia Tome", "", 0, "", true, 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(safe["hard_unknowns"].([]map[string]any)) != 0 {
		t.Fatalf("player_safe leaked hard unknowns: %+v", safe["hard_unknowns"])
	}
	// Secret leak check: guard does not know Néboa.
	chk, err := f.svc.DialogueCheck(knowledgeCampaign, "Guardia Tome", "La luz verde es cosa de Néboa.")
	if err != nil {
		t.Fatalf("DialogueCheck: %v", err)
	}
	if chk["valid"] != false || !issueCodePresent(chk["issues"], "npc_does_not_know") {
		t.Fatalf("expected npc_does_not_know: %+v", chk)
	}
	// Hedged rumor is valid.
	ok, _ := f.svc.DialogueCheck(knowledgeCampaign, "Guardia Tome", "Dicen que algunos barcos regresan con la tripulación intacta.")
	if ok["valid"] != true || issueCodePresent(ok["issues"], "rumor_asserted_as_fact") {
		t.Fatalf("hedged rumor should pass: %+v", ok)
	}
	// Unhedged rumor warns.
	warn, _ := f.svc.DialogueCheck(knowledgeCampaign, "Guardia Tome", "Algunos barcos regresan con la tripulación intacta.")
	if !issueCodePresent(warn["issues"], "rumor_asserted_as_fact") {
		t.Fatalf("expected rumor_asserted_as_fact warning: %+v", warn)
	}
}

func issueCodePresent(v any, code string) bool {
	issues, ok := v.([]domain.CheckResult)
	if !ok {
		return false
	}
	for _, it := range issues {
		if it.Code == code {
			return true
		}
	}
	return false
}

func TestKnowledgeShareRumorGenerateAndHealth(t *testing.T) {
	f := newKnowledgeFixture(t)
	guard, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-tome", Claim: "El faro se encendió hace tres años", SubjectID: "fact-luz",
		TruthStatus: "true", Certainty: "confirmed", Source: "witnessed",
	})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := f.svc.KnowledgeShare(KnowledgeShareOptions{
		Campaign: knowledgeCampaign, FromNPC: "Guardia Tome", ToNPC: "Marinero Xoán", ItemID: guard.ID, Mode: "rumor",
	})
	if err != nil {
		t.Fatalf("share: %v", err)
	}
	if shared.NPCID != "npc-sailor" || shared.Certainty != "rumor" || shared.Source != "rumor_from:npc-tome" || shared.ID == guard.ID {
		t.Fatalf("share transform wrong: %+v", shared)
	}
	if _, err := f.svc.KnowledgeShare(KnowledgeShareOptions{
		Campaign: knowledgeCampaign, FromNPC: "Guardia Tome", ToNPC: "Marinero Xoán", Claim: "El puerto cierra de noche", Mode: "direct",
	}); err != nil {
		t.Fatalf("share claim: %v", err)
	}
	rumors, err := f.svc.RumorGenerate(knowledgeCampaign, "npc-tome", "ent-neboa", "Néboa", 2, true)
	if err != nil || rumors["count"].(int) != 2 || rumors["saved"] != true {
		t.Fatalf("rumor generate: %v %+v", err, rumors)
	}
	health, err := f.svc.KnowledgeHealth(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if health["total_items"].(int) < 4 || health["secrets"].(int) != 0 {
		t.Fatalf("health wrong: %+v", health)
	}
	// Guard and sailor have knowledge; Néboa (canon NPC) does not.
	without := health["npcs_without_knowledge"].([]string)
	found := false
	for _, n := range without {
		if n == "Néboa" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Néboa in npcs_without_knowledge: %+v", without)
	}
}

func TestKnowledgeSeedMarkdownAndAuto(t *testing.T) {
	f := newKnowledgeFixture(t)
	npcDir := filepath.Join(f.dir, knowledgeCampaign, "npcs")
	if err := os.MkdirAll(npcDir, 0755); err != nil {
		t.Fatal(err)
	}
	md := "# NPCs\n\n## Guardia Tome\n\n### Lo que sabe\n\n- El puerto tiene tres muelles\n- Rumor: el faro atrae a los ahogados\n"
	if err := os.WriteFile(filepath.Join(npcDir, "guardia.md"), []byte(md), 0644); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.KnowledgeSeed(knowledgeCampaign, "Guardia Tome", "markdown", false)
	if err != nil || res["added"].(int) != 2 {
		t.Fatalf("markdown seed: %v %+v", err, res)
	}
	got, _ := f.svc.KnowledgeGet(knowledgeCampaign, "Guardia Tome", "", true)
	if got["count"].(int) != 2 {
		t.Fatalf("expected 2 markdown items, got %+v", got)
	}
	// auto adds canon facts/entities on top without duplicating markdown claims.
	auto, err := f.svc.KnowledgeSeed(knowledgeCampaign, "Guardia Tome", "auto", false)
	if err != nil || auto["added"].(int) < 2 {
		t.Fatalf("auto seed: %v %+v", err, auto)
	}
	// verify at least one markdown rumor has certainty rumor
	items, _ := f.svc.KnowledgeGet(knowledgeCampaign, "Guardia Tome", "ahogados", true)
	if items["count"].(int) != 1 {
		t.Fatalf("rumor search failed: %+v", items)
	}
	_ = context.Background()
}

func TestKnowledgePropagationHooksAndBriefingSummary(t *testing.T) {
	f := newKnowledgeFixture(t)
	// Guard already has knowledge about the lighthouse; clue diffusion should reach him.
	if _, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-tome", Claim: "El faro lleva tres años encendido", SubjectID: "fact-luz",
		Topics: []string{"faro", "luz"}, TruthStatus: "true", Certainty: "confirmed", SecretLevel: "public",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-sailor", Claim: "Xoán conoce el faro y el puerto", SubjectID: "self",
		Topics: []string{"faro", "puerto"}, TruthStatus: "true", Certainty: "confirmed", SecretLevel: "public",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lore.RevealClue(knowledgeCampaign, "clue-faro", "El faro emite una luz verde que no guía a los barcos", "act-1", false); err != nil {
		t.Fatalf("RevealClue: %v", err)
	}
	guardItems, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "clue-faro", true)
	if guardItems["count"].(int) != 1 {
		t.Fatalf("expected clue hook to add knowledge to guard: %+v", guardItems)
	}
	first := guardItems["items"].([]map[string]any)[0]
	if first["source"] != "revealed_clue:clue-faro" || first["certainty"] != "rumor" {
		t.Fatalf("clue diffusion metadata wrong: %+v", first)
	}

	// Time advance spreads existing public rumor to NPCs sharing a topic.
	rumor, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-tome", Claim: "El faro atrae barcos perdidos", SubjectID: "rumor-faro",
		Topics: []string{"faro", "barcos"}, TruthStatus: "uncertain", Certainty: "rumor", SecretLevel: "public",
	})
	if err != nil {
		t.Fatal(err)
	}
	dmg := NewOptionalRulesService(dice.NewSeeded(3), f.lore.store, nil)
	dmg.SetKnowledgeService(f.svc)
	if _, err := dmg.AdvanceTime(knowledgeCampaign, 1, 0, 0, "test day"); err != nil {
		t.Fatalf("AdvanceTime: %v", err)
	}
	sailorItems, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-sailor", "barcos", true)
	if sailorItems["count"].(int) == 0 {
		t.Fatalf("expected time hook to spread rumor to sailor: %+v", sailorItems)
	}
	foundSpread := false
	for _, raw := range sailorItems["items"].([]map[string]any) {
		if raw["source"] == "rumor_from:npc-tome" && raw["id"] != rumor.ID {
			foundSpread = true
		}
	}
	if !foundSpread {
		t.Fatalf("time propagation metadata missing: %+v", sailorItems["items"])
	}

	// session_briefing includes knowledge summary.
	stateSvc := NewStateService(f.dir, f.lore.chars, f.lore.canonRepo, f.lore.stateService, f.lore.store, nil)
	stateSvc.SetKnowledgeService(f.svc)
	brief, err := stateSvc.SessionBriefing(knowledgeCampaign)
	if err != nil {
		t.Fatalf("SessionBriefing: %v", err)
	}
	if brief["npc_knowledge"] == nil || !strings.Contains(brief["briefing"].(string), "NPC knowledge") {
		t.Fatalf("briefing missing NPC knowledge summary: %+v", brief)
	}

	// npc_get-style summary.
	sum, err := f.svc.NpcKnowledgeSummary(knowledgeCampaign, "npc-tome")
	if err != nil || sum["count"].(int) < 2 || sum["rumors"].(int) < 1 {
		t.Fatalf("summary wrong: %v %+v", err, sum)
	}

	// Metrics record brief + check.
	if _, err := f.svc.DialogueBrief(knowledgeCampaign, "npc-tome", "", 0, "", false, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DialogueCheck(knowledgeCampaign, "npc-tome", "Dicen que el faro atrae barcos perdidos."); err != nil {
		t.Fatal(err)
	}
	metrics, err := NewMetricsService(f.dir).Summary(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(metrics)
	if !strings.Contains(string(raw), "npc_dialogue_brief") || !strings.Contains(string(raw), "npc_dialogue_check") {
		t.Fatalf("knowledge metrics missing: %s", raw)
	}
}

func TestKnowledgeExportImportService(t *testing.T) {
	f := newKnowledgeFixture(t)
	if _, err := f.svc.KnowledgeAdd(knowledgeCampaign, domain.NPCKnowledgeItem{
		NPCID: "npc-tome", Claim: "El faro lleva tres años", SubjectID: "fact-luz",
		Topics: []string{"faro"}, TruthStatus: "true", Certainty: "confirmed",
	}); err != nil {
		t.Fatal(err)
	}
	exported, err := f.svc.KnowledgeExport(knowledgeCampaign)
	if err != nil || len(exported.Items) != 1 || exported.Revision == 0 {
		t.Fatalf("export wrong: %v %+v", err, exported)
	}
	// Importing same state skips duplicate.
	res, err := f.svc.KnowledgeImport(knowledgeCampaign, exported.Items, false)
	if err != nil || res["imported"].(int) != 0 || res["skipped"].(int) != 1 {
		t.Fatalf("idempotent import wrong: %v %+v", err, res)
	}
	// Replace import resolves NPC name to canonical ID.
	res2, err := f.svc.KnowledgeImport(knowledgeCampaign, []domain.NPCKnowledgeItem{{
		NPCID: "Guardia Tome", Claim: "El puerto cierra de noche", SubjectID: "fact-puerto",
		Topics: []string{"puerto"}, TruthStatus: "true", Certainty: "believed",
	}}, true)
	if err != nil || res2["imported"].(int) != 1 || res2["total_items"].(int) != 1 {
		t.Fatalf("replace import wrong: %v %+v", err, res2)
	}
	got, _ := f.svc.KnowledgeGet(knowledgeCampaign, "npc-tome", "", true)
	if got["count"].(int) != 1 {
		t.Fatalf("expected only replaced item: %+v", got)
	}
	items := got["items"].([]map[string]any)
	if items[0]["npc_id"] != "npc-tome" {
		t.Fatalf("import did not resolve npc name: %+v", items[0])
	}
}
