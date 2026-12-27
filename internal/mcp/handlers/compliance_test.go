package handlers

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/services"
)

func TestComplianceCheckHandler(t *testing.T) {
	root := t.TempDir()
	campaignDir := filepath.Join(root, "demo")
	if err := os.MkdirAll(campaignDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := "# Adventure\n\n" + compliance.FullAttribution() + "\n\nA goblin camp.\n"
	if err := os.WriteFile(filepath.Join(campaignDir, "chapter_01.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	h := NewComplianceHandlers(services.NewComplianceService(root))

	out := invokePlay(t, h.HandleComplianceCheck(), "compliance_check", map[string]any{"campaign": "demo"})
	m := toJSONMap(t, out)
	if m["passed"] != true {
		t.Fatalf("expected passed=true, got %+v", m)
	}
	if m["attribution_present"] != true {
		t.Fatalf("expected attribution_present=true, got %+v", m)
	}
	policy, ok := m["policy"].(map[string]any)
	if !ok || policy["version"] != compliance.SRDVersion {
		t.Fatalf("unexpected policy: %+v", m["policy"])
	}

	// Protected term fails and reports the violation.
	bad := filepath.Join(root, "bad.md")
	term := compliance.ProtectedTerms()[0].Term
	if err := os.WriteFile(bad, []byte(fmt.Sprintf("A %s appears.\n", term)), 0644); err != nil {
		t.Fatal(err)
	}
	out = invokePlay(t, h.HandleComplianceCheck(), "compliance_check", map[string]any{"path": bad})
	m = toJSONMap(t, out)
	if m["passed"] != false {
		t.Fatalf("expected passed=false, got %+v", m)
	}
}
