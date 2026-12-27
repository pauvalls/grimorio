package services

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/monster/rules"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// HomebrewSpell is a generated, balance-checked homebrew spell persisted under
// <campaign>/homebrew/spells.json.
type HomebrewSpell struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Level         int       `json:"level"`
	School        string    `json:"school"`
	Classes       []string  `json:"classes,omitempty"`
	CastingTime   string    `json:"casting_time"`
	Range         string    `json:"range"`
	Components    string    `json:"components"`
	Duration      string    `json:"duration"`
	Concentration bool      `json:"concentration,omitempty"`
	Description   string    `json:"description"`
	HigherLevel   string    `json:"higher_level,omitempty"`
	Source        string    `json:"source"`
	License       string    `json:"license,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// HomebrewFeature is one feature in a generated class progression.
type HomebrewFeature struct {
	Level       int    `json:"level"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Recharge    string `json:"recharge,omitempty"`
	UsesMax     int    `json:"uses_max,omitempty"`
}

// HomebrewClass is a generated homebrew class persisted under
// <campaign>/homebrew/classes.json and registered in rules5e.
type HomebrewClass struct {
	Name                string            `json:"name"`
	EnglishName         string            `json:"english_name"`
	Concept             string            `json:"concept,omitempty"`
	Role                string            `json:"role"`
	Theme               string            `json:"theme"`
	Magic               string            `json:"magic"`
	Description         string            `json:"description"`
	HitDie              int               `json:"hit_die"`
	Primary             []string          `json:"primary"`
	Saves               []string          `json:"saves"`
	CastingType         string            `json:"casting_type"`
	SpellAbility        string            `json:"spell_ability,omitempty"`
	TemplateClass       string            `json:"template_class,omitempty"`
	ArmorProficiencies  string            `json:"armor_proficiencies,omitempty"`
	WeaponProficiencies string            `json:"weapon_proficiencies,omitempty"`
	ToolProficiencies   string            `json:"tool_proficiencies,omitempty"`
	SkillChoices        string            `json:"skill_choices,omitempty"`
	SubclassName        string            `json:"subclass_name,omitempty"`
	SubclassDescription string            `json:"subclass_description,omitempty"`
	Features            []HomebrewFeature `json:"features"`
	Table               string            `json:"table"`
	Source              string            `json:"source"`
	License             string            `json:"license,omitempty"`
	CreatedAt           time.Time         `json:"created_at"`
}

// HomebrewCreature is a generated, CR-balanced original creature persisted
// under <campaign>/homebrew/creatures.json.
type HomebrewCreature struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	CR          float64   `json:"cr"`
	XP          int       `json:"xp"`
	PB          int       `json:"proficiency_bonus"`
	Size        string    `json:"size"`
	Type        string    `json:"type"`
	Alignment   string    `json:"alignment,omitempty"`
	AC          int       `json:"ac"`
	HP          int       `json:"hp"`
	HitDice     string    `json:"hit_dice,omitempty"`
	Speed       string    `json:"speed,omitempty"`
	STR         int       `json:"str"`
	DEX         int       `json:"dex"`
	CON         int       `json:"con"`
	INT         int       `json:"int"`
	WIS         int       `json:"wis"`
	CHA         int       `json:"cha"`
	AttackBonus int       `json:"attack_bonus"`
	Damage      string    `json:"damage"`
	SaveDC      int       `json:"save_dc,omitempty"`
	Traits      []string  `json:"traits,omitempty"`
	Actions     []string  `json:"actions,omitempty"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
	License     string    `json:"license"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreatureGenOptions configures homebrew creature generation.
type CreatureGenOptions struct {
	Name       string
	Type       string
	Size       string
	Theme      string
	Concept    string
	DamageType string
	CR         float64
}

