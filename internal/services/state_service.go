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
)

// StateService provides campaign state health, journal export, live
// checkpoints, player-facing views and session artifacts.
type StateService struct {
	baseDir     string
	chars       repository.CharacterRepository
	canonRepo   repository.CanonRepository
	narrative   *NarrativeStateService
	store       *play.Store
	sheets      *SheetService
	knowledge   *KnowledgeService
	continuity  *ContinuityService
	backgrounds *BackgroundService
	prologue    *PlayablePrologueService
}

// SetKnowledgeService wires NPC knowledge summary into session_briefing.
func (s *StateService) SetKnowledgeService(k *KnowledgeService) { s.knowledge = k }

// SetContinuityService wires threads and narrative drift into state health/briefing.
func (s *StateService) SetContinuityService(c *ContinuityService) { s.continuity = c }

// SetBackgroundService wires background orphan/missing-reference checks into health.
func (s *StateService) SetBackgroundService(b *BackgroundService) { s.backgrounds = b }

// SetPlayablePrologueService wires stale/completed prologue run checks into health.
func (s *StateService) SetPlayablePrologueService(p *PlayablePrologueService) { s.prologue = p }

// NewStateService creates the state service.
func NewStateService(baseDir string, chars repository.CharacterRepository, canonRepo repository.CanonRepository, narrative *NarrativeStateService, store *play.Store, sheets *SheetService) *StateService {
	return &StateService{baseDir: baseDir, chars: chars, canonRepo: canonRepo, narrative: narrative, store: store, sheets: sheets}
}

type healthIssue struct {
	Severity string `json:"severity"` // critical, warning, info
	Code     string `json:"code"`
	Message  string `json:"message"`
	Ref      string `json:"ref,omitempty"`
}

