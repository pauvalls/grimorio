package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestContinuityHandlersThreadsSceneBriefCheckAndJournalIntegration(t *testing.T) {
	f := setupPlayHandlerFixture(t)
	c := f.campaign
	ctx := context.Background()
	ch := NewContinuityHandlers(f.continuity)

	// thread_create
	createRes, err := ch.HandleThreadCreate()(ctx, newToolRequest("thread_create", map[string]any{
		"campaign": c, "title": "El cuaderno de Clara", "kind": "main", "stakes": "La Cofradía lo quemará",
		"topics": []any{"cuaderno", "clara"}, "related_npcs": []any{"Julian Vane"},
	}))
	if err != nil || createRes.IsError {
		t.Fatalf("thread_create failed: %v %v", err, createRes)
	}
	createText := toolText(t, createRes)
	if !strings.Contains(createText, "El cuaderno de Clara") {
		t.Fatalf("thread_create output: %s", createText)
	}
	// thread_list
	listRes, err := ch.HandleThreadList()(ctx, newToolRequest("thread_list", map[string]any{"campaign": c, "active_only": true}))
	if err != nil || listRes.IsError || !strings.Contains(toolText(t, listRes), `"count": 1`) {
		t.Fatalf("thread_list failed: %v %s", err, toolText(t, listRes))
	}
	// Extract thread ID via JSON.
	var created struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	_ = json.Unmarshal([]byte(createText), &created)
	if created.Thread.ID == "" {
		t.Fatalf("missing thread id: %s", createText)
	}
	// thread_tick
	tickRes, err := ch.HandleThreadTick()(ctx, newToolRequest("thread_tick", map[string]any{
		"campaign": c, "thread_id": created.Thread.ID, "note": "Llega un espía",
	}))
	if err != nil || tickRes.IsError || !strings.Contains(toolText(t, tickRes), `"tick_count": 1`) {
		t.Fatalf("thread_tick failed: %v %s", err, toolText(t, tickRes))
	}
	// thread_update
	updRes, err := ch.HandleThreadUpdate()(ctx, newToolRequest("thread_update", map[string]any{
		"campaign": c, "thread_id": created.Thread.ID, "stakes": "La Cofradía lo quemará al amanecer",
	}))
	if err != nil || updRes.IsError || !strings.Contains(toolText(t, updRes), "amanecer") {
		t.Fatalf("thread_update failed: %v %s", err, toolText(t, updRes))
	}

	// scene_brief
	briefRes, err := ch.HandleSceneBrief()(ctx, newToolRequest("scene_brief", map[string]any{"campaign": c, "scene_id": "scene-1"}))
	if err != nil || briefRes.IsError {
		t.Fatalf("scene_brief failed: %v %v", err, briefRes)
	}
	briefText := toolText(t, briefRes)
	if !strings.Contains(briefText, "El cuaderno de Clara") || !strings.Contains(briefText, "canon_revision") {
		t.Fatalf("scene_brief output unexpected: %s", briefText)
	}

	// scene_check: valid thread-referenced line, invalid unknown proper name.
	okRes, err := ch.HandleSceneCheck()(ctx, newToolRequest("scene_check", map[string]any{
		"campaign": c, "text": "Investigamos el cuaderno de Clara en el puerto.",
	}))
	if err != nil || okRes.IsError || !strings.Contains(toolText(t, okRes), `"valid": true`) {
		t.Fatalf("scene_check valid failed: %v %s", err, toolText(t, okRes))
	}
	badRes, err := ch.HandleSceneCheck()(ctx, newToolRequest("narration_check", map[string]any{
		"campaign": c, "text": "Entonces Zorvax aparece de la nada.",
	}))
	if err != nil || badRes.IsError || !strings.Contains(toolText(t, badRes), "ungrounded_entity") {
		t.Fatalf("scene_check invalid failed: %v %s", err, toolText(t, badRes))
	}

	// journal_append scene runs scene_check: valid saved with check attached, invalid blocked.
	okAppend, err := f.play.HandleJournalAppend()(ctx, newToolRequest("journal_append", map[string]any{
		"campaign": c, "kind": "scene", "text": "Investigamos el cuaderno de Clara en el puerto.",
	}))
	if err != nil || okAppend.IsError {
		t.Fatalf("scene append failed: %v %v", err, okAppend)
	}
	var appended map[string]any
	_ = json.Unmarshal([]byte(toolText(t, okAppend)), &appended)
	data, _ := appended["data"].(map[string]any)
	if data == nil || data["scene_check"] == nil {
		t.Fatalf("scene_check not attached: %+v", appended)
	}
	blocked, err := f.play.HandleJournalAppend()(ctx, newToolRequest("journal_append", map[string]any{
		"campaign": c, "kind": "narration", "text": "Entonces Zorvax aparece de la nada y ataca.",
	}))
	if err != nil || blocked.IsError {
		t.Fatalf("blocked scene call failed: %v %v", err, blocked)
	}
	if txt := toolText(t, blocked); !strings.Contains(txt, `"saved": false`) || !strings.Contains(txt, "scene_check_failed") {
		t.Fatalf("expected blocked scene append, got: %s", txt)
	}

	// state_health exposes narrative_drift and session_briefing active_threads.
	healthRes, err := f.state.HandleStateHealth()(ctx, newToolRequest("state_health", map[string]any{"campaign": c}))
	if err != nil || healthRes.IsError || !strings.Contains(toolText(t, healthRes), "narrative_drift") {
		t.Fatalf("state_health missing narrative_drift: %v %s", err, toolText(t, healthRes))
	}
	sbRes, err := f.state.HandleSessionBriefing()(ctx, newToolRequest("session_briefing", map[string]any{"campaign": c}))
	if err != nil || sbRes.IsError || !strings.Contains(toolText(t, sbRes), "active_threads") {
		t.Fatalf("session_briefing missing active_threads: %v %s", err, toolText(t, sbRes))
	}
}
