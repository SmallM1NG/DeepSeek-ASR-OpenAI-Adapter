// Package scratch manages a private temporary audio directory per process.
package scratch

import (
	"os"
	"path/filepath"
	"sync"
)

const prefix = "deepseek-asr-"

// Workspace holds the directory lease. Keep it until all requests have stopped.
type Workspace struct {
	Dir     string // Absolute path for os.CreateTemp.
	Cleaned int    // Abandoned workspaces removed during Open.
	Skipped int    // Verified abandoned workspaces that could not be fully removed.
	close   func() error
}

// Open creates a new workspace under root (default os.TempDir). On Linux and
// Windows, cleanup also reclaims abandoned workspaces under the same root.
// Use a trusted local root: callers create and reopen audio files by path.
func Open(root string, cleanup bool) (*Workspace, error) {
	if root == "" {
		root = os.TempDir()
	}
	path, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	w, err := open(path, cleanup)
	if err != nil {
		return nil, err
	}
	w.close = sync.OnceValue(w.close)
	return w, nil
}

// Close removes this workspace regardless of the startup cleanup setting and
// releases its lease. Concurrent and repeated calls return the same result.
func (w *Workspace) Close() error { return w.close() }
