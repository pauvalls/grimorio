package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/services"
)

// KnowledgeHandlers exposes NPC knowledge/dialogue MCP tools.
type KnowledgeHandlers struct {
	service *services.KnowledgeService
}

// NewKnowledgeHandlers creates the handlers.
func NewKnowledgeHandlers(service *services.KnowledgeService) *KnowledgeHandlers {
	return &KnowledgeHandlers{service: service}
}

func parseRevealCondition(v any) *domain.KnowledgeRevealCondition {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return &domain.KnowledgeRevealCondition{
		MinTrust: getIntArg(m, "min_trust"),
		Faction:  getStringArg(m, "faction"),
		Session:  getIntArg(m, "session"),
		Flag:     getStringArg(m, "flag"),
	}
}

// HandleNpcKnowledgeGet handles npc_knowledge_get.
func (h *KnowledgeHandlers) HandleNpcKnowledgeGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		includeSecret := true
		if v, ok := args["include_secret"].(bool); ok {
			includeSecret = v
		}
		res, err := h.service.KnowledgeGet(getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "topic"), includeSecret)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

func knowledgeItemFromArgs(args map[string]any) domain.NPCKnowledgeItem {
	it := domain.NPCKnowledgeItem{
		ID:              getStringArg(args, "id"),
		NPCID:           getStringArg(args, "npc"),
		Claim:           getStringArg(args, "claim"),
		SubjectID:       getStringArg(args, "subject_id"),
		Topics:          getStringSliceArg(args, "topics"),
		TruthStatus:     getStringArg(args, "truth_status"),
		Certainty:       getStringArg(args, "certainty"),
		Source:          getStringArg(args, "source"),
		LearnedSession:  getIntArg(args, "learned_session"),
		LearnedDay:      getIntArg(args, "learned_day"),
		SecretLevel:     getStringArg(args, "secret_level"),
		RevealCondition: parseRevealCondition(args["reveal_condition"]),
		Notes:           getStringArg(args, "notes"),
	}
	if it.NPCID == "" {
		it.NPCID = getStringArg(args, "npc_id")
	}
	return it
}

// HandleNpcKnowledgeAdd handles npc_knowledge_add.
func (h *KnowledgeHandlers) HandleNpcKnowledgeAdd() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		item := knowledgeItemFromArgs(args)
		res, err := h.service.KnowledgeAdd(campaign, item)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "item": res}), nil
	}
}

// HandleNpcKnowledgeUpdate handles npc_knowledge_update.
func (h *KnowledgeHandlers) HandleNpcKnowledgeUpdate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		upd := services.KnowledgeUpdate{
			Claim: getStringArg(args, "claim"), SubjectID: getStringArg(args, "subject_id"),
			Topics: getStringSliceArg(args, "topics"), TruthStatus: getStringArg(args, "truth_status"),
			Certainty: getStringArg(args, "certainty"), Source: getStringArg(args, "source"),
			SecretLevel: getStringArg(args, "secret_level"), Notes: getStringArg(args, "notes"),
			RevealCondition: parseRevealCondition(args["reveal_condition"]),
		}
		if _, present := args["learned_session"]; present {
			v := getIntArg(args, "learned_session")
			upd.LearnedSession = &v
		}
		if _, present := args["learned_day"]; present {
			v := getIntArg(args, "learned_day")
			upd.LearnedDay = &v
		}
		res, err := h.service.KnowledgeUpdateItem(getStringArg(args, "campaign"), getStringArg(args, "id"), upd)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"item": res}), nil
	}
}

// HandleNpcKnowledgeRemove handles npc_knowledge_remove.
func (h *KnowledgeHandlers) HandleNpcKnowledgeRemove() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		if err := h.service.KnowledgeRemove(getStringArg(args, "campaign"), getStringArg(args, "id")); err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"removed": true, "id": getStringArg(args, "id")}), nil
	}
}

// HandleNpcKnowledgeSeed handles npc_knowledge_seed.
func (h *KnowledgeHandlers) HandleNpcKnowledgeSeed() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.KnowledgeSeed(getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "mode"), getBoolArg(args, "force"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcDialogueBrief handles npc_dialogue_brief.
func (h *KnowledgeHandlers) HandleNpcDialogueBrief() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		maxItems := getIntArg(args, "max_items")
		res, err := h.service.DialogueBrief(
			getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "topic"),
			getIntArg(args, "trust"), getStringArg(args, "listener_faction"), getBoolArg(args, "player_safe"), maxItems,
		)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcDialogueCheck handles npc_dialogue_check.
func (h *KnowledgeHandlers) HandleNpcDialogueCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.DialogueCheck(getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "text"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcKnowledgeShare handles npc_knowledge_share.
func (h *KnowledgeHandlers) HandleNpcKnowledgeShare() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		item, err := h.service.KnowledgeShare(services.KnowledgeShareOptions{
			Campaign: getStringArg(args, "campaign"), FromNPC: getStringArg(args, "from_npc"),
			ToNPC: getStringArg(args, "to_npc"), ItemID: getStringArg(args, "item_id"),
			Claim: getStringArg(args, "claim"), Topic: getStringArg(args, "topic"),
			Mode: getStringArg(args, "mode"), SecretLevel: getStringArg(args, "secret_level"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"item": item}), nil
	}
}

// HandleNpcRumorGenerate handles npc_rumor_generate.
func (h *KnowledgeHandlers) HandleNpcRumorGenerate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.RumorGenerate(
			getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "subject_id"),
			getStringArg(args, "topic"), getIntArg(args, "count"), getBoolArg(args, "save"),
		)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleKnowledgeHealth handles npc_knowledge_health.
func (h *KnowledgeHandlers) HandleKnowledgeHealth() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.service.KnowledgeHealth(getStringArg(args, "campaign"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcKnowledgeExport handles npc_knowledge_export.
func (h *KnowledgeHandlers) HandleNpcKnowledgeExport() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		st, err := h.service.KnowledgeExport(getStringArg(args, "campaign"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(st), nil
	}
}

// HandleNpcKnowledgeImport handles npc_knowledge_import.
func (h *KnowledgeHandlers) HandleNpcKnowledgeImport() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		items := []domain.NPCKnowledgeItem{}
		collect := func(list []any) {
			for _, raw := range list {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				items = append(items, knowledgeItemFromArgs(m))
			}
		}
		if state, ok := args["state"].(map[string]any); ok {
			if list, ok := state["items"].([]any); ok {
				collect(list)
			}
		}
		if list, ok := args["items"].([]any); ok {
			collect(list)
		}
		if len(items) == 0 {
			return mcp.NewToolResultError("items (or state.items) array is required"), nil
		}
		res, err := h.service.KnowledgeImport(campaign, items, getBoolArg(args, "replace"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
