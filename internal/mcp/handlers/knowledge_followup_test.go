package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
)

func TestJournalAppendDialogueCheckAndRumorHookAndNpcGetSummary(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	ctx := context.Background()
	playJSONHandler := f.play.HandleJournalAppend()

	// Blocked dialogue: Julian Vane has a canon secret and no knowledge entry.
	blocked, err := playJSONHandler(ctx, newToolRequest("journal_append", map[string]any{
		"campaign": c, "kind": "npc_dialogue", "npc": "Julian Vane", "actor": "Julian Vane",
		"text": "Soy Julian Vane y el puerto me debe lealtad.",
	}))
	if err != nil || blocked.IsError {
		t.Fatalf("blocked journal call failed: %v %v", err, blocked)
	}
	var blockedOut map[string]any
	if jerr := json.Unmarshal([]byte(toolText(t, blocked)), &blockedOut); jerr != nil {
		t.Fatalf("blocked JSON: %v", jerr)
	}
	if blockedOut["saved"] != false || blockedOut["error"] != "npc_dialogue_check_failed" {
		t.Fatalf("expected blocked dialogue save, got %+v", blockedOut)
	}
	// Add public knowledge for Julian, then dialogue passes and saves.
	if _, err := f.knowledge.KnowledgeAdd(c, domain.NPCKnowledgeItem{
		NPCID: "npc-vane", Claim: "Julian Vane es consejero del puerto", SubjectID: "npc-vane",
		Topics: []string{"julian", "puerto"}, TruthStatus: "true", Certainty: "confirmed", SecretLevel: "public",
	}); err != nil {
		t.Fatal(err)
	}
	okRes, err := playJSONHandler(ctx, newToolRequest("journal_append", map[string]any{
		"campaign": c, "kind": "npc_dialogue", "npc": "Julian Vane", "actor": "Julian Vane",
		"text": "Soy Julian Vane, consejero del puerto.",
	}))
	if err != nil || okRes.IsError {
		t.Fatalf("allowed journal call failed: %v %v", err, okRes)
	}
	var okOut map[string]any
	if jerr := json.Unmarshal([]byte(toolText(t, okRes)), &okOut); jerr != nil {
		t.Fatalf("ok JSON: %v", jerr)
	}
	if okOut["kind"] != "npc_dialogue" {
		t.Fatalf("expected saved event, got %+v", okOut)
	}
	data, _ := okOut["data"].(map[string]any)
	if data == nil || data["dialogue_check"] == nil {
		t.Fatalf("dialogue_check not attached to event: %+v", okOut)
	}

	// Rumor journal event diffuses to an NPC with matching topics.
	before, _ := f.knowledge.KnowledgeGet(c, "npc-vane", "", true)
	if _, err := playJSONHandler(ctx, newToolRequest("journal_append", map[string]any{
		"campaign": c, "kind": "rumor", "text": "En el puerto corre el rumor de que el faro se apaga.",
	})); err != nil {
		t.Fatal(err)
	}
	after, _ := f.knowledge.KnowledgeGet(c, "npc-vane", "", true)
	if after["count"].(int) <= before["count"].(int) {
		t.Fatalf("expected rumor hook to add knowledge: before=%v after=%v", before["count"], after["count"])
	}

	// npc_get includes knowledge summary.
	res, err := f.play.HandleNpcGet()(ctx, newToolRequest("npc_get", map[string]any{"campaign": c, "npc": "Julian Vane"}))
	if err != nil || res.IsError {
		t.Fatalf("npc_get failed: %v %v", err, res)
	}
	txt := toolText(t, res)
	if !strings.Contains(txt, `"knowledge"`) || !strings.Contains(txt, `"rumors"`) || !strings.Contains(txt, `"hard_unknowns"`) {
		t.Fatalf("npc_get missing knowledge summary: %s", txt)
	}
}

func TestKnowledgeExportImportHandlers(t *testing.T) {
	h, c := setupKnowledgeHandlers(t)
	ctx := context.Background()
	if _, err := h.HandleNpcKnowledgeAdd()(ctx, newToolRequest("npc_knowledge_add", map[string]any{
		"campaign": c, "npc": "npc-guard", "claim": "El faro lleva tres años encendido", "subject_id": "fact-luz",
		"topics": []any{"faro"}, "certainty": "confirmed", "truth_status": "true",
	})); err != nil {
		t.Fatal(err)
	}
	expRes, err := h.HandleNpcKnowledgeExport()(ctx, newToolRequest("npc_knowledge_export", map[string]any{"campaign": c}))
	if err != nil || expRes.IsError {
		t.Fatalf("export failed: %v %v", err, expRes)
	}
	var state map[string]any
	if jerr := json.Unmarshal([]byte(toolText(t, expRes)), &state); jerr != nil {
		t.Fatalf("export JSON: %v", jerr)
	}
	if state["schema_version"] == nil || state["items"] == nil {
		t.Fatalf("export missing fields: %+v", state)
	}
	// Importing the same state is idempotent/skipped.
	impRes, err := h.HandleNpcKnowledgeImport()(ctx, newToolRequest("npc_knowledge_import", map[string]any{
		"campaign": c, "state": state,
	}))
	if err != nil || impRes.IsError {
		t.Fatalf("import failed: %v %v", err, impRes)
	}
	if txt := toolText(t, impRes); !strings.Contains(txt, `"imported": 0`) || !strings.Contains(txt, `"skipped": 1`) {
		t.Fatalf("expected idempotent import skip, got: %s", txt)
	}
	// Replace with a new claim.
	impRes2, err := h.HandleNpcKnowledgeImport()(ctx, newToolRequest("npc_knowledge_import", map[string]any{
		"campaign": c, "replace": true,
		"items": []any{map[string]any{
			"npc": "Guardia Tome", "claim": "El puerto cierra de noche", "subject_id": "fact-puerto",
			"topics": []any{"puerto"}, "truth_status": "true", "certainty": "believed",
		}},
	}))
	if err != nil || impRes2.IsError || !strings.Contains(toolText(t, impRes2), `"imported": 1`) {
		t.Fatalf("replace import failed: %v %v", err, impRes2)
	}
}
