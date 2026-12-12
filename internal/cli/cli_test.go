package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/version"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := NewRootCmd()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()

	return out.String(), err
}

func TestVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{name: "prints version", args: []string{"version"}, want: version.String() + "\n"},
		{name: "rejects args", args: []string{"version", "extra"}, wantErr: true},
		{name: "unknown command", args: []string{"nope"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := run(t, tt.args...)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}

			if !tt.wantErr && got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}

			if tt.wantErr && strings.Contains(got, "Usage:") {
				t.Errorf("usage printed on error: %q", got)
			}
		})
	}
}
