package services

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
)

// mockPlayerMapRepo implements PlayerMapRepository for testing.
type mockPlayerMapRepo struct {
	maps map[string]*domain.PlayerMap
}

func newMockPlayerMapRepo() *mockPlayerMapRepo {
	return &mockPlayerMapRepo{maps: make(map[string]*domain.PlayerMap)}
}

func (r *mockPlayerMapRepo) Create(ctx context.Context, campaignID string, pm *domain.PlayerMap) error {
	r.maps[pm.ID] = pm
	return nil
}

func (r *mockPlayerMapRepo) Read(ctx context.Context, campaignID string, mapID string) (*domain.PlayerMap, error) {
	pm, ok := r.maps[mapID]
	if !ok {
		return nil, os.ErrNotExist
	}
	return pm, nil
}

func (r *mockPlayerMapRepo) Update(ctx context.Context, campaignID string, pm *domain.PlayerMap) error {
	r.maps[pm.ID] = pm
	return nil
}

func (r *mockPlayerMapRepo) Delete(ctx context.Context, campaignID string, mapID string) error {
	delete(r.maps, mapID)
	return nil
}

func (r *mockPlayerMapRepo) GetByArea(ctx context.Context, campaignID string, areaID string) ([]*domain.PlayerMap, error) {
	var result []*domain.PlayerMap
	for _, pm := range r.maps {
		if pm.AreaID == areaID {
			result = append(result, pm)
		}
	}
	return result, nil
}

func TestPlayerMapService_GeneratePlayerVariant(t *testing.T) {
	repo := newMockPlayerMapRepo()
	svc := NewPlayerMapService(repo)

	// Create a source DM map with secret features
	dmMap := &domain.PlayerMap{
		ID:          "dm_map_1",
		SourceMapID: "dm_map_1",
		CampaignID:  "campaign-1",
		AreaID:      "area_1",
		Title:       "DM Map",
		Description: "DM map with secrets",
		IncludedFeatures: []domain.MapFeature{
			{ID: "f1", Type: "room", Label: "Entry", IsSecret: false},
			{ID: "f2", Type: "trap", Label: "Hidden Pit", IsSecret: true},
			{ID: "f3", Type: "treasure", Label: "Secret Chest", IsSecret: true},
			{ID: "f4", Type: "door", Label: "Exit", IsSecret: false},
		},
		ExportFormats: []string{"svg", "pdf", "png"},
		GridVisible:   true,
		Scale:         "1 square = 5 feet",
	}

	// Save DM map
	if err := repo.Create(context.Background(), "campaign-1", dmMap); err != nil {
		t.Fatalf("failed to seed DM map: %v", err)
	}

	// Generate player variant
	playerMap, err := svc.GeneratePlayerVariant(context.Background(), "campaign-1", "dm_map_1", "area_2")
	if err != nil {
		t.Fatalf("GeneratePlayerVariant() error: %v", err)
	}

	// Check that secret features are excluded
	for _, f := range playerMap.IncludedFeatures {
		if f.IsSecret {
			t.Errorf("player map includes secret feature: %s", f.ID)
		}
	}

	// Check excluded features list
	if len(playerMap.ExcludedFeatures) != 2 {
		t.Errorf("expected 2 excluded features, got %d", len(playerMap.ExcludedFeatures))
	}

	// Check area ID was overridden
	if playerMap.AreaID != "area_2" {
		t.Errorf("AreaID = %s, want area_2", playerMap.AreaID)
	}

	// Check that the player map was persisted
	persisted, err := repo.Read(context.Background(), "campaign-1", playerMap.ID)
	if err != nil {
		t.Fatalf("persisted player map not found: %v", err)
	}
	if persisted == nil {
		t.Fatal("persisted player map is nil")
	}
}

func TestPlayerMapService_GeneratePlayerVariant_SourceNotFound(t *testing.T) {
	repo := newMockPlayerMapRepo()
	svc := NewPlayerMapService(repo)

	_, err := svc.GeneratePlayerVariant(context.Background(), "campaign-1", "nonexistent", "area_1")
	if err == nil {
		t.Error("expected error for nonexistent source map, got nil")
	}
}

