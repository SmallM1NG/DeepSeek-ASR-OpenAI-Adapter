//go:build unix

package dailylog

import (
	"os"
	"syscall"
)

// Also avoid blocking if a FIFO replaces a regular file between checks.
const noFollow = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func secureFile(f *os.File, info os.FileInfo) error {
	if info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return &os.PathError{Op: "open", Path: f.Name(), Err: os.ErrInvalid}
	}
	if info.Mode().Perm()&0o077 != 0 {
		return f.Chmod(0o600)
	}
	return nil
}
