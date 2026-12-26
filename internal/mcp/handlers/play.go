package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
	"github.com/pauvalls/grimorio/internal/services"
)

// PlayHandlers exposes the live-play MCP tools: dice, character sheet
// maintenance, live state/journal, combat, lore/NPC management and the DM
// expression profile.
type PlayHandlers struct {
	sheets     *services.SheetService
	combat     *services.CombatService
	lore       *services.LoreService
	profile    *services.ProfileService
	store      *play.Store
	roller     *dice.Roller
	knowledge  *services.KnowledgeService
	continuity *services.ContinuityService
	monsterLib *services.MonsterLibrary
}

// SetKnowledgeService wires NPC knowledge/dialogue integration into play tools.
func (h *PlayHandlers) SetKnowledgeService(k *services.KnowledgeService) { h.knowledge = k }

// SetContinuityService wires scene_brief/scene_check integration into play tools.
func (h *PlayHandlers) SetContinuityService(c *services.ContinuityService) { h.continuity = c }

// SetMonsterLibrary wires the bestiary/monster library into play tools and combat.
func (h *PlayHandlers) SetMonsterLibrary(lib *services.MonsterLibrary) {
	h.monsterLib = lib
	if h.combat != nil {
		h.combat.SetMonsterLibrary(lib)
	}
}

// NewPlayHandlers creates the play handlers.
func NewPlayHandlers(
	sheets *services.SheetService,
	combat *services.CombatService,
	lore *services.LoreService,
	profile *services.ProfileService,
	store *play.Store,
	roller *dice.Roller,
) *PlayHandlers {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &PlayHandlers{sheets: sheets, combat: combat, lore: lore, profile: profile, store: store, roller: roller}
}

func playJSON(v any) *mcp.CallToolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal result: %v", err))
	}
	return mcp.NewToolResultText(string(b))
}

func playErr(err error) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultError(err.Error()), nil
}

func playArgs(request mcp.CallToolRequest) (map[string]any, bool) {
	args, ok := request.Params.Arguments.(map[string]any)
	return args, ok
}

func getBoolArgDefault(args map[string]any, key string, def bool) bool {
	if v, ok := args[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func getStringSliceArg(args map[string]any, key string) []string {
	arr := getArrayArg(args, key)
	if arr == nil {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func scoresMap(s domain.Stats) map[string]int {
	return map[string]int{
		"str": s.STR, "dex": s.DEX, "con": s.CON, "int": s.INT, "wis": s.WIS, "cha": s.CHA,
	}
}

func (h *PlayHandlers) rollD20(mod int, adv, dis bool, seed int64, useSeed bool) (dice.Result, error) {
	roller := h.roller
	if useSeed {
		roller = dice.NewSeeded(seed)
	}
	expr := "1d20"
	if mod > 0 {
		expr = fmt.Sprintf("1d20+%d", mod)
	} else if mod < 0 {
		expr = fmt.Sprintf("1d20%d", mod)
	}
	return roller.Roll(expr, dice.Options{Advantage: adv, Disadvantage: dis})
}

func (h *PlayHandlers) journal(ev *play.Event) {
	if h.store == nil {
		return
	}
	_ = h.store.AppendEvent(ev)
}

// ---------------------------------------------------------------------------
// Dice & resolution
// ---------------------------------------------------------------------------

// HandleDiceRoll handles dice_roll.
func (h *PlayHandlers) HandleDiceRoll() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		expr := getStringArg(args, "expression")
		if expr == "" {
			expr = getStringArg(args, "notation")
		}
		if expr == "" {
			return mcp.NewToolResultError("expression is required"), nil
		}
		opts := dice.Options{Advantage: getBoolArg(args, "advantage"), Disadvantage: getBoolArg(args, "disadvantage")}
		roller := h.roller
		seed, hasSeed := args["seed"]
		if hasSeed {
			if f, ok := seed.(float64); ok {
				roller = dice.NewSeeded(int64(f))
			}
		}
		res, err := roller.Roll(expr, opts)
		if err != nil {
			return playErr(err)
		}
		campaign := getStringArg(args, "campaign")
		reason := getStringArg(args, "reason")
		visibility := getStringArg(args, "visibility")
		if visibility == "" {
			visibility = play.VisibilityDM
		}
		if campaign != "" {
			h.journal(&play.Event{
				CampaignID: campaign, Kind: "roll", Actor: getStringArg(args, "actor"),
				Text: fmt.Sprintf("%s => %d%s", res.Expression, res.Total, func() string {
					if reason != "" {
						return " (" + reason + ")"
					}
					return ""
				}()),
				Data:       map[string]any{"expression": res.Expression, "total": res.Total, "crit": res.Crit, "fumble": res.Fumble, "reason": reason, "roll_id": res.ID},
				Visibility: visibility,
			})
		}
		return playJSON(res), nil
	}
}

// HandleRollHistory handles roll_history.
func (h *PlayHandlers) HandleRollHistory() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		kind := getStringArg(args, "kind")
		if kind == "" {
			kind = "roll"
		}
		events, err := h.store.QueryEvents(campaign, play.EventFilter{
			Kind:       kind,
			Actor:      getStringArg(args, "actor"),
			Visibility: getStringArg(args, "visibility"),
			SinceSeq:   getInt64Arg(args, "since_seq"),
			Contains:   getStringArg(args, "contains"),
			Limit:      getIntArg(args, "limit"),
			SessionNum: getIntArg(args, "session_num"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "count": len(events), "events": events}), nil
	}
}

// HandleCheckResolve handles check_resolve.
func (h *PlayHandlers) HandleCheckResolve() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		actor := getStringArg(args, "actor")
		skill := strings.ToLower(getStringArg(args, "skill"))
		ability := strings.ToLower(getStringArg(args, "ability"))
		dc := getIntArg(args, "dc")
		if campaign == "" || actor == "" {
			return mcp.NewToolResultError("campaign and actor are required"), nil
		}
		if skill == "" && ability == "" {
			return mcp.NewToolResultError("skill or ability is required"), nil
		}
		if dc <= 0 {
			return mcp.NewToolResultError("dc must be positive"), nil
		}
		ch, err := h.sheets.Get(campaign, actor)
		if err != nil {
			return playErr(err)
		}
		scores := scoresMap(ch.Stats)
		pb := rules5e.ProficiencyBonus(ch.Level)
		var mod int
		label := ""
		if skill != "" {
			if _, known := rules5e.Skills[skill]; !known {
				return mcp.NewToolResultError(fmt.Sprintf("unknown skill %q", skill)), nil
			}
			prof := map[string]bool{}
			for k, v := range ch.Skills {
				prof[strings.ToLower(k)] = v
			}
			mod = rules5e.SkillModifier(skill, scores, prof, pb)
			label = "skill:" + skill
		} else {
			if _, ok := scores[ability]; !ok {
				return mcp.NewToolResultError(fmt.Sprintf("unknown ability %q", ability)), nil
			}
			mod = rules5e.Modifier(scores[ability])
			if getBoolArg(args, "proficient") {
				mod += pb
			}
			label = "ability:" + ability
		}
		seed, hasSeed := args["seed"]
		var seedVal int64
		if hasSeed {
			if f, ok := seed.(float64); ok {
				seedVal = int64(f)
			}
		}
		adv := getBoolArg(args, "advantage")
		dis := getBoolArg(args, "disadvantage")
		condEff := services.EffectsFromCharacter(ch)
		condNotes := condEff.Notes()
		if len(condEff.CheckDis) > 0 {
			dis = true
		}
		inspUsed := false
		if getBoolArg(args, "inspiration") {
			if _, err := h.sheets.ConsumeInspiration(campaign, actor); err != nil {
				return playErr(err)
			}
			inspUsed = true
			if dis {
				dis = false
			} else {
				adv = true
			}
		}
		if adv && dis {
			adv, dis = false, false
		}
		res, err := h.rollD20(mod, adv, dis, seedVal, hasSeed)
		if err != nil {
			return playErr(err)
		}
		visibility := getStringArg(args, "visibility")
		if visibility == "" {
			visibility = play.VisibilityDM
		}
		h.journal(&play.Event{
			CampaignID: campaign, Kind: "roll", Actor: actor,
			Text:       fmt.Sprintf("%s %s check: %d vs DC %d (%s)", actor, label, res.Total, dc, successWord(res.Total >= dc)),
			Data:       map[string]any{"check": label, "total": res.Total, "dc": dc, "success": res.Total >= dc, "crit": res.Crit, "fumble": res.Fumble, "modifier": mod, "inspiration": inspUsed},
			Visibility: visibility, Refs: []string{actor},
		})
		return playJSON(map[string]any{
			"actor": actor, "check": label, "modifier": mod, "dc": dc,
			"total": res.Total, "success": res.Total >= dc, "crit": res.Crit, "fumble": res.Fumble,
			"inspiration_used": inspUsed, "advantage": adv, "disadvantage": dis,
			"condition_effects": condNotes, "roll": res,
		}), nil
	}
}

