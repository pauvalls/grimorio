package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

func filepathJoinHomebrew(campaign, file, baseDir string) string {
	return filepath.Join(baseDir, campaign, "homebrew", file)
}

func loadHomebrewJSONFile(baseDir, campaign, file, label string, out any) (bool, error) {
	path := filepathJoinHomebrew(campaign, file, baseDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, fmt.Errorf("corrupt homebrew %s file: %w", label, err)
	}
	return true, nil
}

func saveHomebrewJSONFile(baseDir, campaign, file string, v any) error {
	path := filepathJoinHomebrew(campaign, file, baseDir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HomebrewArmor is an original armor or shield entry persisted under
// <campaign>/homebrew/armor.json.
type HomebrewArmor struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Category            string    `json:"category"` // light, medium, heavy, shield
	BaseAC              int       `json:"base_ac"`
	ACString            string    `json:"ac_string"`
	StrengthRequirement int       `json:"strength_requirement,omitempty"`
	StealthDisadvantage bool      `json:"stealth_disadvantage,omitempty"`
	Weight              string    `json:"weight,omitempty"`
	Cost                string    `json:"cost,omitempty"`
	Description         string    `json:"description"`
	Source              string    `json:"source"`
	License             string    `json:"license"`
	CreatedAt           time.Time `json:"created_at"`
}

// ArmorGenOptions configures homebrew armor generation.
type ArmorGenOptions struct {
	Name     string
	Category string
	Theme    string
	Concept  string
	BaseAC   int
}

// HomebrewMagicItem is an original magic item persisted under
// <campaign>/homebrew/items.json.
type HomebrewMagicItem struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Kind               string    `json:"kind"`   // wondrous, weapon, armor, ring, wand, staff, rod, potion, scroll
	Rarity             string    `json:"rarity"` // common, uncommon, rare, very rare, legendary
	RequiresAttunement bool      `json:"requires_attunement"`
	Attunement         string    `json:"attunement,omitempty"`
	Bonus              int       `json:"bonus,omitempty"`
	Charges            int       `json:"charges,omitempty"`
	Description        string    `json:"description"`
	Source             string    `json:"source"`
	License            string    `json:"license"`
	CreatedAt          time.Time `json:"created_at"`
}

// MagicItemGenOptions configures homebrew magic item generation.
type MagicItemGenOptions struct {
	Name               string
	Kind               string
	Rarity             string
	Theme              string
	Concept            string
	Effect             string
	RequiresAttunement *bool
}

// HomebrewFeat is an original feat/ability persisted under
// <campaign>/homebrew/feats.json.
type HomebrewFeat struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Category        string    `json:"category"` // origin, general, fighting_style, epic_boon
	Prerequisite    string    `json:"prerequisite,omitempty"`
	AbilityIncrease string    `json:"ability_increase,omitempty"`
	Description     string    `json:"description"`
	Source          string    `json:"source"`
	License         string    `json:"license"`
	CreatedAt       time.Time `json:"created_at"`
}

// FeatGenOptions configures homebrew feat generation.
type FeatGenOptions struct {
	Name            string
	Category        string
	Theme           string
	Concept         string
	Prerequisite    string
	AbilityIncrease string
}

func (s *HomebrewService) loadHomebrewGeneric(campaign, file string, label string, out any) (bool, error) {
	return loadHomebrewJSONFile(s.baseDir, campaign, file, label, out)
}

func (s *HomebrewService) loadArmor(campaign string) ([]HomebrewArmor, error) {
	out := []HomebrewArmor{}
	_, err := s.loadHomebrewGeneric(campaign, "armor.json", "armor", &out)
	return out, err
}

func (s *HomebrewService) saveArmor(campaign string, list []HomebrewArmor) error {
	return saveHomebrewJSONFile(s.baseDir, campaign, "armor.json", list)
}

func (s *HomebrewService) loadMagicItems(campaign string) ([]HomebrewMagicItem, error) {
	out := []HomebrewMagicItem{}
	_, err := s.loadHomebrewGeneric(campaign, "items.json", "magic items", &out)
	return out, err
}

