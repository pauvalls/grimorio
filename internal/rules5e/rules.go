// Package rules5e contains the SRD-derived class tables used by the Grimorio
// character sheet, level-up and spell-slot systems.
//
// Content is intentionally limited to a playable SRD subset: class hit dice,
// saving throws, spell slots, spell lists (levels 0-3 curated), cantrip/spell
// counts, class features per level and XP thresholds. Class names follow the
// repository convention (Spanish lowercase, no accents).
package rules5e

import "strings"

// Casting progression kinds.
type CastingType string

const (
	CasterNone CastingType = "none"
	CasterFull CastingType = "full"
	CasterHalf CastingType = "half"
	CasterPact CastingType = "pact"
)

// FeatureDef describes a class feature gained at a level.
type FeatureDef struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Recharge    string `json:"recharge,omitempty"` // "short" or "long"
	UsesMax     int    `json:"uses_max,omitempty"`
}

// SpellDef is a spell in a class list.
type SpellDef struct {
	Name   string `json:"name"`
	Level  int    `json:"level"`
	School string `json:"school,omitempty"`
}

// ClassInfo is the static rules table for one class.
type ClassInfo struct {
	Name         string
	Aliases      []string
	HitDie       int
	Primary      []string
	Saves        []string
	Caster       CastingType
	SpellAbility string
	Cantrips     [21]int
	SpellsKnown  [21]int // 0 for non-caster or prepared casters
	Features     map[int][]FeatureDef
	Spells       []SpellDef
}

// Skills maps each skill key to its governing ability.
var Skills = map[string]string{
	"athletics":       "str",
	"acrobatics":      "dex",
	"sleight_of_hand": "dex",
	"stealth":         "dex",
	"arcana":          "int",
	"history":         "int",
	"investigation":   "int",
	"nature":          "int",
	"religion":        "int",
	"animal_handling": "wis",
	"insight":         "wis",
	"medicine":        "wis",
	"perception":      "wis",
	"survival":        "wis",
	"deception":       "cha",
	"intimidation":    "cha",
	"performance":     "cha",
	"persuasion":      "cha",
}

// XPThresholds is the XP required to reach each level (index = level).
var XPThresholds = []int{
	0, 0, 300, 900, 2700, 6500, 14000, 23000, 34000, 48000, 64000,
	85000, 100000, 120000, 140000, 165000, 195000, 225000, 265000, 305000, 355000,
}

// XPForLevel returns the cumulative XP threshold for a level (1-20).
func XPForLevel(level int) int {
	if level < 1 {
		return 0
	}
	if level >= len(XPThresholds) {
		return XPThresholds[len(XPThresholds)-1]
	}
	return XPThresholds[level]
}

// LevelForXP returns the highest level whose threshold is <= xp (1-20).
func LevelForXP(xp int) int {
	lvl := 1
	for l := 2; l <= 20; l++ {
		if xp >= XPThresholds[l] {
			lvl = l
		}
	}
	return lvl
}

// ProficiencyBonus returns the proficiency bonus for a level.
func ProficiencyBonus(level int) int {
	if level < 1 {
		return 2
	}
	return 2 + (level-1)/4
}

// IsASILever returns true if the class gets an Ability Score Improvement at level.
func IsASILevel(class string, level int) bool {
	switch NormalizeClass(class) {
	case "guerrero":
		return level == 4 || level == 6 || level == 8 || level == 12 || level == 14 || level == 16 || level == 19
	case "picaro":
		return level == 4 || level == 8 || level == 10 || level == 12 || level == 16 || level == 19
	default:
		return level == 4 || level == 8 || level == 12 || level == 16 || level == 19
	}
}

func arr(vals ...int) [21]int {
	var a [21]int
	for i := 0; i < len(vals) && i < len(a); i++ {
		a[i] = vals[i]
	}
	return a
}

func f(name, desc, recharge string, uses int) FeatureDef {
	return FeatureDef{Name: name, Description: desc, Recharge: recharge, UsesMax: uses}
}

