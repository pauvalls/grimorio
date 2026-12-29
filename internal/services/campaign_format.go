package services

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/validators"
)

// FormatCheckResult is the deterministic format gate report for any campaign
// format. One-shot formats delegate to CheckOneShot.
type FormatCheckResult struct {
	CampaignID           string               `json:"campaign"`
	Mode                 string               `json:"mode"`
	Format               string               `json:"format"`
	Ready                bool                 `json:"ready"`
	ChapterCount         int                  `json:"chapter_count"`
	ChapterCountMin      int                  `json:"chapter_count_min"`
	ChapterCountMax      int                  `json:"chapter_count_max"`
	Chapters             []string             `json:"chapters"`
	ContinuationRequired bool                 `json:"continuation_required"`
	Budget               OneShotBudget        `json:"budget"`
	Issues               []domain.CheckResult `json:"issues,omitempty"`
	Warnings             []domain.CheckResult `json:"warnings,omitempty"`
}

// ContinueCampaignResult is returned by ContinueCampaign after a successful
// format transition.
type ContinueCampaignResult struct {
	CampaignID      string        `json:"campaign"`
	PreviousFormat  string        `json:"previous_format"`
	Format          string        `json:"format"`
	Mode            string        `json:"mode"`
	ChapterCount    int           `json:"chapter_count"`
	NextChapter     int           `json:"next_chapter"`
	ChapterCountMin int           `json:"chapter_count_min"`
	ChapterCountMax int           `json:"chapter_count_max"`
	Budget          OneShotBudget `json:"budget"`
	Notes           string        `json:"notes,omitempty"`
}

var chapterFilePattern = regexp.MustCompile(`^chapter_(\d+)\.md$`)

type finalizedChapterFile struct {
	Number int
	Name   string
	Rel    string
}

func oneShotBudgetFromConfig(cfg ArchitectConfig) OneShotBudget {
	return OneShotBudget{
		ChapterMinAreas: cfg.ChapterMinAreas,
		ChapterMaxAreas: cfg.ChapterMaxAreas,
		AreaMinWords:    cfg.AreaMinWords,
		AreaMaxWords:    cfg.AreaMaxWords,
		ChapterMinWords: cfg.ChapterMinWords,
		ChapterMaxWords: cfg.ChapterMaxWords,
	}
}

// validateChapterNumberForConfig enforces the deterministic chapter-number
// range for a campaign format.
func validateChapterNumberForConfig(cfg ArchitectConfig, chapterNum int) error {
	cfg = cfg.Normalize()
	if cfg.IsOneShot() {
		if chapterNum != 1 {
			return fmt.Errorf("one-shot campaigns only support chapter 1 (got chapter %d)", chapterNum)
		}
		return nil
	}
	format := cfg.NormalizeFormat()
	maxChapters := cfg.ChapterCountMax
	if maxChapters <= 0 {
		maxChapters = domain.FormatSpecFor(format).ChapterCountMax
	}
	if chapterNum < 0 || chapterNum > maxChapters {
		return fmt.Errorf("chapter %d is out of range for campaign format %q; allowed chapters are 0 (prologue) and 1-%d", chapterNum, format, maxChapters)
	}
	return nil
}

func scanFinalizedChapters(baseDir, campaignID string) ([]finalizedChapterFile, error) {
	chaptersDir := filepath.Join(baseDir, campaignID, "chapters")
	entries, err := os.ReadDir(chaptersDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []finalizedChapterFile{}, nil
		}
		return nil, fmt.Errorf("reading chapters directory: %w", err)
	}
	files := make([]finalizedChapterFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		m := chapterFilePattern.FindStringSubmatch(entry.Name())
		if m == nil {
			continue
		}
		num, perr := strconv.Atoi(m[1])
		if perr != nil || num < 1 {
			// Chapter 0 is the prologue and is excluded from main chapter counts.
			continue
		}
		files = append(files, finalizedChapterFile{
			Number: num,
			Name:   entry.Name(),
			Rel:    "chapters/" + entry.Name(),
		})
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].Number == files[j].Number {
			return files[i].Name < files[j].Name
		}
		return files[i].Number < files[j].Number
	})
	return files, nil
}

