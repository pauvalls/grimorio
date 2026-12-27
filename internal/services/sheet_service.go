package services

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// SheetService mutates living character sheets (HP, conditions, inventory,
// currency, XP, spell slots, rests and level-ups) and journals every change.
type SheetService struct {
	chars  repository.CharacterRepository
	store  *play.Store
	roller *dice.Roller
}

// NewSheetService creates a SheetService. store and roller may be nil.
func NewSheetService(chars repository.CharacterRepository, store *play.Store, roller *dice.Roller) *SheetService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &SheetService{chars: chars, store: store, roller: roller}
}

// DamageOptions configures damage application.
type DamageOptions struct {
	DamageType           string
	ResolveConcentration bool
}

// LevelUpOptions configures a level-up.
type LevelUpOptions struct {
	TargetLevel         int
	AbilityImprovements map[string]int
}

// LevelUpResult describes what a level-up granted.
type LevelUpResult struct {
	FromLevel      int                        `json:"from_level"`
	ToLevel        int                        `json:"to_level"`
	HPGained       int                        `json:"hp_gained"`
	FeaturesGained []string                   `json:"features_gained,omitempty"`
	SpellsGained   []string                   `json:"spells_gained,omitempty"`
	CantripsGained []string                   `json:"cantrips_gained,omitempty"`
	Slots          map[string]domain.SlotPool `json:"slots,omitempty"`
	PactMagic      map[string]domain.SlotPool `json:"pact_magic,omitempty"`
	ASIPending     bool                       `json:"asi_pending,omitempty"`
	ASIApplied     map[string]int             `json:"asi_applied,omitempty"`
	Notes          []string                   `json:"notes,omitempty"`
}

// SheetPatch is a partial update of a character sheet.
type SheetPatch struct {
	Name                *string
	PlayerName          *string
	Race                *string
	Class               *string
	Level               *int
	Background          *string
	Alignment           *string
	AC                  *int
	Status              *string
	XP                  *int
	SpellcastingAbility *string
	Stats               *domain.Stats
	HP                  *domain.HP
	Concentration       *string
}

// Get loads a character sheet.
func (s *SheetService) Get(campaign, name string) (*domain.Character, error) {
	if campaign == "" || name == "" {
		return nil, fmt.Errorf("campaign and name are required")
	}
	return s.chars.Read(campaign, name)
}

// List returns all character sheets in a campaign.
func (s *SheetService) List(campaign string) ([]domain.Character, error) {
	return s.chars.List(campaign)
}

func (s *SheetService) journal(ev *play.Event) {
	if s.store == nil {
		return
	}
	_ = s.store.AppendEvent(ev)
}

// Save recomputes derived metadata and persists the character.
func (s *SheetService) Save(c *domain.Character) error {
	if c == nil {
		return fmt.Errorf("character is required")
	}
	if c.SchemaVersion == "" {
		c.SchemaVersion = "3.0"
	}
	if c.Level < 1 {
		c.Level = 1
	}
	c.Proficiency = rules5e.ProficiencyBonus(c.Level)
	cls := rules5e.NormalizeClass(c.Class)
	if cls != "" {
		if len(c.SavingThrows) == 0 {
			c.SavingThrows = rules5e.SavesForClass(cls)
		}
		if c.SpellcastingAbility == "" {
			c.SpellcastingAbility = rules5e.SpellcastingAbility(cls)
		}
	}
	if c.Status == "" {
		c.Status = "alive"
	}
	if c.HP.Current < 0 {
		c.HP.Current = 0
	}
	if c.HP.Maximum > 0 && c.HP.Current > c.HP.Maximum {
		c.HP.Current = c.HP.Maximum
	}
	return s.chars.Save(c)
}

// UpdateSheet applies a partial patch to a character sheet.
func (s *SheetService) UpdateSheet(campaign, name string, patch SheetPatch) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	if patch.Name != nil && *patch.Name != "" {
		c.Name = *patch.Name
	}
	if patch.PlayerName != nil {
		c.PlayerName = *patch.PlayerName
	}
	if patch.Race != nil {
		c.Race = *patch.Race
	}
	if patch.Class != nil {
		c.Class = rules5e.NormalizeClass(*patch.Class)
		if c.Class == "" {
			c.Class = strings.ToLower(*patch.Class)
		}
	}
	if patch.Level != nil {
		if *patch.Level < 1 || *patch.Level > 20 {
			return nil, fmt.Errorf("level must be between 1 and 20")
		}
		c.Level = *patch.Level
	}
	if patch.Background != nil {
		c.Background = *patch.Background
	}
	if patch.Alignment != nil {
		c.Alignment = *patch.Alignment
	}
	if patch.AC != nil {
		c.AC = *patch.AC
	}
	if patch.Status != nil {
		c.Status = *patch.Status
	}
	if patch.XP != nil {
		if *patch.XP < 0 {
			return nil, fmt.Errorf("xp cannot be negative")
		}
		c.XP = *patch.XP
	}
	if patch.SpellcastingAbility != nil {
		c.SpellcastingAbility = *patch.SpellcastingAbility
	}
	if patch.Stats != nil {
		c.Stats = *patch.Stats
	}
	if patch.HP != nil {
		c.HP = *patch.HP
	}
	if patch.Concentration != nil {
		c.Concentration = *patch.Concentration
	}
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "sheet_update", Actor: c.Name, Text: "sheet updated", Refs: []string{c.Name}})
	return c, nil
}

// Validate returns a list of sheet rule issues (empty when clean).
func (s *SheetService) Validate(c *domain.Character) []string {
	issues := []string{}
	if c == nil {
		return []string{"character is nil"}
	}
	if c.Level < 1 || c.Level > 20 {
		issues = append(issues, fmt.Sprintf("level %d out of range 1-20", c.Level))
	}
	if c.HP.Current < 0 {
		issues = append(issues, fmt.Sprintf("hp current %d is negative", c.HP.Current))
	}
	if c.HP.Maximum < 0 {
		issues = append(issues, fmt.Sprintf("hp maximum %d is negative", c.HP.Maximum))
	}
	if c.HP.Maximum == 0 {
		issues = append(issues, "hp maximum is 0 (sheet needs setup)")
	}
	if c.HP.Maximum > 0 && c.HP.Current > c.HP.Maximum {
		issues = append(issues, fmt.Sprintf("hp current %d exceeds maximum %d", c.HP.Current, c.HP.Maximum))
	}
	if c.AC <= 0 {
		issues = append(issues, "ac is not set")
	}
	if c.Class == "" {
		issues = append(issues, "class is empty")
	} else if rules5e.NormalizeClass(c.Class) == "" {
		issues = append(issues, fmt.Sprintf("unknown class %q", c.Class))
	}
	if c.Exhaustion < 0 || c.Exhaustion > 6 {
		issues = append(issues, fmt.Sprintf("exhaustion %d out of range 0-6", c.Exhaustion))
	}
	if c.DeathSaves.Successes < 0 || c.DeathSaves.Successes > 3 || c.DeathSaves.Failures < 0 || c.DeathSaves.Failures > 3 {
		issues = append(issues, "death saves out of range 0-3")
	}
	if c.HitDice.Current > c.HitDice.Maximum && c.HitDice.Maximum > 0 {
		issues = append(issues, "hit dice current exceeds maximum")
	}
	for _, item := range c.Inventory {
		if item.Quantity <= 0 {
			issues = append(issues, fmt.Sprintf("inventory item %q has non-positive quantity", item.Name))
		}
	}
	attuned := 0
	for _, item := range c.Inventory {
		if item.Attuned {
			attuned++
		}
	}
	if attuned > 3 {
		issues = append(issues, fmt.Sprintf("%d attuned items (max 3)", attuned))
	}
	for lvl, pool := range c.SpellSlots {
		if pool.Used > pool.Max {
			issues = append(issues, fmt.Sprintf("spell level %s used (%d) exceeds max (%d)", lvl, pool.Used, pool.Max))
		}
	}
	// Compare max slots with class table (advisory).
	if cls := rules5e.NormalizeClass(c.Class); cls != "" && c.Level >= 1 {
		expected := rules5e.SpellSlots(cls, c.Level)
		for lvl, max := range expected {
			key := strconv.Itoa(lvl)
			if pool, ok := c.SpellSlots[key]; !ok || pool.Max != max {
				issues = append(issues, fmt.Sprintf("spell level %d max mismatch (sheet %d, table %d)", lvl, pool.Max, max))
			}
		}
		if rules5e.CasterType(cls) == rules5e.CasterPact {
			count, slotLvl := rules5e.PactMagic(cls, c.Level)
			key := strconv.Itoa(slotLvl)
			if pool, ok := c.PactMagic[key]; !ok || pool.Max != count {
				issues = append(issues, fmt.Sprintf("pact magic mismatch (sheet %+v, table %d slots of level %d)", c.PactMagic, count, slotLvl))
			}
		}
	}
	return issues
}

