package grimorio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStoryDefinitionContract verifies that the architect agent prompt, the
// detailed architect skill and the /grimorio command all present the same
// story-definition contract: the two modes (Guided by AI vs Paste a
// paragraph), the Story Solidity Checklist, the guided loop rules and the
// Story Brief approval gate before generation.
func TestStoryDefinitionContract(t *testing.T) {
	root, err := os.Getwd()
	require.NoError(t, err)

	files := []struct {
		name string
		path string
	}{
		{
			name: "architect-agent",
			path: filepath.Join(root, "agents", "grimorio-architect.md"),
		},
		{
			name: "architect-skill",
			path: filepath.Join(root, "skills", "grimorio-architect", "SKILL.md"),
		},
		{
			name: "grimorio-command",
			path: filepath.Join(root, ".claude-plugin", "commands", "grimorio.md"),
		},
	}

	requiredStrings := []string{
		"Guided by AI",
		"Paste a paragraph",
		"Story Solidity Checklist",
		"Story Brief",
		"Story Brief Approval Gate",
		"Guided loop rules",
		"approval",
	}

	for _, tc := range files {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(tc.path)
			require.NoError(t, err, "should be able to read %s", tc.path)
			content := string(data)

			for _, want := range requiredStrings {
				assert.Containsf(t, content, want,
					"%s must contain story-definition contract string %q", tc.name, want)
			}

			// Both modes converge on the approval gate before generation.
			assert.Contains(t, content, "create_campaign",
				"%s must reference create_campaign in the approval gate", tc.name)
			assert.Contains(t, content, "generate_adventure_bible",
				"%s must reference generate_adventure_bible in the approval gate", tc.name)
			assert.Contains(t, content, "one-shot",
				"%s must reference the one-shot fast path story definition", tc.name)
		})
	}

	t.Run("architect-skill-checklist-criteria", func(t *testing.T) {
		t.Parallel()

		skillPath := filepath.Join(root, "skills", "grimorio-architect", "SKILL.md")
		data, err := os.ReadFile(skillPath)
		require.NoError(t, err, "should be able to read %s", skillPath)
		content := string(data)

		criteria := []string{
			"Premise & logline",
			"Setting & time",
			"Central conflict & opposing force",
			"Stakes & urgency",
			"Inciting incident & opening hook",
			"Player role & hooks",
			"Tone, themes & content boundaries",
			"Scope & ending",
			"Player level & mechanics",
			"Quality & legality",
		}
		for _, want := range criteria {
			assert.Containsf(t, content, want,
				"architect skill must contain Story Solidity Checklist criterion %q", want)
		}

		loopRules := []string{
			"Start from any seed",
			"at most 3-4 focused questions",
			"Re-check the whole checklist after each answer",
			"Never repeat answered questions",
			"generic premises",
			"explicitly approved",
		}
		for _, want := range loopRules {
			assert.Containsf(t, content, want,
				"architect skill must contain guided loop rule %q", want)
		}
	})
}