var classes = map[string]*ClassInfo{
	"guerrero": {
		Name: "guerrero", Aliases: []string{"fighter"}, HitDie: 10, Primary: []string{"str", "con", "dex"},
		Saves: []string{"str", "con"}, Caster: CasterNone,
		Features: map[int][]FeatureDef{
			1:  {f("Fighting Style", "Choose a combat specialty.", "", 0), f("Second Wind", "Regain 1d10 + level HP as a bonus action.", "short", 1)},
			2:  {f("Action Surge", "Take one additional action.", "short", 1)},
			3:  {f("Martial Archetype", "Choose a fighter archetype.", "", 0)},
			4:  {f("Ability Score Improvement", "Increase ability scores or take a feat.", "", 0)},
			5:  {f("Extra Attack", "Attack twice when taking the Attack action.", "", 0)},
			7:  {f("Martial Archetype Feature", "Archetype feature.", "", 0)},
			9:  {f("Indomitable", "Reroll a failed saving throw.", "long", 1)},
			10: {f("Martial Archetype Feature", "Archetype feature.", "", 0)},
			11: {f("Extra Attack (2)", "Attack three times when taking the Attack action.", "", 0)},
			13: {f("Indomitable (2 uses)", "Reroll failed saving throws twice per long rest.", "long", 2)},
			15: {f("Martial Archetype Feature", "Archetype feature.", "", 0)},
			17: {f("Action Surge (2 uses)", "Action Surge twice per short rest.", "short", 2), f("Indomitable (3 uses)", "Reroll failed saving throws three times per long rest.", "long", 3)},
			18: {f("Martial Archetype Feature", "Archetype feature.", "", 0)},
			20: {f("Extra Attack (3)", "Attack four times when taking the Attack action.", "", 0)},
		},
	},
	"barbaro": {
		Name: "barbaro", Aliases: []string{"barbarian"}, HitDie: 12, Primary: []string{"str", "con", "dex"},
		Saves: []string{"str", "con"}, Caster: CasterNone,
		Features: map[int][]FeatureDef{
			1:  {f("Rage", "Gain resistance, extra damage and advantage on Strength checks (uses scale with level).", "long", 2), f("Unarmored Defense", "AC = 10 + DEX + CON when unarmored.", "", 0)},
			2:  {f("Reckless Attack", "Advantage on Strength attacks, attacks against you have advantage.", "", 0), f("Danger Sense", "Advantage on DEX saves against visible effects.", "", 0)},
			3:  {f("Primal Path", "Choose a barbarian path.", "", 0)},
			4:  {f("Ability Score Improvement", "Increase ability scores or take a feat.", "", 0)},
			5:  {f("Extra Attack", "Attack twice when taking the Attack action.", "", 0), f("Fast Movement", "+10 ft speed when not wearing heavy armor.", "", 0)},
			6:  {f("Primal Path Feature", "Path feature.", "", 0)},
			7:  {f("Feral Instinct", "Advantage on initiative; can act while surprised if you rage.", "", 0)},
			9:  {f("Brutal Critical (1 die)", "Roll one extra weapon die on crits.", "", 0)},
			10: {f("Primal Path Feature", "Path feature.", "", 0)},
			11: {f("Relentless Rage", "Drop to 1 HP instead of 0 while raging.", "", 0)},
			13: {f("Brutal Critical (2 dice)", "Roll two extra weapon dice on crits.", "", 0)},
			14: {f("Primal Path Feature", "Path feature.", "", 0)},
			15: {f("Persistent Rage", "Rage lasts until you fall unconscious or end it.", "", 0)},
			17: {f("Brutal Critical (3 dice)", "Roll three extra weapon dice on crits.", "", 0)},
			18: {f("Indomitable Might", "Minimum Strength checks equal your Strength score.", "", 0)},
			20: {f("Primal Champion", "+4 STR and CON, maximum 24.", "", 0)},
		},
	},
	"mago": {
		Name: "mago", Aliases: []string{"wizard"}, HitDie: 6, Primary: []string{"int", "con", "dex"},
		Saves: []string{"int", "wis"}, Caster: CasterFull, SpellAbility: "int",
		Cantrips: arr(0, 3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5),
		Features: map[int][]FeatureDef{
			1:  {f("Spellcasting", "Cast wizard spells using Intelligence.", "", 0), f("Arcane Recovery", "Recover spell slots on a short rest once per day.", "long", 1)},
			2:  {f("Arcane Tradition", "Choose an arcane tradition.", "", 0)},
			3:  {f("Arcane Tradition Feature", "Tradition feature.", "", 0)},
			4:  {f("Ability Score Improvement", "Increase ability scores or take a feat.", "", 0)},
			6:  {f("Arcane Tradition Feature", "Tradition feature.", "", 0)},
			10: {f("Arcane Tradition Feature", "Tradition feature.", "", 0)},
			14: {f("Arcane Tradition Feature", "Tradition feature.", "", 0)},
			18: {f("Spell Mastery", "Cast one 1st and one 2nd level spell at will.", "", 0)},
			20: {f("Signature Spells", "Two 3rd level spells always prepared and cast free once per rest.", "short", 1)},
		},
	},
	"clerigo": {
		Name: "clerigo", Aliases: []string{"cleric"}, HitDie: 8, Primary: []string{"wis", "con", "str"},
		Saves: []string{"wis", "cha"}, Caster: CasterFull, SpellAbility: "wis",
		Cantrips: arr(0, 3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5),
		Features: map[int][]FeatureDef{
			1:  {f("Spellcasting", "Cast cleric spells using Wisdom.", "", 0), f("Divine Domain", "Choose a divine domain.", "", 0)},
			2:  {f("Channel Divinity", "Channel divine energy once per short rest.", "short", 1), f("Divine Domain Feature", "Domain feature.", "", 0)},
			4:  {f("Ability Score Improvement", "Increase ability scores or take a feat.", "", 0)},
			5:  {f("Destroy Undead (CR 1/2)", "Turn weak undead outright.", "", 0)},
			6:  {f("Channel Divinity (2 uses)", "Channel Divinity twice per short rest.", "short", 2), f("Divine Domain Feature", "Domain feature.", "", 0)},
			8:  {f("Destroy Undead (CR 1)", "Turn undead up to CR 1 outright.", "", 0)},
			10: {f("Divine Intervention", "Call for divine aid once per long rest.", "long", 1)},
			11: {f("Destroy Undead (CR 2)", "Turn undead up to CR 2 outright.", "", 0)},
			14: {f("Destroy Undead (CR 3)", "Turn undead up to CR 3 outright.", "", 0)},
			17: {f("Destroy Undead (CR 4)", "Turn undead up to CR 4 outright.", "", 0)},
			18: {f("Channel Divinity (3 uses)", "Channel Divinity three times per short rest.", "short", 3)},
			20: {f("Divine Intervention Improvement", "Divine intervention succeeds automatically.", "", 0)},
		},
	},
	"druida": {
		Name: "druida", Aliases: []string{"druid"}, HitDie: 8, Primary: []string{"wis", "con", "dex"},
		Saves: []string{"int", "wis"}, Caster: CasterFull, SpellAbility: "wis",
		Cantrips: arr(0, 2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4),
		Features: map[int][]FeatureDef{
			1:  {f("Druidic", "Secret druidic language.", "", 0), f("Spellcasting", "Cast druid spells using Wisdom.", "", 0)},
			2:  {f("Wild Shape", "Transform into a beast (CR 1/4, no flying/swimming).", "short", 2), f("Druid Circle", "Choose a druid circle.", "", 0)},
			4:  {f("Wild Shape Improvement", "Beast forms up to CR 1/2.", "", 0)},
			6:  {f("Druid Circle Feature", "Circle feature.", "", 0)},
			8:  {f("Wild Shape Improvement", "Beast forms up to CR 1.", "", 0)},
			10: {f("Druid Circle Feature", "Circle feature.", "", 0)},
			14: {f("Druid Circle Feature", "Circle feature.", "", 0)},
			18: {f("Timeless Body", "Age slowly and cannot be aged magically.", "", 0), f("Beast Spells", "Cast spells in Wild Shape.", "", 0)},
			20: {f("Archdruid", "Unlimited Wild Shape uses.", "", 0)},
		},
	},
	"bardo": {
		Name: "bardo", Aliases: []string{"bard"}, HitDie: 8, Primary: []string{"cha", "dex", "con"},
		Saves: []string{"dex", "cha"}, Caster: CasterFull, SpellAbility: "cha",
		Cantrips:    arr(0, 2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4),
		SpellsKnown: arr(0, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 15, 15, 16, 18, 19, 19, 20, 22, 22, 22),
		Features: map[int][]FeatureDef{
			1:  {f("Spellcasting", "Cast bard spells using Charisma.", "", 0), f("Bardic Inspiration", "Inspire an ally (d6).", "short", 0)},
			2:  {f("Jack of All Trades", "Add half proficiency to untrained checks.", "", 0), f("Song of Rest", "Allies regain extra HP on short rest (d6).", "", 0)},
			3:  {f("Bard College", "Choose a bard college.", "", 0), f("Expertise", "Double proficiency on two skills.", "", 0)},
			5:  {f("Bardic Inspiration (d8)", "Inspiration die becomes d8.", "", 0), f("Font of Inspiration", "Regain Bardic Inspiration on a short rest.", "short", 1)},
			6:  {f("Countercharm", "Give allies advantage against charm/fright.", "", 0), f("Bard College Feature", "College feature.", "", 0)},
			9:  {f("Song of Rest (d8)", "Song of Rest die becomes d8.", "", 0)},
			10: {f("Bardic Inspiration (d10)", "Inspiration die becomes d10.", "", 0), f("Magical Secrets", "Learn two spells from any class.", "", 0), f("Expertise", "Double proficiency on two more skills.", "", 0)},
			13: {f("Song of Rest (d10)", "Song of Rest die becomes d10.", "", 0)},
			14: {f("Bard College Feature", "College feature.", "", 0), f("Magical Secrets", "Learn two more spells from any class.", "", 0)},
			15: {f("Bardic Inspiration (d12)", "Inspiration die becomes d12.", "", 0)},
			17: {f("Song of Rest (d12)", "Song of Rest die becomes d12.", "", 0)},
			18: {f("Magical Secrets", "Learn two more spells from any class.", "", 0)},
			20: {f("Superior Inspiration", "Regain one Bardic Inspiration when rolling initiative.", "", 0)},
		},
	},
	"hechicero": {
		Name: "hechicero", Aliases: []string{"sorcerer"}, HitDie: 6, Primary: []string{"cha", "con", "dex"},
		Saves: []string{"con", "cha"}, Caster: CasterFull, SpellAbility: "cha",
		Cantrips:    arr(0, 4, 4, 4, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6),
		SpellsKnown: arr(0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 12, 13, 13, 14, 14, 15, 15, 15, 15),
		Features: map[int][]FeatureDef{
			1:  {f("Spellcasting", "Cast sorcerer spells using Charisma.", "", 0), f("Sorcerous Origin", "Choose a sorcerous origin.", "", 0)},
			2:  {f("Font of Magic", "Convert sorcery points into spell slots and back.", "", 0)},
			3:  {f("Metamagic", "Choose two metamagic options.", "", 0)},
			6:  {f("Sorcerous Origin Feature", "Origin feature.", "", 0)},
			10: {f("Metamagic", "Choose one more metamagic option.", "", 0)},
			14: {f("Sorcerous Origin Feature", "Origin feature.", "", 0)},
			17: {f("Metamagic", "Choose one more metamagic option.", "", 0)},
			18: {f("Sorcerous Origin Feature", "Origin feature.", "", 0)},
			20: {f("Sorcerous Restoration", "Regain 4 sorcery points on a short rest.", "short", 1)},
		},
	},
	"brujo": {
		Name: "brujo", Aliases: []string{"warlock"}, HitDie: 8, Primary: []string{"cha", "con", "dex"},
		Saves: []string{"wis", "cha"}, Caster: CasterPact, SpellAbility: "cha",
		Cantrips:    arr(0, 2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4),
		SpellsKnown: arr(0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15),
		Features: map[int][]FeatureDef{
			1:  {f("Otherworldly Patron", "Choose a patron.", "", 0), f("Pact Magic", "Cast warlock spells using Charisma; slots return on a short rest.", "short", 0)},
			2:  {f("Eldritch Invocations", "Learn two eldritch invocations.", "", 0), f("Eldritch Invocation", "Learn another invocation.", "", 0)},
			3:  {f("Pact Boon", "Choose a pact boon.", "", 0)},
			5:  {f("Eldritch Invocation", "Learn another invocation.", "", 0)},
			6:  {f("Otherworldly Patron Feature", "Patron feature.", "", 0)},
			7:  {f("Eldritch Invocation", "Learn another invocation.", "", 0)},
			9:  {f("Eldritch Invocation", "Learn another invocation.", "", 0)},
			10: {f("Otherworldly Patron Feature", "Patron feature.", "", 0)},
			11: {f("Mystic Arcanum (6th)", "Cast one 6th-level spell once per long rest.", "long", 1)},
			12: {f("Eldritch Invocation", "Learn another invocation.", "", 0)},
			13: {f("Mystic Arcanum (7th)", "Cast one 7th-level spell once per long rest.", "long", 2)},
			14: {f("Otherworldly Patron Feature", "Patron feature.", "", 0)},
			15: {f("Mystic Arcanum (8th)", "Cast one 8th-level spell once per long rest.", "long", 3)},
			17: {f("Mystic Arcanum (9th)", "Cast one 9th-level spell once per long rest.", "long", 4)},
			20: {f("Eldritch Master", "Regain all pact slots by entreating your patron (1 minute, 1/long rest).", "long", 1)},
		},
	},
	"paladin": {
		Name: "paladin", Aliases: []string{}, HitDie: 10, Primary: []string{"str", "cha", "con"},
		Saves: []string{"wis", "cha"}, Caster: CasterHalf, SpellAbility: "cha",
		Features: map[int][]FeatureDef{
			1:  {f("Divine Sense", "Sense celestials, fiends and undead nearby.", "", 0), f("Lay on Hands", "Heal a pool of HP equal to 5 x level.", "long", 1)},
			2:  {f("Fighting Style", "Choose a combat specialty.", "", 0), f("Spellcasting", "Cast paladin spells using Charisma.", "", 0), f("Divine Smite", "Spend a spell slot to deal extra radiant damage on a hit.", "", 0)},
			3:  {f("Divine Health", "Immune to disease.", "", 0), f("Sacred Oath", "Choose a sacred oath.", "", 0)},
			5:  {f("Extra Attack", "Attack twice when taking the Attack action.", "", 0)},
			6:  {f("Aura of Protection", "Allies add your Charisma modifier to saving throws.", "", 0)},
			7:  {f("Sacred Oath Feature", "Oath feature.", "", 0)},
			10: {f("Aura of Courage", "Allies within 10 ft cannot be frightened.", "", 0)},
			11: {f("Improved Divine Smite", "Melee hits deal +1d8 radiant damage.", "", 0)},
			14: {f("Cleansing Touch", "End one spell on yourself or an ally.", "", 0)},
			15: {f("Sacred Oath Feature", "Oath feature.", "", 0)},
			18: {f("Aura Improvements", "Aura ranges increase to 30 ft.", "", 0)},
			20: {f("Sacred Oath Feature", "Oath capstone feature.", "", 0)},
		},
	},
	"ranger": {
		Name: "ranger", Aliases: []string{}, HitDie: 10, Primary: []string{"dex", "wis", "con"},
		Saves: []string{"str", "dex"}, Caster: CasterHalf, SpellAbility: "wis",
		SpellsKnown: arr(0, 0, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11),
		Features: map[int][]FeatureDef{
			1:  {f("Favored Enemy", "Choose a type of favored enemy.", "", 0), f("Natural Explorer", "Choose a favored terrain.", "", 0)},
			2:  {f("Fighting Style", "Choose a combat specialty.", "", 0), f("Spellcasting", "Cast ranger spells using Wisdom.", "", 0)},
			3:  {f("Ranger Archetype", "Choose a ranger archetype.", "", 0), f("Primeval Awareness", "Sense creature types nearby.", "", 0)},
			5:  {f("Extra Attack", "Attack twice when taking the Attack action.", "", 0)},
			6:  {f("Favored Enemy Improvement", "Choose another favored enemy and terrain.", "", 0)},
			7:  {f("Ranger Archetype Feature", "Archetype feature.", "", 0)},
			8:  {f("Land's Stride", "Move through nonmagical difficult terrain without penalty.", "", 0)},
			10: {f("Hide in Plain Sight", "Camouflage yourself for a bonus to Stealth.", "", 0)},
			11: {f("Ranger Archetype Feature", "Archetype feature.", "", 0)},
			14: {f("Vanish", "Hide as a bonus action and cannot be tracked nonmagically.", "", 0)},
			15: {f("Ranger Archetype Feature", "Archetype feature.", "", 0)},
			18: {f("Feral Senses", "No disadvantage against unseen creatures; sense invisible creatures within 30 ft.", "", 0)},
			20: {f("Foe Slayer", "Add Wisdom modifier to attack or damage against a favored enemy.", "", 0)},
		},
	},
	"picaro": {
		Name: "picaro", Aliases: []string{"rogue"}, HitDie: 8, Primary: []string{"dex", "con", "cha"},
		Saves: []string{"dex", "int"}, Caster: CasterNone,
		Features: map[int][]FeatureDef{
			1:  {f("Expertise", "Double proficiency on two skills.", "", 0), f("Sneak Attack", "Deal extra 1d6 damage when you have advantage or an ally nearby.", "", 0), f("Thieves' Cant", "Secret rogue slang and signs.", "", 0)},
			2:  {f("Cunning Action", "Dash, Disengage or Hide as a bonus action.", "", 0)},
			3:  {f("Roguish Archetype", "Choose a roguish archetype.", "", 0)},
			5:  {f("Uncanny Dodge", "Halve damage from one attack per turn.", "", 0)},
			6:  {f("Expertise", "Double proficiency on two more skills.", "", 0)},
			7:  {f("Evasion", "Take half or no damage from DEX saves.", "", 0)},
			9:  {f("Roguish Archetype Feature", "Archetype feature.", "", 0)},
			11: {f("Reliable Talent", "Treat trained skill rolls of 9 or lower as 10.", "", 0)},
			13: {f("Roguish Archetype Feature", "Archetype feature.", "", 0)},
			14: {f("Blindsense", "Sense hidden or invisible creatures within 10 ft.", "", 0)},
			15: {f("Slippery Mind", "Gain proficiency in Wisdom saving throws.", "", 0)},
			17: {f("Roguish Archetype Feature", "Archetype feature.", "", 0)},
			18: {f("Elusive", "No attack roll has advantage against you.", "", 0)},
			20: {f("Stroke of Luck", "Turn a missed attack or failed check into a 20 once per short rest.", "short", 1)},
		},
	},
	"monje": {
		Name: "monje", Aliases: []string{"monk"}, HitDie: 8, Primary: []string{"dex", "wis", "con"},
		Saves: []string{"str", "dex"}, Caster: CasterNone,
		Features: map[int][]FeatureDef{
			1:  {f("Unarmored Defense", "AC = 10 + DEX + WIS when unarmored.", "", 0), f("Martial Arts", "Use DEX for unarmed strikes and martial weapons; martial arts die d4.", "", 0)},
			2:  {f("Ki", "Use ki points to fuel monk abilities (2 points).", "short", 2), f("Unarmored Movement", "+10 ft speed when unarmored.", "", 0)},
			3:  {f("Monastic Tradition", "Choose a monastic tradition.", "", 0), f("Deflect Missiles", "Reduce ranged weapon damage and throw it back.", "", 0)},
			4:  {f("Slow Fall", "Reduce falling damage by 5 x level.", "", 0)},
			5:  {f("Extra Attack", "Attack twice when taking the Attack action.", "", 0), f("Stunning Strike", "Spend 1 ki to stun a target you hit.", "", 0)},
			6:  {f("Ki-Empowered Strikes", "Unarmed strikes count as magical.", "", 0), f("Monastic Tradition Feature", "Tradition feature.", "", 0)},
			7:  {f("Evasion", "Take half or no damage from DEX saves.", "", 0), f("Stillness of Mind", "End one charm or fear effect on yourself.", "", 0)},
			10: {f("Purity of Body", "Immune to disease and poison.", "", 0)},
			11: {f("Monastic Tradition Feature", "Tradition feature.", "", 0)},
			13: {f("Tongue of the Sun and Moon", "Understand all spoken languages.", "", 0)},
			14: {f("Diamond Soul", "Proficiency in all saving throws; spend 1 ki to reroll a save.", "", 0)},
			15: {f("Timeless Body", "Age slowly and no longer need food or water.", "", 0)},
			17: {f("Monastic Tradition Feature", "Tradition feature.", "", 0)},
			18: {f("Empty Body", "Turn invisible and astral project (4 ki).", "", 0)},
			20: {f("Perfect Self", "Regain 4 ki points when rolling initiative with none left.", "", 0)},
		},
	},
}

