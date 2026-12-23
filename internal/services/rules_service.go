package services

import (
	"fmt"
	"sort"
	"strings"
)

// RuleEntry is one PHB/SRD quick-reference entry.
type RuleEntry struct {
	Category string   `json:"category"` // condition, action, concept
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Effects  []string `json:"effects,omitempty"`
	Source   string   `json:"source"`
}

// RulesService provides a local quick reference of PHB conditions, combat
// actions and core rules (adapted from the open-source 5e SRD / PHB reference
// at https://5e.tools/book.html#phb).
type RulesService struct {
	entries []RuleEntry
}

// NewRulesService creates the rules reference service.
func NewRulesService() *RulesService {
	return &RulesService{entries: phbEntries()}
}

func phbEntries() []RuleEntry {
	return []RuleEntry{
		// ---- Conditions (PHB Appendix A) ----
		{Category: "condition", Name: "Blinded", Source: "PHB Appendix A", Summary: "Can't see; automatically fails sight-based checks.",
			Effects: []string{"A blinded creature can't see and automatically fails any ability check that requires sight.", "Attack rolls against the creature have advantage, and the creature's attack rolls have disadvantage."}},
		{Category: "condition", Name: "Charmed", Source: "PHB Appendix A", Summary: "Can't attack the charmer; charmer has advantage on social interaction.",
			Effects: []string{"A charmed creature can't attack the charmer or target the charmer with harmful abilities or magical effects.", "The charmer has advantage on any ability check to interact socially with the creature."}},
		{Category: "condition", Name: "Deafened", Source: "PHB Appendix A", Summary: "Can't hear; automatically fails hearing-based checks.",
			Effects: []string{"A deafened creature can't hear and automatically fails any ability check that requires hearing."}},
		{Category: "condition", Name: "Exhaustion", Source: "PHB Appendix A", Summary: "Six cumulative levels of exhaustion; each level has an effect; a long rest reduces it by 1.",
			Effects: []string{"Level 1: disadvantage on ability checks.", "Level 2: speed halved.", "Level 3: disadvantage on attack rolls and saving throws.", "Level 4: hit point maximum halved.", "Level 5: speed reduced to 0.", "Level 6: death."}},
		{Category: "condition", Name: "Frightened", Source: "PHB Appendix A", Summary: "Disadvantage while source of fear is in sight; can't willingly move closer to it.",
			Effects: []string{"A frightened creature has disadvantage on ability checks and attack rolls while the source of its fear is within line of sight.", "The creature can't willingly move closer to the source of its fear."}},
		{Category: "condition", Name: "Grappled", Source: "PHB Appendix A", Summary: "Speed becomes 0; ends if grappler is incapacitated or effect moves the target.",
			Effects: []string{"A grappled creature's speed becomes 0, and it can't benefit from bonuses to speed.", "The condition ends if the grappler is incapacitated or if an effect removes the grappled creature from the reach of the grappler."}},
		{Category: "condition", Name: "Incapacitated", Source: "PHB Appendix A", Summary: "Can't take actions or reactions.",
			Effects: []string{"An incapacitated creature can't take actions or reactions."}},
		{Category: "condition", Name: "Invisible", Source: "PHB Appendix A", Summary: "Impossible to see without magic or special sense; attacks against it have disadvantage.",
			Effects: []string{"An invisible creature is impossible to see without the aid of magic or a special sense.", "The creature's location can be detected by noise or tracks.", "Attack rolls against the creature have disadvantage, and the creature's attack rolls have advantage."}},
		{Category: "condition", Name: "Paralyzed", Source: "PHB Appendix A", Summary: "Incapacitated, can't move or speak, fails Strength/Dexterity saves; attacks against it have advantage and melee hits are critical.",
			Effects: []string{"A paralyzed creature is incapacitated and can't move or speak.", "The creature automatically fails Strength and Dexterity saving throws.", "Attack rolls against the creature have advantage.", "Any attack that hits the creature is a critical hit if the attacker is within 5 feet."}},
		{Category: "condition", Name: "Petrified", Source: "PHB Appendix A", Summary: "Transformed to stone; incapacitated, unaware, resistance to all damage, immune to poison and disease.",
			Effects: []string{"A petrified creature is transformed, along with nonmagical objects it is wearing or carrying, into a solid inanimate substance.", "It is incapacitated, can't move or speak, and is unaware of its surroundings.", "Attack rolls against the creature have advantage.", "The creature automatically fails Strength and Dexterity saving throws.", "The creature has resistance to all damage and is immune to poison and disease."}},
		{Category: "condition", Name: "Poisoned", Source: "PHB Appendix A", Summary: "Disadvantage on attack rolls and ability checks.",
			Effects: []string{"A poisoned creature has disadvantage on attack rolls and ability checks."}},
		{Category: "condition", Name: "Prone", Source: "PHB Appendix A", Summary: "Can only crawl; disadvantage on attack rolls; melee attacks against it have advantage, ranged have disadvantage.",
			Effects: []string{"A prone creature's only movement option is to crawl unless it stands up (costs half its speed).", "The creature has disadvantage on attack rolls.", "An attack roll against the creature has advantage if the attacker is within 5 feet; otherwise it has disadvantage."}},
		{Category: "condition", Name: "Restrained", Source: "PHB Appendix A", Summary: "Speed 0; attacks against it have advantage, its attacks have disadvantage, disadvantage on Dexterity saves.",
			Effects: []string{"A restrained creature's speed becomes 0, and it can't benefit from bonuses to speed.", "Attack rolls against the creature have advantage, and the creature's attack rolls have disadvantage.", "The creature has disadvantage on Dexterity saving throws."}},
		{Category: "condition", Name: "Stunned", Source: "PHB Appendix A", Summary: "Incapacitated, can't move, speaks falteringly, fails Strength/Dexterity saves; attacks against it have advantage.",
			Effects: []string{"A stunned creature is incapacitated, can't move, and can speak only falteringly.", "The creature automatically fails Strength and Dexterity saving throws.", "Attack rolls against the creature have advantage."}},
		{Category: "condition", Name: "Unconscious", Source: "PHB Appendix A", Summary: "Incapacitated, drops prone, unaware, drops items, fails Strength/Dexterity saves; attacks against it have advantage and melee hits crit.",
			Effects: []string{"An unconscious creature is incapacitated, can't move or speak, and is unaware of its surroundings.", "The creature drops whatever it's holding and falls prone.", "The creature automatically fails Strength and Dexterity saving throws.", "Attack rolls against the creature have advantage.", "Any attack that hits the creature is a critical hit if the attacker is within 5 feet."}},

		// ---- Combat actions (PHB Chapter 9) ----
		{Category: "action", Name: "Attack", Source: "PHB Ch. 9", Summary: "Make one melee or ranged attack (or more with Extra Attack)."},
		{Category: "action", Name: "Cast a Spell", Source: "PHB Ch. 9", Summary: "Cast a spell with a casting time of 1 action."},
		{Category: "action", Name: "Dash", Source: "PHB Ch. 9", Summary: "Gain extra movement for the current turn equal to your speed."},
		{Category: "action", Name: "Disengage", Source: "PHB Ch. 9", Summary: "Your movement doesn't provoke opportunity attacks for the rest of the turn."},
		{Category: "action", Name: "Dodge", Source: "PHB Ch. 9", Summary: "Until the start of your next turn, attacks against you have disadvantage (if you can see the attacker) and you make Dexterity saves with advantage; lost if incapacitated or speed 0."},
		{Category: "action", Name: "Help", Source: "PHB Ch. 9", Summary: "Aid an ally's ability check (advantage) or give an ally advantage on its next attack roll against a creature within 5 feet of you."},
		{Category: "action", Name: "Hide", Source: "PHB Ch. 9", Summary: "Make a Dexterity (Stealth) check to hide; DM compares it to passive Perception."},
		{Category: "action", Name: "Ready", Source: "PHB Ch. 9", Summary: "Choose a trigger and an action in response; use your reaction to take it. Concentration (like a spell) applies; readied spell slot is expended."},
		{Category: "action", Name: "Search", Source: "PHB Ch. 9", Summary: "Devote attention to finding something (Wisdom Perception or Intelligence Investigation)."},
		{Category: "action", Name: "Use an Object", Source: "PHB Ch. 9", Summary: "Interact with an object requiring an action, or use an item."},
		{Category: "action", Name: "Opportunity Attack", Source: "PHB Ch. 9", Summary: "Reaction melee attack when a hostile creature you can see leaves your reach. One reaction per round."},
		{Category: "action", Name: "Grapple", Source: "PHB Ch. 9", Summary: "Special melee attack: Strength (Athletics) vs target's Strength (Athletics) or Dexterity (Acrobatics); target at most one size larger; needs a free hand."},
		{Category: "action", Name: "Shove", Source: "PHB Ch. 9", Summary: "Special melee attack: Strength (Athletics) vs target's Strength (Athletics) or Dexterity (Acrobatics); knock prone or push 5 feet."},
		{Category: "action", Name: "Two-Weapon Fighting", Source: "PHB Ch. 9", Summary: "Light melee weapon in each hand: bonus action attack with the off-hand (no ability modifier to damage unless negative)."},
		{Category: "action", Name: "Mount or Dismount", Source: "PHB Ch. 9", Summary: "Move once per turn to mount/dismount a creature within 5 feet; costs half your movement."},

		// ---- Core concepts ----
		{Category: "concept", Name: "Advantage and Disadvantage", Source: "PHB Ch. 7", Summary: "Roll two d20 and keep the highest (advantage) or lowest (disadvantage). They don't stack; if both apply, cancel out."},
		{Category: "concept", Name: "Inspiration", Source: "PHB Ch. 4 / DMG p. 239", Summary: "A character with inspiration can spend it to gain advantage on one attack roll, ability check, or saving throw. Max one at a time."},
		{Category: "concept", Name: "Concentration", Source: "PHB Ch. 10", Summary: "Taking damage requires a Constitution saving throw, DC 10 or half damage taken (whichever is higher). Fail = spell ends. Casting another concentration spell ends the first."},
		{Category: "concept", Name: "Death Saving Throws", Source: "PHB Ch. 9", Summary: "At 0 HP, roll d20 at the start of each turn: 10+ is a success, 9- a failure. Three successes stabilize; three failures die. A natural 20 regains 1 HP; a natural 1 counts as two failures. Damage at 0 HP is a failure (crit = two); a single source equal to or exceeding max HP kills outright."},
		{Category: "concept", Name: "Cover", Source: "PHB Ch. 9", Summary: "Half cover +2 AC and Dexterity saves; three-quarters cover +5; total cover can't be targeted directly."},
		{Category: "concept", Name: "Difficult Terrain", Source: "PHB Ch. 9", Summary: "Each foot of movement costs 1 extra foot."},
		{Category: "concept", Name: "Surprise", Source: "PHB Ch. 9", Summary: "A surprised creature can't move or take an action on its first turn and can't take a reaction until that turn ends."},
		{Category: "concept", Name: "Passive Checks", Source: "PHB Ch. 7", Summary: "10 + all modifiers that normally apply to the check (e.g. passive Perception)."},
		{Category: "concept", Name: "Group Checks", Source: "PHB Ch. 7", Summary: "Everyone rolls; the group succeeds if at least half succeed."},
		{Category: "concept", Name: "Short Rest", Source: "PHB Ch. 8", Summary: "At least 1 hour of light activity; spend Hit Dice to recover HP; some features recharge."},
		{Category: "concept", Name: "Long Rest", Source: "PHB Ch. 8", Summary: "At least 8 hours, at most 2 hours of light activity/watch; regain all HP and half Hit Dice (min 1); no more than one long rest per 24 hours."},
		{Category: "concept", Name: "Initiative", Source: "PHB Ch. 9", Summary: "Dexterity check at the start of combat; order from highest to lowest; ties broken by Dexterity score (or DM)."},
		{Category: "concept", Name: "Bonus Action", Source: "PHB Ch. 9", Summary: "At most one bonus action per turn, only when a feature, spell or ability lets you take one."},
		{Category: "concept", Name: "Reactions", Source: "PHB Ch. 9", Summary: "One reaction per round; resets at the start of your turn."},
	}
}

