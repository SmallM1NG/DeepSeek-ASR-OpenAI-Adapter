package dailylog

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const logPrefix = "deepseek-asr-openai-adapter-"

func writerAt(t *testing.T, dir string, days int, now *time.Time, warn func(error)) *Writer {
	t.Helper()
	w, err := open(dir, days, warn, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	return w
}

func write(t *testing.T, w io.Writer, text string) {
	t.Helper()
	if n, err := io.WriteString(w, text); err != nil || n != len(text) {
		t.Errorf("Write = %d, %v; want %d, nil", n, err, len(text))
	}
}

func checkText(t *testing.T, path, want string) {
	t.Helper()
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Errorf("%s = %q, %v; want %q", path, data, err, want)
	}
}

func checkMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Lstat(%s) = %v; want not found", path, err)
	}
}

func TestLocalMidnightRestartAndClockChange(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data", "logs")
	now := time.Date(2024, 2, 29, 23, 59, 0, 0, time.FixedZone("UTC+8", 8*3600))
	feb := filepath.Join(dir, logPrefix+"2024-02-29.log")
	mar := filepath.Join(dir, logPrefix+"2024-03-01.log")
	w := writerAt(t, dir, 2, &now, nil)
	checkText(t, feb, "")
	if runtime.GOOS != "windows" {
		for _, path := range []string{dir, feb} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
				t.Errorf("expected private permissions on %s: %v, %v", path, info, err)
			}
		}
	}
	write(t, w, "first\n")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := w.Write([]byte("closed")); n != 0 || !errors.Is(err, os.ErrClosed) {
		t.Fatalf("write after Close = %d, %v", n, err)
	}
	w = writerAt(t, dir, 2, &now, nil)
	write(t, w, "restart\n")
	now = now.Add(time.Minute)
	write(t, w, "midnight\n")
	now = now.Add(-time.Minute)
	write(t, w, "rewind\n")
	checkText(t, feb, "first\nrestart\nrewind\n")
	checkText(t, mar, "midnight\n")
	now = now.AddDate(0, 0, 2)
	write(t, w, "next")
	checkMissing(t, feb)
	checkText(t, mar, "midnight\n")
	checkText(t, filepath.Join(dir, logPrefix+"2024-03-02.log"), "next")
}

func TestLegacyLogCoexistsUntilExpiry(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)
	legacy := filepath.Join(dir, "adapter-2025-03-10.log")
	current := filepath.Join(dir, logPrefix+"2025-03-10.log")
	if err := os.WriteFile(legacy, []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := writerAt(t, dir, 2, &now, func(err error) { t.Error(err) })
	write(t, w, "current")
	checkText(t, legacy, "legacy")
	checkText(t, current, "current")

	now = now.AddDate(0, 0, 1)
	write(t, w, "next")
	checkMissing(t, filepath.Join(dir, "adapter-2025-03-11.log"))
	checkText(t, legacy, "legacy")
	checkText(t, current, "current")

	now = now.AddDate(0, 0, 1)
	write(t, w, "expired")
	checkMissing(t, legacy)
	checkMissing(t, current)
}

