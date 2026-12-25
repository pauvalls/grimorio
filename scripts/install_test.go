package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot() string {
	_, b, _, _ := runtime.Caller(0)
	return filepath.Dir(filepath.Dir(b))
}

func installShPath() string {
	return filepath.Join(repoRoot(), "install.sh")
}

func installPs1Path() string {
	return filepath.Join(repoRoot(), "install.ps1")
}

// ---------------------------------------------------------------------------
// T008: install.sh — core download and install
// ---------------------------------------------------------------------------

func TestInstallSh_Exists(t *testing.T) {
	if _, err := os.Stat(installShPath()); os.IsNotExist(err) {
		t.Fatalf("install.sh does not exist at %s", installShPath())
	}
}

func TestInstallSh_IsPOSIXCompliant(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}

	// Must use /bin/sh, not /bin/bash
	lines := strings.Split(string(content), "\n")
	if len(lines) == 0 {
		t.Fatal("install.sh is empty")
	}
	if !strings.HasPrefix(lines[0], "#!/bin/sh") {
		t.Errorf("install.sh must use #!/bin/sh for POSIX compliance, got: %s", lines[0])
	}
}

func TestInstallSh_PassesSyntaxCheck(t *testing.T) {
	cmd := exec.Command("sh", "-n", installShPath())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed sh -n syntax check: %v\nOutput: %s", err, out)
	}
}

func TestInstallSh_HasDetectPlatform(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "detect_platform()") {
		t.Error("install.sh must contain detect_platform() function")
	}
}

func TestInstallSh_HasDownloadRelease(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "download_release()") {
		t.Error("install.sh must contain download_release() function")
	}
}

func TestInstallSh_HasVerifyChecksum(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "verify_checksum()") {
		t.Error("install.sh must contain verify_checksum() function")
	}
}

func TestInstallSh_HasExtractArchive(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "extract_archive()") {
		t.Error("install.sh must contain extract_archive() function")
	}
}

func TestInstallSh_HasInstallBinary(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "install_binary()") {
		t.Error("install.sh must contain install_binary() function")
	}
}

func TestInstallSh_HasPDFEngineCheck(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "check_pdf_engine()") {
		t.Error("install.sh must contain check_pdf_engine() function")
	}
}

func TestInstallSh_NoBashArray(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	// Bash arrays are a common bashism; flag them as warnings
	// But we allow them in comments or strings
	lines := strings.Split(c, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "=(") && !strings.Contains(trimmed, "$") {
			t.Errorf("line %d may contain bash array syntax: %s", i+1, trimmed)
		}
	}
}

func TestInstallSh_NoJqDependency(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	// Allow jq in comments or error messages, but not as a command dependency
	lines := strings.Split(c, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "jq ") && !strings.Contains(trimmed, "not found") {
			t.Errorf("line %d uses jq command — install.sh must not depend on jq: %s", i+1, trimmed)
		}
	}
}

func TestInstallSh_NoGitClone(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if strings.Contains(c, "git clone") {
		t.Error("install.sh must not use git clone — pure binary download only")
	}
}

func TestInstallSh_NoGoBuild(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if strings.Contains(c, "go build") {
		t.Error("install.sh must not use go build — assumes precompiled binary")
	}
}

func TestInstallSh_UsesCorrectInstallDir(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "${HOME}/.grimorio") && !strings.Contains(c, "$HOME/.grimorio") {
		t.Error("install.sh must use ~/.grimorio as install directory")
	}
}

func TestInstallSh_SymlinkOrCopyToLocalBin(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "${HOME}/.local/bin") && !strings.Contains(c, "$HOME/.local/bin") {
		t.Error("install.sh must reference ~/.local/bin for binary installation")
	}
}

// Test detect_platform logic by sourcing it in a controlled subshell
func TestDetectPlatform_Linux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("skipping on non-Linux host")
	}

	// Extract just the detect_platform function and dependencies
	script := `
uname() {
  if [ "$1" = "-s" ]; then echo "Linux"; elif [ "$1" = "-m" ]; then echo "x86_64"; fi
}
` + extractFunction(installShPath(), "detect_platform") + `
detect_platform
echo "OS=$OS ARCH=$ARCH"
`

	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("detect_platform failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "OS=linux ARCH=amd64" {
		t.Errorf("expected OS=linux ARCH=amd64, got: %s", output)
	}
}

