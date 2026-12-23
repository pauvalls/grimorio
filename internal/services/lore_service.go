package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// RelationshipTypes lists the allowed relationship categories between a PC
// and an NPC.
var RelationshipTypes = []string{
	"ally", "friend", "romance", "rival", "enemy", "mentor", "student",
	"family", "neutral", "complicated",
}

// ValidRelationshipType reports whether t is an allowed relationship type.
func ValidRelationshipType(t string) bool {
	for _, v := range RelationshipTypes {
		if strings.EqualFold(v, t) {
			return true
		}
	}
	return false
}

// LoreService provides play-time canon accuracy: lore lookup, clue
// revelation, decision ledger, NPC state (permanent death) and character
// relationships (friendship, romance, rivalry...).
type LoreService struct {
	canonRepo    repository.CanonRepository
	stateService *NarrativeStateService
	chars        repository.CharacterRepository
	store        *play.Store
	baseDir      string
	knowledge    *KnowledgeService
}

// SetKnowledgeService wires optional knowledge propagation hooks.
func (s *LoreService) SetKnowledgeService(k *KnowledgeService) { s.knowledge = k }

// NewLoreService creates a LoreService. An optional campaigns base directory
// enables indexed search over campaign markdown files.
func NewLoreService(canonRepo repository.CanonRepository, stateService *NarrativeStateService, chars repository.CharacterRepository, store *play.Store, baseDir ...string) *LoreService {
	dir := ""
	if len(baseDir) > 0 {
		dir = baseDir[0]
	}
	return &LoreService{canonRepo: canonRepo, stateService: stateService, chars: chars, store: store, baseDir: dir}
}

func (s *LoreService) journal(ev *play.Event) {
	if s.store == nil {
		return
	}
	_ = s.store.AppendEvent(ev)
}

func (s *LoreService) loadOrInitState(campaign string) (*domain.NarrativeState, error) {
	ctx := context.Background()
	st, err := s.stateService.Load(ctx, campaign)
	if err != nil || st == nil {
		st = &domain.NarrativeState{
			SchemaVersion: domain.SchemaVersionV2,
			CampaignID:    campaign,
		}
	}
	if st.SchemaVersion == "" {
		st.SchemaVersion = domain.SchemaVersionV2
	}
	if st.CampaignID == "" {
		st.CampaignID = campaign
	}
	return st, nil
}

// LookupResult is a scored lore lookup hit.
type LookupResult struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	Text    string `json:"text"`
	Score   int    `json:"score"`
	Session int    `json:"session,omitempty"`
	Source  string `json:"source,omitempty"`
}

