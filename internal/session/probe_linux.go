package session

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type osProber struct{}

// clockTicks is USER_HZ, 100 on every Linux Go supports.
const clockTicks = 100

func (osProber) Start(pid int) (time.Time, bool, bool) {
	if err := unix.Kill(pid, 0); err != nil && !errors.Is(err, unix.EPERM) {
		return time.Time{}, false, false
	}

	start, err := procStart(pid)
	if err != nil {
		return time.Time{}, true, false
	}

	return start, true, true
}

// procStart is boot time plus field 22 of /proc/<pid>/stat (start time in clock ticks).
func procStart(pid int) (time.Time, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return time.Time{}, err
	}

	// comm (field 2) may contain spaces and parentheses: fields restart after the last ')'.
	i := bytes.LastIndexByte(stat, ')')
	if i < 0 {
		return time.Time{}, errors.New("bad /proc stat")
	}

	f := strings.Fields(string(stat[i+1:]))
	if len(f) < 20 {
		return time.Time{}, errors.New("short /proc stat")
	}

	ticks, err := strconv.ParseInt(f[19], 10, 64)
	if err != nil {
		return time.Time{}, err
	}

	boot, err := bootTime()
	if err != nil {
		return time.Time{}, err
	}

	return boot.Add(time.Duration(ticks) * time.Second / clockTicks), nil
}

func bootTime() (time.Time, error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}, err
	}

	for line := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			sec, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return time.Time{}, err
			}

			return time.Unix(sec, 0), nil
		}
	}

	return time.Time{}, errors.New("no btime in /proc/stat")
}
