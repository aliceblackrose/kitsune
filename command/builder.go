package command

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Builder is an immutable, fluent description of a literal or argument
// node. Each fluent method returns a new builder; retain the returned value.
// Builders can be reused across command trees without sharing mutable metadata.
type Builder struct {
	name        string
	description string
	isArgument  bool
	kind        Kind
	argType     ArgumentType
	optional    bool
	hasDefault  bool
	defaultRaw  string
	defaultErr  error
	permissions uint64
	middleware  []Middleware
	suggest     func(context.Context, Invocation, string) []string
	handler     Handler
	children    []*Builder
}

// Literal starts a named command or subcommand branch.
func Literal(name string) *Builder {
	return &Builder{name: name}
}

// RequiredArgument creates a required, typed argument node. Arguments must
// follow all literal nodes and form a single chain for each executable command.
func RequiredArgument(name string, kind Kind) *Builder {
	return &Builder{name: name, isArgument: true, kind: kind}
}

// CustomArgument creates a required node using a reusable custom argument type.
func CustomArgument(name string, typ ArgumentType) *Builder {
	return &Builder{name: name, isArgument: true, kind: typ.InputKind(), argType: typ}
}

// OptionalArgument creates an omittable node using a built-in input kind.
func OptionalArgument(name string, kind Kind) *Builder {
	return RequiredArgument(name, kind).Optional()
}

// OptionalCustomArgument creates an omittable node using a custom type.
func OptionalCustomArgument(name string, typ ArgumentType) *Builder {
	return CustomArgument(name, typ).Optional()
}

// Optional marks an argument as omittable. An omitted argument without a
// default is absent from Invocation.Values.
func (b *Builder) Optional() *Builder {
	next := *b
	next.optional = true
	return &next
}

// Default supplies a scalar or textual default and makes the argument optional.
// Defaults pass through the same primitive and custom parsing as supplied input.
// For a custom type, use the parser's expected textual input (for example "5m").
func (b *Builder) Default(value any) *Builder {
	next := *b
	next.optional = true
	next.hasDefault = true
	next.defaultRaw, next.defaultErr = defaultInput(value)
	return &next
}

// DescribedAs sets a literal or argument description. The last literal's
// description is used for the resulting command definition.
func (b *Builder) DescribedAs(description string) *Builder {
	next := *b
	next.description = description
	return &next
}

// Then appends child nodes. Literal nodes can have multiple literal children;
// argument chains cannot branch in the current Discord-compatible grammar.
func (b *Builder) Then(children ...*Builder) *Builder {
	next := *b
	next.children = slices.Concat(b.children, children)
	return &next
}

// Requires adds permission bits that must all be present at execution and
// autocomplete. Descendants inherit the accumulated permission mask.
func (b *Builder) Requires(permissions uint64) *Builder {
	next := *b
	next.permissions |= permissions
	return &next
}

// Use appends middleware inherited by descendants, in outer-to-inner order.
func (b *Builder) Use(middleware ...Middleware) *Builder {
	next := *b
	next.middleware = slices.Concat(b.middleware, middleware)
	return &next
}

// Suggests sets a string argument's autocomplete provider, overriding type defaults.
func (b *Builder) Suggests(provider func(context.Context, Invocation, string) []string) *Builder {
	next := *b
	next.suggest = provider
	return &next
}

// Executes sets the handler of an executable leaf.
func (b *Builder) Executes(handler Handler) *Builder {
	next := *b
	next.handler = handler
	return &next
}

// Build validates this tree and returns its executable command definitions.
func (b *Builder) Build() ([]Definition, error) {
	return BuildCommands(b)
}

// BuildCommands validates and compiles command trees into definitions. It does
// not install modules or invoke middleware factories. On failure it returns
// no definitions, so callers cannot accidentally register a partial tree.
func BuildCommands(roots ...*Builder) ([]Definition, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("%w: no command roots", ErrInvalid)
	}

	var definitions []Definition
	for _, root := range roots {
		if root == nil || root.isArgument {
			return nil, fmt.Errorf("%w: command root must be a literal", ErrInvalid)
		}
		if err := flattenBuilder(root, Definition{}, &definitions); err != nil {
			return nil, err
		}
	}

	if err := validatePaths(definitions); err != nil {
		return nil, err
	}
	return definitions, nil
}

