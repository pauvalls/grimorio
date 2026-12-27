package compliance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyInfo(t *testing.T) {
	policy := PolicyInfo()
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"version", policy.Version, SRDVersion},
		{"license", policy.License, SRDLicense},
		{"url", policy.URL, SRDURL},
		{"license url", policy.LicenseURL, SRDLicenseURL},
		{"attribution", policy.Attribution, SRDAttribution},
		{"srd 5.1 attribution", policy.SRD51Attribution, SRD51Attribution},
		{"srd 5.1 version", policy.SRD51Version, SRD51Version},
		{"srd 5.1 url", policy.SRD51URL, SRD51URL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
	if strings.ContainsAny(SRDAttribution, "\r\n") {
		t.Error("SRDAttribution must be a single line without newlines")
	}
	for _, want := range []string{
		"System Reference Document 5.2.1",
		"Wizards of the Coast LLC",
		SRDURL,
		"Creative Commons Attribution 4.0 International License",
		SRDLicenseURL,
	} {
		if !strings.Contains(SRDAttribution, want) {
			t.Errorf("SRDAttribution does not contain %q", want)
		}
	}
	if !strings.Contains(FullAttribution(), SRD51Attribution) || !strings.Contains(FullAttribution(), SRDAttribution) {
		t.Error("FullAttribution must include both official statements")
	}
	if CompatiblePhrase != "compatible with fifth edition" {
		t.Errorf("unexpected compatible phrase %q", CompatiblePhrase)
	}
	if HomebrewSource != "original-homebrew" {
		t.Errorf("unexpected homebrew source %q", HomebrewSource)
	}
	if HomebrewLicense != "CC-BY-4.0-compatible (original)" {
		t.Errorf("unexpected homebrew license %q", HomebrewLicense)
	}
}

func TestProtectedTermsCatalog(t *testing.T) {
	terms := ProtectedTerms()
	byTerm := make(map[string]ProtectedTerm, len(terms))
	for _, term := range terms {
		byTerm[strings.ToLower(term.Term)] = term
		switch term.Category {
		case "product_identity", "excluded_ip", "adventure", "setting", "trademark":
		default:
			t.Errorf("term %q has invalid category %q", term.Term, term.Category)
		}
		switch term.Severity {
		case "error", "warning":
		default:
			t.Errorf("term %q has invalid severity %q", term.Term, term.Severity)
		}
		if term.Reason == "" {
			t.Errorf("term %q has empty reason", term.Term)
		}
	}

	required := []string{
		"beholder", "mind flayer", "illithid", "vecna", "strahd", "strahd von zarovich",
		"tiamat", "orcus", "drizzt", "lolth", "mordenkainen", "tasha", "bigby",
		"otiluke", "evard", "drawmij", "leomund", "melf", "nystul", "tenser", "aasimar",
		"waterdeep", "dragon heist", "curse of strahd", "rise of tiamat", "out of the abyss",
		"ghosts of saltmarsh", "icewind dale", "rime of the frostmaiden", "candlekeep mysteries",
		"lost mine of phandelver", "phandelver", "cragmaw", "tomb of annihilation",
		"descent into avernus", "storm king's thunder", "tyranny of dragons", "forgotten realms",
		"ravenloft", "barovia", "faerun", "faerûn", "toril", "greyhawk", "dragonlance",
		"eberron", "spelljammer", "deck of many things", "orb of dragonkind",
		"wizards of the coast", "wotc", "dungeons & dragons", "d&d beyond",
	}
	for _, term := range required {
		entry, ok := byTerm[term]
		if !ok {
			t.Errorf("required protected term %q missing", term)
			continue
		}
		if entry.Severity != "error" {
			t.Errorf("required term %q severity = %q, want error", term, entry.Severity)
		}
	}
	if byTerm["aasimar"].Category != "excluded_ip" || byTerm["aasimar"].Reason != "excluded from SRD 5.2.1" {
		t.Errorf("aasimar should be classified as excluded from SRD 5.2.1, got %+v", byTerm["aasimar"])
	}

	// Terms that are legal SRD content or generic descriptive language.
	for _, allowed := range []string{"aboleth", "owlbear", "tarrasque", "D&D 5e", "5e", "D&D", "compatible with fifth edition"} {
		if entry, ok := byTerm[strings.ToLower(allowed)]; ok {
			t.Errorf("legal/allowed text %q should not be cataloged: %+v", allowed, entry)
		}
	}
}

