// Package cli builds the klauds command tree.
package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// NewRootCmd returns a fresh command tree bound to app; tests build one per case.
func NewRootCmd(app *App) *cobra.Command {
	root := &cobra.Command{
		Use:           "klauds",
		Short:         "Run several Claude Code accounts side by side, picked by folder",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return &ExitError{Code: 2, Err: err} })

	root.AddCommand(
		newVersionCmd(),
		newListCmd(app),
		newWhichCmd(app),
		newRunCmd(app),
		newAuthCmd(app, "login", "Sign in an account (claude auth login)"),
		newAuthCmd(app, "logout", "Sign out an account"),
		newAuthCmd(app, "status", "claude auth status for an account"),
		newAddCmd(app),
		newDefaultCmd(app),
		newPinCmd(app),
		newUnpinCmd(app),
		newRouteCmd(app),
		newOwnersCmd(app),
		newOverviewCmd(app),
		newUsageCmd(app),
		newRecordUsageCmd(app),
		newStatuslineCmd(app),
		newIntegrationCmd(app, "integrations", "Hosts that launch claude (shells, editors), whether each routes through klauds-route"),
		newIntegrationCmd(app, "integrate", "Wire a host to klauds-route (or unwire it with --remove)"),
		newIntegrationCmd(app, "doctor", "Check the router and every host in use"),
		newSetupCmd(app),
		newUpdateCmd(app),
		newSyncCmd(app, "sync", "Share the hub's skills, CLAUDE.md, settings and MCP servers with every account"),
		newSyncCmd(app, "init-shared", "Seed settings.shared.json with what all accounts agree on"),
		newSyncCmd(app, "share-history", "Move an account's history into the hub and link it (resume across accounts)"),
		newSyncCmd(app, "import-history", "Copy the history of an old config dir into the hub"),
		newSyncCmd(app, "move", "Move an account's config dir (or give the default account a dir of its own)"),
		newSyncCmd(app, "remove", "Unregister an account: routes, login, dir and state into backups/"),
	)

	return root
}

// Execute runs the tree on args (without the program name), mapping the bash CLI's spellings and cobra's usage
// errors to exit code 2.
func Execute(app *App, args []string) error { return execute(NewRootCmd(app), args) }

func execute(root *cobra.Command, args []string) error {
	if len(args) > 0 && (args[0] == "-v" || args[0] == "--version") {
		args = append([]string{"version"}, args[1:]...)
	}

	root.SetArgs(args)

	err := root.Execute()
	if err != nil && strings.HasPrefix(err.Error(), "unknown command") {
		return &ExitError{Code: 2, Err: err}
	}

	return err
}

// exactArgs and rangeArgs are cobra's validators returning usage errors (exit 2).
func rangeArgs(minN, maxN int, usage string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) < minN || len(args) > maxN {
			return usageErr("usage: %s", usage)
		}

		return nil
	}
}