// Lookup searches canon facts/entities, narrative state clues/quests/dead NPCs
// and the journal for a free-text query.
func (s *LoreService) Lookup(campaign, query string, limit int) (map[string]any, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	if limit <= 0 {
		limit = 10
	}
	tokens := strings.Fields(strings.ToLower(query))
	scoreText := func(text string) int {
		lower := strings.ToLower(text)
		score := 0
		if strings.Contains(lower, strings.ToLower(query)) {
			score += 5
		}
		for _, tok := range tokens {
			if len(tok) > 1 && strings.Contains(lower, tok) {
				score++
			}
		}
		return score
	}
	results := []LookupResult{}
	add := func(r LookupResult) {
		if r.Score > 0 {
			results = append(results, r)
		}
	}

	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for _, f := range doc.Facts {
				add(LookupResult{Kind: "fact", ID: f.ID, Title: f.Category, Text: f.Statement, Score: scoreText(f.Statement + " " + f.ID + " " + f.Category), Source: f.Source})
			}
			for _, e := range doc.Entities {
				text := fmt.Sprintf("%s (%s) role=%s state=%s motivation=%s secret=%s", e.Name, e.Type, e.Role, e.CanonState, e.Motivation, e.Secret)
				add(LookupResult{Kind: "entity", ID: e.ID, Title: e.Name, Text: text, Score: scoreText(text + " " + e.ID)})
			}
			for _, tl := range doc.Timeline {
				add(LookupResult{Kind: "timeline", ID: tl.ID, Text: tl.Description, Score: scoreText(tl.Description + " " + strings.Join(tl.Involved, " "))})
			}
		}
	}
	state, err := s.loadOrInitState(campaign)
	if err == nil && state != nil {
		for _, c := range state.RevealedClues {
			add(LookupResult{Kind: "clue", ID: c.ID, Text: c.Description, Score: scoreText(c.Description + " " + c.ID), Session: c.SessionRevealed})
		}
		for _, q := range append(append([]domain.QuestState{}, state.ActiveQuests...), state.CompletedQuests...) {
			add(LookupResult{Kind: "quest", ID: q.ID, Title: q.Name, Text: fmt.Sprintf("%s (%s)", q.Name, q.Status), Score: scoreText(q.Name + " " + q.ID + " " + q.Status)})
		}
		for _, d := range state.DeadNPCs {
			add(LookupResult{Kind: "dead_npc", ID: d.NPCID, Title: d.Name, Text: fmt.Sprintf("%s died in session %d (%s)", d.Name, d.Session, d.Cause), Score: scoreText(d.Name + " " + d.NPCID + " " + d.Cause), Session: d.Session})
		}
		for _, k := range state.KeyItems {
			add(LookupResult{Kind: "key_item", ID: k.ID, Title: k.Name, Text: fmt.Sprintf("%s held by %s", k.Name, k.Holder), Score: scoreText(k.Name + " " + k.Holder)})
		}
		for _, rec := range state.SessionLog {
			text := rec.Summary
			var decisions []string
			for _, d := range rec.KeyDecisions {
				decisions = append(decisions, d.Description+": "+d.ChoiceMade)
			}
			if len(decisions) > 0 {
				text += " | decisions: " + strings.Join(decisions, "; ")
			}
			add(LookupResult{Kind: "session", ID: fmt.Sprintf("session-%d", rec.SessionNum), Title: fmt.Sprintf("Session %d", rec.SessionNum), Text: text, Score: scoreText(text), Session: rec.SessionNum})
		}
	}
	if s.store != nil {
		if events, err := s.store.QueryEvents(campaign, play.EventFilter{Contains: query, Limit: limit}); err == nil {
			for _, ev := range events {
				add(LookupResult{Kind: "journal:" + ev.Kind, ID: ev.ID, Text: ev.Text, Score: scoreText(ev.Text) + 1, Session: ev.SessionNum})
			}
		}
	}
	if s.baseDir != "" {
		if docs, derr := s.SearchIndex(campaign, query, limit); derr == nil {
			for _, d := range docs {
				add(LookupResult{Kind: "document", ID: d.Path, Title: d.Title, Text: d.Snippet, Score: d.Score})
			}
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Kind < results[j].Kind
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return map[string]any{"campaign": campaign, "query": query, "count": len(results), "results": results}, nil
}

// RevealClue records a clue as revealed to the party.
func (s *LoreService) RevealClue(campaign, clueID, description, sourceAct string, critical bool) (*domain.NarrativeState, error) {
	if clueID == "" {
		return nil, fmt.Errorf("clue id is required")
	}
	if description == "" {
		description = clueID
	}
	if sourceAct == "" {
		sourceAct = "unknown"
	}
	st, err := s.loadOrInitState(campaign)
	if err != nil {
		return nil, err
	}
	for _, c := range st.RevealedClues {
		if c.ID == clueID {
			return st, nil
		}
	}
	session := st.CurrentSession
	if session < 1 {
		session = 1
	}
	st.RevealedClues = append(st.RevealedClues, domain.RevealedClue{
		ID: clueID, Description: description, SourceAct: sourceAct, SessionRevealed: session, IsCritical: critical,
	})
	if err := s.stateService.Save(context.Background(), st); err != nil {
		return nil, err
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "clue_revealed", SessionNum: session, Text: fmt.Sprintf("Clue revealed: %s — %s", clueID, description), Visibility: play.VisibilityPlayer, Refs: []string{clueID}})
	if s.knowledge != nil {
		_, _ = s.knowledge.OnClueRevealed(campaign, clueID, description)
	}
	return st, nil
}

