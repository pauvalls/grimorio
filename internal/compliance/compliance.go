// Package compliance implements the deterministic legal-content checker for
// SRD 5.2.1 / CC-BY-4.0 compatible material.
package compliance

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SRDVersion       = "5.2.1"
	SRD51Version     = "5.1"
	SRDLicense       = "CC-BY-4.0"
	SRDURL           = "https://dndbeyond.com/srd"
	SRD51URL         = "https://dnd.wizards.com/resources/systems-reference-document"
	SRDLicenseURL    = "https://creativecommons.org/licenses/by/4.0/legalcode"
	CompatiblePhrase = "compatible with fifth edition"
	HomebrewSource   = "original-homebrew"
	HomebrewLicense  = "CC-BY-4.0-compatible (original)"
)

// SRDAttribution is the exact verbatim attribution statement required by the
// SRD 5.2.1 license.
const SRDAttribution = `This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.`

// SRD51Attribution is the exact verbatim attribution statement required for
// the SRD 5.1 dataset embedded in internal/rules5e/data.
const SRD51Attribution = `This work includes material taken from the System Reference Document 5.1 ("SRD 5.1") by Wizards of the Coast LLC and available at https://dnd.wizards.com/resources/systems-reference-document. The SRD 5.1 is licensed under the Creative Commons Attribution 4.0 International License available at https://creativecommons.org/licenses/by/4.0/legalcode.`

// essentialAttributionSentence is accepted as an abbreviated but complete
// required attribution (the first sentence of SRDAttribution).
const essentialAttributionSentence = `This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd.`

// Policy describes the legal baseline enforced by the compliance checker.
type Policy struct {
	Version          string `json:"version"`
	SRD51Version     string `json:"srd_5_1_version"`
	License          string `json:"license"`
	URL              string `json:"url"`
	SRD51URL         string `json:"srd_5_1_url"`
	LicenseURL       string `json:"license_url"`
	Attribution      string `json:"attribution"`
	SRD51Attribution string `json:"srd_5_1_attribution"`
}

// FullAttribution returns both official attribution statements required when a
// work uses SRD 5.2.1 and the embedded SRD 5.1 dataset.
func FullAttribution() string {
	return SRDAttribution + "\n\n" + SRD51Attribution
}

// PolicyInfo returns the SRD 5.2.1 compliance policy.
func PolicyInfo() Policy {
	return Policy{
		Version:          SRDVersion,
		SRD51Version:     SRD51Version,
		License:          SRDLicense,
		URL:              SRDURL,
		SRD51URL:         SRD51URL,
		LicenseURL:       SRDLicenseURL,
		Attribution:      SRDAttribution,
		SRD51Attribution: SRD51Attribution,
	}
}

// ProtectedTerm is a single publisher-protected term that must not appear in
// shipped or generated content.
type ProtectedTerm struct {
	Term     string `json:"term"`
	Category string `json:"category"` // "product_identity" | "excluded_ip" | "adventure" | "setting" | "trademark"
	Severity string `json:"severity"` // "error" | "warning"
	Reason   string `json:"reason"`
}

