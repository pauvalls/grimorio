package validators

import (
	"fmt"
	"regexp"
	"strings"
)

// oneShotClosingHeadingPattern matches a level-2 heading that marks the
// one-shot's closing section (bilingual ES/EN).
var oneShotClosingHeadingPattern = regexp.MustCompile(`(?i)^##\s+.*(cierre|closing|consecuencias|consequences|desenlace|ending|ep[ií]logo|epilogue|resoluci[oó]n|resolution|aftermath|final|qu[eé]\s+pasa\s+despu[eé]s|what'?s\s+next).*$`)

// MinOneShotClosingWords is the minimum word count for the one-shot closing
// section (resolution, consequences, rewards and epilogue).
const MinOneShotClosingWords = 100

// ValidateOneShotClosing requires a dedicated closing section after the last
// area of a one-shot: a level-2 heading (e.g. "## Closing" / "## Cierre" /
// "## Consecuencias y transición") with at least MinOneShotClosingWords words.
// Content sections that follow the last area are not counted as area content.
func ValidateOneShotClosing(md string) ValidationResult {
	result := ValidationResult{Valid: true}
	lines := strings.Split(md, "\n")

	lastAreaIdx := -1
	for i, line := range lines {
		if areaHeadingPattern.MatchString(line) {
			lastAreaIdx = i
		}
	}
	if lastAreaIdx < 0 {
		return result
	}

	closingIdx := -1
	for i := lastAreaIdx + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "###") {
			continue
		}
		if oneShotClosingHeadingPattern.MatchString(trimmed) {
			closingIdx = i
			break
		}
	}
	if closingIdx < 0 {
		result.Valid = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "oneshot_closing_missing",
			Message: "one-shot chapter needs a closing section after the last area (e.g. '## Closing' or '## Cierre') covering resolution, consequences, rewards and epilogue",
		})
		return result
	}

	words := CountWords(strings.Join(lines[closingIdx+1:], "\n"))
	if words < MinOneShotClosingWords {
		result.Valid = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "oneshot_closing_too_short",
			Message: fmt.Sprintf("one-shot closing section has %d words; minimum is %d", words, MinOneShotClosingWords),
		})
	}
	return result
}