// Damage applies damage to a character, honoring temporary HP and
// concentration checks.
func (s *SheetService) Damage(campaign, name string, amount int, opts DamageOptions) (*domain.Character, []string, error) {
	if amount < 0 {
		return nil, nil, fmt.Errorf("damage amount cannot be negative")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	remaining := amount
	if c.HP.Temporary > 0 {
		absorbed := min(remaining, c.HP.Temporary)
		c.HP.Temporary -= absorbed
		remaining -= absorbed
		if absorbed > 0 {
			notes = append(notes, fmt.Sprintf("temporary HP absorbed %d", absorbed))
		}
	}
	overkill := 0
	if remaining > 0 {
		if remaining >= c.HP.Current {
			overkill = remaining - c.HP.Current
			c.HP.Current = 0
		} else {
			c.HP.Current -= remaining
		}
	}
	if c.HP.Current == 0 {
		addCondition(c, "unconscious", "0 HP")
		notes = append(notes, "character is unconscious at 0 HP")
		if overkill >= c.HP.Maximum && c.HP.Maximum > 0 {
			c.Status = "dead"
			notes = append(notes, "instant death: overkill damage >= max HP")
		}
	}
	if c.Concentration != "" {
		dc := amount / 2
		if dc < 10 {
			dc = 10
		}
		if opts.ResolveConcentration {
			conMod := rules5e.Modifier(c.Stats.CON)
			res, rerr := s.roller.Roll(fmt.Sprintf("1d20%+d", conMod), dice.Options{})
			if rerr == nil {
				ok := res.Total >= dc
				notes = append(notes, fmt.Sprintf("concentration save DC %d: %d (%s)", dc, res.Total, map[bool]string{true: "kept", false: "broken"}[ok]))
				if !ok {
					notes = append(notes, "concentration on "+c.Concentration+" broken")
					c.Concentration = ""
				}
			}
		} else {
			notes = append(notes, fmt.Sprintf("concentration check required: DC %d", dc))
		}
	}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "damage", Actor: c.Name, Text: fmt.Sprintf("%s took %d damage (%s)", c.Name, amount, opts.DamageType), Data: map[string]any{"amount": amount, "type": opts.DamageType, "hp_current": c.HP.Current, "hp_max": c.HP.Maximum}, Refs: []string{c.Name}})
	return c, notes, nil
}

// Heal restores hit points up to the maximum.
func (s *SheetService) Heal(campaign, name string, amount int) (*domain.Character, []string, error) {
	if amount < 0 {
		return nil, nil, fmt.Errorf("heal amount cannot be negative")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	before := c.HP.Current
	c.HP.Current += amount
	if c.HP.Maximum > 0 && c.HP.Current > c.HP.Maximum {
		c.HP.Current = c.HP.Maximum
	}
	notes = append(notes, fmt.Sprintf("healed %d HP (%d -> %d)", c.HP.Current-before, before, c.HP.Current))
	if c.HP.Current > 0 {
		if removeCondition(c, "unconscious") {
			notes = append(notes, "regained consciousness")
		}
		if c.DeathSaves.Successes > 0 || c.DeathSaves.Failures > 0 {
			c.DeathSaves = domain.DeathSaves{}
			notes = append(notes, "death saves reset")
		}
		if c.Status == "dead" {
			notes = append(notes, "note: character status is dead; use sheet_update to revive if appropriate")
		}
	}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "heal", Actor: c.Name, Text: fmt.Sprintf("%s healed %d HP", c.Name, amount), Data: map[string]any{"amount": amount, "hp_current": c.HP.Current}, Refs: []string{c.Name}})
	return c, notes, nil
}

func addCondition(c *domain.Character, name, source string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	for _, cond := range c.Conditions {
		if strings.EqualFold(cond.Name, name) {
			return false
		}
	}
	c.Conditions = append(c.Conditions, domain.CharacterCondition{Name: name, Source: source})
	return true
}

func removeCondition(c *domain.Character, name string) bool {
	for i, cond := range c.Conditions {
		if strings.EqualFold(cond.Name, name) {
			c.Conditions = append(c.Conditions[:i], c.Conditions[i+1:]...)
			return true
		}
	}
	return false
}

// AddCondition adds a condition to a character.
func (s *SheetService) AddCondition(campaign, name, condition, source string) (*domain.Character, error) {
	return s.AddConditionRounds(campaign, name, condition, source, 0)
}

// AddConditionRounds adds a condition with an optional duration in rounds.
func (s *SheetService) AddConditionRounds(campaign, name, condition, source string, rounds int) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	if condition == "" {
		return nil, fmt.Errorf("condition is required")
	}
	if !addCondition(c, condition, source) {
		if rounds > 0 {
			for i := range c.Conditions {
				if strings.EqualFold(c.Conditions[i].Name, condition) && c.Conditions[i].RoundsRemaining == 0 {
					c.Conditions[i].RoundsRemaining = rounds
					if err := s.Save(c); err != nil {
						return nil, err
					}
				}
			}
		}
		return c, nil
	}
	if rounds > 0 {
		for i := range c.Conditions {
			if strings.EqualFold(c.Conditions[i].Name, condition) {
				c.Conditions[i].RoundsRemaining = rounds
			}
		}
	}
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "condition", Actor: c.Name, Text: fmt.Sprintf("%s gained condition %s", c.Name, condition), Data: map[string]any{"rounds": rounds}, Refs: []string{c.Name, strings.ToLower(condition)}})
	return c, nil
}

// RemoveCondition removes a condition from a character.
func (s *SheetService) RemoveCondition(campaign, name, condition string) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	if !removeCondition(c, condition) {
		return c, nil
	}
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "condition_removed", Actor: c.Name, Text: fmt.Sprintf("%s lost condition %s", c.Name, condition), Refs: []string{c.Name}})
	return c, nil
}

