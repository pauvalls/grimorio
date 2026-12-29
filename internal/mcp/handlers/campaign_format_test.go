package handlers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

func writeToolTestFile(t *testing.T, baseDir, campaignID, rel, content string) {
	t.Helper()
	path := filepath.Join(baseDir, campaignID, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCreateCampaignWithFormatHandlerAndArchitectConfig(t *testing.T) {
	ctx := context.Background()
	baseDir, svc, _ := setupOneShotHandlerEnv(t)
	createHandler := NewCampaignHandlers(svc).HandleCreateCampaign()
	configHandler := NewArchitectConfigHandlers(baseDir)

	cases := []struct {
		name        string
		args        map[string]any
		wantFormat  string
		wantMode    string
		chapterMin  int
		chapterMax  int
		sessionZero bool
		minAreas    int
	}{
		{
			name:        "campaign default short",
			args:        map[string]any{"name": "fmt-short", "title": "Short", "setting": "setting", "format": "short"},
			wantFormat:  domain.FormatShort,
			wantMode:    domain.ModeCampaign,
			chapterMin:  2,
			chapterMax:  5,
			sessionZero: true,
			minAreas:    7,
		},
		{
			name:        "long format",
			args:        map[string]any{"name": "fmt-long", "title": "Long", "setting": "setting", "format": "long-campaign"},
			wantFormat:  domain.FormatLong,
			wantMode:    domain.ModeCampaign,
			chapterMin:  6,
			chapterMax:  12,
			sessionZero: true,
			minAreas:    7,
		},
		{
			name:        "oneshot continuable",
			args:        map[string]any{"name": "fmt-cont", "title": "Cont", "setting": "setting", "mode": "oneshot", "format": "oneshot-continuable"},
			wantFormat:  domain.FormatOneShotContinuable,
			wantMode:    domain.ModeOneShot,
			chapterMin:  1,
			chapterMax:  1,
			sessionZero: false,
			minAreas:    5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := createHandler(ctx, newToolRequest("create_campaign", tc.args))
			if err != nil || res.IsError {
				t.Fatalf("create_campaign failed: %v %v", err, res)
			}
			txt := toolText(t, res)
			if !strings.Contains(txt, "mode: "+tc.wantMode) || !strings.Contains(txt, "format: "+tc.wantFormat) {
				t.Fatalf("unexpected create output: %s", txt)
			}
			name, _ := tc.args["name"].(string)
			campaign, err := svc.GetCampaign(name)
			if err != nil {
				t.Fatal(err)
			}
			if campaign.Format != tc.wantFormat || campaign.Mode != tc.wantMode {
				t.Fatalf("campaign = %+v", campaign)
			}
			cfg, err := services.LoadArchitectConfig(baseDir, name)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Format != tc.wantFormat || cfg.Mode != tc.wantMode ||
				cfg.ChapterCountMin != tc.chapterMin || cfg.ChapterCountMax != tc.chapterMax ||
				cfg.ChapterMinAreas != tc.minAreas {
				t.Fatalf("config = %+v", cfg)
			}
			getRes, err := configHandler.HandleGet()(ctx, newToolRequest("architect_config_get", map[string]any{"campaign_id": name}))
			if err != nil || getRes.IsError {
				t.Fatalf("architect_config_get failed: %v %v", err, getRes)
			}
			getTxt := toolText(t, getRes)
			if !strings.Contains(getTxt, `"format"`) || !strings.Contains(getTxt, `"chapter_count_min"`) || !strings.Contains(getTxt, `"chapter_count_max"`) {
				t.Fatalf("config_get missing format fields: %s", getTxt)
			}
		})
	}

	t.Run("invalid combo and invalid format", func(t *testing.T) {
		res, err := createHandler(ctx, newToolRequest("create_campaign", map[string]any{
			"name": "fmt-bad-combo", "mode": "oneshot", "format": "long",
		}))
		if err != nil || !res.IsError {
			t.Fatalf("expected error result for incompatible combo: %v %v", err, res)
		}
		res, err = createHandler(ctx, newToolRequest("create_campaign", map[string]any{
			"name": "fmt-bad-format", "format": "epic",
		}))
		if err != nil || !res.IsError {
			t.Fatalf("expected error result for invalid format: %v %v", err, res)
		}
	})

	t.Run("config set format and chapter counts", func(t *testing.T) {
		res, err := configHandler.HandleSet()(ctx, newToolRequest("architect_config_set", map[string]any{
			"campaign_id": "fmt-short", "format": "long", "chapter_count_min": float64(7), "chapter_count_max": float64(11),
		}))
		if err != nil || res.IsError {
			t.Fatalf("config_set format failed: %v %v", err, res)
		}
		if txt := toolText(t, res); !strings.Contains(txt, `"format": "long"`) {
			t.Fatalf("config_set output unexpected: %s", txt)
		}
		cfg, _ := services.LoadArchitectConfig(baseDir, "fmt-short")
		if cfg.Format != domain.FormatLong || cfg.Mode != domain.ModeCampaign ||
			cfg.ChapterCountMin != 7 || cfg.ChapterCountMax != 11 {
			t.Fatalf("config after set = %+v", cfg)
		}
		// Switching to oneshot format resets budgets to compact defaults.
		res, err = configHandler.HandleSet()(ctx, newToolRequest("architect_config_set", map[string]any{
			"campaign_id": "fmt-short", "format": "oneshot",
		}))
		if err != nil || res.IsError {
			t.Fatalf("config_set oneshot format failed: %v %v", err, res)
		}
		cfg, _ = services.LoadArchitectConfig(baseDir, "fmt-short")
		if cfg.Format != domain.FormatOneShot || cfg.Mode != domain.ModeOneShot ||
			cfg.ChapterCountMin != 1 || cfg.ChapterCountMax != 1 || cfg.ChapterMinAreas != 5 || cfg.ChapterMaxWords != 3500 {
			t.Fatalf("oneshot format switch wrong: %+v", cfg)
		}
		// Conflicting mode+format rejected.
		res, err = configHandler.HandleSet()(ctx, newToolRequest("architect_config_set", map[string]any{
			"campaign_id": "fmt-short", "mode": "campaign", "format": "oneshot",
		}))
		if err != nil || !res.IsError {
			t.Fatalf("expected conflict error result: %v %v", err, res)
		}
	})
}

func TestCheckCampaignFormatHandler(t *testing.T) {
	ctx := context.Background()
	baseDir, svc, engine := setupOneShotHandlerEnv(t)
	campaign := "handler-format-gate"
	if _, err := svc.CreateCampaignWithFormat(campaign, "Format Gate", "setting", "", domain.ModeCampaign, domain.FormatShortCliffhanger); err != nil {
		t.Fatal(err)
	}
	canonRepo := repository.NewFilesystemCanonRepository(baseDir)
	stateRepo := repository.NewFilesystemNarrativeStateRepository(baseDir)
	canonSvc := services.NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	if err := canonSvc.SaveCanon(ctx, &domain.CanonDocument{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign}); err != nil {
		t.Fatal(err)
	}
	writeToolTestFile(t, baseDir, campaign, "chapters/chapter_01.md", "# Chapter 1\n")
	writeToolTestFile(t, baseDir, campaign, "chapters/chapter_02.md", "# Chapter 2\n\nNo hook yet.\n")

	h := NewCampaignFormatHandlers(svc, engine)
	res, err := h.HandleCheckCampaignFormat()(ctx, newToolRequest("check_campaign_format", map[string]any{"campaign": campaign}))
	if err != nil || res.IsError {
		t.Fatalf("check_campaign_format failed: %v %v", err, res)
	}
	txt := toolText(t, res)
	if !strings.Contains(txt, `"ready": false`) && !strings.Contains(txt, `"ready":false`) {
		t.Fatalf("expected not ready: %s", txt)
	}
	if !strings.Contains(txt, "continuation_hook_missing") || !strings.Contains(txt, `"format": "short-cliffhanger"`) {
		t.Fatalf("expected missing hook and format: %s", txt)
	}

	hook := "## Cliffhanger\n\n" + strings.Repeat("The gate cracks open to reveal a valley of ash where old banners still burn beneath a starless sky. ", 6) + "\n"
	writeToolTestFile(t, baseDir, campaign, "chapters/chapter_02.md", "# Chapter 2\n\nEnding.\n\n"+hook)
	res, err = h.HandleCheckCampaignFormat()(ctx, newToolRequest("check_campaign_format", map[string]any{"campaign_id": campaign}))
	if err != nil || res.IsError {
		t.Fatalf("check_campaign_format ready failed: %v %v", err, res)
	}
	txt = toolText(t, res)
	if !strings.Contains(txt, `"ready": true`) && !strings.Contains(txt, `"ready":true`) {
		t.Fatalf("expected ready: %s", txt)
	}
	if !strings.Contains(txt, `"chapter_count": 2`) && !strings.Contains(txt, `"chapter_count":2`) {
		t.Fatalf("expected chapter_count 2: %s", txt)
	}
}

func TestContinueCampaignHandler(t *testing.T) {
	ctx := context.Background()
	baseDir, svc, engine := setupOneShotHandlerEnv(t)
	campaign := "handler-continue"
	if _, err := svc.CreateCampaignWithFormat(campaign, "Handler Continue", "setting", "", domain.ModeOneShot, domain.FormatOneShotContinuable); err != nil {
		t.Fatal(err)
	}
	hook := "## Continuation Hook\n\n" + strings.Repeat("The road beyond the gate winds past broken statues and a distant tower that was not there yesterday. ", 6) + "\n"
	writeToolTestFile(t, baseDir, campaign, "chapters/chapter_01.md", "# Chapter 1\n\nEnding.\n\n"+hook)

	h := NewCampaignFormatHandlers(svc, engine)
	res, err := h.HandleContinueCampaign()(ctx, newToolRequest("continue_campaign", map[string]any{
		"campaign": campaign, "format": "short",
	}))
	if err != nil || res.IsError {
		t.Fatalf("continue_campaign failed: %v %v", err, res)
	}
	txt := toolText(t, res)
	for _, want := range []string{`"previous_format": "oneshot-continuable"`, `"format": "short"`, `"mode": "campaign"`, `"next_chapter": 2`} {
		if !strings.Contains(txt, want) {
			t.Fatalf("continue_campaign output missing %s: %s", want, txt)
		}
	}
	campaignState, err := svc.GetCampaign(campaign)
	if err != nil {
		t.Fatal(err)
	}
	if campaignState.Format != domain.FormatShort || campaignState.Mode != domain.ModeCampaign {
		t.Fatalf("campaign not updated: %+v", campaignState)
	}
	cfg, _ := services.LoadArchitectConfig(baseDir, campaign)
	if cfg.Format != domain.FormatShort || cfg.ChapterCountMin != 2 || cfg.ChapterCountMax != 5 || cfg.ChapterMinAreas != 5 {
		t.Fatalf("config not updated correctly: %+v", cfg)
	}

	// Rejection path returns an error result.
	res, err = h.HandleContinueCampaign()(ctx, newToolRequest("continue_campaign", map[string]any{
		"campaign_id": campaign, "format": "long",
	}))
	if err != nil || !res.IsError {
		t.Fatalf("expected error continuing non-continuable short format: %v %v", err, res)
	}
	if res2, err2 := h.HandleContinueCampaign()(ctx, newToolRequest("continue_campaign", map[string]any{"format": "short"})); err2 != nil || !res2.IsError {
		t.Fatalf("expected campaign required error: %v %v", err2, res2)
	}
}