// RecordDecision appends a key decision to the current session log immediately
// (no need to wait for end-of-session batch).
func (s *LoreService) RecordDecision(campaign, decisionID, description, choice, scope, visibility string) (*domain.NarrativeState, error) {
	if description == "" {
		return nil, fmt.Errorf("description is required")
	}
	if decisionID == "" {
		decisionID = fmt.Sprintf("dec-%d", time.Now().UnixNano())
	}
	if choice == "" {
		choice = description
	}
	if scope == "" {
		scope = "session"
	}
	st, err := s.loadOrInitState(campaign)
	if err != nil {
		return nil, err
	}
	session := st.CurrentSession
	if session < 1 {
		session = 1
	}
	idx := -1
	for i := range st.SessionLog {
		if st.SessionLog[i].SessionNum == session {
			idx = i
			break
		}
	}
	if idx < 0 {
		st.SessionLog = append(st.SessionLog, domain.SessionRecord{SessionNum: session, Date: time.Now().UTC()})
		idx = len(st.SessionLog) - 1
	}
	for _, existing := range st.SessionLog[idx].KeyDecisions {
		if existing.ID == decisionID {
			return st, nil
		}
	}
	st.SessionLog[idx].KeyDecisions = append(st.SessionLog[idx].KeyDecisions, domain.Decision{
		ID: decisionID, Description: description, ChoiceMade: choice, ImpactScope: scope,
	})
	if err := s.stateService.Save(context.Background(), st); err != nil {
		return nil, err
	}
	if visibility == "" {
		visibility = play.VisibilityPlayer
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "decision", SessionNum: session, Text: description + " -> " + choice, Visibility: visibility, Refs: []string{decisionID}, Data: map[string]any{"scope": scope}})
	return st, nil
}

// RecordEntityChange records an entity state change (for example permanent
// NPC death) in both narrative state and canon.
func (s *LoreService) RecordEntityChange(campaign, entityID, name, change, details string, session int) (*domain.NarrativeState, error) {
	change = strings.ToLower(strings.TrimSpace(change))
	if entityID == "" {
		return nil, fmt.Errorf("entity_id is required")
	}
	if name == "" {
		name = entityID
	}
	if !isEntityChange(change) {
		return nil, fmt.Errorf("change must be one of: dead, missing, transformed, alive")
	}
	st, err := s.loadOrInitState(campaign)
	if err != nil {
		return nil, err
	}
	if session <= 0 {
		session = st.CurrentSession
	}
	if session <= 0 {
		session = 1
	}
	switch change {
	case "dead":
		found := false
		for i := range st.DeadNPCs {
			if strings.EqualFold(st.DeadNPCs[i].NPCID, entityID) || strings.EqualFold(st.DeadNPCs[i].Name, name) {
				st.DeadNPCs[i].Cause = details
				st.DeadNPCs[i].Session = session
				found = true
				break
			}
		}
		if !found {
			st.DeadNPCs = append(st.DeadNPCs, domain.NPCDeathRecord{NPCID: entityID, Name: name, Session: session, Cause: details})
		}
	case "alive":
		out := st.DeadNPCs[:0]
		for _, d := range st.DeadNPCs {
			if !strings.EqualFold(d.NPCID, entityID) && !strings.EqualFold(d.Name, name) {
				out = append(out, d)
			}
		}
		st.DeadNPCs = out
	}
	if err := s.stateService.Save(context.Background(), st); err != nil {
		return nil, err
	}
	// Propagate to canon entity when present.
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for i := range doc.Entities {
				e := &doc.Entities[i]
				if strings.EqualFold(e.ID, entityID) || strings.EqualFold(e.Name, name) {
					e.CanonState = domain.EntityState(change)
					if e.Properties == nil {
						e.Properties = map[string]any{}
					}
					if change == "dead" {
						e.Properties["death_permanent"] = true
						e.Properties["death_session"] = session
						e.Properties["death_cause"] = details
					}
					doc.UpdatedAt = time.Now()
					if err := s.canonRepo.Save(campaign, doc); err != nil {
						return st, err
					}
					break
				}
			}
		}
	}
	vis := play.VisibilityPlayer
	if change == "dead" {
		vis = play.VisibilityDM
	}
	s.journal(&play.Event{CampaignID: campaign, Kind: "entity_state", SessionNum: session, Text: fmt.Sprintf("%s is now %s (%s)", name, change, details), Visibility: vis, Refs: []string{entityID, name}, Data: map[string]any{"change": change, "details": details}})
	return st, nil
}

func isEntityChange(change string) bool {
	switch change {
	case "dead", "missing", "transformed", "alive":
		return true
	}
	return false
}

