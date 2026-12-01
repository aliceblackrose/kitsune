package command

import (
	"fmt"
	"strings"
)

func tokenize(input string) ([]string, error) {
	var tokens []string
	var b strings.Builder
	var quote rune
	var escaped, started bool

	flush := func() {
		if started {
			tokens = append(tokens, b.String())
			b.Reset()
			started = false
		}
	}

	for _, r := range input {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
			started = true
		case r == '\\':
			escaped = true
			started = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			started = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		default:
			b.WriteRune(r)
			started = true
		}
	}

	if quote != 0 || escaped {
		return nil, fmt.Errorf("%w: unfinished quote or escape", ErrInvalid)
	}

	flush()
	return tokens, nil
}
