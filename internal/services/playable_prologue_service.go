package services

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/dm"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
)

// PrologueStartOptions configures the start of a playable prologue run.
type PrologueStartOptions struct {
	CharacterName  string
	CharacterNames []string
	BackgroundID   string
	Restart        bool
}

// PlayablePrologueService runs a short, roleplayable character prologue driven
// by the selected campaign background. State is persisted at
// <campaign>/state/prologue_run.json and every step is journaled.
type PlayablePrologueService struct {
	baseDir     string
	store       *play.Store
	backgrounds *BackgroundService
	chars       repository.CharacterRepository
	narrative   *NarrativeStateService
	lore        *LoreService
	expression  *ExpressionService
}

// NewPlayablePrologueService creates the service.
func NewPlayablePrologueService(
	baseDir string,
	store *play.Store,
	backgrounds *BackgroundService,
	chars repository.CharacterRepository,
	narrative *NarrativeStateService,
	lore *LoreService,
) *PlayablePrologueService {
	return &PlayablePrologueService{
		baseDir: baseDir, store: store, backgrounds: backgrounds,
		chars: chars, narrative: narrative, lore: lore,
	}
}

// SetExpressionService wires session_beat_plan integration for the chapter-1
// handoff produced when the prologue finishes.
func (s *PlayablePrologueService) SetExpressionService(e *ExpressionService) {
	s.expression = e
}

func (s *PlayablePrologueService) path(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "prologue_run.json")
}

// Load returns the persisted prologue run for a campaign.
func (s *PlayablePrologueService) Load(campaign string) (*domain.PrologueRun, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	data, err := os.ReadFile(s.path(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no prologue run for campaign %s; call prologue_start first", campaign)
		}
		return nil, fmt.Errorf("read prologue run: %w", err)
	}
	var run domain.PrologueRun
	if err := json.Unmarshal(data, &run); err != nil {
		return nil, fmt.Errorf("corrupt prologue run: %w", err)
	}
	if run.SchemaVersion == "" {
		run.SchemaVersion = domain.PrologueRunSchemaVersion
	}
	if run.CampaignID == "" {
		run.CampaignID = campaign
	}
	return &run, nil
}

func (s *PlayablePrologueService) save(run *domain.PrologueRun) error {
	if run == nil {
		return fmt.Errorf("prologue run is required")
	}
	run.SchemaVersion = domain.PrologueRunSchemaVersion
	run.UpdatedAt = time.Now().UTC()
	if err := run.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path(run.CampaignID)), 0755); err != nil {
		return err
	}
	return writeFileAtomic(s.path(run.CampaignID), mustJSONIndent(run))
}

// Start creates (or resumes) a playable prologue for a single character. It is
// idempotent while a run is active (or ready) unless restart is true.
func (s *PlayablePrologueService) Start(campaign, characterName, backgroundID string, restart bool) (*domain.PrologueRun, error) {
	return s.StartWithOptions(campaign, PrologueStartOptions{
		CharacterName: characterName,
		BackgroundID:  backgroundID,
		Restart:       restart,
	})
}

