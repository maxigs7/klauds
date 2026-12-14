package route

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// Launch contract (same as bin/klauds-route):
//
//	real binary  args[0] when it is an executable named claude* (VS Code-style process wrapper),
//	             else $KLAUDS_REAL_BIN, else the first claude on PATH that is not this router
//	routing dir  $KLAUDS_CWD when set (hosts that don't launch in the project), else cwd
//	log label    $KLAUDS_HOST when set, else "vscode" (wrapper style) or "cli"
//
// Precedence: KLAUDS_ACCOUNT > CLAUDE_CONFIG_DIR already set (pass-through) > marker > routes.
const (
	hopVar    = "KLAUDS_ROUTE_HOP" // the real binary the previous router launched; equal to us means a loop
	activeVar = "KLAUDS_ACCOUNT_ACTIVE"
	configVar = "CLAUDE_CONFIG_DIR"
)

// Identity a host (e.g. Claude Desktop) exports for its own account; wrong for a routed one.
var hostIdentityVars = []string{"CLAUDE_CODE_USER_EMAIL", "CLAUDE_CODE_ACCOUNT_UUID", "CLAUDE_CODE_ORGANIZATION_UUID"}

// ErrRecursion means the router would launch itself.
var ErrRecursion = errors.New("refusing to launch: the real claude is this router (check PATH and KLAUDS_REAL_BIN)")

// Proc is what the router reads from its process.
type Proc struct {
	Args    []string // without the program name
	Environ []string
	Self    string // this executable, symlinks resolved
	Cwd     string // physical working directory
	Pid     int
	Now     func() time.Time
}

// Launch is what to run.
type Launch struct {
	Real string
	Args []string
	Env  []string
}

// Plan decides the binary, arguments and environment; it creates the account's config dir and appends to
// route.log when debugging is on, as the bash router does.
func Plan(p Proc) (Launch, error) {
	env := newEnv(p.Environ)
	args := p.Args
	host := env.get("KLAUDS_HOST")

	bin := ""
	if len(args) > 0 && isClaudeBinary(args[0]) {
		bin, args = args[0], args[1:]

		if host == "" {
			host = "vscode"
		}
	}

	if host == "" {
		host = "cli"
	}

	bin, err := findReal(bin, env, p.Self)
	if err != nil {
		return Launch{}, err
	}

	paths, err := config.PathsFromEnv(env.get)
	if err != nil {
		return Launch{}, err
	}

	accounts, err := config.LoadAccounts(paths)
	if errors.Is(err, config.ErrNoAccounts) {
		return Launch{}, fmt.Errorf("missing %s (run `klauds setup`)", paths.Accounts())
	}

	if err != nil {
		return Launch{}, err
	}

	cwd := p.Cwd
	if c := env.get("KLAUDS_CWD"); c != "" {
		cwd = pathutil.Canon(c, paths.UserHome)
	}

	// Launch hints apply to this launch only, not to claude processes started from the session.
	env.unset("KLAUDS_CWD")
	env.unset("KLAUDS_HOST")

	acct, source, err := applyAccount(env, paths, accounts, cwd)
	if err != nil {
		return Launch{}, err
	}

	env.set(hopVar, bin)
	debugLog(paths, p, host, cwd, acct, source, env.get(configVar))

	return Launch{Real: bin, Args: args, Env: env.list()}, nil
}

func applyAccount(env *envList, paths config.Paths, accounts []config.Account, cwd string) (acct, source string, err error) {
	if env.get("KLAUDS_ACCOUNT") == "" && env.get(configVar) != "" {
		return "(explicit)", "env " + configVar + "=" + env.get(configVar), nil
	}

	routes, err := config.LoadRoutes(paths)
	if err != nil {
		return "", "", err
	}

	res, err := Resolver{Routes: routes, UserHome: paths.UserHome}.Resolve(cwd, env.get("KLAUDS_ACCOUNT"))
	if errors.Is(err, ErrNoRoute) {
		return "", "", fmt.Errorf("no account for %s (add a '*' route or a %s file)", cwd, config.Marker)
	}

	a, ok := config.FindAccount(accounts, res.Account)
	if !ok {
		return "", "", fmt.Errorf("unknown account '%s' (see %s)", res.Account, paths.Accounts())
	}

	if err := applyNamed(env, a); err != nil {
		return "", "", err
	}

	return a.Name, res.Source, nil
}

