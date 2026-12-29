package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

func newFormatTestService(t *testing.T) (*CampaignService, string) {
	t.Helper()
	baseDir := t.TempDir()
	svc := NewCampaignService(
		repository.NewFilesystemCampaignRepository(baseDir),
		repository.NewMemoryActRepository(),
		repository.NewMemoryCharacterRepository(),
		repository.NewMemoryNPCRepository(),
		repository.NewMemoryQuestRepository(),
		repository.NewMemoryCanonRepository(),
		repository.NewMemoryMonsterRepository(),
		baseDir, "",
	)
	return svc, baseDir
}

func formatOutline(campaignID string, chapter, areaCount, wordBudget int, totalBudget int) *ChapterOutline {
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
			Connections: []string{fmt.Sprintf("%d", next), fmt.Sprintf("%d", prev)}, WordBudget: wordBudget,
		})
	}
	return &ChapterOutline{
		CampaignID: campaignID, ChapterNum: chapter, Title: "The Salt Lantern",
		LevelRange: "1-3", Areas: areas, TotalWordBudget: totalBudget,
	}
}

func TestCreateCampaignWithFormats(t *testing.T) {
	cases := []struct {
		format       string
		wantFormat   string
		wantMode     string
		sessionZero  bool
		minAreas     int
		maxAreas     int
		areaMinWords int
		areaMaxWords int
		chapMinWords int
		chapMaxWords int
		minChapters  int
		maxChapters  int
	}{
		{domain.FormatOneShot, domain.FormatOneShot, domain.ModeOneShot, false, 5, 8, 100, 300, 1200, 3500, 1, 1},
		{domain.FormatOneShotContinuable, domain.FormatOneShotContinuable, domain.ModeOneShot, false, 5, 8, 100, 300, 1200, 3500, 1, 1},
		{domain.FormatShort, domain.FormatShort, domain.ModeCampaign, true, 7, 15, 150, 600, 3000, 16000, 2, 5},
		{domain.FormatShortCliffhanger, domain.FormatShortCliffhanger, domain.ModeCampaign, true, 7, 15, 150, 600, 3000, 16000, 2, 5},
		{domain.FormatLong, domain.FormatLong, domain.ModeCampaign, true, 7, 15, 150, 600, 3000, 16000, 6, 12},
	}
	for _, tc := range cases {
		t.Run(tc.format, func(t *testing.T) {
			svc, baseDir := newFormatTestService(t)
			campaign, err := svc.CreateCampaignWithFormat(tc.format+"-campaign", "Format Test", "setting", "", "", tc.format)
			if err != nil {
				t.Fatalf("CreateCampaignWithFormat: %v", err)
			}
			if campaign.Format != tc.wantFormat || campaign.Mode != tc.wantMode {
				t.Fatalf("campaign format/mode = %q/%q, want %q/%q", campaign.Format, campaign.Mode, tc.wantFormat, tc.wantMode)
			}
			stored, err := svc.GetCampaign(tc.format + "-campaign")
			if err != nil {
				t.Fatal(err)
			}
			if stored.Format != tc.wantFormat || stored.Mode != tc.wantMode {
				t.Fatalf("stored format/mode = %q/%q", stored.Format, stored.Mode)
			}

			_, statErr := os.Stat(filepath.Join(baseDir, tc.format+"-campaign", "session-zero.md"))
			if tc.sessionZero && statErr != nil {
				t.Fatalf("expected session-zero.md: %v", statErr)
			}
			if !tc.sessionZero && !os.IsNotExist(statErr) {
				t.Fatalf("expected no session-zero.md, stat err: %v", statErr)
			}

			cfg, err := LoadArchitectConfig(baseDir, tc.format+"-campaign")
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Format != tc.wantFormat || cfg.Mode != tc.wantMode {
				t.Fatalf("config format/mode = %q/%q, want %q/%q", cfg.Format, cfg.Mode, tc.wantFormat, tc.wantMode)
			}
			if cfg.ChapterCountMin != tc.minChapters || cfg.ChapterCountMax != tc.maxChapters {
				t.Fatalf("chapter counts = %d-%d, want %d-%d", cfg.ChapterCountMin, cfg.ChapterCountMax, tc.minChapters, tc.maxChapters)
			}
			if cfg.ChapterMinAreas != tc.minAreas || cfg.ChapterMaxAreas != tc.maxAreas ||
				cfg.AreaMinWords != tc.areaMinWords || cfg.AreaMaxWords != tc.areaMaxWords ||
				cfg.ChapterMinWords != tc.chapMinWords || cfg.ChapterMaxWords != tc.chapMaxWords {
				t.Fatalf("unexpected budgets for %s: %+v", tc.format, cfg)
			}
		})
	}

	t.Run("alias canonicalized", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign, err := svc.CreateCampaignWithFormat("alias-run", "Alias", "setting", "", "", "larga")
		if err != nil {
			t.Fatal(err)
		}
		if campaign.Format != domain.FormatLong || campaign.Mode != domain.ModeCampaign {
			t.Fatalf("alias not canonical: %+v", campaign)
		}
		cfg, _ := LoadArchitectConfig(baseDir, "alias-run")
		if cfg.Format != domain.FormatLong || cfg.ChapterCountMax != 12 {
			t.Fatalf("alias config wrong: %+v", cfg)
		}
	})

	t.Run("incompatible mode and format", func(t *testing.T) {
		svc, _ := newFormatTestService(t)
		if _, err := svc.CreateCampaignWithFormat("bad-combo", "Bad", "setting", "", domain.ModeOneShot, domain.FormatLong); err == nil {
			t.Fatal("expected error for oneshot mode with long format")
		}
	})

	t.Run("mode helpers derive default formats", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		c, err := svc.CreateCampaignWithMode("mode-campaign", "Mode Campaign", "setting", "", domain.ModeCampaign)
		if err != nil {
			t.Fatal(err)
		}
		if c.Format != domain.FormatShort {
			t.Fatalf("campaign mode format = %q, want short", c.Format)
		}
		o, err := svc.CreateCampaignWithMode("mode-oneshot", "Mode OneShot", "setting", "", domain.ModeOneShot)
		if err != nil {
			t.Fatal(err)
		}
		if o.Format != domain.FormatOneShot {
			t.Fatalf("oneshot mode format = %q, want oneshot", o.Format)
		}
		cfg, _ := LoadArchitectConfig(baseDir, "mode-campaign")
		if cfg.Format != domain.FormatShort || cfg.ChapterCountMin != 2 || cfg.ChapterCountMax != 5 {
			t.Fatalf("campaign mode config = %+v", cfg)
		}
	})
}