// SetExhaustion sets the exhaustion level (0-6).
func (s *SheetService) SetExhaustion(campaign, name string, level int) (*domain.Character, error) {
	if level < 0 || level > 6 {
		return nil, fmt.Errorf("exhaustion must be between 0 and 6")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	c.Exhaustion = level
	if err := s.Save(c); err != nil {
		return nil, err
	}
	return c, nil
}

// AdjustExhaustion applies a delta to exhaustion (clamped 0-6).
func (s *SheetService) AdjustExhaustion(campaign, name string, delta int) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	next := c.Exhaustion + delta
	if next < 0 {
		next = 0
	}
	if next > 6 {
		next = 6
	}
	c.Exhaustion = next
	if err := s.Save(c); err != nil {
		return nil, err
	}
	return c, nil
}

// Rest performs a short or long rest.
func (s *SheetService) Rest(campaign, name, kind string, hitDiceSpent int) (*domain.Character, []string, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	switch strings.ToLower(kind) {
	case "short":
		if hitDiceSpent < 0 {
			return nil, nil, fmt.Errorf("hit_dice_spent cannot be negative")
		}
		if hitDiceSpent > c.HitDice.Current {
			return nil, nil, fmt.Errorf("cannot spend %d hit dice (have %d)", hitDiceSpent, c.HitDice.Current)
		}
		hitDie := rules5e.HitDieForClass(c.Class)
		conMod := rules5e.Modifier(c.Stats.CON)
		if conMod < 0 {
			conMod = 0
		}
		for i := 0; i < hitDiceSpent; i++ {
			die := hitDie
			if die == 0 {
				die = 8
			}
			res, rerr := s.roller.Roll(fmt.Sprintf("1d%d", die), dice.Options{})
			heal := 0
			if rerr == nil {
				heal = res.Total + conMod
			} else {
				heal = die/2 + 1 + conMod
			}
			if heal < 0 {
				heal = 0
			}
			c.HP.Current += heal
			if c.HP.Maximum > 0 && c.HP.Current > c.HP.Maximum {
				c.HP.Current = c.HP.Maximum
			}
			notes = append(notes, fmt.Sprintf("hit die d%d healed %d HP", die, heal))
		}
		c.HitDice.Current -= hitDiceSpent
		resetFeatureUses(c, "short")
		// Warlock pact magic slots return on a short rest.
		for lvl, pool := range c.PactMagic {
			pool.Used = 0
			c.PactMagic[lvl] = pool
		}
		if c.HP.Current > 0 {
			removeCondition(c, "unconscious")
		}
	case "long":
		c.HP.Current = c.HP.Maximum
		c.HP.Temporary = 0
		c.Conditions = nil
		c.Concentration = ""
		if c.Exhaustion > 0 {
			c.Exhaustion--
		}
		c.DeathSaves = domain.DeathSaves{}
		regain := c.HitDice.Maximum / 2
		if regain < 1 && c.HitDice.Maximum > 0 {
			regain = 1
		}
		c.HitDice.Current += regain
		if c.HitDice.Current > c.HitDice.Maximum {
			c.HitDice.Current = c.HitDice.Maximum
		}
		for lvl, pool := range c.SpellSlots {
			pool.Used = 0
			c.SpellSlots[lvl] = pool
		}
		for lvl, pool := range c.PactMagic {
			pool.Used = 0
			c.PactMagic[lvl] = pool
		}
		resetFeatureUses(c, "long")
		notes = append(notes, fmt.Sprintf("long rest: HP restored to %d, %d hit dice regained, all slots recovered", c.HP.Current, regain))
	default:
		return nil, nil, fmt.Errorf("rest kind must be short or long")
	}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "rest", Actor: c.Name, Text: fmt.Sprintf("%s took a %s rest", c.Name, strings.ToLower(kind)), Data: map[string]any{"kind": strings.ToLower(kind), "hit_dice_spent": hitDiceSpent}, Refs: []string{c.Name}})
	return c, notes, nil
}

func resetFeatureUses(c *domain.Character, kind string) {
	for i := range c.Features {
		if c.Features[i].UsesMax <= 0 {
			continue
		}
		if kind == "long" || strings.EqualFold(c.Features[i].Recharge, "short") {
			c.Features[i].UsesUsed = 0
		}
	}
}

// LevelUp advances a character one or more levels, granting HP, features,
// spell slots, cantrips, spells and ASI tracking.
func (s *SheetService) LevelUp(campaign, name string, opts LevelUpOptions) (*domain.Character, *LevelUpResult, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	cls := rules5e.NormalizeClass(c.Class)
	if cls == "" {
		return nil, nil, fmt.Errorf("cannot level up: unknown class %q", c.Class)
	}
	if len(c.ClassLevels) > 1 {
		return nil, nil, fmt.Errorf("character is multiclassed; use multiclass_add to advance a class")
	}
	if c.Level < 1 {
		c.Level = 1
	}
	target := opts.TargetLevel
	if target <= c.Level {
		target = c.Level + 1
	}
	if target > 20 {
		target = 20
	}
	if target == c.Level {
		return nil, nil, fmt.Errorf("character is already level 20")
	}
	if c.HitDice.Maximum == 0 {
		c.HitDice.Maximum = c.Level
		c.HitDice.Current = c.Level
	}
	if c.XP < rules5e.XPForLevel(target) {
		c.XP = rules5e.XPForLevel(target)
	}
	res := &LevelUpResult{FromLevel: c.Level, ToLevel: target}
	hitDie := rules5e.HitDieForClass(cls)
	conMod := rules5e.Modifier(c.Stats.CON)
	if conMod < 0 {
		conMod = 0
	}

	for lvl := c.Level + 1; lvl <= target; lvl++ {
		c.Level = lvl
		c.Proficiency = rules5e.ProficiencyBonus(lvl)
		if c.SchemaVersion == "" {
			c.SchemaVersion = "3.0"
		}
		// HP and hit dice.
		gain := hitDie/2 + 1 + conMod
		if gain < 1 {
			gain = 1
		}
		c.HP.Maximum += gain
		c.HP.Current += gain
		res.HPGained += gain
		c.HitDice.Maximum++
		c.HitDice.Current++
		// Class features.
		for _, f := range rules5e.FeaturesForLevel(cls, lvl) {
			if hasFeature(c, f.Name) {
				continue
			}
			c.Features = append(c.Features, domain.Feature{
				Name: f.Name, Description: f.Description, Source: "class", Level: lvl,
				Recharge: f.Recharge, UsesMax: f.UsesMax,
			})
			res.FeaturesGained = append(res.FeaturesGained, f.Name)
		}
		// Subclass feature at level 3 (if a subclass was selected).
		if lvl == 3 && c.Subclass != "" && !hasFeature(c, c.Subclass) {
			desc := "Subclass feature."
			if details, derr := rules5e.ClassDetails(cls); derr == nil {
				for _, arch := range details.Archetypes {
					if strings.EqualFold(arch.Name, c.Subclass) {
						desc = arch.Description
						break
					}
				}
			}
			c.Features = append(c.Features, domain.Feature{
				Name: c.Subclass, Description: desc, Source: "subclass", Level: 3,
			})
			res.FeaturesGained = append(res.FeaturesGained, c.Subclass)
		}
		// Refresh uses on existing features.
		for i := range c.Features {
			if c.Features[i].Source == "class" {
				scaled := rules5e.RefreshUses(rules5e.FeatureDef{
					Name: c.Features[i].Name, Recharge: c.Features[i].Recharge, UsesMax: c.Features[i].UsesMax,
				}, lvl)
				c.Features[i].UsesMax = scaled.UsesMax
				if c.Features[i].UsesUsed > c.Features[i].UsesMax {
					c.Features[i].UsesUsed = c.Features[i].UsesMax
				}
			}
		}
		// Spell slots and spells.
		applySpellTables(c, cls, lvl)
		cantrips, spells := grantDesiredSpells(c, cls, lvl)
		res.CantripsGained = append(res.CantripsGained, cantrips...)
		res.SpellsGained = append(res.SpellsGained, spells...)
		// ASI: applies immediately when provided, otherwise stays pending on
		// the sheet until a later level-up or sheet_update supplies it.
		if rules5e.IsASILevel(cls, lvl) {
			if len(opts.AbilityImprovements) > 0 {
				applied, err := applyAbilityImprovements(c, opts.AbilityImprovements, 2)
				if err != nil {
					return nil, nil, fmt.Errorf("level %d ASI: %w", lvl, err)
				}
				if res.ASIApplied == nil {
					res.ASIApplied = map[string]int{}
				}
				for k, v := range applied {
					res.ASIApplied[k] += v
				}
				opts.AbilityImprovements = nil
				c.ASIPending = false
			} else {
				c.ASIPending = true
			}
		}
	}
	if c.ASIPending {
		if len(opts.AbilityImprovements) > 0 {
			applied, err := applyAbilityImprovements(c, opts.AbilityImprovements, 2)
			if err != nil {
				return nil, nil, fmt.Errorf("pending ASI: %w", err)
			}
			if res.ASIApplied == nil {
				res.ASIApplied = map[string]int{}
			}
			for k, v := range applied {
				res.ASIApplied[k] += v
			}
			c.ASIPending = false
		} else {
			res.ASIPending = true
			res.Notes = append(res.Notes, "an Ability Score Improvement (ASI) is pending — call sheet_level_up with ability_improvements or sheet_update with the chosen ability scores")
		}
	}
	res.Slots = c.SpellSlots
	res.PactMagic = c.PactMagic
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{
		CampaignID: campaign, Kind: "level_up", Actor: c.Name,
		Text:       fmt.Sprintf("%s leveled up %d -> %d", c.Name, res.FromLevel, res.ToLevel),
		Data:       map[string]any{"from": res.FromLevel, "to": res.ToLevel, "features": res.FeaturesGained, "spells": res.SpellsGained, "hp_gained": res.HPGained},
		Visibility: play.VisibilityPlayer, Refs: []string{c.Name},
	})
	return c, res, nil
}

