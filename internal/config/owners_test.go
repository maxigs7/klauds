package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOwners(t *testing.T) {
	t.Parallel()

	p := Paths{Home: filepath.Join(t.TempDir(), "cfg")}

	if got, err := LoadOwners(p); err != nil || got != nil {
		t.Errorf("no file: %v, %v", got, err)
	}

	for _, o := range []Owner{{"u1", "old"}, {"u2", "other"}, {"u1", "older"}} {
		if err := SetOwner(p, o.UUID, o.Name); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := LoadOwners(p); err != nil || !slices.Equal(got, []Owner{{"u1", "older"}, {"u2", "other"}}) {
		t.Errorf("owners = %v, %v", got, err)
	}

	for _, o := range []Owner{{"u3", "two words"}, {"u3", "default"}, {"", "x"}, {"a b", "x"}, {"#u", "x"}} {
		if err := SetOwner(p, o.UUID, o.Name); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}

	if b, err := os.ReadFile(p.Owners()); err != nil || string(b) != OwnersHeader+"u1                                   older\nu2                                   other\n" {
		t.Errorf("file: %v\n%s", err, b)
	}
}
