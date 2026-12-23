package handlers

import (
	"context"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/rules5e"
	"github.com/pauvalls/grimorio/internal/services"
)

// ContentHandlers exposes the SRD item catalog, shop transactions, loot
// distribution and feat lookup tools.
type ContentHandlers struct {
	equip *services.EquipmentService
}

// NewContentHandlers creates the handlers.
func NewContentHandlers(equip *services.EquipmentService) *ContentHandlers {
	return &ContentHandlers{equip: equip}
}

// HandleItemLookup handles item_lookup.
func (h *ContentHandlers) HandleItemLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		limit := getIntArg(args, "limit")
		if limit <= 0 {
			limit = 10
		}
		results := h.equip.ItemLookup(getStringArg(args, "query"), getStringArg(args, "kind"), getStringArg(args, "rarity"), limit)
		return playJSON(map[string]any{"count": len(results), "results": results}), nil
	}
}

// HandleShopBuy handles shop_buy.
func (h *ContentHandlers) HandleShopBuy() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.equip.Buy(getStringArg(args, "campaign"), getStringArg(args, "name"), getStringArg(args, "item"), getIntArg(args, "quantity"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleShopSell handles shop_sell.
func (h *ContentHandlers) HandleShopSell() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		unitPrice := 0.0
		if v, ok := args["unit_price"].(float64); ok {
			unitPrice = v
		}
		res, err := h.equip.Sell(getStringArg(args, "campaign"), getStringArg(args, "name"), getStringArg(args, "item"), getIntArg(args, "quantity"), unitPrice)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleLootDistribute handles loot_distribute.
func (h *ContentHandlers) HandleLootDistribute() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		coins := domain.Currency{
			CP: getIntArg(args, "cp"), SP: getIntArg(args, "sp"), EP: getIntArg(args, "ep"),
			GP: getIntArg(args, "gp"), PP: getIntArg(args, "pp"),
		}
		items := []services.LootItem{}
		for _, raw := range getArrayArg(args, "items") {
			switch v := raw.(type) {
			case string:
				if strings.TrimSpace(v) != "" {
					items = append(items, services.LootItem{Name: v, Qty: 1})
				}
			case map[string]any:
				items = append(items, services.LootItem{
					Name: getStringArg(v, "name"), Qty: getIntArg(v, "quantity"),
					Type: getStringArg(v, "type"), Description: getStringArg(v, "description"),
				})
			}
		}
		res, err := h.equip.DistributeLoot(getStringArg(args, "campaign"), coins, items, getStringSliceArg(args, "recipients"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleFeatLookup handles feat_lookup.
func (h *ContentHandlers) HandleFeatLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		limit := getIntArg(args, "limit")
		if limit <= 0 {
			limit = 20
		}
		feats := rules5e.SearchFeats(getStringArg(args, "query"), limit)
		return playJSON(map[string]any{"count": len(feats), "feats": feats}), nil
	}
}