// StartWithOptions creates (or resumes) a playable prologue for one or more
// characters sharing one table timeline.
func (s *PlayablePrologueService) StartWithOptions(campaign string, opts PrologueStartOptions) (*domain.PrologueRun, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	names := dedupeCharacterNames(opts.CharacterName, opts.CharacterNames)
	if len(names) == 0 {
		return nil, fmt.Errorf("campaign and character are required")
	}
	if existing, err := s.Load(campaign); err == nil {
		if !opts.Restart {
			switch existing.Status {
			case "active", "ready":
				return existing, nil
			case "completed":
				return nil, fmt.Errorf("prologue for %s is already completed; pass restart=true to replay", strings.Join(existing.PartyCharacters(), ", "))
			}
		}
	}

	chars := make([]*domain.Character, 0, len(names))
	bgs := make([]*domain.CampaignBackground, 0, len(names))
	langs := make([]string, 0, len(names))
	for _, name := range names {
		ch, err := s.chars.Read(campaign, name)
		if err != nil {
			return nil, fmt.Errorf("character %q not found in campaign %s: %w", name, campaign, err)
		}
		explicit := ""
		if len(names) == 1 {
			explicit = opts.BackgroundID
		}
		bg, lang, err := s.resolveBackground(campaign, ch, explicit)
		if err != nil {
			return nil, err
		}
		chars = append(chars, ch)
		bgs = append(bgs, bg)
		langs = append(langs, lang)
	}

	now := time.Now().UTC()
	var beats []domain.PrologueBeat
	if len(chars) == 1 {
		beats = buildPrologueBeats(chars[0], bgs[0], langs[0])
	} else {
		beats = buildMultiPrologueBeats(chars, bgs, langs)
	}
	handout := bgs[0].Handout
	run := &domain.PrologueRun{
		SchemaVersion:  domain.PrologueRunSchemaVersion,
		CampaignID:     campaign,
		Character:      chars[0].Name,
		Characters:     names,
		BackgroundID:   bgs[0].ID,
		BackgroundName: bgs[0].Name,
		ArtPrompt:      bgs[0].ArtPrompt,
		Handout:        &handout,
		Status:         "active",
		CurrentBeat:    0,
		Beats:          beats,
		StartedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.save(run); err != nil {
		return nil, err
	}

	first := run.Current()
	if s.store != nil {
		location := ""
		if first != nil {
			location = first.Location
		}
		_, _ = s.store.UpdateState(campaign, func(st *play.LiveState) error {
			st.SessionNum = 0
			st.Focus = "prologue"
			st.Scene = play.SceneState{
				ID:       "prologue",
				Location: location,
				Goal:     firstGoal(first),
				Tags:     []string{"prologue"},
			}
			return nil
		})
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "prologue_started", SessionNum: 0,
			Actor:      chars[0].Name,
			Text:       fmt.Sprintf("Prologue begins for %s (%s)", strings.Join(names, ", "), bgs[0].Name),
			Visibility: play.VisibilityPlayer,
			Refs:       append([]string{names[0], bgs[0].ID}, names[1:]...),
			Data: map[string]any{
				"background_id": bgs[0].ID,
				"background":    bgs[0].Name,
				"characters":    names,
				"beats":         len(beats),
			},
		})
	}
	return run, nil
}

// Get returns the current run and active beat state.
func (s *PlayablePrologueService) Get(campaign string) (*domain.PrologueRun, error) {
	return s.Load(campaign)
}

// Respond records the player's action for the active beat and journals it.
// It does not advance the beat; call Advance after narrating the outcome.
func (s *PlayablePrologueService) Respond(campaign, playerText, outcome string) (*domain.PrologueRun, error) {
	return s.RespondWithActor(campaign, playerText, outcome, "")
}

// RespondWithActor records the player's action attributed to a specific
// character (optional; defaults to the beat focus or lead character).
func (s *PlayablePrologueService) RespondWithActor(campaign, playerText, outcome, actor string) (*domain.PrologueRun, error) {
	playerText = strings.TrimSpace(playerText)
	if playerText == "" {
		return nil, fmt.Errorf("player_text is required")
	}
	run, err := s.Load(campaign)
	if err != nil {
		return nil, err
	}
	if run.Status != "active" {
		return nil, fmt.Errorf("prologue is %s; no active beat to respond to", run.Status)
	}
	beat := run.Current()
	if beat == nil {
		return nil, fmt.Errorf("no active beat; call prologue_finish")
	}
	actor = strings.TrimSpace(actor)
	if actor != "" {
		if !containsFold(run.PartyCharacters(), actor) {
			return nil, fmt.Errorf("character %q is not part of this prologue run", actor)
		}
	} else {
		actor = beat.Character
		if actor == "" {
			actor = run.Character
		}
	}
	beat.Actor = actor
	beat.PlayerText = playerText
	if strings.TrimSpace(outcome) != "" {
		beat.Outcome = strings.TrimSpace(outcome)
	}
	if err := s.save(run); err != nil {
		return nil, err
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "prologue_roleplay", SessionNum: 0,
			Actor:      actor,
			Text:       playerText,
			Visibility: play.VisibilityPlayer,
			Refs:       []string{actor, run.BackgroundID},
			Data: map[string]any{
				"beat":     beat.Order,
				"kind":     beat.Kind,
				"title":    beat.Title,
				"actor":    actor,
				"outcome":  beat.Outcome,
				"location": beat.Location,
			},
		})
	}
	return run, nil
}

