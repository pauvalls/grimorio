package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compiler"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services/consolidation"
)

func newOneShotTestService(t *testing.T, campaignID string) (*CampaignService, string) {
	t.Helper()
	baseDir := t.TempDir()
	svc := NewCampaignService(
		repository.NewMemoryCampaignRepository(),
		repository.NewMemoryActRepository(),
		repository.NewMemoryCharacterRepository(),
		repository.NewMemoryNPCRepository(),
		repository.NewMemoryQuestRepository(),
		repository.NewMemoryCanonRepository(),
		repository.NewMemoryMonsterRepository(),
		baseDir, "",
	)
	if _, err := svc.CreateCampaignWithMode(campaignID, "One Shot Test", "foggy harbor", "", domain.ModeOneShot); err != nil {
		t.Fatalf("CreateCampaignWithMode: %v", err)
	}
	return svc, baseDir
}

func oneShotOutline(campaignID string, areaCount int) *ChapterOutline {
	areas := make([]ChapterOutlineArea, 0, areaCount)
	for i := 1; i <= areaCount; i++ {
		next := i + 1
		if next > areaCount {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = areaCount
		}
		areas = append(areas, ChapterOutlineArea{
			ID: fmt.Sprintf("%d", i), Name: fmt.Sprintf("Scene %d", i), Summary: "Scene goal and clue",
			Connections: []string{fmt.Sprintf("%d", next), fmt.Sprintf("%d", prev)}, WordBudget: 240,
		})
	}
	return &ChapterOutline{
		CampaignID: campaignID, ChapterNum: 1, Title: "The Salt Lantern",
		LevelRange: "1-3", Areas: areas, TotalWordBudget: areaCount * 240,
	}
}

func oneShotAreaMarkdown(id, next, prev int, creature bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### Area %d: Chamber %d\n\n", id, id)
	fmt.Fprintf(&b, "**Connections:** → Area %d, ← Area %d\n\n", next, prev)
	b.WriteString("> Read-aloud: The lantern reveals a narrow chamber with a cracked mosaic floor and salt-stained walls. The air feels heavy and the sound of the tide echoes through the cracks while the party listens for movement beyond the doorway.\n\n")
	filler := "Damp stone walls carry old carvings, rusted iron and the distant sound of surf below.\n\n"
	for i := 0; i < 6; i++ {
		b.WriteString(filler)
	}
	b.WriteString("***Salt-Crusted Hinge.***\n\n")
	b.WriteString("DC 13 Wisdom (Perception) check reveals a **Clue:** fresh scrape marks leading toward the stairs. The door groans when opened.\n\n")
	if creature {
		b.WriteString("**Creatures:** Salt Crab (CR 1/8, 2). **XP:** 50 XP\n\n")
	} else {
		b.WriteString("**Treasure:** A barnacle-crusted lockbox holding a **Clue:** ledger with carved names.\n\n")
	}
	return b.String()
}

func oneShotChapterParts() (opener, areas, closing string) {
	var ab strings.Builder
	ab.WriteString("## Areas\n\n")
	for i := 1; i <= 5; i++ {
		next := i + 1
		if next > 5 {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = 5
		}
		ab.WriteString(oneShotAreaMarkdown(i, next, prev, i == 3 || i == 5))
	}
	opener = "# Chapter 1: The Salt Lantern\n\n## Opener\n\nThe party arrives at the old lighthouse as the storm closes in. The keeper is missing and the lantern is dark. A village elder offers a small boat and a promise of answers if the flame is relit before midnight.\n\n" +
		strings.Repeat("Rain hammers the shutters while distant bells mark the hour and the harbor fog swallows every ship beyond the breakwater. ", 4) +
		"\n\n## Adventure Background\n\nThree nights ago a creature came ashore with the high tide and carried the keeper into the tunnels under the lighthouse. The flame is a seal that keeps the deeper things in the dark.\n\n" +
		strings.Repeat("The village remembers old treaties and older storms, and the elders whisper that the lantern must burn by midnight or the sea will answer. ", 2) + "\n\n"
	closing = "## Closing\n\nIf the party relights the lantern, the creatures retreat into the flooded tunnels and the village is safe until the next tide. If they fail, the harbor is lost and the sea takes the lighthouse.\n\n" +
		strings.Repeat("The keeper's final entry warns that the flame must never be left unattended and that the sea remembers every name spoken in the dark. ", 3) +
		"\n\n***Last Light.***\n\nThe lighthouse beam sweeps across the waves one last time as the party decides what to carry home.\n"
	return opener, ab.String(), closing
}

