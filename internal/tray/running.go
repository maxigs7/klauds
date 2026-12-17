package tray

import (
	"maps"
	"slices"
	"sync"
)

// Keys of the actions that are not on one account; an account's actions use its name, which never starts with ":".
const (
	KeyAllAccounts = ""
	KeyUpdate      = ":update"
	KeyInstallCLI  = ":install-cli"
	KeyFolders     = ":folders"
)

// Running is the actions in progress, one per key, whichever window started them.
type Running struct {
	mu   sync.Mutex
	keys map[string]struct{}
}

// Start claims key; false when an action already runs under it.
func (r *Running) Start(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, busy := r.keys[key]; busy {
		return false
	}

	if r.keys == nil {
		r.keys = map[string]struct{}{}
	}

	r.keys[key] = struct{}{}

	return true
}

// Finish releases key.
func (r *Running) Finish(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.keys, key)
}

// Keys are the actions in progress, sorted; never nil.
func (r *Running) Keys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	keys := slices.AppendSeq(make([]string, 0, len(r.keys)), maps.Keys(r.keys))
	slices.Sort(keys)

	return keys
}