// Advance closes the active beat and activates the next one. When the last
// beat is closed the run becomes "ready" for prologue_finish.
func (s *PlayablePrologueService) Advance(campaign, notes string) (*domain.PrologueRun, error) {
	run, err := s.Load(campaign)
	if err != nil {
		return nil, err
	}
	if run.Status == "completed" {
		return nil, fmt.Errorf("prologue is already completed")
	}
	if run.Status == "ready" || run.CurrentBeat >= len(run.Beats) {
		return nil, fmt.Errorf("all prologue beats are done; call prologue_finish")
	}
	beat := run.Current()
	beat.Status = "done"
	if notes = strings.TrimSpace(notes); notes != "" {
		if beat.Outcome == "" {
			beat.Outcome = notes
		} else {
			beat.Outcome += " " + notes
		}
	}
	run.CurrentBeat++
	if run.CurrentBeat < len(run.Beats) {
		run.Beats[run.CurrentBeat].Status = "active"
	} else {
		run.Status = "ready"
	}
	if err := s.save(run); err != nil {
		return nil, err
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "prologue_beat", SessionNum: 0,
			Actor:      run.Character,
			Text:       fmt.Sprintf("Prologue beat %d completed: %s", beat.Order, beat.Title),
			Visibility: play.VisibilityPlayer,
			Refs:       []string{run.Character, run.BackgroundID},
			Data:       map[string]any{"beat": beat.Order, "status": run.Status},
		})
	}
	return run, nil
}

// Finish closes the prologue, records decisions, builds the chapter-1 beat
// plan handoff and opens session 1.
func (s *PlayablePrologueService) Finish(campaign, summary string, decisions []string, location string, force bool) (*domain.PrologueRun, *play.LiveState, error) {
	run, err := s.Load(campaign)
	if err != nil {
		return nil, nil, err
	}
	if run.Status == "completed" {
		live, _ := s.store.LoadState(campaign)
		return run, live, nil
	}
	if run.Status != "ready" && !force {
		return nil, nil, fmt.Errorf("prologue still has pending beats (%d/%d done); advance them or pass force=true", run.CurrentBeat, len(run.Beats))
	}
	now := time.Now().UTC()
	for i := range run.Beats {
		run.Beats[i].Status = "done"
	}
	run.CurrentBeat = len(run.Beats)
	run.Status = "completed"
	run.Summary = strings.TrimSpace(summary)
	decisions = nonEmpty(decisions)
	run.Decisions = decisions
	run.CompletedAt = &now

	finalLocation := strings.TrimSpace(location)
	if finalLocation == "" {
		for i := len(run.Beats) - 1; i >= 0; i-- {
			if run.Beats[i].Location != "" {
				finalLocation = run.Beats[i].Location
				break
			}
		}
	}
	run.Handoff = s.buildHandoff(campaign, run, finalLocation)
	if err := s.save(run); err != nil {
		return nil, nil, err
	}

	if s.lore != nil {
		for i, d := range decisions {
			id := fmt.Sprintf("prologue-dec-%d-%s", i+1, loreSlug(run.Character))
			_, _ = s.lore.RecordDecision(campaign, id, d, d, "prologue", play.VisibilityPlayer)
		}
	}
	if s.narrative != nil && finalLocation != "" {
		if st, nerr := s.narrative.Load(context.Background(), campaign); nerr == nil && st != nil {
			st.CurrentLocation = finalLocation
			_ = s.narrative.Save(context.Background(), st)
		}
	}

	var live *play.LiveState
	if s.store != nil {
		live, _ = s.store.UpdateState(campaign, func(st *play.LiveState) error {
			st.SessionNum = 1
			st.Focus = "chapter-1"
			st.Scene = play.SceneState{
				ID:       "chapter-1",
				Location: finalLocation,
				Goal:     "Chapter 1",
				Tags:     []string{"chapter-1"},
			}
			return nil
		})
		text := run.Summary
		if text == "" {
			text = fmt.Sprintf("Prologue complete for %s", run.Character)
		}
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "prologue_completed", SessionNum: 1,
			Actor:      run.Character,
			Text:       text,
			Visibility: play.VisibilityPlayer,
			Refs:       []string{run.Character, run.BackgroundID},
			Data: map[string]any{
				"decisions":  decisions,
				"location":   finalLocation,
				"beats":      len(run.Beats),
				"characters": run.PartyCharacters(),
			},
		})
	}
	return run, live, nil
}