// paladinSpellNames is the SRD 5.1 paladin spell list.
var paladinSpellNames = []string{
	"Bless", "Command", "Cure Wounds", "Detect Evil and Good", "Detect Magic",
	"Detect Poison and Disease", "Divine Favor", "Heroism", "Protection from Evil and Good",
	"Purify Food and Drink", "Shield of Faith", "Aid", "Branding Smite", "Find Steed",
	"Lesser Restoration", "Locate Object", "Magic Weapon", "Protection from Poison",
	"Zone of Truth", "Create Food and Water", "Daylight", "Dispel Magic", "Magic Circle",
	"Remove Curse", "Revivify", "Banishment", "Death Ward", "Locate Creature",
	"Dispel Evil and Good", "Geas", "Raise Dead",
}

func classSpells(c *ClassInfo) []SpellDef {
	if c == nil {
		return nil
	}
	if c.Name == "paladin" {
		out := make([]SpellDef, 0, len(paladinSpellNames))
		for _, name := range paladinSpellNames {
			if sp, ok := srdSpellByName[strings.ToLower(name)]; ok {
				out = append(out, SpellDef{Name: sp.Name, Level: sp.Level, School: sp.School})
			}
		}
		return out
	}
	// Use the complete embedded SRD spell list for each SRD class.
	if full := srdSpellDefsByClass[c.Name]; len(full) > 0 {
		out := make([]SpellDef, len(full))
		copy(out, full)
		return out
	}
	if len(c.Spells) == 0 {
		return nil
	}
	out := make([]SpellDef, len(c.Spells))
	copy(out, c.Spells)
	return out
}

