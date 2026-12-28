//go:build linux || windows

package scratch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mustOpen(t *testing.T, root string, cleanup bool) *Workspace {
	t.Helper()
	w, err := Open(root, cleanup)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	if !filepath.IsAbs(w.Dir) || !workspaceName.MatchString(filepath.Base(w.Dir)) {
		t.Fatalf("invalid workspace path: %q", w.Dir)
	}
	return w
}

func audio(t *testing.T, dir, pattern string) string {
	t.Helper()
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("sample"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return f.Name()
}

func checkFile(t *testing.T, path string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != "sample" {
		t.Fatalf("expected intact sample at %s, got %q, %v", path, got, err)
	}
}

func checkGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, got %v", path, err)
	}
}

func TestActiveAndCrashedProcess(t *testing.T) {
	const key = "ASR_SCRATCH_TEST_ACTIVE_FILE"
	if path := os.Getenv(key); path != "" {
		// Another process can open audio by path even while the owner holds
		// its lease. The scanner must not consider that lease abandoned.
		checkFile(t, path)
		w := mustOpen(t, filepath.Dir(filepath.Dir(path)), true)
		if w.Cleaned != 0 || w.Skipped != 0 {
			t.Fatal("active workspace counted as stale")
		}
		checkFile(t, path)
		audio(t, w.Dir, "upload-*")
		audio(t, w.Dir, "asr-chunks-*")
		os.Exit(17) // Simulate process death without Close.
	}
	root := filepath.Join(t.TempDir(), "nested", "audio")
	active := mustOpen(t, root, false)
	path := audio(t, active.Dir, "upload-*")
	cmd := exec.Command(os.Args[0], "-test.run=^TestActiveAndCrashedProcess$")
	cmd.Env = append(os.Environ(), key+"="+path)
	if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 17 {
		t.Fatalf("crash helper: %s, %v", out, err)
	}
	disabled := mustOpen(t, root, false)
	if disabled.Cleaned != 0 || disabled.Skipped != 0 {
		t.Fatal("disabled cleanup swept old workspaces")
	}
	audio(t, disabled.Dir, "asr-chunks-*")
	if err := disabled.Close(); err != nil {
		t.Fatal(err)
	}
	checkGone(t, disabled.Dir)
	scan := mustOpen(t, root, true)
	if scan.Cleaned != 1 || scan.Skipped != 0 {
		t.Fatalf("cleaned %d, skipped %d", scan.Cleaned, scan.Skipped)
	}
	checkFile(t, path)
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected workspaces: %v, %v", entries, err)
	}
}

func TestDefaultRootAndConcurrentClose(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, root)
	}
	if filepath.Clean(os.TempDir()) != root {
		t.Skip("cannot redirect platform temp directory")
	}
	w := mustOpen(t, "", false)
	if filepath.Dir(w.Dir) != root {
		t.Fatal(w.Dir)
	}
	audio(t, w.Dir, "upload-*")
	results := make(chan error, 10)
	for range cap(results) {
		go func() { results <- w.Close() }()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	checkGone(t, w.Dir)
}

func TestUnrelatedFilesAndInvalidMarkers(t *testing.T) {
	root := t.TempDir()
	legacy := audio(t, root, "upload-*")
	other := audio(t, root, "asr-chunks-*")
	name := prefix + strings.Repeat("a", 32)
	var keep []string
	for i, dir := range []string{name, name + "-backup", prefix + strings.Repeat("b", 32)} {
		path := filepath.Join(root, dir)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		keep = append(keep, audio(t, path, "upload-*"))
		if i > 0 {
			// A marker from another workspace is not a valid signature.
			if err := os.WriteFile(filepath.Join(path, marker), []byte("deepseek-asr-openai-adapter scratch v1\n"+name+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := mustOpen(t, root, true)
	if w.Skipped != 0 || w.Cleaned != 0 {
		t.Fatal("unverified directory counted as abandoned")
	}
	for _, path := range append(keep, legacy, other) {
		checkFile(t, path)
	}
}

func TestRefuseMixedContents(t *testing.T) {
	for _, kind := range []string{"foreign", "directory", "hardlink", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			outside := audio(t, root, "outside-*")
			w := mustOpen(t, root, false)
			good := audio(t, w.Dir, "upload-*")
			bad := filepath.Join(w.Dir, "asr-chunks-42")
			switch kind {
			case "foreign":
				bad = audio(t, w.Dir, "upload-backup-*")
			case "directory":
				if err := os.Mkdir(bad, 0700); err != nil {
					t.Fatal(err)
				}
				audio(t, bad, "upload-*")
			case "hardlink":
				if err := os.Link(outside, bad); err != nil {
					t.Skip(err)
				}
			case "symlink":
				if err := os.Symlink(outside, bad); err != nil {
					t.Skip(err)
				}
			}
			if err := w.Close(); err == nil || err != w.Close() {
				t.Fatal("expected stable refusal to clean mixed contents")
			}
			scan := mustOpen(t, root, true)
			if scan.Cleaned != 0 || scan.Skipped != 1 {
				t.Fatalf("cleaned %d, skipped %d", scan.Cleaned, scan.Skipped)
			}
			checkFile(t, outside)
			checkFile(t, good)
			if _, err := os.Lstat(bad); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConcurrentScanners(t *testing.T) {
	root := t.TempDir()
	w := mustOpen(t, root, false)
	audio(t, w.Dir, "upload-*")
	blocker := audio(t, w.Dir, "unrecognized-*")
	if err := w.Close(); err == nil {
		t.Fatal("expected lease released with untouched files")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	const count = 8
	ready := make(chan struct{})
	type result struct {
		w   *Workspace
		err error
	}
	results := make(chan result, count)
	for range count {
		go func() {
			<-ready
			w, err := Open(root, true)
			results <- result{w, err}
		}()
	}
	close(ready)
	total := 0
	for range count {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		t.Cleanup(func() { r.w.Close() })
		total += r.w.Cleaned
		if r.w.Skipped != 0 {
			t.Error("counted another scanner's lease as skipped")
		}
	}
	if total != 1 {
		t.Fatalf("cleaned %d workspaces, want 1", total)
	}
	checkGone(t, w.Dir)
}

func TestRejectLinkedParent(t *testing.T) {
	root, target := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if w, err := Open(filepath.Join(link, "subdirectory"), true); err == nil {
		w.Close()
		t.Fatal("followed linked parent")
	}
	checkGone(t, filepath.Join(target, "subdirectory"))
}

func TestDirectoryReplacement(t *testing.T) {
	root := t.TempDir()
	w := mustOpen(t, root, false)
	old := audio(t, w.Dir, "upload-*")
	moved := filepath.Join(root, "moved")
	if err := os.Rename(w.Dir, moved); err != nil {
		// Windows denies rename while the directory is leased.
		checkFile(t, old)
		return
	}
	if err := os.Mkdir(w.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	replacement := audio(t, w.Dir, "upload-*")
	if err := w.Close(); err == nil {
		t.Fatal("expected directory identity change to block removal")
	}
	checkFile(t, filepath.Join(moved, filepath.Base(old)))
	checkFile(t, replacement)
}
