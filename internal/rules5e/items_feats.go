package rules5e

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

//go:embed data/srd_items.json
var srdItemsJSON []byte

//go:embed data/feats.json
var featsJSON []byte

// SRDMagicItem is a magic item from the SRD catalog.
type SRDMagicItem struct {
	Name               string `json:"name"`
	Type               string `json:"type"`
	Rarity             string `json:"rarity"`
	RequiresAttunement bool   `json:"requires_attunement"`
	Attunement         string `json:"attunement,omitempty"`
	Description        string `json:"description"`
}

// SRDWeapon is a weapon from the SRD catalog.
type SRDWeapon struct {
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Cost       string   `json:"cost"`
	DamageDice string   `json:"damage_dice"`
	DamageType string   `json:"damage_type"`
	Weight     string   `json:"weight"`
	Properties []string `json:"properties"`
}

// SRDArmor is an armor/shield from the SRD catalog.
type SRDArmor struct {
	Name                string `json:"name"`
	Category            string `json:"category"`
	Cost                string `json:"cost"`
	BaseAC              int    `json:"base_ac"`
	ACString            string `json:"ac_string"`
	Weight              string `json:"weight"`
	StrengthRequirement any    `json:"strength_requirement"`
	StealthDisadvantage any    `json:"stealth_disadvantage"`
}

// SRDFeat is a feat entry from the SRD 5.2.1 feat catalog (CC-BY-4.0).
type SRDFeat struct {
	Name         string `json:"name"`
	Category     string `json:"category,omitempty"`
	Prerequisite string `json:"prerequisite"`
	Description  string `json:"description"`
}

// SRDItemEntry is a unified search result across magic items, weapons and armor.
type SRDItemEntry struct {
	Name               string   `json:"name"`
	Kind               string   `json:"kind"` // magic_item, weapon, armor
	Category           string   `json:"category,omitempty"`
	Rarity             string   `json:"rarity,omitempty"`
	RequiresAttunement bool     `json:"requires_attunement,omitempty"`
	Description        string   `json:"description,omitempty"`
	DamageDice         string   `json:"damage_dice,omitempty"`
	DamageType         string   `json:"damage_type,omitempty"`
	ACString           string   `json:"ac_string,omitempty"`
	Cost               string   `json:"cost,omitempty"`
	Weight             string   `json:"weight,omitempty"`
	Properties         []string `json:"properties,omitempty"`
}

type srdItemsFile struct {
	MagicItems []SRDMagicItem `json:"magic_items"`
	Weapons    []SRDWeapon    `json:"weapons"`
	Armor      []SRDArmor     `json:"armor"`
}

var (
	srdItems     srdItemsFile
	srdFeats     []SRDFeat
	srdFeatByKey map[string]SRDFeat
)

func init() {
	if err := json.Unmarshal(srdItemsJSON, &srdItems); err != nil {
		panic("rules5e: invalid embedded srd_items.json: " + err.Error())
	}
	if err := json.Unmarshal(featsJSON, &srdFeats); err != nil {
		panic("rules5e: invalid embedded feats.json: " + err.Error())
	}
	srdFeatByKey = make(map[string]SRDFeat, len(srdFeats))
	for _, f := range srdFeats {
		srdFeatByKey[strings.ToLower(f.Name)] = f
	}
}

// MagicItems returns the SRD magic item catalog.
func MagicItems() []SRDMagicItem {
	out := make([]SRDMagicItem, len(srdItems.MagicItems))
	copy(out, srdItems.MagicItems)
	return out
}

// Weapons returns the SRD weapon catalog.
func Weapons() []SRDWeapon {
	out := make([]SRDWeapon, len(srdItems.Weapons))
	copy(out, srdItems.Weapons)
	return out
}

// Armors returns the SRD armor catalog.
func Armors() []SRDArmor {
	out := make([]SRDArmor, len(srdItems.Armor))
	copy(out, srdItems.Armor)
	return out
}

// Feats returns the feat catalog.
func Feats() []SRDFeat {
	out := make([]SRDFeat, len(srdFeats))
	copy(out, srdFeats)
	return out
}

// FeatByName returns a feat by exact name (case-insensitive).
func FeatByName(name string) (SRDFeat, bool) {
	f, ok := srdFeatByKey[strings.ToLower(strings.TrimSpace(name))]
	return f, ok
}

// CostGP parses a cost string like "10 gp", "5 sp", "2 cp" into gold pieces.
func CostGP(cost string) float64 {
	cost = strings.ToLower(strings.TrimSpace(cost))
	if cost == "" {
		return 0
	}
	cost = strings.ReplaceAll(cost, ",", "")
	fields := strings.Fields(cost)
	if len(fields) == 0 {
		return 0
	}
	numStr := fields[0]
	unit := ""
	if len(fields) > 1 {
		unit = fields[1]
	} else if idx := strings.IndexAny(numStr, "abcdefghijklmnopqrstuvwxyz"); idx > 0 {
		unit = numStr[idx:]
		numStr = numStr[:idx]
	}
	v, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0
	}
	switch {
	case strings.HasPrefix(unit, "cp"):
		return v / 100
	case strings.HasPrefix(unit, "sp"):
		return v / 10
	case strings.HasPrefix(unit, "pp"):
		return v * 10
	case strings.HasPrefix(unit, "ep"):
		return v / 2
	default:
		return v
	}
}

