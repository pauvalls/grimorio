package domain

import "testing"

func validBackground() CampaignBackground {
	return CampaignBackground{
		ID:          "broken-oath",
		Name:        "The Broken Oath",
		Pitch:       "You once guarded the harbor.",
		Description: "A dismissed watchman with a debt to the captain.",
	}
}

func TestCampaignBackground_Validate(t *testing.T) {
	bg := validBackground()
	if err := bg.Validate(); err != nil {
		t.Fatalf("valid background rejected: %v", err)
	}
	bg.ID = "Broken Oath"
	if err := bg.Validate(); err == nil {
		t.Fatal("expected invalid kebab id to fail")
	}
	bg = validBackground()
	bg.Pitch = "  "
	if err := bg.Validate(); err == nil {
		t.Fatal("expected empty pitch to fail")
	}
}

func TestBackgroundCollection_Validate(t *testing.T) {
	bg := validBackground()
	col := BackgroundCollection{
		SchemaVersion: BackgroundsSchemaVersion,
		CampaignID:    "test-campaign",
		Backgrounds:   []CampaignBackground{bg, bg},
	}
	if err := col.Validate(); err == nil {
		t.Fatal("expected duplicate ids to fail")
	}
	col.Backgrounds = []CampaignBackground{bg}
	if err := col.Validate(); err != nil {
		t.Fatalf("valid collection rejected: %v", err)
	}
}

func TestPrologueRun_CurrentAndValidate(t *testing.T) {
	run := PrologueRun{
		SchemaVersion: PrologueRunSchemaVersion,
		CampaignID:    "test-campaign",
		Character:     "Lyra",
		Status:        "active",
		Beats: []PrologueBeat{
			{Order: 1, Kind: "opening", Title: "Open", Scene: "Scene", Prompt: "What?", Status: "active"},
		},
	}
	if err := run.Validate(); err != nil {
		t.Fatalf("valid run rejected: %v", err)
	}
	if run.Current() == nil || run.Current().Order != 1 {
		t.Fatal("expected first beat as current")
	}
	run.CurrentBeat = 1
	if run.Current() != nil {
		t.Fatal("expected nil current beat when all beats are done")
	}
	run.Status = "bogus"
	if err := run.Validate(); err == nil {
		t.Fatal("expected invalid status to fail")
	}
}

func TestCharacterValidate_CampaignBackground(t *testing.T) {
	ch := &Character{
		CampaignID:   "test-campaign",
		Name:         "Lyra",
		Level:        1,
		Background:   "The Broken Oath",
		BackgroundID: "broken-oath",
	}
	if err := ch.Validate(); err != nil {
		t.Fatalf("campaign background should pass validation: %v", err)
	}
	ch.BackgroundID = ""
	if err := ch.Validate(); err == nil {
		t.Fatal("non-standard background without background_id must fail validation")
	}
}
