package command

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type node struct {
	children map[string]*node
	command  *Definition
}

type snapshot struct {
	root        *node
	definitions []Definition
	handlers    map[string]Handler
}

func newNode() *node {
	return &node{children: make(map[string]*node)}
}

func newSnapshot() *snapshot {
	return &snapshot{
		root:     newNode(),
		handlers: make(map[string]Handler),
	}
}

func compile(modules map[string]Module) (*snapshot, error) {
	ordered, err := orderModules(modules)
	if err != nil {
		return nil, err
	}

	var global []Middleware
	for _, m := range ordered {
		for _, wrap := range m.Middleware {
			if wrap == nil {
				return nil, fmt.Errorf("module %q contains nil middleware", m.ID)
			}
			global = append(global, wrap)
		}
	}

	definitions, err := resolveDefinitions(ordered)
	if err != nil {
		return nil, err
	}

	s := newSnapshot()
	for _, d := range definitions {
		if err := s.add(d, global); err != nil {
			return nil, err
		}
	}

	slices.SortFunc(s.definitions, func(a, b Definition) int {
		return cmp.Compare(a.Path, b.Path)
	})
	return s, nil
}

func orderModules(modules map[string]Module) ([]Module, error) {
	type visitState uint8

	const (
		visiting visitState = iota + 1
		visited
	)

	states := make(map[string]visitState, len(modules))
	ordered := make([]Module, 0, len(modules))

	var visit func(string) error
	visit = func(id string) error {
		switch states[id] {
		case visiting:
			return fmt.Errorf("dependency cycle at %q", id)
		case visited:
			return nil
		}

		m, exists := modules[id]
		if !exists {
			return fmt.Errorf("missing dependency %q", id)
		}
		if !namePattern.MatchString(id) {
			return fmt.Errorf("invalid module ID %q", id)
		}

		states[id] = visiting
		for _, dep := range m.Dependencies {
			if err := visit(dep); err != nil {
				return fmt.Errorf("%s requires %w", id, err)
			}
		}

		states[id] = visited
		ordered = append(ordered, m)
		return nil
	}

	for _, id := range slices.Sorted(maps.Keys(modules)) {
		if err := visit(id); err != nil {
			return nil, err
		}
	}

	return ordered, nil
}

func (s *snapshot) add(d Definition, global []Middleware) error {
	if err := validate(d); err != nil {
		return err
	}

	n := s.root
	for _, part := range strings.Split(d.Path, " ") {
		if n.command != nil {
			return fmt.Errorf("command/branch collision: %s", d.Path)
		}
		if n.children[part] == nil {
			n.children[part] = newNode()
		}
		n = n.children[part]
	}

	if n.command != nil || len(n.children) != 0 {
		return fmt.Errorf("command/branch collision: %s", d.Path)
	}

	handler, err := wrapHandler(d, global)
	if err != nil {
		return err
	}

	def := cloneDefinition(d)
	n.command = &def
	s.definitions = append(s.definitions, def)
	s.handlers[d.Path] = handler
	return nil
}

func wrapHandler(d Definition, global []Middleware) (Handler, error) {
	chain := slices.Concat(global, d.Middleware)
	handler := d.Run

	for i := len(chain) - 1; i >= 0; i-- {
		if chain[i] == nil {
			return nil, fmt.Errorf("nil middleware in %s", d.Path)
		}
		handler = chain[i](handler)
		if handler == nil {
			return nil, fmt.Errorf("middleware returned nil in %s", d.Path)
		}
	}

	return handler, nil
}

func (s *snapshot) find(path string) *Definition {
	n := s.root
	for _, part := range strings.Split(path, " ") {
		n = n.children[part]
		if n == nil {
			return nil
		}
	}
	return n.command
}
