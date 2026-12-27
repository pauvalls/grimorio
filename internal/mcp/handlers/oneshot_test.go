package handlers

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

func setupOneShotHandlerEnv(t *testing.T) (string, *services.CampaignService, *services.ValidationEngine) {
	t.Helper()
	baseDir := t.TempDir()
	campaignRepo := repository.NewFilesystemCampaignRepository(baseDir)
	canonRepo := repository.NewFilesystemCanonRepository(baseDir)
	stateRepo := repository.NewFilesystemNarrativeStateRepository(baseDir)
	svc := services.NewCampaignService(
		campaignRepo,
		repository.NewFilesystemActRepository(baseDir),
		repository.NewFilesystemCharacterRepository(baseDir),
		repository.NewFilesystemNPCRepository(baseDir),
		repository.NewFilesystemQuestRepository(baseDir),
		canonRepo,
		repository.NewMemoryMonsterRepository(),
		baseDir, "",
	)
	canonSvc := services.NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	stateSvc := services.NewNarrativeStateService(stateRepo, canonRepo)
	engine := services.NewValidationEngine(canonSvc, stateSvc, repository.NewMemoryFactionRepository(), baseDir)
	return baseDir, svc, engine
}

func handlerOneShotOutline(campaignID string) *services.ChapterOutline {
	areas := make([]services.ChapterOutlineArea, 0, 5)
	for i := 1; i <= 5; i++ {
		next := i + 1
		if next > 5 {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = 5
		}
		areas = append(areas, services.ChapterOutlineArea{
			ID: fmt.Sprintf("%d", i), Name: fmt.Sprintf("Scene %d", i), Summary: "Scene goal and clue",
			Connections: []string{fmt.Sprintf("%d", next), fmt.Sprintf("%d", prev)}, WordBudget: 240,
		})
	}
	return &services.ChapterOutline{
		CampaignID: campaignID, ChapterNum: 1, Title: "The Salt Lantern",
		LevelRange: "1-3", Areas: areas, TotalWordBudget: 1200,
	}
}

func handlerOneShotParts() (string, string, string) {
	filler := "Damp stone walls carry old carvings, rusted iron and the distant sound of surf below.\n\n"
	var areas strings.Builder
	areas.WriteString("## Areas\n\n")
	for i := 1; i <= 5; i++ {
		next := i + 1
		if next > 5 {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = 5
		}
		fmt.Fprintf(&areas, "### Area %d: Chamber %d\n\n", i, i)
		fmt.Fprintf(&areas, "**Connections:** → Area %d, ← Area %d\n\n", next, prev)
		areas.WriteString("> Read-aloud: The lantern reveals a narrow chamber with a cracked mosaic floor and salt-stained walls. The air feels heavy and the tide echoes through the cracks.\n\n")
		for r := 0; r < 7; r++ {
			areas.WriteString(filler)
		}
		areas.WriteString("***Salt-Crusted Hinge.***\n\n")
		areas.WriteString("DC 13 Wisdom (Perception) check reveals a **Clue:** fresh scrape marks toward the stairs.\n\n")
		if i == 3 || i == 5 {
			areas.WriteString("**Creatures:** Salt Crab (CR 1/8, 2). **XP:** 50 XP\n\n")
		} else {
			areas.WriteString("**Treasure:** A **Clue:** ledger with carved names.\n\n")
		}
	}
	repeat := "Rain hammers the shutters while distant bells mark the hour and the harbor fog swallows every ship beyond the breakwater. "
	opener := "# Chapter 1: The Salt Lantern\n\n## Opener\n\nThe party arrives at the old lighthouse as the storm closes in while the keeper is missing and the lantern is dark.\n\n" +
		strings.Repeat(repeat, 7) + "\n\n## Adventure Background\n\nThe flame is a seal that keeps the deeper things in the dark.\n\n" +
		strings.Repeat(repeat, 4) + "\n\n"
	closing := "## Closing\n\nIf the party relights the lantern, the creatures retreat into the flooded tunnels and the village is safe.\n\n" +
		strings.Repeat("The keeper's final entry warns that the flame must never be left unattended and that the sea remembers every name spoken in the dark. ", 4) +
		"\n\n***Last Light.***\n\nThe lighthouse beam sweeps across the waves one last time.\n"
	return opener, areas.String(), closing
}

