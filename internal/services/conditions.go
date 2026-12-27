package services

import (
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
)

// ConditionEffects summarizes the mechanical consequences of SRD 5e conditions
// (Appendix A) and exhaustion (SRD 5.1/5.2.1 rules).
type ConditionEffects struct {
	AttackAdv         []string // reasons the creature has advantage on its own attacks
	AttackDis         []string // reasons the creature has disadvantage on its own attacks
	IncomingAttackAdv []string // reasons attacks against the creature have advantage
	IncomingAttackDis []string // reasons attacks against the creature have disadvantage
	CheckDis          []string // reasons ability checks have disadvantage
	SaveDis           []string // reasons all saving throws have disadvantage (exhaustion 3+)
	DexSaveDis        []string // reasons Dexterity saves have disadvantage (restrained)
	AutoFailSave      []string // abilities (str/dex) that auto-fail
	AutoCritMelee     []string // reasons melee hits against it are critical (paralyzed, unconscious)
	CannotAct         []string // incapacitated-like reasons
	SpeedZero         []string
}

func (e *ConditionEffects) addReason(list *[]string, reason string) {
	for _, r := range *list {
		if r == reason {
			return
		}
	}
	*list = append(*list, reason)
}

// EffectsFromCharacter derives condition effects from a character's conditions
// and exhaustion level.
func EffectsFromCharacter(c *domain.Character) ConditionEffects {
	if c == nil {
		return ConditionEffects{}
	}
	names := make([]string, 0, len(c.Conditions))
	for _, cond := range c.Conditions {
		names = append(names, cond.Name)
	}
	eff := EffectsFromNames(names, c.Exhaustion)
	return eff
}