// Health inspects live state, journal, sheets, narrative state and canon for
// inconsistencies.
func (s *StateService) Health(campaign string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	issues := []healthIssue{}
	add := func(severity, code, msg, ref string) {
		issues = append(issues, healthIssue{Severity: severity, Code: code, Message: msg, Ref: ref})
	}
	summary := map[string]any{}

	// Live state + journal.
	live, err := s.store.LoadState(campaign)
	if err != nil {
		add("critical", "live_state_corrupt", err.Error(), campaign)
	} else {
		summary["live_revision"] = live.Revision
		summary["session_num"] = live.SessionNum
		if live.Revision == 0 {
			add("info", "live_state_not_started", "no live state written yet", campaign)
		}
		if live.SessionNum == 0 {
			add("warning", "session_num_unset", "live session_num is 0; set it with live_state_patch", campaign)
		}
		if live.Combat != nil && live.Combat.Active && len(live.Combat.Combatants) == 0 {
			add("warning", "empty_combat", "combat is active with no combatants", campaign)
		}
	}
	events, jerr := s.store.QueryEvents(campaign, play.EventFilter{})
	if jerr != nil {
		add("critical", "journal_unreadable", jerr.Error(), campaign)
	} else {
		summary["journal_events"] = len(events)
		if len(events) > 0 {
			summary["last_event_seq"] = events[len(events)-1].Seq
			summary["last_event_at"] = events[len(events)-1].Timestamp
		}
	}

	// Narrative state.
	ctx := context.Background()
	state, stErr := s.narrative.Load(ctx, campaign)
	if stErr != nil || state == nil {
		add("warning", "narrative_state_missing", "narrative_state.json not found or unreadable", campaign)
	} else {
		summary["narrative_session"] = state.CurrentSession
		if live != nil && live.SessionNum > 0 && state.CurrentSession > 0 && live.SessionNum != state.CurrentSession {
			add("warning", "session_mismatch", fmt.Sprintf("live session %d != narrative session %d", live.SessionNum, state.CurrentSession), campaign)
		}
		if len(state.DeadNPCs) > 0 {
			summary["dead_npcs"] = len(state.DeadNPCs)
			// Cross-check dead NPCs against canon state.
			if s.canonRepo.Exists(campaign) {
				if doc, cerr := s.canonRepo.Load(campaign); cerr == nil && doc != nil {
					for _, death := range state.DeadNPCs {
						found := false
						for _, e := range doc.Entities {
							if strings.EqualFold(e.ID, death.NPCID) || strings.EqualFold(e.Name, death.Name) {
								found = true
								if e.CanonState != domain.EntityStateDead {
									add("critical", "dead_npc_mismatch", fmt.Sprintf("%s is dead in narrative state but %s in canon", death.Name, e.CanonState), death.NPCID)
								}
								break
							}
						}
						if !found {
							add("warning", "dead_npc_not_in_canon", fmt.Sprintf("%s is dead in narrative state but has no canon entity", death.Name), death.NPCID)
						}
					}
				}
			}
		}
	}

	// Character sheets.
	chars, cerr := s.chars.List(campaign)
	if cerr != nil {
		add("critical", "characters_unreadable", cerr.Error(), campaign)
	} else {
		summary["characters"] = len(chars)
		if len(chars) == 0 {
			add("warning", "no_characters", "campaign has no player characters", campaign)
		}
		for i := range chars {
			ch := &chars[i]
			if s.sheets != nil {
				for _, issue := range s.sheets.Validate(ch) {
					add("warning", "sheet_"+slugIssue(issue), issue, ch.Name)
				}
			} else if ch.HP.Maximum == 0 {
				add("warning", "sheet_stub", "character sheet has 0 max HP", ch.Name)
			}
		}
	}

	// Campaign backgrounds & playable prologue.
	if s.backgrounds != nil {
		col, berr := s.backgrounds.List(campaign)
		if berr != nil {
			add("critical", "backgrounds_unreadable", berr.Error(), campaign)
		} else if len(col.Backgrounds) > 0 {
			summary["backgrounds"] = len(col.Backgrounds)
			canonRefs := map[string]bool{}
			if s.canonRepo.Exists(campaign) {
				if doc, derr := s.canonRepo.Load(campaign); derr == nil && doc != nil {
					for _, e := range doc.Entities {
						canonRefs[strings.ToLower(e.ID)] = true
						canonRefs[strings.ToLower(e.Name)] = true
					}
				}
			}
			known := map[string]bool{}
			for _, bg := range col.Backgrounds {
				known[bg.ID] = true
				checkRef := func(kind, ref string) {
					if strings.TrimSpace(ref) == "" || len(canonRefs) == 0 {
						return
					}
					if !canonRefs[strings.ToLower(ref)] {
						add("warning", "background_orphan_ref", fmt.Sprintf("background %s references unknown %s %q", bg.ID, kind, ref), bg.ID)
					}
				}
				checkRef("NPC", bg.NPC)
				checkRef("NPC", bg.Prologue.NPC)
				checkRef("location", bg.Location)
				checkRef("location", bg.Prologue.Location)
				if bg.Prologue.Scene == "" || bg.Prologue.Prompt == "" {
					add("warning", "background_incomplete_prologue", fmt.Sprintf("background %s has an incomplete prologue kit", bg.ID), bg.ID)
				}
			}
			for i := range chars {
				if chars[i].BackgroundID != "" && !known[chars[i].BackgroundID] {
					add("warning", "character_background_missing", fmt.Sprintf("character %s references missing background %q", chars[i].Name, chars[i].BackgroundID), chars[i].Name)
				}
			}
			if len(chars) == 0 {
				add("info", "backgrounds_unused", "backgrounds exist but the campaign has no characters yet", campaign)
			}
		}
	}
	if s.prologue != nil {
		if run, perr := s.prologue.Load(campaign); perr == nil && run != nil {
			summary["prologue_status"] = run.Status
			summary["prologue_character"] = run.Character
			if run.Status != "completed" {
				age := time.Since(run.UpdatedAt)
				if age > 14*24*time.Hour {
					add("warning", "stale_prologue_run", fmt.Sprintf("prologue for %s has been %s for %d days", run.Character, run.Status, int(age.Hours()/24)), run.Character)
				}
				if live != nil && live.SessionNum > 0 {
					add("warning", "stale_prologue_run", fmt.Sprintf("live session is %d while the prologue for %s is still %s", live.SessionNum, run.Character, run.Status), run.Character)
				}
			} else if live != nil && live.SessionNum == 0 {
				add("warning", "prologue_completed_session_unset", "prologue completed but live session is still 0", run.Character)
			}
		}
	}

	// Canon presence.
	if !s.canonRepo.Exists(campaign) {
		add("info", "canon_missing", "no canon.json yet for this campaign", campaign)
	}
	if s.continuity != nil {
		if drift, derr := s.continuity.NarrativeDrift(campaign); derr == nil {
			summary["narrative_drift"] = drift
			if n, ok := drift["scenes_without_scene_check"].(int); ok && n > 0 {
				add("warning", "scene_without_check", fmt.Sprintf("%d scene/narration events saved without scene_check", n), campaign)
			}
			if n, ok := drift["dialogues_without_dialogue_check"].(int); ok && n > 0 {
				add("warning", "dialogue_without_check", fmt.Sprintf("%d dialogue events saved without npc_dialogue_check", n), campaign)
			}
		}
	}

	criticals, warnings := 0, 0
	for _, is := range issues {
		switch is.Severity {
		case "critical":
			criticals++
		case "warning":
			warnings++
		}
	}
	return map[string]any{
		"campaign": campaign, "healthy": criticals == 0, "issues": issues,
		"critical_count": criticals, "warning_count": warnings,
		"info_count": len(issues) - criticals - warnings, "summary": summary,
	}, nil
}