func successWord(ok bool) string {
	if ok {
		return "success"
	}
	return "failure"
}

var leadingDiceRe = regexp.MustCompile(`^(\d*)d`)

func doubleDiceExpr(expr string) string {
	m := leadingDiceRe.FindStringSubmatch(expr)
	if m == nil {
		return expr
	}
	count := 1
	if m[1] != "" {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			count = n
		}
	}
	return strings.Replace(expr, m[0], fmt.Sprintf("%dd", count*2), 1)
}

// HandleAttackResolve handles attack_resolve.
func (h *PlayHandlers) HandleAttackResolve() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		attacker := getStringArg(args, "attacker")
		target := getStringArg(args, "target")
		if campaign == "" || attacker == "" || target == "" {
			return mcp.NewToolResultError("campaign, attacker and target are required"), nil
		}
		ch, err := h.sheets.Get(campaign, attacker)
		if err != nil {
			return playErr(err)
		}
		scores := scoresMap(ch.Stats)
		ability := strings.ToLower(getStringArg(args, "ability"))
		if ability == "" {
			ability = "str"
			if scores["dex"] > scores["str"] {
				ability = "dex"
			}
		}
		if _, known := scores[ability]; !known {
			return mcp.NewToolResultError(fmt.Sprintf("unknown ability %q", ability)), nil
		}
		abilityMod := rules5e.Modifier(scores[ability])
		pb := rules5e.ProficiencyBonus(ch.Level)
		attackBonus := abilityMod + pb
		ac := getIntArg(args, "ac")
		if ac <= 0 {
			if st, err := h.store.LoadState(campaign); err == nil && st.Combat != nil && st.Combat.Active {
				for _, cb := range st.Combat.Combatants {
					if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
						ac = cb.AC
						break
					}
				}
			}
		}
		if ac <= 0 {
			if targetChar, terr := h.sheets.Get(campaign, target); terr == nil {
				ac = targetChar.AC
			}
		}
		if ac <= 0 {
			return mcp.NewToolResultError("target AC unknown: pass ac explicitly"), nil
		}
		seed, hasSeed := args["seed"]
		var seedVal int64
		if hasSeed {
			if f, ok := seed.(float64); ok {
				seedVal = int64(f)
			}
		}
		cover := strings.ToLower(strings.TrimSpace(getStringArg(args, "cover")))
		switch cover {
		case "", "none":
		case "half":
			ac += 2
		case "three_quarters", "three-quarters":
			ac += 5
		case "total":
		default:
			return mcp.NewToolResultError("cover must be none, half, three_quarters or total"), nil
		}
		flanking := getBoolArg(args, "flanking")
		adv := getBoolArg(args, "advantage") || flanking
		dis := getBoolArg(args, "disadvantage")
		attackerEff := services.EffectsFromCharacter(ch)
		targetEff := h.targetConditionEffects(campaign, target)
		condNotes := append(attackerEff.Notes(), targetEff.Notes()...)
		if len(attackerEff.AttackAdv) > 0 || len(targetEff.IncomingAttackAdv) > 0 {
			adv = true
		}
		if len(attackerEff.AttackDis) > 0 || len(targetEff.IncomingAttackDis) > 0 {
			dis = true
		}
		inspUsed := false
		if getBoolArg(args, "inspiration") {
			if _, err := h.sheets.ConsumeInspiration(campaign, attacker); err != nil {
				return playErr(err)
			}
			inspUsed = true
			if dis {
				dis = false
			} else {
				adv = true
			}
		}
		if adv && dis {
			adv, dis = false, false
		}
		res, err := h.rollD20(attackBonus, adv, dis, seedVal, hasSeed)
		if err != nil {
			return playErr(err)
		}
		hit := res.Crit || (!res.Fumble && res.Total >= ac)
		if cover == "total" {
			hit = false
		}
		crit := res.Crit
		if hit && getBoolArg(args, "melee") && len(targetEff.AutoCritMelee) > 0 {
			crit = true
		}
		out := map[string]any{
			"attacker": attacker, "target": target, "ac": ac, "attack_bonus": attackBonus,
			"total": res.Total, "hit": hit, "crit": crit, "fumble": res.Fumble, "roll": res,
			"inspiration_used": inspUsed, "advantage": adv, "disadvantage": dis,
			"cover": cover, "flanking": flanking,
			"condition_effects": condNotes,
		}
		if hit {
			expr := getStringArg(args, "damage_expr")
			if expr == "" {
				if abilityMod >= 0 {
					expr = fmt.Sprintf("1d8+%d", abilityMod)
				} else {
					expr = fmt.Sprintf("1d8%d", abilityMod)
				}
			}
			if crit {
				expr = doubleDiceExpr(expr)
			}
			damageRoller := h.roller
			if hasSeed {
				damageRoller = dice.NewSeeded(seedVal + 1)
			}
			dmg, derr := damageRoller.Roll(expr, dice.Options{})
			if derr != nil {
				return playErr(derr)
			}
			out["damage_expr"] = expr
			out["damage"] = dmg.Total
			out["damage_roll"] = dmg
			if getBoolArg(args, "apply") {
				damageType := getStringArg(args, "damage_type")
				if _, notes, err := h.combat.Damage(campaign, target, dmg.Total, services.CombatDamageOptions{DamageType: damageType, ResolveConcentration: getBoolArg(args, "resolve_concentration")}); err == nil {
					out["applied"] = true
					out["notes"] = notes
				} else {
					out["apply_error"] = err.Error()
				}
			}
		}
		visibility := getStringArg(args, "visibility")
		if visibility == "" {
			visibility = play.VisibilityPlayer
		}
		h.journal(&play.Event{
			CampaignID: campaign, Kind: "roll", Actor: attacker,
			Text:       fmt.Sprintf("%s attacks %s: %d vs AC %d (%s)", attacker, target, res.Total, ac, map[bool]string{true: "hit", false: "miss"}[hit]),
			Data:       map[string]any{"attacker": attacker, "target": target, "total": res.Total, "ac": ac, "hit": hit, "crit": crit, "damage": out["damage"], "condition_effects": condNotes},
			Visibility: visibility, Refs: []string{attacker, target},
		})
		return playJSON(out), nil
	}
}

