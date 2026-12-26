package services

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
)

// ExpressionService provides narrative expression helpers: scene framing, NPC
// briefs, anti-repetition checks, spotlight rotation and beat plans.
type ExpressionService struct {
	lore    *LoreService
	profile *ProfileService
	store   *play.Store
	chars   repository.CharacterRepository
}

// NewExpressionService creates the service.
func NewExpressionService(lore *LoreService, profile *ProfileService, store *play.Store, chars repository.CharacterRepository) *ExpressionService {
	return &ExpressionService{lore: lore, profile: profile, store: store, chars: chars}
}

func hashSeed(parts ...string) uint32 {
	h := fnv.New32a()
	for _, p := range parts {
		_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(p))))
		_, _ = h.Write([]byte{'|'})
	}
	return h.Sum32()
}

func pickByIndex(list []string, seed uint32, offset int) string {
	if len(list) == 0 {
		return ""
	}
	return list[int(seed+uint32(offset))%len(list)]
}

func pickDistinct(list []string, seed uint32, count int) []string {
	if count > len(list) {
		count = len(list)
	}
	out := make([]string, 0, count)
	used := map[int]bool{}
	for i := 0; len(out) < count && i < len(list)*2; i++ {
		idx := int(seed+uint32(i*7)) % len(list)
		if used[idx] {
			continue
		}
		used[idx] = true
		out = append(out, list[idx])
	}
	return out
}

// SceneFrameOptions customizes the scene frame.
type SceneFrameOptions struct {
	Location string
	Time     string
	Lighting string
	Goal     string
	Tags     []string
}

var (
	sceneSounds = []string{
		"distant chanting", "a loose shutter tapping in the wind", "water dripping somewhere close",
		"boots on stone far away", "the low hum of old machinery", "a dog barking three streets over",
		"wind hissing through narrow cracks", "crackling embers", "a bell tolling once",
	}
	sceneSmells = []string{
		"wet stone and old rope", "smoke and rendered fat", "sour ale and damp hay",
		"incense burned long ago", "sea salt and rust", "mold, dust and candle wax",
		"pine resin and cold mud", "ink, leather and parchment", "ozone after lightning",
	}
	sceneTextures = []string{
		"slick flagstones", "grit that crunches underfoot", "a chill that seeps through cloth",
		"warm air thick with dust", "rough timbers", "moss giving way under your boots",
		"frayed rope and splintered wood", "smooth polished stone",
	}
	sceneDetails = []string{
		"a faded chalk mark half-erased on the wall", "a single overturned stool",
		"cracks in the ceiling that seem to spread", "a torn banner with an unfamiliar sigil",
		"a puddle mirroring distant light", "a door hanging ajar on one hinge",
		"scratched tally marks cut into the frame", "a forgotten candle burned to a stub",
	}
	sceneExits = []string{
		"a narrow archway to the north", "a heavy iron door at the far end",
		"a stairwell descending into darkness", "a service passage behind a curtain",
		"a broken window overlooking the courtyard", "a side corridor that bends out of sight",
	}
)

