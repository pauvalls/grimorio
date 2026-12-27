package services

import (
	"fmt"
	"strings"
)

// HomebrewPackOptions configures automatic original homebrew pack generation.
type HomebrewPackOptions struct {
	Level  int
	Tone   string
	Theme  string
	Counts map[string]int
}

// HomebrewPackResult summarizes what the pack generated and validated.
type HomebrewPackResult struct {
	Campaign   string         `json:"campaign"`
	Level      int            `json:"level"`
	Tone       string         `json:"tone"`
	Theme      string         `json:"theme"`
	Generated  map[string]int `json:"generated"`
	Counts     map[string]int `json:"counts"`
	Validation map[string]any `json:"validation"`
}

var defaultHomebrewPackCounts = map[string]int{
	"backgrounds": 4,
	"items":       3,
	"armor":       2,
	"weapons":     2,
	"feats":       3,
	"spells":      3,
	"creatures":   2,
}

func packCount(counts map[string]int, key string) (int, error) {
	v, ok := counts[key]
	if !ok {
		return defaultHomebrewPackCounts[key], nil
	}
	if v < 0 || v > 50 {
		return 0, fmt.Errorf("count %q must be between 0 and 50", key)
	}
	return v, nil
}

func packNeed(target, existing int) int {
	if target <= existing {
		return 0
	}
	return target - existing
}

func packClampLevel(level int) int {
	if level < 1 {
		return 1
	}
	if level > 20 {
		return 20
	}
	return level
}

func packThemeFromTone(tone, explicit string) string {
	if t := strings.ToLower(strings.TrimSpace(explicit)); t != "" {
		if _, ok := classThemes[t]; ok {
			return t
		}
	}
	t := strings.ToLower(strings.TrimSpace(tone))
	switch {
	case containsAny(t, "horror", "dark", "gothic", "grim", "shadow", "noir"):
		return "shadow"
	case containsAny(t, "fire", "infernal", "hell", "demon", "dragon"):
		return "fire"
	case containsAny(t, "frost", "ice", "winter", "snow"):
		return "frost"
	case containsAny(t, "storm", "tempest", "thunder", "lightning"):
		return "storm"
	case containsAny(t, "nature", "wild", "forest", "druid"):
		return "nature"
	case containsAny(t, "divine", "holy", "celestial", "sacred"):
		return "divine"
	case containsAny(t, "psionic", "mind", "dream"):
		return "psionic"
	case containsAny(t, "blood", "sanguine"):
		return "blood"
	}
	return "arcane"
}

func packItemRarities(level int) []string {
	switch {
	case level <= 4:
		return []string{"common", "uncommon"}
	case level <= 10:
		return []string{"uncommon", "rare"}
	case level <= 16:
		return []string{"rare", "very rare"}
	default:
		return []string{"very rare", "legendary"}
	}
}

func packSpellLevels(level int) []int {
	switch {
	case level <= 3:
		return []int{0, 1}
	case level <= 6:
		return []int{0, 1, 2}
	case level <= 10:
		return []int{0, 1, 2, 3}
	case level <= 16:
		return []int{1, 2, 3, 4}
	default:
		return []int{1, 2, 3, 4, 5}
	}
}

func packCreatureCRs(level int) []float64 {
	switch {
	case level <= 3:
		return []float64{0.25, 0.5, 1}
	case level <= 6:
		return []float64{1, 2}
	case level <= 10:
		return []float64{3, 5}
	case level <= 15:
		return []float64{6, 9}
	default:
		return []float64{10, 15}
	}
}

func packFeatCategories(level int) []string {
	cats := []string{"origin", "fighting_style"}
	if level >= 4 {
		cats = append(cats, "general")
	}
	if level >= 19 {
		cats = append(cats, "epic_boon")
	}
	return cats
}

