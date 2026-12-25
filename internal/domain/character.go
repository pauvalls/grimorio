package domain

import (
	"time"

	"github.com/pauvalls/grimorio/internal/rules5e"
)

// Character represents a player character (PC)
type Character struct {
	SchemaVersion       string               `json:"schema_version,omitempty"`
	ID                  string               `json:"id"`
	CampaignID          string               `json:"campaign_id"`
	Name                string               `json:"name"`
	PlayerName          string               `json:"player_name,omitempty"`
	Race                string               `json:"race"`
	Class               string               `json:"class"`
	Level               int                  `json:"level"`
	Background          string               `json:"background"`
	BackgroundID        string               `json:"background_id,omitempty"`
	Alignment           string               `json:"alignment"`
	Stats               Stats                `json:"stats"`
	HP                  HP                   `json:"hp"`
	AC                  int                  `json:"ac"`
	Proficiency         int                  `json:"proficiency_bonus"`
	Skills              map[string]bool      `json:"skills"`
	Languages           []string             `json:"languages,omitempty"`
	Inventory           []Item               `json:"inventory"`
	Features            []Feature            `json:"features"`
	Spells              []Spell              `json:"spells,omitempty"`
	Personality         Personality          `json:"personality"`
	Relationships       []Relationship       `json:"relationships"`
	BackstoryHooks      []string             `json:"backstory_hooks,omitempty"`
	Secrets             []string             `json:"secrets,omitempty"`
	Goals               []string             `json:"goals,omitempty"`
	Status              string               `json:"status"` // alive, dead, missing, retired
	XP                  int                  `json:"xp,omitempty"`
	Conditions          []CharacterCondition `json:"conditions,omitempty"`
	Exhaustion          int                  `json:"exhaustion,omitempty"`
	HitDice             HitDice              `json:"hit_dice,omitempty"`
	DeathSaves          DeathSaves           `json:"death_saves,omitempty"`
	SpellSlots          map[string]SlotPool  `json:"spell_slots,omitempty"`
	PactMagic           map[string]SlotPool  `json:"pact_magic,omitempty"`
	Currency            Currency             `json:"currency,omitempty"`
	SavingThrows        []string             `json:"saving_throws,omitempty"`
	SpellcastingAbility string               `json:"spellcasting_ability,omitempty"`
	Concentration       string               `json:"concentration,omitempty"`
	ASIPending          bool                 `json:"asi_pending,omitempty"`
	Inspiration         bool                 `json:"inspiration,omitempty"`
	Subclass            string               `json:"subclass,omitempty"`
	Feats               []string             `json:"feats,omitempty"`
	Renown              map[string]int       `json:"renown,omitempty"`
	ClassLevels         map[string]int       `json:"class_levels,omitempty"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}

// CharacterCondition represents an active condition on a character.
type CharacterCondition struct {
	Name              string `json:"name"`
	Source            string `json:"source,omitempty"`
	SessionsRemaining int    `json:"sessions_remaining,omitempty"`
	RoundsRemaining   int    `json:"rounds_remaining,omitempty"`
}

// HitDice tracks remaining and maximum hit dice.
type HitDice struct {
	Current int `json:"current"`
	Maximum int `json:"maximum"`
}

// DeathSaves tracks death saving throw success and failure counts.
type DeathSaves struct {
	Successes int `json:"successes"`
	Failures  int `json:"failures"`
}

// SlotPool tracks used and maximum spell slots for one spell level.
type SlotPool struct {
	Max  int `json:"max"`
	Used int `json:"used,omitempty"`
}

// Currency tracks coin denominations.
type Currency struct {
	CP int `json:"cp,omitempty"`
	SP int `json:"sp,omitempty"`
	EP int `json:"ep,omitempty"`
	GP int `json:"gp,omitempty"`
	PP int `json:"pp,omitempty"`
}

// TotalGP returns the approximate value of the currency in gold pieces.
func (c Currency) TotalGP() float64 {
	return float64(c.CP)/100 + float64(c.SP)/10 + float64(c.EP)/2 + float64(c.GP) + float64(c.PP)*10
}

// Stats represents ability scores
type Stats struct {
	STR int `json:"str"`
	DEX int `json:"dex"`
	CON int `json:"con"`
	INT int `json:"int"`
	WIS int `json:"wis"`
	CHA int `json:"cha"`
}

// HP represents hit points
type HP struct {
	Current   int `json:"current"`
	Maximum   int `json:"maximum"`
	Temporary int `json:"temporary,omitempty"`
}

// Item represents an inventory item
type Item struct {
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Quantity    int     `json:"quantity"`
	Type        string  `json:"type,omitempty"` // weapon, armor, consumable, misc
	Weight      float64 `json:"weight,omitempty"`
	Container   string  `json:"container,omitempty"`
	Equipped    bool    `json:"equipped,omitempty"`
	Attuned     bool    `json:"attuned,omitempty"`
	Magical     bool    `json:"magical,omitempty"`
}

// Feature represents a class/racial/background feature
type Feature struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source,omitempty"` // class, race, background, feat
	Level       int    `json:"level,omitempty"`
	Recharge    string `json:"recharge,omitempty"` // short, long
	UsesMax     int    `json:"uses_max,omitempty"`
	UsesUsed    int    `json:"uses_used,omitempty"`
}

