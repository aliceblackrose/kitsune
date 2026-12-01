package command

import "context"

// ArgumentType is an immutable, reusable description of a custom argument.
// Its input kind determines the platform representation, while its parser
// can return any Go type. The zero value is not a valid custom argument type.
type ArgumentType struct {
	configured bool
	kind       Kind
	parse      func(context.Context, Invocation, string) (any, error)
	suggest    func(context.Context, Invocation, string) []string
}

// NewArgumentType creates a custom type backed by a built-in input kind.
// The parser receives the raw input after primitive validation and an invocation
// containing previously parsed arguments. Callbacks must be concurrency-safe
// and should honor context cancellation.
func NewArgumentType[T any](kind Kind, parser func(context.Context, Invocation, string) (T, error)) ArgumentType {
	typ := ArgumentType{configured: true, kind: kind}
	if parser != nil {
		typ.parse = func(ctx context.Context, inv Invocation, raw string) (any, error) {
			return parser(ctx, inv, raw)
		}
	}
	return typ
}

// WithSuggestions returns a copy with a default autocomplete provider.
// Only string-backed argument types support autocomplete.
func (t ArgumentType) WithSuggestions(provider func(context.Context, Invocation, string) []string) ArgumentType {
	t.suggest = provider
	return t
}

// InputKind returns the primitive input representation for this custom type.
func (t ArgumentType) InputKind() Kind {
	return t.kind
}

// InputKind returns the effective primitive input representation of an argument.
func (a Argument) InputKind() Kind {
	if a.Type.configured {
		return a.Type.kind
	}
	return a.Kind
}

// HasSuggestions reports whether this argument supplies autocomplete.
func (a Argument) HasSuggestions() bool {
	return a.suggestionProvider() != nil
}

func (a Argument) suggestionProvider() func(context.Context, Invocation, string) []string {
	if a.Suggest != nil {
		return a.Suggest
	}
	return a.Type.suggest
}
