// Package dailylog appends adapter logs to one file per local calendar day.
package dailylog

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"deepseek-asr-openai-adapter/internal/identity"
)

const (
	layout       = identity.Slug + "-" + time.DateOnly + ".log"
	legacyLayout = "adapter-" + time.DateOnly + ".log" // Cleanup only; never reopen for writing.
)

// Writer is safe for concurrent use. Obtain one with Open.
type Writer struct {
	mu     sync.Mutex
	dir    string
	days   int
	now    func() time.Time
	warn   func(error)
	file   *os.File
	day    time.Time
	failed bool
	closed bool
}

// Open retains days calendar dates including today (1..3650). Cleanup is
// best-effort. If non-nil, warn must log independently of this Writer.
func Open(dir string, days int, warn func(error)) (*Writer, error) {
	return open(dir, days, warn, time.Now)
}

func open(dir string, days int, warn func(error), now func() time.Time) (*Writer, error) {
	if dir == "" || days < 1 || days > 3650 {
		return nil, os.ErrInvalid
	}
	w := &Writer{dir: filepath.Clean(dir), days: days, warn: warn, now: now}
	if err := w.rotate(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) report(err error) {
	if err != nil && w.warn != nil {
		w.warn(err)
	}
}

// Write retries opening on the next write after a failure. Report only the
// first error in a run of failed writes, but return each error to the caller.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	var n int
	err := w.rotate()
	if err == nil {
		n, err = w.file.Write(p)
		if err != nil {
			w.closeFile()
		}
	}
	if !w.failed {
		w.report(err)
	}
	w.failed = err != nil
	return n, err
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return w.closeFile()
}

func (w *Writer) closeFile() error {
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *Writer) rotate() error {
	// Extract the local date first. Do calendar arithmetic in UTC so even
	// time zones with a missing midnight cannot shift the retention cutoff.
	y, m, d := w.now().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if w.file != nil && w.day == today {
		return nil
	}
	w.report(w.closeFile())
	// Check data and logs individually before writing or pruning.
	if err := ensureDir(filepath.Dir(w.dir)); err != nil {
		return err
	}
	if err := ensureDir(w.dir); err != nil {
		return err
	}
	f, err := openFile(filepath.Join(w.dir, today.Format(layout)))
	if err != nil {
		return err
	}
	w.file = f
	if w.day != today {
		w.day = today
		w.report(prune(w.dir, today.AddDate(0, 0, 1-w.days)))
	}
	return nil
}

func ensureDir(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		info, err = os.Lstat(dir)
	}
	if err == nil && !info.IsDir() {
		return &os.PathError{Op: "mkdir", Path: dir, Err: os.ErrInvalid}
	}
	return err
}

func openFile(path string) (*os.File, error) {
	const flags = os.O_APPEND | os.O_WRONLY
	f, err := os.OpenFile(path, flags|os.O_CREATE|os.O_EXCL, 0o600)
	if !errors.Is(err, os.ErrExist) {
		return f, err
	}
	// Never truncate or write to an existing entry before checking its identity.
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	f, err = os.OpenFile(path, flags|noFollow, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || !os.SameFile(before, info)) {
		err = &os.PathError{Op: "open", Path: path, Err: os.ErrInvalid}
	}
	if err == nil {
		err = secureFile(f, info)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func expired(name string, oldest time.Time) bool {
	for _, pattern := range [...]string{layout, legacyLayout} {
		if date, err := time.Parse(pattern, name); err == nil {
			return date.Year() != 0 && date.Before(oldest) && date.Format(pattern) == name
		}
	}
	return false
}

// Only touch canonical, valid filenames. Recheck the type immediately before
// removal and keep going after one error.
func prune(dir string, oldest time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var first error
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !expired(name, oldest) {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err == nil && info.Mode().IsRegular() {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}