func TestIsProtectedTerm(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		want   string
		wantOK bool
	}{
		{"beholder exact", "beholder", "beholder", true},
		{"case insensitive", "A Mind Flayer appears", "mind flayer", true},
		{"multiword whitespace", "Curse   of\nStrahd", "curse of strahd", true},
		{"longest match", "Strahd von Zarovich rules", "strahd von zarovich", true},
		{"accented setting", "Faerûn map", "faerûn", true},
		{"publisher", "Wizards of the Coast LLC", "wizards of the coast", true},
		{"trademark symbol", "Dungeons & Dragons game", "dungeons & dragons", true},
		{"dnd beyond", "D&D Beyond sheet", "d&d beyond", true},
		{"substring rary/library", "library", "", false},
		{"substring beholder-like", "beholderish", "", false},
		{"allowed SRD monster", "aboleth", "", false},
		{"allowed SRD monster 2", "owlbear", "", false},
		{"allowed SRD monster 3", "tarrasque", "", false},
		{"descriptive dnd", "compatible with fifth edition, D&D 5e style", "", false},
		{"dndbeyond url", SRDURL, "", false},
		{"license url", SRDLicenseURL, "", false},
		{"attribution only", SRDAttribution, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := IsProtectedTerm(tc.text)
			if ok != tc.wantOK {
				t.Fatalf("IsProtectedTerm(%q) ok = %v, want %v (got %+v)", tc.text, ok, tc.wantOK, got)
			}
			if ok && got.Term != tc.want {
				t.Errorf("IsProtectedTerm(%q) term = %q, want %q", tc.text, got.Term, tc.want)
			}
		})
	}

	// ProtectedTerms must return a defensive copy.
	terms := ProtectedTerms()
	if len(terms) == 0 {
		t.Fatal("ProtectedTerms returned no terms")
	}
	terms[0].Term = "mutated"
	if ProtectedTerms()[0].Term == "mutated" {
		t.Error("ProtectedTerms returned a mutable shared slice")
	}
}

func TestScanText(t *testing.T) {
	t.Run("clean text", func(t *testing.T) {
		if got := ScanText("An aboleth and an owlbear guard the library. Compatible with fifth edition, D&D 5e."); len(got) != 0 {
			t.Fatalf("expected no violations, got %+v", got)
		}
	})

	t.Run("attribution allowed", func(t *testing.T) {
		text := FullAttribution() + "\nAn owlbear appears."
		if got := ScanText(text); len(got) != 0 {
			t.Fatalf("attribution should be stripped, got %+v", got)
		}
		if !HasAttribution(text) {
			t.Error("HasAttribution should detect canonical attribution")
		}
	})

	t.Run("wrapped curly attribution allowed", func(t *testing.T) {
		curly := strings.ReplaceAll(FullAttribution(), `"`, "\u201c")
		lines := strings.Split(curly, "\n")
		for i := range lines {
			lines[i] = "> " + lines[i]
		}
		text := strings.Join(lines, "\n") + "\nAn owlbear appears.\n"
		if got := ScanText(text); len(got) != 0 {
			t.Fatalf("wrapped attribution should be stripped, got %+v", got)
		}
		if !HasAttribution(text) {
			t.Error("HasAttribution should accept wrapped curly attribution")
		}
	})

	t.Run("urls allowed", func(t *testing.T) {
		text := "See " + SRDURL + ", " + SRD51URL + " and " + SRDLicenseURL + " for details."
		if got := ScanText(text); len(got) != 0 {
			t.Fatalf("SRD URLs should be ignored, got %+v", got)
		}
	})

	t.Run("line numbers and files", func(t *testing.T) {
		text := "Line one is clean.\nA beholder waits on line two.\n\nStrahd stalks line four and Tiamat line four."
		got := ScanText(text)
		if len(got) != 3 {
			t.Fatalf("got %d violations, want 3: %+v", len(got), got)
		}
		want := []struct {
			term string
			line int
		}{
			{"beholder", 2},
			{"strahd", 4},
			{"tiamat", 4},
		}
		for i, w := range want {
			if got[i].Term != w.term || got[i].Line != w.line {
				t.Errorf("violation[%d] = term %q line %d, want term %q line %d", i, got[i].Term, got[i].Line, w.term, w.line)
			}
			if got[i].Severity != "error" {
				t.Errorf("violation[%d] severity = %q, want error", i, got[i].Severity)
			}
			if got[i].Excerpt == "" || len([]rune(got[i].Excerpt)) > 120 {
				t.Errorf("violation[%d] excerpt invalid: %q", i, got[i].Excerpt)
			}
		}
		if !strings.Contains(got[0].Message, `protected term "beholder" (product identity)`) {
			t.Errorf("unexpected message %q", got[0].Message)
		}
	})

	t.Run("publisher outside attribution flagged", func(t *testing.T) {
		text := "This uses material by Wizards of the Coast and WotC."
		got := ScanText(text)
		if len(got) != 2 {
			t.Fatalf("got %d violations, want 2: %+v", len(got), got)
		}
		if got[0].Term != "wizards of the coast" || got[1].Term != "wotc" {
			t.Fatalf("unexpected terms: %+v", got)
		}
	})

	t.Run("violation after attribution still flagged", func(t *testing.T) {
		text := SRDAttribution + "\nThe beholder attacks."
		got := ScanText(text)
		if len(got) != 1 {
			t.Fatalf("got %+v, want one violation", got)
		}
		if got[0].Line != 2 || got[0].Term != "beholder" {
			t.Errorf("got term %q line %d, want beholder line 2", got[0].Term, got[0].Line)
		}
	})

	t.Run("long line excerpt bounded", func(t *testing.T) {
		text := strings.Repeat("word ", 100) + " beholder " + strings.Repeat("tail ", 100)
		got := ScanText(text)
		if len(got) != 1 {
			t.Fatalf("got %+v, want one violation", got)
		}
		if n := len([]rune(got[0].Excerpt)); n > 120 {
			t.Errorf("excerpt length = %d, want <= 120", n)
		}
		if !strings.Contains(got[0].Excerpt, "beholder") {
			t.Errorf("excerpt should contain term: %q", got[0].Excerpt)
		}
	})
}