func TestCreateCampaignOneShotHandlerModeAndConfig(t *testing.T) {
	ctx := context.Background()
	baseDir, _, _ := setupOneShotHandlerEnv(t)

	createHandler := NewCampaignHandlers(mustCampaignService(t, baseDir)).HandleCreateCampaign()
	res, err := createHandler(ctx, newToolRequest("create_campaign", map[string]any{
		"name": "handler-oneshot", "title": "Handler One Shot", "setting": "foggy harbor", "mode": "oneshot",
	}))
	if err != nil || res.IsError {
		t.Fatalf("create_campaign failed: %v %v", err, res)
	}
	if txt := toolText(t, res); !strings.Contains(txt, "mode: oneshot") {
		t.Fatalf("unexpected create_campaign output: %s", txt)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "handler-oneshot", "session-zero.md")); !os.IsNotExist(err) {
		t.Fatalf("one-shot handler must not create session-zero.md")
	}

	cfg, err := services.LoadArchitectConfig(baseDir, "handler-oneshot")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeOneShot || cfg.ChapterMinAreas != 5 || cfg.ChapterMaxAreas != 8 || cfg.ChapterMaxWords != 3500 {
		t.Fatalf("unexpected one-shot config: %+v", cfg)
	}

	// architect_config_get exposes mode and budgets; set switches mode and resets budgets.
	configHandler := NewArchitectConfigHandlers(baseDir)
	getRes, err := configHandler.HandleGet()(ctx, newToolRequest("architect_config_get", map[string]any{"campaign_id": "handler-oneshot"}))
	if err != nil || getRes.IsError {
		t.Fatalf("architect_config_get: %v %v", err, getRes)
	}
	if txt := toolText(t, getRes); !strings.Contains(txt, `"mode": "oneshot"`) && !strings.Contains(txt, `"mode":"oneshot"`) {
		t.Fatalf("config_get missing mode: %s", txt)
	}
	setRes, err := configHandler.HandleSet()(ctx, newToolRequest("architect_config_set", map[string]any{
		"campaign_id": "handler-oneshot", "mode": "campaign",
	}))
	if err != nil || setRes.IsError {
		t.Fatalf("architect_config_set mode: %v %v", err, setRes)
	}
	switched, _ := services.LoadArchitectConfig(baseDir, "handler-oneshot")
	if switched.Mode != domain.ModeCampaign || switched.ChapterMinAreas != 7 || switched.ChapterMaxAreas != 15 {
		t.Fatalf("mode switch did not reset budgets: %+v", switched)
	}

	badRes, err := createHandler(ctx, newToolRequest("create_campaign", map[string]any{
		"name": "bad-mode", "mode": "sandbox",
	}))
	if err != nil {
		t.Fatalf("create_campaign invalid mode errored at transport level: %v", err)
	}
	if !badRes.IsError {
		t.Fatalf("expected error result for invalid mode")
	}
}

func mustCampaignService(t *testing.T, baseDir string) *services.CampaignService {
	t.Helper()
	return services.NewCampaignService(
		repository.NewFilesystemCampaignRepository(baseDir),
		repository.NewFilesystemActRepository(baseDir),
		repository.NewFilesystemCharacterRepository(baseDir),
		repository.NewFilesystemNPCRepository(baseDir),
		repository.NewFilesystemQuestRepository(baseDir),
		repository.NewFilesystemCanonRepository(baseDir),
		repository.NewMemoryMonsterRepository(),
		baseDir, "",
	)
}

