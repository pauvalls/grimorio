package commands

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/repository"
	"github.com/pauvalls/grimorio/internal/services"
	"github.com/urfave/cli/v2"
)

func newLintService(t *testing.T) (*services.CampaignService, string) {
	t.Helper()
	baseDir := t.TempDir()
	svc := services.NewCampaignService(
		repository.NewMemoryCampaignRepository(), repository.NewMemoryActRepository(), repository.NewMemoryCharacterRepository(),
		repository.NewMemoryNPCRepository(), repository.NewMemoryQuestRepository(), repository.NewMemoryCanonRepository(),
		repository.NewMemoryMonsterRepository(), baseDir, "",
	)
	if _, err := svc.CreateCampaign("lint-campaign", "Lint Campaign", "setting", ""); err != nil {
		t.Fatal(err)
	}
	areas := make([]services.ChapterOutlineArea, 0, 8)
	for i := 1; i <= 8; i++ {
		next := i + 1
		if next > 8 {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = 8
		}
		areas = append(areas, services.ChapterOutlineArea{
			ID: fmt.Sprintf("%d", i), Name: fmt.Sprintf("Area %d", i), Summary: "Scene",
			Connections: []string{fmt.Sprintf("%d", next), fmt.Sprintf("%d", prev)}, WordBudget: 450,
		})
	}
	if res, err := svc.SaveChapterOutline(&services.ChapterOutline{
		CampaignID: "lint-campaign", ChapterNum: 1, Title: "Lint Chapter",
		Areas: areas, TotalWordBudget: 3600,
	}); err != nil || !res.Validation.Valid {
		t.Fatalf("seed outline: %v %+v", err, res)
	}
	return svc, baseDir
}

func lintAreas(start, end, total int) string {
	var sb strings.Builder
	sb.WriteString("## Areas\n\n")
	filler := strings.Repeat("word ", 170)
	for i := start; i <= end; i++ {
		next := i + 1
		if next > total {
			next = 1
		}
		prev := i - 1
		if prev < 1 {
			prev = total
		}
		fmt.Fprintf(&sb, "### Area %d: Room %d\n\n***Room %d.***\n\n", i, i, i)
		fmt.Fprintf(&sb, "> **Read-Aloud Text:** *%s*\n\n", filler)
		fmt.Fprintf(&sb, "**Description:** %s\n\n", filler)
		sb.WriteString("**Creatures:**\n- 1 **Goblin**\n\n**Treasure:**\n- **XP:** 50 XP\n- **Coin:** 10 gp\n\n")
		fmt.Fprintf(&sb, "**Connections:**\n- → Area %d\n- ← Area %d\n\n", next, prev)
		sb.WriteString("**Secrets and Traps:**\n- **Detect:** Perception DC 12\n\n**Development:**\n- If they attack: they fight.\n\n")
	}
	return sb.String()
}

func TestLintChapterCLIJSONAndExitCodes(t *testing.T) {
	svc, _ := newLintService(t)
	newApp := func() *cli.App {
		return &cli.App{
			Commands:       []*cli.Command{NewLintChapterCommandWithService(svc)},
			ExitErrHandler: func(_ *cli.Context, _ error) {},
		}
	}
	// Invalid draft -> exit 1 with JSON structured issues.
	if _, err := svc.SaveChapterPart("lint-campaign", 1, "opener", "# Cap\n\nShort."); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runTestApp(t, newApp(), "lint-chapter", "--campaign", "lint-campaign", "--chapter", "1", "--json")
	if code := exitCodeFrom(err); code != 1 {
		t.Fatalf("invalid chapter exit code = %d, err=%v", code, err)
	}
	var invalid map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &invalid); jerr != nil {
		t.Fatalf("invalid chapter JSON: %v\n%s", jerr, stdout)
	}
	if invalid["valid"] != false || invalid["source"] != "draft" || invalid["issues"] == nil {
		t.Fatalf("unexpected invalid lint JSON: %+v", invalid)
	}

	// Valid chapter parts -> lint exits 0.
	if _, err := svc.SaveChapterPart("lint-campaign", 1, "opener", "# Chapter 1\n\n***Trait.***\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("lint-campaign", 1, "areas-1", lintAreas(1, 4, 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("lint-campaign", 1, "areas-2", lintAreas(5, 8, 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveChapterPart("lint-campaign", 1, "closing", "## Cierre\n\nDone.\n"); err != nil {
		t.Fatal(err)
	}
	stdout, _, err = runTestApp(t, newApp(), "lint-chapter", "--campaign", "lint-campaign", "--chapter", "1", "--json")
	if err != nil {
		t.Fatalf("valid lint error: %v\n%s", err, stdout)
	}
	var valid map[string]any
	if jerr := json.Unmarshal([]byte(stdout), &valid); jerr != nil {
		t.Fatalf("valid JSON: %v", jerr)
	}
	if valid["valid"] != true || valid["source"] != "draft" {
		t.Fatalf("expected valid draft lint: %+v", valid)
	}
	// Text output and missing args.
	if _, _, err := runTestApp(t, newApp(), "lint-chapter", "--campaign", "lint-campaign", "--chapter", "1"); err != nil {
		t.Fatalf("text lint error: %v", err)
	}
	if _, _, err := runTestApp(t, newApp(), "lint-chapter", "--campaign", "lint-campaign"); exitCodeFrom(err) != 2 {
		t.Fatalf("expected usage exit 2 for missing chapter, got %v", err)
	}
}