func TestArchitectConfigFormatDefaultsNormalizeAndSwitch(t *testing.T) {
	def := DefaultArchitectConfig()
	if def.Format != domain.FormatShort || def.Mode != domain.ModeCampaign || def.ChapterCountMin != 2 || def.ChapterCountMax != 5 ||
		def.ChapterMinAreas != 7 || def.ChapterMaxAreas != 15 || def.ChapterMinWords != 3000 || def.ChapterMaxWords != 16000 {
		t.Fatalf("DefaultArchitectConfig = %+v", def)
	}
	one := DefaultOneShotArchitectConfig()
	if one.Format != domain.FormatOneShot || one.Mode != domain.ModeOneShot || one.ChapterCountMin != 1 || one.ChapterCountMax != 1 ||
		one.ChapterMinAreas != 5 || one.ChapterMaxWords != 3500 {
		t.Fatalf("DefaultOneShotArchitectConfig = %+v", one)
	}
	for format, want := range map[string]struct {
		minC, maxC, minA, maxA int
		mode                   string
	}{
		domain.FormatOneShot:            {1, 1, 5, 8, domain.ModeOneShot},
		domain.FormatOneShotContinuable: {1, 1, 5, 8, domain.ModeOneShot},
		domain.FormatShort:              {2, 5, 7, 15, domain.ModeCampaign},
		domain.FormatShortCliffhanger:   {2, 5, 7, 15, domain.ModeCampaign},
		domain.FormatLong:               {6, 12, 7, 15, domain.ModeCampaign},
	} {
		cfg := DefaultArchitectConfigForFormat(format)
		if cfg.Format != format || cfg.Mode != want.mode || cfg.ChapterCountMin != want.minC || cfg.ChapterCountMax != want.maxC ||
			cfg.ChapterMinAreas != want.minA || cfg.ChapterMaxAreas != want.maxA {
			t.Fatalf("DefaultArchitectConfigForFormat(%q) = %+v", format, cfg)
		}
	}
	if cfg := DefaultArchitectConfigForFormat(""); cfg.Format != domain.FormatShort {
		t.Fatalf("empty format default = %+v", cfg)
	}
	if cfg := DefaultArchitectConfigForFormat("unknown"); cfg.Format != domain.FormatShort {
		t.Fatalf("invalid format fallback = %+v", cfg)
	}
	if cfg := DefaultArchitectConfigForMode(domain.ModeOneShot); cfg.Format != domain.FormatOneShot || cfg.ChapterMaxAreas != 8 {
		t.Fatalf("DefaultArchitectConfigForMode(oneshot) = %+v", cfg)
	}
	if cfg := DefaultArchitectConfigForMode(domain.ModeCampaign); cfg.Format != domain.FormatShort || cfg.ChapterCountMax != 5 {
		t.Fatalf("DefaultArchitectConfigForMode(campaign) = %+v", cfg)
	}

	t.Run("format only partial json normalizes", func(t *testing.T) {
		dir := t.TempDir()
		campaign := "format-partial"
		writeFile(t, filepath.Join(dir, campaign, "state", "architect_config.json"), `{"format":"long","session_language":"es"}`)
		cfg, err := LoadArchitectConfig(dir, campaign)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Mode != domain.ModeCampaign || cfg.Format != domain.FormatLong || cfg.ChapterCountMin != 6 || cfg.ChapterCountMax != 12 ||
			cfg.ChapterMinAreas != 7 || cfg.SessionLanguage != "es" {
			t.Fatalf("format-only config wrong: %+v", cfg)
		}
		writeFile(t, filepath.Join(dir, campaign, "state", "architect_config.json"), `{"format":"oneshot_continuable"}`)
		cfg, err = LoadArchitectConfig(dir, campaign)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Mode != domain.ModeOneShot || cfg.Format != domain.FormatOneShotContinuable ||
			cfg.ChapterCountMin != 1 || cfg.ChapterCountMax != 1 || cfg.ChapterMinAreas != 5 {
			t.Fatalf("oneshot-continuable partial config wrong: %+v", cfg)
		}
	})

	t.Run("NormalizeMode and NormalizeFormat honor format first", func(t *testing.T) {
		cfg := ArchitectConfig{Format: "short", Mode: "oneshot"}
		if got := cfg.NormalizeMode(); got != domain.ModeCampaign {
			t.Fatalf("NormalizeMode = %q, want campaign", got)
		}
		if got := cfg.NormalizeFormat(); got != domain.FormatShort {
			t.Fatalf("NormalizeFormat = %q, want short", got)
		}
		if cfg.IsOneShot() {
			t.Fatal("format short config must not be oneshot")
		}
		one := ArchitectConfig{Mode: "oneshot"}
		if got := one.NormalizeFormat(); got != domain.FormatOneShot {
			t.Fatalf("NormalizeFormat from mode = %q", got)
		}
		if !one.IsOneShot() {
			t.Fatal("mode oneshot config must be oneshot")
		}
	})

	t.Run("set format switches defaults and preserves metadata", func(t *testing.T) {
		dir := t.TempDir()
		campaign := "switch-format"
		cfg, err := SetArchitectConfig(dir, campaign, ArchitectConfig{
			SessionLanguage: "es",
			PhaseModels:     map[string]string{"chapter": "fast-model"},
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatShort {
			t.Fatalf("default set format = %+v", cfg)
		}

		cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Format: "short_cliffhanger"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatShortCliffhanger || cfg.Mode != domain.ModeCampaign ||
			cfg.ChapterCountMin != 2 || cfg.ChapterCountMax != 5 ||
			cfg.ChapterMinAreas != 7 || cfg.ChapterMaxAreas != 15 ||
			cfg.SessionLanguage != "es" || cfg.ModelForPhase("chapter") != "fast-model" {
			t.Fatalf("format switch wrong: %+v", cfg)
		}

		cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Format: "oneshot-continuable"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatOneShotContinuable || cfg.Mode != domain.ModeOneShot ||
			cfg.ChapterCountMin != 1 || cfg.ChapterCountMax != 1 ||
			cfg.ChapterMinAreas != 5 || cfg.ChapterMaxAreas != 8 || cfg.ChapterMaxWords != 3500 ||
			cfg.SessionLanguage != "es" || cfg.ModelForPhase("chapter") != "fast-model" {
			t.Fatalf("oneshot format switch wrong: %+v", cfg)
		}

		cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{
			Format: "long", ChapterCountMin: 7, ChapterCountMax: 11, ChapterMinAreas: 8,
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatLong || cfg.Mode != domain.ModeCampaign ||
			cfg.ChapterCountMin != 7 || cfg.ChapterCountMax != 11 ||
			cfg.ChapterMinAreas != 8 || cfg.ChapterMaxAreas != 15 ||
			cfg.ChapterMaxWords != 16000 || cfg.SessionLanguage != "es" {
			t.Fatalf("long switch with overrides wrong: %+v", cfg)
		}

		if _, err := SetArchitectConfig(dir, campaign, ArchitectConfig{Mode: "oneshot", Format: "long"}, false); err == nil {
			t.Fatal("expected conflicting mode/format error")
		}
		if _, err := SetArchitectConfig(dir, campaign, ArchitectConfig{Format: "epic"}, false); err == nil {
			t.Fatal("expected invalid format error")
		}
		// Compatible explicit mode+format accepted.
		cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Mode: "oneshot", Format: "oneshot"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatOneShot || cfg.Mode != domain.ModeOneShot || cfg.ChapterMaxAreas != 8 {
			t.Fatalf("compatible mode+format switch wrong: %+v", cfg)
		}
		// Switching only mode resets format to default for mode.
		cfg, err = SetArchitectConfig(dir, campaign, ArchitectConfig{Mode: "campaign"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatShort || cfg.Mode != domain.ModeCampaign || cfg.ChapterMinAreas != 7 {
			t.Fatalf("mode-only switch wrong: %+v", cfg)
		}
	})
}

func TestChapterGuardsForFormats(t *testing.T) {
	t.Run("oneshot formats enforce chapter 1 exact message", func(t *testing.T) {
		for _, format := range []string{domain.FormatOneShot, domain.FormatOneShotContinuable} {
			svc, baseDir := newFormatTestService(t)
			campaign := "guard-" + format
			if _, err := svc.CreateCampaignWithFormat(campaign, "Guard", "setting", "", domain.ModeOneShot, format); err != nil {
				t.Fatal(err)
			}
			for _, bad := range []int{0, 2} {
				if _, err := svc.SaveChapterPart(campaign, bad, "opener", "x"); err == nil || err.Error() != fmt.Sprintf("one-shot campaigns only support chapter 1 (got chapter %d)", bad) {
					t.Fatalf("%s SaveChapterPart(%d) err = %v", format, bad, err)
				}
				if _, err := svc.FinalizeChapterWithOptions(campaign, bad, "Bad", FinalizeChapterOptions{}); err == nil || !strings.Contains(err.Error(), "only support chapter 1") {
					t.Fatalf("%s FinalizeChapter(%d) err = %v", format, bad, err)
				}
				if _, err := svc.LintChapter(campaign, bad); err == nil || err.Error() != fmt.Sprintf("one-shot campaigns only support chapter 1 (got chapter %d)", bad) {
					t.Fatalf("%s LintChapter(%d) err = %v", format, bad, err)
				}
				if err := svc.SaveChapter(campaign, bad, "Bad", "# Bad\n\n### Area 1: X\n"); err == nil || err.Error() != fmt.Sprintf("one-shot campaigns only support chapter 1 (got chapter %d)", bad) {
					t.Fatalf("%s SaveChapter(%d) err = %v", format, bad, err)
				}
			}
			writeFile(t, filepath.Join(baseDir, campaign, ".tmp", "part.md"), "part")
			if _, err := svc.SaveChapterPartFromFile(campaign, 2, "opener", ".tmp/part.md"); err == nil || !strings.Contains(err.Error(), "only support chapter 1") {
				t.Fatalf("%s SaveChapterPartFromFile err = %v", format, err)
			}
			outline := formatOutline(campaign, 2, 5, 240, 1200)
			res, err := svc.SaveChapterOutline(outline)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, issue := range res.Validation.Issues {
				if issue.Code == "oneshot_chapter_number" {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s expected oneshot_chapter_number, got %+v", format, res.Validation.Issues)
			}
		}
	})

	t.Run("campaign formats enforce 0 and 1..max", func(t *testing.T) {
		for _, tc := range []struct {
			format string
			max    int
		}{
			{domain.FormatShort, 5},
			{domain.FormatShortCliffhanger, 5},
			{domain.FormatLong, 12},
		} {
			svc, baseDir := newFormatTestService(t)
			campaign := "guard-" + tc.format
			if _, err := svc.CreateCampaignWithFormat(campaign, "Guard", "setting", "", "", tc.format); err != nil {
				t.Fatal(err)
			}
			// Chapter 0 (prologue) and max chapter are allowed for guard purposes.
			if _, err := svc.SaveChapterPart(campaign, 0, "opener", "prologue"); err != nil {
				t.Fatalf("%s prologue rejected: %v", tc.format, err)
			}
			if _, err := svc.SaveChapterPart(campaign, tc.max, "opener", "max chapter"); err != nil {
				t.Fatalf("%s max chapter %d rejected: %v", tc.format, tc.max, err)
			}
			for _, bad := range []int{-1, tc.max + 1} {
				errPart := func() error { _, err := svc.SaveChapterPart(campaign, bad, "opener", "x"); return err }()
				if errPart == nil || !strings.Contains(errPart.Error(), tc.format) || !strings.Contains(errPart.Error(), "0") || !strings.Contains(errPart.Error(), fmt.Sprintf("%d", tc.max)) {
					t.Fatalf("%s SaveChapterPart(%d) err = %v", tc.format, bad, errPart)
				}
				errFin := func() error {
					_, err := svc.FinalizeChapterWithOptions(campaign, bad, "Bad", FinalizeChapterOptions{})
					return err
				}()
				if errFin == nil || !strings.Contains(errFin.Error(), tc.format) {
					t.Fatalf("%s FinalizeChapter(%d) err = %v", tc.format, bad, errFin)
				}
				errLint := func() error { _, err := svc.LintChapter(campaign, bad); return err }()
				if errLint == nil || !strings.Contains(errLint.Error(), tc.format) {
					t.Fatalf("%s LintChapter(%d) err = %v", tc.format, bad, errLint)
				}
				errSave := svc.SaveChapter(campaign, bad, "Bad", "# Bad\n\n### Area 1: X\n\nText.\n")
				if errSave == nil || !strings.Contains(errSave.Error(), tc.format) {
					t.Fatalf("%s SaveChapter(%d) err = %v", tc.format, bad, errSave)
				}
			}
			writeFile(t, filepath.Join(baseDir, campaign, ".tmp", "part.md"), "part")
			if _, err := svc.SaveChapterPartFromFile(campaign, tc.max+1, "opener", ".tmp/part.md"); err == nil || !strings.Contains(err.Error(), tc.format) {
				t.Fatalf("%s SaveChapterPartFromFile err = %v", tc.format, err)
			}
			outline := formatOutline(campaign, tc.max+1, 7, 400, 2800)
			res, err := svc.SaveChapterOutline(outline)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, issue := range res.Validation.Issues {
				if issue.Code == "chapter_number_out_of_range" {
					if issue.Severity != "error" || issue.SuggestedFix == "" {
						t.Fatalf("%s issue should be error with suggested fix: %+v", tc.format, issue)
					}
					found = true
				}
			}
			if !found {
				t.Fatalf("%s expected chapter_number_out_of_range, got %+v", tc.format, res.Validation.Issues)
			}
			// Prologue outline is allowed for campaign formats.
			prologue := formatOutline(campaign, 0, 7, 400, 2800)
			proRes, err := svc.SaveChapterOutline(prologue)
			if err != nil {
				t.Fatal(err)
			}
			for _, issue := range proRes.Validation.Issues {
				if issue.Code == "chapter_number_out_of_range" || issue.Code == "oneshot_chapter_number" {
					t.Fatalf("%s prologue outline rejected: %+v", tc.format, issue)
				}
			}
		}
	})
}

func TestOneShotContinuableRequiresClosingAndHook(t *testing.T) {
	svc, _ := newFormatTestService(t)
	campaign := "continuable-lint"
	if _, err := svc.CreateCampaignWithFormat(campaign, "Continuable", "foggy harbor", "", domain.ModeOneShot, domain.FormatOneShotContinuable); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChapterOutline(formatOutline(campaign, 1, 5, 240, 1200)); err != nil {
		t.Fatal(err)
	}
	opener, areas, closing := oneShotChapterParts()
	for part, content := range map[string]string{"opener": opener, "areas-1": areas, "closing": closing} {
		if _, err := svc.SaveChapterPart(campaign, 1, part, content); err != nil {
			t.Fatalf("SaveChapterPart(%s): %v", part, err)
		}
	}
	_, err := svc.FinalizeChapterWithOptions(campaign, 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err == nil {
		t.Fatal("expected finalize to fail without continuation hook")
	}
	var valErr *ChapterValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ChapterValidationError, got %T: %v", err, err)
	}
	foundMissing := false
	for _, issue := range valErr.Issues {
		if issue.Code == "continuation_hook_missing" && issue.Rule == "continuation_hook" && issue.Severity == "error" && issue.SuggestedFix != "" {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("expected continuation_hook_missing error, got %+v", valErr.Issues)
	}

	// Short hook fails lint with continuation_hook_too_short.
	shortClosing := closing + "\n\n### Continuation Hook\n\nToo short.\n"
	if _, err := svc.SaveChapterPart(campaign, 1, "closing", shortClosing); err != nil {
		t.Fatal(err)
	}
	lint, err := svc.LintChapter(campaign, 1)
	if err != nil {
		t.Fatal(err)
	}
	if lint.Valid {
		t.Fatalf("expected invalid lint for short hook")
	}
	foundShort := false
	for _, issue := range lint.Issues {
		if issue.Code == "continuation_hook_too_short" && issue.Rule == "continuation_hook" {
			foundShort = true
		}
	}
	if !foundShort {
		t.Fatalf("expected continuation_hook_too_short, got %+v", lint.Issues)
	}

	hook := "### Continuation Hook\n\n" + strings.Repeat("The sealed door hums with a promise of deeper tunnels and older bargains waiting beyond the harbor. ", 6) + "\n"
	if _, err := svc.SaveChapterPart(campaign, 1, "closing", closing+"\n\n"+hook); err != nil {
		t.Fatal(err)
	}
	finalRes, err := svc.FinalizeChapterWithOptions(campaign, 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true})
	if err != nil {
		t.Fatalf("finalize with hook: %v", err)
	}
	if !finalRes.Valid || finalRes.WordCount < 1200 || finalRes.WordCount > 3500 {
		t.Fatalf("unexpected finalize result: %+v", finalRes)
	}
	check, err := svc.CheckOneShot(campaign)
	if err != nil {
		t.Fatal(err)
	}
	if !check.Ready || check.Format != domain.FormatOneShotContinuable {
		t.Fatalf("expected ready continuable one-shot, got %+v", check)
	}
	fmtCheck, err := svc.CheckCampaignFormat(campaign)
	if err != nil {
		t.Fatal(err)
	}
	if !fmtCheck.Ready || !fmtCheck.ContinuationRequired || fmtCheck.ChapterCount != 1 || fmtCheck.Format != domain.FormatOneShotContinuable {
		t.Fatalf("unexpected format check: %+v", fmtCheck)
	}
}

func TestCheckCampaignFormatCampaignFormats(t *testing.T) {
	t.Run("short counts low high and excludes prologue", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "short-gate"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Short Gate", "setting", "", "", domain.FormatShort); err != nil {
			t.Fatal(err)
		}
		res, err := svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if res.Ready || res.Format != domain.FormatShort || res.Mode != domain.ModeCampaign ||
			res.ChapterCountMin != 2 || res.ChapterCountMax != 5 {
			t.Fatalf("unexpected empty format check: %+v", res)
		}
		foundLow := false
		for _, issue := range res.Issues {
			if issue.Code == "format_chapter_count_low" && strings.Contains(issue.Message, "0") &&
				strings.Contains(issue.Message, "2") && strings.Contains(issue.Message, "5") &&
				strings.Contains(strings.ToLower(issue.Message), "finalize") {
				foundLow = true
			}
		}
		if !foundLow {
			t.Fatalf("expected format_chapter_count_low detail, got %+v", res.Issues)
		}

		chaptersDir := filepath.Join(baseDir, campaign, "chapters")
		writeFile(t, filepath.Join(chaptersDir, "chapter_00.md"), "# Prologue\n")
		writeFile(t, filepath.Join(chaptersDir, "chapter_01.md"), "# Chapter 1\n")
		res, err = svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if res.ChapterCount != 1 || len(res.Chapters) != 1 || res.Chapters[0] != "chapters/chapter_01.md" || res.Ready {
			t.Fatalf("prologue must be excluded from chapter count: %+v", res)
		}

		writeFile(t, filepath.Join(chaptersDir, "chapter_02.md"), "# Chapter 2\n")
		res, err = svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Ready || res.ChapterCount != 2 || len(res.Chapters) != 2 || res.Chapters[1] != "chapters/chapter_02.md" {
			t.Fatalf("expected ready short gate at 2 chapters: %+v", res)
		}
		for i := 3; i <= 6; i++ {
			writeFile(t, filepath.Join(chaptersDir, fmt.Sprintf("chapter_%02d.md", i)), fmt.Sprintf("# Chapter %d\n", i))
		}
		res, err = svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if res.Ready || res.ChapterCount != 6 {
			t.Fatalf("expected not ready at 6 chapters: %+v", res)
		}
		foundHigh := false
		for _, issue := range res.Issues {
			if issue.Code == "format_chapter_count_high" {
				foundHigh = true
			}
		}
		if !foundHigh {
			t.Fatalf("expected format_chapter_count_high, got %+v", res.Issues)
		}
	})

	t.Run("long ranges", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "long-gate"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Long Gate", "setting", "", "", domain.FormatLong); err != nil {
			t.Fatal(err)
		}
		chaptersDir := filepath.Join(baseDir, campaign, "chapters")
		for i := 1; i <= 5; i++ {
			writeFile(t, filepath.Join(chaptersDir, fmt.Sprintf("chapter_%02d.md", i)), "# Chapter\n")
		}
		res, err := svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if res.Ready || res.ChapterCountMin != 6 || res.ChapterCountMax != 12 {
			t.Fatalf("expected long low at 5: %+v", res)
		}
		writeFile(t, filepath.Join(chaptersDir, "chapter_06.md"), "# Chapter\n")
		res, err = svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Ready || res.ChapterCount != 6 {
			t.Fatalf("expected ready long at 6: %+v", res)
		}
	})

	t.Run("short-cliffhanger enforces hook on highest chapter", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "cliff-gate"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Cliff Gate", "setting", "", "", domain.FormatShortCliffhanger); err != nil {
			t.Fatal(err)
		}
		chaptersDir := filepath.Join(baseDir, campaign, "chapters")
		writeFile(t, filepath.Join(chaptersDir, "chapter_01.md"), "# Chapter 1\n\nNo hook here.\n")
		writeFile(t, filepath.Join(chaptersDir, "chapter_02.md"), "# Chapter 2\n\nEnding without hook.\n")
		res, err := svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if res.Ready || !res.ContinuationRequired || res.ChapterCount != 2 {
			t.Fatalf("expected not ready cliffhanger without hook: %+v", res)
		}
		found := false
		for _, issue := range res.Issues {
			if issue.Rule == "continuation_hook" && issue.Code == "continuation_hook_missing" && issue.SuggestedFix != "" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected continuation_hook_missing, got %+v", res.Issues)
		}

		hook := "## Cliffhanger\n\n" + strings.Repeat("The gate cracks open to reveal a valley of ash where old banners still burn beneath a starless sky. ", 6) + "\n"
		writeFile(t, filepath.Join(chaptersDir, "chapter_02.md"), "# Chapter 2\n\nEnding.\n\n"+hook)
		res, err = svc.CheckCampaignFormat(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Ready || len(res.Issues) != 0 {
			t.Fatalf("expected ready cliffhanger with hook on highest chapter: %+v", res)
		}
	})
}

func TestContinueCampaignHappyPathsAndPreservation(t *testing.T) {
	t.Run("oneshot-continuable to short preserves budgets canon and chapters", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "continue-short"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Continue Short", "foggy harbor", "", domain.ModeOneShot, domain.FormatOneShotContinuable); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SaveChapterOutline(formatOutline(campaign, 1, 5, 240, 1200)); err != nil {
			t.Fatal(err)
		}
		opener, areas, closing := oneShotChapterParts()
		hook := "### Continuation Hook\n\n" + strings.Repeat("The sealed door hums with a promise of deeper tunnels and older bargains waiting beyond the harbor. ", 6) + "\n"
		for part, content := range map[string]string{"opener": opener, "areas-1": areas, "closing": closing + "\n\n" + hook} {
			if _, err := svc.SaveChapterPart(campaign, 1, part, content); err != nil {
				t.Fatalf("SaveChapterPart(%s): %v", part, err)
			}
		}
		if _, err := svc.FinalizeChapterWithOptions(campaign, 1, "The Salt Lantern", FinalizeChapterOptions{AutoFix: true}); err != nil {
			t.Fatalf("finalize: %v", err)
		}
		// Record non-default metadata that must survive continuation.
		if _, err := SetArchitectConfig(baseDir, campaign, ArchitectConfig{
			SessionLanguage: "es",
			PhaseModels:     map[string]string{"chapter": "fast-model"},
			MinSubtraits:    2,
			OutlineRequired: true,
		}, false); err != nil {
			t.Fatal(err)
		}
		canonPath := filepath.Join(baseDir, campaign, "canon.json")
		canonContent := `{"schema_version":"2.0","campaign_id":"continue-short","entities":[]}`
		writeFile(t, canonPath, canonContent)
		chapterPath := filepath.Join(baseDir, campaign, "chapters", "chapter_01.md")
		chapterBefore, err := os.ReadFile(chapterPath)
		if err != nil {
			t.Fatal(err)
		}

		res, err := svc.ContinueCampaign(campaign, "short")
		if err != nil {
			t.Fatalf("ContinueCampaign: %v", err)
		}
		if res.CampaignID != campaign || res.PreviousFormat != domain.FormatOneShotContinuable ||
			res.Format != domain.FormatShort || res.Mode != domain.ModeCampaign ||
			res.ChapterCount != 1 || res.NextChapter != 2 ||
			res.ChapterCountMin != 2 || res.ChapterCountMax != 5 {
			t.Fatalf("unexpected continue result: %+v", res)
		}
		// Compact generation budgets are preserved, not reset to short campaign defaults.
		if res.Budget.ChapterMinAreas != 5 || res.Budget.ChapterMaxAreas != 8 ||
			res.Budget.AreaMinWords != 100 || res.Budget.AreaMaxWords != 300 ||
			res.Budget.ChapterMinWords != 1200 || res.Budget.ChapterMaxWords != 3500 {
			t.Fatalf("budgets not preserved: %+v", res.Budget)
		}

		stored, err := svc.GetCampaign(campaign)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Format != domain.FormatShort || stored.Mode != domain.ModeCampaign {
			t.Fatalf("manifest not updated: %+v", stored)
		}
		cfg, err := LoadArchitectConfig(baseDir, campaign)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Format != domain.FormatShort || cfg.Mode != domain.ModeCampaign ||
			cfg.ChapterCountMin != 2 || cfg.ChapterCountMax != 5 ||
			cfg.ChapterMinAreas != 5 || cfg.ChapterMaxAreas != 8 ||
			cfg.AreaMinWords != 100 || cfg.AreaMaxWords != 300 ||
			cfg.ChapterMinWords != 1200 || cfg.ChapterMaxWords != 3500 ||
			cfg.SessionLanguage != "es" || cfg.ModelForPhase("chapter") != "fast-model" ||
			cfg.MinSubtraits != 2 || !cfg.OutlineRequired {
			t.Fatalf("config after continuation wrong: %+v", cfg)
		}

		canonAfter, err := os.ReadFile(canonPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(canonAfter) != canonContent {
			t.Fatalf("canon changed during continuation: %s", canonAfter)
		}
		chapterAfter, err := os.ReadFile(chapterPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(chapterAfter) != string(chapterBefore) {
			t.Fatal("chapter content changed during continuation")
		}

		// Guard after continuation: next chapter 2 is allowed, chapter beyond short max rejected.
		if _, err := svc.SaveChapterPart(campaign, 2, "opener", "# Chapter 2\n\nOpener."); err != nil {
			t.Fatalf("chapter 2 should be allowed after continuation: %v", err)
		}
		if _, err := svc.SaveChapterPart(campaign, 6, "opener", "too far"); err == nil || !strings.Contains(err.Error(), "short") {
			t.Fatalf("chapter 6 should be rejected for short after continuation: %v", err)
		}
	})

	t.Run("oneshot-continuable to long", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "continue-long"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Continue Long", "setting", "", domain.ModeOneShot, domain.FormatOneShotContinuable); err != nil {
			t.Fatal(err)
		}
		hook := "## Continuation Hook\n\n" + strings.Repeat("The road beyond the gate winds past broken statues and a distant tower that was not there yesterday. ", 6) + "\n"
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\nEnding.\n\n"+hook)
		res, err := svc.ContinueCampaign(campaign, "long")
		if err != nil {
			t.Fatalf("ContinueCampaign to long: %v", err)
		}
		if res.Format != domain.FormatLong || res.Mode != domain.ModeCampaign ||
			res.ChapterCountMin != 6 || res.ChapterCountMax != 12 || res.NextChapter != 2 ||
			res.Budget.ChapterMinAreas != 5 || res.Budget.ChapterMaxWords != 3500 {
			t.Fatalf("unexpected long continuation result: %+v", res)
		}
		cfg, _ := LoadArchitectConfig(baseDir, campaign)
		if cfg.Format != domain.FormatLong || cfg.ChapterCountMin != 6 || cfg.ChapterCountMax != 12 || cfg.ChapterMinAreas != 5 {
			t.Fatalf("long continuation config wrong: %+v", cfg)
		}
	})

	t.Run("short-cliffhanger to long", func(t *testing.T) {
		svc, baseDir := newFormatTestService(t)
		campaign := "cliff-long"
		if _, err := svc.CreateCampaignWithFormat(campaign, "Cliff Long", "setting", "", domain.ModeCampaign, domain.FormatShortCliffhanger); err != nil {
			t.Fatal(err)
		}
		hook := "### Cliffhanger\n\n" + strings.Repeat("The floor gives way beneath the altar and a colder wind rises from the dark stair below the ruined chapel. ", 6) + "\n"
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n")
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_02.md"), "# Chapter 2\n\n"+hook)
		res, err := svc.ContinueCampaign(campaign, "long")
		if err != nil {
			t.Fatalf("ContinueCampaign cliffhanger to long: %v", err)
		}
		if res.PreviousFormat != domain.FormatShortCliffhanger || res.Format != domain.FormatLong ||
			res.ChapterCount != 2 || res.NextChapter != 3 || res.ChapterCountMin != 6 || res.ChapterCountMax != 12 {
			t.Fatalf("unexpected cliffhanger continuation result: %+v", res)
		}
		if res.Budget.ChapterMinAreas != 7 || res.Budget.ChapterMaxAreas != 15 {
			t.Fatalf("cliffhanger campaign budgets should be preserved: %+v", res.Budget)
		}
	})
}

