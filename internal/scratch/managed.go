//go:build linux || windows

package scratch

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const marker = ".workspace-v1"

var (
	workspaceName = regexp.MustCompile(`^` + prefix + `[0-9a-f]{32}$`)
	errUnsafe     = errors.New("scratch: unexpected workspace entry or identity")
)

func open(root string, cleanup bool) (*Workspace, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	name := prefix + hex.EncodeToString(id[:])
	parent, err := openParent(root)
	if err != nil {
		return nil, err
	}
	dir, err := acquire(parent, name, true)
	if err != nil {
		parent.Close()
		return nil, err
	}
	// Publish the marker only after acquiring the directory lease. No audio
	// can be written before Open returns, even if initialization is interrupted.
	if err := writeMarker(parent, dir); err != nil {
		remove(parent, dir)
		dir.Close()
		parent.Close()
		return nil, err
	}
	w := &Workspace{Dir: filepath.Join(root, name)}
	w.close = func() error {
		_, err := reclaim(parent, dir)
		return errors.Join(err, dir.Close(), parent.Close())
	}
	if cleanup {
		// A directory listing failure must not disable the new workspace.
		names, _ := parent.Readdirnames(-1)
		for _, other := range names {
			if other == name || !workspaceName.MatchString(other) {
				continue
			}
			stale, err := acquire(parent, other, false)
			if err != nil { // Active, disappeared, or cannot establish an exclusive lease.
				continue
			}
			verified, err := reclaim(parent, stale)
			closeErr := stale.Close()
			if verified {
				if err != nil || closeErr != nil {
					w.Skipped++
				} else {
					w.Cleaned++
				}
			}
		}
	}
	return w, nil
}

func signature(dir *os.File) string {
	return "deepseek-asr-openai-adapter scratch v1\n" + dir.Name() + "\n"
}

func writeMarker(parent, dir *os.File) error {
	if err := validateDirectory(parent, dir); err != nil {
		return err
	}
	f, err := child(dir, marker, true)
	if err != nil {
		return err
	}
	_, err = f.WriteString(signature(dir))
	if err != nil {
		remove(dir, f)
	}
	return errors.Join(err, f.Close())
}

// os.CreateTemp currently uses a canonical base-10 uint32 suffix. A future
// change to its format must fail closed rather than broaden the allowlist.
func audioName(name string) bool {
	digits, ok := strings.CutPrefix(name, "upload-")
	if !ok {
		digits, ok = strings.CutPrefix(name, "asr-chunks-")
	}
	n, err := strconv.ParseUint(digits, 10, 32)
	return ok && err == nil && strconv.FormatUint(n, 10) == digits
}

// reclaim runs under the same directory lease from verification until removal.
// Pin and check every file before touching any of them. Never recurse, and
// remove the marker last so failures can be retried at the next startup.
func reclaim(parent, dir *os.File) (verified bool, err error) {
	if err := validateDirectory(parent, dir); err != nil {
		return false, err
	}
	m, err := child(dir, marker, false)
	if err != nil {
		return false, err
	}
	// Close any handles left over when validation or removal fails.
	files := []*os.File{m}
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	want := signature(dir)
	got, err := io.ReadAll(io.LimitReader(m, int64(len(want)+1)))
	if err != nil || string(got) != want {
		return false, errUnsafe
	}
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return true, err
	}
	for _, name := range names {
		if name == marker {
			continue
		}
		if !audioName(name) {
			return true, errUnsafe
		}
		f, err := child(dir, name, false)
		if err != nil {
			return true, err
		}
		files = append(files, f)
	}
	for len(files) > 0 {
		last := len(files) - 1
		f := files[last]
		if err := remove(dir, f); err != nil {
			return true, err
		}
		// Windows completes deletion when the last handle is closed.
		files = files[:last]
		if err := f.Close(); err != nil {
			return true, err
		}
	}
	return true, remove(parent, dir)
}
