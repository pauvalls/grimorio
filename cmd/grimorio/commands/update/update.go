package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/urfave/cli/v2"
)

// --- T005: Backup, Replace, Rollback ---

// backupCurrentBinary copies the current binary to a backup location.
func backupCurrentBinary(binaryPath, backupDir string) (string, error) {
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", fmt.Errorf("creating backup dir: %w", err)
	}

	backupPath := backupPathFor(binaryPath, backupDir)

	src, err := os.Open(binaryPath)
	if err != nil {
		return "", fmt.Errorf("opening current binary: %w", err)
	}
	defer func() { _ = src.Close() }()

	dst, err := os.Create(backupPath)
	if err != nil {
		return "", fmt.Errorf("creating backup file: %w", err)
	}
	defer func() { _ = dst.Close() }()

	if _, err := io.Copy(dst, src); err != nil {
		return "", fmt.Errorf("copying binary to backup: %w", err)
	}

	// Preserve executable permission
	if info, err := src.Stat(); err == nil {
		_ = os.Chmod(backupPath, info.Mode()|0111)
	}

	return backupPath, nil
}

func backupPathFor(binaryPath, backupDir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(binaryPath)))
	return filepath.Join(backupDir, fmt.Sprintf("grimorio-%s.backup", hex.EncodeToString(sum[:6])))
}

// replaceBinary atomically replaces the current binary with the new one.
// It uses a temp file + rename to avoid "text file busy" on Unix.
//
// Linux semantics: `os.Rename` succeeds even when the destination has an
// open file descriptor (the running process keeps the old inode via its fd,
// the new file at the same path is a fresh inode). This is the rolling
// update pattern that lets the MCP server keep running while the binary
// is replaced. The only failure mode is when something has the destination
// open for writing (mtime update on running), which is rare in practice.
func replaceBinary(binaryPath, newPath string) error {
	// Copy new binary to a unique temp location in the same directory
	tempFile, err := os.CreateTemp(filepath.Dir(binaryPath), "grimorio-update-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()

	if err := copyFile(newPath, tempPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("copying new binary to temp: %w", err)
	}

	// Make it executable
	if err := os.Chmod(tempPath, 0755); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("making new binary executable: %w", err)
	}

	// Atomic rename
	if err := os.Rename(tempPath, binaryPath); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("replacing binary: %w", err)
	}

	return nil
}

// rollback restores the backup binary.
func rollback(binaryPath, backupPath string) error {
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return fmt.Errorf("backup not found at %s", backupPath)
	}

	if err := copyFile(backupPath, binaryPath); err != nil {
		return fmt.Errorf("restoring backup: %w", err)
	}

	if err := os.Chmod(binaryPath, 0755); err != nil {
		return fmt.Errorf("setting executable permission on restored binary: %w", err)
	}

	return nil
}

// copyFile copies a file from src to dst.
func copyFile(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening source: %w", err)
	}
	defer func() { _ = source.Close() }()

	destination, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("creating destination: %w", err)
	}
	defer func() { _ = destination.Close() }()

	if _, err := io.Copy(destination, source); err != nil {
		return fmt.Errorf("copying data: %w", err)
	}

	return nil
}

// --- T006: Version Comparison ---

// isNewer compares two semantic version strings.
// Returns true if latest is newer than current.
func isNewer(current, latest string) (bool, error) {
	current = strings.TrimPrefix(current, "v")
	latest = strings.TrimPrefix(latest, "v")

	// "dev" or empty current version always needs update (if latest is valid)
	if current == "dev" || current == "" {
		return latest != "" && latest != "dev", nil
	}
	// "dev" as latest means no update available (development build)
	if latest == "dev" {
		return false, nil
	}
	// empty latest is invalid
	if latest == "" {
		return false, fmt.Errorf("invalid latest version: %q", latest)
	}

	currentParts := strings.Split(current, ".")
	latestParts := strings.Split(latest, ".")

	// Compare major, minor, patch
	for i := 0; i < 3 && i < len(currentParts) && i < len(latestParts); i++ {
		cv, err := strconv.Atoi(strings.Split(currentParts[i], "-")[0])
		if err != nil {
			return false, fmt.Errorf("parsing current version %q: %w", current, err)
		}
		lv, err := strconv.Atoi(strings.Split(latestParts[i], "-")[0])
		if err != nil {
			return false, fmt.Errorf("parsing latest version %q: %w", latest, err)
		}

		if lv > cv {
			return true, nil
		}
		if lv < cv {
			return false, nil
		}
	}

	// If numeric parts are equal, check for prerelease
	// v1.3.0 is NOT newer than v1.3.0, but v1.3.0-beta is older than v1.3.0
	if len(latestParts) >= 3 && strings.Contains(latestParts[2], "-") {
		// latest is a prerelease (e.g., 1.3.0-beta), current is stable at same version
		// current = 1.3.0, latest = 1.3.0-beta → latest is NOT newer
		if !strings.Contains(currentParts[2], "-") {
			return false, nil
		}
	}

	return false, nil
}