// NormalizeClass returns the canonical (Spanish, lowercase, no accents) class
// name or "" if unknown.
func NormalizeClass(input string) string {
	s := classKey(input)
	if _, ok := classes[s]; ok {
		return s
	}
	if c, ok := lookupCustom(s); ok {
		return c.Name
	}
	for name, info := range classes {
		for _, alias := range info.Aliases {
			if classKey(alias) == s {
				return name
			}
		}
	}
	return ""
}

// Class returns the rules table for a class name (nil if unknown). It checks
// the built-in classes first and then the homebrew/custom registry.
func Class(input string) *ClassInfo {
	name := NormalizeClass(input)
	if name == "" {
		return nil
	}
	if c, ok := classes[name]; ok {
		return c
	}
	if c, ok := lookupCustom(name); ok {
		return c
	}
	return nil
}

// HitDieForClass returns the class hit die (0 if unknown).
func HitDieForClass(input string) int {
	if c := Class(input); c != nil {
		return c.HitDie
	}
	return 0
}

// SavesForClass returns the saving throw proficiencies.
func SavesForClass(input string) []string {
	if c := Class(input); c != nil {
		return append([]string(nil), c.Saves...)
	}
	return nil
}

// SpellcastingAbility returns the spellcasting ability key or "".
func SpellcastingAbility(input string) string {
	if c := Class(input); c != nil {
		return c.SpellAbility
	}
	return ""
}

