package command

import (
	"fmt"
	"slices"
	"strings"
)

func validatePath(path string) error {
	parts := strings.Split(path, " ")
	if len(parts) > 3 {
		return fmt.Errorf("%w: invalid path %q", ErrInvalid, path)
	}
	for _, part := range parts {
		if !namePattern.MatchString(part) {
			return fmt.Errorf("%w: invalid path %q", ErrInvalid, path)
		}
	}
	return nil
}

func validateDeclaration(d Definition) error {
	if err := validatePermissionNodes(d.RequiredPermissionNodes); err != nil {
		return err
	}
	if err := validatePath(d.Path); err != nil {
		return err
	}
	for _, alias := range d.Aliases {
		if err := validatePath(alias); err != nil {
			return err
		}
	}
	if d.RedirectTo == "" {
		return validate(d)
	}
	if d.Run != nil || len(d.Arguments) != 0 || (d.Description != "" && !validDescription(d.Description)) {
		return fmt.Errorf("%w: redirect %q must not declare a handler or arguments", ErrInvalid, d.Path)
	}
	return validatePath(d.RedirectTo)
}

// resolveDefinitions materializes redirects with the target's argument schema,
// permissions and middleware. Redirects point to executable paths, not branches.
func resolveDefinitions(modules []Module) ([]Definition, error) {
	declared := make(map[string]Definition)
	var paths []string

	add := func(d Definition) error {
		if _, exists := declared[d.Path]; exists {
			return fmt.Errorf("%w: duplicate command path %q", ErrInvalid, d.Path)
		}
		declared[d.Path] = d
		paths = append(paths, d.Path)
		return nil
	}

	for _, m := range modules {
		for _, d := range m.Commands {
			if err := validateDeclaration(d); err != nil {
				return nil, fmt.Errorf("module %q: %w", m.ID, err)
			}
			if err := add(d); err != nil {
				return nil, err
			}
			for _, alias := range d.Aliases {
				if err := add(Definition{Path: alias, RedirectTo: d.Path}); err != nil {
					return nil, err
				}
			}
		}
	}

	resolved := make(map[string]Definition, len(declared))
	visiting := make(map[string]bool)
	var resolve func(string) (Definition, error)
	resolve = func(path string) (Definition, error) {
		if d, exists := resolved[path]; exists {
			return d, nil
		}
		if visiting[path] {
			return Definition{}, fmt.Errorf("%w: redirect cycle at %q", ErrInvalid, path)
		}
		d, exists := declared[path]
		if !exists {
			return Definition{}, fmt.Errorf("%w: missing redirect target %q", ErrInvalid, path)
		}
		visiting[path] = true
		defer delete(visiting, path)

		if d.RedirectTo != "" {
			target, err := resolve(d.RedirectTo)
			if err != nil {
				return Definition{}, err
			}
			d.Arguments = slices.Clone(target.Arguments)
			d.RequiredPermissions |= target.RequiredPermissions
			d.RequiredPermissionNodes = slices.Concat(d.RequiredPermissionNodes, target.RequiredPermissionNodes)
			d.Middleware = slices.Concat(d.Middleware, target.Middleware)
			d.Run = target.Run
			if d.Description == "" {
				d.Description = target.Description
			}
			if target.RedirectTo != "" {
				d.RedirectTo = target.RedirectTo
			}
		}
		resolved[path] = d
		return d, nil
	}

	definitions := make([]Definition, 0, len(paths))
	for _, path := range paths {
		d, err := resolve(path)
		if err != nil {
			return nil, err
		}
		definitions = append(definitions, d)
	}
	return definitions, nil
}

func canonicalInvocation(inv Invocation, d *Definition) Invocation {
	inv.InvokedPath = d.Path
	if d.RedirectTo != "" {
		inv.Path = d.RedirectTo
	} else {
		inv.Path = d.Path
	}
	return inv
}
