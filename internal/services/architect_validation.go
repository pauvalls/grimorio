package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
)

// CampaignValidationOptions configures the campaign-file validation mode of
// validate_canon (used by GATE 1 before prose is written).
type CampaignValidationOptions struct {
	ProposalID       string
	ProposalType     string
	Files            []string
	IncludeAnalyzers bool
	SeverityMin      string
	AutoFix          bool
}

var (
	mdLinkRe        = regexp.MustCompile(`\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	yearRe          = regexp.MustCompile(`(?i)\b(?:año|year)\s+(\d{1,4})\b`)
	factionDeltaRe  = regexp.MustCompile("`([^`\\n]{1,80}[+−-]\\d{1,2})`")
	levelRangeRe    = regexp.MustCompile(`(?i)level_range:\s*"?(\d+)\s*[-–]\s*(\d+)"?`)
	quotedTermRe    = regexp.MustCompile(`["“]([^"”]{2,60})["”]`)
	entityRevealKey = "reveal_from_level"
)

func severityRank(s string) int {
	switch strings.ToLower(s) {
	case "critical":
		return 4
	case "error":
		return 3
	case "warning":
		return 2
	case "info":
		return 1
	default:
		return 0
	}
}

func canonRevision(doc *domain.CanonDocument) string {
	if doc == nil {
		return ""
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:8])
}

func defaultCampaignFiles(campaignDir string) ([]string, error) {
	skipDirs := map[string]bool{
		"state": true, ".draft": true, "artifacts": true, "homebrew": true,
		"assets": true, ".git": true, "material-imprimible": true, "cache": true,
	}
	relFiles := []string{}
	err := filepath.WalkDir(campaignDir, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if d.IsDir() {
			if path != campaignDir && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		rel, rerr := filepath.Rel(campaignDir, path)
		if rerr != nil {
			return nil
		}
		relFiles = append(relFiles, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(relFiles)
	return relFiles, err
}

func resolveCampaignFile(campaignDir, rel string) (string, error) {
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid campaign file path %q", rel)
	}
	full := filepath.Join(campaignDir, clean)
	if !strings.HasPrefix(full, filepath.Clean(campaignDir)+string(os.PathSeparator)) && full != filepath.Clean(campaignDir) {
		return "", fmt.Errorf("path escapes campaign directory: %q", rel)
	}
	return full, nil
}

func extractForbiddenTerms(rules []domain.CanonRule) []string {
	terms := map[string]bool{}
	for _, r := range rules {
		combined := strings.ToLower(r.Statement + " " + r.Enforcement)
		if !strings.Contains(combined, "forbid") && !strings.Contains(combined, "prohibit") && !strings.Contains(combined, "banned") && !strings.Contains(combined, "never use") && !strings.Contains(combined, "veto") {
			continue
		}
		for _, m := range quotedTermRe.FindAllStringSubmatch(r.Statement, -1) {
			if len(m) > 1 && strings.TrimSpace(m[1]) != "" {
				terms[strings.TrimSpace(m[1])] = true
			}
		}
	}
	out := make([]string, 0, len(terms))
	for t := range terms {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func canonAllowedYears(doc *domain.CanonDocument) map[string]bool {
	years := map[string]bool{}
	for _, ev := range doc.Timeline {
		for _, m := range yearRe.FindAllStringSubmatch(ev.Timestamp+" "+ev.Description, -1) {
			years[m[1]] = true
		}
	}
	for _, f := range doc.Facts {
		for _, m := range yearRe.FindAllStringSubmatch(f.Statement, -1) {
			years[m[1]] = true
		}
	}
	return years
}

func fileLevelMax(content string) int {
	head := content
	if idx := strings.Index(head, "\n---\n"); idx > 0 {
		head = head[:idx]
	} else if len(head) > 2000 {
		head = head[:2000]
	}
	m := levelRangeRe.FindStringSubmatch(head)
	if len(m) < 3 {
		return 0
	}
	n, _ := strconv.Atoi(m[2])
	return n
}

// ValidateCampaignFiles runs deterministic campaign-file checks and (by
// default) the existing cross-file analyzers against one loaded snapshot.
func (e *ValidationEngine) ValidateCampaignFiles(ctx context.Context, campaignID string, opts CampaignValidationOptions) (*domain.ValidationReport, error) {
	if campaignID == "" {
		return nil, fmt.Errorf("campaign_id is required")
	}
	if opts.ProposalID == "" {
		opts.ProposalID = "campaign-files"
	}
	if opts.ProposalType == "" {
		opts.ProposalType = "campaign"
	}
	doc, err := e.canonService.LoadCanon(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("failed to load canon: %w", err)
	}
	campaignDir := filepath.Join(e.campaignDir, campaignID)
	files := opts.Files
	if len(files) == 0 {
		files, err = defaultCampaignFiles(campaignDir)
		if err != nil {
			return nil, err
		}
	}
	report := &domain.ValidationReport{
		ArtifactID:    opts.ProposalID,
		ArtifactType:  opts.ProposalType,
		OverallStatus: "approved",
		Checks:        []domain.CheckResult{},
		Suggestions:   []domain.Suggestion{},
		FilesScanned:  len(files),
		CanonRevision: canonRevision(doc),
	}

	allowedYears := canonAllowedYears(doc)
	forbidden := extractForbiddenTerms(doc.Rules)
	entities := make([]domain.CanonEntity, 0, len(doc.Entities))
	for _, ent := range doc.Entities {
		if ent.Name != "" {
			entities = append(entities, ent)
		}
	}

	for _, rel := range files {
		full, ferr := resolveCampaignFile(campaignDir, rel)
		if ferr != nil {
			report.Checks = append(report.Checks, domain.CheckResult{
				Rule: "campaign_file_access", Passed: false, Severity: "error",
				Code: "invalid_path", File: rel, Message: ferr.Error(),
			})
			continue
		}
		data, rerr := os.ReadFile(full)
		if rerr != nil {
			report.Checks = append(report.Checks, domain.CheckResult{
				Rule: "campaign_file_access", Passed: false, Severity: "error",
				Code: "file_unreadable", File: rel, Message: rerr.Error(),
			})
			continue
		}
		content := string(data)
		lines := strings.Split(content, "\n")
		h1Count := 0
		levelMax := fileLevelMax(content)
		changed := false
		for i, line := range lines {
			lineNo := i + 1
			// Broken relative markdown links.
			for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "data:") {
					continue
				}
				cleanTarget := target
				if idx := strings.IndexAny(cleanTarget, "#?"); idx >= 0 {
					cleanTarget = cleanTarget[:idx]
				}
				if cleanTarget == "" || strings.HasPrefix(cleanTarget, "/") {
					continue
				}
				relDir := filepath.Dir(rel)
				targetRel := filepath.Clean(filepath.Join(relDir, cleanTarget))
				if _, serr := os.Stat(filepath.Join(campaignDir, targetRel)); serr != nil {
					report.Checks = append(report.Checks, domain.CheckResult{
						Rule: "chapter_link_validity", Passed: false, Severity: "error",
						Code: "broken_link", File: rel, Line: lineNo,
						Message:      fmt.Sprintf("broken relative link %q (target %s not found)", target, filepath.ToSlash(targetRel)),
						SuggestedFix: "Fix the relative path or create the missing target file",
					})
				}
			}

			// Heading structure.
			if strings.HasPrefix(line, "# ") {
				h1Count++
				if h1Count > 1 {
					report.Checks = append(report.Checks, domain.CheckResult{
						Rule: "markdown_heading_structure", Passed: false, Severity: "warning",
						Code: "duplicate_h1", File: rel, Line: lineNo,
						Message:      fmt.Sprintf("duplicate H1 heading %q", strings.TrimSpace(strings.TrimPrefix(line, "# "))),
						SuggestedFix: "Use a single H1 per document and ## for sections", AutoFixable: false,
					})
				}
			}

			// Stray backticks around faction delta labels (mechanical).
			if matches := factionDeltaRe.FindAllStringSubmatch(line, -1); len(matches) > 0 {
				changed = true
				for _, m := range matches {
					report.Checks = append(report.Checks, domain.CheckResult{
						Rule: "faction_tracker_format", Passed: false, Severity: "warning",
						Code: "backtick_artifact", File: rel, Line: lineNo,
						Message:      fmt.Sprintf("backticks around faction delta %q", m[1]),
						SuggestedFix: "Remove backticks around the faction label", AutoFixable: true,
					})
				}
				if opts.AutoFix {
					report.AppliedFixes = append(report.AppliedFixes, domain.AppliedFix{
						File: rel, Line: lineNo, Code: "backtick_artifact", Action: "removed backticks",
					})
					lines[i] = factionDeltaRe.ReplaceAllStringFunc(line, func(s string) string {
						return strings.Trim(s, "`")
					})
				}
			}

			// Timeline year drift against canon facts/timeline.
			if len(allowedYears) > 0 {
				for _, m := range yearRe.FindAllStringSubmatch(line, -1) {
					if !allowedYears[m[1]] {
						report.Checks = append(report.Checks, domain.CheckResult{
							Rule: "canon_locked_timeline", Passed: false, Severity: "critical",
							Code: "timeline_date", File: rel, Line: lineNo,
							Message:      fmt.Sprintf("year %s does not appear in canon timeline/facts", m[1]),
							SuggestedFix: "Use an authoritative year from campaign_brief/canon timeline",
						})
					}
				}
			}

			// Forbidden terms from canon rules.
			lowerLine := strings.ToLower(line)
			for _, term := range forbidden {
				if strings.Contains(lowerLine, strings.ToLower(term)) {
					report.Checks = append(report.Checks, domain.CheckResult{
						Rule: "canon_rule_compliance", Passed: false, Severity: "error",
						Code: "banned_term", File: rel, Line: lineNo, Entity: term,
						Message:      fmt.Sprintf("uses forbidden term %q", term),
						SuggestedFix: "Remove or replace the forbidden term per canon rules",
					})
				}
			}

			// Level-gated spoilers for chapter files.
			if levelMax > 0 {
				for _, ent := range entities {
					if strings.Contains(strings.ToLower(line), strings.ToLower(ent.Name)) {
						if rv, ok := ent.Properties[entityRevealKey]; ok {
							reveal := 0
							switch v := rv.(type) {
							case float64:
								reveal = int(v)
							case int:
								reveal = v
							case string:
								reveal, _ = strconv.Atoi(v)
							}
							if reveal > levelMax {
								report.Checks = append(report.Checks, domain.CheckResult{
									Rule: "level_gated_spoiler", Passed: false, Severity: "error",
									Code: "level_spoiler", File: rel, Line: lineNo, Entity: ent.Name,
									Message:      fmt.Sprintf("mentions %q before reveal level %d (file max level %d)", ent.Name, reveal, levelMax),
									SuggestedFix: "Remove the reveal or replace with a clue appropriate for this level range",
								})
							}
						}
					}
				}
			}
		}
		if h1Count == 0 && (rel == "lore.md" || rel == "setting-guide.md" || rel == "introduction.md" || strings.HasPrefix(rel, "chapters/")) {
			report.Checks = append(report.Checks, domain.CheckResult{
				Rule: "markdown_heading_structure", Passed: false, Severity: "warning",
				Code: "missing_h1", File: rel,
				Message:      "document has no H1 heading",
				SuggestedFix: "Add a single # Title heading", AutoFixable: false,
			})
		}
		if opts.AutoFix && changed {
			if err := os.WriteFile(full, []byte(strings.Join(lines, "\n")), 0644); err != nil {
				report.Checks = append(report.Checks, domain.CheckResult{
					Rule: "auto_fix", Passed: false, Severity: "error",
					Code: "auto_fix_write_failed", File: rel, Message: err.Error(),
				})
			}
		}
	}

	if opts.IncludeAnalyzers {
		if cons, cerr := e.CheckConsistency(ctx, campaignID, domain.ConsistencyScopeFull); cerr == nil && cons != nil {
			for _, issue := range cons.Issues {
				if issue.Passed {
					continue
				}
				file := issue.File
				if file == "" && issue.Location != "" {
					file = issue.Location
				}
				if issue.Code == "" {
					issue.Code = issue.Rule
				}
				if issue.File == "" {
					issue.File = file
				}
				report.Checks = append(report.Checks, issue)
			}
		} else if cerr != nil {
			report.Checks = append(report.Checks, domain.CheckResult{
				Rule: "cross_file_analyzers", Passed: false, Severity: "warning",
				Code: "analyzer_unavailable", Message: cerr.Error(),
			})
		}
	}

	// Filter by severity_min, preserving checks; copy failed checks into Issues.
	minRank := severityRank(opts.SeverityMin)
	if minRank > 0 {
		filtered := make([]domain.CheckResult, 0, len(report.Checks))
		for _, c := range report.Checks {
			if c.Passed || severityRank(c.Severity) >= minRank {
				filtered = append(filtered, c)
			}
		}
		report.Checks = filtered
	}
	for _, c := range report.Checks {
		if !c.Passed {
			report.Issues = append(report.Issues, c)
			if c.SuggestedFix != "" {
				report.AddSuggestion(c.Message, c.SuggestedFix, c.Rule)
			}
		}
	}
	report.ComputeOverallStatus()
	return report, nil
}

// CanonBrief returns a compact, authoritatively ordered canon summary for
// architect subagents and caches it by canon revision.
func (e *ValidationEngine) CanonBrief(ctx context.Context, campaignID string, maxTokens int) (map[string]any, error) {
	if campaignID == "" {
		return nil, fmt.Errorf("campaign_id is required")
	}
	doc, err := e.canonService.LoadCanon(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("failed to load canon: %w", err)
	}
	if maxTokens <= 0 {
		maxTokens = 1200
	}
	state, _ := e.stateService.Load(ctx, campaignID)
	rev := canonRevision(doc)

	type briefEntity struct {
		ID         string         `json:"id"`
		Name       string         `json:"name"`
		Type       string         `json:"type"`
		Role       string         `json:"role,omitempty"`
		State      string         `json:"state"`
		Properties map[string]any `json:"properties,omitempty"`
	}
	entities := make([]briefEntity, 0, len(doc.Entities))
	factions := []string{}
	for _, ent := range doc.Entities {
		entities = append(entities, briefEntity{
			ID: ent.ID, Name: ent.Name, Type: string(ent.Type), Role: ent.Role,
			State: string(ent.CanonState), Properties: ent.Properties,
		})
		if ent.Type == domain.EntityTypeFaction {
			factions = append(factions, ent.Name)
		}
	}
	sort.SliceStable(entities, func(i, j int) bool { return strings.ToLower(entities[i].Name) < strings.ToLower(entities[j].Name) })
	sort.Strings(factions)
	timeline := make([]string, 0, len(doc.Timeline))
	for _, ev := range doc.Timeline {
		timeline = append(timeline, fmt.Sprintf("%s — %s", ev.Timestamp, ev.Description))
	}
	rules := make([]string, 0, len(doc.Rules))
	for _, r := range doc.Rules {
		rules = append(rules, fmt.Sprintf("[%s/%s] %s", r.Domain, r.Enforcement, r.Statement))
	}
	facts := make([]string, 0, len(doc.Facts))
	for _, f := range doc.Facts {
		facts = append(facts, f.Statement)
	}
	forbidden := extractForbiddenTerms(doc.Rules)

	var b strings.Builder
	fmt.Fprintf(&b, "# Canon Brief — %s\n", campaignID)
	fmt.Fprintf(&b, "canon_revision: %s\n", rev)
	if state != nil && state.PartyLevel > 0 {
		fmt.Fprintf(&b, "party_level: %d\n", state.PartyLevel)
	}
	b.WriteString("\n## Locked entities\n")
	for _, ent := range entities {
		fmt.Fprintf(&b, "- %s (%s, state=%s", ent.Name, ent.Type, ent.State)
		if ent.Role != "" {
			fmt.Fprintf(&b, ", role=%s", ent.Role)
		}
		if len(ent.Properties) > 0 {
			keys := make([]string, 0, len(ent.Properties))
			for k := range ent.Properties {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, ", %s=%v", k, ent.Properties[k])
			}
		}
		b.WriteString(")\n")
	}
	if len(factions) > 0 {
		b.WriteString("\n## Factions\n- " + strings.Join(factions, "\n- ") + "\n")
	}
	if len(timeline) > 0 {
		b.WriteString("\n## Timeline (authoritative dates)\n")
		for _, ev := range timeline {
			b.WriteString("- " + ev + "\n")
		}
	}
	if len(rules) > 0 {
		b.WriteString("\n## Rules\n")
		for _, r := range rules {
			b.WriteString("- " + r + "\n")
		}
	}
	if len(facts) > 0 {
		b.WriteString("\n## Facts\n")
		for _, f := range facts {
			b.WriteString("- " + f + "\n")
		}
	}
	if len(forbidden) > 0 {
		b.WriteString("\n## Forbidden terms\n- " + strings.Join(forbidden, "\n- ") + "\n")
	}
	brief := b.String()
	cachePath := ""
	if e.campaignDir != "" {
		cacheDir := filepath.Join(e.campaignDir, campaignID, "state", "cache")
		if err := os.MkdirAll(cacheDir, 0755); err == nil {
			cachePath = filepath.Join(cacheDir, fmt.Sprintf("canon_brief_%s_%d.md", strings.TrimPrefix(rev, "sha256:"), maxTokens))
		}
	}
	cached := false
	if cachePath != "" {
		if data, err := os.ReadFile(cachePath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
			brief = string(data)
			cached = true
		}
	}
	if !cached {
		// Approximate token budget: ~4 chars/token. Truncate deterministically if
		// a campaign has an unusually large canon.
		if maxChars := maxTokens * 4; maxChars > 0 && len(brief) > maxChars {
			brief = brief[:maxChars] + "\n... (canon brief truncated; call campaign_brief for details)\n"
		}
		if cachePath != "" {
			_ = os.WriteFile(cachePath, []byte(brief), 0644)
		}
	}

	return map[string]any{
		"campaign":       campaignID,
		"canon_revision": rev,
		"brief":          brief,
		"entities":       entities,
		"factions":       factions,
		"timeline":       timeline,
		"rules":          rules,
		"facts":          facts,
		"forbidden":      forbidden,
		"cache_path":     cachePath,
		"cached":         cached,
		"generated_at":   time.Now().UTC().Format(time.RFC3339),
	}, nil
}