// EffectsFromNames derives condition effects from condition names (used for
// combatants that have no full character sheet).
func EffectsFromNames(names []string, exhaustion int) ConditionEffects {
	eff := ConditionEffects{}
	has := func(want string) bool {
		for _, n := range names {
			low := strings.ToLower(strings.TrimSpace(n))
			if low == want {
				return true
			}
			// exhaustion-N condition names from combat sync
			if want == "exhaustion" && strings.HasPrefix(low, "exhaustion-") {
				return true
			}
		}
		return false
	}
	// Exhaustion levels.
	if exhaustion <= 0 {
		for _, n := range names {
			low := strings.ToLower(strings.TrimSpace(n))
			if strings.HasPrefix(low, "exhaustion-") {
				if lvl := int(low[len("exhaustion-"):][0] - '0'); lvl > exhaustion {
					exhaustion = lvl
				}
			}
		}
	}
	if exhaustion >= 1 {
		eff.addReason(&eff.CheckDis, "exhaustion: disadvantage on ability checks")
	}
	if exhaustion >= 3 {
		eff.addReason(&eff.AttackDis, "exhaustion: disadvantage on attack rolls")
		eff.addReason(&eff.SaveDis, "exhaustion: disadvantage on saving throws")
	}
	if exhaustion >= 5 {
		eff.addReason(&eff.SpeedZero, "exhaustion: speed reduced to 0")
	}
	if has("poisoned") {
		eff.addReason(&eff.AttackDis, "poisoned: disadvantage on attack rolls")
		eff.addReason(&eff.CheckDis, "poisoned: disadvantage on ability checks")
	}
	if has("blinded") {
		eff.addReason(&eff.AttackDis, "blinded: disadvantage on attack rolls")
		eff.addReason(&eff.IncomingAttackAdv, "blinded: attacks against it have advantage")
	}
	if has("frightened") {
		eff.addReason(&eff.AttackDis, "frightened: disadvantage on attack rolls while the source of fear is in sight")
		eff.addReason(&eff.CheckDis, "frightened: disadvantage on ability checks while the source of fear is in sight")
	}
	if has("restrained") {
		eff.addReason(&eff.AttackDis, "restrained: disadvantage on attack rolls")
		eff.addReason(&eff.IncomingAttackAdv, "restrained: attacks against it have advantage")
		eff.addReason(&eff.DexSaveDis, "restrained: disadvantage on Dexterity saving throws")
		eff.addReason(&eff.SpeedZero, "restrained: speed becomes 0")
	}
	if has("prone") {
		eff.addReason(&eff.AttackDis, "prone: disadvantage on attack rolls")
	}
	if has("invisible") {
		eff.addReason(&eff.AttackAdv, "invisible: advantage on attack rolls")
		eff.addReason(&eff.IncomingAttackDis, "invisible: attacks against it have disadvantage")
	}
	if has("grappled") {
		eff.addReason(&eff.SpeedZero, "grappled: speed becomes 0")
	}
	if has("stunned") {
		eff.addReason(&eff.CannotAct, "stunned: incapacitated")
		eff.addReason(&eff.IncomingAttackAdv, "stunned: attacks against it have advantage")
		eff.addReason(&eff.AutoFailSave, "str")
		eff.addReason(&eff.AutoFailSave, "dex")
		eff.addReason(&eff.SpeedZero, "stunned: can't move")
	}
	if has("paralyzed") {
		eff.addReason(&eff.CannotAct, "paralyzed: incapacitated, can't move or speak")
		eff.addReason(&eff.IncomingAttackAdv, "paralyzed: attacks against it have advantage")
		eff.addReason(&eff.AutoFailSave, "str")
		eff.addReason(&eff.AutoFailSave, "dex")
		eff.addReason(&eff.AutoCritMelee, "paralyzed: melee hits within 5 feet are critical")
		eff.addReason(&eff.SpeedZero, "paralyzed: can't move")
	}
	if has("petrified") {
		eff.addReason(&eff.CannotAct, "petrified: incapacitated and unaware")
		eff.addReason(&eff.IncomingAttackAdv, "petrified: attacks against it have advantage")
		eff.addReason(&eff.AutoFailSave, "str")
		eff.addReason(&eff.AutoFailSave, "dex")
		eff.addReason(&eff.SpeedZero, "petrified: can't move")
	}
	if has("unconscious") {
		eff.addReason(&eff.CannotAct, "unconscious: incapacitated and unaware")
		eff.addReason(&eff.IncomingAttackAdv, "unconscious: attacks against it have advantage")
		eff.addReason(&eff.AutoFailSave, "str")
		eff.addReason(&eff.AutoFailSave, "dex")
		eff.addReason(&eff.AutoCritMelee, "unconscious: melee hits within 5 feet are critical")
		eff.addReason(&eff.SpeedZero, "unconscious: can't move")
	}
	if has("incapacitated") {
		eff.addReason(&eff.CannotAct, "incapacitated: can't take actions or reactions")
	}
	sort.Strings(eff.AutoFailSave)
	return eff
}

// HasAny reports whether any condition effect applies.
func (e ConditionEffects) HasAny() bool {
	return len(e.AttackAdv)+len(e.AttackDis)+len(e.IncomingAttackAdv)+len(e.IncomingAttackDis)+
		len(e.CheckDis)+len(e.SaveDis)+len(e.DexSaveDis)+len(e.AutoFailSave)+
		len(e.AutoCritMelee)+len(e.CannotAct)+len(e.SpeedZero) > 0
}

// Notes returns a flat list of condition effect reasons for tool output.
func (e ConditionEffects) Notes() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, list := range [][]string{e.AttackAdv, e.AttackDis, e.IncomingAttackAdv, e.IncomingAttackDis, e.CheckDis, e.SaveDis, e.DexSaveDis, e.AutoCritMelee, e.CannotAct, e.SpeedZero} {
		for _, r := range list {
			if !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	for _, ab := range e.AutoFailSave {
		out = append(out, "auto-fail "+ab+" saving throws")
	}
	return out
}

// SaveAutoFail reports whether a saving throw for ability automatically fails.
func (e ConditionEffects) SaveAutoFail(ability string) bool {
	for _, ab := range e.AutoFailSave {
		if strings.EqualFold(ab, ability) {
			return true
		}
	}
	return false
}

// SaveHasDisadvantage reports whether a saving throw for ability has disadvantage.
func (e ConditionEffects) SaveHasDisadvantage(ability string) bool {
	if len(e.SaveDis) > 0 {
		return true
	}
	if strings.EqualFold(ability, "dex") && len(e.DexSaveDis) > 0 {
		return true
	}
	return false
}
