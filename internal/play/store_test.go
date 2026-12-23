package play

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveStateBaselineAndPersist(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	st, err := s.LoadState("test-campaign")
	if err != nil {
		t.Fatal(err)
	}
	if st.Revision != 0 || st.SchemaVersion != LiveStateSchema {
		t.Fatalf("unexpected baseline: %+v", st)
	}
	st.SessionNum = 2
	st.Scene = SceneState{Location: "The Sunken Gate", Time: "dusk"}
	if err := s.SaveState(st, 0); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.LoadState("test-campaign")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != 1 || loaded.SessionNum != 2 || loaded.Scene.Location != "The Sunken Gate" {
		t.Fatalf("state not persisted: %+v", loaded)
	}
}

func TestRevisionConflict(t *testing.T) {
	s := NewStore(t.TempDir())
	st, _ := s.LoadState("c")
	if err := s.SaveState(st, 0); err != nil {
		t.Fatal(err)
	}
	stale, _ := s.LoadState("c")
	stale.SessionNum = 5
	// On-disk revision is now 1; saving with expected 0 must fail.
	if err := s.SaveState(stale, 0); err == nil {
		t.Fatal("expected revision conflict")
	}
}

func TestUpdateStateAtomicResult(t *testing.T) {
	s := NewStore(t.TempDir())
	got, err := s.UpdateState("c", func(st *LiveState) error {
		st.Focus = "Find the key"
		st.Clocks = append(st.Clocks, Clock{Name: "Doom", Value: 2, Max: 6})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 1 || got.Focus != "Find the key" || len(got.Clocks) != 1 {
		t.Fatalf("unexpected update result: %+v", got)
	}
	loaded, _ := s.LoadState("c")
	if loaded.Focus != "Find the key" {
		t.Fatalf("update not persisted: %+v", loaded)
	}
}

func TestJournalAppendQuery(t *testing.T) {
	s := NewStore(t.TempDir())
	c := "c"
	for i, ev := range []*Event{
		{CampaignID: c, Kind: "roll", Actor: "dm", Text: "attack roll 18", Visibility: VisibilityDM, Data: map[string]any{"total": 18}},
		{CampaignID: c, Kind: "decision", SessionNum: 1, Text: "Party spared the goblin", Visibility: VisibilityPlayer, Refs: []string{"npc-goblin"}},
		{CampaignID: c, Kind: "roll", Actor: "p1", Text: "stealth 14", Visibility: VisibilityPlayer},
	} {
		if err := s.AppendEvent(ev); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
	all, err := s.QueryEvents(c, EventFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 events, got %d", len(all))
	}
	if all[0].Seq != 1 || all[2].Seq != 3 || all[0].ID == "" || all[0].Timestamp.IsZero() {
		t.Fatalf("sequencing/ids not assigned: %+v", all)
	}
	rolls, _ := s.QueryEvents(c, EventFilter{Kind: "roll"})
	if len(rolls) != 2 {
		t.Fatalf("expected 2 rolls, got %d", len(rolls))
	}
	player, _ := s.QueryEvents(c, EventFilter{Visibility: VisibilityPlayer})
	if len(player) != 2 {
		t.Fatalf("expected 2 player events, got %d", len(player))
	}
	found, _ := s.QueryEvents(c, EventFilter{Contains: "goblin"})
	if len(found) != 1 || found[0].Kind != "decision" {
		t.Fatalf("contains filter failed: %+v", found)
	}
	last, _ := s.QueryEvents(c, EventFilter{Limit: 1})
	if len(last) != 1 || last[0].Seq != 3 {
		t.Fatalf("limit should return last event: %+v", last)
	}
	since, _ := s.QueryEvents(c, EventFilter{SinceSeq: 1})
	if len(since) != 2 {
		t.Fatalf("since_seq failed: %+v", since)
	}
}

func TestCorruptStateReturnsError(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	if err := os.MkdirAll(filepath.Join(dir, "c", "state"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.statePath("c"), []byte("{not json"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadState("c"); err == nil {
		t.Fatal("expected error for corrupt state")
	}
}
