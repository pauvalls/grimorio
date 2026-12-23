package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// detectPlatform returns the current OS and architecture using runtime values.
func detectPlatform() (string, string, error) {
	return runtime.GOOS, runtime.GOARCH, nil
}

// mapGoArchToGoreleaser maps Go runtime OS/arch values to GoReleaser naming conventions.
// GoReleaser uses title-cased OS names and maps amd64 → x86_64.
func mapGoArchToGoreleaser(goos, goarch string) (string, string) {
	osName := goos
	if len(goos) > 0 {
		osName = strings.ToUpper(goos[:1]) + goos[1:]
	}
	archName := goarch
	if goarch == "amd64" {
		archName = "x86_64"
	}
	return osName, archName
}

// archiveName returns the GoReleaser archive filename for the given platform.
func archiveName(goos, goarch string) string {
	gos, arch := mapGoArchToGoreleaser(goos, goarch)
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("grimorio_%s_%s%s", gos, arch, ext)
}

// --- GitHub API ---

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

// fetchLatestRelease queries the GitHub API for the latest release.
// apiBaseURL is optional (for testing); defaults to https://api.github.com.
const (
	apiRequestTimeout = 30 * time.Second
	apiMaxAttempts    = 3
)

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute}
}

func sleepBackoff(attempt int) {
	if attempt <= 0 {
		return
	}
	time.Sleep(time.Duration(attempt) * 250 * time.Millisecond)
}

func fetchLatestRelease(owner, repo string, client *http.Client, apiBaseURL string) (*githubRelease, error) {
	if client == nil {
		client = &http.Client{Timeout: apiRequestTimeout}
	}
	if apiBaseURL == "" {
		apiBaseURL = "https://api.github.com"
	}

	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", apiBaseURL, owner, repo)
	var lastErr error
	for attempt := 1; attempt <= apiMaxAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), apiRequestTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			return nil, fmt.Errorf("creating request: %w", err)
		}
		req.Header.Set("Accept", "application/vnd.github.v3+json")
		req.Header.Set("User-Agent", "grimorio-updater")

		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = fmt.Errorf("fetching release: %w", err)
			if attempt < apiMaxAttempts {
				sleepBackoff(attempt)
				continue
			}
			return nil, lastErr
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = fmt.Errorf("reading release response: %w", readErr)
			if attempt < apiMaxAttempts {
				sleepBackoff(attempt)
				continue
			}
			return nil, lastErr
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
			if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && attempt < apiMaxAttempts {
				sleepBackoff(attempt)
				continue
			}
			return nil, lastErr
		}
		var release githubRelease
		if err := json.Unmarshal(body, &release); err != nil {
			return nil, fmt.Errorf("decoding release JSON: %w", err)
		}
		return &release, nil
	}
	return nil, lastErr
}

// findAsset locates the download URL for the platform archive and the checksums.txt URL.
func findAsset(release *githubRelease, goos, goarch string) (downloadURL, checksumURL string, err error) {
	expectedName := archiveName(goos, goarch)

	for _, asset := range release.Assets {
		if asset.Name == expectedName {
			downloadURL = asset.BrowserDownloadURL
		}
		if asset.Name == "checksums.txt" {
			checksumURL = asset.BrowserDownloadURL
		}
	}

	if downloadURL == "" {
		return "", "", fmt.Errorf("archive %s not found in release %s", expectedName, release.TagName)
	}

	return downloadURL, checksumURL, nil
}

// buildFallbackURL constructs a direct download URL using the static pattern.
func buildFallbackURL(owner, repo, tag, goos, goarch string) string {
	name := archiveName(goos, goarch)
	return fmt.Sprintf("https://github.com/%s/%s/releases/download/%s/%s", owner, repo, tag, name)
}
