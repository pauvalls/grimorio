package play

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Snapshot is a checkpoint of the live state plus the journal sequence it
// corresponds to.
type Snapshot struct {
	ID         string    `json:"id"`
	Label      string    `json:"label,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	JournalSeq int64     `json:"journal_seq"`
	EventCount int       `json:"event_count"`
	State      LiveState `json:"state"`
}

func (s *Store) checkpointDir(campaignID string) string {
	return filepath.Join(s.stateDir(campaignID), "checkpoints")
}

// SaveSnapshot stores a snapshot of the live state and current journal
// sequence under state/checkpoints/.
func (s *Store) SaveSnapshot(campaignID, label string) (*Snapshot, error) {
	if campaignID == "" {
		return nil, fmt.Errorf("play: campaign_id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.LoadState(campaignID)
	if err != nil {
		return nil, err
	}
	events, err := s.readEvents(campaignID)
	if err != nil {
		return nil, err
	}
	var seq int64
	if len(events) > 0 {
		seq = events[len(events)-1].Seq
	}
	now := time.Now().UTC()
	snap := &Snapshot{
		ID:         fmt.Sprintf("snap-%d", now.UnixNano()),
		Label:      label,
		CreatedAt:  now,
		JournalSeq: seq,
		EventCount: len(events),
		State:      *st,
	}
	if err := os.MkdirAll(s.checkpointDir(campaignID), 0755); err != nil {
		return nil, fmt.Errorf("play: create checkpoint dir: %w", err)
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("play: marshal snapshot: %w", err)
	}
	if err := atomicWrite(filepath.Join(s.checkpointDir(campaignID), snap.ID+".json"), data); err != nil {
		return nil, err
	}
	return snap, nil
}

// ListSnapshots returns snapshots ordered by creation time (newest first).
func (s *Store) ListSnapshots(campaignID string) ([]Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.checkpointDir(campaignID))
	if err != nil {
		if os.IsNotExist(err) {
			return []Snapshot{}, nil
		}
		return nil, fmt.Errorf("play: read checkpoints: %w", err)
	}
	out := []Snapshot{}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.checkpointDir(campaignID), e.Name()))
		if err != nil {
			continue
		}
		var snap Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			continue
		}
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// RestoreSnapshot restores the live state and truncates the journal back to
// the snapshot sequence, appending a checkpoint_restored event.
func (s *Store) RestoreSnapshot(campaignID, id string) (*LiveState, error) {
	if campaignID == "" || id == "" {
		return nil, fmt.Errorf("play: campaign_id and snapshot id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.checkpointDir(campaignID), filepath.Base(id)+".json"))
	if err != nil {
		return nil, fmt.Errorf("play: snapshot %s not found: %w", id, err)
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("play: corrupt snapshot %s: %w", id, err)
	}
	current, err := s.LoadState(campaignID)
	if err != nil {
		return nil, err
	}
	restored := snap.State
	restored.CampaignID = campaignID
	restored.SchemaVersion = LiveStateSchema
	restored.Revision = current.Revision + 1
	restored.UpdatedAt = time.Now().UTC()
	stateBytes, err := json.MarshalIndent(&restored, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("play: marshal restored state: %w", err)
	}
	if err := os.MkdirAll(s.stateDir(campaignID), 0755); err != nil {
		return nil, err
	}
	if err := atomicWrite(s.statePath(campaignID), stateBytes); err != nil {
		return nil, err
	}
	// Truncate journal to the snapshot sequence.
	events, err := s.readEvents(campaignID)
	if err != nil {
		return nil, err
	}
	kept := make([]Event, 0, len(events)+1)
	var seq int64
	for _, ev := range events {
		if ev.Seq <= snap.JournalSeq {
			kept = append(kept, ev)
			seq = ev.Seq
		}
	}
	restoreEv := Event{
		ID: fmt.Sprintf("evt-%06d", seq+1), Seq: seq + 1, CampaignID: campaignID,
		Timestamp: time.Now().UTC(), Kind: "checkpoint_restored",
		Text:       fmt.Sprintf("Live checkpoint %s restored", snap.ID),
		Visibility: VisibilityDM, Data: map[string]any{"snapshot_id": snap.ID, "label": snap.Label, "journal_seq": snap.JournalSeq},
	}
	kept = append(kept, restoreEv)
	var buf []byte
	for _, ev := range kept {
		line, err := json.Marshal(ev)
		if err != nil {
			return nil, err
		}
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	if err := atomicWrite(s.journalPath(campaignID), buf); err != nil {
		return nil, err
	}
	return &restored, nil
}
