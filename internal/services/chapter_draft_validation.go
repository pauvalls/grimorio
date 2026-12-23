package services

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/validators"
)

var areaIDFromMessageRe = regexp.MustCompile(`Area\s+([A-Za-z0-9]+)`)

// ValidateChapterPartContent runs lightweight deterministic checks on one
// chapter part (used on saveChapterPart to surface issues early without
// blocking partial drafts).
func ValidateChapterPartContent(partName, content string) []domain.CheckResult {
	issues := mechanicalChapterIssues(content, "")
	if partName == "areas-1" || partName == "areas-2" {
		res := validators.ValidatePartAreas(content)
		for _, verr := range res.Errors {
			issues = append(issues, domain.CheckResult{
				Rule: "chapter_area_format", Passed: false, Severity: "error",
				Code: verr.Field, Part: partName, AreaID: extractAreaID(verr.Message),
				Message: verr.Message, SuggestedFix: suggestionForField(verr.Field),
			})
		}
	}
	return issues
}

func extractAreaID(msg string) string {
	if m := areaIDFromMessageRe.FindStringSubmatch(msg); len(m) > 1 {
		return m[1]
	}
	return ""
}

func suggestionForField(field string) string {
	switch field {
	case "word_count":
		return "Keep each area between 150 and 600 words"
	case "numeric_dc":
		return "Replace relative DC descriptors with a numeric DC (e.g. DC 14)"
	case "treasure":
		return "Add an XP treasure line when the area contains creatures"
	case "interactive_element":
		return "Add a creature, NPC, trap, treasure or clue to the area"
	case "bidirectional":
		return "Add the reverse connection on the target area"
	case "area_count":
		return "Chapters need 7-15 areas; adjust the outline"
	case "mixed_language":
		return "Use the campaign session language consistently"
	default:
		return ""
	}
}

func mechanicalChapterIssues(content, file string) []domain.CheckResult {
	issues := []domain.CheckResult{}
	lines := strings.Split(content, "\n")
	h1Count := 0
	for i, line := range lines {
		lineNo := i + 1
		if strings.HasPrefix(line, "# ") {
			h1Count++
			if h1Count > 1 {
				issues = append(issues, domain.CheckResult{
					Rule: "markdown_heading_structure", Passed: false, Severity: "warning",
					Code: "duplicate_h1", File: file, Line: lineNo,
					Message:      fmt.Sprintf("duplicate H1 heading %q", strings.TrimSpace(strings.TrimPrefix(line, "# "))),
					SuggestedFix: "Keep one H1 and use ## for sections",
				})
			}
		}
		for _, m := range factionDeltaRe.FindAllStringSubmatch(line, -1) {
			issues = append(issues, domain.CheckResult{
				Rule: "faction_tracker_format", Passed: false, Severity: "warning",
				Code: "backtick_artifact", File: file, Line: lineNo,
				Message:      fmt.Sprintf("backticks around faction delta %q", m[1]),
				SuggestedFix: "Remove backticks around the faction label", AutoFixable: true,
			})
		}
		for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
			target := m[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "data:") {
				continue
			}
			issues = append(issues, domain.CheckResult{
				Rule: "chapter_link_validity", Passed: false, Severity: "warning",
				Code: "link_review", File: file, Line: lineNo,
				Message:      fmt.Sprintf("relative link %q should exist in the campaign", target),
				SuggestedFix: "Verify the link target is a real campaign file",
			})
		}
	}
	return issues
}

func filterBlockingIssues(issues []domain.CheckResult) []domain.CheckResult {
	blocking := []domain.CheckResult{}
	for _, issue := range issues {
		if issue.Passed {
			continue
		}
		if issue.Severity == "critical" || issue.Severity == "error" {
			blocking = append(blocking, issue)
		}
	}
	return blocking
}

// ValidateChapterContent validates a fully assembled chapter draft.
func ValidateChapterContent(content string, chapterNum int, isPrologue bool) []domain.CheckResult {
	_ = isPrologue // prologue uses the same deterministic checks; flag is kept for future prologue-only rules
	issues := mechanicalChapterIssues(content, fmt.Sprintf("chapter_%02d.md", chapterNum))
	areaResult := validators.ValidateAreaMarkdown(content)
	for _, verr := range areaResult.Errors {
		issues = append(issues, domain.CheckResult{
			Rule: "chapter_area_format", Passed: false, Severity: "error",
			Code: verr.Field, AreaID: extractAreaID(verr.Message),
			Message: verr.Message, SuggestedFix: suggestionForField(verr.Field),
		})
	}
	if count := validators.CountSubtraits(content); count == 0 {
		issues = append(issues, domain.CheckResult{
			Rule: "chapter_subtraits", Passed: false, Severity: "warning",
			Code:         "missing_subtraits",
			Message:      "chapter has no ***Sub-trait.*** style markers",
			SuggestedFix: "Add at least one sub-trait marker per major area/NPC where appropriate",
		})
	}
	return issues
}

// ValidateChapterLinks checks relative markdown links in a chapter against the
// campaign directory.
func ValidateChapterLinks(campaignDir, relFile, content string) []domain.CheckResult {
	issues := []domain.CheckResult{}
	lines := strings.Split(content, "\n")
	relDir := filepath.Dir(relFile)
	for i, line := range lines {
		lineNo := i + 1
		for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
			target := m[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "data:") {
				continue
			}
			clean := target
			if idx := strings.IndexAny(clean, "#?"); idx >= 0 {
				clean = clean[:idx]
			}
			if clean == "" || strings.HasPrefix(clean, "/") {
				continue
			}
			targetRel := filepath.Clean(filepath.Join(relDir, clean))
			if _, err := os.Stat(filepath.Join(campaignDir, targetRel)); err != nil {
				issues = append(issues, domain.CheckResult{
					Rule: "chapter_link_validity", Passed: false, Severity: "error",
					Code: "broken_link", File: relFile, Line: lineNo,
					Message:      fmt.Sprintf("broken relative link %q", target),
					SuggestedFix: "Fix the path or create the missing target",
				})
			}
		}
	}
	return issues
}
