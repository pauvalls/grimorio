package services

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/validators"
)

var areaIDFromMessageRe = regexp.MustCompile(`Area\s+([A-Za-z0-9]+)`)

func chapterAreaRules(cfg ArchitectConfig) validators.AreaRules {
	cfg = cfg.Normalize()
	return validators.AreaRules{
		MinAreas: cfg.ChapterMinAreas, MaxAreas: cfg.ChapterMaxAreas,
		MinAreaWords: cfg.AreaMinWords, MaxAreaWords: cfg.AreaMaxWords,
	}
}

// ValidateChapterPartContent runs lightweight deterministic checks on one
// chapter part using default rules.
func ValidateChapterPartContent(partName, content string) []domain.CheckResult {
	return ValidateChapterPartContentWithConfig(partName, content, DefaultArchitectConfig())
}

// ValidateChapterPartContentWithConfig validates one part with campaign budgets.
func ValidateChapterPartContentWithConfig(partName, content string, cfg ArchitectConfig) []domain.CheckResult {
	issues := mechanicalChapterIssues(content, "")
	if partName == "areas-1" || partName == "areas-2" {
		res := validators.ValidatePartAreasWithRules(content, chapterAreaRules(cfg))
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
		return "Adjust the area to fit the configured area word budget"
	case "numeric_dc":
		return "Replace relative DC descriptors with a numeric DC (e.g. DC 14)"
	case "treasure":
		return "Add an XP treasure line when the area contains creatures"
	case "interactive_element":
		return "Add a creature, NPC, trap, treasure or clue to the area"
	case "bidirectional":
		return "Add the reverse connection on the target area"
	case "area_count":
		return "Adjust the chapter outline to fit the configured area count limits"
	case "mixed_language":
		return "Use the campaign session language consistently"
	case "chapter_word_count":
		return "Adjust the chapter length to fit the configured word budget"
	case "subtraits":
		return "Add the required ***Sub-trait.*** markers"
	case "faction_tracker_mismatch":
		return "Recompute Delta = Current - Starting and align Trend with the delta sign"
	case "oneshot_closing_missing":
		return "Add a level-2 closing section after the last area ('## Closing' / '## Cierre') with resolution, consequences, rewards/XP and epilogue"
	case "oneshot_closing_too_short":
		return "Expand the one-shot closing to at least 100 words covering resolution, consequences, rewards and epilogue"
	case "continuation_hook_missing":
		return "Add a level-2 or level-3 continuation hook section ('## Continuation Hook' / '## Gancho de continuación' / '## Cliffhanger')"
	case "continuation_hook_too_short":
		return "Expand the continuation hook to at least 50 words describing the unresolved threads or cliffhanger"
	case "chapter_number_out_of_range":
		return "Use chapter 0 (prologue) or a chapter within the configured format range"
	case "oneshot_chapter_number":
		return "Use chapter_number=1 for one-shot campaigns"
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
					SuggestedFix: "Keep one H1 and use ## for sections", AutoFixable: true,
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
				SuggestedFix: "Verify the link target is a real campaign file", AutoFixable: true,
			})
		}
	}
	issues = append(issues, validateFactionTracker(content, file)...)
	return issues
}

type factionTrackerRow struct {
	Line                     int
	Faction                  string
	Starting, Current, Delta int
	HasStarting              bool
	HasCurrent               bool
	HasDelta                 bool
	Trend                    string
}

func parseSignedInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "−", "-")
	s = strings.ReplaceAll(s, "–", "-")
	s = strings.ReplaceAll(s, "—", "-")
	s = strings.TrimPrefix(s, "+")
	if s == "" || s == "—" || s == "-" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func splitTableLine(line string) (prefix string, cells []string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") {
		return "", nil, false
	}
	lead := ""
	if idx := strings.Index(line, "|"); idx > 0 {
		lead = line[:idx]
	}
	body := strings.TrimSpace(line)
	body = strings.TrimPrefix(body, ">")
	body = strings.TrimSpace(body)
	body = strings.TrimPrefix(body, "|")
	body = strings.TrimSuffix(body, "|")
	parts := strings.Split(body, "|")
	for _, p := range parts {
		cells = append(cells, strings.TrimSpace(p))
	}
	return lead, cells, len(cells) > 0
}

