package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
	fsrepo "github.com/pauvalls/grimorio/internal/repository/fs"
	"github.com/pauvalls/grimorio/internal/services"
	"github.com/urfave/cli/v2"
)

// NewLintChapterCommandWithService builds the `lint-chapter` CLI command with
// an injected CampaignService (used by tests and by the filesystem wrapper).
func NewLintChapterCommandWithService(svc *services.CampaignService) *cli.Command {
	return &cli.Command{
		Name:      "lint-chapter",
		Usage:     "Deterministically lint a chapter draft or final chapter (structured issues, read-only)",
		ArgsUsage: "--campaign <campaign> --chapter <number>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "campaign", Aliases: []string{"c"}, Usage: "Campaign id (kebab-case)"},
			&cli.IntFlag{Name: "chapter", Aliases: []string{"n"}, Value: -1, Usage: "Chapter number (0 for prologue)"},
			&cli.BoolFlag{Name: "json", Aliases: []string{"j"}, Usage: "Emit machine-readable JSON"},
		},
		Action: func(c *cli.Context) error {
			campaign := c.String("campaign")
			chapter := c.Int("chapter")
			if campaign == "" && c.NArg() >= 1 {
				campaign = c.Args().First()
			}
			if chapter < 0 && c.NArg() >= 2 {
				if _, err := fmt.Sscanf(c.Args().Get(1), "%d", &chapter); err != nil {
					return cli.Exit("invalid chapter number", 2)
				}
			}
			if campaign == "" || chapter < 0 {
				return cli.Exit("campaign and chapter are required (use --campaign X --chapter N)", 2)
			}
			res, err := svc.LintChapter(campaign, chapter)
			if err != nil {
				return cli.Exit(err.Error(), 2)
			}
			stdout := c.App.Writer
			if stdout == nil {
				stdout = os.Stdout
			}
			if c.Bool("json") {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				if err := enc.Encode(res); err != nil {
					return cli.Exit(err.Error(), 2)
				}
			} else {
				renderChapterLint(stdout, res)
			}
			if !res.Valid {
				return cli.Exit("chapter lint failed", 1)
			}
			return nil
		},
	}
}

func renderChapterLint(w io.Writer, res *services.ChapterLintResult) {
	_, _ = fmt.Fprintf(w, "Chapter %d lint (%s)\n", res.ChapterNum, res.Source)
	_, _ = fmt.Fprintf(w, "Valid: %v | Areas: %d | Words: %d\n", res.Valid, res.Areas, res.WordCount)
	for _, issue := range res.Issues {
		loc := issue.File
		if issue.Line > 0 {
			loc = fmt.Sprintf("%s:%d", loc, issue.Line)
		}
		if issue.AreaID != "" {
			loc = fmt.Sprintf("%s area %s", loc, issue.AreaID)
		}
		_, _ = fmt.Fprintf(w, "  ERROR [%s] %s — %s (%s)\n", issue.Code, issue.Message, loc, issue.SuggestedFix)
	}
	for _, issue := range res.Warnings {
		_, _ = fmt.Fprintf(w, "  WARN  [%s] %s\n", issue.Code, issue.Message)
	}
}

// NewLintChapterCommand builds the command from filesystem repositories.
func NewLintChapterCommand(baseDir string) *cli.Command {
	campaignRepo := repository.NewFilesystemCampaignRepository(baseDir)
	actRepo := repository.NewFilesystemActRepository(baseDir)
	charRepo := repository.NewFilesystemCharacterRepository(baseDir)
	npcRepo := repository.NewFilesystemNPCRepository(baseDir)
	questRepo := repository.NewFilesystemQuestRepository(baseDir)
	canonRepo := repository.NewFilesystemCanonRepository(baseDir)
	fsMonsterRepo := fsrepo.NewFilesystemMonsterRepository(baseDir)
	svc := services.NewCampaignService(
		campaignRepo, actRepo, charRepo, npcRepo, questRepo, canonRepo,
		&lintMonsterRepoWrapper{fs: fsMonsterRepo}, baseDir, "",
	)
	return NewLintChapterCommandWithService(svc)
}

type lintMonsterRepoWrapper struct {
	fs *fsrepo.FilesystemMonsterRepository
}

func (w *lintMonsterRepoWrapper) Save(monster *domain.Monster) error {
	return w.fs.Save(context.Background(), monster.CampaignID, monster)
}

func (w *lintMonsterRepoWrapper) Read(campaignID, name string) (*domain.Monster, error) {
	return w.fs.Read(context.Background(), campaignID, name)
}

func (w *lintMonsterRepoWrapper) List(campaignID string) ([]domain.Monster, error) {
	ptrs, err := w.fs.List(context.Background(), campaignID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Monster, len(ptrs))
	for i, p := range ptrs {
		result[i] = *p
	}
	return result, nil
}

func (w *lintMonsterRepoWrapper) Delete(campaignID, name string) error {
	return w.fs.Delete(context.Background(), campaignID, name)
}
