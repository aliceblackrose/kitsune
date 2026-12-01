// Package argtypes supplies reusable, platform-independent custom argument types.
package argtypes

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/aliceblackrose/kitsune/command"
)

// Duration parses Go duration syntax such as 30s, 5m, or 1h30m.
func Duration() command.ArgumentType {
	return command.NewArgumentType(command.String, func(_ context.Context, _ command.Invocation, raw string) (time.Duration, error) {
		return time.ParseDuration(raw)
	})
}

// Enum accepts exactly the supplied string values and exposes them as
// autocomplete candidates. Named string types retain their concrete Go type.
func Enum[T ~string](choices ...T) command.ArgumentType {
	values := slices.Clone(choices)
	return command.NewArgumentType(command.String, func(_ context.Context, _ command.Invocation, raw string) (T, error) {
		value := T(raw)
		if !slices.Contains(values, value) {
			var zero T
			return zero, fmt.Errorf("unknown choice %q", raw)
		}
		return value, nil
	}).WithSuggestions(func(context.Context, command.Invocation, string) []string {
		result := make([]string, len(values))
		for i, value := range values {
			result[i] = string(value)
		}
		return result
	})
}

// IntegerRange accepts an inclusive range of integer values. An inverted range
// rejects all values. The primitive input representation remains an integer.
func IntegerRange(minimum, maximum int64) command.ArgumentType {
	return command.NewArgumentType(command.Integer, func(_ context.Context, _ command.Invocation, raw string) (int64, error) {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return 0, err
		}
		if value < minimum || value > maximum {
			return 0, fmt.Errorf("must be between %d and %d", minimum, maximum)
		}
		return value, nil
	})
}