func parseFactionTrackerRows(content string) []factionTrackerRow {
	rows := []factionTrackerRow{}
	lines := strings.Split(content, "\n")
	colFaction, colStart, colCurrent, colDelta, colTrend := -1, -1, -1, -1, -1
	inTable := false
	separatorSkipped := false
	for i, line := range lines {
		_, cells, ok := splitTableLine(line)
		if !ok {
			inTable = false
			separatorSkipped = false
			colFaction, colStart, colCurrent, colDelta, colTrend = -1, -1, -1, -1, -1
			continue
		}
		lower := make([]string, len(cells))
		for j, c := range cells {
			lower[j] = strings.ToLower(strings.TrimSpace(c))
		}
		isHeader := false
		for j, c := range lower {
			switch c {
			case "faction", "facción", "faccion":
				colFaction = j
				isHeader = true
			case "starting", "inicial":
				colStart = j
				isHeader = true
			case "current", "actual":
				colCurrent = j
				isHeader = true
			case "delta":
				colDelta = j
				isHeader = true
			case "trend", "tendencia":
				colTrend = j
				isHeader = true
			}
		}
		if isHeader && colFaction >= 0 {
			inTable = true
			separatorSkipped = false
			continue
		}
		if !inTable || colFaction < 0 {
			continue
		}
		allDashes := true
		for _, c := range lower {
			if strings.Trim(c, "-: ") != "" {
				allDashes = false
				break
			}
		}
		if allDashes && !separatorSkipped {
			separatorSkipped = true
			continue
		}
		if colFaction >= len(cells) || strings.TrimSpace(cells[colFaction]) == "" {
			continue
		}
		row := factionTrackerRow{Line: i + 1, Faction: strings.TrimSpace(cells[colFaction])}
		if colStart >= 0 && colStart < len(cells) {
			row.Starting, row.HasStarting = parseSignedInt(cells[colStart])
		}
		if colCurrent >= 0 && colCurrent < len(cells) {
			row.Current, row.HasCurrent = parseSignedInt(cells[colCurrent])
		}
		if colDelta >= 0 && colDelta < len(cells) {
			row.Delta, row.HasDelta = parseSignedInt(cells[colDelta])
		}
		if colTrend >= 0 && colTrend < len(cells) {
			row.Trend = strings.TrimSpace(cells[colTrend])
		}
		rows = append(rows, row)
	}
	return rows
}

func trendSign(trend string) int {
	t := strings.ToLower(strings.TrimSpace(trend))
	switch t {
	case "↑", "⬆", "up", "sube", "rising", "+":
		return 1
	case "↓", "⬇", "down", "baja", "falling", "-":
		return -1
	case "→", "=", "flat", "stable", "estable":
		return 0
	}
	return 0
}

