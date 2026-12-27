package services

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

// PlayerHookService generates personalized plot hooks for PCs
type PlayerHookService struct {
	charRepo  repository.CharacterRepository
	canonRepo repository.CanonRepository
}

// NewPlayerHookService creates a new player hook service
func NewPlayerHookService(charRepo repository.CharacterRepository, canonRepo repository.CanonRepository) *PlayerHookService {
	return &PlayerHookService{
		charRepo:  charRepo,
		canonRepo: canonRepo,
	}
}

// GenerateHooks creates personalized hooks for all characters in a campaign
func (s *PlayerHookService) GenerateHooks(ctx context.Context, campaignID string) ([]domain.CharacterHook, []string, error) {
	var warnings []string

	_, err := s.canonRepo.Load(campaignID)
	if err != nil {
		return nil, nil, fmt.Errorf("campaign not found: %w", err)
	}

	characters, err := s.charRepo.List(campaignID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to list characters: %w", err)
	}

	if len(characters) == 0 {
		return []domain.CharacterHook{}, []string{"no characters in campaign"}, nil
	}

	doc, _ := s.canonRepo.Load(campaignID)

	var hooks []domain.CharacterHook
	for _, char := range characters {
		hook, warn := s.generateHookForCharacter(char, doc)
		if warn != "" {
			warnings = append(warnings, warn)
		}
		hooks = append(hooks, hook)
	}

	return hooks, warnings, nil
}

func (s *PlayerHookService) generateHookForCharacter(char domain.Character, doc *domain.CanonDocument) (domain.CharacterHook, string) {
	archetype := classArchetype(char.Class)
	bg := normalizeBackground(char.Background)

	if bg == "" {
		return s.genericHook(char, doc), fmt.Sprintf("character %s has no background, using generic hook", char.Name)
	}

	template := s.selectTemplate(archetype, bg)
	canonRef := s.pickCanonReference(doc)

	hookText := fmt.Sprintf(template, char.Name, canonRef)
	connection := fmt.Sprintf("%s's %s background ties them to %s through their past experiences.", char.Name, char.Background, canonRef)

	return domain.CharacterHook{
		CharacterID:      char.Name, // using name as ID since Character doesn't have ID field
		CharacterName:    char.Name,
		Background:       char.Background,
		Class:            char.Class,
		Hook:             hookText,
		ConnectionToPlot: connection,
	}, ""
}

func classArchetype(class string) string {
	class = strings.ToLower(class)
	switch class {
	case "fighter", "barbarian", "paladin", "monk", "ranger",
		"guerrero", "barbaro", "monje", "explorador":
		return "martial"
	case "wizard", "sorcerer", "warlock", "cleric", "druid", "bard",
		"mago", "hechicero", "brujo", "clerigo", "druida", "bardo":
		return "caster"
	case "rogue", "picaro":
		return "skill"
	default:
		return "martial"
	}
}

func normalizeBackground(bg string) string {
	bg = strings.ToLower(strings.TrimSpace(bg))
	switch bg {
	case "soldier", "soldado":
		return "soldier"
	case "sage", "sabio":
		return "sage"
	case "acolyte", "acolito":
		return "acolyte"
	case "criminal":
		return "criminal"
	default:
		return bg
	}
}

func (s *PlayerHookService) selectTemplate(archetype, background string) string {
	// Four SRD-compatible backgrounds x three archetypes, two placeholders each
	// (character name, canon reference).
	templates := map[string]map[string]string{
		"soldier": {
			"martial": "%s's military past has drawn attention from agents tied to %s.",
			"caster":  "%s once served as a battle mage in a unit destroyed while defending %s.",
			"skill":   "%s's old regiment hired an informant who warned about %s; that informant has vanished.",
		},
		"sage": {
			"martial": "%s studied ancient warfare at an academy where a forbidden text about %s was kept.",
			"caster":  "%s's research into arcane lore connects their lineage to %s.",
			"skill":   "%s catalogued artifacts for a library, including a relic tied to %s.",
		},
		"criminal": {
			"martial": "%s's underground fighting ring was shut down by agents of %s.",
			"caster":  "%s once smuggled components for a client obsessed with %s.",
			"skill":   "%s's old crew pulled a heist that uncovered a map tied to %s.",
		},
		"acolyte": {
			"martial": "%s once guarded a shrine whose keepers spoke of %s.",
			"caster":  "%s received a blessing from an order devoted to %s.",
			"skill":   "%s served a temple archive and found a hidden record about %s.",
		},
	}

	bgTemplates, ok := templates[background]
	if !ok {
		return "%s's unique past is intertwined with the fate of %s and the unfolding story."
	}
	tmpl, ok := bgTemplates[archetype]
	if !ok {
		return bgTemplates["martial"]
	}
	return tmpl
}

func (s *PlayerHookService) pickCanonReference(doc *domain.CanonDocument) string {
	if doc == nil || len(doc.Entities) == 0 {
		return "the main plot"
	}

	// Prefer mcguffin, villain, or ally roles
	var candidates []string
	for _, e := range doc.Entities {
		if e.Role == "mcguffin" || e.Role == "villain" || e.Role == "ally" {
			candidates = append(candidates, e.Name)
		}
	}

	if len(candidates) == 0 {
		// Fall back to any named entity
		for _, e := range doc.Entities {
			if e.Name != "" {
				candidates = append(candidates, e.Name)
			}
		}
	}

	if len(candidates) == 0 {
		return "the main plot"
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	return candidates[rng.Intn(len(candidates))]
}

func (s *PlayerHookService) genericHook(char domain.Character, doc *domain.CanonDocument) domain.CharacterHook {
	canonRef := s.pickCanonReference(doc)
	hookText := fmt.Sprintf("A strange twist of fate has brought %s to the path of %s. Whether by chance or destiny, %s now holds a piece of the puzzle that others seek.", char.Name, canonRef, char.Name)
	connection := fmt.Sprintf("%s's journey as a %s connects them to %s through the unfolding events of the campaign.", char.Name, char.Class, canonRef)

	return domain.CharacterHook{
		CharacterID:      char.Name,
		CharacterName:    char.Name,
		Background:       char.Background,
		Class:            char.Class,
		Hook:             hookText,
		ConnectionToPlot: connection,
	}
}
