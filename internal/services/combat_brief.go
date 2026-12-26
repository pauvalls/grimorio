package services

import (
	"fmt"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

var weaponAliases = map[string]string{
	"espada larga":       "longsword",
	"espada corta":       "shortsword",
	"espadon":            "greatsword",
	"hacha de batalla":   "battleaxe",
	"hacha a dos manos":  "greataxe",
	"arco corto":         "shortbow",
	"arco largo":         "longbow",
	"daga":               "dagger",
	"lanza":              "spear",
	"maza":               "mace",
	"baston":             "quarterstaff",
	"ballesta ligera":    "crossbow light",
	"ballesta pesada":    "crossbow heavy",
	"martillo de guerra": "warhammer",
}

func normalizeWeaponKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = accentReplacer.Replace(s)
	s = strings.NewReplacer(",", " ", "-", " ", "_", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func findSRDWeapon(name string) (rules5e.SRDWeapon, bool) {
	key := normalizeWeaponKey(name)
	if alias, ok := weaponAliases[key]; ok {
		key = alias
	}
	for _, w := range rules5e.Weapons() {
		if normalizeWeaponKey(w.Name) == key {
			return w, true
		}
	}
	return rules5e.SRDWeapon{}, false
}

func weaponAttackRow(ch *domain.Character, item domain.Item) (map[string]any, bool) {
	w, ok := findSRDWeapon(item.Name)
	if !ok {
		if strings.EqualFold(strings.TrimSpace(item.Type), "weapon") {
			return map[string]any{"name": item.Name, "equipped": item.Equipped, "note": "see sheet"}, true
		}
		return nil, false
	}
	strMod := rules5e.Modifier(ch.Stats.STR)
	dexMod := rules5e.Modifier(ch.Stats.DEX)
	pb := rules5e.ProficiencyBonus(ch.Level)
	props := strings.ToLower(strings.Join(w.Properties, " "))
	ranged := strings.Contains(strings.ToLower(w.Category), "ranged") || strings.Contains(props, "ammunition")
	finesse := strings.Contains(props, "finesse")
	mod := strMod
	ability := "str"
	if ranged {
		mod = dexMod
		ability = "dex"
	} else if finesse && dexMod > strMod {
		mod = dexMod
		ability = "dex"
	}
	attackBonus := mod + pb
	damageExpr := w.DamageDice
	if damageExpr != "" {
		if mod >= 0 {
			damageExpr = fmt.Sprintf("%s+%d", damageExpr, mod)
		} else {
			damageExpr = fmt.Sprintf("%s%d", damageExpr, mod)
		}
	}
	return map[string]any{
		"name": item.Name, "matched": w.Name, "equipped": item.Equipped,
		"attack_bonus": attackBonus, "damage_expr": damageExpr,
		"damage_type": w.DamageType, "ability": ability,
	}, true
}

func pcWeaponAttacks(ch *domain.Character) []map[string]any {
	out := []map[string]any{}
	if ch == nil {
		return out
	}
	for _, item := range ch.Inventory {
		isWeapon := strings.EqualFold(strings.TrimSpace(item.Type), "weapon")
		if !isWeapon && !item.Equipped {
			continue
		}
		if row, ok := weaponAttackRow(ch, item); ok {
			out = append(out, row)
		}
	}
	return out
}

func pcActionsReminder(ch *domain.Character) []string {
	out := []string{"Attack", "Dash", "Disengage", "Dodge", "Help", "Hide", "Ready", "Search", "Use an Object", "Grapple", "Shove"}
	if ch != nil {
		caster := ch.SpellcastingAbility != "" || len(ch.Spells) > 0 || len(ch.SpellSlots) > 0 || len(ch.PactMagic) > 0
		if caster {
			out = append(out, "Cast a Spell")
		}
		if len(ch.Features) > 0 {
			out = append(out, "Bonus Action (class features / off-hand attack)")
		}
	}
	return out
}

func combatantRow(cb play.Combatant, idx, turnIndex int, playerView bool) map[string]any {
	row := map[string]any{
		"order": idx + 1, "id": cb.ID, "name": cb.Name, "kind": cb.Kind,
		"initiative": cb.Initiative, "current": idx == turnIndex,
		"alive": cb.Alive, "surprised": cb.Surprised, "reactions_used": cb.ReactionsUsed,
		"conditions": cb.Conditions, "condition_rounds": cb.ConditionRounds,
		"hp": hpBand(cb.HPCurrent, cb.HPMax),
	}
	if playerView && cb.Kind != "pc" {
		row["dead"] = !cb.Alive
		return row
	}
	row["hp_current"] = cb.HPCurrent
	row["hp_max"] = cb.HPMax
	row["temp_hp"] = cb.TempHP
	row["ac"] = cb.AC
	row["notes"] = cb.Notes
	row["source"] = cb.Source
	row["cr"] = cb.CR
	row["xp"] = cb.XP
	row["speed"] = cb.Speed
	row["actions"] = combatActionsToMaps(cb.Actions)
	row["traits"] = combatTraitsToMaps(cb.Traits)
	return row
}

// Brief builds the full server-side combat briefing (initiative order, turn
// options, reminders and recent events). When playerView is true enemy HP/AC,
// actions and internal notes are hidden.
func (s *CombatService) Brief(campaign string, playerView bool) (map[string]any, error) {
	st, combat, err := s.activeCombat(campaign)
	if err != nil {
		if strings.Contains(err.Error(), "no active combat") {
			return map[string]any{"active": false}, nil
		}
		return nil, err
	}
	c := combat
	initiativeOrder := make([]map[string]any, 0, len(c.Combatants))
	combatants := make([]map[string]any, 0, len(c.Combatants))
	for i, cb := range c.Combatants {
		initiativeOrder = append(initiativeOrder, combatantRow(cb, i, c.TurnIndex, playerView))
		row := combatantRow(cb, i, c.TurnIndex, playerView)
		if cb.Kind == "pc" && s.sheets != nil {
			if ch, serr := s.sheets.Get(campaign, cb.Name); serr == nil && ch != nil {
				row["death_saves"] = map[string]int{"successes": ch.DeathSaves.Successes, "failures": ch.DeathSaves.Failures}
				if ch.Concentration != "" {
					row["concentration"] = ch.Concentration
				}
			}
		}
		combatants = append(combatants, row)
	}
	res := map[string]any{
		"active": true, "campaign": campaign, "round": c.Round, "turn_index": c.TurnIndex,
		"game_mode": st.GameMode, "difficulty": c.Difficulty, "balance": c.Balance,
		"player_view": playerView, "initiative_order": initiativeOrder, "combatants": combatants,
	}
	cur := c.Current()
	if cur == nil {
		res["current_combatant"] = ""
		res["current_turn"] = nil
	} else {
		res["current_combatant"] = cur.Name
		res["current_turn"] = s.currentTurnBlock(campaign, *cur, playerView)
	}
	res["reminders"] = s.briefReminders(campaign, c)
	res["recent_events"] = s.recentCombatEvents(campaign)
	return res, nil
}

func (s *CombatService) currentTurnBlock(campaign string, cur play.Combatant, playerView bool) map[string]any {
	if cur.Kind == "pc" {
		block := map[string]any{
			"name": cur.Name, "kind": "pc", "hp_current": cur.HPCurrent, "hp_max": cur.HPMax,
			"temp_hp": cur.TempHP, "ac": cur.AC, "conditions": cur.Conditions,
		}
		var ch *domain.Character
		if s.sheets != nil {
			if loaded, err := s.sheets.Get(campaign, cur.Name); err == nil {
				ch = loaded
			}
		}
		if ch == nil {
			block["note"] = "character sheet not available"
			block["actions_reminder"] = pcActionsReminder(nil)
			return block
		}
		block["class"] = ch.Class
		block["level"] = ch.Level
		block["race"] = ch.Race
		block["exhaustion"] = ch.Exhaustion
		block["concentration"] = ch.Concentration
		block["inspiration"] = ch.Inspiration
		block["death_saves"] = map[string]int{"successes": ch.DeathSaves.Successes, "failures": ch.DeathSaves.Failures}
		features := make([]map[string]any, 0, len(ch.Features))
		for _, f := range ch.Features {
			features = append(features, map[string]any{
				"name": f.Name, "description": f.Description, "recharge": f.Recharge,
				"uses_max": f.UsesMax, "uses_used": f.UsesUsed,
			})
		}
		block["features"] = features
		spells := make([]map[string]any, 0, len(ch.Spells))
		for i, sp := range ch.Spells {
			if i >= 40 {
				break
			}
			spells = append(spells, map[string]any{"name": sp.Name, "level": sp.Level, "prepared": sp.Prepared})
		}
		block["spells"] = spells
		block["spell_slots"] = ch.SpellSlots
		block["pact_magic"] = ch.PactMagic
		block["weapon_attacks"] = pcWeaponAttacks(ch)
		block["actions_reminder"] = pcActionsReminder(ch)
		return block
	}
	if playerView {
		return map[string]any{
			"name": cur.Name, "kind": cur.Kind, "hp": hpBand(cur.HPCurrent, cur.HPMax),
			"conditions": cur.Conditions, "alive": cur.Alive, "current": true,
		}
	}
	block := map[string]any{
		"name": cur.Name, "kind": cur.Kind, "hp_current": cur.HPCurrent, "hp_max": cur.HPMax,
		"temp_hp": cur.TempHP, "ac": cur.AC, "cr": cur.CR, "xp": cur.XP,
		"source": cur.Source, "speed": cur.Speed, "conditions": cur.Conditions,
		"condition_rounds": cur.ConditionRounds, "surprised": cur.Surprised,
		"reactions_used": cur.ReactionsUsed, "notes": cur.Notes,
		"actions": combatActionsToMaps(cur.Actions), "traits": combatTraitsToMaps(cur.Traits),
		"reminder": "Use the stat block actions/traits; check morale or flee conditions from the bestiary notes. Do not invent numbers.",
	}
	if len(cur.Actions) == 0 && len(cur.Traits) == 0 && cur.Source == "" {
		block["statblock_missing"] = true
	}
	return block
}

func (s *CombatService) briefReminders(campaign string, c *play.CombatState) []string {
	reminders := []string{}
	for _, cb := range c.Combatants {
		if cb.Kind == "pc" {
			dead := combatContains(cb.Conditions, "dead")
			if s.sheets != nil {
				if ch, err := s.sheets.Get(campaign, cb.Name); err == nil && ch != nil {
					if strings.EqualFold(ch.Status, "dead") {
						dead = true
					}
					if ch.Concentration != "" {
						reminders = append(reminders, fmt.Sprintf("%s is concentrating on %s: on taking damage, CON save DC max(10, damage/2).", cb.Name, ch.Concentration))
					}
				}
			}
			if cb.HPCurrent <= 0 && !dead {
				reminders = append(reminders, fmt.Sprintf("%s is at 0 HP: roll death saves with combat_death_save or stabilize (combat_stabilize).", cb.Name))
			}
		} else if cb.HPCurrent <= 0 && cb.Alive {
			reminders = append(reminders, fmt.Sprintf("%s is dying at 0 HP.", cb.Name))
		}
	}
	reminders = append(reminders, "Show the table the initiative order, party HP/AC, conditions and the current turn options; hide exact enemy HP/AC from players.")
	return reminders
}

func (s *CombatService) recentCombatEvents(campaign string) []map[string]any {
	out := []map[string]any{}
	if s.store == nil {
		return out
	}
	events, err := s.store.QueryEvents(campaign, play.EventFilter{})
	if err != nil {
		return out
	}
	allowed := map[string]bool{
		"roll": true, "combat_start": true, "combat_turn": true,
		"combat_end": true, "spell_cast": true, "condition_expired": true,
	}
	filtered := make([]map[string]any, 0, 8)
	for _, ev := range events {
		if !allowed[ev.Kind] {
			continue
		}
		filtered = append(filtered, map[string]any{
			"seq": ev.Seq, "kind": ev.Kind, "actor": ev.Actor, "text": ev.Text,
		})
	}
	if len(filtered) > 8 {
		filtered = filtered[len(filtered)-8:]
	}
	return append(out, filtered...)
}

func eventDataString(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	if s, ok := data[key].(string); ok {
		return s
	}
	return ""
}

func eventDataInt(data map[string]any, key string) int {
	if data == nil {
		return 0
	}
	switch v := data[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	}
	return 0
}

func pacingCombatRow(start play.Event, end *play.Event) map[string]any {
	row := map[string]any{
		"seq": start.Seq, "text": start.Text, "outcome": "in_progress", "rounds": 0,
		"difficulty":    eventDataString(start.Data, "difficulty"),
		"adjusted_xp":   eventDataInt(start.Data, "adjusted_xp"),
		"monster_count": eventDataInt(start.Data, "monster_count"),
	}
	if end != nil {
		row["outcome"] = eventDataString(end.Data, "outcome")
		row["rounds"] = eventDataInt(end.Data, "rounds")
		row["end_seq"] = end.Seq
	}
	return row
}

func pacingTargets(mode string) (int, int) {
	switch mode {
	case "tactical":
		return 3, 5
	case "narrative":
		return 1, 2
	default:
		return 0, 0
	}
}

func pacingStatus(mode string, count int) (string, int, int) {
	if mode == "" {
		return "mode_unset", 0, 0
	}
	minC, maxC := pacingTargets(mode)
	status := "on_track"
	if count < minC {
		status = "below_quota"
	} else if count > maxC {
		status = "over_quota"
	}
	remMin := minC - count
	if remMin < 0 {
		remMin = 0
	}
	remMax := maxC - count
	if remMax < 0 {
		remMax = 0
	}
	return status, remMin, remMax
}

// Pacing reports the session's combat quota based on the persisted game mode
// and this session's combat_start/combat_end journal events.
func (s *CombatService) Pacing(campaign, gameMode string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	mode := strings.ToLower(strings.TrimSpace(gameMode))
	if mode != "" && mode != "tactical" && mode != "narrative" {
		return nil, fmt.Errorf("game_mode must be tactical or narrative")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if mode != "" {
		updated, uerr := s.store.UpdateState(campaign, func(state *play.LiveState) error {
			state.GameMode = mode
			return nil
		})
		if uerr != nil {
			return nil, uerr
		}
		st = updated
	}
	currentMode := strings.ToLower(strings.TrimSpace(st.GameMode))
	sessionNum := st.SessionNum
	events, err := s.store.QueryEvents(campaign, play.EventFilter{})
	if err != nil {
		return nil, err
	}
	combats := []map[string]any{}
	var pending *play.Event
	for i := range events {
		ev := events[i]
		if ev.SessionNum != sessionNum {
			continue
		}
		switch ev.Kind {
		case "combat_start":
			if pending != nil {
				combats = append(combats, pacingCombatRow(*pending, nil))
			}
			evCopy := ev
			pending = &evCopy
		case "combat_end":
			if pending != nil {
				combats = append(combats, pacingCombatRow(*pending, &ev))
				pending = nil
			}
		}
	}
	if pending != nil {
		combats = append(combats, pacingCombatRow(*pending, nil))
	}
	count := len(combats)
	status, remMin, remMax := pacingStatus(currentMode, count)
	minC, maxC := pacingTargets(currentMode)
	qualityWarnings := []string{}
	for _, c := range combats {
		diff := strings.ToLower(strings.TrimSpace(fmt.Sprint(c["difficulty"])))
		if diff == "trivial" || diff == "easy" {
			qualityWarnings = append(qualityWarnings, fmt.Sprintf("combat at seq %v was %s", c["seq"], diff))
		}
	}
	qualityWarning := ""
	if len(qualityWarnings) > 0 {
		qualityWarning = strings.Join(qualityWarnings, "; ") + ". Use encounter_build to balance encounters for the party size."
	}
	suggestion := ""
	switch status {
	case "mode_unset":
		suggestion = "Set game_mode with live_state_patch (tactical 3-5 combats or narrative 1-2) or pass game_mode to session_pacing."
	case "below_quota":
		suggestion = fmt.Sprintf("Plan %d more combat(s) this session (target %d-%d for %s). Use encounter_build to pick a balanced composition and session_beat_plan to place it in the scene flow.", remMin, minC, maxC, currentMode)
	case "on_track":
		suggestion = fmt.Sprintf("Pacing is on track: %d combat(s) this session (target %d-%d for %s).", count, minC, maxC, currentMode)
	case "over_quota":
		suggestion = fmt.Sprintf("Over quota: %d combats vs target %d-%d for %s. Switch to exploration, social or downtime beats.", count, minC, maxC, currentMode)
	}
	var target any
	if currentMode != "" {
		target = map[string]int{"min": minC, "max": maxC}
	}
	res := map[string]any{
		"campaign": campaign, "session_num": sessionNum, "game_mode": currentMode,
		"combat_count": count, "target": target, "target_min": minC, "target_max": maxC,
		"status": status, "remaining_min": remMin, "remaining_max": remMax,
		"next_combat_needed": currentMode != "" && count < minC,
		"combats":            combats, "quality_warning": qualityWarning, "suggestion": suggestion,
	}
	return res, nil
}