// CasterType returns the casting progression kind for a class.
func CasterType(input string) CastingType {
	if c := Class(input); c != nil {
		return c.Caster
	}
	return CasterNone
}

// IsSpellcaster reports whether the class has spellcasting.
func IsSpellcaster(input string) bool {
	c := Class(input)
	return c != nil && c.Caster != CasterNone
}

// fullSlotTable implements the standard full-caster slot progression.
var fullSlotTable = [21][10]int{
	{},
	{0, 2},
	{0, 3},
	{0, 4, 2},
	{0, 4, 3},
	{0, 4, 3, 2},
	{0, 4, 3, 3},
	{0, 4, 3, 3, 1},
	{0, 4, 3, 3, 2},
	{0, 4, 3, 3, 3, 1},
	{0, 4, 3, 3, 3, 2},
	{0, 4, 3, 3, 3, 2, 1},
	{0, 4, 3, 3, 3, 2, 1},
	{0, 4, 3, 3, 3, 2, 1, 1},
	{0, 4, 3, 3, 3, 2, 1, 1},
	{0, 4, 3, 3, 3, 2, 1, 1, 1},
	{0, 4, 3, 3, 3, 2, 1, 1, 1},
	{0, 4, 3, 3, 3, 2, 1, 1, 1, 1},
	{0, 4, 3, 3, 3, 3, 1, 1, 1, 1},
	{0, 4, 3, 3, 3, 3, 2, 1, 1, 1},
	{0, 4, 3, 3, 3, 3, 2, 2, 1, 1},
}