// buildHandoff derives the chapter-1 opener and records a session beat plan via
// expression_service when wired.
func (s *PlayablePrologueService) buildHandoff(campaign string, run *domain.PrologueRun, finalLocation string) *domain.PrologueHandoff {
	lead := run.Character
	if len(run.PartyCharacters()) > 0 {
		lead = run.Character
	}
	loc := finalLocation
	if loc == "" {
		loc = "the road ahead"
	}
	summary := run.Summary
	if summary == "" {
		summary = fmt.Sprintf("%s completed the prologue.", lead)
	}
	npc := ""
	hook := ""
	if s.backgrounds != nil && run.BackgroundID != "" {
		if bg, err := s.backgrounds.Get(campaign, run.BackgroundID); err == nil && bg != nil {
			npc = firstNonEmpty(bg.Prologue.NPC, bg.NPC)
			hook = bg.Hook
		}
	}
	opener := fmt.Sprintf("opener: %s arrives at %s; carry over the prologue outcome — %s", lead, loc, summary)
	if hook != "" {
		opener += " (hook: " + hook + ")"
	}
	beats := []string{
		opener,
		fmt.Sprintf("exploration: reveal one detail of %s that points toward the campaign's main thread", loc),
		fmt.Sprintf("social: bring back %s with a reaction to the prologue decision", firstNonEmpty(npc, "a prologue contact")),
		fmt.Sprintf("complication: tighten the background hook — %s", firstNonEmpty(hook, "the first thread from the prologue")),
		"climax: force the first meaningful choice of chapter 1",
		"cliffhanger: end on the campaign's main question",
	}
	handoff := &domain.PrologueHandoff{
		Location:       loc,
		Character:      lead,
		Summary:        summary,
		Chapter1Opener: opener,
		BeatPlan:       beats,
	}
	if s.expression != nil {
		if plan, err := s.expression.SessionBeatPlan(campaign, beats, true); err == nil && plan != nil {
			if list, ok := plan["beats"].([]string); ok {
				handoff.BeatPlan = list
			}
		}
	}
	return handoff
}

// resolveBackground picks the campaign background for a character, falling back
// to a light generic kit built from the character's own background/class.
func (s *PlayablePrologueService) resolveBackground(campaign string, ch *domain.Character, backgroundID string) (*domain.CampaignBackground, string, error) {
	lang := "en"
	if s.backgrounds != nil {
		if col, err := s.backgrounds.List(campaign); err == nil && col != nil && col.Language != "" {
			lang = normalizeBackgroundLang(col.Language)
		}
		query := strings.TrimSpace(backgroundID)
		if query == "" {
			query = ch.BackgroundID
		}
		if query == "" && ch.Background != "" {
			query = ch.Background
		}
		if query != "" {
			if bg, err := s.backgrounds.Get(campaign, query); err == nil {
				return bg, normalizeBackgroundLang(lang), nil
			}
			if strings.TrimSpace(backgroundID) != "" {
				return nil, lang, fmt.Errorf("background %q not found in campaign %s", backgroundID, campaign)
			}
		}
	}
	if strings.TrimSpace(backgroundID) != "" {
		return nil, lang, fmt.Errorf("background %q not found in campaign %s", backgroundID, campaign)
	}
	return fallbackCharacterBackground(ch, lang), lang, nil
}

// fallbackCharacterBackground keeps prologue_start usable for characters built
// with standard backgrounds or for legacy campaigns without backgrounds.json.
func fallbackCharacterBackground(ch *domain.Character, lang string) *domain.CampaignBackground {
	name := strings.TrimSpace(ch.Background)
	if name == "" {
		name = "adventurer"
	}
	id := normalizeBackgroundID(name)
	if !domain.IsValidKebabCase(id) {
		id = "adventurer"
	}
	displayName := titleWords(strings.ReplaceAll(name, "-", " "))
	class := titleWords(strings.ReplaceAll(ch.Class, "-", " "))
	if lang == "es" {
		return &domain.CampaignBackground{
			ID: id, Name: displayName,
			Pitch:       fmt.Sprintf("%s con un pasado que todavía pesa.", displayName),
			Description: fmt.Sprintf("Un personaje de trasfondo %s que llega al umbral de la historia.", displayName),
			Hook:        "Una carta sin firma te cita en el lugar donde empieza todo.",
			Prologue: domain.BackgroundPrologue{
				Title:     "El Umbral",
				Scene:     fmt.Sprintf("La tarde cae sobre el lugar. %s, un %s, reconoce el olor de una historia que está por empezar.", ch.Name, class),
				Situation: "Un mensajero sin nombre te observa desde la esquina y espera tu reacción.",
				Prompt:    "¿Qué hacés?",
				Stakes:    "Alguien está midiendo lo que sos capaz de hacer.",
				CheckDC:   10,
			},
		}
	}
	return &domain.CampaignBackground{
		ID: id, Name: displayName,
		Pitch:       fmt.Sprintf("%s with a past that still weighs on them.", displayName),
		Description: fmt.Sprintf("A %s character arriving at the threshold of the story.", displayName),
		Hook:        "An unsigned letter summons you to the place where everything begins.",
		Prologue: domain.BackgroundPrologue{
			Title:     "The Threshold",
			Scene:     fmt.Sprintf("Dusk settles over the square. %s, a %s, catches the scent of a story about to begin.", ch.Name, class),
			Situation: "A nameless messenger watches from the corner and waits for your move.",
			Prompt:    "What do you do?",
			Stakes:    "Someone is measuring what you are capable of.",
			CheckDC:   10,
		},
	}
}

