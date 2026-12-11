// Command links probes how directory and file links behave on this OS for klauds sync (spike S4).
// It prints one "RESULT {json}" line per probe and always exits 0.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func result(name string, ok bool, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	detail["spike"], detail["probe"], detail["ok"], detail["os"] = "S4", name, ok, runtime.GOOS
	b, _ := json.Marshal(detail)
	fmt.Println("RESULT", string(b))
}

func errStr(err error) any {
	if err == nil {
		return nil
	}
	return err.Error()
}

func main() {
	root, err := os.MkdirTemp("", "klauds-links-")
	if err != nil {
		result("setup", false, map[string]any{"error": err.Error()})
		return
	}
	defer os.RemoveAll(root)

	hubDir := filepath.Join(root, "hub", "skills", "demo")
	_ = os.MkdirAll(hubDir, 0o755)
	_ = os.WriteFile(filepath.Join(hubDir, "SKILL.md"), []byte("v1"), 0o644)
	hubFile := filepath.Join(root, "hub", "commands-x.md")
	_ = os.WriteFile(hubFile, []byte("v1"), 0o644)
	acct := filepath.Join(root, "acct")
	_ = os.MkdirAll(acct, 0o755)

	if runtime.GOOS == "windows" {
		probeJunction(hubDir, filepath.Join(acct, "junction-demo"))
		result("environment", true, map[string]any{"elevated": elevated(), "developer_mode": developerMode()})
	}
	probeSymlink("symlink-dir", hubDir, filepath.Join(acct, "symlink-demo"))
	probeSymlink("symlink-file", hubFile, filepath.Join(acct, "symlink-x.md"))
	probeHardlink(hubFile, filepath.Join(acct, "hard-x.md"))
}

func probeJunction(target, link string) {
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	d := map[string]any{"mklink": strings.TrimSpace(string(out)), "error": errStr(err)}
	if err == nil {
		lst, lerr := os.Lstat(link)
		if lerr == nil {
			d["lstat_mode"] = lst.Mode().String()
			d["is_symlink_mode"] = lst.Mode()&os.ModeSymlink != 0
			d["is_irregular"] = lst.Mode()&os.ModeIrregular != 0
		}
		rl, rerr := os.Readlink(link)
		d["readlink"], d["readlink_error"] = rl, errStr(rerr)
		ev, eerr := filepath.EvalSymlinks(link)
		d["evalsymlinks"], d["evalsymlinks_error"] = ev, errStr(eerr)
		b, rerr2 := os.ReadFile(filepath.Join(link, "SKILL.md"))
		d["read_through"], d["read_error"] = string(b), errStr(rerr2)
		d["remove_error"] = errStr(os.Remove(link))
		_, serr := os.Stat(filepath.Join(target, "SKILL.md"))
		d["target_survives_remove"] = serr == nil
	}
	result("junction", err == nil, d)
}

func probeSymlink(name, target, link string) {
	err := os.Symlink(target, link)
	d := map[string]any{"error": errStr(err)}
	if err == nil {
		rl, _ := os.Readlink(link)
		d["readlink"] = rl
	}
	result(name, err == nil, d)
}

// probeHardlink checks whether a hardlinked file follows an in-place write and an editor-style save
// (write temp + rename over the target); the second is expected to break the link.
func probeHardlink(target, link string) {
	err := os.Link(target, link)
	d := map[string]any{"error": errStr(err)}
	if err == nil {
		_ = os.WriteFile(target, []byte("v2"), 0o644)
		b, _ := os.ReadFile(link)
		d["link_sees_inplace_write"] = string(b) == "v2"
		tmp := target + ".tmp"
		_ = os.WriteFile(tmp, []byte("v3"), 0o644)
		d["rename_error"] = errStr(os.Rename(tmp, target))
		b, _ = os.ReadFile(link)
		d["link_sees_atomic_save"] = string(b) == "v3"
	}
	result("hardlink", err == nil, d)
}

func elevated() bool {
	out, err := exec.Command("whoami", "/groups").Output()
	return err == nil && strings.Contains(string(out), "S-1-16-12288")
}

func developerMode() string {
	out, err := exec.Command("reg", "query",
		`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock`, "/v", "AllowDevelopmentWithoutDevLicense").CombinedOutput()
	if err != nil {
		return "absent"
	}
	return strings.TrimSpace(string(out))
}