// SceneFrame builds a consistent sensory frame for the current scene.
func (s *ExpressionService) SceneFrame(campaign string, opts SceneFrameOptions) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	location := strings.TrimSpace(opts.Location)
	if location == "" {
		location = st.Scene.Location
	}
	if location == "" {
		location = "the current location"
	}
	timeOfDay := strings.TrimSpace(opts.Time)
	if timeOfDay == "" {
		timeOfDay = st.Scene.Time
	}
	if timeOfDay == "" {
		timeOfDay = "dusk"
	}
	lighting := strings.TrimSpace(opts.Lighting)
	if lighting == "" {
		lighting = st.Scene.Lighting
	}
	if lighting == "" {
		lighting = "low, shifting light"
	}
	goal := strings.TrimSpace(opts.Goal)
	if goal == "" {
		goal = st.Scene.Goal
	}
	seed := hashSeed(campaign, location, timeOfDay)
	canonNote := ""
	if s.lore != nil {
		if found, err := s.lore.Lookup(campaign, location, 3); err == nil {
			if results, ok := found["results"].([]LookupResult); ok && len(results) > 0 {
				canonNote = results[0].Text
			}
		}
	}
	sounds := pickDistinct(sceneSounds, seed, 2)
	smells := pickDistinct(sceneSmells, seed, 1)
	textures := pickDistinct(sceneTextures, seed, 1)
	details := pickDistinct(sceneDetails, seed, 2)
	exits := pickDistinct(sceneExits, seed, 2)
	frame := fmt.Sprintf("%s at %s. %s. Sounds: %s. Smells: %s. %s. You notice %s.",
		titleCase(location), timeOfDay, titleCase(lighting), strings.Join(sounds, "; "),
		strings.Join(smells, "; "), titleCase(strings.Join(textures, ", ")), strings.Join(details, ", and "))
	return map[string]any{
		"campaign": campaign, "location": location, "time": timeOfDay, "lighting": lighting,
		"goal": goal, "tags": append(append([]string(nil), opts.Tags...), st.Scene.Tags...),
		"sounds": sounds, "smells": smells, "textures": textures, "details": details, "exits": exits,
		"canon_note": canonNote, "frame": frame,
	}, nil
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	words := strings.Split(s, " ")
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

var (
	npcVoices = []string{"low and deliberate", "quick and bright", "raspy and dry", "smooth and measured", "soft, almost a whisper", "booming and theatrical"}
	npcTics   = []string{"taps a ring against the table", "avoids eye contact when lying", "repeats your last word", "laughs a beat too late", "touches a pendant when nervous", "leans forward to make a point"}
	npcTells  = []string{"fidgets with a sleeve", "glances at the nearest exit", "wets their lips before answering", "crosses their arms", "speaks faster when cornered"}
)

// NpcBrief returns a compact NPC roleplay brief. In player view the secret,
// motivation and DM-only notes are omitted.
func (s *ExpressionService) NpcBrief(campaign, npc string, player bool) (map[string]any, error) {
	if npc == "" {
		return nil, fmt.Errorf("npc is required")
	}
	data, err := s.lore.NpcGet(campaign, npc)
	if err != nil {
		return nil, err
	}
	name := npc
	if v, ok := data["name"].(string); ok && v != "" {
		name = v
	}
	seed := hashSeed(campaign, name)
	voice := map[string]any{
		"register": pickByIndex(npcVoices, seed, 0),
		"tic":      pickByIndex(npcTics, seed, 1),
		"tell":     pickByIndex(npcTells, seed, 2),
	}
	attitude := "neutral"
	if rels, ok := data["relationships"].([]domain.Relationship); ok && len(rels) > 0 {
		sum := 0
		for _, r := range rels {
			sum += r.Strength
		}
		avg := float64(sum) / float64(len(rels))
		switch {
		case avg >= 6:
			attitude = "devoted"
		case avg >= 3:
			attitude = "warm"
		case avg >= 1:
			attitude = "friendly"
		case avg <= -6:
			attitude = "hostile"
		case avg <= -3:
			attitude = "hostile"
		case avg < -1:
			attitude = "wary"
		}
	}
	brief := map[string]any{
		"campaign": campaign, "npc_id": data["npc_id"], "name": name,
		"state": data["state"], "described_as": data["state"],
		"found": data["found"], "voice": voice, "attitude": attitude,
		"tells": pickDistinct(npcTells, seed, 2),
	}
	if !player {
		brief["secret"] = data["secret"]
		brief["relationships"] = data["relationships"]
		brief["recent_events"] = data["recent_events"]
		brief["state"] = data["state"]
	} else {
		brief["relationships"] = data["relationships"]
	}
	return brief, nil
}

