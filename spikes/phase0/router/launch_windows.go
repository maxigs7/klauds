//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"unsafe"
)

func candidates() []string { return []string{"claude.exe"} }

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procResumeThread             = kernel32.NewProc("ResumeThread")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procThread32First            = kernel32.NewProc("Thread32First")
	procThread32Next             = kernel32.NewProc("Thread32Next")
	procOpenThread               = kernel32.NewProc("OpenThread")
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	createSuspended                   = 0x4
	th32csSnapThread                  = 0x4
	threadSuspendResume               = 0x2
)

type ioCounters struct{ R, W, O, RB, WB, OB uint64 }

type basicLimit struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type extendedLimit struct {
	Basic                 basicLimit
	IO                    ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type threadEntry32 struct {
	Size           uint32
	Usage          uint32
	ThreadID       uint32
	OwnerProcessID uint32
	BasePri        int32
	DeltaPri       int32
	Flags          uint32
}

// launch starts claude suspended, puts it in a kill-on-close job (so it dies with the router, e.g. when VS Code
// TerminateProcess-es the wrapper), resumes it, ignores Ctrl+C/Break in the router and forwards the exit code.
func launch(real string, args []string, env []string) int {
	// signal.Ignore is not enough on Windows: the runtime's console handler then returns FALSE and the default
	// handler kills the router with STATUS_CONTROL_C_EXIT. Notify makes the handler return TRUE.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	go func() {
		for range sigs {
		}
	}()

	job, _, err := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		fmt.Fprintln(os.Stderr, "klauds-route: CreateJobObject:", err)
		return 126
	}
	var info extendedLimit
	info.Basic.LimitFlags = jobObjectLimitKillOnJobClose
	if r, _, err := procSetInformationJobObject.Call(job, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		fmt.Fprintln(os.Stderr, "klauds-route: SetInformationJobObject:", err)
		return 126
	}

	cmd := exec.Command(real, args...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "klauds-route: start:", err)
		return 127
	}
	h, err := syscall.OpenProcess(0x1F0FFF, false, uint32(cmd.Process.Pid))
	if err == nil {
		if r, _, err := procAssignProcessToJobObject.Call(job, uintptr(h)); r == 0 {
			fmt.Fprintln(os.Stderr, "klauds-route: AssignProcessToJobObject:", err)
		}
		_ = syscall.CloseHandle(h)
	}
	resumeThreads(uint32(cmd.Process.Pid))

	err = cmd.Wait()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	default:
		fmt.Fprintln(os.Stderr, "klauds-route: wait:", err)
		return 126
	}
}

func resumeThreads(pid uint32) {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapThread, 0)
	if snap == uintptr(syscall.InvalidHandle) {
		return
	}
	defer syscall.CloseHandle(syscall.Handle(snap))
	var te threadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	for r, _, _ := procThread32First.Call(snap, uintptr(unsafe.Pointer(&te))); r != 0; r, _, _ = procThread32Next.Call(snap, uintptr(unsafe.Pointer(&te))) {
		if te.OwnerProcessID != pid {
			continue
		}
		th, _, _ := procOpenThread.Call(threadSuspendResume, 0, uintptr(te.ThreadID))
		if th != 0 {
			procResumeThread.Call(th)
			syscall.CloseHandle(syscall.Handle(th))
		}
	}
}
