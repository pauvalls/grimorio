package services

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// SpellService resolves spell casting end-to-end: slot/pact usage,
// concentration, attack/save resolution, projectiles, conditions, damage or
// healing and application to the target (combatant or character sheet).
type SpellService struct {
	sheets *SheetService
	combat *CombatService
	store  *play.Store
	roller *dice.Roller
}

// NewSpellService creates the spell casting service.
func NewSpellService(sheets *SheetService, combat *CombatService, store *play.Store, roller *dice.Roller) *SpellService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &SpellService{sheets: sheets, combat: combat, store: store, roller: roller}
}

// CastSpellOptions configures cast_spell.
type CastSpellOptions struct {
	Campaign            string
	Caster              string
	SpellName           string
	Spell               *rules5e.SRDSpell
	SlotLevel           int // 0 = auto (base level; cantrip stays 0)
	Targets             []string
	AC                  int // optional target AC override
	Pact                bool
	Ritual              bool
	HasMaterial         bool // override material/focus check
	Advantage           bool
	Disadvantage        bool
	Inspiration         bool
	Apply               bool
	Visibility          string
	SaveModifier        int // default save modifier for targets without a sheet
	TargetSaveModifiers map[string]int
}

var spellLeadingDice = regexp.MustCompile(`^(\d*)d`)

func doubleSpellDice(expr string) string {
	m := spellLeadingDice.FindStringSubmatch(expr)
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

func (s *SpellService) rollD20(mod int, adv, dis bool) (dice.Result, error) {
	if adv && dis {
		adv, dis = false, false
	}
	expr := "1d20"
	if mod > 0 {
		expr = fmt.Sprintf("1d20+%d", mod)
	} else if mod < 0 {
		expr = fmt.Sprintf("1d20%d", mod)
	}
	return s.roller.Roll(expr, dice.Options{Advantage: adv, Disadvantage: dis})
}

func (s *SpellService) activeCombat(campaign string) *play.CombatState {
	st, err := s.store.LoadState(campaign)
	if err != nil || st.Combat == nil || !st.Combat.Active {
		return nil
	}
	return st.Combat
}

func (s *SpellService) targetAC(campaign, target string, override int) int {
	if override > 0 {
		return override
	}
	if combat := s.activeCombat(campaign); combat != nil {
		for _, cb := range combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				return cb.AC
			}
		}
	}
	if ch, err := s.sheets.Get(campaign, target); err == nil {
		return ch.AC
	}
	return 0
}

func (s *SpellService) targetConditionEffects(campaign, target string) ConditionEffects {
	if ch, err := s.sheets.Get(campaign, target); err == nil {
		return EffectsFromCharacter(ch)
	}
	if combat := s.activeCombat(campaign); combat != nil {
		for _, cb := range combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				return EffectsFromNames(cb.Conditions, 0)
			}
		}
	}
	return ConditionEffects{}
}

func (s *SpellService) applyDamage(campaign, target string, amount int, dtype string, apply bool, notes *[]string) bool {
	if amount <= 0 {
		return false
	}
	if !apply {
		*notes = append(*notes, fmt.Sprintf("%d %s damage not applied (apply=false)", amount, dtype))
		return false
	}
	if combat := s.activeCombat(campaign); combat != nil {
		for _, cb := range combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				if _, n, err := s.combat.Damage(campaign, cb.Name, amount, CombatDamageOptions{DamageType: dtype}); err == nil {
					*notes = append(*notes, n...)
					return true
				}
				*notes = append(*notes, "failed to apply combat damage to "+target)
				return false
			}
		}
	}
	if _, err := s.sheets.Get(campaign, target); err == nil {
		if _, n, err := s.sheets.Damage(campaign, target, amount, DamageOptions{DamageType: dtype}); err == nil {
			*notes = append(*notes, n...)
			return true
		}
	}
	*notes = append(*notes, fmt.Sprintf("target %q is not a character or active combatant; damage not applied", target))
	return false
}

