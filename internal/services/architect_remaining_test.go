package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/repository"
)

func TestArchitectConfigDefaultsMergeAndModelProfile(t *testing.T) {
	dir := t.TempDir()
	campaign := "config-test"
	cfg, err := LoadArchitectConfig(dir, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ChapterMinAreas != 7 || cfg.ChapterMaxAreas != 15 || cfg.AreaMinWords != 150 || cfg.AreaMaxWords != 600 || cfg.MinSubtraits != 1 || !cfg.OutlineRequired {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{
		ChapterMinAreas: 8, AreaMaxWords: 450, ChapterMaxWords: 12000,
		PhaseModels: map[string]string{"Chapter": "fast-model", "patch": "small-model"},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ChapterMinAreas != 8 || cfg.AreaMaxWords != 450 || cfg.ChapterMaxWords != 12000 {
		t.Fatalf("update not applied: %+v", cfg)
	}
	if cfg.ModelForPhase("chapter") != "fast-model" || cfg.ModelForPhase("PATCH") != "small-model" {
		t.Fatalf("phase models wrong: %+v", cfg.PhaseModels)
	}
	cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{PhaseModels: map[string]string{"gate": "cheap-model", "patch": ""}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ModelForPhase("gate") != "cheap-model" || cfg.ModelForPhase("patch") != "" || cfg.ModelForPhase("chapter") != "fast-model" {
		t.Fatalf("phase models merge/delete wrong: %+v", cfg.PhaseModels)
	}
	reloaded, err := LoadArchitectConfig(dir, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.ChapterMinAreas != 8 || reloaded.ModelForPhase("gate") != "cheap-model" {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
}

func buildValidOutline(chapter int) *ChapterOutline {
	areas := make([]ChapterOutlineArea, 0, 7)
	for i := 1; i <= 7; i++ {
		next := i + 1
		if next > 7 {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = 7
		}
		areas = append(areas, ChapterOutlineArea{
			ID: fmt.Sprintf("%d", i), Name: fmt.Sprintf("Area %d", i), Summary: "Scene goal and clue",
			Connections: []string{fmt.Sprintf("%d", next), fmt.Sprintf("%d", prev)}, WordBudget: 450,
		})
	}
	return &ChapterOutline{
		CampaignID: "test-campaign", ChapterNum: chapter, Title: "Outline Chapter",
		LevelRange: "1-3", Areas: areas, NPCs: []string{"Guard"}, Encounters: []string{"Ambush"}, TotalWordBudget: 3200,
	}
}

func TestChapterOutlineSaveGetValidationAndBudgets(t *testing.T) {
	svc, _ := setupChapterPartsTest(t)
	outline := buildValidOutline(1)
	res, err := svc.SaveChapterOutline(outline)
	if err != nil {
		t.Fatalf("SaveChapterOutline: %v", err)
	}
	if !res.Validation.Valid || res.Validation.AreaCount != 7 || res.Validation.PlannedWords != 3150 {
		t.Fatalf("valid outline validation wrong: %+v %+v", res.Validation, res.Outline)
	}
	loaded, err := svc.GetChapterOutline("test-campaign", 1)
	if err != nil || loaded.Title != "Outline Chapter" || len(loaded.Areas) != 7 {
		t.Fatalf("GetChapterOutline: %v %+v", err, loaded)
	}

	// Missing reverse connection + duplicate + area budget warnings.
	bad := buildValidOutline(2)
	bad.Areas[0].Connections = []string{"2", "99"}
	bad.Areas[1].Connections = []string{"3"}
	bad.Areas[2].ID = "2"
	bad.Areas[3].WordBudget = 50
	badRes, err := svc.SaveChapterOutline(bad)
	if err != nil {
		t.Fatal(err)
	}
	if badRes.Validation.Valid {
		t.Fatalf("expected invalid outline: %+v", badRes.Validation)
	}
	codes := map[string]bool{}
	for _, issue := range badRes.Validation.Issues {
		codes[issue.Code] = true
	}
	for _, want := range []string{"outline_duplicate_area", "outline_bidirectional", "outline_connection_target", "outline_area_budget"} {
		if !codes[want] {
			t.Fatalf("outline validation missing %q: %+v", want, badRes.Validation.Issues)
		}
	}

	// Configurable chapter/prologue budget warnings.
	if _, err := SetArchitectConfig(svc.baseDir, "test-campaign", ArchitectConfig{ChapterMinAreas: 8, ChapterMaxAreas: 8}, false); err != nil {
		t.Fatal(err)
	}
	custom := buildValidOutline(3)
	customRes, err := svc.SaveChapterOutline(custom)
	if err != nil {
		t.Fatal(err)
	}
	foundCount := false
	for _, issue := range customRes.Validation.Issues {
		if issue.Code == "outline_area_count" {
			foundCount = true
		}
	}
	if !foundCount {
		t.Fatalf("expected outline_area_count under custom budget: %+v", customRes.Validation.Issues)
	}
}

func TestChapterFactionTrackerValidationAndAutoFix(t *testing.T) {
	baseDir := t.TempDir()
	campaign := "autofix-test"
	writeFile(t, filepath.Join(baseDir, campaign, "lore.md"), "# Lore\n")
	content := "# Chapter 1\n\n# Duplicate H1\n\n***Sub-trait.***\n\n[Lore](lore.md)\n\nLa facción `O Areal −1` pierde poder.\n\n> **Faction Tracker**\n>\n> | Faction | Starting | Current | Delta | Trend |\n> |---|---|---|---|---|\n> | Cofradía | +10 | +12 | +5 | ↓ |\n> | Cofradía | +10 | +12 | +5 | ↓ |\n"
	issues := ValidateChapterContentWithConfig(content, 1, false, ArchitectConfig{AreaMinWords: 1, AreaMaxWords: 1000, MinSubtraits: 1, ChapterMinWords: 1, ChapterMaxWords: 1000})
	codes := map[string]int{}
	for _, issue := range issues {
		codes[issue.Code]++
	}
	if codes["duplicate_h1"] == 0 || codes["backtick_artifact"] == 0 || codes["faction_tracker_mismatch"] == 0 {
		t.Fatalf("expected mechanical/faction issues, got %+v", issues)
	}
	fixed, fixes := AutoFixChapterContent(baseDir+"/"+campaign, "chapters/chapter_01.md", content)
	if len(fixes) < 4 {
		t.Fatalf("expected fixes for H1/backticks/link/faction, got %+v", fixes)
	}
	if strings.Contains(fixed, "\n# Duplicate H1") || !strings.Contains(fixed, "\n## Duplicate H1") {
		t.Fatalf("duplicate H1 not fixed:\n%s", fixed)
	}
	if strings.Contains(fixed, "`O Areal") {
		t.Fatalf("backticks not fixed:\n%s", fixed)
	}
	if !strings.Contains(fixed, "[Lore](../lore.md)") {
		t.Fatalf("root-relative link not rewritten:\n%s", fixed)
	}
	if !strings.Contains(fixed, "| Cofradía | +10 | +12 | +2 | ↑ |") {
		t.Fatalf("faction tracker not fixed:\n%s", fixed)
	}
}

func TestFinalizeAutoFixAndLintChapter(t *testing.T) {
	svc, tmpDir := setupChapterPartsTest(t)
	writeFile(t, filepath.Join(tmpDir, "test-campaign", "lore.md"), "# Lore\n")
	opener := "# Chapter 1: The Test\n\n# Extra Heading\n\n***Trait.***\n\nSee [Lore](../lore.md).\n"
	areas1 := generateTestAreas(1, 4, 8)
	areas2 := generateTestAreas(5, 8, 8)
	closing := "## Cierre\n\n> **Faction Tracker**\n>\n> | Faction | Starting | Current | Delta | Trend |\n> |---|---|---|---|---|\n> | Cofradía | +10 | +12 | +5 | ↓ |\n"
	for _, p := range []struct{ name, content string }{
		{"opener", opener}, {"areas-1", areas1}, {"areas-2", areas2}, {"closing", closing},
	} {
		if _, err := svc.SaveChapterPart("test-campaign", 1, p.name, p.content); err != nil {
			t.Fatalf("save %s: %v", p.name, err)
		}
	}
	lintDraft, err := svc.LintChapter("test-campaign", 1)
	if err != nil {
		t.Fatalf("LintChapter draft: %v", err)
	}
	if lintDraft.Source != "draft" || lintDraft.Valid {
		t.Fatalf("expected invalid draft lint, got %+v", lintDraft)
	}
	// Without auto_fix finalize refuses with structured issues.
	if _, err := svc.FinalizeChapterWithOptions("test-campaign", 1, "The Test", FinalizeChapterOptions{}); err == nil {
		t.Fatal("expected validation failure without auto_fix")
	}
	res, err := svc.FinalizeChapterWithOptions("test-campaign", 1, "The Test", FinalizeChapterOptions{AutoFix: true})
	if err != nil {
		t.Fatalf("finalize with auto_fix: %v", err)
	}
	if len(res.AppliedFixes) == 0 {
		t.Fatalf("expected applied fixes, got %+v", res)
	}
	finalData, _ := os.ReadFile(filepath.Join(tmpDir, "test-campaign", "chapters", "chapter_01.md"))
	if !strings.Contains(string(finalData), "## Extra Heading") || !strings.Contains(string(finalData), "](<../lore.md>)") && !strings.Contains(string(finalData), "](../lore.md)") {
		t.Fatalf("final chapter not auto-fixed:\n%s", finalData)
	}
	if !strings.Contains(string(finalData), "| +2 | ↑ |") {
		t.Fatalf("faction tracker not fixed at finalize:\n%s", finalData)
	}
	lintFinal, err := svc.LintChapter("test-campaign", 1)
	if err != nil {
		t.Fatalf("LintChapter final: %v", err)
	}
	if lintFinal.Source != "final" || !lintFinal.Valid {
		t.Fatalf("expected valid final lint, got %+v", lintFinal)
	}
	if _, err := svc.LintChapter("test-campaign", 99); err == nil {
		t.Fatal("expected missing chapter lint error")
	}
}

func TestChapterWordBudgetConfigurable(t *testing.T) {
	svc, _ := setupChapterPartsTest(t)
	parts := []struct{ name, content string }{
		{"opener", "# Cap\n\n***Trait.***\n"},
		{"areas-1", generateTestAreas(1, 4, 8)},
		{"areas-2", generateTestAreas(5, 8, 8)},
		{"closing", "## Cierre\n\nFinal.\n"},
	}
	for _, p := range parts {
		if _, err := svc.SaveChapterPart("test-campaign", 1, p.name, p.content); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := SetArchitectConfig(svc.baseDir, "test-campaign", ArchitectConfig{ChapterMinWords: 50000, ChapterMaxWords: 60000}, false); err != nil {
		t.Fatal(err)
	}
	lint, err := svc.LintChapter("test-campaign", 1)
	if err != nil {
		t.Fatal(err)
	}
	if lint.Valid {
		t.Fatalf("expected custom word budget to reject chapter: %+v", lint)
	}
	found := false
	for _, issue := range lint.Issues {
		if issue.Code == "chapter_word_count" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing chapter_word_count issue: %+v", lint.Issues)
	}
}

func TestGoldenArchitectPipeline(t *testing.T) {
	svc, tmpDir := setupChapterPartsTest(t)
	base := svc.baseDir
	campaign := "test-campaign"

	// 1. Cheap outline validated before prose.
	outline := buildValidOutline(1)
	outlineRes, err := svc.SaveChapterOutline(outline)
	if err != nil || !outlineRes.Validation.Valid {
		t.Fatalf("outline: %v %+v", err, outlineRes)
	}
	// 2. Files -> draft parts.
	writeFile(t, filepath.Join(tmpDir, campaign, "lore.md"), "# Lore\n\nEn el Año 620 ocurrió.\n")
	_ = base
	// 3. Write draft parts, patch a line, finalize.
	parts := []struct{ name, content string }{
		{"opener", "# Chapter 1\n\n***Trait.***\n\nSee [Lore](../lore.md).\n"},
		{"areas-1", generateTestAreas(1, 4, 8)},
		{"areas-2", generateTestAreas(5, 8, 8)},
		{"closing", "## Cierre\n\nOld text.\n"},
	}
	for _, p := range parts {
		if _, err := svc.SaveChapterPart(campaign, 1, p.name, p.content); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := os.ReadFile(filepath.Join(tmpDir, campaign, "chapters", ".draft", "chapter_01", "05-areas-1.md"))
	patchRes, err := svc.PatchChapterPart(PatchChapterPartOptions{
		CampaignID: campaign, ChapterNum: 1, PartName: "closing",
		Edits: []DraftPartEdit{{Find: "Old text.", Replace: "New closing text."}},
	})
	if err != nil || !patchRes.Changed {
		t.Fatalf("patch: %v %+v", err, patchRes)
	}
	after, _ := os.ReadFile(filepath.Join(tmpDir, campaign, "chapters", ".draft", "chapter_01", "05-areas-1.md"))
	if string(before) != string(after) {
		t.Fatal("patch modified an unrelated part")
	}
	res, err := svc.FinalizeChapterWithOptions(campaign, 1, "Golden", FinalizeChapterOptions{})
	if err != nil || !res.Valid {
		t.Fatalf("finalize: %v %+v", err, res)
	}
	// 4. Read-only lint of final chapter.
	lint, err := svc.LintChapter(campaign, 1)
	if err != nil || !lint.Valid || lint.Source != "final" {
		t.Fatalf("lint: %v %+v", err, lint)
	}
}

func BenchmarkArchitectChapterLint(b *testing.B) {
	svc, _ := setupChapterPartsBench(b)
	if _, err := svc.SaveChapterPart("bench-campaign", 1, "opener", "# Cap\n\n***Trait.***\n"); err != nil {
		b.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("bench-campaign", 1, "areas-1", lintFixtureAreas(1, 4, 8)); err != nil {
		b.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("bench-campaign", 1, "areas-2", lintFixtureAreas(5, 8, 8)); err != nil {
		b.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("bench-campaign", 1, "closing", "## Cierre\n\nDone.\n"); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.LintChapter("bench-campaign", 1); err != nil {
			b.Fatal(err)
		}
	}
}

func setupChapterPartsBench(b *testing.B) (*CampaignService, string) {
	b.Helper()
	dir := b.TempDir()
	repo := repository.NewMemoryCampaignRepository()
	svc := NewCampaignService(repo, repository.NewMemoryActRepository(), repository.NewMemoryCharacterRepository(),
		repository.NewMemoryNPCRepository(), repository.NewMemoryQuestRepository(), repository.NewMemoryCanonRepository(),
		repository.NewMemoryMonsterRepository(), dir, "")
	if _, err := svc.CreateCampaign("bench-campaign", "Bench", "setting", ""); err != nil {
		b.Fatal(err)
	}
	return svc, dir
}

func lintFixtureAreas(start, end, total int) string {
	var sb strings.Builder
	sb.WriteString("## Areas\n\n")
	filler := strings.Repeat("word ", 170)
	for i := start; i <= end; i++ {
		next := i + 1
		if next > total {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = total
		}
		fmt.Fprintf(&sb, "### Area %d: Room %d\n\n***Room %d.***\n\n", i, i, i)
		fmt.Fprintf(&sb, "> **Read-Aloud Text:** *%s*\n\n", filler)
		fmt.Fprintf(&sb, "**Description:** %s\n\n", filler)
		sb.WriteString("**Creatures:**\n- 1 **Goblin**\n\n**Treasure:**\n- **XP:** 50 XP\n- **Coin:** 10 gp\n\n")
		fmt.Fprintf(&sb, "**Connections:**\n- → Area %d\n- ← Area %d\n\n", next, prev)
		sb.WriteString("**Secrets and Traps:**\n- **Detect:** Perception DC 12\n\n**Development:**\n- If they attack: they fight.\n\n")
	}
	return sb.String()
}

func TestOutlineRequiredBlocksFinalize(t *testing.T) {
	svc, tmpDir := setupChapterPartsTest(t)
	if err := os.Remove(filepath.Join(tmpDir, "test-campaign", "chapters", ".outlines", "chapter_01.json")); err != nil {
		t.Fatal(err)
	}
	parts := []struct{ name, content string }{
		{"opener", "# Cap\n\n***Trait.***\n"},
		{"areas-1", generateTestAreas(1, 4, 8)},
		{"areas-2", generateTestAreas(5, 8, 8)},
		{"closing", "## Cierre\n\nDone.\n"},
	}
	for _, p := range parts {
		if _, err := svc.SaveChapterPart("test-campaign", 1, p.name, p.content); err != nil {
			t.Fatal(err)
		}
	}
	_, err := svc.FinalizeChapterWithOptions("test-campaign", 1, "No Outline", FinalizeChapterOptions{})
	if err == nil {
		t.Fatal("expected finalize to require outline")
	}
	verr, ok := err.(*ChapterValidationError)
	if !ok {
		t.Fatalf("expected ChapterValidationError, got %T: %v", err, err)
	}
	found := false
	for _, issue := range verr.Issues {
		if issue.Code == "outline_missing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected outline_missing issue, got %+v", verr.Issues)
	}
	lint, lerr := svc.LintChapter("test-campaign", 1)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if lint.Valid {
		t.Fatalf("expected lint invalid without outline: %+v", lint)
	}
	lintMissing := false
	for _, issue := range lint.Issues {
		if issue.Code == "outline_missing" {
			lintMissing = true
		}
	}
	if !lintMissing {
		t.Fatalf("expected lint outline_missing, got %+v", lint.Issues)
	}
	seedChapterOutline(t, svc, 1, 8)
	if _, err := svc.FinalizeChapterWithOptions("test-campaign", 1, "With Outline", FinalizeChapterOptions{}); err != nil {
		t.Fatalf("finalize after saving outline: %v", err)
	}
}
