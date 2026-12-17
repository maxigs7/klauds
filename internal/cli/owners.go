package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/usage"
)

func newOwnersCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "owners [<id> <name>]",
		Short: "Logins that ran past sessions but have no account: list them, or name one",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 0 && len(args) != 2 {
				return usageErr("usage: klauds owners [<id> <name>]")
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			p, accts, err := app.accounts()
			if err != nil {
				return err
			}

			owners, err := config.LoadOwners(p)
			if err != nil {
				return err
			}

			unknown := app.builder(p).UnknownOwners(accts)

			var text string
			if len(args) == 2 {
				text, err = nameOwner(p, owners, unknown, args[0], args[1])
			} else {
				text = listOwners(app, p, owners, unknown)
			}

			if err != nil {
				return err
			}

			_, err = fmt.Fprint(cmd.OutOrStdout(), text)

			return err
		},
	}
}

func listOwners(app *App, p config.Paths, owners []config.Owner, unknown []usage.UnknownOwner) string {
	var out strings.Builder

	for _, o := range owners {
		fmt.Fprintf(&out, "%s  %s\n", usage.UnknownOwner{UUID: o.UUID}.ShortUUID(), o.Name)
	}

	if len(unknown) == 0 {
		if len(owners) == 0 {
			out.WriteString("every session of the last 30 days with a known login has an account\n")
		}

		return out.String()
	}

	out.WriteString("without a name:\n")

	for _, u := range unknown {
		out.WriteString("  " + u.Describe(p.UserHome, app.now().Location()) + "\n")
	}

	out.WriteString("name one: klauds owners <id> <name>\n")

	return out.String()
}

// nameOwner names the login whose uuid starts with id.
func nameOwner(p config.Paths, owners []config.Owner, unknown []usage.UnknownOwner, id, name string) (string, error) {
	matches := map[string]bool{}

	for _, o := range owners {
		if strings.HasPrefix(o.UUID, id) {
			matches[o.UUID] = true
		}
	}

	for _, u := range unknown {
		if strings.HasPrefix(u.UUID, id) {
			matches[u.UUID] = true
		}
	}

	if len(matches) != 1 || id == "" {
		return "", fmt.Errorf("'%s' matches %d logins (klauds owners lists them)", id, len(matches))
	}

	for uuid := range matches {
		if err := config.SetOwner(p, uuid, name); err != nil {
			return "", err
		}
	}

	return id + " -> " + name + "\n", nil
}

// unknownOwners are the logins setup offers to name.
func (a *App) unknownOwners(p config.Paths) []usage.UnknownOwner {
	accts, err := config.LoadAccounts(p)
	if err != nil {
		return nil
	}

	return a.builder(p).UnknownOwners(accts)
}