// SpellSlots returns the maximum spell slots per spell level (1-9) for a class
// and class level. Warlock pact magic is returned separately by PactMagic.
func SpellSlots(input string, level int) map[int]int {
	c := Class(input)
	if c == nil || level < 1 || level > 20 {
		return nil
	}
	switch c.Caster {
	case CasterFull:
		return slotsFromRow(fullSlotTable[level])
	case CasterHalf:
		if level < 2 {
			return nil
		}
		idx := (level + 1) / 2
		if idx > 20 {
			idx = 20
		}
		return slotsFromRow(fullSlotTable[idx])
	default:
		return nil
	}
}

func slotsFromRow(row [10]int) map[int]int {
	out := map[int]int{}
	for i := 1; i < len(row); i++ {
		if row[i] > 0 {
			out[i] = row[i]
		}
	}
	return out
}

// PactMagic returns the pact slot count and slot level for a warlock.
func PactMagic(input string, level int) (count, slotLevel int) {
	c := Class(input)
	if c == nil || c.Caster != CasterPact || level < 1 {
		return 0, 0
	}
	switch {
	case level == 1:
		count = 1
	case level <= 10:
		count = 2
	case level <= 16:
		count = 3
	default:
		count = 4
	}
	switch {
	case level <= 2:
		slotLevel = 1
	case level <= 4:
		slotLevel = 2
	case level <= 6:
		slotLevel = 3
	case level <= 8:
		slotLevel = 4
	default:
		slotLevel = 5
	}
	return count, slotLevel
}

