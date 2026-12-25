package handlers

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/services"
)

// BackgroundHandlers exposes campaign-background generation and management.
type BackgroundHandlers struct {
	service *services.BackgroundService
}

// NewBackgroundHandlers creates the handlers.
func NewBackgroundHandlers(service *services.BackgroundService) *BackgroundHandlers {
	return &BackgroundHandlers{service: service}
}

// HandleGenerateBackgrounds handles generate_backgrounds.
func (h *BackgroundHandlers) HandleGenerateBackgrounds() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		if !getBoolArg(args, "regenerate") {
			if col, err := h.service.List(campaign); err == nil && len(col.Backgrounds) > 0 {
				return playJSON(map[string]any{
					"campaign":    campaign,
					"existing":    true,
					"source":      col.Source,
					"language":    col.Language,
					"backgrounds": col.Backgrounds,
					"note":        "backgrounds already exist; pass regenerate=true to rebuild",
				}), nil
			}
		}
		col, err := h.service.Generate(campaign, getStringArg(args, "language"), getIntArg(args, "count"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{
			"campaign":    campaign,
			"existing":    false,
			"source":      col.Source,
			"language":    col.Language,
			"count":       len(col.Backgrounds),
			"backgrounds": col.Backgrounds,
		}), nil
	}
}

// HandleSaveBackgrounds handles save_backgrounds.
func (h *BackgroundHandlers) HandleSaveBackgrounds() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		raw := getArrayArg(args, "backgrounds")
		if len(raw) == 0 {
			return mcp.NewToolResultError("backgrounds array is required"), nil
		}
		items := make([]domain.CampaignBackground, 0, len(raw))
		for i, entry := range raw {
			m, ok := entry.(map[string]any)
			if !ok {
				return mcp.NewToolResultError(fmt.Sprintf("backgrounds[%d] must be an object", i)), nil
			}
			bg, err := parseBackgroundArg(m)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("backgrounds[%d]: %v", i, err)), nil
			}
			items = append(items, bg)
		}
		col, err := h.service.Save(campaign, items, getBoolArg(args, "replace"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{
			"campaign": campaign,
			"source":   col.Source,
			"count":    len(col.Backgrounds),
			"saved":    len(items),
		}), nil
	}
}

// HandleListBackgrounds handles list_backgrounds.
func (h *BackgroundHandlers) HandleListBackgrounds() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		col, err := h.service.List(campaign)
		if err != nil {
			return playErr(err)
		}
		brief := true
		if v, ok := args["brief"].(bool); ok {
			brief = v
		}
		out := make([]any, 0, len(col.Backgrounds))
		for i := range col.Backgrounds {
			bg := col.Backgrounds[i]
			if brief {
				item := map[string]any{
					"id":    bg.ID,
					"name":  bg.Name,
					"pitch": bg.Pitch,
				}
				if len(bg.Skills) > 0 {
					item["skills"] = bg.Skills
				}
				if bg.NPC != "" {
					item["npc"] = bg.NPC
				}
				if bg.Location != "" {
					item["location"] = bg.Location
				}
				out = append(out, item)
			} else {
				out = append(out, bg)
			}
		}
		return playJSON(map[string]any{
			"campaign":    campaign,
			"source":      col.Source,
			"language":    col.Language,
			"count":       len(col.Backgrounds),
			"backgrounds": out,
		}), nil
	}
}

// HandleGetBackground handles get_background.
func (h *BackgroundHandlers) HandleGetBackground() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		id := getStringArg(args, "background_id")
		if id == "" {
			id = getStringArg(args, "id")
		}
		if campaign == "" || id == "" {
			return mcp.NewToolResultError("campaign and background_id are required"), nil
		}
		bg, err := h.service.Get(campaign, id)
		if err != nil {
			return playErr(err)
		}
		if getBoolArg(args, "player") {
			clone := *bg
			clone.Secret = ""
			return playJSON(map[string]any{"background": clone, "player_view": true}), nil
		}
		return playJSON(map[string]any{"background": bg}), nil
	}
}

func parseBackgroundArg(m map[string]any) (domain.CampaignBackground, error) {
	bg := domain.CampaignBackground{
		ID:          getStringArg(m, "id"),
		Name:        getStringArg(m, "name"),
		Pitch:       getStringArg(m, "pitch"),
		Description: getStringArg(m, "description"),
		Skills:      getStringSliceArg(m, "skills"),
		Tools:       getStringSliceArg(m, "tools"),
		Languages:   getStringSliceArg(m, "languages"),
		Equipment:   getStringSliceArg(m, "equipment"),
		Trait:       getStringArg(m, "trait"),
		Ideal:       getStringArg(m, "ideal"),
		Bond:        getStringArg(m, "bond"),
		Flaw:        getStringArg(m, "flaw"),
		Hook:        getStringArg(m, "hook"),
		Secret:      getStringArg(m, "secret"),
		NPC:         getStringArg(m, "npc"),
		Location:    getStringArg(m, "location"),
	}
	if feature, ok := m["feature"].(map[string]any); ok {
		bg.Feature = domain.BackgroundFeature{
			Name:        getStringArg(feature, "name"),
			Description: getStringArg(feature, "description"),
		}
	}
	if prologue, ok := m["prologue"].(map[string]any); ok {
		bg.Prologue = domain.BackgroundPrologue{
			Title:      getStringArg(prologue, "title"),
			Scene:      getStringArg(prologue, "scene"),
			Situation:  getStringArg(prologue, "situation"),
			Prompt:     getStringArg(prologue, "prompt"),
			Stakes:     getStringArg(prologue, "stakes"),
			NPC:        getStringArg(prologue, "npc"),
			Location:   getStringArg(prologue, "location"),
			CheckSkill: getStringArg(prologue, "check_skill"),
			CheckDC:    getIntArg(prologue, "check_dc"),
		}
	}
	if err := bg.Validate(); err != nil {
		return bg, err
	}
	return bg, nil
}
