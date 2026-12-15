package cli

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
)

// syncUsage is the usage block claude_sync.py's argparse prints above an error.
const syncUsage = `usage: klauds [-h] [--dry-run] [--force] [--route-to ROUTE_TO] [--keep-dir]
              {sync,init-shared,share-history,move,import-history,remove}
              [account] [target]
`

type syncOpts struct {
	account, target  string
	dry, force, keep bool
	routeTo          string
	hasRouteTo       bool
	positionals      int
}

var syncFlags = []string{"--help", "--dry-run", "--force", "--route-to", "--keep-dir"}

// parseSyncArgs follows claude_sync.py's argparse (parse_intermixed_args): two optional positionals (account,
// target), long options by unique prefix, --route-to taking a value. Options only other commands use are
// accepted and ignored, as there.
func parseSyncArgs(args []string) (syncOpts, bool, error) {
	var (
		o      syncOpts
		extras []string
		help   bool
	)

	for i := 0; i < len(args); i++ {
		a := args[i]

		if a == "--" {
			for _, p := range args[i+1:] {
				extras = o.positional(p, extras)
			}

			break
		}

		if a == "-h" {
			help = true

			continue
		}

		if !strings.HasPrefix(a, "-") || a == "-" {
			extras = o.positional(a, extras)

			continue
		}

		next, known, err := o.option(args, i, &help)
		if err != nil {
			return o, false, err
		}

		if !known {
			extras = append(extras, a)
		}

		i = next
	}

	if len(extras) > 0 && !help {
		return o, false, syncUsageErr("unrecognized arguments: " + strings.Join(extras, " "))
	}

	return o, help, nil
}

// option applies the option at args[i] and returns the index of the last argument it used; known is false for an
// option argparse does not have.
func (o *syncOpts) option(args []string, i int, help *bool) (last int, known bool, err error) {
	name, value, hasValue := strings.Cut(args[i], "=")

	flag := matchFlag(name)
	if flag == "" {
		return i, false, nil
	}

	if flag == "--route-to" {
		if hasValue {
			o.routeTo, o.hasRouteTo = value, true

			return i, true, nil
		}

		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
			return i, true, syncUsageErr("argument --route-to: expected one argument")
		}

		o.routeTo, o.hasRouteTo = args[i+1], true

		return i + 1, true, nil
	}

	if hasValue {
		return i, true, syncUsageErr("argument " + flag + ": ignored explicit argument '" + value + "'")
	}

	o.set(flag, help)

	return i, true, nil
}

func (o *syncOpts) positional(a string, extras []string) []string {
	o.positionals++

	switch o.positionals {
	case 1:
		o.account = a
	case 2:
		o.target = a
	default:
		return append(extras, a)
	}

	return extras
}

func (o *syncOpts) set(flag string, help *bool) {
	switch flag {
	case "--dry-run":
		o.dry = true
	case "--force":
		o.force = true
	case "--keep-dir":
		o.keep = true
	case "--help":
		*help = true
	}
}

// matchFlag resolves a long option the way argparse does: exactly, or by a prefix only one option has.
func matchFlag(name string) string {
	if !strings.HasPrefix(name, "--") {
		return ""
	}

	if slices.Contains(syncFlags, name) {
		return name
	}

	var found []string

	for _, f := range syncFlags {
		if strings.HasPrefix(f, name) {
			found = append(found, f)
		}
	}

	if len(found) == 1 {
		return found[0]
	}

	return ""
}

func syncUsageErr(msg string) error {
	return &ExitError{Code: 2, Bare: true, Err: bareError(syncUsage + "klauds: error: " + msg)}
}

// syncUsages are claude_sync.py's messages for a missing positional.
var syncUsages = map[string]string{
	"import-history": "usage: klauds import-history <old config dir> [--dry-run]",
	"move":           "usage: klauds move <account> <new dir> [--dry-run]",
	"remove":         "usage: klauds remove <account> [--route-to <account>] [--keep-dir] [--dry-run]",
	"share-history":  "usage: klauds share-history <account>",
}

func newSyncCmd(app *App, name, short string) *cobra.Command {
	return &cobra.Command{
		Use:                name,
		Short:              short,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			o, help, err := parseSyncArgs(args)
			if err != nil || help {
				if help {
					return cmd.Help()
				}

				return err
			}

			err = app.runSync(cmd, p, accts, name, o)

			if r, ok := errors.AsType[hubsync.RefusalError](err); ok {
				return &ExitError{Code: 1, Bare: true, Err: r}
			}

			return err
		},
	}
}

// runSync is claude_sync.py's main once arguments are parsed.
func (a *App) runSync(cmd *cobra.Command, p config.Paths, accts []config.Account, name string, o syncOpts) error {
	s, accounts, err := a.core().Hubsync(p, accts, cmd.OutOrStdout(), o.dry)
	if err != nil {
		return err
	}

	if err := checkSyncArgs(name, accounts, o); err != nil {
		return err
	}

	switch name {
	case "import-history":
		dir, err := a.absDir(p, o.account)
		if err != nil {
			return err
		}

		return s.ImportHistory(dir)
	case "sync":
		return s.Sync(cmd.Context(), accounts, o.account)
	case "init-shared":
		return s.InitShared(accounts, o.force)
	}

	switch name {
	case "move":
		dir, err := a.absDir(p, o.target)
		if err != nil {
			return err
		}

		return s.Move(accounts, o.account, dir)
	case "remove":
		return s.Remove(cmd.Context(), accounts, o.account, hubsync.RemoveOptions{RouteTo: o.routeTo, HasRouteTo: o.hasRouteTo, KeepDir: o.keep})
	default:
		return s.ShareHistory(accounts, o.account)
	}
}

// checkSyncArgs is main's checks, in its order: the import-history dir, a known account, the positionals each
// command needs.
func checkSyncArgs(name string, accounts []hubsync.Account, o syncOpts) error {
	if name == "import-history" {
		if o.account == "" {
			return hubsync.RefusalError(syncUsages[name])
		}

		return nil
	}

	if o.account != "" && !slices.ContainsFunc(accounts, func(a hubsync.Account) bool { return a.Name == o.account }) {
		return hubsync.RefusalError("unknown account '" + o.account + "'")
	}

	if name == "sync" || name == "init-shared" {
		return nil
	}

	if o.account == "" || (name == "move" && o.target == "") {
		return hubsync.RefusalError(syncUsages[name])
	}

	return nil
}

// absDir is os.path.abspath(expand(dir)).
func (a *App) absDir(p config.Paths, dir string) (string, error) {
	dir = config.ExpandDir(dir, p.UserHome)
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir), nil
	}

	wd, err := a.Getwd()
	if err != nil {
		return "", err
	}

	return filepath.Join(wd, dir), nil
}