// --- Update Orchestration ---

type updater struct {
	repoOwner      string
	repoName       string
	installDirs    []string // every binary that must be replaced (CLI + MCP)
	backupDir      string
	apiBaseURL     string
	httpClient     *http.Client
	currentVersion string
	metadataPath   string
}

// discoverInstallDirs returns the list of binary paths that the updater
// should replace. It always includes the CLI binary (where the user invoked
// `grimorio update` from). It also includes the MCP server binary if it
// exists — the opencode MCP server runs grimorio from $HOME/.grimorio/grimorio
// (per `~/.config/opencode/plugins/grimorio/.mcp.json`), which is a separate
// path from the CLI binary in $HOME/.local/bin/grimorio.
//
// v5.4.5 addition: also discovers the plugin binary at
// $HOME/.config/opencode/plugins/grimorio/grimorio. This is a separate copy
// that opencode can use as an MCP server — it was previously missed, leaving
// the plugin binary stale after updates.
//
// Returning a path is non-fatal when the file does not exist: in that case,
// the user is probably running grimorio as a CLI only (no MCP server
// configured), and the update should still succeed for the CLI binary.
//
// The homeDir parameter is injected for testability (tests use t.TempDir()
// instead of touching the real $HOME).
func discoverInstallDirs(cliBinary, homeDir string) ([]string, error) {
	dirs := []string{}
	seen := map[string]bool{}
	add := func(path string) {
		clean := filepath.Clean(path)
		key := clean
		if real, err := filepath.EvalSymlinks(clean); err == nil {
			key = real
		}
		if seen[key] {
			return
		}
		seen[key] = true
		// Keep the path the caller should write to. If it is a symlink,
		// write through to the resolved target so both the CLI link and the
		// canonical binary stay coherent.
		if real, err := filepath.EvalSymlinks(clean); err == nil {
			dirs = append(dirs, real)
			return
		}
		dirs = append(dirs, clean)
	}

	add(cliBinary)

	// Standard user binary path installed by install.sh. This can be a
	// symlink or a copy of the canonical binary; include it so a stale copy
	// is repaired regardless of which path invoked the updater.
	localBin := filepath.Join(homeDir, ".local", "bin", "grimorio")
	if goos := runtime.GOOS; goos == "windows" {
		localBin += ".exe"
	}
	if _, err := os.Lstat(localBin); err == nil {
		add(localBin)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("checking CLI binary at %s: %w", localBin, err)
	}

	// MCP binary at $HOME/.grimorio/grimorio (canonical install path)
	mcpBinary := filepath.Join(homeDir, ".grimorio", "grimorio")
	if goos := runtime.GOOS; goos == "windows" {
		mcpBinary += ".exe"
	}
	if _, err := os.Stat(mcpBinary); err == nil {
		add(mcpBinary)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("checking MCP binary at %s: %w", mcpBinary, err)
	}

	// Plugin binary at $HOME/.config/opencode/plugins/grimorio/grimorio
	// (opencode MCP plugin path). This is a separate copy that the repo's
	// .mcp.json may reference, and it MUST be updated alongside the others.
	pluginBinary := filepath.Join(homeDir, ".config", "opencode", "plugins", "grimorio", "grimorio")
	if goos := runtime.GOOS; goos == "windows" {
		pluginBinary += ".exe"
	}
	if _, err := os.Stat(pluginBinary); err == nil {
		add(pluginBinary)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("checking plugin binary at %s: %w", pluginBinary, err)
	}

	return dirs, nil
}