func (s *HomebrewService) saveMagicItems(campaign string, list []HomebrewMagicItem) error {
	return saveHomebrewJSONFile(s.baseDir, campaign, "items.json", list)
}

func (s *HomebrewService) loadFeats(campaign string) ([]HomebrewFeat, error) {
	out := []HomebrewFeat{}
	_, err := s.loadHomebrewGeneric(campaign, "feats.json", "feats", &out)
	return out, err
}

func (s *HomebrewService) saveFeats(campaign string, list []HomebrewFeat) error {
	return saveHomebrewJSONFile(s.baseDir, campaign, "feats.json", list)
}

func srdCatalogCollision(name string) (string, bool) {
	if hit, ok := srdWeaponCollision(name); ok {
		return hit, true
	}
	for _, f := range rules5e.Feats() {
		if strings.EqualFold(strings.TrimSpace(f.Name), strings.TrimSpace(name)) {
			return f.Name, true
		}
	}
	return "", false
}

var armorNouns = map[string][]string{
	"light":  {"Jerkin", "Tunic", "Coat", "Brigandine", "Vest"},
	"medium": {"Mail", "Hauberk", "Scale", "Cuirass", "Harness"},
	"heavy":  {"Plate", "Aegis", "Bulwark", "Harness", "Panoply"},
	"shield": {"Shield", "Buckler", "Aegis", "Targe", "Ward"},
}

var magicItemNouns = map[string][]string{
	"wondrous": {"Charm", "Talisman", "Mantle", "Lens", "Relic", "Keepsake"},
	"weapon":   {"Blade", "Edge", "Fang", "Hammer", "Spire"},
	"armor":    {"Ward", "Mantle", "Carapace", "Bulwark", "Shell"},
	"ring":     {"Band", "Signet", "Loop", "Circle"},
	"wand":     {"Wand", "Rod", "Scepter", "Focus"},
	"staff":    {"Staff", "Spire", "Branch", "Rod"},
	"rod":      {"Rod", "Scepter", "Baton"},
	"potion":   {"Draught", "Tonic", "Elixir", "Brew"},
	"scroll":   {"Scroll", "Tablet", "Folio", "Parchment"},
}

var featNouns = []string{"Adept", "Expert", "Focus", "Affinity", "Discipline", "Instinct", "Bond", "Mastery"}

var homebrewArmorCategories = map[string]bool{"light": true, "medium": true, "heavy": true, "shield": true}
var homebrewMagicItemKinds = map[string]bool{
	"wondrous": true, "weapon": true, "armor": true, "ring": true,
	"wand": true, "staff": true, "rod": true, "potion": true, "scroll": true,
}
var homebrewRarities = map[string]bool{
	"common": true, "uncommon": true, "rare": true, "very rare": true, "legendary": true,
}
var homebrewFeatCategories = map[string]bool{
	"origin": true, "general": true, "fighting_style": true, "epic_boon": true,
}

func normalizeArmorCategory(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return "medium"
	}
	return c
}

func armorBaseACRange(category string) (int, int) {
	switch category {
	case "light":
		return 11, 12
	case "medium":
		return 12, 15
	case "heavy":
		return 14, 18
	case "shield":
		return 2, 2
	}
	return 0, 0
}

func armorACString(category string, base int) string {
	switch category {
	case "light":
		return fmt.Sprintf("%d + Dex modifier", base)
	case "medium":
		return fmt.Sprintf("%d + Dex modifier (max 2)", base)
	case "heavy":
		return fmt.Sprintf("%d", base)
	case "shield":
		return fmt.Sprintf("+%d", base)
	}
	return fmt.Sprintf("%d", base)
}

func (s *HomebrewService) generateArmorName(category, theme string, taken map[string]bool) string {
	themeKey := s.themeKeyFrom(theme, "")
	prefixes := classThemes[themeKey]
	nouns := armorNouns[category]
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		n := nouns[(s.rollTotal("1d20", 1)-1)%len(nouns)]
		candidate := p + " " + n
		if taken[strings.ToLower(candidate)] || !homebrewNameCompliant(candidate) {
			continue
		}
		if _, collision := srdCatalogCollision(candidate); collision {
			continue
		}
		return candidate
	}
	return uniqueHomebrewFallback("Original Armor", taken)
}