// MaxSpellLevel returns the highest spell level the class can cast at level
// (0 if no spellcasting yet).
func MaxSpellLevel(input string, level int) int {
	c := Class(input)
	if c == nil {
		return 0
	}
	if c.Caster == CasterPact {
		_, sl := PactMagic(input, level)
		return sl
	}
	slots := SpellSlots(input, level)
	max := 0
	for lvl := range slots {
		if lvl > max {
			max = lvl
		}
	}
	return max
}

// CantripsKnown returns the cantrip count for a class at level.
func CantripsKnown(input string, level int) int {
	c := Class(input)
	if c == nil || level < 1 || level > 20 {
		return 0
	}
	return c.Cantrips[level]
}

// SpellsKnownLimit returns the number of leveled spells a character of this
// class and level may have known (known casters) or prepared (prepared
// casters), given the spellcasting ability modifier.
func SpellsKnownLimit(input string, level int, abilityMod int) int {
	c := Class(input)
	if c == nil || c.Caster == CasterNone || level < 1 {
		return 0
	}
	switch c.Name {
	case "mago", "clerigo", "druida":
		n := level + abilityMod
		if n < 1 {
			n = 1
		}
		return n
	case "paladin", "ranger":
		if level < 2 {
			return 0
		}
		n := level/2 + abilityMod
		if n < 1 {
			n = 1
		}
		return n
	}
	if level > 20 {
		level = 20
	}
	return c.SpellsKnown[level]
}

