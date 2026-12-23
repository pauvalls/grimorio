package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/raster"
)

// PlayerMapService generates player-facing maps with secrets redacted.
type PlayerMapService struct {
	mapRepo PlayerMapRepository
}

// PlayerMapRepository defines repository interface for player maps.
type PlayerMapRepository interface {
	Create(ctx context.Context, campaignID string, playerMap *domain.PlayerMap) error
	Read(ctx context.Context, campaignID string, mapID string) (*domain.PlayerMap, error)
	Update(ctx context.Context, campaignID string, playerMap *domain.PlayerMap) error
	Delete(ctx context.Context, campaignID string, mapID string) error
	GetByArea(ctx context.Context, campaignID string, areaID string) ([]*domain.PlayerMap, error)
}

// NewPlayerMapService creates a new PlayerMapService.
func NewPlayerMapService(mapRepo PlayerMapRepository) *PlayerMapService {
	return &PlayerMapService{mapRepo: mapRepo}
}

// GeneratePlayerVariant generates a player-facing map from a DM map.
func (s *PlayerMapService) GeneratePlayerVariant(ctx context.Context, campaignID string, dmMapID string, areaID string) (*domain.PlayerMap, error) {
	// Load the source DM map from the repository
	dmMap, err := s.mapRepo.Read(ctx, campaignID, dmMapID)
	if err != nil {
		return nil, fmt.Errorf("failed to load DM map: %w", err)
	}

	// Redact secret features
	playerMap, err := s.RedactSecretFeatures(ctx, dmMap)
	if err != nil {
		return nil, fmt.Errorf("failed to redact secrets: %w", err)
	}

	// Override area ID
	playerMap.AreaID = areaID
	playerMap.CampaignID = campaignID

	if err := playerMap.Validate(); err != nil {
		return nil, fmt.Errorf("generated player map validation failed: %w", err)
	}

	// Persist the player map
	if err := s.mapRepo.Create(ctx, campaignID, playerMap); err != nil {
		return nil, fmt.Errorf("failed to save player map: %w", err)
	}

	return playerMap, nil
}

// ExportMap exports a map in the specified format. For repository
// implementations that need a campaign id, prefer ExportMapWithCampaign or
// ExportMapPNG.
func (s *PlayerMapService) ExportMap(ctx context.Context, mapID string, format string, includeGrid bool) ([]byte, error) {
	return s.exportMap(ctx, "", mapID, format, includeGrid)
}

// ExportMapWithCampaign exports a map using an explicit campaign id.
func (s *PlayerMapService) ExportMapWithCampaign(ctx context.Context, campaignID, mapID, format string, includeGrid bool) ([]byte, error) {
	return s.exportMap(ctx, campaignID, mapID, format, includeGrid)
}

// ExportMapPNG renders a player map as detailed PNG bytes.
func (s *PlayerMapService) ExportMapPNG(ctx context.Context, campaignID, mapID string, includeGrid bool) ([]byte, error) {
	return s.exportMap(ctx, campaignID, mapID, "png", includeGrid)
}

func (s *PlayerMapService) exportMap(ctx context.Context, campaignID, mapID, format string, includeGrid bool) ([]byte, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "png"
	}
	if !isValidExportFormat(format) {
		return nil, fmt.Errorf("invalid export format: %s", format)
	}
	if format != "png" {
		return nil, fmt.Errorf("export format %q is not supported; use png", format)
	}
	pm, err := s.mapRepo.Read(ctx, campaignID, mapID)
	if err != nil {
		return nil, fmt.Errorf("failed to load map: %w", err)
	}
	if pm == nil {
		return nil, fmt.Errorf("map %s not found", mapID)
	}
	features := make([]raster.PlayerMapFeature, 0, len(pm.IncludedFeatures))
	for _, f := range pm.IncludedFeatures {
		if f.IsSecret {
			continue // defense in depth: never render secret features
		}
		pf := raster.PlayerMapFeature{ID: f.ID, Type: f.Type, Label: f.Label}
		if f.Coordinates != nil {
			pf.X = f.Coordinates.X
			pf.Y = f.Coordinates.Y
			pf.HasCoords = true
		}
		features = append(features, pf)
	}
	return raster.GeneratePlayerMapPNG(raster.PlayerMapConfig{
		Title: pm.Title, Description: pm.Description, Scale: pm.Scale,
		GridVisible: includeGrid, Features: features,
	})
}

// GetPlayerMapsByArea retrieves player maps for an area.
func (s *PlayerMapService) GetPlayerMapsByArea(ctx context.Context, campaignID string, areaID string) ([]*domain.PlayerMap, error) {
	return s.mapRepo.GetByArea(ctx, campaignID, areaID)
}

// RedactSecretFeatures removes secret features from a DM map.
func (s *PlayerMapService) RedactSecretFeatures(ctx context.Context, dmMap *domain.PlayerMap) (*domain.PlayerMap, error) {
	if dmMap == nil {
		return nil, fmt.Errorf("dmMap cannot be nil")
	}

	playerMap := &domain.PlayerMap{
		ID:               fmt.Sprintf("player_%s", dmMap.ID),
		SourceMapID:      dmMap.ID,
		CampaignID:       dmMap.CampaignID,
		AreaID:           dmMap.AreaID,
		Title:            dmMap.Title,
		Description:      dmMap.Description,
		IncludedFeatures: []domain.MapFeature{},
		ExcludedFeatures: []string{},
		ExportFormats:    dmMap.ExportFormats,
		GridVisible:      dmMap.GridVisible,
		Scale:            dmMap.Scale,
	}

	// Filter out secret features
	for _, feature := range dmMap.IncludedFeatures {
		if feature.IsSecret {
			playerMap.ExcludedFeatures = append(playerMap.ExcludedFeatures, feature.ID)
		} else {
			playerMap.IncludedFeatures = append(playerMap.IncludedFeatures, feature)
		}
	}

	if err := playerMap.Validate(); err != nil {
		return nil, fmt.Errorf("redacted map validation failed: %w", err)
	}

	return playerMap, nil
}

func isValidExportFormat(format string) bool {
	switch format {
	case "svg", "pdf", "png":
		return true
	default:
		return false
	}
}