// CanonCheck performs cheap deterministic consistency checks of a claim
// against dead entities in canon and narrative state.
func (s *LoreService) CanonCheck(campaign, claim string) (map[string]any, error) {
	if strings.TrimSpace(claim) == "" {
		return nil, fmt.Errorf("claim is required")
	}
	lower := strings.ToLower(claim)
	type evidence struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Reason string `json:"reason"`
	}
	matches := []evidence{}
	seen := map[string]bool{}
	st, _ := s.loadOrInitState(campaign)
	if st != nil {
		for _, d := range st.DeadNPCs {
			if d.Name != "" && strings.Contains(lower, strings.ToLower(d.Name)) && !seen[strings.ToLower(d.Name)] {
				seen[strings.ToLower(d.Name)] = true
				matches = append(matches, evidence{ID: d.NPCID, Name: d.Name, Reason: fmt.Sprintf("dead in session %d (%s)", d.Session, d.Cause)})
			}
		}
	}
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for _, e := range doc.Entities {
				if e.Name == "" || !strings.Contains(lower, strings.ToLower(e.Name)) || seen[strings.ToLower(e.Name)] {
					continue
				}
				switch e.CanonState {
				case domain.EntityStateDead:
					seen[strings.ToLower(e.Name)] = true
					matches = append(matches, evidence{ID: e.ID, Name: e.Name, Reason: "canon_state is dead (permanent)"})
				case domain.EntityStateMissing:
					seen[strings.ToLower(e.Name)] = true
					matches = append(matches, evidence{ID: e.ID, Name: e.Name, Reason: "canon_state is missing"})
				case domain.EntityStateTransformed:
					seen[strings.ToLower(e.Name)] = true
					matches = append(matches, evidence{ID: e.ID, Name: e.Name, Reason: "canon_state is transformed"})
				}
			}
		}
	}
	// Key item holder contradiction: the claim mentions the item and a
	// different character from the recorded holder.
	if st != nil && s.chars != nil {
		if chars, cerr := s.chars.List(campaign); cerr == nil && len(chars) > 0 {
			lowerNames := make([]string, len(chars))
			for i, ch := range chars {
				lowerNames[i] = strings.ToLower(ch.Name)
			}
			for _, item := range st.KeyItems {
				if item.Name == "" || item.Holder == "" || !strings.Contains(lower, strings.ToLower(item.Name)) {
					continue
				}
				if strings.Contains(lower, strings.ToLower(item.Holder)) {
					continue
				}
				mentioned := []string{}
				for _, n := range lowerNames {
					if n != "" && strings.Contains(lower, n) {
						mentioned = append(mentioned, n)
					}
				}
				if len(mentioned) == 1 {
					matches = append(matches, evidence{ID: item.ID, Name: item.Name, Reason: fmt.Sprintf("tracked as held by %s, not %s", item.Holder, mentioned[0])})
				}
			}
		}
	}
	status := "ok"
	if len(matches) > 0 {
		status = "contradicts"
	}
	return map[string]any{"campaign": campaign, "claim": claim, "status": status, "evidence": matches}, nil
}

// Recap builds a "previously on" summary from the session log and journal.
func (s *LoreService) Recap(campaign string, sessions int) (map[string]any, error) {
	if sessions <= 0 {
		sessions = 1
	}
	st, err := s.loadOrInitState(campaign)
	if err != nil {
		return nil, err
	}
	records := st.SessionLog
	if len(records) > sessions {
		records = records[len(records)-sessions:]
	}
	parts := []string{}
	for _, rec := range records {
		if rec.Summary != "" {
			parts = append(parts, rec.Summary)
		}
		for _, d := range rec.KeyDecisions {
			parts = append(parts, fmt.Sprintf("Decision — %s: %s", d.Description, d.ChoiceMade))
		}
	}
	result := map[string]any{
		"campaign": campaign, "sessions": sessions,
		"session_log": records, "previously_on": strings.Join(parts, "\n"),
	}
	if s.store != nil {
		events, _ := s.store.QueryEvents(campaign, play.EventFilter{Kind: "decision", Limit: 10})
		result["recent_decisions"] = events
	}
	return result, nil
}

