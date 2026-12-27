package services

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
)

// OneShotBudget is the compact budget summary reported by CheckOneShot.
type OneShotBudget struct {
	ChapterMinAreas int `json:"chapter_min_areas"`
	ChapterMaxAreas int `json:"chapter_max_areas"`
	AreaMinWords    int `json:"area_min_words"`
	AreaMaxWords    int `json:"area_max_words"`
	ChapterMinWords int `json:"chapter_min_words"`
	ChapterMaxWords int `json:"chapter_max_words"`
}

// OneShotCheckResult is the deterministic readiness report for a one-shot.
type OneShotCheckResult struct {
	CampaignID string               `json:"campaign"`
	Mode       string               `json:"mode"`
	Ready      bool                 `json:"ready"`
	Chapter    string               `json:"chapter,omitempty"`
	Areas      int                  `json:"areas"`
	WordCount  int                  `json:"word_count"`
	Budget     OneShotBudget        `json:"budget"`
	Issues     []domain.CheckResult `json:"issues,omitempty"`
	Warnings   []domain.CheckResult `json:"warnings,omitempty"`
}

// CheckOneShot validates that a campaign is a complete, finalized one-shot:
// one-shot mode, exactly one chapter file (chapters/chapter_01.md), and the
// one-shot chapter lint (budgets, outline, areas, links). Consistency-engine
// checks are layered on by the MCP handler.
func (s *CampaignService) CheckOneShot(campaignID string) (*OneShotCheckResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	cfg, err := LoadArchitectConfig(s.baseDir, campaignID)
	if err != nil {
		return nil, err
	}
	cfg = cfg.Normalize()

	res := &OneShotCheckResult{
		CampaignID: campaignID,
		Mode:       cfg.NormalizeMode(),
		Budget: OneShotBudget{
			ChapterMinAreas: cfg.ChapterMinAreas,
			ChapterMaxAreas: cfg.ChapterMaxAreas,
			AreaMinWords:    cfg.AreaMinWords,
			AreaMaxWords:    cfg.AreaMaxWords,
			ChapterMinWords: cfg.ChapterMinWords,
			ChapterMaxWords: cfg.ChapterMaxWords,
		},
	}

	addIssue := func(sev, code, message, fix string) {
		res.Issues = append(res.Issues, domain.CheckResult{
			Rule: "oneshot_structure", Passed: false, Severity: sev,
			Code: code, Message: message, SuggestedFix: fix,
		})
	}

	if !cfg.IsOneShot() {
		addIssue("error", "oneshot_mode_required",
			fmt.Sprintf("campaign %q is not in oneshot mode (mode: %s)", campaignID, res.Mode),
			"Create the campaign with mode=\"oneshot\" or call architect_config_set(mode=\"oneshot\")")
		res.Ready = false
		return res, nil
	}

	chaptersDir := filepath.Join(s.baseDir, campaignID, "chapters")
	entries, _ := os.ReadDir(chaptersDir)
	chapterFiles := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		chapterFiles = append(chapterFiles, entry.Name())
	}
	sort.Strings(chapterFiles)
	for _, name := range chapterFiles {
		if name == "chapter_01.md" {
			continue
		}
		addIssue("error", "oneshot_extra_chapter",
			fmt.Sprintf("one-shot campaigns must contain only chapters/chapter_01.md; found chapters/%s", name),
			"Remove extra chapters or files, or switch to a full campaign")
	}

	finalPath := filepath.Join(chaptersDir, "chapter_01.md")
	if _, statErr := os.Stat(finalPath); statErr != nil {
		addIssue("error", "oneshot_chapter_missing",
			"chapters/chapter_01.md is not finalized; call finalize_chapter(chapter_number=1, ...)",
			"Generate the compact chapter and finalize chapter 1")
		res.Ready = len(res.Issues) == 0
		return res, nil
	}

	res.Chapter = "chapters/chapter_01.md"
	lint, lintErr := s.LintChapter(campaignID, 1)
	if lintErr != nil {
		addIssue("error", "oneshot_lint_error", lintErr.Error(), "Re-run lint_chapter for chapter 1")
	} else {
		res.Areas = lint.Areas
		res.WordCount = lint.WordCount
		res.Issues = append(res.Issues, lint.Issues...)
		res.Warnings = append(res.Warnings, lint.Warnings...)
	}

	res.Ready = len(res.Issues) == 0
	return res, nil
}
