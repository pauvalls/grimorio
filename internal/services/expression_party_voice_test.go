package services

import (
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
)

func TestPartyVoiceVoiceCardsAndProposals(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	focus := f.newCharacter(t, charSvc, "Arthiom", "humano", "barbaro", 1)
	raika := f.newCharacter(t, charSvc, "Raika", "humano", "druida", 1)
	raika.Goals = []string{"Save her village from the curse"}
	raika.BackstoryHooks = []string{"Her valley water is poisoned"}
	raika.Personality = domain.Personality{
		Traits: []string{"Determined"}, Ideals: []string{"Purpose"},
		Bonds: []string{"Her companions"}, Flaws: []string{"Imprudent"},
	}
	if err := f.chars.Save(raika); err != nil {
		t.Fatalf("save raika: %v", err)
	}
	extra := f.newCharacter(t, charSvc, "Extra Pregen", "humano", "guerrero", 1)
	_ = extra
	focus.XP = 200
	raika.XP = 200
	if err := f.chars.Save(focus); err != nil {
		t.Fatalf("save focus: %v", err)
	}
	if err := f.chars.Save(raika); err != nil {
		t.Fatalf("save raika: %v", err)
	}
	if err := f.store.SaveState(&play.LiveState{
		CampaignID: testCampaign, SessionNum: 1, Focus: focus.Name,
		Scene: play.SceneState{Goal: "Cross the ford before nightfall"}, GameMode: "tactical",
	}, -1); err != nil {
		t.Fatalf("save live state: %v", err)
	}

	expr := NewExpressionService(f.lore, NewProfileService(f.dir), f.store, f.chars)
	res, err := expr.PartyVoice(testCampaign, PartyVoiceOptions{})
	if err != nil {
		t.Fatalf("PartyVoice: %v", err)
	}
	if res["focus"] != "Arthiom" {
		t.Fatalf("focus = %v, want Arthiom", res["focus"])
	}
	if res["companion_count"] != 1 {
		t.Fatalf("companion_count = %v, want 1 (focus PC excluded, 0-XP pregen excluded)", res["companion_count"])
	}
	explicit, err := expr.PartyVoice(testCampaign, PartyVoiceOptions{Names: []string{"Extra Pregen"}})
	if err != nil {
		t.Fatalf("PartyVoice explicit names: %v", err)
	}
	if explicit["companion_count"] != 1 {
		t.Fatalf("explicit names companion_count = %v, want 1", explicit["companion_count"])
	}
	exComp := explicit["companions"].([]map[string]any)[0]["voice"].(map[string]any)
	if exComp["name"] != "Extra Pregen" {
		t.Fatalf("explicit names picked %v", exComp["name"])
	}
	comps, ok := res["companions"].([]map[string]any)
	if !ok || len(comps) != 1 {
		t.Fatalf("companions = %#v", res["companions"])
	}
	c := comps[0]
	voice, ok := c["voice"].(map[string]any)
	if !ok || voice["name"] != "Raika" {
		t.Fatalf("voice card = %#v", c["voice"])
	}
	if _, hasSecret := voice["secrets"]; hasSecret && voice["secrets"] == nil {
		t.Fatalf("unexpected empty secrets field")
	}
	seeds, ok := c["proposal_seeds"].([]string)
	if !ok || len(seeds) < 3 {
		t.Fatalf("proposal_seeds = %#v", c["proposal_seeds"])
	}
	joined := ""
	for _, s := range seeds {
		joined += s + "\n"
	}
	for _, want := range []string{"Save her village from the curse", "Her valley water is poisoned", "Cross the ford before nightfall"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("proposal seeds missing %q:\n%s", want, joined)
		}
	}
	if res["game_mode"] != "tactical" {
		t.Fatalf("game_mode = %v", res["game_mode"])
	}

	// Player view hides secrets.
	raika.Secrets = []string{"She made a pact"}
	if err := f.chars.Save(raika); err != nil {
		t.Fatalf("save secret: %v", err)
	}
	dmRes, _ := expr.PartyVoice(testCampaign, PartyVoiceOptions{})
	dmVoice := dmRes["companions"].([]map[string]any)[0]["voice"].(map[string]any)
	if _, ok := dmVoice["secrets"]; !ok {
		t.Fatalf("DM view should include secrets")
	}
	plRes, _ := expr.PartyVoice(testCampaign, PartyVoiceOptions{Player: true})
	plVoice := plRes["companions"].([]map[string]any)[0]["voice"].(map[string]any)
	if _, ok := plVoice["secrets"]; ok {
		t.Fatalf("player view must hide secrets")
	}
}

func TestPartyVoiceNoCompanionsNotesNPCFallback(t *testing.T) {
	f := newPlayFixture(t)
	charSvc := NewCharacterService(f.chars)
	f.newCharacter(t, charSvc, "Solo", "humano", "guerrero", 1)
	if err := f.store.SaveState(&play.LiveState{CampaignID: testCampaign, Focus: "Solo"}, -1); err != nil {
		t.Fatalf("save state: %v", err)
	}
	expr := NewExpressionService(f.lore, NewProfileService(f.dir), f.store, f.chars)
	res, err := expr.PartyVoice(testCampaign, PartyVoiceOptions{})
	if err != nil {
		t.Fatalf("PartyVoice: %v", err)
	}
	if res["companion_count"] != 0 {
		t.Fatalf("expected 0 companions, got %v", res["companion_count"])
	}
	if _, ok := res["note"]; !ok {
		t.Fatalf("expected fallback note when no companions")
	}
}
