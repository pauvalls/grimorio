package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/compiler"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

// CharacterSheetExportService renders a character sheet as markdown (written to
// characters/<slug>.md so the campaign PDF picks it up) and optionally as a
// standalone PDF, including the selected campaign background.
type CharacterSheetExportService struct {
	baseDir     string
	chars       repository.CharacterRepository
	backgrounds *BackgroundService
	pdfEngine   string
}

// NewCharacterSheetExportService creates the export service.
func NewCharacterSheetExportService(baseDir string, chars repository.CharacterRepository, backgrounds *BackgroundService, pdfEngine string) *CharacterSheetExportService {
	return &CharacterSheetExportService{baseDir: baseDir, chars: chars, backgrounds: backgrounds, pdfEngine: pdfEngine}
}

// Export writes the character sheet markdown and, for pdf/both, a standalone PDF.
func (s *CharacterSheetExportService) Export(ctx context.Context, campaign, name, format string) (map[string]any, error) {
	if campaign == "" || name == "" {
		return nil, fmt.Errorf("campaign and name are required")
	}
	format = strings.ToLower(strings.TrimSpace(format))
	switch format {
	case "", "md", "markdown":
		format = "md"
	case "pdf", "both":
	default:
		return nil, fmt.Errorf("unsupported format %q (use md, pdf or both)", format)
	}
	ch, err := s.chars.Read(campaign, name)
	if err != nil {
		return nil, fmt.Errorf("character %q not found in campaign %s: %w", name, campaign, err)
	}
	var bg *domain.CampaignBackground
	warning := ""
	if s.backgrounds != nil {
		query := ch.BackgroundID
		if query == "" && ch.Background != "" {
			query = ch.Background
		}
		if query != "" {
			loaded, berr := s.backgrounds.Get(campaign, query)
			if berr == nil {
				bg = loaded
			} else if ch.BackgroundID != "" {
				warning = fmt.Sprintf("background %q not found; exporting sheet without background details", ch.BackgroundID)
			}
		}
	}

	md := RenderCharacterSheetMarkdown(ch, bg)
	slug := loreSlug(ch.Name)
	charDir := filepath.Join(s.baseDir, campaign, "characters")
	if err := os.MkdirAll(charDir, 0755); err != nil {
		return nil, err
	}
	mdAbs := filepath.Join(charDir, slug+".md")
	if err := os.WriteFile(mdAbs, []byte(md), 0644); err != nil {
		return nil, fmt.Errorf("write character sheet markdown: %w", err)
	}
	result := map[string]any{
		"campaign":      campaign,
		"character":     ch.Name,
		"format":        format,
		"markdown_path": filepath.Join(campaign, "characters", slug+".md"),
		"bytes":         len(md),
	}
	if ch.BackgroundID != "" {
		result["background_id"] = ch.BackgroundID
	}
	if warning != "" {
		result["warning"] = warning
	}
	if format == "pdf" || format == "both" {
		campaignDir := filepath.Join(s.baseDir, campaign)
		c := compiler.NewWithVersion(campaignDir, s.pdfEngine, 2)
		pdfAbs := filepath.Join(charDir, slug+".pdf")
		if _, perr := c.RenderStandalonePDF(ctx, md, "Character Sheet: "+ch.Name, pdfAbs); perr != nil {
			return nil, fmt.Errorf("render character sheet PDF: %w", perr)
		}
		result["pdf_path"] = filepath.Join(campaign, "characters", slug+".pdf")
	}
	return result, nil
}