func TestDetectPlatform_MacOS(t *testing.T) {
	script := `
uname() {
  if [ "$1" = "-s" ]; then echo "Darwin"; elif [ "$1" = "-m" ]; then echo "arm64"; fi
}
` + extractFunction(installShPath(), "detect_platform") + `
detect_platform
echo "OS=$OS ARCH=$ARCH"
`

	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("detect_platform failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "OS=darwin ARCH=arm64" {
		t.Errorf("expected OS=darwin ARCH=arm64, got: %s", output)
	}
}

// ---------------------------------------------------------------------------
// T009: install.sh — plugin setup and config merge
// ---------------------------------------------------------------------------

func TestInstallSh_HasSetupPlugins(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "setup_plugins()") {
		t.Error("install.sh must contain setup_plugins() function")
	}
}

func TestInstallSh_HasCreateMCPJson(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "create_mcp_json()") {
		t.Error("install.sh must contain create_mcp_json() function")
	}
}

func TestInstallSh_HasMergeOpencodeConfig(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "merge_opencode_config()") {
		t.Error("install.sh must contain merge_opencode_config() function")
	}
}

func TestInstallSh_HasPathUpdate(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "update_path()") {
		t.Error("install.sh must contain update_path() function")
	}
}

func TestInstallSh_HasUpdateFlag(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	if !strings.Contains(string(content), "--update") {
		t.Error("install.sh must support --update flag")
	}
}

func TestInstallSh_CopiesAgentsAndSkills(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "agents") {
		t.Error("install.sh must reference agents directory")
	}
	if !strings.Contains(c, "skills") {
		t.Error("install.sh must reference skills directory")
	}
}

func TestInstallSh_DereferencesSkillSymlinks(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)

	// Skills are copied without their symlink targets (docs/ is not shipped),
	// so the copy must dereference symlinks instead of reproducing them broken.
	if !strings.Contains(c, "cp -RfL") {
		t.Error("install.sh must copy skills dereferencing symlinks (cp -RfL)")
	}
	if strings.Contains(c, "cp -Rf ") {
		t.Error("install.sh must not copy skills with cp -Rf (preserves broken symlinks)")
	}
}

func TestInstallSh_UsesOpencodeV2Dirs(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)

	// OpenCode V2 discovers skills, agents and commands in the global config
	// directory. The V1 plugin directory is not scanned by V2.
	for _, want := range []string{"OPENCODE_SKILLS_DIR", "OPENCODE_AGENTS_DIR", "OPENCODE_COMMANDS_DIR"} {
		if !strings.Contains(c, want) {
			t.Errorf("install.sh must define %s", want)
		}
	}
	if strings.Contains(c, "OPENCODE_PLUGIN_DIR") {
		t.Error("install.sh must not install OpenCode assets in the V1 plugin directory")
	}
}

func TestInstallSh_CopiesAgentsToGlobalDir(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatalf("failed to read install.sh: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "OPENCODE_AGENTS_DIR") {
		t.Error("install.sh must define OPENCODE_AGENTS_DIR")
	}
	if !strings.Contains(c, ".config/opencode") {
		t.Error("install.sh must reference ~/.config/opencode for agent installation")
	}
}

// T010: install.ps1 — Windows installer
// ---------------------------------------------------------------------------

func TestInstallPs1_Exists(t *testing.T) {
	if _, err := os.Stat(installPs1Path()); os.IsNotExist(err) {
		t.Fatalf("install.ps1 does not exist at %s", installPs1Path())
	}
}

func TestInstallPs1_HasArchitectureDetection(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "PROCESSOR_ARCHITECTURE") {
		t.Error("install.ps1 must detect architecture via $env:PROCESSOR_ARCHITECTURE")
	}
}

func TestInstallPs1_HasDownloadFunction(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "Download-Release") && !strings.Contains(string(content), "Invoke-WebRequest") {
		t.Error("install.ps1 must have download functionality")
	}
}

