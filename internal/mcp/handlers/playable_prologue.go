package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// PlayablePrologueHandlers exposes the playable prologue run tools.
type PlayablePrologueHandlers struct {
	service *services.PlayablePrologueService
}

// NewPlayablePrologueHandlers creates the handlers.
func NewPlayablePrologueHandlers(service *services.PlayablePrologueService) *PlayablePrologueHandlers {
	return &PlayablePrologueHandlers{service: service}
}

func prologuePayload(run any, current any, extra map[string]any) map[string]any {
	out := map[string]any{
		"run":     run,
		"current": current,
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// HandlePrologueStart handles prologue_start.
func (h *PlayablePrologueHandlers) HandlePrologueStart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		character := getStringArg(args, "character")
		characters := getStringSliceArg(args, "characters")
		if character == "" && len(characters) > 0 {
			character = characters[0]
		}
		if campaign == "" || (character == "" && len(characters) == 0) {
			return mcp.NewToolResultError("campaign and character (or characters) are required"), nil
		}
		run, err := h.service.StartWithOptions(campaign, services.PrologueStartOptions{
			CharacterName:  character,
			CharacterNames: characters,
			BackgroundID:   getStringArg(args, "background_id"),
			Restart:        getBoolArg(args, "restart"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(prologuePayload(run, run.Current(), map[string]any{
			"campaign": campaign,
			"next":     "narrate current.scene (or scene_chunks for TTS) and prompt; replace the table response with prologue_respond",
		})), nil
	}
}

// HandlePrologueGet handles prologue_get.
func (h *PlayablePrologueHandlers) HandlePrologueGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		run, err := h.service.Get(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(prologuePayload(run, run.Current(), map[string]any{
			"campaign": campaign,
		})), nil
	}
}

// HandlePrologueRespond handles prologue_respond.
func (h *PlayablePrologueHandlers) HandlePrologueRespond() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		playerText := getStringArg(args, "player_text")
		if campaign == "" || playerText == "" {
			return mcp.NewToolResultError("campaign and player_text are required"), nil
		}
		run, err := h.service.RespondWithActor(campaign, playerText, getStringArg(args, "outcome"), getStringArg(args, "character"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(prologuePayload(run, run.Current(), map[string]any{
			"campaign": campaign,
			"recorded": true,
		})), nil
	}
}

// HandlePrologueAdvance handles prologue_advance.
func (h *PlayablePrologueHandlers) HandlePrologueAdvance() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		run, err := h.service.Advance(campaign, getStringArg(args, "notes"))
		if err != nil {
			return playErr(err)
		}
		extra := map[string]any{
			"campaign":       campaign,
			"all_beats_done": run.Status == "ready",
		}
		if run.Status == "ready" {
			extra["next"] = "call prologue_finish"
		} else {
			extra["next"] = "narrate the next beat and wait for the player"
		}
		return playJSON(prologuePayload(run, run.Current(), extra)), nil
	}
}

// HandlePrologueFinish handles prologue_finish.
func (h *PlayablePrologueHandlers) HandlePrologueFinish() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		run, live, err := h.service.Finish(
			campaign,
			getStringArg(args, "summary"),
			getStringSliceArg(args, "decisions"),
			getStringArg(args, "location"),
			getBoolArg(args, "force"),
		)
		if err != nil {
			return playErr(err)
		}
		out := map[string]any{
			"campaign": campaign,
			"run":      run,
			"live":     live,
			"next":     "prologue complete; session 1 begins at chapter 1",
		}
		if run.Handoff != nil {
			out["handoff"] = run.Handoff
			out["beat_plan"] = run.Handoff.BeatPlan
		}
		return playJSON(out), nil
	}
}