// --- T009: Per-Install-Dir Version Detection ---
//
// v5.3.1 regression: `grimorio update` previously only compared the
// invoking CLI binary's version (`u.currentVersion`) against the latest
// release tag. If the CLI was up to date but the MCP binary
// ($HOME/.grimorio/grimorio) was older, the updater exited with
// "Already up to date" and never touched the stale MCP binary.
//
// The fix detects the version reported by EVERY install dir and uses the
// MIN of those versions as the "current" baseline. If the min is older
// than the latest tag, we update ALL dirs (the ones that are already
// current get backed up and replaced with the same new content — safe
// and idempotent).

// detectInstallDirVersion runs `binaryPath --version` and extracts the
// semver tag from the output. The real grimorio binary prints:
//
//	grimorio version vX.Y.Z (commit: ..., build date: ..., go: ...)
//
// We anchor on the `version vX.Y.Z` token so a future change to the
// trailing fields (e.g. swapping `build date` for `built`) doesn't
// silently break detection.
func detectInstallDirVersion(binaryPath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "--version")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("executing %s --version: %w", binaryPath, err)
	}
	return parseBinaryVersionOutput(string(output))
}

// parseBinaryVersionOutput extracts the vX.Y.Z token from grimorio's
// --version output. Returns an error if the output does not look like
// a grimorio version banner.
func parseBinaryVersionOutput(output string) (string, error) {
	// Expect the literal prefix "grimorio version " — this is the only
	// thing we anchor on, so trailing fields are free to change.
	const prefix = "grimorio version "
	idx := strings.Index(output, prefix)
	if idx < 0 {
		return "", fmt.Errorf("parsing version output: missing %q in %q", prefix, strings.TrimSpace(output))
	}
	rest := output[idx+len(prefix):]
	// The version is everything up to the first whitespace, '(', or end
	// of string. vX.Y.Z is enough — we deliberately don't try to parse
	// prerelease suffixes here; isNewer handles those.
	end := len(rest)
	for i, r := range rest {
		if r == ' ' || r == '\t' || r == '(' || r == '\n' || r == '\r' {
			end = i
			break
		}
	}
	version := strings.TrimSpace(rest[:end])
	if version == "" {
		return "", fmt.Errorf("parsing version output: empty version in %q", strings.TrimSpace(output))
	}
	return version, nil
}

// detectCurrentVersion returns the lowest version reported by any of the
// install dirs. If detection fails for a dir (e.g. the binary is missing
// or corrupted), we fall back to `u.currentVersion` for that dir — this
// keeps the updater robust against weird states (broken symlink, partial
// install) without silently skipping a needed update.
//
// Returns a human-readable summary for the user-facing log line.
func (u *updater) detectCurrentVersion() (string, map[string]string) {
	versions := make(map[string]string, len(u.installDirs))
	for _, dir := range u.installDirs {
		v, err := detectInstallDirVersion(dir)
		if err != nil {
			// Fall back to the invoking binary's reported version. This
			// is intentionally non-fatal: a corrupt binary in one dir
			// shouldn't block updates to the others.
			fmt.Printf("Warning: could not detect version of %s (%v); assuming %s\n", dir, err, u.currentVersion)
			v = u.currentVersion
		}
		versions[dir] = v
	}
	minVersion := u.currentVersion
	for _, v := range versions {
		older, err := isNewer(v, minVersion)
		if err != nil {
			// Unparseable version from one dir — keep the running
			// baseline. Don't fail the whole update over it.
			fmt.Printf("Warning: could not compare version %q against %q: %v\n", v, minVersion, err)
			continue
		}
		if older {
			minVersion = v
		}
	}
	return minVersion, versions
}

type updateOptions struct {
	DryRun bool
	Check  bool
	Force  bool
}

func sortedVersionPaths(versions map[string]string) []string {
	paths := make([]string, 0, len(versions))
	for p := range versions {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

func printDetectedVersions(versions map[string]string) {
	for _, dir := range sortedVersionPaths(versions) {
		fmt.Printf("  %s: %s\n", dir, versions[dir])
	}
}

func sameVersion(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(a, "v")), strings.TrimSpace(strings.TrimPrefix(b, "v")))
}

