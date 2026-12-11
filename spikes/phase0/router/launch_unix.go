//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

func candidates() []string { return []string{"claude"} }

// launch replaces the router with claude, as the bash router's exec does today.
func launch(real string, args []string, env []string) int {
	err := syscall.Exec(real, append([]string{real}, args...), env)
	fmt.Fprintln(os.Stderr, "klauds-route: exec:", err)
	return 126
}