func TestHasAttribution(t *testing.T) {
	full := FullAttribution()
	firstSentence := "This work includes material from the System Reference Document 5.2.1 (\"SRD 5.2.1\") by Wizards of the Coast LLC, available at https://dndbeyond.com/srd."
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"exact full", full, true},
		{"wrapped whitespace", strings.Join(strings.Fields(full), "\n   "), true},
		{"curly quotes", strings.ReplaceAll(full, `"`, "\u201c"), true},
		{"blockquote", "> " + strings.ReplaceAll(full, ". ", ".\n> "), true},
		{"first sentence 5.2 + full 5.1", firstSentence + "\n" + SRD51Attribution, true},
		{"only 5.2 statement", SRDAttribution, false},
		{"only 5.1 statement", SRD51Attribution, false},
		{"missing", "Original homebrew compatible with fifth edition.", false},
		{"truncated", "This work includes material from the System Reference Document 5.2.1.", false},
		{"wrong version", strings.Replace(full, "5.2.1", "5.9", 1), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := HasAttribution(tc.text); got != tc.want {
				t.Errorf("HasAttribution() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestScanFile(t *testing.T) {
	dir := t.TempDir()

	clean := filepath.Join(dir, "clean.md")
	if err := os.WriteFile(clean, []byte("Owlbear\n"+SRDAttribution+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ScanFile(clean)
	if err != nil {
		t.Fatalf("ScanFile clean: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected clean file, got %+v", got)
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{\n  \"name\": \"owlbear\",\n  \"enemy\": \"beholder\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = ScanFile(bad)
	if err != nil {
		t.Fatalf("ScanFile bad: %v", err)
	}
	if len(got) != 1 || got[0].Term != "beholder" || got[0].Line != 3 || got[0].File != bad {
		t.Fatalf("unexpected violations: %+v", got)
	}

	binary := filepath.Join(dir, "blob.bin")
	if err := os.WriteFile(binary, []byte{0x00, 0x01, 0xff, 'b', 'e'}, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = ScanFile(binary)
	if err != nil || len(got) != 0 {
		t.Fatalf("binary file should be skipped safely, got %+v, err %v", got, err)
	}

	missing := filepath.Join(dir, "missing.md")
	if _, err := ScanFile(missing); err == nil {
		t.Error("missing file should return an error")
	}
}

func TestScanDir(t *testing.T) {
	write := func(t *testing.T, root, rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("clean with attribution", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "README.md", "# Homebrew\n\n"+FullAttribution()+"\n")
		write(t, root, "notes/extra.txt", "An owlbear.\n")
		report, err := ScanDir(root, ScanOptions{RequireAttribution: true})
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed || !report.AttributionPresent {
			t.Fatalf("unexpected report: %+v", report)
		}
		if report.FilesScanned != 2 {
			t.Errorf("FilesScanned = %d, want 2", report.FilesScanned)
		}
		if len(report.Violations) != 0 {
			t.Errorf("unexpected violations: %+v", report.Violations)
		}
		if report.Policy.Version != SRDVersion {
			t.Errorf("policy version = %q", report.Policy.Version)
		}
	})

	t.Run("violation report", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "adventure.md", "# Safe\nA Beholder appears.\n")
		report, err := ScanDir(root, ScanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if report.Passed {
			t.Fatal("report should fail on error violation")
		}
		if len(report.Violations) != 1 {
			t.Fatalf("got %+v, want one violation", report.Violations)
		}
		v := report.Violations[0]
		if v.File != "adventure.md" || v.Line != 2 || v.Term != "beholder" {
			t.Errorf("unexpected violation: %+v", v)
		}
	})

	t.Run("attribution required", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "README.md", "Original homebrew.\n")
		report, err := ScanDir(root, ScanOptions{RequireAttribution: true})
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed {
			t.Fatalf("missing attribution should be a warning, not a failure: %+v", report)
		}
		if report.AttributionPresent {
			t.Error("AttributionPresent should be false")
		}
		if len(report.Violations) != 1 {
			t.Fatalf("got %+v, want attribution warning", report.Violations)
		}
		v := report.Violations[0]
		if v.Term != "srd_attribution" || v.Category != "attribution" || v.Severity != "warning" {
			t.Errorf("unexpected attribution warning: %+v", v)
		}
		if !strings.Contains(strings.ToLower(v.Message), "srd 5.2.1") {
			t.Errorf("warning message should mention SRD 5.2.1: %q", v.Message)
		}
	})

	t.Run("exclude paths", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "keep.md", "Clean.\n")
		write(t, root, "docs/excluded.md", "A beholder.\n")
		write(t, root, "secret/dir/file.md", "A mind flayer.\n")
		report, err := ScanDir(root, ScanOptions{ExcludePaths: []string{"./docs/excluded.md", "secret/dir"}})
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed || len(report.Violations) != 0 {
			t.Fatalf("excluded paths should be skipped: %+v", report)
		}
		if report.FilesScanned != 1 {
			t.Errorf("FilesScanned = %d, want 1", report.FilesScanned)
		}
	})

	t.Run("skips binary oversize and ignored dirs", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "clean.md", "Owlbear.\n")
		write(t, root, ".git/config.txt", "beholder\n")
		write(t, root, "node_modules/pkg/bad.txt", "vecna\n")
		write(t, root, "vendor/bad.md", "tiamat\n")
		write(t, root, "dist/bad.md", "orcus\n")
		write(t, root, "build/bad.md", "lolth\n")
		write(t, root, "ignored.md", "beholder\n")
		// Make ignored.md oversize (> 2MB) so it must be skipped.
		big := strings.Repeat("a", maxFileSize+10)
		write(t, root, "ignored.md", big)

		binary := filepath.Join(root, "binary.txt")
		if err := os.WriteFile(binary, []byte{0x00, 0x02, 0xff, 'b', 'e', 'h', 'o', 'l', 'd', 'e', 'r'}, 0o600); err != nil {
			t.Fatal(err)
		}
		report, err := ScanDir(root, ScanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed || len(report.Violations) != 0 {
			t.Fatalf("expected ignored content to be skipped: %+v", report)
		}
		if report.FilesScanned != 1 {
			t.Errorf("FilesScanned = %d, want 1", report.FilesScanned)
		}
	})

	t.Run("yaml extension scanned", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "data.yaml", "enemy: owlbear\n")
		report, err := ScanDir(root, ScanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if report.FilesScanned != 1 || !report.Passed {
			t.Fatalf("yaml should be scanned: %+v", report)
		}
	})

	t.Run("missing root errors", func(t *testing.T) {
		if _, err := ScanDir(filepath.Join(t.TempDir(), "nope"), ScanOptions{}); err == nil {
			t.Error("missing root should return error")
		}
	})
}