// HandleSaveResolve handles save_resolve.
func (h *PlayHandlers) HandleSaveResolve() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		ability := strings.ToLower(getStringArg(args, "ability"))
		dc := getIntArg(args, "dc")
		targets := getStringSliceArg(args, "targets")
		if t := getStringArg(args, "target"); t != "" {
			targets = append(targets, t)
		}
		if campaign == "" || ability == "" || dc <= 0 || len(targets) == 0 {
			return mcp.NewToolResultError("campaign, ability, dc and targets are required"), nil
		}
		results := make([]map[string]any, 0, len(targets))
		adv := getBoolArg(args, "advantage")
		dis := getBoolArg(args, "disadvantage")
		wantInsp := getBoolArg(args, "inspiration")
		seed, hasSeed := args["seed"]
		var seedVal int64
		if hasSeed {
			if f, ok := seed.(float64); ok {
				seedVal = int64(f)
			}
		}
		for i, target := range targets {
			ch, err := h.sheets.Get(campaign, target)
			if err != nil {
				results = append(results, map[string]any{"target": target, "error": err.Error()})
				continue
			}
			scores := scoresMap(ch.Stats)
			if _, known := scores[ability]; !known {
				results = append(results, map[string]any{"target": target, "error": "unknown ability"})
				continue
			}
			mod := rules5e.SaveModifier(ability, scores, ch.SavingThrows, rules5e.ProficiencyBonus(ch.Level))
			condEff := services.EffectsFromCharacter(ch)
			condNotes := condEff.Notes()
			if condEff.SaveAutoFail(ability) {
				results = append(results, map[string]any{
					"target": target, "modifier": mod, "total": 0, "auto_fail": true,
					"success": false, "condition_effects": condNotes,
				})
				continue
			}
			tAdv, tDis := adv, dis
			if condEff.SaveHasDisadvantage(ability) {
				tDis = true
			}
			inspUsed := false
			if wantInsp {
				if _, ierr := h.sheets.ConsumeInspiration(campaign, target); ierr == nil {
					inspUsed = true
					if tDis {
						tDis = false
					} else {
						tAdv = true
					}
				}
			}
			if tAdv && tDis {
				tAdv, tDis = false, false
			}
			res, rerr := h.rollD20(mod, tAdv, tDis, seedVal+int64(i), hasSeed)
			if rerr != nil {
				results = append(results, map[string]any{"target": target, "error": rerr.Error()})
				continue
			}
			results = append(results, map[string]any{
				"target": target, "modifier": mod, "total": res.Total,
				"success": res.Total >= dc, "crit": res.Crit, "fumble": res.Fumble,
				"inspiration_used": inspUsed, "advantage": tAdv, "disadvantage": tDis,
				"condition_effects": condNotes,
			})
		}
		visibility := getStringArg(args, "visibility")
		if visibility == "" {
			visibility = play.VisibilityDM
		}
		h.journal(&play.Event{
			CampaignID: campaign, Kind: "roll", Text: fmt.Sprintf("Save %s DC %d for %v", ability, dc, targets),
			Data: map[string]any{"ability": ability, "dc": dc, "results": results}, Visibility: visibility, Refs: targets,
		})
		return playJSON(map[string]any{"campaign": campaign, "ability": ability, "dc": dc, "results": results}), nil
	}
}

// ---------------------------------------------------------------------------
// Live state & journal
// ---------------------------------------------------------------------------

// HandleLiveStateGet handles live_state_get.
func (h *PlayHandlers) HandleLiveStateGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		st, err := h.store.LoadState(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(st), nil
	}
}

// HandleLiveStatePatch handles live_state_patch.
func (h *PlayHandlers) HandleLiveStatePatch() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		st, err := h.store.UpdateState(campaign, func(st *play.LiveState) error {
			if v, ok := args["session_num"]; ok {
				if n := getIntArg(map[string]any{"v": v}, "v"); n >= 0 {
					st.SessionNum = n
				}
			}
			if v := getStringArg(args, "scene_id"); v != "" {
				st.Scene.ID = v
			}
			if v := getStringArg(args, "location"); v != "" {
				st.Scene.Location = v
			}
			if v := getStringArg(args, "time"); v != "" {
				st.Scene.Time = v
			}
			if v := getStringArg(args, "lighting"); v != "" {
				st.Scene.Lighting = v
			}
			if v := getStringArg(args, "goal"); v != "" {
				st.Scene.Goal = v
			}
			if v := getStringArg(args, "focus"); v != "" {
				st.Focus = v
			}
			if v := strings.ToLower(strings.TrimSpace(getStringArg(args, "game_mode"))); v != "" {
				if v != "tactical" && v != "narrative" {
					return fmt.Errorf("game_mode must be tactical or narrative")
				}
				st.GameMode = v
			}
			if name := getStringArg(args, "clock_name"); name != "" {
				val := getIntArg(args, "clock_value")
				max := getIntArg(args, "clock_max")
				if max <= 0 {
					max = 6
				}
				found := false
				for i := range st.Clocks {
					if strings.EqualFold(st.Clocks[i].Name, name) {
						st.Clocks[i].Value = val
						st.Clocks[i].Max = max
						found = true
						break
					}
				}
				if !found {
					st.Clocks = append(st.Clocks, play.Clock{Name: name, Value: val, Max: max})
				}
			}
			return nil
		})
		if err != nil {
			return playErr(err)
		}
		h.journal(&play.Event{CampaignID: campaign, Kind: "state_patch", Text: "live state updated"})
		return playJSON(st), nil
	}
}

