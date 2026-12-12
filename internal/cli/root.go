// Package cli builds the klauds command tree.
package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd returns a fresh command tree; tests build one per case.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "klauds",
		Short:         "Run several Claude Code accounts side by side, picked by folder",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newVersionCmd())

	return root
}
