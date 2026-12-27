package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/rules5e"
	"github.com/pauvalls/grimorio/internal/services"
)

// HomebrewHandlers exposes complete SRD class/spell lookup and homebrew
// generation tools.
type HomebrewHandlers struct {
	hb    *services.HomebrewService
	rules *services.RulesService
}

// NewHomebrewHandlers creates the handlers.
func NewHomebrewHandlers(hb *services.HomebrewService, rules *services.RulesService) *HomebrewHandlers {
	return &HomebrewHandlers{hb: hb, rules: rules}
}

// HandleSpellLookup handles spell_lookup.
func (h *HomebrewHandlers) HandleSpellLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		query := getStringArg(args, "query")
		class := getStringArg(args, "class")
		level := -1
		if _, has := args["level"]; has {
			level = getIntArg(args, "level")
		}
		if name := getStringArg(args, "name"); name != "" {
			query = name
		}
		limit := getIntArg(args, "limit")
		if limit <= 0 {
			limit = 10
		}
		out := map[string]any{"query": query, "class": class, "level": level}
		srd := rules5e.SearchSpells(query, class, level, limit)
		out["srd"] = srd
		hbSpells, err := h.hb.SearchHomebrewSpells(campaign, query, class, level, limit)
		if err != nil {
			return playErr(err)
		}
		out["homebrew"] = hbSpells
		out["count"] = len(srd) + len(hbSpells)
		return playJSON(out), nil
	}
}

// HandleClassInfo handles class_info.
func (h *HomebrewHandlers) HandleClassInfo() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		class := getStringArg(args, "class")
		if class == "" {
			srd := rules5e.AllClasses()
			rows := make([]map[string]any, 0, len(srd))
			for _, c := range srd {
				rows = append(rows, map[string]any{
					"name": c.Name, "english_name": c.EnglishName, "hit_die": c.HitDie,
					"subclass_name": c.SubclassName, "spellcasting_ability": c.SpellcastingAbility,
				})
			}
			homebrew := []any{}
			if campaign != "" {
				if list, err := h.hb.ListHomebrew(campaign); err == nil {
					if classes, ok := list["classes"].([]services.HomebrewClass); ok {
						for _, hc := range classes {
							homebrew = append(homebrew, map[string]any{
								"name": hc.Name, "english_name": hc.EnglishName, "hit_die": hc.HitDie,
								"role": hc.Role, "theme": hc.Theme, "magic": hc.Magic,
							})
						}
					}
				}
			}
			return playJSON(map[string]any{"srd_classes": rows, "homebrew_classes": homebrew, "count": len(rows) + len(homebrew)}), nil
		}
		if campaign != "" {
			if hc, err := h.hb.GetClass(campaign, class); err == nil {
				return playJSON(map[string]any{"source": "homebrew", "class": hc}), nil
			}
		}
		details, err := rules5e.ClassDetails(class)
		if err != nil {
			return playErr(err)
		}
		features := []map[string]any{}
		for lvl := 1; lvl <= 20; lvl++ {
			defs := rules5e.FeaturesForLevel(details.Name, lvl)
			if len(defs) == 0 {
				continue
			}
			names := make([]string, 0, len(defs))
			for _, f := range defs {
				names = append(names, f.Name)
			}
			features = append(features, map[string]any{"level": lvl, "features": names})
		}
		return playJSON(map[string]any{"source": "srd", "class": details, "features_by_level": features, "total_spells": len(rules5e.SpellList(details.Name))}), nil
	}
}

// HandleGenerateSpell handles generate_spell.
func (h *HomebrewHandlers) HandleGenerateSpell() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		level := 1
		if _, has := args["level"]; has {
			level = getIntArg(args, "level")
		}
		opts := services.SpellGenOptions{
			Name:            getStringArg(args, "name"),
			Level:           level,
			School:          getStringArg(args, "school"),
			Theme:           getStringArg(args, "theme"),
			DamageType:      getStringArg(args, "damage_type"),
			MultipleTargets: getBoolArg(args, "multiple_targets"),
			Classes:         getStringSliceArg(args, "classes"),
		}
		spell, err := h.hb.GenerateSpell(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(spell), nil
	}
}

// HandleGenerateClass handles generate_class.
func (h *HomebrewHandlers) HandleGenerateClass() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.ClassGenOptions{
			Name:          getStringArg(args, "name"),
			Concept:       getStringArg(args, "concept"),
			Role:          getStringArg(args, "role"),
			Magic:         getStringArg(args, "magic"),
			Theme:         getStringArg(args, "theme"),
			SubclassName:  getStringArg(args, "subclass"),
			TemplateClass: getStringArg(args, "template_class"),
			HitDie:        getIntArg(args, "hit_die"),
		}
		class, err := h.hb.GenerateClass(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(class), nil
	}
}

