package services

import (
	"context"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
)

type prologueFixture struct {
	dir         string
	campaign    string
	charRepo    repository.CharacterRepository
	canonRepo   repository.CanonRepository
	stateSvc    *NarrativeStateService
	store       *play.Store
	backgrounds *BackgroundService
	charLore    *CharacterLoreService
	lore        *LoreService
	prologue    *PlayablePrologueService
}

func setupPrologueFixture(t *testing.T) *prologueFixture {
	t.Helper()
	dir := t.TempDir()
	campaign := "port-campaign"
	canonRepo := repository.NewMemoryCanonRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	store := play.NewStore(dir)
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	lore := NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	backgrounds := NewBackgroundService(dir, canonRepo)
	charLore := NewCharacterLoreService(charRepo, canonRepo, stateSvc, store)
	charLore.SetBackgroundService(backgrounds)
	prologue := NewPlayablePrologueService(dir, store, backgrounds, charRepo, stateSvc, lore)

	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaign,
		Entities: []domain.CanonEntity{
			{ID: "npc-mira", Name: "Captain Mira", Type: domain.EntityTypeNPC, Role: "ally", CanonState: domain.EntityStateAlive},
			{ID: "loc-port", Name: "Silverport", Type: domain.EntityTypeLocation, Role: "setting", CanonState: domain.EntityStateAlive},
			{ID: "npc-ash", Name: "The Ash King", Type: domain.EntityTypeNPC, Role: "villain", CanonState: domain.EntityStateAlive},
		},
	}
	if err := canonRepo.Save(campaign, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := backgrounds.Generate(campaign, "en", 0); err != nil {
		t.Fatal(err)
	}
	return &prologueFixture{
		dir: dir, campaign: campaign, charRepo: charRepo, canonRepo: canonRepo,
		stateSvc: stateSvc, store: store, backgrounds: backgrounds,
		charLore: charLore, lore: lore, prologue: prologue,
	}
}

func TestCharacterLoreService_BackgroundCreation(t *testing.T) {
	f := setupPrologueFixture(t)
	ch, res, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", Level: 1,
		BackgroundID: "broken-oath", Alignment: "NG", PlayerName: "Ana",
	})
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if ch.BackgroundID != "broken-oath" {
		t.Fatalf("expected BackgroundID broken-oath, got %q", ch.BackgroundID)
	}
	if ch.Background != "The Broken Oath" {
		t.Fatalf("expected display name, got %q", ch.Background)
	}
	if !ch.Skills["athletics"] || !ch.Skills["insight"] {
		t.Fatalf("background skills not applied: %+v", ch.Skills)
	}
	foundFeature := false
	for _, ft := range ch.Features {
		if ft.Source == "background" && ft.Name == "Old Watchman's Eye" {
			foundFeature = true
		}
	}
	if !foundFeature {
		t.Fatalf("background feature not applied: %+v", ch.Features)
	}
	invBlob := ""
	foundPackItem, foundContainer := false, false
	for _, it := range ch.Inventory {
		invBlob += it.Name + "|"
		if it.Name == "Rusted badge of office" && it.Weight == 0.1 && it.Container == "Backpack" && it.Description != "" {
			foundPackItem = true
		}
		if it.Name == "Backpack" && it.Type == "container" && it.Weight == 2 {
			foundContainer = true
		}
	}
	if !strings.Contains(invBlob, "Rusted badge of office") || !strings.Contains(invBlob, "Silverport") {
		t.Fatalf("background equipment not applied: %s", invBlob)
	}
	if !foundPackItem || !foundContainer {
		t.Fatalf("background equipment pack metadata not applied (item=%v container=%v): %+v", foundPackItem, foundContainer, ch.Inventory)
	}
	if len(ch.Languages) == 0 || ch.Languages[0] != "Common" {
		t.Fatalf("background languages not applied: %+v", ch.Languages)
	}
	if len(ch.Personality.Traits) == 0 || ch.Personality.Traits[0] != "I check the exits before I sit down." {
		t.Fatalf("background trait not applied: %+v", ch.Personality.Traits)
	}
	if len(ch.Secrets) == 0 || !strings.Contains(ch.Secrets[0], "Silverport") {
		t.Fatalf("background secret not applied: %+v", ch.Secrets)
	}
	if len(ch.BackstoryHooks) == 0 || !strings.Contains(ch.BackstoryHooks[0], "Captain Mira") {
		t.Fatalf("background hook not applied: %+v", ch.BackstoryHooks)
	}
	foundRel := false
	for _, rel := range ch.Relationships {
		if rel.EntityName == "Captain Mira" && rel.EntityID == "npc-mira" && rel.Type == "ally" {
			foundRel = true
		}
	}
	if !foundRel {
		t.Fatalf("background NPC relationship not applied: %+v", ch.Relationships)
	}
	if _, ok := res["background"]; !ok {
		t.Fatalf("result should include background: %+v", res)
	}
}

