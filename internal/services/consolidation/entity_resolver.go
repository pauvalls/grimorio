package consolidation

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// EntityResolver detects similar entity name variants and unifies them.
type EntityResolver struct {
	threshold float64
}

// NewEntityResolver creates a resolver with the given similarity threshold.
// The threshold combines Levenshtein ratio and token-Jaccard; values above
// the threshold trigger a canonical merge suggestion.
func NewEntityResolver(threshold float64) *EntityResolver {
	if threshold <= 0 {
		threshold = 0.85
	}
	return &EntityResolver{threshold: threshold}
}

// Name returns the analyzer name.
func (r *EntityResolver) Name() string {
	return "entity_resolver"
}

// Analyze scans campaign files for entity names and reports collisions.
func (r *EntityResolver) Analyze(ctx context.Context, files []CampaignFile) (*AnalysisResult, error) {
	names := r.extractNames(files)
	if len(names) == 0 {
		return &AnalysisResult{Passed: true, Rule: "entity_name_uniqueness"}, nil
	}

	unique := r.uniqueNames(names)
	clusters := r.clusterNames(unique)

	result := &AnalysisResult{
		Rule:      "entity_name_uniqueness",
		Passed:    len(clusters) == 0,
		Severity:  "warning",
		Locations: []string{},
	}

	for _, cluster := range clusters {
		canonical := r.chooseCanonical(cluster)
		locations := r.clusterLocations(cluster, files)
		score := r.similarity(cluster[0], cluster[1])

		msg := fmt.Sprintf("Entity name collision: %s (suggested canonical: %s, similarity %.2f)",
			strings.Join(cluster, ", "), canonical, score)
		result.Locations = append(result.Locations, locations...)

		if score < 0.6 {
			// Too dissimilar to even ask — keep as issue only.
			result.Issues = append(result.Issues, DomainIssue{
				Rule:       result.Rule,
				Severity:   "warning",
				Message:    msg,
				Locations:  locations,
				Suggestion: "Review these names; they may be unrelated.",
			})
		} else if score < r.threshold {
			// Ambiguous: ask user/agent.
			result.Questions = append(result.Questions, domainQuestion{
				ID:       fmt.Sprintf("entity-%s-%s", sanitizeID(cluster[0]), sanitizeID(cluster[1])),
				Rule:     result.Rule,
				Question: fmt.Sprintf("Are '%s' and '%s' the same entity?", cluster[0], cluster[1]),
				Options:  []string{cluster[0], cluster[1], "keep_both"},
				Context: map[string]string{
					"canonical_suggestion": canonical,
					"similarity":           fmt.Sprintf("%.2f", score),
				},
			})
		} else {
			// High confidence: propose safe auto-fix.
			result.Fixes = append(result.Fixes, domainFix{
				Rule:      result.Rule,
				Target:    strings.Join(cluster, ", "),
				Before:    strings.Join(cluster, ", "),
				After:     canonical,
				Locations: locations,
			})
		}
	}

	if !result.Passed && result.Message == "" {
		result.Message = fmt.Sprintf("Detected %d potential entity name collision(s)", len(clusters))
	}

	r.deduplicateStrings(&result.Locations)
	return result, nil
}

// CanonicalMap returns a map from variant -> canonical for fixes above threshold.
func (r *EntityResolver) CanonicalMap(files []CampaignFile) map[string]string {
	unique := r.uniqueNames(r.extractNames(files))
	clusters := r.clusterNames(unique)
	m := make(map[string]string)
	for _, cluster := range clusters {
		score := r.similarity(cluster[0], cluster[1])
		if score >= r.threshold {
			canonical := r.chooseCanonical(cluster)
			for _, name := range cluster {
				if name != canonical {
					m[name] = canonical
				}
			}
		}
	}
	return m
}

func (r *EntityResolver) extractNames(files []CampaignFile) []string {
	var names []string
	headingRe := regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	hNumberRe := regexp.MustCompile(`(?i)^h\d`)

	for _, f := range files {
		if isGeneratedPath(f.RelPath) {
			continue
		}
		minLevel, maxLevel := allowedHeadingLevels(f.RelPath)
		lines := strings.Split(f.Content, "\n")
		for _, line := range lines {
			m := headingRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			level := len(m[1])
			if level < minLevel || level > maxLevel {
				continue
			}
			name := strings.TrimSpace(m[2])
			if name == "" || isGenericHeading(name, hNumberRe) {
				continue
			}
			if n := cleanName(name); n != "" {
				names = append(names, n)
			}
		}
	}
	return names
}

