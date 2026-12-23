package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// ChapterPartHandlers handles sequential chapter generation MCP tools
type ChapterPartHandlers struct {
	service *services.CampaignService
	metrics *services.MetricsService
}

// NewChapterPartHandlers creates new chapter part handlers
func NewChapterPartHandlers(service *services.CampaignService, metrics ...*services.MetricsService) *ChapterPartHandlers {
	h := &ChapterPartHandlers{service: service}
	if len(metrics) > 0 {
		h.metrics = metrics[0]
	}
	return h
}

func (h *ChapterPartHandlers) recordMetric(campaign, phase, tool string, start time.Time, outcome string, issues int) {
	if h.metrics == nil {
		return
	}
	_ = h.metrics.Record(services.RunMetric{
		Campaign: campaign, Phase: phase, Tool: tool,
		DurationMS: time.Since(start).Milliseconds(), Issues: issues, Outcome: outcome,
	})
}

// HandleSaveChapterPart handles the save_chapter_part tool
func (h *ChapterPartHandlers) HandleSaveChapterPart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		start := time.Now()
		campaign := getStringArg(args, "campaign")
		chapterNum := getIntArg(args, "chapter_number")
		partName := getStringArg(args, "part_name")
		content := getStringArg(args, "content")
		contentPath := getStringArg(args, "content_path")

		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		if chapterNum < 0 {
			return mcp.NewToolResultError("chapter_number must be >= 0 (0 for prologue)"), nil
		}
		if partName == "" {
			return mcp.NewToolResultError("part_name is required"), nil
		}
		if content == "" && contentPath == "" {
			return mcp.NewToolResultError("content or content_path is required"), nil
		}

		var result *services.ChapterPartResult
		var err error
		if contentPath != "" {
			result, err = h.service.SaveChapterPartFromFile(campaign, chapterNum, partName, contentPath)
		} else {
			result, err = h.service.SaveChapterPart(campaign, chapterNum, partName, content)
		}
		if err != nil {
			return ToToolResult(err), nil
		}
		issues := 0
		if result.Validation != nil {
			issues = len(result.Validation.Issues)
		}
		h.recordMetric(campaign, "save_chapter_part", "save_chapter_part", start, "ok", issues)

		data, _ := json.Marshal(result)
		return mcp.NewToolResultText(string(data)), nil
	}
}

// HandleFinalizeChapter handles the finalize_chapter tool
func (h *ChapterPartHandlers) HandleFinalizeChapter() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		start := time.Now()
		campaign := getStringArg(args, "campaign")
		chapterNum := getIntArg(args, "chapter_number")
		title := getStringArg(args, "title")
		isPrologue := getBoolArg(args, "is_prologue") || chapterNum == 0
		autoFix := getBoolArg(args, "auto_fix")

		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		if chapterNum < 0 {
			return mcp.NewToolResultError("chapter_number must be >= 0 (0 for prologue)"), nil
		}
		if title == "" {
			return mcp.NewToolResultError("title is required"), nil
		}

		result, err := h.service.FinalizeChapterWithOptions(campaign, chapterNum, title, services.FinalizeChapterOptions{IsPrologue: isPrologue, AutoFix: autoFix})
		if err != nil {
			var valErr *services.ChapterValidationError
			if errors.As(err, &valErr) {
				h.recordMetric(campaign, "finalize_chapter", "finalize_chapter", start, "invalid", len(valErr.Issues))
				out := map[string]any{
					"status": "invalid", "valid": false, "chapter_number": chapterNum,
					"title": title, "issues": valErr.Issues,
				}
				data, _ := json.MarshalIndent(out, "", "  ")
				return mcp.NewToolResultText(string(data)), nil
			}
			return ToToolResult(err), nil
		}

		h.recordMetric(campaign, "finalize_chapter", "finalize_chapter", start, "ok", len(result.Warnings))
		if h.metrics != nil {
			if sum, serr := h.metrics.Summary(campaign); serr == nil {
				result.Metrics = sum
			}
		}
		data, _ := json.Marshal(result)
		return mcp.NewToolResultText(fmt.Sprintf("Chapter %d '%s' finalized: %s", chapterNum, title, string(data))), nil
	}
}

