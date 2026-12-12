package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// isTTY reports whether the file is a console (NUL and pipes are not).
func isTTY(f *os.File) bool {
	var mode uint32

	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}
