// Package setup is `klauds setup`, the interactive first run (port of lib/klauds_setup.py): accounts (adopting
// Claude Code logins already on this machine), routes, hosts, shared settings, usage tracking through the status
// line, sync, sign-in and doctor. Each step shows what is in place and changes nothing without a yes; --yes takes
// every default without asking (sign-in is skipped). Safe to re-run.
package setup

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// ErrStopped means the input ended (EOF) before setup finished.
var ErrStopped = errors.New("setup stopped; run `klauds setup` again to pick up where you left off")

// ui prompts on in / out; auto answers every question with its default.
type ui struct {
	in    *bufio.Reader
	out   io.Writer
	auto  bool
	color bool
}

func (u *ui) style(code, text string) string {
	if !u.color {
		return text
	}

	return "\033[" + code + "m" + text + "\033[0m"
}

func (u *ui) println(s string) { _, _ = fmt.Fprintln(u.out, s) }

func (u *ui) step(n int, title, about string) {
	u.println("\n" + u.style("1", fmt.Sprintf("%d. %s", n, title)))
	u.println(u.style("2", "   "+about))
}

func (u *ui) info(msg string) { u.println("   " + msg) }

func (u *ui) ok(msg string) { u.println("   " + u.style("32", "ok") + "  " + msg) }

// input is Python's input(): the prompt, then a line without its newline; EOF with nothing typed stops setup.
func (u *ui) input(prompt string) (string, error) {
	_, _ = fmt.Fprint(u.out, prompt)

	line, err := u.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return "", ErrStopped
	}

	return strings.TrimRight(line, "\r\n"), nil
}

func (u *ui) yes(question string, def bool) (bool, error) {
	if u.auto {
		answer := "no"
		if def {
			answer = "yes"
		}

		u.info(question + " " + answer)

		return def, nil
	}

	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}

	for {
		answer, err := u.input("   " + question + " " + hint + " ")
		if err != nil {
			return false, err
		}

		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "":
			return def, nil
		case "y", "yes", "s", "si", "sí":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}

func (u *ui) ask(question, def string) (string, error) {
	if u.auto {
		return def, nil
	}

	prompt := "   " + question
	if def != "" {
		prompt += " [" + def + "]"
	}

	answer, err := u.input(prompt + ": ")
	if err != nil {
		return "", err
	}

	if answer = strings.TrimSpace(answer); answer == "" {
		return def, nil
	}

	return answer, nil
}

func (u *ui) choose(question string, options []string, def string) (string, error) {
	for {
		answer, err := u.ask(question+" ("+strings.Join(options, "/")+")", def)
		if err != nil {
			return "", err
		}

		if slices.Contains(options, answer) {
			return answer, nil
		}

		if u.auto {
			return def, nil // a default outside the options would ask forever
		}

		u.info("pick one of: " + strings.Join(options, ", "))
	}
}
