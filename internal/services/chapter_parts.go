package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/validators"
)

// Valid chapter part names in order
var validPartNames = []string{"opener", "general-features", "npcs", "encounters", "areas-1", "areas-2", "closing"}

// partOrder maps part name to its sort order
var partOrder = map[string]int{
	"opener":           1,
	"general-features": 2,
	"npcs":             3,
	"encounters":       4,
	"areas-1":          5,
	"areas-2":          6,
	"closing":          7,
}

// ChapterValidation is the structured validation outcome attached to part saves.
type ChapterValidation struct {
	Valid  bool                 `json:"valid"`
	Issues []domain.CheckResult `json:"issues,omitempty"`
}

// ChapterPartResult is returned by SaveChapterPart and PatchChapterPart
type ChapterPartResult struct {
	Status           string             `json:"status"`
	PartsSaved       int                `json:"parts_saved"`
	DraftPath        string             `json:"draft_path"`
	AccumulatedWords int                `json:"accumulated_words"`
	PartsReceived    []string           `json:"parts_received"`
	Context          *DraftContext      `json:"context,omitempty"`
	Validation       *ChapterValidation `json:"validation,omitempty"`
	Changed          bool               `json:"changed,omitempty"`
	ChangedBytes     int                `json:"changed_bytes,omitempty"`
	PartHash         string             `json:"part_hash,omitempty"`
}

// DraftContext holds structured entity references extracted from accumulated draft content
type DraftContext struct {
	NPCs       []string `json:"npcs"`
	Areas      []string `json:"areas"`
	Encounters []string `json:"encounters"`
}

// FinalizeResult is returned by FinalizeChapter
type FinalizeResult struct {
	Status       string               `json:"status"`
	Valid        bool                 `json:"valid"`
	Chapter      string               `json:"chapter"`
	Areas        int                  `json:"areas"`
	NPCs         int                  `json:"npcs"`
	Encounters   int                  `json:"encounters"`
	WordCount    int                  `json:"word_count"`
	IsPrologue   bool                 `json:"is_prologue,omitempty"`
	Issues       []domain.CheckResult `json:"issues,omitempty"`
	Warnings     []domain.CheckResult `json:"warnings,omitempty"`
	AppliedFixes []domain.AppliedFix  `json:"applied_fixes,omitempty"`
	Metrics      map[string]any       `json:"metrics_summary,omitempty"`
}

// FinalizeChapterOptions configures finalize behavior.
type FinalizeChapterOptions struct {
	IsPrologue bool
	AutoFix    bool
}

// ChapterLintResult is returned by LintChapter (read-only check).
type ChapterLintResult struct {
	CampaignID string                    `json:"campaign_id"`
	ChapterNum int                       `json:"chapter_number"`
	Source     string                    `json:"source"`
	Valid      bool                      `json:"valid"`
	Areas      int                       `json:"areas"`
	WordCount  int                       `json:"word_count"`
	IsPrologue bool                      `json:"is_prologue,omitempty"`
	Issues     []domain.CheckResult      `json:"issues,omitempty"`
	Warnings   []domain.CheckResult      `json:"warnings,omitempty"`
	Outline    *ChapterOutlineValidation `json:"outline,omitempty"`
}

// ChapterValidationError carries structured findings when finalize refuses a draft.
type ChapterValidationError struct {
	Issues []domain.CheckResult
}

func (e *ChapterValidationError) Error() string {
	blocking := filterBlockingIssues(e.Issues)
	msgs := make([]string, 0, len(blocking))
	for _, issue := range blocking {
		prefix := issue.Code
		if issue.AreaID != "" {
			prefix = fmt.Sprintf("%s (area %s)", prefix, issue.AreaID)
		}
		if prefix != "" {
			msgs = append(msgs, fmt.Sprintf("[%s] %s", prefix, issue.Message))
		} else {
			msgs = append(msgs, issue.Message)
		}
	}
	if len(msgs) == 0 {
		msgs = append(msgs, "chapter validation failed")
	}
	return "chapter validation failed: " + strings.Join(msgs, "; ")
}

