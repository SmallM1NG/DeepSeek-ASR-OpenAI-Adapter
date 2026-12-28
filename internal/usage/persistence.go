package usage

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
)

// Store the writing adapter's version and numeric totals, never request data.
type snapshot struct {
	Version string        `json:"version"`
	Success int64         `json:"success"`
	Failed  int64         `json:"failed"`
	Elapsed time.Duration `json:"elapsed_ns"`
	Audio   time.Duration `json:"audio_ns"`
	Seconds int64         `json:"billable_seconds"`
	Cost    float64       `json:"estimated_cost_cny"`
}

var versionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Do not expose filesystem paths or fragments of untrusted JSON to the caller.
var errStats = errors.New("cannot initialize usage statistics")

// EnablePersistence loads or creates the totals for a single adapter instance.
// Call it once before serving requests. On failure the session stays in memory.
func (s *Session) EnablePersistence(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil || !statsDir(dir) {
		return errStats
	}
	previous, err := readSnapshot(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		previous = snapshot{Version: identity.Version}
		if previous.save(path) != nil {
			return errStats
		}
	case err != nil:
		return errStats
	default:
		// Probe the directory without rewriting the existing statistics, even
		// when startup is only checking the configuration.
		probe, err := os.CreateTemp(dir, ".stats-*.tmp")
		if err != nil {
			return errStats
		}
		err = probe.Close()
		if os.Remove(probe.Name()) != nil || err != nil {
			return errStats
		}
	}
	s.statsPath, s.previous = path, previous
	return nil
}

// StartupLines reports the restored totals, never the current session. The
// compact view omits storage details and empty history on a fresh install.
func (s *Session) StartupLines(compact bool) []eventlog.Line {
	previous := s.previous
	if compact {
		if previous.Success+previous.Failed == 0 {
			return nil
		}
		return []eventlog.Line{s.summary(i18n.UsageHistory, previous)}
	}
	lines := []eventlog.Line{
		s.row(eventlog.OK, i18n.LogStats, s.lang.Text(i18n.StatsSaved)),
		s.row(eventlog.Info, i18n.UsageHistory, s.counts(previous)),
	}
	if previous.Success+previous.Failed > 0 {
		text := s.lang.Format(i18n.UsageTotalTime, Elapsed(previous.Elapsed))
		if previous.Seconds > 0 {
			text += separator + s.lang.Format(i18n.UsageBillable, previous.Seconds)
		}
		lines = append(lines, s.row(eventlog.Info, i18n.UsageRestored, text))
	}
	if previous.Seconds > 0 {
		lines = append(lines, s.row(eventlog.Info, i18n.LogUsageTotal, s.audioCost(previous)))
	}
	return lines
}

func statsDir(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir()
}

func readSnapshot(path string) (snapshot, error) {
	before, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot{}, os.ErrNotExist
	}
	// Do not follow links or replace read-only files. On Windows the latter
	// would make rename fail even when creating temporary files succeeds.
	if err != nil || !before.Mode().IsRegular() || before.Mode()&0o222 == 0 {
		return snapshot{}, errStats
	}
	f, err := os.Open(path)
	if err != nil {
		return snapshot{}, errStats
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(before, info) {
		return snapshot{}, errStats
	}
	// A snapshot is a few hundred bytes. Reject oversized files, trailing data,
	// unknown fields and missing/null fields rather than silently resetting them.
	r := &io.LimitedReader{R: f, N: 4096 + 1}
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	h := snapshot{Success: -1, Failed: -1, Elapsed: -1, Audio: -1, Seconds: -1, Cost: -1}
	if d.Decode(&h) != nil || d.Decode(new(any)) != io.EOF || r.N == 0 || !h.valid() {
		return snapshot{}, errStats
	}
	return h, nil
}

func (h snapshot) valid() bool {
	if !versionPattern.MatchString(h.Version) || h.Success < 0 || h.Failed < 0 || h.Success > math.MaxInt64-h.Failed ||
		h.Elapsed < 0 || h.Audio < 0 || h.Seconds < 0 || h.Cost < 0 || math.IsInf(h.Cost, 0) || math.IsNaN(h.Cost) {
		return false
	}
	if h.Success+h.Failed == 0 {
		return h == (snapshot{Version: h.Version})
	}
	return h.Seconds >= int64(math.Ceil(h.Audio.Seconds())) && (h.Seconds > 0 || h.Cost == 0)
}

// Finish holds s.mu through the rename, so an older snapshot can never replace
// a newer one. Always add the entire session to the startup baseline: the next
// write catches up after an error, and a rate change never reprices old audio.
func (s *Session) persist(current snapshot) (snapshot, error) {
	h := s.previous
	h.Version = identity.Version
	h.Success += current.Success
	h.Failed += current.Failed
	h.Elapsed += current.Elapsed
	h.Audio += current.Audio
	h.Seconds += current.Seconds
	h.Cost += current.Cost
	if !h.valid() {
		return snapshot{}, errStats
	}
	// Report valid in-memory totals even if the write must be retried.
	return h, h.save(s.statsPath)
}

func (h snapshot) save(path string) error {
	// CreateTemp uses 0600. Close before renaming for Windows compatibility,
	// and never truncate or unlink the destination, even on replacement failure.
	dir := filepath.Dir(path)
	if !statsDir(dir) {
		return errStats
	}
	f, err := os.CreateTemp(dir, ".stats-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(h); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
