package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var namePattern = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

func validate(d Definition) error {
	parts := strings.Split(d.Path, " ")
	if len(parts) > 3 || d.Run == nil || len(d.Arguments) > 25 || !validDescription(d.Description) {
		return fmt.Errorf("invalid definition %q", d.Path)
	}

	for _, part := range parts {
		if !namePattern.MatchString(part) {
			return fmt.Errorf("invalid path %q", d.Path)
		}
	}

	seen := make(map[string]bool, len(d.Arguments))
	optionalSeen := false
	for _, arg := range d.Arguments {
		if !namePattern.MatchString(arg.Name) || seen[arg.Name] ||
			!validDescription(arg.Description) || !validArgumentType(arg) {
			return fmt.Errorf("invalid argument %q in %s", arg.Name, d.Path)
		}
		seen[arg.Name] = true
		if optionalSeen && !arg.Optional {
			return fmt.Errorf("required argument %q follows an optional argument in %s", arg.Name, d.Path)
		}
		optionalSeen = optionalSeen || arg.Optional
		if arg.HasDefault {
			if !arg.Optional {
				return fmt.Errorf("default on required argument %q in %s", arg.Name, d.Path)
			}
			if _, err := parsePrimitive(arg.Name, arg.InputKind(), arg.DefaultValue); err != nil {
				return fmt.Errorf("invalid default for %q in %s: %w", arg.Name, d.Path, err)
			}
		}
	}

	return nil
}

func validArgumentType(arg Argument) bool {
	kind := arg.InputKind()
	if kind < String || kind > Attachment {
		return false
	}
	if arg.Type.configured {
		if arg.Type.parse == nil || (arg.Kind != 0 && arg.Kind != kind) {
			return false
		}
		if arg.Type.suggest != nil && kind != String {
			return false
		}
	}
	return !arg.HasSuggestions() || kind == String
}

func validDescription(s string) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= 1 && n <= 100
}

func parseArguments(ctx context.Context, inv Invocation, args []Argument, raw map[string]string) (map[string]any, error) {
	known := make(map[string]bool, len(args))
	for _, arg := range args {
		known[arg.Name] = true
	}
	for name := range raw {
		if !known[name] {
			return nil, fmt.Errorf("%w: unknown argument %q", ErrInvalid, name)
		}
	}

	values := make(map[string]any, len(args))
	for _, arg := range args {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		value, exists := raw[arg.Name]
		if !exists {
			if !arg.Optional {
				return nil, fmt.Errorf("%w: missing %s", ErrInvalid, arg.Name)
			}
			if !arg.HasDefault {
				continue
			}
			value = arg.DefaultValue
		}

		// Give custom parsers a shallow copy of earlier validated arguments.
		parsed, err := parseArgument(ctx, inv, arg, value, values)
		if err != nil {
			return nil, err
		}
		values[arg.Name] = parsed
	}

	return values, nil
}

func parseArgument(ctx context.Context, inv Invocation, arg Argument, value string, previous map[string]any) (any, error) {
	primitive, err := parsePrimitive(arg.Name, arg.InputKind(), value)
	if err != nil || !arg.Type.configured {
		return primitive, err
	}

	inv.Values = maps.Clone(previous)
	parsed, err := arg.Type.parse(ctx, inv, value)
	if contextErr := ctx.Err(); contextErr != nil {
		return nil, contextErr
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, arg.Name, err)
	}
	return parsed, nil
}

func parsePrimitive(name string, kind Kind, value string) (any, error) {
	switch kind {
	case String:
		return value, nil
	case Integer:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be an integer", ErrInvalid, name)
		}
		return n, nil
	case Boolean:
		if value != "true" && value != "false" {
			return nil, fmt.Errorf("%w: %s must be true or false", ErrInvalid, name)
		}
		return value == "true", nil
	case Number:
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, fmt.Errorf("%w: %s must be a finite number", ErrInvalid, name)
		}
		return n, nil
	case User, Channel, Role, Mentionable, Attachment:
		return parseSnowflake(name, kind, value)
	default:
		return nil, fmt.Errorf("%w: unsupported argument kind %d", ErrInvalid, kind)
	}
}
