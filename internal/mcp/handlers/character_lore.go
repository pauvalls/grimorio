package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// CharacterLoreHandlers exposes lore-aware character creation.
type CharacterLoreHandlers struct {
	service *services.CharacterLoreService
}

// NewCharacterLoreHandlers creates the handlers.
func NewCharacterLoreHandlers(service *services.CharacterLoreService) *CharacterLoreHandlers {
	return &CharacterLoreHandlers{service: service}
}

// HandleCreateCharacterLore handles create_character_lore.
func (h *CharacterLoreHandlers) HandleCreateCharacterLore() server.ToolHandlerFunc {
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
		opts := services.CharacterCreationOptions{
			Name:         name,
			PlayerName:   getStringArg(args, "player_name"),
			Race:         getStringArg(args, "race"),
			Class:        getStringArg(args, "class"),
			Level:        getIntArg(args, "level"),
			Background:   getStringArg(args, "background"),
			BackgroundID: getStringArg(args, "background_id"),
			Alignment:    getStringArg(args, "alignment"),
			Concept:      getStringArg(args, "concept"),
			Backstory:    getStringArg(args, "backstory"),
			Hook:         getStringArg(args, "hook"),
			Secret:       getStringArg(args, "secret"),
			Goal:         getStringArg(args, "goal"),
			Subclass:     getStringArg(args, "subclass"),
		}
		if raw := getArrayArg(args, "relationships"); raw != nil {
			for _, r := range raw {
				m, ok := r.(map[string]any)
				if !ok {
					continue
				}
				opts.Relationships = append(opts.Relationships, services.RelationshipInput{
					NPC: getStringArg(m, "npc"), Type: getStringArg(m, "type"),
					Strength: getIntArg(m, "strength"), Notes: getStringArg(m, "notes"),
				})
			}
		}
		_, result, err := h.service.Create(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(result), nil
	}
}