// isGeneratedPath reports whether a campaign-relative path lives in a
// generated or non-prose directory that should not contribute entity names.
func isGeneratedPath(relPath string) bool {
	segments := strings.Split(filepath.ToSlash(relPath), "/")
	if len(segments) <= 1 {
		return false
	}
	for _, seg := range segments[:len(segments)-1] {
		switch strings.ToLower(seg) {
		case "state", "tables", "handouts", "maps", ".draft", "assets":
			return true
		}
	}
	return false
}

func allowedHeadingLevels(relPath string) (int, int) {
	segments := strings.Split(filepath.ToSlash(relPath), "/")
	if len(segments) <= 1 {
		return 1, 1
	}
	hasDir := func(name string) bool {
		for _, seg := range segments[:len(segments)-1] {
			if strings.EqualFold(seg, name) {
				return true
			}
		}
		return false
	}
	switch {
	case hasDir("npcs"):
		return 1, 3
	case hasDir("bestiary"):
		return 2, 2
	case hasDir("characters"):
		return 1, 1
	case hasDir("factions"):
		return 2, 3
	case hasDir("quests"):
		return 1, 2
	default:
		return 1, 1
	}
}

var genericHeadingPrefixes = []string{
	"área", "area", "capítulo", "capitulo", "chapter",
	"encuentro", "encounter", "apéndice", "apendice", "appendix",
	"handout", "tabla", "table", "tesoro", "treasure",
	"hoard-", "ind-",
	"sesión", "sesion", "session", "escena", "scene",
	"cómo", "notas", "guía", "guia", "resumen", "objetivos",
	"consecuencias", "desarrollo", "ganchos",
	"pnj", "npc", "monstruos", "facciones", "encuentros", "tesoros",
	"recuento", "índice", "indice", "antes de", "trasfondo", "bienvenida",
	"rasgos", "si el grupo", "los personajes", "qué", "nace el",
	"character", "suggested", "safety", "tone", "house rules",
	"campaign information", "shock points", "timeline", "traits",
	"actions", "reactions", "legendary actions", "structured tactics",
	"description and lore", "weaknesses", "locked entities",
	"historia", "history", "apariencia", "personalidad", "voz",
	"secretos", "diálogo", "dialogo", "mapa táctico", "mapa tactico",
	"objetivo", "recompensa", "resolución", "resolucion",
	"enemigos y desafíos", "enemigos y desafios",
	"desarrollo ronda a ronda", "condiciones ambientales",
	"acciones", "reacciones", "acciones legendarias", "tácticas", "tacticas",
	"debilidades", "variantes de encuentro", "variantes de",
	"notas para el dm", "descripción y trasfondo", "descripcion y trasfondo",
	"frentes de facción", "frentes de faccion", "subtramas", "trama principal",
	"personajes principales", "quests personales", "hooks por",
	"instrucciones para el dm", "pj pregenerados",
}