func TestScanRepo(t *testing.T) {
	write := func(t *testing.T, root, rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("mini repo layout", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "README.md", "# Repo\n\n"+FullAttribution()+"\n")
		write(t, root, "README.es.md", "Homebrew compatible with fifth edition.\n")
		write(t, root, "skills/good/SKILL.md", "Original homebrew.\n")
		write(t, root, "skills/bad/SKILL.md", "Use a beholder here.\n")
		write(t, root, "agents/clean.md", "Owlbear.\n")
		write(t, root, "docs/guide.md", "Tarrasque and aboleth.\n")
		write(t, root, "docs/srd-compliance-roadmap.md", "Clean policy document.\n")
		write(t, root, "internal/rules5e/data/items.json", "{\n  \"name\": \"Dragon Orb\"\n}\n")
		write(t, root, "internal/rules5e/data/notes.txt", "clean notes\n")
		write(t, root, "internal/compliance/blocklist.go", "// excluded allowlist file: beholder\n")
		write(t, root, "standalone.md", "Strahd outside scan targets should now be flagged.\n")
		write(t, root, "src/notes.go", "package src\n// forbidden tiamat mention\n")
		write(t, root, "NOTICE", "Attribution notice.\n")

		report, err := ScanRepo(root)
		if err != nil {
			t.Fatal(err)
		}
		if report.Target != root {
			t.Errorf("Target = %q, want %q", report.Target, root)
		}
		if report.Policy != PolicyInfo() {
			t.Errorf("Policy mismatch: %+v", report.Policy)
		}
		if report.Passed {
			t.Fatal("report should fail due to flagged files")
		}
		if !report.AttributionPresent {
			t.Error("AttributionPresent should be true from README.md")
		}
		if len(report.Violations) != 3 {
			t.Fatalf("got %d violations, want 3: %+v", len(report.Violations), report.Violations)
		}
		gotFiles := map[string]bool{}
		for _, v := range report.Violations {
			gotFiles[v.File] = true
		}
		for _, want := range []string{"skills/bad/SKILL.md", "standalone.md", "src/notes.go"} {
			if !gotFiles[want] {
				t.Errorf("missing violation for %s: %+v", want, report.Violations)
			}
		}
	})

	t.Run("clean repo without attribution passes", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "README.md", "# Clean repo\nNo attribution needed for ScanRepo.\n")
		write(t, root, "docs/guide.md", "Owlbear.\n")
		write(t, root, "internal/rules5e/data/items.json", "[]\n")
		report, err := ScanRepo(root)
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed || len(report.Violations) != 0 {
			t.Fatalf("expected clean repo, got %+v", report)
		}
		if report.AttributionPresent {
			t.Error("AttributionPresent should be false for clean repo")
		}
		if report.FilesScanned != 3 {
			t.Errorf("FilesScanned = %d, want 3", report.FilesScanned)
		}
	})

	t.Run("missing targets tolerated", func(t *testing.T) {
		root := t.TempDir()
		report, err := ScanRepo(root)
		if err != nil {
			t.Fatalf("empty repo should scan cleanly: %v", err)
		}
		if !report.Passed || report.FilesScanned != 0 {
			t.Fatalf("unexpected report: %+v", report)
		}
	})
}

func TestValidateHomebrewName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantLen  int
		wantTerm string
	}{
		{"clean original", "Ember Drake", 0, ""},
		{"clean allowed srd name", "Owlbear", 0, ""},
		{"empty", "   \t\n", 1, "homebrew_name"},
		{"protected exact", "Beholder", 1, "beholder"},
		{"protected inside name", "The Mind Flayer King", 1, "mind flayer"},
		{"protected multiword longest", "Strahd von Zarovich", 1, "strahd von zarovich"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ValidateHomebrewName(tc.input)
			if len(got) != tc.wantLen {
				t.Fatalf("ValidateHomebrewName(%q) = %+v, want %d violations", tc.input, got, tc.wantLen)
			}
			if tc.wantLen == 0 {
				if got != nil {
					t.Errorf("clean name should return nil, got %+v", got)
				}
				return
			}
			if got[0].Severity != "error" {
				t.Errorf("violation severity = %q, want error", got[0].Severity)
			}
			if got[0].Term != tc.wantTerm {
				t.Errorf("violation term = %q, want %q", got[0].Term, tc.wantTerm)
			}
		})
	}
}
