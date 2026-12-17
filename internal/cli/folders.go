package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/core"
)

func newUnpinCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "unpin [path]",
		Short: "Remove the " + config.Marker + " marker of a folder (default: cwd)",
		Args:  rangeArgs(0, 1, "klauds unpin [path]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := app.accounts()
			if err != nil {
				return err
			}

			un, err := app.core().Unpin(p, pathArg(args))
			if err != nil {
				return err
			}

			text := "unpinned " + un.Dir
			if un.Account != "" {
				text += " (was " + un.Account + ")"
			}

			now, err := runsAs(app, p, un.Dir)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintln(cmd.OutOrStdout(), text+"\n"+now)

			return err
		},
	}
}

func newRouteCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "route",
		Short: "Send a folder and everything below it to an account: add, remove or list",
		Args: func(_ *cobra.Command, _ []string) error {
			return usageErr("usage: klauds route add|remove|list")
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.AddCommand(newRouteAddCmd(app), newRouteRemoveCmd(app), newRouteListCmd(app))

	return cmd
}

func newRouteAddCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "add <account> [path]",
		Short: "Route a folder (default: cwd), replacing the route it has",
		Args:  rangeArgs(0, 2, "klauds route add <account> [path]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			acct, err := needAccount(p, accts, args)
			if err != nil {
				return err
			}

			dir, err := app.core().AddRoute(p, acct, pathArg(args[1:]))
			if err != nil {
				return err
			}

			text := fmt.Sprintf("routed %s -> %s\n", dir, acct.Name)
			if _, err := os.Stat(dir); err != nil {
				text += "note: the folder does not exist yet\n"
			}

			res, err := app.core().Which(p, dir)
			if err != nil {
				return err
			}

			if res.Account != acct.Name {
				text += fmt.Sprintf("note: it still runs as %s (%s)\n", res.Account, res.Source)
			}

			_, err = fmt.Fprint(cmd.OutOrStdout(), text)

			return err
		},
	}
}

func newRouteRemoveCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "remove [path]",
		Aliases: []string{"rm"},
		Short:   "Drop the route of a folder (default: cwd)",
		Args:    rangeArgs(0, 1, "klauds route remove [path]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, _, err := app.accounts()
			if err != nil {
				return err
			}

			dir, err := app.core().RemoveRoute(p, pathArg(args))
			if err != nil {
				return err
			}

			now, err := runsAs(app, p, dir)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "removed the route of %s\n%s\n", dir, now)

			return err
		},
	}
}

func newRouteListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "Routes, and the pinned folders klauds knows about",
		Args:    rangeArgs(0, 0, "klauds route list"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			folders, err := app.core().Folders()
			if err != nil {
				return err
			}

			_, err = fmt.Fprint(cmd.OutOrStdout(), listFolders(p, accts, folders))

			return err
		},
	}
}

func listFolders(p config.Paths, accts []config.Account, folders core.Folders) string {
	var out strings.Builder

	row := func(kind, dir, account string) {
		fmt.Fprintf(&out, "%-5s  %-40s  %s", kind, dir, account)

		if _, ok := config.FindAccount(accts, account); !ok {
			out.WriteString("  (unknown account)")
		}

		out.WriteString("\n")
	}

	for _, r := range folders.Routes {
		row("route", core.Tilde(p, r.Prefix), r.Account)
	}

	for _, pin := range folders.Pins {
		row("pin", core.Tilde(p, pin.Dir), pin.Account)
	}

	if out.Len() == 0 {
		return "no routes or pins (klauds route add <account> [path])\n"
	}

	return out.String()
}

// runsAs says which account a folder has once a pin or a route of it is gone.
func runsAs(app *App, p config.Paths, dir string) (string, error) {
	res, err := app.core().Which(p, dir)
	if err != nil {
		return "", err
	}

	if res.Account == "" {
		return "no account for it now (klauds default <account>)", nil
	}

	return fmt.Sprintf("now runs as %s (%s)", res.Account, res.Source), nil
}

func pathArg(args []string) string {
	if len(args) == 0 {
		return "."
	}

	return args[0]
}