var protectedTerms = []ProtectedTerm{
	// Product identity monsters and characters.
	{Term: "beholder", Category: "product_identity", Severity: "error", Reason: "product identity monster excluded from SRD 5.2.1"},
	{Term: "mind flayer", Category: "product_identity", Severity: "error", Reason: "product identity monster excluded from SRD 5.2.1"},
	{Term: "illithid", Category: "product_identity", Severity: "error", Reason: "product identity monster excluded from SRD 5.2.1"},
	{Term: "vecna", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "strahd", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "strahd von zarovich", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "tiamat", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "orcus", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "drizzt", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "lolth", Category: "product_identity", Severity: "error", Reason: "named protected character"},
	{Term: "mordenkainen", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "tasha", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "bigby", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "otiluke", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "evard", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "drawmij", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "leomund", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "melf", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "nystul", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "tenser", Category: "product_identity", Severity: "error", Reason: "named wizard and spell name removed from SRD 5.2.1"},
	{Term: "aasimar", Category: "excluded_ip", Severity: "error", Reason: "excluded from SRD 5.2.1"},
	{Term: "artificer", Category: "excluded_ip", Severity: "error", Reason: "excluded from SRD 5.2.1"},
	{Term: "blood hunter", Category: "excluded_ip", Severity: "error", Reason: "third-party class outside the SRD"},
	{Term: "demogorgon", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "asmodeus", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "baphomet", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "mephistopheles", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "belial", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "dispater", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "fraz'urb-luu", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "fraz-urb'luu", Category: "product_identity", Severity: "error", Reason: "named character/lore outside the SRD 5.2.1 policy"},
	{Term: "ultroloth", Category: "product_identity", Severity: "error", Reason: "named lore creature outside the SRD 5.2.1 policy"},
	{Term: "yugoloth", Category: "product_identity", Severity: "error", Reason: "named lore creature outside the SRD 5.2.1 policy"},
	{Term: "vistani", Category: "product_identity", Severity: "error", Reason: "product identity from a campaign setting"},
	{Term: "kwalish", Category: "trademark", Severity: "error", Reason: "named item outside the SRD 5.2.1 policy"},

	// Official adventures.
	{Term: "dragon heist", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "curse of strahd", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "rise of tiamat", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "out of the abyss", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "ghosts of saltmarsh", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "rime of the frostmaiden", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "candlekeep mysteries", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "lost mine of phandelver", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "phandelver", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "cragmaw", Category: "adventure", Severity: "error", Reason: "official adventure location"},
	{Term: "tomb of annihilation", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "descent into avernus", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "storm king's thunder", Category: "adventure", Severity: "error", Reason: "official adventure name"},
	{Term: "tyranny of dragons", Category: "adventure", Severity: "error", Reason: "official adventure name"},

	// Campaign settings.
	{Term: "waterdeep", Category: "setting", Severity: "error", Reason: "official campaign setting location"},
	{Term: "icewind dale", Category: "setting", Severity: "error", Reason: "official campaign setting location"},
	{Term: "forgotten realms", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "ravenloft", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "barovia", Category: "setting", Severity: "error", Reason: "official campaign setting location"},
	{Term: "faerun", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "faerûn", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "toril", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "greyhawk", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "dragonlance", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "eberron", Category: "setting", Severity: "error", Reason: "official campaign setting"},
	{Term: "spelljammer", Category: "setting", Severity: "error", Reason: "official campaign setting"},

	// Protected items, book titles and trademarks.
	{Term: "dungeon master's guide", Category: "trademark", Severity: "error", Reason: "commercial rulebook title outside the SRD"},
	{Term: "player's handbook", Category: "trademark", Severity: "error", Reason: "commercial rulebook title outside the SRD"},
	{Term: "monster manual", Category: "trademark", Severity: "error", Reason: "commercial rulebook title outside the SRD"},
	{Term: "deck of many things", Category: "trademark", Severity: "error", Reason: "protected magic item name removed from SRD 5.2.1"},
	{Term: "orb of dragonkind", Category: "trademark", Severity: "error", Reason: "protected magic item name removed from SRD 5.2.1"},
	{Term: "wizards of the coast", Category: "trademark", Severity: "error", Reason: "publisher trademark (allowed only in the required attribution)"},
	{Term: "wotc", Category: "trademark", Severity: "error", Reason: "publisher trademark abbreviation"},
	{Term: "dungeons & dragons", Category: "trademark", Severity: "error", Reason: "publisher trademark"},
	{Term: "d&d beyond", Category: "trademark", Severity: "error", Reason: "publisher trademark"},
}

// ProtectedTerms returns a copy of the protected-term catalog.
func ProtectedTerms() []ProtectedTerm {
	out := make([]ProtectedTerm, len(protectedTerms))
	copy(out, protectedTerms)
	return out
}

type termMatcher struct {
	term ProtectedTerm
	re   *regexp.Regexp
}

type textMatch struct {
	start int
	end   int
	term  ProtectedTerm
}

var termMatchers = compileTermMatchers()

func compileTermMatchers() []termMatcher {
	matchers := make([]termMatcher, 0, len(protectedTerms))
	for _, term := range protectedTerms {
		pattern := `(?i)` + phrasePattern(term.Term, `[\s\x{00A0}]+`)
		matchers = append(matchers, termMatcher{
			term: term,
			re:   regexp.MustCompile(pattern),
		})
	}
	return matchers
}