// DraftPartEdit describes one exact literal replacement in a chapter part.
type DraftPartEdit struct {
	Find    string `json:"find"`
	Replace string `json:"replace"`
	All     bool   `json:"all,omitempty"`
}

// PatchChapterPartOptions configures PatchChapterPart.
type PatchChapterPartOptions struct {
	CampaignID     string
	ChapterNum     int
	PartName       string
	Edits          []DraftPartEdit
	SectionHeading string
	SectionContent string
	AllowMissing   bool
}

type draftManifestPart struct {
	Order      int      `json:"order"`
	File       string   `json:"file"`
	Words      int      `json:"words"`
	Hash       string   `json:"hash"`
	Areas      []string `json:"areas,omitempty"`
	NPCs       []string `json:"npcs,omitempty"`
	Encounters []string `json:"encounters,omitempty"`
}

type draftManifest struct {
	Chapter   int                          `json:"chapter"`
	UpdatedAt time.Time                    `json:"updated_at"`
	Parts     map[string]draftManifestPart `json:"parts"`
}

func hashPartContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:8])
}

func draftManifestPath(draftDir string) string {
	return filepath.Join(draftDir, "draft.json")
}

func loadDraftManifest(draftDir string, chapterNum int) *draftManifest {
	m := &draftManifest{Chapter: chapterNum, Parts: map[string]draftManifestPart{}}
	if data, err := os.ReadFile(draftManifestPath(draftDir)); err == nil {
		if err := json.Unmarshal(data, m); err == nil && m.Parts != nil {
			m.Chapter = chapterNum
			return m
		}
	}
	// Build once from existing part files.
	entries, err := os.ReadDir(draftDir)
	if err != nil {
		return m
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		base := strings.TrimSuffix(entry.Name(), ".md")
		if idx := strings.Index(base, "-"); idx >= 0 {
			base = base[idx+1:]
		}
		order, ok := partOrder[base]
		if !ok {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(draftDir, entry.Name()))
		if rerr != nil {
			continue
		}
		content := string(data)
		ctx := extractDraftContext(content)
		m.Parts[base] = draftManifestPart{
			Order: order, File: entry.Name(), Words: validators.CountWords(content),
			Hash: hashPartContent(content), Areas: ctx.Areas, NPCs: ctx.NPCs, Encounters: ctx.Encounters,
		}
	}
	return m
}