func (s *SpellService) applyHeal(campaign, target string, amount int, apply bool, notes *[]string) bool {
	if amount <= 0 {
		return false
	}
	if !apply {
		*notes = append(*notes, fmt.Sprintf("%d healing not applied (apply=false)", amount))
		return false
	}
	if combat := s.activeCombat(campaign); combat != nil {
		for _, cb := range combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				if _, n, err := s.combat.Heal(campaign, cb.Name, amount); err == nil {
					*notes = append(*notes, n...)
					return true
				}
			}
		}
	}
	if _, err := s.sheets.Get(campaign, target); err == nil {
		if _, n, err := s.sheets.Heal(campaign, target, amount); err == nil {
			*notes = append(*notes, n...)
			return true
		}
	}
	*notes = append(*notes, fmt.Sprintf("target %q cannot be healed (not a character or active combatant)", target))
	return false
}

func (s *SpellService) applyCondition(campaign, target, condition, source string) bool {
	if condition == "" || target == "" {
		return false
	}
	if combat := s.activeCombat(campaign); combat != nil {
		for _, cb := range combat.Combatants {
			if strings.EqualFold(cb.Name, target) || strings.EqualFold(cb.ID, target) {
				if _, err := s.combat.AddCondition(campaign, cb.Name, condition); err == nil {
					return true
				}
			}
		}
	}
	if _, err := s.sheets.AddCondition(campaign, target, condition, source); err == nil {
		return true
	}
	return false
}

func normalizeHealExpr(expr string, abilityMod int) string {
	if expr == "" {
		return expr
	}
	expr = strings.ReplaceAll(expr, "yourspellcastingabilitymodifier", "0")
	expr = strings.ReplaceAll(expr, "your_spellcasting_ability_modifier", "0")
	if strings.Contains(expr, "+0") {
		expr = strings.ReplaceAll(expr, "+0", fmt.Sprintf("%+d", abilityMod))
	} else if strings.Contains(expr, "-0") {
		expr = strings.ReplaceAll(expr, "-0", fmt.Sprintf("%+d", abilityMod))
	}
	return expr
}

func hasSpellFocus(c *domain.Character) bool {
	if c == nil {
		return false
	}
	for _, it := range c.Inventory {
		n := strings.ToLower(it.Name)
		if strings.Contains(n, "component pouch") || strings.Contains(n, "arcane focus") ||
			strings.Contains(n, "holy symbol") || strings.Contains(n, "druidic focus") ||
			strings.Contains(n, "spellcasting focus") {
			return true
		}
	}
	return false
}

func hasMaterialInInventory(c *domain.Character, material string) bool {
	mat := strings.ToLower(strings.TrimSpace(material))
	if c == nil || mat == "" {
		return false
	}
	for _, it := range c.Inventory {
		n := strings.ToLower(it.Name)
		if n != "" && (strings.Contains(mat, n) || strings.Contains(n, mat)) {
			return true
		}
	}
	return false
}