func hasFeature(c *domain.Character, name string) bool {
	for _, f := range c.Features {
		if strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

func applyAbilityImprovements(c *domain.Character, improvements map[string]int, budget int) (map[string]int, error) {
	applied := map[string]int{}
	total := 0
	for k, v := range improvements {
		if v <= 0 {
			continue
		}
		key := strings.ToLower(k)
		switch key {
		case "str", "dex", "con", "int", "wis", "cha":
		default:
			return nil, fmt.Errorf("unknown ability %q", k)
		}
		if budget > 0 && total+v > budget {
			return nil, fmt.Errorf("ability improvements total %d exceeds budget %d", total+v, budget)
		}
		total += v
		applyAbility(c, key, v)
		applied[key] += v
	}
	if total == 0 {
		return nil, nil
	}
	return applied, nil
}

func applyAbility(c *domain.Character, ability string, delta int) {
	switch ability {
	case "str":
		c.Stats.STR += delta
	case "dex":
		c.Stats.DEX += delta
	case "con":
		c.Stats.CON += delta
	case "int":
		c.Stats.INT += delta
	case "wis":
		c.Stats.WIS += delta
	case "cha":
		c.Stats.CHA += delta
	}
}

func abilityScore(c *domain.Character, ability string) int {
	switch strings.ToLower(ability) {
	case "str":
		return c.Stats.STR
	case "dex":
		return c.Stats.DEX
	case "con":
		return c.Stats.CON
	case "int":
		return c.Stats.INT
	case "wis":
		return c.Stats.WIS
	case "cha":
		return c.Stats.CHA
	}
	return 10
}

func applySpellTables(c *domain.Character, cls string, level int) {
	slots := rules5e.SpellSlots(cls, level)
	if slots != nil {
		if c.SpellSlots == nil {
			c.SpellSlots = map[string]domain.SlotPool{}
		}
		next := map[string]domain.SlotPool{}
		for lvl, max := range slots {
			key := strconv.Itoa(lvl)
			used := 0
			if old, ok := c.SpellSlots[key]; ok {
				used = old.Used
			}
			if used > max {
				used = max
			}
			next[key] = domain.SlotPool{Max: max, Used: used}
		}
		c.SpellSlots = next
	}
	if count, slotLvl := rules5e.PactMagic(cls, level); count > 0 {
		if c.PactMagic == nil {
			c.PactMagic = map[string]domain.SlotPool{}
		}
		key := strconv.Itoa(slotLvl)
		used := 0
		for _, old := range c.PactMagic {
			if old.Used > used {
				used = old.Used
			}
		}
		if used > count {
			used = count
		}
		c.PactMagic = map[string]domain.SlotPool{key: {Max: count, Used: used}}
	}
}

func grantDesiredSpells(c *domain.Character, cls string, level int) (cantrips []string, leveled []string) {
	ability := rules5e.SpellcastingAbility(cls)
	if ability == "" {
		return nil, nil
	}
	mod := rules5e.Modifier(abilityScore(c, ability))
	desiredCantrips, desiredSpells := rules5e.DesiredSpells(cls, level, mod)
	existing := map[string]bool{}
	for _, sp := range c.Spells {
		existing[strings.ToLower(sp.Name)] = true
	}
	for _, sp := range desiredCantrips {
		if existing[strings.ToLower(sp.Name)] {
			continue
		}
		c.Spells = append(c.Spells, domain.Spell{Name: sp.Name, Level: 0, School: sp.School})
		existing[strings.ToLower(sp.Name)] = true
		cantrips = append(cantrips, sp.Name)
	}
	for _, sp := range desiredSpells {
		if existing[strings.ToLower(sp.Name)] {
			continue
		}
		c.Spells = append(c.Spells, domain.Spell{Name: sp.Name, Level: sp.Level, School: sp.School, Prepared: true})
		existing[strings.ToLower(sp.Name)] = true
		leveled = append(leveled, sp.Name)
	}
	return cantrips, leveled
}

// AwardXP adds XP to a character and optionally auto-levels when thresholds are reached.
func (s *SheetService) AwardXP(campaign, name string, amount int, autoLevel bool) (*domain.Character, *LevelUpResult, error) {
	if amount < 0 {
		return nil, nil, fmt.Errorf("xp amount cannot be negative")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	c.XP += amount
	var res *LevelUpResult
	if autoLevel {
		target := rules5e.LevelForXP(c.XP)
		if target > c.Level {
			if err := s.Save(c); err != nil {
				return nil, nil, err
			}
			return s.LevelUp(campaign, name, LevelUpOptions{TargetLevel: target})
		}
	}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "xp_award", Actor: c.Name, Text: fmt.Sprintf("%s gained %d XP (total %d)", c.Name, amount, c.XP), Data: map[string]any{"amount": amount, "total": c.XP}, Refs: []string{c.Name}})
	return c, res, nil
}

// AwardPartyXP awards XP to every character in the campaign (or only to the named ones).
func (s *SheetService) AwardPartyXP(campaign string, names []string, amount int, autoLevel bool) (map[string]map[string]any, error) {
	chars, err := s.chars.List(campaign)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[strings.ToLower(n)] = true
	}
	out := map[string]map[string]any{}
	for _, ch := range chars {
		if len(wanted) > 0 && !wanted[strings.ToLower(ch.Name)] {
			continue
		}
		updated, res, err := s.AwardXP(campaign, ch.Name, amount, autoLevel)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ch.Name, err)
		}
		entry := map[string]any{"xp": updated.XP, "level": updated.Level, "hp_current": updated.HP.Current, "hp_max": updated.HP.Maximum}
		if res != nil {
			entry["level_up"] = res
		}
		out[ch.Name] = entry
	}
	return out, nil
}

