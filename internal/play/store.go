// Package play stores the live state of a running Grimorio session: the
// ephemeral table state (scene, clocks, combat) and an append-only event
// journal. Campaign canon and character sheets remain the source of truth for
// persistent world facts; this package captures what happens during play.
package play

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	LiveStateSchema    = "grimorio.live-state/v1"
	VisibilityDM       = "dm"
	VisibilityPlayer   = "player"
	defaultSessionZero = 0
)

// SceneState captures the current scene of the session.
type SceneState struct {
	ID       string   `json:"id,omitempty"`
	Location string   `json:"location,omitempty"`
	Time     string   `json:"time,omitempty"`
	Lighting string   `json:"lighting,omitempty"`
	Goal     string   `json:"goal,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// Clock tracks a tension/doom/faction clock.
type Clock struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
	Max   int    `json:"max"`
}

// CombatAction is a parsed monster action carried into combat state.
type CombatAction struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	AttackBonus int    `json:"attack_bonus,omitempty"`
	Damage      string `json:"damage,omitempty"`
	DamageType  string `json:"damage_type,omitempty"`
}

// CombatTrait is a parsed monster trait carried into combat state.
type CombatTrait struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Combatant is one participant in the active combat.
type Combatant struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Kind            string         `json:"kind"` // pc, npc, monster
	Ref             string         `json:"ref,omitempty"`
	Initiative      int            `json:"initiative"`
	HPCurrent       int            `json:"hp_current"`
	HPMax           int            `json:"hp_max"`
	TempHP          int            `json:"temp_hp,omitempty"`
	AC              int            `json:"ac,omitempty"`
	Conditions      []string       `json:"conditions,omitempty"`
	ConditionRounds map[string]int `json:"condition_rounds,omitempty"`
	Resistances     []string       `json:"resistances,omitempty"`
	Vulnerabilities []string       `json:"vulnerabilities,omitempty"`
	Immunities      []string       `json:"immunities,omitempty"`
	Alive           bool           `json:"alive"`
	ReactionsUsed   bool           `json:"reactions_used,omitempty"`
	Surprised       bool           `json:"surprised,omitempty"`
	Notes           string         `json:"notes,omitempty"`
	Source          string         `json:"source,omitempty"`
	CR              float64        `json:"cr,omitempty"`
	XP              int            `json:"xp,omitempty"`
	Speed           string         `json:"speed,omitempty"`
	Actions         []CombatAction `json:"actions,omitempty"`
	Traits          []CombatTrait  `json:"traits,omitempty"`
}

// CombatState tracks an active encounter.
type CombatState struct {
	Active     bool           `json:"active"`
	Round      int            `json:"round"`
	TurnIndex  int            `json:"turn_index"`
	Combatants []Combatant    `json:"combatants"`
	StartedAt  time.Time      `json:"started_at"`
	Difficulty string         `json:"difficulty,omitempty"`
	Balance    map[string]any `json:"balance,omitempty"`
}

// Current returns the combatant whose turn it is, or nil.
func (c *CombatState) Current() *Combatant {
	if c == nil || len(c.Combatants) == 0 {
		return nil
	}
	if c.TurnIndex < 0 || c.TurnIndex >= len(c.Combatants) {
		return nil
	}
	return &c.Combatants[c.TurnIndex]
}

// ChaseState tracks an active chase (optional rules Chases rules).
type ChaseState struct {
	Active       bool     `json:"active"`
	Environment  string   `json:"environment,omitempty"`
	Round        int      `json:"round"`
	DistanceFeet int      `json:"distance_feet"`
	Quarry       []string `json:"quarry,omitempty"`
	Pursuers     []string `json:"pursuers,omitempty"`
	Escaped      bool     `json:"escaped,omitempty"`
	Caught       bool     `json:"caught,omitempty"`
}

// LiveState is the persisted table state for one campaign.
type LiveState struct {
	SchemaVersion string       `json:"schema_version"`
	CampaignID    string       `json:"campaign_id"`
	Revision      int64        `json:"revision"`
	SessionNum    int          `json:"session_num"`
	Scene         SceneState   `json:"scene"`
	Focus         string       `json:"focus,omitempty"`
	Clocks        []Clock      `json:"clocks,omitempty"`
	Combat        *CombatState `json:"combat,omitempty"`
	Chase         *ChaseState  `json:"chase,omitempty"`
	WorldDay      int          `json:"world_day,omitempty"`
	WorldHour     int          `json:"world_hour,omitempty"`
	WorldMinute   int          `json:"world_minute,omitempty"`
	UpdatedAt     time.Time    `json:"updated_at"`
	GameMode      string       `json:"game_mode,omitempty"` // tactical | narrative
}

func baselineState(campaignID string) *LiveState {
	return &LiveState{
		SchemaVersion: LiveStateSchema,
		CampaignID:    campaignID,
		SessionNum:    defaultSessionZero,
		UpdatedAt:     time.Now().UTC(),
	}
}

// Event is one line in the append-only journal.
type Event struct {
	ID         string         `json:"id"`
	Seq        int64          `json:"seq"`
	CampaignID string         `json:"campaign_id"`
	Timestamp  time.Time      `json:"timestamp"`
	SessionNum int            `json:"session_num"`
	Kind       string         `json:"kind"`
	Actor      string         `json:"actor,omitempty"`
	Text       string         `json:"text,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	Visibility string         `json:"visibility"`
	Refs       []string       `json:"refs,omitempty"`
}

