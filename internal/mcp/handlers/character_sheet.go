package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// CharacterSheetHandlers exposes character sheet export tools.
type CharacterSheetHandlers struct {
	service *services.CharacterSheetExportService
}

// NewCharacterSheetHandlers creates the handlers.
func NewCharacterSheetHandlers(service *services.CharacterSheetExportService) *CharacterSheetHandlers {
	return &CharacterSheetHandlers{service: service}
}

// HandleExportCharacterSheet handles export_character_sheet.
func (h *CharacterSheetHandlers) HandleExportCharacterSheet() server.ToolHandlerFunc {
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
		format := getStringArg(args, "format")
		res, err := h.service.Export(ctx, campaign, name, format)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