// Spell represents a spell
type Spell struct {
	Name        string `json:"name"`
	Level       int    `json:"level"`
	School      string `json:"school,omitempty"`
	Description string `json:"description,omitempty"`
	Prepared    bool   `json:"prepared,omitempty"`
}

// Personality represents roleplay traits
type Personality struct {
	Traits     []string `json:"traits"`
	Ideals     []string `json:"ideals"`
	Bonds      []string `json:"bonds"`
	Flaws      []string `json:"flaws"`
	Appearance string   `json:"appearance,omitempty"`
	Backstory  string   `json:"backstory,omitempty"`
}

// Relationship represents a relationship with an NPC or PC
type Relationship struct {
	EntityID   string    `json:"entity_id"`   // ID of NPC or PC
	EntityName string    `json:"entity_name"` // Display name
	EntityType string    `json:"entity_type"` // npc, pc
	Type       string    `json:"type"`        // ally, enemy, neutral, complicated, mentor, student, family
	Strength   int       `json:"strength"`    // -10 to +10
	Notes      string    `json:"notes,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Validate checks if the character is valid
func (c *Character) Validate() error {
	if c.CampaignID == "" {
		return NewValidationError("campaign_id", "campaign ID is required")
	}
	if c.Name == "" {
		return NewValidationError("name", "character name is required")
	}
	if c.Race != "" && !Contains(ValidRaces, c.Race) {
		return NewValidationError("race", "invalid race: "+c.Race)
	}
	if c.Class != "" && !Contains(ValidClasses, c.Class) && rules5e.NormalizeClass(c.Class) == "" {
		return NewValidationError("class", "invalid class: "+c.Class)
	}
	if c.Level < 1 || c.Level > 20 {
		return NewValidationError("level", "level must be between 1 and 20")
	}
	// A character built from a campaign background carries a BackgroundID and a
	// display name that is not necessarily in the standard list. Only validate
	// against the standard list when no campaign background is referenced.
	if c.BackgroundID != "" {
		if c.Background == "" {
			return NewValidationError("background", "background display name is required with background_id")
		}
	} else if c.Background != "" && !Contains(ValidBackgrounds, c.Background) {
		return NewValidationError("background", "invalid background: "+c.Background)
	}
	if c.Alignment != "" && !Contains(ValidAlignments, c.Alignment) {
		return NewValidationError("alignment", "invalid alignment: "+c.Alignment)
	}
	return nil
}

// CalculateModifier calculates an ability modifier from a score
func CalculateModifier(score int) int {
	return (score - 10) / 2
}
