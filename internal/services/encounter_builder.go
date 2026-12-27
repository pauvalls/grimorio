package services

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/monster/rules"
)

// EncounterBuildOptions configures BuildEncounter.
type EncounterBuildOptions struct {
	PartyLevels []int
	Target      string
	Theme       string
	MaxCR       float64
	Candidates  []string
	Options     int
}

type encounterCandidate struct {
	name   string
	source string
	cr     float64
	xp     int
}

type builtCombo struct {
	row          map[string]any
	key          string
	distance     float64
	distinct     int
	monsterCount int
}

// BuildEncounter proposes balanced encounter compositions from the monster
// library using optional rules XP thresholds and encounter multipliers.
func (s *CombatService) BuildEncounter(campaign string, opts EncounterBuildOptions) (map[string]any, error) {
	target := strings.ToLower(strings.TrimSpace(opts.Target))
	if target == "" {
		target = "medium"
	}
	bandIndex := 0
	switch target {
	case "easy":
		bandIndex = 0
	case "medium":
		bandIndex = 1
	case "hard":
		bandIndex = 2
	case "deadly":
		bandIndex = 3
	default:
		return nil, fmt.Errorf("target must be easy, medium, hard or deadly")
	}
	partyLevels := append([]int(nil), opts.PartyLevels...)
	if len(partyLevels) == 0 && s.sheets != nil {
		if chars, err := s.sheets.List(campaign); err == nil {
			for _, ch := range chars {
				if ch.Level > 0 {
					partyLevels = append(partyLevels, ch.Level)
				}
			}
		}
	}
	if len(partyLevels) == 0 {
		return nil, fmt.Errorf("no party members found; pass party_levels")
	}
	var thresholds [4]int
	dayBudget := 0
	maxLevel := 1
	for _, lvl := range partyLevels {
		lvl = clampPartyLevel(lvl)
		if lvl > maxLevel {
			maxLevel = lvl
		}
		for i := 0; i < 4; i++ {
			thresholds[i] += encounterThresholds[lvl][i]
		}
		dayBudget += adventuringDayXPPerCharacter[lvl]
	}
	partySize := len(partyLevels)
	low := thresholds[bandIndex]
	var high int
	if target == "deadly" {
		high = int(math.Ceil(float64(low) * 1.25))
		if high <= low {
			high = low + 1
		}
	} else {
		high = thresholds[bandIndex+1]
	}
	mid := float64(low+high) / 2.0
	maxAllowed := opts.MaxCR
	if maxAllowed <= 0 {
		maxAllowed = float64(maxLevel + 1)
	}
	if s.monsters == nil {
		return nil, fmt.Errorf("monster library is not configured")
	}
	allEntries := s.monsters.Load(campaign)

	var pool []encounterCandidate
	seenCandidates := map[string]bool{}
	addCandidate := func(c encounterCandidate) {
		key := fmt.Sprintf("%s|%g", normalizeMonsterName(c.name), c.cr)
		if c.name == "" || seenCandidates[key] {
			return
		}
		seenCandidates[key] = true
		pool = append(pool, c)
	}
	if len(opts.Candidates) > 0 {
		for _, raw := range opts.Candidates {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			name := raw
			explicitCR := 0.0
			hasExplicit := false
			if idx := strings.LastIndex(raw, ":"); idx > 0 {
				suffix := strings.TrimSpace(raw[idx+1:])
				if parsed, err := rules.ParseCR(suffix); err == nil {
					name = strings.TrimSpace(raw[:idx])
					explicitCR = parsed
					hasExplicit = true
				}
			}
			if entry, found := s.monsters.Find(campaign, name); found {
				cr := entry.CR
				xp := entry.XP
				if hasExplicit {
					cr = explicitCR
					xp = crXP(cr)
				}
				if xp <= 0 && cr > 0 {
					xp = crXP(cr)
				}
				if opts.MaxCR > 0 && cr > opts.MaxCR {
					continue
				}
				addCandidate(encounterCandidate{name: entry.Name, source: entry.Source, cr: cr, xp: xp})
			} else if hasExplicit && explicitCR <= maxAllowed {
				xp := crXP(explicitCR)
				addCandidate(encounterCandidate{name: name, source: "explicit", cr: explicitCR, xp: xp})
			}
		}
		if len(pool) == 0 {
			return nil, fmt.Errorf("no candidate monsters found in the library")
		}
	} else {
		theme := strings.ToLower(strings.TrimSpace(opts.Theme))
		entries := append([]MonsterEntry(nil), allEntries...)
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].CR != entries[j].CR {
				return entries[i].CR < entries[j].CR
			}
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})
		filtered := make([]MonsterEntry, 0, len(entries))
		for _, e := range entries {
			if e.CR > maxAllowed {
				continue
			}
			if theme != "" &&
				!strings.Contains(strings.ToLower(e.Name), theme) &&
				!strings.Contains(strings.ToLower(e.Type), theme) {
				continue
			}
			filtered = append(filtered, e)
		}
		hasPositive := false
		for _, e := range filtered {
			if e.CR > 0 {
				hasPositive = true
				break
			}
		}
		for _, e := range filtered {
			if hasPositive && e.CR <= 0 {
				continue
			}
			cr := e.CR
			xp := e.XP
			if xp <= 0 {
				if cr > 0 {
					xp = crXP(cr)
				} else {
					xp = crXP(0)
				}
			}
			addCandidate(encounterCandidate{name: e.Name, source: e.Source, cr: cr, xp: xp})
		}
		if len(pool) == 0 {
			return nil, fmt.Errorf("no monsters match the criteria in campaign %q", campaign)
		}
	}
	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].cr != pool[j].cr {
			return pool[i].cr < pool[j].cr
		}
		return strings.ToLower(pool[i].name) < strings.ToLower(pool[j].name)
	})
	if len(pool) > 30 {
		pool = pool[:30]
	}

	maxCount := partySize * 3
	if maxCount < 1 {
		maxCount = 1
	}
	if maxCount > 12 {
		maxCount = 12
	}
	type candCount struct {
		cand  encounterCandidate
		count int
	}
	matched := []builtCombo{}
	all := []builtCombo{}
	seenCombos := map[string]bool{}
	evaluated := 0
	addCombo := func(ccs []candCount) {
		if evaluated >= 1500 {
			return
		}
		monsters := make([]EncounterMonster, 0)
		monsterRows := make([]map[string]any, 0, len(ccs))
		keyParts := make([]string, 0, len(ccs))
		totalCount := 0
		for _, cc := range ccs {
			if cc.count <= 0 {
				continue
			}
			for i := 0; i < cc.count; i++ {
				monsters = append(monsters, EncounterMonster{Name: cc.cand.name, CR: cc.cand.cr, XP: cc.cand.xp})
			}
			monsterRows = append(monsterRows, map[string]any{
				"name": cc.cand.name, "cr": cc.cand.cr, "xp": cc.cand.xp,
				"count": cc.count, "source": cc.cand.source,
			})
			keyParts = append(keyParts, fmt.Sprintf("%s#%g#%d", strings.ToLower(cc.cand.name), cc.cand.cr, cc.count))
			totalCount += cc.count
		}
		if len(monsters) == 0 {
			return
		}
		sort.Strings(keyParts)
		key := strings.Join(keyParts, "+")
		if seenCombos[key] {
			return
		}
		seenCombos[key] = true
		row, err := evaluateEncounter(partyLevels, monsters)
		if err != nil {
			return
		}
		evaluated++
		verdict := "closest"
		if row.difficulty == target {
			verdict = "balanced"
		}
		bandDesc := fmt.Sprintf("%d-%d", low, high)
		if target == "deadly" {
			bandDesc = fmt.Sprintf(">= %d", thresholds[3])
		}
		var notes string
		if verdict == "balanced" {
			notes = fmt.Sprintf("Balanced %s for %d PCs: %d adjusted XP (base %d x%.1f); target band %s.", target, partySize, row.adjusted, row.baseXP, row.mult, bandDesc)
		} else {
			notes = fmt.Sprintf("No exact %s composition in the library; closest is %s at %d adjusted XP (target band %s).", target, row.difficulty, row.adjusted, bandDesc)
		}
		optionRow := map[string]any{
			"monsters": monsterRows, "monster_count": totalCount,
			"base_xp": row.baseXP, "multiplier": row.mult, "adjusted_xp": row.adjusted,
			"difficulty": row.difficulty, "target_difficulty": target,
			"verdict": verdict, "notes": notes,
		}
		combo := builtCombo{
			row: optionRow, key: key, distance: math.Abs(float64(row.adjusted) - mid),
			distinct: len(ccs), monsterCount: totalCount,
		}
		all = append(all, combo)
		if verdict == "balanced" {
			matched = append(matched, combo)
		}
	}
	for _, cand := range pool {
		for count := 1; count <= maxCount; count++ {
			addCombo([]candCount{{cand: cand, count: count}})
		}
	}
	idealCR := float64(maxLevel) / 4.0
	if idealCR < 0.125 {
		idealCR = 0.125
	}
	pairPool := append([]encounterCandidate(nil), pool...)
	sort.SliceStable(pairPool, func(i, j int) bool {
		di := math.Abs(pairPool[i].cr - idealCR)
		dj := math.Abs(pairPool[j].cr - idealCR)
		if di != dj {
			return di < dj
		}
		if pairPool[i].cr != pairPool[j].cr {
			return pairPool[i].cr < pairPool[j].cr
		}
		return strings.ToLower(pairPool[i].name) < strings.ToLower(pairPool[j].name)
	})
	if len(pairPool) > 12 {
		pairPool = pairPool[:12]
	}
	pairCounts := [][2]int{{1, 1}, {2, 1}, {1, 2}, {2, 2}, {3, 1}, {1, 3}, {3, 2}, {2, 3}}
	for i := 0; i < len(pairPool); i++ {
		for j := i + 1; j < len(pairPool); j++ {
			for _, pc := range pairCounts {
				addCombo([]candCount{
					{cand: pairPool[i], count: pc[0]},
					{cand: pairPool[j], count: pc[1]},
				})
			}
		}
	}
	sortCombos := func(list []builtCombo) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].distance != list[j].distance {
				return list[i].distance < list[j].distance
			}
			if list[i].distinct != list[j].distinct {
				return list[i].distinct < list[j].distinct
			}
			if list[i].monsterCount != list[j].monsterCount {
				return list[i].monsterCount < list[j].monsterCount
			}
			return list[i].key < list[j].key
		})
	}
	sortCombos(matched)
	sortCombos(all)
	chosen := matched
	exactMatch := len(matched) > 0
	if !exactMatch {
		chosen = all
	}
	limit := opts.Options
	if limit <= 0 {
		limit = 3
	}
	if limit > 5 {
		limit = 5
	}
	if len(chosen) > limit {
		chosen = chosen[:limit]
	}
	options := make([]map[string]any, 0, len(chosen))
	for _, c := range chosen {
		options = append(options, c.row)
	}
	advice := fmt.Sprintf("For %d PCs (levels %v), the %s band is %s adjusted XP. ", partySize, partyLevels, target, describeBand(target, low, high, thresholds[3]))
	if partySize >= 3 && maxLevel <= 2 {
		advice += fmt.Sprintf("Single monsters below CR 1/4 are trivial for %d level-%d PCs; use these compositions.", partySize, maxLevel)
	} else {
		advice += "Use one of these compositions or tune counts with encounter_check."
	}
	if !exactMatch && len(options) > 0 {
		advice += fmt.Sprintf(" No exact %s match was found in the library; showing closest options.", target)
	}
	return map[string]any{
		"campaign": campaign, "options": options,
		"party_levels": partyLevels, "party_size": partySize,
		"target_difficulty": target, "exact_match": exactMatch,
		"library_size":           len(allEntries),
		"thresholds":             encounterThresholdsMap(thresholds),
		"target_band":            map[string]any{"min": low, "max": high},
		"adventuring_day_budget": dayBudget,
		"max_cr":                 maxAllowed, "theme": strings.TrimSpace(opts.Theme),
		"advice": advice,
	}, nil
}

func describeBand(target string, low, high, deadlyThreshold int) string {
	if target == "deadly" {
		return fmt.Sprintf(">= %d", deadlyThreshold)
	}
	return fmt.Sprintf("%d-%d", low, high)
}