// PartyVoiceOptions customizes the companion voice/proposal brief.
type PartyVoiceOptions struct {
	Focus  string   // player PC to exclude from companion proposals (defaults to live state focus)
	Names  []string // optional explicit companion names (overrides the active-party heuristic)
	NPCs   []string // optional allied NPC names/ids to include via npc_brief
	Player bool     // player-safe view (hides DM-only secrets)
}

// PartyVoice returns the voice cards and in-character proposal seeds for the
// DM-run companions of the party (all characters except the player's focused
// PC), plus optional allied NPC briefs. It never decides for the player's PC.
func (s *ExpressionService) PartyVoice(campaign string, opts PartyVoiceOptions) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	focus := strings.TrimSpace(opts.Focus)
	var scene map[string]any
	gameMode := ""
	combatActive := false
	if s.store != nil {
		if live, err := s.store.LoadState(campaign); err == nil && live != nil {
			if focus == "" {
				focus = live.Focus
			}
			scene = map[string]any{
				"location": live.Scene.Location, "time": live.Scene.Time,
				"lighting": live.Scene.Lighting, "goal": live.Scene.Goal,
			}
			gameMode = live.GameMode
			combatActive = live.Combat != nil && live.Combat.Active
		}
	}
	if scene == nil {
		scene = map[string]any{}
	}
	res := map[string]any{
		"campaign": campaign, "focus": focus, "scene": scene,
		"game_mode": gameMode, "combat_active": combatActive,
		"usage": "Have companions speak in first person with their own voice. " +
			"In every scene at least one companion gives a concrete in-character proposal. " +
			"Never decide or speak for the player's PC; the player chooses for their character.",
	}
	companions := []map[string]any{}
	if s.chars != nil {
		chars, err := s.chars.List(campaign)
		if err == nil {
			sort.Slice(chars, func(i, j int) bool { return chars[i].Name < chars[j].Name })
			// Prefer the active party: when the campaign has characters with XP,
			// only those are treated as active companions unless explicit names
			// are passed. Campaigns without XP data (fresh tables) include all
			// alive non-focus characters.
			useXPFilter := len(opts.Names) == 0
			if useXPFilter {
				hasXP := false
				for i := range chars {
					if chars[i].XP > 0 {
						hasXP = true
						break
					}
				}
				useXPFilter = hasXP
			}
			sceneGoal, _ := scene["goal"].(string)
			for i := range chars {
				ch := &chars[i]
				if strings.EqualFold(ch.Name, focus) || strings.EqualFold(ch.ID, focus) {
					continue
				}
				if len(opts.Names) > 0 && !nameInList(ch.Name, ch.ID, opts.Names) {
					continue
				}
				if useXPFilter && ch.XP <= 0 {
					continue
				}
				if strings.EqualFold(ch.Status, "dead") || strings.EqualFold(ch.Status, "retired") {
					continue
				}
				conds := make([]string, 0, len(ch.Conditions))
				for _, cond := range ch.Conditions {
					conds = append(conds, cond.Name)
				}
				voice := map[string]any{
					"name": ch.Name, "race": ch.Race, "class": ch.Class, "level": ch.Level,
					"subclass": ch.Subclass, "status": ch.Status,
					"hp_current": ch.HP.Current, "hp_max": ch.HP.Maximum, "ac": ch.AC,
					"conditions": conds, "inspiration": ch.Inspiration,
					"traits": ch.Personality.Traits, "ideals": ch.Personality.Ideals,
					"bonds": ch.Personality.Bonds, "flaws": ch.Personality.Flaws,
					"backstory":     ch.Personality.Backstory,
					"goals":         ch.Goals,
					"hooks":         ch.BackstoryHooks,
					"relationships": ch.Relationships,
				}
				if !opts.Player && len(ch.Secrets) > 0 {
					voice["secrets"] = ch.Secrets
				}
				registerParts := append([]string{}, ch.Personality.Traits...)
				if ch.Personality.Ideals != nil {
					registerParts = append(registerParts, ch.Personality.Ideals...)
				}
				voice["register_hint"] = fmt.Sprintf("%s %s level %d — speak in first person; express: %s",
					ch.Race, ch.Class, ch.Level, strings.Join(registerParts, ", "))
				companions = append(companions, map[string]any{
					"voice":          voice,
					"proposal_seeds": companionProposalSeeds(ch, sceneGoal, combatActive),
				})
			}
		}
	}
	res["companions"] = companions
	res["companion_count"] = len(companions)
	if len(companions) == 0 {
		res["note"] = "No DM-run companions found (the focus PC is excluded). Use npc_brief for NPC allies."
	}
	if len(opts.NPCs) > 0 {
		npcs := make([]map[string]any, 0, len(opts.NPCs))
		for _, name := range opts.NPCs {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			brief, err := s.NpcBrief(campaign, name, opts.Player)
			if err != nil {
				npcs = append(npcs, map[string]any{"npc": name, "error": err.Error()})
				continue
			}
			npcs = append(npcs, map[string]any{"npc": name, "brief": brief})
		}
		res["npcs"] = npcs
	}
	return res, nil
}