// phrasePattern builds a regexp that matches the words of phrase separated by
// sep, escaping all literal punctuation.
func phrasePattern(phrase, sep string) string {
	tokens := strings.Fields(phrase)
	parts := make([]string, len(tokens))
	for i, token := range tokens {
		escaped := regexp.QuoteMeta(token)
		escaped = strings.ReplaceAll(escaped, `"`, `["“”„‟]`)
		parts[i] = escaped
	}
	return strings.Join(parts, sep)
}

var (
	attributionRx   = regexp.MustCompile(`(?i)` + phrasePattern(SRDAttribution, `[\s>]+`))
	attribution51Rx = regexp.MustCompile(`(?i)` + phrasePattern(SRD51Attribution, `[\s>]+`))
	srdURLRx        = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(SRDURL))
	srd51URLRx      = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(SRD51URL))
	srdLicenseRx    = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(SRDLicenseURL))

	normalizedAttribution   = normalizeAttributionText(SRDAttribution)
	normalizedAttribution51 = normalizeAttributionText(SRD51Attribution)
	normalizedEssential     = normalizeAttributionText(essentialAttributionSentence)
)

// IsProtectedTerm reports whether text contains a protected term and returns
// the matching catalog entry.
func IsProtectedTerm(text string) (ProtectedTerm, bool) {
	sanitized := stripAllowedText(text)
	matches := findTermMatches(sanitized)
	if len(matches) == 0 {
		return ProtectedTerm{}, false
	}
	return matches[0].term, true
}

// Violation describes a single compliance violation.
type Violation struct {
	Term     string `json:"term"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Excerpt  string `json:"excerpt,omitempty"`
}

// Report describes the result of scanning a directory or repository.
type Report struct {
	Passed             bool        `json:"passed"`
	Target             string      `json:"target,omitempty"`
	Policy             Policy      `json:"policy"`
	AttributionPresent bool        `json:"attribution_present"`
	Violations         []Violation `json:"violations"`
	FilesScanned       int         `json:"files_scanned"`
}

// ScanOptions configures directory scanning.
type ScanOptions struct {
	RequireAttribution bool
	// ExcludePaths lists root-relative file or directory prefixes to skip.
	ExcludePaths []string
}

const maxFileSize = 2 * 1024 * 1024

var defaultExtensions = map[string]bool{
	".md":   true,
	".json": true,
	".txt":  true,
	".csv":  true,
	".html": true,
	".yaml": true,
	".yml":  true,
}

// deepExtensions covers every text-bearing file type in the repository so the
// compliance gate can audit code comments, prompts, docs, fixtures and data.
var deepExtensions = map[string]bool{
	".md": true, ".json": true, ".txt": true, ".csv": true, ".html": true,
	".yaml": true, ".yml": true, ".go": true, ".sh": true, ".ps1": true,
	".tmpl": true, ".css": true, ".mmd": true, ".toml": true, ".xml": true,
}

var skippedDirNames = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
}

// ScanText scans text for protected terms. The required attribution statement
// and SRD URLs are ignored. Line numbers are 1-based.
func ScanText(text string) []Violation {
	sanitized := stripAllowedText(text)
	matches := findTermMatches(sanitized)
	if len(matches) == 0 {
		return nil
	}

	violations := make([]Violation, 0, len(matches))
	for _, m := range matches {
		line := 1 + strings.Count(sanitized[:m.start], "\n")
		violations = append(violations, Violation{
			Term:     m.term.Term,
			Category: m.term.Category,
			Severity: m.term.Severity,
			Message:  violationMessage(m.term),
			Line:     line,
			Excerpt:  makeExcerpt(sanitized, m.start, m.end),
		})
	}
	return violations
}

func violationMessage(term ProtectedTerm) string {
	category := strings.ReplaceAll(term.Category, "_", " ")
	return fmt.Sprintf("protected term %q (%s): use original homebrew or SRD 5.2.1 content", term.Term, category)
}

// HasAttribution reports whether text contains the required SRD 5.2.1
// attribution statement (or its complete first sentence), tolerating whitespace
// wrapping, blockquote markers and curly quotes.
func HasAttribution(text string) bool {
	normalized := normalizeAttributionText(text)
	has52 := strings.Contains(normalized, normalizedAttribution) ||
		strings.Contains(normalized, normalizedEssential)
	has51 := strings.Contains(normalized, normalizedAttribution51)
	return has52 && has51
}

func normalizeAttributionText(s string) string {
	replacer := strings.NewReplacer(
		"\u201c", `"`, "\u201d", `"`, "\u201e", `"`, "\u201f", `"`,
		"\u2018", "'", "\u2019", "'",
		">", " ", "*", "", "_", "", "`", "",
	)
	s = replacer.Replace(s)
	s = strings.ToLower(s)
	return strings.Join(strings.Fields(s), " ")
}