func TestInstallPs1_HasExpandArchive(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "Expand-Archive") {
		t.Error("install.ps1 must use Expand-Archive for extraction")
	}
}

func TestInstallPs1_HasWkhtmltopdfCheck(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "wkhtmltopdf") {
		t.Error("install.ps1 must check for wkhtmltopdf")
	}
}

func TestInstallPs1_HasUpdateSwitch(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "-Update") {
		t.Error("install.ps1 must support -Update switch")
	}
}

func TestInstallPs1_HasExecutionPolicyHandling(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "ExecutionPolicy") {
		t.Error("install.ps1 must handle execution policy")
	}
}

func TestInstallPs1_HasPathUpdate(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "Path") && !strings.Contains(string(content), "Environment") {
		t.Error("install.ps1 must update PATH")
	}
}

func TestInstallPs1_UsesLocalAppData(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "LOCALAPPDATA") {
		t.Error("install.ps1 must use $env:LOCALAPPDATA for installation directory")
	}
}

func TestInstallPs1_UsesOpencodeV2Dirs(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	c := string(content)

	// OpenCode V2 loads skills, agents and commands from the global config
	// directory. The V1 plugin directory and .mcp.json are not used.
	for _, want := range []string{"$SkillsDir", "$AgentsDir", "$CommandsDir"} {
		if !strings.Contains(c, want) {
			t.Errorf("install.ps1 must define %s", want)
		}
	}
	if strings.Contains(c, "plugins\\grimorio") || strings.Contains(c, "plugins/grimorio") {
		t.Error("install.ps1 must not install OpenCode assets in the V1 plugin directory")
	}
	if strings.Contains(c, ".mcp.json") {
		t.Error("install.ps1 must not create the V1 .mcp.json descriptor")
	}
	if !strings.Contains(c, "-Filter '*.md'") {
		t.Error("install.ps1 must install only Markdown agents")
	}
}

func TestInstallPs1_WritesUtf8WithoutBom(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	c := string(content)

	// Out-File -Encoding utf8 emits a BOM on Windows PowerShell 5.1, and a BOM
	// in front of '---' breaks Markdown frontmatter discovery.
	if !strings.Contains(c, "UTF8Encoding($false)") {
		t.Error("install.ps1 must write UTF-8 without BOM")
	}
	if !strings.Contains(c, "WriteAllText") {
		t.Error("install.ps1 must use File.WriteAllText for BOM-less output")
	}
	if !strings.Contains(c, "ConvertTo-Json -Depth 20") {
		t.Error("install.ps1 must serialize with enough depth to avoid truncating opencode.json")
	}
}

func TestInstallPs1_CopiesAgentsToGlobalDir(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	c := string(content)
	if !strings.Contains(c, "AgentsDir") {
		t.Error("install.ps1 must define AgentsDir")
	}
	if !strings.Contains(c, ".config\\opencode\\agents") && !strings.Contains(c, ".config/opencode/agents") {
		t.Error("install.ps1 must reference ~/.config/opencode/agents for agent installation")
	}
}

func TestInstallPs1_HasConvertFromJson(t *testing.T) {
	content, err := os.ReadFile(installPs1Path())
	if err != nil {
		t.Fatalf("failed to read install.ps1: %v", err)
	}
	if !strings.Contains(string(content), "ConvertFrom-Json") || !strings.Contains(string(content), "ConvertTo-Json") {
		t.Error("install.ps1 must use ConvertFrom-Json / ConvertTo-Json for opencode.json")
	}
}

// ---------------------------------------------------------------------------
// Triangulation: Behavioral tests for shell functions
// ---------------------------------------------------------------------------

func TestArchiveName_LinuxAMD64(t *testing.T) {
	script := `
` + extractFunction(installShPath(), "archive_name") + `
OS=linux
ARCH=amd64
archive_name
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("archive_name failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "grimorio_Linux_x86_64" {
		t.Errorf("expected grimorio_Linux_x86_64, got: %s", output)
	}
}

func TestArchiveName_DarwinARM64(t *testing.T) {
	script := `
` + extractFunction(installShPath(), "archive_name") + `
OS=darwin
ARCH=arm64
archive_name
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("archive_name failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "grimorio_Darwin_arm64" {
		t.Errorf("expected grimorio_Darwin_arm64, got: %s", output)
	}
}