func saveDraftManifest(draftDir string, m *draftManifest) error {
	m.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	path := draftManifestPath(draftDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func contextFromManifest(m *draftManifest) *DraftContext {
	ctx := &DraftContext{NPCs: []string{}, Areas: []string{}, Encounters: []string{}}
	names := make([]string, 0, len(m.Parts))
	for name := range m.Parts {
		names = append(names, name)
	}
	sort.SliceStable(names, func(i, j int) bool { return m.Parts[names[i]].Order < m.Parts[names[j]].Order })
	for _, name := range names {
		part := m.Parts[name]
		ctx.Areas = append(ctx.Areas, part.Areas...)
		ctx.NPCs = append(ctx.NPCs, part.NPCs...)
		ctx.Encounters = append(ctx.Encounters, part.Encounters...)
	}
	return ctx
}

// SaveChapterPart saves a chapter part to the draft directory, updates the
// incremental manifest and returns lightweight per-part validation findings.
func (s *CampaignService) SaveChapterPart(campaignID string, chapterNum int, partName, content string) (*ChapterPartResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	cfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	if cfg.Normalize().IsOneShot() && chapterNum != 1 {
		return nil, fmt.Errorf("one-shot campaigns only support chapter 1 (got chapter %d)", chapterNum)
	}
	order, ok := partOrder[partName]
	if !ok {
		return nil, fmt.Errorf("invalid part name %q, valid names: %s", partName, strings.Join(validPartNames, ", "))
	}
	draftDir := filepath.Join(s.baseDir, campaignID, "chapters", ".draft", fmt.Sprintf("chapter_%02d", chapterNum))
	if err := os.MkdirAll(draftDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create draft directory: %w", err)
	}
	manifest := loadDraftManifest(draftDir, chapterNum)
	filename := fmt.Sprintf("%02d-%s.md", order, partName)
	partPath := filepath.Join(draftDir, filename)
	tmp := partPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(content), 0644); err != nil {
		return nil, fmt.Errorf("failed to write part file: %w", err)
	}
	if err := os.Rename(tmp, partPath); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("failed to write part file: %w", err)
	}

	ctx := extractDraftContext(content)
	manifest.Parts[partName] = draftManifestPart{
		Order: order, File: filename, Words: validators.CountWords(content),
		Hash: hashPartContent(content), Areas: ctx.Areas, NPCs: ctx.NPCs, Encounters: ctx.Encounters,
	}
	if err := saveDraftManifest(draftDir, manifest); err != nil {
		return nil, fmt.Errorf("failed to save draft manifest: %w", err)
	}

	totalWords := 0
	partsList := make([]string, 0, len(manifest.Parts))
	for name, part := range manifest.Parts {
		totalWords += part.Words
		partsList = append(partsList, name)
	}
	sort.SliceStable(partsList, func(i, j int) bool { return manifest.Parts[partsList[i]].Order < manifest.Parts[partsList[j]].Order })

	issues := ValidateChapterPartContentWithConfig(partName, content, cfg)
	valid := len(filterBlockingIssues(issues)) == 0
	return &ChapterPartResult{
		Status: "ok", PartsSaved: len(manifest.Parts), DraftPath: draftDir,
		AccumulatedWords: totalWords, PartsReceived: partsList,
		Context:    contextFromManifest(manifest),
		Validation: &ChapterValidation{Valid: valid, Issues: issues},
		PartHash:   manifest.Parts[partName].Hash,
	}, nil
}

// SaveChapterPartFromFile reads markdown from a path inside the campaign
// directory and saves it as a chapter part. This avoids huge inline tool args.
func (s *CampaignService) SaveChapterPartFromFile(campaignID string, chapterNum int, partName, contentPath string) (*ChapterPartResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	campaignDir := filepath.Join(s.baseDir, campaignID)
	full := contentPath
	if !filepath.IsAbs(full) {
		full = filepath.Join(campaignDir, full)
	}
	absFull, err := filepath.Abs(full)
	if err != nil {
		return nil, fmt.Errorf("resolving content path: %w", err)
	}
	absCampaign, err := filepath.Abs(campaignDir)
	if err != nil {
		return nil, fmt.Errorf("resolving campaign path: %w", err)
	}
	if absFull != absCampaign && !strings.HasPrefix(absFull, absCampaign+string(os.PathSeparator)) {
		return nil, fmt.Errorf("content_path must be inside the campaign directory %s", absCampaign)
	}
	data, err := os.ReadFile(absFull)
	if err != nil {
		return nil, fmt.Errorf("reading content_path: %w", err)
	}
	return s.SaveChapterPart(campaignID, chapterNum, partName, string(data))
}

// ValidateChapterPartFile validates an existing draft part without modifying it.
func (s *CampaignService) ValidateChapterPartFile(campaignID string, chapterNum int, partName string) (*ChapterValidation, error) {
	draftDir := filepath.Join(s.baseDir, campaignID, "chapters", ".draft", fmt.Sprintf("chapter_%02d", chapterNum))
	manifest := loadDraftManifest(draftDir, chapterNum)
	part, ok := manifest.Parts[partName]
	if !ok {
		return nil, fmt.Errorf("part %q not found in chapter %d draft", partName, chapterNum)
	}
	data, err := os.ReadFile(filepath.Join(draftDir, part.File))
	if err != nil {
		return nil, err
	}
	content := string(data)
	cfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	issues := ValidateChapterPartContentWithConfig(partName, content, cfg)
	campaignDir := filepath.Join(s.baseDir, campaignID)
	issues = append(issues, ValidateChapterLinks(campaignDir, "chapters/"+part.File, content)...)
	return &ChapterValidation{Valid: len(filterBlockingIssues(issues)) == 0, Issues: issues}, nil
}