// HandleJournalAppend handles journal_append.
func (h *PlayHandlers) HandleJournalAppend() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		kind := getStringArg(args, "kind")
		if campaign == "" || kind == "" {
			return mcp.NewToolResultError("campaign and kind are required"), nil
		}
		visibility := getStringArg(args, "visibility")
		if visibility == "" {
			visibility = play.VisibilityDM
		}
		ev := &play.Event{
			CampaignID: campaign, Kind: kind, Actor: getStringArg(args, "actor"),
			Text: getStringArg(args, "text"), Visibility: visibility,
			SessionNum: getIntArg(args, "session_num"), Refs: getStringSliceArg(args, "refs"),
		}
		if data, ok := args["data"].(map[string]any); ok {
			ev.Data = data
		}
		kindLower := strings.ToLower(strings.TrimSpace(kind))
		// Integrate scene_check in the scene/save flow.
		if h.continuity != nil && (kindLower == "scene" || kindLower == "narration" || kindLower == "scene_narration") && strings.TrimSpace(ev.Text) != "" {
			check, cerr := h.continuity.SceneCheck(campaign, ev.Text)
			if cerr == nil {
				if valid, ok := check["valid"].(bool); ok && !valid {
					return playJSON(map[string]any{
						"saved": false, "error": "scene_check_failed",
						"scene_check": check,
					}), nil
				}
				if ev.Data == nil {
					ev.Data = map[string]any{}
				}
				ev.Data["scene_check"] = check
			}
		}
		// Integrate NPC dialogue validation in the scene/save flow.
		npc := getStringArg(args, "npc")
		if h.knowledge != nil && npc != "" {
			if kindLower == "dialogue" || kindLower == "npc_dialogue" || kindLower == "roleplay" {
				check, cerr := h.knowledge.DialogueCheck(campaign, npc, ev.Text)
				if cerr == nil {
					if valid, ok := check["valid"].(bool); ok && !valid {
						return playJSON(map[string]any{
							"saved": false, "error": "npc_dialogue_check_failed",
							"npc": npc, "dialogue_check": check,
						}), nil
					}
					if ev.Data == nil {
						ev.Data = map[string]any{}
					}
					ev.Data["dialogue_check"] = check
					ev.Data["npc"] = npc
				}
			}
		}
		if err := h.store.AppendEvent(ev); err != nil {
			return playErr(err)
		}
		if h.knowledge != nil {
			_, _ = h.knowledge.OnJournalEvent(campaign, kind, ev.Text, ev.Refs)
		}
		return playJSON(ev), nil
	}
}

// HandleJournalQuery handles journal_query.
func (h *PlayHandlers) HandleJournalQuery() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		events, err := h.store.QueryEvents(campaign, play.EventFilter{
			Kind: getStringArg(args, "kind"), Actor: getStringArg(args, "actor"),
			Visibility: getStringArg(args, "visibility"), SinceSeq: getInt64Arg(args, "since_seq"),
			Contains: getStringArg(args, "contains"), Limit: getIntArg(args, "limit"),
			SessionNum: getIntArg(args, "session_num"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "count": len(events), "events": events}), nil
	}
}

// ---------------------------------------------------------------------------
// Character sheet maintenance
// ---------------------------------------------------------------------------

// HandleSheetGet handles sheet_get.
func (h *PlayHandlers) HandleSheetGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		ch, err := h.sheets.Get(campaign, name)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "issues": h.sheets.Validate(ch)}), nil
	}
}

// HandleSheetList handles sheet_list.
func (h *PlayHandlers) HandleSheetList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		party, err := h.sheets.PartyStatus(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "party": party}), nil
	}
}

// HandleSheetValidate handles sheet_validate.
func (h *PlayHandlers) HandleSheetValidate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		if name == "" {
			return mcp.NewToolResultError("name is required"), nil
		}
		ch, err := h.sheets.Get(campaign, name)
		if err != nil {
			return playErr(err)
		}
		issues := h.sheets.Validate(ch)
		return playJSON(map[string]any{"character": name, "valid": len(issues) == 0, "issues": issues}), nil
	}
}

// HandleSheetUpdate handles sheet_update.
func (h *PlayHandlers) HandleSheetUpdate() server.ToolHandlerFunc {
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
		patch := services.SheetPatch{}
		if v, ok := args["new_name"].(string); ok && v != "" {
			patch.Name = &v
		}
		if v, ok := args["player_name"].(string); ok {
			patch.PlayerName = &v
		}
		if v, ok := args["race"].(string); ok {
			patch.Race = &v
		}
		if v, ok := args["class"].(string); ok {
			patch.Class = &v
		}
		if _, ok := args["level"]; ok {
			v := getIntArg(args, "level")
			patch.Level = &v
		}
		if v, ok := args["background"].(string); ok {
			patch.Background = &v
		}
		if v, ok := args["alignment"].(string); ok {
			patch.Alignment = &v
		}
		if _, ok := args["ac"]; ok {
			v := getIntArg(args, "ac")
			patch.AC = &v
		}
		if v, ok := args["status"].(string); ok {
			patch.Status = &v
		}
		if _, ok := args["xp"]; ok {
			v := getIntArg(args, "xp")
			patch.XP = &v
		}
		if v, ok := args["spellcasting_ability"].(string); ok {
			patch.SpellcastingAbility = &v
		}
		if v, ok := args["concentration"].(string); ok {
			patch.Concentration = &v
		}
		if m, ok := args["stats"].(map[string]any); ok {
			patch.Stats = &domain.Stats{
				STR: getIntArg(m, "str"), DEX: getIntArg(m, "dex"), CON: getIntArg(m, "con"),
				INT: getIntArg(m, "int"), WIS: getIntArg(m, "wis"), CHA: getIntArg(m, "cha"),
			}
		}
		if m, ok := args["hp"].(map[string]any); ok {
			hp := &domain.HP{Current: getIntArg(m, "current"), Maximum: getIntArg(m, "maximum"), Temporary: getIntArg(m, "temporary")}
			patch.HP = hp
		}
		ch, err := h.sheets.UpdateSheet(campaign, name, patch)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "issues": h.sheets.Validate(ch)}), nil
	}
}

