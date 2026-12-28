package dailylog

import (
	"os"
	"syscall"
)

// Lstat and SameFile check for reparse points. Check hard links on the
// opened handle as well; access control is inherited from the directory.
const noFollow = 0

func secureFile(f *os.File, _ os.FileInfo) error {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 {
		return &os.PathError{Op: "open", Path: f.Name(), Err: os.ErrInvalid}
	}
	return nil
}
