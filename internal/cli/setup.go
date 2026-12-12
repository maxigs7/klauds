package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/integration"
	"github.com/maxigs7/klauds/internal/setup"
)

const (
	setupUsage = "usage: klauds setup [-h] [--yes]\n"
	setupHelp  = setupUsage + `
optional arguments:
  -h, --help  show this help message and exit
  --yes       take every default without asking (no sign-in)
`
)

// parseSetupArgs follows klauds_setup.py's argparse: --yes (or a prefix of it), -h / --help.
func parseSetupArgs(args []string) (yes, help bool, err error) {
	var extras []string

	for i, a := range args {
		switch {
		case a == "--": // Python 3.9's argparse reports "--" with what follows
			extras = append(extras, args[i:]...)
		case a == "-h" || abbrevOf(a, "--help"):
			help = true
		case abbrevOf(a, "--yes"):
			yes = true
		default:
			extras = append(extras, a)
		}

		if a == "--" {
			break
		}
	}

	if len(extras) > 0 && !help {
		return false, false, &ExitError{Code: 2, Bare: true, Err: bareError(setupUsage + "klauds setup: error: unrecognized arguments: " + strings.Join(extras, " "))}
	}

	return yes, help, nil
}

// abbrevOf reports whether arg is the long option full or an unambiguous prefix of it, as argparse allows.
func abbrevOf(arg, full string) bool { return len(arg) > 2 && strings.HasPrefix(full, arg) }

func newSetupCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:                "setup",
		Short:              "Interactive first run (re-runnable): accounts, routes, hosts, shared settings, usage tracking, sign-in",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			yes, help, err := parseSetupArgs(args)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if help {
				_, _ = fmt.Fprint(out, setupHelp)

				return nil
			}

			if !yes && !isTerminalFile(cmd.InOrStdin()) {
				return &ExitError{Code: 1, Bare: true, Err: bareError("klauds setup asks questions: run it in a terminal (or with --yes)")}
			}

			p, err := app.paths()
			if err != nil {
				return err
			}

			wd, err := app.cwd()
			if err != nil {
				return err
			}

			env, _ := app.integrationEnv(p)

			stopOnInterrupt(out)

			err = setup.Run(setup.Options{
				Paths: p, Cwd: wd, In: cmd.InOrStdin(), Out: out, Auto: yes,
				Color: isTerminal(out) && app.Getenv("NO_COLOR") == "", Getenv: app.Getenv,
				HostEnv: env, Hosts: integration.All(env), Klauds: app.statusKlauds(),
				Run: func(args ...string) bool { return app.runKlauds(cmd.Context(), args...) },
				Now: app.now(), GOOS: runtime.GOOS,
			})
			if errors.Is(err, setup.ErrStopped) {
				_, _ = fmt.Fprintln(out, "\n"+err.Error())

				return &ExitError{Code: 130}
			}

			return err
		},
	}
}

// stopOnInterrupt ends setup on Ctrl+C the way the Python one did: a note on how to resume, exit 130.
func stopOnInterrupt(out interface{ Write([]byte) (int, error) }) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)

	go func() {
		<-sig

		_, _ = fmt.Fprintln(out, "\n"+setup.ErrStopped.Error())

		os.Exit(130)
	}()
}

func isTerminalFile(r any) bool {
	f, ok := r.(*os.File)

	return ok && isTTY(f)
}

// klaudsBin is the klauds setup runs for its steps: bin/klauds while it dispatches (KLAUDS_BIN), else this binary.
func (a *App) klaudsBin() string {
	if k := a.Getenv("KLAUDS_BIN"); k != "" {
		return k
	}

	return a.Self
}

// statusKlauds is the klauds a status line should call: the one on PATH, else this one.
func (a *App) statusKlauds() string {
	if p, err := a.lookPath("klauds"); err == nil {
		return p
	}

	return a.klaudsBin()
}

// runKlauds runs `klauds <args>` in the terminal (login opens the browser, sync prints its steps).
func (a *App) runKlauds(ctx context.Context, args ...string) bool {
	cmd := exec.CommandContext(ctx, a.klaudsBin(), args...) // #nosec G204 -- klauds itself with fixed subcommands
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = a.Environ()

	return cmd.Run() == nil
}
