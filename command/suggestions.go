package command

import (
	"context"
	"strings"
	"unicode/utf8"
)

const maxSuggestions = 25

// Suggestions returns up to 25 distinct prefix matches after checking authorization.
func (k *Kernel) Suggestions(ctx context.Context, inv Invocation, name, prefix string) []string {
	d := k.active.Load().find(inv.Path)
	if ctx.Err() != nil || d == nil || !permitted(d, inv) {
		return nil
	}

	for _, arg := range d.Arguments {
		if arg.Name == name && arg.Suggest != nil {
			return filterSuggestions(arg.Suggest(ctx, inv, prefix), prefix)
		}
	}

	return nil
}

func filterSuggestions(candidates []string, prefix string) []string {
	var results []string
	seen := make(map[string]bool)
	prefix = strings.ToLower(prefix)

	for _, value := range candidates {
		if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 100 ||
			seen[value] || !strings.HasPrefix(strings.ToLower(value), prefix) {
			continue
		}

		results = append(results, value)
		seen[value] = true
		if len(results) == maxSuggestions {
			break
		}
	}

	return results
}
