//go:build windows

// Command ctrlsend starts a command line in a new process group on this console, sends it CTRL_BREAK after
// STUB_PIDFILE appears and reports the exit code (spike S3: does the router survive and forward the child's code?).
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGenerateConsoleCtrlEvent = kernel32.NewProc("GenerateConsoleCtrlEvent")
	procGetConsoleWindow         = kernel32.NewProc("GetConsoleWindow")
	procAllocConsole             = kernel32.NewProc("AllocConsole")
	procSetConsoleCtrlHandler    = kernel32.NewProc("SetConsoleCtrlHandler")
)

func main() {
	d := map[string]any{"spike": "S3", "probe": "ctrl-break"}
	defer func() { b, _ := json.Marshal(d); fmt.Println("RESULT", string(b)) }()

	if w, _, _ := procGetConsoleWindow.Call(); w == 0 {
		r, _, err := procAllocConsole.Call()
		d["alloc_console"] = r != 0
		if r == 0 {
			d["alloc_console_error"] = err.Error()
		}
	}
	procSetConsoleCtrlHandler.Call(0, 1) // ctrlsend itself ignores Ctrl events

	pidfile := os.Getenv("STUB_PIDFILE")
	_ = os.Remove(pidfile)
	cmd := exec.Command(os.Args[1], os.Args[2:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		d["ok"], d["error"] = false, err.Error()
		return
	}
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(pidfile); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	r, _, err := procGenerateConsoleCtrlEvent.Call(1 /* CTRL_BREAK_EVENT */, uintptr(cmd.Process.Pid))
	d["sent"] = r != 0
	if r == 0 {
		d["send_error"] = err.Error()
	}
	err = cmd.Wait()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		d["exit_code"] = 0
	case errors.As(err, &exitErr):
		d["exit_code"] = exitErr.ExitCode()
	default:
		d["wait_error"] = err.Error()
	}
	d["ok"] = d["exit_code"] == 130
}
