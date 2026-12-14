package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/maxigs7/klauds/internal/version"
)

func newVersionCmd() *cobra.Command {
	var long bool

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Installed klauds version",
		Args:  rangeArgs(0, 0, "klauds version [--long]"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := version.Version
			if long {
				out = version.String()
			}

			_, err := fmt.Fprintln(cmd.OutOrStdout(), out)

			return err
		},
	}
	cmd.Flags().BoolVar(&long, "long", false, "also print commit, build date and platform")

	return cmd
}