// Cast resolves the full spell cast and applies its effects.
func (s *SpellService) Cast(opts CastSpellOptions) (map[string]any, error) {
	if opts.Campaign == "" || opts.Caster == "" || opts.SpellName == "" || opts.Spell == nil {
		return nil, fmt.Errorf("campaign, caster, spell and spell data are required")
	}
	c, err := s.sheets.Get(opts.Campaign, opts.Caster)
	if err != nil {
		return nil, err
	}
	baseLevel := opts.Spell.Level
	// The caster must know the spell; prepared casters must have it prepared.
	known := false
	prepared := false
	for _, sp := range c.Spells {
		if strings.EqualFold(sp.Name, opts.SpellName) {
			known = true
			prepared = sp.Prepared
			break
		}
	}
	if !known {
		return nil, fmt.Errorf("%s does not know %q (add it with spell_add first)", opts.Caster, opts.SpellName)
	}
	if baseLevel > 0 && rules5e.IsPreparedCaster(c.Class) && !prepared {
		return nil, fmt.Errorf("%q is not prepared; use prepare_spells first", opts.SpellName)
	}
	// Ritual casting: only ritual spells, no slot spent, +10 minutes.
	if opts.Ritual && !opts.Spell.Ritual {
		return nil, fmt.Errorf("%q is not a ritual spell", opts.SpellName)
	}
	// Material components: require a focus/pouch, the item, or explicit override.
	needsMaterial := strings.Contains(opts.Spell.Components, "M") || strings.TrimSpace(opts.Spell.Material) != ""
	if needsMaterial && !opts.HasMaterial && !hasSpellFocus(c) && !hasMaterialInInventory(c, opts.Spell.Material) {
		return nil, fmt.Errorf("spell %q requires material components (%s); add a component pouch or arcane/holy/druidic focus to the inventory or pass has_material=true", opts.SpellName, strings.TrimSpace(opts.Spell.Material))
	}
	slotLevel := opts.SlotLevel
	if baseLevel > 0 && slotLevel <= 0 {
		slotLevel = baseLevel
	}
	if baseLevel == 0 {
		slotLevel = 0
	} else if slotLevel < baseLevel {
		return nil, fmt.Errorf("cannot cast level %d spell with a level %d slot", baseLevel, slotLevel)
	}
	notes := []string{}
	if opts.Ritual {
		notes = append(notes, "cast as a ritual (no slot spent, +10 minutes)")
	}
	// Concentration replaces any previous concentration spell.
	if opts.Spell.Concentration {
		c.Concentration = opts.Spell.Name
		if err := s.sheets.Save(c); err != nil {
			return nil, err
		}
	}
	slotUsed := false
	if baseLevel > 0 && !opts.Ritual {
		if _, err := s.sheets.UseSpellSlot(opts.Campaign, opts.Caster, slotLevel, opts.Pact); err != nil {
			return nil, err
		}
		slotUsed = true
	}
	// Reload sheet after slot/concentration mutations.
	c, err = s.sheets.Get(opts.Campaign, opts.Caster)
	if err != nil {
		return nil, err
	}
	ability := c.SpellcastingAbility
	if ability == "" {
		ability = rules5e.SpellcastingAbility(c.Class)
	}
	abilityMod := rules5e.Modifier(abilityScore(c, ability))
	pb := rules5e.ProficiencyBonus(c.Level)
	res := rules5e.AnalyzeSpell(*opts.Spell, slotLevel, c.Level)
	casterEff := EffectsFromCharacter(c)
	adv, dis := opts.Advantage, opts.Disadvantage
	inspUsed := false
	if opts.Inspiration {
		if _, err := s.sheets.ConsumeInspiration(opts.Campaign, opts.Caster); err != nil {
			return nil, err
		}
		inspUsed = true
		if dis {
			dis = false
		} else {
			adv = true
		}
	}
	if len(casterEff.AttackAdv) > 0 {
		adv = true
	}
	if len(casterEff.AttackDis) > 0 {
		dis = true
	}
	out := map[string]any{
		"campaign": opts.Campaign, "caster": opts.Caster, "spell": opts.Spell.Name,
		"spell_level": baseLevel, "slot_level": slotLevel, "slot_used": slotUsed, "pact": opts.Pact,
		"ritual": opts.Ritual, "concentration": opts.Spell.Concentration,
		"inspiration_used": inspUsed, "analysis": res, "notes": notes,
		"caster_condition_effects": casterEff.Notes(),
	}
	results := []map[string]any{}
	targets := opts.Targets
	if len(targets) == 0 && (res.HealExpr != "" || len(res.SelfConditions) > 0) && res.Attack == false && res.SaveAbility == "" {
		if res.HealExpr != "" {
			targets = []string{opts.Caster}
		}
	}
	damageExpr := normalizeHealExpr(res.DamageExpr, abilityMod)
	healExpr := normalizeHealExpr(res.HealExpr, abilityMod)

	applyTargetConditions := func(target, on string, row map[string]any) {
		applied := []string{}
		for _, tc := range res.TargetConditions {
			if tc.On == on || tc.On == "any" {
				if s.applyCondition(opts.Campaign, target, tc.Name, opts.Spell.Name) {
					applied = append(applied, tc.Name)
				}
			}
		}
		if len(applied) > 0 {
			existing, _ := row["conditions_applied"].([]string)
			row["conditions_applied"] = append(existing, applied...)
		}
	}

	switch {
	case res.Projectiles > 0 && !res.Attack:
		// Auto-hit multi-projectile spell (e.g., Magic Missile).
		damageType := res.DamageType
		if damageType == "" {
			damageType = "force"
		}
		if len(targets) == 0 {
			notes = append(notes, "multi-projectile spell has no target; pass target/targets")
		}
		projRows := []map[string]any{}
		for i := 0; i < res.Projectiles; i++ {
			target := opts.Caster
			if len(targets) > 0 {
				target = targets[i%len(targets)]
			}
			dmg, derr := s.roller.Roll(damageExpr, dice.Options{})
			if derr != nil {
				return nil, derr
			}
			row := map[string]any{"projectile": i + 1, "target": target, "auto_hit": true, "damage": dmg.Total, "damage_type": damageType}
			if damageExpr == "" {
				row["damage"] = 0
			} else {
				row["applied"] = s.applyDamage(opts.Campaign, target, dmg.Total, damageType, opts.Apply, &notes)
				applyTargetConditions(target, "hit", row)
				applyTargetConditions(target, "any", row)
			}
			projRows = append(projRows, row)
		}
		results = projRows
		out["projectiles"] = projRows

	case res.Projectiles > 0 && res.Attack:
		// Multi-attack spell (e.g., Scorching Ray, Eldritch Blast).
		attackBonus := abilityMod + pb
		damageType := res.DamageType
		if damageType == "" {
			damageType = "force"
		}
		projRows := []map[string]any{}
		for i := 0; i < res.Projectiles; i++ {
			target := ""
			if len(targets) > 0 {
				target = targets[i%len(targets)]
			}
			if target == "" {
				notes = append(notes, "spell attack has no target; pass target/targets")
				continue
			}
			ac := s.targetAC(opts.Campaign, target, opts.AC)
			if ac <= 0 {
				notes = append(notes, fmt.Sprintf("target %q AC unknown; pass ac", target))
				projRows = append(projRows, map[string]any{"projectile": i + 1, "target": target, "error": "AC unknown"})
				continue
			}
			roll, rerr := s.rollD20(attackBonus, adv, dis)
			if rerr != nil {
				return nil, rerr
			}
			hit := roll.Crit || (!roll.Fumble && roll.Total >= ac)
			row := map[string]any{"projectile": i + 1, "target": target, "ac": ac, "attack_total": roll.Total, "hit": hit, "crit": roll.Crit, "fumble": roll.Fumble}
			if hit && damageExpr != "" {
				expr := damageExpr
				if roll.Crit {
					expr = doubleSpellDice(expr)
				}
				dmg, derr := s.roller.Roll(expr, dice.Options{})
				if derr != nil {
					return nil, derr
				}
				row["damage_expr"] = expr
				row["damage"] = dmg.Total
				row["damage_type"] = damageType
				row["applied"] = s.applyDamage(opts.Campaign, target, dmg.Total, damageType, opts.Apply, &notes)
				applyTargetConditions(target, "hit", row)
			} else if hit {
				applyTargetConditions(target, "hit", row)
			}
			projRows = append(projRows, row)
		}
		results = projRows
		out["projectiles"] = projRows

	case res.Attack:
		attackBonus := abilityMod + pb
		damageType := res.DamageType
		if damageType == "" {
			damageType = "force"
		}
		melee := res.AttackType == "melee"
		if len(targets) == 0 {
			notes = append(notes, "spell attack has no target; pass target/targets")
		}
		for _, target := range targets {
			ac := s.targetAC(opts.Campaign, target, opts.AC)
			if ac <= 0 {
				notes = append(notes, fmt.Sprintf("target %q AC unknown; pass ac", target))
				results = append(results, map[string]any{"target": target, "error": "AC unknown"})
				continue
			}
			tEff := s.targetConditionEffects(opts.Campaign, target)
			tAdv, tDis := adv, dis
			if len(tEff.IncomingAttackAdv) > 0 {
				tAdv = true
			}
			if len(tEff.IncomingAttackDis) > 0 {
				tDis = true
			}
			if tAdv && tDis {
				tAdv, tDis = false, false
			}
			roll, rerr := s.rollD20(attackBonus, tAdv, tDis)
			if rerr != nil {
				return nil, rerr
			}
			hit := roll.Crit || (!roll.Fumble && roll.Total >= ac)
			crit := roll.Crit
			if hit && melee && len(tEff.AutoCritMelee) > 0 {
				crit = true
			}
			row := map[string]any{"target": target, "ac": ac, "attack_total": roll.Total, "hit": hit, "crit": crit, "fumble": roll.Fumble, "target_condition_effects": tEff.Notes()}
			if hit && damageExpr != "" {
				expr := damageExpr
				if crit {
					expr = doubleSpellDice(expr)
				}
				dmg, derr := s.roller.Roll(expr, dice.Options{})
				if derr != nil {
					return nil, derr
				}
				row["damage_expr"] = expr
				row["damage"] = dmg.Total
				row["damage_type"] = damageType
				row["applied"] = s.applyDamage(opts.Campaign, target, dmg.Total, damageType, opts.Apply, &notes)
			}
			if hit {
				applyTargetConditions(target, "hit", row)
			}
			results = append(results, row)
		}

	case res.SaveAbility != "":
		dc := 8 + pb + abilityMod
		out["save_dc"] = dc
		out["save_ability"] = res.SaveAbility
		damageType := res.DamageType
		if damageType == "" {
			if res.DamageExpr != "" {
				damageType = "force"
			}
		}
		baseDamage := 0
		if damageExpr != "" {
			dmg, derr := s.roller.Roll(damageExpr, dice.Options{})
			if derr != nil {
				return nil, derr
			}
			baseDamage = dmg.Total
			out["damage_expr"] = damageExpr
			out["damage_roll"] = dmg.Total
		}
		if len(targets) == 0 {
			notes = append(notes, "save spell has no target; pass target/targets")
		}
		for _, target := range targets {
			saveMod := opts.SaveModifier
			if opts.TargetSaveModifiers != nil {
				if v, ok := opts.TargetSaveModifiers[target]; ok {
					saveMod = v
				}
			}
			tEff := s.targetConditionEffects(opts.Campaign, target)
			if ch, cerr := s.sheets.Get(opts.Campaign, target); cerr == nil {
				scores := spellScores(ch.Stats)
				saveMod = rules5e.SaveModifier(res.SaveAbility, scores, ch.SavingThrows, rules5e.ProficiencyBonus(ch.Level))
			}
			if tEff.SaveAutoFail(res.SaveAbility) {
				row := map[string]any{"target": target, "modifier": saveMod, "save_total": 0, "auto_fail": true, "success": false, "condition_effects": tEff.Notes()}
				if baseDamage > 0 {
					row["damage"] = baseDamage
					row["damage_type"] = damageType
					row["applied"] = s.applyDamage(opts.Campaign, target, baseDamage, damageType, opts.Apply, &notes)
				}
				applyTargetConditions(target, "fail", row)
				applyTargetConditions(target, "any", row)
				results = append(results, row)
				continue
			}
			sDis := tEff.SaveHasDisadvantage(res.SaveAbility)
			roll, rerr := s.rollD20(saveMod, false, sDis)
			if rerr != nil {
				return nil, rerr
			}
			success := roll.Total >= dc
			row := map[string]any{"target": target, "save_total": roll.Total, "save_modifier": saveMod, "success": success, "disadvantage": sDis}
			if len(tEff.Notes()) > 0 {
				row["condition_effects"] = tEff.Notes()
			}
			if baseDamage > 0 {
				amount := baseDamage
				if success {
					if res.SaveHalf {
						amount = baseDamage / 2
					} else {
						amount = 0
					}
				}
				row["damage"] = amount
				row["damage_type"] = damageType
				if amount > 0 {
					row["applied"] = s.applyDamage(opts.Campaign, target, amount, damageType, opts.Apply, &notes)
				} else {
					row["applied"] = false
				}
			}
			if !success {
				applyTargetConditions(target, "fail", row)
			}
			applyTargetConditions(target, "any", row)
			results = append(results, row)
		}

	case healExpr != "":
		healRoll, herr := s.roller.Roll(healExpr, dice.Options{})
		if herr != nil {
			return nil, herr
		}
		healTotal := healRoll.Total
		out["heal_expr"] = healExpr
		out["heal_roll"] = healTotal
		for _, target := range targets {
			row := map[string]any{
				"target": target, "heal": healTotal,
				"applied": s.applyHeal(opts.Campaign, target, healTotal, opts.Apply, &notes),
			}
			applyTargetConditions(target, "any", row)
			results = append(results, row)
		}

	default:
		// Utility / control spell without damage/heal.
		for _, target := range targets {
			row := map[string]any{"target": target}
			applyTargetConditions(target, "any", row)
			applyTargetConditions(target, "fail", row)
			results = append(results, row)
		}
		if res.DamageExpr == "" && res.HealExpr == "" {
			notes = append(notes, "utility spell: no attack/save/damage/heal parsed; apply narratively")
		}
	}
	// Self conditions apply once.
	selfApplied := []string{}
	for _, cond := range res.SelfConditions {
		if s.applyCondition(opts.Campaign, opts.Caster, cond, opts.Spell.Name) {
			selfApplied = append(selfApplied, cond)
		}
	}
	if len(selfApplied) > 0 {
		out["self_conditions_applied"] = selfApplied
	}
	out["targets"] = results
	out["notes"] = notes
	out["description"] = opts.Spell.Description
	out["higher_level"] = opts.Spell.HigherLevel
	visibility := opts.Visibility
	if visibility == "" {
		visibility = play.VisibilityPlayer
	}
	if s.store != nil {
		summary := fmt.Sprintf("%s casts %s", opts.Caster, opts.Spell.Name)
		if slotUsed {
			summary += fmt.Sprintf(" using a level %d slot", slotLevel)
		} else if opts.Ritual {
			summary += " as a ritual"
		}
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: opts.Campaign, Kind: "spell_cast", Actor: opts.Caster, Text: summary,
			Data: map[string]any{"spell": opts.Spell.Name, "slot_level": slotLevel, "targets": results, "save_dc": out["save_dc"], "projectiles": res.Projectiles, "self_conditions": selfApplied},
			Visibility: visibility, Refs: append([]string{opts.Spell.Name}, targets...),
		})
	}
	return out, nil
}

// AbilityModForCharacter returns the modifier for a character's spellcasting ability.
func AbilityModForCharacter(c *domain.Character) int {
	ability := c.SpellcastingAbility
	if ability == "" {
		ability = rules5e.SpellcastingAbility(c.Class)
	}
	return rules5e.Modifier(abilityScore(c, ability))
}

func spellScores(s domain.Stats) map[string]int {
	return map[string]int{"str": s.STR, "dex": s.DEX, "con": s.CON, "int": s.INT, "wis": s.WIS, "cha": s.CHA}
}