// ScanFile scans a single text-like file. Binary files and files larger than
// 2 MB are skipped and return (nil, nil).
func ScanFile(path string) ([]Violation, error) {
	text, ok, err := readTextFile(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	violations := ScanText(text)
	for i := range violations {
		violations[i].File = path
	}
	return violations, nil
}

// ScanDir walks root and scans supported text files, returning an aggregate
// compliance report.
func ScanDir(root string, opts ScanOptions) (Report, error) {
	report := Report{
		Target:     root,
		Policy:     PolicyInfo(),
		Violations: make([]Violation, 0),
	}

	if err := walkAndScan(root, root, defaultExtensions, opts.ExcludePaths, &report); err != nil {
		return report, err
	}

	if opts.RequireAttribution && !report.AttributionPresent {
		report.Violations = append(report.Violations, Violation{
			Term:     "srd_attribution",
			Category: "attribution",
			Severity: "warning",
			Message:  "the required SRD 5.2.1 and SRD 5.1 attribution statements are missing; include both CC-BY-4.0 attributions in exported or shipped content",
		})
	}
	report.Passed = passed(report.Violations)
	return report, nil
}

// ScanRepo scans the whole repository tree (docs, prompts, examples,
// scripts, Go source/comments, fixtures and embedded data) for protected
// terms. Only internal/compliance (the blocklist itself and its negative tests)
// is excluded; required attribution statements are stripped before scanning.
func ScanRepo(root string) (Report, error) {
	report := Report{
		Target:     root,
		Policy:     PolicyInfo(),
		Violations: make([]Violation, 0),
	}

	excludes := []string{
		"internal/compliance",
	}

	if err := walkAndScan(root, root, deepExtensions, excludes, &report); err != nil {
		return report, err
	}
	report.Passed = passed(report.Violations)
	return report, nil
}

// ValidateHomebrewName validates a homebrew entry name. It rejects empty names
// and names containing protected terms. SRD catalog collision checks belong in
// callers that can import the rules5e package.
func ValidateHomebrewName(name string) []Violation {
	if strings.TrimSpace(name) == "" {
		return []Violation{{
			Term:     "homebrew_name",
			Category: "validation",
			Severity: "error",
			Message:  "homebrew name must not be empty",
		}}
	}
	return ScanText(name)
}

func passed(violations []Violation) bool {
	for _, v := range violations {
		if v.Severity == "error" {
			return false
		}
	}
	return true
}

func walkAndScan(root, walkRoot string, exts map[string]bool, excludes []string, report *Report) error {
	return filepath.WalkDir(walkRoot, func(current string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", current, err)
		}

		rel, relErr := filepath.Rel(root, current)
		if relErr != nil {
			return fmt.Errorf("relative path for %s: %w", current, relErr)
		}
		relSlash := filepath.ToSlash(rel)

		if d.IsDir() {
			if current == walkRoot {
				return nil
			}
			if skippedDirNames[d.Name()] {
				return fs.SkipDir
			}
			if isExcluded(relSlash, excludes) {
				return fs.SkipDir
			}
			return nil
		}

		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		if isExcluded(relSlash, excludes) {
			return nil
		}
		if !exts[strings.ToLower(filepath.Ext(current))] {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return fmt.Errorf("stat %s: %w", current, infoErr)
		}
		if info.Size() > maxFileSize {
			return nil
		}

		return scanReportFile(root, current, excludes, report)
	})
}

func scanReportFile(root, fullPath string, excludes []string, report *Report) error {
	rel, err := filepath.Rel(root, fullPath)
	if err != nil {
		return fmt.Errorf("relative path for %s: %w", fullPath, err)
	}
	relSlash := filepath.ToSlash(rel)
	if isExcluded(relSlash, excludes) {
		return nil
	}

	text, ok, err := readTextFile(fullPath)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	report.FilesScanned++
	if HasAttribution(text) {
		report.AttributionPresent = true
	}

	for _, v := range ScanText(text) {
		v.File = relSlash
		report.Violations = append(report.Violations, v)
	}
	return nil
}