// InventoryAdd adds an item (merging by name when already present).
func (s *SheetService) InventoryAdd(campaign, name, itemName string, qty int, itemType, description string, weight float64) (*domain.Character, error) {
	if itemName == "" {
		return nil, fmt.Errorf("item name is required")
	}
	if qty <= 0 {
		qty = 1
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	for i := range c.Inventory {
		if strings.EqualFold(c.Inventory[i].Name, itemName) {
			c.Inventory[i].Quantity += qty
			if description != "" && c.Inventory[i].Description == "" {
				c.Inventory[i].Description = description
			}
			if err := s.Save(c); err != nil {
				return nil, err
			}
			s.journal(&play.Event{CampaignID: campaign, Kind: "inventory_add", Actor: c.Name, Text: fmt.Sprintf("%s gained %d x %s", c.Name, qty, itemName), Data: map[string]any{"item": itemName, "qty": qty}, Refs: []string{c.Name, itemName}})
			return c, nil
		}
	}
	c.Inventory = append(c.Inventory, domain.Item{Name: itemName, Quantity: qty, Type: itemType, Description: description, Weight: weight})
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "inventory_add", Actor: c.Name, Text: fmt.Sprintf("%s gained %d x %s", c.Name, qty, itemName), Data: map[string]any{"item": itemName, "qty": qty}, Refs: []string{c.Name, itemName}})
	return c, nil
}

// InventoryRemove removes a quantity of an item.
func (s *SheetService) InventoryRemove(campaign, name, itemName string, qty int) (*domain.Character, error) {
	if itemName == "" {
		return nil, fmt.Errorf("item name is required")
	}
	if qty <= 0 {
		qty = 1
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	for i := range c.Inventory {
		if strings.EqualFold(c.Inventory[i].Name, itemName) {
			if c.Inventory[i].Quantity < qty {
				return nil, fmt.Errorf("cannot remove %d x %s (have %d)", qty, itemName, c.Inventory[i].Quantity)
			}
			c.Inventory[i].Quantity -= qty
			if c.Inventory[i].Quantity == 0 {
				c.Inventory = append(c.Inventory[:i], c.Inventory[i+1:]...)
			}
			if err := s.Save(c); err != nil {
				return nil, err
			}
			s.journal(&play.Event{CampaignID: campaign, Kind: "inventory_remove", Actor: c.Name, Text: fmt.Sprintf("%s lost %d x %s", c.Name, qty, itemName), Data: map[string]any{"item": itemName, "qty": qty}, Refs: []string{c.Name, itemName}})
			return c, nil
		}
	}
	return nil, fmt.Errorf("item %q not found in %s's inventory", itemName, name)
}

// InventoryTransfer moves items between two characters.
func (s *SheetService) InventoryTransfer(campaign, from, to, itemName string, qty int) (*domain.Character, error) {
	if qty <= 0 {
		qty = 1
	}
	if _, err := s.InventoryRemove(campaign, from, itemName, qty); err != nil {
		return nil, err
	}
	return s.InventoryAdd(campaign, to, itemName, qty, "", "", 0)
}

// InventoryEquip toggles the equipped flag on an item.
func (s *SheetService) InventoryEquip(campaign, name, itemName string, equipped bool) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	for i := range c.Inventory {
		if strings.EqualFold(c.Inventory[i].Name, itemName) {
			c.Inventory[i].Equipped = equipped
			if err := s.Save(c); err != nil {
				return nil, err
			}
			return c, nil
		}
	}
	return nil, fmt.Errorf("item %q not found in %s's inventory", itemName, name)
}

// InventoryAttune marks an item as attuned (max 3 attuned items).
func (s *SheetService) InventoryAttune(campaign, name, itemName string, attuned bool) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	count := 0
	for i := range c.Inventory {
		if c.Inventory[i].Attuned {
			count++
		}
		if strings.EqualFold(c.Inventory[i].Name, itemName) {
			if attuned && !c.Inventory[i].Attuned && count >= 3 {
				return nil, fmt.Errorf("cannot attune more than 3 items")
			}
			c.Inventory[i].Attuned = attuned
			if attuned {
				c.Inventory[i].Magical = true
			}
			if err := s.Save(c); err != nil {
				return nil, err
			}
			return c, nil
		}
	}
	return nil, fmt.Errorf("item %q not found in %s's inventory", itemName, name)
}

// CurrencyApply applies a denomination delta (all resulting values must be >= 0).
func (s *SheetService) CurrencyApply(campaign, name string, delta domain.Currency) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	next := domain.Currency{
		CP: c.Currency.CP + delta.CP,
		SP: c.Currency.SP + delta.SP,
		EP: c.Currency.EP + delta.EP,
		GP: c.Currency.GP + delta.GP,
		PP: c.Currency.PP + delta.PP,
	}
	if next.CP < 0 || next.SP < 0 || next.EP < 0 || next.GP < 0 || next.PP < 0 {
		return nil, fmt.Errorf("currency cannot go negative (current %+v, delta %+v)", c.Currency, delta)
	}
	c.Currency = next
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "currency", Actor: c.Name, Text: fmt.Sprintf("%s currency changed", c.Name), Data: map[string]any{"cp": next.CP, "sp": next.SP, "ep": next.EP, "gp": next.GP, "pp": next.PP}, Refs: []string{c.Name}})
	return c, nil
}

// UseSpellSlot consumes one spell slot at the given spell level.
func (s *SheetService) UseSpellSlot(campaign, name string, spellLevel int, pact bool) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	key := strconv.Itoa(spellLevel)
	table := c.SpellSlots
	if pact {
		table = c.PactMagic
	}
	if table == nil {
		return nil, fmt.Errorf("character has no spell slots at level %d", spellLevel)
	}
	pool, ok := table[key]
	if !ok || pool.Max == 0 {
		return nil, fmt.Errorf("no spell slots at level %d", spellLevel)
	}
	if pool.Used >= pool.Max {
		return nil, fmt.Errorf("no spell slots remaining at level %d", spellLevel)
	}
	pool.Used++
	table[key] = pool
	if err := s.Save(c); err != nil {
		return nil, err
	}
	return c, nil
}

// RestoreSpellSlot restores one used spell slot at the given level.
func (s *SheetService) RestoreSpellSlot(campaign, name string, spellLevel int, pact bool) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	key := strconv.Itoa(spellLevel)
	table := c.SpellSlots
	if pact {
		table = c.PactMagic
	}
	pool, ok := table[key]
	if !ok {
		return nil, fmt.Errorf("no spell slots at level %d", spellLevel)
	}
	if pool.Used > 0 {
		pool.Used--
	}
	table[key] = pool
	if err := s.Save(c); err != nil {
		return nil, err
	}
	return c, nil
}

// UseFeature marks one use of a limited-use feature.
func (s *SheetService) UseFeature(campaign, name, featureName string) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	for i := range c.Features {
		if strings.EqualFold(c.Features[i].Name, featureName) {
			f := &c.Features[i]
			if f.UsesMax <= 0 {
				return c, nil // unlimited/untracked feature
			}
			if f.UsesUsed >= f.UsesMax {
				return nil, fmt.Errorf("feature %q has no uses left (%d/%d); recharge on a %s rest", f.Name, f.UsesUsed, f.UsesMax, f.Recharge)
			}
			f.UsesUsed++
			if err := s.Save(c); err != nil {
				return nil, err
			}
			return c, nil
		}
	}
	return nil, fmt.Errorf("feature %q not found on %s", featureName, name)
}

