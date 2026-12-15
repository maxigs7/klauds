package core

import (
	"errors"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/route"
)

// ErrNoClaude means the real claude binary is not on PATH.
var ErrNoClaude = errors.New("claude binary not found on PATH")

// Command is a claude invocation under an account: `klauds run` execs it, the app runs it for its output.
type Command struct {
	Path string
	Args []string
	Env  []string
}

// Claude is claude with args under acct: the account's environment and the real claude, found as the router
// finds it.
func (k Klauds) Claude(acct config.Account, args ...string) (Command, error) {
	env, err := route.AccountEnv(k.Environ(), acct)
	if err != nil {
		return Command{}, err
	}

	bin, err := route.FindClaude(env, k.Self)
	if err != nil {
		return Command{}, ErrNoClaude
	}

	return Command{Path: bin, Args: args, Env: env}, nil
}

// ClaudeBin is the real claude for the process environment ("" when there is none).
func (k Klauds) ClaudeBin() string {
	c, err := route.FindClaude(k.Environ(), k.Self)
	if err != nil {
		return ""
	}

	return c
}
