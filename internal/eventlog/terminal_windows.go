package eventlog

import (
	"os"
	"sync"

	"golang.org/x/sys/windows"
)

func enableANSI(file *os.File) func() {
	h := windows.Handle(file.Fd())
	var info windows.ConsoleScreenBufferInfo
	var mode uint32
	if windows.GetConsoleScreenBufferInfo(h, &info) != nil || windows.GetConsoleMode(h, &mode) != nil {
		return nil
	}
	const required = windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	added := required &^ mode
	if added == 0 {
		return func() {}
	}
	if windows.SetConsoleMode(h, mode|added) != nil {
		return nil
	}
	return sync.OnceFunc(func() {
		// Only undo our own changes, not unrelated updates by other code.
		var current uint32
		if windows.Handle(file.Fd()) == h && windows.GetConsoleMode(h, &current) == nil {
			_ = windows.SetConsoleMode(h, current&^added)
		}
	})
}