// PartyStatus returns the current HP summary of all characters.
func (s *SheetService) PartyStatus(campaign string) ([]map[string]any, error) {
	chars, err := s.chars.List(campaign)
	if err != nil {
		return nil, err
	}
	sort.Slice(chars, func(i, j int) bool { return chars[i].Name < chars[j].Name })
	out := make([]map[string]any, 0, len(chars))
	for _, c := range chars {
		conds := make([]string, 0, len(c.Conditions))
		for _, cond := range c.Conditions {
			conds = append(conds, cond.Name)
		}
		out = append(out, map[string]any{
			"name": c.Name, "class": c.Class, "level": c.Level,
			"hp_current": c.HP.Current, "hp_max": c.HP.Maximum, "temp_hp": c.HP.Temporary,
			"ac": c.AC, "conditions": conds, "exhaustion": c.Exhaustion, "xp": c.XP, "status": c.Status,
		})
	}
	return out, nil
}

// DeathSaveOutcome reports the result of one death saving throw.
type DeathSaveOutcome struct {
	Roll       int  `json:"roll"`
	Successes  int  `json:"successes"`
	Failures   int  `json:"failures"`
	Stabilized bool `json:"stabilized"`
	Dead       bool `json:"dead"`
	Regained   bool `json:"regained"`
	Natural20  bool `json:"natural_20,omitempty"`
	Natural1   bool `json:"natural_1,omitempty"`
}

// DeathSave rolls a death saving throw for a character at 0 HP.
func (s *SheetService) DeathSave(campaign, name string) (*domain.Character, *DeathSaveOutcome, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	if strings.EqualFold(c.Status, "dead") {
		return nil, nil, fmt.Errorf("character is already dead")
	}
	if c.HP.Current > 0 {
		return nil, nil, fmt.Errorf("character is not at 0 HP")
	}
	res, err := s.roller.Roll("1d20", dice.Options{})
	if err != nil {
		return nil, nil, err
	}
	out := &DeathSaveOutcome{Roll: res.Total}
	switch res.Total {
	case 20:
		out.Natural20 = true
		out.Regained = true
		c.HP.Current = 1
		removeCondition(c, "unconscious")
		removeCondition(c, "stable")
		c.DeathSaves = domain.DeathSaves{}
	case 1:
		out.Natural1 = true
		c.DeathSaves.Failures += 2
	default:
		if res.Total >= 10 {
			c.DeathSaves.Successes++
		} else {
			c.DeathSaves.Failures++
		}
	}
	if !out.Regained {
		if c.DeathSaves.Failures >= 3 {
			c.Status = "dead"
			addCondition(c, "dead", "death saves")
			removeCondition(c, "stable")
			out.Dead = true
		} else if c.DeathSaves.Successes >= 3 {
			addCondition(c, "stable", "death saves")
			c.DeathSaves = domain.DeathSaves{}
			out.Stabilized = true
		}
	}
	out.Successes = c.DeathSaves.Successes
	out.Failures = c.DeathSaves.Failures
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{
		CampaignID: campaign, Kind: "death_save", Actor: c.Name,
		Text:       fmt.Sprintf("%s death save: %d (successes %d, failures %d)", c.Name, res.Total, out.Successes, out.Failures),
		Data:       map[string]any{"roll": res.Total, "stabilized": out.Stabilized, "dead": out.Dead, "regained": out.Regained},
		Visibility: play.VisibilityPlayer, Refs: []string{c.Name},
	})
	return c, out, nil
}

