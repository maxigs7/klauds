package setup

import (
	"errors"
	"slices"
	"strings"
)

var errQuote = errors.New("no closing quotation")

// shlexSplit is shlex.split (POSIX mode, no comments): whitespace separates words; '...' is literal; in "..." a \
// escapes only " and \; outside quotes a \ escapes the next character.
func shlexSplit(s string) ([]string, error) {
	var (
		words []string
		word  strings.Builder
		in    bool // inside a word
	)

	r := []rune(s)

	for i := 0; i < len(r); i++ {
		switch c := r[i]; c {
		case ' ', '\t', '\n', '\r':
			if in {
				words, in = append(words, word.String()), false
				word.Reset()
			}
		case '\\':
			if i+1 == len(r) {
				return nil, errQuote // "No escaped character"
			}

			in = true
			i++
			word.WriteRune(r[i])
		case '\'':
			in = true

			j := slices.Index(r[i+1:], '\'')
			if j < 0 {
				return nil, errQuote
			}

			word.WriteString(string(r[i+1 : i+1+j]))
			i += 1 + j
		case '"':
			in = true

			end, err := doubleQuoted(r, i+1, &word)
			if err != nil {
				return nil, err
			}

			i = end
		default:
			in = true

			word.WriteRune(c)
		}
	}

	if in {
		words = append(words, word.String())
	}

	return words, nil
}

// doubleQuoted copies a "..." body starting at r[i] and returns the index of the closing quote.
func doubleQuoted(r []rune, i int, word *strings.Builder) (int, error) {
	for ; i < len(r); i++ {
		switch c := r[i]; {
		case c == '"':
			return i, nil
		case c == '\\' && i+1 < len(r) && (r[i+1] == '\\' || r[i+1] == '"'):
			i++
			word.WriteRune(r[i])
		default:
			word.WriteRune(c)
		}
	}

	return 0, errQuote
}
