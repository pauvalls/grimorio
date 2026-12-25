package handlers

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

func assertToolError(t *testing.T, h server.ToolHandlerFunc, name string, args map[string]any) {
	t.Helper()
	res, err := h(context.Background(), newToolRequest(name, args))
	if err != nil {
		t.Fatalf("%s returned unexpected error: %v", name, err)
	}
	if res == nil || !res.IsError {
		t.Fatalf("%s expected tool error result", name)
	}
}

type backgroundHandlerFixture struct {
	dir         string
	campaign    string
	backgrounds *BackgroundHandlers
	charLore    *CharacterLoreHandlers
	prologue    *PlayablePrologueHandlers
	charSheet   *CharacterSheetHandlers
	charRepo    repository.CharacterRepository
	canonRepo   repository.CanonRepository
	store       *play.Store
}

func setupBackgroundHandlerFixture(t *testing.T) *backgroundHandlerFixture {
	t.Helper()
	dir := t.TempDir()
	campaign := "port-campaign"
	canonRepo := repository.NewMemoryCanonRepository()
	charRepo := repository.NewMemoryCharacterRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	store := play.NewStore(dir)
	stateSvc := services.NewNarrativeStateService(stateRepo, canonRepo)
	lore := services.NewLoreService(canonRepo, stateSvc, charRepo, store, dir)
	backgrounds := services.NewBackgroundService(dir, canonRepo)
	charLore := services.NewCharacterLoreService(charRepo, canonRepo, stateSvc, store)
	charLore.SetBackgroundService(backgrounds)
	prologue := services.NewPlayablePrologueService(dir, store, backgrounds, charRepo, stateSvc, lore)
	profile := services.NewProfileService(dir)
	expression := services.NewExpressionService(lore, profile, store, charRepo)
	prologue.SetExpressionService(expression)
	sheetSvc := services.NewCharacterSheetExportService(dir, charRepo, backgrounds, "")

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
	return &backgroundHandlerFixture{
		dir:         dir,
		campaign:    campaign,
		backgrounds: NewBackgroundHandlers(backgrounds),
		charLore:    NewCharacterLoreHandlers(charLore),
		prologue:    NewPlayablePrologueHandlers(prologue),
		charSheet:   NewCharacterSheetHandlers(sheetSvc),
		charRepo:    charRepo,
		canonRepo:   canonRepo,
		store:       store,
	}
}

func TestBackgroundHandlers_GenerateListGetSave(t *testing.T) {
	f := setupBackgroundHandlerFixture(t)

	gen := invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	for _, want := range []string{`"count": 6`, "broken-oath", "Captain Mira", "Silverport"} {
		if !strings.Contains(gen, want) {
			t.Fatalf("generate_backgrounds missing %q:\n%s", want, gen)
		}
	}

	existing := invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	if !strings.Contains(existing, `"existing": true`) {
		t.Fatalf("expected idempotent existing response:\n%s", existing)
	}

	regenerated := invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign, "regenerate": true, "language": "es", "count": float64(2),
	})
	if !strings.Contains(regenerated, `"count": 2`) || !strings.Contains(regenerated, "El Juramento Roto") {
		t.Fatalf("regenerate_es unexpected:\n%s", regenerated)
	}
	// Back to English full set for the remaining assertions.
	invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign, "regenerate": true,
	})

	list := invokePlay(t, f.backgrounds.HandleListBackgrounds(), "list_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	if !strings.Contains(list, `"pitch"`) || strings.Contains(list, `"description"`) {
		t.Fatalf("brief list should carry pitch and omit description:\n%s", list)
	}
	if !strings.Contains(list, `"count": 6`) {
		t.Fatalf("list should show 6 backgrounds:\n%s", list)
	}

	full := invokePlay(t, f.backgrounds.HandleListBackgrounds(), "list_backgrounds", map[string]any{
		"campaign": f.campaign, "brief": false,
	})
	if !strings.Contains(full, `"description"`) || !strings.Contains(full, `"feature"`) {
		t.Fatalf("full list should include description and feature:\n%s", full)
	}

	got := invokePlay(t, f.backgrounds.HandleGetBackground(), "get_background", map[string]any{
		"campaign": f.campaign, "background_id": "broken-oath",
	})
	if !strings.Contains(got, `"prologue"`) || !strings.Contains(got, "Old Watchman") {
		t.Fatalf("get_background missing prologue/feature:\n%s", got)
	}
	player := invokePlay(t, f.backgrounds.HandleGetBackground(), "get_background", map[string]any{
		"campaign": f.campaign, "background_id": "broken-oath", "player": true,
	})
	if strings.Contains(player, "You saw who was really") {
		t.Fatalf("player view leaked the secret:\n%s", player)
	}

	// Save a custom background (merge).
	save := invokePlay(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{
		"campaign": f.campaign,
		"backgrounds": []any{
			map[string]any{
				"id": "dock-rat", "name": "The Dock Rat", "pitch": "You know every gutter.",
				"description": "Raised on the piers.", "skills": []any{"stealth", "perception"},
				"feature":  map[string]any{"name": "Gutter Map", "description": "Know a shortcut."},
				"prologue": map[string]any{"title": "Low Tide", "scene": "Mist over the piers.", "prompt": "What do you do?"},
			},
		},
	})
	if !strings.Contains(save, `"saved": 1`) {
		t.Fatalf("save_backgrounds unexpected:\n%s", save)
	}
	list2 := invokePlay(t, f.backgrounds.HandleListBackgrounds(), "list_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	if !strings.Contains(list2, "dock-rat") || !strings.Contains(list2, `"count": 7`) {
		t.Fatalf("custom background not merged:\n%s", list2)
	}

	// Error paths.
	assertToolError(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{})
	assertToolError(t, f.backgrounds.HandleListBackgrounds(), "list_backgrounds", map[string]any{})
	assertToolError(t, f.backgrounds.HandleGetBackground(), "get_background", map[string]any{"campaign": f.campaign})
	assertToolError(t, f.backgrounds.HandleGetBackground(), "get_background", map[string]any{"campaign": f.campaign, "background_id": "nope"})
	assertToolError(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{"campaign": f.campaign})
	assertToolError(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{
		"campaign": f.campaign, "backgrounds": []any{map[string]any{"id": "Bad ID", "name": "x"}},
	})
}

