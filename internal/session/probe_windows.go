package session

import (
	"time"

	"golang.org/x/sys/windows"
)

type osProber struct{}

const stillActive = 259 // STILL_ACTIVE

func (osProber) Start(pid int) (time.Time, bool, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)) // #nosec G115 -- pids are DWORDs
	if err != nil {
		// Access denied still means the process exists.
		return time.Time{}, err == windows.ERROR_ACCESS_DENIED, false //nolint:errorlint // syscall errno compare
	}
	defer windows.CloseHandle(h) //nolint:errcheck // best effort

	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return time.Time{}, false, false
	}

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, true, false
	}

	return time.Unix(0, created.Nanoseconds()), true, true
}