// Lookup searches conditions, actions and rules concepts. An empty query
// returns the index list.
func (s *RulesService) Lookup(query string, limit int) map[string]any {
	query = strings.TrimSpace(query)
	if limit <= 0 {
		limit = 10
	}
	if query == "" || strings.EqualFold(query, "all") || strings.EqualFold(query, "index") {
		names := make([]map[string]any, 0, len(s.entries))
		for _, e := range s.entries {
			names = append(names, map[string]any{"category": e.Category, "name": e.Name, "summary": e.Summary})
		}
		return map[string]any{"query": query, "count": len(names), "results": names, "source": "PHB/SRD quick reference"}
	}
	tokens := strings.Fields(strings.ToLower(query))
	type scored struct {
		entry RuleEntry
		score int
	}
	var hits []scored
	for _, e := range s.entries {
		haystack := strings.ToLower(e.Name + " " + e.Summary + " " + strings.Join(e.Effects, " ") + " " + e.Category)
		score := 0
		for _, tok := range tokens {
			if len(tok) > 1 && strings.Contains(haystack, tok) {
				score++
			}
		}
		if strings.Contains(strings.ToLower(e.Name), strings.ToLower(query)) {
			score += 5
		}
		if score > 0 {
			hits = append(hits, scored{e, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].entry.Name < hits[j].entry.Name
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	results := make([]RuleEntry, 0, len(hits))
	for _, h := range hits {
		results = append(results, h.entry)
	}
	return map[string]any{"query": query, "count": len(results), "results": results, "source": "PHB/SRD quick reference"}
}

// Get returns one entry by exact name (case-insensitive).
func (s *RulesService) Get(name string) (RuleEntry, error) {
	for _, e := range s.entries {
		if strings.EqualFold(e.Name, name) {
			return e, nil
		}
	}
	return RuleEntry{}, fmt.Errorf("rule %q not found", name)
}