func slugIssue(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '_':
			b.WriteRune('_')
		}
	}
	if b.Len() > 40 {
		return b.String()[:40]
	}
	if b.Len() == 0 {
		return "issue"
	}
	return b.String()
}

// ExportJournal renders journal events as markdown or JSON.
func (s *StateService) ExportJournal(campaign, format, visibility string, limit int) (string, error) {
	if campaign == "" {
		return "", fmt.Errorf("campaign is required")
	}
	events, err := s.store.QueryEvents(campaign, play.EventFilter{Visibility: visibility, Limit: limit})
	if err != nil {
		return "", err
	}
	switch strings.ToLower(format) {
	case "", "md", "markdown":
		var b strings.Builder
		fmt.Fprintf(&b, "# Session journal — %s\n\n", campaign)
		if len(events) == 0 {
			b.WriteString("_No events recorded._\n")
			return b.String(), nil
		}
		currentSession := -1
		for _, ev := range events {
			if ev.SessionNum != currentSession {
				currentSession = ev.SessionNum
				label := fmt.Sprintf("Session %d", currentSession)
				if currentSession == 0 {
					label = "Between sessions / pre-session"
				}
				fmt.Fprintf(&b, "\n## %s\n\n", label)
			}
			line := fmt.Sprintf("- **%s**", ev.Kind)
			if ev.Actor != "" {
				line += fmt.Sprintf(" (%s)", ev.Actor)
			}
			if ev.Text != "" {
				line += " — " + ev.Text
			}
			line += fmt.Sprintf(" _[#%d %s]_\n", ev.Seq, ev.Timestamp.Format("2006-01-02 15:04"))
			b.WriteString(line)
		}
		return b.String(), nil
	case "json":
		payload := map[string]any{"campaign": campaign, "count": len(events), "events": events}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data), nil
	default:
		return "", fmt.Errorf("format must be md or json")
	}
}

// SaveLiveCheckpoint saves a snapshot of the live state + journal cursor.
func (s *StateService) SaveLiveCheckpoint(campaign, label string) (*play.Snapshot, error) {
	return s.store.SaveSnapshot(campaign, label)
}

// ListLiveCheckpoints lists live-state snapshots (newest first).
func (s *StateService) ListLiveCheckpoints(campaign string) ([]map[string]any, error) {
	snaps, err := s.store.ListSnapshots(campaign)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(snaps))
	for _, sn := range snaps {
		out = append(out, map[string]any{
			"id": sn.ID, "label": sn.Label, "created_at": sn.CreatedAt,
			"journal_seq": sn.JournalSeq, "event_count": sn.EventCount,
			"session_num": sn.State.SessionNum, "revision": sn.State.Revision,
			"in_combat": sn.State.Combat != nil && sn.State.Combat.Active,
		})
	}
	return out, nil
}

