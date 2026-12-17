package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/ojson"
)

// nameRe is what setup accepts for a new account name.
var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)

// row is one "<first> <second>" line of the accounts or routes file, as written (dirs not expanded).
type row struct{ first, second string }

func rows(path string) []row {
	b, err := os.ReadFile(path) // #nosec G304 -- klauds' own config file
	if err != nil {
		return nil
	}

	var out []row

	for line := range strings.Lines(string(b)) {
		if f := config.Fields(line); len(f) >= 2 && !strings.HasPrefix(f[0], "#") {
			out = append(out, row{f[0], f[1]})
		}
	}

	return out
}

// loadObject reads a JSON object; anything else (missing, invalid, not an object) is an empty one.
func loadObject(path string) *ojson.Object {
	b, err := os.ReadFile(path) // #nosec G304 -- settings files of the accounts
	if err != nil {
		return ojson.NewObject()
	}

	v, err := ojson.Decode(b)
	if o, ok := v.(*ojson.Object); err == nil && ok {
		return o
	}

	return ojson.NewObject()
}

// statusCommand is settings["statusLine"]["command"], "" when absent.
func statusCommand(settings *ojson.Object) string {
	sl, _ := settings.Get("statusLine")

	o, ok := sl.(*ojson.Object)
	if !ok {
		return ""
	}

	c, _ := o.Get("command")
	s, _ := c.(string)

	return s
}

// identity is who an account's .claude.json says is signed in: email and organization, ok=false without one.
func identity(stateFile string) (email, org string, ok bool) {
	b, err := os.ReadFile(stateFile) // #nosec G304 -- an account's own state file
	if err != nil {
		return "", "", false
	}

	var doc struct {
		OAuthAccount struct {
			Email string `json:"emailAddress"`
			Org   string `json:"organizationName"`
		} `json:"oauthAccount"`
	}

	if json.Unmarshal(b, &doc) != nil || doc.OAuthAccount.Email == "" {
		return "", "", false
	}

	return doc.OAuthAccount.Email, doc.OAuthAccount.Org, true
}

// who is "email · org", "email · personal" or "not signed in".
func who(email, org string, ok bool) string {
	if !ok {
		return "not signed in"
	}

	if org == "" {
		org = "personal"
	}

	return email + " · " + org
}

var (
	nonAlnum      = regexp.MustCompile(`[^a-z0-9]+`)
	mailProviders = []string{"gmail.com", "outlook.com", "hotmail.com", "icloud.com", "yahoo.com"}
)

// suggestName proposes an account name from the organization or the email domain, free of taken names.
func suggestName(org, email string, taken []string) string {
	base := "personal"

	domain := email[strings.LastIndex(email, "@")+1:]

	switch {
	case org != "" && !strings.Contains(strings.ToLower(org), "'s organization"):
		if b, _, _ := strings.Cut(strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(org), "-"), "-"), "-"); b != "" {
			base = b
		}
	case email != "" && !slices.Contains(mailProviders, domain):
		if b, _, _ := strings.Cut(domain, "."); b != "" {
			base = strings.ToLower(b)
		}
	}

	return uniqueName(base, taken)
}

// uniqueName is base cut to 30 characters, else base cut to 28 plus the first free number from 2.
func uniqueName(base string, taken []string) string {
	name := prefix(base, 30)
	for n := 2; slices.Contains(taken, name); n++ {
		name = fmt.Sprintf("%s%d", prefix(base, 28), n)
	}

	return name
}

// prefix is s[:n] in characters.
func prefix(s string, n int) string {
	r := []rune(s)

	return string(r[:min(n, len(r))])
}

// writeJSON writes an object as json.dump(indent=2) plus a newline, atomically.
func writeJSON(write func(string, []byte) error, path string, v *ojson.Object) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	return write(path, ojson.Indent(v))
}