// EventFilter narrows journal queries.
type EventFilter struct {
	Kind       string
	Actor      string
	Visibility string // when set, returns only that visibility (dm callers may pass "all")
	SinceSeq   int64
	Contains   string
	Limit      int // 0 = no limit; positive = last N matching events in chronological order
	SessionNum int
}

// Store persists live state and journal under <baseDir>/<campaign>/state/.
type Store struct {
	baseDir string
	mu      sync.Mutex
}

// NewStore creates a live-state store rooted at the campaigns directory.
func NewStore(baseDir string) *Store { return &Store{baseDir: baseDir} }

func (s *Store) stateDir(campaignID string) string {
	return filepath.Join(s.baseDir, campaignID, "state")
}

func (s *Store) statePath(campaignID string) string {
	return filepath.Join(s.stateDir(campaignID), "live.json")
}

func (s *Store) journalPath(campaignID string) string {
	return filepath.Join(s.stateDir(campaignID), "events.jsonl")
}

// LoadState reads live.json. A missing file returns a fresh baseline state.
func (s *Store) LoadState(campaignID string) (*LiveState, error) {
	if campaignID == "" {
		return nil, errors.New("play: campaign_id is required")
	}
	data, err := os.ReadFile(s.statePath(campaignID))
	if err != nil {
		if os.IsNotExist(err) {
			return baselineState(campaignID), nil
		}
		return nil, fmt.Errorf("play: read live state: %w", err)
	}
	var st LiveState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("play: corrupt live state: %w", err)
	}
	if st.SchemaVersion == "" {
		st.SchemaVersion = LiveStateSchema
	}
	if st.CampaignID == "" {
		st.CampaignID = campaignID
	}
	return &st, nil
}

