//go:build !darwin && !linux && !windows

package session

import (
	"errors"
	"syscall"
	"time"
)

type osProber struct{}

func (osProber) Start(pid int) (time.Time, bool, bool) {
	err := syscall.Kill(pid, 0)

	return time.Time{}, err == nil || errors.Is(err, syscall.EPERM), false
}
