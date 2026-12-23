package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

// ContinuityService owns campaign threads, scene briefs and the
// scene_check anti-drift validator.
type ContinuityService struct {
	baseDir   string
	lore      *LoreService
	knowledge *KnowledgeService
	mu        sync.Mutex
}

// NewContinuityService creates the continuity service.
func NewContinuityService(baseDir string, lore *LoreService, knowledge ...*KnowledgeService) *ContinuityService {
	cs := &ContinuityService{baseDir: baseDir, lore: lore}
	if len(knowledge) > 0 {
		cs.knowledge = knowledge[0]
	}
	return cs
}

func (s *ContinuityService) threadsPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "campaign_threads.json")
}

func (s *ContinuityService) loadThreads(campaign string) (*domain.CampaignThreadState, error) {
	st := &domain.CampaignThreadState{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign, Threads: []domain.CampaignThread{}}
	data, err := os.ReadFile(s.threadsPath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("invalid campaign threads state: %w", err)
	}
	if st.SchemaVersion == "" {
		st.SchemaVersion = domain.SchemaVersionV2
	}
	if st.CampaignID == "" {
		st.CampaignID = campaign
	}
	if st.Threads == nil {
		st.Threads = []domain.CampaignThread{}
	}
	return st, nil
}

func (s *ContinuityService) saveThreads(st *domain.CampaignThreadState) error {
	st.Revision++
	st.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := s.threadsPath(st.CampaignID)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *ContinuityService) recordEvent(campaign, kind, text string, data map[string]any) {
	if s.lore == nil || s.lore.store == nil {
		return
	}
	_ = s.lore.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: kind, Text: text, Data: data, Visibility: play.VisibilityPlayer})
}

func (s *ContinuityService) recordMetric(campaign, phase, tool string, start time.Time, outcome string, issues int) {
	if s.baseDir == "" || campaign == "" {
		return
	}
	_ = NewMetricsService(s.baseDir).Record(RunMetric{
		Campaign: campaign, Phase: phase, Tool: tool,
		DurationMS: time.Since(start).Milliseconds(), Issues: issues, Outcome: outcome,
	})
}

func (s *ContinuityService) canonDoc(campaign string) *domain.CanonDocument {
	if s.lore == nil || s.lore.canonRepo == nil || !s.lore.canonRepo.Exists(campaign) {
		return nil
	}
	doc, err := s.lore.canonRepo.Load(campaign)
	if err != nil {
		return nil
	}
	return doc
}

func (s *ContinuityService) narrativeState(campaign string) *domain.NarrativeState {
	if s.lore == nil || s.lore.stateService == nil {
		return nil
	}
	st, err := s.lore.loadOrInitState(campaign)
	if err != nil {
		return nil
	}
	return st
}

func (s *ContinuityService) liveState(campaign string) *play.LiveState {
	if s.lore == nil || s.lore.store == nil {
		return nil
	}
	st, err := s.lore.store.LoadState(campaign)
	if err != nil || st == nil {
		return &play.LiveState{}
	}
	return st
}

func nextThreadID(st *domain.CampaignThreadState, title string) string {
	prefix := "thread-" + sanitizeKnowledgeID(title) + "-"
	existing := map[string]bool{}
	maxN := 0
	for _, t := range st.Threads {
		existing[t.ID] = true
		if strings.HasPrefix(t.ID, prefix) {
			var n int
			if _, err := fmt.Sscanf(strings.TrimPrefix(t.ID, prefix), "%d", &n); err == nil && n > maxN {
				maxN = n
			}
		}
	}
	for n := maxN + 1; ; n++ {
		id := fmt.Sprintf("%s%02d", prefix, n)
		if !existing[id] {
			return id
		}
	}
}

