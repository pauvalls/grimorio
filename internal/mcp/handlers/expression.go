package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// ExpressionHandlers exposes narrative expression tools.
type ExpressionHandlers struct {
	service *services.ExpressionService
}

// NewExpressionHandlers creates the handlers.
func NewExpressionHandlers(service *services.ExpressionService) *ExpressionHandlers {
	return &ExpressionHandlers{service: service}
}

// HandleSceneFrame handles scene_frame.
func (h *ExpressionHandlers) HandleSceneFrame() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.service.SceneFrame(campaign, services.SceneFrameOptions{
			Location: getStringArg(args, "location"),
			Time:     getStringArg(args, "time"),
			Lighting: getStringArg(args, "lighting"),
			Goal:     getStringArg(args, "goal"),
			Tags:     getStringSliceArg(args, "tags"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcBrief handles npc_brief.
func (h *ExpressionHandlers) HandleNpcBrief() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.NpcBrief(getStringArg(args, "campaign"), getStringArg(args, "npc"), getBoolArg(args, "player"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandlePartyVoice handles party_voice.
func (h *ExpressionHandlers) HandlePartyVoice() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		npcs := getStringSliceArg(args, "npcs")
		if one := getStringArg(args, "npc"); one != "" {
			npcs = append(npcs, one)
		}
		res, err := h.service.PartyVoice(campaign, services.PartyVoiceOptions{
			Focus:  getStringArg(args, "focus"),
			Names:  getStringSliceArg(args, "names"),
			NPCs:   npcs,
			Player: getBoolArg(args, "player"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRepetitionCheck handles repetition_check.
func (h *ExpressionHandlers) HandleRepetitionCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.CheckRepetition(getStringArg(args, "campaign"), getStringArg(args, "text"), getBoolArgDefault(args, "record", false))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSpotlightNext handles spotlight_next.
func (h *ExpressionHandlers) HandleSpotlightNext() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.SpotlightNext(getStringArg(args, "campaign"), getStringSliceArg(args, "names"), getBoolArgDefault(args, "record", true))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSessionBeatPlan handles session_beat_plan.
func (h *ExpressionHandlers) HandleSessionBeatPlan() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.SessionBeatPlan(getStringArg(args, "campaign"), getStringSliceArg(args, "beats"), getBoolArgDefault(args, "record", true))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