// BuildModule appends compiled trees to a module's existing definitions.
// Dependency resolution and atomic publication remain the kernel's responsibility.
func BuildModule(module Module, roots ...*Builder) (Module, error) {
	definitions, err := BuildCommands(roots...)
	if err != nil {
		return Module{}, err
	}

	module = cloneModule(module)
	module.Commands = append(module.Commands, definitions...)
	if err := validatePaths(module.Commands); err != nil {
		return Module{}, err
	}
	return module, nil
}

func flattenBuilder(b *Builder, parent Definition, definitions *[]Definition) error {
	if b == nil {
		return fmt.Errorf("%w: nil child under %q", ErrInvalid, parent.Path)
	}
	if !namePattern.MatchString(b.name) {
		return fmt.Errorf("%w: invalid node name %q", ErrInvalid, b.name)
	}
	for _, middleware := range b.middleware {
		if middleware == nil {
			return fmt.Errorf("%w: nil middleware on %q", ErrInvalid, b.name)
		}
	}

	d := parent
	d.RequiredPermissions |= b.permissions
	d.Middleware = slices.Concat(parent.Middleware, b.middleware)

	if b.defaultErr != nil {
		return fmt.Errorf("argument %q: %w", b.name, b.defaultErr)
	}

	if b.isArgument {
		d.Arguments = slices.Concat(parent.Arguments, []Argument{{
			Name:         b.name,
			Description:  b.description,
			Kind:         b.kind,
			Type:         b.argType,
			Suggest:      b.suggest,
			Optional:     b.optional,
			HasDefault:   b.hasDefault,
			DefaultValue: b.defaultRaw,
		}})
	} else {
		if b.optional || b.hasDefault {
			return fmt.Errorf("%w: optional/default modifiers require an argument, not literal %q", ErrInvalid, b.name)
		}
		if len(parent.Arguments) != 0 {
			return fmt.Errorf("%w: literal %q cannot follow an argument", ErrInvalid, b.name)
		}
		if b.suggest != nil {
			return fmt.Errorf("%w: suggestions require a string argument, not literal %q", ErrInvalid, b.name)
		}

		if d.Path == "" {
			d.Path = b.name
		} else {
			d.Path += " " + b.name
		}
		d.Description = b.description
		if strings.Count(d.Path, " ") >= 3 {
			return fmt.Errorf("%w: too many literal levels in %q", ErrInvalid, d.Path)
		}
	}

	if b.handler != nil {
		if len(b.children) != 0 {
			return fmt.Errorf("%w: executable node %q cannot have children", ErrInvalid, b.name)
		}
		d.Run = b.handler
		if err := validate(d); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		*definitions = append(*definitions, d)
		return nil
	}

	if len(b.children) == 0 {
		return fmt.Errorf("%w: node %q has no executable descendant", ErrInvalid, b.name)
	}

	// A Discord slash command has one ordered argument list, not competing
	// argument branches or a mixture of arguments and subcommands.
	if len(b.children) > 1 {
		for _, child := range b.children {
			if child == nil || child.isArgument || b.isArgument {
				return fmt.Errorf("%w: ambiguous argument branches under %q", ErrInvalid, b.name)
			}
		}
	}

	for _, child := range b.children {
		if err := flattenBuilder(child, d, definitions); err != nil {
			return err
		}
	}
	return nil
}

func validatePaths(definitions []Definition) error {
	paths := make(map[string]struct{}, len(definitions))
	for _, d := range definitions {
		if err := validate(d); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if _, exists := paths[d.Path]; exists {
			return fmt.Errorf("%w: duplicate command path %q", ErrInvalid, d.Path)
		}
		paths[d.Path] = struct{}{}
	}

	for _, d := range definitions {
		path := d.Path
		for {
			index := strings.LastIndexByte(path, ' ')
			if index < 0 {
				break
			}
			path = path[:index]
			if _, exists := paths[path]; exists {
				return fmt.Errorf("%w: command/branch collision at %q", ErrInvalid, path)
			}
		}
	}

	return nil
}
