package domain

import (
	"fmt"
	"strings"
)

// Canonical campaign format identifiers.
const (
	FormatOneShot            = "oneshot"
	FormatOneShotContinuable = "oneshot-continuable"
	FormatShort              = "short"
	FormatShortCliffhanger   = "short-cliffhanger"
	FormatLong               = "long"
)

// CampaignFormatSpec describes the deterministic constraints and expectations
// of a campaign format.
type CampaignFormatSpec struct {
	Format              string `json:"format"`
	Mode                string `json:"mode"`
	ChapterCountMin     int    `json:"chapter_count_min"`
	ChapterCountMax     int    `json:"chapter_count_max"`
	RecommendedChapters int    `json:"recommended_chapters"`
	Continuable         bool   `json:"continuable"`
	EndingHook          bool   `json:"ending_hook"`
	Prologue            bool   `json:"prologue"`
}

var campaignFormatSpecs = map[string]CampaignFormatSpec{
	FormatOneShot: {
		Format: FormatOneShot, Mode: ModeOneShot,
		ChapterCountMin: 1, ChapterCountMax: 1, RecommendedChapters: 1,
	},
	FormatOneShotContinuable: {
		Format: FormatOneShotContinuable, Mode: ModeOneShot,
		ChapterCountMin: 1, ChapterCountMax: 1, RecommendedChapters: 1,
		Continuable: true, EndingHook: true,
	},
	FormatShort: {
		Format: FormatShort, Mode: ModeCampaign,
		ChapterCountMin: 2, ChapterCountMax: 5, RecommendedChapters: 3,
		Prologue: true,
	},
	FormatShortCliffhanger: {
		Format: FormatShortCliffhanger, Mode: ModeCampaign,
		ChapterCountMin: 2, ChapterCountMax: 5, RecommendedChapters: 3,
		Continuable: true, EndingHook: true, Prologue: true,
	},
	FormatLong: {
		Format: FormatLong, Mode: ModeCampaign,
		ChapterCountMin: 6, ChapterCountMax: 12, RecommendedChapters: 8,
		Prologue: true,
	},
}

// NormalizeFormat maps accepted format aliases to a canonical format value.
// An empty format returns "", nil. Unknown formats return a validation error
// listing the five supported formats.
func NormalizeFormat(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	normalized = strings.Join(strings.Fields(normalized), "-")
	switch normalized {
	case "":
		return "", nil
	case "oneshot", "one-shot", "one-shot-campaign":
		return FormatOneShot, nil
	case "oneshot-continuable", "oneshot-continuation", "one-shot-continuable",
		"one-shot-continuation", "one-shot-continuable-campaign":
		return FormatOneShotContinuable, nil
	case "short", "short-campaign", "corta", "corta-campana", "campana-corta", "campaña-corta":
		return FormatShort, nil
	case "short-cliffhanger", "short-cliffhanger-campaign", "corta-cliffhanger":
		return FormatShortCliffhanger, nil
	case "long", "long-campaign", "larga", "larga-campana", "campana-larga", "campaña-larga":
		return FormatLong, nil
	default:
		return "", NewValidationError("format", fmt.Sprintf(
			"invalid format %q; must be one of: %s, %s, %s, %s, %s",
			raw, FormatOneShot, FormatOneShotContinuable, FormatShort, FormatShortCliffhanger, FormatLong,
		))
	}
}

// ResolveFormat resolves a generation mode and format into canonical values.
// An explicit format wins, and a non-empty mode must be compatible with it.
// An empty format derives from the mode (oneshot -> oneshot, campaign/empty ->
// short, the default campaign format).
func ResolveFormat(mode, format string) (canonicalFormat, canonicalMode string, err error) {
	explicitFormat, err := NormalizeFormat(format)
	if err != nil {
		return "", "", err
	}

	explicitMode := ""
	if strings.TrimSpace(mode) != "" {
		explicitMode, err = NormalizeMode(mode)
		if err != nil {
			return "", "", err
		}
	}

	if explicitFormat != "" {
		spec := campaignFormatSpecs[explicitFormat]
		if explicitMode != "" && explicitMode != spec.Mode {
			return "", "", NewValidationError("format", fmt.Sprintf(
				"format %q is incompatible with mode %q; %s formats require mode %q",
				explicitFormat, explicitMode, spec.Mode, spec.Mode,
			))
		}
		return explicitFormat, spec.Mode, nil
	}

	if explicitMode == ModeOneShot {
		return FormatOneShot, ModeOneShot, nil
	}
	return FormatShort, ModeCampaign, nil
}

// FormatForMode returns the default format for a generation mode. Invalid
// modes fall back to the default campaign format.
func FormatForMode(mode string) string {
	normalized, err := NormalizeMode(mode)
	if err != nil {
		return FormatShort
	}
	if normalized == ModeOneShot {
		return FormatOneShot
	}
	return FormatShort
}

// ModeForFormat returns the generation mode for a format. Empty or unknown
// formats fall back to campaign mode.
func ModeForFormat(format string) string {
	normalized, err := NormalizeFormat(format)
	if err != nil || normalized == "" {
		return ModeCampaign
	}
	if spec, ok := campaignFormatSpecs[normalized]; ok {
		return spec.Mode
	}
	return ModeCampaign
}

// FormatSpecFor returns the format specification, falling back to the default
// campaign format for empty or unknown values.
func FormatSpecFor(format string) CampaignFormatSpec {
	normalized, err := NormalizeFormat(format)
	if err != nil || normalized == "" {
		return campaignFormatSpecs[FormatShort]
	}
	if spec, ok := campaignFormatSpecs[normalized]; ok {
		return spec
	}
	return campaignFormatSpecs[FormatShort]
}

// ContinuationTargets returns the formats a continuable format may transition
// to. Non-continuable or unknown formats return nil.
func ContinuationTargets(format string) []string {
	normalized, err := NormalizeFormat(format)
	if err != nil {
		return nil
	}
	switch normalized {
	case FormatOneShotContinuable:
		return []string{FormatShort, FormatShortCliffhanger, FormatLong}
	case FormatShortCliffhanger:
		return []string{FormatLong}
	default:
		return nil
	}
}