// GeneratePack automatically creates an original, SRD-legal homebrew pack for
// a campaign, scaled by starting level and tone. Existing entries count toward
// the requested totals, so repeated calls are idempotent. The generated pack is
// validated with the same balance/provenance/compliance rules as
// homebrew_validate.
func (s *HomebrewService) GeneratePack(campaign string, opts HomebrewPackOptions) (*HomebrewPackResult, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	level := packClampLevel(opts.Level)
	tone := strings.TrimSpace(opts.Tone)
	if tone == "" {
		tone = "heroic"
	}
	theme := packThemeFromTone(tone, opts.Theme)

	targets := map[string]int{}
	for key := range defaultHomebrewPackCounts {
		n, err := packCount(opts.Counts, key)
		if err != nil {
			return nil, err
		}
		targets[key] = n
	}

	generated := map[string]int{
		"backgrounds": 0, "items": 0, "armor": 0, "weapons": 0,
		"feats": 0, "spells": 0, "creatures": 0,
	}
	concept := fmt.Sprintf("%s %s campaign themes", tone, theme)

	// Backgrounds
	existingBG, err := s.loadBackgrounds(campaign)
	if err != nil {
		return nil, err
	}
	for i := 0; i < packNeed(targets["backgrounds"], len(existingBG)); i++ {
		if _, err := s.GenerateBackground(campaign, BackgroundGenOptions{
			Theme: theme, Concept: fmt.Sprintf("%s background %d", concept, i+1),
		}); err != nil {
			return nil, err
		}
		generated["backgrounds"]++
	}

	// Magic items
	existingItems, err := s.loadMagicItems(campaign)
	if err != nil {
		return nil, err
	}
	kinds := []string{"wondrous", "ring", "wand", "potion", "weapon", "armor", "staff", "rod", "scroll"}
	rarities := packItemRarities(level)
	for i := 0; i < packNeed(targets["items"], len(existingItems)); i++ {
		kind := kinds[i%len(kinds)]
		rarity := rarities[i%len(rarities)]
		if _, err := s.GenerateMagicItem(campaign, MagicItemGenOptions{
			Kind: kind, Rarity: rarity, Theme: theme,
			Concept: fmt.Sprintf("%s item %d", concept, i+1),
		}); err != nil {
			return nil, err
		}
		generated["items"]++
	}

	// Armor
	existingArmor, err := s.loadArmor(campaign)
	if err != nil {
		return nil, err
	}
	armorCategories := []string{"light", "medium", "heavy", "shield"}
	for i := 0; i < packNeed(targets["armor"], len(existingArmor)); i++ {
		if _, err := s.GenerateArmor(campaign, ArmorGenOptions{
			Category: armorCategories[i%len(armorCategories)], Theme: theme,
			Concept: fmt.Sprintf("%s armor %d", concept, i+1),
		}); err != nil {
			return nil, err
		}
		generated["armor"]++
	}

	// Weapons
	existingWeapons, err := s.loadWeapons(campaign)
	if err != nil {
		return nil, err
	}
	weaponCategories := []string{"simple", "martial"}
	weaponKinds := []string{"melee", "ranged"}
	for i := 0; i < packNeed(targets["weapons"], len(existingWeapons)); i++ {
		if _, err := s.GenerateWeapon(campaign, WeaponGenOptions{
			Category: weaponCategories[i%len(weaponCategories)],
			Kind:     weaponKinds[i%len(weaponKinds)],
			Theme:    theme,
		}); err != nil {
			return nil, err
		}
		generated["weapons"]++
	}

	// Feats / abilities
	existingFeats, err := s.loadFeats(campaign)
	if err != nil {
		return nil, err
	}
	featCategories := packFeatCategories(level)
	for i := 0; i < packNeed(targets["feats"], len(existingFeats)); i++ {
		if _, err := s.GenerateFeat(campaign, FeatGenOptions{
			Category: featCategories[i%len(featCategories)],
			Theme:    theme, Concept: fmt.Sprintf("%s feat %d", concept, i+1),
		}); err != nil {
			return nil, err
		}
		generated["feats"]++
	}

	// Spells
	existingSpells, err := s.loadSpells(campaign)
	if err != nil {
		return nil, err
	}
	spellLevels := packSpellLevels(level)
	for i := 0; i < packNeed(targets["spells"], len(existingSpells)); i++ {
		spellLevel := spellLevels[i%len(spellLevels)]
		if _, err := s.GenerateSpell(campaign, SpellGenOptions{
			Level: spellLevel, Theme: theme, MultipleTargets: i%3 == 1,
		}); err != nil {
			return nil, err
		}
		generated["spells"]++
	}

	// Creatures
	existingCreatures, err := s.loadCreatures(campaign)
	if err != nil {
		return nil, err
	}
	creatureTypes := []string{"beast", "undead", "fey", "elemental", "construct", "monstrosity", "fiend", "aberration"}
	creatureCRs := packCreatureCRs(level)
	for i := 0; i < packNeed(targets["creatures"], len(existingCreatures)); i++ {
		cr := creatureCRs[i%len(creatureCRs)]
		if _, err := s.GenerateCreature(campaign, CreatureGenOptions{
			Type: creatureTypes[i%len(creatureTypes)], CR: cr, Theme: theme,
			Concept: fmt.Sprintf("%s creature %d", concept, i+1),
		}); err != nil {
			return nil, err
		}
		generated["creatures"]++
	}

	validation, err := s.Validate(campaign)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for key := range targets {
		counts[key] = 0
	}
	for validationKey, packKey := range map[string]string{
		"spells_checked": "spells", "creatures_checked": "creatures",
		"weapons_checked": "weapons", "backgrounds_checked": "backgrounds",
		"armor_checked": "armor", "items_checked": "items", "feats_checked": "feats",
	} {
		if v, ok := validation[validationKey].(int); ok {
			counts[packKey] = v
		}
	}

	result := &HomebrewPackResult{
		Campaign: campaign, Level: level, Tone: tone, Theme: theme,
		Generated: generated, Counts: counts, Validation: validation,
	}
	if valid, ok := validation["valid"].(bool); !ok || !valid {
		issues, _ := validation["issues"].([]string)
		return result, fmt.Errorf("homebrew pack validation failed: %s", strings.Join(issues, "; "))
	}
	return result, nil
}