func TestPlayerMapService_RedactSecretFeatures(t *testing.T) {
	repo := newMockPlayerMapRepo()
	svc := NewPlayerMapService(repo)

	dmMap := &domain.PlayerMap{
		ID:          "dm_map_2",
		SourceMapID: "dm_map_2",
		CampaignID:  "campaign-1",
		AreaID:      "area_1",
		Title:       "DM Map",
		Description: "Map with secrets",
		IncludedFeatures: []domain.MapFeature{
			{ID: "pub", Type: "room", Label: "Public Room", IsSecret: false},
			{ID: "secret_1", Type: "treasure", Label: "Hidden Cache", IsSecret: true},
		},
		ExportFormats: []string{"svg"},
		GridVisible:   true,
	}

	redacted, err := svc.RedactSecretFeatures(context.Background(), dmMap)
	if err != nil {
		t.Fatalf("RedactSecretFeatures() error: %v", err)
	}

	for _, f := range redacted.IncludedFeatures {
		if f.IsSecret {
			t.Errorf("redacted map still has secret feature: %s", f.ID)
		}
	}
	if len(redacted.ExcludedFeatures) != 1 || redacted.ExcludedFeatures[0] != "secret_1" {
		t.Errorf("ExcludedFeatures = %v, want [secret_1]", redacted.ExcludedFeatures)
	}
}

func TestPlayerMapService_RedactSecretFeatures_NilInput(t *testing.T) {
	repo := newMockPlayerMapRepo()
	svc := NewPlayerMapService(repo)

	_, err := svc.RedactSecretFeatures(context.Background(), nil)
	if err == nil {
		t.Error("expected error for nil dmMap, got nil")
	}
}

func TestPlayerMapService_ExportMapPNG(t *testing.T) {
	repo := newMockPlayerMapRepo()
	svc := NewPlayerMapService(repo)
	dmMap := &domain.PlayerMap{
		ID: "dm_map_export", SourceMapID: "dm_map_export", CampaignID: "campaign-1", AreaID: "area_1",
		Title: "Crypt of the Player", Description: "A safe player-facing map", GridVisible: true, Scale: "1 square = 5 feet",
		IncludedFeatures: []domain.MapFeature{
			{ID: "f1", Type: "room", Label: "Entry Hall", Coordinates: &domain.Point{X: 0.3, Y: 0.4}},
			{ID: "f2", Type: "door", Label: "Oak Door", Coordinates: &domain.Point{X: 0.55, Y: 0.4}},
			{ID: "f3", Type: "stairs", Label: "Down", IsSecret: false, Coordinates: &domain.Point{X: 0.75, Y: 0.65}},
			{ID: "f4", Type: "room", Label: "Crypto Room", Coordinates: &domain.Point{X: 0.2, Y: 0.7}},
			{ID: "f5", Type: "decoration", Label: "Old Tree", Coordinates: &domain.Point{X: 0.8, Y: 0.25}},
			{ID: "f6", Type: "hazard", Label: "Pit", Coordinates: &domain.Point{X: 0.45, Y: 0.8}},
			{ID: "f7", Type: "furniture", Label: "Table"},
		},
	}
	if err := repo.Create(context.Background(), "campaign-1", dmMap); err != nil {
		t.Fatal(err)
	}
	data, err := svc.ExportMapWithCampaign(context.Background(), "campaign-1", "dm_map_export", "png", true)
	if err != nil {
		t.Fatalf("ExportMapWithCampaign: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("invalid PNG: %v", err)
	}
	if img.Bounds().Dx() < 900 || img.Bounds().Dy() < 650 {
		t.Fatalf("unexpected PNG bounds: %v", img.Bounds())
	}
	// Legacy signature also works with the mock repository.
	legacy, err := svc.ExportMap(context.Background(), "dm_map_export", "png", false)
	if err != nil || len(legacy) == 0 {
		t.Fatalf("legacy ExportMap png failed: %v", err)
	}
	if _, err := svc.ExportMapWithCampaign(context.Background(), "campaign-1", "dm_map_export", "svg", true); err == nil {
		t.Fatal("expected svg export to be rejected in favor of png")
	}
	if _, err := svc.ExportMapWithCampaign(context.Background(), "campaign-1", "dm_map_export", "bmp", true); err == nil {
		t.Fatal("expected invalid format error")
	}
	if _, err := svc.ExportMapWithCampaign(context.Background(), "campaign-1", "missing", "png", true); err == nil {
		t.Fatal("expected missing map error")
	}
}