func validateFactionTracker(content, file string) []domain.CheckResult {
	issues := []domain.CheckResult{}
	seen := map[string]factionTrackerRow{}
	for _, row := range parseFactionTrackerRows(content) {
		if row.HasStarting && row.HasCurrent && row.HasDelta {
			want := row.Current - row.Starting
			if row.Delta != want {
				issues = append(issues, domain.CheckResult{
					Rule: "faction_tracker_consistency", Passed: false, Severity: "error",
					Code: "faction_tracker_mismatch", File: file, Line: row.Line, Entity: row.Faction,
					Message:      fmt.Sprintf("faction %q Delta %d does not equal Current - Starting (%d)", row.Faction, row.Delta, want),
					SuggestedFix: "Set Delta to Current - Starting and align Trend", AutoFixable: true,
				})
			}
		}
		if row.Trend != "" && row.HasDelta {
			ts := trendSign(row.Trend)
			ds := 0
			if row.Delta > 0 {
				ds = 1
			} else if row.Delta < 0 {
				ds = -1
			}
			if ts != 0 && ts != ds {
				issues = append(issues, domain.CheckResult{
					Rule: "faction_tracker_consistency", Passed: false, Severity: "warning",
					Code: "faction_tracker_mismatch", File: file, Line: row.Line, Entity: row.Faction,
					Message:      fmt.Sprintf("faction %q Trend %q contradicts Delta %d", row.Faction, row.Trend, row.Delta),
					SuggestedFix: "Align Trend with the Delta sign", AutoFixable: true,
				})
			}
		}
		key := strings.ToLower(strings.TrimSpace(row.Faction))
		if prev, ok := seen[key]; ok {
			if prev.HasCurrent != row.HasCurrent || prev.Current != row.Current || prev.HasDelta != row.HasDelta || prev.Delta != row.Delta {
				issues = append(issues, domain.CheckResult{
					Rule: "faction_tracker_consistency", Passed: false, Severity: "error",
					Code: "faction_tracker_mismatch", File: file, Line: row.Line, Entity: row.Faction,
					Message:      fmt.Sprintf("faction %q row contradicts earlier row at line %d", row.Faction, prev.Line),
					SuggestedFix: "Use a single consistent Current/Delta per faction", AutoFixable: false,
				})
			}
		} else {
			seen[key] = row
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

// ValidateChapterContent validates a fully assembled chapter draft with
// default budgets.
func ValidateChapterContent(content string, chapterNum int, isPrologue bool) []domain.CheckResult {
	return ValidateChapterContentWithConfig(content, chapterNum, isPrologue, DefaultArchitectConfig())
}

// ValidateChapterContentWithConfig validates a fully assembled chapter draft
// against campaign-specific budgets.
func ValidateChapterContentWithConfig(content string, chapterNum int, isPrologue bool, cfg ArchitectConfig) []domain.CheckResult {
	_ = isPrologue
	cfg = cfg.Normalize()
	issues := mechanicalChapterIssues(content, fmt.Sprintf("chapter_%02d.md", chapterNum))
	areaResult := validators.ValidateAreaMarkdownWithRules(content, chapterAreaRules(cfg))
	for _, verr := range areaResult.Errors {
		issues = append(issues, domain.CheckResult{
			Rule: "chapter_area_format", Passed: false, Severity: "error",
			Code: verr.Field, AreaID: extractAreaID(verr.Message),
			Message: verr.Message, SuggestedFix: suggestionForField(verr.Field),
		})
	}
	if count := validators.CountSubtraits(content); count < cfg.MinSubtraits {
		issues = append(issues, domain.CheckResult{
			Rule: "chapter_subtraits", Passed: false, Severity: "error",
			Code:         "subtraits",
			Message:      fmt.Sprintf("chapter has %d ***Sub-trait.*** markers; minimum is %d", count, cfg.MinSubtraits),
			SuggestedFix: suggestionForField("subtraits"),
		})
	}
	words := validators.CountWords(content)
	if words < cfg.ChapterMinWords || words > cfg.ChapterMaxWords {
		issues = append(issues, domain.CheckResult{
			Rule: "chapter_word_count", Passed: false, Severity: "error",
			Code:         "chapter_word_count",
			Message:      fmt.Sprintf("chapter has %d words; configured range is %d-%d", words, cfg.ChapterMinWords, cfg.ChapterMaxWords),
			SuggestedFix: suggestionForField("chapter_word_count"),
		})
	}
	if cfg.IsOneShot() {
		closing := validators.ValidateOneShotClosing(content)
		for _, verr := range closing.Errors {
			issues = append(issues, domain.CheckResult{
				Rule: "oneshot_closing", Passed: false, Severity: "error",
				Code: verr.Field, Message: verr.Message,
				SuggestedFix: suggestionForField(verr.Field),
			})
		}
	}
	if cfg.NormalizeFormat() == domain.FormatOneShotContinuable {
		hook := validators.ValidateContinuationHook(content)
		for _, verr := range hook.Errors {
			issues = append(issues, domain.CheckResult{
				Rule: "continuation_hook", Passed: false, Severity: "error",
				Code: verr.Field, Message: verr.Message,
				SuggestedFix: suggestionForField(verr.Field),
			})
		}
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
					SuggestedFix: "Fix the path or create the missing target", AutoFixable: true,
				})
			}
		}
	}
	return issues
}