// SaveState writes live.json atomically. When expectedRevision >= 0 the write
// fails if the on-disk revision does not match (optimistic concurrency).
// The state revision is incremented on success.
func (s *Store) SaveState(state *LiveState, expectedRevision int64) error {
	if state == nil || state.CampaignID == "" {
		return errors.New("play: state and campaign_id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if expectedRevision >= 0 {
		current, err := s.LoadState(state.CampaignID)
		if err != nil {
			return err
		}
		if current.Revision != expectedRevision {
			return fmt.Errorf("play: state revision conflict (have %d, expected %d)", current.Revision, expectedRevision)
		}
	}
	state.SchemaVersion = LiveStateSchema
	state.Revision++
	state.UpdatedAt = time.Now().UTC()
	if state.SessionNum < 0 {
		state.SessionNum = 0
	}
	if err := os.MkdirAll(s.stateDir(state.CampaignID), 0755); err != nil {
		return fmt.Errorf("play: create state dir: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("play: marshal state: %w", err)
	}
	return atomicWrite(s.statePath(state.CampaignID), data)
}

// UpdateState loads, mutates and saves state under the store lock.
func (s *Store) UpdateState(campaignID string, mutate func(*LiveState) error) (*LiveState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.LoadState(campaignID)
	if err != nil {
		return nil, err
	}
	rev := st.Revision
	if err := mutate(st); err != nil {
		return nil, err
	}
	st.Revision = rev
	st.SchemaVersion = LiveStateSchema
	st.Revision++
	st.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(s.stateDir(campaignID), 0755); err != nil {
		return nil, fmt.Errorf("play: create state dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("play: marshal state: %w", err)
	}
	if err := atomicWrite(s.statePath(campaignID), data); err != nil {
		return nil, err
	}
	return st, nil
}

// AppendEvent appends an event to the journal, assigning ID, Seq and
// Timestamp when missing.
func (s *Store) AppendEvent(ev *Event) error {
	if ev == nil || ev.CampaignID == "" {
		return errors.New("play: event and campaign_id are required")
	}
	if ev.Kind == "" {
		return errors.New("play: event kind is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.stateDir(ev.CampaignID), 0755); err != nil {
		return fmt.Errorf("play: create state dir: %w", err)
	}
	seq := int64(1)
	if events, err := s.readEvents(ev.CampaignID); err == nil && len(events) > 0 {
		seq = events[len(events)-1].Seq + 1
	}
	ev.Seq = seq
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("evt-%06d", seq)
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	if ev.Visibility == "" {
		ev.Visibility = VisibilityDM
	}
	if ev.SessionNum == 0 {
		// Inherit the active session number from live state when the emitter
		// did not stamp one. LoadState does not take s.mu, so this is safe
		// while AppendEvent holds the store lock.
		if st, err := s.LoadState(ev.CampaignID); err == nil && st != nil && st.SessionNum > 0 {
			ev.SessionNum = st.SessionNum
		}
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("play: marshal event: %w", err)
	}
	f, err := os.OpenFile(s.journalPath(ev.CampaignID), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("play: open journal: %w", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("play: write journal: %w", err)
	}
	return nil
}

// QueryEvents returns journal events matching the filter.
func (s *Store) QueryEvents(campaignID string, filter EventFilter) ([]Event, error) {
	if campaignID == "" {
		return nil, errors.New("play: campaign_id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	events, err := s.readEvents(campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(events))
	needle := strings.ToLower(strings.TrimSpace(filter.Contains))
	for _, ev := range events {
		if filter.Kind != "" && !strings.EqualFold(ev.Kind, filter.Kind) {
			continue
		}
		if filter.Actor != "" && !strings.EqualFold(ev.Actor, filter.Actor) {
			continue
		}
		if filter.Visibility != "" && filter.Visibility != "all" && !strings.EqualFold(ev.Visibility, filter.Visibility) {
			continue
		}
		if filter.SinceSeq > 0 && ev.Seq <= filter.SinceSeq {
			continue
		}
		if filter.SessionNum > 0 && ev.SessionNum != filter.SessionNum {
			continue
		}
		if needle != "" && !eventContains(ev, needle) {
			continue
		}
		out = append(out, ev)
	}
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[len(out)-filter.Limit:]
	}
	return out, nil
}

func eventContains(ev Event, needle string) bool {
	if strings.Contains(strings.ToLower(ev.Text), needle) {
		return true
	}
	if strings.Contains(strings.ToLower(ev.Kind), needle) {
		return true
	}
	for _, r := range ev.Refs {
		if strings.Contains(strings.ToLower(r), needle) {
			return true
		}
	}
	if ev.Data != nil {
		if raw, err := json.Marshal(ev.Data); err == nil && strings.Contains(strings.ToLower(string(raw)), needle) {
			return true
		}
	}
	return false
}

func (s *Store) readEvents(campaignID string) ([]Event, error) {
	f, err := os.Open(s.journalPath(campaignID))
	if err != nil {
		if os.IsNotExist(err) {
			return []Event{}, nil
		}
		return nil, fmt.Errorf("play: open journal: %w", err)
	}
	defer func() { _ = f.Close() }()
	events := []Event{}
	scanner := bufio.NewScanner(f)
	// Allow long event lines (large roll breakdowns / notes).
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var ev Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue // skip corrupt lines, keep the rest of the journal readable
		}
		events = append(events, ev)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("play: read journal: %w", err)
	}
	return events, nil
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("play: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("play: write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("play: sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("play: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("play: rename state file: %w", err)
	}
	return nil
}
