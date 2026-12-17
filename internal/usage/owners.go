package usage

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

// UnknownOwner is an Anthropic account that ran sessions of the last 30 days and has no name: no account is signed in
// as it and the owners file does not list it.
type UnknownOwner struct {
	UUID        string
	Sessions    int
	First, Last float64  // last activity of its oldest and newest session
	Dirs        []string // where it ran, newest first
}

// UnknownOwners are the owners left to name, the one with most sessions first.
func (b Builder) UnknownOwners(accounts []config.Account) []UnknownOwner {
	sessions := b.transcriptSessions(accounts, epoch(b.Now()))

	byUUID := map[string][]*sessionTotals{}

	for _, s := range sessions {
		if s.owner == "" && s.Owner != "" {
			byUUID[s.Owner] = append(byUUID[s.Owner], s)
		}
	}

	out := make([]UnknownOwner, 0, len(byUUID))

	for _, uuid := range sortedKeys(byUUID) {
		ss := byUUID[uuid]
		sort.Slice(ss, func(i, j int) bool {
			if ss[i].Last != ss[j].Last {
				return ss[i].Last > ss[j].Last
			}

			return ss[i].Session < ss[j].Session
		})

		o := UnknownOwner{UUID: uuid, Sessions: len(ss), First: ss[len(ss)-1].Last, Last: ss[0].Last}
		for _, s := range ss {
			if s.Cwd != "" && !slices.Contains(o.Dirs, s.Cwd) {
				o.Dirs = append(o.Dirs, s.Cwd)
			}
		}

		out = append(out, o)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Sessions > out[j].Sessions })

	return out
}

// retiredNames are the owners file's names that are not an account's, in its order.
func (b Builder) retiredNames(accounts []config.Account) []string {
	owners, _ := config.LoadOwners(b.Paths)

	var out []string

	for _, o := range owners {
		if _, ok := config.FindAccount(accounts, o.Name); !ok && !slices.Contains(out, o.Name) {
			out = append(out, o.Name)
		}
	}

	return out
}

// ownerNames finds the account, or retired name, that ran a session.
type ownerNames struct {
	accounts  []config.Account
	histories []map[string]bool // per account: the sessions of its history.jsonl
	uuids     []string          // per account: who it is signed in as
	named     map[string]string // the owners file
	desktop   map[string]string // Desktop's session list; nil when there is none
	hub       string
}

func (b Builder) ownerNames(accounts []config.Account) ownerNames {
	n := ownerNames{
		accounts: accounts, histories: make([]map[string]bool, len(accounts)), uuids: make([]string, len(accounts)),
		named: map[string]string{}, desktop: desktopOwners(b.DesktopDir), hub: b.hubOwner(accounts),
	}

	for i, a := range accounts {
		n.histories[i] = historySessions(filepath.Join(b.Paths.ConfigDir(a), "history.jsonl"))
		n.uuids[i] = b.loginUUID(a)
	}

	owners, _ := config.LoadOwners(b.Paths)
	for _, o := range owners {
		n.named[o.UUID] = o.Name
	}

	return n
}

// resolve sets who ran s: the account signed in as its session-owner (history.jsonl tells apart accounts that share a
// login), the name the owners file gives that login, or the account whose history.jsonl names the session. A session
// without any of them takes its owner from Desktop's list. "" is unknown; only what Desktop did not run, or ran before
// it kept a list, falls back to the ~/.claude login.
func (n ownerNames) resolve(s *sessionTotals) {
	s.owner = cmpOr(n.byLogin(s.Session, s.Owner), n.byHistory(s.Session))
	if s.owner != "" || s.Owner != "" {
		return
	}

	if s.Owner = n.desktop[s.Session]; s.Owner != "" {
		s.owner = n.byLogin(s.Session, s.Owner)

		return
	}

	if !s.Desktop || n.desktop == nil {
		s.owner = n.hub
	}
}

func (n ownerNames) byLogin(sid, uuid string) string {
	if uuid == "" {
		return ""
	}

	name := ""

	for i, a := range n.accounts {
		if n.uuids[i] != uuid {
			continue
		}

		if n.histories[i][sid] {
			return a.Name
		}

		name = cmpOr(name, a.Name)
	}

	return cmpOr(name, n.named[uuid])
}

func (n ownerNames) byHistory(sid string) string {
	for i, a := range n.accounts {
		if n.histories[i][sid] {
			return a.Name
		}
	}

	return ""
}

// ShortUUID is enough of an owner's uuid to tell it apart.
func (o UnknownOwner) ShortUUID() string { return o.UUID[:min(8, len(o.UUID))] }

// Describe is one line to recognize an owner by: sessions, dates and up to three folders.
func (o UnknownOwner) Describe(userHome string, loc *time.Location) string {
	day := func(ts float64) string { return time.Unix(int64(ts), 0).In(loc).Format("2006-01-02") }

	when := day(o.First)
	if last := day(o.Last); last != when {
		when += " to " + last
	}

	dirs := make([]string, 0, 3)
	for _, d := range o.Dirs[:min(3, len(o.Dirs))] {
		dirs = append(dirs, shortPath(d, userHome))
	}

	if more := len(o.Dirs) - len(dirs); more > 0 {
		dirs = append(dirs, fmt.Sprintf("%d more", more))
	}

	plural := "s"
	if o.Sessions == 1 {
		plural = ""
	}

	line := fmt.Sprintf("%s  %d session%s, %s", o.ShortUUID(), o.Sessions, plural, when)
	if len(dirs) > 0 {
		line += ", in " + strings.Join(dirs, ", ")
	}

	return line
}