// RestoreLiveCheckpoint restores a live snapshot (journal truncated to cursor).
func (s *StateService) RestoreLiveCheckpoint(campaign, id string) (*play.LiveState, error) {
	return s.store.RestoreSnapshot(campaign, id)
}

// PlayerSheet returns a player-safe view of a character sheet (secrets and
// backstory hooks stripped).
func (s *StateService) PlayerSheet(campaign, name string) (map[string]any, error) {
	ch, err := s.chars.Read(campaign, name)
	if err != nil {
		return nil, err
	}
	pub := *ch
	pub.Secrets = nil
	pub.BackstoryHooks = nil
	issues := []string{}
	if s.sheets != nil {
		issues = s.sheets.Validate(ch)
	}
	return map[string]any{"campaign": campaign, "character": pub, "issues": issues}, nil
}

// PlayerParty returns the party summary without DM-only fields.
func (s *StateService) PlayerParty(campaign string) ([]map[string]any, error) {
	chars, err := s.chars.List(campaign)
	if err != nil {
		return nil, err
	}
	sort.Slice(chars, func(i, j int) bool { return chars[i].Name < chars[j].Name })
	out := make([]map[string]any, 0, len(chars))
	for _, c := range chars {
		conds := make([]string, 0, len(c.Conditions))
		for _, cond := range c.Conditions {
			conds = append(conds, cond.Name)
		}
		status := c.Status
		if status == "" {
			status = "alive"
		}
		out = append(out, map[string]any{
			"name": c.Name, "player_name": c.PlayerName, "race": c.Race, "class": c.Class,
			"level": c.Level, "hp_current": c.HP.Current, "hp_max": c.HP.Maximum, "temp_hp": c.HP.Temporary,
			"ac": c.AC, "conditions": conds, "exhaustion": c.Exhaustion, "status": status,
		})
	}
	return out, nil
}

func artifactSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '_' || r == '-':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "untitled"
	}
	return b.String()
}

// LiveHandout writes a player-facing handout under handouts/ and journals it.
func (s *StateService) LiveHandout(campaign, title, content, handoutType string) (map[string]any, error) {
	if campaign == "" || strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("campaign and title are required")
	}
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("content is required")
	}
	dir := filepath.Join(s.baseDir, campaign, "handouts")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	slug := artifactSlug(title)
	path := filepath.Join(dir, "live-"+slug+".md")
	_, statErr := os.Stat(path)
	existed := statErr == nil
	body := fmt.Sprintf("# %s\n\n_Type: %s_\n\n%s\n", title, defaultStr(handoutType, "handout"), strings.TrimSpace(content))
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		return nil, err
	}
	relPath := filepath.Join(campaign, "handouts", "live-"+slug+".md")
	_ = s.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: "handout", Text: "Live handout: " + title,
		Visibility: play.VisibilityPlayer, Refs: []string{relPath},
		Data: map[string]any{"path": relPath, "type": defaultStr(handoutType, "handout"), "updated": existed},
	})
	return map[string]any{
		"campaign": campaign, "title": title, "path": relPath, "created": !existed,
		"updated": existed, "bytes": len(body),
	}, nil
}

