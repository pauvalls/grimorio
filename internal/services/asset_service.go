package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pauvalls/grimorio/internal/image"
	"github.com/pauvalls/grimorio/internal/raster"
	"github.com/pauvalls/grimorio/internal/svg"
	"golang.org/x/time/rate"
)

// campaignLimiters holds a per-campaign rate limiter for image generation.
// This prevents one campaign from starving others while still respecting
// API rate limits per campaign.
var (
	campaignLimiters   = make(map[string]*rate.Limiter)
	campaignLimitersMu sync.RWMutex
)

// getCampaignLimiter returns (or creates) a rate limiter for the given campaign.
// The limiter allows 1 request every 3 seconds with a burst of 1.
func getCampaignLimiter(campaign string) *rate.Limiter {
	campaignLimitersMu.RLock()
	lim, ok := campaignLimiters[campaign]
	campaignLimitersMu.RUnlock()
	if ok {
		return lim
	}

	campaignLimitersMu.Lock()
	defer campaignLimitersMu.Unlock()
	// Double-check after acquiring write lock.
	if lim, ok := campaignLimiters[campaign]; ok {
		return lim
	}
	lim = rate.NewLimiter(rate.Every(3*time.Second), 1)
	campaignLimiters[campaign] = lim
	return lim
}

// AssetService handles asset generation (maps, images, dividers)
type AssetService struct {
	baseDir       string
	imgConfig     image.Config
	imageProvider image.Provider // injectable for testing
	imageCache    *image.ImageCache
}

// NewAssetService creates a new asset service
func NewAssetService(baseDir string, imgConfig image.Config) *AssetService {
	return &AssetService{
		baseDir:   baseDir,
		imgConfig: imgConfig,
	}
}

// NewAssetServiceWithProvider creates a new asset service with a custom provider (for testing)
func NewAssetServiceWithProvider(baseDir string, provider image.Provider) *AssetService {
	return &AssetService{
		baseDir:       baseDir,
		imageProvider: provider,
	}
}

// WithCache attaches an ImageCache to the service and returns the receiver
// for fluent chaining. When set, the provider chain is wrapped in a
// CachingProvider so repeated generations with the same inputs are served
// from cache.
func (s *AssetService) WithCache(c *image.ImageCache) *AssetService {
	s.imageCache = c
	return s
}

func (s *AssetService) campaignDir(campaign string) string {
	return filepath.Join(s.baseDir, campaign)
}

func (s *AssetService) assetsDir(campaign string) string {
	return filepath.Join(s.campaignDir(campaign), "assets")
}

// GenerateMap generates a detailed procedural battle map PNG.
func (s *AssetService) GenerateMap(campaign, filename, style, title string, rooms int, labels []string) (string, error) {
	cfg := svg.DefaultBattleMapConfig()
	if style != "" {
		cfg.Style = svg.MapStyle(style)
	}
	if title != "" {
		cfg.Title = title
	}
	cfg.NumRooms = rooms
	if len(labels) > 0 {
		cfg.Labels = labels
	}

	pngBytes, err := raster.GenerateBattleMapPNG(cfg)
	if err != nil {
		return "", fmt.Errorf("failed to render map PNG: %w", err)
	}
	assetsDir := s.assetsDir(campaign)
	outputPath := filepath.Join(assetsDir, ensurePNGExt(filename))
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create assets dir: %w", err)
	}
	if err := writeFileAtomic(outputPath, pngBytes); err != nil {
		return "", fmt.Errorf("failed to write map to %s: %w", outputPath, err)
	}
	return outputPath, nil
}

// GenerateDivider generates a decorative PNG divider (transparent background).
func (s *AssetService) GenerateDivider(campaign, filename, style string, width int) (string, error) {
	if style == "" {
		style = "ornate"
	}
	pngBytes, err := raster.GenerateDividerPNG(width, style)
	if err != nil {
		return "", fmt.Errorf("failed to render divider PNG: %w", err)
	}
	assetsDir := s.assetsDir(campaign)
	outputPath := filepath.Join(assetsDir, ensurePNGExt(filename))
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create assets dir: %w", err)
	}
	if err := writeFileAtomic(outputPath, pngBytes); err != nil {
		return "", fmt.Errorf("failed to write divider to %s: %w", outputPath, err)
	}
	return outputPath, nil
}

