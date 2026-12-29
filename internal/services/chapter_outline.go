package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
)

// ChapterOutlineArea describes one planned area in a chapter outline.
type ChapterOutlineArea struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Summary     string   `json:"summary,omitempty"`
	Connections []string `json:"connections,omitempty"`
	NPCs        []string `json:"npcs,omitempty"`
	Encounters  []string `json:"encounters,omitempty"`
	WordBudget  int      `json:"word_budget,omitempty"`
}

// ChapterOutline is the cheap plan artifact validated before prose generation.
type ChapterOutline struct {
	CampaignID      string               `json:"campaign_id"`
	ChapterNum      int                  `json:"chapter_number"`
	Title           string               `json:"title"`
	IsPrologue      bool                 `json:"is_prologue,omitempty"`
	LevelRange      string               `json:"level_range,omitempty"`
	Areas           []ChapterOutlineArea `json:"areas"`
	NPCs            []string             `json:"npcs,omitempty"`
	Encounters      []string             `json:"encounters,omitempty"`
	Links           []string             `json:"links,omitempty"`
	TotalWordBudget int                  `json:"total_word_budget,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
}

// ChapterOutlineValidation is the deterministic validation result for an outline.
type ChapterOutlineValidation struct {
	Valid        bool                 `json:"valid"`
	AreaCount    int                  `json:"area_count"`
	PlannedWords int                  `json:"planned_words"`
	Issues       []domain.CheckResult `json:"issues,omitempty"`
}

// ChapterOutlineResult is returned by SaveChapterOutline.
type ChapterOutlineResult struct {
	Status     string                    `json:"status"`
	Outline    *ChapterOutline           `json:"outline"`
	Validation *ChapterOutlineValidation `json:"validation"`
}

// ValidateChapterOutline checks outline structure, connections and budgets.
func ValidateChapterOutline(outline *ChapterOutline, cfg ArchitectConfig) *ChapterOutlineValidation {
	cfg = cfg.Normalize()
	res := &ChapterOutlineValidation{Valid: true, Issues: []domain.CheckResult{}}
	if outline == nil {
		res.Valid = false
		res.Issues = append(res.Issues, domain.CheckResult{
			Rule: "chapter_outline", Passed: false, Severity: "error",
			Code: "outline_missing", Message: "outline is nil",
		})
		return res
	}
	add := func(sev, code, msg, fix, areaID string) {
		res.Issues = append(res.Issues, domain.CheckResult{
			Rule: "chapter_outline", Passed: false, Severity: sev, Code: code,
			AreaID: areaID, Message: msg, SuggestedFix: fix,
		})
		if sev == "error" || sev == "critical" {
			res.Valid = false
		}
	}
	if strings.TrimSpace(outline.Title) == "" {
		add("error", "outline_title", "outline title is required", "Set a chapter title", "")
	}
	if cfg.IsOneShot() {
		if outline.ChapterNum != 1 {
			add("error", "oneshot_chapter_number",
				fmt.Sprintf("one-shot campaigns only support chapter 1; got chapter %d", outline.ChapterNum),
				"Use chapter_number=1 for one-shots", "")
		}
	} else {
		format := cfg.NormalizeFormat()
		maxChapters := cfg.ChapterCountMax
		if maxChapters <= 0 {
			maxChapters = domain.FormatSpecFor(format).ChapterCountMax
		}
		if outline.ChapterNum < 0 || outline.ChapterNum > maxChapters {
			add("error", "chapter_number_out_of_range",
				fmt.Sprintf("chapter %d is out of range for campaign format %q; allowed chapters are 0 (prologue) and 1-%d", outline.ChapterNum, format, maxChapters),
				suggestionForField("chapter_number_out_of_range"), "")
		}
	}
	res.AreaCount = len(outline.Areas)
	if res.AreaCount < cfg.ChapterMinAreas || res.AreaCount > cfg.ChapterMaxAreas {
		add("error", "outline_area_count",
			fmt.Sprintf("outline has %d areas; configured range is %d-%d", res.AreaCount, cfg.ChapterMinAreas, cfg.ChapterMaxAreas),
			suggestionForField("area_count"), "")
	}
	areaMap := map[string]ChapterOutlineArea{}
	for _, area := range outline.Areas {
		id := strings.TrimSpace(area.ID)
		if id == "" {
			add("error", "outline_area_id", "area id is required", "Give every area a stable ID (1, 2, A1...)", "")
			continue
		}
		if _, dup := areaMap[id]; dup {
			add("error", "outline_duplicate_area", fmt.Sprintf("duplicate area id %q", id), "Use unique area IDs", id)
			continue
		}
		areaMap[id] = area
		if strings.TrimSpace(area.Name) == "" {
			add("error", "outline_area_name", fmt.Sprintf("area %s has no name", id), "Name every area", id)
		}
		if strings.TrimSpace(area.Summary) == "" {
			add("warning", "outline_area_summary", fmt.Sprintf("area %s has no summary", id), "Add a one-line summary with the scene goal and clue", id)
		}
		if area.WordBudget > 0 {
			res.PlannedWords += area.WordBudget
			if area.WordBudget < cfg.AreaMinWords || area.WordBudget > cfg.AreaMaxWords {
				add("warning", "outline_area_budget",
					fmt.Sprintf("area %s word budget %d is outside configured %d-%d", id, area.WordBudget, cfg.AreaMinWords, cfg.AreaMaxWords),
					suggestionForField("word_count"), id)
			}
		}
	}
	if outline.TotalWordBudget > 0 {
		if outline.TotalWordBudget < cfg.ChapterMinWords || outline.TotalWordBudget > cfg.ChapterMaxWords {
			add("warning", "outline_word_budget",
				fmt.Sprintf("total word budget %d is outside configured %d-%d", outline.TotalWordBudget, cfg.ChapterMinWords, cfg.ChapterMaxWords),
				suggestionForField("chapter_word_count"), "")
		}
		if res.PlannedWords == 0 {
			res.PlannedWords = outline.TotalWordBudget
		}
	}
	for _, area := range outline.Areas {
		id := strings.TrimSpace(area.ID)
		for _, raw := range area.Connections {
			target := strings.TrimSpace(raw)
			if target == "" || target == id {
				continue
			}
			targetArea, ok := areaMap[target]
			if !ok {
				add("error", "outline_connection_target", fmt.Sprintf("area %s connects to missing area %s", id, target), suggestionForField("bidirectional"), id)
				continue
			}
			back := false
			for _, backRaw := range targetArea.Connections {
				if strings.TrimSpace(backRaw) == id {
					back = true
					break
				}
			}
			if !back {
				add("error", "outline_bidirectional", fmt.Sprintf("area %s connects to %s but reverse connection is missing", id, target), suggestionForField("bidirectional"), id)
			}
		}
	}
	return res
}

func (s *CampaignService) outlinePath(campaignID string, chapterNum int) string {
	return filepath.Join(s.baseDir, campaignID, "chapters", ".outlines", fmt.Sprintf("chapter_%02d.json", chapterNum))
}

// SaveChapterOutline validates and persists a chapter outline.
func (s *CampaignService) SaveChapterOutline(outline *ChapterOutline) (*ChapterOutlineResult, error) {
	if outline == nil {
		return nil, fmt.Errorf("outline is required")
	}
	if !s.campaignRepo.Exists(outline.CampaignID) {
		return nil, fmt.Errorf("campaign not found: %s", outline.CampaignID)
	}
	if strings.TrimSpace(outline.Title) == "" {
		return nil, fmt.Errorf("title is required")
	}
	cfg, _ := LoadArchitectConfig(s.baseDir, outline.CampaignID)
	now := time.Now().UTC()
	if outline.CreatedAt.IsZero() {
		outline.CreatedAt = now
	}
	outline.UpdatedAt = now
	outline.IsPrologue = outline.IsPrologue || outline.ChapterNum == 0
	validation := ValidateChapterOutline(outline, cfg)
	path := s.outlinePath(outline.CampaignID, outline.ChapterNum)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(outline, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return &ChapterOutlineResult{Status: "ok", Outline: outline, Validation: validation}, nil
}

// GetChapterOutline loads an existing chapter outline.
func (s *CampaignService) GetChapterOutline(campaignID string, chapterNum int) (*ChapterOutline, error) {
	data, err := os.ReadFile(s.outlinePath(campaignID, chapterNum))
	if err != nil {
		return nil, err
	}
	var outline ChapterOutline
	if err := json.Unmarshal(data, &outline); err != nil {
		return nil, fmt.Errorf("invalid chapter outline: %w", err)
	}
	return &outline, nil
}
