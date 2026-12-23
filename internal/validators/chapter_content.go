package validators

import "strings"

// ValidatePartAreas validates the area blocks contained in a single draft
// part without enforcing the whole-chapter minimum/maximum area count.
func ValidatePartAreas(md string) ValidationResult {
	return ValidatePartAreasWithRules(md, DefaultAreaRules())
}

// ValidatePartAreasWithRules validates area blocks using configurable word limits.
func ValidatePartAreasWithRules(md string, rules AreaRules) ValidationResult {
	if rules.MinAreaWords <= 0 {
		rules.MinAreaWords = 150
	}
	if rules.MaxAreaWords <= 0 {
		rules.MaxAreaWords = 600
	}
	result := ValidationResult{Valid: true}
	areas := parseAreas(md)
	for _, area := range areas {
		wordCount := CountWords(area.Content)
		if wordCount < rules.MinAreaWords {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "word_count",
				Message: "Area " + area.AreaID() + " has " + itoa(wordCount) + " words, minimum is " + itoa(rules.MinAreaWords),
			})
		}
		if wordCount > rules.MaxAreaWords {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "word_count",
				Message: "Area " + area.AreaID() + " has " + itoa(wordCount) + " words, maximum is " + itoa(rules.MaxAreaWords),
			})
		}
		if relativeDCPattern.MatchString(area.Content) {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "numeric_dc",
				Message: "Area " + area.AreaID() + " contains non-numeric DC (alto/bajo/high/low)",
			})
		}
		hasCreatures := creaturePattern.MatchString(area.Content)
		hasTreasureXP := treasureXPPattern.MatchString(area.Content)
		if hasCreatures && !hasTreasureXP {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "treasure",
				Message: "Area " + area.AreaID() + " has creatures but no XP treasure",
			})
		}
		if !interactivePattern.MatchString(area.Content) {
			result.Errors = append(result.Errors, ValidationError{
				Field:   "interactive_element",
				Message: "Area " + area.AreaID() + " has no interactive elements (creatures, NPCs, traps, treasure, clues)",
			})
		}
	}
	result.Valid = len(result.Errors) == 0
	return result
}

// CountSubtraits counts ***Sub-trait.*** style markers in chapter prose.
func CountSubtraits(md string) int {
	count := 0
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "***") && strings.HasSuffix(trimmed, "***") && len(trimmed) > 8 {
			count++
		}
	}
	return count
}

// CountAreas returns the number of parsed area headings in markdown.
func CountAreas(md string) int {
	return len(parseAreas(md))
}
