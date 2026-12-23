package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// HomebrewSpell is a generated, DMG-balanced homebrew spell persisted under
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
	CreatedAt           time.Time         `json:"created_at"`
}

// HomebrewService generates and persists balanced homebrew spells and classes.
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

func pickDiceExpr(list []string, level int) string {
	if level < 0 {
		level = 0
	}
	if level >= len(list) {
		level = len(list) - 1
	}
	return list[level]
}

func extraDice(diceExpr string) string {
	// "2d10" -> "1d10" (one extra die of the same size)
	idx := strings.Index(diceExpr, "d")
	if idx < 0 {
		return "1d6"
	}
	return "1" + diceExpr[idx:]
}

var cantripScale = map[string][]string{"5th": {"1d10", "1d6"}, "11th": {"1d10", "1d6"}, "17th": {"1d10", "1d6"}}

// GenerateSpell creates a DMG-balanced homebrew spell, persists it for the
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
			spellClasses = []string{"mago", "druida", "artifice"}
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
		Source:        "homebrew/DMG-balanced",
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
		if !taken[strings.ToLower(candidate)] {
			if _, ok := rules5e.SpellByName(candidate); !ok {
				return candidate
			}
		}
	}
	return fmt.Sprintf("%s %s %d", prefixes[0], spellNameNouns[0], time.Now().UnixNano()%1000)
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
	case "artificer":
		return "artifice", "int"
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
	case "artificer":
		return rules5e.CasterArtificer, "artifice"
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
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		themeWords := classThemes[theme]
		tRoll, _ := s.roller.Roll("1d20", dice.Options{})
		rRoll, _ := s.roller.Roll("1d20", dice.Options{})
		tw := themeWords[(tRoll.Total-1)%len(themeWords)]
		rt := roleTitles[role][(rRoll.Total-1)%len(roleTitles[role])]
		name = tw + " " + rt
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
		tb.WriteString(fmt.Sprintf("| %d | +%d | %s |\n", lvl, rules5e.ProficiencyBonus(lvl), strings.Join(names, ", ")))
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
		Source:              "homebrew/generated",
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
	case string(rules5e.CasterArtificer):
		ct = rules5e.CasterArtificer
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

// ListHomebrew returns persisted spells and classes for a campaign.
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
	return map[string]any{"campaign": campaign, "spells": spells, "classes": classes, "spell_count": len(spells), "class_count": len(classes)}, nil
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

// Validate checks persisted homebrew spells/classes against basic DMG balance
// and completeness rules.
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
					issues = append(issues, fmt.Sprintf("spell %q damage %s (avg %.1f) deviates from DMG level %d baseline (avg %.1f)", sp.Name, m, actual, sp.Level, expected))
				}
			}
		}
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
	}
	return map[string]any{
		"campaign": campaign, "valid": len(issues) == 0, "issues": issues,
		"spells_checked": len(spells), "classes_checked": len(classes),
	}, nil
}
