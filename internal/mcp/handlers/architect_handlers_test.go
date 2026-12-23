package handlers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

func TestMetricsAndCampaignBriefAndValidateCanonFilesHandlers(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	campaignID := "handler-roadmap"
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	canonSvc := services.NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	stateSvc := services.NewNarrativeStateService(stateRepo, canonRepo)
	validator := services.NewValidationEngine(canonSvc, stateSvc, repository.NewMemoryFactionRepository(), baseDir)
	gateSvc := services.NewConsistencyGateService(canonSvc, stateSvc, validator, repository.NewMemoryCheckpointRepository(), repository.NewMemoryAuditLogRepository())
	campaignSvc := services.NewCampaignService(repository.NewMemoryCampaignRepository(), repository.NewMemoryActRepository(), repository.NewMemoryCharacterRepository(), repository.NewMemoryNPCRepository(), repository.NewMemoryQuestRepository(), canonRepo, repository.NewMemoryMonsterRepository(), baseDir, "")
	metrics := services.NewMetricsService(baseDir)
	canonHandlers := NewCanonHandlers(canonSvc, stateSvc, validator, gateSvc, campaignSvc, metrics)
	metricsHandlers := NewMetricsHandlers(metrics)

	if err := canonSvc.SaveCanon(ctx, &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2, CampaignID: campaignID,
		Entities: []domain.CanonEntity{{ID: "loc-1", Name: "Punta Meiga", Type: domain.EntityTypeLocation, Role: "faro", CanonState: domain.EntityStateAlive, Connections: []string{}}},
		Timeline: []domain.CanonTimelineEvent{{ID: "ev1", Timestamp: "Año 312", Description: "Luz"}},
		Rules:    []domain.CanonRule{}, Facts: []domain.CanonFact{},
	}); err != nil {
		t.Fatal(err)
	}
	campaignDir := filepath.Join(baseDir, campaignID)
	if err := os.MkdirAll(campaignDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(campaignDir, "lore.md"), []byte("# Lore\n\nEn el Año 620 la luz se apaga.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// metrics_record / metrics_summary
	recRes, err := metricsHandlers.HandleMetricsRecord()(ctx, newToolRequest("metrics_record", map[string]any{
		"campaign": campaignID, "phase": "gate1", "tool": "validate_canon", "duration_ms": float64(12), "issues": float64(1), "outcome": "rejected",
	}))
	if err != nil || recRes.IsError {
		t.Fatalf("metrics_record failed: %v %v", err, recRes)
	}
	sumRes, err := metricsHandlers.HandleMetricsSummary()(ctx, newToolRequest("metrics_summary", map[string]any{"campaign": campaignID}))
	if err != nil || sumRes.IsError {
		t.Fatalf("metrics_summary failed: %v %v", err, sumRes)
	}
	sumText := toolText(t, sumRes)
	if !strings.Contains(sumText, `"events": 1`) || !strings.Contains(sumText, `"phase": "gate1"`) {
		t.Fatalf("metrics_summary output unexpected: %s", sumText)
	}

	// campaign_brief
	briefRes, err := canonHandlers.HandleCampaignBrief()(ctx, newToolRequest("campaign_brief", map[string]any{"campaign_id": campaignID}))
	if err != nil || briefRes.IsError {
		t.Fatalf("campaign_brief failed: %v %v", err, briefRes)
	}
	briefText := toolText(t, briefRes)
	if !strings.Contains(briefText, "Punta Meiga") || !strings.Contains(briefText, "canon_revision") {
		t.Fatalf("campaign_brief output unexpected: %s", briefText)
	}

	// validate_canon files mode with structured issue
	valRes, err := canonHandlers.HandleValidateCanon()(ctx, newToolRequest("validate_canon", map[string]any{
		"campaign_id": campaignID, "mode": "files", "files": []any{"lore.md"}, "include_analyzers": false,
	}))
	if err != nil || valRes.IsError {
		t.Fatalf("validate_canon files failed: %v %v", err, valRes)
	}
	valText := toolText(t, valRes)
	if !strings.Contains(valText, "timeline_date") || !strings.Contains(valText, `"overall_status": "rejected"`) {
		t.Fatalf("validate_canon files output unexpected: %s", valText)
	}
}

func TestChapterPartHandlersPatchAndFinalizeStructured(t *testing.T) {
	ctx := context.Background()
	baseDir := t.TempDir()
	campaignSvc := services.NewCampaignService(
		repository.NewMemoryCampaignRepository(), repository.NewMemoryActRepository(), repository.NewMemoryCharacterRepository(),
		repository.NewMemoryNPCRepository(), repository.NewMemoryQuestRepository(), repository.NewMemoryCanonRepository(),
		repository.NewMemoryMonsterRepository(), baseDir, "",
	)
	if _, err := campaignSvc.CreateCampaign("chapter-handlers", "Chapter Handlers", "setting", ""); err != nil {
		t.Fatal(err)
	}
	metrics := services.NewMetricsService(baseDir)
	h := NewChapterPartHandlers(campaignSvc, metrics)

	saveRes, err := h.HandleSaveChapterPart()(ctx, newToolRequest("save_chapter_part", map[string]any{
		"campaign": "chapter-handlers", "chapter_number": float64(1), "part_name": "closing",
		"content": "## Cierre\n\nOld line.\n",
	}))
	if err != nil || saveRes.IsError {
		t.Fatalf("save_chapter_part failed: %v %v", err, saveRes)
	}
	if txt := toolText(t, saveRes); !strings.Contains(txt, `"validation"`) || !strings.Contains(txt, `"part_hash"`) {
		t.Fatalf("save_chapter_part output unexpected: %s", txt)
	}

	patchRes, err := h.HandlePatchChapterPart()(ctx, newToolRequest("patch_chapter_part", map[string]any{
		"campaign": "chapter-handlers", "chapter_number": float64(1), "part_name": "closing",
		"edits": []any{map[string]any{"find": "Old line.", "replace": "New line."}},
	}))
	if err != nil || patchRes.IsError {
		t.Fatalf("patch_chapter_part failed: %v %v", err, patchRes)
	}
	if txt := toolText(t, patchRes); !strings.Contains(txt, `"changed":true`) {
		t.Fatalf("patch_chapter_part output unexpected: %s", txt)
	}

	finalRes, err := h.HandleFinalizeChapter()(ctx, newToolRequest("finalize_chapter", map[string]any{
		"campaign": "chapter-handlers", "chapter_number": float64(1), "title": "Broken",
	}))
	if err != nil || finalRes.IsError {
		t.Fatalf("finalize_chapter should return structured JSON for validation issues: %v %v", err, finalRes)
	}
	if txt := toolText(t, finalRes); !strings.Contains(txt, `"valid": false`) || !strings.Contains(txt, `"area_count"`) {
		t.Fatalf("finalize_chapter structured output unexpected: %s", txt)
	}

	// Metrics should have captured the chapter phases.
	summary, err := metrics.Summary("chapter-handlers")
	if err != nil {
		t.Fatal(err)
	}
	if summary["events"].(int) < 3 {
		t.Fatalf("expected >=3 metrics events, got %+v", summary)
	}
}

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || len(res.Content) == 0 {
		t.Fatalf("empty tool result")
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Content[0])
	}
	return tc.Text
}
