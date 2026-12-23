package services

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// EquipmentService implements the SRD item catalog, shop transactions and
// party loot distribution on top of the character sheet service.
type EquipmentService struct {
	sheets *SheetService
	store  *play.Store
}

// NewEquipmentService creates the equipment/economy service.
func NewEquipmentService(sheets *SheetService, store *play.Store) *EquipmentService {
	return &EquipmentService{sheets: sheets, store: store}
}

// LootItem describes an item in a loot distribution.
type LootItem struct {
	Name        string
	Qty         int
	Type        string
	Description string
	Weight      float64
}

func parseWeightString(w string) float64 {
	w = strings.ToLower(strings.TrimSpace(w))
	if w == "" {
		return 0
	}
	fields := strings.Fields(w)
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	if len(fields) > 1 && strings.HasPrefix(fields[1], "lb") {
		return v
	}
	return v
}

func itemTypeForCatalog(e rules5e.SRDItemEntry) string {
	switch e.Kind {
	case "weapon":
		return "weapon"
	case "armor":
		return "armor"
	default:
		lower := strings.ToLower(e.Category)
		if strings.Contains(lower, "potion") || strings.Contains(lower, "scroll") {
			return "consumable"
		}
		return "misc"
	}
}

// ItemLookup returns SRD catalog entries with suggested prices.
func (s *EquipmentService) ItemLookup(query, kind, rarity string, limit int) []map[string]any {
	results := rules5e.SearchItems(query, kind, rarity, limit)
	out := make([]map[string]any, 0, len(results))
	for _, e := range results {
		out = append(out, map[string]any{
			"name": e.Name, "kind": e.Kind, "category": e.Category, "rarity": e.Rarity,
			"requires_attunement": e.RequiresAttunement, "description": e.Description,
			"damage_dice": e.DamageDice, "damage_type": e.DamageType, "ac_string": e.ACString,
			"cost": e.Cost, "weight": e.Weight, "properties": e.Properties,
			"price_gp": rules5e.ItemPriceGP(e),
		})
	}
	return out
}

// Buy purchases an item from the SRD catalog, deducting gold (with coin
// conversion) and adding it to the character's inventory.
func (s *EquipmentService) Buy(campaign, name, item string, qty int) (map[string]any, error) {
	if campaign == "" || name == "" || strings.TrimSpace(item) == "" {
		return nil, fmt.Errorf("campaign, name and item are required")
	}
	if qty <= 0 {
		qty = 1
	}
	entry, ok := rules5e.FindItem(item)
	if !ok {
		return nil, fmt.Errorf("item %q not found in the SRD catalog", item)
	}
	total := rules5e.ItemPriceGP(entry) * float64(qty)
	if total > 0 {
		if _, err := s.sheets.SpendGold(campaign, name, total); err != nil {
			return nil, err
		}
	}
	ch, err := s.sheets.InventoryAdd(campaign, name, entry.Name, qty, itemTypeForCatalog(entry), entry.Description, parseWeightString(entry.Weight))
	if err != nil {
		return nil, err
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "purchase", Actor: name, Text: fmt.Sprintf("%s bought %d x %s for %.2f gp", name, qty, entry.Name, total), Data: map[string]any{"item": entry.Name, "qty": qty, "total_gp": total}, Visibility: play.VisibilityPlayer, Refs: []string{name, entry.Name}})
	}
	return map[string]any{"item": entry, "qty": qty, "total_gp": total, "character": ch}, nil
}

// Sell removes items from a character and adds half the catalog price (or
// unit_price when supplied) as gold.
func (s *EquipmentService) Sell(campaign, name, item string, qty int, unitPrice float64) (map[string]any, error) {
	if campaign == "" || name == "" || strings.TrimSpace(item) == "" {
		return nil, fmt.Errorf("campaign, name and item are required")
	}
	if qty <= 0 {
		qty = 1
	}
	price := unitPrice
	if price <= 0 {
		if entry, ok := rules5e.FindItem(item); ok {
			price = rules5e.ItemPriceGP(entry) * 0.5
		}
	}
	if price <= 0 {
		return nil, fmt.Errorf("unknown price for %q; pass unit_price", item)
	}
	if _, err := s.sheets.InventoryRemove(campaign, name, item, qty); err != nil {
		return nil, err
	}
	total := price * float64(qty)
	ch, err := s.sheets.ReceiveGold(campaign, name, total)
	if err != nil {
		return nil, err
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "sale", Actor: name, Text: fmt.Sprintf("%s sold %d x %s for %.2f gp", name, qty, item, total), Data: map[string]any{"item": item, "qty": qty, "total_gp": total}, Visibility: play.VisibilityPlayer, Refs: []string{name, item}})
	}
	return map[string]any{"item": item, "qty": qty, "total_gp": total, "character": ch}, nil
}

// DistributeLoot splits coins and items among the recipients (or the whole
// party when recipients is empty). Items are assigned round-robin.
func (s *EquipmentService) DistributeLoot(campaign string, coins domain.Currency, items []LootItem, recipients []string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	chars, err := s.sheets.List(campaign)
	if err != nil {
		return nil, err
	}
	valid := map[string]bool{}
	for _, c := range chars {
		valid[strings.ToLower(c.Name)] = true
	}
	names := []string{}
	for _, r := range recipients {
		if valid[strings.ToLower(r)] {
			names = append(names, r)
		}
	}
	if len(names) == 0 {
		for _, c := range chars {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no recipients found for campaign %s", campaign)
	}
	// Coins: split each denomination evenly, remainder to the first recipient.
	share := domain.Currency{}
	rem := domain.Currency{}
	split := func(total int) (int, int) { return total / len(names), total % len(names) }
	share.CP, rem.CP = split(coins.CP)
	share.SP, rem.SP = split(coins.SP)
	share.EP, rem.EP = split(coins.EP)
	share.GP, rem.GP = split(coins.GP)
	share.PP, rem.PP = split(coins.PP)
	perRecipient := map[string]map[string]any{}
	for i, r := range names {
		delta := share
		if i == 0 {
			delta.CP += rem.CP
			delta.SP += rem.SP
			delta.EP += rem.EP
			delta.GP += rem.GP
			delta.PP += rem.PP
		}
		if _, err := s.sheets.CurrencyApply(campaign, r, delta); err != nil {
			return nil, fmt.Errorf("currency to %s: %w", r, err)
		}
		perRecipient[r] = map[string]any{"currency": delta, "items": []string{}}
	}
	for i, it := range items {
		if strings.TrimSpace(it.Name) == "" {
			continue
		}
		if it.Qty <= 0 {
			it.Qty = 1
		}
		rec := names[i%len(names)]
		if _, err := s.sheets.InventoryAdd(campaign, rec, it.Name, it.Qty, it.Type, it.Description, it.Weight); err != nil {
			return nil, fmt.Errorf("item %s to %s: %w", it.Name, rec, err)
		}
		entry := perRecipient[rec]
		list, _ := entry["items"].([]string)
		entry["items"] = append(list, fmt.Sprintf("%dx %s", it.Qty, it.Name))
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "loot_distributed", Text: fmt.Sprintf("Loot distributed among %s", strings.Join(names, ", ")), Data: map[string]any{"coins": coins, "items": len(items), "recipients": names}, Visibility: play.VisibilityPlayer, Refs: names})
	}
	return map[string]any{"campaign": campaign, "recipients": names, "per_recipient": perRecipient}, nil
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
