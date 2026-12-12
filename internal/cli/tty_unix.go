//go:build darwin || linux

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// isTTY is isatty(3): the file is a terminal (a character device such as /dev/null is not).
func isTTY(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlReadTermios) // #nosec G115 -- a file descriptor fits in int

	return err == nil
}
