// Package command provides a platform-independent, Brigadier-inspired command kernel.
package command

import (
	"context"
	"errors"
)

// Kind identifies the type of a command argument.
type Kind uint8

const (
	String Kind = iota + 1
	Integer
	Boolean
)

var (
	ErrNotFound = errors.New("unknown command")
	ErrDenied   = errors.New("permission denied")
	ErrInvalid  = errors.New("invalid arguments")
)

// Argument describes a required, named input.
type Argument struct {
	Name        string
	Description string
	Kind        Kind

	// Type optionally supplies custom parsing. Kind may be omitted when Type is set.
	Type ArgumentType

	// Suggest overrides type-level autocomplete. It must be safe for concurrent use.
	Suggest func(context.Context, Invocation, string) []string
}

// Invocation contains the caller's identity and validated command arguments.
type Invocation struct {
	Path        string
	UserID      string
	GuildID     string
	ChannelID   string
	Permissions uint64
	Values      map[string]any
}

// Handler executes a command with validated arguments.
type Handler func(context.Context, Invocation) (string, error)

// Middleware wraps a handler. Wrappers must be safe for concurrent use.
type Middleware func(Handler) Handler

// Definition describes a command at a space-delimited literal path.
type Definition struct {
	Path                string
	Description         string
	Arguments           []Argument
	RequiredPermissions uint64
	Middleware          []Middleware
	Run                 Handler
}

// Module contributes commands and global middleware. Dependencies must already
// be installed. Metadata is copied; callback state remains the caller's responsibility.
type Module struct {
	ID           string
	Dependencies []string
	Commands     []Definition
	Middleware   []Middleware
}

// Value retrieves a validated argument without requiring an unchecked type assertion.
func Value[T any](inv Invocation, name string) (T, bool) {
	value, ok := inv.Values[name].(T)
	return value, ok
}
