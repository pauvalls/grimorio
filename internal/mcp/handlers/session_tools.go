package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
)

// SessionToolsHandlers exposes checkpoint, audit and rollback tools that the
// DM agent prompt already referenced but were not registered (D3).
type SessionToolsHandlers struct {
	checkpoints repository.CheckpointRepository
	audit       repository.AuditLogRepository
	canon       *services.CanonService
}

// NewSessionToolsHandlers creates session tool handlers.
func NewSessionToolsHandlers(checkpoints repository.CheckpointRepository, audit repository.AuditLogRepository, canon *services.CanonService) *SessionToolsHandlers {
	return &SessionToolsHandlers{checkpoints: checkpoints, audit: audit, canon: canon}
}

// HandleListCheckpoints handles list_checkpoints.
func (h *SessionToolsHandlers) HandleListCheckpoints() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			campaign = getStringArg(args, "campaign_id")
		}
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		cps, err := h.checkpoints.ListCheckpoints(campaign)
		if err != nil {
			return playErr(err)
		}
		out := make([]map[string]any, 0, len(cps))
		for _, cp := range cps {
			out = append(out, map[string]any{
				"id": cp.ID, "type": cp.CheckpointType, "session_num": cp.SessionNum,
				"chapter_id": cp.ChapterID, "created_at": cp.CreatedAt, "canon_hash": cp.CanonHash,
			})
		}
		return playJSON(map[string]any{"campaign": campaign, "count": len(out), "checkpoints": out}), nil
	}
}

// HandleGetAuditLog handles get_audit_log.
func (h *SessionToolsHandlers) HandleGetAuditLog() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			campaign = getStringArg(args, "campaign_id")
		}
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		days := getIntArg(args, "days_back")
		if days <= 0 {
			days = 7
		}
		entries, err := h.audit.GetLog(ctx, campaign, days)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "count": len(entries), "entries": entries}), nil
	}
}

// HandleRollbackToSession handles rollback_to_session.
func (h *SessionToolsHandlers) HandleRollbackToSession() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			campaign = getStringArg(args, "campaign_id")
		}
		sessionNum := getIntArg(args, "session_num")
		if campaign == "" || sessionNum <= 0 {
			return mcp.NewToolResultError("campaign and positive session_num are required"), nil
		}
		res, err := h.canon.RollbackToSession(ctx, campaign, sessionNum)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
