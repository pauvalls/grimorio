package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/pauvalls/grimorio/internal/monster/rules"
	"github.com/pauvalls/grimorio/internal/monster/rules/parser"
	"github.com/pauvalls/grimorio/internal/play"
)

// MonsterEntry is one parsed creature available to combat and lookups.
type MonsterEntry struct {
	Name       string         `json:"name"`
	Source     string         `json:"source,omitempty"`
	CR         float64        `json:"cr"`
	XP         int            `json:"xp"`
	AC         int            `json:"ac"`
	HP         int            `json:"hp"`
	Size       string         `json:"size,omitempty"`
	Type       string         `json:"type,omitempty"`
	Monster    *rules.Monster `json:"-"`
	Markdown   string         `json:"-"`
	Normalized string         `json:"-"`
}

type libraryEntry = MonsterEntry

// MonsterLibrary loads monster stat blocks from campaign bestiaries, campaign
// monsters/*.json files and optional external markdown libraries.
type MonsterLibrary struct {
	campaignsDir string
	extraPaths   []string
	mu           sync.Mutex
	cache        map[string][]libraryEntry
}

// NewMonsterLibrary creates a library rooted at the campaigns directory.
// When campaignsDir is empty it defaults to $HOME/campaigns.
func NewMonsterLibrary(campaignsDir string) *MonsterLibrary {
	if strings.TrimSpace(campaignsDir) == "" {
		home, _ := os.UserHomeDir()
		if home == "" {
			home = os.Getenv("HOME")
		}
		campaignsDir = filepath.Join(home, "campaigns")
	}
	return &MonsterLibrary{campaignsDir: campaignsDir, cache: map[string][]libraryEntry{}}
}

// WithExtraPaths adds external markdown files or directories to scan.
func (l *MonsterLibrary) WithExtraPaths(paths ...string) *MonsterLibrary {
	if l == nil {
		return l
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p != "" {
			l.extraPaths = append(l.extraPaths, p)
		}
	}
	l.cache = map[string][]libraryEntry{}
	return l
}

func (l *MonsterLibrary) extraSourcePaths() []string {
	paths := append([]string(nil), l.extraPaths...)
	if env := strings.TrimSpace(os.Getenv("GRIMORIO_MONSTER_LIBRARY")); env != "" {
		for _, p := range filepath.SplitList(env) {
			p = strings.TrimSpace(p)
			if p != "" {
				paths = append(paths, p)
			}
		}
	}
	return paths
}

// Load returns all monsters available for the campaign (bestiary, JSON
// monsters, then external library). Results are cached per source set.
func (l *MonsterLibrary) Load(campaign string) []MonsterEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	extra := l.extraSourcePaths()
	cacheKey := campaign + "\x00" + strings.Join(extra, "\x01")
	if entries, ok := l.cache[cacheKey]; ok {
		out := make([]MonsterEntry, len(entries))
		copy(out, entries)
		return out
	}
	seen := map[string]bool{}
	var entries []libraryEntry
	addEntry := func(e MonsterEntry) {
		key := normalizeMonsterName(e.Name)
		if key == "" || seen[key] {
			return
		}
		e.Normalized = key
		seen[key] = true
		entries = append(entries, e)
	}
	if campaign != "" {
		bestiaryPath := filepath.Join(l.campaignsDir, campaign, "bestiary", "bestiary.md")
		if data, err := os.ReadFile(bestiaryPath); err == nil {
			for _, m := range parseMonsterMarkdown(string(data), "bestiary") {
				addEntry(m)
			}
		}
		monstersDir := filepath.Join(l.campaignsDir, campaign, "monsters")
		if files, err := filepath.Glob(filepath.Join(monstersDir, "*.json")); err == nil {
			sort.Strings(files)
			for _, f := range files {
				if e, ok := loadMonsterJSON(f); ok {
					addEntry(e)
				}
			}
		}
	}
	for _, p := range extra {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.IsDir() {
			files, err := filepath.Glob(filepath.Join(p, "*.md"))
			if err != nil {
				continue
			}
			sort.Strings(files)
			for _, f := range files {
				if data, rerr := os.ReadFile(f); rerr == nil {
					source := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
					for _, m := range parseMonsterMarkdown(string(data), source) {
						addEntry(m)
					}
				}
			}
			continue
		}
		if data, rerr := os.ReadFile(p); rerr == nil {
			source := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			for _, m := range parseMonsterMarkdown(string(data), source) {
				addEntry(m)
			}
		}
	}
	l.cache[cacheKey] = entries
	out := make([]MonsterEntry, len(entries))
	copy(out, entries)
	return out
}