// NpcGet returns an NPC profile, state, death record, relationships and
// recent journal events.
func (s *LoreService) NpcGet(campaign, npc string) (map[string]any, error) {
	if npc == "" {
		return nil, fmt.Errorf("npc is required")
	}
	out := map[string]any{"campaign": campaign, "query": npc, "found": false}
	var entity *domain.CanonEntity
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for i := range doc.Entities {
				e := &doc.Entities[i]
				if strings.EqualFold(e.ID, npc) || strings.EqualFold(e.Name, npc) {
					entity = e
					break
				}
			}
		}
	}
	st, _ := s.loadOrInitState(campaign)
	if entity != nil {
		out["found"] = true
		out["entity"] = entity
		out["npc_id"] = entity.ID
		out["name"] = entity.Name
		out["state"] = entity.CanonState
		out["permanent_death"] = entity.CanonState == domain.EntityStateDead
		out["secret"] = entity.Secret
	} else if st != nil {
		for _, d := range st.DeadNPCs {
			if strings.EqualFold(d.NPCID, npc) || strings.EqualFold(d.Name, npc) {
				out["found"] = true
				out["npc_id"] = d.NPCID
				out["name"] = d.Name
				out["state"] = "dead"
				out["permanent_death"] = true
				out["death"] = d
				break
			}
		}
	}
	if st != nil {
		npcID := npc
		if v, ok := out["npc_id"].(string); ok && v != "" {
			npcID = v
		}
		for _, d := range st.DeadNPCs {
			if strings.EqualFold(d.NPCID, npcID) || strings.EqualFold(d.Name, npc) {
				out["death"] = d
				out["permanent_death"] = true
			}
		}
	}
	rels, err := s.RelationshipsList(campaign, "", npc)
	if err == nil {
		out["relationships"] = rels
	}
	if s.store != nil {
		events, _ := s.store.QueryEvents(campaign, play.EventFilter{Contains: npc, Limit: 20})
		out["recent_events"] = events
	}
	return out, nil
}

// NpcList lists canon NPC entities with state and permanent-death flag.
func (s *LoreService) NpcList(campaign, filter string) ([]map[string]any, error) {
	rows := []map[string]any{}
	dead := map[string]domain.NPCDeathRecord{}
	if st, err := s.loadOrInitState(campaign); err == nil && st != nil {
		for _, d := range st.DeadNPCs {
			dead[strings.ToLower(d.NPCID)] = d
			dead[strings.ToLower(d.Name)] = d
		}
	}
	if s.canonRepo.Exists(campaign) {
		doc, err := s.canonRepo.Load(campaign)
		if err != nil {
			return nil, err
		}
		for _, e := range doc.Entities {
			if e.Type != domain.EntityTypeNPC {
				continue
			}
			if filter != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.ID+" "+e.Role), strings.ToLower(filter)) {
				continue
			}
			row := map[string]any{"id": e.ID, "name": e.Name, "role": e.Role, "state": e.CanonState, "permanent_death": e.CanonState == domain.EntityStateDead}
			if d, ok := dead[strings.ToLower(e.ID)]; ok {
				row["death"] = d
			}
			rows = append(rows, row)
		}
	}
	for _, d := range dead {
		found := false
		for _, row := range rows {
			if strings.EqualFold(fmt.Sprint(row["id"]), d.NPCID) || strings.EqualFold(fmt.Sprint(row["name"]), d.Name) {
				found = true
				break
			}
		}
		if !found {
			if filter == "" || strings.Contains(strings.ToLower(d.Name+" "+d.NPCID), strings.ToLower(filter)) {
				rows = append(rows, map[string]any{"id": d.NPCID, "name": d.Name, "state": "dead", "permanent_death": true, "death": d})
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool { return fmt.Sprint(rows[i]["name"]) < fmt.Sprint(rows[j]["name"]) })
	return rows, nil
}

// SetNPCState changes an NPC's canonical state. Death is permanent: reviving a
// dead NPC requires force=true.
func (s *LoreService) SetNPCState(campaign, npc, status, reason string, force bool) (map[string]any, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if !isEntityChange(status) {
		return nil, fmt.Errorf("status must be one of: alive, dead, missing, transformed")
	}
	if npc == "" {
		return nil, fmt.Errorf("npc is required")
	}
	entityID := npc
	name := npc
	previous := ""
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for _, e := range doc.Entities {
				if strings.EqualFold(e.ID, npc) || strings.EqualFold(e.Name, npc) {
					entityID = e.ID
					name = e.Name
					previous = string(e.CanonState)
					break
				}
			}
		}
	}
	if previous == "" {
		if st, err := s.loadOrInitState(campaign); err == nil && st != nil {
			for _, d := range st.DeadNPCs {
				if strings.EqualFold(d.NPCID, npc) || strings.EqualFold(d.Name, npc) {
					entityID = d.NPCID
					name = d.Name
					previous = "dead"
					break
				}
			}
		}
	}
	if previous == "dead" && status != "dead" && !force {
		return nil, fmt.Errorf("NPC %q is permanently dead; pass force=true to override", name)
	}
	if _, err := s.RecordEntityChange(campaign, entityID, name, status, reason, 0); err != nil {
		return nil, err
	}
	return map[string]any{
		"campaign": campaign, "npc_id": entityID, "name": name,
		"previous_state": previous, "state": status, "permanent_death": status == "dead",
		"reason": reason, "forced": force,
	}, nil
}

