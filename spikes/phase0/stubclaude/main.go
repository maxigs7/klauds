// Command stubclaude stands in for the real claude binary in the phase 0 spikes.
// It reports how it was launched (argv, cwd, CLAUDE_CONFIG_DIR and KLAUDS_* only) and then behaves as STUB_MODE says:
//
//	exit  (default) exit with STUB_EXIT
//	echo  copy stdin to stdout, then exit 0
//	sleep write its pid to STUB_PIDFILE and sleep STUB_SLEEP seconds (default 120)
//	ctrl  write its pid to STUB_PIDFILE, wait for an interrupt, print "got-signal", exit 130
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"
)

type report struct {
	Argv []string          `json:"argv"`
	Cwd  string            `json:"cwd"`
	Env  map[string]string `json:"env"`
	Pid  int               `json:"pid"`
}

func main() {
	cwd, _ := os.Getwd()
	env := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if k == "CLAUDE_CONFIG_DIR" || strings.HasPrefix(k, "KLAUDS_") { // never dump identity or tokens
			env[k] = v
		}
	}
	mode := os.Getenv("STUB_MODE")
	if mode != "echo" {
		out, _ := json.Marshal(report{Argv: os.Args, Cwd: cwd, Env: env, Pid: os.Getpid()})
		fmt.Fprintf(os.Stderr, "STUB %s\n", out)
	}

	switch mode {
	case "echo":
		_, _ = io.Copy(os.Stdout, os.Stdin)
	case "sleep":
		writePid()
		secs, err := strconv.Atoi(os.Getenv("STUB_SLEEP"))
		if err != nil {
			secs = 120
		}
		time.Sleep(time.Duration(secs) * time.Second)
	case "ctrl":
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt)
		writePid()
		select {
		case <-ch:
			fmt.Println("got-signal")
			os.Exit(130)
		case <-time.After(30 * time.Second):
			fmt.Println("no-signal")
			os.Exit(124)
		}
	default:
		code, _ := strconv.Atoi(os.Getenv("STUB_EXIT"))
		if os.Getenv("STUB_PANIC") == "1" {
			panic("stub crash")
		}
		os.Exit(code)
	}
}

func writePid() {
	if p := os.Getenv("STUB_PIDFILE"); p != "" {
		_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
}
