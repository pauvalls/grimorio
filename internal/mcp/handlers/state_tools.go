package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// StateHandlers exposes state health, journal export, live checkpoints,
// player-facing views and session artifacts.
type StateHandlers struct {
	service *services.StateService
}

// NewStateHandlers creates the handlers.
func NewStateHandlers(service *services.StateService) *StateHandlers {
	return &StateHandlers{service: service}
}

// HandleStateHealth handles state_health.
func (h *StateHandlers) HandleStateHealth() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.service.Health(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleJournalExport handles journal_export.
func (h *StateHandlers) HandleJournalExport() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		format := getStringArg(args, "format")
		if format == "" {
			format = "md"
		}
		content, err := h.service.ExportJournal(getStringArg(args, "campaign"), format, getStringArg(args, "visibility"), getIntArg(args, "limit"))
		if err != nil {
			return playErr(err)
		}
		return mcp.NewToolResultText(content), nil
	}
}

// HandleLiveCheckpointSave handles live_checkpoint_save.
func (h *StateHandlers) HandleLiveCheckpointSave() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		snap, err := h.service.SaveLiveCheckpoint(campaign, getStringArg(args, "label"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{
			"campaign": campaign, "id": snap.ID, "label": snap.Label,
			"created_at": snap.CreatedAt, "journal_seq": snap.JournalSeq, "event_count": snap.EventCount,
		}), nil
	}
}

// HandleLiveCheckpointList handles live_checkpoint_list.
func (h *StateHandlers) HandleLiveCheckpointList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		list, err := h.service.ListLiveCheckpoints(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "count": len(list), "checkpoints": list}), nil
	}
}

// HandleLiveCheckpointRestore handles live_checkpoint_restore.
func (h *StateHandlers) HandleLiveCheckpointRestore() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		id := getStringArg(args, "id")
		if id == "" {
			id = getStringArg(args, "snapshot_id")
		}
		if campaign == "" || id == "" {
			return mcp.NewToolResultError("campaign and id are required"), nil
		}
		st, err := h.service.RestoreLiveCheckpoint(campaign, id)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "restored": true, "state": st}), nil
	}
}

// HandlePlayerSheetGet handles player_sheet_get.
func (h *StateHandlers) HandlePlayerSheetGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		if campaign == "" || name == "" {
			return mcp.NewToolResultError("campaign and name are required"), nil
		}
		res, err := h.service.PlayerSheet(campaign, name)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandlePlayerPartyStatus handles player_party_status.
func (h *StateHandlers) HandlePlayerPartyStatus() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		party, err := h.service.PlayerParty(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "party": party}), nil
	}
}

// HandleLiveHandout handles live_handout.
func (h *StateHandlers) HandleLiveHandout() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.LiveHandout(getStringArg(args, "campaign"), getStringArg(args, "title"), getStringArg(args, "content"), getStringArg(args, "type"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSessionArtifacts handles session_artifacts.
func (h *StateHandlers) HandleSessionArtifacts() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.SessionArtifacts(getStringArg(args, "campaign"), getIntArg(args, "session_num"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSessionBriefing handles session_briefing.
func (h *StateHandlers) HandleSessionBriefing() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.service.SessionBriefing(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSessionSummarize handles session_summarize.
func (h *StateHandlers) HandleSessionSummarize() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		apply := getBoolArgDefault(args, "apply", true)
		res, err := h.service.SummarizeSession(campaign, getIntArg(args, "session_num"), apply)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
