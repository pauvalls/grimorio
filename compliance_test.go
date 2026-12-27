package grimorio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
)

// TestRepositoryCompliance enforces the SRD 5.2.1 / CC-BY-4.0 content policy on
// the repository's shipped prompts, docs, README and embedded rules data.
func TestRepositoryCompliance(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	report, err := compliance.ScanRepo(root)
	if err != nil {
		t.Fatalf("ScanRepo: %v", err)
	}
	if report.FilesScanned == 0 {
		t.Fatal("expected ScanRepo to scan files")
	}
	if report.Policy.Version != compliance.SRDVersion || report.Policy.License != compliance.SRDLicense {
		t.Fatalf("unexpected policy: %+v", report.Policy)
	}
	if !report.Passed || len(report.Violations) > 0 {
		t.Fatalf("repository has SRD compliance violations:")
		for _, v := range report.Violations {
			t.Errorf("  %s:%d [%s] %s — %s", v.File, v.Line, v.Severity, v.Term, v.Message)
		}
	}
}

// TestEmbeddedSRDDataIsClean verifies the embedded rules catalogs contain no
// protected terms and that the feat catalog matches SRD 5.2.1 (17 feats).
func TestEmbeddedSRDDataIsClean(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	dataDir := filepath.Join(root, "internal", "rules5e", "data")
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		violations, err := compliance.ScanFile(filepath.Join(dataDir, e.Name()))
		if err != nil {
			t.Fatalf("scan %s: %v", e.Name(), err)
		}
		if len(violations) > 0 {
			t.Errorf("%s contains compliance violations: %+v", e.Name(), violations)
		}
	}
}

// TestSRAttributionConstantIsComplete guards the exact CC-BY-4.0 statement.
func TestSRAttributionConstantIsComplete(t *testing.T) {
	want := `System Reference Document 5.2.1 ("SRD 5.2.1") by ` + "Wizards of the" + ` Coast LLC`
	if !strings.Contains(compliance.SRDAttribution, want) {
		t.Fatalf("SRDAttribution missing required text: %s", compliance.SRDAttribution)
	}
	if !strings.Contains(compliance.SRDAttribution, compliance.SRDURL) {
		t.Fatalf("SRDAttribution missing SRD URL")
	}
	if !strings.Contains(compliance.SRDAttribution, compliance.SRDLicenseURL) {
		t.Fatalf("SRDAttribution missing license URL")
	}
}

// TestSRDComplianceSkillExists guards the mandatory final gate skill.
func TestSRDComplianceSkillExists(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "skills", "grimorio-srd-compliance", "SKILL.md"))
	if err != nil {
		t.Fatalf("read compliance skill: %v", err)
	}
	content := string(data)
	for _, want := range []string{
		"compliance_check", "homebrew_validate", "validate --scope=srd",
		"FullAttribution", "TestRepositoryCompliance", "FINAL GATE",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("compliance skill missing %q", want)
		}
	}
}

// TestEmbeddedSRDCatalogCounts guards the audited embedded dataset shape.
func TestEmbeddedSRDCatalogCounts(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	var spells []json.RawMessage
	readJSON := func(name string, dst any) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, "internal", "rules5e", "data", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := json.Unmarshal(data, dst); err != nil {
			t.Fatalf("unmarshal %s: %v", name, err)
		}
	}
	readJSON("srd_spells.json", &spells)
	if len(spells) != 319 {
		t.Errorf("spells = %d, want 319 SRD 5.1 spells", len(spells))
	}
	var classes []json.RawMessage
	readJSON("srd_classes.json", &classes)
	if len(classes) != 12 {
		t.Errorf("classes = %d, want 12 SRD classes", len(classes))
	}
	var feats []json.RawMessage
	readJSON("feats.json", &feats)
	if len(feats) != 17 {
		t.Errorf("feats = %d, want 17 SRD 5.2.1 feats", len(feats))
	}
	var items struct {
		MagicItems []json.RawMessage `json:"magic_items"`
		Weapons    []json.RawMessage `json:"weapons"`
		Armor      []json.RawMessage `json:"armor"`
	}
	readJSON("srd_items.json", &items)
	if len(items.MagicItems) != 237 || len(items.Weapons) != 37 || len(items.Armor) != 15 {
		t.Errorf("items = %d magic / %d weapons / %d armor, want 237/37/15", len(items.MagicItems), len(items.Weapons), len(items.Armor))
	}
}
