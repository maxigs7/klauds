package cli

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
	"github.com/maxigs7/klauds/internal/route"
)

// syncUsage is the usage block claude_sync.py's argparse prints above an error.
const syncUsage = `usage: klauds [-h] [--dry-run] [--force] [--route-to ROUTE_TO] [--keep-dir]
              {sync,init-shared,share-history,move,import-history,remove}
              [account] [target]
`

type syncOpts struct {
	account     string
	dry, force  bool
	positionals int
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
			return i, true, nil
		}

		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
			return i, true, syncUsageErr("argument --route-to: expected one argument")
		}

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
	case 2: // target: only move uses it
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

// hubAccounts maps the accounts file to config dirs: the hub ($KLAUDS_HUB, else ~/.claude) for "default".
func (a *App) hubAccounts(p config.Paths, accts []config.Account) (hub string, out []hubsync.Account, err error) {
	wd, err := a.Getwd()
	if err != nil {
		return "", nil, err
	}

	abs := func(d string) string {
		if !filepath.IsAbs(d) {
			d = filepath.Join(wd, d)
		}

		return filepath.Clean(d)
	}

	hub = p.Hub()
	if h := a.Getenv("KLAUDS_HUB"); h != "" {
		hub = abs(h)
	}

	for _, acct := range accts {
		dir := hub
		if !acct.IsDefault() {
			dir = abs(acct.Dir)
		}

		out = append(out, hubsync.Account{Name: acct.Name, Dir: dir})
	}

	return hub, out, nil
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

			hub, accounts, err := app.hubAccounts(p, accts)
			if err != nil {
				return err
			}

			if o.account != "" && !slices.ContainsFunc(accounts, func(a hubsync.Account) bool { return a.Name == o.account }) {
				return &ExitError{Code: 1, Bare: true, Err: bareError("unknown account '" + o.account + "'")}
			}

			s := hubsync.New(hubsync.Options{
				Home: p.Home, UserHome: p.UserHome, Hub: hub, HubState: app.hubState(p), Out: cmd.OutOrStdout(),
				Dry: o.dry, Now: app.now(), Claude: app.claudeBin(), Environ: app.Environ(),
			})

			if name == "sync" {
				return s.Sync(cmd.Context(), accounts, o.account)
			}

			return s.InitShared(accounts, o.force)
		},
	}
}

func (a *App) hubState(p config.Paths) string {
	if s := a.Getenv("KLAUDS_HUB_STATE"); s != "" {
		return s
	}

	return filepath.Join(p.UserHome, ".claude.json")
}

// claudeBin is the real claude: CA_CLAUDE_BIN from bin/klauds, else the PATH search the router does.
func (a *App) claudeBin() string {
	if c := a.Getenv("CA_CLAUDE_BIN"); c != "" {
		return c
	}

	c, err := route.FindClaude(a.Environ(), a.Self)
	if err != nil {
		return ""
	}

	return c
}
