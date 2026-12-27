package grimorio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDMAgentBilingualLanguageIntake verifies that the DM agent
// presents a bilingual language question at session start and that
// the default session language is English (not Spanish). This is the
// spec guard for the dm-language-intake capability.
func TestDMAgentBilingualLanguageIntake(t *testing.T) {
	root, err := os.Getwd()
	require.NoError(t, err)
	// The test runs from the agents/ directory; the agent file
	// lives in the same directory.
	dmPath := filepath.Join(root, "grimorio-dm.md")
	data, err := os.ReadFile(dmPath)
	require.NoError(t, err, "read DM agent file")
	content := string(data)

	// Bilingual question must be present in both languages so the
	// user can answer in either one.
	assert.Contains(t, content, "Idioma de la sesión",
		"DM agent must present the Spanish language question in Section 10")
	assert.Contains(t, content, "Session language",
		"DM agent must present the English language question in Section 10")

	// The default must be English. The Spanish default has been flipped
	// for the i18n-english-default change. Accept either an explicit
	// "default: en" / "(default: en)" annotation or the absence of any
	// "(default)" annotation that calls out Spanish.
	lower := strings.ToLower(content)
	hasEnglishDefault := strings.Contains(lower, "default: en") ||
		strings.Contains(lower, "default english") ||
		strings.Contains(lower, "english (default)") ||
		strings.Contains(lower, "(default: en)")
	hasSpanishDefault := strings.Contains(lower, "default: es") ||
		strings.Contains(lower, "default spanish") ||
		strings.Contains(lower, "spanish (default)") ||
		strings.Contains(lower, "(default: es)")

	assert.True(t, hasEnglishDefault || !hasSpanishDefault,
		"DM agent must default to English (default: en), not Spanish")

	// Glossary table must still be present (D&D 5e terms are bilingual
	// on first use).
	assert.Contains(t, content, "Initiative",
		"DM agent glossary table must include the D&D 5e Initiative entry")
	assert.Contains(t, content, "Iniciativa",
		"DM agent glossary table must include the Spanish Iniciativa entry")
}

// TestDMAgentDocumentsLivePlayAndOptionalRulesTools guards that the DM prompt exposes
// every live-play, optional-rules and SRD reference tool so the agent knows how
// to use the play engine.
func TestDMAgentDocumentsLivePlayAndOptionalRulesTools(t *testing.T) {
	root, err := os.Getwd()
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(root, "grimorio-dm.md"))
	require.NoError(t, err)
	content := string(data)

	tools := []string{
		"live_state_get", "live_state_patch", "journal_append", "journal_query",
		"dice_roll", "roll_history", "check_resolve", "attack_resolve", "save_resolve",
		"sheet_get", "sheet_list", "sheet_validate", "sheet_update", "sheet_damage", "sheet_heal",
		"sheet_condition_add", "sheet_condition_remove", "sheet_exhaustion_set", "sheet_rest",
		"sheet_level_up", "xp_award", "inventory_add", "inventory_remove", "inventory_transfer",
		"inventory_equip", "inventory_attune", "currency_apply", "spell_slot_use", "feature_use",
		"combat_start", "combat_turn_next", "combat_damage", "combat_heal", "combat_condition_add",
		"combat_status", "combat_end", "combat_death_save", "combat_stabilize", "encounter_check",
		"combat_brief", "encounter_build", "monster_lookup", "session_pacing", "party_voice",
		"lore_lookup", "canon_check", "reveal_clue", "record_decision", "record_entity_change",
		"npc_get", "npc_list", "npc_set_state", "relationship_update", "relationship_list",
		"create_character_lore", "recap", "dm_profile_get", "dm_profile_set",
		"scene_frame", "npc_brief", "repetition_check", "spotlight_next", "session_beat_plan",
		"state_health", "journal_export", "live_checkpoint_save", "live_checkpoint_list",
		"live_checkpoint_restore", "player_sheet_get", "player_party_status", "live_handout",
		"session_artifacts", "inspiration_award", "combat_morale_check", "madness_roll",
		"weather_roll", "chase_complication", "rule_lookup",
		"class_info", "spell_lookup", "generate_spell", "generate_class", "generate_creature", "generate_weapon", "generate_background", "generate_armor", "generate_item", "generate_feat", "generate_homebrew_pack", "compliance_check",
		"homebrew_list", "spell_add", "cast_spell", "subclass_select",
		"prepare_spells", "session_briefing",
		"combat_multiattack", "combat_opportunity_attack",
		"item_lookup", "shop_buy", "shop_sell", "loot_distribute",
		"feat_lookup", "feat_select", "multiclass_add", "milestone_level_up",
		"renown_update", "time_advance", "travel_day", "downtime",
		"chase_start", "chase_round", "chase_end", "random_encounter",
		"homebrew_validate", "lore_reindex", "session_summarize",
		"npc_knowledge_get", "npc_knowledge_add", "npc_knowledge_update", "npc_knowledge_remove",
		"npc_knowledge_seed", "npc_dialogue_brief", "npc_dialogue_check",
		"npc_knowledge_share", "npc_rumor_generate", "npc_knowledge_health",
		"npc_knowledge_export", "npc_knowledge_import",
		"scene_brief", "scene_check", "narration_check",
		"thread_create", "thread_list", "thread_update", "thread_tick",
		"generate_backgrounds", "save_backgrounds", "list_backgrounds", "get_background",
		"background_handout", "export_character_sheet",
		"prologue_start", "prologue_get", "prologue_respond", "prologue_advance", "prologue_finish",
	}
	for _, tool := range tools {
		assert.Contains(t, content, tool, "DM agent prompt must document tool %q", tool)
	}
	assert.Contains(t, content, "Rules & optional rules reference", "DM agent prompt must link the optional rules/SRD reference")
}
