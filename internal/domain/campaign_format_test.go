package domain

import (
	"strings"
	"testing"
)

func TestNormalizeFormatAliases(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"oneshot", FormatOneShot},
		{"one-shot", FormatOneShot},
		{"one_shot", FormatOneShot},
		{" ONESHOT ", FormatOneShot},
		{"oneshot-continuable", FormatOneShotContinuable},
		{"oneshot_continuable", FormatOneShotContinuable},
		{"oneshot-continuation", FormatOneShotContinuable},
		{"short", FormatShort},
		{"short-campaign", FormatShort},
		{"short_campaign", FormatShort},
		{"corta", FormatShort},
		{"short-cliffhanger", FormatShortCliffhanger},
		{"short_cliffhanger", FormatShortCliffhanger},
		{"corta-cliffhanger", FormatShortCliffhanger},
		{"long", FormatLong},
		{"long-campaign", FormatLong},
		{"larga", FormatLong},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := NormalizeFormat(tc.in)
			if err != nil {
				t.Fatalf("NormalizeFormat(%q) error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("NormalizeFormat(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	_, err := NormalizeFormat("epic-saga")
	if err == nil {
		t.Fatal("expected error for unknown format")
	}
	for _, name := range []string{FormatOneShot, FormatOneShotContinuable, FormatShort, FormatShortCliffhanger, FormatLong} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("unknown format error %q should list %q", err.Error(), name)
		}
	}
}

func TestResolveFormatDefaultsAndCompatibility(t *testing.T) {
	cases := []struct {
		name       string
		mode       string
		format     string
		wantFormat string
		wantMode   string
		wantErr    bool
	}{
		{name: "empty defaults", wantFormat: FormatShort, wantMode: ModeCampaign},
		{name: "campaign mode default", mode: "campaign", wantFormat: FormatShort, wantMode: ModeCampaign},
		{name: "full alias mode", mode: "full", wantFormat: FormatShort, wantMode: ModeCampaign},
		{name: "oneshot mode", mode: "oneshot", wantFormat: FormatOneShot, wantMode: ModeOneShot},
		{name: "explicit format with empty mode", format: "long", wantFormat: FormatLong, wantMode: ModeCampaign},
		{name: "explicit oneshot format with empty mode", format: "oneshot-continuable", wantFormat: FormatOneShotContinuable, wantMode: ModeOneShot},
		{name: "compatible short cliffhanger", mode: "campaign", format: "short-cliffhanger", wantFormat: FormatShortCliffhanger, wantMode: ModeCampaign},
		{name: "compatible oneshot continuation", mode: "one-shot", format: "oneshot_continuation", wantFormat: FormatOneShotContinuable, wantMode: ModeOneShot},
		{name: "incompatible campaign oneshot format", mode: "campaign", format: "oneshot", wantErr: true},
		{name: "incompatible oneshot campaign format", mode: "oneshot", format: "long", wantErr: true},
		{name: "invalid mode", mode: "sandbox", wantErr: true},
		{name: "invalid format", mode: "campaign", format: "novella", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			format, mode, err := ResolveFormat(tc.mode, tc.format)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ResolveFormat(%q, %q) expected error, got %q/%q", tc.mode, tc.format, format, mode)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveFormat(%q, %q) error: %v", tc.mode, tc.format, err)
			}
			if format != tc.wantFormat || mode != tc.wantMode {
				t.Fatalf("ResolveFormat(%q, %q) = %q/%q, want %q/%q", tc.mode, tc.format, format, mode, tc.wantFormat, tc.wantMode)
			}
		})
	}
}