// Stabilize marks a 0 HP character as stable (no more death saves).
func (s *SheetService) Stabilize(campaign, name string) (*domain.Character, []string, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	if strings.EqualFold(c.Status, "dead") {
		return nil, nil, fmt.Errorf("character is dead and cannot be stabilized")
	}
	if c.HP.Current > 0 {
		notes = append(notes, "character is not at 0 HP; nothing to stabilize")
		return c, notes, nil
	}
	addCondition(c, "stable", "stabilized")
	removeCondition(c, "dying")
	c.DeathSaves = domain.DeathSaves{}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	notes = append(notes, "character is stable (unconscious, no more death saves)")
	s.journal(&play.Event{CampaignID: campaign, Kind: "stabilize", Actor: c.Name, Text: c.Name + " was stabilized", Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, notes, nil
}

// AwardInspiration grants inspiration to a character (optional rules: a character can
// have no more than one inspiration at a time).
func (s *SheetService) AwardInspiration(campaign, name, reason string) (*domain.Character, []string, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	if c.Inspiration {
		notes = append(notes, "character already has inspiration (max 1)")
		return c, notes, nil
	}
	c.Inspiration = true
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	text := c.Name + " gained inspiration"
	if reason != "" {
		text += ": " + reason
	}
	notes = append(notes, text)
	s.journal(&play.Event{CampaignID: campaign, Kind: "inspiration", Actor: c.Name, Text: text, Data: map[string]any{"reason": reason}, Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, notes, nil
}

// ConsumeInspiration spends a character's inspiration (fails when absent).
func (s *SheetService) ConsumeInspiration(campaign, name string) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	if !c.Inspiration {
		return nil, fmt.Errorf("%s has no inspiration to spend", name)
	}
	c.Inspiration = false
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "inspiration_spent", Actor: c.Name, Text: c.Name + " spent inspiration", Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, nil
}

// AddSpell adds a spell (SRD or homebrew) to a character's spell list.
func (s *SheetService) AddSpell(campaign, name, spellName string, level int, school string, prepared bool) (*domain.Character, []string, error) {
	if spellName == "" {
		return nil, nil, fmt.Errorf("spell name is required")
	}
	if level < 0 || level > 9 {
		return nil, nil, fmt.Errorf("spell level must be between 0 and 9")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	notes := []string{}
	for _, sp := range c.Spells {
		if strings.EqualFold(sp.Name, spellName) {
			notes = append(notes, fmt.Sprintf("%s already knows %q", c.Name, spellName))
			return c, notes, nil
		}
	}
	c.Spells = append(c.Spells, domain.Spell{Name: spellName, Level: level, School: school, Prepared: prepared})
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	notes = append(notes, fmt.Sprintf("%s learned %s (level %d)", c.Name, spellName, level))
	s.journal(&play.Event{CampaignID: campaign, Kind: "spell_learned", Actor: c.Name, Text: notes[0], Data: map[string]any{"spell": spellName, "level": level, "school": school}, Visibility: play.VisibilityPlayer, Refs: []string{c.Name, spellName}})
	return c, notes, nil
}

// SubclassSelectResult reports the available or newly selected subclass.
type SubclassSelectResult struct {
	Character  *domain.Character `json:"character"`
	Subclass   string            `json:"subclass,omitempty"`
	Available  []string          `json:"available,omitempty"`
	FeaturesAt int               `json:"features_granted_at_level,omitempty"`
	Notes      []string          `json:"notes,omitempty"`
}

// SelectSubclass selects the character's subclass (SRD archetype or homebrew).
// When subclass is empty it returns the available options for the class.
func (s *SheetService) SelectSubclass(campaign, name, subclass string) (*SubclassSelectResult, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	details, derr := rules5e.ClassDetails(c.Class)
	available := []string{}
	if derr == nil {
		for _, a := range details.Archetypes {
			available = append(available, a.Name)
		}
	}
	if strings.TrimSpace(subclass) == "" {
		return &SubclassSelectResult{Character: c, Subclass: c.Subclass, Available: available, Notes: []string{"pass subclass to select one"}}, nil
	}
	chosen := strings.TrimSpace(subclass)
	desc := ""
	if derr == nil && len(details.Archetypes) > 0 {
		matched := ""
		for _, a := range details.Archetypes {
			if strings.EqualFold(a.Name, chosen) {
				matched = a.Name
				desc = a.Description
				break
			}
		}
		if matched == "" {
			return nil, fmt.Errorf("unknown subclass %q for %s (available: %s)", subclass, c.Class, strings.Join(available, ", "))
		}
		chosen = matched
	}
	c.Subclass = chosen
	notes := []string{}
	featuresAt := 0
	if c.Level >= 3 && !hasFeature(c, chosen) {
		if desc == "" {
			desc = "Subclass feature."
		}
		c.Features = append(c.Features, domain.Feature{Name: chosen, Description: desc, Source: "subclass", Level: 3})
		featuresAt = 3
		notes = append(notes, "subclass feature added at level 3")
	} else if c.Level < 3 {
		notes = append(notes, "subclass recorded; its feature will be granted at level 3")
	}
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "subclass", Actor: c.Name, Text: fmt.Sprintf("%s selected subclass %s", c.Name, chosen), Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return &SubclassSelectResult{Character: c, Subclass: chosen, Available: available, FeaturesAt: featuresAt, Notes: notes}, nil
}

// PrepareSpells sets the prepared spell list for a character, validating
// against the class prepared/known limit and the spells on the sheet.
func (s *SheetService) PrepareSpells(campaign, name string, spells []string) (map[string]any, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	cls := rules5e.NormalizeClass(c.Class)
	if cls == "" {
		return nil, fmt.Errorf("unknown class %q", c.Class)
	}
	ability := c.SpellcastingAbility
	if ability == "" {
		ability = rules5e.SpellcastingAbility(cls)
	}
	limit := 0
	if ability != "" {
		limit = rules5e.SpellsKnownLimit(cls, c.Level, rules5e.Modifier(abilityScore(c, ability)))
	}
	if len(spells) == 0 {
		return nil, fmt.Errorf("spells list is required")
	}
	seen := map[string]bool{}
	wanted := map[string]bool{}
	for _, req := range spells {
		req = strings.TrimSpace(req)
		if req == "" {
			continue
		}
		key := strings.ToLower(req)
		if seen[key] {
			continue
		}
		seen[key] = true
		found := false
		for _, sp := range c.Spells {
			if strings.EqualFold(sp.Name, req) {
				found = true
				wanted[strings.ToLower(sp.Name)] = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("%s does not have spell %q on the sheet (add it with spell_add first)", name, req)
		}
	}
	if limit > 0 && len(wanted) > limit {
		return nil, fmt.Errorf("too many prepared spells: %d (limit %d for level %d)", len(wanted), limit, c.Level)
	}
	for i := range c.Spells {
		c.Spells[i].Prepared = wanted[strings.ToLower(c.Spells[i].Name)]
	}
	if err := s.Save(c); err != nil {
		return nil, err
	}
	prepared := []string{}
	for _, sp := range c.Spells {
		if sp.Prepared {
			prepared = append(prepared, sp.Name)
		}
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "prepare_spells", Actor: c.Name, Text: fmt.Sprintf("%s prepared %d spell(s)", c.Name, len(prepared)), Data: map[string]any{"prepared": prepared, "limit": limit}, Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return map[string]any{"character": c, "prepared": prepared, "prepared_count": len(prepared), "prepared_limit": limit}, nil
}

func currencyToCP(cur domain.Currency) int {
	return cur.CP + cur.SP*10 + cur.EP*50 + cur.GP*100 + cur.PP*1000
}

func currencyFromCP(cp int) domain.Currency {
	if cp < 0 {
		cp = 0
	}
	pp := cp / 1000
	cp %= 1000
	gp := cp / 100
	cp %= 100
	sp := cp / 10
	cp %= 10
	return domain.Currency{PP: pp, GP: gp, SP: sp, CP: cp}
}

// SpendGold deducts an amount in gold pieces, converting coins as needed.
func (s *SheetService) SpendGold(campaign, name string, gp float64) (*domain.Character, error) {
	return s.adjustGold(campaign, name, -gp, "spend")
}

// ReceiveGold adds an amount in gold pieces.
func (s *SheetService) ReceiveGold(campaign, name string, gp float64) (*domain.Character, error) {
	return s.adjustGold(campaign, name, gp, "receive")
}

func (s *SheetService) adjustGold(campaign, name string, deltaGP float64, kind string) (*domain.Character, error) {
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	deltaCP := int(deltaGP*100 + map[bool]float64{true: -0.5, false: 0.5}[deltaGP < 0])
	if deltaCP >= 0 {
		deltaCP = int(deltaGP*100 + 0.5)
	} else {
		deltaCP = int(deltaGP*100 - 0.5)
	}
	total := currencyToCP(c.Currency)
	if total+deltaCP < 0 {
		return nil, fmt.Errorf("insufficient funds: have %.2f gp, need %.2f gp", float64(total)/100, -deltaGP)
	}
	c.Currency = currencyFromCP(total + deltaCP)
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "currency", Actor: c.Name, Text: fmt.Sprintf("%s %s %.2f gp", c.Name, kind, absFloat(deltaGP)), Data: map[string]any{"delta_gp": deltaGP}, Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, nil
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// UpdateRenown adjusts a character's renown with a faction/organization.
func (s *SheetService) UpdateRenown(campaign, name, faction string, delta int) (*domain.Character, error) {
	if strings.TrimSpace(faction) == "" {
		return nil, fmt.Errorf("faction is required")
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, err
	}
	if c.Renown == nil {
		c.Renown = map[string]int{}
	}
	key := strings.TrimSpace(faction)
	next := c.Renown[key] + delta
	if next < 0 {
		next = 0
	}
	c.Renown[key] = next
	if err := s.Save(c); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "renown", Actor: c.Name, Text: fmt.Sprintf("%s renown with %s is now %d", c.Name, key, next), Data: map[string]any{"faction": key, "delta": delta, "renown": next}, Visibility: play.VisibilityPlayer, Refs: []string{c.Name, key}})
	return c, nil
}

// SelectFeat consumes a pending Ability Score Improvement to take a feat.
func (s *SheetService) SelectFeat(campaign, name, featName string) (*domain.Character, map[string]any, error) {
	feat, ok := rules5e.FeatByName(featName)
	if !ok {
		return nil, nil, fmt.Errorf("feat %q not found in the feat catalog", featName)
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	if !c.ASIPending {
		return nil, nil, fmt.Errorf("%s has no Ability Score Improvement pending", name)
	}
	if hasFeature(c, feat.Name) {
		return nil, nil, fmt.Errorf("%s already has feat %q", name, feat.Name)
	}
	c.Feats = append(c.Feats, feat.Name)
	c.Features = append(c.Features, domain.Feature{Name: feat.Name, Description: feat.Description, Source: "feat"})
	c.ASIPending = false
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "feat", Actor: c.Name, Text: fmt.Sprintf("%s took feat %s", c.Name, feat.Name), Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, map[string]any{"feat": feat, "character": c}, nil
}

func applyMulticlassSlots(c *domain.Character) {
	sumCaster := 0
	pactLevels := 0
	pactClass := ""
	for cls, lvl := range c.ClassLevels {
		if rules5e.CasterType(cls) == rules5e.CasterPact {
			pactLevels += lvl
			pactClass = cls
			continue
		}
		sumCaster += rules5e.CasterLevelContribution(cls, lvl)
	}
	if sumCaster > 0 {
		slots := rules5e.MulticlassSpellSlots(sumCaster)
		next := map[string]domain.SlotPool{}
		for lvl, max := range slots {
			key := strconv.Itoa(lvl)
			used := 0
			if old, ok := c.SpellSlots[key]; ok {
				used = old.Used
			}
			if used > max {
				used = max
			}
			next[key] = domain.SlotPool{Max: max, Used: used}
		}
		c.SpellSlots = next
	} else if len(c.ClassLevels) > 0 {
		c.SpellSlots = nil
	}
	if pactLevels > 0 && pactClass != "" {
		count, slotLevel := rules5e.PactMagic(pactClass, pactLevels)
		used := 0
		for _, old := range c.PactMagic {
			if old.Used > used {
				used = old.Used
			}
		}
		if used > count {
			used = count
		}
		c.PactMagic = map[string]domain.SlotPool{strconv.Itoa(slotLevel): {Max: count, Used: used}}
	}
}

// MulticlassAdd adds levels in a second (or primary) class following a
// simplified SRD 5e multiclass model: HP, class features, spells, combined
// spell slots (full/half caster contribution) and pact magic separately.
func (s *SheetService) MulticlassAdd(campaign, name, class string, levels int) (*domain.Character, map[string]any, error) {
	cls := rules5e.NormalizeClass(class)
	if cls == "" {
		return nil, nil, fmt.Errorf("unknown class %q", class)
	}
	if levels <= 0 {
		levels = 1
	}
	c, err := s.Get(campaign, name)
	if err != nil {
		return nil, nil, err
	}
	primary := rules5e.NormalizeClass(c.Class)
	if c.ClassLevels == nil {
		if cls == primary {
			target := c.Level + levels
			if target > 20 {
				target = 20
			}
			ch, res, lerr := s.LevelUp(campaign, name, LevelUpOptions{TargetLevel: target})
			if lerr != nil {
				return nil, nil, lerr
			}
			return ch, map[string]any{"multiclass": false, "level_up": res}, nil
		}
		c.ClassLevels = map[string]int{primary: c.Level}
	}
	if c.Level >= 20 {
		return nil, nil, fmt.Errorf("character is already total level 20")
	}
	if c.Level+levels > 20 {
		levels = 20 - c.Level
	}
	if levels <= 0 {
		return nil, nil, fmt.Errorf("no levels left to add")
	}
	if c.HitDice.Maximum == 0 {
		c.HitDice = domain.HitDice{Current: c.Level, Maximum: c.Level}
	}
	hitDie := rules5e.HitDieForClass(cls)
	conMod := rules5e.Modifier(c.Stats.CON)
	if conMod < 0 {
		conMod = 0
	}
	startTotal := c.Level
	startClass := c.ClassLevels[cls]
	featuresGained := []string{}
	spellsGained := []string{}
	cantripsGained := []string{}
	hpGained := 0
	for lvl := startClass + 1; lvl <= startClass+levels; lvl++ {
		c.ClassLevels[cls] = lvl
		c.Level++
		c.Proficiency = rules5e.ProficiencyBonus(c.Level)
		gain := hitDie/2 + 1 + conMod
		if gain < 1 {
			gain = 1
		}
		c.HP.Maximum += gain
		c.HP.Current += gain
		hpGained += gain
		c.HitDice.Maximum++
		c.HitDice.Current++
		for _, f := range rules5e.FeaturesForLevel(cls, lvl) {
			if hasFeature(c, f.Name) {
				continue
			}
			c.Features = append(c.Features, domain.Feature{Name: f.Name, Description: f.Description, Source: "class:" + cls, Level: lvl, Recharge: f.Recharge, UsesMax: f.UsesMax})
			featuresGained = append(featuresGained, f.Name)
		}
		if ability := rules5e.SpellcastingAbility(cls); ability != "" {
			if c.SpellcastingAbility == "" {
				c.SpellcastingAbility = ability
			}
			mod := rules5e.Modifier(abilityScore(c, ability))
			cantrips, leveled := rules5e.DesiredSpells(cls, lvl, mod)
			existing := map[string]bool{}
			for _, sp := range c.Spells {
				existing[strings.ToLower(sp.Name)] = true
			}
			for _, sp := range cantrips {
				if existing[strings.ToLower(sp.Name)] {
					continue
				}
				c.Spells = append(c.Spells, domain.Spell{Name: sp.Name, Level: 0, School: sp.School})
				existing[strings.ToLower(sp.Name)] = true
				cantripsGained = append(cantripsGained, sp.Name)
			}
			for _, sp := range leveled {
				if existing[strings.ToLower(sp.Name)] {
					continue
				}
				c.Spells = append(c.Spells, domain.Spell{Name: sp.Name, Level: sp.Level, School: sp.School, Prepared: true})
				existing[strings.ToLower(sp.Name)] = true
				spellsGained = append(spellsGained, sp.Name)
			}
		}
		applyMulticlassSlots(c)
	}
	if err := s.Save(c); err != nil {
		return nil, nil, err
	}
	res := map[string]any{
		"multiclass": true, "added_class": cls, "levels_added": levels,
		"from_total_level": startTotal, "to_total_level": c.Level,
		"class_levels": c.ClassLevels, "hp_gained": hpGained,
		"features_gained": featuresGained, "spells_gained": spellsGained,
		"cantrips_gained": cantripsGained, "spell_slots": c.SpellSlots, "pact_magic": c.PactMagic,
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "multiclass", Actor: c.Name, Text: fmt.Sprintf("%s gained %d level(s) in %s (total %d)", c.Name, levels, cls, c.Level), Visibility: play.VisibilityPlayer, Refs: []string{c.Name}})
	return c, res, nil
}

// MilestoneLevelUp advances one character (or the whole party when name is
// empty) by one level, ignoring XP (optional rules milestone advancement).
func (s *SheetService) MilestoneLevelUp(campaign, name, reason string) (map[string]any, error) {
	names := []string{}
	if strings.TrimSpace(name) != "" {
		names = []string{strings.TrimSpace(name)}
	} else {
		chars, err := s.chars.List(campaign)
		if err != nil {
			return nil, err
		}
		for _, c := range chars {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no characters found in campaign")
	}
	results := map[string]any{}
	for _, n := range names {
		c, err := s.Get(campaign, n)
		if err != nil {
			results[n] = map[string]any{"error": err.Error()}
			continue
		}
		if c.Level >= 20 {
			results[n] = map[string]any{"note": "already level 20", "level": c.Level}
			continue
		}
		if len(c.ClassLevels) > 1 {
			ch, res, aerr := s.MulticlassAdd(campaign, n, c.Class, 1)
			if aerr != nil {
				results[n] = map[string]any{"error": aerr.Error()}
				continue
			}
			results[n] = map[string]any{"level": ch.Level, "result": res}
			continue
		}
		ch, res, lerr := s.LevelUp(campaign, n, LevelUpOptions{TargetLevel: c.Level + 1})
		if lerr != nil {
			results[n] = map[string]any{"error": lerr.Error()}
			continue
		}
		results[n] = map[string]any{"level": ch.Level, "result": res}
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "milestone", Text: fmt.Sprintf("Milestone level-up: %s", reason), Data: map[string]any{"reason": reason, "targets": names}, Visibility: play.VisibilityPlayer})
	}
	return map[string]any{"campaign": campaign, "reason": reason, "results": results}, nil
}
