package rules5e

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// SpellResolution is the mechanical summary parsed from a spell description so
// the server can resolve casting without an LLM reading the prose.
type SpellResolution struct {
	Attack           bool             `json:"attack"`
	AttackType       string           `json:"attack_type,omitempty"` // melee, ranged
	SaveAbility      string           `json:"save_ability,omitempty"`
	SaveHalf         bool             `json:"save_half,omitempty"`
	DamageExpr       string           `json:"damage_expr,omitempty"`
	DamageType       string           `json:"damage_type,omitempty"`
	HealExpr         string           `json:"heal_expr,omitempty"`
	Area             bool             `json:"area,omitempty"`
	Projectiles      int              `json:"projectiles,omitempty"`
	TargetConditions []SpellCondition `json:"target_conditions,omitempty"`
	SelfConditions   []string         `json:"self_conditions,omitempty"`
	Ritual           bool             `json:"ritual,omitempty"`
	Notes            []string         `json:"notes,omitempty"`
}

// SpellCondition is a condition applied by a spell. On is "fail", "hit",
// "any" (target, no save) or "self".
type SpellCondition struct {
	Name string `json:"name"`
	On   string `json:"on"`
}

var spellConditionOverrides = map[string][]SpellCondition{
	"hold person":              {{Name: "paralyzed", On: "fail"}},
	"hold monster":             {{Name: "paralyzed", On: "fail"}},
	"charm person":             {{Name: "charmed", On: "fail"}},
	"charm monster":            {{Name: "charmed", On: "fail"}},
	"fear":                     {{Name: "frightened", On: "fail"}},
	"blindness/deafness":       {{Name: "blinded", On: "fail"}},
	"web":                      {{Name: "restrained", On: "fail"}},
	"entangle":                 {{Name: "restrained", On: "fail"}},
	"grease":                   {{Name: "prone", On: "fail"}},
	"command":                  {{Name: "prone", On: "fail"}},
	"tasha's hideous laughter": {{Name: "prone", On: "fail"}, {Name: "incapacitated", On: "fail"}},
	"sleep":                    {{Name: "unconscious", On: "any"}},
	"bane":                     {{Name: "bane", On: "fail"}},
	"bless":                    {{Name: "blessed", On: "any"}},
	"faerie fire":              {{Name: "faerie fire", On: "fail"}},
	"guiding bolt":             {{Name: "guiding bolt", On: "hit"}},
	"vicious mockery":          {{Name: "vicious mockery", On: "fail"}},
	"slow":                     {{Name: "slowed", On: "fail"}},
	"haste":                    {{Name: "hasted", On: "any"}},
	"invisibility":             {{Name: "invisible", On: "any"}},
	"fly":                      {{Name: "flying", On: "any"}},
	"color spray":              {{Name: "blinded", On: "fail"}},
	"stinking cloud":           {{Name: "poisoned", On: "fail"}},
	"confusion":                {{Name: "confused", On: "fail"}},
	"dominate person":          {{Name: "charmed", On: "fail"}},
	"dominate monster":         {{Name: "charmed", On: "fail"}},
	"flesh to stone":           {{Name: "restrained", On: "fail"}},
	"banishment":               {{Name: "banished", On: "fail"}},
	"eyebite":                  {{Name: "frightened", On: "fail"}},
}

var spellSelfOverrides = map[string][]string{
	"shield":                        {"shielded"},
	"mage armor":                    {"mage armor"},
	"mirror image":                  {"mirror image"},
	"blur":                          {"blurred"},
	"see invisibility":              {"see invisibility"},
	"detect magic":                  {"detect magic"},
	"detect thoughts":               {"detect thoughts"},
	"stoneskin":                     {"stoneskin"},
	"true seeing":                   {"true seeing"},
	"foresight":                     {"foresight"},
	"fly":                           {"flying"},
	"invisibility":                  {"invisible"},
	"greater invisibility":          {"invisible"},
	"haste":                         {"hasted"},
	"protection from evil and good": {"protected from evil and good"},
	"shield of faith":               {"shield of faith"},
}

var spellProjectileBase = map[string]int{
	"magic missile":  3,
	"scorching ray":  3,
	"eldritch blast": 1,
}

var (
	reSaveAbility = regexp.MustCompile(`(strength|dexterity|constitution|intelligence|wisdom|charisma) saving throw`)
	reDamage      = regexp.MustCompile(`(\d+d\d+(?:\s*\+\s*\d+)?)\s*(?:(acid|bludgeoning|cold|fire|force|lightning|necrotic|piercing|poison|psychic|radiant|slashing|thunder)\s+)?damage`)
	reDealsDice   = regexp.MustCompile(`deals?\s+(\d+d\d+(?:\s*\+\s*\d+)?)`)
	reTakesDice   = regexp.MustCompile(`takes?\s+(\d+d\d+(?:\s*\+\s*\d+)?)`)
	reHealDice    = regexp.MustCompile(`(?:regains?|restores?)\s+(\d+d\d+(?:\s*\+\s*(?:your spellcasting ability modifier|\d+))?)\s+hit points`)
	reHealFlat    = regexp.MustCompile(`(?:regains?|restores?)\s+(\d+)\s+hit points`)
	reHealEqualTo = regexp.MustCompile(`hit points equal to\s+(\d+d\d+(?:\s*\+\s*(?:your spellcasting ability modifier|\d+))?)`)
	reUpcastDice  = regexp.MustCompile(`(?:increases?|adds?)\s+by\s+(\d+d\d+)`)
	reCantripStep = regexp.MustCompile(`increases?\s+by\s+(\d+d\d+)\s+at\s+5th level`)
)

