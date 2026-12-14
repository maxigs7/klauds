// Command klauds is the Go port of klauds. One binary: run as klauds-route or claude it is the router (no cobra on
// that path, argv goes to claude untouched); under any other name it is the CLI.
package main

import (
	"errors"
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

	os.Exit(exitCode(cli.Execute(cli.OSApp(route.Exec), os.Args[1:])))
}

// exitCode prints err like the bash CLI's ca_die ("klauds: ...") and maps it to an exit status.
func exitCode(err error) int {
	if err == nil {
		return 0
	}

	if exitErr, ok := errors.AsType[*cli.ExitError](err); ok {
		switch {
		case exitErr.Err != nil && exitErr.Bare:
			fmt.Fprintln(os.Stderr, exitErr.Err)
		case exitErr.Err != nil:
			fmt.Fprintln(os.Stderr, "klauds:", exitErr.Err)
		}

		return exitErr.Code
	}

	fmt.Fprintln(os.Stderr, "klauds:", err)

	return 1
}

// isRouter reports whether argv[0] names the router: klauds-route or claude, any case, with or without .exe.
func isRouter(argv0 string) bool {
	name := strings.ToLower(filepath.Base(argv0))
	name = strings.TrimSuffix(name, ".exe")

	return name == "klauds-route" || name == "claude"
}