// ThreadCreate creates and persists a campaign thread.
func (s *ContinuityService) ThreadCreate(campaign string, thread domain.CampaignThread) (*domain.CampaignThread, error) {
	if strings.TrimSpace(campaign) == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadThreads(campaign)
	if err != nil {
		return nil, err
	}
	thread.CampaignID = campaign
	thread.Title = strings.TrimSpace(thread.Title)
	if thread.ID == "" {
		thread.ID = nextThreadID(st, thread.Title)
	}
	domain.NormalizeCampaignThread(&thread)
	if err := thread.Validate(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if thread.CreatedAt.IsZero() {
		thread.CreatedAt = now
	}
	thread.UpdatedAt = now
	st.Threads = append(st.Threads, thread)
	if err := s.saveThreads(st); err != nil {
		return nil, err
	}
	s.recordEvent(campaign, "thread_create", fmt.Sprintf("Thread created: %s (%s)", thread.Title, thread.Kind), map[string]any{"thread_id": thread.ID, "kind": thread.Kind})
	out := thread
	return &out, nil
}

// ThreadUpdate is a partial thread update.
type ThreadUpdate struct {
	Title         string
	Kind          string
	Status        string
	Stakes        string
	NextPressure  string
	Topics        []string
	RelatedQuests []string
	RelatedNPCs   []string
	Faction       string
	Active        *bool
}

// ThreadUpdate updates a thread by id.
func (s *ContinuityService) ThreadUpdate(campaign, id string, upd ThreadUpdate) (*domain.CampaignThread, error) {
	if strings.TrimSpace(campaign) == "" || id == "" {
		return nil, fmt.Errorf("campaign and id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadThreads(campaign)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range st.Threads {
		if strings.EqualFold(st.Threads[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("thread %q not found", id)
	}
	t := &st.Threads[idx]
	if upd.Title != "" {
		t.Title = upd.Title
	}
	if upd.Kind != "" {
		t.Kind = upd.Kind
	}
	if upd.Status != "" {
		t.Status = domain.CampaignThreadStatus(upd.Status)
	}
	if upd.Stakes != "" {
		t.Stakes = upd.Stakes
	}
	if upd.NextPressure != "" {
		t.NextPressure = upd.NextPressure
	}
	if upd.Topics != nil {
		t.Topics = upd.Topics
	}
	if upd.RelatedQuests != nil {
		t.RelatedQuests = upd.RelatedQuests
	}
	if upd.RelatedNPCs != nil {
		t.RelatedNPCs = upd.RelatedNPCs
	}
	if upd.Faction != "" {
		t.Faction = upd.Faction
	}
	if upd.Active != nil {
		t.Active = *upd.Active
		if !*upd.Active && t.Status == domain.ThreadStatusOpen {
			t.Status = domain.ThreadStatusResolved
		}
	}
	domain.NormalizeCampaignThread(t)
	if err := t.Validate(); err != nil {
		return nil, err
	}
	t.UpdatedAt = time.Now().UTC()
	if err := s.saveThreads(st); err != nil {
		return nil, err
	}
	s.recordEvent(campaign, "thread_update", fmt.Sprintf("Thread updated: %s (%s)", t.Title, t.Status), map[string]any{"thread_id": t.ID, "status": string(t.Status)})
	out := *t
	return &out, nil
}

// ThreadTick advances a thread, increments tick count and records a note.
func (s *ContinuityService) ThreadTick(campaign, id, note string) (*domain.CampaignThread, error) {
	if strings.TrimSpace(campaign) == "" || id == "" {
		return nil, fmt.Errorf("campaign and id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadThreads(campaign)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range st.Threads {
		if strings.EqualFold(st.Threads[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("thread %q not found", id)
	}
	t := &st.Threads[idx]
	if t.Status == domain.ThreadStatusOpen {
		t.Status = domain.ThreadStatusTicking
		t.Active = true
	}
	t.TickCount++
	if strings.TrimSpace(note) != "" {
		t.NextPressure = strings.TrimSpace(note)
	}
	t.UpdatedAt = time.Now().UTC()
	if err := s.saveThreads(st); err != nil {
		return nil, err
	}
	s.recordEvent(campaign, "thread_tick", fmt.Sprintf("Thread ticked: %s (#%d)", t.Title, t.TickCount), map[string]any{"thread_id": t.ID, "tick": t.TickCount, "note": note})
	out := *t
	return &out, nil
}

// ThreadGet returns one thread by id.
func (s *ContinuityService) ThreadGet(campaign, id string) (*domain.CampaignThread, error) {
	st, err := s.loadThreads(campaign)
	if err != nil {
		return nil, err
	}
	for i := range st.Threads {
		if strings.EqualFold(st.Threads[i].ID, id) {
			out := st.Threads[i]
			return &out, nil
		}
	}
	return nil, fmt.Errorf("thread %q not found", id)
}

// ThreadList returns threads filtered by status and/or active flag.
func (s *ContinuityService) ThreadList(campaign, statusFilter string, activeOnly bool) ([]domain.CampaignThread, error) {
	st, err := s.loadThreads(campaign)
	if err != nil {
		return nil, err
	}
	out := []domain.CampaignThread{}
	for _, t := range st.Threads {
		if activeOnly && !t.Active {
			continue
		}
		if statusFilter != "" && !strings.EqualFold(string(t.Status), statusFilter) {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func activeThreadsFrom(threads []domain.CampaignThread) []domain.CampaignThread {
	out := []domain.CampaignThread{}
	for _, t := range threads {
		if t.Active {
			out = append(out, t)
		}
	}
	return out
}

func threadMatchesText(t domain.CampaignThread, lowerText string) bool {
	corpus := strings.ToLower(t.Title + " " + t.Kind + " " + t.Stakes + " " + t.NextPressure + " " + t.Faction + " " + strings.Join(t.Topics, " ") + " " + strings.Join(t.RelatedQuests, " ") + " " + strings.Join(t.RelatedNPCs, " "))
	for _, kw := range knowledgeKeywords(corpus) {
		if len(kw) >= 4 && strings.Contains(lowerText, kw) {
			return true
		}
	}
	return false
}

func threadPrefix(t domain.CampaignThread) string {
	return fmt.Sprintf("[%s] %s", t.Kind, t.Title)
}

func secretKeywordOverlap(secret, text string) bool {
	lowerText := strings.ToLower(text)
	for _, kw := range knowledgeKeywords(secret) {
		if len(kw) >= 4 && strings.Contains(lowerText, kw) {
			return true
		}
	}
	return false
}

// SceneBrief returns the compact server-owned anchor for the current scene.
func (s *ContinuityService) SceneBrief(campaign, sceneID string) (map[string]any, error) {
	start := time.Now()
	if strings.TrimSpace(campaign) == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	live := s.liveState(campaign)
	state := s.narrativeState(campaign)
	doc := s.canonDoc(campaign)
	threadState, _ := s.loadThreads(campaign)
	activeThreads := activeThreadsFrom(threadState.Threads)
	if sceneID == "" {
		sceneID = "scene-current"
	}
	partyLevel := 1
	if state != nil && state.PartyLevel > 0 {
		partyLevel = state.PartyLevel
	}
	if state == nil {
		state = &domain.NarrativeState{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign}
	}
	chapter := state.CurrentChapter
	if chapter == "" {
		chapter = "prologue"
	}
	scene := map[string]any{
		"location": live.Scene.Location, "time": live.Scene.Time,
		"lighting": live.Scene.Lighting, "goal": live.Scene.Goal,
	}
	locationLower := strings.ToLower(live.Scene.Location)
	keyNPCs := []map[string]any{}
	seenNPC := map[string]bool{}
	addNPC := func(e domain.CanonEntity, why string) {
		key := strings.ToLower(e.ID)
		if seenNPC[key] {
			return
		}
		seenNPC[key] = true
		keyNPCs = append(keyNPCs, map[string]any{
			"id": e.ID, "name": e.Name, "role": e.Role, "state": e.CanonState, "reason": why,
		})
	}
	forbidden := []string{}
	if doc != nil {
		for _, e := range doc.Entities {
			if e.Type != domain.EntityTypeNPC {
				continue
			}
			if locProp, ok := e.Properties["location"].(string); ok && locationLower != "" && strings.Contains(locationLower, strings.ToLower(locProp)) {
				addNPC(e, "location")
			}
			if e.Secret != "" {
				forbidden = append(forbidden, e.Name)
			}
			if rv, ok := e.Properties["reveal_from_level"].(float64); ok && int(rv) > partyLevel {
				found := false
				for _, f := range forbidden {
					if f == e.Name {
						found = true
					}
				}
				if !found {
					forbidden = append(forbidden, e.Name)
				}
			}
		}
		for _, t := range activeThreads {
			for _, npcName := range t.RelatedNPCs {
				for _, e := range doc.Entities {
					if e.Type == domain.EntityTypeNPC && (strings.EqualFold(e.ID, npcName) || strings.EqualFold(e.Name, npcName)) {
						addNPC(e, "thread:"+t.ID)
					}
				}
			}
		}
	}
	if len(keyNPCs) > 12 {
		keyNPCs = keyNPCs[:12]
	}
	activeQuests := []map[string]any{}
	for _, q := range state.ActiveQuests {
		activeQuests = append(activeQuests, map[string]any{"id": q.ID, "name": q.Name, "status": q.Status, "giver": q.GiverNPC})
	}
	clues := []map[string]any{}
	for i, c := range state.RevealedClues {
		if i >= 12 {
			break
		}
		clues = append(clues, map[string]any{"id": c.ID, "description": c.Description})
	}
	threads := make([]map[string]any, 0, len(activeThreads))
	for _, t := range activeThreads {
		threads = append(threads, map[string]any{
			"id": t.ID, "title": t.Title, "kind": t.Kind, "status": t.Status,
			"stakes": t.Stakes, "next_pressure": t.NextPressure, "topics": t.Topics,
		})
	}
	recent := []map[string]any{}
	if s.lore != nil && s.lore.store != nil {
		if events, err := s.lore.store.QueryEvents(campaign, play.EventFilter{Limit: 6}); err == nil {
			for _, ev := range events {
				recent = append(recent, map[string]any{"seq": ev.Seq, "kind": ev.Kind, "text": ev.Text})
			}
		}
	}
	out := map[string]any{
		"campaign": campaign, "chapter": chapter, "scene_id": sceneID,
		"scene": scene, "session_num": live.SessionNum, "party_level": partyLevel,
		"active_threads": threads, "active_quests": activeQuests,
		"known_clues": clues, "key_npcs_here": keyNPCs,
		"forbidden_spoilers": forbidden, "canon_revision": canonRevision(doc),
		"recent_events": recent,
	}
	if s.knowledge != nil {
		if health, err := s.knowledge.KnowledgeHealth(campaign); err == nil {
			out["npc_knowledge"] = health
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Scene brief — %s (%s)\n", sceneID, campaign)
	fmt.Fprintf(&b, "- Chapter: %s | Level: %d | Session: %d\n", chapter, partyLevel, live.SessionNum)
	fmt.Fprintf(&b, "- Location: %s | Time: %s | Lighting: %s\n", defaultStr(live.Scene.Location, "(unset)"), defaultStr(live.Scene.Time, "unset"), defaultStr(live.Scene.Lighting, "unset"))
	fmt.Fprintf(&b, "- Goal: %s\n", defaultStr(live.Scene.Goal, "(no goal set)"))
	if len(threads) > 0 {
		b.WriteString("- Active threads:\n")
		for _, t := range activeThreads {
			fmt.Fprintf(&b, "  - %s\n", threadPrefix(t))
		}
	}
	if len(activeQuests) > 0 {
		names := make([]string, 0, len(activeQuests))
		for _, q := range state.ActiveQuests {
			names = append(names, q.Name)
		}
		fmt.Fprintf(&b, "- Active quests: %s\n", strings.Join(names, "; "))
	}
	if len(forbidden) > 0 {
		fmt.Fprintf(&b, "- Do not reveal yet: %s\n", strings.Join(forbidden, ", "))
	}
	out["briefing"] = strings.TrimSpace(b.String())
	s.recordMetric(campaign, "scene_brief", "scene_brief", start, "ok", 0)
	return out, nil
}

var (
	properNameRe        = regexp.MustCompile(`[A-ZÁÉÍÓÚÜÑ][a-záéíóúüñ]+(?:\s+[A-ZÁÉÍÓÚÜÑ][a-záéíóúüñ]+)*`)
	reopenWords         = regexp.MustCompile(`(?i)\b(reabr\w*|reopen\w*|vuelve\s+a\s+estar|otra\s+vez|de\s+nuevo)\b`)
	moveWords           = regexp.MustCompile(`(?i)\b(viaj\w*|van\b|llegan\b|camin\w*|se\s+dirigen|entran\b|salen\b|portal\w*|abren\b|cruzan\b|navegan\b|montan\b|travel\w*|arrive\w*|go\s+to)\b`)
	reviveWords         = regexp.MustCompile(`(?i)\b(reviv\w*|resucit\w*|ghost\w*|fantasma\w*|espectro\w*|sueñ\w*|dream\w*|ilusión|ilusion\w*|recuerdo\w*|flashback)\b`)
	inventWords         = regexp.MustCompile(`(?i)\b(llamad[oa]\s+|conocid[oa]\s+como\s+|conocido\s+por\s+|named\s+|called\s+)`)
	commonNameWhitelist = map[string]bool{
		"de": true, "la": true, "el": true, "los": true, "las": true, "un": true, "una": true, "unos": true, "unas": true,
		"del": true, "al": true, "que": true, "con": true, "por": true, "para": true, "pero": true, "como": true,
		"cuando": true, "donde": true, "si": true, "no": true, "ya": true, "este": true, "esta": true, "estos": true,
		"estas": true, "ese": true, "esa": true, "esos": true, "esas": true, "aquel": true, "aquella": true,
		"the": true, "a": true, "an": true, "and": true, "or": true, "but": true, "when": true, "where": true,
		"day": true, "night": true, "pjs": true, "pj": true, "noche": true, "día": true, "dia": true,
		"norte": true, "sur": true, "oeste": true,
	}
)

// SceneCheck validates a proposed narration/scene against canon, state and threads.
func (s *ContinuityService) SceneCheck(campaign, text string) (map[string]any, error) {
	start := time.Now()
	if strings.TrimSpace(campaign) == "" || strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("campaign and text are required")
	}
	doc := s.canonDoc(campaign)
	state := s.narrativeState(campaign)
	live := s.liveState(campaign)
	threadState, _ := s.loadThreads(campaign)
	activeThreads := activeThreadsFrom(threadState.Threads)
	if state == nil {
		state = &domain.NarrativeState{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign}
	}
	lowerText := strings.ToLower(text)
	issues := []domain.CheckResult{}
	add := func(code, severity, entity, message, fix string) {
		issues = append(issues, domain.CheckResult{
			Rule: "scene_continuity", Passed: false, Severity: severity,
			Code: code, Entity: entity, Message: message, SuggestedFix: fix,
		})
	}
	partyLevel := state.PartyLevel
	if partyLevel <= 0 {
		partyLevel = 1
	}
	allowedNames := map[string]bool{}
	addAllowed := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v != "" {
			allowedNames[v] = true
		}
	}
	if doc != nil {
		for _, e := range doc.Entities {
			addAllowed(e.Name)
			addAllowed(e.ID)
			for _, w := range knowledgeKeywords(e.Name) {
				addAllowed(w)
			}
			if e.Type == domain.EntityTypeNPC || e.Type == domain.EntityTypeLocation {
				if strings.Contains(lowerText, strings.ToLower(e.Name)) && e.Name != "" {
					dead := e.CanonState == domain.EntityStateDead
					if !dead {
						for _, d := range state.DeadNPCs {
							if strings.EqualFold(d.NPCID, e.ID) || strings.EqualFold(d.Name, e.Name) {
								dead = true
							}
						}
					}
					if dead && !reviveWords.MatchString(text) {
						add("dead_npc_alive", "error", e.Name,
							fmt.Sprintf("%s is dead but appears alive in the narration", e.Name),
							"Remove them, mention them as dead/memory/ghost, or revive them explicitly with npc_set_state(force=true) and an in-fiction reason.")
					}
					revealLevel := 0
					if rv, ok := e.Properties["reveal_from_level"].(float64); ok {
						revealLevel = int(rv)
					}
					if (revealLevel > 0 && partyLevel < revealLevel) || (e.Secret != "" && secretKeywordOverlap(e.Secret, text)) {
						add("canon_conflict", "error", e.Name,
							fmt.Sprintf("%s reveals a canon secret or level-gated truth too early", e.Name),
							"Remove the secret assertion or express it only as an unverified rumor/hint.")
					}
				}
			}
			if e.Type == domain.EntityTypeLocation && e.Name != "" && strings.Contains(lowerText, strings.ToLower(e.Name)) {
				cur := strings.ToLower(live.Scene.Location)
				if cur != "" && !strings.Contains(cur, strings.ToLower(e.Name)) && !strings.Contains(strings.ToLower(e.Name), cur) && !moveWords.MatchString(text) {
					add("location_mismatch", "warning", e.Name,
						fmt.Sprintf("narration mentions %s while the scene is at %s and has no transition", e.Name, live.Scene.Location),
						"Add an explicit transition with live_state_patch/scene_frame or keep the scene at the current location.")
				}
			}
		}
	}
	// Completed quests reopened.
	for _, q := range state.CompletedQuests {
		if q.Name == "" || !strings.Contains(lowerText, strings.ToLower(q.Name)) {
			continue
		}
		if reopenWords.MatchString(text) {
			add("resolved_quest_reopened", "error", q.Name,
				fmt.Sprintf("completed quest %q is reopened without explicit state change", q.Name),
				"Create a follow-up quest/thread explicitly (thread_create / active quest) instead of reopening a completed quest.")
		}
	}
	// Active threads.
	if len(activeThreads) > 0 {
		matched := false
		for _, t := range activeThreads {
			if threadMatchesText(t, lowerText) {
				matched = true
				break
			}
		}
		if !matched {
			names := make([]string, 0, len(activeThreads))
			for _, t := range activeThreads {
				names = append(names, t.Title)
			}
			add("off_thread", "warning", "",
				fmt.Sprintf("scene does not reference any active thread (%s)", strings.Join(names, ", ")),
				"Connect the scene to an active thread, or declare a new side thread with thread_create.")
		}
	}
	// Players' names are allowed proper nouns.
	if s.lore != nil && s.lore.chars != nil {
		if chars, err := s.lore.chars.List(campaign); err == nil {
			for _, ch := range chars {
				addAllowed(ch.Name)
			}
		}
	}
	// Scene location words and thread words are allowed proper nouns.
	for _, w := range knowledgeKeywords(live.Scene.Location + " " + live.Scene.Goal) {
		addAllowed(w)
	}
	for _, t := range activeThreads {
		for _, w := range knowledgeKeywords(t.Title + " " + t.Stakes + " " + strings.Join(t.Topics, " ")) {
			addAllowed(w)
		}
	}
	// Proper-name grounding check.
	seenUnknown := map[string]bool{}
	for _, idx := range properNameRe.FindAllStringIndex(text, -1) {
		candidate := strings.TrimSpace(text[idx[0]:idx[1]])
		lowerCand := strings.ToLower(candidate)
		words := strings.Fields(lowerCand)
		allCommon := true
		for _, w := range words {
			if !commonNameWhitelist[w] {
				allCommon = false
				break
			}
		}
		if allCommon || len(candidate) < 3 {
			continue
		}
		// Skip sentence-start single capitalized common words ("De pronto...").
		prev := byte(0)
		for i := idx[0] - 1; i >= 0; i-- {
			if text[i] == ' ' || text[i] == '\t' {
				continue
			}
			prev = text[i]
			break
		}
		if len(words) == 1 && (prev == 0 || strings.ContainsRune(".!?\n:", rune(prev))) {
			continue
		}
		known := false
		if allowedNames[lowerCand] {
			known = true
		}
		if !known {
			// allow exact token match within allowed names (e.g. multi-word canon name)
			for a := range allowedNames {
				if strings.Contains(a, lowerCand) || strings.Contains(lowerCand, a) && len(a) >= 4 {
					known = true
					break
				}
			}
		}
		if known || seenUnknown[lowerCand] {
			continue
		}
		seenUnknown[lowerCand] = true
		code := "ungrounded_entity"
		sev := "error"
		msg := fmt.Sprintf("proper name %q is not in canon, state, scene, players or active threads", candidate)
		fix := "Use an existing canonical entity, or introduce it as a rumor/local color, or declare a new thread/NPC explicitly."
		if inventWords.MatchString(text) {
			code = "unmarked_invention"
			sev = "warning"
			msg = fmt.Sprintf("introduces new named entity %q as if it were canon", candidate)
		}
		add(code, sev, candidate, msg, fix)
	}
	blocking := 0
	for _, issue := range issues {
		if issue.Severity == "error" || issue.Severity == "critical" {
			blocking++
		}
	}
	outcome := "valid"
	if blocking > 0 {
		outcome = "invalid"
	}
	s.recordMetric(campaign, "scene_check", "scene_check", start, outcome, len(issues))
	return map[string]any{
		"campaign": campaign, "valid": blocking == 0, "issues": issues,
		"issue_count": len(issues), "blocking_count": blocking,
		"active_threads": activeThreads, "canon_revision": canonRevision(doc),
	}, nil
}

// NarrativeDrift reports continuity warnings based on journal/state/threads.
func (s *ContinuityService) NarrativeDrift(campaign string) (map[string]any, error) {
	if strings.TrimSpace(campaign) == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	events := []play.Event{}
	if s.lore != nil && s.lore.store != nil {
		if evs, err := s.lore.store.QueryEvents(campaign, play.EventFilter{Limit: 500}); err == nil {
			events = evs
		}
	}
	scenesWithout, dialoguesWithout, sceneChecks, dialogueChecks := 0, 0, 0, 0
	texts := make([]string, 0, len(events))
	for _, ev := range events {
		texts = append(texts, strings.ToLower(ev.Text))
		switch strings.ToLower(ev.Kind) {
		case "scene", "narration", "scene_narration":
			if ev.Data != nil && ev.Data["scene_check"] != nil {
				sceneChecks++
			} else {
				scenesWithout++
			}
		case "dialogue", "npc_dialogue", "roleplay":
			if ev.Data != nil && ev.Data["dialogue_check"] != nil {
				dialogueChecks++
			} else {
				dialoguesWithout++
			}
		}
	}
	threadState, _ := s.loadThreads(campaign)
	active := activeThreadsFrom(threadState.Threads)
	stale := []string{}
	for _, t := range active {
		mentioned := false
		for _, txt := range texts {
			if threadMatchesText(t, txt) {
				mentioned = true
				break
			}
		}
		if !mentioned {
			stale = append(stale, t.Title)
		}
	}
	sort.Strings(stale)
	return map[string]any{
		"campaign":                         campaign,
		"scenes_without_scene_check":       scenesWithout,
		"dialogues_without_dialogue_check": dialoguesWithout,
		"scenes_with_scene_check":          sceneChecks,
		"dialogues_with_dialogue_check":    dialogueChecks,
		"active_threads":                   len(active),
		"stale_threads":                    stale,
		"total_events":                     len(events),
	}, nil
}