func TestContinueCampaignRejections(t *testing.T) {
	newCampaign := func(t *testing.T, format string) (*CampaignService, string, string) {
		t.Helper()
		svc, baseDir := newFormatTestService(t)
		campaign := "reject-" + format
		mode := domain.ModeCampaign
		if specs := domain.FormatSpecFor(format); specs.Mode == domain.ModeOneShot {
			mode = domain.ModeOneShot
		}
		if _, err := svc.CreateCampaignWithFormat(campaign, "Reject", "setting", "", mode, format); err != nil {
			t.Fatal(err)
		}
		return svc, baseDir, campaign
	}
	validHook := "## Continuation Hook\n\n" + strings.Repeat("The road beyond the gate winds past broken statues and a distant tower that was not there yesterday. ", 6) + "\n"

	t.Run("non-continuable one-shot", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatOneShot)
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\n"+validHook)
		_, err := svc.ContinueCampaign(campaign, "short")
		if err == nil || !strings.Contains(err.Error(), "self-contained") ||
			!strings.Contains(err.Error(), "oneshot-continuable") || !strings.Contains(err.Error(), "short-cliffhanger") {
			t.Fatalf("unexpected oneshot continuation error: %v", err)
		}
	})

	t.Run("non-continuable short", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatShort)
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\n"+validHook)
		_, err := svc.ContinueCampaign(campaign, "long")
		if err == nil || !strings.Contains(err.Error(), "self-contained") || !strings.Contains(err.Error(), "short-cliffhanger") {
			t.Fatalf("unexpected short continuation error: %v", err)
		}
	})

	t.Run("cliffhanger cannot go to short", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatShortCliffhanger)
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\n"+validHook)
		_, err := svc.ContinueCampaign(campaign, "short")
		if err == nil || !strings.Contains(err.Error(), "long") {
			t.Fatalf("expected allowed target list mentioning long, got: %v", err)
		}
	})

	t.Run("oneshot target rejected and invalid target rejected", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatOneShotContinuable)
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\n"+validHook)
		for _, target := range []string{domain.FormatOneShot, domain.FormatOneShotContinuable} {
			if _, err := svc.ContinueCampaign(campaign, target); err == nil || !strings.Contains(strings.ToLower(err.Error()), "oneshot") {
				t.Fatalf("expected oneshot target rejection for %q, got %v", target, err)
			}
		}
		if _, err := svc.ContinueCampaign(campaign, "epic"); err == nil {
			t.Fatal("expected invalid target error")
		}
		if _, err := svc.ContinueCampaign(campaign, ""); err == nil {
			t.Fatal("expected empty target error")
		}
	})

	t.Run("requires finalized chapter and hook", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatOneShotContinuable)
		if _, err := svc.ContinueCampaign(campaign, "short"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "finalized") {
			t.Fatalf("expected no finalized chapter error, got %v", err)
		}
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\nNo hook at all.\n")
		if _, err := svc.ContinueCampaign(campaign, "short"); err == nil || !strings.Contains(err.Error(), "continuation_hook_missing") {
			t.Fatalf("expected validator error listing missing hook, got %v", err)
		}
	})

	t.Run("short hook fails continuation", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatShortCliffhanger)
		writeFile(t, filepath.Join(baseDir, campaign, "chapters", "chapter_01.md"), "# Chapter 1\n\n## Cliffhanger\n\nToo short.\n")
		if _, err := svc.ContinueCampaign(campaign, "long"); err == nil || !strings.Contains(err.Error(), "continuation_hook_too_short") {
			t.Fatalf("expected too-short hook error, got %v", err)
		}
	})

	t.Run("existing chapters exceed target max", func(t *testing.T) {
		svc, baseDir, campaign := newCampaign(t, domain.FormatShortCliffhanger)
		for i := 1; i <= 12; i++ {
			content := "# Chapter\n"
			if i == 12 {
				content += "\n" + validHook
			}
			writeFile(t, filepath.Join(baseDir, campaign, "chapters", fmt.Sprintf("chapter_%02d.md", i)), content)
		}
		if _, err := svc.ContinueCampaign(campaign, "long"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "12") {
			t.Fatalf("expected target max error mentioning 12, got %v", err)
		}
	})
}
