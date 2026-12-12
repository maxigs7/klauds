package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/integration"
	"github.com/maxigs7/klauds/internal/route"
)

// integrationEnv is what hosts are wired to. bin/klauds passes CA_ROUTER, CA_ROUTER_ON_PATH and CA_CLAUDE_BIN
// while it still dispatches these commands (it knows which router it installed); without them the router is the
// klauds-route next to this binary, or the same file found on PATH.
func (a *App) integrationEnv(p config.Paths) (integration.Env, string) {
	env := integration.Env{Home: p.UserHome, ConfigHome: p.Home, Getenv: a.Getenv, LookPath: a.lookPath}

	if r := a.Getenv("CA_ROUTER"); r != "" {
		env.Router, env.RouterOnPath = r, a.Getenv("CA_ROUTER_ON_PATH") == "1"

		return env, a.Getenv("CA_CLAUDE_BIN")
	}

	name := "klauds-route"
	if runtime.GOOS == goosWindows {
		name += ".exe"
	}

	env.Router = filepath.Join(filepath.Dir(a.Self), name)
	if p, err := a.lookPath("klauds-route"); err == nil && sameFile(p, env.Router) {
		env.Router, env.RouterOnPath = p, true
	}

	claude, err := route.FindClaude(a.Environ(), a.Self)
	if err != nil {
		claude = ""
	}

	return env, claude
}

// lookPath searches the App's PATH, not the process one, so fixtures control it.
func (a *App) lookPath(name string) (string, error) {
	exts := []string{""}
	if runtime.GOOS == "windows" && filepath.Ext(name) == "" {
		exts = []string{".exe", ".cmd", ".bat", ""}
	}

	for _, dir := range filepath.SplitList(a.Getenv("PATH")) {
		if dir == "" {
			continue
		}

		for _, ext := range exts {
			p := filepath.Join(dir, name+ext)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
				return p, nil
			}
		}
	}

	return "", exec.ErrNotFound
}

func sameFile(a, b string) bool {
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)

	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

type integrateOpts struct {
	hosts               []string
	remove, dry, asJSON bool
}

// parseIntegrateArgs follows argparse's parse_intermixed_args: flags anywhere, every other word a host.
func parseIntegrateArgs(args []string) (integrateOpts, error) {
	var o integrateOpts

	for _, a := range args {
		switch {
		case a == "--remove":
			o.remove = true
		case a == "--dry-run":
			o.dry = true
		case a == "--json":
			o.asJSON = true
		case strings.HasPrefix(a, "-"):
			return o, usageErr("usage: klauds {integrations,integrate,doctor} [hosts ...] [--remove] [--dry-run] [--json]: unrecognized arguments: %s", a)
		default:
			o.hosts = append(o.hosts, a)
		}
	}

	return o, nil
}

func newIntegrationCmd(app *App, name, short string) *cobra.Command {
	return &cobra.Command{
		Use:                name,
		Short:              short,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
				return cmd.Help()
			}

			o, err := parseIntegrateArgs(args)
			if err != nil {
				return err
			}

			p, err := app.paths()
			if err != nil {
				return err
			}

			env, claude := app.integrationEnv(p)
			hosts := integration.All(env)
			out := cmd.OutOrStdout()

			switch name {
			case "integrations":
				return integration.List(out, hosts, o.asJSON)
			case "integrate":
				if len(o.hosts) == 0 {
					return &ExitError{Code: 1, Bare: true, Err: bareError("usage: klauds integrate <host>... [--remove] [--dry-run]  (see `klauds integrations`)")}
				}

				return integration.Integrate(integration.NewCtx(env, out, o.dry, app.now()), hosts, o.hosts, o.remove)
			default:
				n, err := integration.Doctor(out, env, hosts, claude)
				if err == nil && n > 0 {
					return &ExitError{Code: 1}
				}

				return err
			}
		},
	}
}

type bareError string

func (e bareError) Error() string { return string(e) }