func defaultStr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// SessionArtifacts generates a player-facing session artifact markdown
// (recap, decisions, clues, party status, loot) under artifacts/.
func (s *StateService) SessionArtifacts(campaign string, sessionNum int) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	ctx := context.Background()
	state, stErr := s.narrative.Load(ctx, campaign)
	if stErr != nil || state == nil {
		state = &domain.NarrativeState{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign}
	}
	if sessionNum <= 0 {
		sessionNum = state.CurrentSession
	}
	if sessionNum <= 0 {
		sessionNum = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Session %d — %s\n\n", sessionNum, campaign)
	// Recap from session log.
	recap := ""
	var decisions []domain.Decision
	loot := []string{}
	for _, rec := range state.SessionLog {
		if rec.SessionNum == sessionNum {
			recap = rec.Summary
			decisions = append(decisions, rec.KeyDecisions...)
			loot = append(loot, rec.LootAcquired...)
		}
	}
	if recap != "" {
		b.WriteString("## Previously on\n\n" + recap + "\n\n")
	}
	if len(decisions) > 0 {
		b.WriteString("## Key decisions\n\n")
		for _, d := range decisions {
			fmt.Fprintf(&b, "- **%s** — %s\n", d.Description, d.ChoiceMade)
		}
		b.WriteString("\n")
	}
	// Clues revealed this session.
	var clues []domain.RevealedClue
	for _, c := range state.RevealedClues {
		if c.SessionRevealed == sessionNum {
			clues = append(clues, c)
		}
	}
	if len(clues) > 0 {
		b.WriteString("## Clues revealed\n\n")
		for _, c := range clues {
			line := "- " + c.Description
			if c.IsCritical {
				line += " **(critical)**"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	// Journal player-visible events for the session.
	events, _ := s.store.QueryEvents(campaign, play.EventFilter{SessionNum: sessionNum, Visibility: play.VisibilityPlayer, Limit: 200})
	if len(events) > 0 {
		b.WriteString("## Session log\n\n")
		for _, ev := range events {
			if ev.Kind == "handout" || ev.Kind == "character_created" || ev.Text == "" {
				continue
			}
			fmt.Fprintf(&b, "- **%s** — %s\n", ev.Kind, ev.Text)
		}
		b.WriteString("\n")
	}
	// Party status.
	party, perr := s.PlayerParty(campaign)
	if perr == nil && len(party) > 0 {
		b.WriteString("## Party status\n\n")
		for _, p := range party {
			fmt.Fprintf(&b, "- **%s** — %s %s (lvl %d): HP %v/%v, AC %v, conditions %v\n",
				p["name"], p["race"], p["class"], p["level"], p["hp_current"], p["hp_max"], p["ac"], p["conditions"])
		}
		b.WriteString("\n")
	}
	if len(loot) > 0 || len(state.LootAcquired) == 0 {
		if len(loot) > 0 {
			b.WriteString("## Loot\n\n")
			for _, l := range loot {
				b.WriteString("- " + l + "\n")
			}
			b.WriteString("\n")
		}
	}
	dir := filepath.Join(s.baseDir, campaign, "artifacts")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, fmt.Sprintf("session-%d.md", sessionNum))
	if err := os.WriteFile(file, []byte(b.String()), 0644); err != nil {
		return nil, err
	}
	relPath := filepath.Join(campaign, "artifacts", fmt.Sprintf("session-%d.md", sessionNum))
	_ = s.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: "session_artifact", SessionNum: sessionNum,
		Text: fmt.Sprintf("Session %d artifact generated", sessionNum), Visibility: play.VisibilityPlayer,
		Refs: []string{relPath}, Data: map[string]any{"path": relPath, "generated_at": time.Now().UTC()},
	})
	return map[string]any{
		"campaign": campaign, "session_num": sessionNum, "path": relPath,
		"content": b.String(), "bytes": len(b.String()),
	}, nil
}

