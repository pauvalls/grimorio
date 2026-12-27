package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/urfave/cli/v2"
)

func newComplianceTestApp(baseDir string) *cli.App {
	return &cli.App{
		Name:           "grimorio",
		Commands:       []*cli.Command{NewComplianceCommand(baseDir)},
		ExitErrHandler: func(_ *cli.Context, _ error) {},
	}
}

func runComplianceTestApp(t *testing.T, app *cli.App, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	app.Writer = &stdout
	app.ErrWriter = &stderr
	err := app.Run(append([]string{"grimorio"}, args...))
	return stdout.String(), stderr.String(), err
}

func TestComplianceCommand_CampaignCleanAndJSON(t *testing.T) {
	root := t.TempDir()
	campaignDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(campaignDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := "# Chapter\n\n" + compliance.FullAttribution() + "\n\nA goblin camp.\n"
	if err := os.WriteFile(filepath.Join(campaignDir, "chapter_01.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	app := newComplianceTestApp(root)
	stdout, _, err := runComplianceTestApp(t, app, "compliance", "--json", "demo")
	if err != nil {
		t.Fatalf("expected clean campaign to pass, got %v", err)
	}
	var report compliance.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !report.Passed || !report.AttributionPresent {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Policy.Version != compliance.SRDVersion {
		t.Fatalf("policy version = %q, want %q", report.Policy.Version, compliance.SRDVersion)
	}
}

func TestComplianceCommand_CampaignViolationExit1(t *testing.T) {
	root := t.TempDir()
	campaignDir := filepath.Join(root, "bad")
	if err := os.MkdirAll(campaignDir, 0755); err != nil {
		t.Fatal(err)
	}
	term := compliance.ProtectedTerms()[0].Term
	if err := os.WriteFile(filepath.Join(campaignDir, "chapter_01.md"), []byte(fmt.Sprintf("A %s appears.\n", term)), 0644); err != nil {
		t.Fatal(err)
	}

	app := newComplianceTestApp(root)
	stdout, _, err := runComplianceTestApp(t, app, "compliance", "bad")
	if err == nil {
		t.Fatal("expected violation to fail")
	}
	if ec := exitCodeFrom(err); ec != 1 {
		t.Fatalf("exit code = %d, want 1", ec)
	}
	if !strings.Contains(strings.ToLower(stdout), term) || !strings.Contains(stdout, "FAIL") {
		t.Fatalf("expected violation in output, got: %s", stdout)
	}
}

func TestComplianceCommand_PathAndRepo(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "content.md")
	if err := os.WriteFile(file, []byte("Original goblin content.\n"), 0644); err != nil {
		t.Fatal(err)
	}

	app := newComplianceTestApp(root)
	stdout, _, err := runComplianceTestApp(t, app, "compliance", "--path", file)
	if err != nil {
		t.Fatalf("--path clean file failed: %v", err)
	}
	if !strings.Contains(stdout, "PASS") {
		t.Fatalf("expected PASS, got %s", stdout)
	}

	// --repo scans the shipped-content layout.
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# Clean\n"), 0644); err != nil {
		t.Fatal(err)
	}
	app = newComplianceTestApp(repo)
	stdout, _, err = runComplianceTestApp(t, app, "compliance", "--repo", "--path", repo)
	if err != nil {
		t.Fatalf("--repo clean failed: %v", err)
	}
	if !strings.Contains(stdout, "PASS") {
		t.Fatalf("expected PASS, got %s", stdout)
	}
}

func TestComplianceCommand_UsageErrors(t *testing.T) {
	app := newComplianceTestApp(t.TempDir())
	_, _, err := runComplianceTestApp(t, app, "compliance")
	if err == nil || exitCodeFrom(err) != 2 {
		t.Fatalf("expected usage exit 2, got %v", err)
	}
	_, _, err = runComplianceTestApp(t, app, "compliance", "--path", ".", "demo")
	if err == nil || exitCodeFrom(err) != 2 {
		t.Fatalf("expected ambiguous target exit 2, got %v", err)
	}
}
