package services

import (
	"fmt"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// RelationshipInput is a relationship to create on character creation.
type RelationshipInput struct {
	NPC      string
	Type     string
	Strength int
	Notes    string
}

// CharacterCreationOptions configures lore-aware character creation.
type CharacterCreationOptions struct {
	Name          string
	PlayerName    string
	Race          string
	Class         string
	Level         int
	Background    string
	BackgroundID  string
	Alignment     string
	Concept       string
	Backstory     string
	Hook          string
	Secret        string
	Goal          string
	Subclass      string
	Relationships []RelationshipInput
}

// CharacterLoreService creates player characters with lore (hooks, secrets,
// goals, backstory, NPC relationships) and integrates them into the campaign
// canon and journal.
type CharacterLoreService struct {
	chars        repository.CharacterRepository
	canonRepo    repository.CanonRepository
	stateService *NarrativeStateService
	store        *play.Store
	charSvc      *CharacterService
	backgrounds  *BackgroundService
}

// NewCharacterLoreService creates the service.
func NewCharacterLoreService(chars repository.CharacterRepository, canonRepo repository.CanonRepository, stateService *NarrativeStateService, store *play.Store) *CharacterLoreService {
	return &CharacterLoreService{
		chars: chars, canonRepo: canonRepo, stateService: stateService, store: store,
		charSvc: NewCharacterService(chars),
	}
}

// SetBackgroundService wires campaign-background support into character creation.
func (s *CharacterLoreService) SetBackgroundService(b *BackgroundService) {
	s.backgrounds = b
}

func loreSlug(s string) string {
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
		return "pc"
	}
	return b.String()
}