// PatchChapterPart applies exact literal edits or a section replacement to an
// existing draft part without resending the whole part.
func (s *CampaignService) PatchChapterPart(opts PatchChapterPartOptions) (*ChapterPartResult, error) {
	if !s.campaignRepo.Exists(opts.CampaignID) {
		return nil, fmt.Errorf("campaign not found: %s", opts.CampaignID)
	}
	if _, ok := partOrder[opts.PartName]; !ok {
		return nil, fmt.Errorf("invalid part name %q, valid names: %s", opts.PartName, strings.Join(validPartNames, ", "))
	}
	if len(opts.Edits) == 0 && strings.TrimSpace(opts.SectionHeading) == "" {
		return nil, fmt.Errorf("provide edits or section heading/content")
	}
	draftDir := filepath.Join(s.baseDir, opts.CampaignID, "chapters", ".draft", fmt.Sprintf("chapter_%02d", opts.ChapterNum))
	manifest := loadDraftManifest(draftDir, opts.ChapterNum)
	part, ok := manifest.Parts[opts.PartName]
	if !ok {
		return nil, fmt.Errorf("part %q not found in chapter %d draft", opts.PartName, opts.ChapterNum)
	}
	partPath := filepath.Join(draftDir, part.File)
	data, err := os.ReadFile(partPath)
	if err != nil {
		return nil, fmt.Errorf("reading part %s: %w", opts.PartName, err)
	}
	content := string(data)
	original := content
	applied := 0
	for _, edit := range opts.Edits {
		if edit.Find == "" {
			return nil, fmt.Errorf("edit find text is required")
		}
		count := strings.Count(content, edit.Find)
		if count == 0 {
			if opts.AllowMissing {
				continue
			}
			return nil, fmt.Errorf("edit target %q not found in part %s", edit.Find, opts.PartName)
		}
		if edit.All {
			content = strings.ReplaceAll(content, edit.Find, edit.Replace)
			applied += count
		} else {
			content = strings.Replace(content, edit.Find, edit.Replace, 1)
			applied++
		}
	}
	if heading := strings.TrimSpace(opts.SectionHeading); heading != "" {
		updated, n, serr := replaceMarkdownSection(content, heading, opts.SectionContent)
		if serr != nil {
			if opts.AllowMissing {
				content = strings.TrimRight(content, "\n") + "\n\n" + heading + "\n\n" + opts.SectionContent + "\n"
				applied++
			} else {
				return nil, serr
			}
		} else {
			content = updated
			applied += n
		}
	}
	if content == original {
		// Still return validation context for idempotent patches.
		res, err := s.SaveChapterPart(opts.CampaignID, opts.ChapterNum, opts.PartName, content)
		if err != nil {
			return nil, err
		}
		res.Changed = false
		return res, nil
	}
	res, err := s.SaveChapterPart(opts.CampaignID, opts.ChapterNum, opts.PartName, content)
	if err != nil {
		return nil, err
	}
	res.Changed = applied > 0 || content != original
	res.ChangedBytes = len(content) - len(original)
	return res, nil
}

func replaceMarkdownSection(content, heading, newContent string) (string, int, error) {
	lines := strings.Split(content, "\n")
	targetIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == heading {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return content, 0, fmt.Errorf("section heading %q not found", heading)
	}
	level := 0
	for _, r := range strings.TrimSpace(lines[targetIdx]) {
		if r == '#' {
			level++
		} else {
			break
		}
	}
	endIdx := len(lines)
	for i := targetIdx + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "#") {
			lvl := 0
			for _, r := range trimmed {
				if r == '#' {
					lvl++
				} else {
					break
				}
			}
			if lvl <= level {
				endIdx = i
				break
			}
		}
	}
	replacement := []string{lines[targetIdx], ""}
	if newContent != "" {
		replacement = append(replacement, strings.Split(strings.Trim(newContent, "\n"), "\n")...)
	}
	if endIdx < len(lines) {
		replacement = append(replacement, "")
	}
	newLines := append([]string{}, lines[:targetIdx]...)
	newLines = append(newLines, replacement...)
	newLines = append(newLines, lines[endIdx:]...)
	return strings.Join(newLines, "\n"), 1, nil
}