func TestRetentionOnOpen(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2025, 3, 10, 0, 5, 0, 0, time.UTC)
	if zone, err := time.LoadLocation("America/New_York"); err == nil {
		// The preceding calendar day was only 23 hours long.
		now = time.Date(2025, 3, 10, 0, 5, 0, 0, zone)
	}
	keep := []string{"Adapter-2023-12-31.log", "other-2023-12-31.log", "notes.txt"}
	var remove, subdirs []string
	for _, prefix := range []string{logPrefix, "adapter-"} {
		keep = append(keep, prefix+"2025-03-09.log", prefix+"2025-03-11.log", prefix+"0000-01-01.log",
			prefix+"2023-02-29.log", prefix+"2024-03-5.log", prefix+"2023-12-31.log.old")
		remove = append(remove, prefix+"2025-03-08.log", prefix+"2024-02-29.log")
		subdirs = append(subdirs, filepath.Join(dir, prefix+"2019-05-01.log"))
	}
	for _, name := range append(keep, remove...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, subdir := range subdirs {
		if err := os.Mkdir(subdir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writerAt(t, dir, 2, &now, func(err error) { t.Error(err) })
	for _, name := range keep {
		checkText(t, filepath.Join(dir, name), "keep")
	}
	for _, name := range remove {
		checkMissing(t, filepath.Join(dir, name))
	}
	for _, subdir := range subdirs {
		if info, err := os.Stat(subdir); err != nil || !info.IsDir() {
			t.Errorf("directory %s not preserved: %v", subdir, err)
		}
	}
}

func TestLinks(t *testing.T) {
	for _, kind := range []string{"expired", "legacy-expired", "today", "hardlink", "logs", "data"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "data", "logs")
			target := t.TempDir()
			now := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
			link := filepath.Join(dir, logPrefix+"2025-01-02.log")
			makeLink := os.Symlink
			switch kind {
			case "logs":
				link = dir
			case "data":
				link = filepath.Dir(dir)
			default:
				target = filepath.Join(target, "untouched")
				if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
					t.Fatal(err)
				}
				switch kind {
				case "expired":
					link = filepath.Join(dir, logPrefix+"2025-01-01.log")
				case "legacy-expired":
					link = filepath.Join(dir, "adapter-2025-01-01.log")
				case "hardlink":
					makeLink = os.Link
				}
			}
			if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := makeLink(target, link); err != nil {
				t.Skipf("link unavailable: %v", err)
			}
			if kind == "expired" || kind == "legacy-expired" {
				writerAt(t, dir, 1, &now, nil)
				if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("link not preserved: %v", err)
				}
			} else if w, err := open(dir, 1, nil, func() time.Time { return now }); err == nil {
				w.Close()
				t.Fatal("accepted linked log path")
			}
			if kind == "data" || kind == "logs" {
				if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
					t.Errorf("link target changed: %v, %v", entries, err)
				}
			} else {
				checkText(t, target, "secret")
			}
		})
	}
}

func TestOpenErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	for _, days := range []int{-1, 0, 3651} {
		if w, err := Open(dir, days, nil); err == nil {
			w.Close()
			t.Errorf("accepted days=%d", days)
		}
	}
	checkMissing(t, dir)
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if w, err := Open(dir, 1, func(err error) { t.Error(err) }); err == nil {
		w.Close()
		t.Fatal("accepted regular file as log directory")
	}
}

func TestFailureWarningAndRecovery(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2024, 12, 31, 23, 0, 0, 0, time.UTC)
	var warnings []error
	w := writerAt(t, dir, 1, &now, func(err error) { warnings = append(warnings, err) })
	write(t, w, "yesterday")
	now = now.Add(time.Hour)
	path := filepath.Join(dir, logPrefix+"2025-01-01.log")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if n, err := w.Write([]byte("blocked")); n != 0 || err == nil {
			t.Fatalf("blocked rotation = %d, %v", n, err)
		}
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one warning: %v", warnings)
	}
	old := filepath.Join(dir, logPrefix+"2024-12-31.log")
	checkText(t, old, "yesterday")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	write(t, w, "today")
	checkMissing(t, old)
	// A write failure (not a rotation failure) must also trigger a reopen.
	if err := w.file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("lost")); err == nil || len(warnings) != 2 {
		t.Fatalf("error = %v, warnings = %v", err, warnings)
	}
	write(t, w, " again")
	checkText(t, path, "today again")
}

func TestCleanupFailureDoesNotStopLogging(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows delete sharing semantics")
	}
	dir := t.TempDir()
	now := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	old := filepath.Join(dir, "adapter-2025-01-01.log")
	locked, err := os.Create(old)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { locked.Close() })
	warnings := 0
	w := writerAt(t, dir, 1, &now, func(error) { warnings++ })
	write(t, w, "still logging")
	checkText(t, filepath.Join(dir, logPrefix+"2025-01-02.log"), "still logging")
	if err := locked.Close(); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	write(t, w, "recovered")
	checkMissing(t, old)
	if warnings != 1 {
		t.Errorf("got %d warnings; want 1", warnings)
	}
}

func TestConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2025, 1, 1, 23, 59, 0, 0, time.UTC)
	w := writerAt(t, dir, 3650, &now, nil)
	now = now.Add(time.Minute)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				write(t, w, "one line\n")
			}
		}()
	}
	wg.Wait()
	checkText(t, filepath.Join(dir, logPrefix+"2025-01-02.log"), strings.Repeat("one line\n", 160))
}
