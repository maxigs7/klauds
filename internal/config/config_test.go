package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestFields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   \t ", nil},
		{"work   ~/.klauds/work", []string{"work", "~/.klauds/work"}},
		{"a b c d", []string{"a", "b", "c", "d"}},
		{"  lead\ttab \r", []string{"lead", "tab"}},
		{`"C:\Users\Ana Ruiz\DEV" work`, []string{`C:\Users\Ana Ruiz\DEV`, "work"}},
		{`"" x`, []string{"", "x"}},
		{`un"quoted mid"dle x`, []string{"unquoted middle", "x"}},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			if got := Fields(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Fields(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseAccounts(t *testing.T) {
	t.Parallel()

	home := filepath.FromSlash("/home/ana")
	in := `# <account> <config dir>
work        ~/.klauds/work
personal    default   trailing ignored

  # indented comment
lonely
client      /abs/client
`

	got, err := ParseAccounts(strings.NewReader(in), home)
	if err != nil {
		t.Fatal(err)
	}

	want := []Account{
		{Name: "work", Dir: filepath.Join(home, ".klauds", "work")},
		{Name: "personal", Dir: DefaultDir},
		{Name: "client", Dir: "/abs/client"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseAccounts = %+v, want %+v", got, want)
	}

	if !got[1].IsDefault() || got[0].IsDefault() {
		t.Errorf("IsDefault wrong: %+v", got)
	}

	if a, ok := FindAccount(got, "client"); !ok || a.Dir != "/abs/client" {
		t.Errorf("FindAccount(client) = %+v, %v", a, ok)
	}

	if _, ok := FindAccount(got, "nope"); ok {
		t.Error("FindAccount(nope) found something")
	}
}

func TestParseRoutes(t *testing.T) {
	t.Parallel()

	home := filepath.FromSlash("/home/ana")
	in := "~/DEV/client   client\n*  work\n#~/x y\n/abs personal\n"

	got, err := ParseRoutes(strings.NewReader(in), home)
	if err != nil {
		t.Fatal(err)
	}

	want := []Route{
		{Prefix: filepath.Join(home, "DEV", "client"), Account: "client"},
		{Prefix: "*", Account: "work"},
		{Prefix: "/abs", Account: "personal"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseRoutes = %+v, want %+v", got, want)
	}

	if !got[1].IsFallback() || got[0].IsFallback() {
		t.Errorf("IsFallback wrong: %+v", got)
	}
}

func TestPathsFromEnv(t *testing.T) {
	t.Parallel()

	homeVar := "HOME"
	if runtime.GOOS == "windows" {
		homeVar = "USERPROFILE"
	}

	user := filepath.FromSlash("/u/ana")
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	p, err := PathsFromEnv(env(map[string]string{homeVar: user, "KLAUDS_HOME": "~/kh"}))
	if err != nil || p.Home != filepath.Join(user, "kh") || p.UserHome != user {
		t.Fatalf("KLAUDS_HOME: %+v, %v", p, err)
	}

	if p.Accounts() != filepath.Join(user, "kh", "accounts") || p.Routes() != filepath.Join(user, "kh", "routes") {
		t.Errorf("file paths: %s %s", p.Accounts(), p.Routes())
	}

	p, _ = PathsFromEnv(env(map[string]string{homeVar: user}))

	want := filepath.Join(user, ".config", "klauds")
	if runtime.GOOS == "windows" {
		want = filepath.Join(user, "AppData", "Roaming", "klauds")
	}

	if p.Home != want {
		t.Errorf("default home = %q, want %q", p.Home, want)
	}

	if _, err := PathsFromEnv(env(nil)); err == nil {
		t.Error("no home: want error")
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()

	p := Paths{Home: t.TempDir(), UserHome: "/h"}

	if _, err := LoadAccounts(p); !errors.Is(err, ErrNoAccounts) {
		t.Errorf("LoadAccounts without file: %v", err)
	}

	if r, err := LoadRoutes(p); err != nil || r != nil {
		t.Errorf("LoadRoutes without file: %v, %v", r, err)
	}

	write(t, p.Accounts(), "a default\n")
	write(t, p.Routes(), "* a\n")

	if a, err := LoadAccounts(p); err != nil || len(a) != 1 {
		t.Errorf("LoadAccounts: %v, %v", a, err)
	}

	if r, err := LoadRoutes(p); err != nil || len(r) != 1 {
		t.Errorf("LoadRoutes: %v, %v", r, err)
	}
}

func TestReadMarker(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	tests := []struct{ name, content, want string }{
		{"name", "client\n", "client"},
		{"extra fields and lines", "  client  # note\nother\n", "client"},
		{"no newline", "solo", "solo"},
		{"empty", "", ""},
		{"blank first line", "\nclient\n", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(dir, strings.ReplaceAll(tt.name, " ", "_"))
			write(t, path, tt.content)

			got, err := ReadMarker(path)
			if err != nil || got != tt.want {
				t.Errorf("ReadMarker = %q, %v; want %q", got, err, tt.want)
			}
		})
	}

	if _, err := ReadMarker(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing marker: %v", err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigDir(t *testing.T) {
	t.Parallel()

	p := Paths{Home: "/cfg", UserHome: filepath.FromSlash("/u/ana")}
	hub := filepath.Join(p.UserHome, ".claude")

	if p.Hub() != hub {
		t.Errorf("Hub = %q", p.Hub())
	}

	if got := p.ConfigDir(Account{Name: "me", Dir: DefaultDir}); got != hub {
		t.Errorf("default account dir = %q, want hub", got)
	}

	if got := p.ConfigDir(Account{Name: "w", Dir: "/x/w"}); got != "/x/w" {
		t.Errorf("account dir = %q", got)
	}
}