// FinalizeChapter assembles draft parts into a final chapter, validates, and saves.
func (s *CampaignService) FinalizeChapter(campaignID string, chapterNum int, title string) (*FinalizeResult, error) {
	return s.FinalizeChapterWithOptions(campaignID, chapterNum, title, FinalizeChapterOptions{IsPrologue: chapterNum == 0})
}

// FinalizeChapterWithOptions finalizes a chapter with explicit options.
func (s *CampaignService) FinalizeChapterWithOptions(campaignID string, chapterNum int, title string, opts FinalizeChapterOptions) (*FinalizeResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	guardCfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	if guardCfg.Normalize().IsOneShot() && chapterNum != 1 {
		return nil, fmt.Errorf("one-shot campaigns only support chapter 1 (got chapter %d)", chapterNum)
	}

	draftDir := filepath.Join(s.baseDir, campaignID, "chapters", ".draft", fmt.Sprintf("chapter_%02d", chapterNum))

	// Check draft directory exists
	if _, err := os.Stat(draftDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("no draft found for chapter %d — call save_chapter_part first", chapterNum)
	}

	// Read all part files in order
	content, partsList, err := s.assembleDraft(draftDir)
	if err != nil {
		return nil, fmt.Errorf("failed to assemble draft: %w", err)
	}

	if len(partsList) == 0 {
		return nil, fmt.Errorf("draft directory is empty — no parts saved")
	}

	// Prepend chapter title if not already present
	if !strings.HasPrefix(strings.TrimSpace(content), "# ") {
		chapterHeader := fmt.Sprintf("# Chapter %d: %s\n\n", chapterNum, title)
		content = chapterHeader + content
	}

	// Run deterministic validation (structured issues with area/line context).
	campaignDir := filepath.Join(s.baseDir, campaignID)
	relFile := fmt.Sprintf("chapters/chapter_%02d.md", chapterNum)
	cfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	appliedFixes := []domain.AppliedFix{}
	if opts.AutoFix {
		var fixes []domain.AppliedFix
		content, fixes = AutoFixChapterContent(campaignDir, relFile, content)
		appliedFixes = append(appliedFixes, fixes...)
	}
	wordCount := validators.CountWords(content)
	issues := ValidateChapterContentWithConfig(content, chapterNum, opts.IsPrologue, cfg)
	issues = append(issues, ValidateChapterLinks(campaignDir, relFile, content)...)
	if cfg.Normalize().OutlineRequired {
		outline, oerr := s.GetChapterOutline(campaignID, chapterNum)
		if oerr != nil || outline == nil {
			issues = append(issues, domain.CheckResult{
				Rule: "chapter_outline", Passed: false, Severity: "error",
				Code:         "outline_missing",
				Message:      "outline_required is enabled but no chapter outline was saved",
				SuggestedFix: "Call save_chapter_outline before generating prose/finalizing",
			})
		} else {
			ov := ValidateChapterOutline(outline, cfg)
			for _, oi := range ov.Issues {
				if oi.Passed {
					continue
				}
				if oi.Severity == "error" || oi.Severity == "critical" {
					issues = append(issues, oi)
				}
			}
		}
	}
	if blocking := filterBlockingIssues(issues); len(blocking) > 0 {
		return nil, &ChapterValidationError{Issues: issues}
	}

	// Parse entities
	parser := NewEntityParser()
	result, err := parser.ParseChapter(content, campaignID, chapterNum)
	if err != nil {
		return nil, fmt.Errorf("failed to parse chapter: %w", err)
	}

	// Write final chapter file
	dir := filepath.Join(s.baseDir, campaignID, "chapters")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create chapters directory: %w", err)
	}

	filename := fmt.Sprintf("chapter_%02d.md", chapterNum)
	finalPath := filepath.Join(dir, filename)
	tempPath := filepath.Join(dir, "."+filename+".tmp")

	if err := os.WriteFile(tempPath, []byte(content), 0644); err != nil {
		return nil, fmt.Errorf("failed to write chapter: %w", err)
	}

	// Sync inline NPCs to canon
	if len(result.NPCs) > 0 {
		if err := s.syncCanonEntities(campaignID, result.NPCs, nil, nil); err != nil {
			_ = os.Remove(tempPath)
			return nil, fmt.Errorf("failed to sync canon: %w", err)
		}
	}

	// Atomic rename
	if err := os.Rename(tempPath, finalPath); err != nil {
		_ = os.Remove(tempPath)
		return nil, fmt.Errorf("failed to finalize chapter: %w", err)
	}

	// Clean up draft directory
	if err := os.RemoveAll(draftDir); err != nil {
		// Non-fatal: chapter is saved, just log warning
		_ = err
	}

	// Advisory CR audit on the chapter content. The hook is
	// strictly advisory: it never returns an error and never
	// blocks the finalize. It is also nil-tolerant so legacy
	// callers that don't wire the hook keep working.
	s.invokeChapterAudit(context.Background(), content, campaignID)

	warnings := []domain.CheckResult{}
	for _, issue := range issues {
		if !issue.Passed {
			warnings = append(warnings, issue)
		}
	}
	return &FinalizeResult{
		Status:       "ok",
		Valid:        true,
		Chapter:      filename,
		Areas:        len(result.Areas),
		NPCs:         len(result.NPCs),
		Encounters:   len(result.Encounters),
		WordCount:    wordCount,
		IsPrologue:   opts.IsPrologue,
		Warnings:     warnings,
		AppliedFixes: appliedFixes,
	}, nil
}

