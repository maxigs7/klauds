// Package account reads who an account is signed in as, from Claude Code's .claude.json (oauthAccount).
package account

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/maxigs7/klauds/internal/config"
)

// Identity is the signed-in user of an account.
type Identity struct {
	Email        string
	HasEmail     bool // emailAddress present, even if empty
	Organization string
	SignedIn     bool
}

// ErrUnreadable means .claude.json exists but cannot be read or parsed.
var ErrUnreadable = errors.New("unreadable .claude.json")

// StateFile is the .claude.json holding oauthAccount: ~/.claude.json for a "default" account (Claude Code keeps it
// next to, not inside, its default dir), else <dir>/.claude.json.
func StateFile(p config.Paths, a config.Account) string {
	if a.IsDefault() {
		return filepath.Join(p.UserHome, ".claude.json")
	}

	return filepath.Join(a.Dir, ".claude.json")
}

// ReadIdentity returns the account's identity; a missing file means not signed in.
func ReadIdentity(p config.Paths, a config.Account) (Identity, error) {
	b, err := os.ReadFile(StateFile(p, a)) // #nosec G304 -- an account's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return Identity{}, nil
	}

	if err != nil {
		return Identity{}, ErrUnreadable
	}

	var doc struct {
		OAuthAccount map[string]any `json:"oauthAccount"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return Identity{}, ErrUnreadable
	}

	if len(doc.OAuthAccount) == 0 {
		return Identity{}, nil
	}

	id := Identity{SignedIn: true}
	if v, ok := doc.OAuthAccount["emailAddress"]; ok {
		id.Email, id.HasEmail = fmt.Sprint(v), true
	}

	id.Organization, _ = doc.OAuthAccount["organizationName"].(string)

	return id, nil
}

// Display is the identity column of `klauds list` / `which`: "email  [org]", "(not signed in)" or "?".
func Display(p config.Paths, a config.Account) string {
	id, err := ReadIdentity(p, a)
	if err != nil {
		return "?"
	}

	if !id.SignedIn {
		return "(not signed in)"
	}

	email, org := id.Email, id.Organization
	if !id.HasEmail {
		email = "(not signed in)"
	}

	if org == "" {
		org = "-"
	}

	return email + "  [" + org + "]"
}