func abilityKey(word string) string {
	switch strings.ToLower(word) {
	case "strength":
		return "str"
	case "dexterity":
		return "dex"
	case "constitution":
		return "con"
	case "intelligence":
		return "int"
	case "wisdom":
		return "wis"
	case "charisma":
		return "cha"
	}
	return ""
}

func normalizeDice(expr string) string {
	expr = strings.ReplaceAll(expr, " ", "")
	return expr
}

func parseDamage(lower string) (expr, dtype string) {
	if m := reDamage.FindStringSubmatch(lower); m != nil {
		return normalizeDice(m[1]), m[2]
	}
	if m := reDealsDice.FindStringSubmatch(lower); m != nil {
		expr = normalizeDice(m[1])
		// Look for a damage type right after "X force damage" on the same sentence.
		idx := strings.Index(lower, m[0])
		tail := lower[idx:]
		if tm := regexp.MustCompile(`(acid|bludgeoning|cold|fire|force|lightning|necrotic|piercing|poison|psychic|radiant|slashing|thunder)\s+damage`).FindStringSubmatch(tail); tm != nil {
			dtype = tm[1]
		}
		return expr, dtype
	}
	if m := reTakesDice.FindStringSubmatch(lower); m != nil {
		return normalizeDice(m[1]), ""
	}
	return "", ""
}

func parseHeal(lower string) string {
	if m := reHealDice.FindStringSubmatch(lower); m != nil {
		return strings.ReplaceAll(m[1], " ", "")
	}
	if m := reHealEqualTo.FindStringSubmatch(lower); m != nil {
		return strings.ReplaceAll(m[1], " ", "")
	}
	if m := reHealFlat.FindStringSubmatch(lower); m != nil {
		return m[1]
	}
	return ""
}

// ScaleDiceExpr adds addExpr `times` times to baseExpr (e.g. 8d6 + 1d6*2 = 10d6).
func ScaleDiceExpr(base, add string, times int) string {
	if times <= 0 || add == "" {
		return base
	}
	if base == "" {
		return add
	}
	parse := func(expr string) (count int, sides, mod int, ok bool) {
		expr = strings.ReplaceAll(expr, " ", "")
		parts := strings.SplitN(expr, "d", 2)
		if len(parts) != 2 {
			return 0, 0, 0, false
		}
		c := 1
		if parts[0] != "" {
			v, err := strconv.Atoi(parts[0])
			if err != nil {
				return 0, 0, 0, false
			}
			c = v
		}
		rest := parts[1]
		sidesStr := rest
		mod = 0
		if idx := strings.IndexAny(rest, "+-"); idx >= 0 {
			sidesStr = rest[:idx]
			if mv, err := strconv.Atoi(rest[idx:]); err == nil {
				mod = mv
			}
		}
		s, err := strconv.Atoi(sidesStr)
		if err != nil {
			return 0, 0, 0, false
		}
		return c, s, mod, true
	}
	bc, bs, bm, bok := parse(base)
	ac, as, am, aok := parse(add)
	if bok && aok && bs == as {
		total := bc + ac*times
		out := fmt.Sprintf("%dd%d", total, bs)
		if am != 0 {
			bm += am * times
		}
		if bm > 0 {
			out += fmt.Sprintf("+%d", bm)
		} else if bm < 0 {
			out += strconv.Itoa(bm)
		}
		return out
	}
	parts := []string{base}
	for i := 0; i < times; i++ {
		parts = append(parts, add)
	}
	return strings.Join(parts, "+")
}