// MagicItemPrice returns a default shop price in gold pieces by rarity
// (optional rules rarity value ranges, midpoint-ish).
func MagicItemPrice(rarity string) float64 {
	switch strings.ToLower(strings.TrimSpace(rarity)) {
	case "common":
		return 75
	case "uncommon":
		return 300
	case "rare":
		return 2000
	case "very rare":
		return 20000
	case "legendary":
		return 60000
	default:
		return 100
	}
}

// ItemPriceGP returns the suggested price for a catalog entry.
func ItemPriceGP(e SRDItemEntry) float64 {
	if e.Kind == "magic_item" {
		return MagicItemPrice(e.Rarity)
	}
	return CostGP(e.Cost)
}

// SearchItems searches the SRD catalog for magic items, weapons and armor.
func SearchItems(query, kind, rarity string, limit int) []SRDItemEntry {
	if limit <= 0 {
		limit = 10
	}
	q := strings.ToLower(strings.TrimSpace(query))
	tokens := strings.Fields(q)
	kind = strings.ToLower(strings.TrimSpace(kind))
	rarity = strings.ToLower(strings.TrimSpace(rarity))
	type scored struct {
		e     SRDItemEntry
		score int
	}
	var hits []scored
	all := []SRDItemEntry{}
	for _, m := range srdItems.MagicItems {
		all = append(all, SRDItemEntry{
			Name: m.Name, Kind: "magic_item", Category: m.Type, Rarity: m.Rarity,
			RequiresAttunement: m.RequiresAttunement, Description: m.Description,
		})
	}
	for _, w := range srdItems.Weapons {
		all = append(all, SRDItemEntry{
			Name: w.Name, Kind: "weapon", Category: w.Category, Cost: w.Cost,
			DamageDice: w.DamageDice, DamageType: w.DamageType, Weight: w.Weight, Properties: w.Properties,
		})
	}
	for _, a := range srdItems.Armor {
		all = append(all, SRDItemEntry{
			Name: a.Name, Kind: "armor", Category: a.Category, Cost: a.Cost,
			ACString: a.ACString, Weight: a.Weight,
		})
	}
	for _, e := range all {
		if kind != "" && kind != e.Kind {
			continue
		}
		if rarity != "" && !strings.EqualFold(rarity, e.Rarity) {
			continue
		}
		lowerName := strings.ToLower(e.Name)
		hay := strings.ToLower(e.Name + " " + e.Category + " " + e.Rarity + " " + e.Description + " " + strings.Join(e.Properties, " "))
		score := 0
		if q == "" {
			score = 1
		} else {
			if strings.Contains(lowerName, q) {
				score += 5
			}
			for _, tok := range tokens {
				if len(tok) > 1 && strings.Contains(lowerName, tok) {
					score += 3
				}
				if len(tok) > 1 && strings.Contains(hay, tok) {
					score += 1
				}
			}
		}
		if score > 0 {
			hits = append(hits, scored{e, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].e.Name < hits[j].e.Name
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]SRDItemEntry, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.e)
	}
	return out
}

// FindItem finds one catalog entry by exact name (case-insensitive).
func FindItem(name string) (SRDItemEntry, bool) {
	hits := SearchItems(name, "", "", 50)
	for _, h := range hits {
		if strings.EqualFold(h.Name, strings.TrimSpace(name)) {
			return h, true
		}
	}
	return SRDItemEntry{}, false
}

// SearchFeats searches the feat catalog.
func SearchFeats(query string, limit int) []SRDFeat {
	if limit <= 0 {
		limit = 10
	}
	q := strings.ToLower(strings.TrimSpace(query))
	terms := strings.Fields(q)
	var out []SRDFeat
	for _, f := range srdFeats {
		if q == "" {
			out = append(out, f)
		} else {
			hay := strings.ToLower(f.Name + " " + f.Prerequisite + " " + f.Description)
			match := strings.Contains(strings.ToLower(f.Name), q)
			if !match {
				match = true
				for _, t := range terms {
					if !strings.Contains(hay, t) {
						match = false
						break
					}
				}
			}
			if match {
				out = append(out, f)
			}
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

// ClassDetailsSummary returns a short human line for a class (used in errors).
func ClassDetailsSummary(input string) string {
	if c, err := ClassDetails(input); err == nil {
		return fmt.Sprintf("%s (%s)", c.Name, c.HitDie)
	}
	return input
}
