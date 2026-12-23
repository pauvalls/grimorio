package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// DMGHandlers exposes optional DMG mechanics and the PHB/SRD rules quick
// reference.
type DMGHandlers struct {
	dmg   *services.DMGService
	rules *services.RulesService
}

// NewDMGHandlers creates the handlers.
func NewDMGHandlers(dmg *services.DMGService, rules *services.RulesService) *DMGHandlers {
	return &DMGHandlers{dmg: dmg, rules: rules}
}

// HandleMadnessRoll handles madness_roll.
func (h *DMGHandlers) HandleMadnessRoll() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.dmg.RollMadness(getStringArg(args, "campaign"), getStringArg(args, "kind"), getStringArg(args, "target"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleWeatherRoll handles weather_roll.
func (h *DMGHandlers) HandleWeatherRoll() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.dmg.RollWeather(getStringArg(args, "campaign"), getStringArg(args, "season"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleChaseComplication handles chase_complication.
func (h *DMGHandlers) HandleChaseComplication() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.dmg.ChaseComplication(getStringArg(args, "campaign"), getStringArg(args, "environment"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRuleLookup handles rule_lookup.
func (h *DMGHandlers) HandleRuleLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res := h.rules.Lookup(getStringArg(args, "query"), getIntArg(args, "limit"))
		return playJSON(res), nil
	}
}

// HandleTimeAdvance handles time_advance.
func (h *DMGHandlers) HandleTimeAdvance() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.dmg.AdvanceTime(campaign, getIntArg(args, "days"), getIntArg(args, "hours"), getIntArg(args, "minutes"), getStringArg(args, "reason"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleTravelDay handles travel_day.
func (h *DMGHandlers) HandleTravelDay() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.dmg.TravelDay(campaign, getStringArg(args, "terrain"), getStringArg(args, "pace"), getIntArg(args, "days"), getIntArg(args, "navigator_modifier"), getBoolArg(args, "apply_exhaustion"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleDowntime handles downtime.
func (h *DMGHandlers) HandleDowntime() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.dmg.Downtime(getStringArg(args, "campaign"), getStringArg(args, "name"), getStringArg(args, "activity"), getIntArg(args, "days"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleChaseStart handles chase_start.
func (h *DMGHandlers) HandleChaseStart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.dmg.StartChase(campaign, getStringSliceArg(args, "quarry"), getStringSliceArg(args, "pursuers"), getIntArg(args, "distance_feet"), getStringArg(args, "environment"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleChaseRound handles chase_round.
func (h *DMGHandlers) HandleChaseRound() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.dmg.ChaseRound(campaign, getIntArg(args, "quarry_modifier"), getIntArg(args, "pursuer_passive"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleChaseEnd handles chase_end.
func (h *DMGHandlers) HandleChaseEnd() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.dmg.EndChase(getStringArg(args, "campaign"), getStringArg(args, "reason"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
