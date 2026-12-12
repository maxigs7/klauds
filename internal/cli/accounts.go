package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/account"
	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/route"
)

func newListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "Accounts, config dirs and signed-in identity",
		Args:    rangeArgs(0, 0, "klauds list"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			here := ""

			if wd, err := app.cwd(); err == nil {
				routes, _ := config.LoadRoutes(p)
				if res, err := (route.Resolver{Routes: routes, UserHome: p.UserHome}).Resolve(wd, app.Getenv("KLAUDS_ACCOUNT")); err == nil {
					here = res.Account
				}
			}

			for _, a := range accts {
				mark := " "
				if a.Name == here {
					mark = "*"
				}

				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %-12s %-28s %s\n", mark, a.Name, dirDisplay(p, a), account.Display(p, a)); err != nil {
					return err
				}
			}

			return nil
		},
	}
}

func newWhichCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "which [path]",
		Short: "Account that applies to path (default: cwd)",
		Args:  rangeArgs(0, 1, "klauds which [path]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			target := "."
			if len(args) == 1 {
				target = args[0]
			}

			if target, err = app.canon(p, target); err != nil {
				return err
			}

			if app.Getenv("KLAUDS_ACCOUNT") == "" && app.Getenv("CLAUDE_CONFIG_DIR") != "" {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "explicit CLAUDE_CONFIG_DIR=%s (routing bypassed in this shell)\n", app.Getenv("CLAUDE_CONFIG_DIR"))

				return err
			}

			routes, err := config.LoadRoutes(p)
			if err != nil {
				return err
			}

			res, err := route.Resolver{Routes: routes, UserHome: p.UserHome}.Resolve(target, app.Getenv("KLAUDS_ACCOUNT"))
			if err != nil {
				return fmt.Errorf("no account for %s", target)
			}

			dir, ident := "", "?"
			if a, ok := config.FindAccount(accts, res.Account); ok {
				dir, ident = dirDisplay(p, a), account.Display(p, a)
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\t(%s)\t%s\t%s\n", res.Account, res.Source, dir, ident)

			return err
		},
	}
}

// runClaude is `klauds run` and the auth commands: account env, real claude, exec.
func runClaude(app *App, acct config.Account, args []string) error {
	env, err := route.AccountEnv(app.Environ(), acct)
	if err != nil {
		return err
	}

	bin, err := route.FindClaude(env, app.Self)
	if err != nil {
		return errors.New("claude binary not found on PATH")
	}

	if code := app.Exec(bin, args, env); code != 0 {
		return &ExitError{Code: code}
	}

	return nil
}

func newRunCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:                "run <account> [args...]",
		Short:              "Run claude under an account (ignores routing)",
		DisableFlagParsing: true, // everything after the account goes to claude
		RunE: func(_ *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			acct, err := needAccount(p, accts, args)
			if err != nil {
				return err
			}

			return runClaude(app, acct, args[1:])
		},
	}
}

func newAuthCmd(app *App, name, short string) *cobra.Command {
	return &cobra.Command{
		Use:                name + " <account> [args...]",
		Short:              short,
		DisableFlagParsing: true,
		RunE: func(_ *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			acct, err := needAccount(p, accts, args)
			if err != nil {
				return err
			}

			return runClaude(app, acct, append([]string{"auth", name}, args[1:]...))
		},
	}
}

func newAddCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "add <account> [dir]",
		Short: "Register an account (dir default: ~/.klauds/<account>)",
		Args:  rangeArgs(1, 2, "klauds add <account> [dir]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := app.paths()
			if err != nil {
				return err
			}

			name := args[0]
			if err := config.ValidateName(name); err != nil {
				return err
			}

			accts, err := config.LoadAccounts(p)
			if err != nil && !errors.Is(err, config.ErrNoAccounts) {
				return err
			}

			if _, ok := config.FindAccount(accts, name); ok {
				return fmt.Errorf("account '%s' already exists", name)
			}

			dir := "~/.klauds/" + name
			if len(args) == 2 {
				dir = args[1]
			}

			if err := config.AddAccount(p, name, dir); err != nil {
				return err
			}

			if dir != config.DefaultDir {
				if err := os.MkdirAll(config.ExpandDir(dir, p.UserHome), 0o700); err != nil {
					return err
				}
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "added %s -> %s\nnext: klauds sync %s && klauds login %s\n", name, dir, name, name)

			return err
		},
	}
}

func newDefaultCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "default [account]",
		Short: "Account for every other folder (the * route): show it, or set it",
		Args:  rangeArgs(0, 1, "klauds default [account]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			if len(args) == 0 {
				cur, err := config.DefaultRoute(p)
				if err != nil {
					return err
				}

				if cur == "" {
					return fmt.Errorf("no * route in %s (klauds default <account>)", p.Routes())
				}

				_, err = fmt.Fprintln(cmd.OutOrStdout(), cur)

				return err
			}

			acct, err := needAccount(p, accts, args)
			if err != nil {
				return err
			}

			if err := config.SetDefaultRoute(p, acct.Name); err != nil {
				return err
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "every other folder (*) -> %s\n", acct.Name)

			return err
		},
	}
}

func newPinCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "pin <account> [path]",
		Short: "Write a " + config.Marker + " marker (default: cwd)",
		Args:  rangeArgs(0, 2, "klauds pin <account> [path]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			acct, err := needAccount(p, accts, args)
			if err != nil {
				return err
			}

			target := "."
			if len(args) == 2 {
				target = args[1]
			}

			if target, err = app.canon(p, target); err != nil {
				return err
			}

			if st, err := os.Stat(target); err != nil || !st.IsDir() {
				return fmt.Errorf("not a directory: %s", target)
			}

			marker := filepath.Join(target, config.Marker)
			if err := os.WriteFile(marker, []byte(acct.Name+"\n"), 0o644); err != nil { // #nosec G306 -- a project file, like any other in the repo
				return err
			}

			out := cmd.OutOrStdout()
			if _, err := fmt.Fprintf(out, "pinned %s -> %s\n", target, acct.Name); err != nil {
				return err
			}

			if inGitUnignored(cmd, target) {
				_, err = fmt.Fprintf(out, "note: %s is not git-ignored here; add it to your global gitignore\n", config.Marker)
			}

			return err
		},
	}
}

// inGitUnignored reports whether target is in a git work tree that does not ignore the marker.
func inGitUnignored(cmd *cobra.Command, target string) bool {
	git, err := exec.LookPath("git")
	if err != nil {
		return false
	}

	if exec.CommandContext(cmd.Context(), git, "-C", target, "rev-parse", "--is-inside-work-tree").Run() != nil { // #nosec G204 -- fixed argv
		return false
	}

	return exec.CommandContext(cmd.Context(), git, "-C", target, "check-ignore", "-q", config.Marker).Run() != nil // #nosec G204 -- fixed argv
}