// buildPrologueBeats derives the 3-beat roleplay prologue from the background
// kit. Beats are prompts, not menus.
func buildPrologueBeats(ch *domain.Character, bg *domain.CampaignBackground, lang string) []domain.PrologueBeat {
	location := firstNonEmpty(bg.Prologue.Location, bg.Location)
	npc := firstNonEmpty(bg.Prologue.NPC, bg.NPC)
	title := firstNonEmpty(bg.Prologue.Title, bg.Name)
	scene := firstNonEmpty(bg.Prologue.Scene, bg.Description)
	situation := firstNonEmpty(bg.Prologue.Situation, bg.Description)
	prompt := firstNonEmpty(bg.Prologue.Prompt, defaultProloguePrompt(lang))
	stakes := firstNonEmpty(bg.Prologue.Stakes, defaultPrologueStakes(lang))
	hook := firstNonEmpty(bg.Hook, defaultPrologueHook(lang, location))
	dmNotes := buildBackgroundDMNotes(bg)

	checkSkill := bg.Prologue.CheckSkill
	checkDC := bg.Prologue.CheckDC
	if checkSkill == "" && len(bg.Skills) > 0 {
		checkSkill = bg.Skills[0]
	}
	if checkDC <= 0 {
		checkDC = 10
	}

	opening := domain.PrologueBeat{
		Order: 1, Kind: "opening", Title: title,
		Scene:       scene,
		SceneChunks: splitSceneChunks(scene),
		Goal:        openingGoal(lang, npc, title),
		Prompt:      prompt,
		Location:    location, NPC: npc, Stakes: stakes,
		SuggestedSkill: checkSkill, SuggestedDC: checkDC,
		DMNotes: dmNotes,
		Status:  "active",
	}

	roleplayPrompt := defaultProloguePrompt(lang)
	if npc != "" {
		roleplayPrompt = questionToNPC(lang, npc)
	}
	roleplay := domain.PrologueBeat{
		Order: 2, Kind: "roleplay",
		Title:       roleplayTitle(lang),
		Scene:       situation,
		SceneChunks: splitSceneChunks(situation),
		Goal:        roleplayGoal(lang, npc),
		Prompt:      roleplayPrompt,
		Location:    location, NPC: npc, Stakes: stakes,
		SuggestedSkill: checkSkill, SuggestedDC: checkDC + 1,
		DMNotes: dmNotes,
		Status:  "pending",
	}

	transitionScene := hook
	if !strings.Contains(transitionScene, ch.Name) && scene == "" {
		transitionScene = ch.Name + ": " + transitionScene
	}
	transition := domain.PrologueBeat{
		Order: 3, Kind: "transition",
		Title:       transitionTitle(lang),
		Scene:       transitionScene,
		SceneChunks: splitSceneChunks(transitionScene),
		Goal:        transitionGoal(lang),
		Prompt:      transitionPrompt(lang, ch.Name),
		Location:    location, NPC: npc,
		DMNotes: transitionDMNotes(lang),
		Status:  "pending",
	}
	return []domain.PrologueBeat{opening, roleplay, transition}
}

// buildMultiPrologueBeats gives each character their own opening beat, then a
// shared roleplay beat and a shared transition beat on the same timeline.
func buildMultiPrologueBeats(chars []*domain.Character, bgs []*domain.CampaignBackground, langs []string) []domain.PrologueBeat {
	beats := make([]domain.PrologueBeat, 0, len(chars)+2)
	for i := range chars {
		kit := buildPrologueBeats(chars[i], bgs[i], langs[i])
		opening := kit[0]
		opening.Character = chars[i].Name
		beats = append(beats, opening)
	}
	shared := buildPrologueBeats(chars[0], bgs[0], langs[0])
	for _, b := range shared[1:] {
		b.Character = ""
		beats = append(beats, b)
	}
	for i := range beats {
		beats[i].Order = i + 1
		if i == 0 {
			beats[i].Status = "active"
		} else {
			beats[i].Status = "pending"
		}
	}
	return beats
}

