// Command klauds is the Go port of klauds. One binary: run as klauds-route or claude it is the router (no cobra on
// that path, argv goes to claude untouched); under any other name it is the CLI.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxigs7/klauds/internal/cli"
	"github.com/maxigs7/klauds/internal/route"
)

func main() {
	if isRouter(os.Args[0]) {
		os.Exit(route.Main())
	}

	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "klauds:", err)
		os.Exit(1)
	}
}

// isRouter reports whether argv[0] names the router: klauds-route or claude, any case, with or without .exe.
func isRouter(argv0 string) bool {
	name := strings.ToLower(filepath.Base(argv0))
	name = strings.TrimSuffix(name, ".exe")

	return name == "klauds-route" || name == "claude"
}