func readTextFile(path string) (string, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return "", false, fmt.Errorf("scan file %s: is a directory", path)
	}
	if info.Size() > maxFileSize {
		return "", false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", path, err)
	}
	if isBinary(data) {
		return "", false, nil
	}
	return string(data), true, nil
}

func isBinary(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if !utf8.Valid(data) {
		return true
	}
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

func isExcluded(rel string, excludes []string) bool {
	rel = normalizeRelPath(rel)
	for _, exclude := range excludes {
		ex := normalizeRelPath(exclude)
		if ex == "" {
			continue
		}
		if rel == ex || strings.HasPrefix(rel, ex+"/") {
			return true
		}
	}
	return false
}

func normalizeRelPath(p string) string {
	p = filepath.ToSlash(strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "./")
	cleaned := path.Clean(p)
	if cleaned == "." {
		return ""
	}
	return strings.TrimPrefix(cleaned, "/")
}

func stripAllowedText(text string) string {
	text = blankMatches(attributionRx, text)
	text = blankMatches(attribution51Rx, text)
	text = blankMatches(srdURLRx, text)
	text = blankMatches(srd51URLRx, text)
	text = blankMatches(srdLicenseRx, text)
	return text
}

func blankMatches(rx *regexp.Regexp, s string) string {
	return rx.ReplaceAllStringFunc(s, func(match string) string {
		b := []byte(match)
		for i := range b {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

func findTermMatches(sanitized string) []textMatch {
	var matches []textMatch
	for _, matcher := range termMatchers {
		locations := matcher.re.FindAllStringIndex(sanitized, -1)
		for _, loc := range locations {
			if !hasAlnumBoundaries(sanitized, loc[0], loc[1]) {
				continue
			}
			matches = append(matches, textMatch{
				start: loc[0],
				end:   loc[1],
				term:  matcher.term,
			})
		}
	}
	if len(matches) == 0 {
		return nil
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].start != matches[j].start {
			return matches[i].start < matches[j].start
		}
		return matches[i].end > matches[j].end
	})

	result := make([]textMatch, 0, len(matches))
	lastEnd := -1
	for _, match := range matches {
		if match.start < lastEnd {
			continue
		}
		result = append(result, match)
		lastEnd = match.end
	}
	return result
}

func hasAlnumBoundaries(s string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:start])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	if end < len(s) {
		r, _ := utf8.DecodeRuneInString(s[end:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func makeExcerpt(s string, start, end int) string {
	lineStart := strings.LastIndexByte(s[:start], '\n') + 1
	lineEnd := len(s)
	if idx := strings.IndexByte(s[end:], '\n'); idx >= 0 {
		lineEnd = end + idx
	}

	rawLine := strings.TrimSuffix(s[lineStart:lineEnd], "\r")
	leftTrimmed := strings.TrimLeftFunc(rawLine, unicode.IsSpace)
	lead := len(rawLine) - len(leftTrimmed)
	trimmed := strings.TrimSpace(rawLine)
	runes := []rune(trimmed)
	const maxExcerpt = 120
	if len(runes) <= maxExcerpt {
		return trimmed
	}

	relStart := start - lineStart - lead
	if relStart < 0 {
		relStart = 0
	}
	if relStart > len(trimmed) {
		relStart = len(trimmed)
	}
	matchRune := utf8.RuneCountInString(trimmed[:relStart])
	windowStart := matchRune - 40
	if windowStart < 0 {
		windowStart = 0
	}
	if windowStart+maxExcerpt > len(runes) {
		windowStart = len(runes) - maxExcerpt
	}
	window := append([]rune(nil), runes[windowStart:windowStart+maxExcerpt]...)
	if windowStart > 0 {
		window[0], window[1], window[2] = '.', '.', '.'
	}
	if windowStart+maxExcerpt < len(runes) {
		window[maxExcerpt-3], window[maxExcerpt-2], window[maxExcerpt-1] = '.', '.', '.'
	}
	return string(window)
}