var (
	monsterStatBlockMarker = regexp.MustCompile(`(?i)\*\*\s*(?:Armor Class|Class\s*de\s*Armadura|Hit Points|Puntos\s*de\s*Golpe|Speed|Velocidad|Senses|Sentidos|Languages|Idiomas|Challenge|Desafío|CR)\s*\*\*`)
	attackBonusRE          = regexp.MustCompile(`(?i)([+-]\d+)\s+to\s+hit`)
	damageExprRE           = regexp.MustCompile(`(\d+d\d+(?:\s*[+-]\s*\d+)?)`)
	damageTypeRE           = regexp.MustCompile(`(?i)\b(acid|bludgeoning|cold|fire|force|lightning|necrotic|piercing|poison|psychic|radiant|slashing|thunder)\b`)
)

// splitStatBlocks splits markdown into "## Name" blocks that look like stat blocks.
func splitStatBlocks(content string) []string {
	lines := strings.Split(content, "\n")
	var blocks []string
	current := strings.Builder{}
	flush := func() {
		stripped := strings.TrimSpace(current.String())
		current.Reset()
		if stripped == "" {
			return
		}
		lower := strings.ToLower(stripped)
		if strings.Contains(lower, "índice de criaturas") || strings.Contains(lower, "indice de criaturas") {
			return
		}
		if !monsterStatBlockMarker.MatchString(stripped) {
			return
		}
		blocks = append(blocks, stripped)
	}
	for _, raw := range lines {
		t := strings.TrimSpace(raw)
		if strings.HasPrefix(t, "## ") && !strings.HasPrefix(t, "### ") {
			flush()
			current.WriteString(raw)
			current.WriteString("\n")
			continue
		}
		if strings.HasPrefix(t, "# ") && !strings.HasPrefix(t, "## ") {
			continue
		}
		current.WriteString(raw)
		current.WriteString("\n")
	}
	flush()
	return blocks
}

func parseMonsterMarkdown(content, source string) []MonsterEntry {
	var out []MonsterEntry
	for _, block := range splitStatBlocks(content) {
		m, err := parser.ParseStatBlock(block)
		if err != nil || m == nil {
			continue
		}
		if m.AC <= 0 && m.HP <= 0 {
			continue
		}
		xp := m.XP
		if xp <= 0 && m.CR > 0 {
			xp = crXP(m.CR)
		}
		out = append(out, MonsterEntry{
			Name: strings.TrimSpace(m.Name), Source: source,
			CR: m.CR, XP: xp, AC: m.AC, HP: m.HP,
			Size: string(m.Size), Type: string(m.Type),
			Monster: m, Markdown: block,
		})
	}
	return out
}