// HandleSheetDamage handles sheet_damage.
func (h *PlayHandlers) HandleSheetDamage() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		amount := getIntArg(args, "amount")
		if campaign == "" || name == "" {
			return mcp.NewToolResultError("campaign and name are required"), nil
		}
		ch, notes, err := h.sheets.Damage(campaign, name, amount, services.DamageOptions{
			DamageType: getStringArg(args, "damage_type"), ResolveConcentration: getBoolArg(args, "resolve_concentration"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "notes": notes}), nil
	}
}

// HandleSheetHeal handles sheet_heal.
func (h *PlayHandlers) HandleSheetHeal() server.ToolHandlerFunc {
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
		ch, notes, err := h.sheets.Heal(campaign, name, getIntArg(args, "amount"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "notes": notes}), nil
	}
}

// HandleSheetCondition handles sheet_condition_add and sheet_condition_remove.
func (h *PlayHandlers) HandleSheetCondition(remove bool) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		condition := getStringArg(args, "condition")
		if campaign == "" || name == "" || condition == "" {
			return mcp.NewToolResultError("campaign, name and condition are required"), nil
		}
		var ch *domain.Character
		var err error
		if remove {
			ch, err = h.sheets.RemoveCondition(campaign, name, condition)
		} else if rounds := getIntArg(args, "rounds"); rounds > 0 {
			ch, err = h.sheets.AddConditionRounds(campaign, name, condition, getStringArg(args, "source"), rounds)
		} else {
			ch, err = h.sheets.AddCondition(campaign, name, condition, getStringArg(args, "source"))
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// HandleSheetExhaustion handles sheet_exhaustion_set.
func (h *PlayHandlers) HandleSheetExhaustion() server.ToolHandlerFunc {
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
		var ch *domain.Character
		var err error
		if _, hasDelta := args["delta"]; hasDelta {
			ch, err = h.sheets.AdjustExhaustion(campaign, name, getIntArg(args, "delta"))
		} else {
			ch, err = h.sheets.SetExhaustion(campaign, name, getIntArg(args, "level"))
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// HandleSheetRest handles sheet_rest.
func (h *PlayHandlers) HandleSheetRest() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		kind := getStringArg(args, "kind")
		if campaign == "" || name == "" || kind == "" {
			return mcp.NewToolResultError("campaign, name and kind are required"), nil
		}
		ch, notes, err := h.sheets.Rest(campaign, name, kind, getIntArg(args, "hit_dice_spent"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "notes": notes}), nil
	}
}

// HandleSheetLevelUp handles sheet_level_up.
func (h *PlayHandlers) HandleSheetLevelUp() server.ToolHandlerFunc {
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
		opts := services.LevelUpOptions{TargetLevel: getIntArg(args, "target_level")}
		if m, ok := args["ability_improvements"].(map[string]any); ok {
			opts.AbilityImprovements = map[string]int{}
			for k, v := range m {
				if f, ok := v.(float64); ok {
					opts.AbilityImprovements[k] = int(f)
				} else if n, ok := v.(int); ok {
					opts.AbilityImprovements[k] = n
				}
			}
		}
		ch, res, err := h.sheets.LevelUp(campaign, name, opts)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "result": res}), nil
	}
}

// HandleXPAward handles xp_award.
func (h *PlayHandlers) HandleXPAward() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		amount := getIntArg(args, "amount")
		autoLevel := getBoolArgDefault(args, "auto_level", true)
		if name := getStringArg(args, "name"); name != "" {
			ch, res, err := h.sheets.AwardXP(campaign, name, amount, autoLevel)
			if err != nil {
				return playErr(err)
			}
			return playJSON(map[string]any{"character": ch, "level_up": res}), nil
		}
		names := getStringSliceArg(args, "names")
		results, err := h.sheets.AwardPartyXP(campaign, names, amount, autoLevel)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"campaign": campaign, "xp_awarded": amount, "auto_level": autoLevel, "results": results}), nil
	}
}

// HandleInventory handles inventory_add, inventory_remove, inventory_transfer, inventory_equip, inventory_attune.
func (h *PlayHandlers) HandleInventory(op string) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		item := getStringArg(args, "item")
		if campaign == "" || name == "" || item == "" {
			return mcp.NewToolResultError("campaign, name and item are required"), nil
		}
		var ch *domain.Character
		var err error
		switch op {
		case "add":
			qty := getIntArg(args, "quantity")
			if qty <= 0 {
				qty = 1
			}
			ch, err = h.sheets.InventoryAdd(campaign, name, item, qty, getStringArg(args, "type"), getStringArg(args, "description"), 0)
		case "remove":
			ch, err = h.sheets.InventoryRemove(campaign, name, item, getIntArg(args, "quantity"))
		case "transfer":
			to := getStringArg(args, "to")
			if to == "" {
				return mcp.NewToolResultError("to is required for transfer"), nil
			}
			qty := getIntArg(args, "quantity")
			if qty <= 0 {
				qty = 1
			}
			ch, err = h.sheets.InventoryTransfer(campaign, name, to, item, qty)
		case "equip":
			ch, err = h.sheets.InventoryEquip(campaign, name, item, getBoolArgDefault(args, "equipped", true))
		case "attune":
			ch, err = h.sheets.InventoryAttune(campaign, name, item, getBoolArgDefault(args, "attuned", true))
		default:
			return mcp.NewToolResultError("unknown inventory op"), nil
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// HandleCurrencyApply handles currency_apply.
func (h *PlayHandlers) HandleCurrencyApply() server.ToolHandlerFunc {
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
		delta := domain.Currency{
			CP: getIntArg(args, "cp"), SP: getIntArg(args, "sp"), EP: getIntArg(args, "ep"),
			GP: getIntArg(args, "gp"), PP: getIntArg(args, "pp"),
		}
		ch, err := h.sheets.CurrencyApply(campaign, name, delta)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// HandleSpellSlot handles spell_slot_use and spell_slot_restore.
func (h *PlayHandlers) HandleSpellSlot(restore bool) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		level := getIntArg(args, "spell_level")
		if campaign == "" || name == "" || level <= 0 {
			return mcp.NewToolResultError("campaign, name and spell_level are required"), nil
		}
		pact := getBoolArg(args, "pact")
		var ch *domain.Character
		var err error
		if restore {
			ch, err = h.sheets.RestoreSpellSlot(campaign, name, level, pact)
		} else {
			ch, err = h.sheets.UseSpellSlot(campaign, name, level, pact)
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// HandleFeatureUse handles feature_use.
func (h *PlayHandlers) HandleFeatureUse() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		feature := getStringArg(args, "feature")
		if campaign == "" || name == "" || feature == "" {
			return mcp.NewToolResultError("campaign, name and feature are required"), nil
		}
		ch, err := h.sheets.UseFeature(campaign, name, feature)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch}), nil
	}
}

// ---------------------------------------------------------------------------
// Combat
// ---------------------------------------------------------------------------