// CheckCampaignFormat is the deterministic format gate for every campaign
// format. One-shot formats delegate to CheckOneShot; campaign formats verify
// finalized chapter counts in range and enforce the continuation hook on the
// highest-numbered chapter for short-cliffhanger.
func (s *CampaignService) CheckCampaignFormat(campaignID string) (*FormatCheckResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	cfg, err := LoadArchitectConfig(s.baseDir, campaignID)
	if err != nil {
		return nil, err
	}
	cfg = cfg.Normalize()
	format := cfg.NormalizeFormat()
	mode := cfg.NormalizeMode()

	res := &FormatCheckResult{
		CampaignID:      campaignID,
		Mode:            mode,
		Format:          format,
		ChapterCountMin: cfg.ChapterCountMin,
		ChapterCountMax: cfg.ChapterCountMax,
		Chapters:        []string{},
		Budget:          oneShotBudgetFromConfig(cfg),
	}

	if format == domain.FormatOneShot || format == domain.FormatOneShotContinuable {
		one, err := s.CheckOneShot(campaignID)
		if err != nil {
			return nil, err
		}
		res.Mode = one.Mode
		res.Format = format
		res.Budget = one.Budget
		res.Issues = append(res.Issues, one.Issues...)
		res.Warnings = append(res.Warnings, one.Warnings...)
		if one.Chapter != "" {
			res.ChapterCount = 1
			res.Chapters = []string{one.Chapter}
		}
		res.ContinuationRequired = format == domain.FormatOneShotContinuable
		res.Ready = len(res.Issues) == 0
		return res, nil
	}

	files, err := scanFinalizedChapters(s.baseDir, campaignID)
	if err != nil {
		return nil, err
	}
	res.ChapterCount = len(files)
	for _, f := range files {
		res.Chapters = append(res.Chapters, f.Rel)
	}

	addIssue := func(code, message, fix string) {
		res.Issues = append(res.Issues, domain.CheckResult{
			Rule: "campaign_format", Passed: false, Severity: "error",
			Code: code, Message: message, SuggestedFix: fix,
		})
	}
	if res.ChapterCount < res.ChapterCountMin {
		addIssue("format_chapter_count_low",
			fmt.Sprintf("campaign format %q requires %d-%d finalized chapters; found %d (finalize chapters with finalize_chapter)",
				format, res.ChapterCountMin, res.ChapterCountMax, res.ChapterCount),
			fmt.Sprintf("Finalize at least %d chapters (format range %d-%d)", res.ChapterCountMin, res.ChapterCountMin, res.ChapterCountMax))
	}
	if res.ChapterCount > res.ChapterCountMax {
		addIssue("format_chapter_count_high",
			fmt.Sprintf("campaign format %q allows at most %d finalized chapters; found %d",
				format, res.ChapterCountMax, res.ChapterCount),
			fmt.Sprintf("Keep at most %d finalized chapters for format %q", res.ChapterCountMax, format))
	}
	res.ContinuationRequired = format == domain.FormatShortCliffhanger
	if format == domain.FormatShortCliffhanger && len(files) > 0 {
		last := files[len(files)-1]
		content, readErr := os.ReadFile(filepath.Join(s.baseDir, campaignID, filepath.FromSlash(last.Rel)))
		if readErr != nil {
			return nil, fmt.Errorf("reading highest-numbered chapter %s: %w", last.Rel, readErr)
		}
		hook := validators.ValidateContinuationHook(string(content))
		for _, verr := range hook.Errors {
			res.Issues = append(res.Issues, domain.CheckResult{
				Rule: "continuation_hook", Passed: false, Severity: "error",
				Code: verr.Field, Message: verr.Message,
				SuggestedFix: suggestionForField(verr.Field),
			})
		}
	}
	res.Ready = len(res.Issues) == 0
	return res, nil
}

