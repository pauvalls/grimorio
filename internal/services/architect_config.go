package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ArchitectConfig stores per-campaign generation budgets and phase model
// profiles. Zero values are normalized to documented defaults.
type ArchitectConfig struct {
	SessionLanguage string            `json:"session_language,omitempty"`
	ChapterMinAreas int               `json:"chapter_min_areas,omitempty"`
	ChapterMaxAreas int               `json:"chapter_max_areas,omitempty"`
	AreaMinWords    int               `json:"area_min_words,omitempty"`
	AreaMaxWords    int               `json:"area_max_words,omitempty"`
	ChapterMinWords int               `json:"chapter_min_words,omitempty"`
	ChapterMaxWords int               `json:"chapter_max_words,omitempty"`
	MinSubtraits    int               `json:"min_subtraits,omitempty"`
	PhaseModels     map[string]string `json:"phase_models,omitempty"`
	OutlineRequired bool              `json:"outline_required,omitempty"`
}

// DefaultArchitectConfig returns the normative defaults.
func DefaultArchitectConfig() ArchitectConfig {
	return ArchitectConfig{
		ChapterMinAreas: 7,
		ChapterMaxAreas: 15,
		AreaMinWords:    150,
		AreaMaxWords:    600,
		ChapterMinWords: 3000,
		ChapterMaxWords: 16000,
		MinSubtraits:    1,
		OutlineRequired: true,
		PhaseModels:     map[string]string{},
	}
}

// Normalize fills zero/invalid fields with defaults.
func (c ArchitectConfig) Normalize() ArchitectConfig {
	d := DefaultArchitectConfig()
	if c.ChapterMinAreas <= 0 {
		c.ChapterMinAreas = d.ChapterMinAreas
	}
	if c.ChapterMaxAreas <= 0 {
		c.ChapterMaxAreas = d.ChapterMaxAreas
	}
	if c.ChapterMaxAreas < c.ChapterMinAreas {
		c.ChapterMaxAreas = c.ChapterMinAreas
	}
	if c.AreaMinWords <= 0 {
		c.AreaMinWords = d.AreaMinWords
	}
	if c.AreaMaxWords <= 0 {
		c.AreaMaxWords = d.AreaMaxWords
	}
	if c.AreaMaxWords < c.AreaMinWords {
		c.AreaMaxWords = c.AreaMinWords
	}
	if c.ChapterMinWords <= 0 {
		c.ChapterMinWords = d.ChapterMinWords
	}
	if c.ChapterMaxWords <= 0 {
		c.ChapterMaxWords = d.ChapterMaxWords
	}
	if c.ChapterMaxWords < c.ChapterMinWords {
		c.ChapterMaxWords = c.ChapterMinWords
	}
	if c.MinSubtraits <= 0 {
		c.MinSubtraits = d.MinSubtraits
	}
	if c.PhaseModels == nil {
		c.PhaseModels = map[string]string{}
	}
	return c
}

// ModelForPhase returns the configured model for an optional phase profile.
func (c ArchitectConfig) ModelForPhase(phase string) string {
	if c.PhaseModels == nil {
		return ""
	}
	return strings.TrimSpace(c.PhaseModels[strings.ToLower(strings.TrimSpace(phase))])
}

func architectConfigPath(baseDir, campaignID string) string {
	return filepath.Join(baseDir, campaignID, "state", "architect_config.json")
}

// LoadArchitectConfig loads the campaign config or defaults when absent.
func LoadArchitectConfig(baseDir, campaignID string) (ArchitectConfig, error) {
	if strings.TrimSpace(campaignID) == "" {
		return DefaultArchitectConfig(), nil
	}
	data, err := os.ReadFile(architectConfigPath(baseDir, campaignID))
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultArchitectConfig(), nil
		}
		return DefaultArchitectConfig(), err
	}
	cfg := DefaultArchitectConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultArchitectConfig(), fmt.Errorf("invalid architect config: %w", err)
	}
	return cfg.Normalize(), nil
}

// SaveArchitectConfig writes the normalized config atomically.
func SaveArchitectConfig(baseDir, campaignID string, cfg ArchitectConfig) (ArchitectConfig, error) {
	if strings.TrimSpace(campaignID) == "" {
		return cfg, fmt.Errorf("campaign is required")
	}
	cfg = cfg.Normalize()
	path := architectConfigPath(baseDir, campaignID)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return cfg, err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return cfg, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return cfg, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// SetArchitectConfig loads, merges non-zero update fields and saves.
func SetArchitectConfig(baseDir, campaignID string, update ArchitectConfig, replaceModels bool) (ArchitectConfig, error) {
	cfg, err := LoadArchitectConfig(baseDir, campaignID)
	if err != nil {
		return cfg, err
	}
	if update.SessionLanguage != "" {
		cfg.SessionLanguage = update.SessionLanguage
	}
	if update.ChapterMinAreas > 0 {
		cfg.ChapterMinAreas = update.ChapterMinAreas
	}
	if update.ChapterMaxAreas > 0 {
		cfg.ChapterMaxAreas = update.ChapterMaxAreas
	}
	if update.AreaMinWords > 0 {
		cfg.AreaMinWords = update.AreaMinWords
	}
	if update.AreaMaxWords > 0 {
		cfg.AreaMaxWords = update.AreaMaxWords
	}
	if update.ChapterMinWords > 0 {
		cfg.ChapterMinWords = update.ChapterMinWords
	}
	if update.ChapterMaxWords > 0 {
		cfg.ChapterMaxWords = update.ChapterMaxWords
	}
	if update.MinSubtraits > 0 {
		cfg.MinSubtraits = update.MinSubtraits
	}
	if update.PhaseModels != nil {
		if replaceModels {
			cfg.PhaseModels = map[string]string{}
		}
		for k, v := range update.PhaseModels {
			key := strings.ToLower(strings.TrimSpace(k))
			if key == "" {
				continue
			}
			if strings.TrimSpace(v) == "" {
				delete(cfg.PhaseModels, key)
				continue
			}
			cfg.PhaseModels[key] = strings.TrimSpace(v)
		}
	}
	return SaveArchitectConfig(baseDir, campaignID, cfg)
}
