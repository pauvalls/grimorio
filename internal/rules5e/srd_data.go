package rules5e

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed data/srd_spells.json
var srdSpellsJSON []byte

//go:embed data/srd_classes.json
var srdClassesJSON []byte

// SRDSpell is one complete SRD spell entry (data adapted from the open-source
// 5e SRD via open5e.com, CC-BY/OGL).
type SRDSpell struct {
	Name          string   `json:"name"`
	Level         int      `json:"level"`
	School        string   `json:"school"`
	Classes       []string `json:"classes"`
	CastingTime   string   `json:"casting_time"`
	Range         string   `json:"range"`
	Components    string   `json:"components"`
	Material      string   `json:"material,omitempty"`
	Duration      string   `json:"duration"`
	Concentration bool     `json:"concentration"`
	Ritual        bool     `json:"ritual"`
	Description   string   `json:"description"`
	HigherLevel   string   `json:"higher_level,omitempty"`
}

// SRDArchetype is a subclass description (SRD includes one per class).
type SRDArchetype struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

// SRDClass is the complete class description, table and subclass from the SRD.
type SRDClass struct {
	Name                string         `json:"name"`
	EnglishName         string         `json:"english_name"`
	Description         string         `json:"description"`
	HitDie              string         `json:"hit_die"`
	HPAt1stLevel        string         `json:"hp_at_1st_level"`
	HPAtHigherLevels    string         `json:"hp_at_higher_levels"`
	ArmorProficiencies  string         `json:"armor_proficiencies"`
	WeaponProficiencies string         `json:"weapon_proficiencies"`
	ToolProficiencies   string         `json:"tool_proficiencies"`
	SavingThrows        string         `json:"saving_throws"`
	SkillChoices        string         `json:"skill_choices"`
	Equipment           string         `json:"equipment"`
	Table               string         `json:"table"`
	SpellcastingAbility string         `json:"spellcasting_ability"`
	SubclassName        string         `json:"subclass_name"`
	Archetypes          []SRDArchetype `json:"archetypes"`
}

var (
	srdSpells           []SRDSpell
	srdSpellByName      map[string]SRDSpell
	srdClasses          []SRDClass
	srdClassByName      map[string]SRDClass
	srdSpellDefsByClass map[string][]SpellDef
)

func init() {
	if err := json.Unmarshal(srdSpellsJSON, &srdSpells); err != nil {
		panic("rules5e: invalid embedded srd_spells.json: " + err.Error())
	}
	if err := json.Unmarshal(srdClassesJSON, &srdClasses); err != nil {
		panic("rules5e: invalid embedded srd_classes.json: " + err.Error())
	}
	srdSpellByName = make(map[string]SRDSpell, len(srdSpells))
	srdClassByName = make(map[string]SRDClass, len(srdClasses))
	srdSpellDefsByClass = map[string][]SpellDef{}
	for _, sp := range srdSpells {
		srdSpellByName[strings.ToLower(sp.Name)] = sp
		for _, cls := range sp.Classes {
			srdSpellDefsByClass[cls] = append(srdSpellDefsByClass[cls], SpellDef{
				Name: sp.Name, Level: sp.Level, School: sp.School,
			})
		}
	}
	for _, c := range srdClasses {
		srdClassByName[strings.ToLower(c.Name)] = c
	}
	// Keep each class list sorted by spell level then name for stable grants.
	for cls := range srdSpellDefsByClass {
		list := srdSpellDefsByClass[cls]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Level != list[j].Level {
				return list[i].Level < list[j].Level
			}
			return list[i].Name < list[j].Name
		})
		srdSpellDefsByClass[cls] = list
	}
}

// SRDSpells returns all complete SRD spells (319 entries, levels 0-9).
func SRDSpells() []SRDSpell {
	out := make([]SRDSpell, len(srdSpells))
	copy(out, srdSpells)
	return out
}

// SpellByName returns one SRD spell by exact name (case-insensitive).
func SpellByName(name string) (SRDSpell, bool) {
	sp, ok := srdSpellByName[strings.ToLower(strings.TrimSpace(name))]
	return sp, ok
}

// SearchSpells searches the complete SRD spell list by text, class and level.
// level < 0 means any level. class may be empty or a canonical/alias class name.
func SearchSpells(query, class string, level, limit int) []SRDSpell {
	if limit <= 0 {
		limit = 10
	}
	query = strings.ToLower(strings.TrimSpace(query))
	tokens := strings.Fields(query)
	cls := ""
	if strings.TrimSpace(class) != "" {
		cls = NormalizeClass(class)
		if cls == "" {
			cls = strings.ToLower(strings.TrimSpace(class))
		}
	}
	type scored struct {
		sp    SRDSpell
		score int
	}
	var hits []scored
	for _, sp := range srdSpells {
		if level >= 0 && sp.Level != level {
			continue
		}
		if cls != "" {
			found := false
			for _, c := range sp.Classes {
				if c == cls {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		score := 0
		lowerName := strings.ToLower(sp.Name)
		lowerDesc := strings.ToLower(sp.Description + " " + sp.School + " " + sp.HigherLevel)
		if query == "" {
			score = 1
		} else {
			if strings.Contains(lowerName, query) {
				score += 5
			}
			for _, tok := range tokens {
				if len(tok) > 1 && strings.Contains(lowerName, tok) {
					score += 3
				}
				if len(tok) > 1 && strings.Contains(lowerDesc, tok) {
					score += 1
				}
			}
		}
		if score > 0 {
			hits = append(hits, scored{sp, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].sp.Level != hits[j].sp.Level {
			return hits[i].sp.Level < hits[j].sp.Level
		}
		return hits[i].sp.Name < hits[j].sp.Name
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]SRDSpell, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.sp)
	}
	return out
}

// AllClasses returns all complete SRD classes.
func AllClasses() []SRDClass {
	out := make([]SRDClass, len(srdClasses))
	copy(out, srdClasses)
	return out
}

// ClassDetails returns the complete SRD class (description, table, subclass,
// proficiencies, equipment).
func ClassDetails(input string) (*SRDClass, error) {
	name := NormalizeClass(input)
	if name == "" {
		name = strings.ToLower(strings.TrimSpace(input))
	}
	if c, ok := srdClassByName[name]; ok {
		cp := c
		return &cp, nil
	}
	return nil, fmt.Errorf("class %q not found in SRD data", input)
}

// HasSRDSpellList reports whether the full SRD spell list covers this class.
func HasSRDSpellList(class string) bool {
	name := NormalizeClass(class)
	_, ok := srdSpellDefsByClass[name]
	return ok
}