// GenerateImage generates an image using AI with fallback providers.
// Rate limiting is per-campaign so different campaigns can generate in parallel.
func (s *AssetService) GenerateImage(campaign, filename, prompt, imgType string) (string, error) {
	return s.generateImageImpl(campaign, filename, prompt, imgType, false)
}

// GenerateImageForce is GenerateImage with force_regenerate=true. It
// bypasses the cache read layer, calls the provider chain, and writes
// the fresh bytes back to the cache.
func (s *AssetService) GenerateImageForce(campaign, filename, prompt, imgType string, force bool) (string, error) {
	return s.generateImageImpl(campaign, filename, prompt, imgType, force)
}

func (s *AssetService) generateImageImpl(campaign, filename, prompt, imgType string, forceRegenerate bool) (string, error) {
	lim := getCampaignLimiter(campaign)
	if err := lim.Wait(context.Background()); err != nil {
		return "", fmt.Errorf("rate limiter error: %w", err)
	}

	outputPath := filepath.Join(s.assetsDir(campaign), ensureImageExt(filename))

	if forceRegenerate {
		// Bypass cache read; still write on success.
		data, err := s.generateBypassingCache(prompt)
		if err != nil {
			return "", fmt.Errorf("image generation failed (force): %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
			return "", fmt.Errorf("failed to create output dir: %w", err)
		}
		if err := os.WriteFile(outputPath, data, 0644); err != nil {
			return "", fmt.Errorf("failed to write image: %w", err)
		}
		return outputPath, nil
	}

	providers := s.getProviders()
	_, err := image.GenerateAndSaveWithFallback(providers, prompt, outputPath)
	if err != nil {
		return "", fmt.Errorf("image generation failed (tried %d providers): %w", len(providers), err)
	}
	return outputPath, nil
}

// generateBypassingCache calls the underlying provider chain directly
// (no cache read) and writes the result to the cache. It supports two
// configurations:
//
//  1. The chain is wrapped in a CachingProvider → use BypassAndWrite.
//  2. A custom provider is injected for tests → call it directly and
//     write to the cache if a cache is attached.
func (s *AssetService) generateBypassingCache(prompt string) ([]byte, error) {
	chain := s.getProviders()
	if len(chain) == 0 {
		return nil, fmt.Errorf("no providers configured")
	}
	if cp, ok := chain[0].(*image.CachingProvider); ok {
		data, _, err := cp.BypassAndWrite(prompt)
		return data, err
	}
	// Direct provider (e.g. test mock). Bypass any caching: just call it.
	data, err := chain[0].Generate(prompt)
	if err != nil {
		return nil, err
	}
	if s.imageCache != nil {
		providerName := chain[0].Name()
		model := s.imgConfig.DalleModel
		if providerName != "dalle" {
			model = "flux"
		}
		key := image.ComputeKey(prompt, providerName, model,
			s.imgConfig.Width, s.imgConfig.Height, s.imgConfig.Seed)
		s.imageCache.Put(key, data)
	}
	return data, nil
}

// getProviders returns the list of providers to try.
// When a custom provider is injected (for testing) it is used as the
// primary, regardless of whether a cache is attached. When no custom
// provider is set, the default fallback chain is built. If a cache is
// attached, the chain is wrapped in a CachingProvider.
func (s *AssetService) getProviders() []image.Provider {
	var inner []image.Provider
	if s.imageProvider != nil {
		inner = []image.Provider{s.imageProvider}
	} else {
		inner = image.NewProviderChain(s.imgConfig)
	}
	if s.imageCache == nil {
		return inner
	}
	// Wrap the (possibly custom) inner chain in a CachingProvider.
	providerName := s.imgConfig.Provider
	if s.imageProvider != nil {
		providerName = s.imageProvider.Name()
	}
	if providerName == "" {
		providerName = inner[0].Name()
	}
	model := s.imgConfig.DalleModel
	if providerName != "dalle" {
		model = "flux"
	}
	cp := image.NewCachingProvider(inner, s.imageCache, image.CachingProviderConfig{
		Provider: providerName,
		Model:    model,
		Width:    s.imgConfig.Width,
		Height:   s.imgConfig.Height,
		Seed:     s.imgConfig.Seed,
	})
	return []image.Provider{cp}
}

// InsertImageReference inserts an image reference into a markdown file.
// It finds the section by heading and appends the image reference after the
// section content. If section is empty, appends to the end of the file. A
// missing markdown file (for example a fresh campaign without maps/maps.md) is
// created with a neutral "# Maps" heading, and a missing section is appended as
// a new "## <section>" section, so generated maps are never silently dropped
// from the campaign markdown and its PDF.
func (s *AssetService) InsertImageReference(campaign, markdownFile, section, alt, filename string) error {
	if markdownFile == "" {
		return nil // No markdown file specified, skip
	}

	// Resolve markdown path
	mdPath := markdownFile
	if !filepath.IsAbs(mdPath) {
		mdPath = filepath.Join(s.campaignDir(campaign), markdownFile)
	}

	// Read markdown content; create a fresh index file when it does not exist.
	content, err := os.ReadFile(mdPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("failed to read markdown file %s: %w", mdPath, err)
		}
		content = []byte("# Maps\n")
	}

	imageExt := ensureImageExt(filename)
	// Idempotent: skip when the exact asset reference is already present.
	if strings.Contains(string(content), "](assets/"+imageExt+")") {
		return nil
	}

	// Build image reference
	imgRef := fmt.Sprintf("\n![%s](assets/%s)\n", alt, imageExt)

	var newContent string
	if section == "" {
		// Append to end of file
		newContent = string(content) + imgRef
	} else {
		// Find the section and insert after it
		newContent = insertAfterSection(string(content), section, imgRef)
	}

	if err := os.MkdirAll(filepath.Dir(mdPath), 0755); err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", mdPath, err)
	}
	if err := writeFileAtomic(mdPath, []byte(newContent)); err != nil {
		return fmt.Errorf("failed to write markdown file %s: %w", mdPath, err)
	}

	return nil
}

