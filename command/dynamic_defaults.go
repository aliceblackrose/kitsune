package command

import "context"

// DefaultProvider computes raw input for an omitted optional argument.
// It receives caller identity and a shallow copy of earlier parsed values.
type DefaultProvider func(context.Context, Invocation) (string, error)