func loadMonsterJSON(path string) (MonsterEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return MonsterEntry{}, false
	}
	var raw struct {
		Name  string `json:"name"`
		CR    any    `json:"cr"`
		Type  string `json:"type"`
		Size  string `json:"size"`
		XP    int    `json:"xp"`
		AC    int    `json:"ac"`
		HP    int    `json:"hp"`
		Stats struct {
			HP int `json:"hp"`
			AC int `json:"ac"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return MonsterEntry{}, false
	}
	hp := raw.HP
	if hp <= 0 {
		hp = raw.Stats.HP
	}
	ac := raw.AC
	if ac <= 0 {
		ac = raw.Stats.AC
	}
	if hp <= 0 || ac <= 0 {
		return MonsterEntry{}, false
	}
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		name = strings.ReplaceAll(base, "-", " ")
	}
	cr := 0.0
	switch v := raw.CR.(type) {
	case float64:
		cr = v
	case string:
		if strings.TrimSpace(v) != "" {
			if parsed, perr := rules.ParseCR(strings.TrimSpace(v)); perr == nil {
				cr = parsed
			} else if f, ferr := strconv.ParseFloat(strings.TrimSpace(v), 64); ferr == nil {
				cr = f
			}
		}
	}
	xp := raw.XP
	if xp <= 0 && cr > 0 {
		xp = crXP(cr)
	}
	return MonsterEntry{
		Name: name, Source: "monsters-json", CR: cr, XP: xp, AC: ac, HP: hp,
		Size: raw.Size, Type: raw.Type,
	}, true
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n", "ç", "c",
)

func normalizeMonsterName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = accentReplacer.Replace(s)
	s = strings.NewReplacer("-", " ", "_", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// Find looks up a monster by normalized exact name.
func (l *MonsterLibrary) Find(campaign, name string) (MonsterEntry, bool) {
	target := normalizeMonsterName(name)
	if target == "" {
		return MonsterEntry{}, false
	}
	for _, e := range l.Load(campaign) {
		if e.Normalized == "" {
			e.Normalized = normalizeMonsterName(e.Name)
		}
		if e.Normalized == target {
			return e, true
		}
	}
	return MonsterEntry{}, false
}

// Search returns monsters matching query (exact, prefix, then substring).
// An empty query lists all entries.
func (l *MonsterLibrary) Search(campaign, query string, limit int) []MonsterEntry {
	entries := l.Load(campaign)
	q := normalizeMonsterName(query)
	type scored struct {
		entry MonsterEntry
		rank  int
	}
	var matches []scored
	for _, e := range entries {
		norm := e.Normalized
		if norm == "" {
			norm = normalizeMonsterName(e.Name)
			e.Normalized = norm
		}
		if q == "" {
			matches = append(matches, scored{entry: e, rank: 0})
			continue
		}
		switch {
		case norm == q:
			matches = append(matches, scored{entry: e, rank: 0})
		case strings.HasPrefix(norm, q):
			matches = append(matches, scored{entry: e, rank: 1})
		case strings.Contains(norm, q):
			matches = append(matches, scored{entry: e, rank: 2})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].rank != matches[j].rank {
			return matches[i].rank < matches[j].rank
		}
		return strings.ToLower(matches[i].entry.Name) < strings.ToLower(matches[j].entry.Name)
	})
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]MonsterEntry, 0, len(matches))
	for _, m := range matches {
		out = append(out, m.entry)
	}
	return out
}

// Summary returns the compact JSON-friendly view of a monster.
func (e MonsterEntry) Summary() map[string]any {
	return map[string]any{
		"name": e.Name, "cr": e.CR, "xp": e.XP, "ac": e.AC, "hp": e.HP,
		"size": e.Size, "type": e.Type, "source": e.Source,
	}
}

// Detail returns the full JSON-friendly view including actions and traits.
func (e MonsterEntry) Detail() map[string]any {
	out := e.Summary()
	if e.Monster != nil {
		out["actions"] = combatActionsToMaps(ParseMonsterActions(e.Monster.Actions))
		out["traits"] = combatTraitsToMaps(ParseMonsterTraits(e.Monster.Traits))
		out["damage_resistances"] = damageTypesToStrings(e.Monster.DamageResistances)
		out["damage_immunities"] = damageTypesToStrings(e.Monster.DamageImmunities)
		out["damage_vulnerabilities"] = damageTypesToStrings(e.Monster.DamageVulnerabilities)
		out["speed"] = SpeedString(e.Monster)
		senses := append([]string(nil), e.Monster.Senses.Special...)
		if e.Monster.Senses.PassivePerception > 0 {
			senses = append(senses, fmt.Sprintf("passive Perception %d", e.Monster.Senses.PassivePerception))
		}
		out["senses"] = senses
		out["saves"] = append([]string(nil), e.Monster.Saves...)
	}
	if e.Markdown != "" {
		excerpt := e.Markdown
		if len(excerpt) > 1200 {
			excerpt = excerpt[:1200] + "..."
		}
		out["markdown_excerpt"] = excerpt
	}
	return out
}

func damageTypesToStrings(in []rules.DamageType) []string {
	out := make([]string, 0, len(in))
	for _, d := range in {
		out = append(out, strings.ToLower(string(d)))
	}
	return out
}

// ParseMonsterActions parses rules actions into combat actions with attack
// bonus, damage expression and damage type extracted from the prose.
func ParseMonsterActions(actions []rules.Action) []play.CombatAction {
	out := make([]play.CombatAction, 0, len(actions))
	for _, a := range actions {
		out = append(out, ParseMonsterAction(a))
	}
	return out
}

// ParseMonsterAction parses a single rules action.
func ParseMonsterAction(a rules.Action) play.CombatAction {
	desc := strings.ReplaceAll(a.Description, "−", "-")
	ca := play.CombatAction{Name: strings.TrimSpace(a.Name), Description: strings.TrimSpace(a.Description)}
	if m := attackBonusRE.FindStringSubmatch(desc); len(m) > 1 {
		if bonus, err := strconv.Atoi(m[1]); err == nil {
			ca.AttackBonus = bonus
		}
	}
	damageSource := desc
	if idx := strings.Index(strings.ToLower(desc), "hit:"); idx >= 0 {
		damageSource = desc[idx:]
	}
	if m := damageExprRE.FindStringSubmatch(damageSource); len(m) > 1 {
		ca.Damage = normalizeDamageExpr(m[1])
		if dm := damageTypeRE.FindStringSubmatch(damageSource); len(dm) > 1 {
			ca.DamageType = strings.ToLower(dm[1])
		}
	}
	if ca.DamageType == "" {
		if dm := damageTypeRE.FindStringSubmatch(desc); len(dm) > 1 {
			ca.DamageType = strings.ToLower(dm[1])
		}
	}
	return ca
}

func normalizeDamageExpr(expr string) string {
	replacer := strings.NewReplacer(" + ", "+", " - ", "-", " +", "+", "+ ", "+", " -", "-", "- ", "-")
	return strings.TrimSpace(replacer.Replace(expr))
}

// ParseMonsterTraits converts rules traits into combat traits.
func ParseMonsterTraits(traits []rules.Trait) []play.CombatTrait {
	out := make([]play.CombatTrait, 0, len(traits))
	for _, t := range traits {
		out = append(out, play.CombatTrait{Name: strings.TrimSpace(t.Name), Description: strings.TrimSpace(t.Description)})
	}
	return out
}

// SpeedString renders a monster's speed map deterministically, e.g. "40 ft."
// or "30 ft., fly 60 ft.".
func SpeedString(m *rules.Monster) string {
	if m == nil || len(m.Speed) == 0 {
		return ""
	}
	order := []rules.SpeedKind{rules.SpeedWalk, rules.SpeedFly, rules.SpeedSwim, rules.SpeedClimb, rules.SpeedBurrow}
	parts := make([]string, 0, len(m.Speed))
	for _, kind := range order {
		v, ok := m.Speed[kind]
		if !ok || v <= 0 {
			continue
		}
		if kind == rules.SpeedWalk {
			parts = append(parts, fmt.Sprintf("%d ft.", v))
		} else {
			parts = append(parts, fmt.Sprintf("%s %d ft.", kind, v))
		}
	}
	return strings.Join(parts, ", ")
}

func combatActionsToMaps(actions []play.CombatAction) []map[string]any {
	out := make([]map[string]any, 0, len(actions))
	for _, a := range actions {
		row := map[string]any{"name": a.Name, "description": a.Description}
		if a.AttackBonus != 0 {
			row["attack_bonus"] = a.AttackBonus
		}
		if a.Damage != "" {
			row["damage"] = a.Damage
		}
		if a.DamageType != "" {
			row["damage_type"] = a.DamageType
		}
		out = append(out, row)
	}
	return out
}

func combatTraitsToMaps(traits []play.CombatTrait) []map[string]any {
	out := make([]map[string]any, 0, len(traits))
	for _, t := range traits {
		out = append(out, map[string]any{"name": t.Name, "description": t.Description})
	}
	return out
}
