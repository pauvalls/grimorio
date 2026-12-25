package handlers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackgroundHandlers_DryRunAndHandout(t *testing.T) {
	f := setupBackgroundHandlerFixture(t)
	invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign,
	})

	// dry_run validates without persisting.
	dry := invokePlay(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{
		"campaign": f.campaign, "dry_run": true,
		"backgrounds": []any{
			map[string]any{
				"id": "dock-rat", "name": "The Dock Rat", "pitch": "You know every gutter.",
				"description": "Raised on the piers.", "skills": []any{"stealth"},
				"equipment_pack": []any{
					map[string]any{"name": "Backpack", "type": "container", "weight": float64(2)},
					map[string]any{"name": "Lockpicks", "type": "tool", "weight": float64(0.5), "quantity": float64(1), "container": "Backpack"},
				},
				"handout": map[string]any{"title": "A Gutter Note", "content": "Meet me under the pier."},
			},
		},
	})
	for _, want := range []string{`"valid": true`, `"dry_run": true`, "dock-rat", "Backpack", "A Gutter Note"} {
		if !strings.Contains(dry, want) {
			t.Fatalf("dry_run missing %q:\n%s", want, dry)
		}
	}
	list := invokePlay(t, f.backgrounds.HandleListBackgrounds(), "list_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	if strings.Contains(list, "dock-rat") {
		t.Fatalf("dry_run must not persist:\n%s", list)
	}
	assertToolError(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{
		"campaign": f.campaign, "dry_run": true,
		"backgrounds": []any{map[string]any{"id": "bad", "name": "x", "pitch": "p"}},
	})

	// Save a background with a handout, then write it via the tool.
	invokePlay(t, f.backgrounds.HandleSaveBackgrounds(), "save_backgrounds", map[string]any{
		"campaign": f.campaign,
		"backgrounds": []any{
			map[string]any{
				"id": "dock-rat", "name": "The Dock Rat", "pitch": "You know every gutter.",
				"description": "Raised on the piers.",
				"art_prompt":  "A rat-like dockworker at night.",
				"handout":     map[string]any{"title": "A Gutter Note", "content": "Meet me under the pier."},
			},
		},
	})
	preview := invokePlay(t, f.backgrounds.HandleBackgroundHandout(), "background_handout", map[string]any{
		"campaign": f.campaign, "background_id": "dock-rat", "write": false,
	})
	if !strings.Contains(preview, "A Gutter Note") || !strings.Contains(preview, "A rat-like dockworker") {
		t.Fatalf("handout preview unexpected:\n%s", preview)
	}
	if _, err := os.Stat(filepath.Join(f.dir, f.campaign, "handouts", "background-dock-rat.md")); err == nil {
		t.Fatal("write=false should not write the handout file")
	}
	written := invokePlay(t, f.backgrounds.HandleBackgroundHandout(), "background_handout", map[string]any{
		"campaign": f.campaign, "background_id": "dock-rat",
	})
	if !strings.Contains(written, "background-dock-rat.md") {
		t.Fatalf("handout write unexpected:\n%s", written)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, f.campaign, "handouts", "background-dock-rat.md"))
	if err != nil || !strings.Contains(string(data), "A Gutter Note") {
		t.Fatalf("handout file missing/incorrect: err=%v data=%s", err, string(data))
	}
	assertToolError(t, f.backgrounds.HandleBackgroundHandout(), "background_handout", map[string]any{"campaign": f.campaign})
	assertToolError(t, f.backgrounds.HandleBackgroundHandout(), "background_handout", map[string]any{
		"campaign": f.campaign, "background_id": "nope",
	})
}

func TestPlayablePrologueHandlers_MultiAndCharacterSheetExport(t *testing.T) {
	f := setupBackgroundHandlerFixture(t)
	invokePlay(t, f.backgrounds.HandleGenerateBackgrounds(), "generate_backgrounds", map[string]any{
		"campaign": f.campaign,
	})
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": f.campaign, "name": "Lyra", "class": "guerrero", "race": "humano",
		"background_id": "broken-oath", "alignment": "NG",
	})
	invokePlay(t, f.charLore.HandleCreateCharacterLore(), "create_character_lore", map[string]any{
		"campaign": f.campaign, "name": "Bram", "class": "picaro", "race": "humano",
		"background_id": "old-debt", "alignment": "CN",
	})

	started := invokePlay(t, f.prologue.HandlePrologueStart(), "prologue_start", map[string]any{
		"campaign": f.campaign, "characters": []any{"Lyra", "Bram"},
	})
	for _, want := range []string{`"characters"`, `"Bram"`, `"scene_chunks"`, `"handout"`, `"art_prompt"`} {
		if !strings.Contains(started, want) {
			t.Fatalf("multi prologue_start missing %q:\n%s", want, started)
		}
	}

	answered := invokePlay(t, f.prologue.HandlePrologueRespond(), "prologue_respond", map[string]any{
		"campaign": f.campaign, "player_text": "Bram studies Captain Mira's hands.", "character": "Bram",
	})
	if !strings.Contains(answered, `"recorded": true`) || !strings.Contains(answered, `"actor": "Bram"`) {
		t.Fatalf("multi prologue_respond unexpected:\n%s", answered)
	}

	for i := 0; i < 4; i++ {
		invokePlay(t, f.prologue.HandlePrologueAdvance(), "prologue_advance", map[string]any{
			"campaign": f.campaign,
		})
	}
	finished := invokePlay(t, f.prologue.HandlePrologueFinish(), "prologue_finish", map[string]any{
		"campaign":  f.campaign,
		"summary":   "Lyra and Bram settled their debts.",
		"decisions": []any{"Confronted Captain Mira"},
		"location":  "Silverport docks",
	})
	for _, want := range []string{`"handoff"`, `"beat_plan"`, "Silverport docks", "cliffhanger"} {
		if !strings.Contains(finished, want) {
			t.Fatalf("prologue_finish missing %q:\n%s", want, finished)
		}
	}

	exported := invokePlay(t, f.charSheet.HandleExportCharacterSheet(), "export_character_sheet", map[string]any{
		"campaign": f.campaign, "name": "Lyra", "format": "md",
	})
	if !strings.Contains(exported, "markdown_path") || !strings.Contains(exported, "broken-oath") {
		t.Fatalf("export_character_sheet unexpected:\n%s", exported)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, f.campaign, "characters", "lyra.md"))
	if err != nil {
		t.Fatalf("exported sheet file missing: %v", err)
	}
	for _, want := range []string{"Character Sheet: Lyra", "Campaign Background: The Broken Oath", "Old Watchman", "Total carried weight"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("exported sheet missing %q:\n%s", want, string(data))
		}
	}
	assertToolError(t, f.charSheet.HandleExportCharacterSheet(), "export_character_sheet", map[string]any{"campaign": f.campaign})
	assertToolError(t, f.charSheet.HandleExportCharacterSheet(), "export_character_sheet", map[string]any{
		"campaign": f.campaign, "name": "Nobody", "format": "md",
	})
}