// AnalyzeSpell parses the spell prose into a mechanical resolution, scaling
// damage/healing for the slot level (and caster level for cantrips).
func AnalyzeSpell(sp SRDSpell, slotLevel, casterLevel int) SpellResolution {
	res := SpellResolution{}
	lower := strings.ToLower(sp.Description)
	if strings.Contains(lower, "spell attack") {
		res.Attack = true
		if strings.Contains(lower, "ranged spell attack") {
			res.AttackType = "ranged"
		} else if strings.Contains(lower, "melee spell attack") {
			res.AttackType = "melee"
		}
	}
	if m := reSaveAbility.FindStringSubmatch(lower); m != nil {
		res.SaveAbility = abilityKey(m[1])
	}
	if res.SaveAbility != "" {
		if strings.Contains(lower, "half as much damage") || strings.Contains(lower, "half damage") || strings.Contains(lower, "takes half as much") {
			res.SaveHalf = true
		}
	}
	res.DamageExpr, res.DamageType = parseDamage(lower)
	res.HealExpr = parseHeal(lower)
	res.Ritual = sp.Ritual
	if strings.Contains(lower, "each creature") || strings.Contains(lower, "creature of your choice") || strings.Contains(lower, "within a") || strings.Contains(lower, "sphere") || strings.Contains(lower, "cone") || strings.Contains(lower, "line") {
		res.Area = true
	}
	key := strings.ToLower(strings.TrimSpace(sp.Name))
	if conds, ok := spellConditionOverrides[key]; ok {
		for _, c := range conds {
			res.TargetConditions = append(res.TargetConditions, c)
		}
	}
	if selfConds, ok := spellSelfOverrides[key]; ok {
		res.SelfConditions = append(res.SelfConditions, selfConds...)
	}
	if base, ok := spellProjectileBase[key]; ok {
		switch key {
		case "magic missile":
			extra := 0
			if slotLevel > 1 {
				extra = slotLevel - 1
			}
			res.Projectiles = base + extra
		case "scorching ray":
			extra := 0
			if slotLevel > 2 {
				extra = slotLevel - 2
			}
			res.Projectiles = base + extra
		case "eldritch blast":
			beams := 1
			if casterLevel >= 17 {
				beams = 4
			} else if casterLevel >= 11 {
				beams = 3
			} else if casterLevel >= 5 {
				beams = 2
			}
			res.Projectiles = beams
		}
	}
	// Upcast scaling (levels 1-9).
	if sp.Level > 0 && slotLevel > sp.Level && strings.TrimSpace(sp.HigherLevel) != "" {
		hl := strings.ToLower(sp.HigherLevel)
		if strings.Contains(hl, "for each slot level above") || strings.Contains(hl, "for each slot level higher") {
			add := ""
			if m := reUpcastDice.FindStringSubmatch(hl); m != nil {
				add = normalizeDice(m[1])
			}
			times := slotLevel - sp.Level
			if add != "" {
				if res.DamageExpr != "" {
					res.DamageExpr = ScaleDiceExpr(res.DamageExpr, add, times)
				}
				if res.HealExpr != "" {
					res.HealExpr = ScaleDiceExpr(res.HealExpr, add, times)
				}
			} else {
				res.Notes = append(res.Notes, "upcast scaling text present but no dice expression parsed")
			}
		}
	}
	// Cantrip scaling by caster level.
	if sp.Level == 0 && casterLevel >= 5 && res.DamageExpr != "" && !strings.Contains(res.DamageExpr, "your") {
		steps := 0
		if casterLevel >= 17 {
			steps = 3
		} else if casterLevel >= 11 {
			steps = 2
		} else if casterLevel >= 5 {
			steps = 1
		}
		add := ""
		if m := reCantripStep.FindStringSubmatch(lower); m != nil {
			add = normalizeDice(m[1])
		} else {
			// Default: add one die of the same size per tier.
			if idx := strings.Index(res.DamageExpr, "d"); idx >= 0 {
				rest := res.DamageExpr[idx:]
				if i := strings.IndexAny(rest[1:], "+-"); i >= 0 {
					rest = rest[:i+1]
				}
				add = "1" + rest
			}
		}
		if add != "" {
			res.DamageExpr = ScaleDiceExpr(res.DamageExpr, add, steps)
		}
	}
	if res.Attack && res.DamageExpr == "" && res.HealExpr == "" {
		res.Notes = append(res.Notes, "spell attack with no damage dice parsed; resolve narratively")
	}
	if !res.Attack && res.SaveAbility == "" && res.DamageExpr == "" && res.HealExpr == "" {
		res.Notes = append(res.Notes, "utility spell: no attack/save/damage/heal parsed; apply narratively")
	}
	return res
}

// IsPreparedCaster reports whether the class must prepare spells (PHB).
func IsPreparedCaster(class string) bool {
	switch NormalizeClass(class) {
	case "mago", "clerigo", "druida", "paladin", "artifice":
		return true
	}
	return false
}

// CasterLevelContribution returns the effective caster level contributed by
// class levels for multiclass spell slots (PHB multiclassing rules).
func CasterLevelContribution(class string, classLevel int) int {
	if classLevel <= 0 {
		return 0
	}
	switch NormalizeClass(class) {
	case "mago", "clerigo", "druida", "bardo", "hechicero":
		return classLevel
	case "paladin", "ranger":
		return classLevel / 2
	case "artifice":
		return (classLevel + 1) / 2
	}
	return 0
}

// MulticlassSpellSlots returns the shared spell slots for a combined caster
// level (full caster equivalent) using the standard spell slot table.
func MulticlassSpellSlots(fullCasterLevel int) map[int]int {
	if fullCasterLevel < 1 {
		return nil
	}
	if fullCasterLevel > 20 {
		fullCasterLevel = 20
	}
	return slotsFromRow(fullSlotTable[fullCasterLevel])
}
