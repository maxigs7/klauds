//go:build integration && windows

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestRouterIntegrationCtrlBreak sends CTRL_BREAK to the router's process group while claude waits for it: claude must get
// the event and the router must survive it and return claude's exit code (phase 0, S3: under signal.Ignore the
// router died with STATUS_CONTROL_C_EXIT instead).
func TestRouterIntegrationCtrlBreak(t *testing.T) {
	t.Parallel()

	e := setup(t)
	pidfile := filepath.Join(e.root, "stub.pid")

	cmd := exec.CommandContext(t.Context(), filepath.Join(e.shims, exeName("claude")))
	cmd.Dir = e.user
	cmd.Env = []string{
		"KLAUDS_TEST_STUB=1", "STUB_MODE=ctrl", "STUB_PIDFILE=" + pidfile,
		"KLAUDS_HOME=" + e.cfg, "USERPROFILE=" + e.user,
		"PATH=" + e.shims + string(os.PathListSeparator) + e.real,
		"SystemRoot=" + os.Getenv("SystemRoot"),
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	var out bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &out

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(15 * time.Second)

	for {
		if _, err := os.Stat(pidfile); err == nil {
			break
		}

		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()

			t.Fatalf("claude never started\n%s", out.String())
		}

		time.Sleep(50 * time.Millisecond)
	}

	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err != nil {
		_ = cmd.Process.Kill()

		if os.Getenv("CI") != "" {
			t.Fatalf("GenerateConsoleCtrlEvent: %v", err) // the runner has a console (phase 0, S3)
		}

		t.Skipf("no console to send CTRL_BREAK on: %v", err)
	}

	err := cmd.Wait()

	code := 0
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}

	if code != 130 || !strings.Contains(out.String(), "got-signal") {
		t.Errorf("router exit %d (want 130, claude's code)\n%s", code, out.String())
	}
}