func TestCharacterLoreService_BackgroundInCanonFact(t *testing.T) {
	f := setupPrologueFixture(t)
	if _, _, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Bram", Class: "picaro", Race: "humano", BackgroundID: "old-debt",
	}); err != nil {
		t.Fatal(err)
	}
	doc, err := f.canonRepo.Load(f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, fact := range doc.Facts {
		if fact.ID == "fact-pc-bram" && strings.Contains(fact.Statement, "The Old Debt") {
			found = true
		}
	}
	if !found {
		t.Fatalf("canon fact should mention campaign background: %+v", doc.Facts)
	}
}

func TestPlayablePrologueService_HappyPath(t *testing.T) {
	f := setupPrologueFixture(t)
	if _, _, err := f.charLore.Create(f.campaign, CharacterCreationOptions{
		Name: "Lyra", Class: "guerrero", Race: "humano", BackgroundID: "broken-oath",
	}); err != nil {
		t.Fatal(err)
	}

	run, err := f.prologue.Start(f.campaign, "Lyra", "", false)
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	if run.Status != "active" || len(run.Beats) != 3 {
		t.Fatalf("unexpected run: %+v", run)
	}
	if run.BackgroundID != "broken-oath" || run.BackgroundName != "The Broken Oath" {
		t.Fatalf("unexpected background binding: %+v", run)
	}
	first := run.Current()
	if first == nil || first.Kind != "opening" || first.Status != "active" {
		t.Fatalf("unexpected first beat: %+v", first)
	}
	if !strings.Contains(first.Scene, "Silverport") || !strings.Contains(first.Prompt, "Captain Mira") {
		t.Fatalf("opening beat should derive from background kit: %+v", first)
	}
	if first.DMNotes == "" || !strings.Contains(first.DMNotes, "Secret:") {
		t.Fatalf("DM notes should carry the secret: %q", first.DMNotes)
	}

	// Idempotent start returns the same run.
	again, err := f.prologue.Start(f.campaign, "Lyra", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !again.StartedAt.Equal(run.StartedAt) || again.CurrentBeat != 0 {
		t.Fatalf("Start() should be idempotent while active")
	}

	live, err := f.store.LoadState(f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	if live.Scene.ID != "prologue" || live.Focus != "prologue" || live.SessionNum != 0 {
		t.Fatalf("live state not set for prologue: %+v", live)
	}

	// Beat 1: respond + advance.
	run, err = f.prologue.Respond(f.campaign, "I step forward and demand to see the proof.", "")
	if err != nil {
		t.Fatalf("Respond() error: %v", err)
	}
	if run.Current().PlayerText == "" {
		t.Fatal("player text not recorded")
	}
	run, err = f.prologue.Advance(f.campaign, "Lyra stands her ground")
	if err != nil {
		t.Fatalf("Advance() error: %v", err)
	}
	if run.CurrentBeat != 1 || run.Current().Kind != "roleplay" || run.Current().Status != "active" {
		t.Fatalf("unexpected beat 2: %+v", run)
	}
	if run.Beats[0].Status != "done" {
		t.Fatalf("beat 1 not marked done: %+v", run.Beats[0])
	}

	// Beat 2.
	if _, err := f.prologue.Respond(f.campaign, "I offer to clear the debt myself.", ""); err != nil {
		t.Fatal(err)
	}
	run, err = f.prologue.Advance(f.campaign, "")
	if err != nil {
		t.Fatal(err)
	}
	if run.CurrentBeat != 2 || run.Current().Kind != "transition" {
		t.Fatalf("unexpected beat 3: %+v", run)
	}

	// Beat 3.
	if _, err := f.prologue.Respond(f.campaign, "I leave for the docks before dawn.", ""); err != nil {
		t.Fatal(err)
	}
	run, err = f.prologue.Advance(f.campaign, "")
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "ready" || run.CurrentBeat != 3 || run.Current() != nil {
		t.Fatalf("expected ready run after last beat: %+v", run)
	}
	if _, err := f.prologue.Advance(f.campaign, ""); err == nil {
		t.Fatal("advance on ready run should fail")
	}

	run, live, err = f.prologue.Finish(f.campaign, "Lyra faced her old captain and chose to pay the debt.", []string{"Chose to confront Captain Mira", "Left for the docks"}, "", false)
	if err != nil {
		t.Fatalf("Finish() error: %v", err)
	}
	if run.Status != "completed" || run.CurrentBeat != len(run.Beats) || run.CompletedAt == nil {
		t.Fatalf("unexpected completed run: %+v", run)
	}
	if len(run.Decisions) != 2 {
		t.Fatalf("decisions not stored: %+v", run.Decisions)
	}
	if live == nil || live.SessionNum != 1 || live.Scene.ID != "chapter-1" || live.Scene.Location != "Silverport" {
		t.Fatalf("live state not advanced to session 1: %+v", live)
	}
	state, err := f.stateSvc.Load(context.Background(), f.campaign)
	if err != nil {
		t.Fatal(err)
	}
	if state == nil || state.CurrentLocation != "Silverport" {
		t.Fatalf("narrative location not updated: %+v", state)
	}
	foundDecision := false
	for _, rec := range state.SessionLog {
		for _, d := range rec.KeyDecisions {
			if d.Description == "Chose to confront Captain Mira" {
				foundDecision = true
			}
		}
	}
	if !foundDecision {
		t.Fatalf("prologue decisions not recorded in narrative state: %+v", state.SessionLog)
	}

	events, err := f.store.QueryEvents(f.campaign, play.EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, ev := range events {
		kinds[ev.Kind]++
	}
	for _, want := range []string{"prologue_started", "prologue_roleplay", "prologue_beat", "prologue_completed"} {
		if kinds[want] == 0 {
			t.Fatalf("missing journal event %q; kinds=%v", want, kinds)
		}
	}

	// Completed runs refuse a plain restart unless explicitly requested.
	if _, err := f.prologue.Start(f.campaign, "Lyra", "", false); err == nil {
		t.Fatal("start on completed run without restart should fail")
	}
	restarted, err := f.prologue.Start(f.campaign, "Lyra", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Status != "active" || restarted.CurrentBeat != 0 {
		t.Fatalf("restart should rebuild active run: %+v", restarted)
	}
}

func TestPlayablePrologueService_FallbackAndErrors(t *testing.T) {
	f := setupPrologueFixture(t)
	if _, err := f.charRepoSave("Bram", "humano", "sabio"); err != nil {
		t.Fatal(err)
	}
	run, err := f.prologue.Start(f.campaign, "Bram", "", false)
	if err != nil {
		t.Fatalf("Start() with standard background failed: %v", err)
	}
	if run.Beats[0].Title == "" || run.Beats[0].Scene == "" {
		t.Fatalf("fallback background should produce a complete kit: %+v", run.Beats[0])
	}
	// Force finish while active.
	if _, _, err := f.prologue.Finish(f.campaign, "cut short", nil, "", false); err == nil {
		t.Fatal("finish before beats are done should fail without force")
	}
	done, _, err := f.prologue.Finish(f.campaign, "cut short", nil, "", true)
	if err != nil {
		t.Fatalf("forced Finish() error: %v", err)
	}
	if done.Status != "completed" {
		t.Fatalf("forced finish should complete run: %+v", done)
	}
	if _, err := f.prologue.Load("other-campaign"); err == nil {
		t.Fatal("missing run should error")
	}
	if _, err := f.prologue.Start("", "Bram", "", false); err == nil {
		t.Fatal("empty campaign should error")
	}
	// Restart on a fresh campaign with unknown character.
	run2 := f.prologue
	if _, err := run2.Start(f.campaign, "Ghost", "", true); err == nil {
		t.Fatal("unknown character should error on fresh start")
	}
}

func (f *prologueFixture) charRepoSave(name, race, background string) (*domain.Character, error) {
	ch := &domain.Character{
		SchemaVersion: "3.0",
		CampaignID:    f.campaign,
		Name:          name,
		Race:          race,
		Class:         "mago",
		Level:         1,
		Background:    background,
		Status:        "alive",
		Skills:        map[string]bool{"arcana": true},
		Inventory:     []domain.Item{},
		Features:      []domain.Feature{},
		Relationships: []domain.Relationship{},
	}
	err := f.charRepo.Save(ch)
	return ch, err
}
