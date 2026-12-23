package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

func setupContinuityFixture(t *testing.T) (*knowledgeFixture, *ContinuityService) {
	t.Helper()
	f := newKnowledgeFixture(t)
	doc, err := f.canon.Load(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	doc.Entities = append(doc.Entities,
		domain.CanonEntity{ID: "npc-dead", Name: "Capitán Muerto", Type: domain.EntityTypeNPC, Role: "capitán", CanonState: domain.EntityStateDead, Connections: []string{}},
	)
	if err := f.canon.Save(knowledgeCampaign, doc); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := f.lore.stateService.Load(ctx, knowledgeCampaign)
	if err != nil || st == nil {
		st = &domain.NarrativeState{SchemaVersion: domain.SchemaVersionV2, CampaignID: knowledgeCampaign}
	}
	st.PartyLevel = 1
	st.CurrentChapter = "chapter-1"
	st.CurrentSession = 2
	st.ActiveQuests = []domain.QuestState{{ID: "q-1", Name: "Investigar el faro", Status: "active", SourceAct: "chapter-1"}}
	st.CompletedQuests = []domain.QuestState{{ID: "q-0", Name: "La campana", Status: "completed", SourceAct: "chapter-0"}}
	st.RevealedClues = []domain.RevealedClue{{ID: "clue-1", Description: "El faro emite luz verde", SourceAct: "chapter-1", SessionRevealed: 1}}
	if err := f.lore.stateService.Save(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := f.lore.store.UpdateState(knowledgeCampaign, func(live *play.LiveState) error {
		live.SessionNum = 2
		live.Scene.Location = "Puerto Redondo"
		live.Scene.Time = "Día 5, 21:30"
		live.Scene.Lighting = "moonlight"
		live.Scene.Goal = "Conseguir el cuaderno"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cs := NewContinuityService(f.dir, f.lore, f.svc)
	return f, cs
}

func TestCampaignThreadsCRUD(t *testing.T) {
	_, cs := setupContinuityFixture(t)
	th, err := cs.ThreadCreate(knowledgeCampaign, domain.CampaignThread{
		Title: "El cuaderno de Clara", Kind: "main", Stakes: "La Cofradía lo quemará",
		NextPressure: "La marea baja en 2 días", Topics: []string{"cuaderno", "clara"},
		RelatedQuests: []string{"q-1"}, RelatedNPCs: []string{"npc-tome"},
	})
	if err != nil {
		t.Fatalf("ThreadCreate: %v", err)
	}
	if th.ID == "" || th.Status != domain.ThreadStatusOpen || !th.Active {
		t.Fatalf("thread defaults wrong: %+v", th)
	}
	second, err := cs.ThreadCreate(knowledgeCampaign, domain.CampaignThread{Title: "Rumor del puerto", Kind: "faction_front"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := cs.ThreadList(knowledgeCampaign, "", true)
	if err != nil || len(list) != 2 {
		t.Fatalf("thread list: %v %+v", err, list)
	}
	ticked, err := cs.ThreadTick(knowledgeCampaign, th.ID, "La Cofradía envía a un espía")
	if err != nil || ticked.TickCount != 1 || ticked.Status != domain.ThreadStatusTicking || !ticked.Active {
		t.Fatalf("thread tick wrong: %v %+v", err, ticked)
	}
	updated, err := cs.ThreadUpdate(knowledgeCampaign, second.ID, ThreadUpdate{Status: "resolved", Stakes: "Nada"})
	if err != nil || updated.Status != domain.ThreadStatusResolved || updated.Active {
		t.Fatalf("thread update wrong: %v %+v", err, updated)
	}
	active, _ := cs.ThreadList(knowledgeCampaign, "", true)
	if len(active) != 1 || active[0].ID != th.ID {
		t.Fatalf("active filter wrong: %+v", active)
	}
	if got, err := cs.ThreadGet(knowledgeCampaign, th.ID); err != nil || got.Title != th.Title {
		t.Fatalf("ThreadGet: %v %+v", err, got)
	}
	if _, err := cs.ThreadCreate(knowledgeCampaign, domain.CampaignThread{}); err == nil {
		t.Fatal("expected empty title error")
	}
}

func TestSceneBriefAndSceneCheckDriftDetection(t *testing.T) {
	f, cs := setupContinuityFixture(t)
	th, err := cs.ThreadCreate(knowledgeCampaign, domain.CampaignThread{
		Title: "El cuaderno de Clara", Kind: "main", Stakes: "La Cofradía lo quemará",
		Topics: []string{"cuaderno", "clara"}, RelatedQuests: []string{"q-1"}, RelatedNPCs: []string{"npc-tome"},
	})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := cs.SceneBrief(knowledgeCampaign, "scene-14")
	if err != nil {
		t.Fatalf("SceneBrief: %v", err)
	}
	if brief["location"] != nil { // location lives under scene map
		t.Fatalf("unexpected top-level location")
	}
	scene := brief["scene"].(map[string]any)
	if scene["location"] != "Puerto Redondo" || scene["goal"] != "Conseguir el cuaderno" {
		t.Fatalf("scene brief scene wrong: %+v", scene)
	}
	if len(brief["active_threads"].([]map[string]any)) != 1 || brief["active_threads"].([]map[string]any)[0]["id"] != th.ID {
		t.Fatalf("scene brief missing active thread: %+v", brief["active_threads"])
	}
	if len(brief["active_quests"].([]map[string]any)) != 1 || len(brief["known_clues"].([]map[string]any)) != 1 {
		t.Fatalf("scene brief missing quests/clues: %+v", brief)
	}
	forbidden := brief["forbidden_spoilers"].([]string)
	foundNeboa := false
	for _, n := range forbidden {
		if n == "Néboa" {
			foundNeboa = true
		}
	}
	if !foundNeboa {
		t.Fatalf("Néboa should be a forbidden spoiler: %v", forbidden)
	}
	if brief["canon_revision"] == "" || !strings.Contains(brief["briefing"].(string), "Puerto Redondo") || !strings.Contains(brief["briefing"].(string), "El cuaderno de Clara") {
		t.Fatalf("scene briefing text wrong: %+v", brief)
	}

	// Valid scene referencing active thread and known names.
	ok, err := cs.SceneCheck(knowledgeCampaign, "Investigamos el cuaderno de Clara en el puerto.")
	if err != nil {
		t.Fatal(err)
	}
	if ok["valid"] != true {
		t.Fatalf("expected valid scene, got %+v", ok)
	}
	// Unknown proper name blocks.
	unknown, _ := cs.SceneCheck(knowledgeCampaign, "Entonces Zorvax aparece de la nada y exige el cuaderno.")
	if unknown["valid"] != false || !continuityIssuePresent(unknown["issues"], "ungrounded_entity") {
		t.Fatalf("expected ungrounded_entity block: %+v", unknown)
	}
	// Dead NPC blocks.
	dead, _ := cs.SceneCheck(knowledgeCampaign, "Capitán Muerto entra en la taberna y pide una bebida.")
	if dead["valid"] != false || !continuityIssuePresent(dead["issues"], "dead_npc_alive") {
		t.Fatalf("expected dead_npc_alive block: %+v", dead)
	}
	// Secret/level-gated reveal blocks.
	secret, _ := cs.SceneCheck(knowledgeCampaign, "Néboa es la diosa que mantiene el pacto con la niebla.")
	if secret["valid"] != false || !continuityIssuePresent(secret["issues"], "canon_conflict") {
		t.Fatalf("expected canon_conflict block: %+v", secret)
	}
	// Completed quest reopened blocks.
	quest, _ := cs.SceneCheck(knowledgeCampaign, "La campana vuelve a estar activa en el puerto.")
	if quest["valid"] != false || !continuityIssuePresent(quest["issues"], "resolved_quest_reopened") {
		t.Fatalf("expected resolved_quest_reopened block: %+v", quest)
	}
	// Location mismatch is detected without a transition, cleared with a movement verb.
	loc, _ := cs.SceneCheck(knowledgeCampaign, "Seguimos el cuaderno de Clara. Estamos en Punta Meiga.")
	if !continuityIssuePresent(loc["issues"], "location_mismatch") {
		t.Fatalf("expected location_mismatch: %+v", loc)
	}
	moved, _ := cs.SceneCheck(knowledgeCampaign, "Viajan a Punta Meiga siguiendo el cuaderno de Clara.")
	if continuityIssuePresent(moved["issues"], "location_mismatch") {
		t.Fatalf("movement verb should allow transition: %+v", moved)
	}
	// Off-thread warning.
	off, _ := cs.SceneCheck(knowledgeCampaign, "De pronto aparece un portal a la luna.")
	if !continuityIssuePresent(off["issues"], "off_thread") {
		t.Fatalf("expected off_thread: %+v", off)
	}

	// Drift report + state health summary + session briefing active threads.
	_ = f.lore.store.AppendEvent(&play.Event{CampaignID: knowledgeCampaign, Kind: "scene", Text: "Una escena sin check"})
	_ = f.lore.store.AppendEvent(&play.Event{CampaignID: knowledgeCampaign, Kind: "scene", Text: "Una escena con check", Data: map[string]any{"scene_check": map[string]any{"valid": true}}})
	_ = f.lore.store.AppendEvent(&play.Event{CampaignID: knowledgeCampaign, Kind: "npc_dialogue", Text: "Un diálogo sin check"})
	drift, err := cs.NarrativeDrift(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if drift["scenes_without_scene_check"].(int) < 1 || drift["dialogues_without_dialogue_check"].(int) < 1 || drift["scenes_with_scene_check"].(int) < 1 {
		t.Fatalf("drift report wrong: %+v", drift)
	}
	stateSvc := NewStateService(f.dir, f.lore.chars, f.lore.canonRepo, f.lore.stateService, f.lore.store, nil)
	stateSvc.SetKnowledgeService(f.svc)
	stateSvc.SetContinuityService(cs)
	health, err := stateSvc.Health(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	summary := health["summary"].(map[string]any)
	if summary["narrative_drift"] == nil {
		t.Fatalf("health missing narrative_drift: %+v", summary)
	}
	sb, err := stateSvc.SessionBriefing(knowledgeCampaign)
	if err != nil {
		t.Fatal(err)
	}
	if len(sb["active_threads"].([]domain.CampaignThread)) != 1 || !strings.Contains(sb["briefing"].(string), "Active threads") {
		t.Fatalf("session briefing missing active threads: %+v", sb)
	}
	// Metrics recorded for scene_brief/scene_check.
	metrics, _ := NewMetricsService(f.dir).Summary(knowledgeCampaign)
	raw, _ := json.Marshal(metrics)
	if !strings.Contains(string(raw), "scene_brief") || !strings.Contains(string(raw), "scene_check") {
		t.Fatalf("scene metrics missing: %s", raw)
	}
}

func continuityIssuePresent(v any, code string) bool {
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