func TestFormatSpecsAndContinuationTargets(t *testing.T) {
	cases := []struct {
		format      string
		mode        string
		minChapters int
		maxChapters int
		recommended int
		continuable bool
		endingHook  bool
		prologue    bool
	}{
		{FormatOneShot, ModeOneShot, 1, 1, 1, false, false, false},
		{FormatOneShotContinuable, ModeOneShot, 1, 1, 1, true, true, false},
		{FormatShort, ModeCampaign, 2, 5, 3, false, false, true},
		{FormatShortCliffhanger, ModeCampaign, 2, 5, 3, true, true, true},
		{FormatLong, ModeCampaign, 6, 12, 8, false, false, true},
	}
	for _, tc := range cases {
		spec := FormatSpecFor(tc.format)
		if spec.Format != tc.format || spec.Mode != tc.mode {
			t.Fatalf("FormatSpecFor(%q) = %+v", tc.format, spec)
		}
		if spec.ChapterCountMin != tc.minChapters || spec.ChapterCountMax != tc.maxChapters || spec.RecommendedChapters != tc.recommended {
			t.Fatalf("FormatSpecFor(%q) chapters = %+v", tc.format, spec)
		}
		if spec.Continuable != tc.continuable || spec.EndingHook != tc.endingHook || spec.Prologue != tc.prologue {
			t.Fatalf("FormatSpecFor(%q) flags = %+v", tc.format, spec)
		}
		if mode := ModeForFormat(tc.format); mode != tc.mode {
			t.Fatalf("ModeForFormat(%q) = %q, want %q", tc.format, mode, tc.mode)
		}
	}
	if FormatForMode(ModeOneShot) != FormatOneShot {
		t.Fatalf("FormatForMode(oneshot) = %q", FormatForMode(ModeOneShot))
	}
	if FormatForMode(ModeCampaign) != FormatShort {
		t.Fatalf("FormatForMode(campaign) = %q", FormatForMode(ModeCampaign))
	}
	if spec := FormatSpecFor(""); spec.Format != FormatShort {
		t.Fatalf("FormatSpecFor(empty) = %+v, want short fallback", spec)
	}

	wantTargets := map[string][]string{
		FormatOneShotContinuable: {FormatShort, FormatShortCliffhanger, FormatLong},
		FormatShortCliffhanger:   {FormatLong},
		FormatOneShot:            {},
		FormatShort:              {},
		FormatLong:               {},
	}
	for format, want := range wantTargets {
		got := ContinuationTargets(format)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("ContinuationTargets(%q) = %v, want %v", format, got, want)
		}
	}
}

func TestCampaignValidateResolvesFormat(t *testing.T) {
	cases := []struct {
		name       string
		campaign   Campaign
		wantFormat string
		wantMode   string
		wantErr    bool
	}{
		{
			name:       "legacy campaign defaults to short",
			campaign:   Campaign{Name: "legacy-campaign"},
			wantFormat: FormatShort,
			wantMode:   ModeCampaign,
		},
		{
			name:       "format only resolves mode",
			campaign:   Campaign{Name: "format-only", Format: "long-campaign"},
			wantFormat: FormatLong,
			wantMode:   ModeCampaign,
		},
		{
			name:       "oneshot mode resolves format",
			campaign:   Campaign{Name: "oneshot-only", Mode: "one-shot"},
			wantFormat: FormatOneShot,
			wantMode:   ModeOneShot,
		},
		{
			name:       "continuable format resolves oneshot mode",
			campaign:   Campaign{Name: "continuable", Format: "oneshot_continuable"},
			wantFormat: FormatOneShotContinuable,
			wantMode:   ModeOneShot,
		},
		{
			name:     "incompatible mode and format rejected",
			campaign: Campaign{Name: "broken", Mode: "oneshot", Format: "long"},
			wantErr:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			campaign := tc.campaign
			err := campaign.Validate()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected validation error, got %+v", campaign)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error: %v", err)
			}
			if campaign.Format != tc.wantFormat || campaign.Mode != tc.wantMode {
				t.Fatalf("Validate() resolved %q/%q, want %q/%q", campaign.Format, campaign.Mode, tc.wantFormat, tc.wantMode)
			}
			wantOneShot := tc.wantMode == ModeOneShot
			if campaign.IsOneShot() != wantOneShot {
				t.Fatalf("IsOneShot() = %v, want %v", campaign.IsOneShot(), wantOneShot)
			}
		})
	}
}
