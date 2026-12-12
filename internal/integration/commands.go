package integration

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/maxigs7/klauds/internal/pyjson"
)

var order = map[string]int{Configured: 0, Drift: 1, Error: 1, Available: 2, NotInstalled: 3}

type row struct {
	h Host
	c Check
}

// List is `klauds integrations`: every host, its state and the command that wires it.
func List(w io.Writer, hosts []Host, asJSON bool) error {
	rows := make([]row, len(hosts))
	for i, h := range hosts {
		rows[i] = row{h, h.Check()}
	}

	if asJSON {
		return listJSON(w, rows)
	}

	sort.SliceStable(rows, func(i, j int) bool { return order[rows[i].c.Status] < order[rows[j].c.Status] })

	width := 0
	for _, r := range rows {
		width = max(width, len(r.h.Name()))
	}

	var todo []string

	for _, r := range rows {
		line := fmt.Sprintf("  %-*s  %-13s  %-40s  %s", width, r.h.Name(), r.c.Status, r.c.Where, hint(r))
		if _, err := fmt.Fprintln(w, strings.TrimRight(line, " \t\n\r\v\f")); err != nil {
			return err
		}

		if r.c.Status == Available || r.c.Status == Drift {
			todo = append(todo, r.h.Name())
		}
	}

	if len(todo) > 0 {
		_, err := fmt.Fprintf(w, "\nsuggested: klauds integrate %s\n", strings.Join(todo, " "))

		return err
	}

	return nil
}

func hint(r row) string {
	c, name := r.c, r.h.Name()

	switch c.Status {
	case Available:
		h := ""
		if c.Detail != "" {
			h = "(" + c.Detail + ")  "
		}

		return h + "-> klauds integrate " + name
	case Drift:
		return c.Detail + "  -> klauds integrate " + name
	default:
		return c.Detail
	}
}

// listJSON is json.dumps(indent=2) of [{name, title, status, where, detail}] (ASCII-escaped, like Python).
func listJSON(w io.Writer, rows []row) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(w, "[]")

		return err
	}

	var b strings.Builder

	b.WriteString("[\n")

	for i, r := range rows {
		fields := [][2]string{{"name", r.h.Name()}, {"title", r.h.Title()}, {"status", r.c.Status}, {"where", r.c.Where}, {"detail", r.c.Detail}}

		b.WriteString("  {\n")

		for j, f := range fields {
			fmt.Fprintf(&b, "    %s: %s", pyjson.String(f[0], true), pyjson.String(f[1], true))

			if j < len(fields)-1 {
				b.WriteByte(',')
			}

			b.WriteByte('\n')
		}

		b.WriteString("  }")

		if i < len(rows)-1 {
			b.WriteByte(',')
		}

		b.WriteByte('\n')
	}

	b.WriteString("]\n")

	_, err := io.WriteString(w, b.String())

	return err
}

// UnknownHostError lists the names `klauds integrate` does not know.
type UnknownHostError struct{ Unknown, Known []string }

func (e *UnknownHostError) Error() string {
	return fmt.Sprintf("unknown host %s (known: %s)", strings.Join(e.Unknown, ", "), strings.Join(e.Known, ", "))
}

// Integrate is `klauds integrate <host>... [--remove]`, run on ctx.
func Integrate(ctx *Ctx, hosts []Host, names []string, remove bool) error {
	byName := map[string]Host{}

	known := make([]string, 0, len(hosts))
	for _, h := range hosts {
		byName[h.Name()] = h
		known = append(known, h.Name())
	}

	var unknown []string

	for _, n := range names {
		if _, ok := byName[n]; !ok {
			unknown = append(unknown, n)
		}
	}

	if len(unknown) > 0 {
		return &UnknownHostError{Unknown: unknown, Known: known}
	}

	for _, n := range names {
		h := byName[n]
		ctx.Printf("%s:", h.Title())

		if remove {
			if err := h.Remove(ctx); err != nil {
				return err
			}

			continue
		}

		was := h.Check().Status

		if err := h.Apply(ctx); err != nil {
			return err
		}

		if !ctx.Dry && was != Configured {
			for _, note := range h.Notes() {
				ctx.Printf("  - %s", note)
			}
		}
	}

	return nil
}

// Doctor is `klauds doctor`: router checks plus every host in use. It returns the number of problems.
func Doctor(w io.Writer, env Env, hosts []Host, claudeBin string) (int, error) {
	problems := 0

	var werr error

	report := func(ok bool, msg string) {
		mark := "ok "
		if !ok {
			mark = "FIX"
			problems++
		}

		if _, err := fmt.Fprintf(w, "  %s  %s\n", mark, msg); err != nil && werr == nil {
			werr = err
		}
	}

	say := func(s string) {
		if _, err := fmt.Fprintln(w, s); err != nil && werr == nil {
			werr = err
		}
	}

	say("router:")
	report(env.RouterOnPath, fmt.Sprintf("klauds-route on PATH (%s)", env.Tilde(env.Router)))

	bin := "not found on PATH"
	if claudeBin != "" {
		bin = env.Tilde(claudeBin)
	}

	report(claudeBin != "", fmt.Sprintf("real claude binary (%s)", bin))
	report(isFile(filepath.Join(env.ConfigHome, "accounts")), env.Tilde(env.ConfigHome)+string(os.PathSeparator)+"accounts")
	say("hosts:")

	for _, h := range hosts {
		c := h.Check()
		if c.Status == NotInstalled {
			continue
		}

		msg := h.Name() + ": " + c.Status
		if c.Where != "" {
			msg += " (" + c.Where + ")"
		}

		if c.Detail != "" {
			msg += " - " + c.Detail
		}

		if c.Status == Available {
			say("  -    " + msg) // not wired, not a fault

			continue
		}

		report(c.Status == Configured, msg)
	}

	return problems, werr
}
