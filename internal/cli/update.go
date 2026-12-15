package cli

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/selfupdate"
	"github.com/maxigs7/klauds/internal/version"
)

const goosWindows = "windows"

func newUpdateCmd(app *App) *cobra.Command {
	var check bool

	cmd := &cobra.Command{
		Use:   "update [--check]",
		Short: "Install the latest release (and update the Klauds app with it); --check only reports",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			managed, err := app.managedDir()
			if err != nil {
				return err
			}

			code, err := selfupdate.Update(cmd.Context(), selfupdate.Options{
				Self: app.Self, Managed: managed, Repo: app.getenvOr("KLAUDS_REPO", "maxigs7/klauds"),
				APIBase: app.getenvOr("KLAUDS_API_URL", "https://api.github.com"), BaseURL: app.Getenv("KLAUDS_BASE_URL"),
				// KLAUDS_DESKTOP is what the app of the 1.0.0 alphas sends.
				Current: version.Version, App: app.getenvOr("KLAUDS_APP", app.Getenv("KLAUDS_DESKTOP")),
				UserHome: app.userHome(), GOOS: runtime.GOOS,
				Check: check, Client: http.DefaultClient, Out: cmd.OutOrStdout(), Err: cmd.ErrOrStderr(),
				Environ: app.Environ(), Run: runInstaller,
			})

			switch {
			case err != nil:
				return &ExitError{Code: code, Err: err}
			case code != 0:
				return &ExitError{Code: code}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&check, "check", false, "only report what is out of date")

	return cmd
}

func (a *App) getenvOr(key, def string) string {
	if v := a.Getenv(key); v != "" {
		return v
	}

	return def
}

func (a *App) userHome() string {
	if runtime.GOOS == goosWindows {
		return a.Getenv("USERPROFILE")
	}

	return a.Getenv("HOME")
}

// managedDir is where the installers put klauds: KLAUDS_INSTALL_DIR, else per OS (the macOS one is also the menu
// bar app's).
func (a *App) managedDir() (string, error) {
	if d := a.Getenv("KLAUDS_INSTALL_DIR"); d != "" {
		return d, nil
	}

	home := a.userHome()

	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Klauds", "klauds"), nil
	case goosWindows:
		local := a.Getenv("LOCALAPPDATA")
		if local == "" {
			return "", errors.New("LOCALAPPDATA is not set")
		}

		return filepath.Join(local, "Klauds"), nil
	default:
		data := a.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}

		return filepath.Join(data, "klauds"), nil
	}
}

// runInstaller runs the release's installer in this terminal: bash on macOS / Linux, Windows PowerShell on Windows.
func runInstaller(ctx context.Context, script string, env []string) (int, error) {
	name, args := "/bin/bash", []string{script}
	if runtime.GOOS == goosWindows {
		name, args = "powershell.exe", []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script}
	}

	if runtime.GOOS == goosWindows {
		// PowerShell 7's PSModulePath breaks Windows PowerShell's own modules; unset, it uses its defaults.
		env = slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			return strings.HasPrefix(strings.ToUpper(kv), "PSMODULEPATH=")
		})
	}

	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- the release's installer, checked against SHA256SUMS
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdin, os.Stdout, os.Stderr, env

	err := cmd.Run()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return ee.ExitCode(), nil
	}

	if err != nil {
		return 1, err
	}

	return 0, nil
}
