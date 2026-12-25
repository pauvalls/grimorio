package domain

import (
	"fmt"
	"strings"
	"time"
)

// BackgroundsSchemaVersion is the schema version of backgrounds.json.
const BackgroundsSchemaVersion = "grimorio.backgrounds/v1"

// PrologueRunSchemaVersion is the schema version of the playable prologue run.
const PrologueRunSchemaVersion = "grimorio.prologue-run/v1"

// MaxCampaignBackgrounds is the maximum number of campaign backgrounds allowed.
const MaxCampaignBackgrounds = 12

// BackgroundFeature is the small mechanical benefit granted by a background.
type BackgroundFeature struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// BackgroundPrologue is the opening roleplay kit tied to a background. It is a
// light seed for the playable prologue, not a scripted scene.
type BackgroundPrologue struct {
	Title      string `json:"title,omitempty"`
	Scene      string `json:"scene,omitempty"` // read-aloud opener
	Situation  string `json:"situation,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
	Stakes     string `json:"stakes,omitempty"`
	NPC        string `json:"npc,omitempty"`
	Location   string `json:"location,omitempty"`
	CheckSkill string `json:"check_skill,omitempty"`
	CheckDC    int    `json:"check_dc,omitempty"`
}

// CampaignBackground is a light, campaign-specific background ("trasfondo"):
// a one-line pitch for the pick list plus minimal mechanics, lore ties and a
// prologue kit. It is intentionally small so a player can choose in seconds.
type CampaignBackground struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Pitch       string             `json:"pitch"`
	Description string             `json:"description"`
	Skills      []string           `json:"skills,omitempty"`
	Tools       []string           `json:"tools,omitempty"`
	Languages   []string           `json:"languages,omitempty"`
	Equipment   []string           `json:"equipment,omitempty"`
	Feature     BackgroundFeature  `json:"feature,omitempty"`
	Trait       string             `json:"trait,omitempty"`
	Ideal       string             `json:"ideal,omitempty"`
	Bond        string             `json:"bond,omitempty"`
	Flaw        string             `json:"flaw,omitempty"`
	Hook        string             `json:"hook,omitempty"`
	Secret      string             `json:"secret,omitempty"`
	NPC         string             `json:"npc,omitempty"`
	Location    string             `json:"location,omitempty"`
	Prologue    BackgroundPrologue `json:"prologue,omitempty"`
}

// Validate checks that the background has the minimal light fields.
func (b *CampaignBackground) Validate() error {
	if b.ID == "" {
		return NewValidationError("id", "background ID is required")
	}
	if !IsValidKebabCase(b.ID) {
		return NewValidationError("id", "background ID must be kebab-case")
	}
	if strings.TrimSpace(b.Name) == "" {
		return NewValidationError("name", "background name is required")
	}
	if strings.TrimSpace(b.Pitch) == "" {
		return NewValidationError("pitch", "background pitch is required")
	}
	if strings.TrimSpace(b.Description) == "" {
		return NewValidationError("description", "background description is required")
	}
	return nil
}

// BackgroundCollection is the per-campaign set of light backgrounds.
type BackgroundCollection struct {
	SchemaVersion string               `json:"schema_version"`
	CampaignID    string               `json:"campaign_id"`
	Source        string               `json:"source,omitempty"` // generated | saved
	Language      string               `json:"language,omitempty"`
	GeneratedAt   time.Time            `json:"generated_at,omitempty"`
	UpdatedAt     time.Time            `json:"updated_at,omitempty"`
	Backgrounds   []CampaignBackground `json:"backgrounds"`
}

// Validate checks the collection schema, campaign ID and background entries.
func (c *BackgroundCollection) Validate() error {
	if c.SchemaVersion != BackgroundsSchemaVersion {
		return NewValidationError("schema_version", fmt.Sprintf("unsupported schema version: %s", c.SchemaVersion))
	}
	if c.CampaignID == "" || !IsValidKebabCase(c.CampaignID) {
		return NewValidationError("campaign_id", "campaign ID must be kebab-case")
	}
	if len(c.Backgrounds) > MaxCampaignBackgrounds {
		return NewValidationError("backgrounds", fmt.Sprintf("at most %d backgrounds are allowed", MaxCampaignBackgrounds))
	}
	seen := map[string]bool{}
	for i := range c.Backgrounds {
		if err := c.Backgrounds[i].Validate(); err != nil {
			return err
		}
		if seen[c.Backgrounds[i].ID] {
			return NewValidationError("backgrounds", "duplicate background ID: "+c.Backgrounds[i].ID)
		}
		seen[c.Backgrounds[i].ID] = true
	}
	return nil
}

// PrologueBeat is one playable beat of the prologue. Beats are prompts, not
// locked menus: the player can attempt anything.
type PrologueBeat struct {
	Order          int    `json:"order"`
	Kind           string `json:"kind"` // opening, roleplay, transition
	Title          string `json:"title"`
	Scene          string `json:"scene"`
	Goal           string `json:"goal,omitempty"`
	Prompt         string `json:"prompt"`
	Location       string `json:"location,omitempty"`
	NPC            string `json:"npc,omitempty"`
	Stakes         string `json:"stakes,omitempty"`
	SuggestedSkill string `json:"suggested_skill,omitempty"`
	SuggestedDC    int    `json:"suggested_dc,omitempty"`
	DMNotes        string `json:"dm_notes,omitempty"`
	Status         string `json:"status"` // pending, active, done
	PlayerText     string `json:"player_text,omitempty"`
	Outcome        string `json:"outcome,omitempty"`
}

// PrologueRun is the persisted state of a playable prologue for one character.
type PrologueRun struct {
	SchemaVersion  string         `json:"schema_version"`
	CampaignID     string         `json:"campaign_id"`
	Character      string         `json:"character"`
	BackgroundID   string         `json:"background_id,omitempty"`
	BackgroundName string         `json:"background_name,omitempty"`
	Status         string         `json:"status"` // active, ready, completed
	CurrentBeat    int            `json:"current_beat"`
	Beats          []PrologueBeat `json:"beats"`
	Summary        string         `json:"summary,omitempty"`
	Decisions      []string       `json:"decisions,omitempty"`
	StartedAt      time.Time      `json:"started_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	CompletedAt    *time.Time     `json:"completed_at,omitempty"`
}

// Current returns the active beat, or nil when all beats are done.
func (r *PrologueRun) Current() *PrologueBeat {
	if r == nil || r.CurrentBeat < 0 || r.CurrentBeat >= len(r.Beats) {
		return nil
	}
	return &r.Beats[r.CurrentBeat]
}

// Validate checks the prologue run invariants.
func (r *PrologueRun) Validate() error {
	if r.SchemaVersion != PrologueRunSchemaVersion {
		return NewValidationError("schema_version", fmt.Sprintf("unsupported schema version: %s", r.SchemaVersion))
	}
	if r.CampaignID == "" {
		return NewValidationError("campaign_id", "campaign ID is required")
	}
	if r.Character == "" {
		return NewValidationError("character", "character is required")
	}
	switch r.Status {
	case "active", "ready", "completed":
	default:
		return NewValidationError("status", "invalid prologue status: "+r.Status)
	}
	if len(r.Beats) == 0 {
		return NewValidationError("beats", "prologue needs at least one beat")
	}
	if r.CurrentBeat < 0 || r.CurrentBeat > len(r.Beats) {
		return NewValidationError("current_beat", "current beat out of range")
	}
	return nil
}