func isGenericHeading(name string, hNumberRe *regexp.Regexp) bool {
	if strings.ContainsAny(name, ":—–|`") {
		return true
	}
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return true
	}
	if unicode.IsDigit(runes[0]) {
		return true
	}
	lower := strings.ToLower(strings.TrimSpace(name))
	if hNumberRe.MatchString(lower) {
		return true
	}
	for _, prefix := range genericHeadingPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func (r *EntityResolver) uniqueNames(names []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, n := range names {
		key := strings.ToLower(n)
		if !seen[key] {
			seen[key] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func (r *EntityResolver) clusterNames(names []string) [][]string {
	var clusters [][]string
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			score := r.similarity(names[i], names[j])
			if score >= 0.6 {
				clusters = append(clusters, []string{names[i], names[j]})
			}
		}
	}
	return clusters
}

func (r *EntityResolver) similarity(a, b string) float64 {
	tokensA, tokensB := distinctiveTokens(a), distinctiveTokens(b)
	if len(tokensA) == 0 || len(tokensB) == 0 {
		tokensA, tokensB = rawTokens(a), rawTokens(b)
	}

	lev := levenshteinRatio(strings.Join(tokensA, ""), strings.Join(tokensB, ""))
	jac := tokenJaccardSets(tokensA, tokensB)
	sameShape := len(tokensA) == len(tokensB)

	if lev >= r.threshold || (sameShape && jac >= 0.8) {
		if lev > jac {
			return lev
		}
		return jac
	}
	// Names that differ in the number of distinctive tokens (for example
	// "Veta Viva" vs "Veta Viva grande") share common words but describe
	// different entities. Without token-count parity, do not let the shared
	// tokens inflate the score above the ambiguity threshold.
	if !sameShape {
		return lev
	}
	return (lev + jac) / 2
}

// nonDistinctiveTokens are articles, prepositions and honorifics that do not
// distinguish one entity name from another.
var nonDistinctiveTokens = map[string]bool{
	"el": true, "la": true, "los": true, "las": true, "un": true, "una": true,
	"unos": true, "unas": true, "de": true, "del": true, "al": true,
	"y": true, "e": true, "en": true, "a": true, "por": true, "para": true,
	"con": true, "sin": true, "que": true, "su": true, "sus": true,
	"lo": true, "le": true, "les": true, "se": true,
	"the": true, "of": true, "and": true, "an": true, "in": true,
	"on": true, "to": true, "for": true, "at": true, "by": true,
	"rey": true, "reina": true, "lord": true, "lady": true,
	"duque": true, "duke": true, "conde": true, "condesa": true,
	"barón": true, "baron": true, "sir": true, "dama": true,
}

// distinctiveTokens normalizes a name into lowercase alphanumeric tokens,
// dropping non-distinctive stopwords/titles and one-character tokens.
func distinctiveTokens(name string) []string {
	return filterTokens(name, true)
}

// rawTokens is the fallback when every token was filtered out.
func rawTokens(name string) []string {
	return filterTokens(name, false)
}

func filterTokens(name string, dropStopwords bool) []string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	fields := strings.Fields(b.String())
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if len([]rune(field)) < 2 {
			continue
		}
		if dropStopwords && nonDistinctiveTokens[field] {
			continue
		}
		out = append(out, field)
	}
	return out
}

func tokenJaccardSets(tokensA, tokensB []string) float64 {
	if len(tokensA) == 0 && len(tokensB) == 0 {
		return 1.0
	}
	setA := make(map[string]bool, len(tokensA))
	for _, tok := range tokensA {
		setA[tok] = true
	}
	setB := make(map[string]bool, len(tokensB))
	for _, tok := range tokensB {
		setB[tok] = true
	}
	intersection := 0
	for tok := range setA {
		if setB[tok] {
			intersection++
		}
	}
	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 0.0
	}
	return float64(intersection) / float64(union)
}

func (r *EntityResolver) chooseCanonical(cluster []string) string {
	// Prefer the longest name (most specific) or the one that appears first alphabetically as tie-breaker.
	canonical := cluster[0]
	for _, name := range cluster[1:] {
		if len(name) > len(canonical) || (len(name) == len(canonical) && name < canonical) {
			canonical = name
		}
	}
	return canonical
}

func (r *EntityResolver) clusterLocations(cluster []string, files []CampaignFile) []string {
	var locs []string
	for _, f := range files {
		lower := strings.ToLower(f.Content)
		for _, name := range cluster {
			if strings.Contains(lower, strings.ToLower(name)) {
				locs = append(locs, f.RelPath)
				break
			}
		}
	}
	return locs
}

func (r *EntityResolver) deduplicateStrings(slice *[]string) {
	seen := make(map[string]bool)
	var out []string
	for _, s := range *slice {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	*slice = out
}

func cleanName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) < 3 {
		return ""
	}
	// Drop trailing punctuation / markdown.
	name = strings.TrimRight(name, ":#*-_")
	if len(name) < 3 {
		return ""
	}
	return name
}

func sanitizeID(s string) string {
	re := regexp.MustCompile(`[^a-zA-Z0-9]+`)
	return strings.ToLower(re.ReplaceAllString(s, "-"))
}

func levenshteinRatio(a, b string) float64 {
	aRunes := []rune(strings.ToLower(a))
	bRunes := []rune(strings.ToLower(b))
	if len(aRunes) == 0 && len(bRunes) == 0 {
		return 1.0
	}
	dist := levenshteinDistance(aRunes, bRunes)
	maxLen := len(aRunes)
	if len(bRunes) > maxLen {
		maxLen = len(bRunes)
	}
	if maxLen == 0 {
		return 1.0
	}
	return 1.0 - float64(dist)/float64(maxLen)
}

func levenshteinDistance(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	if len(b) == 0 {
		return len(a)
	}
	prev := make([]int, len(b)+1)
	curr := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			curr[j] = min(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func min(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}
