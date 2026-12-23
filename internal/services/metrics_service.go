package services

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RunMetric is one observed pipeline phase/tool measurement.
type RunMetric struct {
	Timestamp    time.Time `json:"ts"`
	Campaign     string    `json:"campaign"`
	Phase        string    `json:"phase"`
	Tool         string    `json:"tool,omitempty"`
	DurationMS   int64     `json:"duration_ms"`
	BytesIn      int       `json:"bytes_in,omitempty"`
	BytesOut     int       `json:"bytes_out,omitempty"`
	FilesScanned int       `json:"files_scanned,omitempty"`
	Issues       int       `json:"issues,omitempty"`
	Attempt      int       `json:"attempt,omitempty"`
	Outcome      string    `json:"outcome,omitempty"`
	Notes        string    `json:"notes,omitempty"`
}

// MetricsService appends run metrics to a campaign-local JSONL file and
// produces per-phase summaries. Failures are intentionally non-fatal for the
// callers (metrics must never break gameplay/generation).
type MetricsService struct {
	baseDir string
}

// NewMetricsService creates a metrics service rooted at the campaigns dir.
func NewMetricsService(baseDir string) *MetricsService {
	return &MetricsService{baseDir: baseDir}
}

func (s *MetricsService) metricsPath(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "state", "run_metrics.jsonl")
}

// Record appends one metric event. Empty timestamp defaults to now.
func (s *MetricsService) Record(m RunMetric) error {
	if s == nil || s.baseDir == "" || strings.TrimSpace(m.Campaign) == "" {
		return nil
	}
	if m.Timestamp.IsZero() {
		m.Timestamp = time.Now().UTC()
	}
	if m.Phase == "" {
		m.Phase = m.Tool
	}
	path := s.metricsPath(m.Campaign)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

type metricPhaseSummary struct {
	Phase       string  `json:"phase"`
	Tool        string  `json:"tool,omitempty"`
	Count       int     `json:"count"`
	TotalMS     int64   `json:"total_ms"`
	AvgMS       float64 `json:"avg_ms"`
	MaxMS       int64   `json:"max_ms"`
	Issues      int     `json:"issues"`
	LastOutcome string  `json:"last_outcome,omitempty"`
}

// Summary aggregates the campaign metrics per phase/tool.
func (s *MetricsService) Summary(campaign string) (map[string]any, error) {
	if s == nil || strings.TrimSpace(campaign) == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	path := s.metricsPath(campaign)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{"campaign": campaign, "events": 0, "phases": []metricPhaseSummary{}, "total_ms": int64(0)}, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	byKey := map[string]*metricPhaseSummary{}
	totalEvents := 0
	totalMS := int64(0)
	scanner := bufio.NewScanner(f)
	// Allow large metric lines (notes could be long).
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var m RunMetric
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		key := m.Phase
		if m.Tool != "" && m.Tool != m.Phase {
			key = m.Phase + "|" + m.Tool
		}
		agg := byKey[key]
		if agg == nil {
			agg = &metricPhaseSummary{Phase: m.Phase, Tool: m.Tool}
			byKey[key] = agg
		}
		agg.Count++
		agg.TotalMS += m.DurationMS
		if m.DurationMS > agg.MaxMS {
			agg.MaxMS = m.DurationMS
		}
		agg.Issues += m.Issues
		agg.LastOutcome = m.Outcome
		totalEvents++
		totalMS += m.DurationMS
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	phases := make([]metricPhaseSummary, 0, len(byKey))
	for _, agg := range byKey {
		if agg.Count > 0 {
			agg.AvgMS = float64(agg.TotalMS) / float64(agg.Count)
		}
		phases = append(phases, *agg)
	}
	sort.SliceStable(phases, func(i, j int) bool {
		if phases[i].TotalMS != phases[j].TotalMS {
			return phases[i].TotalMS > phases[j].TotalMS
		}
		if phases[i].Phase != phases[j].Phase {
			return phases[i].Phase < phases[j].Phase
		}
		return phases[i].Tool < phases[j].Tool
	})
	return map[string]any{
		"campaign": campaign,
		"events":   totalEvents,
		"total_ms": totalMS,
		"phases":   phases,
	}, nil
}
