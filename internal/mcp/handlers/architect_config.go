package handlers

import (
	"context"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// ArchitectConfigHandlers exposes per-campaign budgets and phase model profiles.
type ArchitectConfigHandlers struct {
	baseDir string
}

// NewArchitectConfigHandlers creates the handlers.
func NewArchitectConfigHandlers(baseDir string) *ArchitectConfigHandlers {
	return &ArchitectConfigHandlers{baseDir: baseDir}
}

func parseArchitectConfigUpdate(args map[string]any) services.ArchitectConfig {
	update := services.ArchitectConfig{
		Mode:            getStringArg(args, "mode"),
		Format:          getStringArg(args, "format"),
		ChapterCountMin: getIntArg(args, "chapter_count_min"),
		ChapterCountMax: getIntArg(args, "chapter_count_max"),
		SessionLanguage: getStringArg(args, "session_language"),
		ChapterMinAreas: getIntArg(args, "chapter_min_areas"),
		ChapterMaxAreas: getIntArg(args, "chapter_max_areas"),
		AreaMinWords:    getIntArg(args, "area_min_words"),
		AreaMaxWords:    getIntArg(args, "area_max_words"),
		ChapterMinWords: getIntArg(args, "chapter_min_words"),
		ChapterMaxWords: getIntArg(args, "chapter_max_words"),
		MinSubtraits:    getIntArg(args, "min_subtraits"),
	}
	if models, ok := args["phase_models"].(map[string]any); ok {
		update.PhaseModels = map[string]string{}
		for k, v := range models {
			if s, ok := v.(string); ok {
				update.PhaseModels[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(s)
			}
		}
	}
	if outlineRequired, ok := args["outline_required"].(bool); ok {
		update.OutlineRequired = outlineRequired
	}
	return update
}

// HandleGet handles architect_config_get.
func (h *ArchitectConfigHandlers) HandleGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign_id")
		if campaign == "" {
			campaign = getStringArg(args, "campaign")
		}
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		cfg, err := services.LoadArchitectConfig(h.baseDir, campaign)
		if err != nil {
			return playErr(err)
		}
		out := map[string]any{"campaign": campaign, "config": cfg}
		if phase := strings.TrimSpace(getStringArg(args, "phase")); phase != "" {
			out["phase"] = strings.ToLower(phase)
			out["model"] = cfg.ModelForPhase(phase)
			out["model_configured"] = cfg.ModelForPhase(phase) != ""
		}
		return playJSON(out), nil
	}
}

// HandleSet handles architect_config_set.
func (h *ArchitectConfigHandlers) HandleSet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign_id")
		if campaign == "" {
			campaign = getStringArg(args, "campaign")
		}
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		update := parseArchitectConfigUpdate(args)
		replaceModels := getBoolArg(args, "replace_models")
		cfg, err := services.SetArchitectConfig(h.baseDir, campaign, update, replaceModels)
		if err != nil {
			return playErr(err)
		}
		if v, ok := args["outline_required"].(bool); ok {
			cfg.OutlineRequired = v
			cfg, err = services.SaveArchitectConfig(h.baseDir, campaign, cfg)
			if err != nil {
				return playErr(err)
			}
		}
		return playJSON(map[string]any{"campaign": campaign, "config": cfg, "saved": true}), nil
	}
}