// HandleCombatStart handles combat_start.
func (h *PlayHandlers) HandleCombatStart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		raw := getArrayArg(args, "combatants")
		if campaign == "" || len(raw) == 0 {
			return mcp.NewToolResultError("campaign and combatants are required"), nil
		}
		surprisedNames := map[string]bool{}
		for _, name := range getStringSliceArg(args, "surprised") {
			surprisedNames[strings.ToLower(name)] = true
		}
		specs := make([]services.CombatantSpec, 0, len(raw))
		for _, r := range raw {
			m, ok := r.(map[string]any)
			if !ok {
				continue
			}
			name := getStringArg(m, "name")
			specs = append(specs, services.CombatantSpec{
				Name: name, Kind: getStringArg(m, "kind"), Ref: getStringArg(m, "ref"),
				HP: getIntArg(m, "hp"), HPMax: getIntArg(m, "hp_max"), AC: getIntArg(m, "ac"),
				InitMod: getIntArg(m, "init_mod"), Initiative: getIntArg(m, "initiative"),
				Conditions: getStringSliceArg(m, "conditions"), Notes: getStringArg(m, "notes"),
				Resistances: getStringSliceArg(m, "resistances"), Vulnerabilities: getStringSliceArg(m, "vulnerabilities"),
				Immunities: getStringSliceArg(m, "immunities"),
				Surprised:  getBoolArg(m, "surprised") || surprisedNames[strings.ToLower(name)],
				CR:         getFloatArg(m, "cr"), XP: getIntArg(m, "xp"),
			})
		}
		combat, err := h.combat.Start(campaign, specs, getBoolArg(args, "overwrite"))
		if err != nil {
			return playErr(err)
		}
		resp := map[string]any{"combat": combat, "balance": combat.Balance}
		if brief, berr := h.combat.Brief(campaign, false); berr == nil {
			resp["brief"] = brief
		}
		if pacing, perr := h.combat.Pacing(campaign, ""); perr == nil {
			resp["pacing"] = pacing
		}
		return playJSON(resp), nil
	}
}

// HandleCombatTurnNext handles combat_turn_next.
func (h *PlayHandlers) HandleCombatTurnNext() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		combat, err := h.combat.Next(campaign)
		if err != nil {
			return playErr(err)
		}
		resp := map[string]any{"combat": combat}
		if brief, berr := h.combat.Brief(campaign, false); berr == nil {
			resp["brief"] = brief
		}
		return playJSON(resp), nil
	}
}

// HandleCombatBrief handles combat_brief.
func (h *PlayHandlers) HandleCombatBrief() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		brief, err := h.combat.Brief(campaign, getBoolArg(args, "player"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(brief), nil
	}
}

// HandleCombatDamage handles combat_damage.
func (h *PlayHandlers) HandleCombatDamage() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		if campaign == "" || target == "" {
			return mcp.NewToolResultError("campaign and target are required"), nil
		}
		combat, notes, err := h.combat.Damage(campaign, target, getIntArg(args, "amount"), services.CombatDamageOptions{
			DamageType: getStringArg(args, "damage_type"), ResolveConcentration: getBoolArg(args, "resolve_concentration"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"combat": combat, "notes": notes}), nil
	}
}

// HandleCombatHeal handles combat_heal.
func (h *PlayHandlers) HandleCombatHeal() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		if campaign == "" || target == "" {
			return mcp.NewToolResultError("campaign and target are required"), nil
		}
		combat, notes, err := h.combat.Heal(campaign, target, getIntArg(args, "amount"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"combat": combat, "notes": notes}), nil
	}
}

// HandleCombatCondition handles combat_condition_add and combat_condition_remove.
func (h *PlayHandlers) HandleCombatCondition(remove bool) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		condition := getStringArg(args, "condition")
		if campaign == "" || target == "" || condition == "" {
			return mcp.NewToolResultError("campaign, target and condition are required"), nil
		}
		var combat *play.CombatState
		var err error
		if remove {
			combat, err = h.combat.RemoveCondition(campaign, target, condition)
		} else {
			combat, err = h.combat.AddConditionRounds(campaign, target, condition, getIntArg(args, "rounds"))
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(combat), nil
	}
}

// HandleCombatStatus handles combat_status.
func (h *PlayHandlers) HandleCombatStatus() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		status, err := h.combat.Status(campaign, getBoolArg(args, "player"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(status), nil
	}
}

// HandleCombatEnd handles combat_end.
func (h *PlayHandlers) HandleCombatEnd() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		summary, err := h.combat.End(campaign, getStringArg(args, "outcome"), getIntArg(args, "xp"), getBoolArgDefault(args, "auto_level", true), getStringSliceArg(args, "loot"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(summary), nil
	}
}

// ---------------------------------------------------------------------------
// Lore, NPC state & relationships
// ---------------------------------------------------------------------------

// HandleLoreLookup handles lore_lookup.
func (h *PlayHandlers) HandleLoreLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.lore.Lookup(getStringArg(args, "campaign"), getStringArg(args, "query"), getIntArg(args, "limit"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRevealClue handles reveal_clue.
func (h *PlayHandlers) HandleRevealClue() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		st, err := h.lore.RevealClue(getStringArg(args, "campaign"), getStringArg(args, "clue_id"), getStringArg(args, "description"), getStringArg(args, "source_act"), getBoolArg(args, "critical"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"revealed_clues": st.RevealedClues}), nil
	}
}

// HandleRecordDecision handles record_decision.
func (h *PlayHandlers) HandleRecordDecision() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		st, err := h.lore.RecordDecision(getStringArg(args, "campaign"), getStringArg(args, "decision_id"), getStringArg(args, "description"), getStringArg(args, "choice"), getStringArg(args, "scope"), getStringArg(args, "visibility"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"session_log": st.SessionLog}), nil
	}
}

// HandleRecordEntityChange handles record_entity_change.
func (h *PlayHandlers) HandleRecordEntityChange() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		st, err := h.lore.RecordEntityChange(getStringArg(args, "campaign"), getStringArg(args, "entity_id"), getStringArg(args, "name"), getStringArg(args, "change"), getStringArg(args, "details"), getIntArg(args, "session"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"dead_npcs": st.DeadNPCs}), nil
	}
}

// HandleCanonCheck handles canon_check.
func (h *PlayHandlers) HandleCanonCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.lore.CanonCheck(getStringArg(args, "campaign"), getStringArg(args, "claim"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRecap handles recap.
func (h *PlayHandlers) HandleRecap() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.lore.Recap(getStringArg(args, "campaign"), getIntArg(args, "sessions"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleNpcGet handles npc_get.
func (h *PlayHandlers) HandleNpcGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		npc := getStringArg(args, "npc")
		res, err := h.lore.NpcGet(campaign, npc)
		if err != nil {
			return playErr(err)
		}
		if h.knowledge != nil {
			if summary, kerr := h.knowledge.NpcKnowledgeSummary(campaign, npc); kerr == nil {
				res["knowledge"] = summary
			}
		}
		return playJSON(res), nil
	}
}

// HandleNpcList handles npc_list.
func (h *PlayHandlers) HandleNpcList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		rows, err := h.lore.NpcList(getStringArg(args, "campaign"), getStringArg(args, "filter"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"count": len(rows), "npcs": rows}), nil
	}
}

