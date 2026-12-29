package validators

import (
	"fmt"
	"regexp"
	"strings"
)

// MinContinuationHookWords is the minimum word count for the continuation hook
// section required by continuable formats.
const MinContinuationHookWords = 50

// continuationHookHeadingPattern matches a level-2 or level-3 heading whose
// text names a continuation hook / cliffhanger (bilingual ES/EN).
var continuationHookHeadingPattern = regexp.MustCompile(`(?i)^#{2,3}\s+.*(` +
	`continuation|continuaci[oó]n|como\s+continuar|c[oó]mo\s+continuar|` +
	`continuar[aá]|how\s+to\s+continue|to\s+be\s+continued|` +
	`next\s+campaign|pr[oó]xima\s+campa[nñ]a|next\s+chapter|pr[oó]ximo\s+cap[ií]tulo|` +
	`cliffhanger|open\s+ending|final\s+abierto` +
	`).*$`)

func markdownHeadingLevel(line string) (int, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "#") {
		return 0, false
	}
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 {
		return 0, false
	}
	if level < len(trimmed) && trimmed[level] != ' ' && trimmed[level] != '\t' {
		return 0, false
	}
	return level, true
}

// ValidateContinuationHook requires a level-2 or level-3 continuation or
// cliffhanger heading with at least MinContinuationHookWords words before the
// next same-or-higher heading.
func ValidateContinuationHook(md string) ValidationResult {
	result := ValidationResult{Valid: true}
	lines := strings.Split(md, "\n")

	hookIdx := -1
	hookLevel := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !continuationHookHeadingPattern.MatchString(trimmed) {
			continue
		}
		level, ok := markdownHeadingLevel(trimmed)
		if !ok || level < 2 || level > 3 {
			continue
		}
		hookIdx = i
		hookLevel = level
		break
	}
	if hookIdx < 0 {
		result.Valid = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "continuation_hook_missing",
			Message: "chapter needs a level-2 or level-3 continuation hook section (e.g. '## Continuation Hook' or '## Gancho de continuación')",
		})
		return result
	}

	endIdx := len(lines)
	for i := hookIdx + 1; i < len(lines); i++ {
		if level, ok := markdownHeadingLevel(lines[i]); ok && level <= hookLevel {
			endIdx = i
			break
		}
	}
	words := CountWords(strings.Join(lines[hookIdx+1:endIdx], "\n"))
	if words < MinContinuationHookWords {
		result.Valid = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "continuation_hook_too_short",
			Message: fmt.Sprintf("continuation hook section has %d words; minimum is %d", words, MinContinuationHookWords),
		})
	}
	return result
}
