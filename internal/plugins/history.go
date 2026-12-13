package plugins

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/MateEke/picture-frame/internal/state"
)

const (
	maxHistorySamples      = 100000
	historyCompactInterval = 100
)

type Sample struct {
	Timestamp time.Time `json:"timestamp"`
	Kind      string    `json:"kind"`
	Source    string    `json:"source"`
	Label     string    `json:"label"`
	Value     float64   `json:"value"`
}

type History struct {
	mu                 sync.RWMutex
	log                *slog.Logger
	path               string
	enabled            bool
	retention          time.Duration
	now                func() time.Time
	samples            []Sample
	pendingCompactions int
}

func NewHistory(path string, log *slog.Logger, retentionDays int, enabled bool) (*History, error) {
	h := &History{
		log:       log,
		path:      path,
		enabled:   enabled,
		retention: time.Duration(retentionDays) * 24 * time.Hour,
		now:       time.Now,
		samples:   make([]Sample, 0),
	}
	if err := h.load(); err != nil {
		return nil, err
	}
	if h.pruneLocked() || h.pendingCompactions >= historyCompactInterval {
		if err := h.persistLocked(); err != nil {
			return nil, err
		}
		h.pendingCompactions = 0
	}
	return h, nil
}

func (h *History) SetEnabled(enabled bool) {
	h.mu.Lock()
	h.enabled = enabled
	h.mu.Unlock()
}

func (h *History) SetRetention(days int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	retention := time.Duration(days) * 24 * time.Hour
	if h.retention == retention && h.pendingCompactions < historyCompactInterval {
		return nil
	}
	h.retention = retention
	h.pruneLocked()
	if err := h.persistLocked(); err != nil {
		h.pendingCompactions = historyCompactInterval
		return err
	}
	h.pendingCompactions = 0
	return nil
}

func (h *History) Clear() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.samples = h.samples[:0]
	if err := os.Remove(h.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (h *History) Record(sample Sample) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.enabled {
		return nil
	}
	if sample.Kind == "" {
		sample.Kind = "temperature"
	}
	if sample.Kind != "temperature" && sample.Kind != "humidity" {
		return fmt.Errorf("unsupported history sample kind %q", sample.Kind)
	}
	sample.Timestamp = sample.Timestamp.UTC()
	if len(h.samples) >= maxHistorySamples {
		h.samples = h.samples[1:]
		h.pendingCompactions++
	}
	h.samples = append(h.samples, sample)
	rewrite := h.pendingCompactions >= historyCompactInterval
	if err := h.appendLocked(sample, rewrite); err != nil {
		h.pendingCompactions = historyCompactInterval
		return err
	}
	if rewrite {
		h.pendingCompactions = 0
	}
	return nil
}

func (h *History) Query(since time.Time) []Sample {
	h.mu.RLock()
	defer h.mu.RUnlock()
	retentionStart := h.now().Add(-h.retention)
	if since.Before(retentionStart) {
		since = retentionStart
	}
	out := make([]Sample, 0, len(h.samples))
	for _, sample := range h.samples {
		if !sample.Timestamp.Before(since) {
			out = append(out, sample)
		}
	}
	slices.SortFunc(out, func(a, b Sample) int {
		switch {
		case a.Timestamp.Before(b.Timestamp):
			return -1
		case a.Timestamp.After(b.Timestamp):
			return 1
		default:
			return 0
		}
	})
	return out
}

func (h *History) QueryDownsampled(since time.Time, limitPerSeries int) []Sample {
	return downsampleHistorySamples(h.Query(since), limitPerSeries)
}

func (h *History) QueryKindDownsampled(since time.Time, limitPerSeries int, kind string) []Sample {
	samples := h.Query(since)
	if kind != "" {
		filtered := samples[:0]
		for _, sample := range samples {
			if sample.Kind == kind {
				filtered = append(filtered, sample)
			}
		}
		samples = filtered
	}
	return downsampleHistorySamples(samples, limitPerSeries)
}

func downsampleHistorySamples(samples []Sample, limitPerSeries int) []Sample {
	if limitPerSeries <= 0 {
		return samples
	}
	type series struct{ kind, source, label string }
	groups := make(map[series][]Sample)
	keys := make([]series, 0)
	for _, sample := range samples {
		key := series{kind: sample.Kind, source: sample.Source, label: sample.Label}
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], sample)
	}
	out := make([]Sample, 0, len(groups)*limitPerSeries)
	for _, key := range keys {
		group := groups[key]
		if len(group) <= limitPerSeries {
			out = append(out, group...)
			continue
		}
		if limitPerSeries == 1 {
			out = append(out, group[len(group)-1])
			continue
		}
		for i := 0; i < limitPerSeries; i++ {
			index := i * (len(group) - 1) / (limitPerSeries - 1)
			out = append(out, group[index])
		}
	}
	slices.SortFunc(out, func(a, b Sample) int {
		switch {
		case a.Timestamp.Before(b.Timestamp):
			return -1
		case a.Timestamp.After(b.Timestamp):
			return 1
		default:
			return 0
		}
	})
	return out
}

