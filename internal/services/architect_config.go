package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
)

// ArchitectConfig stores per-campaign generation budgets and phase model
// profiles. Zero values are normalized to documented defaults.
type ArchitectConfig struct {
	Mode            string            `json:"mode,omitempty"`
	Format          string            `json:"format,omitempty"`
	ChapterCountMin int               `json:"chapter_count_min,omitempty"`
	ChapterCountMax int               `json:"chapter_count_max,omitempty"`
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

// DefaultArchitectConfig returns the normative defaults for the default
// campaign format (short: 2-5 chapters, 7-15 areas, 150-600 words/area,
// 3000-16000 words/chapter).
func DefaultArchitectConfig() ArchitectConfig {
	return ArchitectConfig{
		Mode:            domain.ModeCampaign,
		Format:          domain.FormatShort,
		ChapterCountMin: 2,
		ChapterCountMax: 5,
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

// DefaultOneShotArchitectConfig returns the compact one-shot defaults: a single
// short chapter with 5-8 areas, 100-300 words per area and 1200-3500 words total.
func DefaultOneShotArchitectConfig() ArchitectConfig {
	return ArchitectConfig{
		Mode:            domain.ModeOneShot,
		Format:          domain.FormatOneShot,
		ChapterCountMin: 1,
		ChapterCountMax: 1,
		ChapterMinAreas: 5,
		ChapterMaxAreas: 8,
		AreaMinWords:    100,
		AreaMaxWords:    300,
		ChapterMinWords: 1200,
		ChapterMaxWords: 3500,
		MinSubtraits:    1,
		OutlineRequired: true,
		PhaseModels:     map[string]string{},
	}
}

// DefaultArchitectConfigForFormat returns the normative defaults for a format.
// Empty or invalid formats fall back to the default campaign format (short).
func DefaultArchitectConfigForFormat(format string) ArchitectConfig {
	canonical, err := domain.NormalizeFormat(format)
	if err != nil || canonical == "" {
		canonical = domain.FormatShort
	}
	spec := domain.FormatSpecFor(canonical)
	var cfg ArchitectConfig
	if spec.Mode == domain.ModeOneShot {
		cfg = DefaultOneShotArchitectConfig()
	} else {
		cfg = DefaultArchitectConfig()
	}
	cfg.Format = canonical
	cfg.Mode = spec.Mode
	cfg.ChapterCountMin = spec.ChapterCountMin
	cfg.ChapterCountMax = spec.ChapterCountMax
	return cfg
}

// DefaultArchitectConfigForMode returns the normative defaults for a mode.
func DefaultArchitectConfigForMode(mode string) ArchitectConfig {
	format, _, err := domain.ResolveFormat(mode, "")
	if err != nil {
		return DefaultArchitectConfig()
	}
	return DefaultArchitectConfigForFormat(format)
}

// NormalizeMode returns the canonical mode value. A non-empty valid Format
// takes precedence over Mode; otherwise unknown/empty modes default to
// campaign mode.
func (c ArchitectConfig) NormalizeMode() string {
	if format, err := domain.NormalizeFormat(c.Format); err == nil && format != "" {
		return domain.ModeForFormat(format)
	}
	normalized, err := domain.NormalizeMode(c.Mode)
	if err != nil {
		return domain.ModeCampaign
	}
	return normalized
}

// NormalizeFormat returns the canonical format value. A non-empty valid Format
// wins; otherwise it derives from Mode (campaign/empty -> short, oneshot -> oneshot).
func (c ArchitectConfig) NormalizeFormat() string {
	if format, err := domain.NormalizeFormat(c.Format); err == nil && format != "" {
		return format
	}
	mode, err := domain.NormalizeMode(c.Mode)
	if err != nil {
		return domain.FormatShort
	}
	return domain.FormatForMode(mode)
}

// IsOneShot reports whether the config targets a one-shot profile.
func (c ArchitectConfig) IsOneShot() bool {
	return c.NormalizeMode() == domain.ModeOneShot
}

// Normalize fills zero/invalid fields with defaults for the configured format.
func (c ArchitectConfig) Normalize() ArchitectConfig {
	format := c.NormalizeFormat()
	c.Format = format
	c.Mode = domain.ModeForFormat(format)
	d := DefaultArchitectConfigForFormat(format)
	if c.ChapterCountMin <= 0 {
		c.ChapterCountMin = d.ChapterCountMin
	}
	if c.ChapterCountMax <= 0 {
		c.ChapterCountMax = d.ChapterCountMax
	}
	if c.ChapterCountMax < c.ChapterCountMin {
		c.ChapterCountMax = c.ChapterCountMin
	}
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
	cfg := ArchitectConfig{}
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
// Changing format or mode resets unspecified budgets and chapter counts to the
// target format defaults while preserving session language and phase models,
// then applies explicit overrides from the update.
func SetArchitectConfig(baseDir, campaignID string, update ArchitectConfig, replaceModels bool) (ArchitectConfig, error) {
	cfg, err := LoadArchitectConfig(baseDir, campaignID)
	if err != nil {
		return cfg, err
	}

	currentFormat := cfg.NormalizeFormat()
	currentMode := cfg.NormalizeMode()
	targetFormat := currentFormat
	targetMode := currentMode

	hasFormat := strings.TrimSpace(update.Format) != ""
	hasMode := strings.TrimSpace(update.Mode) != ""

	if hasFormat {
		format, ferr := domain.NormalizeFormat(update.Format)
		if ferr != nil {
			return cfg, ferr
		}
		targetFormat = format
		targetMode = domain.ModeForFormat(format)
	}
	if hasMode {
		mode, merr := domain.NormalizeMode(update.Mode)
		if merr != nil {
			return cfg, merr
		}
		if hasFormat {
			if mode != targetMode {
				return cfg, domain.NewValidationError("format", fmt.Sprintf(
					"mode %q is incompatible with format %q (requires mode %q)",
					mode, targetFormat, targetMode,
				))
			}
		} else if mode != currentMode {
			targetMode = mode
			targetFormat = domain.FormatForMode(mode)
		} else {
			targetMode = mode
		}
	}

	if targetFormat != currentFormat || targetMode != currentMode {
		// Switching format/mode resets unspecified budgets to the target
		// defaults while preserving language and model profiles.
		prevLang := cfg.SessionLanguage
		prevModels := cfg.PhaseModels
		cfg = DefaultArchitectConfigForFormat(targetFormat)
		cfg.SessionLanguage = prevLang
		cfg.PhaseModels = prevModels
	}
	cfg.Format = targetFormat
	cfg.Mode = targetMode

	if update.SessionLanguage != "" {
		cfg.SessionLanguage = update.SessionLanguage
	}
	if update.ChapterCountMin > 0 {
		cfg.ChapterCountMin = update.ChapterCountMin
	}
	if update.ChapterCountMax > 0 {
		cfg.ChapterCountMax = update.ChapterCountMax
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
		if cfg.PhaseModels == nil {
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