func TestCheckOneShotHandlerGateAndExport(t *testing.T) {
	ctx := context.Background()
	baseDir, svc, engine := setupOneShotHandlerEnv(t)
	campaignID := "handler-gate"

	if _, err := svc.CreateCampaignWithMode(campaignID, "Handler Gate", "foggy harbor", "", domain.ModeOneShot); err != nil {
		t.Fatal(err)
	}
	canonRepo := repository.NewFilesystemCanonRepository(baseDir)
	stateRepo := repository.NewFilesystemNarrativeStateRepository(baseDir)
	canonSvc := services.NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	if err := canonSvc.SaveCanon(ctx, &domain.CanonDocument{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaignID}); err != nil {
		t.Fatal(err)
	}

	checkHandler := NewOneShotHandlers(svc, engine).HandleCheckOneShot()
	notReadyRes, err := checkHandler(ctx, newToolRequest("check_oneshot", map[string]any{"campaign": campaignID}))
	if err != nil || notReadyRes.IsError {
		t.Fatalf("check_oneshot failed: %v %v", err, notReadyRes)
	}
	if txt := toolText(t, notReadyRes); !strings.Contains(txt, `"ready": false`) && !strings.Contains(txt, `"ready":false`) {
		t.Fatalf("expected not ready result: %s", txt)
	}

	outlineRes, err := svc.SaveChapterOutline(handlerOneShotOutline(campaignID))
	if err != nil || !outlineRes.Validation.Valid {
		t.Fatalf("outline invalid: %v %+v", err, outlineRes)
	}
	opener, areas, closing := handlerOneShotParts()
	for part, content := range map[string]string{"opener": opener, "areas-1": areas, "closing": closing} {
		if _, err := svc.SaveChapterPart(campaignID, 1, part, content); err != nil {
			t.Fatalf("save part %s: %v", part, err)
		}
	}
	if _, err := svc.FinalizeChapterWithOptions(campaignID, 1, "The Salt Lantern", services.FinalizeChapterOptions{AutoFix: true}); err != nil {
		t.Fatalf("finalize: %v", err)
	}

	readyRes, err := checkHandler(ctx, newToolRequest("check_oneshot", map[string]any{"campaign": campaignID}))
	if err != nil || readyRes.IsError {
		t.Fatalf("check_oneshot failed: %v %v", err, readyRes)
	}
	readyText := toolText(t, readyRes)
	if !strings.Contains(readyText, `"ready": true`) && !strings.Contains(readyText, `"ready":true`) {
		t.Fatalf("expected ready one-shot, got: %s", readyText)
	}
	if !strings.Contains(readyText, `"areas": 5`) && !strings.Contains(readyText, `"areas":5`) {
		t.Fatalf("expected 5 areas, got: %s", readyText)
	}

	// Export through the MCP export handler works with the minimal one-shot.
	exportHandler := NewExportHandlers(baseDir, "").HandleExportCampaign()
	exportRes, err := exportHandler(ctx, newToolRequest("export_campaign", map[string]any{
		"campaign": campaignID, "format": "markdown",
	}))
	if err != nil || exportRes.IsError {
		t.Fatalf("export_campaign failed: %v %v", err, exportRes)
	}
	exported, err := os.ReadFile(filepath.Join(baseDir, campaignID, "campaign.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), "The Salt Lantern") || !strings.Contains(string(exported), "Area 3") {
		t.Fatalf("exported one-shot missing chapter content: %s", exported)
	}
	closeIdx := strings.Index(string(exported), "## Closing")
	lastAreaIdx := strings.LastIndex(string(exported), "### Area")
	if closeIdx < 0 || lastAreaIdx < 0 || closeIdx < lastAreaIdx {
		t.Fatalf("exported one-shot closing must follow the last area (closing=%d, last area=%d)", closeIdx, lastAreaIdx)
	}
}
