package services

import (
	"strings"
	"testing"
	"time"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

func TestPlayablePrologueService_MultiCharacterHandoffAndChunks(t *testing.T) {
	f := setupPrologueFixture(t)
	if _, _, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", BackgroundID: "broken-oath",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Bram", Class: "picaro", Race: "humano", BackgroundID: "old-debt",
	}); err != nil {
		t.Fatal(err)
	}
	expression := NewExpressionService(f.lore, NewProfileService(f.dir), f.store, f.charRepo)
	f.prologue.SetExpressionService(expression)

	run, err := f.prologue.StartWithOptions(f.campaign, PrologueStartOptions{
		CharacterNames: []string{"Lyra", "Bram"},
	})
	if err != nil {
		t.Fatalf("StartWithOptions error: %v", err)
	}
	if len(run.Characters) != 2 || run.Character != "Lyra" {
		t.Fatalf("unexpected characters: %+v", run.Characters)
	}
	if len(run.Beats) != 4 {
		t.Fatalf("expected 4 beats (2 openings + roleplay + transition), got %d", len(run.Beats))
	}
	if run.Beats[0].Character != "Lyra" || run.Beats[0].Kind != "opening" {
		t.Fatalf("beat 1 should focus Lyra: %+v", run.Beats[0])
	}
	if run.Beats[1].Character != "Bram" || run.Beats[1].Kind != "opening" {
		t.Fatalf("beat 2 should focus Bram: %+v", run.Beats[1])
	}
	if run.Beats[2].Character != "" || run.Beats[2].Kind != "roleplay" {
		t.Fatalf("beat 3 should be a shared roleplay beat: %+v", run.Beats[2])
	}
	if run.Beats[3].Character != "" || run.Beats[3].Kind != "transition" {
		t.Fatalf("beat 4 should be a shared transition beat: %+v", run.Beats[3])
	}
	for i, beat := range run.Beats {
		if len(beat.SceneChunks) == 0 {
			t.Fatalf("beat %d missing TTS scene_chunks: %+v", i+1, beat)
		}
		for _, chunk := range beat.SceneChunks {
			if len(chunk) > 220 {
				t.Fatalf("beat %d chunk too long (%d chars): %q", i+1, len(chunk), chunk)
			}
		}
	}
	if run.Handout == nil || run.Handout.Title == "" || run.Handout.Content == "" || run.ArtPrompt == "" {
		t.Fatalf("run should carry handout and art prompt: handout=%+v art=%q", run.Handout, run.ArtPrompt)
	}

	// Actor attribution.
	if _, err := f.prologue.RespondWithActor(f.campaign, "Bram studies Captain Mira's hands.", "", "Bram"); err != nil {
		t.Fatalf("RespondWithActor error: %v", err)
	}
	run, _ = f.prologue.Load(f.campaign)
	if run.Current().Actor != "Bram" {
		t.Fatalf("actor not recorded: %+v", run.Current())
	}
	if _, err := f.prologue.RespondWithActor(f.campaign, "nope", "", "Ghost"); err == nil {
		t.Fatal("unknown actor should be rejected")
	}
	if _, err := f.prologue.RespondWithActor(f.campaign, "nope", "", "BRAM"); err != nil {
		t.Fatalf("actor match should be case-insensitive: %v", err)
	}

	for i := 0; i < 4; i++ {
		run, err = f.prologue.Advance(f.campaign, "")
		if err != nil {
			t.Fatalf("Advance %d error: %v", i+1, err)
		}
	}
	if run.Status != "ready" {
		t.Fatalf("expected ready after 4 beats, got %q", run.Status)
	}
	run, live, err := f.prologue.Finish(f.campaign, "Lyra and Bram settled their debts with Captain Mira.", []string{"Confronted Captain Mira", "Bram took the job"}, "Silverport docks", false)
	if err != nil {
		t.Fatalf("Finish error: %v", err)
	}
	if run.Handoff == nil || run.Handoff.Character != "Lyra" || run.Handoff.Location != "Silverport docks" {
		t.Fatalf("handoff missing/incomplete: %+v", run.Handoff)
	}
	if len(run.Handoff.BeatPlan) != 6 {
		t.Fatalf("expected 6-beat handoff plan, got %d: %+v", len(run.Handoff.BeatPlan), run.Handoff.BeatPlan)
	}
	if !strings.Contains(run.Handoff.BeatPlan[0], "Silverport docks") || !strings.Contains(run.Handoff.BeatPlan[0], "Lyra") {
		t.Fatalf("opener should carry character and location: %q", run.Handoff.BeatPlan[0])
	}
	if live == nil || live.SessionNum != 1 || live.Scene.Location != "Silverport docks" {
		t.Fatalf("live state not advanced: %+v", live)
	}
	events, err := f.store.QueryEvents(f.campaign, play.EventFilter{Kind: "beat_plan"})
	if err != nil || len(events) == 0 {
		t.Fatalf("expected beat_plan journal event from handoff integration: events=%v err=%v", events, err)
	}
}