// HandleGenerateCreature handles generate_creature.
func (h *HomebrewHandlers) HandleGenerateCreature() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		cr := getFloatArg(args, "cr")
		if cr == 0 {
			cr = getFloatArg(args, "challenge_rating")
		}
		opts := services.CreatureGenOptions{
			Name:       getStringArg(args, "name"),
			Type:       getStringArg(args, "type"),
			Size:       getStringArg(args, "size"),
			Theme:      getStringArg(args, "theme"),
			Concept:    getStringArg(args, "concept"),
			DamageType: getStringArg(args, "damage_type"),
			CR:         cr,
		}
		creature, err := h.hb.GenerateCreature(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(creature), nil
	}
}

// HandleGenerateWeapon handles generate_weapon.
func (h *HomebrewHandlers) HandleGenerateWeapon() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.WeaponGenOptions{
			Name:       getStringArg(args, "name"),
			Category:   getStringArg(args, "category"),
			Kind:       getStringArg(args, "kind"),
			DamageDice: getStringArg(args, "damage_dice"),
			DamageType: getStringArg(args, "damage_type"),
			Theme:      getStringArg(args, "theme"),
			Properties: getStringSliceArg(args, "properties"),
			Mastery:    getStringArg(args, "mastery"),
		}
		weapon, err := h.hb.GenerateWeapon(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(weapon), nil
	}
}

// HandleGenerateBackground handles generate_background.
func (h *HomebrewHandlers) HandleGenerateBackground() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.BackgroundGenOptions{
			Name:    getStringArg(args, "name"),
			Concept: getStringArg(args, "concept"),
			Theme:   getStringArg(args, "theme"),
			Skills:  getStringSliceArg(args, "skills"),
			Tool:    getStringArg(args, "tool"),
		}
		bg, err := h.hb.GenerateBackground(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(bg), nil
	}
}

// HandleGenerateArmor handles generate_armor.
func (h *HomebrewHandlers) HandleGenerateArmor() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.ArmorGenOptions{
			Name:     getStringArg(args, "name"),
			Category: getStringArg(args, "category"),
			Theme:    getStringArg(args, "theme"),
			Concept:  getStringArg(args, "concept"),
			BaseAC:   getIntArg(args, "base_ac"),
		}
		armor, err := h.hb.GenerateArmor(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(armor), nil
	}
}

// HandleGenerateMagicItem handles generate_item.
func (h *HomebrewHandlers) HandleGenerateMagicItem() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.MagicItemGenOptions{
			Name:    getStringArg(args, "name"),
			Kind:    getStringArg(args, "kind"),
			Rarity:  getStringArg(args, "rarity"),
			Theme:   getStringArg(args, "theme"),
			Concept: getStringArg(args, "concept"),
			Effect:  getStringArg(args, "effect"),
		}
		if v, has := args["requires_attunement"]; has {
			if b, ok := v.(bool); ok {
				opts.RequiresAttunement = &b
			}
		}
		item, err := h.hb.GenerateMagicItem(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(item), nil
	}
}

// HandleGenerateFeat handles generate_feat.
func (h *HomebrewHandlers) HandleGenerateFeat() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		opts := services.FeatGenOptions{
			Name:            getStringArg(args, "name"),
			Category:        getStringArg(args, "category"),
			Theme:           getStringArg(args, "theme"),
			Concept:         getStringArg(args, "concept"),
			Prerequisite:    getStringArg(args, "prerequisite"),
			AbilityIncrease: getStringArg(args, "ability_increase"),
		}
		feat, err := h.hb.GenerateFeat(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(feat), nil
	}
}

// HandleGenerateHomebrewPack handles generate_homebrew_pack: automatically
// creates an original SRD-legal homebrew pack scaled by level and tone.
func (h *HomebrewHandlers) HandleGenerateHomebrewPack() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		counts := map[string]int{}
		for _, key := range []string{"backgrounds", "items", "armor", "weapons", "feats", "spells", "creatures"} {
			if _, has := args[key]; has {
				counts[key] = getIntArg(args, key)
			}
		}
		opts := services.HomebrewPackOptions{
			Level:  getIntArg(args, "level"),
			Tone:   getStringArg(args, "tone"),
			Theme:  getStringArg(args, "theme"),
			Counts: counts,
		}
		result, err := h.hb.GeneratePack(campaign, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(result), nil
	}
}

// HandleHomebrewList handles homebrew_list.
func (h *HomebrewHandlers) HandleHomebrewList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.hb.ListHomebrew(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleHomebrewValidate handles homebrew_validate.
func (h *HomebrewHandlers) HandleHomebrewValidate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.hb.Validate(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
