package command

import (
	"fmt"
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
	for _, arg := range d.Arguments {
		if !namePattern.MatchString(arg.Name) || seen[arg.Name] ||
			!validDescription(arg.Description) || arg.Kind < String || arg.Kind > Boolean ||
			(arg.Suggest != nil && arg.Kind != String) {
			return fmt.Errorf("invalid argument %q in %s", arg.Name, d.Path)
		}
		seen[arg.Name] = true
	}

	return nil
}

func validDescription(s string) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= 1 && n <= 100
}

func parseArguments(args []Argument, raw map[string]string) (map[string]any, error) {
	if len(raw) != len(args) {
		return nil, fmt.Errorf("%w: expected %d arguments, got %d", ErrInvalid, len(args), len(raw))
	}

	values := make(map[string]any, len(raw))
	for _, arg := range args {
		value, exists := raw[arg.Name]
		if !exists {
			return nil, fmt.Errorf("%w: missing %s", ErrInvalid, arg.Name)
		}

		parsed, err := parseArgument(arg, value)
		if err != nil {
			return nil, err
		}
		values[arg.Name] = parsed
	}

	return values, nil
}

func parseArgument(arg Argument, value string) (any, error) {
	switch arg.Kind {
	case String:
		return value, nil
	case Integer:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s must be an integer", ErrInvalid, arg.Name)
		}
		return n, nil
	case Boolean:
		if value != "true" && value != "false" {
			return nil, fmt.Errorf("%w: %s must be true or false", ErrInvalid, arg.Name)
		}
		return value == "true", nil
	default:
		return nil, fmt.Errorf("%w: unsupported argument kind %d", ErrInvalid, arg.Kind)
	}
}
