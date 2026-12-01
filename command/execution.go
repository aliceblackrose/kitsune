package command

import "context"

// Execute validates named arguments and dispatches against a single snapshot.
func (k *Kernel) Execute(ctx context.Context, inv Invocation, raw map[string]string) (string, error) {
	s := k.active.Load()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	d := s.find(inv.Path)
	if d == nil {
		return "", ErrNotFound
	}
	inv = canonicalInvocation(inv, d)
	if err := k.authorize(ctx, d, inv); err != nil {
		return "", err
	}
	return executeAuthorized(ctx, s, d, inv, raw)
}

func executeAuthorized(ctx context.Context, s *snapshot, d *Definition, inv Invocation, raw map[string]string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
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
		inv = canonicalInvocation(inv, d)
		if err := k.authorize(ctx, d, inv); err != nil {
			return "", err
		}
		provided := tokens[i+1:]
		if len(provided) > len(d.Arguments) {
			return "", ErrInvalid
		}
		raw := make(map[string]string, len(d.Arguments))
		for j, value := range provided {
			raw[d.Arguments[j].Name] = value
		}
		return executeAuthorized(ctx, s, d, inv, raw)
	}
	return "", ErrNotFound
}
