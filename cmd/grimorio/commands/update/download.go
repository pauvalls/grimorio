package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// downloadFile downloads a URL to a local file with per-request timeouts and retries.
func downloadFile(url, dest string, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			return fmt.Errorf("creating download request: %w", err)
		}
		req.Header.Set("User-Agent", "grimorio-updater")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = fmt.Errorf("downloading %s: %w", url, err)
			if attempt < 3 {
				sleepBackoff(attempt)
				continue
			}
			return lastErr
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			lastErr = fmt.Errorf("download returned status %d for %s", resp.StatusCode, url)
			if (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) && attempt < 3 {
				sleepBackoff(attempt)
				continue
			}
			return lastErr
		}
		out, err := os.Create(dest)
		if err != nil {
			_ = resp.Body.Close()
			cancel()
			return fmt.Errorf("creating dest file %s: %w", dest, err)
		}
		_, copyErr := io.Copy(out, resp.Body)
		closeErr := out.Close()
		_ = resp.Body.Close()
		cancel()
		if copyErr != nil {
			_ = os.Remove(dest)
			lastErr = fmt.Errorf("writing download to %s: %w", dest, copyErr)
			if attempt < 3 {
				sleepBackoff(attempt)
				continue
			}
			return lastErr
		}
		if closeErr != nil {
			_ = os.Remove(dest)
			return fmt.Errorf("closing download %s: %w", dest, closeErr)
		}
		return nil
	}
	return lastErr
}

// verifyChecksum computes the SHA256 of filePath and compares it to expectedHash.
func verifyChecksum(filePath, expectedHash string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("opening file for checksum: %w", err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("computing checksum: %w", err)
	}

	computed := fmt.Sprintf("%x", h.Sum(nil))
	if computed != strings.ToLower(expectedHash) {
		return fmt.Errorf("checksum mismatch: computed %s, expected %s", computed, expectedHash)
	}

	return nil
}

// parseChecksums parses a checksums.txt content and returns the hash for the given filename.
func parseChecksums(checksums, filename string) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(checksums))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if fields[1] == filename {
			return fields[0], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("reading checksums: %w", err)
	}
	return "", fmt.Errorf("checksum for %s not found", filename)
}

// extractArchive dispatches to the correct extractor based on file extension.
func extractArchive(archivePath, destDir string) error {
	if strings.HasSuffix(archivePath, ".zip") {
		return extractZip(archivePath, destDir)
	}
	if strings.HasSuffix(archivePath, ".tar.gz") || strings.HasSuffix(archivePath, ".tgz") {
		return extractTarGz(archivePath, destDir)
	}
	return fmt.Errorf("unsupported archive format: %s", archivePath)
}

// extractTarGz extracts a .tar.gz archive to destDir.
func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("opening archive: %w", err)
	}
	defer func() { _ = f.Close() }()

	gzReader, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("not a valid gzip file: %w", err)
	}
	defer func() { _ = gzReader.Close() }()

	tarReader := tar.NewReader(gzReader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar: %w", err)
		}

		// Security: prevent directory traversal
		if strings.Contains(header.Name, "..") {
			return fmt.Errorf("security error: archive contains path with ..: %s", header.Name)
		}

		targetPath := filepath.Join(destDir, header.Name)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, os.FileMode(header.Mode)); err != nil {
				return fmt.Errorf("creating dir %s: %w", targetPath, err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
				return fmt.Errorf("creating parent dir for %s: %w", targetPath, err)
			}
			out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return fmt.Errorf("creating file %s: %w", targetPath, err)
			}
			if _, err := io.Copy(out, tarReader); err != nil {
				_ = out.Close()
				return fmt.Errorf("writing file %s: %w", targetPath, err)
			}
			_ = out.Close()
		default:
			// Skip symlinks and other special files for security
			continue
		}
	}

	return nil
}

// extractZip extracts a .zip archive to destDir.
func extractZip(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("opening zip: %w", err)
	}
	defer func() { _ = r.Close() }()

	for _, f := range r.File {
		// Security: prevent directory traversal
		if strings.Contains(f.Name, "..") {
			return fmt.Errorf("security error: archive contains path with ..: %s", f.Name)
		}

		targetPath := filepath.Join(destDir, f.Name)

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, f.Mode()); err != nil {
				return fmt.Errorf("creating dir %s: %w", targetPath, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return fmt.Errorf("creating parent dir for %s: %w", targetPath, err)
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("opening zip entry %s: %w", f.Name, err)
		}

		out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			_ = rc.Close()
			return fmt.Errorf("creating file %s: %w", targetPath, err)
		}

		_, err = io.Copy(out, rc)
		_ = rc.Close()
		_ = out.Close()
		if err != nil {
			return fmt.Errorf("writing file %s: %w", targetPath, err)
		}
	}

	return nil
}

// findBinaryInExtractedDir searches for the grimorio binary in the extracted directory,
// handling GoReleaser's subdirectory wrapping.
func findBinaryInExtractedDir(dir string) (string, error) {
	binaryName := "grimorio"

	// Check root first
	rootPath := filepath.Join(dir, binaryName)
	if _, err := os.Stat(rootPath); err == nil {
		return rootPath, nil
	}

	// Check subdirectories (GoReleaser wraps in a directory)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("reading extract dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			subPath := filepath.Join(dir, entry.Name(), binaryName)
			if _, err := os.Stat(subPath); err == nil {
				return subPath, nil
			}
		}
	}

	return "", fmt.Errorf("binary not found in extracted archive")
}

// validateExtractedContents checks that the extracted directory contains a grimorio binary.
func validateExtractedContents(dir string) error {
	_, err := findBinaryInExtractedDir(dir)
	return err
}

// cleanupOnError removes temporary files when an error occurs.
func cleanupOnError(paths []string) {
	for _, p := range paths {
		_ = os.RemoveAll(p)
	}
}