func (u *updater) writeMetadata(latestTag string) {
	if u.metadataPath == "" {
		return
	}
	versions := make(map[string]string, len(u.installDirs))
	for _, dir := range u.installDirs {
		if v, err := detectInstallDirVersion(dir); err == nil {
			versions[dir] = v
		}
	}
	meta := map[string]any{
		"version":     latestTag,
		"installedAt": time.Now().UTC().Format(time.RFC3339),
		"installDir":  filepath.Dir(u.installDirs[0]),
		"binaries":    versions,
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.metadataPath), 0755); err != nil {
		return
	}
	tmp := u.metadataPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0644); err != nil {
		return
	}
	_ = os.Rename(tmp, u.metadataPath)
}

// runUpdate keeps the original boolean API for tests and callers.
func (u *updater) runUpdate(dryRun bool) error {
	return u.runUpdateWithOptions(updateOptions{DryRun: dryRun})
}

func (u *updater) runUpdateWithOptions(opts updateOptions) error {
	goos, goarch, err := detectPlatform()
	if err != nil {
		return fmt.Errorf("detecting platform: %w", err)
	}
	if u.httpClient == nil {
		u.httpClient = defaultHTTPClient()
	}

	fmt.Printf("Checking for updates (platform: %s/%s)...\n", goos, goarch)

	// Detect every install dir before hitting the network so "already up to
	// date" is cheap and stale MCP/plugin binaries are caught.
	currentBaseline, perDirVersions := u.detectCurrentVersion()
	fmt.Println("Installed versions:")
	printDetectedVersions(perDirVersions)
	fmt.Printf("Current baseline: %s\n", currentBaseline)

	release, err := fetchLatestRelease(u.repoOwner, u.repoName, u.httpClient, u.apiBaseURL)
	if err != nil {
		return fmt.Errorf("fetching latest release: %w", err)
	}
	latestTag := release.TagName
	fmt.Printf("Latest release: %s\n", latestTag)

	needsUpdate, err := isNewer(currentBaseline, latestTag)
	if err != nil {
		return fmt.Errorf("comparing versions: %w", err)
	}
	if opts.Force && latestTag != "" && latestTag != "dev" {
		needsUpdate = true
	}

	if opts.Check {
		if needsUpdate {
			fmt.Printf("Update available: %s -> %s (run 'grimorio update' to install)\n", currentBaseline, latestTag)
		} else {
			fmt.Printf("Already up to date (%s)\n", latestTag)
		}
		return nil
	}

	if !needsUpdate {
		fmt.Println("Already up to date")
		return nil
	}

	fmt.Printf("Update available: %s -> %s\n", currentBaseline, latestTag)

	if opts.DryRun {
		fmt.Println("Dry run: would download and install", latestTag)
		return nil
	}

	downloadURL, checksumURL, err := findAsset(release, goos, goarch)
	if err != nil {
		return fmt.Errorf("finding asset: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "grimorio-update-*")
	if err != nil {
		return fmt.Errorf("creating temp dir: %w", err)
	}
	defer cleanupOnError([]string{tmpDir})

	archivePath := filepath.Join(tmpDir, archiveName(goos, goarch))

	fmt.Printf("Downloading %s...\n", downloadURL)
	if err := downloadFile(downloadURL, archivePath, u.httpClient); err != nil {
		return fmt.Errorf("downloading archive: %w", err)
	}

	if checksumURL != "" {
		checksumsPath := filepath.Join(tmpDir, "checksums.txt")
		if err := downloadFile(checksumURL, checksumsPath, u.httpClient); err != nil {
			return fmt.Errorf("downloading checksums: %w", err)
		}
		checksumsData, err := os.ReadFile(checksumsPath)
		if err != nil {
			return fmt.Errorf("reading checksums: %w", err)
		}
		expectedHash, err := parseChecksums(string(checksumsData), archiveName(goos, goarch))
		if err != nil {
			return fmt.Errorf("parsing checksums: %w", err)
		}
		fmt.Println("Verifying checksum...")
		if err := verifyChecksum(archivePath, expectedHash); err != nil {
			return fmt.Errorf("checksum verification failed: %w", err)
		}
		fmt.Println("Checksum verified")
	} else {
		fmt.Println("Warning: release has no checksums.txt; skipping checksum verification")
	}

	extractDir := filepath.Join(tmpDir, "extracted")
	if err := os.MkdirAll(extractDir, 0755); err != nil {
		return fmt.Errorf("creating extract dir: %w", err)
	}

	fmt.Println("Extracting archive...")
	if err := extractArchive(archivePath, extractDir); err != nil {
		return fmt.Errorf("extracting archive: %w", err)
	}
	if err := validateExtractedContents(extractDir); err != nil {
		return fmt.Errorf("validating extracted contents: %w", err)
	}
	newBinaryPath, err := findBinaryInExtractedDir(extractDir)
	if err != nil {
		return fmt.Errorf("finding binary in extracted archive: %w", err)
	}

	var errors []string
	for _, binaryPath := range u.installDirs {
		fmt.Printf("Installing new binary at %s...\n", binaryPath)
		backupPath := ""
		if _, err := os.Stat(binaryPath); err == nil {
			bp, berr := backupCurrentBinary(binaryPath, u.backupDir)
			if berr != nil {
				errors = append(errors, fmt.Sprintf("backing up %s: %v", binaryPath, berr))
				continue
			}
			backupPath = bp
		}
		if err := os.MkdirAll(filepath.Dir(binaryPath), 0755); err != nil {
			errors = append(errors, fmt.Sprintf("creating dir for %s: %v", binaryPath, err))
			continue
		}
		if rerr := replaceBinary(binaryPath, newBinaryPath); rerr != nil {
			errors = append(errors, fmt.Sprintf("replacing %s: %v", binaryPath, rerr))
			if backupPath != "" {
				if rberr := rollback(binaryPath, backupPath); rberr != nil {
					errors = append(errors, fmt.Sprintf("rollback for %s: %v", binaryPath, rberr))
				}
			}
			continue
		}
		installedVersion, verr := detectInstallDirVersion(binaryPath)
		if verr != nil || !sameVersion(installedVersion, latestTag) {
			detail := fmt.Sprintf("installed version %q does not match expected %q", installedVersion, latestTag)
			if verr != nil {
				detail = fmt.Sprintf("could not verify installed version: %v", verr)
			}
			errors = append(errors, fmt.Sprintf("verifying %s: %s", binaryPath, detail))
			if backupPath != "" {
				if rberr := rollback(binaryPath, backupPath); rberr != nil {
					errors = append(errors, fmt.Sprintf("rollback for %s: %v", binaryPath, rberr))
				}
			} else {
				_ = os.Remove(binaryPath)
			}
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("update completed with errors: %s", strings.Join(errors, "; "))
	}

	u.writeMetadata(latestTag)
	fmt.Println("Installed verified versions:")
	finalVersions := make(map[string]string, len(u.installDirs))
	for _, dir := range u.installDirs {
		if v, verr := detectInstallDirVersion(dir); verr == nil {
			finalVersions[dir] = v
		} else {
			finalVersions[dir] = "unknown"
		}
	}
	printDetectedVersions(finalVersions)
	fmt.Printf("Successfully updated to %s!\n", latestTag)
	return nil
}

// --- T007: CLI Registration ---

// NewUpdateCommand returns the "update" CLI command.
func NewUpdateCommand(currentVersion string) *cli.Command {
	return &cli.Command{
		Name:  "update",
		Usage: "Update grimorio to the latest version",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "Show what would be updated without making changes",
			},
			&cli.BoolFlag{
				Name:  "check",
				Usage: "Check installed and latest versions without downloading anything",
			},
			&cli.BoolFlag{
				Name:  "force",
				Usage: "Reinstall the latest release even if the current version matches",
			},
		},
		Action: func(cCtx *cli.Context) error {
			exePath, err := os.Executable()
			if err != nil {
				return fmt.Errorf("finding current executable: %w", err)
			}
			exePath, err = filepath.EvalSymlinks(exePath)
			if err != nil {
				return fmt.Errorf("resolving executable path: %w", err)
			}

			home, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("finding home directory: %w", err)
			}
			backupDir := filepath.Join(home, ".grimorio")
			installDirs, err := discoverInstallDirs(exePath, home)
			if err != nil {
				return fmt.Errorf("discovering install dirs: %w", err)
			}

			u := &updater{
				repoOwner:      "pauvalls",
				repoName:       "grimorio",
				installDirs:    installDirs,
				backupDir:      backupDir,
				currentVersion: currentVersion,
				httpClient:     defaultHTTPClient(),
				metadataPath:   filepath.Join(home, ".config", "grimorio", "install-meta.json"),
			}
			return u.runUpdateWithOptions(updateOptions{
				DryRun: cCtx.Bool("dry-run"),
				Check:  cCtx.Bool("check"),
				Force:  cCtx.Bool("force"),
			})
		},
	}
}