// HandlePatchChapterPart handles patch_chapter_part.
func (h *ChapterPartHandlers) HandlePatchChapterPart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		chapterNum := getIntArg(args, "chapter_number")
		partName := getStringArg(args, "part_name")
		if campaign == "" || partName == "" {
			return mcp.NewToolResultError("campaign and part_name are required"), nil
		}
		opts := services.PatchChapterPartOptions{
			CampaignID: campaign, ChapterNum: chapterNum, PartName: partName,
			SectionHeading: getStringArg(args, "section_heading"),
			SectionContent: getStringArg(args, "section_content"),
			AllowMissing:   getBoolArg(args, "allow_missing"),
		}
		if section, ok := args["section"].(map[string]any); ok {
			opts.SectionHeading = getStringArg(section, "heading")
			opts.SectionContent = getStringArg(section, "content")
		}
		if editsRaw, ok := args["edits"].([]any); ok {
			for _, raw := range editsRaw {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				opts.Edits = append(opts.Edits, services.DraftPartEdit{
					Find: getStringArg(m, "find"), Replace: getStringArg(m, "replace"), All: getBoolArg(m, "all"),
				})
			}
		}
		result, err := h.service.PatchChapterPart(opts)
		if err != nil {
			return ToToolResult(err), nil
		}
		issues := 0
		if result.Validation != nil {
			issues = len(result.Validation.Issues)
		}
		h.recordMetric(campaign, "patch_chapter_part", "patch_chapter_part", start, "ok", issues)
		data, _ := json.Marshal(result)
		return mcp.NewToolResultText(string(data)), nil
	}
}

// HandleSaveChapterOutline handles save_chapter_outline.
func (h *ChapterPartHandlers) HandleSaveChapterOutline() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		outline := &services.ChapterOutline{
			CampaignID:      campaign,
			ChapterNum:      getIntArg(args, "chapter_number"),
			Title:           getStringArg(args, "title"),
			IsPrologue:      getBoolArg(args, "is_prologue") || getIntArg(args, "chapter_number") == 0,
			LevelRange:      getStringArg(args, "level_range"),
			NPCs:            getStringSliceArg(args, "npcs"),
			Encounters:      getStringSliceArg(args, "encounters"),
			Links:           getStringSliceArg(args, "links"),
			TotalWordBudget: getIntArg(args, "total_word_budget"),
		}
		if areasRaw, ok := args["areas"].([]any); ok {
			for _, raw := range areasRaw {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				outline.Areas = append(outline.Areas, services.ChapterOutlineArea{
					ID:          getStringArg(m, "id"),
					Name:        getStringArg(m, "name"),
					Summary:     getStringArg(m, "summary"),
					Connections: getStringSliceArg(m, "connections"),
					NPCs:        getStringSliceArg(m, "npcs"),
					Encounters:  getStringSliceArg(m, "encounters"),
					WordBudget:  getIntArg(m, "word_budget"),
				})
			}
		}
		res, err := h.service.SaveChapterOutline(outline)
		if err != nil {
			return ToToolResult(err), nil
		}
		issues := 0
		outcome := "ok"
		if res.Validation != nil {
			issues = len(res.Validation.Issues)
			if !res.Validation.Valid {
				outcome = "invalid"
			}
		}
		h.recordMetric(campaign, "save_chapter_outline", "save_chapter_outline", start, outcome, issues)
		data, _ := json.Marshal(res)
		return mcp.NewToolResultText(string(data)), nil
	}
}

// HandleGetChapterOutline handles get_chapter_outline.
func (h *ChapterPartHandlers) HandleGetChapterOutline() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		outline, err := h.service.GetChapterOutline(campaign, getIntArg(args, "chapter_number"))
		if err != nil {
			return ToToolResult(err), nil
		}
		data, _ := json.Marshal(outline)
		return mcp.NewToolResultText(string(data)), nil
	}
}

// HandleLintChapter handles lint_chapter.
func (h *ChapterPartHandlers) HandleLintChapter() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.service.LintChapter(campaign, getIntArg(args, "chapter_number"))
		if err != nil {
			return ToToolResult(err), nil
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return mcp.NewToolResultText(string(data)), nil
	}
}
