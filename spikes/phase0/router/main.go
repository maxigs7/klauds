// Command router is a throwaway prototype of klauds-route for the phase 0 spikes:
// it finds the real claude, sets CLAUDE_CONFIG_DIR from KLAUDS_SPIKE_CONFIG_DIR and launches it.
// Account resolution is out of scope here; process semantics are what the spikes measure.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const depthVar = "KLAUDS_ROUTE_DEPTH"

func main() {
	args := os.Args[1:]
	real := ""
	if len(args) > 0 && isClaude(args[0]) {
		real, args = args[0], args[1:]
	}
	if real == "" {
		real = os.Getenv("KLAUDS_REAL_BIN")
	}
	if real == "" {
		var err error
		if real, err = findReal(); err != nil {
			fmt.Fprintln(os.Stderr, "klauds-route:", err)
			os.Exit(127)
		}
	}

	depth, _ := strconv.Atoi(os.Getenv(depthVar))
	if depth >= 3 {
		fmt.Fprintln(os.Stderr, "klauds-route: refusing to recurse (router launched itself)")
		os.Exit(126)
	}
	env := setEnv(os.Environ(), depthVar, strconv.Itoa(depth+1))
	if dir := os.Getenv("KLAUDS_SPIKE_CONFIG_DIR"); dir != "" {
		env = setEnv(env, "CLAUDE_CONFIG_DIR", dir)
	}
	os.Exit(launch(real, args, env))
}

func isClaude(p string) bool {
	base := strings.ToLower(filepath.Base(p))
	if !strings.HasPrefix(base, "claude") {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// findReal returns the first claude on PATH that is not this executable.
func findReal() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	selfInfo, err := os.Stat(self)
	if err != nil {
		return "", err
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, name := range candidates() {
			p := filepath.Join(dir, name)
			st, err := os.Stat(p)
			if err != nil || st.IsDir() || os.SameFile(st, selfInfo) {
				continue
			}
			if lp, err := exec.LookPath(p); err == nil {
				return lp, nil
			}
		}
	}
	return "", fmt.Errorf("claude binary not found on PATH (set KLAUDS_REAL_BIN)")
}

func setEnv(env []string, key, val string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !strings.EqualFold(k, key) {
			out = append(out, kv)
		}
	}
	return append(out, key+"="+val)
}