// splitSceneChunks splits narration into short TTS-friendly chunks.
func splitSceneChunks(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	chunks := dm.SplitIntoChunks(text, 180)
	out := make([]string, 0, len(chunks))
	for _, ch := range chunks {
		if t := strings.TrimSpace(ch.Text); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func dedupeCharacterNames(single string, list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list)+1)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, name)
	}
	add(single)
	for _, n := range list {
		add(n)
	}
	return out
}

func buildBackgroundDMNotes(bg *domain.CampaignBackground) string {
	parts := []string{}
	if bg.Secret != "" {
		parts = append(parts, "Secret: "+bg.Secret)
	}
	if bg.Flaw != "" {
		parts = append(parts, "Leverage (flaw): "+bg.Flaw)
	}
	if bg.Bond != "" {
		parts = append(parts, "Bond: "+bg.Bond)
	}
	return strings.Join(parts, " | ")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstGoal(beat *domain.PrologueBeat) string {
	if beat == nil {
		return ""
	}
	return beat.Goal
}

func defaultProloguePrompt(lang string) string {
	if lang == "es" {
		return "¿Qué hacés?"
	}
	return "What do you do?"
}

func defaultPrologueStakes(lang string) string {
	if lang == "es" {
		return "Lo que decidas ahora abrirá o cerrará puertas."
	}
	return "What you decide now will open or close doors."
}

func defaultPrologueHook(lang, location string) string {
	loc := location
	if loc == "" {
		if lang == "es" {
			loc = "el lugar"
		} else {
			loc = "the place"
		}
	}
	if lang == "es" {
		return fmt.Sprintf("Una carta sin firma te espera en %s, y el camino hacia la historia principal empieza ahí.", loc)
	}
	return fmt.Sprintf("An unsigned letter waits for you in %s, and the road into the main story starts there.", loc)
}

func openingGoal(lang, npc, title string) string {
	if lang == "es" {
		if npc != "" {
			return fmt.Sprintf("Conocer a %s y establecer las apuestas de «%s».", npc, title)
		}
		return fmt.Sprintf("Abrir «%s» y establecer las apuestas.", title)
	}
	if npc != "" {
		return fmt.Sprintf("Meet %s and establish the stakes of \"%s\".", npc, title)
	}
	return fmt.Sprintf("Open \"%s\" and establish the stakes.", title)
}

func roleplayTitle(lang string) string {
	if lang == "es" {
		return "La Elección"
	}
	return "The Choice"
}

func roleplayGoal(lang, npc string) string {
	if lang == "es" {
		if npc != "" {
			return fmt.Sprintf("Responder a %s y comprometerse con algo.", npc)
		}
		return "Reaccionar a la situación y comprometerse con algo."
	}
	if npc != "" {
		return fmt.Sprintf("Respond to %s and commit to something.", npc)
	}
	return "React to the situation and commit to something."
}

func questionToNPC(lang, npc string) string {
	if lang == "es" {
		return fmt.Sprintf("¿Qué le decís a %s, y qué le ofrecés o le exigís?", npc)
	}
	return fmt.Sprintf("What do you say to %s, and what do you offer or demand?", npc)
}

func transitionTitle(lang string) string {
	if lang == "es" {
		return "El Camino por Delante"
	}
	return "The Road Ahead"
}

func transitionGoal(lang string) string {
	if lang == "es" {
		return "Dar el paso hacia el primer capítulo de la campaña."
	}
	return "Step toward the campaign's first chapter."
}

func transitionPrompt(lang, character string) string {
	if lang == "es" {
		return fmt.Sprintf("¿Cómo da %s su primer paso hacia la historia principal?", character)
	}
	return fmt.Sprintf("How does %s take their first step into the main story?", character)
}

func transitionDMNotes(lang string) string {
	if lang == "es" {
		return "Cuando el jugador responda, llamá a prologue_finish para abrir la sesión 1."
	}
	return "When the player answers, call prologue_finish to open session 1."
}

func titleWords(s string) string {
	parts := strings.Fields(s)
	for i, p := range parts {
		if p == "" {
			continue
		}
		r := []rune(p)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		parts[i] = string(r)
	}
	return strings.Join(parts, " ")
}