// RelationshipsList returns relationships for a character (or all characters
// when character is empty), optionally filtered by NPC id or name.
func (s *LoreService) RelationshipsList(campaign, character, npc string) ([]domain.Relationship, error) {
	out := []domain.Relationship{}
	var chars []domain.Character
	if character != "" {
		c, err := s.chars.Read(campaign, character)
		if err != nil {
			return nil, err
		}
		chars = []domain.Character{*c}
	} else {
		list, err := s.chars.List(campaign)
		if err != nil {
			return nil, err
		}
		chars = list
	}
	for _, c := range chars {
		for _, rel := range c.Relationships {
			if npc != "" && !strings.EqualFold(rel.EntityID, npc) && !strings.EqualFold(rel.EntityName, npc) {
				continue
			}
			out = append(out, rel)
		}
	}
	return out, nil
}

// RelationshipUpdate creates or updates a PC↔NPC relationship (friend,
// romance, rival, ally, enemy...). Strength is clamped to [-10, 10].
func (s *LoreService) RelationshipUpdate(campaign, character, npc, relType string, delta int, notes string) (*domain.Character, *domain.Relationship, error) {
	if character == "" || npc == "" {
		return nil, nil, fmt.Errorf("character and npc are required")
	}
	if relType != "" && !ValidRelationshipType(relType) {
		return nil, nil, fmt.Errorf("invalid relationship type %q (allowed: %s)", relType, strings.Join(RelationshipTypes, ", "))
	}
	ch, err := s.chars.Read(campaign, character)
	if err != nil {
		return nil, nil, err
	}
	entityID := npc
	entityName := npc
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil && doc != nil {
			for _, e := range doc.Entities {
				if strings.EqualFold(e.ID, npc) || strings.EqualFold(e.Name, npc) {
					entityID = e.ID
					entityName = e.Name
					break
				}
			}
		}
	}
	var rel *domain.Relationship
	for i := range ch.Relationships {
		if strings.EqualFold(ch.Relationships[i].EntityID, entityID) || strings.EqualFold(ch.Relationships[i].EntityName, entityName) {
			rel = &ch.Relationships[i]
			break
		}
	}
	if rel == nil {
		if relType == "" {
			relType = "neutral"
		}
		ch.Relationships = append(ch.Relationships, domain.Relationship{
			EntityID: entityID, EntityName: entityName, EntityType: "npc",
			Type: relType, Strength: clampStrength(delta), Notes: notes, UpdatedAt: time.Now(),
		})
		rel = &ch.Relationships[len(ch.Relationships)-1]
	} else {
		if relType != "" {
			rel.Type = relType
		}
		rel.Strength = clampStrength(rel.Strength + delta)
		if notes != "" {
			rel.Notes = notes
		}
		rel.EntityID = entityID
		rel.EntityName = entityName
		rel.UpdatedAt = time.Now()
	}
	if err := s.chars.Save(ch); err != nil {
		return nil, nil, err
	}
	s.journal(&play.Event{
		CampaignID: campaign, Kind: "relationship", SessionNum: 0,
		Text:       fmt.Sprintf("%s ↔ %s: %s (strength %d)", ch.Name, entityName, rel.Type, rel.Strength),
		Visibility: play.VisibilityPlayer, Refs: []string{ch.Name, entityID},
		Data: map[string]any{"type": rel.Type, "strength": rel.Strength, "numerical_mod": rules5e.Modifier(rel.Strength)},
	})
	return ch, rel, nil
}

func clampStrength(v int) int {
	if v > 10 {
		return 10
	}
	if v < -10 {
		return -10
	}
	return v
}

// LoreDocHit is one indexed markdown search result.
type LoreDocHit struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	Score   int    `json:"score"`
}

type loreIndexDoc struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type loreIndexFile struct {
	CampaignID string         `json:"campaign_id"`
	BuiltAt    time.Time      `json:"built_at"`
	Docs       []loreIndexDoc `json:"docs"`
}