// ContinueCampaign transitions a continuable campaign into a longer campaign
// format while preserving canon, chapters and generation budgets. The campaign
// manifest and architect config are updated for the target format.
func (s *CampaignService) ContinueCampaign(campaignID, targetFormat string) (*ContinueCampaignResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	if strings.TrimSpace(targetFormat) == "" {
		return nil, fmt.Errorf("target format is required")
	}
	target, err := domain.NormalizeFormat(targetFormat)
	if err != nil {
		return nil, err
	}
	targetSpec := domain.FormatSpecFor(target)
	if targetSpec.Mode != domain.ModeCampaign {
		return nil, fmt.Errorf("cannot continue a campaign into one-shot format %q; choose short, short-cliffhanger or long", target)
	}

	cfg, err := LoadArchitectConfig(s.baseDir, campaignID)
	if err != nil {
		return nil, err
	}
	cfg = cfg.Normalize()
	source := cfg.NormalizeFormat()
	targets := domain.ContinuationTargets(source)
	if len(targets) == 0 {
		return nil, fmt.Errorf("format %q is self-contained and cannot be continued; create the campaign with format \"oneshot-continuable\" or \"short-cliffhanger\" to enable continuation", source)
	}
	allowed := false
	for _, t := range targets {
		if t == target {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("format %q cannot continue to %q; allowed continuation targets from %q: %s",
			source, target, source, strings.Join(targets, ", "))
	}

	files, err := scanFinalizedChapters(s.baseDir, campaignID)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("campaign %q has no finalized main chapters to continue; finalize at least one chapter before continuing", campaignID)
	}
	last := files[len(files)-1]
	content, err := os.ReadFile(filepath.Join(s.baseDir, campaignID, filepath.FromSlash(last.Rel)))
	if err != nil {
		return nil, fmt.Errorf("reading last finalized chapter %s: %w", last.Rel, err)
	}
	hook := validators.ValidateContinuationHook(string(content))
	if !hook.Valid {
		msgs := make([]string, 0, len(hook.Errors))
		for _, verr := range hook.Errors {
			msgs = append(msgs, fmt.Sprintf("%s: %s", verr.Field, verr.Message))
		}
		return nil, fmt.Errorf("last finalized chapter %s does not satisfy the continuation hook: %s", last.Rel, strings.Join(msgs, "; "))
	}

	existingCount := len(files)
	if existingCount >= targetSpec.ChapterCountMax {
		return nil, fmt.Errorf("cannot continue to format %q: %d finalized chapters already reach the target maximum of %d",
			target, existingCount, targetSpec.ChapterCountMax)
	}

	campaign, err := s.campaignRepo.Read(campaignID)
	if err != nil {
		return nil, fmt.Errorf("failed to load campaign manifest: %w", err)
	}
	campaign.Mode = domain.ModeForFormat(target)
	campaign.Format = target
	campaign.UpdatedAt = time.Now().UTC()
	if err := s.campaignRepo.Update(campaign); err != nil {
		return nil, fmt.Errorf("failed to update campaign manifest: %w", err)
	}

	// Preserve existing budgets/metadata exactly; only format/mode and the
	// chapter count range move to the target format defaults.
	cfg.Format = target
	cfg.Mode = domain.ModeForFormat(target)
	cfg.ChapterCountMin = targetSpec.ChapterCountMin
	cfg.ChapterCountMax = targetSpec.ChapterCountMax
	saved, err := SaveArchitectConfig(s.baseDir, campaignID, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to save architect config: %w", err)
	}

	return &ContinueCampaignResult{
		CampaignID:      campaignID,
		PreviousFormat:  source,
		Format:          target,
		Mode:            domain.ModeForFormat(target),
		ChapterCount:    existingCount,
		NextChapter:     last.Number + 1,
		ChapterCountMin: targetSpec.ChapterCountMin,
		ChapterCountMax: targetSpec.ChapterCountMax,
		Budget:          oneShotBudgetFromConfig(saved),
		Notes:           "canon, chapters and generation budgets were preserved; continue generating from next_chapter",
	}, nil
}
