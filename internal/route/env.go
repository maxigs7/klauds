package route

import "strings"

// envList edits a KEY=VALUE environment; keys compare case-insensitively on Windows.
type envList struct{ kv []string }

func newEnv(environ []string) *envList { return &envList{kv: append([]string(nil), environ...)} }

func (e *envList) index(key string) int {
	for i, kv := range e.kv {
		k, _, _ := strings.Cut(kv, "=")
		if k == key || (foldEnv && strings.EqualFold(k, key)) {
			return i
		}
	}

	return -1
}

func (e *envList) get(key string) string {
	if i := e.index(key); i >= 0 {
		_, v, _ := strings.Cut(e.kv[i], "=")

		return v
	}

	return ""
}

func (e *envList) set(key, val string) {
	e.unset(key)
	e.kv = append(e.kv, key+"="+val)
}

func (e *envList) unset(key string) {
	for i := e.index(key); i >= 0; i = e.index(key) {
		e.kv = append(e.kv[:i], e.kv[i+1:]...)
	}
}

func (e *envList) list() []string { return e.kv }
