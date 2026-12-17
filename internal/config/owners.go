package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OwnersHeader starts a new owners file.
const OwnersHeader = `# <Anthropic account uuid>             <name>
# Names the logins that ran sessions in the shared history but belong to no account in ` + "`accounts`" + `, e.g. one
# removed since. The name of an account gives it those sessions. Edit with ` + "`klauds owners`" + ` or by hand.
`

// Owner is one line of the owners file: an Anthropic account and the name its sessions go by.
type Owner struct {
	UUID string
	Name string
}

// Owners is the owners file.
func (p Paths) Owners() string { return filepath.Join(p.Home, "owners") }

// LoadOwners parses the owners file; no file means no owners.
func LoadOwners(p Paths) ([]Owner, error) {
	f, err := os.Open(p.Owners())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	var out []Owner

	err = eachLine(f, func(f []string) {
		if len(f) >= 2 {
			out = append(out, Owner{UUID: f[0], Name: f[1]})
		}
	})

	return out, err
}

// SetOwner names uuid in the owners file, replacing the name it had.
func SetOwner(p Paths, uuid, name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}

	if len(Fields(uuid)) != 1 || strings.HasPrefix(uuid, "#") {
		return fmt.Errorf("invalid account uuid %q", uuid)
	}

	if err := os.MkdirAll(p.Home, 0o700); err != nil {
		return err
	}

	line := fmt.Sprintf("%-36s %s", uuid, name)

	b, err := os.ReadFile(p.Owners())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i, l := range lines {
		if f := Fields(l); len(f) > 0 && f[0] == uuid {
			lines[i] = line

			return writeAtomic(p.Owners(), []byte(strings.Join(lines, "\n")+"\n"))
		}
	}

	return appendLine(p.Owners(), line, OwnersHeader)
}