func TestPlayablePrologueHandlers_Flow(t *testing.T) {
	f := setupBackgroundHandlerFixture(t)
	invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign,
	})

	created := invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": f.campaign, "name": "Lyra", "class": "guerrero", "race": "humano",
		"background_id": "broken-oath", "alignment": "NG", "player_name": "Ana",
	})
	for _, want := range []string{`"background_id": "broken-oath"`, "Old Watchman", "Captain Mira"} {
		if !strings.Contains(created, want) {
			t.Fatalf("create_character_lore missing %q:\n%s", want, created)
		}
	}

	assertToolError(t, f.prologue.HandlePrologueStart(), "prologue_start", map[string]any{})
	assertToolError(t, f.prologue.HandlePrologueGet(), "prologue_get", map[string]any{})

	started := invokePlay(t, f.prologue.HandlePrologueStart(), "prologue_start", map[string]any{
		"campaign": f.campaign, "character": "Lyra",
	})
	for _, want := range []string{`"status": "active"`, `"opening"`, "Silverport", "Captain Mira"} {
		if !strings.Contains(started, want) {
			t.Fatalf("prologue_start missing %q:\n%s", want, started)
		}
	}

	got := invokePlay(t, f.prologue.HandlePrologueGet(), "prologue_get", map[string]any{"campaign": f.campaign})
	if !strings.Contains(got, `"current"`) {
		t.Fatalf("prologue_get missing current beat:\n%s", got)
	}

	answered := invokePlay(t, f.prologue.HandlePrologueRespond(), "prologue_respond", map[string]any{
		"campaign": f.campaign, "player_text": "I step forward and demand the truth.",
	})
	if !strings.Contains(answered, `"recorded": true`) {
		t.Fatalf("prologue_respond unexpected:\n%s", answered)
	}
	assertToolError(t, f.prologue.HandlePrologueRespond(), "prologue_respond", map[string]any{
		"campaign": f.campaign, "player_text": "  ",
	})

	for i := 0; i < 3; i++ {
		adv := invokePlay(t, f.prologue.HandlePrologueAdvance(), "prologue_advance", map[string]any{
			"campaign": f.campaign,
		})
		if i < 2 && !strings.Contains(adv, `"all_beats_done": false`) {
			t.Fatalf("advance %d should not finish beats:\n%s", i+1, adv)
		}
		if i == 2 && !strings.Contains(adv, `"all_beats_done": true`) {
			t.Fatalf("third advance should finish beats:\n%s", adv)
		}
		if i < 2 {
			invokePlay(t, f.prologue.HandlePrologueRespond(), "prologue_respond", map[string]any{
				"campaign": f.campaign, "player_text": "I keep moving.",
			})
		}
	}
	assertToolError(t, f.prologue.HandlePrologueAdvance(), "prologue_advance", map[string]any{"campaign": f.campaign})

	finished := invokePlay(t, f.prologue.HandlePrologueFinish(), "prologue_finish", map[string]any{
		"campaign":  f.campaign,
		"summary":   "Lyra settled the debt with Captain Mira.",
		"decisions": []any{"Confronted Captain Mira", "Chose to pay the debt"},
		"location":  "Silverport docks",
	})
	for _, want := range []string{`"status": "completed"`, `"session_num": 1`, "chapter-1", "Silverport docks"} {
		if !strings.Contains(finished, want) {
			t.Fatalf("prologue_finish missing %q:\n%s", want, finished)
		}
	}
	assertToolError(t, f.prologue.HandlePrologueFinish(), "prologue_finish", map[string]any{})
}

func TestPlayablePrologueHandlers_NoRun(t *testing.T) {
	f := setupBackgroundHandlerFixture(t)
	assertToolError(t, f.prologue.HandlePrologueGet(), "prologue_get", map[string]any{"campaign": f.campaign})
	assertToolError(t, f.prologue.HandlePrologueRespond(), "prologue_respond", map[string]any{
		"campaign": f.campaign, "player_text": "hello",
	})
}
