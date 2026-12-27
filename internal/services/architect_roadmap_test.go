package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services/consolidation"
)

func TestMetricsServiceRecordAndSummary(t *testing.T) {
	dir := t.TempDir()
	svc := NewMetricsService(dir)
	if err := svc.Record(RunMetric{Campaign: "c1", Phase: "gate1", Tool: "validate_canon", DurationMS: 40, Issues: 2, Outcome: "rejected"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Record(RunMetric{Campaign: "c1", Phase: "gate1", Tool: "validate_canon", DurationMS: 60, Issues: 0, Outcome: "approved"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Record(RunMetric{Campaign: "c1", Phase: "finalize", Tool: "finalize_chapter", DurationMS: 10, Outcome: "ok"}); err != nil {
		t.Fatal(err)
	}
	sum, err := svc.Summary("c1")
	if err != nil {
		t.Fatal(err)
	}
	if sum["events"].(int) != 3 || sum["total_ms"].(int64) != 110 {
		t.Fatalf("summary totals wrong: %+v", sum)
	}
	phases := sum["phases"].([]metricPhaseSummary)
	if len(phases) != 2 || phases[0].Phase != "gate1" || phases[0].Count != 2 || phases[0].AvgMS != 50 || phases[0].Issues != 2 {
		t.Fatalf("phase aggregation wrong: %+v", phases)
	}
	empty, err := svc.Summary("missing")
	if err != nil || empty["events"].(int) != 0 {
		t.Fatalf("empty summary wrong: %+v err=%v", empty, err)
	}
}

func newArchitectEngine(t *testing.T) (*ValidationEngine, *CanonService, string, string) {
	t.Helper()
	baseDir := t.TempDir()
	campaignID := "roadmap-test"
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	canonSvc := NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	engine := NewValidationEngine(canonSvc, stateSvc, repository.NewMemoryFactionRepository(), baseDir)
	doc := &domain.CanonDocument{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaignID,
		Timeline: []domain.CanonTimelineEvent{
			{ID: "ev1", Timestamp: "Año 312", Description: "La luz se enciende"},
		},
		Rules: []domain.CanonRule{
			{ID: "r1", Domain: "naming", Statement: `Never use "fraile"`, Enforcement: "prohibited"},
		},
		Entities: []domain.CanonEntity{
			{ID: "f1", Name: "Punta Meiga", Type: domain.EntityTypeLocation, Role: "faro", CanonState: domain.EntityStateAlive, Connections: []string{}},
			{ID: "n1", Name: "Néboa", Type: domain.EntityTypeNPC, Role: "dama de la bruma", CanonState: domain.EntityStateAlive, Connections: []string{}},
			{ID: "fac1", Name: "Cofradía", Type: domain.EntityTypeFaction, Role: "gremio de mareantes", CanonState: domain.EntityStateAlive, Connections: []string{}},
		},
		Facts: []domain.CanonFact{{ID: "fact1", Category: "history", Statement: "Hoy es el Año 312 de la Luz"}},
	}
	if err := canonSvc.SaveCanon(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(baseDir, campaignID)
	writeFile(t, filepath.Join(dir, "lore.md"), "# Lore\n\nEn el Año 620 la Cofradía cerró el pacto.\n\nEl fraile maldijo la costa.\n\n## Notas\n\nVer [guía](missing-guide.md).\n\n# Segundo título\n\nLa facción `O Areal −1` pierde poder.\n")
	writeFile(t, filepath.Join(dir, "chapters", "chapter_01.md"), "---\nlevel_range: \"1-3\"\n---\n\n# Capítulo 1\n\nLos héroes oyen hablar de Néboa.\n")
	return engine, canonSvc, baseDir, campaignID
}

func TestValidateCampaignFilesStructuredIssuesAndAutoFix(t *testing.T) {
	engine, _, _, campaignID := newArchitectEngine(t)
	report, err := engine.ValidateCampaignFiles(context.Background(), campaignID, CampaignValidationOptions{
		ProposalID: "gate1", ProposalType: "campaign", IncludeAnalyzers: false, AutoFix: false,
	})
	if err != nil {
		t.Fatalf("ValidateCampaignFiles: %v", err)
	}
	if report.FilesScanned < 2 || report.OverallStatus != "rejected" {
		t.Fatalf("unexpected report status/files: %+v", report)
	}
	codes := map[string]int{}
	for _, issue := range report.Issues {
		codes[issue.Code]++
		if issue.SuggestedFix == "" && issue.Code != "banned_term" && issue.Code != "backtick_artifact" {
			t.Fatalf("issue missing suggested fix: %+v", issue)
		}
	}
	for _, want := range []string{"timeline_date", "broken_link", "duplicate_h1", "backtick_artifact", "banned_term"} {
		if codes[want] == 0 {
			t.Fatalf("expected code %q, got %v (issues=%+v)", want, codes, report.Issues)
		}
	}
	// Auto-fix removes backticks around faction delta only.
	report2, err := engine.ValidateCampaignFiles(context.Background(), campaignID, CampaignValidationOptions{
		IncludeAnalyzers: false, AutoFix: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report2.AppliedFixes) == 0 {
		t.Fatalf("expected applied fixes: %+v", report2)
	}
	lore, _ := os.ReadFile(filepath.Join(engine.campaignDir, campaignID, "lore.md"))
	if strings.Contains(string(lore), "`O Areal") {
		t.Fatalf("auto-fix did not remove backticks: %s", lore)
	}
	if !strings.Contains(string(lore), "Año 620") {
		t.Fatalf("auto-fix must not rewrite prose: %s", lore)
	}
}

func TestValidateCampaignFilesLevelSpoiler(t *testing.T) {
	engine, _, _, campaignID := newArchitectEngine(t)
	doc, _ := engine.canonService.LoadCanon(context.Background(), campaignID)
	doc.Entities = append(doc.Entities, domain.CanonEntity{
		ID: "n2", Name: "Ervela", Type: domain.EntityTypeNPC, Role: "hermana", CanonState: domain.EntityStateAlive, Connections: []string{},
		Properties: map[string]any{"reveal_from_level": float64(5)},
	})
	_ = engine.canonService.SaveCanon(context.Background(), doc)
	writeFile(t, filepath.Join(engine.campaignDir, campaignID, "chapters", "chapter_02.md"), "---\nlevel_range: \"1-3\"\n---\n\n# Cap 2\n\nErvela aparece en la niebla.\n")
	report, err := engine.ValidateCampaignFiles(context.Background(), campaignID, CampaignValidationOptions{
		Files: []string{"chapters/chapter_02.md"}, IncludeAnalyzers: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, issue := range report.Issues {
		if issue.Code == "level_spoiler" && issue.Entity == "Ervela" && issue.File == "chapters/chapter_02.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected level_spoiler issue, got %+v", report.Issues)
	}
	if _, err := engine.ValidateCampaignFiles(context.Background(), campaignID, CampaignValidationOptions{Files: []string{"../outside.md"}}); err != nil {
		t.Fatalf("invalid path should be reported as a structured issue, not an error: %v", err)
	}
}

func TestCanonBriefAndCache(t *testing.T) {
	engine, _, _, campaignID := newArchitectEngine(t)
	res, err := engine.CanonBrief(context.Background(), campaignID, 1200)
	if err != nil {
		t.Fatalf("CanonBrief: %v", err)
	}
	brief := res["brief"].(string)
	for _, want := range []string{"Punta Meiga", "Néboa", "Cofradía", "Año 312", "fraile", res["canon_revision"].(string)} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief missing %q:\n%s", want, brief)
		}
	}
	cachePath := res["cache_path"].(string)
	if cachePath == "" {
		t.Fatal("expected cache path")
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("cache file missing: %v", err)
	}
	// Second call reuses the revision+token-budget cache file.
	second, err := engine.CanonBrief(context.Background(), campaignID, 1200)
	if err != nil {
		t.Fatal(err)
	}
	if second["cached"] != true || second["cache_path"] != cachePath {
		t.Fatalf("expected cache hit on second call: %+v", second)
	}
	small, err := engine.CanonBrief(context.Background(), campaignID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(small["brief"].(string)) > 200 || small["cached"] == true {
		t.Fatalf("max_tokens truncation/cache key wrong: cached=%v len=%d", small["cached"], len(small["brief"].(string)))
	}
}

func TestCheckConsistencyScopeValidationAndFormat(t *testing.T) {
	engine, _, _, campaignID := newArchitectEngine(t)
	if _, err := engine.CheckConsistency(context.Background(), campaignID, domain.ConsistencyScope("bogus")); err == nil {
		t.Fatal("expected invalid scope error")
	}
	report, err := engine.CheckConsistency(context.Background(), campaignID, domain.ConsistencyScopeFormat)
	if err != nil {
		t.Fatalf("format scope: %v", err)
	}
	if report == nil {
		t.Fatal("nil report")
	}
}

type countingCampaignReader struct {
	files []consolidation.CampaignFile
	calls int
}

func (r *countingCampaignReader) ReadCampaign(_ context.Context, _ string) ([]consolidation.CampaignFile, error) {
	r.calls++
	return r.files, nil
}

func TestCheckConsistencyLoadsCampaignOncePerCall(t *testing.T) {
	engine, canonSvc, baseDir, campaignID := newArchitectEngine(t)
	_ = canonSvc
	reader := &countingCampaignReader{files: []consolidation.CampaignFile{
		{Path: "lore.md", Content: "# Lore\n\nPunta Meiga is a lighthouse."},
		{Path: "npcs/vane.md", Content: "# Vane\n\nNPC details."},
		{Path: "chapters/chapter_01.md", Content: "# Chapter 1\n\nPunta Meiga."},
	}}
	engine.consolidator = NewConsolidationAdapterWithReader(baseDir, reader)
	if _, err := engine.CheckConsistency(context.Background(), campaignID, domain.ConsistencyScopeFull); err != nil {
		t.Fatalf("CheckConsistency full: %v", err)
	}
	if reader.calls > 2 {
		t.Fatalf("expected one shared campaign load (plus at most freshness), got %d reads", reader.calls)
	}
}

func TestConsistencyGateRetryExhaustedIsTerminal(t *testing.T) {
	ctx := context.Background()
	gateSvc, canonRepo, stateRepo := setupGateService(t)
	setupCampaign(t, gateSvc.canonSvc, "test-campaign")
	doc, _ := canonRepo.Load("test-campaign")
	doc.Entities = append(doc.Entities, domain.CanonEntity{
		ID: "npc-001", Name: "Dead One", Type: domain.EntityTypeNPC, Role: "guard",
		CanonState: domain.EntityStateDead, Connections: []string{},
	})
	if err := canonRepo.Save("test-campaign", doc); err != nil {
		t.Fatal(err)
	}
	state, _ := stateRepo.Load("test-campaign")
	state.DeadNPCs = append(state.DeadNPCs, domain.NPCDeathRecord{NPCID: "npc-001", Name: "Dead One", Session: 1})
	if err := stateRepo.Save("test-campaign", state); err != nil {
		t.Fatal(err)
	}
	proposal := domain.BatchProposal{
		BatchID: "batch-retry", CampaignID: "test-campaign", Attempt: 3,
		Artifacts: []domain.ContentProposal{{
			ID: "ref-1", Type: "npc", Content: "Dead One gives a quest.",
			EntityReferences: []domain.EntityReference{{EntityID: "npc-001", RequiredState: domain.EntityStateAlive}},
		}},
	}
	result, err := gateSvc.ProcessBatch(ctx, proposal, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.RetryExhausted || !result.Terminal {
		t.Fatalf("expected terminal retry exhaustion: %+v", result)
	}
	// A further attempt on the same batch must return the terminal result
	// without validating again.
	proposal.Attempt = 4
	again, err := gateSvc.ProcessBatch(ctx, proposal, false)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Terminal || again.Attempt != 3 {
		t.Fatalf("terminal result was not replayed: %+v", again)
	}
}

func TestChapterManifestPatchValidationAndPrologue(t *testing.T) {
	svc, tmpDir := setupChapterPartsTest(t)
	opener := "# Chapter 1: The Cavern\n\nOpen with a scene.\n"
	areas1 := generateTestAreas(1, 4, 8)
	areas2 := generateTestAreas(5, 8, 8)
	closing := "## Cierre\n\nOld closing text.\n"
	parts := []struct{ name, content string }{
		{"opener", opener}, {"areas-1", areas1}, {"areas-2", areas2}, {"closing", closing},
	}
	for _, p := range parts {
		res, err := svc.SaveChapterPart("test-campaign", 1, p.name, p.content)
		if err != nil {
			t.Fatalf("save %s: %v", p.name, err)
		}
		if res.Validation == nil {
			t.Fatalf("save %s missing validation", p.name)
		}
	}
	draftDir := filepath.Join(tmpDir, "test-campaign", "chapters", ".draft", "chapter_01")
	manifestData, err := os.ReadFile(filepath.Join(draftDir, "draft.json"))
	if err != nil || !strings.Contains(string(manifestData), `"areas-1"`) {
		t.Fatalf("draft manifest missing: %v %s", err, manifestData)
	}

	// Patch exact literal edit.
	patch, err := svc.PatchChapterPart(PatchChapterPartOptions{
		CampaignID: "test-campaign", ChapterNum: 1, PartName: "closing",
		Edits: []DraftPartEdit{{Find: "Old closing text.", Replace: "A brand new closing text."}},
	})
	if err != nil {
		t.Fatalf("PatchChapterPart edit: %v", err)
	}
	if !patch.Changed || patch.ChangedBytes == 0 {
		t.Fatalf("patch result wrong: %+v", patch)
	}
	closingData, _ := os.ReadFile(filepath.Join(draftDir, "07-closing.md"))
	if !strings.Contains(string(closingData), "A brand new closing text.") || strings.Contains(string(closingData), "Old closing text.") {
		t.Fatalf("closing not patched: %s", closingData)
	}
	if _, err := svc.PatchChapterPart(PatchChapterPartOptions{
		CampaignID: "test-campaign", ChapterNum: 1, PartName: "closing",
		Edits: []DraftPartEdit{{Find: "does-not-exist", Replace: "x"}},
	}); err == nil {
		t.Fatal("expected missing edit target error")
	}

	// Patch by section replacement.
	patch2, err := svc.PatchChapterPart(PatchChapterPartOptions{
		CampaignID: "test-campaign", ChapterNum: 1, PartName: "closing",
		SectionHeading: "## Cierre", SectionContent: "## Cierre\n\nRewritten section.",
	})
	if err != nil {
		t.Fatalf("PatchChapterPart section: %v", err)
	}
	if !patch2.Changed {
		t.Fatalf("section patch not marked changed: %+v", patch2)
	}
	closingData, _ = os.ReadFile(filepath.Join(draftDir, "07-closing.md"))
	if !strings.Contains(string(closingData), "Rewritten section.") {
		t.Fatalf("section not replaced: %s", closingData)
	}

	// Validate part file helper.
	val, err := svc.ValidateChapterPartFile("test-campaign", 1, "areas-1")
	if err != nil {
		t.Fatalf("ValidateChapterPartFile: %v", err)
	}
	if val == nil {
		t.Fatal("nil validation")
	}

	// content_path reads from inside the campaign directory and rejects escapes.
	tmpFile := filepath.Join(tmpDir, "test-campaign", ".tmp", "closing-part.md")
	writeFile(t, tmpFile, "## Cierre\n\nFrom path.\n")
	if resPath, err := svc.SaveChapterPartFromFile("test-campaign", 1, "closing", ".tmp/closing-part.md"); err != nil || resPath.PartsSaved != 4 {
		t.Fatalf("SaveChapterPartFromFile: %v %+v", err, resPath)
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeFile(t, outside, "nope")
	if _, err := svc.SaveChapterPartFromFile("test-campaign", 1, "closing", outside); err == nil {
		t.Fatal("expected content_path outside campaign to be rejected")
	}

	// Finalize succeeds with the generated subtraits and word budget.
	res, err := svc.FinalizeChapterWithOptions("test-campaign", 1, "The Cavern", FinalizeChapterOptions{IsPrologue: false})
	if err != nil {
		t.Fatalf("FinalizeChapterWithOptions: %v", err)
	}
	if res.Status != "ok" || !res.Valid || res.Chapter != "chapter_01.md" {
		t.Fatalf("finalize result wrong: %+v", res)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("expected no warnings for valid fixture, got %+v", res.Warnings)
	}
}

func TestChapterValidationErrorStructured(t *testing.T) {
	svc, _ := setupChapterPartsTest(t)
	if _, err := svc.SaveChapterPart("test-campaign", 1, "opener", "# Cap\n\nToo short."); err != nil {
		t.Fatal(err)
	}
	_, err := svc.FinalizeChapter("test-campaign", 1, "Broken")
	if err == nil {
		t.Fatal("expected validation error")
	}
	verr, ok := err.(*ChapterValidationError)
	if !ok {
		t.Fatalf("expected *ChapterValidationError, got %T: %v", err, err)
	}
	if len(verr.Issues) == 0 {
		t.Fatal("expected structured issues")
	}
	if !strings.Contains(err.Error(), "validation failed") {
		t.Fatalf("error message missing 'validation failed': %v", err)
	}
}