// insertAfterSection finds a section heading in markdown and inserts text after its content.
// It looks for the next heading at the same or higher level to determine section boundaries.
// If the section does not exist it appends a new section with the insertion instead of
// dropping it.
func insertAfterSection(content, section, insertion string) string {
	lines := strings.Split(content, "\n")
	var result []string
	found := false
	inserted := false
	sectionLevel := 0

	for _, line := range lines {
		if !found {
			// Check if this line is the section heading
			level := headingLevel(line)
			if level > 0 {
				headingText := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "#"), "#"))
				headingText = strings.TrimSpace(headingText)
				if strings.EqualFold(headingText, section) {
					found = true
					sectionLevel = level
					result = append(result, line)
					continue
				}
			}
			result = append(result, line)
		} else if !inserted {
			// Check if we've reached the next section at same or higher level
			level := headingLevel(line)
			if level > 0 && level <= sectionLevel {
				// Insert before this new section
				result = append(result, insertion)
				inserted = true
			}
			result = append(result, line)
		} else {
			result = append(result, line)
		}
	}

	if !found {
		base := strings.TrimRight(content, "\n")
		if base == "" {
			return "## " + section + insertion
		}
		return base + "\n\n## " + section + insertion
	}
	// If section was found but never inserted (end of file)
	if !inserted {
		result = append(result, insertion)
	}

	return strings.Join(result, "\n")
}

// headingLevel returns the heading level (1-6) or 0 if not a heading
func headingLevel(line string) int {
	line = strings.TrimSpace(line)
	for i := 1; i <= 6; i++ {
		prefix := strings.Repeat("#", i) + " "
		if strings.HasPrefix(line, prefix) {
			return i
		}
	}
	return 0
}

// ensurePNGExt normalizes procedural asset filenames to .png. Legacy .svg
// names are rewritten to .png so callers never end up with SVG output.
func ensurePNGExt(filename string) string {
	ext := filepath.Ext(filename)
	if strings.EqualFold(ext, ".png") {
		return filename
	}
	if ext != "" {
		return strings.TrimSuffix(filename, ext) + ".png"
	}
	return filename + ".png"
}

// ensureImageExt ensures filename has an image extension, defaulting to .png.
// Legacy .svg names are rewritten to .png.
func ensureImageExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp" {
		return filename
	}
	if ext == ".svg" {
		return strings.TrimSuffix(filename, filepath.Ext(filename)) + ".png"
	}
	return filename + ".png"
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