// HandleNpcSetState handles npc_set_state.
func (h *PlayHandlers) HandleNpcSetState() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		res, err := h.lore.SetNPCState(getStringArg(args, "campaign"), getStringArg(args, "npc"), getStringArg(args, "status"), getStringArg(args, "reason"), getBoolArg(args, "force"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRelationshipUpdate handles relationship_update.
func (h *PlayHandlers) HandleRelationshipUpdate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		ch, rel, err := h.lore.RelationshipUpdate(getStringArg(args, "campaign"), getStringArg(args, "character"), getStringArg(args, "npc"), getStringArg(args, "type"), getIntArg(args, "delta"), getStringArg(args, "notes"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch.Name, "relationship": rel}), nil
	}
}

// HandleRelationshipList handles relationship_list.
func (h *PlayHandlers) HandleRelationshipList() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		rels, err := h.lore.RelationshipsList(getStringArg(args, "campaign"), getStringArg(args, "character"), getStringArg(args, "npc"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"count": len(rels), "relationships": rels}), nil
	}
}

// ---------------------------------------------------------------------------
// DM profile
// ---------------------------------------------------------------------------

// HandleProfileGet handles dm_profile_get.
func (h *PlayHandlers) HandleProfileGet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		p, err := h.profile.Get(getStringArg(args, "campaign"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(p), nil
	}
}

// HandleProfileSet handles dm_profile_set.
func (h *PlayHandlers) HandleProfileSet() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		p, err := h.profile.Get(campaign)
		if err != nil {
			return playErr(err)
		}
		if v, ok := args["language"].(string); ok {
			p.Language = v
		}
		if v, ok := args["register"].(string); ok {
			p.Register = v
		}
		if v, ok := args["tone"].(string); ok {
			p.Tone = v
		}
		if v, ok := args["pov"].(string); ok {
			p.POV = v
		}
		if v, ok := args["humor_level"].(string); ok {
			p.HumorLevel = v
		}
		if v, ok := args["violence_detail"].(string); ok {
			p.ViolenceDetail = v
		}
		if v, ok := args["recap_voice"].(string); ok {
			p.RecapVoice = v
		}
		if _, ok := args["safety_lines"]; ok {
			p.SafetyLines = getStringSliceArg(args, "safety_lines")
		}
		if _, ok := args["veils"]; ok {
			p.Veils = getStringSliceArg(args, "veils")
		}
		if _, ok := args["banned_phrases"]; ok {
			p.BannedPhrases = getStringSliceArg(args, "banned_phrases")
		}
		if v, ok := args["paused"]; ok {
			if b, ok := v.(bool); ok {
				p.Paused = b
			}
		}
		if v, ok := args["pause_reason"].(string); ok {
			p.PauseReason = v
		}
		updated, err := h.profile.Set(campaign, p)
		if err != nil {
			return playErr(err)
		}
		h.journal(&play.Event{CampaignID: campaign, Kind: "profile_update", Text: "DM profile updated", Data: map[string]any{"tone": updated.Tone, "paused": updated.Paused}})
		return playJSON(updated), nil
	}
}

// HandleCombatDeathSave handles combat_death_save.
func (h *PlayHandlers) HandleCombatDeathSave() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		if campaign == "" || target == "" {
			return mcp.NewToolResultError("campaign and target are required"), nil
		}
		combat, outcome, err := h.combat.DeathSave(campaign, target)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"combat": combat, "outcome": outcome}), nil
	}
}

// HandleCombatStabilize handles combat_stabilize.
func (h *PlayHandlers) HandleCombatStabilize() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		if campaign == "" || target == "" {
			return mcp.NewToolResultError("campaign and target are required"), nil
		}
		combat, notes, err := h.combat.Stabilize(campaign, target)
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"combat": combat, "notes": notes}), nil
	}
}

// HandleEncounterCheck handles encounter_check.
func (h *PlayHandlers) HandleEncounterCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		levels := []int{}
		for _, v := range getArrayArg(args, "party_levels") {
			if f, ok := v.(float64); ok {
				levels = append(levels, int(f))
			}
		}
		monsters := []services.EncounterMonster{}
		for _, raw := range getArrayArg(args, "monsters") {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			cr := 0.0
			if f, ok := m["cr"].(float64); ok {
				cr = f
			} else if i, ok := m["cr"].(int); ok {
				cr = float64(i)
			}
			spec := services.EncounterMonster{Name: getStringArg(m, "name"), CR: cr, XP: getIntArg(m, "xp")}
			count := getIntArg(m, "count")
			if count <= 0 {
				count = 1
			}
			for i := 0; i < count; i++ {
				monsters = append(monsters, spec)
			}
		}
		res, err := h.combat.CheckEncounter(campaign, levels, monsters)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleMonsterLookup handles monster_lookup.
func (h *PlayHandlers) HandleMonsterLookup() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		query := strings.TrimSpace(getStringArg(args, "query"))
		nameArg := strings.TrimSpace(getStringArg(args, "name"))
		if query == "" {
			query = nameArg
		}
		limit := getIntArg(args, "limit")
		if limit <= 0 {
			limit = 20
		}
		lib := h.monsterLib
		if lib == nil {
			lib = services.NewMonsterLibrary("")
			h.SetMonsterLibrary(lib)
		}
		all := lib.Load(campaign)
		exactNames := map[string]bool{}
		if query != "" {
			if entry, found := lib.Find(campaign, query); found {
				exactNames[strings.ToLower(entry.Name)] = true
			}
		}
		if nameArg != "" && nameArg != query {
			if entry, found := lib.Find(campaign, nameArg); found {
				exactNames[strings.ToLower(entry.Name)] = true
			}
		}
		entries := lib.Search(campaign, query, limit)
		matches := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			if exactNames[strings.ToLower(e.Name)] {
				matches = append(matches, e.Detail())
			} else {
				matches = append(matches, e.Summary())
			}
		}
		return playJSON(map[string]any{
			"campaign": campaign, "query": query, "count": len(matches),
			"library_size": len(all), "matches": matches,
		}), nil
	}
}

