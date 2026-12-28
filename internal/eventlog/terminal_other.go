//go:build !windows

package eventlog

import (
	"os"

	"golang.org/x/term"
)

func enableANSI(file *os.File) func() {
	if !term.IsTerminal(int(file.Fd())) {
		return nil
	}
	return func() {}
}
