package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// DMProfile is the persisted narrative expression profile for a campaign.
type DMProfile struct {
	SchemaVersion      string            `json:"schema_version"`
	CampaignID         string            `json:"campaign_id"`
	Language           string            `json:"language,omitempty"`
	Register           string            `json:"register,omitempty"`
	Tone               string            `json:"tone,omitempty"`
	POV                string            `json:"pov,omitempty"`
	HumorLevel         string            `json:"humor_level,omitempty"`
	ViolenceDetail     string            `json:"violence_detail,omitempty"`
	SafetyLines        []string          `json:"safety_lines,omitempty"`
	Veils              []string          `json:"veils,omitempty"`
	BannedPhrases      []string          `json:"banned_phrases,omitempty"`
	NamePronunciations map[string]string `json:"name_pronunciations,omitempty"`
	RecapVoice         string            `json:"recap_voice,omitempty"`
	Paused             bool              `json:"safety_paused,omitempty"`
	PauseReason        string            `json:"pause_reason,omitempty"`
	UpdatedAt          time.Time         `json:"updated_at"`
}

const dmProfileSchema = "grimorio.dm-profile/v1"

// ProfileService stores and loads the per-campaign DM profile.
type ProfileService struct {
	baseDir string
}

// NewProfileService creates a profile service rooted at the campaigns dir.
func NewProfileService(baseDir string) *ProfileService {
	return &ProfileService{baseDir: baseDir}
}

func (s *ProfileService) path(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "dm_profile.json")
}

// DefaultProfile returns the baseline profile for a campaign.
func DefaultProfile(campaign string) *DMProfile {
	return &DMProfile{
		SchemaVersion:  dmProfileSchema,
		CampaignID:     campaign,
		Tone:           "heroic",
		POV:            "second",
		HumorLevel:     "light",
		ViolenceDetail: "moderate",
	}
}

// Get loads the DM profile, returning defaults when missing.
func (s *ProfileService) Get(campaign string) (*DMProfile, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	data, err := os.ReadFile(s.path(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultProfile(campaign), nil
		}
		return nil, fmt.Errorf("read dm profile: %w", err)
	}
	var p DMProfile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("corrupt dm profile: %w", err)
	}
	if p.SchemaVersion == "" {
		p.SchemaVersion = dmProfileSchema
	}
	if p.CampaignID == "" {
		p.CampaignID = campaign
	}
	return &p, nil
}

// Set replaces the DM profile for a campaign.
func (s *ProfileService) Set(campaign string, p *DMProfile) (*DMProfile, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if p == nil {
		return nil, fmt.Errorf("profile is required")
	}
	p.SchemaVersion = dmProfileSchema
	p.CampaignID = campaign
	p.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Dir(s.path(campaign)), 0755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path(campaign)), ".dmprofile-*")
	if err != nil {
		return nil, err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return nil, err
	}
	if err := os.Rename(name, s.path(campaign)); err != nil {
		_ = os.Remove(name)
		return nil, err
	}
	return p, nil
}