func TestStateService_HealthBackgroundsAndPrologue(t *testing.T) {
	f := setupPrologueFixture(t)
	stateSvc := NewStateService(f.dir, f.charRepo, f.canonRepo, f.stateSvc, f.store, NewSheetService(f.charRepo, f.store, dice.NewRoller()))
	stateSvc.SetBackgroundService(f.backgrounds)
	stateSvc.SetPlayablePrologueService(f.prologue)

	// Backgrounds exist but no characters -> info.
	health, err := stateSvc.Health(f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHealthCode(health, "backgrounds_unused") {
		t.Fatalf("expected backgrounds_unused info: %+v", health["issues"])
	}

	// Character with a valid background.
	if _, _, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", BackgroundID: "broken-oath",
	}); err != nil {
		t.Fatal(err)
	}

	// Orphan refs + incomplete prologue kit.
	bad := domain.CampaignBackground{
		ID: "haunted-keep", Name: "The Haunted Keep", Pitch: "You served a ghost.",
		Description: "A keeper from a place that does not exist.",
		NPC:         "Ghost Contact", Location: "Nowhere Town",
	}
	if _, err := f.backgrounds.Save(f.campaign, []domain.CampaignBackground{bad}, false); err != nil {
		t.Fatal(err)
	}
	// Character referencing a missing background.
	orphanChar := &domain.Character{
		SchemaVersion: "3.0", CampaignID: f.campaign, Name: "Lost", Race: "humano",
		Class: "mago", Level: 1, Background: "Vanished", BackgroundID: "vanished-bg",
		Status: "alive", Skills: map[string]bool{"arcana": true},
		Inventory: []domain.Item{}, Features: []domain.Feature{}, Relationships: []domain.Relationship{},
	}
	if err := f.charRepo.Save(orphanChar); err != nil {
		t.Fatal(err)
	}

	// Stale active prologue run (old UpdatedAt + live session advanced).
	if _, err := f.prologue.Start(f.campaign, "Lyra", "", false); err != nil {
		t.Fatal(err)
	}
	run, _ := f.prologue.Load(f.campaign)
	run.UpdatedAt = time.Now().UTC().Add(-30 * 24 * time.Hour)
	if err := writeFileAtomic(f.prologue.path(f.campaign), mustJSONIndent(run)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.UpdateState(f.campaign, func(st *play.LiveState) error {
		st.SessionNum = 1
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	health, err = stateSvc.Health(f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"background_orphan_ref", "background_incomplete_prologue", "character_background_missing", "stale_prologue_run"} {
		if !hasHealthCode(health, code) {
			t.Fatalf("expected health issue %q; issues=%+v", code, health["issues"])
		}
	}

	// Force finish, then set live session back to 0 -> completed prologue with unset session.
	if _, _, err := f.prologue.Finish(f.campaign, "cut", nil, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.UpdateState(f.campaign, func(st *play.LiveState) error {
		st.SessionNum = 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	health, err = stateSvc.Health(f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHealthCode(health, "prologue_completed_session_unset") {
		t.Fatalf("expected prologue_completed_session_unset; issues=%+v", health["issues"])
	}
}

func hasHealthCode(health map[string]any, code string) bool {
	issues, ok := health["issues"].([]healthIssue)
	if !ok {
		return false
	}
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}