// nameInList reports whether name or id matches any candidate (case-insensitive).
func nameInList(name, id string, list []string) bool {
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.EqualFold(item, name) || strings.EqualFold(item, id) {
			return true
		}
	}
	return false
}

// companionProposalSeeds builds deterministic, language-neutral cues the DM
// can turn into in-character proposals for a companion.
func companionProposalSeeds(ch *domain.Character, sceneGoal string, combatActive bool) []string {
	seeds := []string{}
	if len(ch.Goals) > 0 {
		seeds = append(seeds, fmt.Sprintf("Propose a concrete step toward their goal: %s", ch.Goals[0]))
	}
	if len(ch.BackstoryHooks) > 0 {
		seeds = append(seeds, fmt.Sprintf("Offer a plan that draws on their background hook: %s", ch.BackstoryHooks[0]))
	}
	if gl := strings.TrimSpace(sceneGoal); gl != "" {
		seeds = append(seeds, fmt.Sprintf("React to the current scene goal in character: %s", gl))
	}
	if combatActive {
		seeds = append(seeds, "In combat: call out a short tactic grounded in their class features and the combat_brief options")
	} else if len(ch.Personality.Traits) > 0 {
		seeds = append(seeds, fmt.Sprintf("Show their personality (%s) and disagree or agree with the party's plan", strings.Join(ch.Personality.Traits, ", ")))
	}
	if len(seeds) == 0 {
		seeds = append(seeds, "Speak up with an in-character observation and a concrete suggestion for the current scene")
	}
	return seeds
}

// CheckRepetition compares text against recent narration (and profile banned
// phrases) to avoid repeating phrasing across scenes.
func (s *ExpressionService) CheckRepetition(campaign, text string, record bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("text is required")
	}
	mine := shingles(text, 4)
	bannedHits := []string{}
	if s.profile != nil {
		if p, err := s.profile.Get(campaign); err == nil {
			lower := strings.ToLower(text)
			for _, b := range p.BannedPhrases {
				if b != "" && strings.Contains(lower, strings.ToLower(b)) {
					bannedHits = append(bannedHits, b)
				}
			}
		}
	}
	type match struct {
		EventID string  `json:"event_id"`
		Text    string  `json:"text"`
		Score   float64 `json:"similarity"`
		Shared  int     `json:"shared_shingles"`
		Event   string  `json:"kind,omitempty"`
	}
	matches := []match{}
	if s.store != nil {
		events, err := s.store.QueryEvents(campaign, play.EventFilter{Kind: "narration", Limit: 80})
		if err == nil {
			for _, ev := range events {
				other := shingles(ev.Text, 4)
				shared := 0
				for k := range mine {
					if other[k] {
						shared++
					}
				}
				if shared == 0 {
					continue
				}
				denom := len(mine) + len(other) - shared
				if denom < 1 {
					denom = 1
				}
				score := float64(shared) / float64(denom)
				if shared >= 3 || score >= 0.35 {
					matches = append(matches, match{EventID: ev.ID, Text: ev.Text, Score: score, Shared: shared, Event: ev.Kind})
				}
			}
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	if len(matches) > 5 {
		matches = matches[:5]
	}
	if record && s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "narration", Text: text, Visibility: play.VisibilityPlayer})
	}
	return map[string]any{
		"campaign": campaign, "shingle_count": len(mine), "matches": matches,
		"banned_phrase_hits": bannedHits, "repeated": len(matches) > 0 || len(bannedHits) > 0,
		"recorded": record,
	}, nil
}