func (h *History) PruneExpired() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.pruneLocked() && h.pendingCompactions < historyCompactInterval {
		return nil
	}
	if err := h.persistLocked(); err != nil {
		h.pendingCompactions = historyCompactInterval
		return err
	}
	h.pendingCompactions = 0
	return nil
}

func (h *History) Run(ctx context.Context, bus *state.Bus) {
	ch, unsubscribe := bus.Subscribe()
	defer unsubscribe()
	prune := time.NewTicker(time.Hour)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			if err := h.PruneExpired(); err != nil {
				h.log.Error("temperature history: failed to prune expired samples", "err", err)
			}
		case event, ok := <-ch:
			if !ok {
				return
			}
			for _, sample := range historySamplesFromPayload(event.Payload, h.now()) {
				if err := h.Record(sample); err != nil {
					h.log.Error("temperature history: failed to record sample", "err", err)
				}
			}
		}
	}
}

func historySamplesFromPayload(payload state.Payload, now time.Time) []Sample {
	switch payload := payload.(type) {
	case state.SensorPayload:
		if payload.Kind != "temperature" && payload.Kind != "humidity" {
			return nil
		}
		source := payload.Source
		if source == "" {
			source = "sensor"
		}
		label := payload.Role
		if label == "" {
			label = payload.DeviceID
		}
		return []Sample{{
			Timestamp: payload.Timestamp,
			Kind:      payload.Kind,
			Source:    source,
			Label:     label,
			Value:     payload.Value,
		}}
	case state.WeatherPayload:
		if payload.IconCode == "" {
			return nil
		}
		return []Sample{
			{
				Timestamp: now,
				Kind:      "temperature",
				Source:    "internet",
				Label:     "Internet",
				Value:     weatherCelsius(payload.Temp, payload.Units),
			},
			{
				Timestamp: now,
				Kind:      "humidity",
				Source:    "internet",
				Label:     "Internet",
				Value:     payload.Humidity,
			},
		}
	default:
		return nil
	}
}

func weatherCelsius(temp float64, units string) float64 {
	switch units {
	case "standard":
		return temp - 273.15
	case "imperial":
		return (temp - 32) * 5 / 9
	default:
		return temp
	}
}

func (h *History) load() error {
	f, err := os.Open(h.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open temperature history: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		var sample Sample
		if err := json.Unmarshal(scanner.Bytes(), &sample); err != nil {
			return fmt.Errorf("decode temperature history: %w", err)
		}
		if sample.Kind == "" {
			sample.Kind = "temperature"
		}
		h.samples = append(h.samples, sample)
		if len(h.samples) > maxHistorySamples {
			h.samples = h.samples[1:]
			h.pendingCompactions = historyCompactInterval
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read temperature history: %w", err)
	}
	return nil
}

func (h *History) appendLocked(sample Sample, rewrite bool) error {
	if rewrite {
		return h.persistLocked()
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return fmt.Errorf("create temperature history directory: %w", err)
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open temperature history: %w", err)
	}
	if err := json.NewEncoder(f).Encode(sample); err != nil {
		f.Close()
		return fmt.Errorf("write temperature history: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temperature history: %w", err)
	}
	return nil
}

func (h *History) pruneLocked() bool {
	cutoff := h.now().Add(-h.retention)
	kept := h.samples[:0]
	for _, sample := range h.samples {
		if !sample.Timestamp.Before(cutoff) {
			kept = append(kept, sample)
		}
	}
	changed := len(kept) != len(h.samples)
	h.samples = kept
	if len(h.samples) > maxHistorySamples {
		h.samples = append([]Sample(nil), h.samples[len(h.samples)-maxHistorySamples:]...)
		changed = true
	}
	return changed
}

func (h *History) persistLocked() error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return fmt.Errorf("create temperature history directory: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(h.path), filepath.Base(h.path)+"*.tmp")
	if err != nil {
		return fmt.Errorf("create temperature history file: %w", err)
	}
	tmp := f.Name()
	encoder := json.NewEncoder(f)
	for _, sample := range h.samples {
		if err := encoder.Encode(sample); err != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("rewrite temperature history: %w", err)
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("sync temperature history: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close temperature history: %w", err)
	}
	if err := os.Rename(tmp, h.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace temperature history: %w", err)
	}
	return nil
}