// applyNamed is ca_apply_account: drop the host's identity, point CLAUDE_CONFIG_DIR at the account (unset for a
// "default" account) creating its dir, and record KLAUDS_ACCOUNT_ACTIVE.
func applyNamed(env *envList, a config.Account) error {
	for _, v := range hostIdentityVars {
		env.unset(v)
	}

	if a.IsDefault() {
		env.unset(configVar)
	} else {
		if err := os.MkdirAll(a.Dir, 0o700); err != nil {
			return err
		}

		env.set(configVar, a.Dir)
	}

	env.set(activeVar, a.Name)

	return nil
}

// AccountEnv returns environ set up to run Claude Code under account a (klauds run / login / logout / status).
func AccountEnv(environ []string, a config.Account) ([]string, error) {
	env := newEnv(environ)
	if err := applyNamed(env, a); err != nil {
		return nil, err
	}

	return env.list(), nil
}

// FindClaude returns the real claude for a direct launch: $KLAUDS_REAL_BIN, else the first claude on PATH that is
// not self (the klauds binary, which may also be installed under the router names).
func FindClaude(environ []string, self string) (string, error) {
	return findReal("", newEnv(environ), self)
}

// Exec runs bin with args and env like the router does (exec on Unix, Job Object child on Windows) and returns
// the exit code when it returns at all.
func Exec(bin string, args, env []string) int {
	return launch(Launch{Real: bin, Args: args, Env: env}, os.Stderr)
}

// findReal returns the claude binary to run: the wrapper argument, $KLAUDS_REAL_BIN, or a PATH search that
// skips this router. It refuses a binary that is this router or that a previous router launched as us.
func findReal(bin string, env *envList, self string) (string, error) {
	if bin == "" {
		bin = env.get("KLAUDS_REAL_BIN")
	}

	if bin != "" && !strings.ContainsAny(bin, `/\`) {
		if p, err := exec.LookPath(bin); err == nil {
			bin = p
		}
	}

	if bin == "" {
		bin = searchPath(env.get("PATH"), self)
		if bin == "" {
			return "", errors.New("claude binary not found on PATH (set KLAUDS_REAL_BIN)")
		}
	}

	if sameFile(bin, self) || sameFile(env.get(hopVar), self) {
		return "", ErrRecursion
	}

	return bin, nil
}

func searchPath(pathList, self string) string {
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" {
			continue
		}

		for _, name := range binaryNames {
			p := filepath.Join(dir, name)
			if isExecutable(p) && !sameFile(p, self) {
				return p
			}
		}
	}

	return ""
}

func isClaudeBinary(p string) bool {
	base := filepath.Base(p)
	if foldEnv {
		base = strings.ToLower(base)
	}

	return strings.HasPrefix(base, "claude") && isExecutable(p)
}

func sameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}

	sa, err := os.Stat(a)
	if err != nil {
		return false
	}

	sb, err := os.Stat(b)

	return err == nil && os.SameFile(sa, sb)
}

func debugLog(paths config.Paths, p Proc, host, cwd, acct, source, configDir string) {
	if _, err := os.Stat(paths.DebugFlag()); err != nil {
		return
	}

	if configDir == "" {
		configDir = "<default>"
	}

	f, err := os.OpenFile(paths.RouteLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	now := time.Now
	if p.Now != nil {
		now = p.Now
	}

	_, _ = fmt.Fprintf(f, "%s host=%s pid=%d cwd=%s account=%s via=%s config_dir=%s\n",
		now().Format(time.DateTime), host, p.Pid, cwd, acct, source, configDir)
}

// Main runs the router for this process and returns its exit code.
func Main() int {
	self, err := os.Executable()
	if err == nil {
		if r, err := filepath.EvalSymlinks(self); err == nil {
			self = r
		}
	}

	cwd, err := os.Getwd()
	if err == nil {
		if r, err := filepath.EvalSymlinks(cwd); err == nil {
			cwd = r // physical, like `pwd -P` (Getwd may return $PWD with symlinks)
		}
	}

	l, err := Plan(Proc{Args: os.Args[1:], Environ: os.Environ(), Self: self, Cwd: cwd, Pid: os.Getpid()})
	if err != nil {
		fmt.Fprintln(os.Stderr, "klauds:", err)

		if errors.Is(err, ErrRecursion) {
			return 126
		}

		return 1
	}

	return launch(l, os.Stderr)
}