// AutoFixChapterContent applies mechanical fixes (duplicate H1, backticks,
// faction tracker arithmetic/trend and unambiguous root-relative links).
func AutoFixChapterContent(campaignDir, relFile, content string) (string, []domain.AppliedFix) {
	fixes := []domain.AppliedFix{}
	lines := strings.Split(content, "\n")
	h1Seen := false
	relDir := filepath.Dir(relFile)
	for i, line := range lines {
		lineNo := i + 1
		if strings.HasPrefix(line, "# ") {
			if !h1Seen {
				h1Seen = true
			} else {
				lines[i] = "## " + strings.TrimPrefix(lines[i], "# ")
				fixes = append(fixes, domain.AppliedFix{File: relFile, Line: lineNo, Code: "duplicate_h1", Action: "converted extra H1 to H2"})
				line = lines[i]
			}
		}
		if factionDeltaRe.MatchString(line) {
			lines[i] = factionDeltaRe.ReplaceAllStringFunc(lines[i], func(s string) string { return strings.Trim(s, "`") })
			fixes = append(fixes, domain.AppliedFix{File: relFile, Line: lineNo, Code: "backtick_artifact", Action: "removed backticks"})
			line = lines[i]
		}
		if mdLinkRe.MatchString(line) {
			updated := line
			for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "data:") {
					continue
				}
				clean := target
				anchor := ""
				if idx := strings.IndexAny(clean, "#?"); idx >= 0 {
					anchor = clean[idx:]
					clean = clean[:idx]
				}
				if clean == "" || strings.HasPrefix(clean, "/") {
					continue
				}
				existingRel := filepath.Clean(filepath.Join(relDir, clean))
				if _, err := os.Stat(filepath.Join(campaignDir, existingRel)); err == nil {
					continue
				}
				if _, err := os.Stat(filepath.Join(campaignDir, filepath.Clean(clean))); err == nil {
					newRel, rerr := filepath.Rel(relDir, filepath.Clean(clean))
					if rerr == nil {
						newTarget := filepath.ToSlash(newRel) + anchor
						updated = strings.ReplaceAll(updated, "]("+target+")", "]("+newTarget+")")
						fixes = append(fixes, domain.AppliedFix{File: relFile, Line: lineNo, Code: "broken_link", Action: "rewrote link to " + newTarget})
					}
				}
			}
			lines[i] = updated
		}
	}
	// Repair faction tracker arithmetic/trends.
	joiner := strings.Join(lines, "\n")
	rows := parseFactionTrackerRows(joiner)
	colIdxByLine := map[int]map[string]int{}
	colFaction, colStart, colCurrent, colDelta, colTrend := -1, -1, -1, -1, -1
	inTable := false
	for i, line := range lines {
		_, cells, ok := splitTableLine(line)
		if !ok {
			inTable = false
			colFaction, colStart, colCurrent, colDelta, colTrend = -1, -1, -1, -1, -1
			continue
		}
		lower := make([]string, len(cells))
		for j, c := range cells {
			lower[j] = strings.ToLower(strings.TrimSpace(c))
		}
		isHeader := false
		for j, c := range lower {
			switch c {
			case "faction", "facción", "faccion":
				colFaction = j
				isHeader = true
			case "starting", "inicial":
				colStart = j
				isHeader = true
			case "current", "actual":
				colCurrent = j
				isHeader = true
			case "delta":
				colDelta = j
				isHeader = true
			case "trend", "tendencia":
				colTrend = j
				isHeader = true
			}
		}
		if isHeader && colFaction >= 0 {
			inTable = true
			continue
		}
		if !inTable || colFaction < 0 {
			continue
		}
		colIdxByLine[i+1] = map[string]int{"faction": colFaction, "start": colStart, "current": colCurrent, "delta": colDelta, "trend": colTrend}
	}
	for _, row := range rows {
		idxMap := colIdxByLine[row.Line]
		if idxMap == nil {
			continue
		}
		if !row.HasStarting || !row.HasCurrent {
			continue
		}
		want := row.Current - row.Starting
		line := lines[row.Line-1]
		prefix, cells, ok := splitTableLine(line)
		if !ok {
			continue
		}
		changed := false
		if row.HasDelta && idxMap["delta"] >= 0 && idxMap["delta"] < len(cells) && row.Delta != want {
			cells[idxMap["delta"]] = fmt.Sprintf("%+d", want)
			if want == 0 {
				cells[idxMap["delta"]] = "0"
			}
			changed = true
			fixes = append(fixes, domain.AppliedFix{File: relFile, Line: row.Line, Code: "faction_tracker_mismatch", Action: fmt.Sprintf("set Delta to %s", cells[idxMap["delta"]])})
		}
		if row.Trend != "" && idxMap["trend"] >= 0 && idxMap["trend"] < len(cells) {
			ts := trendSign(row.Trend)
			ds := 0
			if want > 0 {
				ds = 1
			} else if want < 0 {
				ds = -1
			}
			if ts != 0 && ts != ds {
				newTrend := "→"
				if ds > 0 {
					newTrend = "↑"
				} else if ds < 0 {
					newTrend = "↓"
				}
				cells[idxMap["trend"]] = newTrend
				changed = true
				fixes = append(fixes, domain.AppliedFix{File: relFile, Line: row.Line, Code: "faction_tracker_mismatch", Action: "aligned Trend with Delta"})
			}
		}
		if changed {
			lines[row.Line-1] = prefix + "| " + strings.Join(cells, " | ") + " |"
		}
	}
	return strings.Join(lines, "\n"), fixes
}
