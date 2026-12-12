// Command klauds is the Go port of klauds. Phase 1: CLI skeleton only; the router (argv[0] dispatch) lands in phase 2.
package main

import (
	"fmt"
	"os"

	"github.com/maxigs7/klauds/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "klauds:", err)
		os.Exit(1)
	}
}
