package validators

import (
	"strings"
	"testing"
)

func TestParseAreasStopsAtClosingSection(t *testing.T) {
	closing := "## Closing\n\n" + strings.Repeat("resolution consequences rewards epilogue after the final beacon shines. ", 12)
	md := generateValidAct(5, 240) + "\n" + closing + "\n"

	areas := parseAreas(md)
	if len(areas) != 5 {
		t.Fatalf("expected 5 areas, got %d", len(areas))
	}
	last := areas[len(areas)-1]
	if strings.Contains(last.Content, "## Closing") || strings.Contains(last.Content, "epilogue") {
		t.Fatalf("closing section leaked into last area:\n%s", last.Content)
	}
	if words := CountWords(last.Content); words > 300 {
		t.Fatalf("last area word count includes closing (%d words, max 300)", words)
	}

	res := ValidateAreaMarkdownWithRules(md, AreaRules{MinAreas: 5, MaxAreas: 8, MinAreaWords: 100, MaxAreaWords: 300})
	if !res.Valid {
		t.Fatalf("expected valid one-shot areas with closing after areas, got %+v", res.Errors)
	}
	if cres := ValidateOneShotClosing(md); !cres.Valid {
		t.Fatalf("expected valid one-shot closing, got %+v", cres.Errors)
	}
}

func TestValidateOneShotClosingRequiresClosingAfterLastArea(t *testing.T) {
	base := generateValidAct(5, 240)
	closing := "## Cierre\n\n" + strings.Repeat("resolucion consecuencias recompensa epilogo final de la aventura. ", 14)

	// Missing closing.
	if res := ValidateOneShotClosing(base); res.Valid || len(res.Errors) == 0 || res.Errors[0].Field != "oneshot_closing_missing" {
		t.Fatalf("expected oneshot_closing_missing, got %+v", res)
	}

	// Closing before the areas does not count.
	idx := strings.Index(base, "### Area 1")
	before := base[:idx] + closing + "\n\n" + base[idx:]
	if res := ValidateOneShotClosing(before); res.Valid || res.Errors[0].Field != "oneshot_closing_missing" {
		t.Fatalf("closing before areas must not satisfy closure, got %+v", res)
	}

	// Closing too short.
	short := base + "\n## Closing\n\nShort ending.\n"
	if res := ValidateOneShotClosing(short); res.Valid || res.Errors[0].Field != "oneshot_closing_too_short" {
		t.Fatalf("expected oneshot_closing_too_short, got %+v", res)
	}

	// Valid closing accepts English and Spanish headings.
	for _, md := range []string{base + "\n" + closing, base + "\n## Closing\n\n" + strings.Repeat("resolution consequences rewards epilogue. ", 25)} {
		if res := ValidateOneShotClosing(md); !res.Valid {
			t.Fatalf("expected valid closing, got %+v", res.Errors)
		}
	}
}
