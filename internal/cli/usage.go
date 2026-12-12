package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

func (a *App) builder(p config.Paths) usage.Builder {
	b := usage.Builder{Paths: p, Now: a.Now, Sessions: a.Sessions}
	if b.Now == nil {
		b.Now = time.Now
	}

	if b.Sessions == nil {
		lister := session.NewLister()
		b.Sessions = func(dir string) int {
			s, _ := lister.Open(dir)

			return len(s)
		}
	}

	return b
}

func newOverviewCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "overview",
		Short: "JSON for the menu bar app: identity, open sessions, routes, plan limits and activity per account",
		Args:  rangeArgs(0, 0, "klauds overview"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			b, err := app.builder(p).Build(accts).JSON()
			if err != nil {
				return err
			}

			_, err = cmd.OutOrStdout().Write(b)

			return err
		},
	}
}

type usageOpts struct {
	accounts      []string
	json, details bool
	watch         int // seconds, 0 = once
}

// parseUsageArgs follows claude_usage.py's argparse: --watch takes an optional number of seconds (default 60).
func parseUsageArgs(args []string) (usageOpts, error) {
	var o usageOpts

	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--json":
			o.json = true
		case a == "--details":
			o.details = true
		case a == "--watch":
			o.watch = 60

			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				n, err := strconv.Atoi(args[i+1])
				if err != nil {
					return o, usageErr("usage: --watch: invalid int value: '%s'", args[i+1])
				}

				o.watch, i = n, i+1
			}
		case strings.HasPrefix(a, "--watch="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--watch="))
			if err != nil {
				return o, usageErr("usage: --watch: invalid int value: '%s'", strings.TrimPrefix(a, "--watch="))
			}

			o.watch = n
		case strings.HasPrefix(a, "-"):
			return o, usageErr("usage: klauds usage [account...] [--watch [s]] [--details] [--json]: unrecognized argument %s", a)
		default:
			o.accounts = append(o.accounts, a)
		}
	}

	return o, nil
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}

	st, err := f.Stat()

	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func newUsageCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:                "usage [account...] [--watch [s]] [--details] [--json]",
		Short:              "Plan limits per account (session / week), time to reset and activity",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if slices.Contains(args, "-h") || slices.Contains(args, "--help") {
				return cmd.Help()
			}

			o, err := parseUsageArgs(args)
			if err != nil {
				return err
			}

			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			st := usage.Style{On: isTerminal(out) && app.Getenv("NO_COLOR") == "" && !o.json}

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()

			for {
				if err := usageOnce(app, p, accts, o, st, out); err != nil {
					return err
				}

				if o.watch == 0 {
					return nil
				}

				select {
				case <-ctx.Done():
					return nil
				case <-time.After(time.Duration(o.watch) * time.Second):
				}
			}
		},
	}
}

func usageOnce(app *App, p config.Paths, accts []config.Account, o usageOpts, st usage.Style, out io.Writer) error {
	data := app.builder(p).Build(accts)

	if len(o.accounts) > 0 {
		var unknown []string

		for _, name := range o.accounts {
			if !slices.ContainsFunc(data.Accounts, func(a usage.AccountState) bool { return a.Name == name }) && !slices.Contains(unknown, name) {
				unknown = append(unknown, name)
			}
		}

		if len(unknown) > 0 {
			sort.Strings(unknown)

			return fmt.Errorf("unknown account(s): %s", strings.Join(unknown, ", "))
		}

		data.Accounts = slices.DeleteFunc(data.Accounts, func(a usage.AccountState) bool { return !slices.Contains(o.accounts, a.Name) })
	}

	if o.json {
		b, err := data.JSON()
		if err == nil {
			_, err = out.Write(b)
		}

		return err
	}

	text := usage.Render(data, st, o.details, p.UserHome)
	if o.watch > 0 {
		text = "\033[H\033[2J" + text + usage.Dim(st, "\n\nrefreshing every "+strconv.Itoa(o.watch)+"s · Ctrl-C to quit")
	}

	_, err := fmt.Fprintln(out, text)

	return err
}

func newRecordUsageCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "record-usage",
		Short: "Status line hook (stdin = its JSON): stores the session's totals and plan limits for overview",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			input, _ := io.ReadAll(cmd.InOrStdin())
			recordUsage(app, input)

			return nil
		},
	}
}

// recordUsage never fails: it runs on every status line render.
func recordUsage(app *App, input []byte) {
	p, err := app.paths()
	if err != nil {
		return
	}

	accts, err := config.LoadAccounts(p)
	if err != nil {
		return
	}

	if a, ok := usage.AccountFor(accts, app.Getenv("CLAUDE_CONFIG_DIR")); ok {
		_ = usage.Record(p, a.Name, input, app.now())
	}
}

func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}

	return time.Now()
}

func newStatuslineCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:                "statusline [-- <command>]",
		Short:              "statusLine command: record-usage, then <command> on the same input (your status line) or a short default line",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			input, _ := io.ReadAll(cmd.InOrStdin())
			recordUsage(app, input)

			if len(args) > 0 && args[0] == "--" {
				args = args[1:]
			}

			if len(args) == 0 {
				if line, ok := usage.StatusLine(input); ok {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), line)

					return err
				}

				return nil
			}

			return runStatusCommand(cmd.Context(), cmd, args, input)
		},
	}
}

// runStatusCommand runs the user's own status line on the same input and returns its exit code.
func runStatusCommand(ctx context.Context, cmd *cobra.Command, args []string, input []byte) error {
	c := exec.CommandContext(ctx, args[0], args[1:]...) // #nosec G204 -- the user's configured status line command
	c.Stdin = strings.NewReader(string(input))
	c.Stdout, c.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()

	err := c.Run()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		return &ExitError{Code: ee.ExitCode()}
	}

	if err != nil {
		return &ExitError{Code: 127, Err: err}
	}

	return nil
}