// HandleEncounterBuild handles encounter_build.
func (h *PlayHandlers) HandleEncounterBuild() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		levels := []int{}
		for _, v := range getArrayArg(args, "party_levels") {
			switch n := v.(type) {
			case float64:
				levels = append(levels, int(n))
			case string:
				if parsed, err := strconv.Atoi(n); err == nil {
					levels = append(levels, parsed)
				}
			}
		}
		res, err := h.combat.BuildEncounter(campaign, services.EncounterBuildOptions{
			PartyLevels: levels,
			Target:      getStringArg(args, "target"),
			Theme:       getStringArg(args, "theme"),
			MaxCR:       getFloatArg(args, "max_cr"),
			Candidates:  getStringSliceArg(args, "candidates"),
			Options:     getIntArg(args, "options"),
		})
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSessionPacing handles session_pacing.
func (h *PlayHandlers) HandleSessionPacing() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.combat.Pacing(campaign, getStringArg(args, "game_mode"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleInspirationAward handles inspiration_award.
func (h *PlayHandlers) HandleInspirationAward() server.ToolHandlerFunc {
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
		ch, notes, err := h.sheets.AwardInspiration(campaign, name, getStringArg(args, "reason"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "notes": notes}), nil
	}
}

// HandleCombatMoraleCheck handles combat_morale_check.
func (h *PlayHandlers) HandleCombatMoraleCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		target := getStringArg(args, "target")
		if campaign == "" || target == "" {
			return mcp.NewToolResultError("campaign and target are required"), nil
		}
		res, err := h.combat.MoraleCheck(campaign, target, getIntArg(args, "dc"), getIntArg(args, "modifier"),
			getBoolArg(args, "advantage"), getBoolArg(args, "disadvantage"),
			getStringArg(args, "on_fail"), getBoolArg(args, "apply"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleSpellAdd handles spell_add.
func (h *PlayHandlers) HandleSpellAdd() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		spell := getStringArg(args, "spell")
		if campaign == "" || name == "" || spell == "" {
			return mcp.NewToolResultError("campaign, name and spell are required"), nil
		}
		ch, notes, err := h.sheets.AddSpell(campaign, name, spell, getIntArg(args, "level"), getStringArg(args, "school"), getBoolArgDefault(args, "prepared", true))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "notes": notes}), nil
	}
}

func (h *PlayHandlers) targetConditionEffects(campaign, target string) services.ConditionEffects {
	if ch, err := h.sheets.Get(campaign, target); err == nil {
		return services.EffectsFromCharacter(ch)
	}
	if st, err := h.store.LoadState(campaign); err == nil && st.Combat != nil {
		for _, cb := range st.Combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				return services.EffectsFromNames(cb.Conditions, 0)
			}
		}
	}
	return services.ConditionEffects{}
}

// HandleSubclassSelect handles subclass_select.
func (h *PlayHandlers) HandleSubclassSelect() server.ToolHandlerFunc {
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
		res, err := h.sheets.SelectSubclass(campaign, name, getStringArg(args, "subclass"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandlePrepareSpells handles prepare_spells.
func (h *PlayHandlers) HandlePrepareSpells() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		spells := getStringSliceArg(args, "spells")
		if campaign == "" || name == "" {
			return mcp.NewToolResultError("campaign and name are required"), nil
		}
		res, err := h.sheets.PrepareSpells(campaign, name, spells)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleCombatMultiattack handles combat_multiattack.
func (h *PlayHandlers) HandleCombatMultiattack() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		attacker := getStringArg(args, "attacker")
		target := getStringArg(args, "target")
		if campaign == "" || attacker == "" || target == "" {
			return mcp.NewToolResultError("campaign, attacker and target are required"), nil
		}
		res, err := h.combat.Multiattack(campaign, attacker, target, getIntArg(args, "attacks"), getIntArg(args, "attack_bonus"),
			getStringArg(args, "damage_expr"), getStringArg(args, "damage_type"), getBoolArgDefault(args, "apply", true),
			getBoolArg(args, "advantage"), getBoolArg(args, "disadvantage"), getIntArg(args, "ac"), getBoolArgDefault(args, "melee", true))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleCombatOpportunityAttack handles combat_opportunity_attack.
func (h *PlayHandlers) HandleCombatOpportunityAttack() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		attacker := getStringArg(args, "attacker")
		target := getStringArg(args, "target")
		if campaign == "" || attacker == "" || target == "" {
			return mcp.NewToolResultError("campaign, attacker and target are required"), nil
		}
		res, err := h.combat.OpportunityAttack(campaign, attacker, target, getIntArg(args, "ac"),
			getStringArg(args, "damage_expr"), getStringArg(args, "damage_type"),
			getBoolArgDefault(args, "apply", true), getBoolArgDefault(args, "melee", true))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleFeatSelect handles feat_select.
func (h *PlayHandlers) HandleFeatSelect() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		feat := getStringArg(args, "feat")
		if campaign == "" || name == "" || feat == "" {
			return mcp.NewToolResultError("campaign, name and feat are required"), nil
		}
		ch, res, err := h.sheets.SelectFeat(campaign, name, feat)
		if err != nil {
			return playErr(err)
		}
		res["character"] = ch
		return playJSON(res), nil
	}
}

// HandleMulticlassAdd handles multiclass_add.
func (h *PlayHandlers) HandleMulticlassAdd() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		class := getStringArg(args, "class")
		if campaign == "" || name == "" || class == "" {
			return mcp.NewToolResultError("campaign, name and class are required"), nil
		}
		ch, res, err := h.sheets.MulticlassAdd(campaign, name, class, getIntArg(args, "levels"))
		if err != nil {
			return playErr(err)
		}
		res["character"] = ch
		return playJSON(res), nil
	}
}

// HandleMilestoneLevelUp handles milestone_level_up.
func (h *PlayHandlers) HandleMilestoneLevelUp() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.sheets.MilestoneLevelUp(campaign, getStringArg(args, "name"), getStringArg(args, "reason"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRandomEncounter handles random_encounter.
func (h *PlayHandlers) HandleRandomEncounter() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		levels := []int{}
		for _, v := range getArrayArg(args, "party_levels") {
			if f, ok := v.(float64); ok {
				levels = append(levels, int(f))
			}
		}
		res, err := h.combat.RandomEncounter(campaign, getStringArg(args, "environment"), levels)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleLoreReindex handles lore_reindex.
func (h *PlayHandlers) HandleLoreReindex() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.lore.BuildIndex(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}

// HandleRenownUpdate handles renown_update.
func (h *PlayHandlers) HandleRenownUpdate() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		name := getStringArg(args, "name")
		faction := getStringArg(args, "faction")
		if campaign == "" || name == "" || faction == "" {
			return mcp.NewToolResultError("campaign, name and faction are required"), nil
		}
		ch, err := h.sheets.UpdateRenown(campaign, name, faction, getIntArg(args, "delta"))
		if err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"character": ch, "faction": faction, "renown": ch.Renown[faction]}), nil
	}
}