// Create builds a full character sheet, adds lore and integrates the PC into
// canon (fact + timeline) and journal.
func (s *CharacterLoreService) Create(campaign string, opts CharacterCreationOptions) (*domain.Character, map[string]any, error) {
	if campaign == "" || opts.Name == "" {
		return nil, nil, fmt.Errorf("campaign and name are required")
	}
	class := strings.TrimSpace(opts.Class)
	if class == "" {
		return nil, nil, fmt.Errorf("class is required")
	}
	cls := rules5e.NormalizeClass(class)
	if cls == "" {
		return nil, nil, fmt.Errorf("unknown class %q", opts.Class)
	}
	level := opts.Level
	if level <= 0 {
		level = 1
	}
	if level > 20 {
		return nil, nil, fmt.Errorf("level must be between 1 and 20")
	}

	// Resolve an optional campaign background before building the sheet.
	var bg *domain.CampaignBackground
	if strings.TrimSpace(opts.BackgroundID) != "" {
		if s.backgrounds == nil {
			return nil, nil, fmt.Errorf("campaign backgrounds are not configured")
		}
		loaded, berr := s.backgrounds.Get(campaign, strings.TrimSpace(opts.BackgroundID))
		if berr != nil {
			return nil, nil, berr
		}
		bg = loaded
	}
	baseBackground := strings.ToLower(opts.Background)
	if bg != nil {
		// Campaign backgrounds carry their own skills/feature/equipment; keep
		// the generic sheet builder on a neutral background to avoid the
		// standard-list validation rejecting the campaign display name.
		baseBackground = ""
	}
	ch, err := s.charSvc.CreateCharacter(campaign, opts.Name, opts.Race, cls, level, baseBackground, strings.ToUpper(opts.Alignment))
	if err != nil {
		return nil, nil, err
	}
	if bg != nil {
		ch.Background = bg.Name
		ch.BackgroundID = bg.ID
		applyBackgroundMechanics(ch, bg)
	}
	ch.PlayerName = opts.PlayerName
	if strings.TrimSpace(opts.Subclass) != "" {
		chosen := strings.TrimSpace(opts.Subclass)
		desc := ""
		if details, derr := rules5e.ClassDetails(cls); derr == nil {
			for _, a := range details.Archetypes {
				if strings.EqualFold(a.Name, chosen) {
					chosen = a.Name
					desc = a.Description
					break
				}
			}
		}
		ch.Subclass = chosen
		if level >= 3 && desc != "" && !hasFeature(ch, chosen) {
			ch.Features = append(ch.Features, domain.Feature{Name: chosen, Description: desc, Source: "subclass", Level: 3})
		}
	}

	// Lore: generated defaults plus explicit overrides.
	hooks := s.charSvc.generateBackstoryHooks(cls, ch.Background, ch.Alignment)
	if bg != nil && strings.TrimSpace(bg.Hook) != "" {
		hooks = prependIfMissing(bg.Hook, hooks)
	}
	if opts.Hook != "" {
		hooks = prependIfMissing(opts.Hook, hooks)
	}
	if opts.Concept != "" {
		hooks = append(hooks, "Concept: "+opts.Concept)
	}
	secrets := s.charSvc.generateSecrets(ch.Background, ch.Alignment)
	if bg != nil && strings.TrimSpace(bg.Secret) != "" {
		secrets = prependIfMissing(bg.Secret, secrets)
	}
	if opts.Secret != "" {
		secrets = prependIfMissing(opts.Secret, secrets)
	}
	goals := s.charSvc.generateGoals(cls, ch.Alignment)
	if opts.Goal != "" {
		goals = prependIfMissing(opts.Goal, goals)
	}
	personality := s.charSvc.generatePersonalityDepth(cls, ch.Background, ch.Alignment)
	if bg != nil {
		if bg.Trait != "" {
			personality.Traits = append([]string{bg.Trait}, personality.Traits...)
		}
		if bg.Ideal != "" {
			personality.Ideals = append([]string{bg.Ideal}, personality.Ideals...)
		}
		if bg.Bond != "" {
			personality.Bonds = append([]string{bg.Bond}, personality.Bonds...)
		}
		if bg.Flaw != "" {
			personality.Flaws = append([]string{bg.Flaw}, personality.Flaws...)
		}
	}
	backstoryParts := []string{}
	if bg != nil && strings.TrimSpace(bg.Description) != "" {
		backstoryParts = append(backstoryParts, bg.Description)
	}
	if opts.Concept != "" {
		backstoryParts = append(backstoryParts, opts.Concept)
	}
	if opts.Backstory != "" {
		backstoryParts = append(backstoryParts, opts.Backstory)
	}
	if len(backstoryParts) > 0 {
		if personality.Backstory != "" {
			personality.Backstory = strings.Join(backstoryParts, " ") + " " + personality.Backstory
		} else {
			personality.Backstory = strings.Join(backstoryParts, " ")
		}
	}
	ch.BackstoryHooks = hooks
	ch.Secrets = secrets
	ch.Goals = goals
	ch.Personality = personality

	// Relationships (validated against canon NPCs when present).
	var canonDoc *domain.CanonDocument
	if s.canonRepo.Exists(campaign) {
		if doc, err := s.canonRepo.Load(campaign); err == nil {
			canonDoc = doc
		}
	}
	// Background contact relationship first, unless the caller used the same NPC.
	if bg != nil && strings.TrimSpace(bg.NPC) != "" {
		hasNPC := false
		for _, rel := range opts.Relationships {
			if strings.EqualFold(rel.NPC, bg.NPC) {
				hasNPC = true
				break
			}
		}
		if !hasNPC {
			ch.Relationships = append(ch.Relationships, backgroundRelationship(bg, canonDoc))
		}
	}
	for _, rel := range opts.Relationships {
		if rel.NPC == "" {
			continue
		}
		relType := strings.ToLower(strings.TrimSpace(rel.Type))
		if relType == "" {
			relType = "neutral"
		}
		if !ValidRelationshipType(relType) {
			return nil, nil, fmt.Errorf("invalid relationship type %q", rel.Type)
		}
		entityID, entityName := rel.NPC, rel.NPC
		if canonDoc != nil {
			for _, e := range canonDoc.Entities {
				if strings.EqualFold(e.ID, rel.NPC) || strings.EqualFold(e.Name, rel.NPC) {
					entityID, entityName = e.ID, e.Name
					break
				}
			}
		}
		ch.Relationships = append(ch.Relationships, domain.Relationship{
			EntityID: entityID, EntityName: entityName, EntityType: "npc",
			Type: relType, Strength: clampStrength(rel.Strength), Notes: rel.Notes, UpdatedAt: time.Now(),
		})
	}
	if err := s.chars.Save(ch); err != nil {
		return nil, nil, err
	}

	// Integrate into canon: fact + timeline + party state.
	if canonDoc == nil {
		canonDoc = &domain.CanonDocument{
			SchemaVersion: domain.SchemaVersionV2,
			CampaignID:    campaign,
			CreatedAt:     time.Now(),
			Facts:         []domain.CanonFact{},
			Entities:      []domain.CanonEntity{},
			Timeline:      []domain.CanonTimelineEvent{},
			Rules:         []domain.CanonRule{},
			Relationships: []domain.CanonRelationship{},
		}
	}
	now := time.Now()
	factID := "fact-pc-" + loreSlug(ch.Name)
	desc := strings.Join(nonEmpty([]string{opts.Concept, opts.Backstory}), " ")
	statement := fmt.Sprintf("Player character %s (level %d %s %s, background %s, alignment %s)", ch.Name, ch.Level, ch.Race, ch.Class, ch.Background, ch.Alignment)
	if desc != "" {
		statement += ": " + desc
	}
	if len(goals) > 0 {
		statement += ". Goal: " + goals[0]
	}
	if len(hooks) > 0 {
		statement += ". Hook: " + hooks[0]
	}
	foundFact := false
	for i := range canonDoc.Facts {
		if canonDoc.Facts[i].ID == factID {
			canonDoc.Facts[i].Statement = statement
			canonDoc.Facts[i].Source = "player_character"
			foundFact = true
			break
		}
	}
	if !foundFact {
		canonDoc.Facts = append(canonDoc.Facts, domain.CanonFact{
			ID: factID, Category: "character", Statement: statement,
			Source: "player_character", Immutable: false, CreatedAt: now,
		})
	}
	eventID := "evt-pc-" + loreSlug(ch.Name) + "-joined"
	timelineDesc := fmt.Sprintf("%s (%s %s, level %d) joined the campaign", ch.Name, ch.Race, ch.Class, ch.Level)
	if opts.Concept != "" {
		timelineDesc += " — " + opts.Concept
	}
	foundEvent := false
	for i := range canonDoc.Timeline {
		if canonDoc.Timeline[i].ID == eventID {
			canonDoc.Timeline[i].Description = timelineDesc
			canonDoc.Timeline[i].Timestamp = now.Format(time.RFC3339)
			foundEvent = true
			break
		}
	}
	if !foundEvent {
		canonDoc.Timeline = append(canonDoc.Timeline, domain.CanonTimelineEvent{
			ID: eventID, Timestamp: now.Format(time.RFC3339), Description: timelineDesc,
			Involved: []string{ch.Name}, IsRevealed: true,
		})
	}
	if canonDoc.PartyState == nil {
		canonDoc.PartyState = &domain.PartyState{
			PartyID: "party-1", CurrentLevel: ch.Level, XPTotal: 0,
			XPLedger: []domain.XPEntry{}, CompletedChapters: []string{}, CreatedAt: now, UpdatedAt: now,
		}
	}
	if ch.Level > canonDoc.PartyState.CurrentLevel {
		canonDoc.PartyState.CurrentLevel = ch.Level
	}
	canonDoc.PartyState.UpdatedAt = now
	canonDoc.UpdatedAt = now
	if err := s.canonRepo.Save(campaign, canonDoc); err != nil {
		return nil, nil, fmt.Errorf("failed to integrate character into canon: %w", err)
	}

	// Journal: public summary + DM-only lore with secrets.
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "character_created", SessionNum: 0,
			Text:       fmt.Sprintf("%s (%s %s, level %d) joined the party", ch.Name, ch.Race, ch.Class, ch.Level),
			Visibility: play.VisibilityPlayer, Refs: []string{ch.Name, factID},
			Data: map[string]any{"class": ch.Class, "race": ch.Race, "level": ch.Level, "goal": firstOrEmpty(goals), "hook": firstOrEmpty(hooks)},
		})
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "character_lore", SessionNum: 0,
			Text:       fmt.Sprintf("Lore for %s: secrets=%v goals=%v hooks=%v", ch.Name, secrets, goals, hooks),
			Visibility: play.VisibilityDM, Refs: []string{ch.Name},
			Data: map[string]any{"secrets": secrets, "goals": goals, "hooks": hooks, "backstory": ch.Personality.Backstory},
		})
	}

	result := map[string]any{
		"character":         ch,
		"canon_fact_id":     factID,
		"timeline_event_id": eventID,
		"lore": map[string]any{
			"hooks": ch.BackstoryHooks, "secrets": ch.Secrets, "goals": ch.Goals,
			"personality": ch.Personality,
		},
		"relationships": ch.Relationships,
	}
	if bg != nil {
		result["background"] = bg
		result["background_id"] = bg.ID
	}
	return ch, result, nil
}

