package domain

import (
	"fmt"
	"strings"
	"time"
)

// Knowledge truth/certainty/secret/source vocabularies.
const (
	KnowledgeTruthTrue      = "true"
	KnowledgeTruthFalse     = "false"
	KnowledgeTruthUncertain = "uncertain"
	KnowledgeTruthPartial   = "partial"

	KnowledgeCertaintyConfirmed = "confirmed"
	KnowledgeCertaintyBelieved  = "believed"
	KnowledgeCertaintyRumor     = "rumor"
	KnowledgeCertaintySuspicion = "suspicion"
	KnowledgeCertaintyHearsay   = "hearsay"

	KnowledgeSecretPublic  = "public"
	KnowledgeSecretPrivate = "private"
	KnowledgeSecretSecret  = "secret"
	KnowledgeSecretDMOnly  = "dm_only"
)

// KnowledgeRevealCondition gates when an NPC reveals a private/secret item.
type KnowledgeRevealCondition struct {
	MinTrust int    `json:"min_trust,omitempty"`
	Faction  string `json:"faction,omitempty"`
	Session  int    `json:"session,omitempty"`
	Flag     string `json:"flag,omitempty"`
}

// NPCKnowledgeItem is one belief or piece of knowledge held by an NPC.
type NPCKnowledgeItem struct {
	ID              string                    `json:"id"`
	NPCID           string                    `json:"npc_id"`
	Claim           string                    `json:"claim"`
	SubjectID       string                    `json:"subject_id,omitempty"`
	Topics          []string                  `json:"topics,omitempty"`
	TruthStatus     string                    `json:"truth_status"`
	Certainty       string                    `json:"certainty"`
	Source          string                    `json:"source,omitempty"`
	LearnedSession  int                       `json:"learned_session,omitempty"`
	LearnedDay      int                       `json:"learned_day,omitempty"`
	SecretLevel     string                    `json:"secret_level"`
	RevealCondition *KnowledgeRevealCondition `json:"reveal_condition,omitempty"`
	Notes           string                    `json:"notes,omitempty"`
	CreatedAt       time.Time                 `json:"created_at"`
	UpdatedAt       time.Time                 `json:"updated_at"`
}

// NormalizeKnowledgeItem fills defaults and lowercases enumerated fields.
func NormalizeKnowledgeItem(it *NPCKnowledgeItem) {
	it.NPCID = strings.TrimSpace(it.NPCID)
	it.Claim = strings.TrimSpace(it.Claim)
	it.SubjectID = strings.TrimSpace(it.SubjectID)
	it.Source = strings.TrimSpace(it.Source)
	it.TruthStatus = strings.ToLower(strings.TrimSpace(it.TruthStatus))
	if it.TruthStatus == "" {
		it.TruthStatus = KnowledgeTruthTrue
	}
	it.Certainty = strings.ToLower(strings.TrimSpace(it.Certainty))
	if it.Certainty == "" {
		it.Certainty = KnowledgeCertaintyBelieved
	}
	it.SecretLevel = strings.ToLower(strings.TrimSpace(it.SecretLevel))
	if it.SecretLevel == "" {
		it.SecretLevel = KnowledgeSecretPublic
	}
	// normalize topic list
	if len(it.Topics) > 0 {
		seen := map[string]bool{}
		out := make([]string, 0, len(it.Topics))
		for _, t := range it.Topics {
			t = strings.ToLower(strings.TrimSpace(t))
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
		it.Topics = out
	}
}

// Validate checks required fields and enumerated values.
func (it *NPCKnowledgeItem) Validate() error {
	NormalizeKnowledgeItem(it)
	if it.NPCID == "" {
		return NewValidationError("npc_id", "npc_id is required")
	}
	if it.Claim == "" {
		return NewValidationError("claim", "claim is required")
	}
	switch it.TruthStatus {
	case KnowledgeTruthTrue, KnowledgeTruthFalse, KnowledgeTruthUncertain, KnowledgeTruthPartial:
	default:
		return NewValidationError("truth_status", fmt.Sprintf("invalid truth_status %q", it.TruthStatus))
	}
	switch it.Certainty {
	case KnowledgeCertaintyConfirmed, KnowledgeCertaintyBelieved, KnowledgeCertaintyRumor, KnowledgeCertaintySuspicion, KnowledgeCertaintyHearsay:
	default:
		return NewValidationError("certainty", fmt.Sprintf("invalid certainty %q", it.Certainty))
	}
	switch it.SecretLevel {
	case KnowledgeSecretPublic, KnowledgeSecretPrivate, KnowledgeSecretSecret, KnowledgeSecretDMOnly:
	default:
		return NewValidationError("secret_level", fmt.Sprintf("invalid secret_level %q", it.SecretLevel))
	}
	return nil
}

// NPCKnowledgeState is the persisted per-campaign knowledge store.
type NPCKnowledgeState struct {
	SchemaVersion string             `json:"schema_version"`
	CampaignID    string             `json:"campaign_id"`
	Revision      int64              `json:"revision"`
	Items         []NPCKnowledgeItem `json:"items"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// Validate checks the knowledge state envelope.
func (s *NPCKnowledgeState) Validate() error {
	if s.SchemaVersion == "" {
		s.SchemaVersion = SchemaVersionV2
	}
	if s.SchemaVersion != SchemaVersionV2 {
		return NewValidationError("schema_version", "unsupported schema version: "+s.SchemaVersion)
	}
	if s.CampaignID == "" {
		return NewValidationError("campaign_id", "campaign ID is required")
	}
	return nil
}
