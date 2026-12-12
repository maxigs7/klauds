package route

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
)

// tree builds a canonical temp dir with the given subdirectories and marker files ("path" → account).
func tree(t *testing.T, dirs []string, markers map[string]string) string {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for d, acct := range markers {
		p := filepath.Join(root, filepath.FromSlash(d), config.Marker)
		if err := os.WriteFile(p, []byte(acct), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func TestResolve(t *testing.T) {
	t.Parallel()

	root := tree(t,
		[]string{"DEV/client/app/src", "DEV/clientele", "DEV/personal/marked/deep", "DEV/personal/empty"},
		map[string]string{"DEV/personal/marked": "marked\n", "DEV/personal/empty": "\n"},
	)
	j := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }

	routes := []config.Route{
		{Prefix: "~/DEV", Account: "dev"},
		{Prefix: "~/DEV/client", Account: "client"},
		{Prefix: j("DEV/client/app"), Account: "app"},
		{Prefix: j("DEV/personal"), Account: "personal"},
		{Prefix: "*", Account: "work"},
	}

	tests := []struct {
		name, dir, env, want, source string
	}{
		{"env wins", j("DEV/personal/marked"), "forced", "forced", "env KLAUDS_ACCOUNT"},
		{"marker in dir", j("DEV/personal/marked"), "", "marked", "marker " + j("DEV/personal/marked/"+config.Marker)},
		{"marker in parent", j("DEV/personal/marked/deep"), "", "marked", "marker " + j("DEV/personal/marked/"+config.Marker)},
		{"empty marker ignored", j("DEV/personal/empty"), "", "personal", "route"},
		{"longest prefix", j("DEV/client/app/src"), "", "app", "route"},
		{"tilde prefix", j("DEV/client"), "", "client", "route"},
		{"no partial segment", j("DEV/clientele"), "", "dev", "route"},
		{"fallback", root, "", "work", "route *"},
	}

	r := Resolver{Routes: routes, UserHome: root}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := r.Resolve(tt.dir, tt.env)
			if err != nil {
				t.Fatal(err)
			}

			if got.Account != tt.want || got.Source != tt.source {
				t.Errorf("Resolve(%s) = %+v, want %s via %s", tt.dir, got, tt.want, tt.source)
			}
		})
	}
}

func TestResolveNoRoute(t *testing.T) {
	t.Parallel()

	root := tree(t, []string{"x"}, nil)
	r := Resolver{Routes: []config.Route{{Prefix: filepath.Join(root, "y"), Account: "y"}}, UserHome: root}

	if _, err := r.Resolve(filepath.Join(root, "x"), ""); !errors.Is(err, ErrNoRoute) {
		t.Errorf("err = %v, want ErrNoRoute", err)
	}
}

func TestResolveMarkerDirIgnored(t *testing.T) {
	t.Parallel()

	root := tree(t, []string{"p/" + config.Marker}, nil)
	r := Resolver{Routes: []config.Route{{Prefix: "*", Account: "work"}}, UserHome: root}

	got, err := r.Resolve(filepath.Join(root, "p"), "")
	if err != nil || got.Account != "work" {
		t.Errorf("marker directory should be ignored: %+v, %v", got, err)
	}
}
