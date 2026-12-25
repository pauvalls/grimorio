package grimorio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMonsterDesignReferenceMatchesDocsSource guards the shipped copy of the
// monster design rules reference against drifting from docs/, its source of
// truth. The skill reference must be a real file (not a symlink) because
// docs/ is not bundled in release archives and the updater's tar extractor
// skips symlink entries.
func TestMonsterDesignReferenceMatchesDocsSource(t *testing.T) {
	root, err := os.Getwd()
	require.NoError(t, err)

	docsPath := filepath.Join(root, "docs", "dnd-monster-design-rules.md")
	skillPath := filepath.Join(root, "skills", "monster-design-rules", "references", "dnd-monster-design-rules.md")

	info, err := os.Lstat(skillPath)
	require.NoError(t, err, "skill reference should exist")
	assert.Zero(t, info.Mode()&os.ModeSymlink, "skill reference must be a real file, not a symlink")

	docs, err := os.ReadFile(docsPath)
	require.NoError(t, err, "docs source of truth should exist")
	shipped, err := os.ReadFile(skillPath)
	require.NoError(t, err, "skill reference should be readable")

	assert.Equal(t, string(docs), string(shipped),
		"skills/monster-design-rules/references/dnd-monster-design-rules.md must match docs/dnd-monster-design-rules.md")
}

// TestShippedAssetsHaveNoSymlinks verifies that agents/ and skills/ contain no
// symlinks. Release archives preserve symlinks as-is and the updater skips
// symlink entries when extracting, while install.sh copies the asset trees
// without their symlink targets. Any symlink under these dirs would ship
// broken to installs.
func TestShippedAssetsHaveNoSymlinks(t *testing.T) {
	root, err := os.Getwd()
	require.NoError(t, err)

	for _, dir := range []string{"agents", "skills"} {
		base := filepath.Join(root, dir)
		err := filepath.Walk(base, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					rel = path
				}
				t.Errorf("shipped asset must not be a symlink: %s", rel)
			}
			return nil
		})
		require.NoError(t, err)
	}
}