func TestArchiveExt_Linux(t *testing.T) {
	script := `
` + extractFunction(installShPath(), "archive_ext") + `
OS=linux
archive_ext
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("archive_ext failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "tar.gz" {
		t.Errorf("expected tar.gz for Linux, got: %s", output)
	}
}

func TestArchiveExt_Darwin(t *testing.T) {
	script := `
` + extractFunction(installShPath(), "archive_ext") + `
OS=darwin
archive_ext
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("archive_ext failed: %v\nOutput: %s", err, out)
	}
	output := strings.TrimSpace(string(out))
	if output != "tar.gz" {
		t.Errorf("expected tar.gz for Darwin, got: %s", output)
	}
}

func TestCreateMCPJson(t *testing.T) {
	tmpDir := t.TempDir()
	script := `
` + extractFunction(installShPath(), "create_mcp_json") + `
OS=linux
plugin_dir="` + tmpDir + `"
create_mcp_json "$plugin_dir"
cat "$plugin_dir/.mcp.json"
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("create_mcp_json failed: %v\nOutput: %s", err, out)
	}
	output := string(out)
	if !strings.Contains(output, "grimorio") {
		t.Error(".mcp.json must contain grimorio key")
	}
	if !strings.Contains(output, "command") {
		t.Error(".mcp.json must contain command field")
	}
}

// mergeTestScript returns a shell script that loads the merge function with the
// variables it needs, so the config merge can be exercised in isolation.
func mergeTestScript(tmpDir string) string {
	return `
` + extractFunction(installShPath(), "merge_opencode_config") + `
` + extractFunction(installShPath(), "write_grimorio_command") + `
` + extractFunction(installShPath(), "log") + `
` + extractFunction(installShPath(), "warn") + `
` + extractFunction(installShPath(), "success") + `
` + extractFunction(installShPath(), "command_exists") + `
HOME="` + tmpDir + `"
OS="linux"
INSTALL_DIR="$HOME/.grimorio"
OPENCODE_CONFIG_DIR="$HOME/.config/opencode"
OPENCODE_COMMANDS_DIR="$OPENCODE_CONFIG_DIR/commands"
merge_opencode_config
cat "$HOME/.config/opencode/opencode.json"
`
}

func TestMergeOpencodeConfig_CreateNew(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}

	tmpDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmpDir, ".config", "opencode"), 0755); err != nil {
		t.Fatalf("creating config dir: %v", err)
	}

	out, err := exec.Command("sh", "-c", mergeTestScript(tmpDir)).CombinedOutput()
	if err != nil {
		t.Fatalf("merge_opencode_config failed: %v\nOutput: %s", err, out)
	}
	output := string(out)

	if !strings.Contains(output, "servers") {
		t.Error("opencode.json must contain mcp.servers")
	}
	if !strings.Contains(output, "\"grimorio\"") {
		t.Error("opencode.json must contain grimorio config")
	}
	if !strings.Contains(output, "\"environment\"") {
		t.Error("mcp.servers.grimorio must carry an environment map")
	}
	if strings.Contains(output, "\"enabled\": true") {
		t.Error("opencode.json must use the V2 disabled flag, not the V1 enabled flag")
	}
	// Regression test: MCP must point to install dir, not plugin dir
	if strings.Contains(output, "plugins/grimorio/grimorio") {
		t.Error("MCP binary path must point to ~/.grimorio/grimorio, not the plugin directory")
	}
	if !strings.Contains(output, "/.grimorio/grimorio") {
		t.Error("MCP binary path must point to ~/.grimorio/grimorio")
	}

	commandPath := filepath.Join(tmpDir, ".config", "opencode", "commands", "grimorio.md")
	if _, err := os.Stat(commandPath); err != nil {
		t.Errorf("installer must write the /grimorio command file: %v", err)
	}
}

func TestMergeOpencodeConfig_PreservesExisting(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}

	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".config", "opencode")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("creating config dir: %v", err)
	}

	existingConfig := `{
  "custom_key": "custom_value",
  "mcp": {
    "legacy": {"enabled": true},
    "grimorio": {"command": ["/old/path"], "type": "local", "enabled": true}
  },
  "command": {"other": {"template": "keep"}}
}`
	configFile := filepath.Join(configDir, "opencode.json")
	if err := os.WriteFile(configFile, []byte(existingConfig), 0644); err != nil {
		t.Fatalf("writing existing config: %v", err)
	}

	out, err := exec.Command("sh", "-c", mergeTestScript(tmpDir)).CombinedOutput()
	if err != nil {
		t.Fatalf("merge_opencode_config failed: %v\nOutput: %s", err, out)
	}
	output := string(out)

	if !strings.Contains(output, "custom_key") {
		t.Error("opencode.json must preserve existing custom_key")
	}
	if !strings.Contains(output, "legacy") {
		t.Error("opencode.json must preserve unrelated mcp entries")
	}
	if !strings.Contains(output, "servers") {
		t.Error("opencode.json must contain mcp.servers after merge")
	}
	if !strings.Contains(output, "grimorio") {
		t.Error("opencode.json must contain grimorio config after merge")
	}
	if strings.Contains(output, "\"command\": [\n      \"/old/path\"") {
		t.Error("merge must replace the stale grimorio command path")
	}
	if !strings.Contains(output, "\"other\"") {
		t.Error("merge must preserve unrelated command entries")
	}
}

// Helper
// ---------------------------------------------------------------------------

// extractFunction pulls a shell function definition from a file by name.
// It returns everything from "funcname() {" to the matching closing brace.
func extractFunction(path, name string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(content), "\n")
	start := -1
	for i, line := range lines {
		if strings.Contains(line, name+"() {") || strings.Contains(line, name+" () {") {
			start = i
			break
		}
	}
	if start == -1 {
		return ""
	}

	// Track brace depth to find the matching closing brace
	depth := 0
	var result []string
	for i := start; i < len(lines); i++ {
		line := lines[i]
		// Count braces (rough heuristic)
		for _, ch := range line {
			switch ch {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		result = append(result, line)
		if depth == 0 && i > start {
			break
		}
	}
	return strings.Join(result, "\n")
}

// ---------------------------------------------------------------------------
// Hardened installer/update behavior
// ---------------------------------------------------------------------------

func TestInstallSh_UpdateHardening(t *testing.T) {
	content, err := os.ReadFile(installShPath())
	if err != nil {
		t.Fatal(err)
	}
	c := string(content)
	for _, want := range []string{
		"download_with_retry", "--connect-timeout", "--max-time", "--retry",
		"releases/latest/download", "verify_installation \"$tag\"",
		"previous binary restored", "Installed version:",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("install.sh missing hardened update behavior %q", want)
		}
	}
	if strings.Contains(c, "curl -sSL -o") {
		t.Error("install.sh still uses curl without fail/timeout/retry flags")
	}
}

func TestInstallSh_VerifyInstallationChecksVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test not portable to Windows")
	}
	tmpDir := t.TempDir()
	script := `
log() { printf "[Grimorio] %s\n" "$1" >&2; }
warn() { printf "[WARNING] %s\n" "$1" >&2; }
` + extractFunction(installShPath(), "verify_installation") + `
INSTALL_DIR="` + tmpDir + `"
cat > "$INSTALL_DIR/grimorio" <<'BIN'
#!/bin/sh
echo 'grimorio version v5.5.0 (commit: abc, build date: today, go: go1.25)'
BIN
chmod +x "$INSTALL_DIR/grimorio"
verify_installation v5.5.0 || exit 10
if verify_installation v9.9.9; then
  echo "SHOULD_HAVE_FAILED"
  exit 11
fi
echo VERIFY_OK
`
	cmd := exec.Command("sh", "-c", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("verify_installation test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "VERIFY_OK") || !strings.Contains(string(out), "Installed version:") {
		t.Fatalf("unexpected output: %s", out)
	}
}
