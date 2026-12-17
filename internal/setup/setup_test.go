package setup

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/usage"
)

// Expectations from Python 3.9's shlex.split (nil: ValueError).
func TestShlexSplit(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"sh ~/bin/rec.sh --x": {"sh", "~/bin/rec.sh", "--x"},
		"a 'b c' d":           {"a", "b c", "d"},
		`a "b \" c" d`:        {"a", `b " c`, "d"},
		`a\ b`:                {"a b"},
		`"a\$b"`:              {`a\$b`},
		"x 'unterminated":     nil,
		`x "unterminated`:     nil,
		`trail\`:              nil,
		"''":                  {""},
		`a""b`:                {"ab"},
		"  lead  trail  ":     {"lead", "trail"},
		`é "ñ"`:               {"é", "ñ"},
	}

	for in, want := range cases {
		got, err := shlexSplit(in)
		if want == nil {
			if err == nil {
				t.Errorf("%q: got %q, want an error", in, got)
			}

			continue
		}

		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
}

// Expectations from klauds_setup.py's suggest_name.
func TestSuggestName(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", 40)
	cases := []struct {
		org, email string
		taken      []string
		want       string
	}{
		{"Acme Corp", "a@acme.io", nil, "acme"},
		{"ana@x's Organization", "a@Big.Co", nil, "big"},
		{"", "a@gmail.com", []string{"personal", "personal2"}, "personal3"},
		{"!!!", "a@x.io", nil, "personal"},
		{"", "", nil, "personal"},
		{"Ñandú SA", "", nil, "and"},
		{long, "", []string{long[:30]}, long[:28] + "2"},
	}

	for _, c := range cases {
		if got := suggestName(c.org, c.email, c.taken); got != c.want {
			t.Errorf("suggestName(%q, %q, %q) = %q, want %q", c.org, c.email, c.taken, got, c.want)
		}
	}
}

type harness struct {
	home, cfg string
	out       bytes.Buffer
	ran       [][]string
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	root := t.TempDir()
	h := &harness{home: filepath.Join(root, "u"), cfg: filepath.Join(root, "cfg")}

	if err := os.MkdirAll(filepath.Join(h.home, "proj"), 0o750); err != nil {
		t.Fatal(err)
	}

	return h
}

func (h *harness) write(t *testing.T, rel, text string) {
	t.Helper()

	p := filepath.Join(h.home, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) read(t *testing.T, p string) string {
	t.Helper()

	b, err := os.ReadFile(p) // #nosec G304 -- test fixture
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func (h *harness) run(answers string) error {
	return Run(Options{
		Paths: config.Paths{Home: h.cfg, UserHome: h.home},
		Cwd:   h.home, In: strings.NewReader(answers), Out: &h.out,
		Getenv: func(string) string { return "" },
		Klauds: filepath.Join(h.home, ".local", "bin", "klauds"),
		Run: func(args ...string) bool {
			h.ran = append(h.ran, args)

			return true
		},
		Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), GOOS: "linux",
	})
}

// TestInteractive answers every question of a first run: two new accounts, a default route, a folder route
// (after a bad pick), shared settings, the status line, sync and one sign-in.
func TestInteractive(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.write(t, ".klauds/work/.claude.json", `{"oauthAccount": {"emailAddress": "a@work.test"}}`)

	answers := strings.Join([]string{
		"",           // new account name: default "work"
		"",           // its folder: ~/.klauds/work
		"Bad Name",   // rejected
		"client",     // second account
		"proj/../cl", // folder, relative to the working dir
		"",           // no more accounts
		"client",     // default route
		"proj",       // route a folder
		"nobody",     // not an account: asked again
		"work",       // its account
		"missing",    // a folder that doesn't exist
		"n",          // don't add it
		"",           // no more routes
		"",           // create shared settings: yes
		"y",          // add a status line
		"",           // run sync: yes (something changed)
		"no",         // don't sign client in now
	}, "\n") + "\n"

	if err := h.run(answers); err != nil {
		t.Fatalf("%v\n%s", err, h.out.String())
	}

	out := h.out.String()

	sep := filepath.FromSlash // folders are written the way the OS spells them: ~\.klauds\work on Windows
	if got := h.read(t, filepath.Join(h.cfg, "accounts")); !strings.HasSuffix(got, "work         "+sep("~/.klauds/work")+"\nclient       "+sep("~/cl")+"\n") ||
		!strings.HasPrefix(got, config.AccountsHeader) {
		t.Errorf("accounts:\n%s", got)
	}

	if got := h.read(t, filepath.Join(h.cfg, "routes")); got != config.RoutesHeader+"*                        client\n"+sep("~/proj")+"                   work\n" {
		t.Errorf("routes:\n%s", got)
	}

	command := strings.ReplaceAll(sep("~/.local/bin/klauds"), `\`, `\\`) + " statusline"
	if got := h.read(t, filepath.Join(h.cfg, "settings.shared.json")); got != "{\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \""+command+"\"\n  }\n}\n" {
		t.Errorf("settings.shared.json:\n%s", got)
	}

	if want := [][]string{{"init-shared"}, {"sync"}, {"doctor"}}; !slices.EqualFunc(h.ran, want, slices.Equal) {
		t.Errorf("ran %q, want %q", h.ran, want)
	}

	for _, line := range []string{
		"use a new name of lowercase letters, digits, - or _",
		"pick one of: work, client",
		"ok  work: a@work.test · personal",
		"- sign in client: klauds login client",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}

	if !strings.Contains(out, "- "+sep("~/.local/bin")+" is not on your PATH") {
		t.Errorf("output lacks the PATH note:\n%s", out)
	}

	if _, err := os.Stat(filepath.Join(h.home, "cl")); err != nil {
		t.Errorf("client's folder not made: %v", err)
	}
}

// TestAdoptMove takes the ~/.claude login into an account and moves it out; it is then asked to sign in again.
func TestAdoptMove(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.write(t, ".claude.json", `{"oauthAccount": {"emailAddress": "a@acme.test", "organizationName": "Acme"}}`)
	h.write(t, ".claude/settings.json", `{}`)

	answers := strings.Join([]string{"", "", "move", "", "n", "n", "", "yes"}, "\n") + "\n"
	if err := h.run(answers); err != nil {
		t.Fatalf("%v\n%s", err, h.out.String())
	}

	if want := [][]string{{"move", "acme", "~/.klauds/acme"}, {"sync"}, {"login", "acme"}, {"doctor"}}; !slices.EqualFunc(h.ran, want, slices.Equal) {
		t.Errorf("ran %q, want %q\n%s", h.ran, want, h.out.String())
	}
}

func TestEOFStops(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	if err := h.run("work\n"); !errors.Is(err, ErrStopped) {
		t.Fatalf("got %v, want ErrStopped\n%s", err, h.out.String())
	}
}

func TestPastLogins(t *testing.T) {
	t.Parallel()

	for _, auto := range []bool{false, true} {
		h := newHarness(t)
		s := &Setup{
			o: Options{
				Paths: config.Paths{Home: h.cfg, UserHome: h.home}, Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
				Unknown: func() []usage.UnknownOwner {
					return []usage.UnknownOwner{{UUID: "uuid-of-old", Sessions: 2}, {UUID: "uuid-of-who", Sessions: 1}}
				},
			},
			ui: &ui{in: bufio.NewReader(strings.NewReader("two words\nold\n\n")), out: &h.out, auto: auto},
		}

		if err := config.AddAccount(s.o.Paths, "work", "~/w"); err != nil {
			t.Fatal(err)
		}

		if err := s.owners(); err != nil {
			t.Fatalf("%v\n%s", err, h.out.String())
		}

		got, err := config.LoadOwners(s.o.Paths)
		if err != nil {
			t.Fatal(err)
		}

		if auto {
			if got != nil || len(s.later) == 0 {
				t.Errorf("--yes: owners %v, later %q", got, s.later)
			}

			continue
		}

		if !slices.Equal(got, []config.Owner{{UUID: "uuid-of-old", Name: "old"}}) {
			t.Errorf("owners = %v\n%s", got, h.out.String())
		}
	}
}