// SessionBriefing builds a compact "hot context" digest for opening or
// resuming a session (< ~3 KB) without dumping the full campaign payload.
func (s *StateService) SessionBriefing(campaign string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	ctx := context.Background()
	b := map[string]any{"campaign": campaign}
	b["game_mode"] = ""
	b["pacing"] = map[string]any{"game_mode": "", "combat_count": 0, "target_min": 0, "target_max": 0, "status": "mode_unset"}
	var text strings.Builder
	fmt.Fprintf(&text, "# Session briefing — %s\n", campaign)

	// Live state.
	live, lerr := s.store.LoadState(campaign)
	if lerr == nil && live != nil {
		sessionNum := live.SessionNum
		if sessionNum == 0 {
			sessionNum = 1
		}
		b["session_num"] = sessionNum
		scene := map[string]any{"location": live.Scene.Location, "time": live.Scene.Time, "lighting": live.Scene.Lighting, "goal": live.Scene.Goal}
		b["scene"] = scene
		b["focus"] = live.Focus
		b["clocks"] = live.Clocks
		fmt.Fprintf(&text, "\n## Session %d\n- Scene: %s (%s) — goal: %s\n", sessionNum, defaultStr(live.Scene.Location, "(unset)"), defaultStr(live.Scene.Time, "time unset"), defaultStr(live.Scene.Goal, "none set"))
		if live.Focus != "" {
			fmt.Fprintf(&text, "- Focus: %s\n", live.Focus)
		}
		if len(live.Clocks) > 0 {
			clocks := make([]string, 0, len(live.Clocks))
			for _, c := range live.Clocks {
				clocks = append(clocks, fmt.Sprintf("%s %d/%d", c.Name, c.Value, c.Max))
			}
			fmt.Fprintf(&text, "- Clocks: %s\n", strings.Join(clocks, ", "))
		}
		gameMode := strings.ToLower(strings.TrimSpace(live.GameMode))
		combatCount := 0
		if s.store != nil {
			if evs, eerr := s.store.QueryEvents(campaign, play.EventFilter{Kind: "combat_start"}); eerr == nil {
				for _, ev := range evs {
					if ev.SessionNum == live.SessionNum {
						combatCount++
					}
				}
			}
		}
		minC, maxC := pacingTargets(gameMode)
		pacingStat, _, _ := pacingStatus(gameMode, combatCount)
		b["game_mode"] = gameMode
		b["pacing"] = map[string]any{
			"game_mode": gameMode, "combat_count": combatCount,
			"target_min": minC, "target_max": maxC, "status": pacingStat,
		}
		if gameMode != "" {
			fmt.Fprintf(&text, "- Game mode: %s — combats %d (target %d-%d)\n", gameMode, combatCount, minC, maxC)
		} else {
			fmt.Fprintf(&text, "- Game mode: unset — combats %d\n", combatCount)
		}
		if live.Combat != nil && live.Combat.Active {
			combatants := make([]map[string]any, 0, len(live.Combat.Combatants))
			parts := make([]string, 0, len(live.Combat.Combatants))
			for _, cb := range live.Combat.Combatants {
				combatants = append(combatants, map[string]any{
					"name": cb.Name, "kind": cb.Kind, "hp_current": cb.HPCurrent, "hp_max": cb.HPMax,
					"conditions": cb.Conditions, "alive": cb.Alive, "initiative": cb.Initiative,
				})
				marker := ""
				if cur := live.Combat.Current(); cur != nil && strings.EqualFold(cur.Name, cb.Name) {
					marker = "*"
				}
				parts = append(parts, fmt.Sprintf("%s%s %d/%d", marker, cb.Name, cb.HPCurrent, cb.HPMax))
			}
			curName := ""
			if cur := live.Combat.Current(); cur != nil {
				curName = cur.Name
			}
			b["combat"] = map[string]any{"active": true, "round": live.Combat.Round, "current": curName, "combatants": combatants}
			fmt.Fprintf(&text, "- Combat round %d (current: %s): %s\n", live.Combat.Round, defaultStr(curName, "?"), strings.Join(parts, ", "))
		} else {
			b["combat"] = map[string]any{"active": false}
		}
	}

	// Party.
	if chars, cerr := s.chars.List(campaign); cerr == nil {
		sort.Slice(chars, func(i, j int) bool { return chars[i].Name < chars[j].Name })
		party := make([]map[string]any, 0, len(chars))
		fmt.Fprintf(&text, "\n## Party\n")
		for _, ch := range chars {
			conds := make([]string, 0, len(ch.Conditions))
			for _, cond := range ch.Conditions {
				conds = append(conds, cond.Name)
			}
			entry := map[string]any{
				"name": ch.Name, "class": ch.Class, "subclass": ch.Subclass, "level": ch.Level,
				"hp_current": ch.HP.Current, "hp_max": ch.HP.Maximum, "ac": ch.AC,
				"conditions": conds, "exhaustion": ch.Exhaustion, "inspiration": ch.Inspiration, "status": ch.Status,
			}
			party = append(party, entry)
			fmt.Fprintf(&text, "- %s (%s %s lvl %d): HP %d/%d AC %d", ch.Name, ch.Race, ch.Class, ch.Level, ch.HP.Current, ch.HP.Maximum, ch.AC)
			if len(conds) > 0 {
				fmt.Fprintf(&text, " [%s]", strings.Join(conds, ", "))
			}
			if ch.Inspiration {
				text.WriteString(" ★inspiration")
			}
			text.WriteString("\n")
		}
		b["party"] = party
	}

	// Narrative state.
	if state, serr := s.narrative.Load(ctx, campaign); serr == nil && state != nil {
		active := []map[string]any{}
		names := []string{}
		for _, q := range state.ActiveQuests {
			active = append(active, map[string]any{"id": q.ID, "name": q.Name, "status": q.Status})
			names = append(names, q.Name)
		}
		b["active_quests"] = active
		b["pending_effects"] = state.PendingEffects
		b["clues_revealed"] = len(state.RevealedClues)
		b["dead_npcs"] = state.DeadNPCs
		lastSummary := ""
		if len(state.SessionLog) > 0 {
			last := state.SessionLog[len(state.SessionLog)-1]
			lastSummary = last.Summary
			decisions := make([]string, 0, len(last.KeyDecisions))
			for _, d := range last.KeyDecisions {
				decisions = append(decisions, d.Description+": "+d.ChoiceMade)
			}
			if lastSummary == "" && len(decisions) > 0 {
				lastSummary = strings.Join(decisions, "; ")
			}
		}
		b["last_session_summary"] = lastSummary
		if len(active) > 0 {
			fmt.Fprintf(&text, "\n## Active quests\n- %s\n", strings.Join(names, "; "))
		}
		if len(state.PendingEffects) > 0 {
			fmt.Fprintf(&text, "\n## Pending effects\n- %d pending (see pending_effects)\n", len(state.PendingEffects))
		}
		if lastSummary != "" {
			fmt.Fprintf(&text, "\n## Previously on\n%s\n", lastSummary)
		}
	}

	// Recent journal.
	if s.store != nil {
		if events, eerr := s.store.QueryEvents(campaign, play.EventFilter{Limit: 8}); eerr == nil && len(events) > 0 {
			b["recent_events"] = events
			fmt.Fprintf(&text, "\n## Recent events\n")
			for _, ev := range events {
				fmt.Fprintf(&text, "- #%d [%s] %s\n", ev.Seq, ev.Kind, ev.Text)
			}
		}
	}
	// Active campaign threads.
	if s.continuity != nil {
		if threads, terr := s.continuity.ThreadList(campaign, "", true); terr == nil {
			b["active_threads"] = threads
			if len(threads) > 0 {
				fmt.Fprintf(&text, "\n## Active threads\n")
				for _, t := range threads {
					fmt.Fprintf(&text, "- [%s] %s (%s)", t.Kind, t.Title, t.Status)
					if t.NextPressure != "" {
						fmt.Fprintf(&text, " — pressure: %s", t.NextPressure)
					}
					text.WriteString("\n")
				}
			}
		}
	}
	// NPC knowledge coverage summary.
	if s.knowledge != nil {
		if health, kerr := s.knowledge.KnowledgeHealth(campaign); kerr == nil {
			b["npc_knowledge"] = health
			without := health["npcs_without_knowledge"]
			fmt.Fprintf(&text, "\n## NPC knowledge\n- %v items across %v NPCs; without knowledge: %v\n", health["total_items"], health["npcs_with_knowledge"], without)
		}
	}
	b["briefing"] = strings.TrimSpace(text.String())
	b["briefing_bytes"] = len(b["briefing"].(string))
	return b, nil
}