// GenerateArmor creates an original balanced armor or shield entry.
func (s *HomebrewService) GenerateArmor(campaign string, opts ArmorGenOptions) (*HomebrewArmor, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	category := normalizeArmorCategory(opts.Category)
	if !homebrewArmorCategories[category] {
		return nil, fmt.Errorf("armor category must be light, medium, heavy or shield")
	}
	lo, hi := armorBaseACRange(category)
	base := opts.BaseAC
	if base == 0 {
		switch category {
		case "light":
			base = 12
		case "medium":
			base = 14
		case "heavy":
			base = 16
		case "shield":
			base = 2
		}
	}
	if base < lo || base > hi {
		return nil, fmt.Errorf("base AC %d is outside the %s armor range %d-%d", base, category, lo, hi)
	}
	existing, err := s.loadArmor(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, a := range existing {
		taken[strings.ToLower(a.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateArmorName(category, opts.Theme, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if hit, ok := srdCatalogCollision(name); ok {
			return nil, fmt.Errorf("homebrew armor %q conflicts with SRD entry %q", name, hit)
		}
		if taken[strings.ToLower(name)] {
			return nil, fmt.Errorf("homebrew armor %q already exists", name)
		}
	}
	strReq := 0
	stealthDis := false
	switch category {
	case "heavy":
		stealthDis = true
		if base >= 16 {
			strReq = 15
		} else {
			strReq = 13
		}
	case "medium":
		stealthDis = base >= 14
	}
	weight, cost := armorWeightAndCost(category, base)
	themeKey := s.themeKeyFrom(opts.Theme, opts.Concept)
	themeText := complianceSafeText(opts.Theme, themeKey)
	if strings.TrimSpace(opts.Theme) == "" {
		themeText = themeKey
	}
	desc := fmt.Sprintf("An original %s armor piece shaped by %s themes. Armor Class %s.", category, themeText, armorACString(category, base))
	concept := complianceSafeText(opts.Concept, "")
	if concept != "" {
		desc += " Concept: " + concept + "."
	}
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("An original %s armor piece with Armor Class %s.", category, armorACString(category, base))
	}
	entry := HomebrewArmor{
		ID:                  "armor-" + homebrewSlug(name),
		Name:                name,
		Category:            category,
		BaseAC:              base,
		ACString:            armorACString(category, base),
		StrengthRequirement: strReq,
		StealthDisadvantage: stealthDis,
		Weight:              weight,
		Cost:                cost,
		Description:         desc,
		Source:              compliance.HomebrewSource,
		License:             compliance.HomebrewLicense,
		CreatedAt:           time.Now().UTC(),
	}
	existing = append(existing, entry)
	if err := s.saveArmor(campaign, existing); err != nil {
		return nil, err
	}
	return &entry, nil
}

func armorWeightAndCost(category string, base int) (string, string) {
	var lb, gp int
	switch category {
	case "light":
		lb = 4 + (base-11)*3
		gp = 10 + (base-11)*20
	case "medium":
		lb = 12 + (base-12)*3
		gp = 25 + (base-12)*10
	case "heavy":
		lb = 30 + (base-14)*5
		gp = 30 + (base-14)*10
	case "shield":
		lb = 3 + base
		gp = 5 + base*2
	}
	return fmt.Sprintf("%d lb.", lb), fmt.Sprintf("%d gp", gp)
}

func normalizeMagicRarity(r string) string {
	r = strings.ToLower(strings.TrimSpace(r))
	r = strings.ReplaceAll(r, "_", " ")
	if r == "" {
		return "uncommon"
	}
	return r
}

func magicItemNounsForKind(kind string) []string {
	if n, ok := magicItemNouns[kind]; ok {
		return n
	}
	return magicItemNouns["wondrous"]
}

func (s *HomebrewService) generateMagicItemName(kind, theme string, taken map[string]bool) string {
	themeKey := s.themeKeyFrom(theme, "")
	prefixes := classThemes[themeKey]
	nouns := magicItemNounsForKind(kind)
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		n := nouns[(s.rollTotal("1d20", 1)-1)%len(nouns)]
		candidate := p + " " + n
		if taken[strings.ToLower(candidate)] || !homebrewNameCompliant(candidate) {
			continue
		}
		if _, collision := srdCatalogCollision(candidate); collision {
			continue
		}
		return candidate
	}
	return uniqueHomebrewFallback("Original Magic Item", taken)
}

// GenerateMagicItem creates an original balanced magic item.
func (s *HomebrewService) GenerateMagicItem(campaign string, opts MagicItemGenOptions) (*HomebrewMagicItem, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if kind == "" {
		kind = "wondrous"
	}
	if !homebrewMagicItemKinds[kind] {
		return nil, fmt.Errorf("unknown magic item kind %q", opts.Kind)
	}
	rarity := normalizeMagicRarity(opts.Rarity)
	if !homebrewRarities[rarity] {
		return nil, fmt.Errorf("rarity must be common, uncommon, rare, very rare or legendary")
	}
	existing, err := s.loadMagicItems(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, it := range existing {
		taken[strings.ToLower(it.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateMagicItemName(kind, opts.Theme, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if hit, ok := srdCatalogCollision(name); ok {
			return nil, fmt.Errorf("homebrew magic item %q conflicts with SRD entry %q", name, hit)
		}
		if taken[strings.ToLower(name)] {
			return nil, fmt.Errorf("homebrew magic item %q already exists", name)
		}
	}
	consumable := kind == "potion" || kind == "scroll"
	requiresAttunement := !consumable
	if opts.RequiresAttunement != nil {
		requiresAttunement = *opts.RequiresAttunement
	}
	bonus := 0
	charges := 0
	switch rarity {
	case "common":
		bonus = 0
	case "uncommon":
		bonus = 1
		if kind == "wand" || kind == "staff" || kind == "rod" {
			charges = 3
		}
	case "rare":
		bonus = 2
		if kind == "wand" || kind == "staff" || kind == "rod" {
			charges = 5
		}
	case "very rare":
		bonus = 3
		if kind == "wand" || kind == "staff" || kind == "rod" {
			charges = 7
		}
	case "legendary":
		bonus = 3
		charges = 7
	}
	if consumable {
		bonus = 0
		if kind == "potion" {
			charges = 1
		} else {
			charges = 1
		}
	}
	themeKey := s.themeKeyFrom(opts.Theme, opts.Concept)
	themeText := complianceSafeText(opts.Theme, themeKey)
	if strings.TrimSpace(opts.Theme) == "" {
		themeText = themeKey
	}
	effect := complianceSafeText(opts.Effect, "")
	desc := fmt.Sprintf("An original %s %s shaped by %s themes.", rarity, kind, themeText)
	if effect != "" {
		desc += " " + effect
	} else if bonus > 0 {
		desc += fmt.Sprintf(" It grants a +%d bonus appropriate to its kind.", bonus)
	} else {
		desc += " It provides a modest, circumstance-appropriate benefit."
	}
	if charges > 0 {
		desc += fmt.Sprintf(" It has %d charge(s) and regains one charge daily at dawn.", charges)
	}
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("An original %s %s with an original magical effect.", rarity, kind)
	}
	item := HomebrewMagicItem{
		ID:                 "item-" + homebrewSlug(name),
		Name:               name,
		Kind:               kind,
		Rarity:             rarity,
		RequiresAttunement: requiresAttunement,
		Bonus:              bonus,
		Charges:            charges,
		Description:        desc,
		Source:             compliance.HomebrewSource,
		License:            compliance.HomebrewLicense,
		CreatedAt:          time.Now().UTC(),
	}
	if requiresAttunement {
		item.Attunement = "requires attunement"
	}
	existing = append(existing, item)
	if err := s.saveMagicItems(campaign, existing); err != nil {
		return nil, err
	}
	return &item, nil
}

func normalizeFeatCategory(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	c = strings.ReplaceAll(c, " ", "_")
	c = strings.ReplaceAll(c, "-", "_")
	if c == "" {
		return "general"
	}
	return c
}

func featDefaultPrereq(category string) string {
	switch category {
	case "origin":
		return ""
	case "general":
		return "Level 4+"
	case "fighting_style":
		return "Fighting Style feature"
	case "epic_boon":
		return "Level 19+"
	}
	return ""
}

func (s *HomebrewService) generateFeatName(theme string, taken map[string]bool) string {
	themeKey := s.themeKeyFrom(theme, "")
	prefixes := classThemes[themeKey]
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		n := featNouns[(s.rollTotal("1d20", 1)-1)%len(featNouns)]
		candidate := p + " " + n
		if taken[strings.ToLower(candidate)] || !homebrewNameCompliant(candidate) {
			continue
		}
		if _, collision := srdCatalogCollision(candidate); collision {
			continue
		}
		return candidate
	}
	return uniqueHomebrewFallback("Original Feat", taken)
}

// GenerateFeat creates an original feat/ability entry balanced by category.
func (s *HomebrewService) GenerateFeat(campaign string, opts FeatGenOptions) (*HomebrewFeat, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	category := normalizeFeatCategory(opts.Category)
	if !homebrewFeatCategories[category] {
		return nil, fmt.Errorf("feat category must be origin, general, fighting_style or epic_boon")
	}
	existing, err := s.loadFeats(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, f := range existing {
		taken[strings.ToLower(f.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateFeatName(opts.Theme, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if hit, ok := srdCatalogCollision(name); ok {
			return nil, fmt.Errorf("homebrew feat %q conflicts with SRD entry %q", name, hit)
		}
		if taken[strings.ToLower(name)] {
			return nil, fmt.Errorf("homebrew feat %q already exists", name)
		}
	}
	prereq := strings.TrimSpace(opts.Prerequisite)
	if prereq == "" {
		prereq = featDefaultPrereq(category)
	}
	if complianceSafeText(prereq, "") == "" && prereq != "" {
		prereq = featDefaultPrereq(category)
	}
	ability := strings.ToLower(strings.TrimSpace(opts.AbilityIncrease))
	if ability == "" {
		switch category {
		case "general", "epic_boon":
			ability = "one ability score of your choice +1"
		}
	}
	ability = complianceSafeText(ability, "")
	var desc string
	themeKey := s.themeKeyFrom(opts.Theme, opts.Concept)
	themeText := complianceSafeText(opts.Theme, themeKey)
	if strings.TrimSpace(opts.Theme) == "" {
		themeText = themeKey
	}
	switch category {
	case "origin":
		desc = fmt.Sprintf("You gain an original knack tied to %s. Choose one skill or tool you lack proficiency with; you gain proficiency in it. Once per long rest, you can add a +2 bonus to a check made with a skill from that theme.", themeText)
	case "general":
		desc = fmt.Sprintf("Increase %s (maximum 20). Once per short rest, when you make a check or attack tied to %s themes, you can give yourself an edge on the roll.", ability, themeText)
	case "fighting_style":
		desc = fmt.Sprintf("You adopt an original %s combat style. Choose one weapon type or shield; you gain a +1 bonus to attack rolls or Armor Class while using it, as fits the style.", themeText)
	case "epic_boon":
		desc = fmt.Sprintf("Increase %s (maximum 30). Once per long rest, when a roll tied to %s themes fails, you can turn it into a success or grant an ally an immediate benefit.", ability, themeText)
	}
	concept := complianceSafeText(opts.Concept, "")
	if concept != "" {
		desc += " Concept: " + concept + "."
	}
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("An original %s feat with a balanced, theme-appropriate benefit.", category)
	}
	feat := HomebrewFeat{
		ID:              "feat-" + homebrewSlug(name),
		Name:            name,
		Category:        category,
		Prerequisite:    prereq,
		AbilityIncrease: ability,
		Description:     desc,
		Source:          compliance.HomebrewSource,
		License:         compliance.HomebrewLicense,
		CreatedAt:       time.Now().UTC(),
	}
	existing = append(existing, feat)
	if err := s.saveFeats(campaign, existing); err != nil {
		return nil, err
	}
	return &feat, nil
}