func (s *LoreService) indexDBPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "lore_index.json")
}

func (s *LoreService) loadIndex(campaign string) (*loreIndexFile, error) {
	data, err := os.ReadFile(s.indexDBPath(campaign))
	if err != nil {
		return nil, err
	}
	var idx loreIndexFile
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}
	return &idx, nil
}

// BuildIndex scans campaign markdown files (chapters, NPCs, quests, bestiary,
// lore, setting guide...) into a searchable local index.
func (s *LoreService) BuildIndex(campaign string) (map[string]any, error) {
	if s.baseDir == "" {
		return nil, fmt.Errorf("lore index requires a campaigns base directory")
	}
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	campaignDir := filepath.Join(s.baseDir, campaign)
	if _, err := os.Stat(campaignDir); err != nil {
		return nil, fmt.Errorf("campaign directory not found: %w", err)
	}
	skipDirs := map[string]bool{
		"state": true, "homebrew": true, "artifacts": true, "material-imprimible": true,
		".consolidation": true, "assets": true, "characters": true, "canon": true, "checkpoints": true, ".git": true,
	}
	docs := []loreIndexDoc{}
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
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(campaignDir, path)
		rel = filepath.ToSlash(rel)
		content := string(data)
		lines := strings.Split(content, "\n")
		title := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
		var chunk strings.Builder
		var chunkTitle string
		flush := func() {
			text := strings.TrimSpace(chunk.String())
			if len(text) < 30 {
				chunk.Reset()
				return
			}
			if len(text) > 2000 {
				text = text[:2000]
			}
			t := chunkTitle
			if t == "" {
				t = title
			}
			docs = append(docs, loreIndexDoc{Path: rel, Title: t, Text: text})
			chunk.Reset()
		}
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "#") {
				if chunk.Len() > 0 {
					flush()
				}
				chunkTitle = strings.TrimLeft(trimmed, "# ")
				title = chunkTitle
				continue
			}
			if chunk.Len()+len(line) > 1500 {
				flush()
			}
			chunk.WriteString(line)
			chunk.WriteByte('\n')
		}
		flush()
		return nil
	})
	if err != nil {
		return nil, err
	}
	idx := loreIndexFile{CampaignID: campaign, BuiltAt: time.Now().UTC(), Docs: docs}
	if err := os.MkdirAll(filepath.Dir(s.indexDBPath(campaign)), 0755); err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(s.indexDBPath(campaign), data, 0644); err != nil {
		return nil, err
	}
	return map[string]any{"campaign": campaign, "documents": len(docs), "index_path": s.indexDBPath(campaign), "bytes": len(data)}, nil
}

// SearchIndex searches the local lore index (building it lazily if missing).
func (s *LoreService) SearchIndex(campaign, query string, limit int) ([]LoreDocHit, error) {
	if s.baseDir == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 10
	}
	q := strings.ToLower(strings.TrimSpace(query))
	tokens := strings.Fields(q)
	if len(tokens) == 0 {
		return nil, nil
	}
	idx, err := s.loadIndex(campaign)
	if err != nil {
		if _, berr := s.BuildIndex(campaign); berr != nil {
			return nil, nil
		}
		idx, err = s.loadIndex(campaign)
		if err != nil {
			return nil, err
		}
	}
	hits := []LoreDocHit{}
	for _, doc := range idx.Docs {
		lowerText := strings.ToLower(doc.Text)
		lowerTitle := strings.ToLower(doc.Title)
		score := 0
		for _, tok := range tokens {
			if len(tok) < 2 {
				continue
			}
			score += strings.Count(lowerText, tok)
			score += strings.Count(lowerTitle, tok) * 5
		}
		if score <= 0 {
			continue
		}
		snippet := doc.Text
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		// Try to center snippet around the first matched token.
		for _, tok := range tokens {
			if i := strings.Index(lowerText, tok); i >= 0 {
				start := i - 60
				if start < 0 {
					start = 0
				}
				end := i + 140
				if end > len(doc.Text) {
					end = len(doc.Text)
				}
				snippet = doc.Text[start:end]
				break
			}
		}
		snippet = strings.ReplaceAll(snippet, "\n", " ")
		hits = append(hits, LoreDocHit{Path: doc.Path, Title: doc.Title, Snippet: snippet, Score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}