// LintChapter validates a chapter draft or final file without mutating any state.
func (s *CampaignService) LintChapter(campaignID string, chapterNum int) (*ChapterLintResult, error) {
	if !s.campaignRepo.Exists(campaignID) {
		return nil, fmt.Errorf("campaign not found: %s", campaignID)
	}
	guardCfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	if guardCfg.Normalize().IsOneShot() && chapterNum != 1 {
		return nil, fmt.Errorf("one-shot campaigns only support chapter 1 (got chapter %d)", chapterNum)
	}
	campaignDir := filepath.Join(s.baseDir, campaignID)
	relFile := fmt.Sprintf("chapters/chapter_%02d.md", chapterNum)
	cfg, _ := LoadArchitectConfig(s.baseDir, campaignID)
	source := "draft"
	content := ""
	draftDir := filepath.Join(campaignDir, "chapters", ".draft", fmt.Sprintf("chapter_%02d", chapterNum))
	if _, err := os.Stat(draftDir); err == nil {
		draft, parts, derr := s.assembleDraft(draftDir)
		if derr == nil && len(parts) > 0 {
			content = draft
		}
	}
	if content == "" {
		source = "final"
		data, err := os.ReadFile(filepath.Join(campaignDir, relFile))
		if err != nil {
			return nil, fmt.Errorf("no draft or final chapter found for chapter %d: %w", chapterNum, err)
		}
		content = string(data)
	}
	issues := ValidateChapterContentWithConfig(content, chapterNum, chapterNum == 0, cfg)
	issues = append(issues, ValidateChapterLinks(campaignDir, relFile, content)...)
	warnings := []domain.CheckResult{}
	blocking := []domain.CheckResult{}
	for _, issue := range issues {
		if issue.Passed {
			continue
		}
		if issue.Severity == "critical" || issue.Severity == "error" {
			blocking = append(blocking, issue)
		} else {
			warnings = append(warnings, issue)
		}
	}
	out := &ChapterLintResult{
		CampaignID: campaignID, ChapterNum: chapterNum, Source: source,
		Valid: len(blocking) == 0, Areas: validators.CountAreas(content),
		WordCount: validators.CountWords(content), IsPrologue: chapterNum == 0,
		Issues: blocking, Warnings: warnings,
	}
	if outline, oerr := s.GetChapterOutline(campaignID, chapterNum); oerr == nil && outline != nil {
		out.Outline = ValidateChapterOutline(outline, cfg)
		if out.Outline != nil && !out.Outline.Valid {
			for _, issue := range out.Outline.Issues {
				if issue.Severity == "error" || issue.Severity == "critical" {
					out.Issues = append(out.Issues, issue)
				} else {
					out.Warnings = append(out.Warnings, issue)
				}
			}
			out.Valid = len(out.Issues) == 0
		}
	} else if cfg.Normalize().OutlineRequired {
		out.Issues = append(out.Issues, domain.CheckResult{
			Rule: "chapter_outline", Passed: false, Severity: "error",
			Code: "outline_missing", Message: "outline_required is enabled but no chapter outline was saved",
			SuggestedFix: "Call save_chapter_outline before generating prose",
		})
		out.Valid = len(out.Issues) == 0
	}
	return out, nil
}

