package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

// KnowledgeService manages per-NPC beliefs/knowledge, dialogue briefs,
// anti-metagaming checks and rumor propagation.
type KnowledgeService struct {
	baseDir string
	lore    *LoreService
	expr    *ExpressionService
	mu      sync.Mutex
}

// NewKnowledgeService creates a knowledge service. expr is optional and adds
// voice/attitude/tells to dialogue briefs.
func NewKnowledgeService(baseDir string, lore *LoreService, expr ...*ExpressionService) *KnowledgeService {
	ks := &KnowledgeService{baseDir: baseDir, lore: lore}
	if len(expr) > 0 {
		ks.expr = expr[0]
	}
	return ks
}

func (s *KnowledgeService) statePath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "npc_knowledge.json")
}

func (s *KnowledgeService) loadState(campaign string) (*domain.NPCKnowledgeState, error) {
	st := &domain.NPCKnowledgeState{
		SchemaVersion: domain.SchemaVersionV2,
		CampaignID:    campaign,
		Items:         []domain.NPCKnowledgeItem{},
	}
	data, err := os.ReadFile(s.statePath(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("invalid npc knowledge state: %w", err)
	}
	if st.SchemaVersion == "" {
		st.SchemaVersion = domain.SchemaVersionV2
	}
	if st.CampaignID == "" {
		st.CampaignID = campaign
	}
	if st.Items == nil {
		st.Items = []domain.NPCKnowledgeItem{}
	}
	return st, nil
}

func (s *KnowledgeService) saveState(st *domain.NPCKnowledgeState) error {
	if err := st.Validate(); err != nil {
		return err
	}
	st.Revision++
	st.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	path := s.statePath(st.CampaignID)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// resolveNPC resolves an NPC name or ID against canon entities.
func (s *KnowledgeService) resolveNPC(campaign, npc string) (id, name string, entity *domain.CanonEntity) {
	npc = strings.TrimSpace(npc)
	id, name = npc, npc
	if s.lore == nil || s.lore.canonRepo == nil || !s.lore.canonRepo.Exists(campaign) {
		return id, name, nil
	}
	doc, err := s.lore.canonRepo.Load(campaign)
	if err != nil || doc == nil {
		return id, name, nil
	}
	for i := range doc.Entities {
		e := &doc.Entities[i]
		if strings.EqualFold(e.ID, npc) || strings.EqualFold(e.Name, npc) {
			return e.ID, e.Name, e
		}
	}
	return id, name, nil
}

func (s *KnowledgeService) canonDoc(campaign string) *domain.CanonDocument {
	if s.lore == nil || s.lore.canonRepo == nil || !s.lore.canonRepo.Exists(campaign) {
		return nil
	}
	doc, err := s.lore.canonRepo.Load(campaign)
	if err != nil {
		return nil
	}
	return doc
}

func (s *KnowledgeService) currentSession(campaign string) int {
	if s.lore == nil || s.lore.stateService == nil {
		return 0
	}
	st, err := s.lore.stateService.Load(context.Background(), campaign)
	if err != nil || st == nil {
		return 0
	}
	return st.CurrentSession
}

func sanitizeKnowledgeID(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "npc"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func nextKnowledgeID(st *domain.NPCKnowledgeState, npcID string) string {
	prefix := "know-" + sanitizeKnowledgeID(npcID) + "-"
	existing := map[string]bool{}
	maxN := 0
	for _, it := range st.Items {
		existing[it.ID] = true
		if strings.HasPrefix(it.ID, prefix) {
			var n int
			if _, err := fmt.Sscanf(strings.TrimPrefix(it.ID, prefix), "%d", &n); err == nil && n > maxN {
				maxN = n
			}
		}
	}
	for n := maxN + 1; ; n++ {
		id := fmt.Sprintf("%s%03d", prefix, n)
		if !existing[id] {
			return id
		}
	}
}

func (s *KnowledgeService) recordEvent(campaign, kind, text string, data map[string]any) {
	if s.lore == nil || s.lore.store == nil {
		return
	}
	_ = s.lore.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: kind, Text: text, Data: data, Visibility: play.VisibilityDM,
	})
}

func knowledgeKeywords(text string) []string {
	// deterministic simple keyword extraction (no stemming)
	stop := map[string]bool{
		"the": true, "and": true, "that": true, "with": true, "from": true, "this": true,
		"para": true, "como": true, "pero": true, "porque": true, "donde": true, "cuando": true,
		"sobre": true, "entre": true, "tiene": true, "está": true, "esta": true, "unos": true,
		"unas": true, "los": true, "las": true, "del": true, "una": true, "uno": true,
		"que": true, "por": true, "con": true, "sus": true, "más": true, "mas": true,
	}
	seen := map[string]bool{}
	out := []string{}
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, w := range fields {
		if len(w) < 4 || stop[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func knowledgeMatchesTopic(it domain.NPCKnowledgeItem, topic string) bool {
	if strings.TrimSpace(topic) == "" {
		return true
	}
	hay := strings.ToLower(it.Claim + " " + it.SubjectID + " " + strings.Join(it.Topics, " ") + " " + it.Notes)
	for _, tok := range strings.Fields(strings.ToLower(topic)) {
		if len(tok) > 1 && strings.Contains(hay, tok) {
			return true
		}
	}
	return false
}

func itemsForNPC(st *domain.NPCKnowledgeState, npcID, npcName string) []domain.NPCKnowledgeItem {
	out := []domain.NPCKnowledgeItem{}
	for _, it := range st.Items {
		if strings.EqualFold(it.NPCID, npcID) || strings.EqualFold(it.NPCID, npcName) {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SubjectID != out[j].SubjectID {
			return out[i].SubjectID < out[j].SubjectID
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *KnowledgeService) recordMetric(campaign, phase, tool string, start time.Time, outcome string, issues int) {
	if s.baseDir == "" || campaign == "" {
		return
	}
	_ = NewMetricsService(s.baseDir).Record(RunMetric{
		Campaign: campaign, Phase: phase, Tool: tool,
		DurationMS: time.Since(start).Milliseconds(), Issues: issues, Outcome: outcome,
	})
}

// NpcKnowledgeSummary returns compact counts/lists for npc_get/session_briefing.
func (s *KnowledgeService) NpcKnowledgeSummary(campaign, npc string) (map[string]any, error) {
	if campaign == "" || npc == "" {
		return nil, fmt.Errorf("campaign and npc are required")
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	id, name, _ := s.resolveNPC(campaign, npc)
	items := itemsForNPC(st, id, name)
	known, rumors, secrets := 0, 0, 0
	topics := map[string]bool{}
	for _, it := range items {
		if isRumorItem(it) {
			rumors++
		} else {
			known++
		}
		if it.SecretLevel == domain.KnowledgeSecretSecret || it.SecretLevel == domain.KnowledgeSecretDMOnly {
			secrets++
		}
		for _, t := range it.Topics {
			topics[t] = true
		}
	}
	topicList := make([]string, 0, len(topics))
	for t := range topics {
		topicList = append(topicList, t)
	}
	sort.Strings(topicList)
	hard := secretEntityUnknowns(s.canonDoc(campaign), items)
	if len(hard) > 10 {
		hard = hard[:10]
	}
	return map[string]any{
		"npc_id": id, "name": name, "count": len(items),
		"known": known, "rumors": rumors, "secrets": secrets,
		"topics": topicList, "hard_unknowns": hard,
	}, nil
}

// KnowledgeExport returns a copy of the campaign knowledge state for backup/import.
func (s *KnowledgeService) KnowledgeExport(campaign string) (*domain.NPCKnowledgeState, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := *st
	out.Items = append([]domain.NPCKnowledgeItem{}, st.Items...)
	return &out, nil
}

// KnowledgeImport merges (or replaces) items from a JSON export. NPC ids/names
// are resolved against canon when possible; duplicate ids/claims are skipped.
func (s *KnowledgeService) KnowledgeImport(campaign string, items []domain.NPCKnowledgeItem, replace bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return nil, err
	}
	if replace {
		st.Items = []domain.NPCKnowledgeItem{}
	}
	existing := map[string]bool{}
	ids := map[string]bool{}
	for _, it := range st.Items {
		existing[strings.ToLower(it.NPCID)+"|"+strings.ToLower(it.SubjectID)+"|"+strings.ToLower(it.Claim)] = true
		ids[strings.ToLower(it.ID)] = true
	}
	imported, skipped := 0, 0
	now := time.Now().UTC()
	for _, it := range items {
		id, name, _ := s.resolveNPC(campaign, it.NPCID)
		if strings.TrimSpace(id) != "" {
			it.NPCID = id
		} else if strings.TrimSpace(name) != "" {
			it.NPCID = name
		}
		if err := it.Validate(); err != nil {
			skipped++
			continue
		}
		key := strings.ToLower(it.NPCID) + "|" + strings.ToLower(it.SubjectID) + "|" + strings.ToLower(it.Claim)
		if existing[key] {
			skipped++
			continue
		}
		if it.ID == "" || ids[strings.ToLower(it.ID)] {
			it.ID = nextKnowledgeID(st, it.NPCID)
		}
		if it.CreatedAt.IsZero() {
			it.CreatedAt = now
		}
		it.UpdatedAt = now
		st.Items = append(st.Items, it)
		existing[key] = true
		ids[strings.ToLower(it.ID)] = true
		imported++
	}
	if err := s.saveState(st); err != nil {
		return nil, err
	}
	s.recordEvent(campaign, "npc_knowledge_import", fmt.Sprintf("Imported %d knowledge entries (%d skipped)", imported, skipped), map[string]any{"imported": imported, "skipped": skipped, "replace": replace})
	return map[string]any{
		"campaign": campaign, "imported": imported, "skipped": skipped,
		"replace": replace, "total_items": len(st.Items), "revision": st.Revision,
	}, nil
}

// diffuseClaimLocked copies a claim as a rumor to existing-knowledge NPCs whose
// topics/role/faction overlap the claim keywords. Caller must hold s.mu.
func (s *KnowledgeService) diffuseClaimLocked(st *domain.NPCKnowledgeState, doc *domain.CanonDocument, claim, subjectID, source, certainty, secretLevel string, excludeNPC string, maxAdd int) int {
	if strings.TrimSpace(claim) == "" || maxAdd <= 0 {
		return 0
	}
	keywords := knowledgeKeywords(claim)
	if len(keywords) == 0 {
		return 0
	}
	added := 0
	existing := map[string]bool{}
	for _, it := range st.Items {
		existing[strings.ToLower(it.NPCID)+"|"+strings.ToLower(it.SubjectID)+"|"+strings.ToLower(it.Claim)] = true
	}
	targets := []struct{ id, name, role, faction string }{}
	if doc != nil {
		for _, e := range doc.Entities {
			if e.Type != domain.EntityTypeNPC {
				continue
			}
			faction, _ := e.Properties["faction"].(string)
			targets = append(targets, struct{ id, name, role, faction string }{e.ID, e.Name, e.Role, faction})
		}
	}
	for _, target := range targets {
		if added >= maxAdd {
			break
		}
		if strings.EqualFold(target.id, excludeNPC) || strings.EqualFold(target.name, excludeNPC) {
			continue
		}
		tItems := itemsForNPC(st, target.id, target.name)
		if len(tItems) == 0 {
			continue // optional diffusion: only NPCs already modelled with knowledge
		}
		hay := strings.ToLower(target.name + " " + target.role + " " + target.faction)
		for _, ti := range tItems {
			hay += " " + strings.ToLower(ti.Claim+" "+strings.Join(ti.Topics, " ")+" "+ti.SubjectID)
		}
		match := false
		for _, kw := range keywords {
			if len(kw) >= 4 && strings.Contains(hay, kw) {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		key := strings.ToLower(target.id) + "|" + strings.ToLower(subjectID) + "|" + strings.ToLower(claim)
		if existing[key] {
			continue
		}
		it := domain.NPCKnowledgeItem{
			NPCID: target.id, Claim: claim, SubjectID: subjectID,
			Topics: append([]string{}, keywords...), TruthStatus: domain.KnowledgeTruthTrue,
			Certainty: certainty, Source: source, SecretLevel: secretLevel,
		}
		if it.Certainty == "" {
			it.Certainty = domain.KnowledgeCertaintyRumor
		}
		if it.SecretLevel == "" {
			it.SecretLevel = domain.KnowledgeSecretPublic
		}
		domain.NormalizeKnowledgeItem(&it)
		if err := it.Validate(); err != nil {
			continue
		}
		it.ID = nextKnowledgeID(st, target.id)
		now := time.Now().UTC()
		it.CreatedAt, it.UpdatedAt = now, now
		st.Items = append(st.Items, it)
		existing[key] = true
		added++
	}
	return added
}

// OnClueRevealed diffuses a revealed clue as a rumor to relevant NPCs.
func (s *KnowledgeService) OnClueRevealed(campaign, clueID, description string) (int, error) {
	if campaign == "" || strings.TrimSpace(description) == "" {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return 0, err
	}
	doc := s.canonDoc(campaign)
	added := s.diffuseClaimLocked(st, doc, description, "clue:"+clueID, "revealed_clue:"+clueID, domain.KnowledgeCertaintyRumor, domain.KnowledgeSecretPublic, "", 20)
	if added > 0 {
		if err := s.saveState(st); err != nil {
			return 0, err
		}
	}
	return added, nil
}

// OnJournalEvent diffuses public rumor/clue events appended to the journal.
func (s *KnowledgeService) OnJournalEvent(campaign, kind, text string, refs []string) (int, error) {
	if campaign == "" || strings.TrimSpace(text) == "" {
		return 0, nil
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "rumor", "public_event", "clue_revealed":
	default:
		return 0, nil
	}
	subject := ""
	if len(refs) > 0 {
		subject = "journal:" + refs[0]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return 0, err
	}
	doc := s.canonDoc(campaign)
	added := s.diffuseClaimLocked(st, doc, text, subject, "journal:"+kind, domain.KnowledgeCertaintyRumor, domain.KnowledgeSecretPublic, "", 20)
	if added > 0 {
		if err := s.saveState(st); err != nil {
			return 0, err
		}
	}
	return added, nil
}

// OnTimeAdvanced spreads existing public rumors one hop through matching NPCs.
func (s *KnowledgeService) OnTimeAdvanced(campaign string, days int) (int, error) {
	if campaign == "" || days <= 0 {
		return 0, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return 0, err
	}
	doc := s.canonDoc(campaign)
	snapshot := append([]domain.NPCKnowledgeItem{}, st.Items...)
	added := 0
	for _, it := range snapshot {
		if added >= 30 {
			break
		}
		if it.SecretLevel != domain.KnowledgeSecretPublic || !isRumorItem(it) {
			continue
		}
		source := it.NPCID
		certainty := domain.KnowledgeCertaintyRumor
		if it.Certainty == domain.KnowledgeCertaintyHearsay {
			certainty = domain.KnowledgeCertaintyRumor
		}
		n := s.diffuseClaimLocked(st, doc, it.Claim, it.SubjectID, "rumor_from:"+source, certainty, domain.KnowledgeSecretPublic, source, 30-added)
		added += n
	}
	if added > 0 {
		if err := s.saveState(st); err != nil {
			return 0, err
		}
	}
	return added, nil
}

// KnowledgeAdd adds a belief/knowledge item for an NPC.
func (s *KnowledgeService) KnowledgeAdd(campaign string, item domain.NPCKnowledgeItem) (*domain.NPCKnowledgeItem, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if strings.TrimSpace(item.NPCID) == "" {
		return nil, fmt.Errorf("npc is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return nil, err
	}
	id, name, _ := s.resolveNPC(campaign, item.NPCID)
	item.NPCID = id
	if item.NPCID == "" {
		item.NPCID = name
	}
	if err := item.Validate(); err != nil {
		return nil, err
	}
	if item.ID == "" {
		item.ID = nextKnowledgeID(st, item.NPCID)
	}
	now := time.Now().UTC()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	}
	item.UpdatedAt = now
	st.Items = append(st.Items, item)
	if err := s.saveState(st); err != nil {
		return nil, err
	}
	s.recordEvent(campaign, "npc_knowledge", fmt.Sprintf("%s knows: %s", name, item.Claim), map[string]any{
		"npc_id": item.NPCID, "knowledge_id": item.ID, "certainty": item.Certainty,
	})
	out := item
	return &out, nil
}

// KnowledgeUpdate is a partial update payload.
type KnowledgeUpdate struct {
	Claim           string
	SubjectID       string
	Topics          []string
	TruthStatus     string
	Certainty       string
	Source          string
	LearnedSession  *int
	LearnedDay      *int
	SecretLevel     string
	RevealCondition *domain.KnowledgeRevealCondition
	Notes           string
}

// KnowledgeUpdateItem updates an existing item by ID.
func (s *KnowledgeService) KnowledgeUpdateItem(campaign, id string, upd KnowledgeUpdate) (*domain.NPCKnowledgeItem, error) {
	if campaign == "" || id == "" {
		return nil, fmt.Errorf("campaign and id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return nil, err
	}
	idx := -1
	for i := range st.Items {
		if strings.EqualFold(st.Items[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("knowledge item %q not found", id)
	}
	it := &st.Items[idx]
	if upd.Claim != "" {
		it.Claim = upd.Claim
	}
	if upd.SubjectID != "" {
		it.SubjectID = upd.SubjectID
	}
	if upd.Topics != nil {
		it.Topics = upd.Topics
	}
	if upd.TruthStatus != "" {
		it.TruthStatus = upd.TruthStatus
	}
	if upd.Certainty != "" {
		it.Certainty = upd.Certainty
	}
	if upd.Source != "" {
		it.Source = upd.Source
	}
	if upd.LearnedSession != nil {
		it.LearnedSession = *upd.LearnedSession
	}
	if upd.LearnedDay != nil {
		it.LearnedDay = *upd.LearnedDay
	}
	if upd.SecretLevel != "" {
		it.SecretLevel = upd.SecretLevel
	}
	if upd.RevealCondition != nil {
		it.RevealCondition = upd.RevealCondition
	}
	if upd.Notes != "" {
		it.Notes = upd.Notes
	}
	if err := it.Validate(); err != nil {
		return nil, err
	}
	it.UpdatedAt = time.Now().UTC()
	if err := s.saveState(st); err != nil {
		return nil, err
	}
	out := *it
	return &out, nil
}

// KnowledgeRemove deletes an item by ID.
func (s *KnowledgeService) KnowledgeRemove(campaign, id string) error {
	if campaign == "" || id == "" {
		return fmt.Errorf("campaign and id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return err
	}
	idx := -1
	for i := range st.Items {
		if strings.EqualFold(st.Items[i].ID, id) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("knowledge item %q not found", id)
	}
	st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
	return s.saveState(st)
}

// KnowledgeGet returns an NPC's knowledge items filtered by topic.
func (s *KnowledgeService) KnowledgeGet(campaign, npc, topic string, includeSecret bool) (map[string]any, error) {
	if campaign == "" || npc == "" {
		return nil, fmt.Errorf("campaign and npc are required")
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	id, name, _ := s.resolveNPC(campaign, npc)
	items := []map[string]any{}
	topics := map[string]bool{}
	for _, it := range itemsForNPC(st, id, name) {
		if !knowledgeMatchesTopic(it, topic) {
			continue
		}
		if !includeSecret && (it.SecretLevel == domain.KnowledgeSecretSecret || it.SecretLevel == domain.KnowledgeSecretDMOnly) {
			continue
		}
		for _, t := range it.Topics {
			topics[t] = true
		}
		items = append(items, knowledgeItemMap(it))
	}
	topicList := make([]string, 0, len(topics))
	for t := range topics {
		topicList = append(topicList, t)
	}
	sort.Strings(topicList)
	return map[string]any{
		"campaign": campaign, "npc_id": id, "name": name, "topic": topic,
		"count": len(items), "items": items, "topics": topicList,
	}, nil
}

func knowledgeItemMap(it domain.NPCKnowledgeItem) map[string]any {
	return map[string]any{
		"id": it.ID, "npc_id": it.NPCID, "claim": it.Claim, "subject_id": it.SubjectID,
		"topics": it.Topics, "truth_status": it.TruthStatus, "certainty": it.Certainty,
		"source": it.Source, "learned_session": it.LearnedSession, "learned_day": it.LearnedDay,
		"secret_level": it.SecretLevel, "reveal_condition": it.RevealCondition, "notes": it.Notes,
	}
}

// canReveal decides whether an item may be spoken aloud under the current trust/listener.
func canReveal(it domain.NPCKnowledgeItem, trust int, listenerFaction string) bool {
	switch it.SecretLevel {
	case domain.KnowledgeSecretPublic:
		return true
	case domain.KnowledgeSecretPrivate:
		if it.RevealCondition == nil {
			return trust >= 1
		}
	case domain.KnowledgeSecretSecret:
		if it.RevealCondition == nil {
			return false
		}
	case domain.KnowledgeSecretDMOnly:
		return false
	default:
		return true
	}
	cond := it.RevealCondition
	if cond == nil {
		return it.SecretLevel != domain.KnowledgeSecretSecret && it.SecretLevel != domain.KnowledgeSecretDMOnly
	}
	if cond.MinTrust > 0 && trust < cond.MinTrust {
		return false
	}
	if cond.Faction != "" && listenerFaction != "" && !strings.EqualFold(cond.Faction, listenerFaction) {
		return false
	}
	return true
}

func isRumorItem(it domain.NPCKnowledgeItem) bool {
	switch it.Certainty {
	case domain.KnowledgeCertaintyRumor, domain.KnowledgeCertaintyHearsay, domain.KnowledgeCertaintySuspicion:
		return true
	}
	return it.TruthStatus != domain.KnowledgeTruthTrue
}

func (s *KnowledgeService) relationshipTrust(campaign, npcID, npcName string) int {
	if s.lore == nil || s.lore.chars == nil {
		return 0
	}
	rels, err := s.lore.RelationshipsList(campaign, "", npcID)
	if err != nil || len(rels) == 0 {
		rels, err = s.lore.RelationshipsList(campaign, "", npcName)
	}
	if err != nil || len(rels) == 0 {
		return 0
	}
	max := -100
	for _, r := range rels {
		if r.Strength > max {
			max = r.Strength
		}
	}
	if max < 0 {
		return 0
	}
	return max
}

func secretEntityUnknowns(doc *domain.CanonDocument, items []domain.NPCKnowledgeItem) []map[string]any {
	unknowns := []map[string]any{}
	if doc == nil {
		return unknowns
	}
	knownCorpus := strings.Builder{}
	for _, it := range items {
		knownCorpus.WriteString(" ")
		knownCorpus.WriteString(strings.ToLower(it.Claim + " " + it.SubjectID + " " + strings.Join(it.Topics, " ")))
	}
	corpus := knownCorpus.String()
	for _, e := range doc.Entities {
		if e.Name == "" {
			continue
		}
		secret := e.Secret != ""
		if rv, ok := e.Properties["reveal_from_level"]; ok {
			_ = rv
			secret = true
		}
		if !secret {
			continue
		}
		if strings.Contains(corpus, strings.ToLower(e.Name)) || strings.Contains(corpus, strings.ToLower(e.ID)) {
			continue
		}
		unknowns = append(unknowns, map[string]any{
			"entity_id": e.ID, "name": e.Name, "type": string(e.Type),
			"reason": "canon secret/level-gated entity not present in NPC knowledge",
		})
		if len(unknowns) >= 12 {
			break
		}
	}
	return unknowns
}

// DialogueBrief bundles everything the DM needs to roleplay an NPC without
// leaking knowledge they don't have.
func (s *KnowledgeService) DialogueBrief(campaign, npc, topic string, trust int, listenerFaction string, playerSafe bool, maxItems int) (map[string]any, error) {
	start := time.Now()
	if campaign == "" || npc == "" {
		return nil, fmt.Errorf("campaign and npc are required")
	}
	if maxItems <= 0 {
		maxItems = 8
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	id, name, entity := s.resolveNPC(campaign, npc)
	if trust == 0 {
		trust = s.relationshipTrust(campaign, id, name)
	}
	items := itemsForNPC(st, id, name)
	if topic != "" {
		filtered := items[:0]
		for _, it := range items {
			if knowledgeMatchesTopic(it, topic) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	known := []map[string]any{}
	rumors := []map[string]any{}
	withheld := []map[string]any{}
	for _, it := range items {
		view := knowledgeItemMap(it)
		reveal := canReveal(it, trust, listenerFaction)
		if !reveal {
			if playerSafe {
				continue
			}
			reason := "condition_not_met"
			if it.SecretLevel == domain.KnowledgeSecretDMOnly {
				reason = "dm_only"
			} else if it.SecretLevel == domain.KnowledgeSecretSecret && it.RevealCondition == nil {
				reason = "secret_no_condition"
			}
			view["withheld_reason"] = reason
			withheld = append(withheld, view)
			continue
		}
		if isRumorItem(it) {
			rumors = append(rumors, view)
		} else {
			known = append(known, view)
		}
	}
	if len(known) > maxItems {
		known = known[:maxItems]
	}
	if len(rumors) > maxItems {
		rumors = rumors[:maxItems]
	}
	if len(withheld) > maxItems {
		withheld = withheld[:maxItems]
	}
	hardUnknowns := []map[string]any{}
	if !playerSafe {
		hardUnknowns = secretEntityUnknowns(s.canonDoc(campaign), itemsForNPC(st, id, name))
	}
	if len(hardUnknowns) > maxItems {
		hardUnknowns = hardUnknowns[:maxItems]
	}

	suggested := []string{}
	if len(rumors) > 0 {
		suggested = append(suggested, "Use hedging language for rumors: 'He oído que...', 'Dicen por ahí que...', 'No estoy seguro, pero...'.")
	}
	if len(withheld) > 0 {
		suggested = append(suggested, "Withhold or deflect items marked withheld unless the reveal condition is met.")
	}
	if len(hardUnknowns) > 0 {
		suggested = append(suggested, "If asked about hard_unknowns, the NPC genuinely does not know; answer with ignorance or a rumor.")
	}
	constraints := []string{
		"Never assert anything in hard_unknowns.",
		"Hedge items in rumors; do not present them as confirmed facts.",
		"Never reveal withheld/dm_only entries.",
	}
	out := map[string]any{
		"campaign": campaign, "npc_id": id, "name": name, "topic": topic,
		"trust": trust, "player_safe": playerSafe,
		"known": known, "rumors": rumors, "withheld": withheld,
		"hard_unknowns": hardUnknowns,
		"counts": map[string]int{
			"known": len(known), "rumors": len(rumors), "withheld": len(withheld),
			"hard_unknowns": len(hardUnknowns),
		},
		"suggested_phrases": suggested, "constraints": constraints,
	}
	if entity != nil {
		out["npc_entity"] = map[string]any{
			"id": entity.ID, "name": entity.Name, "role": entity.Role,
			"state": entity.CanonState, "faction": entity.Properties["faction"],
		}
	}
	if s.expr != nil {
		if brief, berr := s.expr.NpcBrief(campaign, npc, playerSafe); berr == nil {
			out["npc_brief"] = brief
		}
	} else if s.lore != nil {
		if info, ierr := s.lore.NpcGet(campaign, npc); ierr == nil {
			out["npc"] = info
		}
	}
	if len(items) == 0 {
		out["empty"] = true
		out["warning"] = "No knowledge entries for this NPC/topic yet. Call npc_knowledge_seed before roleplaying or keep the NPC ignorant."
	}
	s.recordMetric(campaign, "npc_dialogue_brief", "npc_dialogue_brief", start, "ok", len(hardUnknowns))
	return out, nil
}

var rumorHedgeWords = []string{
	"dicen", "dicen que", "he oído", "he oido", "oí", "oi", "rumor", "rumores", "se dice",
	"parece", "cuentan", "me han dicho", "no sé", "no se", "creo", "quizá", "quizas",
	"tal vez", "supuestamente", "al parecer", "heard", "rumor", "maybe", "i think", "perhaps",
}

func containsHedge(text string) bool {
	lower := strings.ToLower(text)
	for _, h := range rumorHedgeWords {
		if strings.Contains(lower, h) {
			return true
		}
	}
	return false
}

// DialogueCheck validates a proposed NPC line against their knowledge.
func (s *KnowledgeService) DialogueCheck(campaign, npc, text string) (map[string]any, error) {
	start := time.Now()
	if campaign == "" || npc == "" || strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("campaign, npc and text are required")
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	id, name, _ := s.resolveNPC(campaign, npc)
	items := itemsForNPC(st, id, name)
	doc := s.canonDoc(campaign)
	issues := []domain.CheckResult{}
	lowerText := strings.ToLower(text)
	hasHedge := containsHedge(text)

	itemMentionsEntity := func(e domain.CanonEntity) (bool, *domain.NPCKnowledgeItem) {
		for i := range items {
			it := &items[i]
			hay := strings.ToLower(it.Claim + " " + it.SubjectID + " " + strings.Join(it.Topics, " "))
			if strings.EqualFold(it.SubjectID, e.ID) || (e.Name != "" && strings.Contains(hay, strings.ToLower(e.Name))) {
				return true, it
			}
		}
		return false, nil
	}
	if doc != nil {
		for _, e := range doc.Entities {
			if e.Name == "" || !strings.Contains(lowerText, strings.ToLower(e.Name)) {
				continue
			}
			secret := e.Secret != ""
			if _, ok := e.Properties["reveal_from_level"]; ok {
				secret = true
			}
			if !secret {
				continue
			}
			mentions, item := itemMentionsEntity(e)
			if !mentions {
				issues = append(issues, domain.CheckResult{
					Rule: "npc_knowledge", Passed: false, Severity: "error",
					Code: "npc_does_not_know", Entity: e.Name,
					Message:      fmt.Sprintf("%s mentions %q but has no knowledge entry for it", name, e.Name),
					SuggestedFix: "Remove the reference or have the NPC admit ignorance/express only a rumor.",
				})
				continue
			}
			if item != nil && !canReveal(*item, 10, "") {
				issues = append(issues, domain.CheckResult{
					Rule: "npc_knowledge", Passed: false, Severity: "error",
					Code: "secret_leak", Entity: e.Name,
					Message:      fmt.Sprintf("%s reveals %q which is withheld (secret_level=%s)", name, e.Name, item.SecretLevel),
					SuggestedFix: "Withhold the secret or use a hint/rumor instead.",
				})
			}
		}
	}
	// Rumor items asserted without hedging.
	for _, it := range items {
		if !isRumorItem(it) {
			continue
		}
		if hasHedge {
			continue
		}
		matched := false
		if it.SubjectID != "" && strings.Contains(lowerText, strings.ToLower(it.SubjectID)) {
			matched = true
		}
		if !matched {
			for _, kw := range knowledgeKeywords(it.Claim) {
				if strings.Contains(lowerText, kw) {
					matched = true
					break
				}
			}
		}
		if matched {
			issues = append(issues, domain.CheckResult{
				Rule: "npc_knowledge", Passed: false, Severity: "warning",
				Code:         "rumor_asserted_as_fact",
				Message:      fmt.Sprintf("rumor stated as fact: %s", it.Claim),
				SuggestedFix: "Hedge the line (e.g. 'He oído que...', 'Dicen que...', 'No estoy seguro...').",
			})
			break
		}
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
	s.recordMetric(campaign, "npc_dialogue_check", "npc_dialogue_check", start, outcome, len(issues))
	return map[string]any{
		"campaign": campaign, "npc_id": id, "name": name,
		"valid": blocking == 0, "issues": issues, "hedged": hasHedge,
	}, nil
}

// KnowledgeSeed deterministically seeds baseline knowledge from canon facts and
// non-secret canon entities (optionally scanning NPC markdown notes).
func (s *KnowledgeService) KnowledgeSeed(campaign, npcFilter, mode string, force bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "canon"
	}
	if mode != "canon" && mode != "markdown" && mode != "auto" {
		return nil, fmt.Errorf("mode must be canon, markdown or auto")
	}
	doc := s.canonDoc(campaign)
	if doc == nil {
		return nil, fmt.Errorf("campaign canon not found for %s", campaign)
	}
	targets := []struct{ id, name string }{}
	if strings.TrimSpace(npcFilter) != "" {
		id, name, _ := s.resolveNPC(campaign, npcFilter)
		targets = append(targets, struct{ id, name string }{id, name})
	} else {
		for _, e := range doc.Entities {
			if e.Type == domain.EntityTypeNPC {
				targets = append(targets, struct{ id, name string }{e.ID, e.Name})
			}
		}
	}
	if len(targets) == 0 {
		return map[string]any{"campaign": campaign, "mode": mode, "targets": 0, "added": 0, "items": []any{}}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(campaign)
	if err != nil {
		return nil, err
	}
	existing := map[string]bool{}
	for _, it := range st.Items {
		existing[strings.ToLower(it.NPCID)+"|"+strings.ToLower(it.SubjectID)+"|"+strings.ToLower(it.Claim)] = true
	}
	added := 0
	for _, target := range targets {
		npcHasAny := len(itemsForNPC(st, target.id, target.name)) > 0
		mdAdded := 0
		if mode == "markdown" || mode == "auto" {
			n, aerr := s.seedFromMarkdownLocked(campaign, st, target.id, target.name, existing)
			if aerr != nil {
				return nil, aerr
			}
			mdAdded = n
			added += n
		}
		if mode == "markdown" && (mdAdded > 0 || npcHasAny) {
			continue
		}
		if mode == "canon" || mode == "auto" || (mode == "markdown" && !npcHasAny) {
			addItem := func(it domain.NPCKnowledgeItem) {
				it.NPCID = target.id
				domain.NormalizeKnowledgeItem(&it)
				if err := it.Validate(); err != nil {
					return
				}
				key := strings.ToLower(it.NPCID) + "|" + strings.ToLower(it.SubjectID) + "|" + strings.ToLower(it.Claim)
				if existing[key] {
					return
				}
				it.ID = nextKnowledgeID(st, target.id)
				now := time.Now().UTC()
				it.CreatedAt, it.UpdatedAt = now, now
				st.Items = append(st.Items, it)
				existing[key] = true
				added++
			}
			for _, f := range doc.Facts {
				stmt := strings.TrimSpace(f.Statement)
				if stmt == "" || strings.Contains(strings.ToLower(stmt), "secret") {
					continue
				}
				certainty := domain.KnowledgeCertaintyBelieved
				if strings.Contains(strings.ToLower(stmt), "rumor") || strings.Contains(strings.ToLower(stmt), "dicen") || strings.Contains(strings.ToLower(stmt), "se dice") {
					certainty = domain.KnowledgeCertaintyRumor
				}
				addItem(domain.NPCKnowledgeItem{
					Claim: stmt, SubjectID: f.ID, Topics: append([]string{strings.ToLower(f.Category)}, knowledgeKeywords(stmt)...),
					TruthStatus: domain.KnowledgeTruthTrue, Certainty: certainty, Source: "canon:fact:" + f.ID,
				})
			}
			for _, e := range doc.Entities {
				if e.Name == "" || strings.EqualFold(e.Name, target.name) || strings.EqualFold(e.ID, target.id) {
					continue
				}
				if e.Secret != "" {
					continue // secret entities are not public baseline knowledge
				}
				switch e.Type {
				case domain.EntityTypeLocation, domain.EntityTypeFaction, domain.EntityTypeItem:
				default:
					continue
				}
				claim := strings.TrimSpace(fmt.Sprintf("%s (%s)", e.Name, e.Role))
				if claim == "" {
					claim = e.Name
				}
				addItem(domain.NPCKnowledgeItem{
					Claim: claim, SubjectID: e.ID, Topics: append([]string{strings.ToLower(e.Name), string(e.Type)}, knowledgeKeywords(e.Role)...),
					TruthStatus: domain.KnowledgeTruthTrue, Certainty: domain.KnowledgeCertaintyBelieved,
					Source: "canon:entity:" + e.ID,
				})
			}
		}
	}
	if added > 0 {
		if err := s.saveState(st); err != nil {
			return nil, err
		}
		s.recordEvent(campaign, "npc_knowledge_seed", fmt.Sprintf("Seeded %d knowledge entries (%s)", added, mode), map[string]any{"mode": mode, "added": added})
	}
	return map[string]any{
		"campaign": campaign, "mode": mode, "targets": len(targets), "added": added,
		"total_items": len(st.Items), "revision": st.Revision,
	}, nil
}

// seedFromMarkdownLocked scans <campaign>/npcs/*.md for "what X knows" bullets.
func (s *KnowledgeService) seedFromMarkdownLocked(campaign string, st *domain.NPCKnowledgeState, npcID, npcName string, existing map[string]bool) (int, error) {
	dir := filepath.Join(s.baseDir, campaign, "npcs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	added := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(dir, entry.Name()))
		if rerr != nil {
			continue
		}
		lines := strings.Split(string(data), "\n")
		inNPC := false
		inKnowledge := false
		level := 0
		for _, raw := range lines {
			trimmed := strings.TrimSpace(raw)
			if strings.HasPrefix(trimmed, "#") {
				lvl := 0
				for _, r := range trimmed {
					if r == '#' {
						lvl++
					} else {
						break
					}
				}
				title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
				if strings.EqualFold(title, npcName) || strings.EqualFold(title, npcID) {
					inNPC = true
					inKnowledge = false
					level = lvl
					continue
				}
				if inNPC && lvl <= level {
					inNPC = false
					inKnowledge = false
					continue
				}
				if inNPC {
					lower := strings.ToLower(title)
					inKnowledge = strings.Contains(lower, "sabe") || strings.Contains(lower, "cree") || strings.Contains(lower, "rumor") ||
						strings.Contains(lower, "knows") || strings.Contains(lower, "believes") || strings.Contains(lower, "knowledge")
				}
				continue
			}
			if !inNPC || !inKnowledge {
				continue
			}
			if !strings.HasPrefix(trimmed, "- ") && !strings.HasPrefix(trimmed, "* ") {
				continue
			}
			claim := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(trimmed, "- "), "* "))
			if claim == "" {
				continue
			}
			certainty := domain.KnowledgeCertaintyBelieved
			truth := domain.KnowledgeTruthTrue
			low := strings.ToLower(claim)
			if strings.Contains(low, "rumor") || strings.Contains(low, "dicen") || strings.Contains(low, "he oído") || strings.Contains(low, "he oido") {
				certainty = domain.KnowledgeCertaintyRumor
			}
			if strings.Contains(low, "falso") || strings.Contains(low, "mentira") || strings.Contains(low, "wrong") || strings.Contains(low, "false") {
				truth = domain.KnowledgeTruthFalse
			}
			it := domain.NPCKnowledgeItem{
				NPCID: npcID, Claim: claim, Topics: knowledgeKeywords(claim),
				TruthStatus: truth, Certainty: certainty, Source: "markdown:" + entry.Name(),
				SecretLevel: domain.KnowledgeSecretPublic,
			}
			domain.NormalizeKnowledgeItem(&it)
			key := strings.ToLower(it.NPCID) + "||" + strings.ToLower(it.Claim)
			if existing[key] {
				continue
			}
			if err := it.Validate(); err != nil {
				continue
			}
			it.ID = nextKnowledgeID(st, npcID)
			now := time.Now().UTC()
			it.CreatedAt, it.UpdatedAt = now, now
			st.Items = append(st.Items, it)
			existing[key] = true
			added++
		}
	}
	return added, nil
}

// KnowledgeShareOptions configures one NPC telling another something.
type KnowledgeShareOptions struct {
	Campaign    string
	FromNPC     string
	ToNPC       string
	ItemID      string
	Claim       string
	Topic       string
	Mode        string // direct | rumor
	SecretLevel string
}

// KnowledgeShare copies/transforms a belief from one NPC to another.
func (s *KnowledgeService) KnowledgeShare(opts KnowledgeShareOptions) (*domain.NPCKnowledgeItem, error) {
	if opts.Campaign == "" || opts.FromNPC == "" || opts.ToNPC == "" {
		return nil, fmt.Errorf("campaign, from_npc and to_npc are required")
	}
	if opts.Mode == "" {
		opts.Mode = "direct"
	}
	opts.Mode = strings.ToLower(strings.TrimSpace(opts.Mode))
	if opts.Mode != "direct" && opts.Mode != "rumor" {
		return nil, fmt.Errorf("mode must be direct or rumor")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadState(opts.Campaign)
	if err != nil {
		return nil, err
	}
	fromID, fromName, _ := s.resolveNPC(opts.Campaign, opts.FromNPC)
	toID, toName, _ := s.resolveNPC(opts.Campaign, opts.ToNPC)
	var src domain.NPCKnowledgeItem
	if opts.ItemID != "" {
		found := false
		for _, it := range st.Items {
			if strings.EqualFold(it.ID, opts.ItemID) &&
				(strings.EqualFold(it.NPCID, fromID) || strings.EqualFold(it.NPCID, fromName)) {
				src = it
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("knowledge item %q not found for %s", opts.ItemID, opts.FromNPC)
		}
	} else {
		claim := strings.TrimSpace(opts.Claim)
		if claim == "" {
			return nil, fmt.Errorf("item_id or claim is required")
		}
		src = domain.NPCKnowledgeItem{
			Claim: claim, Topics: append([]string{opts.Topic}, knowledgeKeywords(claim)...),
			TruthStatus: domain.KnowledgeTruthTrue, Certainty: domain.KnowledgeCertaintyBelieved,
			Source: "observed", SecretLevel: domain.KnowledgeSecretPublic,
		}
	}
	if opts.Topic != "" {
		src.Topics = append(src.Topics, strings.ToLower(strings.TrimSpace(opts.Topic)))
	}
	newItem := src
	newItem.ID = ""
	newItem.NPCID = toID
	newItem.Source = "told_by:" + fromID
	newItem.LearnedSession = s.currentSession(opts.Campaign)
	if opts.Mode == "rumor" {
		switch newItem.Certainty {
		case domain.KnowledgeCertaintyConfirmed, domain.KnowledgeCertaintyBelieved:
			newItem.Certainty = domain.KnowledgeCertaintyRumor
		}
		newItem.Source = "rumor_from:" + fromID
	}
	if opts.SecretLevel != "" {
		newItem.SecretLevel = opts.SecretLevel
	}
	if newItem.SecretLevel == "" {
		newItem.SecretLevel = domain.KnowledgeSecretPublic
	}
	domain.NormalizeKnowledgeItem(&newItem)
	if err := newItem.Validate(); err != nil {
		return nil, err
	}
	newItem.ID = nextKnowledgeID(st, toID)
	now := time.Now().UTC()
	newItem.CreatedAt, newItem.UpdatedAt = now, now
	st.Items = append(st.Items, newItem)
	if err := s.saveState(st); err != nil {
		return nil, err
	}
	s.recordEvent(opts.Campaign, "npc_knowledge_share", fmt.Sprintf("%s told %s: %s", fromName, toName, newItem.Claim), map[string]any{
		"from": fromID, "to": toID, "mode": opts.Mode, "knowledge_id": newItem.ID,
	})
	return &newItem, nil
}

// RumorGenerate creates rumor variants for a topic/subject, optionally saving
// them to an NPC.
func (s *KnowledgeService) RumorGenerate(campaign, npc, subjectID, topic string, count int, save bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	topic = strings.TrimSpace(topic)
	if topic == "" && subjectID != "" {
		if doc := s.canonDoc(campaign); doc != nil {
			for _, e := range doc.Entities {
				if strings.EqualFold(e.ID, subjectID) || strings.EqualFold(e.Name, subjectID) {
					topic = e.Name
					break
				}
			}
		}
	}
	if topic == "" {
		return nil, fmt.Errorf("topic or subject_id is required")
	}
	if count <= 0 {
		count = 3
	}
	if count > 10 {
		count = 10
	}
	templates := []string{
		"Dicen que %s tiene algo que ver con lo que pasa en la costa.",
		"He oído rumores sobre %s, pero cada cual cuenta una historia distinta.",
		"La gente susurra que %s no es lo que parece.",
		"Alguien juró haber visto algo relacionado con %s y no quiere hablar más.",
		"Se dice por el puerto que %s trae mala suerte a quien lo menciona.",
	}
	claims := make([]string, 0, count)
	for i := 0; i < count; i++ {
		claims = append(claims, fmt.Sprintf(templates[i%len(templates)], topic))
	}
	items := make([]domain.NPCKnowledgeItem, 0, count)
	if save && strings.TrimSpace(npc) != "" {
		for _, claim := range claims {
			it, err := s.KnowledgeAdd(campaign, domain.NPCKnowledgeItem{
				NPCID: npc, Claim: claim, SubjectID: subjectID,
				Topics:      append([]string{strings.ToLower(topic)}, knowledgeKeywords(topic)...),
				TruthStatus: domain.KnowledgeTruthUncertain, Certainty: domain.KnowledgeCertaintyRumor,
				Source: "rumor", SecretLevel: domain.KnowledgeSecretPublic,
			})
			if err != nil {
				return nil, err
			}
			items = append(items, *it)
		}
	} else {
		for _, claim := range claims {
			items = append(items, domain.NPCKnowledgeItem{
				NPCID: npc, Claim: claim, SubjectID: subjectID,
				Topics:      append([]string{strings.ToLower(topic)}, knowledgeKeywords(topic)...),
				TruthStatus: domain.KnowledgeTruthUncertain, Certainty: domain.KnowledgeCertaintyRumor,
				Source: "rumor", SecretLevel: domain.KnowledgeSecretPublic,
			})
		}
	}
	return map[string]any{"campaign": campaign, "topic": topic, "subject_id": subjectID, "count": len(items), "items": items, "saved": save && strings.TrimSpace(npc) != ""}, nil
}

// KnowledgeHealth reports coverage and basic contradictions.
func (s *KnowledgeService) KnowledgeHealth(campaign string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	s.mu.Lock()
	st, err := s.loadState(campaign)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	doc := s.canonDoc(campaign)
	withKnowledge := map[string]bool{}
	rumors, secrets := 0, 0
	for _, it := range st.Items {
		withKnowledge[strings.ToLower(it.NPCID)] = true
		if isRumorItem(it) {
			rumors++
		}
		if it.SecretLevel == domain.KnowledgeSecretSecret || it.SecretLevel == domain.KnowledgeSecretDMOnly {
			secrets++
		}
	}
	without := []string{}
	if doc != nil {
		for _, e := range doc.Entities {
			if e.Type != domain.EntityTypeNPC {
				continue
			}
			if !withKnowledge[strings.ToLower(e.ID)] && !withKnowledge[strings.ToLower(e.Name)] {
				without = append(without, e.Name)
			}
		}
	}
	sort.Strings(without)
	return map[string]any{
		"campaign": campaign, "total_items": len(st.Items),
		"npcs_with_knowledge": len(withKnowledge), "npcs_without_knowledge": without,
		"rumors": rumors, "secrets": secrets,
	}, nil
}
