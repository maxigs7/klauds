package session

import (
	"errors"
	"time"

	"golang.org/x/sys/unix"
)

type osProber struct{}

func (osProber) Start(pid int) (time.Time, bool, bool) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || kp.Proc.P_pid != int32(pid) { // #nosec G115 -- pids fit in int32
		return time.Time{}, aliveBySignal(pid), false
	}

	tv := kp.Proc.P_starttime

	return time.Unix(tv.Sec, int64(tv.Usec)*1000), true, true
}

func aliveBySignal(pid int) bool {
	err := unix.Kill(pid, 0)

	return err == nil || errors.Is(err, unix.EPERM)
}
