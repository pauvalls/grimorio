package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/rules5e"
	"github.com/pauvalls/grimorio/internal/services"
)

// SpellHandlers exposes cast_spell.
type SpellHandlers struct {
	svc *services.SpellService
	hb  *services.HomebrewService
}

// NewSpellHandlers creates the spell handlers.
func NewSpellHandlers(svc *services.SpellService, hb *services.HomebrewService) *SpellHandlers {
	return &SpellHandlers{svc: svc, hb: hb}
}

func (h *SpellHandlers) lookupSpell(campaign, name string) (*rules5e.SRDSpell, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("spell is required")
	}
	if campaign != "" && h.hb != nil {
		if list, err := h.hb.SearchHomebrewSpells(campaign, name, "", -1, 50); err == nil {
			for _, sp := range list {
				if strings.EqualFold(sp.Name, name) {
					return &rules5e.SRDSpell{
						Name: sp.Name, Level: sp.Level, School: sp.School, Classes: sp.Classes,
						CastingTime: sp.CastingTime, Range: sp.Range, Components: sp.Components,
						Duration: sp.Duration, Concentration: sp.Concentration,
						Description: sp.Description, HigherLevel: sp.HigherLevel,
					}, nil
				}
			}
		}
	}
	if sp, ok := rules5e.SpellByName(name); ok {
		return &sp, nil
	}
	// Fuzzy fallback: exact enough match from search.
	if hits := rules5e.SearchSpells(name, "", -1, 3); len(hits) > 0 && strings.EqualFold(hits[0].Name, name) {
		return &hits[0], nil
	}
	return nil, fmt.Errorf("spell %q not found in SRD or campaign homebrew", name)
}

// HandleCastSpell handles cast_spell.
func (h *SpellHandlers) HandleCastSpell() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		caster := getStringArg(args, "caster")
		spellName := getStringArg(args, "spell")
		if campaign == "" || caster == "" || spellName == "" {
			return mcp.NewToolResultError("campaign, caster and spell are required"), nil
		}
		spell, err := h.lookupSpell(campaign, spellName)
		if err != nil {
			return playErr(err)
		}
		targets := getStringSliceArg(args, "targets")
		if t := getStringArg(args, "target"); t != "" {
			targets = append(targets, t)
		}
		slotLevel := 0
		if _, has := args["slot_level"]; has {
			slotLevel = getIntArg(args, "slot_level")
		}
		apply := true
		if v, present := args["apply"]; present {
			if b, ok := v.(bool); ok {
				apply = b
			}
		}
		opts := services.CastSpellOptions{
			Campaign: campaign, Caster: caster, SpellName: spell.Name, Spell: spell,
			SlotLevel: slotLevel, Targets: targets, AC: getIntArg(args, "ac"),
			Pact: getBoolArg(args, "pact"), Advantage: getBoolArg(args, "advantage"),
			Disadvantage: getBoolArg(args, "disadvantage"), Inspiration: getBoolArg(args, "inspiration"),
			Apply: apply, Visibility: getStringArg(args, "visibility"),
			SaveModifier: getIntArg(args, "save_modifier"),
			Ritual:       getBoolArg(args, "ritual"), HasMaterial: getBoolArg(args, "has_material"),
		}
		if m, ok := args["target_save_modifiers"].(map[string]any); ok {
			opts.TargetSaveModifiers = map[string]int{}
			for k, v := range m {
				if f, ok := v.(float64); ok {
					opts.TargetSaveModifiers[k] = int(f)
				}
			}
		}
		res, err := h.svc.Cast(opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
