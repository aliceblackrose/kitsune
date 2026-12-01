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
	Number
	User
	Channel
	Role
	Mentionable
	Attachment
)

var (
	ErrNotFound = errors.New("unknown command")
	ErrDenied   = errors.New("permission denied")
	ErrInvalid  = errors.New("invalid arguments")
)

// Argument describes a named input. Arguments are required unless Optional is set.
type Argument struct {
	Name        string
	Description string
	Kind        Kind

	// Type optionally supplies custom parsing. Kind may be omitted when Type is set.
	Type ArgumentType

	// Optional permits omission. A default is raw input and is parsed on invocation.
	Optional     bool
	HasDefault   bool
	DefaultValue string
	DefaultFunc  DefaultProvider
	Constraints  Constraints

	// Suggest overrides type-level autocomplete. It must be safe for concurrent use.
	Suggest func(context.Context, Invocation, string) []string
}

// UserID, ChannelID, RoleID, MentionableID and AttachmentID are distinct
// snowflake references. The Discord adapter exposes resolved objects separately.
type UserID string
type ChannelID string
type RoleID string
type MentionableID string
type AttachmentID string

// Invocation contains the caller's identity and validated command arguments.
type Invocation struct {
	Path string
	// InvokedPath is the original alias or redirect path, if any.
	InvokedPath string
	UserID      string
	GuildID     string
	ChannelID   string
	Permissions uint64
	// PermissionsKnown distinguishes a zero native mask from missing evidence.
	PermissionsKnown bool
	RoleIDs          []string
	Values           map[string]any
}

// Handler executes a command with validated arguments.
type Handler func(context.Context, Invocation) (string, error)

// Middleware wraps a handler. Wrappers must be safe for concurrent use.
type Middleware func(Handler) Handler

// Definition describes a command at a space-delimited literal path.
type Definition struct {
	Path                    string
	Description             string
	Arguments               []Argument
	RequiredPermissions     uint64
	RequiredPermissionNodes []string
	Middleware              []Middleware
	Run                     Handler
	Aliases                 []string
	RedirectTo              string
}

// Module contributes commands and global middleware. Dependencies must already
// be installed. Metadata is copied; callback state remains the caller's responsibility.
type Module struct {
	ID           string
	Dependencies []string
	Commands     []Definition
	Middleware   []Middleware
	Hooks        LifecycleHooks
}

// Value retrieves a validated argument without requiring an unchecked type assertion.
func Value[T any](inv Invocation, name string) (T, bool) {
	value, ok := inv.Values[name].(T)
	return value, ok
}
