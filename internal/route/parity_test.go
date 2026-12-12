//go:build !windows

package route

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// TestParityWithBash runs the same fixtures through lib/common.sh's ca_resolve and Resolver.Resolve and
// requires identical "<account>\t<source>" output, so the Go router can replace the bash one.
func TestParityWithBash(t *testing.T) {
	t.Parallel()

	common, err := filepath.Abs(filepath.Join("..", "..", "lib", "common.sh"))
	if err != nil {
		t.Fatal(err)
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	root := tree(t,
		[]string{"cfg", "u/DEV/client/app/src", "u/DEV/clientele", "u/DEV/p/m/deep", "u/DEV/p/empty", "u/other", "real/target"},
		map[string]string{"u/DEV/p/m": "marked extra words\n", "u/DEV/p/empty": "\n\nlater\n"},
	)
	j := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }

	if err := os.Symlink(j("real/target"), j("u/linked")); err != nil {
		t.Fatal(err)
	}

	routes := "# comment\n~/DEV dev\n~/DEV/client/ client\n" + j("u/DEV/client/app") + " app trailing\n" +
		"~/linked linked\n~/missing/dir missing\n* work\n"
	writeFile(t, filepath.Join(root, "cfg", "routes"), routes, 0o600)

	dirs := []string{
		"u", "u/DEV", "u/DEV/client", "u/DEV/client/app", "u/DEV/client/app/src", "u/DEV/clientele",
		"u/DEV/p/m", "u/DEV/p/m/deep", "u/DEV/p/empty", "u/other", "real/target",
	}
	envAccounts := []string{"", "forced"}

	parsed, err := config.ParseRoutes(strings.NewReader(routes), j("u"))
	if err != nil {
		t.Fatal(err)
	}

	r := Resolver{Routes: parsed, UserHome: j("u")}
	sources := map[string]bool{}

	for _, d := range dirs {
		for _, envAcct := range envAccounts {
			dir := pathutil.Canon(j(d), j("u"))

			got, err := r.Resolve(dir, envAcct)

			goOut := ""
			if err == nil {
				goOut = got.Account + "\t" + got.Source + "\n"
			}

			cmd := exec.CommandContext(t.Context(), bash, "-c", `. "$1"; ca_resolve "$2"`, "_", common, dir)
			cmd.Env = []string{"HOME=" + j("u"), "KLAUDS_HOME=" + j("cfg"), "KLAUDS_ACCOUNT=" + envAcct, "PATH=/usr/bin:/bin"}

			var out bytes.Buffer

			cmd.Stdout = &out
			_ = cmd.Run() // exit 1 = no account, compared as empty output

			if f := strings.SplitN(strings.TrimSpace(goOut), "\t", 2); len(f) == 2 {
				sources[strings.Fields(f[1])[0]+":"+f[0]] = true
			}

			if out.String() != goOut {
				t.Errorf("%s (KLAUDS_ACCOUNT=%q): bash %q, go %q", d, envAcct, out.String(), goOut)
			}
		}
	}

	// Guard against a vacuous pass: every rule must have been exercised.
	for _, want := range []string{"env:forced", "marker:marked", "route:app", "route:client", "route:dev", "route:linked", "route:work"} {
		if !sources[want] {
			t.Errorf("fixture never produced %s (got %v)", want, sources)
		}
	}
}
