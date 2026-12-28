//go:build !linux && !windows

package scratch

import "os"

// Without a supported lease and handle-relative deletion, never sweep or
// inspect contents. After request cleanup only an empty directory can go.
func open(root string, _ bool) (*Workspace, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(root, prefix)
	if err != nil {
		return nil, err
	}
	original, err := os.Lstat(dir)
	if err != nil || !original.IsDir() {
		return nil, os.ErrInvalid
	}
	return &Workspace{Dir: dir, close: func() error {
		current, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !current.IsDir() || !os.SameFile(original, current) {
			return os.ErrInvalid
		}
		return os.Remove(dir)
	}}, nil
}
