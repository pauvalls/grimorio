package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/services"
)

// ContinuityHandlers exposes scene anchoring, drift validation and campaign thread tools.
type ContinuityHandlers struct {
	service *services.ContinuityService
}

// NewContinuityHandlers creates the handlers.
func NewContinuityHandlers(service *services.ContinuityService) *ContinuityHandlers {
	return &ContinuityHandlers{service: service}
}

// HandleSceneBrief handles scene_brief.
func (h *ContinuityHandlers) HandleSceneBrief() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.SceneBrief(getStringArg(args, "campaign"), getStringArg(args, "scene_id"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSceneCheck handles scene_check and narration_check.
func (h *ContinuityHandlers) HandleSceneCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.SceneCheck(getStringArg(args, "campaign"), getStringArg(args, "text"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

func threadFromArgs(args map[string]any) domain.CampaignThread {
	return domain.CampaignThread{
		ID: getStringArg(args, "id"), CampaignID: getStringArg(args, "campaign"),
		Title: getStringArg(args, "title"), Kind: getStringArg(args, "kind"),
		Status: domain.CampaignThreadStatus(getStringArg(args, "status")),
		Stakes: getStringArg(args, "stakes"), NextPressure: getStringArg(args, "next_pressure"),
		Topics: getStringSliceArg(args, "topics"), RelatedQuests: getStringSliceArg(args, "related_quests"),
		RelatedNPCs: getStringSliceArg(args, "related_npcs"), Faction: getStringArg(args, "faction"),
		Active: getBoolArgDefault(args, "active", true),
	}
}

// HandleThreadCreate handles thread_create.
func (h *ContinuityHandlers) HandleThreadCreate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		t, err := h.service.ThreadCreate(getStringArg(args, "campaign"), threadFromArgs(args))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"thread": t}), nil
	}
}

// HandleThreadList handles thread_list.
func (h *ContinuityHandlers) HandleThreadList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		threads, err := h.service.ThreadList(getStringArg(args, "campaign"), getStringArg(args, "status"), getBoolArg(args, "active_only"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": getStringArg(args, "campaign"), "count": len(threads), "threads": threads}), nil
	}
}

// HandleThreadUpdate handles thread_update.
func (h *ContinuityHandlers) HandleThreadUpdate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		upd := services.ThreadUpdate{
			Title: getStringArg(args, "title"), Kind: getStringArg(args, "kind"), Status: getStringArg(args, "status"),
			Stakes: getStringArg(args, "stakes"), NextPressure: getStringArg(args, "next_pressure"),
			Topics: getStringSliceArg(args, "topics"), RelatedQuests: getStringSliceArg(args, "related_quests"),
			RelatedNPCs: getStringSliceArg(args, "related_npcs"), Faction: getStringArg(args, "faction"),
		}
		if v, present := args["active"].(bool); present {
			upd.Active = &v
		}
		t, err := h.service.ThreadUpdate(getStringArg(args, "campaign"), getStringArg(args, "thread_id"), upd)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"thread": t}), nil
	}
}

// HandleThreadTick handles thread_tick.
func (h *ContinuityHandlers) HandleThreadTick() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		t, err := h.service.ThreadTick(getStringArg(args, "campaign"), getStringArg(args, "thread_id"), getStringArg(args, "note"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"thread": t}), nil
	}
}
