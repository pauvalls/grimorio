package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

func setupKnowledgeHandlers(t *testing.T) (*KnowledgeHandlers, string) {
	t.Helper()
	dir := t.TempDir()
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	store := play.NewStore(dir)
	stateSvc := services.NewNarrativeStateService(stateRepo, canonRepo)
	stateSvc.SetCharacterRepository(charRepo)
	lore := services.NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	profile := services.NewProfileService(dir)
	expr := services.NewExpressionService(lore, profile, store, charRepo)
	ks := services.NewKnowledgeService(dir, lore, expr)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2, CampaignID: "knowledge-handler-test",
		Entities: []domain.CanonEntity{
			{ID: "npc-guard", Name: "Guardia Tome", Type: domain.EntityTypeNPC, Role: "guardia", CanonState: domain.EntityStateAlive, Connections: []string{}},
			{ID: "ent-neboa", Name: "Néboa", Type: domain.EntityTypeNPC, Role: "dama", CanonState: domain.EntityStateAlive, Secret: "Es la diosa del pacto", Connections: []string{}},
			{ID: "loc-faro", Name: "Punta Meiga", Type: domain.EntityTypeLocation, Role: "faro", CanonState: domain.EntityStateAlive, Connections: []string{}},
		},
		Facts: []domain.CanonFact{{ID: "fact-luz", Category: "faro", Statement: "El faro emite luz verde desde hace tres años."}}, Timeline: []domain.CanonTimelineEvent{}, Rules: []domain.CanonRule{}, Relationships: []domain.CanonRelationship{},
	}
	if err := canonRepo.Save("knowledge-handler-test", doc); err != nil {
		t.Fatal(err)
	}
	return NewKnowledgeHandlers(ks), "knowledge-handler-test"
}

func TestKnowledgeHandlersFlow(t *testing.T) {
	h, c := setupKnowledgeHandlers(t)
	ctx := context.Background()

	addRes, err := h.HandleNpcKnowledgeAdd()(ctx, newToolRequest("npc_knowledge_add", map[string]any{
		"campaign": c, "npc": "Guardia Tome", "claim": "Dicen que los barcos vuelven con la tripulación intacta",
		"subject_id": "rumor-barcos", "topics": []any{"barcos"}, "truth_status": "true", "certainty": "rumor",
	}))
	if err != nil || addRes.IsError {
		t.Fatalf("add failed: %v %v", err, addRes)
	}
	if txt := toolText(t, addRes); !strings.Contains(txt, `"certainty": "rumor"`) {
		t.Fatalf("add output unexpected: %s", txt)
	}
	getRes, err := h.HandleNpcKnowledgeGet()(ctx, newToolRequest("npc_knowledge_get", map[string]any{
		"campaign": c, "npc": "npc-guard", "topic": "barcos",
	}))
	if err != nil || getRes.IsError || !strings.Contains(toolText(t, getRes), `"count": 1`) {
		t.Fatalf("get failed: %v %v", err, getRes)
	}
	seedRes, err := h.HandleNpcKnowledgeSeed()(ctx, newToolRequest("npc_knowledge_seed", map[string]any{
		"campaign": c, "npc": "npc-guard", "mode": "canon",
	}))
	if err != nil || seedRes.IsError {
		t.Fatalf("seed failed: %v %v", err, seedRes)
	}
	briefRes, err := h.HandleNpcDialogueBrief()(ctx, newToolRequest("npc_dialogue_brief", map[string]any{
		"campaign": c, "npc": "npc-guard", "topic": "faro",
	}))
	if err != nil || briefRes.IsError {
		t.Fatalf("brief failed: %v %v", err, briefRes)
	}
	briefText := toolText(t, briefRes)
	if !strings.Contains(briefText, "hard_unknowns") || !strings.Contains(briefText, "Néboa") {
		t.Fatalf("brief should include hard unknown Néboa: %s", briefText)
	}
	// Check tool catches metagaming.
	checkRes, err := h.HandleNpcDialogueCheck()(ctx, newToolRequest("npc_dialogue_check", map[string]any{
		"campaign": c, "npc": "npc-guard", "text": "Néboa es la diosa que mantiene el pacto.",
	}))
	if err != nil || checkRes.IsError {
		t.Fatalf("check failed: %v %v", err, checkRes)
	}
	var check map[string]any
	if jerr := json.Unmarshal([]byte(toolText(t, checkRes)), &check); jerr != nil || check["valid"] != false {
		t.Fatalf("expected invalid dialogue check: %v %s", jerr, toolText(t, checkRes))
	}
	// Share + rumor + health.
	shareRes, err := h.HandleNpcKnowledgeShare()(ctx, newToolRequest("npc_knowledge_share", map[string]any{
		"campaign": c, "from_npc": "npc-guard", "to_npc": "npc-sailor", "claim": "El faro lleva tres años encendido", "mode": "rumor",
	}))
	if err != nil || shareRes.IsError || !strings.Contains(toolText(t, shareRes), "rumor_from:npc-guard") {
		t.Fatalf("share failed: %v %v", err, shareRes)
	}
	rumorRes, err := h.HandleNpcRumorGenerate()(ctx, newToolRequest("npc_rumor_generate", map[string]any{
		"campaign": c, "npc": "npc-guard", "topic": "Néboa", "count": float64(2), "save": true,
	}))
	if err != nil || rumorRes.IsError || !strings.Contains(toolText(t, rumorRes), `"saved": true`) {
		t.Fatalf("rumor generate failed: %v %v", err, rumorRes)
	}
	healthRes, err := h.HandleKnowledgeHealth()(ctx, newToolRequest("npc_knowledge_health", map[string]any{"campaign": c}))
	if err != nil || healthRes.IsError || !strings.Contains(toolText(t, healthRes), `"total_items"`) {
		t.Fatalf("health failed: %v %v", err, healthRes)
	}
}