// SummarizeSession builds a deterministic session summary from decisions,
// clues and journal events; when apply is true it writes it into the session
// log entry (narrative_state.json).
func (s *StateService) SummarizeSession(campaign string, sessionNum int, apply bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	ctx := context.Background()
	state, serr := s.narrative.Load(ctx, campaign)
	if serr != nil || state == nil {
		state = &domain.NarrativeState{SchemaVersion: domain.SchemaVersionV2, CampaignID: campaign}
	}
	if sessionNum <= 0 {
		sessionNum = state.CurrentSession
	}
	if sessionNum <= 0 {
		sessionNum = 1
	}
	// Session log decisions.
	type decisionRow struct {
		Description string
		Choice      string
	}
	decisions := []decisionRow{}
	existingSummary := ""
	for _, rec := range state.SessionLog {
		if rec.SessionNum != sessionNum {
			continue
		}
		if rec.Summary != "" {
			existingSummary = rec.Summary
		}
		for _, d := range rec.KeyDecisions {
			decisions = append(decisions, decisionRow{d.Description, d.ChoiceMade})
		}
	}
	// Clues revealed this session.
	clues := []string{}
	for _, c := range state.RevealedClues {
		if c.SessionRevealed == sessionNum {
			clues = append(clues, c.Description)
		}
	}
	// Journal events for this session (or recent relevant events if none were
	// tagged with the session number).
	relevant := map[string]bool{
		"decision": true, "clue_revealed": true, "combat_end": true, "level_up": true,
		"spell_cast": true, "entity_state": true, "subclass": true, "feat": true,
		"travel": true, "downtime": true, "milestone": true, "handout": true,
		"character_created": true, "multiclass": true, "session_artifact": true,
	}
	eventTexts := []string{}
	seenText := map[string]bool{}
	addText := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || seenText[strings.ToLower(t)] {
			return
		}
		seenText[strings.ToLower(t)] = true
		eventTexts = append(eventTexts, t)
	}
	events, _ := s.store.QueryEvents(campaign, play.EventFilter{SessionNum: sessionNum, Limit: 300})
	for _, ev := range events {
		if relevant[ev.Kind] {
			addText(ev.Text)
		}
	}
	if len(events) == 0 {
		recent, _ := s.store.QueryEvents(campaign, play.EventFilter{Limit: 60, Visibility: play.VisibilityPlayer})
		for _, ev := range recent {
			if relevant[ev.Kind] {
				addText(ev.Text)
			}
		}
	}
	for _, d := range decisions {
		t := d.Description
		if d.Choice != "" {
			t += " -> " + d.Choice
		}
		addText(t)
	}
	for _, c := range clues {
		addText("Clue: " + c)
	}
	summary := fmt.Sprintf("Session %d: %s", sessionNum, strings.Join(eventTexts, "; "))
	if len(eventTexts) == 0 {
		summary = fmt.Sprintf("Session %d: no recorded events yet.", sessionNum)
	}
	if len(summary) > 1500 {
		summary = summary[:1497] + "..."
	}
	out := map[string]any{
		"campaign": campaign, "session_num": sessionNum, "summary": summary,
		"event_count": len(eventTexts), "applied": false, "existing_summary": existingSummary,
	}
	if apply {
		idx := -1
		for i := range state.SessionLog {
			if state.SessionLog[i].SessionNum == sessionNum {
				idx = i
				break
			}
		}
		if idx < 0 {
			state.SessionLog = append(state.SessionLog, domain.SessionRecord{SessionNum: sessionNum, Date: time.Now().UTC()})
			idx = len(state.SessionLog) - 1
		}
		if state.SessionLog[idx].Summary == "" {
			state.SessionLog[idx].Summary = summary
		} else if !strings.Contains(state.SessionLog[idx].Summary, summary) {
			state.SessionLog[idx].Summary = state.SessionLog[idx].Summary + " " + summary
		}
		if err := s.narrative.Save(ctx, state); err != nil {
			return nil, err
		}
		out["applied"] = true
		out["stored_summary"] = state.SessionLog[idx].Summary
		if s.store != nil {
			_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "session_summary", SessionNum: sessionNum, Text: summary, Visibility: play.VisibilityDM})
		}
	}
	return out, nil
}
