//go:build !windows

package route

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

const foldEnv = false

var binaryNames = []string{"claude"}

func isExecutable(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0
}

// launch replaces the router with claude, like the bash router's exec: same pid, signals and exit code.
func launch(l Launch, stderr io.Writer) int {
	err := syscall.Exec(l.Real, append([]string{l.Real}, l.Args...), l.Env) // #nosec G204 -- argv passthrough is the router's job
	_, _ = fmt.Fprintln(stderr, "klauds: exec", l.Real+":", err)

	return 126
}
