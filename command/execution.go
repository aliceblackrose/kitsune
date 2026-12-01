package command

import "context"

func permitted(d *Definition, inv Invocation) bool {
	return inv.Permissions&d.RequiredPermissions == d.RequiredPermissions
}

// Execute validates named arguments and dispatches against a single snapshot.
func (k *Kernel) Execute(ctx context.Context, inv Invocation, raw map[string]string) (string, error) {
	return execute(ctx, k.active.Load(), inv, raw)
}

func execute(ctx context.Context, s *snapshot, inv Invocation, raw map[string]string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	d := s.find(inv.Path)
	if d == nil {
		return "", ErrNotFound
	}
	if !permitted(d, inv) {
		return "", ErrDenied
	}

	inv = canonicalInvocation(inv, d)
	values, err := parseArguments(ctx, inv, d.Arguments, raw)
	if err != nil {
		return "", err
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	inv.Values = values
	return s.handlers[d.Path](ctx, inv)
}

// ExecuteText parses a quoted or escaped command string and dispatches positional arguments.
func (k *Kernel) ExecuteText(ctx context.Context, inv Invocation, input string) (string, error) {
	tokens, err := tokenize(input)
	if err != nil {
		return "", err
	}

	s := k.active.Load()
	n := s.root

	for i, token := range tokens {
		n = n.children[token]
		if n == nil {
			return "", ErrNotFound
		}
		if n.command == nil {
			continue
		}

		d := n.command
		if !permitted(d, inv) {
			return "", ErrDenied
		}
		provided := tokens[i+1:]
		if len(provided) > len(d.Arguments) {
			return "", ErrInvalid
		}

		raw := make(map[string]string, len(d.Arguments))
		for j, value := range provided {
			raw[d.Arguments[j].Name] = value
		}

		inv.Path = d.Path
		return execute(ctx, s, inv, raw)
	}

	return "", ErrNotFound
}
