package domain

import (
	"fmt"
	"strings"
	"time"
)

// CampaignThreadStatus is the lifecycle state of a campaign narrative thread.
type CampaignThreadStatus string

const (
	ThreadStatusOpen      CampaignThreadStatus = "open"
	ThreadStatusTicking   CampaignThreadStatus = "ticking"
	ThreadStatusResolved  CampaignThreadStatus = "resolved"
	ThreadStatusAbandoned CampaignThreadStatus = "abandoned"
)

// CampaignThread is an explicit narrative thread/front (main plot, side thread,
// faction front, mystery) that scenes and sessions anchor to.
type CampaignThread struct {
	ID            string               `json:"id"`
	CampaignID    string               `json:"campaign_id"`
	Title         string               `json:"title"`
	Kind          string               `json:"kind"` // main | side | faction_front | mystery
	Status        CampaignThreadStatus `json:"status"`
	Stakes        string               `json:"stakes,omitempty"`
	NextPressure  string               `json:"next_pressure,omitempty"`
	Topics        []string             `json:"topics,omitempty"`
	RelatedQuests []string             `json:"related_quests,omitempty"`
	RelatedNPCs   []string             `json:"related_npcs,omitempty"`
	Faction       string               `json:"faction,omitempty"`
	Active        bool                 `json:"active"`
	TickCount     int                  `json:"tick_count,omitempty"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

// NormalizeCampaignThread fills defaults and normalizes fields.
func NormalizeCampaignThread(t *CampaignThread) {
	t.Title = strings.TrimSpace(t.Title)
	t.Kind = strings.ToLower(strings.TrimSpace(t.Kind))
	if t.Kind == "" {
		t.Kind = "side"
	}
	switch t.Kind {
	case "main", "side", "faction_front", "mystery":
	default:
		t.Kind = "side"
	}
	t.Status = CampaignThreadStatus(strings.ToLower(strings.TrimSpace(string(t.Status))))
	if t.Status == "" {
		t.Status = ThreadStatusOpen
	}
	if t.Status == ThreadStatusOpen {
		t.Active = true
	}
	if t.Status == ThreadStatusResolved || t.Status == ThreadStatusAbandoned {
		t.Active = false
	}
	if len(t.Topics) > 0 {
		seen := map[string]bool{}
		out := make([]string, 0, len(t.Topics))
		for _, topic := range t.Topics {
			topic = strings.ToLower(strings.TrimSpace(topic))
			if topic == "" || seen[topic] {
				continue
			}
			seen[topic] = true
			out = append(out, topic)
		}
		t.Topics = out
	}
}

// Validate checks required thread fields and enumerated values.
func (t *CampaignThread) Validate() error {
	NormalizeCampaignThread(t)
	if t.CampaignID == "" {
		return NewValidationError("campaign_id", "campaign_id is required")
	}
	if t.ID == "" {
		return NewValidationError("id", "id is required")
	}
	if t.Title == "" {
		return NewValidationError("title", "title is required")
	}
	switch t.Status {
	case ThreadStatusOpen, ThreadStatusTicking, ThreadStatusResolved, ThreadStatusAbandoned:
	default:
		return NewValidationError("status", fmt.Sprintf("invalid thread status %q", t.Status))
	}
	switch t.Kind {
	case "main", "side", "faction_front", "mystery":
	default:
		return NewValidationError("kind", fmt.Sprintf("invalid thread kind %q", t.Kind))
	}
	return nil
}

// CampaignThreadState is the persisted per-campaign thread store.
type CampaignThreadState struct {
	SchemaVersion string           `json:"schema_version"`
	CampaignID    string           `json:"campaign_id"`
	Revision      int64            `json:"revision"`
	Threads       []CampaignThread `json:"threads"`
	UpdatedAt     time.Time        `json:"updated_at"`
}