// RenderCharacterSheetMarkdown builds the player-facing character sheet markdown.
func RenderCharacterSheetMarkdown(ch *domain.Character, bg *domain.CampaignBackground) string {
	var b strings.Builder
	titleName := ch.Name
	if titleName == "" {
		titleName = "Unnamed"
	}
	fmt.Fprintf(&b, "# Character Sheet: %s\n\n", titleName)
	line := strings.TrimSpace(fmt.Sprintf("%s %s Level %d", titleCase(ch.Race), titleCase(ch.Class), ch.Level))
	if ch.Background != "" {
		line += " | **Background:** " + ch.Background
		if ch.BackgroundID != "" {
			line += " (" + ch.BackgroundID + ")"
		}
	}
	if ch.Alignment != "" {
		line += " | **Alignment:** " + ch.Alignment
	}
	b.WriteString("**" + line + "**  \n")
	if ch.PlayerName != "" {
		fmt.Fprintf(&b, "**Player:** %s\n", ch.PlayerName)
	}
	b.WriteString("\n---\n\n")

	if bg != nil {
		fmt.Fprintf(&b, "## Campaign Background: %s\n\n", bg.Name)
		if bg.Pitch != "" {
			fmt.Fprintf(&b, "*%s*\n\n", bg.Pitch)
		}
		if bg.Description != "" {
			b.WriteString(bg.Description + "\n\n")
		}
		if bg.Feature.Name != "" {
			fmt.Fprintf(&b, "**Feature — %s:** %s\n\n", bg.Feature.Name, bg.Feature.Description)
		}
		if bg.Hook != "" {
			fmt.Fprintf(&b, "- **Hook:** %s\n", bg.Hook)
		}
		if bg.Trait != "" {
			fmt.Fprintf(&b, "- **Trait:** %s\n", bg.Trait)
		}
		if bg.Ideal != "" {
			fmt.Fprintf(&b, "- **Ideal:** %s\n", bg.Ideal)
		}
		if bg.Bond != "" {
			fmt.Fprintf(&b, "- **Bond:** %s\n", bg.Bond)
		}
		if bg.Flaw != "" {
			fmt.Fprintf(&b, "- **Flaw:** %s\n", bg.Flaw)
		}
		contact := bg.NPC
		if contact == "" {
			contact = bg.Prologue.NPC
		}
		loc := bg.Location
		if loc == "" {
			loc = bg.Prologue.Location
		}
		if contact != "" || loc != "" {
			fmt.Fprintf(&b, "- **Contact:** %s", fallbackText(contact, "—"))
			if loc != "" {
				fmt.Fprintf(&b, " — %s", loc)
			}
			b.WriteString("\n")
		}
		if bg.Handout.Title != "" {
			fmt.Fprintf(&b, "- **Background handout:** %s\n", bg.Handout.Title)
		}
		b.WriteString("\n---\n\n")
	}

	b.WriteString("## Statistics\n\n")
	fmt.Fprintf(&b, "| STR | DEX | CON | INT | WIS | CHA |\n")
	fmt.Fprintf(&b, "|-----|-----|-----|-----|-----|-----|\n")
	fmt.Fprintf(&b, "| %d (%+d) | %d (%+d) | %d (%+d) | %d (%+d) | %d (%+d) | %d (%+d) |\n\n",
		ch.Stats.STR, domain.CalculateModifier(ch.Stats.STR),
		ch.Stats.DEX, domain.CalculateModifier(ch.Stats.DEX),
		ch.Stats.CON, domain.CalculateModifier(ch.Stats.CON),
		ch.Stats.INT, domain.CalculateModifier(ch.Stats.INT),
		ch.Stats.WIS, domain.CalculateModifier(ch.Stats.WIS),
		ch.Stats.CHA, domain.CalculateModifier(ch.Stats.CHA))
	fmt.Fprintf(&b, "**HP:** %d/%d | **AC:** %d | **Proficiency Bonus:** +%d\n\n",
		ch.HP.Current, ch.HP.Maximum, ch.AC, ch.Proficiency)
	b.WriteString("---\n\n")

	skills := make([]string, 0, len(ch.Skills))
	for skill, ok := range ch.Skills {
		if ok {
			skills = append(skills, skill)
		}
	}
	sort.Strings(skills)
	if len(skills) > 0 || len(ch.Languages) > 0 {
		b.WriteString("## Skills and Languages\n\n")
		if len(skills) > 0 {
			b.WriteString("- **Skills:** " + strings.Join(skills, ", ") + "\n")
		}
		if len(ch.Languages) > 0 {
			b.WriteString("- **Languages:** " + strings.Join(ch.Languages, ", ") + "\n")
		}
		b.WriteString("\n---\n\n")
	}

	if len(ch.Features) > 0 {
		b.WriteString("## Features\n\n")
		for _, f := range ch.Features {
			label := f.Name
			if f.Source != "" {
				label += " (" + f.Source + ")"
			}
			if f.Description != "" {
				fmt.Fprintf(&b, "- **%s:** %s\n", label, f.Description)
			} else {
				fmt.Fprintf(&b, "- **%s**\n", label)
			}
		}
		b.WriteString("\n---\n\n")
	}

	if len(ch.Inventory) > 0 {
		b.WriteString("## Inventory\n\n")
		totalWeight := 0.0
		for _, it := range ch.Inventory {
			qty := it.Quantity
			if qty <= 0 {
				qty = 1
			}
			line := fmt.Sprintf("- %s", it.Name)
			if qty > 1 {
				line += fmt.Sprintf(" x%d", qty)
			}
			if it.Type != "" {
				line += " [" + it.Type + "]"
			}
			if it.Weight > 0 {
				line += fmt.Sprintf(" — %.1f lb", it.Weight*float64(qty))
			}
			if it.Container != "" {
				line += " (in " + it.Container + ")"
			}
			if it.Description != "" {
				line += ": " + it.Description
			}
			b.WriteString(line + "\n")
			totalWeight += it.Weight * float64(qty)
		}
		if totalWeight > 0 {
			fmt.Fprintf(&b, "\n**Total carried weight:** %.1f lb\n", totalWeight)
		}
		b.WriteString("\n---\n\n")
	}

	if len(ch.Spells) > 0 {
		b.WriteString("## Spells\n\n")
		for _, sp := range ch.Spells {
			level := "Cantrip"
			if sp.Level > 0 {
				level = fmt.Sprintf("Level %d", sp.Level)
			}
			line := fmt.Sprintf("- **%s** (%s)", sp.Name, level)
			if sp.Prepared {
				line += " — prepared"
			}
			if sp.School != "" {
				line += " — " + sp.School
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n---\n\n")
	}

	if ch.Personality.Backstory != "" || len(ch.BackstoryHooks) > 0 {
		b.WriteString("## Backstory\n\n")
		if ch.Personality.Backstory != "" {
			b.WriteString(ch.Personality.Backstory + "\n\n")
		}
		for _, h := range ch.BackstoryHooks {
			fmt.Fprintf(&b, "- %s\n", h)
		}
		b.WriteString("\n---\n\n")
	}

	if ch.Personality.Traits != nil || ch.Personality.Ideals != nil || ch.Personality.Bonds != nil || ch.Personality.Flaws != nil {
		b.WriteString("## Personality\n\n")
		writeList := func(label string, items []string) {
			if len(items) == 0 {
				return
			}
			fmt.Fprintf(&b, "**%s**\n\n", label)
			for _, item := range items {
				fmt.Fprintf(&b, "- %s\n", item)
			}
			b.WriteString("\n")
		}
		writeList("Traits", ch.Personality.Traits)
		writeList("Ideals", ch.Personality.Ideals)
		writeList("Bonds", ch.Personality.Bonds)
		writeList("Flaws", ch.Personality.Flaws)
		b.WriteString("---\n\n")
	}

	if len(ch.Secrets) > 0 || len(ch.Goals) > 0 {
		b.WriteString("## Secrets and Goals\n\n")
		for _, s := range ch.Secrets {
			fmt.Fprintf(&b, "- **Secret:** %s\n", s)
		}
		for _, g := range ch.Goals {
			fmt.Fprintf(&b, "- **Goal:** %s\n", g)
		}
		b.WriteString("\n---\n\n")
	}

	if len(ch.Relationships) > 0 {
		b.WriteString("## Relationships\n\n")
		for _, r := range ch.Relationships {
			fmt.Fprintf(&b, "- **%s** (%s, %+d)", r.EntityName, r.Type, r.Strength)
			if r.Notes != "" {
				b.WriteString(" — " + r.Notes)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func fallbackText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