func prependIfMissing(value string, list []string) []string {
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append([]string{value}, list...)
}

// applyBackgroundMechanics applies the light mechanical benefits of a campaign
// background to a freshly created character sheet.
func applyBackgroundMechanics(ch *domain.Character, bg *domain.CampaignBackground) {
	if ch.Skills == nil {
		ch.Skills = map[string]bool{}
	}
	for _, skill := range bg.Skills {
		if s := strings.TrimSpace(skill); s != "" {
			ch.Skills[s] = true
		}
	}
	if bg.Feature.Name != "" && !hasFeature(ch, bg.Feature.Name) {
		ch.Features = append(ch.Features, domain.Feature{
			Name: bg.Feature.Name, Description: bg.Feature.Description, Source: "background",
		})
	}
	if len(bg.EquipmentPack) > 0 {
		for _, item := range bg.EquipmentPack {
			name := strings.TrimSpace(item.Name)
			if name == "" {
				continue
			}
			typ := strings.TrimSpace(item.Type)
			if typ == "" {
				typ = "misc"
			}
			if idx := inventoryIndex(ch.Inventory, name); idx >= 0 {
				// Upgrade a class-provided item (e.g. the standard Backpack) with
				// the background pack metadata instead of duplicating it.
				if typ != "misc" && ch.Inventory[idx].Type == "misc" {
					ch.Inventory[idx].Type = typ
				}
				if item.Weight > 0 && ch.Inventory[idx].Weight == 0 {
					ch.Inventory[idx].Weight = item.Weight
				}
				if item.Description != "" && ch.Inventory[idx].Description == "" {
					ch.Inventory[idx].Description = item.Description
				}
				if item.Container != "" && ch.Inventory[idx].Container == "" {
					ch.Inventory[idx].Container = strings.TrimSpace(item.Container)
				}
				continue
			}
			qty := item.Quantity
			if qty <= 0 {
				qty = 1
			}
			ch.Inventory = append(ch.Inventory, domain.Item{
				Name: name, Description: item.Description, Quantity: qty,
				Type: typ, Weight: item.Weight, Container: strings.TrimSpace(item.Container),
			})
		}
	} else {
		for _, item := range bg.Equipment {
			name := strings.TrimSpace(item)
			if name == "" || inventoryHas(ch.Inventory, name) {
				continue
			}
			ch.Inventory = append(ch.Inventory, domain.Item{Name: name, Quantity: 1, Type: "misc"})
		}
	}
	for _, lang := range bg.Languages {
		if l := strings.TrimSpace(lang); l != "" && !containsFold(ch.Languages, l) {
			ch.Languages = append(ch.Languages, l)
		}
	}
}

// backgroundRelationship builds the PC↔NPC relationship implied by a campaign
// background, resolving the NPC against canon when available.
func backgroundRelationship(bg *domain.CampaignBackground, canonDoc *domain.CanonDocument) domain.Relationship {
	entityID, entityName := bg.NPC, bg.NPC
	if canonDoc != nil {
		for _, e := range canonDoc.Entities {
			if strings.EqualFold(e.ID, bg.NPC) || strings.EqualFold(e.Name, bg.NPC) {
				entityID, entityName = e.ID, e.Name
				break
			}
		}
	}
	relType := "ally"
	notes := bg.Hook
	if notes == "" {
		notes = bg.Bond
	}
	return domain.Relationship{
		EntityID: entityID, EntityName: entityName, EntityType: "npc",
		Type: relType, Strength: 2, Notes: notes, UpdatedAt: time.Now(),
	}
}

func inventoryHas(items []domain.Item, name string) bool {
	return inventoryIndex(items, name) >= 0
}

func inventoryIndex(items []domain.Item, name string) int {
	for i, it := range items {
		if strings.EqualFold(it.Name, name) {
			return i
		}
	}
	return -1
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

func nonEmpty(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return out
}

func firstOrEmpty(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}
