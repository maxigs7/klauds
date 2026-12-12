package route

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const foldEnv = true

// Only .exe: a .cmd/.bat claude would need a shell, which the router never uses.
var binaryNames = []string{"claude.exe"}

func isExecutable(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular()
}

// launch runs claude as a child (Windows has no exec): stdio inherited, the child in a kill-on-close Job Object
// so it dies with the router (VS Code stops a session by TerminateProcess on the wrapper), Ctrl+C / Ctrl+Break
// left to the child, and the child's exit code returned.
func launch(l Launch, stderr io.Writer) int {
	// signal.Ignore is not enough: the runtime's console handler would return FALSE and the default handler
	// would kill the router with STATUS_CONTROL_C_EXIT (phase 0, S3). Notify makes it return TRUE.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)

	go func() {
		for range sigs { // drain: the child handles the console event
		}
	}()

	job, err := killOnCloseJob()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "klauds: job object:", err)

		return 126
	}
	defer windows.CloseHandle(job) //nolint:errcheck // closing the last handle kills what is left in the job

	// No context: the router waits for claude however long the session lasts.
	cmd := exec.CommandContext(context.Background(), l.Real, l.Args...) // #nosec G204 -- argv passthrough is the router's job
	cmd.Env = l.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED}

	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintln(stderr, "klauds: start", l.Real+":", err)

		return 127
	}

	if err := assignAndResume(job, uint32(cmd.Process.Pid)); err != nil { // #nosec G115 -- Windows pids are DWORDs
		_, _ = fmt.Fprintln(stderr, "klauds:", err)
		_ = cmd.Process.Kill()

		return 126
	}

	err = cmd.Wait()

	var exitErr *exec.ExitError

	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	default:
		_, _ = fmt.Fprintln(stderr, "klauds: wait:", err)

		return 126
	}
}

func killOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}

	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}

	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))) // #nosec G103 -- Win32 API takes a pointer to the struct
	if err != nil {
		_ = windows.CloseHandle(job)

		return 0, err
	}

	return job, nil
}

// assignAndResume puts the suspended child in the job before any of its code runs, then resumes its threads.
func assignAndResume(job windows.Handle, pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return fmt.Errorf("open child: %w", err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // best effort

	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fmt.Errorf("assign child to job: %w", err)
	}

	return resumeThreads(pid)
}

func resumeThreads(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("thread snapshot: %w", err)
	}
	defer windows.CloseHandle(snap) //nolint:errcheck // best effort

	te := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	resumed := 0

	for err = windows.Thread32First(snap, &te); err == nil; err = windows.Thread32Next(snap, &te) {
		if te.OwnerProcessID != pid {
			continue
		}

		th, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, te.ThreadID)
		if err != nil {
			continue
		}

		if _, err := windows.ResumeThread(th); err == nil {
			resumed++
		}

		_ = windows.CloseHandle(th)
	}

	if resumed == 0 {
		return errors.New("could not resume the child")
	}

	return nil
}
