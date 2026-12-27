package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestComplianceServiceCheckCampaign(t *testing.T) {
	root := t.TempDir()
	campaignDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(filepath.Join(campaignDir, "chapters"), 0755); err != nil {
		t.Fatal(err)
	}
	clean := "# Chapter 1\n\nA goblin ambush on the old road.\n"
	if err := os.WriteFile(filepath.Join(campaignDir, "chapters", "chapter_01.md"), []byte(clean), 0644); err != nil {
		t.Fatal(err)
	}
	svc := NewComplianceService(root)

	rep, err := svc.CheckCampaign("demo")
	if err != nil {
		t.Fatalf("CheckCampaign: %v", err)
	}
	if !rep.Passed {
		t.Fatalf("clean campaign should pass: %+v", rep.Violations)
	}
	if rep.AttributionPresent {
		t.Fatal("campaign without attribution should report AttributionPresent=false")
	}
	if len(rep.Violations) == 0 || rep.Violations[0].Category != "attribution" {
		t.Fatalf("expected attribution warning, got %+v", rep.Violations)
	}

	// A protected monster name is an error and fails the report.
	bad := "# Chapter 2\n\nThe beholder watches from the dark.\n"
	if err := os.WriteFile(filepath.Join(campaignDir, "chapters", "chapter_02.md"), []byte(bad), 0644); err != nil {
		t.Fatal(err)
	}
	rep, err = svc.CheckCampaign("demo")
	if err != nil {
		t.Fatalf("CheckCampaign bad: %v", err)
	}
	if rep.Passed {
		t.Fatal("campaign with protected term must not pass")
	}
	found := false
	for _, v := range rep.Violations {
		if v.Term == "beholder" && v.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected beholder violation, got %+v", rep.Violations)
	}
}

func TestComplianceServiceCheckCampaignWithAttributionPasses(t *testing.T) {
	root := t.TempDir()
	campaignDir := filepath.Join(root, "attributed")
	if err := os.MkdirAll(campaignDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := "# Adventure\n\n" + complianceAttributionFixture() + "\n"
	if err := os.WriteFile(filepath.Join(campaignDir, "chapter_01.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	svc := NewComplianceService(root)
	rep, err := svc.CheckCampaign("attributed")
	if err != nil {
		t.Fatalf("CheckCampaign: %v", err)
	}
	if !rep.Passed || !rep.AttributionPresent {
		t.Fatalf("expected clean attributed campaign: passed=%v attribution=%v violations=%+v", rep.Passed, rep.AttributionPresent, rep.Violations)
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("expected no violations, got %+v", rep.Violations)
	}
}

func TestComplianceServiceCheckPathAndRepo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "clean.md"), []byte("# Clean\n\nOriginal content.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bad.md"), []byte("The mind flayer waits.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	svc := NewComplianceService(root)

	rep, err := svc.CheckPath(filepath.Join(root, "clean.md"))
	if err != nil {
		t.Fatalf("CheckPath clean: %v", err)
	}
	if !rep.Passed || len(rep.Violations) != 0 {
		t.Fatalf("clean file should pass: %+v", rep.Violations)
	}

	rep, err = svc.CheckPath(root)
	if err != nil {
		t.Fatalf("CheckPath dir: %v", err)
	}
	if rep.Passed {
		t.Fatal("directory with protected term must fail")
	}

	// Minimal repo layout scan.
	repo := t.TempDir()
	for _, rel := range []string{"README.md", "skills/demo/SKILL.md", "docs/guide.md"} {
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("# Clean content\n\nOriginal fifth-edition-compatible rules.\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err = svc.CheckRepo(repo)
	if err != nil {
		t.Fatalf("CheckRepo: %v", err)
	}
	if !rep.Passed {
		t.Fatalf("clean repo should pass: %+v", rep.Violations)
	}
	if rep.Policy.Version != "5.2.1" {
		t.Fatalf("unexpected policy version %q", rep.Policy.Version)
	}
}

func complianceAttributionFixture() string {
	return `This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.`
}
