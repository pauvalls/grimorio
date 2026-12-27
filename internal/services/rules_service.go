package services

import (
	"fmt"
	"sort"
	"strings"
)

// RuleEntry is one original SRD-compatible quick-reference entry.
type RuleEntry struct {
	Category string   `json:"category"` // condition, action, concept
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Effects  []string `json:"effects,omitempty"`
	Source   string   `json:"source"`
}

// RulesService provides a local quick reference of SRD 5.1/5.2.1-compatible
// conditions, combat actions and core rules. All wording is original Grimorio
// text written for this project.
type RulesService struct {
	entries []RuleEntry
}

// NewRulesService creates the rules reference service.
func NewRulesService() *RulesService {
	return &RulesService{entries: ruleEntries()}
}

const rulesSource = "Grimorio rules reference (SRD 5.1/5.2.1-compatible)"

func ruleEntries() []RuleEntry {
	return []RuleEntry{
		// ---- Conditions ----
		{Category: "condition", Name: "Blinded", Source: rulesSource, Summary: "Cannot see; fails sight-based checks automatically.",
			Effects: []string{"Sight-dependent ability checks fail automatically.", "Its attacks have disadvantage; attacks against it have advantage."}},
		{Category: "condition", Name: "Charmed", Source: rulesSource, Summary: "Cannot harm the charmer; the charmer has social leverage.",
			Effects: []string{"It cannot attack the charmer or include the charmer in harmful abilities or magical effects.", "The charmer has advantage on social interaction checks against it."}},
		{Category: "condition", Name: "Deafened", Source: rulesSource, Summary: "Cannot hear; fails hearing-based checks automatically.",
			Effects: []string{"Hearing-dependent ability checks fail automatically."}},
		{Category: "condition", Name: "Exhaustion", Source: rulesSource, Summary: "Six cumulative levels; each level adds an effect and a long rest removes one level.",
			Effects: []string{"Level 1: disadvantage on ability checks.", "Level 2: speed halved.", "Level 3: disadvantage on attack rolls and saving throws.", "Level 4: hit point maximum halved.", "Level 5: speed reduced to 0.", "Level 6: death."}},
		{Category: "condition", Name: "Frightened", Source: rulesSource, Summary: "Penalties while the fear source is visible; cannot willingly approach it.",
			Effects: []string{"Disadvantage on ability checks and attack rolls while the source of fear is in line of sight.", "Cannot willingly move closer to the source of fear."}},
		{Category: "condition", Name: "Grappled", Source: rulesSource, Summary: "Speed becomes 0 until the grapple ends.",
			Effects: []string{"Speed is 0 and it cannot benefit from speed bonuses.", "The grapple ends if the grappler is incapacitated or the target is moved out of reach."}},
		{Category: "condition", Name: "Incapacitated", Source: rulesSource, Summary: "Cannot take actions or reactions.",
			Effects: []string{"Cannot take actions or reactions."}},
		{Category: "condition", Name: "Invisible", Source: rulesSource, Summary: "Cannot be seen without magic or special senses.",
			Effects: []string{"Impossible to see without magic or a special sense; location can still be detected by noise or tracks.", "Its attacks have advantage; attacks against it have disadvantage."}},
		{Category: "condition", Name: "Paralyzed", Source: rulesSource, Summary: "Incapacitated and immobile; fails Strength and Dexterity saves; melee hits crit.",
			Effects: []string{"Incapacitated and cannot move or speak.", "Automatically fails Strength and Dexterity saving throws.", "Attacks against it have advantage.", "Any hit from within 5 feet is a critical hit."}},
		{Category: "condition", Name: "Petrified", Source: rulesSource, Summary: "Turned to stone: incapacitated, unaware and resistant to damage.",
			Effects: []string{"Transformed into a solid inanimate substance along with nonmagical carried gear.", "Incapacitated, cannot move or speak and is unaware of its surroundings.", "Attacks against it have advantage; it fails Strength and Dexterity saving throws automatically.", "Resistant to all damage and immune to poison and disease."}},
		{Category: "condition", Name: "Poisoned", Source: rulesSource, Summary: "Penalty to attacks and ability checks.",
			Effects: []string{"Disadvantage on attack rolls and ability checks."}},
		{Category: "condition", Name: "Prone", Source: rulesSource, Summary: "Must crawl or stand up; melee attackers have advantage, ranged attacks have disadvantage.",
			Effects: []string{"Can only crawl unless it spends half its speed to stand up.", "Disadvantage on attack rolls.", "Attacks against it have advantage within 5 feet and disadvantage from farther away."}},
		{Category: "condition", Name: "Restrained", Source: rulesSource, Summary: "Speed 0; attacks against it have advantage; Dexterity saves have disadvantage.",
			Effects: []string{"Speed is 0 and speed bonuses do not apply.", "Its attacks have disadvantage and attacks against it have advantage.", "Disadvantage on Dexterity saving throws."}},
		{Category: "condition", Name: "Stunned", Source: rulesSource, Summary: "Incapacitated, immobile and unable to speak clearly; fails Strength and Dexterity saves.",
			Effects: []string{"Incapacitated, cannot move and can speak only falteringly.", "Automatically fails Strength and Dexterity saving throws.", "Attacks against it have advantage."}},
		{Category: "condition", Name: "Unconscious", Source: rulesSource, Summary: "Incapacitated, prone and unaware; melee hits crit.",
			Effects: []string{"Incapacitated, cannot move or speak and is unaware of its surroundings.", "Drops held items and falls prone.", "Automatically fails Strength and Dexterity saving throws.", "Attacks against it have advantage; hits from within 5 feet are critical hits."}},

		// ---- Combat actions ----
		{Category: "action", Name: "Attack", Source: rulesSource, Summary: "Make one melee or ranged attack, or more with Extra Attack."},
		{Category: "action", Name: "Cast a Spell", Source: rulesSource, Summary: "Cast a spell whose casting time is one action."},
		{Category: "action", Name: "Dash", Source: rulesSource, Summary: "Gain extra movement this turn equal to your speed."},
		{Category: "action", Name: "Disengage", Source: rulesSource, Summary: "Your movement does not provoke opportunity attacks for the rest of the turn."},
		{Category: "action", Name: "Dodge", Source: rulesSource, Summary: "Attackers you can see have disadvantage until your next turn; Dexterity saves have advantage."},
		{Category: "action", Name: "Help", Source: rulesSource, Summary: "Grant an ally advantage on an ability check or on its next attack against a creature within 5 feet of you."},
		{Category: "action", Name: "Hide", Source: rulesSource, Summary: "Make a Dexterity (Stealth) check to hide; the DM compares it to passive Perception."},
		{Category: "action", Name: "Ready", Source: rulesSource, Summary: "Prepare an action and trigger; use your reaction to act. Readying a spell requires concentration and expends the slot."},
		{Category: "action", Name: "Search", Source: rulesSource, Summary: "Look for something using Wisdom (Perception) or Intelligence (Investigation)."},
		{Category: "action", Name: "Use an Object", Source: rulesSource, Summary: "Operate an object or item that requires an action to use."},
		{Category: "action", Name: "Opportunity Attack", Source: rulesSource, Summary: "Use your reaction to make one melee attack when a visible hostile creature leaves your reach."},
		{Category: "action", Name: "Grapple", Source: rulesSource, Summary: "Special melee attack: Strength (Athletics) contested by the target's Athletics or Acrobatics; target at most one size larger; needs a free hand."},
		{Category: "action", Name: "Shove", Source: rulesSource, Summary: "Special melee attack using the same contest as Grapple; knock the target prone or push it 5 feet."},
		{Category: "action", Name: "Two-Weapon Fighting", Source: rulesSource, Summary: "A light melee weapon in each hand allows a bonus action off-hand attack; add no ability modifier to its damage unless negative."},
		{Category: "action", Name: "Mount or Dismount", Source: rulesSource, Summary: "Move once per turn to mount or dismount a creature within 5 feet; costs half your movement."},

		// ---- Core concepts ----
		{Category: "concept", Name: "Advantage and Disadvantage", Source: rulesSource, Summary: "Roll two d20 and keep the higher (advantage) or lower (disadvantage). Multiple sources do not stack; both cancel out."},
		{Category: "concept", Name: "Inspiration", Source: rulesSource, Summary: "Spend inspiration to gain advantage on one attack roll, ability check or saving throw. A character can hold one at a time."},
		{Category: "concept", Name: "Concentration", Source: rulesSource, Summary: "Damage forces a Constitution save with DC 10 or half the damage taken, whichever is higher; failure ends the spell. Starting another concentration spell ends the first."},
		{Category: "concept", Name: "Death Saving Throws", Source: rulesSource, Summary: "At 0 HP roll d20 each turn: 10+ succeeds, 9- fails. Three successes stabilize; three failures kill. Natural 20 restores 1 HP; natural 1 counts as two failures. Damage at 0 HP adds a failure (critical damage adds two); damage equal to or exceeding max HP kills outright."},
		{Category: "concept", Name: "Cover", Source: rulesSource, Summary: "Half cover grants +2 AC and Dexterity saves; three-quarters cover grants +5; total cover blocks direct targeting."},
		{Category: "concept", Name: "Difficult Terrain", Source: rulesSource, Summary: "Every foot moved costs one extra foot."},
		{Category: "concept", Name: "Surprise", Source: rulesSource, Summary: "A surprised creature cannot move or act on its first turn and cannot react until that turn ends."},
		{Category: "concept", Name: "Passive Checks", Source: rulesSource, Summary: "10 plus every modifier that normally applies to the check."},
		{Category: "concept", Name: "Group Checks", Source: rulesSource, Summary: "Everyone rolls; the group succeeds if at least half the members succeed."},
		{Category: "concept", Name: "Short Rest", Source: rulesSource, Summary: "At least one hour of light activity; spend Hit Dice to recover HP and recharge some features."},
		{Category: "concept", Name: "Long Rest", Source: rulesSource, Summary: "At least eight hours with no more than two hours of light activity; regain full HP and half your Hit Dice (minimum one), at most once per 24 hours."},
		{Category: "concept", Name: "Initiative", Source: rulesSource, Summary: "Dexterity check at combat start; act from highest to lowest, breaking ties by Dexterity score or DM choice."},
		{Category: "concept", Name: "Bonus Action", Source: rulesSource, Summary: "At most one per turn and only when a feature, spell or ability grants one."},
		{Category: "concept", Name: "Reactions", Source: rulesSource, Summary: "One reaction per round; it resets at the start of your turn."},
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
		return map[string]any{"query": query, "count": len(names), "results": names, "source": rulesSource}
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
	return map[string]any{"query": query, "count": len(results), "results": results, "source": rulesSource}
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