// RefreshUses returns a copy of the feature with level-scaled uses refreshed.
// It is used on level-up for features already on the sheet.
func RefreshUses(def FeatureDef, level int) FeatureDef {
	switch {
	case strings.HasPrefix(def.Name, "Rage"):
		uses := 2
		switch {
		case level >= 17:
			uses = 6
		case level >= 12:
			uses = 5
		case level >= 6:
			uses = 4
		case level >= 3:
			uses = 3
		}
		def.UsesMax = uses
	case strings.HasPrefix(def.Name, "Channel Divinity"):
		uses := 1
		switch {
		case level >= 18:
			uses = 3
		case level >= 6:
			uses = 2
		}
		def.UsesMax = uses
	case strings.HasPrefix(def.Name, "Action Surge"):
		if level >= 17 {
			def.UsesMax = 2
		} else {
			def.UsesMax = 1
		}
	case strings.HasPrefix(def.Name, "Indomitable"):
		uses := 1
		if level >= 17 {
			uses = 3
		} else if level >= 13 {
			uses = 2
		}
		def.UsesMax = uses
	case strings.HasPrefix(def.Name, "Wild Shape"):
		def.UsesMax = 2
	}
	return def
}

// FeaturesForLevel returns the features gained when reaching level.
func FeaturesForLevel(input string, level int) []FeatureDef {
	c := Class(input)
	if c == nil {
		return nil
	}
	defs := c.Features[level]
	out := make([]FeatureDef, len(defs))
	copy(out, defs)
	for i := range out {
		out[i] = RefreshUses(out[i], level)
	}
	return out
}

// SpellsForLevel returns the curated spell list for a class as definitions.
func SpellList(input string) []SpellDef {
	c := Class(input)
	if c == nil {
		return nil
	}
	all := classSpells(c)
	out := make([]SpellDef, len(all))
	copy(out, all)
	return out
}

// DesiredSpells returns the cantrips and leveled spells a character should
// have at class level and spellcasting ability modifier, based on the class
// list, cantrip count, spells-known/prepared limit and max spell level.
func DesiredSpells(input string, level, abilityMod int) (cantrips []SpellDef, leveled []SpellDef) {
	c := Class(input)
	if c == nil || c.Caster == CasterNone {
		return nil, nil
	}
	maxLevel := MaxSpellLevel(input, level)
	cantripLimit := CantripsKnown(input, level)
	allSpells := classSpells(c)
	for _, sp := range allSpells {
		if sp.Level == 0 && len(cantrips) < cantripLimit {
			cantrips = append(cantrips, sp)
		}
	}
	spellLimit := SpellsKnownLimit(input, level, abilityMod)
	// Pick leveled spells round-robin from the highest accessible spell level
	// down, so a level-3 caster gets a mix of 2nd and 1st level spells instead
	// of only the first spells in list order.
	byLevel := map[int][]SpellDef{}
	for _, sp := range allSpells {
		if sp.Level >= 1 && sp.Level <= maxLevel {
			byLevel[sp.Level] = append(byLevel[sp.Level], sp)
		}
	}
	cursor := map[int]int{}
	for len(leveled) < spellLimit {
		added := false
		for lvl := maxLevel; lvl >= 1 && len(leveled) < spellLimit; lvl-- {
			list := byLevel[lvl]
			if cursor[lvl] < len(list) {
				leveled = append(leveled, list[cursor[lvl]])
				cursor[lvl]++
				added = true
			}
		}
		if !added {
			break
		}
	}
	return cantrips, leveled
}

// Modifier computes an ability modifier from a score.
func Modifier(score int) int { return (score - 10) / 2 }

// SkillModifier computes the total modifier for a skill key given ability
// scores and proficiency flags. Untrained = ability mod; proficient = ability
// mod + PB.
func SkillModifier(skill string, scores map[string]int, proficient map[string]bool, pb int) int {
	ability, ok := Skills[strings.ToLower(skill)]
	if !ok {
		return 0
	}
	mod := Modifier(scores[ability])
	if proficient[strings.ToLower(skill)] {
		mod += pb
	}
	return mod
}

// SaveModifier computes the saving throw modifier for an ability.
func SaveModifier(ability string, scores map[string]int, proficient []string, pb int) int {
	mod := Modifier(scores[strings.ToLower(ability)])
	for _, p := range proficient {
		if strings.EqualFold(p, ability) {
			mod += pb
			break
		}
	}
	return mod
}