func shingles(text string, n int) map[string]bool {
	words := strings.Fields(strings.ToLower(strings.NewReplacer(
		".", " ", ",", " ", ";", " ", ":", " ", "!", " ", "?", " ", "\n", " ",
	).Replace(text)))
	out := map[string]bool{}
	if len(words) < n {
		if len(words) > 0 {
			out[strings.Join(words, " ")] = true
		}
		return out
	}
	for i := 0; i+n <= len(words); i++ {
		out[strings.Join(words[i:i+n], " ")] = true
	}
	return out
}

// SpotlightNext suggests which PC should get the next spotlight, rotating by
// least recent spotlight event in the journal.
func (s *ExpressionService) SpotlightNext(campaign string, names []string, record bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if len(names) == 0 && s.chars != nil {
		chars, err := s.chars.List(campaign)
		if err == nil {
			for _, c := range chars {
				names = append(names, c.Name)
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no party members found")
	}
	sort.Strings(names)
	lastSeen := map[string]int64{}
	if s.store != nil {
		if events, err := s.store.QueryEvents(campaign, play.EventFilter{Kind: "spotlight", Limit: 200}); err == nil {
			for _, ev := range events {
				for _, n := range names {
					if strings.EqualFold(ev.Actor, n) {
						lastSeen[strings.ToLower(n)] = ev.Seq
					}
				}
			}
		}
	}
	chosen := names[0]
	chosenSeq := int64(1<<62 - 1)
	for _, n := range names {
		seq := lastSeen[strings.ToLower(n)]
		if seq < chosenSeq {
			chosen = n
			chosenSeq = seq
		}
	}
	if record && s.store != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "spotlight", Actor: chosen, Text: "Spotlight: " + chosen})
	}
	rotation := make([]map[string]any, 0, len(names))
	for _, n := range names {
		rotation = append(rotation, map[string]any{"name": n, "last_seq": lastSeen[strings.ToLower(n)]})
	}
	return map[string]any{"campaign": campaign, "suggestion": chosen, "rotation": rotation}, nil
}

// SessionBeatPlan returns (and optionally persists) a beat skeleton for the
// session.
func (s *ExpressionService) SessionBeatPlan(campaign string, beats []string, record bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if len(beats) == 0 {
		beats = []string{
			"opener: ground the party in the current scene and restate the stakes",
			"exploration: one discovery that advances the goal",
			"social: one NPC interaction that tests a relationship",
			"complication: a twist, clock tick or cost",
			"climax: the decisive choice or confrontation",
			"cliffhanger: end on a question, threat or open door",
		}
	}
	if record && s.store != nil {
		data := map[string]any{}
		list := make([]any, 0, len(beats))
		for _, b := range beats {
			list = append(list, b)
		}
		data["beats"] = list
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "beat_plan", Text: "Session beat plan", Data: data, Visibility: play.VisibilityDM})
	}
	return map[string]any{"campaign": campaign, "beats": beats, "recorded": record}, nil
}