// assembleDraft reads all part files in order and concatenates them
func (s *CampaignService) assembleDraft(draftDir string) (string, []string, error) {
	entries, err := os.ReadDir(draftDir)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read draft directory: %w", err)
	}

	// Sort entries by name (which includes order prefix)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	var parts []string
	var sb strings.Builder

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(draftDir, entry.Name()))
		if err != nil {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteString("\n\n")
		}
		sb.Write(data)

		name := strings.TrimSuffix(entry.Name(), ".md")
		if idx := strings.Index(name, "-"); idx >= 0 {
			name = name[idx+1:]
		}
		parts = append(parts, name)
	}

	return sb.String(), parts, nil
}

var (
	draftAreaHeadingRe = regexp.MustCompile(`(?i)^#{3}\s+(?:Área|Area)\s+(\d+|[A-Z]\d*)[:\s]*(.+?)\s*$`)
	draftEncounterRe   = regexp.MustCompile(`(?i)^#{3}\s+(?:Encuentro|Encounter)\s+(\d+)[:\s]*(.+?)\s*$`)
)

// extractDraftContext parses accumulated draft content to extract NPC names, area numbers, and encounter names
func extractDraftContext(content string) *DraftContext {
	ctx := &DraftContext{
		NPCs:       []string{},
		Areas:      []string{},
		Encounters: []string{},
	}

	if content == "" {
		return ctx
	}

	lines := strings.Split(content, "\n")
	inNPCSection := false
	inEncounterSection := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		lower := strings.ToLower(trimmed)

		if strings.HasPrefix(lower, "## ") {
			inNPCSection = false
			inEncounterSection = false

			if strings.Contains(lower, "npc") || strings.Contains(lower, "personaje") {
				inNPCSection = true
			} else if strings.Contains(lower, "encuentro") || strings.Contains(lower, "encounter") {
				inEncounterSection = true
			}
			continue
		}

		if matches := draftAreaHeadingRe.FindStringSubmatch(trimmed); matches != nil {
			ctx.Areas = append(ctx.Areas, matches[1])
			continue
		}

		if inEncounterSection {
			if matches := draftEncounterRe.FindStringSubmatch(trimmed); matches != nil {
				ctx.Encounters = append(ctx.Encounters, strings.TrimSpace(matches[2]))
			}
			continue
		}

		if inNPCSection {
			if strings.HasPrefix(trimmed, "### ") {
				name := strings.TrimPrefix(trimmed, "### ")
				name = strings.TrimSpace(name)
				if name != "" {
					ctx.NPCs = append(ctx.NPCs, name)
				}
			}
		}
	}

	return ctx
}
