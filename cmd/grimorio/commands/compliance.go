package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/services"
	"github.com/urfave/cli/v2"
)

// NewComplianceCommand creates the `grimorio compliance` top-level command.
// It scans a campaign, an arbitrary path or the repository's shipped assets
// against the SRD 5.2.1 content policy.
//
//	grimorio compliance <campaign>
//	grimorio compliance --path <dir|file>
//	grimorio compliance --repo [--path .]
func NewComplianceCommand(baseDir string) *cli.Command {
	svc := services.NewComplianceService(baseDir)
	return &cli.Command{
		Name:      "compliance",
		Usage:     "Check campaign, path or repository content against the SRD 5.2.1 policy",
		ArgsUsage: "[campaign]",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "path",
				Usage: "Scan an arbitrary file or directory instead of a campaign",
			},
			&cli.BoolFlag{
				Name:  "repo",
				Usage: "Scan the repository's shipped content (defaults to the current directory when --path is empty)",
			},
			&cli.BoolFlag{
				Name:    "json",
				Aliases: []string{"j"},
				Usage:   "Emit machine-readable JSON",
			},
		},
		Action: func(c *cli.Context) error {
			return runCompliance(c, svc)
		},
	}
}

type complianceReporter interface {
	CheckCampaign(campaign string) (*compliance.Report, error)
	CheckPath(target string) (*compliance.Report, error)
	CheckRepo(root string) (*compliance.Report, error)
}

func runCompliance(c *cli.Context, svc complianceReporter) error {
	stdout := c.App.Writer
	stderr := c.App.ErrWriter
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	useRepo := c.Bool("repo")
	path := c.String("path")
	campaign := ""
	if c.NArg() > 0 {
		campaign = c.Args().First()
	}

	if useRepo {
		// `grimorio compliance --repo [root]` accepts a positional root path.
		if path == "" && campaign != "" {
			path = campaign
		}
		campaign = ""
	}

	targets := 0
	if useRepo {
		targets++
	}
	if path != "" && !useRepo {
		targets++
	}
	if campaign != "" {
		targets++
	}
	if targets == 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: grimorio compliance <campaign> | --path <dir|file> | --repo [--json]")
		return cli.Exit("compliance target required", 2)
	}
	if targets > 1 {
		_, _ = fmt.Fprintln(stderr, "Choose exactly one target: campaign, --path or --repo")
		return cli.Exit("ambiguous compliance target", 2)
	}

	var (
		report *compliance.Report
		err    error
	)
	switch {
	case useRepo:
		root := path
		if root == "" {
			root = "."
		}
		report, err = svc.CheckRepo(root)
	case path != "":
		report, err = svc.CheckPath(path)
	default:
		report, err = svc.CheckCampaign(campaign)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return cli.Exit(err.Error(), 1)
	}

	if c.Bool("json") {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if encErr := enc.Encode(report); encErr != nil {
			_, _ = fmt.Fprintf(stderr, "Error: failed to encode JSON: %v\n", encErr)
			return cli.Exit(encErr.Error(), 2)
		}
	} else {
		renderComplianceReport(stdout, report)
	}

	if !report.Passed {
		return cli.Exit("compliance check failed", 1)
	}
	return nil
}

func renderComplianceReport(w io.Writer, report *compliance.Report) {
	_, _ = fmt.Fprintf(w, "SRD Compliance Report\n")
	_, _ = fmt.Fprintf(w, "=====================\n")
	_, _ = fmt.Fprintf(w, "Target: %s\n", report.Target)
	_, _ = fmt.Fprintf(w, "Policy: SRD %s (%s) — %s\n", report.Policy.Version, report.Policy.License, report.Policy.URL)
	_, _ = fmt.Fprintf(w, "Attribution present: %v\n", report.AttributionPresent)
	_, _ = fmt.Fprintf(w, "Files scanned: %d\n\n", report.FilesScanned)

	if len(report.Violations) == 0 {
		_, _ = fmt.Fprintln(w, "✅ Content complies with the SRD 5.2.1 policy")
	} else {
		for _, v := range report.Violations {
			loc := v.File
			if loc != "" && v.Line > 0 {
				loc = fmt.Sprintf("%s:%d", loc, v.Line)
			}
			if loc == "" {
				loc = report.Target
			}
			_, _ = fmt.Fprintf(w, "❌ [%s] %s — %s (%s)\n", v.Severity, v.Term, v.Message, loc)
			if v.Excerpt != "" {
				_, _ = fmt.Fprintf(w, "   %s\n", v.Excerpt)
			}
		}
	}

	if report.Passed {
		_, _ = fmt.Fprintln(w, "\nResult: PASS")
	} else {
		_, _ = fmt.Fprintln(w, "\nResult: FAIL")
	}
	if !report.AttributionPresent {
		_, _ = fmt.Fprintln(w, "\nRequired attribution:")
		_, _ = fmt.Fprintln(w, report.Policy.Attribution)
	}
}
