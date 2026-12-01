package command

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Authorizer evaluates all required permission nodes for the authenticated
// invocation. Implementations must be concurrency-safe and honor cancellation.
type Authorizer interface {
	Authorize(context.Context, Invocation, []string) (bool, error)
}

// AuthorizerFunc adapts an authorization function to the interface.
type AuthorizerFunc func(context.Context, Invocation, []string) (bool, error)

func (f AuthorizerFunc) Authorize(ctx context.Context, inv Invocation, nodes []string) (bool, error) {
	if f == nil {
		return false, ErrDenied
	}
	return f(ctx, inv, nodes)
}

func validatePermissionNodes(nodes []string) error {
	for _, node := range nodes {
		for _, segment := range strings.Split(node, ".") {
			if segment == "" {
				return fmt.Errorf("%w: invalid permission node %q", ErrInvalid, node)
			}
			for _, c := range segment {
				if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
					return fmt.Errorf("%w: invalid permission node %q", ErrInvalid, node)
				}
			}
		}
	}
	return nil
}

func (k *Kernel) authorize(ctx context.Context, d *Definition, inv Invocation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if inv.Permissions&d.RequiredPermissions != d.RequiredPermissions {
		return ErrDenied
	}
	if len(d.RequiredPermissionNodes) == 0 {
		return nil
	}
	if k.authorizer == nil {
		return ErrDenied
	}
	inv.RoleIDs = slices.Clone(inv.RoleIDs)
	inv.Values = nil
	allowed, err := k.authorizer.Authorize(ctx, inv, slices.Clone(d.RequiredPermissionNodes))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDenied, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !allowed {
		return ErrDenied
	}
	return nil
}