// HomebrewWeapon is a generated, balance-checked original weapon persisted
// under <campaign>/homebrew/weapons.json.
type HomebrewWeapon struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"` // simple | martial
	Kind        string    `json:"kind"`     // melee | ranged
	DamageDice  string    `json:"damage_dice"`
	DamageType  string    `json:"damage_type"`
	Properties  []string  `json:"properties,omitempty"`
	Mastery     string    `json:"mastery,omitempty"`
	Weight      string    `json:"weight,omitempty"`
	Cost        string    `json:"cost,omitempty"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
	License     string    `json:"license"`
	CreatedAt   time.Time `json:"created_at"`
}

// WeaponGenOptions configures homebrew weapon generation.
type WeaponGenOptions struct {
	Name       string
	Category   string
	Kind       string
	DamageDice string
	DamageType string
	Theme      string
	Properties []string
	Mastery    string
}

// HomebrewBackground is a generated original background persisted under
// <campaign>/homebrew/backgrounds.json.
type HomebrewBackground struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Description        string    `json:"description"`
	Skills             []string  `json:"skills"`
	Tools              []string  `json:"tools,omitempty"`
	Languages          []string  `json:"languages,omitempty"`
	Equipment          []string  `json:"equipment,omitempty"`
	FeatureName        string    `json:"feature_name"`
	FeatureDescription string    `json:"feature_description"`
	PersonalityTrait   string    `json:"personality_trait,omitempty"`
	Ideal              string    `json:"ideal,omitempty"`
	Bond               string    `json:"bond,omitempty"`
	Flaw               string    `json:"flaw,omitempty"`
	Source             string    `json:"source"`
	License            string    `json:"license"`
	CreatedAt          time.Time `json:"created_at"`
}

// BackgroundGenOptions configures homebrew background generation.
type BackgroundGenOptions struct {
	Name    string
	Concept string
	Theme   string
	Skills  []string
	Tool    string
}

// HomebrewService generates and persists balanced homebrew spells, classes,
// creatures, weapons and backgrounds.
type HomebrewService struct {
	baseDir string
	roller  *dice.Roller
}

// NewHomebrewService creates the service.
func NewHomebrewService(baseDir string, roller *dice.Roller) *HomebrewService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &HomebrewService{baseDir: baseDir, roller: roller}
}

func (s *HomebrewService) spellsPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "homebrew", "spells.json")
}

func (s *HomebrewService) classesPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "homebrew", "classes.json")
}

func (s *HomebrewService) loadSpells(campaign string) ([]HomebrewSpell, error) {
	data, err := os.ReadFile(s.spellsPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return []HomebrewSpell{}, nil
		}
		return nil, err
	}
	var out []HomebrewSpell
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("corrupt homebrew spells file: %w", err)
	}
	return out, nil
}

func (s *HomebrewService) saveSpells(campaign string, spells []HomebrewSpell) error {
	if err := os.MkdirAll(filepath.Dir(s.spellsPath(campaign)), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(spells, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.spellsPath(campaign) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.spellsPath(campaign))
}

func (s *HomebrewService) loadClasses(campaign string) ([]HomebrewClass, error) {
	data, err := os.ReadFile(s.classesPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return []HomebrewClass{}, nil
		}
		return nil, err
	}
	var out []HomebrewClass
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("corrupt homebrew classes file: %w", err)
	}
	return out, nil
}

func (s *HomebrewService) saveClasses(campaign string, classes []HomebrewClass) error {
	if err := os.MkdirAll(filepath.Dir(s.classesPath(campaign)), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(classes, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.classesPath(campaign) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.classesPath(campaign))
}

func (s *HomebrewService) creaturesPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "homebrew", "creatures.json")
}

func (s *HomebrewService) weaponsPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "homebrew", "weapons.json")
}

func (s *HomebrewService) backgroundsPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "homebrew", "backgrounds.json")
}

func (s *HomebrewService) loadCreatures(campaign string) ([]HomebrewCreature, error) {
	data, err := os.ReadFile(s.creaturesPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return []HomebrewCreature{}, nil
		}
		return nil, err
	}
	var out []HomebrewCreature
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("corrupt homebrew creatures file: %w", err)
	}
	return out, nil
}

func (s *HomebrewService) saveCreatures(campaign string, creatures []HomebrewCreature) error {
	if err := os.MkdirAll(filepath.Dir(s.creaturesPath(campaign)), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(creatures, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.creaturesPath(campaign) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.creaturesPath(campaign))
}

func (s *HomebrewService) loadWeapons(campaign string) ([]HomebrewWeapon, error) {
	data, err := os.ReadFile(s.weaponsPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return []HomebrewWeapon{}, nil
		}
		return nil, err
	}
	var out []HomebrewWeapon
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("corrupt homebrew weapons file: %w", err)
	}
	return out, nil
}

func (s *HomebrewService) saveWeapons(campaign string, weapons []HomebrewWeapon) error {
	if err := os.MkdirAll(filepath.Dir(s.weaponsPath(campaign)), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(weapons, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.weaponsPath(campaign) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.weaponsPath(campaign))
}

func (s *HomebrewService) loadBackgrounds(campaign string) ([]HomebrewBackground, error) {
	data, err := os.ReadFile(s.backgroundsPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return []HomebrewBackground{}, nil
		}
		return nil, err
	}
	var out []HomebrewBackground
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("corrupt homebrew backgrounds file: %w", err)
	}
	return out, nil
}

func (s *HomebrewService) saveBackgrounds(campaign string, backgrounds []HomebrewBackground) error {
	if err := os.MkdirAll(filepath.Dir(s.backgroundsPath(campaign)), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(backgrounds, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.backgroundsPath(campaign) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.backgroundsPath(campaign))
}

func homebrewSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n").Replace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '_' || r == '-':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "homebrew"
	}
	return b.String()
}

func validateHomebrewName(name string) error {
	for _, v := range compliance.ValidateHomebrewName(name) {
		if v.Severity == "error" {
			return fmt.Errorf("invalid homebrew name %q: %s", name, v.Message)
		}
	}
	return nil
}

func homebrewNameCompliant(name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	for _, v := range compliance.ValidateHomebrewName(name) {
		if v.Severity == "error" {
			return false
		}
	}
	return true
}

func complianceSafeText(text, fallback string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return fallback
	}
	for _, v := range compliance.ScanText(text) {
		if v.Severity == "error" {
			return fallback
		}
	}
	return text
}

func srdWeaponCollision(name string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, w := range rules5e.Weapons() {
		if strings.ToLower(strings.TrimSpace(w.Name)) == n {
			return w.Name, true
		}
	}
	for _, a := range rules5e.Armors() {
		if strings.ToLower(strings.TrimSpace(a.Name)) == n {
			return a.Name, true
		}
	}
	for _, m := range rules5e.MagicItems() {
		if strings.ToLower(strings.TrimSpace(m.Name)) == n {
			return m.Name, true
		}
	}
	return "", false
}

var srdBackgroundNames = map[string]bool{
	"acolyte":  true,
	"criminal": true,
	"sage":     true,
	"soldier":  true,
}

func (s *HomebrewService) rollTotal(expr string, fallback int) int {
	r, err := s.roller.Roll(expr, dice.Options{})
	if err != nil {
		return fallback
	}
	return r.Total
}

func abilityModifier(score int) int {
	return int(math.Floor(float64(score-10) / 2.0))
}

func stableStringHash(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// SpellGenOptions configures homebrew spell generation.
type SpellGenOptions struct {
	Name            string
	Level           int
	School          string
	Theme           string
	DamageType      string
	MultipleTargets bool
	Classes         []string
}

var spellSchools = []string{"Abjuration", "Conjuration", "Divination", "Enchantment", "Evocation", "Illusion", "Necromancy", "Transmutation"}

var spellDamageSingle = []string{"1d10", "2d10", "3d10", "5d10", "6d10", "8d10", "10d10", "11d10", "12d10", "15d10"}
var spellDamageMulti = []string{"1d6", "2d6", "4d6", "6d6", "7d6", "8d6", "11d6", "12d6", "13d6", "14d6"}

var spellNamePrefixes = map[string][]string{
	"Abjuration":    {"Aegis", "Warding", "Bulwark", "Sanctum", "Glimmering Ward"},
	"Conjuration":   {"Call", "Gate", "Summon", "Vortex", "Grasping"},
	"Divination":    {"Insight", "Omen", "Sight", "Revelation", "Whisper"},
	"Enchantment":   {"Beguiling", "Command", "Enthralling", "Charm", "Siren"},
	"Evocation":     {"Cinder", "Storm", "Solar", "Frost", "Thunder"},
	"Illusion":      {"Phantom", "Mirage", "Veil", "Shrouded", "Flicker"},
	"Necromancy":    {"Grave", "Blooming", "Withering", "Crimson", "Umbral"},
	"Transmutation": {"Runic", "Shifting", "Iron", "Verdant", "Kindled"},
}

var spellNameNouns = []string{"Bolt", "Burst", "Veil", "Grasp", "Ward", "Lance", "Bloom", "Cascade", "Seal", "Echo", "Mantle", "Spark"}

var damageTypesBySchool = map[string][]string{
	"Evocation":     {"fire", "cold", "lightning", "thunder", "force", "radiant"},
	"Abjuration":    {"force", "radiant", "thunder"},
	"Conjuration":   {"acid", "fire", "cold", "force"},
	"Divination":    {"psychic", "force"},
	"Enchantment":   {"psychic"},
	"Illusion":      {"psychic"},
	"Necromancy":    {"necrotic", "poison"},
	"Transmutation": {"acid", "thunder", "bludgeoning"},
}

var saveBySchool = map[string]string{
	"Abjuration": "dex", "Conjuration": "dex", "Divination": "wis",
	"Enchantment": "wis", "Evocation": "dex", "Illusion": "int",
	"Necromancy": "con", "Transmutation": "con",
}

func normalizeSchool(s string) (string, bool) {
	for _, sch := range spellSchools {
		if strings.EqualFold(sch, s) {
			return sch, true
		}
	}
	return "", false
}

func inferSchool(theme string) string {
	t := strings.ToLower(theme)
	switch {
	case strings.Contains(t, "fire") || strings.Contains(t, "storm") || strings.Contains(t, "lightning") || strings.Contains(t, "ice") || strings.Contains(t, "frost"):
		return "Evocation"
	case strings.Contains(t, "death") || strings.Contains(t, "necro") || strings.Contains(t, "blood") || strings.Contains(t, "shadow"):
		return "Necromancy"
	case strings.Contains(t, "mind") || strings.Contains(t, "dream") || strings.Contains(t, "illusion"):
		return "Illusion"
	case strings.Contains(t, "charm") || strings.Contains(t, "mind-control"):
		return "Enchantment"
	case strings.Contains(t, "ward") || strings.Contains(t, "shield") || strings.Contains(t, "holy"):
		return "Abjuration"
	case strings.Contains(t, "summon") || strings.Contains(t, "portal"):
		return "Conjuration"
	case strings.Contains(t, "prophecy") || strings.Contains(t, "knowledge") || strings.Contains(t, "sight"):
		return "Divination"
	case strings.Contains(t, "nature") || strings.Contains(t, "beast") || strings.Contains(t, "wild"):
		return "Transmutation"
	}
	return ""
}

func extraDice(diceExpr string) string {
	// "2d10" -> "1d10" (one extra die of the same size)
	idx := strings.Index(diceExpr, "d")
	if idx < 0 {
		return "1d6"
	}
	return "1" + diceExpr[idx:]
}

// GenerateSpell creates a balance-checked homebrew spell, persists it for the
// campaign and returns it ready for play.
func (s *HomebrewService) GenerateSpell(campaign string, opts SpellGenOptions) (*HomebrewSpell, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if opts.Level < 0 || opts.Level > 9 {
		return nil, fmt.Errorf("level must be between 0 and 9")
	}
	school := strings.TrimSpace(opts.School)
	if school == "" {
		if inferred := inferSchool(opts.Theme); inferred != "" {
			school = inferred
		} else {
			r, err := s.roller.Roll("1d8", dice.Options{})
			if err != nil {
				return nil, err
			}
			school = spellSchools[(r.Total-1)%len(spellSchools)]
		}
	}
	if norm, ok := normalizeSchool(school); ok {
		school = norm
	} else {
		return nil, fmt.Errorf("unknown school %q", opts.School)
	}
	existing, err := s.loadSpells(campaign)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateSpellName(school, existing)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if _, ok := rules5e.SpellByName(name); ok {
			return nil, fmt.Errorf("homebrew spell %q conflicts with an existing SRD spell", name)
		}
		for _, sp := range existing {
			if strings.EqualFold(sp.Name, name) {
				return nil, fmt.Errorf("homebrew spell %q already exists", name)
			}
		}
	}
	damageType := strings.ToLower(strings.TrimSpace(opts.DamageType))
	if damageType == "" {
		types := damageTypesBySchool[school]
		r, rerr := s.roller.Roll("1d6", dice.Options{})
		if rerr != nil {
			return nil, rerr
		}
		damageType = types[(r.Total-1)%len(types)]
	}
	saveAbility := saveBySchool[school]
	diceExpr := spellDamageSingle[opts.Level]
	if opts.MultipleTargets {
		diceExpr = spellDamageMulti[opts.Level]
	}
	castingTime := "1 action"
	rng := "60 feet"
	components := "V, S"
	duration := "Instantaneous"
	concentration := false
	secondary := ""
	switch school {
	case "Abjuration":
		rng = "Self"
		duration = "10 minutes"
		secondary = "You gain resistance to one damage type of your choice until the spell ends."
	case "Conjuration":
		rng = "30 feet"
		duration = "1 minute"
		concentration = true
		secondary = "A spectral shape of your choice occupies a 5-foot space for the duration."
	case "Divination":
		rng = "Self"
		duration = "1 minute"
		secondary = "You learn one true piece of information about the target or area (the DM decides what is revealed)."
	case "Enchantment":
		rng = "30 feet"
		duration = "1 minute"
		concentration = true
		secondary = "On a failed save the target is charmed by you until the spell ends, or until you or your allies harm it."
	case "Illusion":
		rng = "60 feet"
		duration = "1 minute"
		concentration = true
		secondary = "An illusory duplicate or sound of your choice appears within range and can be disbelieved with an Investigation check against your spell save DC."
	case "Necromancy":
		rng = "Touch"
		duration = "Instantaneous"
		secondary = "You regain hit points equal to half the damage dealt."
	case "Transmutation":
		rng = "Touch"
		duration = "1 minute"
		concentration = true
		secondary = "On a failed save the target's speed is halved until the spell ends."
	default: // Evocation
		secondary = ""
	}
	spellClasses := opts.Classes
	if len(spellClasses) == 0 {
		switch school {
		case "Evocation":
			spellClasses = []string{"mago", "hechicero", "bardo"}
		case "Necromancy":
			spellClasses = []string{"mago", "brujo", "clerigo"}
		case "Divination":
			spellClasses = []string{"mago", "clerigo", "druida"}
		case "Enchantment", "Illusion":
			spellClasses = []string{"mago", "bardo", "hechicero"}
		case "Abjuration":
			spellClasses = []string{"mago", "clerigo", "paladin"}
		case "Conjuration":
			spellClasses = []string{"mago", "hechicero", "druida"}
		default:
			spellClasses = []string{"mago", "druida", "hechicero"}
		}
	}
	normalizedClasses := make([]string, 0, len(spellClasses))
	for _, c := range spellClasses {
		if norm := rules5e.NormalizeClass(c); norm != "" {
			normalizedClasses = append(normalizedClasses, norm)
		} else if strings.TrimSpace(c) != "" {
			normalizedClasses = append(normalizedClasses, strings.ToLower(strings.TrimSpace(c)))
		}
	}
	desc := ""
	attackOrSave := ""
	if school == "Evocation" || school == "Abjuration" {
		attackOrSave = "Make a ranged spell attack against the target"
		if opts.MultipleTargets {
			attackOrSave = fmt.Sprintf("Each target must succeed on a %s saving throw", strings.ToUpper(saveAbility))
		}
	} else {
		attackOrSave = fmt.Sprintf("The target must succeed on a %s saving throw", strings.ToUpper(saveAbility))
	}
	desc = fmt.Sprintf("You shape %s magic into a focused effect. %s. On a hit or failed save, the target takes %s %s damage%s.",
		strings.ToLower(school), attackOrSave, diceExpr, damageType, map[bool]string{true: ", or half as much damage on a successful save", false: ""}[opts.MultipleTargets || school == "Evocation"])
	if opts.MultipleTargets {
		desc = strings.Replace(desc, "The target must succeed", "Each target must succeed", 1)
	}
	if secondary != "" {
		desc += " " + secondary
	}
	higher := ""
	if opts.Level == 0 {
		extra := extraDice(diceExpr)
		desc += fmt.Sprintf(" The damage increases by %s at 5th level, %s at 11th level and %s at 17th level.", extra, extra, extra)
	} else {
		extra := extraDice(diceExpr)
		higher = fmt.Sprintf("When you cast this spell using a spell slot of %d level or higher, the damage increases by %s for each slot level above %d.", opts.Level+1, extra, opts.Level)
	}
	sp := HomebrewSpell{
		ID:            "spell-" + homebrewSlug(name),
		Name:          name,
		Level:         opts.Level,
		School:        school,
		Classes:       normalizedClasses,
		CastingTime:   castingTime,
		Range:         rng,
		Components:    components,
		Duration:      duration,
		Concentration: concentration,
		Description:   desc,
		HigherLevel:   higher,
		Source:        compliance.HomebrewSource,
		License:       compliance.HomebrewLicense,
		CreatedAt:     time.Now().UTC(),
	}
	existing = append(existing, sp)
	if err := s.saveSpells(campaign, existing); err != nil {
		return nil, err
	}
	return &sp, nil
}

func (s *HomebrewService) generateSpellName(school string, existing []HomebrewSpell) string {
	taken := map[string]bool{}
	for _, sp := range existing {
		taken[strings.ToLower(sp.Name)] = true
	}
	prefixes := spellNamePrefixes[school]
	for i := 0; i < 30; i++ {
		pRoll, err := s.roller.Roll("1d20", dice.Options{})
		if err != nil {
			break
		}
		nRoll, err := s.roller.Roll("1d20", dice.Options{})
		if err != nil {
			break
		}
		prefix := prefixes[(pRoll.Total-1)%len(prefixes)]
		noun := spellNameNouns[(nRoll.Total-1)%len(spellNameNouns)]
		candidate := prefix + " " + noun
		if !taken[strings.ToLower(candidate)] && homebrewNameCompliant(candidate) {
			if _, ok := rules5e.SpellByName(candidate); !ok {
				return candidate
			}
		}
	}
	fallback := fmt.Sprintf("%s %s %d", prefixes[0], spellNameNouns[0], time.Now().UnixNano()%1000)
	if !homebrewNameCompliant(fallback) {
		fallback = fmt.Sprintf("Original Spell %d", time.Now().UnixNano()%1000)
	}
	return fallback
}

// ClassGenOptions configures homebrew class generation.
type ClassGenOptions struct {
	Name          string
	Concept       string
	Role          string
	Magic         string
	Theme         string
	SubclassName  string
	TemplateClass string
	HitDie        int
}

var classThemes = map[string][]string{
	"fire":    {"Cinder", "Ember", "Ashen", "Pyre"},
	"frost":   {"Frost", "Rime", "Winter", "Glacier"},
	"storm":   {"Storm", "Thunder", "Tempest", "Gale"},
	"shadow":  {"Umbral", "Night", "Shade", "Dusk"},
	"nature":  {"Sylvan", "Thorn", "Wild", "Grove"},
	"divine":  {"Radiant", "Dawn", "Sacred", "Halo"},
	"arcane":  {"Runic", "Astral", "Arcane", "Starborn"},
	"blood":   {"Crimson", "Sanguine", "Vein", "Scarlet"},
	"psionic": {"Mind", "Dream", "Psionic", "Echo"},
}

var roleTitles = map[string][]string{
	"martial":    {"Knight", "Warden", "Vanguard", "Champion"},
	"skirmisher": {"Blade", "Hunter", "Stalker", "Trickster"},
	"caster":     {"Mage", "Seer", "Invoker", "Binder"},
	"support":    {"Oracle", "Keeper", "Shepherd", "Envoy"},
}

func inferRole(concept string) string {
	c := strings.ToLower(concept)
	switch {
	case containsAny(c, "assassin", "thief", "rogue", "shadow", "hunter", "ranger", "duelist", "stalker", "trickster", "ninja"):
		return "skirmisher"
	case containsAny(c, "mage", "wizard", "sorcerer", "witch", "warlock", "shaman", "priest", "oracle", "psion", "summoner", "caster", "warlock"):
		return "caster"
	case containsAny(c, "healer", "bard", "support", "shepherd", "envoy", "oracle"):
		return "support"
	case containsAny(c, "warrior", "barbarian", "berserker", "fighter", "paladin", "knight", "guardian", "brute", "soldier"):
		return "martial"
	}
	return "martial"
}

func inferTheme(concept string) string {
	c := strings.ToLower(concept)
	switch {
	case containsAny(c, "fire", "flame", "pyro", "inferno", "cinder", "ember"):
		return "fire"
	case containsAny(c, "frost", "ice", "winter", "rime", "snow"):
		return "frost"
	case containsAny(c, "storm", "thunder", "lightning", "tempest", "wind", "gale"):
		return "storm"
	case containsAny(c, "shadow", "dark", "night", "umbral", "shade", "assassin"):
		return "shadow"
	case containsAny(c, "nature", "beast", "wild", "forest", "grove", "druid"):
		return "nature"
	case containsAny(c, "divine", "holy", "light", "radiant", "angel", "dawn", "priest"):
		return "divine"
	case containsAny(c, "blood", "sanguine", "crimson", "hemo"):
		return "blood"
	case containsAny(c, "mind", "psion", "dream", "psychic"):
		return "psionic"
	}
	return "arcane"
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func templateFor(casting string, role, theme string) (string, string) {
	switch casting {
	case "full":
		switch theme {
		case "divine":
			return "clerigo", "wis"
		case "nature", "storm":
			return "druida", "wis"
		case "shadow", "blood", "psionic":
			return "hechicero", "cha"
		default:
			if role == "support" {
				return "bardo", "cha"
			}
			return "mago", "int"
		}
	case "half":
		switch theme {
		case "nature", "storm", "shadow":
			return "ranger", "wis"
		default:
			return "paladin", "cha"
		}
	case "pact":
		return "brujo", "cha"
	default:
		return "", ""
	}
}

func castingTypeFromString(s string) (rules5e.CastingType, string) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none", "martial":
		return rules5e.CasterNone, "none"
	case "half":
		return rules5e.CasterHalf, "half"
	case "full":
		return rules5e.CasterFull, "full"
	case "pact":
		return rules5e.CasterPact, "pact"
	}
	return rules5e.CasterNone, "none"
}

// GenerateClass creates a complete level 1-20 homebrew class, registers it in
// rules5e so create_character_lore/sheet_level_up can use it, and persists it.
func (s *HomebrewService) GenerateClass(campaign string, opts ClassGenOptions) (*HomebrewClass, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	concept := strings.TrimSpace(opts.Concept)
	role := strings.ToLower(strings.TrimSpace(opts.Role))
	if role == "" {
		if concept != "" {
			role = inferRole(concept)
		} else {
			role = "martial"
		}
	}
	switch role {
	case "martial", "skirmisher", "caster", "support":
	default:
		return nil, fmt.Errorf("role must be martial, skirmisher, caster or support")
	}
	theme := strings.ToLower(strings.TrimSpace(opts.Theme))
	if theme == "" {
		theme = inferTheme(concept)
	}
	if _, ok := classThemes[theme]; !ok {
		theme = "arcane"
	}
	magic := strings.ToLower(strings.TrimSpace(opts.Magic))
	if magic == "" {
		switch role {
		case "caster":
			magic = "full"
		case "support":
			magic = "half"
		case "skirmisher":
			magic = "half"
		default:
			magic = "none"
		}
	}
	casterType, magicKey := castingTypeFromString(magic)
	if magicKey == "none" {
		casterType = rules5e.CasterNone
	}
	// Resolve the class name.
	existing, err := s.loadClasses(campaign)
	if err != nil {
		return nil, err
	}
	takenClasses := map[string]bool{}
	for _, c := range existing {
		takenClasses[c.Name] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		themeWords := classThemes[theme]
		for i := 0; i < 30; i++ {
			tRoll := s.rollTotal("1d20", 1)
			rRoll := s.rollTotal("1d20", 1)
			tw := themeWords[(tRoll-1)%len(themeWords)]
			rt := roleTitles[role][(rRoll-1)%len(roleTitles[role])]
			candidate := tw + " " + rt
			if !homebrewNameCompliant(candidate) {
				continue
			}
			candSlug := homebrewSlug(candidate)
			if takenClasses[candSlug] {
				continue
			}
			if _, err := rules5e.ClassDetails(candSlug); err == nil {
				continue
			}
			if rules5e.NormalizeClass(candSlug) != "" && !rules5e.IsCustomClass(candSlug) {
				continue
			}
			name = candidate
			break
		}
		if name == "" {
			name = fmt.Sprintf("Original Class %d", time.Now().UnixNano()%1000)
		}
	} else if err := validateHomebrewName(name); err != nil {
		return nil, err
	}
	slug := homebrewSlug(name)
	// Avoid collisions with built-in classes and existing custom classes.
	if _, err := rules5e.ClassDetails(slug); err == nil || rules5e.NormalizeClass(slug) != "" && !rules5e.IsCustomClass(slug) {
		return nil, fmt.Errorf("class %q already exists as a built-in class", name)
	}
	for _, c := range existing {
		if c.Name == slug {
			return nil, fmt.Errorf("homebrew class %q already exists", name)
		}
	}
	hitDie := opts.HitDie
	if hitDie == 0 {
		switch role {
		case "martial":
			hitDie = 10
			if containsAny(strings.ToLower(concept), "barbar", "berserk", "brute", "giant") {
				hitDie = 12
			}
		case "caster":
			hitDie = 6
		default:
			hitDie = 8
		}
	}
	if hitDie < 6 || hitDie > 12 {
		return nil, fmt.Errorf("hit_die must be between 6 and 12")
	}
	sheetName := slug
	template, ability := templateFor(magicKey, role, theme)
	if opts.TemplateClass != "" {
		if t := rules5e.Class(opts.TemplateClass); t != nil && t.Caster != rules5e.CasterNone {
			template = t.Name
			ability = t.SpellAbility
		}
	}
	ability = strings.ToLower(strings.TrimSpace(ability))
	if casterType == rules5e.CasterNone {
		template = ""
		ability = ""
	}
	if casterType != rules5e.CasterNone && template == "" {
		template, ability = templateFor(magicKey, role, theme)
	}
	primary := []string{"str", "con"}
	saves := []string{"str", "con"}
	armor := "Light armor, medium armor, shields"
	weapons := "Simple weapons, martial weapons"
	tools := "None"
	skills := "Choose two from Athletics, Intimidation, Perception and Survival"
	switch role {
	case "skirmisher":
		primary = []string{"dex", "con", "cha"}
		saves = []string{"dex", "int"}
		armor = "Light armor"
		weapons = "Simple weapons, shortswords, ranged martial weapons"
		tools = "Thieves' tools"
		skills = "Choose three from Acrobatics, Deception, Investigation, Perception, Stealth and Survival"
	case "caster":
		primary = []string{ability, "con", "dex"}
		saves = []string{"int", "wis"}
		if ability == "cha" {
			saves = []string{"wis", "cha"}
		}
		armor = "None"
		weapons = "Simple weapons"
		tools = "None"
		skills = "Choose two from Arcana, History, Insight, Investigation and Religion"
	case "support":
		primary = []string{ability, "wis", "con"}
		saves = []string{"wis", "cha"}
		armor = "Light armor, shields"
		weapons = "Simple weapons"
		tools = "Herbalism kit"
		skills = "Choose two from Insight, Medicine, Nature, Persuasion and Religion"
	}
	if len(primary) > 0 && primary[0] == "" {
		primary = []string{"str", "con"}
	}
	subclass := strings.TrimSpace(opts.SubclassName)
	if subclass == "" {
		themeWord := titleCase(theme)
		switch role {
		case "martial":
			subclass = "Order of the " + themeWord
		case "skirmisher":
			subclass = "Path of the " + themeWord
		case "caster":
			subclass = "Tradition of the " + themeWord
		case "support":
			subclass = "Circle of the " + themeWord
		}
	}
	themeWord := titleCase(theme)
	conceptText := concept
	if conceptText == "" {
		conceptText = fmt.Sprintf("%s %s", themeWord, role)
	}
	features := buildHomebrewFeatures(sheetName, role, theme, themeWord, subclass, magicKey)
	featureMap := map[int][]rules5e.FeatureDef{}
	hbFeatures := make([]HomebrewFeature, 0, len(features))
	levels := make([]int, 0, len(features))
	for lvl := range features {
		levels = append(levels, lvl)
	}
	sort.Ints(levels)
	for _, lvl := range levels {
		for _, f := range features[lvl] {
			hbFeatures = append(hbFeatures, HomebrewFeature{Level: lvl, Name: f.Name, Description: f.Description, Recharge: f.Recharge, UsesMax: f.UsesMax})
			featureMap[lvl] = append(featureMap[lvl], f)
		}
	}
	// Build markdown table with features per level.
	var tb strings.Builder
	tb.WriteString("| Level | Proficiency Bonus | Features |\n|---|---|---|\n")
	for lvl := 1; lvl <= 20; lvl++ {
		names := []string{}
		for _, f := range featureMap[lvl] {
			names = append(names, f.Name)
		}
		fmt.Fprintf(&tb, "| %d | +%d | %s |\n", lvl, rules5e.ProficiencyBonus(lvl), strings.Join(names, ", "))
	}
	roleBlurb := map[string]string{
		"martial":    "You stand at the front line, trading blows and protecting your allies.",
		"skirmisher": "You strike fast and fade away, exploiting openings with precision.",
		"caster":     "You channel raw " + theme + " power into spells that reshape the battlefield.",
		"support":    "You sustain and empower allies with " + theme + " blessings and tactics.",
	}[role]
	desc := fmt.Sprintf("### %s\n\n%s\n\nA %s built around %s. %s\n\n**Role:** %s · **Theme:** %s · **Hit Die:** d%d · **Magic:** %s",
		titleCase(name), conceptText, role, theme, roleBlurb, role, theme, hitDie, magic)
	ci := &rules5e.ClassInfo{
		Name:         sheetName,
		Aliases:      []string{strings.ToLower(name)},
		HitDie:       hitDie,
		Primary:      primary,
		Saves:        saves,
		Caster:       casterType,
		SpellAbility: ability,
		Features:     featureMap,
	}
	if template != "" {
		if t := rules5e.Class(template); t != nil {
			ci.Cantrips = t.Cantrips
			ci.SpellsKnown = t.SpellsKnown
			ci.SpellAbility = ability
			if ci.SpellAbility == "" {
				ci.SpellAbility = t.SpellAbility
			}
			ci.Spells = rules5e.SpellList(template)
		}
	}
	if err := rules5e.RegisterCustomClass(ci); err != nil {
		return nil, fmt.Errorf("register homebrew class: %w", err)
	}
	hb := HomebrewClass{
		Name:                sheetName,
		EnglishName:         name,
		Concept:             concept,
		Role:                role,
		Theme:               theme,
		Magic:               magicKey,
		Description:         desc,
		HitDie:              hitDie,
		Primary:             primary,
		Saves:               saves,
		CastingType:         string(casterType),
		SpellAbility:        ci.SpellAbility,
		TemplateClass:       template,
		ArmorProficiencies:  armor,
		WeaponProficiencies: weapons,
		ToolProficiencies:   tools,
		SkillChoices:        skills,
		SubclassName:        subclass,
		SubclassDescription: fmt.Sprintf("%s: a %s specialty within the %s discipline.", subclass, theme, role),
		Features:            hbFeatures,
		Table:               tb.String(),
		Source:              compliance.HomebrewSource,
		License:             compliance.HomebrewLicense,
		CreatedAt:           time.Now().UTC(),
	}
	existing = append(existing, hb)
	if err := s.saveClasses(campaign, existing); err != nil {
		return nil, err
	}
	return &hb, nil
}

func buildHomebrewFeatures(name, role, theme, themeWord, subclass, magic string) map[int][]rules5e.FeatureDef {
	fd := func(n, d, recharge string, uses int) rules5e.FeatureDef {
		return rules5e.FeatureDef{Name: n, Description: d, Recharge: recharge, UsesMax: uses}
	}
	out := map[int][]rules5e.FeatureDef{}
	add := func(lvl int, f ...rules5e.FeatureDef) { out[lvl] = append(out[lvl], f...) }
	asi := func(lvl int) {
		add(lvl, fd("Ability Score Improvement", "Increase ability scores or take a feat.", "", 0))
	}
	switch role {
	case "martial":
		add(1, fd(name+" Training", "You gain proficiency with the weapons and armor of your order.", "", 0),
			fd("Second Wind", "Regain 1d10 + level hit points as a bonus action.", "short", 1))
		add(2, fd("Battle Surge", "Take one additional action on your turn.", "short", 1))
		add(3, fd(subclass, "Choose the "+subclass+" specialty.", "", 0))
		asi(4)
		add(5, fd("Extra Attack", "Attack twice when you take the Attack action.", "", 0))
		add(6, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(7, fd("Rallying Presence", "Allies within 10 feet gain a bonus to saving throws against fear.", "", 0))
		asi(8)
		add(9, fd("Indomitable", "Reroll a failed saving throw.", "long", 1))
		add(10, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(11, fd("Extra Attack (2)", "Attack three times when you take the Attack action.", "", 0))
		asi(12)
		add(13, fd("Indomitable (2 uses)", "Reroll failed saving throws twice per long rest.", "long", 2))
		add(14, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(15, fd("Unyielding", "When reduced to 0 HP but not killed, drop to 1 HP instead.", "long", 1))
		asi(16)
		add(17, fd("Battle Surge (2 uses)", "Use Battle Surge twice per short rest.", "short", 2))
		add(18, fd(themeWord+" Mastery", "Your attacks carry the weight of "+theme+".", "", 0))
		asi(19)
		add(20, fd(themeWord+" Champion", "Once per turn, add your level to the damage of one hit.", "", 0))
	case "skirmisher":
		add(1, fd("Expertise", "Double proficiency on two skills.", "", 0),
			fd("Precision Strike", "Deal extra 1d6 damage when you have advantage or an ally is within 5 feet.", "", 0))
		add(2, fd("Quick Step", "Dash, Disengage or Hide as a bonus action.", "", 0))
		add(3, fd(subclass, "Choose the "+subclass+" specialty.", "", 0))
		asi(4)
		add(5, fd("Uncanny Dodge", "Halve damage from one attack per turn.", "", 0))
		add(6, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(7, fd("Evasion", "Take half or no damage from Dexterity saves.", "", 0))
		asi(8)
		add(9, fd("Shadowstep", "Teleport up to 30 feet between dim light or darkness once per short rest.", "short", 1))
		add(10, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(11, fd("Reliable Talent", "Treat trained skill rolls of 9 or lower as 10.", "", 0))
		asi(12)
		add(13, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(14, fd("Blindsense", "Sense hidden or invisible creatures within 10 feet.", "", 0))
		add(15, fd("Slippery Mind", "Gain proficiency in Wisdom saving throws.", "", 0))
		asi(16)
		add(17, fd("Deadly Precision", "Precision Strike damage increases to 3d6.", "", 0))
		add(18, fd("Elusive", "No attack roll has advantage against you.", "", 0))
		asi(19)
		add(20, fd(themeWord+" Master", "Once per short rest, turn a missed attack into a hit.", "short", 1))
	case "support":
		add(1, fd("Spellcasting", "Cast spells using "+strings.ToUpper(magic)+" ability.", "", 0),
			fd("Blessing of the "+themeWord, "Grant an ally 1d4 to a roll as a bonus action.", "short", 1))
		add(2, fd("Channel Power", "Channel "+theme+" energy once per short rest.", "short", 1))
		add(3, fd(subclass, "Choose the "+subclass+" specialty.", "", 0))
		asi(4)
		add(5, fd("Empowered Blessing", "Blessing die becomes d6.", "", 0))
		add(6, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(7, fd("Aura of Resolve", "Allies within 10 feet add your modifier to saves versus fear.", "", 0))
		asi(8)
		add(9, fd("Greater Restoration", "Restore one ally's expended feature or condition once per long rest.", "long", 1))
		add(10, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(11, fd("Empowered Blessing (2)", "Blessing die becomes d8.", "", 0))
		asi(12)
		add(13, fd("Channel Power (2 uses)", "Channel Power twice per short rest.", "short", 2))
		add(14, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(15, fd("Sanctuary", "Allies within 10 feet gain resistance to one damage type of your choice.", "", 0))
		asi(16)
		add(17, fd("Empowered Blessing (3)", "Blessing die becomes d10.", "", 0))
		add(18, fd("Aura of Courage", "Allies within 30 feet cannot be frightened.", "", 0))
		asi(19)
		add(20, fd(themeWord+" Shepherd", "Regain all Channel Power uses when you roll initiative with none left.", "", 0))
	default: // caster
		add(1, fd("Spellcasting", "Cast spells using your spellcasting ability.", "", 0),
			fd(themeWord+" Spark", "You know one extra cantrip of your choice.", "", 0))
		add(2, fd("Font of Power", "Recover spell power on a short rest once per long rest.", "long", 1))
		add(3, fd(subclass, "Choose the "+subclass+" specialty.", "", 0))
		asi(4)
		add(5, fd("Empowered Casting", "Add your spellcasting modifier to one damage roll per turn.", "", 0))
		add(6, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(7, fd("Arcane Resilience", "Gain advantage on concentration checks.", "", 0))
		asi(8)
		add(9, fd("Penetrating Magic", "Targets have disadvantage on saves against your "+theme+" spells once per short rest.", "short", 1))
		add(10, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(11, fd("Focused Casting", "You can concentrate on one more effect of the same spell.", "", 0))
		asi(12)
		add(13, fd("Greater Font", "Recover spell power twice per long rest.", "long", 2))
		add(14, fd(subclass+" Feature", "Specialty feature.", "", 0))
		add(15, fd("Spell Turning", "Reflect one spell targeting you once per long rest.", "long", 1))
		asi(16)
		add(17, fd("Spell Mastery", "Cast one 1st-level spell at will.", "", 0))
		add(18, fd("Overchannel", "Maximize one damaging spell once per long rest.", "long", 1))
		asi(19)
		add(20, fd(themeWord+" Archon", "Once per long rest, cast a 9th-level "+theme+" spell without expending a slot.", "long", 1))
	}
	return out
}

var homebrewValidCRs = []float64{
	0, 0.125, 0.25, 0.5,
	1, 2, 3, 4, 5, 6, 7, 8, 9, 10,
	11, 12, 13, 14, 15, 16, 17, 18, 19, 20,
	21, 22, 23, 24, 25, 26, 27, 28, 29, 30,
}

func canonicalHomebrewCR(cr float64) float64 {
	best := homebrewValidCRs[0]
	bestDist := math.Abs(cr - best)
	for _, v := range homebrewValidCRs[1:] {
		d := math.Abs(cr - v)
		if d < bestDist || (d == bestDist && v > best) {
			best = v
			bestDist = d
		}
	}
	return best
}

func isValidHomebrewCR(cr float64) bool {
	for _, v := range homebrewValidCRs {
		if cr == v {
			return true
		}
	}
	return false
}

func (s *HomebrewService) themeKeyFrom(theme, concept string) string {
	t := strings.ToLower(strings.TrimSpace(theme))
	if _, ok := classThemes[t]; ok {
		return t
	}
	combined := t
	if strings.TrimSpace(concept) != "" {
		if combined != "" {
			combined += " "
		}
		combined += concept
	}
	if combined != "" {
		inferred := inferTheme(combined)
		if _, ok := classThemes[inferred]; ok {
			return inferred
		}
	}
	return "arcane"
}

func hasComplianceViolation(text string) bool {
	for _, v := range compliance.ScanText(text) {
		if v.Severity == "error" {
			return true
		}
	}
	return false
}

func uniqueHomebrewFallback(base string, taken map[string]bool) string {
	if !homebrewNameCompliant(base) {
		base = "Original Entry"
	}
	candidate := base
	for i := 2; taken[strings.ToLower(candidate)] || !homebrewNameCompliant(candidate); i++ {
		candidate = fmt.Sprintf("%s %d", base, i)
	}
	return candidate
}

var homebrewCreatureTypes = map[string]bool{
	"aberration": true, "beast": true, "celestial": true, "construct": true,
	"dragon": true, "elemental": true, "fey": true, "fiend": true, "giant": true,
	"humanoid": true, "monstrosity": true, "ooze": true, "plant": true, "undead": true,
}

var homebrewSizeNames = map[string]string{
	"tiny": "Tiny", "small": "Small", "medium": "Medium",
	"large": "Large", "huge": "Huge", "gargantuan": "Gargantuan",
}

var homebrewDamageTypes = map[string]bool{
	"acid": true, "bludgeoning": true, "cold": true, "fire": true, "force": true,
	"lightning": true, "necrotic": true, "piercing": true, "poison": true,
	"psychic": true, "radiant": true, "slashing": true, "thunder": true,
}

var creaturePrimaryAbilities = map[string][]string{
	"aberration":  {"int", "wis"},
	"beast":       {"str", "dex"},
	"celestial":   {"wis", "cha"},
	"construct":   {"str", "con"},
	"dragon":      {"str", "con"},
	"elemental":   {"str", "con"},
	"fey":         {"dex", "cha"},
	"fiend":       {"str", "cha"},
	"giant":       {"str", "con"},
	"humanoid":    {"dex", "wis"},
	"monstrosity": {"str", "con"},
	"ooze":        {"con", "str"},
	"plant":       {"con", "wis"},
	"undead":      {"con", "str"},
}

var creatureNameNouns = map[string][]string{
	"aberration":  {"Gazer", "Horror", "Wisp", "Lurker", "Maw"},
	"beast":       {"Stalker", "Prowler", "Fang", "Runner", "Brute"},
	"celestial":   {"Herald", "Sentinel", "Lampbearer", "Warden", "Choir"},
	"construct":   {"Automaton", "Golem", "Engine", "Sentinel", "Frame"},
	"dragon":      {"Wyrmling", "Drake", "Scale", "Wing", "Warden"},
	"elemental":   {"Spark", "Tide", "Gale", "Cinder", "Shard"},
	"fey":         {"Trickster", "Dancer", "Glimmer", "Piper", "Thorn"},
	"fiend":       {"Shade", "Temptor", "Cinder", "Gloom", "Horn"},
	"giant":       {"Titan", "Colossus", "Stomper", "Brute", "Mountain"},
	"humanoid":    {"Raider", "Scout", "Guard", "Adept", "Wanderer"},
	"monstrosity": {"Stalker", "Mantis", "Terror", "Howler", "Crawler"},
	"ooze":        {"Slime", "Gel", "Brine", "Mire", "Blob"},
	"plant":       {"Bloom", "Thorn", "Vine", "Spore", "Bramble"},
	"undead":      {"Revenant", "Shade", "Wraith", "Soldier", "Whisper"},
}

var creatureRoles = map[string]string{
	"aberration": "ambusher", "beast": "predator", "celestial": "guardian",
	"construct": "sentinel", "dragon": "apex hunter", "elemental": "living hazard",
	"fey": "trickster", "fiend": "tempter", "giant": "brawler", "humanoid": "skirmisher",
	"monstrosity": "stalker", "ooze": "hazard", "plant": "warden", "undead": "relentless foe",
}

var creatureAttackNouns = map[string]string{
	"aberration": "tentacle", "beast": "bite", "celestial": "radiant strike",
	"construct": "slam", "dragon": "claw", "elemental": "elemental strike",
	"fey": "thorn", "fiend": "claw", "giant": "club", "humanoid": "weapon",
	"monstrosity": "claw", "ooze": "pseudopod", "plant": "vine", "undead": "touch",
}

var creatureTraitsByType = map[string][]string{
	"aberration": {
		"Alien Senses: It notices creatures within 30 feet by unnatural means, even in darkness.",
		"Unsettling Presence: Foes that start their turn near it feel watched and uneasy.",
	},
	"beast": {
		"Keen Senses: It has an edge on Perception checks that rely on smell or hearing.",
		"Pack Instinct: It coordinates with nearby allies to surround a target.",
	},
	"celestial": {
		"Radiant Aura: Dim light clings to it, and shadows near it seem thinner.",
		"Warding Light: It resists effects that would frighten or corrupt it.",
	},
	"construct": {
		"Living Frame: It does not need to breathe, eat, or sleep.",
		"Sturdy Build: Effects that would change its shape have a harder time affecting it.",
	},
	"dragon": {
		"Darkvision 60 ft.: It sees in darkness out to 60 feet.",
		"Elemental Blood: Its attacks carry the flavor of its native element.",
	},
	"elemental": {
		"Elemental Form: It can slip through spaces suited to its native element.",
		"Unstable Core: Harming it releases a brief pulse of its element.",
	},
	"fey": {
		"Fey Step: It can slip between shadows and vanish from notice for a moment.",
		"Mirror Charm: It has an edge on checks to resist being charmed.",
	},
	"fiend": {
		"Darkvision 60 ft.: It sees in darkness out to 60 feet.",
		"Dread Glare: It can unsettle one foe within 30 feet.",
	},
	"giant": {
		"Mighty Frame: It has an edge on checks to shove or grapple.",
		"Long Reach: Its limbs let it threaten nearby spaces with ease.",
	},
	"humanoid": {
		"Field Discipline: It has an edge on checks to resist fear.",
		"Tactical Eye: It quickly spots openings in an enemy's guard.",
	},
	"monstrosity": {
		"Predator Senses: It tracks prey by scent and movement.",
		"Thick Hide: Its natural armor turns aside glancing blows.",
	},
	"ooze": {
		"Boneless: It squeezes through narrow gaps without slowing.",
		"Acidic Touch: Its body eats away at nearby surfaces.",
	},
	"plant": {
		"Rooted: It has an edge on checks to resist being knocked prone.",
		"Sunlit Vigor: Bright light makes it harder to pin down.",
	},
	"undead": {
		"Darkvision 60 ft.: It sees in darkness out to 60 feet.",
		"Unliving: It does not need to breathe, eat, or sleep.",
	},
}

var creatureThemeTraits = map[string]string{
	"fire":    "Ember Glow: Faint heat and light radiate from it.",
	"frost":   "Rime Coat: Frost gathers on surfaces it touches.",
	"storm":   "Static Charge: Sparks jump between its limbs when it moves.",
	"shadow":  "Shade Cloak: It blends into dim light and darkness.",
	"blood":   "Crimson Hunger: It grows bolder near wounded foes.",
	"divine":  "Hallowed Mark: A soft glow reveals its presence to the faithful.",
	"psionic": "Quiet Mind: It senses strong emotions nearby.",
	"nature":  "Grove Bond: Plants and beasts near it grow calm.",
	"arcane":  "Runic Trace: Faint glyphs flicker across its body.",
}

func (s *HomebrewService) generateCreatureName(ctype, theme, concept string, taken map[string]bool) string {
	themeKey := s.themeKeyFrom(theme, concept)
	prefixes := classThemes[themeKey]
	nouns := creatureNameNouns[ctype]
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		n := nouns[(s.rollTotal("1d20", 1)-1)%len(nouns)]
		candidate := p + " " + n
		if !taken[strings.ToLower(candidate)] && homebrewNameCompliant(candidate) {
			return candidate
		}
	}
	return uniqueHomebrewFallback("Original "+titleCase(ctype), taken)
}

func (s *HomebrewService) generateCreatureAbilities(ctype string, cr float64) rules.Stats {
	low := 8 + int(cr/6)
	if low > 12 {
		low = 12
	}
	mid := 10 + int(cr/5)
	if mid > 15 {
		mid = 15
	}
	high := 14 + int(cr/7)
	if high > 18 {
		high = 18
	}
	primary := creaturePrimaryAbilities[ctype]
	pick := func(key string) int {
		v := low
		if stringInSlice(key, primary) {
			v = high
		} else if key == "con" {
			v = mid
		}
		v += s.rollTotal("1d3", 1) - 1
		if v < 1 {
			v = 1
		}
		if v > 30 {
			v = 30
		}
		return v
	}
	stats := rules.Stats{
		STR: pick("str"), DEX: pick("dex"), CON: pick("con"),
		INT: pick("int"), WIS: pick("wis"), CHA: pick("cha"),
	}
	if stats.CON < 10 {
		stats.CON = 10
	}
	return stats
}

func stringInSlice(v string, list []string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func creatureHitDice(targetHP int, size rules.Size, conMod int) string {
	die := rules.HitDieForSize(size)
	bestN := 1
	bestDiff := math.MaxInt
	for n := 1; n <= 2000; n++ {
		hp := rules.HPFromHitDice(n, die, conMod)
		diff := hp - targetHP
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			bestN = n
		}
	}
	flat := bestN * conMod
	switch {
	case flat > 0:
		return fmt.Sprintf("%dd%d + %d", bestN, die, flat)
	case flat < 0:
		return fmt.Sprintf("%dd%d - %d", bestN, die, -flat)
	default:
		return fmt.Sprintf("%dd%d", bestN, die)
	}
}

func creatureDamageExpression(dprMin, dprMax float64, abilityMod int, damageType string) string {
	target := (dprMin + dprMax) / 2
	if target <= 0 {
		return "0 " + damageType
	}
	sizes := []int{6, 8, 10, 12, 4}
	best := ""
	bestDiff := math.MaxFloat64
	for mod := abilityMod; mod >= -5; mod-- {
		for _, sides := range sizes {
			avgDie := float64(sides+1) / 2.0
			n := int(math.Round((target - float64(mod)) / avgDie))
			if n < 1 {
				n = 1
			}
			avg := float64(n)*avgDie + float64(mod)
			if avg < dprMin || avg > dprMax {
				continue
			}
			diff := math.Abs(avg - target)
			if diff < bestDiff {
				bestDiff = diff
				switch {
				case mod > 0:
					best = fmt.Sprintf("%dd%d + %d", n, sides, mod)
				case mod < 0:
					best = fmt.Sprintf("%dd%d - %d", n, sides, -mod)
				default:
					best = fmt.Sprintf("%dd%d", n, sides)
				}
			}
		}
		if best != "" {
			break
		}
	}
	if best == "" {
		n := int(math.Round(target / 2.5))
		if n < 1 {
			n = 1
		}
		best = fmt.Sprintf("%dd4", n)
	}
	return best + " " + damageType
}

func inferCreatureDamageType(theme, concept, ctype string) string {
	text := strings.ToLower(theme + " " + concept)
	switch {
	case containsAny(text, "fire", "flame", "ember", "cinder", "pyre", "inferno"):
		return "fire"
	case containsAny(text, "frost", "ice", "cold", "winter", "rime", "snow"):
		return "cold"
	case containsAny(text, "lightning", "storm", "tempest", "gale"):
		return "lightning"
	case containsAny(text, "thunder", "sonic"):
		return "thunder"
	case containsAny(text, "poison", "venom", "toxic"):
		return "poison"
	case containsAny(text, "acid", "slime", "ooze"):
		return "acid"
	case containsAny(text, "necro", "death", "grave", "undead", "shadow", "gloom"):
		return "necrotic"
	case containsAny(text, "psychic", "mind", "dream", "psion"):
		return "psychic"
	case containsAny(text, "radiant", "holy", "divine", "light", "dawn"):
		return "radiant"
	case containsAny(text, "force", "arcane", "astral"):
		return "force"
	}
	switch ctype {
	case "beast", "monstrosity", "dragon", "humanoid":
		return "slashing"
	case "ooze", "plant":
		return "bludgeoning"
	default:
		return "bludgeoning"
	}
}

func creatureSpeed(ctype string) string {
	switch ctype {
	case "dragon", "celestial", "fey", "elemental", "aberration":
		return "10 ft., fly 60 ft."
	case "ooze":
		return "20 ft., climb 20 ft."
	case "plant":
		return "20 ft."
	default:
		return "30 ft."
	}
}

func creatureAlignment(ctype string) string {
	switch ctype {
	case "beast", "ooze", "construct", "plant":
		return "unaligned"
	case "fiend", "undead":
		return "neutral evil"
	case "celestial":
		return "neutral good"
	default:
		return "neutral"
	}
}

// GenerateCreature creates a CR-balanced original creature, persists it for the
// campaign and returns it ready for play.
func (s *HomebrewService) GenerateCreature(campaign string, opts CreatureGenOptions) (*HomebrewCreature, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	ctype := strings.ToLower(strings.TrimSpace(opts.Type))
	if ctype == "" {
		ctype = "aberration"
	}
	if !homebrewCreatureTypes[ctype] {
		return nil, fmt.Errorf("unknown creature type %q", opts.Type)
	}
	sizeName := "Medium"
	if strings.TrimSpace(opts.Size) != "" {
		norm, ok := homebrewSizeNames[strings.ToLower(strings.TrimSpace(opts.Size))]
		if !ok {
			return nil, fmt.Errorf("unknown creature size %q", opts.Size)
		}
		sizeName = norm
	}
	cr := opts.CR
	if cr <= 0 {
		cr = 1
	}
	if _, err := rules.GetStatsForCR(cr); err != nil {
		return nil, err
	}
	cr = canonicalHomebrewCR(cr)
	stats, err := rules.GetStatsForCR(cr)
	if err != nil {
		return nil, err
	}
	damageType := strings.ToLower(strings.TrimSpace(opts.DamageType))
	if damageType == "" {
		damageType = inferCreatureDamageType(opts.Theme, opts.Concept, ctype)
	}
	if !homebrewDamageTypes[damageType] {
		return nil, fmt.Errorf("unknown damage type %q", opts.DamageType)
	}
	existing, err := s.loadCreatures(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, c := range existing {
		taken[strings.ToLower(c.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateCreatureName(ctype, opts.Theme, opts.Concept, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if taken[strings.ToLower(name)] {
			return nil, fmt.Errorf("homebrew creature %q already exists", name)
		}
	}
	size := rules.Size(sizeName)
	abilities := s.generateCreatureAbilities(ctype, cr)
	hp := (stats.HPMin + stats.HPMax) / 2
	conMod := abilityModifier(abilities.CON)
	hitDice := creatureHitDice(hp, size, conMod)
	damageMod := abilityModifier(abilities.STR)
	if dexMod := abilityModifier(abilities.DEX); dexMod > damageMod {
		damageMod = dexMod
	}
	if damageMod < 0 {
		damageMod = 0
	}
	damage := creatureDamageExpression(stats.DPRMin, stats.DPRMax, damageMod, damageType)
	traits := []string{}
	if list := creatureTraitsByType[ctype]; len(list) > 0 {
		idx := (s.rollTotal("1d20", 1) - 1) % len(list)
		traits = append(traits, list[idx])
	}
	themeKey := s.themeKeyFrom(opts.Theme, opts.Concept)
	if strings.TrimSpace(opts.Theme+opts.Concept) != "" {
		if trait, ok := creatureThemeTraits[themeKey]; ok {
			traits = append(traits, trait)
		}
	}
	attackNoun := creatureAttackNouns[ctype]
	actions := []string{
		fmt.Sprintf("Melee Attack (%s): +%d to hit, reach 5 ft., one target. Hit: %s.", attackNoun, stats.AttackBonus, damage),
	}
	themeText := complianceSafeText(opts.Theme, themeKey)
	conceptText := complianceSafeText(opts.Concept, "")
	desc := fmt.Sprintf("%s is an original %s %s (CR %s) shaped by %s themes. It fills the %s role and makes a distinctive encounter.",
		name, strings.ToLower(sizeName), ctype, strconv.FormatFloat(cr, 'f', -1, 64), themeText, creatureRoles[ctype])
	if conceptText != "" {
		desc += " Concept: " + conceptText + "."
	}
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("%s is an original %s %s of CR %s.", name, strings.ToLower(sizeName), ctype, strconv.FormatFloat(cr, 'f', -1, 64))
	}
	creature := HomebrewCreature{
		ID:          "creature-" + homebrewSlug(name),
		Name:        name,
		CR:          cr,
		XP:          rules.XPForCR(cr),
		PB:          rules.PBForCR(cr),
		Size:        sizeName,
		Type:        ctype,
		Alignment:   creatureAlignment(ctype),
		AC:          stats.AC,
		HP:          hp,
		HitDice:     hitDice,
		Speed:       creatureSpeed(ctype),
		STR:         abilities.STR,
		DEX:         abilities.DEX,
		CON:         abilities.CON,
		INT:         abilities.INT,
		WIS:         abilities.WIS,
		CHA:         abilities.CHA,
		AttackBonus: stats.AttackBonus,
		Damage:      damage,
		SaveDC:      stats.SaveDC,
		Traits:      traits,
		Actions:     actions,
		Description: desc,
		Source:      compliance.HomebrewSource,
		License:     compliance.HomebrewLicense,
		CreatedAt:   time.Now().UTC(),
	}
	existing = append(existing, creature)
	if err := s.saveCreatures(campaign, existing); err != nil {
		return nil, err
	}
	return &creature, nil
}

var homebrewWeaponCategories = map[string]bool{"simple": true, "martial": true}
var homebrewWeaponKinds = map[string]bool{"melee": true, "ranged": true}
var homebrewWeaponDamageTypes = map[string]bool{"bludgeoning": true, "piercing": true, "slashing": true}
var homebrewWeaponProperties = map[string]bool{
	"ammunition": true, "finesse": true, "heavy": true, "light": true, "loading": true,
	"range": true, "reach": true, "thrown": true, "two-handed": true, "versatile": true,
}
var homebrewWeaponMasteries = map[string]bool{
	"cleave": true, "graze": true, "nick": true, "push": true,
	"sap": true, "slow": true, "topple": true, "vex": true,
}

var homebrewWeaponDiceByType = map[string][]string{
	"simple melee":   {"1d4", "1d6"},
	"simple ranged":  {"1d4", "1d6"},
	"martial melee":  {"1d8", "1d10", "1d12", "2d6"},
	"martial ranged": {"1d8", "1d10"},
}

var homebrewWeaponDefaultDice = map[string]string{
	"simple melee":   "1d6",
	"simple ranged":  "1d4",
	"martial melee":  "1d8",
	"martial ranged": "1d8",
}

func weaponDiceCategoryKey(category, kind string) string {
	return category + " " + kind
}

func weaponDiceAllowed(category, kind, dmgDice string) bool {
	allowed, ok := homebrewWeaponDiceByType[weaponDiceCategoryKey(category, kind)]
	if !ok {
		return false
	}
	return stringInSlice(dmgDice, allowed)
}

var weaponNameNouns = map[string][]string{
	"melee":  {"Blade", "Cleaver", "Edge", "Fang", "Glaive", "Maul", "Spike", "Brand"},
	"ranged": {"Bow", "Launcher", "Needler", "Sling", "Thrower", "Arbalest", "Shooter", "Caster"},
}

func defaultWeaponProperties(category, kind, dmgDice string) []string {
	if kind == "ranged" {
		return []string{"ammunition", "two-handed"}
	}
	switch dmgDice {
	case "1d10", "1d12", "2d6":
		return []string{"two-handed"}
	case "1d8":
		return []string{"versatile"}
	default:
		return []string{"light"}
	}
}

func defaultWeaponMastery(props []string, kind, dmgDice string) string {
	has := func(p string) bool { return stringInSlice(p, props) }
	switch {
	case has("light"):
		return "nick"
	case has("finesse"):
		return "vex"
	case has("heavy") || has("two-handed") || dmgDice == "1d12" || dmgDice == "2d6":
		return "cleave"
	case has("reach"):
		return "push"
	case has("thrown"):
		return "topple"
	case has("versatile"):
		return "sap"
	default:
		if kind == "melee" {
			return "sap"
		}
		return "slow"
	}
}

func weaponWeightAndCost(dmgDice string) (string, string) {
	switch dmgDice {
	case "1d4":
		return "1 lb.", "2 gp"
	case "1d6":
		return "2 lb.", "5 gp"
	case "1d8":
		return "3 lb.", "15 gp"
	case "1d10":
		return "4 lb.", "20 gp"
	case "1d12":
		return "6 lb.", "30 gp"
	case "2d6":
		return "6 lb.", "30 gp"
	default:
		return "3 lb.", "15 gp"
	}
}

// GenerateWeapon creates a balance-checked original weapon, persists it for the
// campaign and returns it ready for play.
func (s *HomebrewService) GenerateWeapon(campaign string, opts WeaponGenOptions) (*HomebrewWeapon, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	category := strings.ToLower(strings.TrimSpace(opts.Category))
	if category == "" {
		category = "martial"
	}
	if !homebrewWeaponCategories[category] {
		return nil, fmt.Errorf("weapon category must be simple or martial")
	}
	kind := strings.ToLower(strings.TrimSpace(opts.Kind))
	if kind == "" {
		kind = "melee"
	}
	if !homebrewWeaponKinds[kind] {
		return nil, fmt.Errorf("weapon kind must be melee or ranged")
	}
	dmgDice := strings.ToLower(strings.TrimSpace(opts.DamageDice))
	if dmgDice == "" {
		dmgDice = homebrewWeaponDefaultDice[weaponDiceCategoryKey(category, kind)]
	}
	if !weaponDiceAllowed(category, kind, dmgDice) {
		return nil, fmt.Errorf("damage dice %q is not valid for a %s %s weapon", opts.DamageDice, category, kind)
	}
	damageType := strings.ToLower(strings.TrimSpace(opts.DamageType))
	if damageType == "" {
		if kind == "ranged" {
			damageType = "piercing"
		} else {
			damageType = "slashing"
		}
	}
	if !homebrewWeaponDamageTypes[damageType] {
		return nil, fmt.Errorf("unknown weapon damage type %q", opts.DamageType)
	}
	props := []string{}
	if len(opts.Properties) > 0 {
		seen := map[string]bool{}
		for _, raw := range opts.Properties {
			p := strings.ToLower(strings.TrimSpace(raw))
			if !homebrewWeaponProperties[p] {
				return nil, fmt.Errorf("unknown weapon property %q", raw)
			}
			if !seen[p] {
				seen[p] = true
				props = append(props, p)
			}
		}
	} else {
		props = defaultWeaponProperties(category, kind, dmgDice)
	}
	mastery := strings.ToLower(strings.TrimSpace(opts.Mastery))
	if mastery == "" {
		mastery = defaultWeaponMastery(props, kind, dmgDice)
	}
	if !homebrewWeaponMasteries[mastery] {
		return nil, fmt.Errorf("unknown weapon mastery %q", opts.Mastery)
	}
	existing, err := s.loadWeapons(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, w := range existing {
		taken[strings.ToLower(w.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateWeaponName(kind, opts.Theme, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		if hit, ok := srdWeaponCollision(name); ok {
			return nil, fmt.Errorf("homebrew weapon %q conflicts with SRD item %q", name, hit)
		}
		if taken[strings.ToLower(name)] {
			return nil, fmt.Errorf("homebrew weapon %q already exists", name)
		}
	}
	weight, cost := weaponWeightAndCost(dmgDice)
	themeKey := s.themeKeyFrom(opts.Theme, "")
	themeText := complianceSafeText(opts.Theme, themeKey)
	if strings.TrimSpace(opts.Theme) == "" {
		themeText = "unadorned"
	}
	desc := fmt.Sprintf("An original %s %s weapon shaped by %s themes. It deals %s damage (%s), uses the %s mastery, and has the following properties: %s.",
		category, kind, themeText, damageType, dmgDice, mastery, strings.Join(props, ", "))
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("An original %s %s weapon dealing %s damage (%s).", category, kind, damageType, dmgDice)
	}
	weapon := HomebrewWeapon{
		ID:          "weapon-" + homebrewSlug(name),
		Name:        name,
		Category:    category,
		Kind:        kind,
		DamageDice:  dmgDice,
		DamageType:  damageType,
		Properties:  props,
		Mastery:     mastery,
		Weight:      weight,
		Cost:        cost,
		Description: desc,
		Source:      compliance.HomebrewSource,
		License:     compliance.HomebrewLicense,
		CreatedAt:   time.Now().UTC(),
	}
	existing = append(existing, weapon)
	if err := s.saveWeapons(campaign, existing); err != nil {
		return nil, err
	}
	return &weapon, nil
}

func (s *HomebrewService) generateWeaponName(kind, theme string, taken map[string]bool) string {
	themeKey := s.themeKeyFrom(theme, "")
	prefixes := classThemes[themeKey]
	nouns := weaponNameNouns[kind]
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		n := nouns[(s.rollTotal("1d20", 1)-1)%len(nouns)]
		candidate := p + " " + n
		if taken[strings.ToLower(candidate)] || !homebrewNameCompliant(candidate) {
			continue
		}
		if _, collision := srdWeaponCollision(candidate); collision {
			continue
		}
		return candidate
	}
	return uniqueHomebrewFallback("Original Weapon", taken)
}

var backgroundRoles = []string{
	"Wayfarer", "Chronicler", "Outcast", "Artisan", "Explorer", "Warden",
	"Tinker", "Courier", "Mystic", "Bounty Hunter", "Pilgrim", "Scout",
}

var themeSkillHints = map[string][]string{
	"fire":    {"athletics", "intimidation", "survival", "perception"},
	"frost":   {"survival", "nature", "perception", "athletics"},
	"storm":   {"survival", "perception", "acrobatics", "nature"},
	"shadow":  {"stealth", "deception", "investigation", "sleight_of_hand"},
	"nature":  {"nature", "survival", "animal_handling", "medicine"},
	"divine":  {"religion", "insight", "persuasion", "medicine"},
	"blood":   {"medicine", "intimidation", "insight", "survival"},
	"psionic": {"insight", "arcana", "investigation", "perception"},
	"arcane":  {"arcana", "history", "investigation", "insight"},
}

type backgroundFeatureDef struct {
	Name        string
	Description string
}

var backgroundFeaturePool = []backgroundFeatureDef{
	{"Well-Traveled", "You always know how to find a safe meal, a dry bed, and a useful rumor when you reach a settlement, especially one tied to %s circles."},
	{"Local Contacts", "You can call on an old acquaintance in most towns; they will share what they know about %s matters if you ask politely."},
	{"Shrewd Bargainer", "You have learned to read people shaped by %s dealings and can usually spot a fair price or a hidden catch."},
	{"Quiet Observer", "You notice small details others miss and can pick up on %s rumors or unusual behavior before trouble starts."},
	{"Resourceful Packer", "You can improvise the tools and supplies needed for %s work from ordinary materials."},
}

var backgroundPersonalityPool = []string{
	"I collect small keepsakes from every place I visit.",
	"I ask far too many questions when I meet someone new.",
	"I hum old traveling tunes whenever the road gets quiet.",
	"I like to keep my gear tidy and my plans flexible.",
	"I remember the names of people who share a meal with me.",
}

var backgroundIdealPool = []string{
	"Curiosity. Every sealed door and unanswered question deserves a closer look.",
	"Craft. A thing made with care outlasts the hands that made it.",
	"Loyalty. The people who travel beside you matter more than any prize.",
	"Freedom. No chain, custom, or crown should decide where I go next.",
	"Knowledge. Understanding the world is the surest way to survive it.",
}

var backgroundBondPool = []string{
	"I owe my life to the mentor who first trusted me with responsibility.",
	"A keepsake from my old home reminds me why I keep moving.",
	"I promised to return to my village with news of the wider world.",
	"The companions of my first journey are family I would cross any road for.",
	"I am searching for a missing relative and will follow any clue.",
}

var backgroundFlawPool = []string{
	"I cannot resist a mystery, even when it puts the group in danger.",
	"I trust my own luck far too much when a plan gets complicated.",
	"I speak my mind before I have finished thinking through the consequences.",
	"I hold grudges long after the danger has passed.",
	"I hate being told what to do, even when the order makes sense.",
}

var backgroundEquipmentItems = map[string]string{
	"fire":    "a fireproof leather satchel",
	"frost":   "a fur-lined traveling cloak",
	"storm":   "a line of weatherproof cord",
	"shadow":  "a dark hooded cloak",
	"nature":  "a small pouch of useful seeds",
	"divine":  "a simple wooden prayer token",
	"blood":   "a roll of clean bandages",
	"psionic": "a worn journal of dreams",
	"arcane":  "a battered field notebook",
}

var backgroundToolsByTheme = map[string][]string{
	"fire":    {"Alchemist's supplies", "Smith's tools"},
	"frost":   {"Herbalism kit", "Cartographer's tools"},
	"storm":   {"Navigator's tools", "Woodcarver's tools"},
	"shadow":  {"Thieves' tools", "Disguise kit"},
	"nature":  {"Herbalism kit", "Leatherworker's tools"},
	"divine":  {"Calligrapher's supplies", "Jeweler's tools"},
	"blood":   {"Healer's kit", "Poisoner's kit"},
	"psionic": {"Calligrapher's supplies", "Glassblower's tools"},
	"arcane":  {"Cartographer's tools", "Scribe's tools"},
}

func normalizeBackgroundSkill(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	k = strings.ReplaceAll(k, " ", "_")
	k = strings.ReplaceAll(k, "-", "_")
	return k
}

func (s *HomebrewService) generateBackgroundSkills(themeKey, concept string) []string {
	hints := themeSkillHints[themeKey]
	if len(hints) < 2 {
		hints = make([]string, 0, len(rules5e.Skills))
		for k := range rules5e.Skills {
			hints = append(hints, k)
		}
		sort.Strings(hints)
	}
	h := stableStringHash(strings.ToLower(themeKey + "|" + strings.TrimSpace(concept)))
	i := int(h % uint32(len(hints)))
	step := s.rollTotal("1d6", 1) % len(hints)
	if step == 0 {
		step = 1
	}
	j := (i + step) % len(hints)
	if j == i {
		j = (j + 1) % len(hints)
	}
	return []string{hints[i], hints[j]}
}

func resolveProvidedBackgroundSkills(input []string) ([]string, error) {
	if len(input) != 2 {
		return nil, fmt.Errorf("background requires exactly two skills")
	}
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, raw := range input {
		key := normalizeBackgroundSkill(raw)
		if _, ok := rules5e.Skills[key]; !ok {
			return nil, fmt.Errorf("unknown background skill %q", raw)
		}
		if seen[key] {
			return nil, fmt.Errorf("background skills must be two unique skills")
		}
		seen[key] = true
		out = append(out, key)
	}
	return out, nil
}

func (s *HomebrewService) pickBackgroundLine(pool []string, seed string) string {
	if len(pool) == 0 {
		return ""
	}
	h := stableStringHash(strings.ToLower(seed))
	idx := (int(h) + s.rollTotal("1d20", 1)) % len(pool)
	if idx < 0 {
		idx = -idx
	}
	return pool[idx]
}

func (s *HomebrewService) generateBackgroundName(themeKey, concept string, taken map[string]bool) string {
	prefixes := classThemes[themeKey]
	for i := 0; i < 30; i++ {
		p := prefixes[(s.rollTotal("1d20", 1)-1)%len(prefixes)]
		r := backgroundRoles[(s.rollTotal("1d20", 1)-1)%len(backgroundRoles)]
		candidate := p + " " + r
		lower := strings.ToLower(candidate)
		if taken[lower] || srdBackgroundNames[lower] || !homebrewNameCompliant(candidate) {
			continue
		}
		return candidate
	}
	return uniqueHomebrewFallback("Original Background", taken)
}

// GenerateBackground creates an original background, persists it for the
// campaign and returns it ready for play.
func (s *HomebrewService) GenerateBackground(campaign string, opts BackgroundGenOptions) (*HomebrewBackground, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	themeKey := s.themeKeyFrom(opts.Theme, opts.Concept)
	existing, err := s.loadBackgrounds(campaign)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, bg := range existing {
		taken[strings.ToLower(bg.Name)] = true
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = s.generateBackgroundName(themeKey, opts.Concept, taken)
	} else {
		if err := validateHomebrewName(name); err != nil {
			return nil, err
		}
		lower := strings.ToLower(name)
		if srdBackgroundNames[lower] {
			return nil, fmt.Errorf("homebrew background %q conflicts with an SRD background", name)
		}
		if taken[lower] {
			return nil, fmt.Errorf("homebrew background %q already exists", name)
		}
	}
	var skills []string
	if len(opts.Skills) == 0 {
		skills = s.generateBackgroundSkills(themeKey, opts.Concept)
	} else {
		skills, err = resolveProvidedBackgroundSkills(opts.Skills)
		if err != nil {
			return nil, err
		}
	}
	tool := complianceSafeText(opts.Tool, "")
	if tool == "" {
		tools := []string{"Traveler's tools"}
		if list, ok := backgroundToolsByTheme[themeKey]; ok && len(list) > 0 {
			tools = list
		}
		h := stableStringHash(strings.ToLower(themeKey + "|" + opts.Concept))
		tool = tools[int(h)%len(tools)]
	}
	toolsList := []string{tool}
	languages := []string{"Common", "one language of your choice"}
	equipment := []string{
		"a traveler's pack",
		"a set of common clothes",
		"a belt pouch holding 15 gp",
	}
	if item, ok := backgroundEquipmentItems[themeKey]; ok {
		equipment = append(equipment, item)
	} else {
		equipment = append(equipment, "a small keepsake from home")
	}
	themeText := complianceSafeText(opts.Theme, themeKey)
	if strings.TrimSpace(opts.Theme) == "" {
		themeText = themeKey
	}
	conceptText := complianceSafeText(opts.Concept, "")
	desc := fmt.Sprintf("%s is an original background shaped by %s themes. It reflects a life spent learning practical lessons and building quiet connections.", name, themeText)
	if conceptText != "" {
		desc += " Concept: " + conceptText + "."
	}
	if hasComplianceViolation(desc) || strings.TrimSpace(desc) == "" {
		desc = fmt.Sprintf("%s is an original background rooted in %s themes.", name, themeKey)
	}
	fh := stableStringHash(strings.ToLower("feature|" + themeKey + "|" + opts.Concept))
	featureDef := backgroundFeaturePool[(int(fh)+s.rollTotal("1d20", 1))%len(backgroundFeaturePool)]
	featureDesc := fmt.Sprintf(featureDef.Description, themeText)
	if hasComplianceViolation(featureDesc) || strings.TrimSpace(featureDesc) == "" {
		featureDesc = "You can rely on practical knowledge and old contacts to find shelter, supplies, and useful rumors in most settlements."
	}
	seed := themeKey + "|" + opts.Concept + "|" + name
	bg := HomebrewBackground{
		ID:                 "background-" + homebrewSlug(name),
		Name:               name,
		Description:        desc,
		Skills:             skills,
		Tools:              toolsList,
		Languages:          languages,
		Equipment:          equipment,
		FeatureName:        featureDef.Name,
		FeatureDescription: featureDesc,
		PersonalityTrait:   s.pickBackgroundLine(backgroundPersonalityPool, seed+"|trait"),
		Ideal:              s.pickBackgroundLine(backgroundIdealPool, seed+"|ideal"),
		Bond:               s.pickBackgroundLine(backgroundBondPool, seed+"|bond"),
		Flaw:               s.pickBackgroundLine(backgroundFlawPool, seed+"|flaw"),
		Source:             compliance.HomebrewSource,
		License:            compliance.HomebrewLicense,
		CreatedAt:          time.Now().UTC(),
	}
	existing = append(existing, bg)
	if err := s.saveBackgrounds(campaign, existing); err != nil {
		return nil, err
	}
	return &bg, nil
}

// LoadAll scans the campaigns directory for persisted homebrew classes and
// registers them in rules5e. Errors in one campaign do not stop the rest.
func (s *HomebrewService) LoadAll() {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		classes, err := s.loadClasses(e.Name())
		if err != nil {
			continue
		}
		for i := range classes {
			s.registerClassInfo(&classes[i])
		}
	}
}

func (s *HomebrewService) registerClassInfo(hb *HomebrewClass) *rules5e.ClassInfo {
	if hb == nil || hb.Name == "" {
		return nil
	}
	caster, _ := castingTypeFromString(hb.CastingType)
	_ = caster
	features := map[int][]rules5e.FeatureDef{}
	for _, f := range hb.Features {
		features[f.Level] = append(features[f.Level], rules5e.FeatureDef{Name: f.Name, Description: f.Description, Recharge: f.Recharge, UsesMax: f.UsesMax})
	}
	ci := &rules5e.ClassInfo{}
	// Reuse the same builder-path conversion by constructing directly.
	ct := rules5e.CasterNone
	switch hb.CastingType {
	case string(rules5e.CasterFull):
		ct = rules5e.CasterFull
	case string(rules5e.CasterHalf):
		ct = rules5e.CasterHalf
	case string(rules5e.CasterPact):
		ct = rules5e.CasterPact
	}
	ci = &rules5e.ClassInfo{
		Name:         hb.Name,
		Aliases:      []string{strings.ToLower(hb.EnglishName)},
		HitDie:       hb.HitDie,
		Primary:      hb.Primary,
		Saves:        hb.Saves,
		Caster:       ct,
		SpellAbility: hb.SpellAbility,
		Features:     features,
	}
	if hb.TemplateClass != "" {
		if t := rules5e.Class(hb.TemplateClass); t != nil {
			ci.Cantrips = t.Cantrips
			ci.SpellsKnown = t.SpellsKnown
			if ci.SpellAbility == "" {
				ci.SpellAbility = t.SpellAbility
			}
			ci.Spells = rules5e.SpellList(hb.TemplateClass)
		}
	}
	if err := rules5e.RegisterCustomClass(ci); err != nil {
		return nil
	}
	return ci
}

// ListHomebrew returns persisted spells, classes, creatures, weapons and
// backgrounds for a campaign.
func (s *HomebrewService) ListHomebrew(campaign string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	spells, err := s.loadSpells(campaign)
	if err != nil {
		return nil, err
	}
	classes, err := s.loadClasses(campaign)
	if err != nil {
		return nil, err
	}
	creatures, err := s.loadCreatures(campaign)
	if err != nil {
		return nil, err
	}
	weapons, err := s.loadWeapons(campaign)
	if err != nil {
		return nil, err
	}
	backgrounds, err := s.loadBackgrounds(campaign)
	if err != nil {
		return nil, err
	}
	armor, err := s.loadArmor(campaign)
	if err != nil {
		return nil, err
	}
	items, err := s.loadMagicItems(campaign)
	if err != nil {
		return nil, err
	}
	feats, err := s.loadFeats(campaign)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"campaign": campaign,
		"spells":   spells, "classes": classes,
		"creatures": creatures, "weapons": weapons, "backgrounds": backgrounds,
		"armor": armor, "items": items, "feats": feats,
		"spell_count": len(spells), "class_count": len(classes),
		"creature_count": len(creatures), "weapon_count": len(weapons), "background_count": len(backgrounds),
		"armor_count": len(armor), "item_count": len(items), "feat_count": len(feats),
	}, nil
}

// GetClass returns a persisted homebrew class by name.
func (s *HomebrewService) GetClass(campaign, name string) (*HomebrewClass, error) {
	if campaign == "" || name == "" {
		return nil, fmt.Errorf("campaign and class are required")
	}
	classes, err := s.loadClasses(campaign)
	if err != nil {
		return nil, err
	}
	key := homebrewSlug(name)
	for i := range classes {
		if classes[i].Name == key || strings.EqualFold(classes[i].EnglishName, name) {
			return &classes[i], nil
		}
	}
	return nil, fmt.Errorf("homebrew class %q not found", name)
}

// SearchHomebrewSpells filters persisted spells by query, class and level.
func (s *HomebrewService) SearchHomebrewSpells(campaign, query, class string, level, limit int) ([]HomebrewSpell, error) {
	if campaign == "" {
		return nil, nil
	}
	spells, err := s.loadSpells(campaign)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 10
	}
	query = strings.ToLower(strings.TrimSpace(query))
	cls := ""
	if class != "" {
		cls = rules5e.NormalizeClass(class)
		if cls == "" {
			cls = strings.ToLower(strings.TrimSpace(class))
		}
	}
	out := []HomebrewSpell{}
	for _, sp := range spells {
		if level >= 0 && sp.Level != level {
			continue
		}
		if cls != "" {
			found := false
			for _, c := range sp.Classes {
				if c == cls {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		if query != "" && !strings.Contains(strings.ToLower(sp.Name+" "+sp.Description), query) {
			continue
		}
		out = append(out, sp)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

var diceAvgRe = regexp.MustCompile(`^(\d+)d(\d+)([+-]\d+)?$`)

func diceExpressionAverage(expr string) float64 {
	expr = strings.ReplaceAll(strings.ReplaceAll(expr, " ", ""), "yourspellcastingabilitymodifier", "0")
	// Handle multiple terms like 1d8+1d8 or 1d8+3.
	total := 0.0
	cur := expr
	for len(cur) > 0 {
		// find next '+' or '-' after position 0
		sign := 1.0
		if strings.HasPrefix(cur, "+") {
			cur = cur[1:]
		} else if strings.HasPrefix(cur, "-") {
			sign = -1.0
			cur = cur[1:]
		}
		idx := -1
		for i := 1; i < len(cur); i++ {
			if cur[i] == '+' || cur[i] == '-' {
				idx = i
				break
			}
		}
		piece := cur
		if idx >= 0 {
			piece = cur[:idx]
			cur = cur[idx:]
		} else {
			cur = ""
		}
		if m := diceAvgRe.FindStringSubmatch(piece); m != nil {
			count, _ := strconv.Atoi(m[1])
			sides, _ := strconv.Atoi(m[2])
			mod := 0
			if m[3] != "" {
				mod, _ = strconv.Atoi(m[3])
			}
			total += sign * (float64(count)*(float64(sides)+1)/2 + float64(mod))
		} else if n, err := strconv.Atoi(piece); err == nil {
			total += sign * float64(n)
		}
	}
	return total
}

func appendHomebrewComplianceIssues(kind, name, text string, issues *[]string) {
	for _, v := range compliance.ScanText(text) {
		if v.Severity == "error" {
			*issues = append(*issues, fmt.Sprintf("%s %q failed compliance check: %s", kind, name, v.Message))
		}
	}
}

func appendHomebrewProvenanceIssue(kind, name, source string, issues *[]string) {
	if source != compliance.HomebrewSource {
		*issues = append(*issues, fmt.Sprintf("%s %q has non-original source %q (expected %s)", kind, name, source, compliance.HomebrewSource))
	}
}

// Validate checks persisted homebrew content against optional rules balance, completeness,
// provenance and legal compliance rules.
func (s *HomebrewService) Validate(campaign string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	spells, err := s.loadSpells(campaign)
	if err != nil {
		return nil, err
	}
	classes, err := s.loadClasses(campaign)
	if err != nil {
		return nil, err
	}
	creatures, err := s.loadCreatures(campaign)
	if err != nil {
		return nil, err
	}
	weapons, err := s.loadWeapons(campaign)
	if err != nil {
		return nil, err
	}
	backgrounds, err := s.loadBackgrounds(campaign)
	if err != nil {
		return nil, err
	}
	armorEntries, err := s.loadArmor(campaign)
	if err != nil {
		return nil, err
	}
	itemEntries, err := s.loadMagicItems(campaign)
	if err != nil {
		return nil, err
	}
	featEntries, err := s.loadFeats(campaign)
	if err != nil {
		return nil, err
	}
	issues := []string{}
	for _, sp := range spells {
		if strings.TrimSpace(sp.Name) == "" {
			issues = append(issues, "spell with empty name")
		}
		if sp.Level < 0 || sp.Level > 9 {
			issues = append(issues, fmt.Sprintf("spell %q has invalid level %d", sp.Name, sp.Level))
		}
		if strings.TrimSpace(sp.Description) == "" {
			issues = append(issues, fmt.Sprintf("spell %q has empty description", sp.Name))
		}
		if sp.Level >= 0 && sp.Level <= 9 {
			expected := diceExpressionAverage(spellDamageSingle[sp.Level])
			if m := regexp.MustCompile(`\d+d\d+(?:\+\d+)?`).FindString(sp.Description); m != "" {
				actual := diceExpressionAverage(m)
				if actual > expected*1.75 || actual < expected*0.35 {
					issues = append(issues, fmt.Sprintf("spell %q damage %s (avg %.1f) deviates from design level %d baseline (avg %.1f)", sp.Name, m, actual, sp.Level, expected))
				}
			}
		}
		appendHomebrewComplianceIssues("spell", sp.Name, sp.Name+"\n"+sp.Description, &issues)
		appendHomebrewProvenanceIssue("spell", sp.Name, sp.Source, &issues)
	}
	for _, c := range classes {
		if c.HitDie < 6 || c.HitDie > 12 {
			issues = append(issues, fmt.Sprintf("class %q has invalid hit die %d", c.Name, c.HitDie))
		}
		levels := map[int]bool{}
		for _, f := range c.Features {
			levels[f.Level] = true
		}
		for lvl := 1; lvl <= 20; lvl++ {
			if !levels[lvl] {
				issues = append(issues, fmt.Sprintf("class %q has no feature at level %d", c.Name, lvl))
			}
		}
		if c.Magic != "none" && c.TemplateClass != "" {
			if rules5e.Class(c.TemplateClass) == nil {
				issues = append(issues, fmt.Sprintf("class %q references unknown template class %q", c.Name, c.TemplateClass))
			}
		}
		if strings.TrimSpace(c.SubclassName) == "" {
			issues = append(issues, fmt.Sprintf("class %q has no subclass", c.Name))
		}
		className := c.EnglishName
		if strings.TrimSpace(className) == "" {
			className = c.Name
		}
		appendHomebrewComplianceIssues("class", className, c.Name+"\n"+c.EnglishName+"\n"+c.Description, &issues)
		appendHomebrewProvenanceIssue("class", className, c.Source, &issues)
	}
	for _, cr := range creatures {
		name := cr.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "creature with empty name")
		}
		if strings.TrimSpace(cr.Description) == "" {
			issues = append(issues, fmt.Sprintf("creature %q has empty description", name))
		}
		hasAction := false
		for _, a := range cr.Actions {
			if strings.TrimSpace(a) != "" {
				hasAction = true
				break
			}
		}
		if !hasAction {
			issues = append(issues, fmt.Sprintf("creature %q has no actions", name))
		}
		stats, statsErr := rules.GetStatsForCR(cr.CR)
		if statsErr != nil || !isValidHomebrewCR(cr.CR) {
			issues = append(issues, fmt.Sprintf("creature %q has invalid CR %v", name, cr.CR))
		} else {
			if cr.AC < stats.AC-2 || cr.AC > stats.AC+2 {
				issues = append(issues, fmt.Sprintf("creature %q AC %d deviates from design expected AC %d", name, cr.AC, stats.AC))
			}
			minHP := int(math.Floor(float64(stats.HPMin) * 0.9))
			maxHP := int(math.Ceil(float64(stats.HPMax) * 1.1))
			if cr.HP < minHP || cr.HP > maxHP {
				issues = append(issues, fmt.Sprintf("creature %q HP %d deviates from design HP range %d-%d", name, cr.HP, stats.HPMin, stats.HPMax))
			}
		}
		text := strings.Join([]string{
			cr.Name, cr.Description,
			strings.Join(cr.Traits, "\n"), strings.Join(cr.Actions, "\n"),
		}, "\n")
		appendHomebrewComplianceIssues("creature", name, text, &issues)
		appendHomebrewProvenanceIssue("creature", name, cr.Source, &issues)
	}
	for _, w := range weapons {
		name := w.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "weapon with empty name")
		}
		if strings.TrimSpace(w.Description) == "" {
			issues = append(issues, fmt.Sprintf("weapon %q has empty description", name))
		}
		if !homebrewWeaponCategories[w.Category] {
			issues = append(issues, fmt.Sprintf("weapon %q has invalid category %q", name, w.Category))
		}
		if !homebrewWeaponKinds[w.Kind] {
			issues = append(issues, fmt.Sprintf("weapon %q has invalid kind %q", name, w.Kind))
		}
		if homebrewWeaponCategories[w.Category] && homebrewWeaponKinds[w.Kind] && !weaponDiceAllowed(w.Category, w.Kind, w.DamageDice) {
			issues = append(issues, fmt.Sprintf("weapon %q has invalid damage dice %q for %s %s", name, w.DamageDice, w.Category, w.Kind))
		}
		if !homebrewWeaponDamageTypes[w.DamageType] {
			issues = append(issues, fmt.Sprintf("weapon %q has invalid damage type %q", name, w.DamageType))
		}
		for _, p := range w.Properties {
			if !homebrewWeaponProperties[strings.ToLower(strings.TrimSpace(p))] {
				issues = append(issues, fmt.Sprintf("weapon %q has invalid property %q", name, p))
			}
		}
		if !homebrewWeaponMasteries[w.Mastery] {
			issues = append(issues, fmt.Sprintf("weapon %q has invalid mastery %q", name, w.Mastery))
		}
		appendHomebrewComplianceIssues("weapon", name, name+"\n"+w.Description, &issues)
		appendHomebrewProvenanceIssue("weapon", name, w.Source, &issues)
	}
	for _, bg := range backgrounds {
		name := bg.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "background with empty name")
		}
		if strings.TrimSpace(bg.Description) == "" {
			issues = append(issues, fmt.Sprintf("background %q has empty description", name))
		}
		if strings.TrimSpace(bg.FeatureDescription) == "" {
			issues = append(issues, fmt.Sprintf("background %q has empty feature description", name))
		}
		if len(bg.Skills) != 2 {
			issues = append(issues, fmt.Sprintf("background %q must have exactly 2 skills", name))
		}
		seenSkills := map[string]bool{}
		for _, raw := range bg.Skills {
			key := normalizeBackgroundSkill(raw)
			if _, ok := rules5e.Skills[key]; !ok {
				issues = append(issues, fmt.Sprintf("background %q has invalid skill %q", name, raw))
				continue
			}
			if seenSkills[key] {
				issues = append(issues, fmt.Sprintf("background %q has duplicate skill %q", name, raw))
			}
			seenSkills[key] = true
		}
		text := strings.Join([]string{
			bg.Name, bg.Description, bg.FeatureName, bg.FeatureDescription,
			bg.PersonalityTrait, bg.Ideal, bg.Bond, bg.Flaw,
		}, "\n")
		appendHomebrewComplianceIssues("background", name, text, &issues)
		appendHomebrewProvenanceIssue("background", name, bg.Source, &issues)
	}
	for _, a := range armorEntries {
		name := a.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "armor with empty name")
		}
		if strings.TrimSpace(a.Description) == "" {
			issues = append(issues, fmt.Sprintf("armor %q has empty description", name))
		}
		if !homebrewArmorCategories[a.Category] {
			issues = append(issues, fmt.Sprintf("armor %q has invalid category %q", name, a.Category))
		} else {
			lo, hi := armorBaseACRange(a.Category)
			if a.BaseAC < lo || a.BaseAC > hi {
				issues = append(issues, fmt.Sprintf("armor %q base AC %d is outside %s range %d-%d", name, a.BaseAC, a.Category, lo, hi))
			}
		}
		appendHomebrewComplianceIssues("armor", name, name+"\n"+a.Description, &issues)
		appendHomebrewProvenanceIssue("armor", name, a.Source, &issues)
	}
	for _, it := range itemEntries {
		name := it.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "magic item with empty name")
		}
		if strings.TrimSpace(it.Description) == "" {
			issues = append(issues, fmt.Sprintf("magic item %q has empty description", name))
		}
		if !homebrewMagicItemKinds[it.Kind] {
			issues = append(issues, fmt.Sprintf("magic item %q has invalid kind %q", name, it.Kind))
		}
		if !homebrewRarities[it.Rarity] {
			issues = append(issues, fmt.Sprintf("magic item %q has invalid rarity %q", name, it.Rarity))
		}
		maxBonus := 0
		switch it.Rarity {
		case "uncommon":
			maxBonus = 1
		case "rare":
			maxBonus = 2
		case "very rare", "legendary":
			maxBonus = 3
		}
		if it.Bonus < 0 || it.Bonus > maxBonus {
			issues = append(issues, fmt.Sprintf("magic item %q bonus %d exceeds %s rarity limit %d", name, it.Bonus, it.Rarity, maxBonus))
		}
		if it.Charges < 0 {
			issues = append(issues, fmt.Sprintf("magic item %q has negative charges", name))
		}
		if (it.Kind == "potion" || it.Kind == "scroll") && it.RequiresAttunement {
			issues = append(issues, fmt.Sprintf("magic item %q is consumable and should not require attunement", name))
		}
		appendHomebrewComplianceIssues("magic item", name, name+"\n"+it.Description, &issues)
		appendHomebrewProvenanceIssue("magic item", name, it.Source, &issues)
	}
	for _, f := range featEntries {
		name := f.Name
		if strings.TrimSpace(name) == "" {
			issues = append(issues, "feat with empty name")
		}
		if strings.TrimSpace(f.Description) == "" {
			issues = append(issues, fmt.Sprintf("feat %q has empty description", name))
		}
		if !homebrewFeatCategories[f.Category] {
			issues = append(issues, fmt.Sprintf("feat %q has invalid category %q", name, f.Category))
		}
		if (f.Category == "general" || f.Category == "epic_boon") && strings.TrimSpace(f.AbilityIncrease) == "" {
			issues = append(issues, fmt.Sprintf("feat %q must declare an ability score increase", name))
		}
		appendHomebrewComplianceIssues("feat", name, name+"\n"+f.Description, &issues)
		appendHomebrewProvenanceIssue("feat", name, f.Source, &issues)
	}
	return map[string]any{
		"campaign": campaign, "valid": len(issues) == 0, "issues": issues,
		"spells_checked": len(spells), "classes_checked": len(classes),
		"creatures_checked": len(creatures), "weapons_checked": len(weapons),
		"backgrounds_checked": len(backgrounds), "armor_checked": len(armorEntries),
		"items_checked": len(itemEntries), "feats_checked": len(featEntries),
	}, nil
}
