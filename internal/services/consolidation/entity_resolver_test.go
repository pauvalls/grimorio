package consolidation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEntityResolver_Analyze_DetectsSimilarNames(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "npcs/npcs.md", Content: "# Velaplata\nA noble house."},
		{RelPath: "lore/history.md", Content: "# Velaplanta\nA misspelled variant."},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.False(t, res.Passed)
	assert.Equal(t, "entity_name_uniqueness", res.Rule)
	require.Len(t, res.Fixes, 1)
	assert.Equal(t, "Velaplanta", res.Fixes[0].After)
}

func TestEntityResolver_Analyze_AmbiguousSimilarity(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "a.md", Content: "# Durmiente\nAn ancient being."},
		{RelPath: "b.md", Content: "# Corazón\nA different being."},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	// These names are short and dissimilar; expect no collision.
	assert.True(t, res.Passed)
	assert.Empty(t, res.Questions)
}

func TestEntityResolver_CanonicalMap(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "a.md", Content: "# Velaplata"},
		{RelPath: "b.md", Content: "# Velaplanta"},
	}

	r := NewEntityResolver(0.85)
	m := r.CanonicalMap(files)
	assert.Equal(t, "Velaplanta", m["Velaplata"])
}

func TestEntityResolver_NoFalsePositives(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "a.md", Content: "# Aldric"},
		{RelPath: "b.md", Content: "# Beatrice"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
}

func TestEntityResolver_GenericStructuralHeadingsDoNotCollide(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "chapters/ch1.md", Content: "# Notas\n# Resumen\n# Cómo dirigir\n# Ganchos\n# Objetivos"},
		{RelPath: "chapters/ch2.md", Content: "# Notas\n# Resumen\n# Cómo dirigir\n# Ganchos\n# Objetivos\n# Consecuencias"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
	assert.Empty(t, res.Fixes)
	assert.Empty(t, res.Questions)
}

func TestEntityResolver_TocAndAreaHeadingsAreIgnored(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "chapters/ch1.md", Content: "# Área 1\n# Apéndice A\n# Tabla de contenidos\n# Sesión 1"},
		{RelPath: "chapters/ch2.md", Content: "# Área 2\n# Apéndice B\n# Tabla de estadísticas\n# Sesión 2"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
	assert.Empty(t, res.Fixes)
	assert.Empty(t, res.Questions)
}

func TestEntityResolver_GeneratedPathsAreIgnored(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "state/cache/cache.md", Content: "# Velaplata"},
		{RelPath: "tables/tables.md", Content: "# Velaplanta"},
		{RelPath: "handouts/handout.md", Content: "# Velaplata"},
		{RelPath: "maps/maps.md", Content: "# Velaplanta"},
		{RelPath: ".draft/draft.md", Content: "# Velaplata"},
		{RelPath: "assets/notes.md", Content: "# Velaplanta"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
	assert.Empty(t, res.Fixes)
	assert.Empty(t, res.Questions)
}

func TestEntityResolver_PathAwareHeadingLevels(t *testing.T) {
	files := []CampaignFile{
		// bestiary only considers level 2: these level 1 names must not collide.
		{RelPath: "bestiary/beasts.md", Content: "# Velaplata\n\n## Goblin"},
		// factions considers levels 2-3, so level 1 is ignored.
		{RelPath: "factions/houses.md", Content: "# Velaplanta\n\n## Gremio"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
}

func TestEntityResolver_SharedPrefixDistinctEntitiesDoNotCollide(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "npcs/npcs.md", Content: "### El Eco del barrenero\n### El Eco del mozo"},
		{RelPath: "bestiary/bestiary.md", Content: "## Veta Viva\n## Veta Viva grande"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.True(t, res.Passed)
	assert.Empty(t, res.Fixes)
	assert.Empty(t, res.Questions)
	assert.Empty(t, r.CanonicalMap(files))
}

func TestEntityResolver_StatBlockHeadingsAreIgnored(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "npcs/npcs.md", Content: "# Velaplata\n### Acciones\n### Facciones\n### Tácticas\n### Debilidades"},
		{RelPath: "npcs/other.md", Content: "# Velaplanta\n### Acciones\n### Reacciones"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	// Velaplata/Velaplanta is a real typo collision; the structural
	// sub-headings must not become rename targets themselves.
	require.Len(t, res.Fixes, 1)
	assert.Equal(t, "Velaplanta", res.Fixes[0].After)
	assert.NotContains(t, res.Fixes[0].Before, "Acciones")
	assert.NotContains(t, res.Fixes[0].Before, "Facciones")
}

func TestEntityResolver_TrueTypoCollisionStillReported(t *testing.T) {
	files := []CampaignFile{
		{RelPath: "npcs/villains.md", Content: "# Velaplata"},
		{RelPath: "lore/history.md", Content: "# Velaplanta"},
	}

	r := NewEntityResolver(0.85)
	res, err := r.Analyze(context.Background(), files)
	require.NoError(t, err)
	assert.False(t, res.Passed)
	require.Len(t, res.Fixes, 1)
	assert.Equal(t, "Velaplanta", res.Fixes[0].After)
}
