//go:build windows

package integration

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func platformHosts(env Env) []Host {
	local := env.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(env.Home, "AppData", "Local")
	}

	return []Host{&shim{env: env, dir: filepath.Join(local, "Klauds", "shims"), store: registryPath{}}}
}

// powershellHosts is PowerShell 7 and Windows PowerShell 5.1, whose $PROFILE lives in the (possibly redirected)
// Documents folder.
func powershellHosts(env Env) []Host {
	docs, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		docs = filepath.Join(env.Home, "Documents")
	}

	return []Host{
		pwshShell(env, "pwsh", "PowerShell 7", filepath.Join(docs, "PowerShell", "Microsoft.PowerShell_profile.ps1"), "pwsh.exe"),
		pwshShell(env, "powershell", "Windows PowerShell", filepath.Join(docs, "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"), "powershell.exe"),
	}
}

// registryPath is the PATH in the registry: HKCU\Environment (user) and the machine Session Manager key.
type registryPath struct{}

const machineEnv = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

func readPath(root registry.Key, key string) ([]string, error) {
	k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer func() { _ = k.Close() }()

	v, _, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return splitPath(v), nil
}

func splitPath(v string) []string {
	var out []string

	for d := range strings.SplitSeq(v, ";") {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, d)
		}
	}

	return out
}

func (registryPath) User() ([]string, error) { return readPath(registry.CURRENT_USER, "Environment") }

func (registryPath) Machine() ([]string, error) { return readPath(registry.LOCAL_MACHINE, machineEnv) }

// SetUser writes the user PATH as REG_EXPAND_SZ (keeping %VAR% entries) and tells running programs.
func (registryPath) SetUser(dirs []string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = k.Close() }()

	if err := k.SetExpandStringValue("Path", strings.Join(dirs, ";")); err != nil {
		return err
	}

	broadcastEnvironmentChange()

	return nil
}

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")
)

// broadcastEnvironmentChange sends WM_SETTINGCHANGE "Environment" so Explorer hands new programs the new PATH.
func broadcastEnvironmentChange() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001a
		smtoAbortIfHung = 0x0002
		timeoutMillis   = 1000
	)

	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}

	var result uintptr

	_, _, _ = procSendMessageTimeoutW.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), // #nosec G103 -- Win32 call
		smtoAbortIfHung, timeoutMillis, uintptr(unsafe.Pointer(&result))) // #nosec G103 -- Win32 call
}

// AddUserPath appends dir to the user PATH in the registry unless it is there already (as install.ps1 does).
func AddUserPath(dir string) error {
	var reg registryPath

	dirs, err := reg.User()
	if err != nil {
		return err
	}

	want := strings.TrimRight(dir, `\`)

	for _, d := range dirs {
		if x, err := registry.ExpandString(d); err == nil {
			d = x // %LOCALAPPDATA%\Klauds\bin
		}

		if strings.EqualFold(strings.TrimRight(d, `\`), want) {
			return nil
		}
	}

	return reg.SetUser(append(dirs, dir))
}