func TestCreateCampaignOneShotModeAndConfig(t *testing.T) {
	svc, baseDir := newOneShotTestService(t, "lighthouse-run")

	campaign, err := svc.GetCampaign("lighthouse-run")
	if err != nil {
		t.Fatalf("GetCampaign: %v", err)
	}
	if campaign.Mode != domain.ModeOneShot {
		t.Fatalf("campaign mode = %q, want %q", campaign.Mode, domain.ModeOneShot)
	}

	cfg, err := LoadArchitectConfig(baseDir, "lighthouse-run")
	if err != nil {
		t.Fatalf("LoadArchitectConfig: %v", err)
	}
	if cfg.Mode != domain.ModeOneShot || cfg.ChapterMinAreas != 5 || cfg.ChapterMaxAreas != 8 ||
		cfg.AreaMinWords != 100 || cfg.AreaMaxWords != 300 || cfg.ChapterMinWords != 1200 || cfg.ChapterMaxWords != 3500 {
		t.Fatalf("unexpected one-shot config: %+v", cfg)
	}

	if _, err := os.Stat(filepath.Join(baseDir, "lighthouse-run", "session-zero.md")); !os.IsNotExist(err) {
		t.Fatalf("one-shot must not scaffold session-zero.md (stat err: %v)", err)
	}

	// Campaign default remains unchanged.
	if _, err := svc.CreateCampaign("full-run", "Full Run", "setting", ""); err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}
	fullCfg, err := LoadArchitectConfig(baseDir, "full-run")
	if err != nil {
		t.Fatalf("LoadArchitectConfig full: %v", err)
	}
	if fullCfg.Mode != domain.ModeCampaign || fullCfg.ChapterMinAreas != 7 || fullCfg.ChapterMaxAreas != 15 || fullCfg.ChapterMaxWords != 16000 {
		t.Fatalf("campaign defaults changed: %+v", fullCfg)
	}

	// Mode aliases and invalid values.
	for _, alias := range []string{"one-shot", "one_shot", " ONESHOT "} {
		mode, err := domain.NormalizeMode(alias)
		if err != nil || mode != domain.ModeOneShot {
			t.Fatalf("NormalizeMode(%q) = %q, %v", alias, mode, err)
		}
	}
	if _, err := domain.NormalizeMode("sandbox"); err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestArchitectConfigModeSwitchAndPartialConfig(t *testing.T) {
	dir := t.TempDir()
	campaign := "switch-mode"

	// Partial JSON with oneshot mode must normalize to one-shot defaults.
	writeFile(t, filepath.Join(dir, campaign, "state", "architect_config.json"), `{"mode":"oneshot","session_language":"es"}`)
	cfg, err := LoadArchitectConfig(dir, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeOneShot || cfg.ChapterMinAreas != 5 || cfg.ChapterMaxAreas != 8 || cfg.AreaMaxWords != 300 || cfg.SessionLanguage != "es" {
		t.Fatalf("partial oneshot config not normalized: %+v", cfg)
	}

	// Switching back to campaign resets unspecified budgets to campaign defaults.
	cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Mode: domain.ModeCampaign, PhaseModels: map[string]string{"chapter": "fast"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeCampaign || cfg.ChapterMinAreas != 7 || cfg.ChapterMaxAreas != 15 || cfg.SessionLanguage != "es" || cfg.ModelForPhase("chapter") != "fast" {
		t.Fatalf("mode switch did not reset budgets/preserve metadata: %+v", cfg)
	}

	// Explicit budget overrides survive the switch.
	cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Mode: domain.ModeOneShot, ChapterMinAreas: 6}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != domain.ModeOneShot || cfg.ChapterMinAreas != 6 || cfg.ChapterMaxAreas != 8 || cfg.ChapterMaxWords != 3500 {
		t.Fatalf("explicit override after mode switch wrong: %+v", cfg)
	}
}

func TestOneShotChapterGuardsGateAndExport(t *testing.T) {
	svc, baseDir := newOneShotTestService(t, "gate-run")
	ctx := context.Background()

	// One-shot outline accepts 5-8 areas and rejects chapter 0 or 2.
	outline := oneShotOutline("gate-run", 5)
	res, err := svc.SaveChapterOutline(outline)
	if err != nil {
		t.Fatalf("SaveChapterOutline: %v", err)
	}
	if !res.Validation.Valid {
		t.Fatalf("expected valid one-shot outline, got %+v", res.Validation.Issues)
	}
	badChapter := oneShotOutline("gate-run", 5)
	badChapter.ChapterNum = 2
	badRes, err := svc.SaveChapterOutline(badChapter)
	if err != nil {
		t.Fatalf("SaveChapterOutline chapter 2: %v", err)
	}
	if badRes.Validation.Valid {
		t.Fatalf("chapter 2 must be invalid in oneshot mode: %+v", badRes.Validation)
	}
	foundCode := false
	for _, issue := range badRes.Validation.Issues {
		if issue.Code == "oneshot_chapter_number" {
			foundCode = true
		}
	}
	if !foundCode {
		t.Fatalf("expected oneshot_chapter_number issue, got %+v", badRes.Validation.Issues)
	}

	if _, err := svc.SaveChapterPart("gate-run", 0, "opener", "prologue"); err == nil || !strings.Contains(err.Error(), "only support chapter 1") {
		t.Fatalf("expected chapter guard error, got %v", err)
	}
	if _, err := svc.SaveChapterPart("gate-run", 2, "opener", "chapter two"); err == nil || !strings.Contains(err.Error(), "only support chapter 1") {
		t.Fatalf("expected chapter guard error, got %v", err)
	}
	if _, err := svc.FinalizeChapterWithOptions("gate-run", 2, "Too Far", FinalizeChapterOptions{}); err == nil || !strings.Contains(err.Error(), "only support chapter 1") {
		t.Fatalf("expected finalize guard error, got %v", err)
	}

	// Before finalizing, the gate is not ready.
	check, err := svc.CheckOneShot("gate-run")
	if err != nil {
		t.Fatalf("CheckOneShot: %v", err)
	}
	if check.Ready || check.Mode != domain.ModeOneShot || check.Budget.ChapterMinAreas != 5 {
		t.Fatalf("expected not ready before chapter exists: %+v", check)
	}

	// Save the compact chapter parts and finalize.
	opener, areas, closing := oneShotChapterParts()
	for part, content := range map[string]string{"opener": opener, "areas-1": areas, "closing": closing} {
		partRes, perr := svc.SaveChapterPart("gate-run", 1, part, content)
		if perr != nil {
			t.Fatalf("SaveChapterPart(%s): %v", part, perr)
		}
		if part == "areas-1" && partRes.Validation != nil && !partRes.Validation.Valid {
			t.Fatalf("areas-1 part invalid: %+v", partRes.Validation.Issues)
		}
	}
	finalRes, err := svc.FinalizeChapterWithOptions("gate-run", 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err != nil {
		t.Fatalf("FinalizeChapter: %v", err)
	}
	if !finalRes.Valid || finalRes.Areas != 5 || finalRes.WordCount < 1200 || finalRes.WordCount > 3500 {
		t.Fatalf("unexpected finalize result: %+v", finalRes)
	}

	check, err = svc.CheckOneShot("gate-run")
	if err != nil {
		t.Fatalf("CheckOneShot: %v", err)
	}
	if !check.Ready || check.Chapter != "chapters/chapter_01.md" || check.Areas != 5 || check.WordCount < 1200 {
		t.Fatalf("expected ready one-shot: %+v", check)
	}

	// Extra chapters (including a prologue) are rejected by the gate.
	writeFile(t, filepath.Join(baseDir, "gate-run", "chapters", "chapter_00.md"), "# Prologue\n")
	check, err = svc.CheckOneShot("gate-run")
	if err != nil {
		t.Fatal(err)
	}
	if check.Ready {
		t.Fatalf("expected not ready with prologue file: %+v", check)
	}
	extraFound := false
	for _, issue := range check.Issues {
		if issue.Code == "oneshot_extra_chapter" && strings.Contains(issue.Message, "chapter_00.md") {
			extraFound = true
		}
	}
	if !extraFound {
		t.Fatalf("expected oneshot_extra_chapter for chapter_00.md, got %+v", check.Issues)
	}
	_ = os.Remove(filepath.Join(baseDir, "gate-run", "chapters", "chapter_00.md"))

	// Consistency engine skips campaign-only consolidation analyzers in oneshot mode.
	canonRepo := repository.NewMemoryCanonRepository()
	stateRepo := repository.NewMemoryNarrativeStateRepository()
	canonSvc := NewCanonService(canonRepo, stateRepo, repository.NewMemoryCheckpointRepository())
	if err := canonSvc.SaveCanon(ctx, &domain.CanonDocument{SchemaVersion: domain.SchemaVersionV2, CampaignID: "gate-run"}); err != nil {
		t.Fatal(err)
	}
	stateSvc := NewNarrativeStateService(stateRepo, canonRepo)
	engine := NewValidationEngine(canonSvc, stateSvc, repository.NewMemoryFactionRepository(), baseDir)
	engine.consolidator = NewConsolidationAdapterWithReader(baseDir, &fakeReader{files: []consolidation.CampaignFile{
		{RelPath: "chapters/chapter_01.md", Content: "Treaty of Ashford 1247. Treaty of Ashford 1251.\n"},
	}})
	report, err := engine.CheckConsistency(ctx, "gate-run", domain.ConsistencyScopeFull)
	if err != nil {
		t.Fatalf("CheckConsistency: %v", err)
	}
	for _, issue := range report.Issues {
		if strings.HasPrefix(issue.Rule, "consolidation_") {
			t.Fatalf("consolidation analyzers must be skipped for one-shots: %+v", issue)
		}
	}
	if report.Errors > 0 || report.Criticals > 0 {
		t.Fatalf("expected no blocking consistency issues for clean one-shot: %+v", report.Issues)
	}

	// Minimal one-shot exports to markdown because missing optional sections are skipped.
	exporterDir := filepath.Join(baseDir, "gate-run")
	mdPath, err := compiler.NewMarkdownExporter().Export(ctx, exporterDir, "The Salt Lantern")
	if err != nil {
		t.Fatalf("markdown export: %v", err)
	}
	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "The Salt Lantern") || strings.Contains(string(md), "Appendices") {
		t.Fatalf("unexpected one-shot markdown export: %s", md)
	}
}

func TestOneShotCheckRejectsCampaignMode(t *testing.T) {
	svc, baseDir := newOneShotTestService(t, "not-oneshot")
	_ = baseDir
	// Flip mode off; the gate must report oneshot_mode_required.
	if _, err := SetArchitectConfig(svc.baseDir, "not-oneshot", ArchitectConfig{Mode: domain.ModeCampaign}, false); err != nil {
		t.Fatal(err)
	}
	res, err := svc.CheckOneShot("not-oneshot")
	if err != nil {
		t.Fatal(err)
	}
	if res.Ready || len(res.Issues) == 0 || res.Issues[0].Code != "oneshot_mode_required" {
		t.Fatalf("expected oneshot_mode_required, got %+v", res)
	}
}

func TestOneShotClosingEnforcedAfterAreas(t *testing.T) {
	svc, baseDir := newOneShotTestService(t, "closing-run")
	if _, err := svc.SaveChapterOutline(oneShotOutline("closing-run", 5)); err != nil {
		t.Fatal(err)
	}
	opener, areas, closing := oneShotChapterParts()
	if _, err := svc.SaveChapterPart("closing-run", 1, "opener", opener); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("closing-run", 1, "areas-1", areas); err != nil {
		t.Fatal(err)
	}

	// Without a closing part after the areas, finalize must fail with a structured issue.
	_, err := svc.FinalizeChapterWithOptions("closing-run", 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err == nil {
		t.Fatal("expected finalize to fail without a one-shot closing section")
	}
	var valErr *ChapterValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ChapterValidationError, got %T: %v", err, err)
	}
	foundMissing := false
	for _, issue := range valErr.Issues {
		if issue.Code == "oneshot_closing_missing" {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("expected oneshot_closing_missing, got %+v", valErr.Issues)
	}
	if _, statErr := os.Stat(filepath.Join(baseDir, "closing-run", "chapters", "chapter_01.md")); !os.IsNotExist(statErr) {
		t.Fatalf("failed finalize must not write chapter_01.md (stat err: %v)", statErr)
	}

	// Saving the closing part last produces an ending after the areas.
	if _, err := svc.SaveChapterPart("closing-run", 1, "closing", closing); err != nil {
		t.Fatal(err)
	}
	finalRes, err := svc.FinalizeChapterWithOptions("closing-run", 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err != nil {
		t.Fatalf("finalize with closing: %v", err)
	}
	if !finalRes.Valid || finalRes.WordCount < 1200 || finalRes.WordCount > 3500 {
		t.Fatalf("unexpected finalize result: %+v", finalRes)
	}
	chapter, err := os.ReadFile(filepath.Join(baseDir, "closing-run", "chapters", "chapter_01.md"))
	if err != nil {
		t.Fatal(err)
	}
	closeIdx := strings.Index(string(chapter), "## Closing")
	lastAreaIdx := strings.LastIndex(string(chapter), "### Area")
	if closeIdx < 0 || lastAreaIdx < 0 || closeIdx < lastAreaIdx {
		t.Fatalf("closing must come after the last area (closing=%d, last area=%d)", closeIdx, lastAreaIdx)
	}
	check, err := svc.CheckOneShot("closing-run")
	if err != nil {
		t.Fatal(err)
	}
	if !check.Ready {
		t.Fatalf("expected ready one-shot with closing, got %+v", check.Issues)
	}

	// A closing chapter section placed before the areas does not satisfy the gate.
	svc2, _ := newOneShotTestService(t, "closing-before")
	if _, err := svc2.SaveChapterOutline(oneShotOutline("closing-before", 5)); err != nil {
		t.Fatal(err)
	}
	earlyOpener := "# Chapter 1: The Salt Lantern\n\n" + closing + "\n\n" +
		strings.TrimPrefix(opener, "# Chapter 1: The Salt Lantern\n\n")
	if _, err := svc2.SaveChapterPart("closing-before", 1, "opener", earlyOpener); err != nil {
		t.Fatal(err)
	}
	if _, err := svc2.SaveChapterPart("closing-before", 1, "areas-1", areas); err != nil {
		t.Fatal(err)
	}
	_, err = svc2.FinalizeChapterWithOptions("closing-before", 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err == nil || !errors.As(err, &valErr) {
		t.Fatalf("expected closing-before-areas to fail finalize, got %v", err)
	}
	foundMissing = false
	for _, issue := range valErr.Issues {
		if issue.Code == "oneshot_closing_missing" {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("expected oneshot_closing_missing for closing before areas, got %+v", valErr.Issues)
	}
}

func TestOneShotClosingTooShortFailsLint(t *testing.T) {
	svc, baseDir := newOneShotTestService(t, "closing-short")
	if _, err := svc.SaveChapterOutline(oneShotOutline("closing-short", 5)); err != nil {
		t.Fatal(err)
	}
	opener, areas, _ := oneShotChapterParts()
	writeFile(t, filepath.Join(baseDir, "closing-short", "chapters", "chapter_01.md"), opener+"\n"+areas+"\n## Closing\n\nShort.\n")
	lint, err := svc.LintChapter("closing-short", 1)
	if err != nil {
		t.Fatal(err)
	}
	if lint.Valid {
		t.Fatalf("expected invalid lint for short closing: %+v", lint)
	}
	found := false
	for _, issue := range lint.Issues {
		if issue.Code == "oneshot_closing_too_short" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected oneshot_closing_too_short, got %+v", lint.Issues)
	}
	check, err := svc.CheckOneShot("closing-short")
	if err != nil {
		t.Fatal(err)
	}
	if check.Ready {
		t.Fatalf("expected not ready for short closing: %+v", check.Issues)
	}
}
